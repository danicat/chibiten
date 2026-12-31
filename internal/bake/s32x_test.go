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
	"go/parser"
	"go/token"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten/audio/pwm"
	"github.com/danicat/chibiten/internal/hal/m32x"
)

func writeS32XTestPNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode png %s: %v", path, err)
	}
}

func TestBakeS32XFormats(t *testing.T) {
	dir := t.TempDir()

	// 1. 16x8 packed sheet with transparent pixel at (0,0), red at (1,0), green at (2,0).
	sheetImg := image.NewNRGBA(image.Rect(0, 0, 16, 8))
	sheetImg.SetNRGBA(0, 0, color.NRGBA{0, 0, 0, 0})
	sheetImg.SetNRGBA(1, 0, color.NRGBA{255, 0, 0, 255})
	sheetImg.SetNRGBA(2, 0, color.NRGBA{0, 255, 0, 255})
	writeS32XTestPNG(t, filepath.Join(dir, "hero.png"), sheetImg)

	// 2. 4x2 direct-color bitmap with transparent (Through=1) and opaque BGR555 pixels.
	directImg := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	directImg.SetNRGBA(0, 0, color.NRGBA{0, 0, 0, 0})       // transparent -> Through=1 (0x8000)
	directImg.SetNRGBA(1, 0, color.NRGBA{255, 0, 0, 255})   // pure red -> 0x001F
	directImg.SetNRGBA(2, 0, color.NRGBA{0, 255, 0, 255})   // pure green -> 0x03E0
	directImg.SetNRGBA(3, 0, color.NRGBA{0, 0, 255, 255})   // pure blue -> 0x7C00
	writeS32XTestPNG(t, filepath.Join(dir, "logo.png"), directImg)

	// 3. 320x2 scanline RLE frame (tests >256 run splitting on row 0!).
	rleImg := image.NewNRGBA(image.Rect(0, 0, 320, 2))
	for x := 0; x < 320; x++ {
		rleImg.SetNRGBA(x, 0, color.NRGBA{255, 0, 0, 255}) // 320-pixel run -> 256 + 64
		if x < 100 {
			rleImg.SetNRGBA(x, 1, color.NRGBA{0, 255, 0, 255})
		} else {
			rleImg.SetNRGBA(x, 1, color.NRGBA{0, 0, 255, 255})
		}
	}
	writeS32XTestPNG(t, filepath.Join(dir, "poly.png"), rleImg)

	m := &Manifest{
		Package: "s32xassets",
		S32XPalettes: []S32XPaletteSpec{
			{
				Name:        "main",
				Colors:      []string{"#000000", "#FF0000", "#00FF00", "#0000FF:T"},
				ThroughZero: true,
			},
		},
		S32XPackedSheets: []S32XPackedSheetSpec{
			{
				Name:    "hero",
				Path:    "hero.png",
				Palette: "main",
				FrameW:  8,
				FrameH:  8,
			},
		},
		S32XDirectBitmaps: []S32XDirectBitmapSpec{
			{
				Name: "logo",
				Path: "logo.png",
			},
		},
		S32XRLEFrames: []S32XRLEFrameSpec{
			{
				Name:    "poly",
				Path:    "poly.png",
				Palette: "main",
			},
		},
	}

	res, err := Bake(m, dir, Options{})
	if err != nil {
		t.Fatalf("Bake 32X manifest: %v", err)
	}

	// Verify 256-color BGR555 palette.
	if len(res.Project.S32XPalettes) != 1 {
		t.Fatalf("S32XPalettes count = %d, want 1", len(res.Project.S32XPalettes))
	}
	pal := res.Project.S32XPalettes[0]
	if pal.Colors[0] != m32x.BGR555ThroughBit {
		t.Fatalf("pal[0] = 0x%04X, want 0x8000 (ThroughZero)", pal.Colors[0])
	}
	if pal.Colors[1] != 0x001F || pal.Colors[2] != 0x03E0 || pal.Colors[3] != (0x7C00|m32x.BGR555ThroughBit) {
		t.Fatalf("pal[1..3] = %04X %04X %04X, want 001F 03E0 FC00", pal.Colors[1], pal.Colors[2], pal.Colors[3])
	}

	// Verify 8-bit packed sheet.
	sh := res.Project.S32XPackedSheets[0]
	if sh.Width != 16 || sh.Height != 8 || sh.FrameCount != 2 {
		t.Fatalf("packed sheet metadata = %dx%d frames=%d, want 16x8 frames=2", sh.Width, sh.Height, sh.FrameCount)
	}
	if sh.Data[0] != 0 || sh.Data[1] != 1 || sh.Data[2] != 2 {
		t.Fatalf("packed sheet pixels[0..2] = %v, want [0 1 2]", sh.Data[:3])
	}

	// Verify 15-bit direct bitmap.
	bmp := res.Project.S32XDirectBitmaps[0]
	if bmp.Width != 4 || bmp.Height != 2 || len(bmp.Data) != 16 {
		t.Fatalf("direct bitmap = %dx%d len=%d, want 4x2 len=16", bmp.Width, bmp.Height, len(bmp.Data))
	}
	w0 := binary.BigEndian.Uint16(bmp.Data[0:2])
	w1 := binary.BigEndian.Uint16(bmp.Data[2:4])
	w2 := binary.BigEndian.Uint16(bmp.Data[4:6])
	w3 := binary.BigEndian.Uint16(bmp.Data[6:8])
	if w0 != 0x8000 || w1 != 0x001F || w2 != 0x03E0 || w3 != 0x7C00 {
		t.Fatalf("direct pixels = %04X %04X %04X %04X, want 8000 001F 03E0 7C00", w0, w1, w2, w3)
	}

	// Verify scanline RLE frame (row 0 = 256 + 64 of idx 1 -> 2 words; row 1 = 100 of idx 2 + 220 of idx 3 -> 2 words).
	fr := res.Project.S32XRLEFrames[0]
	if len(fr.LineOffsets) != 2 || fr.LineOffsets[0] != 0 || fr.LineOffsets[1] != 2 {
		t.Fatalf("RLE LineOffsets = %v, want [0 2]", fr.LineOffsets)
	}
	if len(fr.Data) != 8 {
		t.Fatalf("RLE Data len = %d, want 8", len(fr.Data))
	}
	if fr.Data[0] != 255 || fr.Data[1] != 1 || fr.Data[2] != 63 || fr.Data[3] != 1 {
		t.Fatalf("RLE row 0 = %v, want [255 1 63 1]", fr.Data[:4])
	}
	if fr.Data[4] != 99 || fr.Data[5] != 2 || fr.Data[6] != 219 || fr.Data[7] != 3 {
		t.Fatalf("RLE row 1 = %v, want [99 2 219 3]", fr.Data[4:8])
	}

	// Verify emitted Go source parses cleanly and uses zero-alloc .rodata RLE line offset accessors.
	fset := token.NewFileSet()
	if _, err := parser.ParseFile(fset, "assets_gen.go", res.GoSource, 0); err != nil {
		t.Fatalf("generated Go source failed to parse: %v", err)
	}
	src := string(res.GoSource)
	if strings.Contains(src, "make([]uint16") {
		t.Fatalf("generated Go source must not heap-allocate RLE line offsets with make([]uint16)")
	}
	for _, wantFn := range []string{"func S32XRLELineOffsetBytes(", "func S32XRLELineCount(", "func S32XRLELineOffset("} {
		if !strings.Contains(src, wantFn) {
			t.Fatalf("generated Go source missing %s", wantFn)
		}
	}
}

