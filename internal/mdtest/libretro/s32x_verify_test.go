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

	"github.com/danicat/chibiten/internal/arch/sh2"
	"github.com/danicat/chibiten/internal/ir"
	"github.com/danicat/chibiten/internal/rom"
)

func TestIs32XContent(t *testing.T) {
	if !Is32XContent("demo.32x") || !Is32XContent("/tmp/GAME.32X") {
		t.Fatal("expected .32x paths to be detected as 32X content")
	}
	if Is32XContent("demo.md") || Is32XContent("disc.cue") || Is32XContent("") {
		t.Fatal("expected non-.32x paths not to be detected as 32X content")
	}
}

// TestPicoDrive32XBootHandshakeAndSolidColor builds a pure-Go .32x ROM whose
// Master SH-2 completes the M_OK/S_OK boot handshake and fills the 32X Direct
// Color framebuffer with a solid BGR555 test color, then verifies it headlessly
// via PicoDrive.
func TestPicoDrive32XBootHandshakeAndSolidColor(t *testing.T) {
	if !Supported() {
		t.Skip("libretro requires cgo on darwin/linux")
	}
	core := Default32XCorePath()
	if core == "" {
		t.Skip("picodrive_libretro core not installed")
	}

	// Master SH-2 routine:
	// 1. Wait for VBlank (0x2000410A bit 15 = VBLK).
	// 2. Set 32X VDP Mode = Direct Color + PRI=1 (0x0082) at 0x20004100.
	// 3. Fill Line Table at 0x24000000 (200 entries, each pointing to 0x0100 + y*320).
	// 4. Fill 320x200 pixels at 0x24000200 with solid BGR555 green/teal (0x03E0 = pure green, or 0x7C1F = magenta).
	// 5. Flip framebuffer (toggle FS bit 0 at 0x2000410A).
	// 6. Loop forever.
	//
	// Using pure green BGR555 = 0x03E0 (B=0, G=31, R=0) makes RGB verification unambiguous!
	const testBGR555 = int16(0x03E0)
	e := sh2.NewEmitter()

	// Set VDP Mode = Direct Color (mode=2) + PRI=1 (bit 7 = 0x80) -> 0x0082.
	e.EmitLoadConst32(sh2.R1, 0x20004100)
	e.EmitLoadConst16(sh2.R0, 0x0082)
	e.EmitPinned(sh2.EncMovWStore(sh2.R0, sh2.R1))

	// Fill both framebuffers (flip twice) so whichever FB is active shows the solid color.
	e.EmitLoadConst16(sh2.R7, 2) // 2 buffers
	bufLoop := e.NewLabel()
	e.Bind(bufLoop)

	// Populate 200-line table at 0x24000000: word offset 0x0100 + y*320.
	e.EmitLoadConst32(sh2.R1, 0x24000000)
	e.EmitLoadConst16(sh2.R2, 0x0100) // word offset of line 0
	e.EmitLoadConst16(sh2.R3, 320)    // stride in 16-bit words
	e.EmitLoadConst16(sh2.R4, 200)    // 200 lines
	ltLoop := e.NewLabel()
	e.Bind(ltLoop)
	e.EmitPinned(sh2.EncMovWStore(sh2.R2, sh2.R1))
	e.EmitPinned(sh2.EncAddImm(2, sh2.R1))
	e.EmitPinned(sh2.EncAdd(sh2.R3, sh2.R2))
	e.EmitPinned(sh2.EncDT(sh2.R4))
	e.EmitBF(ltLoop)

	// Fill 320*200 = 64000 words (32000 longwords) at 0x24000200 with 0x03E003E0.
	e.EmitLoadConst32(sh2.R1, 0x24000200)
	e.EmitLoadConst32(sh2.R0, (uint32(uint16(testBGR555))<<16)|uint32(uint16(testBGR555)))
	e.EmitLoadConst32(sh2.R4, 320*200/2)
	pxLoop := e.NewLabel()
	e.Bind(pxLoop)
	e.EmitPinned(sh2.EncMovLStore(sh2.R0, sh2.R1))
	e.EmitPinned(sh2.EncAddImm(4, sh2.R1))
	e.EmitPinned(sh2.EncDT(sh2.R4))
	e.EmitBF(pxLoop)

	// Toggle FS (0x2000410A bit 0) and wait for FS to latch.
	e.EmitLoadConst32(sh2.R1, 0x2000410A)
	e.EmitPinned(sh2.EncMovWLoad(sh2.R1, sh2.R0))
	e.EmitPinned(sh2.EncXorImm(1))
	e.EmitPinned(sh2.EncMovWStore(sh2.R0, sh2.R1))
	// Wait until VDP FS matches R0 bit 0.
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
		t.Fatalf("finalize Master SH-2 test routine: %v", err)
	}

	romBytes, err := rom.Build32XROM(rom.S32XConfig{
		Title: "CHIBITEN 32X GREEN",
		MasterSH2Unit: &sh2.CompiledUnit{
			Core: ir.ArchSH2Master,
			Code: masterCode,
		},
	})
	if err != nil {
		t.Fatalf("Build32XROM: %v", err)
	}

	romPath := filepath.Join(t.TempDir(), "solid_green.32x")
	if err := os.WriteFile(romPath, romBytes, 0o644); err != nil {
		t.Fatalf("write .32x ROM: %v", err)
	}

	rep, err := Run(Config{
		ContentPath:   romPath,
		Frames:        30,
		CaptureFrames: []int{30},
	})
	if err != nil {
		t.Fatalf("libretro.Run(.32x): %v", err)
	}
	if rep.NonBlackFrames == 0 {
		t.Fatalf("expected non-black frames from Master SH-2 solid color fill, got 0/%d (core=%s, %dx%d)",
			rep.FramesRun, rep.CorePath, rep.Width, rep.Height)
	}
	img := rep.CapturedFrames[30]
	if img == nil {
		t.Fatalf("missing captured frame 30")
	}
	// Sample center pixel: BGR555 0x03E0 -> pure green (R ~ 0, G >= 240, B ~ 0).
	cx, cy := img.Bounds().Dx()/2, img.Bounds().Dy()/2
	px := img.RGBAAt(cx, cy)
	if px.R > 16 || px.G < 240 || px.B > 16 {
		t.Fatalf("center pixel (%d,%d) = RGBA(%d,%d,%d,%d), want solid green (~0,255,0)",
			cx, cy, px.R, px.G, px.B, px.A)
	}
}

