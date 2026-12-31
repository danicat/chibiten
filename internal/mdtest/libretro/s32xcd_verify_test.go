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

package libretro

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten/internal/arch/m68k"
	"github.com/danicat/chibiten/internal/arch/sh2"
	"github.com/danicat/chibiten/internal/ir"
	"github.com/danicat/chibiten/internal/rom"
)

func buildTest32XCDDisc(t *testing.T, extraMasterBSS uint32) string {
	t.Helper()

	// Master SH-2 routine: fill 32X Direct Color framebuffer with solid BGR555 green (0x03E0).
	const testBGR555 = int16(0x03E0)
	e := sh2.NewEmitter()
	e.EmitLoadConst32(sh2.R1, 0x20004100)
	e.EmitLoadConst16(sh2.R0, 0x0082) // Direct Color + PRI=1
	e.EmitPinned(sh2.EncMovWStore(sh2.R0, sh2.R1))

	e.EmitLoadConst16(sh2.R7, 2)
	bufLoop := e.NewLabel()
	e.Bind(bufLoop)

	e.EmitLoadConst32(sh2.R1, 0x24000000)
	e.EmitLoadConst16(sh2.R2, 0x0100)
	e.EmitLoadConst16(sh2.R3, 320)
	e.EmitLoadConst16(sh2.R4, 200)
	ltLoop := e.NewLabel()
	e.Bind(ltLoop)
	e.EmitPinned(sh2.EncMovWStore(sh2.R2, sh2.R1))
	e.EmitPinned(sh2.EncAddImm(2, sh2.R1))
	e.EmitPinned(sh2.EncAdd(sh2.R3, sh2.R2))
	e.EmitPinned(sh2.EncDT(sh2.R4))
	e.EmitBF(ltLoop)

	e.EmitLoadConst32(sh2.R1, 0x24000200)
	e.EmitLoadConst32(sh2.R0, (uint32(uint16(testBGR555))<<16)|uint32(uint16(testBGR555)))
	e.EmitLoadConst32(sh2.R4, 320*200/2)
	pxLoop := e.NewLabel()
	e.Bind(pxLoop)
	e.EmitPinned(sh2.EncMovLStore(sh2.R0, sh2.R1))
	e.EmitPinned(sh2.EncAddImm(4, sh2.R1))
	e.EmitPinned(sh2.EncDT(sh2.R4))
	e.EmitBF(pxLoop)

	e.EmitLoadConst32(sh2.R1, 0x2000410A)
	e.EmitPinned(sh2.EncMovWLoad(sh2.R1, sh2.R0))
	e.EmitPinned(sh2.EncXorImm(1))
	e.EmitPinned(sh2.EncMovWStore(sh2.R0, sh2.R1))
	e.EmitLoadConst16(sh2.R2, 1)
	e.EmitPinned(sh2.EncAnd(sh2.R2, sh2.R0))
	waitFlip := e.NewLabel()
	e.Bind(waitFlip)
	e.EmitPinned(sh2.EncMovWLoad(sh2.R1, sh2.R3))
	e.EmitPinned(sh2.EncAnd(sh2.R2, sh2.R3))
	e.EmitPinned(sh2.EncCmpEq(sh2.R0, sh2.R3))
	e.EmitBF(waitFlip)

	e.EmitPinned(sh2.EncDT(sh2.R7))
	e.EmitBF(bufLoop)
	e.EmitRTS()

	masterCode, _, _, err := e.Finalize(sh2.SecCode)
	if err != nil {
		t.Fatalf("finalize Master SH-2: %v", err)
	}

	sh2Res, err := rom.Build32XCDSH2Binary(rom.S32XCDSH2Config{
		MasterSH2Unit: &sh2.CompiledUnit{
			Core:   ir.ArchSH2Master,
			Code:   masterCode,
			BSSLen: extraMasterBSS,
		},
	})
	if err != nil {
		t.Fatalf("Build32XCDSH2Binary: %v", err)
	}

	// Minimal Main-68K unit: idle loop.
	me := m68k.NewEmitter()
	idle := me.NewLabel()
	_ = me.Bind(idle)
	_ = me.BraS(idle)
	mainCode, err := me.Bytes()
	if err != nil {
		t.Fatalf("encode idle Main-68K: %v", err)
	}
	mainBin, err := rom.BuildSegaCDMainBinary(rom.SegaCDMainConfig{
		Code: mainCode,
	})
	if err != nil {
		t.Fatalf("BuildSegaCDMainBinary: %v", err)
	}

	isoBytes, err := rom.BuildSegaCDISO(rom.SegaCDConfig{
		Title:       "CHIBITEN 32XCD TEST",
		Region:      "U",
		MainProgram: mainBin,
		SH2Bin:      sh2Res.SH2Bin,
		Is32XCD:     true,
	})
	if err != nil {
		t.Fatalf("BuildSegaCDISO(32xcd): %v", err)
	}

	dir := t.TempDir()
	isoPath := filepath.Join(dir, "test32xcd.iso")
	cuePath := filepath.Join(dir, "test32xcd.cue")
	if err := os.WriteFile(isoPath, isoBytes, 0o644); err != nil {
		t.Fatalf("write iso: %v", err)
	}
	if err := os.WriteFile(cuePath, []byte(rom.GenerateCUE("test32xcd.iso", nil)), 0o644); err != nil {
		t.Fatalf("write cue: %v", err)
	}
	return cuePath
}

