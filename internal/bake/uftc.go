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
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	uftcTileSize  = 32
	uftcBlockSize = 8
)

var (
	// ErrUFTCEmpty is returned when compressing an empty tile buffer.
	ErrUFTCEmpty = errors.New("uftc: input must contain at least one 32-byte tile")
	// ErrUFTCSize is returned when input length is not a multiple of 32 bytes.
	ErrUFTCSize = errors.New("uftc: input size must be a multiple of 32 bytes")
	// ErrUFTCDictTooBig is returned when the 4x4 block dictionary exceeds 16-bit offsets.
	ErrUFTCDictTooBig = errors.New("uftc: dictionary exceeds 65534 bytes")
)

// extractUFTCTileBlocks splits a 32-byte 8x8 4bpp tile into its four 4x4 sub-blocks
// in the exact order expected by uftc_unpack in src/md/comp.s:
// top-left, top-right, bottom-left, bottom-right.
func extractUFTCTileBlocks(tile []byte) [4][8]byte {
	var blocks [4][8]byte
	// Top-left (rows 0..3, cols 0..3) and top-right (rows 0..3, cols 4..7).
	for r := 0; r < 4; r++ {
		rowOff := r * 4
		blocks[0][r*2+0] = tile[rowOff+0]
		blocks[0][r*2+1] = tile[rowOff+1]
		blocks[1][r*2+0] = tile[rowOff+2]
		blocks[1][r*2+1] = tile[rowOff+3]
	}
	// Bottom-left (rows 4..7, cols 0..3) and bottom-right (rows 4..7, cols 4..7).
	for r := 0; r < 4; r++ {
		rowOff := 16 + r*4
		blocks[2][r*2+0] = tile[rowOff+0]
		blocks[2][r*2+1] = tile[rowOff+1]
		blocks[3][r*2+0] = tile[rowOff+2]
		blocks[3][r*2+1] = tile[rowOff+3]
	}
	return blocks
}

// CompressUFTC compresses raw 4bpp 8x8 tile data (32 bytes per tile) into UFTC format
// matching tools/uftc/compress.c and uftc_unpack in src/md/comp.s.
// If uftc15 is true, the dictionary size is capped below 0x8000 bytes (UFTC15);
// otherwise it is capped below 0x10000 bytes (UFTC16).
func CompressUFTC(raw []byte, uftc15 bool) ([]byte, error) {
	if len(raw) == 0 {
		return nil, ErrUFTCEmpty
	}
	if len(raw)%uftcTileSize != 0 {
		return nil, fmt.Errorf("%w: got %d bytes", ErrUFTCSize, len(raw))
	}

	numTiles := len(raw) / uftcTileSize
	dict := make([]byte, 0, 4096)
	// Map 8-byte blocks at 2-byte aligned offsets to their earliest dictionary byte offset,
	// matching putblock's 2-byte sliding search in tools/uftc/compress.c.
	index := make(map[[8]byte]uint16, 1024)
	tileRefs := make([]byte, numTiles*8)

	limit := 0x10000
	if uftc15 {
		limit = 0x8000
	}

	for t := 0; t < numTiles; t++ {
		blocks := extractUFTCTileBlocks(raw[t*uftcTileSize : (t+1)*uftcTileSize])
		for b := 0; b < 4; b++ {
			blk := blocks[b]
			off, ok := index[blk]
			if !ok {
				if len(dict)+uftcBlockSize >= limit {
					if uftc15 {
						return nil, fmt.Errorf("uftc: dictionary size %d exceeds UFTC15 limit", len(dict)+uftcBlockSize)
					}
					return nil, ErrUFTCDictTooBig
				}
				oldLen := len(dict)
				dict = append(dict, blk[:]...)
				off = uint16(oldLen)
				// Register all newly completed 2-byte-aligned 8-byte windows.
				start := oldLen - 6
				if start < 0 {
					start = 0
				}
				for p := start; p <= oldLen; p += 2 {
					var win [8]byte
					copy(win[:], dict[p:p+8])
					if _, exists := index[win]; !exists {
						index[win] = uint16(p)
					}
				}
			}
			binary.BigEndian.PutUint16(tileRefs[t*8+b*2:], off)
		}
	}

	out := make([]byte, 2+len(dict)+len(tileRefs))
	binary.BigEndian.PutUint16(out[0:2], uint16(len(dict)))
	copy(out[2:], dict)
	copy(out[2+len(dict):], tileRefs)
	return out, nil
}

// DecompressUFTC decompresses numTiles tiles starting at startTile from a UFTC stream,
// matching uftc_unpack in src/md/comp.s. If numTiles < 0, all remaining tiles from startTile are unpacked.
func DecompressUFTC(data []byte, startTile, numTiles int) ([]byte, error) {
	if len(data) < 2 {
		return nil, errors.New("uftc: stream too short for header")
	}
	dictSize := int(binary.BigEndian.Uint16(data[0:2]))
	if dictSize < uftcBlockSize || dictSize%2 != 0 {
		return nil, fmt.Errorf("uftc: invalid dictionary size %d", dictSize)
	}
	if len(data) < 2+dictSize {
		return nil, fmt.Errorf("uftc: truncated dictionary (need %d, have %d)", 2+dictSize, len(data))
	}
	dict := data[2 : 2+dictSize]
	stream := data[2+dictSize:]
	if len(stream)%8 != 0 {
		return nil, fmt.Errorf("uftc: tile stream length %d is not a multiple of 8", len(stream))
	}
	totalTiles := len(stream) / 8
	if startTile < 0 || startTile > totalTiles {
		return nil, fmt.Errorf("uftc: start tile %d out of range [0, %d]", startTile, totalTiles)
	}
	if numTiles < 0 {
		numTiles = totalTiles - startTile
	}
	if startTile+numTiles > totalTiles {
		return nil, fmt.Errorf("uftc: requested tiles [%d..%d) exceed total %d", startTile, startTile+numTiles, totalTiles)
	}

	out := make([]byte, numTiles*uftcTileSize)
	for i := 0; i < numTiles; i++ {
		ref := stream[(startTile+i)*8:]
		var pos [4]int
		for b := 0; b < 4; b++ {
			off := int(binary.BigEndian.Uint16(ref[b*2:]))
			if off%2 != 0 || off+uftcBlockSize > dictSize {
				return nil, fmt.Errorf("uftc: block offset %d out of bounds (dictSize=%d)", off, dictSize)
			}
			pos[b] = off
		}
		dst := out[i*uftcTileSize:]
		for r := 0; r < 4; r++ {
			dst[r*4+0] = dict[pos[0]+r*2+0]
			dst[r*4+1] = dict[pos[0]+r*2+1]
			dst[r*4+2] = dict[pos[1]+r*2+0]
			dst[r*4+3] = dict[pos[1]+r*2+1]
			dst[16+r*4+0] = dict[pos[2]+r*2+0]
			dst[16+r*4+1] = dict[pos[2]+r*2+1]
			dst[16+r*4+2] = dict[pos[3]+r*2+0]
			dst[16+r*4+3] = dict[pos[3]+r*2+1]
		}
	}
	return out, nil
}
