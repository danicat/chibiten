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

package compress

type zx0ByteReader struct {
	in       []byte
	pos      int
	bitQueue uint8
	bitsLeft uint8
}

func (r *zx0ByteReader) readBit() uint8 {
	if r.bitsLeft == 0 {
		if r.pos >= len(r.in) {
			panic("comp/zx0: unexpected end of bitstream")
		}
		r.bitQueue = r.in[r.pos]
		r.pos++
		r.bitsLeft = 8
	}
	b := r.bitQueue >> 7
	r.bitQueue <<= 1
	r.bitsLeft--
	return b
}

func (r *zx0ByteReader) readElias(inverted bool) int {
	val := 1
	for {
		if r.readBit() != 0 {
			return val
		}
		data := int(r.readBit())
		if inverted {
			data ^= 1
		}
		val = (val << 1) | data
		if val > 0x1000000 {
			panic("comp/zx0: elias length overflow")
		}
	}
}

func (r *zx0ByteReader) readEliasPrefix() int {
	val := 1
	data := int(r.readBit())
	val = (val << 1) | data
	for {
		if r.readBit() != 0 {
			return val
		}
		data = int(r.readBit())
		val = (val << 1) | data
		if val > 0x1000000 {
			panic("comp/zx0: elias length overflow")
		}
	}
}

type zx0StringReader struct {
	in       string
	pos      int
	bitQueue uint8
	bitsLeft uint8
}

func (r *zx0StringReader) readBit() uint8 {
	if r.bitsLeft == 0 {
		if r.pos >= len(r.in) {
			panic("comp/zx0: unexpected end of bitstream")
		}
		r.bitQueue = r.in[r.pos]
		r.pos++
		r.bitsLeft = 8
	}
	b := r.bitQueue >> 7
	r.bitQueue <<= 1
	r.bitsLeft--
	return b
}

func (r *zx0StringReader) readElias(inverted bool) int {
	val := 1
	for {
		if r.readBit() != 0 {
			return val
		}
		data := int(r.readBit())
		if inverted {
			data ^= 1
		}
		val = (val << 1) | data
		if val > 0x1000000 {
			panic("comp/zx0: elias length overflow")
		}
	}
}

func (r *zx0StringReader) readEliasPrefix() int {
	val := 1
	data := int(r.readBit())
	val = (val << 1) | data
	for {
		if r.readBit() != 0 {
			return val
		}
		data = int(r.readBit())
		val = (val << 1) | data
		if val > 0x1000000 {
			panic("comp/zx0: elias length overflow")
		}
	}
}

func zx0CopyMatch(out []byte, outPos, offset, length int) int {
	if offset <= 0 || offset > outPos {
		panic("comp/zx0: invalid match offset")
	}
	if outPos+length > len(out) {
		panic("comp/zx0: output buffer overflow")
	}
	for i := 0; i < length; i++ {
		out[outPos] = out[outPos-offset]
		outPos++
	}
	return outPos
}

// ZX0Unpack decompresses a standard ZX0 v2 inverted-offset stream from in into out
// with zero heap allocation.
// It returns the number of decompressed bytes written to out.
func ZX0Unpack(in []byte, out []byte) int {
	if len(in) == 0 {
		panic("comp/zx0: empty compressed stream")
	}
	r := zx0ByteReader{in: in}
	outPos := 0
	lastOffset := 1

	for {
		// Copy literals block.
		litLen := r.readElias(false)
		if r.pos+litLen > len(r.in) {
			panic("comp/zx0: truncated literals")
		}
		if outPos+litLen > len(out) {
			panic("comp/zx0: output buffer overflow")
		}
		for i := 0; i < litLen; i++ {
			out[outPos] = r.in[r.pos]
			outPos++
			r.pos++
		}

		// Check next block: rep-match (0) or new-offset match (1).
		if r.readBit() == 0 {
			repLen := r.readElias(false)
			outPos = zx0CopyMatch(out, outPos, lastOffset, repLen)
		} else {
			msb := r.readElias(true)
			if msb == 256 {
				return outPos
			}
			if r.pos >= len(r.in) {
				panic("comp/zx0: truncated match offset low byte")
			}
			low := int(r.in[r.pos])
			r.pos++
			lastOffset = ((msb - 1) << 7) | (127 - (low >> 1)) + 1
			length := 2
			if (low & 1) == 0 {
				length = r.readEliasPrefix() + 1
			}
			outPos = zx0CopyMatch(out, outPos, lastOffset, length)
		}

		// Loop over consecutive new-offset matches until next literal block or EOD.
		for r.readBit() != 0 {
			msb := r.readElias(true)
			if msb == 256 {
				return outPos
			}
			if r.pos >= len(r.in) {
				panic("comp/zx0: truncated match offset low byte")
			}
			low := int(r.in[r.pos])
			r.pos++
			lastOffset = ((msb - 1) << 7) | (127 - (low >> 1)) + 1
			length := 2
			if (low & 1) == 0 {
				length = r.readEliasPrefix() + 1
			}
			outPos = zx0CopyMatch(out, outPos, lastOffset, length)
		}
	}
}

// ZX0UnpackString decompresses a standard ZX0 v2 inverted-offset stream from ROM-resident
// string in into out with zero heap allocation, returning the decompressed byte length.
func ZX0UnpackString(in string, out []byte) int {
	if len(in) == 0 {
		panic("comp/zx0: empty compressed stream")
	}
	r := zx0StringReader{in: in}
	outPos := 0
	lastOffset := 1

	for {
		litLen := r.readElias(false)
		if r.pos+litLen > len(r.in) {
			panic("comp/zx0: truncated literals")
		}
		if outPos+litLen > len(out) {
			panic("comp/zx0: output buffer overflow")
		}
		for i := 0; i < litLen; i++ {
			out[outPos] = r.in[r.pos]
			outPos++
			r.pos++
		}

		if r.readBit() == 0 {
			repLen := r.readElias(false)
			outPos = zx0CopyMatch(out, outPos, lastOffset, repLen)
		} else {
			msb := r.readElias(true)
			if msb == 256 {
				return outPos
			}
			if r.pos >= len(r.in) {
				panic("comp/zx0: truncated match offset low byte")
			}
			low := int(r.in[r.pos])
			r.pos++
			lastOffset = ((msb - 1) << 7) | (127 - (low >> 1)) + 1
			length := 2
			if (low & 1) == 0 {
				length = r.readEliasPrefix() + 1
			}
			outPos = zx0CopyMatch(out, outPos, lastOffset, length)
		}

		for r.readBit() != 0 {
			msb := r.readElias(true)
			if msb == 256 {
				return outPos
			}
			if r.pos >= len(r.in) {
				panic("comp/zx0: truncated match offset low byte")
			}
			low := int(r.in[r.pos])
			r.pos++
			lastOffset = ((msb - 1) << 7) | (127 - (low >> 1)) + 1
			length := 2
			if (low & 1) == 0 {
				length = r.readEliasPrefix() + 1
			}
			outPos = zx0CopyMatch(out, outPos, lastOffset, length)
		}
	}
}