func Test32XCDMissingHardwareFallbackInGenesisPlusGX(t *testing.T) {
	if !Supported() {
		t.Skip("libretro requires cgo on darwin/linux")
	}
	gpgx := DefaultCorePath()
	if gpgx == "" {
		t.Skip("genesis_plus_gx_libretro not installed")
	}

	cuePath := buildTest32XCDDisc(t, 0)
	cleanDir := t.TempDir()
	cleanBIOS, err := rom.BuildCleanRoomSegaCDBIOS()
	if err != nil {
		t.Fatalf("BuildCleanRoomSegaCDBIOS: %v", err)
	}
	for _, name := range []string{"bios_CD_U.bin", "bios_CD_E.bin", "bios_CD_J.bin"} {
		if err := os.WriteFile(filepath.Join(cleanDir, name), cleanBIOS, 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	rep, err := Run(Config{
		CorePath:      gpgx,
		SystemDir:     cleanDir,
		ContentPath:   cuePath,
		Frames:        90,
		CaptureFrames: []int{90},
	})
	if err != nil {
		t.Fatalf("Genesis Plus GX run failed: %v", err)
	}
	img := rep.CapturedFrames[90]
	if img == nil {
		t.Fatal("missing frame 90")
	}
	// Top-left corner (4,4) should be deep Sega navy background (B > R, B > G, non-black).
	bg := img.RGBAAt(4, 4)
	if bg.B < 60 || bg.R > 30 {
		t.Fatalf("fallback bg at (4,4) = RGBA(%d,%d,%d,%d), expected deep navy blue", bg.R, bg.G, bg.B, bg.A)
	}
	// Must have >= 4 distinct colors (navy bg, dark box, cyan border, white text).
	if rep.UniqueColorsPeak < 4 {
		t.Fatalf("fallback screen peak unique colors = %d, want >= 4", rep.UniqueColorsPeak)
	}
}

func Test32XCDBootInPicoDrive(t *testing.T) {
	if !Supported() {
		t.Skip("libretro requires cgo on darwin/linux")
	}
	pico := Default32XCorePath()
	if pico == "" {
		t.Skip("picodrive_libretro not installed")
	}

	cleanDir := t.TempDir()
	cleanBIOS, err := rom.BuildCleanRoomSegaCDBIOS()
	if err != nil {
		t.Fatalf("BuildCleanRoomSegaCDBIOS: %v", err)
	}
	for _, name := range []string{"bios_CD_U.bin", "bios_CD_E.bin", "bios_CD_J.bin"} {
		if err := os.WriteFile(filepath.Join(cleanDir, name), cleanBIOS, 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	for _, tc := range []struct {
		name           string
		extraMasterBSS uint32
		frames         int
	}{
		{name: "compact", extraMasterBSS: 0, frames: 120},
		{name: "over_128kb_dreq_chunked", extraMasterBSS: 140 * 1024, frames: 240},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cuePath := buildTest32XCDDisc(t, tc.extraMasterBSS)
			rep, err := Run(Config{
				CorePath:      pico,
				SystemDir:     cleanDir,
				ContentPath:   cuePath,
				Frames:        tc.frames,
				CaptureFrames: []int{tc.frames},
			})
			if err != nil {
				t.Fatalf("PicoDrive 32X CD run failed: %v", err)
			}
			img := rep.CapturedFrames[tc.frames]
			if img == nil {
				t.Fatalf("missing frame %d", tc.frames)
			}
			cx, cy := img.Bounds().Dx()/2, img.Bounds().Dy()/2
			px := img.RGBAAt(cx, cy)
			bg := img.RGBAAt(4, 4)
			t.Logf("PicoDrive 32X CD (%s) frame %d: %dx%d bg=(%d,%d,%d) center=(%d,%d,%d) unique=%d nonBlack=%d",
				tc.name, tc.frames, img.Bounds().Dx(), img.Bounds().Dy(), bg.R, bg.G, bg.B, px.R, px.G, px.B, rep.UniqueColorsPeak, rep.NonBlackFrames)
			if px.R > 16 || px.G < 240 || px.B > 16 {
				t.Fatalf("center pixel (%d,%d) = RGBA(%d,%d,%d,%d), want solid green (~0,255,0)",
					cx, cy, px.R, px.G, px.B, px.A)
			}
		})
	}
}
