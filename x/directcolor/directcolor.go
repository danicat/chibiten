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

package directcolor

const (
	// Width is the visible horizontal Direct Color CRAM DMA resolution in 2-pixel H40 slots.
	Width = 160

	// StrideWords is the exact number of 16-bit CRAM DMA words consumed per scanline by the
	// YM7101 VDP in H40 mode during forced blanking (Reg 1 = 0x34): 210 H40 slots per line
	// minus 6 DRAM refresh slots x 2 fast-DMA fetch stalls per refresh = 198 words/line.
	StrideWords = 198

	// StrideBytes is the byte stride of one Direct Color DMA scanline (StrideWords * 2 = 396).
	StrideBytes = StrideWords * 2

	// VisibleOffsetWords is the leading word offset within each StrideWords (198-word) row
	// where the Width (160) visible active-display pixels begin (bytes 32..351).
	// Words [0..15] pad leading HBlank/left border and words [176..197] pad trailing right
	// border/HBlank so multi-line CRAM DMA stays locked with zero horizontal skew.
	VisibleOffsetWords = 16

	// HBlankWords is the total number of non-active border/HBlank DMA words per scanline
	// (StrideWords - Width = 38: 16 leading + 22 trailing).
	HBlankWords = StrideWords - Width

	// MaxLines is the maximum number of NTSC active scanlines (0..223).
	MaxLines = 224

	// WordRAMBase is the Mega Drive 68000 bus base address of Sega CD Word RAM (2M or 1M).
	WordRAMBase uint32 = 0x200000

	// WordRAM1MMainBase is the Main-68K bus base address of the assigned 128 KB 1M Word RAM bank.
	WordRAM1MMainBase uint32 = 0x200000

	// WordRAM1MSubBase is the Sub-68K bus base address of the opposite 128 KB 1M Word RAM bank.
	WordRAM1MSubBase uint32 = 0x0C0000

	// WordRAM1MSize is the size in bytes of one Sega CD 1M Word RAM bank (128 KB).
	WordRAM1MSize uint32 = 0x20000

	// WordRAM2MSize is the total size in bytes of Sega CD Word RAM in 2M mode (256 KB).
	WordRAM2MSize uint32 = 0x40000
)

// StaticError is a zero-allocation constant error value compatible with Strict Hardware Go.
type StaticError string

// Error returns the static error message.
func (e StaticError) Error() string { return string(e) }

const (
	// ErrInvalidConfig is returned when Config specifies an empty or out-of-range scanline band.
	ErrInvalidConfig StaticError = "directcolor: invalid config (LineCount must be > 0 and StartLine+LineCount <= 224)"

	// ErrInvalidSurface is returned when a nil or undersized Surface is passed to PresentDMA.
	ErrInvalidSurface StaticError = "directcolor: invalid surface"

	// ErrInvalidAddress is returned when a DMA source address is zero, odd-aligned, or unmapped on desktop.
	ErrInvalidAddress StaticError = "directcolor: DMA source address must be non-zero, even-aligned, and mapped"
)

// Config controls where and how a Direct Color CRAM DMA band is presented.
type Config struct {
	// StartLine is the first active scanline (0..223) where Direct Color DMA begins.
	StartLine uint8

	// LineCount is the number of scanlines to drive via CRAM DMA (1..224).
	// StartLine + LineCount must be <= MaxLines (224).
	LineCount uint8

	// BackdropRGB333 is the 9-bit Mega Drive BGR333 word written back to CRAM[0]
	// immediately after DMA completes, before re-enabling normal VDP display.
	BackdropRGB333 uint16

	// CompensateRefresh indicates that the source scanlines have been remapped with
	// CompensateScanline or (*Surface).CompensateRefresh for YM7101 H40 DRAM refresh slots.
	// On Desktop/Headless builds, true replays each scanline through MapX so preview output
	// matches real YM7101 silicon; false displays logical columns 0..159 directly.
	CompensateRefresh bool
}

// Validate checks that c defines a non-empty scanline band within [0, MaxLines).
func (c Config) Validate() error {
	if c.LineCount == 0 || uint16(c.StartLine)+uint16(c.LineCount) > MaxLines {
		return ErrInvalidConfig
	}
	return nil
}

// PackRGB333 packs 3-bit red, green, and blue channels (0..7, clamped) into a
// Mega Drive CRAM word in 0x0BGR layout: (b<<9) | (g<<5) | (r<<1).
func PackRGB333(r, g, b uint8) uint16 {
	if r > 7 {
		r = 7
	}
	if g > 7 {
		g = 7
	}
	if b > 7 {
		b = 7
	}
	return (uint16(b) << 9) | (uint16(g) << 5) | (uint16(r) << 1)
}

// UnpackRGB333 extracts 3-bit red, green, and blue channels (0..7) from a
// Mega Drive 0x0BGR CRAM color word.
func UnpackRGB333(c uint16) (r, g, b uint8) {
	r = uint8((c >> 1) & 0x07)
	g = uint8((c >> 5) & 0x07)
	b = uint8((c >> 9) & 0x07)
	return r, g, b
}

// adjustWordRAMDMASCD applies Sega CD Word RAM +2 B (+1 word) VDP DMA pipeline latch
// compensation for transfers originating inside 2M Word RAM ($200000..$23FFFF) and guards
// against over-reading past $240000. Invoked only on chibiten_scd builds.
func adjustWordRAMDMASCD(srcAddr uint32, words uint16) (uint32, uint16, error) {
	const scdEnd = WordRAMBase + WordRAM2MSize
	if srcAddr >= WordRAMBase && srcAddr < scdEnd {
		totalBytes := uint32(words) << 1
		if totalBytes > scdEnd-srcAddr {
			return 0, 0, ErrInvalidAddress
		}
		shifted := srcAddr + 2
		if shifted+totalBytes > scdEnd {
			words = uint16((scdEnd - shifted) >> 1)
		}
		return shifted, words, nil
	}
	return srcAddr, words, nil
}
