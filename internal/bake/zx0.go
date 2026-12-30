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

package bake

import (
	"errors"
	"fmt"
	"math"
)

const zx0MaxOffset = 0x7F80 // 32640 bytes, matching salvador/format.h

type zx0OpKind uint8

const (
	zx0OpSentinel zx0OpKind = iota
	zx0OpLiteral
	zx0OpRepMatch
	zx0OpNewMatch
)

type zx0Block struct {
	kind   zx0OpKind
	bits   int
	index  int
	offset int
	length int
	chain  *zx0Block
}

// eliasCost returns the number of bits needed to encode val >= 1 in Elias gamma.
func eliasCost(val int) int {
	bits := 1
	for val > 1 {
		bits += 2
		val >>= 1
	}
	return bits
}

func zx0OffsetCost(offset int) int {
	if offset <= 128 {
		return 8
	}
	return 7 + eliasCost(((offset-1)>>7)+1)
}

// CompressZX0 compresses input using standard ZX0 (v2 inverted offset coding),
// matching tools/salvador (default modern mode) and zx0_unpack in src/md/comp.s.
func CompressZX0(input []byte) ([]byte, error) {
	if len(input) == 0 {
		return nil, errors.New("zx0: input is empty")
	}

	n := len(input)
	maxOff := n - 1
	if maxOff < 1 {
		maxOff = 1
	}
	if maxOff > zx0MaxOffset {
		maxOff = zx0MaxOffset
	}

	lastLiteral := make([]*zx0Block, maxOff+1)
	lastMatch := make([]*zx0Block, maxOff+1)
	optimal := make([]*zx0Block, n)
	matchLen := make([]int, maxOff+1)
	bestLen := make([]int, n+1)
	if n > 2 {
		bestLen[2] = 2
	}

	lastMatch[1] = &zx0Block{kind: zx0OpSentinel, bits: -1, index: -1, offset: 1}

	// Track active offsets (those with a non-nil lastMatch, lastLiteral, or matchLen > 0)
	// plus a 2-byte hash chain to discover new length >= 2 matches without an O(N^2) scan.
	inActive := make([]bool, maxOff+1)
	active := make([]int, 0, 256)
	addActive := func(off int) {
		if !inActive[off] {
			inActive[off] = true
			active = append(active, off)
		}
	}
	addActive(1)

	var head [65536]int
	for i := range head {
		head[i] = -1
	}
	prevPos := make([]int, n)
	for i := range prevPos {
		prevPos[i] = -1
	}

	seenStamp := make([]int, maxOff+1)
	var candOffsets []int

	for index := 0; index < n; index++ {
		bestLenSize := 2
		candOffsets = candOffsets[:0]

		// 1. All currently active offsets.
		for _, off := range active {
			seenStamp[off] = index + 1
			candOffsets = append(candOffsets, off)
		}

		// 2. Discover new length >= 2 match offsets via 2-byte hash of (input[index-1], input[index]).
		if index >= 1 {
			h := (uint16(input[index-1]) << 8) | uint16(input[index])
			// Walk recent positions matching this 2-byte pair (cap at 64 probes for speed).
			probes := 0
			for p := head[h]; p >= 1 && probes < 64; p = prevPos[p] {
				off := index - p
				if off > maxOff {
					break
				}
				if seenStamp[off] != index+1 {
					seenStamp[off] = index + 1
					candOffsets = append(candOffsets, off)
					addActive(off)
				}
				probes++
			}
			prevPos[index] = head[h]
			head[h] = index
		}

		nextActive := active[:0]
		for _, offset := range candOffsets {
			if offset <= index && input[index] == input[index-offset] {
				if lastLiteral[offset] != nil {
					length := index - lastLiteral[offset].index
					bits := lastLiteral[offset].bits + 1 + eliasCost(length)
					blk := &zx0Block{
						kind:   zx0OpRepMatch,
						bits:   bits,
						index:  index,
						offset: offset,
						length: length,
						chain:  lastLiteral[offset],
					}
					lastMatch[offset] = blk
					if optimal[index] == nil || optimal[index].bits > bits {
						optimal[index] = blk
					}
				}

				// If this offset was freshly discovered via 2-byte hash (matchLen was 0 and
				// offset > 1), verify its actual match length backward up to index or set >= 2.
				if matchLen[offset] == 0 && index-1 >= offset && input[index-1] == input[index-1-offset] {
					matchLen[offset] = 2
				} else {
					matchLen[offset]++
				}

				if matchLen[offset] > 1 {
					if bestLenSize < matchLen[offset] {
						bits := optimal[index-bestLen[bestLenSize]].bits + eliasCost(bestLen[bestLenSize]-1)
						for bestLenSize < matchLen[offset] {
							bestLenSize++
							bits2 := optimal[index-bestLenSize].bits + eliasCost(bestLenSize-1)
							if bits2 <= bits {
								bestLen[bestLenSize] = bestLenSize
								bits = bits2
							} else {
								bestLen[bestLenSize] = bestLen[bestLenSize-1]
							}
						}
					}
					length := bestLen[matchLen[offset]]
					var prev *zx0Block
					bits := 0
					if index >= length {
						prev = optimal[index-length]
						bits = prev.bits
					}
					bits += 1 + zx0OffsetCost(offset) + eliasCost(length-1)
					if lastMatch[offset] == nil || lastMatch[offset].index != index || lastMatch[offset].bits > bits {
						blk := &zx0Block{
							kind:   zx0OpNewMatch,
							bits:   bits,
							index:  index,
							offset: offset,
							length: length,
							chain:  prev,
						}
						lastMatch[offset] = blk
						if optimal[index] == nil || optimal[index].bits > bits {
							optimal[index] = blk
						}
					}
				}
			} else {
				matchLen[offset] = 0
				if lastMatch[offset] != nil {
					length := index - lastMatch[offset].index
					bits := lastMatch[offset].bits + 1 + (length << 3) + eliasCost(length)
					blk := &zx0Block{
						kind:   zx0OpLiteral,
						bits:   bits,
						index:  index,
						offset: offset,
						length: length,
						chain:  lastMatch[offset],
					}
					lastLiteral[offset] = blk
					if optimal[index] == nil || optimal[index].bits > bits {
						optimal[index] = blk
					}
				}
			}

			// Prune dead offsets whose literal run is already worse than optimal[index] + overhead
			// unless they have an active matchLen > 0 or are offset == 1.
			keep := offset == 1 || matchLen[offset] > 0 ||
				(lastMatch[offset] != nil && optimal[index] != nil && lastMatch[offset].bits+(index-lastMatch[offset].index)*8 <= optimal[index].bits+24) ||
				(lastLiteral[offset] != nil && optimal[index] != nil && lastLiteral[offset].bits <= optimal[index].bits+24)
			if keep {
				nextActive = append(nextActive, offset)
			} else {
				inActive[offset] = false
				lastMatch[offset] = nil
				lastLiteral[offset] = nil
			}
		}
		active = nextActive
	}

	var ops []*zx0Block
	for cur := optimal[n-1]; cur != nil && cur.kind != zx0OpSentinel; cur = cur.chain {
		ops = append(ops, cur)
	}
	for l, r := 0, len(ops)-1; l < r; l, r = l+1, r-1 {
		ops[l], ops[r] = ops[r], ops[l]
	}

	w := newZX0Writer()
	pos := 0
	for i, op := range ops {
		switch op.kind {
		case zx0OpLiteral:
			if i > 0 {
				w.writeBit(0)
			}
			w.writeElias(op.length, false)
			for j := 0; j < op.length; j++ {
				w.writeByte(input[pos+j])
			}
			pos += op.length
		case zx0OpRepMatch:
			w.writeBit(0)
			w.writeElias(op.length, false)
			pos += op.length
		case zx0OpNewMatch:
			w.writeBit(1)
			w.writeElias(((op.offset-1)>>7)+1, true)
			low := byte((255 - ((op.offset - 1) & 0x7F)) << 1)
			if op.length == 2 {
				low |= 1
				w.writeByte(low)
			} else {
				w.writeByte(low)
				w.writeSplitElias(op.length - 1)
			}
			pos += op.length
		default:
			return nil, fmt.Errorf("zx0: unexpected op kind %d", op.kind)
		}
	}
	if pos != n {
		return nil, fmt.Errorf("zx0: internal error: encoded %d bytes, expected %d", pos, n)
	}

	// End of data marker: match-with-offset bit (1) + inverted Elias(256).
	w.writeBit(1)
	w.writeElias(256, true)
	return w.out, nil
}

