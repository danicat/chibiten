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

package mcd

// PCMLoopSentinel is the Ricoh RF5C164 hardware Wave RAM end/loop marker byte.
const PCMLoopSentinel byte = 0xFF

// EncodePCM16ToRF5C164 converts signed 16-bit PCM samples into Sega CD Ricoh RF5C164
// 8-bit sign-magnitude format:
//   - bit 7 = 1 for non-negative samples (>= 0), 0 for negative samples (< 0)
//   - bits 6..0 = magnitude (0..127)
//   - 0xFF is clamped to 0xFE so sample payloads never trigger the hardware loop sentinel
//
// Writes min(len(src), len(dst)) bytes and returns the number of bytes written.
// Uses pure integer arithmetic compatible with Strict Hardware Go.
func EncodePCM16ToRF5C164(src []int16, dst []byte) int {
	n := len(src)
	if len(dst) < n {
		n = len(dst)
	}
	for i := 0; i < n; i++ {
		s := src[i]
		if s >= 0 {
			mag := uint8(uint16(s) >> 8)
			b := byte(0x80) | mag
			if b == PCMLoopSentinel {
				b = 0xFE
			}
			dst[i] = b
		} else {
			// Two's complement magnitude in uint16 avoids int16 overflow on -32768.
			abs := uint16(0) - uint16(s)
			mag := abs >> 8
			if mag > 0x7F {
				mag = 0x7F
			}
			dst[i] = byte(mag)
		}
	}
	return n
}

// AppendRF5C164StopPad writes RF5C164 0xFF end/loop sentinel bytes into dst and
// returns the number of bytes written.
//
// At least 1 sentinel byte is written when len(dst) > 0 (if padLen < 1, it is
// treated as 1), clamped to len(dst). Pointing a channel's LoopAddr (LS) into
// this 0xFF pad produces one-shot end-of-sample silence on both real RF5C164
// hardware and the desktop RF5C164Synth, while multi-byte padding (e.g. 16-32
// bytes) prevents high-FD frequency steps (> 0x0800) from overshooting the sentinel.
func AppendRF5C164StopPad(dst []byte, padLen int) int {
	if len(dst) == 0 {
		return 0
	}
	n := padLen
	if n < 1 {
		n = 1
	}
	if n > len(dst) {
		n = len(dst)
	}
	for i := 0; i < n; i++ {
		dst[i] = PCMLoopSentinel
	}
	return n
}
