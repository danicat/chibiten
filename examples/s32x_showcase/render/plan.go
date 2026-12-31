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

package render

import "github.com/danicat/chibiten/s32x"

// ShowcasePlan declares the deterministic 256 KB SDRAM MemoryPlan shared across
// Desktop, Main-68K, Master SH-2, and Slave SH-2 builds of the 32X showcase.
var ShowcasePlan = s32x.MemoryPlan{
	MasterDataBytes:   4096,
	MasterBSSBytes:    24576,
	MasterStackBytes:  4096,
	SlaveDataBytes:    4096,
	SlaveBSSBytes:     24576,
	SlaveStackBytes:   4096,
	ExtraMailboxBytes: 256,
	DMARingBytes:      512,
}

// FrameState is the flat cross-CPU value struct exchanged between Main-68K,
// Master SH-2, and Slave SH-2 on every frame.
type FrameState struct {
	Tick     uint32
	Act      uint16
	LocalT   uint16
	DREQWord [4]uint16
	DREQSum  uint16
	DREQOK   uint16
}

// FillDREQWords writes 4 animated 16-bit parameter words into dst to stream from
// Main-68K to Master SH-2 over the hardware DREQ FIFO (RV=0) each frame:
//   - word 0: plasma wave phase (0..63)
//   - word 1: Master SH-2 upper-band accent energy (0..31)
//   - word 2: Slave SH-2 lower-band accent energy (0..31)
//   - word 3: seam-crossing synchronized diamond X center (80..240)
func FillDREQWords(tick uint32, dst *[4]uint16) {
	t := int(tick)
	dst[0] = uint16((t * 2) & 63)
	dst[1] = uint16(16 + int(sin16[(t*3)&63]))
	dst[2] = uint16(16 + int(sin16[(t*3+32)&63]))
	dst[3] = uint16(160 + int(sin16[(t*2)&63])*4)
}

// MakeDREQWords returns 4 animated 16-bit parameter words for tick.
func MakeDREQWords(tick uint32) [4]uint16 {
	var out [4]uint16
	FillDREQWords(tick, &out)
	return out
}

// PackDREQBytes encodes 4 16-bit DREQ words into an 8-byte big-endian buffer.
func PackDREQBytes(words [4]uint16) [8]byte {
	var out [8]byte
	for i := 0; i < 4; i++ {
		out[i*2] = byte(words[i] >> 8)
		out[i*2+1] = byte(words[i])
	}
	return out
}

// UnpackDREQBytes decodes 8 big-endian bytes back into 4 16-bit DREQ words.
func UnpackDREQBytes(src []byte) ([4]uint16, uint16) {
	var words [4]uint16
	var sum uint16
	for i := 0; i < 4 && i*2+1 < len(src); i++ {
		w := (uint16(src[i*2]) << 8) | uint16(src[i*2+1])
		words[i] = w
		sum += w
	}
	return words, sum
}
