// Copyright 2026 Daniela Petruzalek
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package tilemap

import "github.com/danicat/chibiten"

const (
	// StreamColCap is the maximum queued offscreen columns per frame.
	StreamColCap = 4
	// StreamRowCap is the maximum queued offscreen rows per frame.
	StreamRowCap = 4
	// StreamColHeight is the height in 8x8 tiles of a streamed Plane A column (64x32 nametable).
	StreamColHeight = 32
	// StreamRowWidth is the width in 8x8 tiles of a streamed Plane A row (64x32 nametable).
	StreamRowWidth = 64
	// MapQueueCap is the maximum deferred single-tile or FillRect operations in MapQueue.
	MapQueueCap = 144
)

// PackCell packs a Mega Drive VDP nametable word from tile index, palette line (0..3),
// flip flags, and high-priority bit.
func PackCell(tileIdx uint16, pal uint8, hFlip, vFlip, prio bool) uint16 {
	w := (tileIdx & 0x07FF) | (uint16(pal&0x03) << 13)
	if hFlip {
		w |= 1 << 11
	}
	if vFlip {
		w |= 1 << 12
	}
	if prio {
		w |= 1 << 15
	}
	return w
}

// StreamQueue buffers 8-way offscreen VDP nametable column and row writes built during Update
// and flushes them to VRAM during Draw with zero heap allocations.
type StreamQueue struct {
	cols   [StreamColCap][StreamColHeight]uint16
	colX   [StreamColCap]uint16
	colLen uint8
	rows   [StreamRowCap][StreamRowWidth]uint16
	rowY   [StreamRowCap]uint16
	rowLen uint8
}

// Reset clears any pending column and row uploads.
func (q *StreamQueue) Reset() {
	q.colLen = 0
	q.rowLen = 0
}

// PendingCols returns the number of queued column strips waiting to flush.
func (q *StreamQueue) PendingCols() uint8 {
	return q.colLen
}

// PendingRows returns the number of queued row strips waiting to flush.
func (q *StreamQueue) PendingRows() uint8 {
	return q.rowLen
}

// AllocCol reserves and returns a 32-tile column buffer wrapped to VDP column vdpX & 63.
// If StreamColCap entries are already queued, the oldest queued column is dropped.
func (q *StreamQueue) AllocCol(vdpX uint16) *[StreamColHeight]uint16 {
	if q.colLen >= StreamColCap {
		for i := 0; i < StreamColCap-1; i++ {
			q.cols[i] = q.cols[i+1]
			q.colX[i] = q.colX[i+1]
		}
		q.colLen = StreamColCap - 1
	}
	idx := q.colLen
	q.colX[idx] = vdpX & 63
	q.colLen = idx + 1
	return &q.cols[idx]
}

// AllocRow reserves and returns a 64-tile row buffer wrapped to VDP row vdpY & 31.
// If StreamRowCap entries are already queued, the oldest queued row is dropped.
func (q *StreamQueue) AllocRow(vdpY uint16) *[StreamRowWidth]uint16 {
	if q.rowLen >= StreamRowCap {
		for i := 0; i < StreamRowCap-1; i++ {
			q.rows[i] = q.rows[i+1]
			q.rowY[i] = q.rowY[i+1]
		}
		q.rowLen = StreamRowCap - 1
	}
	idx := q.rowLen
	q.rowY[idx] = vdpY & 31
	q.rowLen = idx + 1
	return &q.rows[idx]
}

// Flush uploads all queued column and row strips to plane and empties the queue.
func (q *StreamQueue) Flush(scr *chibiten.Screen, plane chibiten.Plane) {
	if scr == nil {
		return
	}
	for i := uint8(0); i < q.colLen; i++ {
		scr.MapVLine(plane, q.cols[i][:], q.colX[i], 0, StreamColHeight)
	}
	q.colLen = 0
	for i := uint8(0); i < q.rowLen; i++ {
		scr.MapHLine(plane, q.rows[i][:], 0, q.rowY[i], StreamRowWidth)
	}
	q.rowLen = 0
}

type mapOp struct {
	x    uint8
	y    uint8
	w    uint8 // 0 means single SetTile, >0 means MapFillRect
	h    uint8
	cell uint16
	inc  uint16
}

// MapQueue buffers deferred single-tile and rectangular fill nametable operations from Update
// and replays them during Draw with zero heap allocations.
type MapQueue struct {
	ops   [MapQueueCap]mapOp
	count uint16
}

// Reset discards all queued nametable operations.
func (q *MapQueue) Reset() {
	q.count = 0
}

// Len returns the number of queued operations.
func (q *MapQueue) Len() uint16 {
	return q.count
}