type zx0Writer struct {
	out      []byte
	bitPos   int
	bitShift int
}

func newZX0Writer() *zx0Writer {
	return &zx0Writer{bitShift: -1}
}

func (w *zx0Writer) writeBit(b int) {
	if w.bitShift == -1 {
		w.bitPos = len(w.out)
		w.out = append(w.out, 0)
		w.bitShift = 7
	}
	if b != 0 {
		w.out[w.bitPos] |= 1 << w.bitShift
	}
	w.bitShift--
}

func (w *zx0Writer) writeByte(b byte) {
	w.out = append(w.out, b)
}

func (w *zx0Writer) writeElias(val int, inverted bool) {
	msb := 1
	for msb<<1 <= val {
		msb <<= 1
	}
	for mask := msb >> 1; mask > 0; mask >>= 1 {
		w.writeBit(0)
		bit := 0
		if val&mask != 0 {
			bit = 1
		}
		if inverted {
			bit ^= 1
		}
		w.writeBit(bit)
	}
	w.writeBit(1)
}

func (w *zx0Writer) writeSplitElias(val int) {
	msb := 1
	for msb<<1 <= val {
		msb <<= 1
	}
	mask := msb >> 1
	bit := 0
	if val&mask != 0 {
		bit = 1
	}
	w.writeBit(bit)
	for mask >>= 1; mask > 0; mask >>= 1 {
		w.writeBit(0)
		if val&mask != 0 {
			w.writeBit(1)
		} else {
			w.writeBit(0)
		}
	}
	w.writeBit(1)
}

