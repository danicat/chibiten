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

package sprite

import "github.com/danicat/chibiten"

// Renderer manages dynamic VRAM tile slot caching/eviction and composite metasprite SAT emission.
type Renderer struct {
	sheet      Sheet
	vramBase   uint16
	slotStride uint16
	slotShift  uint8
	slotCount  int
	maxSAT     uint8
	satCursor  uint8

	slotLoaded [MaxVRAMSlots]int16
	slotUsed   [MaxVRAMSlots]bool
	slotNext   int
	loadedCnt  int

	sprAttr     [MaxCachedSprites]uint16
	sprSlot     [MaxCachedSprites]uint8
	sprSize     [MaxCachedSprites]uint8
	sprWidthPx  [MaxCachedSprites]int16
	sprHeightPx [MaxCachedSprites]int16
}

// Init configures the renderer over VRAM tiles [vramBase, vramEnd) divided into slotStride-tile slots.
func (r *Renderer) Init(sheet Sheet, vramBase, vramEnd, slotStride uint16, maxSAT uint8) {
	r.sheet = sheet
	r.vramBase = vramBase
	if slotStride == 0 {
		slotStride = 16
	}
	r.slotStride = slotStride
	switch slotStride {
	case 16:
		r.slotShift = 4
	case 8:
		r.slotShift = 3
	case 4:
		r.slotShift = 2
	case 2:
		r.slotShift = 1
	default:
		r.slotShift = 0
	}
	slots := 0
	if vramEnd > vramBase {
		slots = int((vramEnd - vramBase) / slotStride)
	}
	if slots > MaxVRAMSlots {
		slots = MaxVRAMSlots
	}
	r.slotCount = slots
	r.maxSAT = maxSAT
	r.ResetCache()
}

// ResetCache clears all cached VRAM sprite slots and SAT cursor state.
func (r *Renderer) ResetCache() {
	for i := 0; i < MaxVRAMSlots; i++ {
		r.slotLoaded[i] = -1
		r.slotUsed[i] = false
	}
	for i := 0; i < MaxCachedSprites; i++ {
		r.sprAttr[i] = 0
	}
	r.slotNext = 0
	r.loadedCnt = 0
	r.satCursor = 0
}

// BeginFrame resets the SAT cursor, clears hardware sprites, and refreshes LRU usage marks when full.
func (r *Renderer) BeginFrame(scr *chibiten.Screen) {
	if scr != nil {
		scr.ClearSprites()
	}
	if r.loadedCnt >= r.slotCount {
		for i := 0; i < r.slotCount; i++ {
			r.slotUsed[i] = false
		}
	}
	r.satCursor = 0
}

// SATCount returns the number of hardware sprite entries emitted so far this frame.
func (r *Renderer) SATCount() uint8 {
	return r.satCursor
}

// FrameSize returns (WidthPx, HeightPx) for frameID, or (0, 0) if out of bounds.
func (r *Renderer) FrameSize(frameID uint16) (uint8, uint8) {
	if int(frameID) >= len(r.sheet.Frames) {
		return 0, 0
	}
	f := &r.sheet.Frames[frameID]
	return f.WidthPx, f.HeightPx
}

func (r *Renderer) bankData(bank uint8) string {
	if int(bank) < MaxBanks && len(r.sheet.Banks[bank]) > 0 {
		return r.sheet.Banks[bank]
	}
	return r.sheet.Banks[0]
}