func TestBakeS32XRLEFrameRejectsNon320Width(t *testing.T) {
	dir := t.TempDir()
	narrowImg := image.NewNRGBA(image.Rect(0, 0, 160, 4))
	writeS32XTestPNG(t, filepath.Join(dir, "narrow.png"), narrowImg)

	m := &Manifest{
		Package: "s32xassets",
		S32XRLEFrames: []S32XRLEFrameSpec{
			{Name: "narrow", Path: "narrow.png"},
		},
	}
	if _, err := Bake(m, dir, Options{}); err == nil || !strings.Contains(err.Error(), "320") {
		t.Fatalf("expected error rejecting non-320 RLE frame width, got: %v", err)
	}
}

func TestBakeS32XDirectBitmapRejects320x224UnlessUnrestricted(t *testing.T) {
	dir := t.TempDir()
	fullImg := image.NewNRGBA(image.Rect(0, 0, 320, 224))
	writeS32XTestPNG(t, filepath.Join(dir, "too_big.png"), fullImg)

	m := &Manifest{
		Package: "s32xassets",
		S32XDirectBitmaps: []S32XDirectBitmapSpec{
			{Name: "too_big", Path: "too_big.png"},
		},
	}
	if _, err := Bake(m, dir, Options{}); err == nil || !strings.Contains(err.Error(), "128 KB") {
		t.Fatalf("expected 128 KB overflow error for 320x224 Direct Color bitmap, got: %v", err)
	}

	m.S32XDirectBitmaps[0].Unrestricted = true
	if _, err := Bake(m, dir, Options{}); err != nil {
		t.Fatalf("expected unrestricted 320x224 Direct Color bitmap to succeed, got: %v", err)
	}
}