// DecompressZX0 decompresses a standard ZX0 (v2 inverted) stream, matching
// zx0_unpack in src/md/comp.s 100%.
func DecompressZX0(src []byte) ([]byte, error) {
	if len(src) == 0 {
		return nil, errors.New("zx0: empty compressed stream")
	}

	r := &zx0Reader{src: src}
	var dst []byte
	lastOffset := 1

	readLiterals := func() error {
		length, err := r.readElias(false)
		if err != nil {
			return err
		}
		if length <= 0 || length > len(r.src)-r.pos {
			return fmt.Errorf("zx0: truncated literals (need %d, have %d)", length, len(r.src)-r.pos)
		}
		dst = append(dst, r.src[r.pos:r.pos+length]...)
		r.pos += length
		return nil
	}

	copyMatch := func(offset, length int) error {
		if offset <= 0 || offset > len(dst) {
			return fmt.Errorf("zx0: invalid match offset %d at output len %d", offset, len(dst))
		}
		if length <= 0 {
			return fmt.Errorf("zx0: invalid match length %d", length)
		}
		for i := 0; i < length; i++ {
			dst = append(dst, dst[len(dst)-offset])
		}
		return nil
	}

	readOffsetMatch := func() (done bool, err error) {
		msb, err := r.readElias(true)
		if err != nil {
			return false, err
		}
		if msb == 256 {
			return true, nil
		}
		if msb <= 0 || msb > (math.MaxInt32>>7) {
			return false, fmt.Errorf("zx0: invalid match offset msb %d", msb)
		}
		if r.pos >= len(r.src) {
			return false, errors.New("zx0: truncated match offset low byte")
		}
		low := int(r.src[r.pos])
		r.pos++
		lastOffset = ((msb - 1) << 7) | (127 - (low >> 1)) + 1

		length := 2
		if low&1 == 0 {
			v, err := r.readEliasPrefix()
			if err != nil {
				return false, err
			}
			if v >= math.MaxInt32 {
				return false, errors.New("zx0: match length overflow")
			}
			length = v + 1
		}
		return false, copyMatch(lastOffset, length)
	}

	// First block is always literals.
	if err := readLiterals(); err != nil {
		return nil, err
	}

	for {
		bit, err := r.readBit()
		if err != nil {
			return nil, err
		}
		if bit == 0 {
			length, err := r.readElias(false)
			if err != nil {
				return nil, err
			}
			if err := copyMatch(lastOffset, length); err != nil {
				return nil, err
			}
		} else {
			done, err := readOffsetMatch()
			if err != nil {
				return nil, err
			}
			if done {
				return dst, nil
			}
		}

		for {
			nextBit, err := r.readBit()
			if err != nil {
				return nil, err
			}
			if nextBit == 0 {
				if err := readLiterals(); err != nil {
					return nil, err
				}
				break
			}
			done, err := readOffsetMatch()
			if err != nil {
				return nil, err
			}
			if done {
				return dst, nil
			}
		}
	}
}

type zx0Reader struct {
	src      []byte
	pos      int
	bitQueue byte
	bitsLeft int
}

func (r *zx0Reader) readBit() (int, error) {
	if r.bitsLeft == 0 {
		if r.pos >= len(r.src) {
			return 0, errors.New("zx0: unexpected end of bitstream")
		}
		r.bitQueue = r.src[r.pos]
		r.pos++
		r.bitsLeft = 8
	}
	bit := int(r.bitQueue >> 7)
	r.bitQueue <<= 1
	r.bitsLeft--
	return bit, nil
}

func (r *zx0Reader) readElias(inverted bool) (int, error) {
	val := 1
	for {
		ctrl, err := r.readBit()
		if err != nil {
			return 0, err
		}
		if ctrl == 1 {
			return val, nil
		}
		data, err := r.readBit()
		if err != nil {
			return 0, err
		}
		if inverted {
			data ^= 1
		}
		if val > (math.MaxInt32-1)>>1 {
			return 0, errors.New("zx0: elias gamma value overflow")
		}
		val = (val << 1) | data
	}
}

func (r *zx0Reader) readEliasPrefix() (int, error) {
	val := 1
	data, err := r.readBit()
	if err != nil {
		return 0, err
	}
	val = (val << 1) | data
	for {
		ctrl, err := r.readBit()
		if err != nil {
			return 0, err
		}
		if ctrl == 1 {
			return val, nil
		}
		data, err := r.readBit()
		if err != nil {
			return 0, err
		}
		if val > (math.MaxInt32-1)>>1 {
			return 0, errors.New("zx0: elias gamma value overflow")
		}
		val = (val << 1) | data
	}
}