// AllocTile ensures tileID's graphics are queued in VRAM and returns its base VDP attr word.
func (r *Renderer) AllocTile(scr *chibiten.Screen, tileID uint16) (uint16, bool) {
	if int(tileID) >= len(r.sheet.Tiles) || r.slotCount <= 0 {
		return 0, false
	}
	if int(tileID) < MaxCachedSprites {
		if attr := r.sprAttr[tileID]; attr != 0 {
			r.slotUsed[r.sprSlot[tileID]] = true
			return attr, true
		}
	} else {
		for i := 0; i < r.slotCount; i++ {
			if r.slotLoaded[i] == int16(tileID) {
				r.slotUsed[i] = true
				sp := &r.sheet.Tiles[tileID]
				attr := (r.vramBase + uint16(i)*r.slotStride) | (uint16(sp.Pal) << 13)
				if sp.Prio {
					attr |= 1 << 15
				}
				return attr, true
			}
		}
	}

	sp := &r.sheet.Tiles[tileID]
	for pass := 0; pass < r.slotCount; pass++ {
		idx := (r.slotNext + pass) % r.slotCount
		if !r.slotUsed[idx] {
			old := r.slotLoaded[idx]
			if old >= 0 {
				if int(old) < MaxCachedSprites {
					r.sprAttr[old] = 0
				}
			} else {
				r.loadedCnt++
			}
			vramTile := r.vramBase + uint16(idx)*r.slotStride
			if scr != nil {
				scr.QueueTileDMA(vramTile, r.bankData(sp.Bank), sp.ByteOff, sp.TileCnt)
			}
			attr := vramTile | (uint16(sp.Pal) << 13)
			if sp.Prio {
				attr |= 1 << 15
			}
			if sp.WTiles == 0 || sp.HTiles == 0 || sp.WTiles > 4 || sp.HTiles > 4 {
				panic("sprite: TileDef dimensions must be 1..4 tiles")
			}
			r.slotLoaded[idx] = int16(tileID)
			if int(tileID) < MaxCachedSprites {
				r.sprAttr[tileID] = attr
				r.sprSlot[tileID] = uint8(idx)
				r.sprSize[tileID] = ((sp.WTiles - 1) << 2) | (sp.HTiles - 1)
				r.sprWidthPx[tileID] = int16(sp.WTiles) << 3
				r.sprHeightPx[tileID] = int16(sp.HTiles) << 3
			}
			r.slotUsed[idx] = true
			r.slotNext = (idx + 1) % r.slotCount
			return attr, true
		}
	}
	return 0, false
}

// PrewarmRange pre-allocates VRAM tile slots for parts [start, start+count) of frameID.
func (r *Renderer) PrewarmRange(scr *chibiten.Screen, frameID uint16, start, count uint8) {
	if int(frameID) >= len(r.sheet.Frames) {
		return
	}
	f := &r.sheet.Frames[frameID]
	end := start + count
	if end > f.PartCnt {
		end = f.PartCnt
	}
	for i := start; i < end; i++ {
		pt := &r.sheet.Parts[f.PartOff+uint16(i)]
		_, _ = r.AllocTile(scr, pt.TileID)
	}
}

// Prewarm pre-allocates VRAM tile slots for every part in frameID.
func (r *Renderer) Prewarm(scr *chibiten.Screen, frameID uint16) {
	if int(frameID) >= len(r.sheet.Frames) {
		return
	}
	r.PrewarmRange(scr, frameID, 0, r.sheet.Frames[frameID].PartCnt)
}

func (r *Renderer) tileGeom(tid uint16) (uint8, int16, int16) {
	if int(tid) < MaxCachedSprites {
		return r.sprSize[tid], r.sprWidthPx[tid], r.sprHeightPx[tid]
	}
	sp := &r.sheet.Tiles[tid]
	if sp.WTiles == 0 || sp.HTiles == 0 || sp.WTiles > 4 || sp.HTiles > 4 {
		panic("sprite: TileDef dimensions must be 1..4 tiles")
	}
	return ((sp.WTiles - 1) << 2) | (sp.HTiles - 1), int16(sp.WTiles) << 3, int16(sp.HTiles) << 3
}