// QueueCell appends a deferred single-tile write at tile coordinates (x, y).
func (q *MapQueue) QueueCell(x, y uint8, cell uint16) {
	if q.count >= MapQueueCap {
		return
	}
	q.ops[q.count] = mapOp{
		x:    x,
		y:    y,
		cell: cell,
	}
	q.count++
}

// QueueFillRect appends a deferred rectangular fill starting at tile coordinates (x, y).
func (q *MapQueue) QueueFillRect(x, y, w, h uint8, cell, inc uint16) {
	if w == 0 || h == 0 || q.count >= MapQueueCap {
		return
	}
	q.ops[q.count] = mapOp{
		x:    x,
		y:    y,
		w:    w,
		h:    h,
		cell: cell,
		inc:  inc,
	}
	q.count++
}

func emitBoxCell(q *MapQueue, scr *chibiten.Screen, plane chibiten.Plane, x, y uint8, tileIdx uint16, pal uint8, prio bool) {
	if q != nil {
		q.QueueCell(x, y, PackCell(tileIdx, pal, false, false, prio))
		return
	}
	scr.SetTile(plane, x, y, tileIdx, pal, false, false, prio)
}

func emitBoxRect(q *MapQueue, scr *chibiten.Screen, plane chibiten.Plane, x, y, w, h uint8, tileIdx uint16, pal uint8, prio bool) {
	cell := PackCell(tileIdx, pal, false, false, prio)
	if q != nil {
		q.QueueFillRect(x, y, w, h, cell, 0)
		return
	}
	scr.MapFillRect(plane, cell, uint16(x), uint16(y), uint16(w), uint16(h), 0)
}

func emitBox9(q *MapQueue, scr *chibiten.Screen, plane chibiten.Plane, x, y, w, h uint8, baseTile uint16, pal uint8, prio, fillInterior bool) {
	if w < 2 || h < 2 {
		return
	}
	x2 := x + w - 1
	y2 := y + h - 1
	emitBoxCell(q, scr, plane, x, y, baseTile+0, pal, prio)
	if w > 2 {
		emitBoxRect(q, scr, plane, x+1, y, w-2, 1, baseTile+1, pal, prio)
	}
	emitBoxCell(q, scr, plane, x2, y, baseTile+2, pal, prio)

	if h > 2 {
		emitBoxRect(q, scr, plane, x, y+1, 1, h-2, baseTile+3, pal, prio)
		if fillInterior && w > 2 {
			emitBoxRect(q, scr, plane, x+1, y+1, w-2, h-2, baseTile+4, pal, prio)
		}
		emitBoxRect(q, scr, plane, x2, y+1, 1, h-2, baseTile+5, pal, prio)
	}

	emitBoxCell(q, scr, plane, x, y2, baseTile+6, pal, prio)
	if w > 2 {
		emitBoxRect(q, scr, plane, x+1, y2, w-2, 1, baseTile+7, pal, prio)
	}
	emitBoxCell(q, scr, plane, x2, y2, baseTile+8, pal, prio)
}

// QueueBox9 appends deferred nametable operations to draw a 9-slice bordered box using baseTile+0..8.
func (q *MapQueue) QueueBox9(x, y, w, h uint8, baseTile uint16, pal uint8, prio bool, fillInterior bool) {
	emitBox9(q, nil, 0, x, y, w, h, baseTile, pal, prio, fillInterior)
}

// Flush executes all queued nametable operations onto plane and empties the queue.
func (q *MapQueue) Flush(scr *chibiten.Screen, plane chibiten.Plane) {
	if scr == nil {
		return
	}
	for i := uint16(0); i < q.count; i++ {
		op := q.ops[i]
		if op.w == 0 {
			tileIdx := op.cell & 0x07FF
			pal := uint8((op.cell >> 13) & 0x03)
			hFlip := (op.cell & (1 << 11)) != 0
			vFlip := (op.cell & (1 << 12)) != 0
			prio := (op.cell & (1 << 15)) != 0
			scr.SetTile(plane, op.x, op.y, tileIdx, pal, hFlip, vFlip, prio)
		} else {
			scr.MapFillRect(plane, op.cell, uint16(op.x), uint16(op.y), uint16(op.w), uint16(op.h), op.inc)
		}
	}
	q.count = 0
}

// DrawBox9 immediately draws a 9-slice bordered box onto plane using consecutive tiles baseTile+0..8.
func DrawBox9(scr *chibiten.Screen, plane chibiten.Plane, x, y, w, h uint8, baseTile uint16, pal uint8, prio bool, fillInterior bool) {
	if scr == nil {
		return
	}
	emitBox9(nil, scr, plane, x, y, w, h, baseTile, pal, prio, fillInterior)
}