// TestPicoDrive32XPWMDMACAudio verifies that SH-2 DMAC Channel 1 driven by
// 32X PWM DREQ1 (RTP=1, TM=1) produces active stereo PWM audio RMS with zero
// dropout frames in headless PicoDrive.
func TestPicoDrive32XPWMDMACAudio(t *testing.T) {
	if !Supported() {
		t.Skip("libretro requires cgo on darwin/linux")
	}
	if Default32XCorePath() == "" {
		t.Skip("picodrive_libretro core not installed")
	}

	// Master SH-2 program:
	// 1. Fill an uncached SDRAM buffer at 0x26010000 with 368 stereo square-wave
	//    PWM pulse-width pairs ((L<<16)|R): half at 820, half at 220 (cycle=1045).
	// 2. Configure SH2PWMCycle = 1045 (~22.04 kHz) and SH2PWMCtrl = 0x0185 (Stereo+RTP+TM=1).
	// 3. Configure SH-2 DMAC1: DRCR1=0, DMAOR=1, SAR1=0x26010000, DAR1=0x20004034,
	//    TCR1=368, CHCR1=0x1801 (SM=Inc, DM=Fixed, TS=Long, AR=0, DE=1).
	// 4. Loop: wait for CHCR1 TE bit (bit 1), then re-arm SAR1/TCR1/CHCR1 continuously.
	e := sh2.NewEmitter()

	// Fill 368 longwords at 0x26010000 with alternating 16-sample square wave (~689 Hz).
	// High word = L, Low word = R.
	e.EmitLoadConst32(sh2.R1, 0x26010000)
	e.EmitLoadConst32(sh2.R2, (820<<16)|820) // +amp
	e.EmitLoadConst32(sh2.R3, (220<<16)|220) // -amp
	e.EmitLoadConst16(sh2.R4, 23)            // 23 * 16 = 368 pairs
	fillOuter := e.NewLabel()
	e.Bind(fillOuter)
	e.EmitLoadConst16(sh2.R5, 8)
	fillHi := e.NewLabel()
	e.Bind(fillHi)
	e.EmitPinned(sh2.EncMovLStore(sh2.R2, sh2.R1))
	e.EmitPinned(sh2.EncAddImm(4, sh2.R1))
	e.EmitPinned(sh2.EncDT(sh2.R5))
	e.EmitBF(fillHi)
	e.EmitLoadConst16(sh2.R5, 8)
	fillLo := e.NewLabel()
	e.Bind(fillLo)
	e.EmitPinned(sh2.EncMovLStore(sh2.R3, sh2.R1))
	e.EmitPinned(sh2.EncAddImm(4, sh2.R1))
	e.EmitPinned(sh2.EncDT(sh2.R5))
	e.EmitBF(fillLo)
	e.EmitPinned(sh2.EncDT(sh2.R4))
	e.EmitBF(fillOuter)

	// Program SH2PWMCycle (0x20004032) = 1045, SH2PWMCtrl (0x20004030) = 0x0185.
	e.EmitLoadConst32(sh2.R1, 0x20004032)
	e.EmitLoadConst16(sh2.R0, 1045)
	e.EmitPinned(sh2.EncMovWStore(sh2.R0, sh2.R1))
	e.EmitLoadConst32(sh2.R1, 0x20004030)
	e.EmitLoadConst16(sh2.R0, 0x0185)
	e.EmitPinned(sh2.EncMovWStore(sh2.R0, sh2.R1))

	// Prime 1 center stereo sample into PWML/PWMR.
	e.EmitLoadConst32(sh2.R1, 0x20004034)
	e.EmitLoadConst16(sh2.R0, 522)
	e.EmitPinned(sh2.EncMovWStore(sh2.R0, sh2.R1))
	e.EmitLoadConst32(sh2.R1, 0x20004036)
	e.EmitPinned(sh2.EncMovWStore(sh2.R0, sh2.R1))

	// Enable DMAC: DRCR1 (0xFFFFFE72) = 0, DMAOR (0xFFFFFFB0) = 1.
	e.EmitLoadConst32(sh2.R1, 0xFFFFFE72)
	e.EmitPinned(sh2.EncMovImm(0, sh2.R0))
	e.EmitPinned(sh2.EncMovBStore(sh2.R0, sh2.R1))
	e.EmitLoadConst32(sh2.R1, 0xFFFFFFB0)
	e.EmitPinned(sh2.EncMovImm(1, sh2.R0))
	e.EmitPinned(sh2.EncMovLStore(sh2.R0, sh2.R1))

	// Keep DMAC1 register addresses in R8..R11.
	e.EmitLoadConst32(sh2.R8, 0xFFFFFF90)  // SAR1
	e.EmitLoadConst32(sh2.R9, 0xFFFFFF94)  // DAR1
	e.EmitLoadConst32(sh2.R10, 0xFFFFFF98) // TCR1
	e.EmitLoadConst32(sh2.R11, 0xFFFFFF9C) // CHCR1

	armLoop := e.NewLabel()
	e.Bind(armLoop)
	// CHCR1 = 0
	e.EmitPinned(sh2.EncMovImm(0, sh2.R0))
	e.EmitPinned(sh2.EncMovLStore(sh2.R0, sh2.R11))
	// SAR1 = 0x26010000
	e.EmitLoadConst32(sh2.R0, 0x26010000)
	e.EmitPinned(sh2.EncMovLStore(sh2.R0, sh2.R8))
	// DAR1 = 0x20004034 (SH2PWML)
	e.EmitLoadConst32(sh2.R0, 0x20004034)
	e.EmitPinned(sh2.EncMovLStore(sh2.R0, sh2.R9))
	// TCR1 = 368
	e.EmitLoadConst16(sh2.R0, 368)
	e.EmitPinned(sh2.EncMovLStore(sh2.R0, sh2.R10))
	// CHCR1 = 0x1801 (SM=Inc, DM=Fixed, TS=Long, DE=1)
	e.EmitLoadConst16(sh2.R0, 0x1801)
	e.EmitPinned(sh2.EncMovLStore(sh2.R0, sh2.R11))

	// Poll CHCR1 bit 1 (TE).
	e.EmitPinned(sh2.EncMovImm(2, sh2.R2))
	waitTE := e.NewLabel()
	e.Bind(waitTE)
	e.EmitPinned(sh2.EncMovLLoad(sh2.R11, sh2.R0))
	e.EmitPinned(sh2.EncTst(sh2.R2, sh2.R0))
	e.EmitBT(waitTE) // T=1 when (R0 & 2) == 0 -> keep waiting
	e.EmitBRA(armLoop)

	masterCode, _, _, err := e.Finalize(sh2.SecCode)
	if err != nil {
		t.Fatalf("finalize Master SH-2 PWM DMAC routine: %v", err)
	}
	romBytes, err := rom.Build32XROM(rom.S32XConfig{
		Title: "CHIBITEN 32X PWM",
		MasterSH2Unit: &sh2.CompiledUnit{
			Core: ir.ArchSH2Master,
			Code: masterCode,
		},
	})
	if err != nil {
		t.Fatalf("Build32XROM: %v", err)
	}
	romPath := filepath.Join(t.TempDir(), "pwm_dmac.32x")
	if err := os.WriteFile(romPath, romBytes, 0o644); err != nil {
		t.Fatalf("write .32x ROM: %v", err)
	}

	rep, err := Run(Config{
		ContentPath: romPath,
		Frames:      60,
	})
	if err != nil {
		t.Fatalf("libretro.Run(.32x): %v", err)
	}
	t.Logf("PicoDrive PWM DMAC: RMS=%.5f peak=%.5f active=%d/%d dropouts=%d sr=%.0f",
		rep.AudioRMS, rep.AudioPeak, rep.AudioActiveFrames, rep.FramesRun, rep.AudioDropoutFrames, rep.SampleRate)
	if rep.AudioRMS < 0.05 {
		t.Fatalf("expected active PWM DMAC audio RMS >= 0.05, got %.5f", rep.AudioRMS)
	}
	if rep.AudioDropoutFrames != 0 {
		t.Fatalf("expected 0 PWM audio dropout frames, got %d", rep.AudioDropoutFrames)
	}
}