// Draw emits all hardware SAT entries for frameID at top-left (x, y) with optional HFlip.
func (r *Renderer) Draw(scr *chibiten.Screen, frameID uint16, x, y int16, hFlip bool) {
	frames := r.sheet.Frames
	if scr == nil || int(frameID) >= len(frames) {
		return
	}
	m := &frames[frameID]
	parts := r.sheet.Parts
	start := m.PartOff
	end := start + uint16(m.PartCnt)
	maxSAT := r.maxSAT
	if !hFlip {
		for pi := start; pi < end; pi++ {
			if scr.SpriteCount() >= maxSAT {
				r.satCursor = scr.SpriteCount()
				return
			}
			pt := &parts[pi]
			tid := pt.TileID
			var attr uint16
			var sizeBits uint8
			if int(tid) < MaxCachedSprites {
				attr = r.sprAttr[tid]
				if attr == 0 {
					var ok bool
					attr, ok = r.AllocTile(scr, tid)
					if !ok {
						continue
					}
				} else {
					r.slotUsed[r.sprSlot[tid]] = true
				}
				sizeBits = r.sprSize[tid]
			} else {
				var ok bool
				attr, ok = r.AllocTile(scr, tid)
				if !ok {
					continue
				}
				sizeBits, _, _ = r.tileGeom(tid)
			}
			if pt.HFlip {
				attr ^= 1 << 11
			}
			if pt.VFlip {
				attr ^= 1 << 12
			}
			if scr.SpriteCount() >= maxSAT || !scr.AddSpriteRaw(x+int16(pt.DX), y+int16(pt.DY), sizeBits, attr) {
				r.satCursor = scr.SpriteCount()
				return
			}
			r.satCursor = scr.SpriteCount()
		}
		return
	}
	mw := int16(m.WidthPx)
	for pi := start; pi < end; pi++ {
		if scr.SpriteCount() >= maxSAT {
			r.satCursor = scr.SpriteCount()
			return
		}
		pt := &parts[pi]
		tid := pt.TileID
		var attr uint16
		var sizeBits uint8
		var wPx int16
		if int(tid) < MaxCachedSprites {
			attr = r.sprAttr[tid]
			if attr == 0 {
				var ok bool
				attr, ok = r.AllocTile(scr, tid)
				if !ok {
					continue
				}
			} else {
				r.slotUsed[r.sprSlot[tid]] = true
			}
			sizeBits = r.sprSize[tid]
			wPx = r.sprWidthPx[tid]
		} else {
			var ok bool
			attr, ok = r.AllocTile(scr, tid)
			if !ok {
				continue
			}
			sizeBits, wPx, _ = r.tileGeom(tid)
		}
		dx := mw - wPx - int16(pt.DX)
		if !pt.HFlip {
			attr ^= 1 << 11
		}
		if pt.VFlip {
			attr ^= 1 << 12
		}
		if scr.SpriteCount() >= maxSAT || !scr.AddSpriteRaw(x+dx, y+int16(pt.DY), sizeBits, attr) {
			r.satCursor = scr.SpriteCount()
			return
		}
		r.satCursor = scr.SpriteCount()
	}
}

// DrawFlip emits all hardware SAT entries for frameID at top-left (x, y) with HFlip and VFlip.
func (r *Renderer) DrawFlip(scr *chibiten.Screen, frameID uint16, x, y int16, hFlip, vFlip bool) {
	if !vFlip {
		r.Draw(scr, frameID, x, y, hFlip)
		return
	}
	frames := r.sheet.Frames
	if scr == nil || int(frameID) >= len(frames) {
		return
	}
	m := &frames[frameID]
	parts := r.sheet.Parts
	start := m.PartOff
	end := start + uint16(m.PartCnt)
	mw := int16(m.WidthPx)
	mh := int16(m.HeightPx)
	maxSAT := r.maxSAT
	for pi := start; pi < end; pi++ {
		if scr.SpriteCount() >= maxSAT {
			r.satCursor = scr.SpriteCount()
			return
		}
		pt := &parts[pi]
		tid := pt.TileID
		var attr uint16
		var sizeBits uint8
		var wPx, hPx int16
		if int(tid) < MaxCachedSprites {
			attr = r.sprAttr[tid]
			if attr == 0 {
				var ok bool
				attr, ok = r.AllocTile(scr, tid)
				if !ok {
					continue
				}
			} else {
				r.slotUsed[r.sprSlot[tid]] = true
			}
			sizeBits = r.sprSize[tid]
			wPx = r.sprWidthPx[tid]
			hPx = r.sprHeightPx[tid]
		} else {
			var ok bool
			attr, ok = r.AllocTile(scr, tid)
			if !ok {
				continue
			}
			sizeBits, wPx, hPx = r.tileGeom(tid)
		}
		dx := int16(pt.DX)
		if hFlip {
			dx = mw - wPx - int16(pt.DX)
		}
		dy := mh - hPx - int16(pt.DY)
		if pt.HFlip != hFlip {
			attr ^= 1 << 11
		}
		if pt.VFlip != vFlip {
			attr ^= 1 << 12
		}
		if scr.SpriteCount() >= maxSAT || !scr.AddSpriteRaw(x+dx, y+dy, sizeBits, attr) {
			r.satCursor = scr.SpriteCount()
			return
		}
		r.satCursor = scr.SpriteCount()
	}
}

// DrawAnchored draws frameID anchored at bottom-center (cx, feetY).
func (r *Renderer) DrawAnchored(scr *chibiten.Screen, frameID uint16, cx, feetY int16, hFlip bool) {
	if int(frameID) >= len(r.sheet.Frames) {
		return
	}
	m := &r.sheet.Frames[frameID]
	r.Draw(scr, frameID, cx-int16(m.WidthPx)/2, feetY-int16(m.HeightPx), hFlip)
}