func writeTestPCM16WAV(t *testing.T, path string, sampleRate, channels, frames int) {
	t.Helper()
	dataSize := frames * channels * 2
	buf := make([]byte, 44+dataSize)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataSize))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], uint16(channels))
	binary.LittleEndian.PutUint32(buf[24:28], uint32(sampleRate))
	binary.LittleEndian.PutUint32(buf[28:32], uint32(sampleRate*channels*2))
	binary.LittleEndian.PutUint16(buf[32:34], uint16(channels*2))
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataSize))
	for i := 0; i < frames; i++ {
		phL := 2.0 * math.Pi * 440.0 * float64(i) / float64(sampleRate)
		sL := int16(math.Sin(phL) * 24000)
		off := 44 + i*channels*2
		binary.LittleEndian.PutUint16(buf[off:off+2], uint16(sL))
		if channels == 2 {
			phR := 2.0 * math.Pi * 660.0 * float64(i) / float64(sampleRate)
			sR := int16(math.Sin(phR) * 24000)
			binary.LittleEndian.PutUint16(buf[off+2:off+4], uint16(sR))
		}
	}
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatalf("write WAV %s: %v", path, err)
	}
}

func TestBakeS32XPWMBanks11And22kHz(t *testing.T) {
	dir := t.TempDir()
	writeTestPCM16WAV(t, filepath.Join(dir, "chord.wav"), 44100, 2, 4410)
	writeTestPCM16WAV(t, filepath.Join(dir, "kick.wav"), 22050, 1, 551)

	loop0 := 10
	m := &Manifest{
		Package: "s32xassets",
		S32XPWMBanks: []S32XPWMBankSpec{
			{
				Name:       "sfx_22k",
				SampleRate: 22050,
				Channels:   2,
				Clips: []S32XPWMClipSpec{
					{Name: "chord", Path: "chord.wav", LoopStart: &loop0},
					{Name: "kick", Path: "kick.wav"},
				},
			},
			{
				Name:       "voice_11k",
				SampleRate: 11025,
				Channels:   1,
				Clips: []S32XPWMClipSpec{
					{Name: "kick", Path: "kick.wav"},
				},
			},
		},
	}

	res, err := Bake(m, dir, Options{})
	if err != nil {
		t.Fatalf("Bake 32X PWM banks: %v", err)
	}
	if len(res.Project.S32XPWMBanks) != 2 {
		t.Fatalf("S32XPWMBanks count = %d, want 2", len(res.Project.S32XPWMBanks))
	}

	b22 := res.Project.S32XPWMBanks[0]
	info22, err := pwm.ParseBankInfo(b22.Data)
	if err != nil {
		t.Fatalf("ParseBankInfo(22k): %v", err)
	}
	if info22.SampleRate != 22050 || info22.Channels != 2 || info22.ClipCount != 2 || info22.Cycle != m32x.PWMCycleForRate(22050) {
		t.Fatalf("unexpected 22k BankInfo: %+v", info22)
	}
	clip0, err := pwm.ParseBankClip(b22.Data, 0)
	if err != nil {
		t.Fatalf("ParseBankClip(0): %v", err)
	}
	if clip0.SamplePairs != 2205 || clip0.LoopStart != 10 {
		t.Fatalf("unexpected resampled clip0: %+v (want 2205 pairs, loop=10)", clip0)
	}

	b11 := res.Project.S32XPWMBanks[1]
	info11, err := pwm.ParseBankInfo(b11.Data)
	if err != nil {
		t.Fatalf("ParseBankInfo(11k): %v", err)
	}
	if info11.SampleRate != 11025 || info11.Channels != 1 || info11.ClipCount != 1 || info11.Cycle != m32x.PWMCycleForRate(11025) {
		t.Fatalf("unexpected 11k BankInfo: %+v", info11)
	}

	goSrc := string(res.GoSource)
	for _, want := range []string{"AssetKindS32XPWMBank", "func S32XPWMBankBytes(", "func S32XPWMBankData(", "func S32XPWMBankMetadata("} {
		if !strings.Contains(goSrc, want) {
			t.Fatalf("generated Go source missing %q", want)
		}
	}

	// Reject unsupported sample rates.
	bad := &Manifest{
		Package: "s32xassets",
		S32XPWMBanks: []S32XPWMBankSpec{
			{Name: "bad", SampleRate: 16000, Clips: []S32XPWMClipSpec{{Path: "kick.wav"}}},
		},
	}
	if _, err := Bake(bad, dir, Options{}); err == nil || !strings.Contains(err.Error(), "11025 or 22050") {
		t.Fatalf("expected unsupported sample rate error, got: %v", err)
	}
}
