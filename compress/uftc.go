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

// UFTCTileBytes is the size in bytes of one unpacked 8x8 4bpp Mega Drive tile.
const UFTCTileBytes = 32

// UFTCTileCount returns the total number of tiles encoded in a UFTC stream.
func UFTCTileCount(in []byte) uint16 {
	if len(in) < 2 {
		panic("comp/uftc: stream too short for header")
	}
	dictSize := (uint32(in[0]) << 8) | uint32(in[1])
	if dictSize < 8 || (dictSize&1) != 0 {
		panic("comp/uftc: invalid dictionary size")
	}
	dictEnd := uint32(2) + dictSize
	if dictEnd > uint32(len(in)) {
		panic("comp/uftc: truncated dictionary")
	}
	rem := uint32(len(in)) - dictEnd
	if (rem & 7) != 0 {
		panic("comp/uftc: tile stream length not a multiple of 8")
	}
	return uint16(rem >> 3)
}

// UFTCTileCountString returns the total number of tiles encoded in a ROM-resident UFTC string.
func UFTCTileCountString(in string) uint16 {
	if len(in) < 2 {
		panic("comp/uftc: stream too short for header")
	}
	dictSize := (uint32(in[0]) << 8) | uint32(in[1])
	if dictSize < 8 || (dictSize&1) != 0 {
		panic("comp/uftc: invalid dictionary size")
	}
	dictEnd := uint32(2) + dictSize
	if dictEnd > uint32(len(in)) {
		panic("comp/uftc: truncated dictionary")
	}
	rem := uint32(len(in)) - dictEnd
	if (rem & 7) != 0 {
		panic("comp/uftc: tile stream length not a multiple of 8")
	}
	return uint16(rem >> 3)
}

// UFTCUnpack decompresses numTiles 8x8 4bpp tiles starting at startTile from UFTC
// byte slice in into out using the 4x4-pixel block dictionary UFTC format.
func UFTCUnpack(in []byte, out []byte, startTile, numTiles uint16) {
	if numTiles == 0 {
		return
	}
	if len(in) < 2 {
		panic("comp/uftc: stream too short for header")
	}
	dictSize := (uint32(in[0]) << 8) | uint32(in[1])
	if dictSize < 8 || (dictSize&1) != 0 {
		panic("comp/uftc: invalid dictionary size")
	}
	dictEnd := uint32(2) + dictSize
	if dictEnd > uint32(len(in)) {
		panic("comp/uftc: truncated dictionary")
	}
	needStream := (uint32(startTile) + uint32(numTiles)) * 8
	if dictEnd+needStream > uint32(len(in)) {
		panic("comp/uftc: tile stream truncated")
	}
	needOut := uint32(numTiles) * UFTCTileBytes
	if needOut > uint32(len(out)) {
		panic("comp/uftc: output buffer too small")
	}

	for i := uint16(0); i < numTiles; i++ {
		refOff := dictEnd + (uint32(startTile)+uint32(i))*8
		off0 := (uint32(in[refOff+0]) << 8) | uint32(in[refOff+1])
		off1 := (uint32(in[refOff+2]) << 8) | uint32(in[refOff+3])
		off2 := (uint32(in[refOff+4]) << 8) | uint32(in[refOff+5])
		off3 := (uint32(in[refOff+6]) << 8) | uint32(in[refOff+7])
		if ((off0|off1|off2|off3)&1) != 0 ||
			off0+8 > dictSize || off1+8 > dictSize ||
			off2+8 > dictSize || off3+8 > dictSize {
			panic("comp/uftc: dictionary block offset out of bounds")
		}

		d0 := uint32(2) + off0
		d1 := uint32(2) + off1
		d2 := uint32(2) + off2
		d3 := uint32(2) + off3
		dstOff := uint32(i) * UFTCTileBytes

		for r := uint32(0); r < 4; r++ {
			row := dstOff + r*4
			srcRow := r * 2
			out[row+0] = in[d0+srcRow+0]
			out[row+1] = in[d0+srcRow+1]
			out[row+2] = in[d1+srcRow+0]
			out[row+3] = in[d1+srcRow+1]
			out[row+16] = in[d2+srcRow+0]
			out[row+17] = in[d2+srcRow+1]
			out[row+18] = in[d3+srcRow+0]
			out[row+19] = in[d3+srcRow+1]
		}
	}
}

// UFTCUnpackString decompresses numTiles 8x8 4bpp tiles starting at startTile from a
// ROM-resident UFTC string in into out without allocating heap memory.
func UFTCUnpackString(in string, out []byte, startTile, numTiles uint16) {
	if numTiles == 0 {
		return
	}
	if len(in) < 2 {
		panic("comp/uftc: stream too short for header")
	}
	dictSize := (uint32(in[0]) << 8) | uint32(in[1])
	if dictSize < 8 || (dictSize&1) != 0 {
		panic("comp/uftc: invalid dictionary size")
	}
	dictEnd := uint32(2) + dictSize
	if dictEnd > uint32(len(in)) {
		panic("comp/uftc: truncated dictionary")
	}
	needStream := (uint32(startTile) + uint32(numTiles)) * 8
	if dictEnd+needStream > uint32(len(in)) {
		panic("comp/uftc: tile stream truncated")
	}
	needOut := uint32(numTiles) * UFTCTileBytes
	if needOut > uint32(len(out)) {
		panic("comp/uftc: output buffer too small")
	}

	for i := uint16(0); i < numTiles; i++ {
		refOff := dictEnd + (uint32(startTile)+uint32(i))*8
		off0 := (uint32(in[refOff+0]) << 8) | uint32(in[refOff+1])
		off1 := (uint32(in[refOff+2]) << 8) | uint32(in[refOff+3])
		off2 := (uint32(in[refOff+4]) << 8) | uint32(in[refOff+5])
		off3 := (uint32(in[refOff+6]) << 8) | uint32(in[refOff+7])
		if ((off0|off1|off2|off3)&1) != 0 ||
			off0+8 > dictSize || off1+8 > dictSize ||
			off2+8 > dictSize || off3+8 > dictSize {
			panic("comp/uftc: dictionary block offset out of bounds")
		}

		d0 := uint32(2) + off0
		d1 := uint32(2) + off1
		d2 := uint32(2) + off2
		d3 := uint32(2) + off3
		dstOff := uint32(i) * UFTCTileBytes

		for r := uint32(0); r < 4; r++ {
			row := dstOff + r*4
			srcRow := r * 2
			out[row+0] = in[d0+srcRow+0]
			out[row+1] = in[d0+srcRow+1]
			out[row+2] = in[d1+srcRow+0]
			out[row+3] = in[d1+srcRow+1]
			out[row+16] = in[d2+srcRow+0]
			out[row+17] = in[d2+srcRow+1]
			out[row+18] = in[d3+srcRow+0]
			out[row+19] = in[d3+srcRow+1]
		}
	}
}
