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

package ebiten

import (
	"errors"
	"testing"
)

func TestSuperVDPDirectColor128KBCapAndUnrestricted(t *testing.T) {
	ResetUnrestrictedDesktop()
	t.Cleanup(ResetUnrestrictedDesktop)
	SetUnrestrictedDesktop(false)

	vdp := NewVDPRenderer()

	// 320x224 Direct Color exceeds 128 KB (143,872 B > 131,072 B) -> must be rejected by default.
	err := vdp.SuperVDP.Configure(SuperVDPModeDirect15, 320, 224, true, false)
	if !errors.Is(err, ErrSuperVDPDirectColorOverflow) {
		t.Fatalf("Configure(Direct15, 320x224) = %v, want ErrSuperVDPDirectColorOverflow", err)
	}

	// 320x200 and 256x224 Direct Color fit within 128 KB -> must succeed.
	if err := vdp.SuperVDP.Configure(SuperVDPModeDirect15, 320, 200, true, false); err != nil {
		t.Fatalf("Configure(Direct15, 320x200) unexpected error: %v", err)
	}
	if err := vdp.SuperVDP.Configure(SuperVDPModeDirect15, 256, 224, true, false); err != nil {
		t.Fatalf("Configure(Direct15, 256x224) unexpected error: %v", err)
	}

	// Lifting caps via -unrestricted allows 320x224 Direct Color.
	SetUnrestrictedDesktop(true)
	if err := vdp.SuperVDP.Configure(SuperVDPModeDirect15, 320, 224, true, false); err != nil {
		t.Fatalf("Configure(Direct15, 320x224) unrestricted unexpected error: %v", err)
	}
	vdp.SuperVDP.WriteUnrestrictedDirectPixel(10, 220, 0x001F) // pure red BGR555
	vdp.SuperVDP.Flip()
	vdp.RenderFrame()
	off := (220*ScreenWidth + 10) * 4
	if vdp.FrameRGBA[off] != 255 || vdp.FrameRGBA[off+1] != 0 || vdp.FrameRGBA[off+2] != 0 {
		t.Fatalf("unrestricted 320x224 pixel (10,220) = (%d,%d,%d), want (255,0,0)",
			vdp.FrameRGBA[off], vdp.FrameRGBA[off+1], vdp.FrameRGBA[off+2])
	}
}

func TestSuperVDPVBlankOnlyFlipAndCRAMFlush(t *testing.T) {
	ResetUnrestrictedDesktop()
	t.Cleanup(ResetUnrestrictedDesktop)
	SetUnrestrictedDesktop(false)

	vdp := NewVDPRenderer()
	if err := vdp.SuperVDP.Configure(SuperVDPModePacked8, 320, 224, true, false); err != nil {
		t.Fatalf("Configure: %v", err)
	}

	// Simulate active scanout (outside VBlank).
	vdp.SuperVDP.SetInVBlank(false)
	vdp.SuperVDP.SetCRAMEntry(1, 0x001F) // red
	if vdp.SuperVDP.FlushCRAM() {
		t.Fatal("expected FlushCRAM outside VBlank to defer when honest limits are active")
	}
	if vdp.SuperVDP.CRAM[1] != 0 {
		t.Fatalf("active CRAM[1] mutated outside VBlank: 0x%04X", vdp.SuperVDP.CRAM[1])
	}
	initialDisp := vdp.SuperVDP.DisplayFB
	if vdp.SuperVDP.Flip() {
		t.Fatal("expected Flip outside VBlank to defer until VBlank")
	}
	if vdp.SuperVDP.DisplayFB != initialDisp || !vdp.SuperVDP.PendingFlip {
		t.Fatalf("expected DisplayFB=%d and PendingFlip=true, got DisplayFB=%d PendingFlip=%v",
			initialDisp, vdp.SuperVDP.DisplayFB, vdp.SuperVDP.PendingFlip)
	}

	// CommitVBlank latches both CRAM and Flip.
	vdp.SuperVDP.SetInVBlank(true)
	vdp.SuperVDP.CommitVBlank()
	if vdp.SuperVDP.CRAM[1] != 0x001F {
		t.Fatalf("post-VBlank CRAM[1] = 0x%04X, want 0x001F", vdp.SuperVDP.CRAM[1])
	}
	if vdp.SuperVDP.DisplayFB != (initialDisp ^ 1) || vdp.SuperVDP.PendingFlip {
		t.Fatalf("post-VBlank DisplayFB=%d PendingFlip=%v, want %d false",
			vdp.SuperVDP.DisplayFB, vdp.SuperVDP.PendingFlip, initialDisp^1)
	}

	// Unrestricted allows immediate mid-frame flips and CRAM flushes.
	SetUnrestrictedDesktop(true)
	vdp.SuperVDP.SetInVBlank(false)
	vdp.SuperVDP.SetCRAMEntry(2, 0x03E0)
	if !vdp.SuperVDP.Flip() {
		t.Fatal("expected unrestricted Flip outside VBlank to swap immediately")
	}
	if vdp.SuperVDP.CRAM[2] != 0x03E0 {
		t.Fatalf("unrestricted CRAM[2] = 0x%04X, want 0x03E0", vdp.SuperVDP.CRAM[2])
	}
}

func TestSuperVDPCompositorPRIAndThroughWithGenesisPlanes(t *testing.T) {
	ResetUnrestrictedDesktop()
	t.Cleanup(ResetUnrestrictedDesktop)
	SetUnrestrictedDesktop(false)

	vdp := NewVDPRenderer()
	// Set Genesis CRAM: pal 0 idx 0 = backdrop blue (0x0E00), pal 0 idx 1 = opaque yellow (0x00EE).
	vdp.CRAM[0][0] = 0x0E00 // Genesis backdrop: blue
	vdp.CRAM[0][1] = 0x00EE // Genesis Plane A tile: yellow
	// Solid 8x8 tile 1 filled with color index 1.
	var solidTile [TileBytes]byte
	for i := range solidTile {
		solidTile[i] = 0x11
	}
	vdp.LoadTile(1, solidTile)
	// Place tile 1 on Plane A at cell (0,0) -> pixels x=0..7, y=0..7.
	vdp.SetPlaneCell(vdp.activePlaneA(), 0, 0, 1)

	// Configure 32X Packed 8-bit:
	// idx 1 = red, Through=0 (0x001F)
	// idx 2 = green, Through=1 (0x83E0)
	if err := vdp.SuperVDP.Configure(SuperVDPModePacked8, 320, 224, false, false); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	vdp.SuperVDP.SetCRAMEntry(1, 0x001F) // red, Through=0
	vdp.SuperVDP.SetCRAMEntry(2, 0x83E0) // green, Through=1
	vdp.SuperVDP.SetLinearLineTable(224, 0x0100, 160)
	// Row 0: x=0..3 -> idx 1 (Through=0), x=4..7 -> idx 2 (Through=1) [over Genesis Plane A]
	//        x=8..11 -> idx 1 (Through=0), x=12..15 -> idx 2 (Through=1) [over Genesis Backdrop]
	for x := uint32(0); x < 4; x++ {
		vdp.SuperVDP.WriteFB8(0x0200+x, 1)
		vdp.SuperVDP.WriteFB8(0x0200+x+4, 2)
		vdp.SuperVDP.WriteFB8(0x0200+x+8, 1)
		vdp.SuperVDP.WriteFB8(0x0200+x+12, 2)
	}
	vdp.SuperVDP.Flip()

	// Case 1: PRI=0 (Genesis front).
	// - Over opaque Plane A: Through=0 -> Genesis yellow; Through=1 -> 32X green.
	// - Over backdrop: Through=0 -> 32X red; Through=1 -> 32X green.
	vdp.SuperVDP.Priority = false
	vdp.RenderFrame()
	checkPx := func(label string, x, y int, wantR, wantG, wantB uint8) {
		t.Helper()
		off := (y*ScreenWidth + x) * 4
		r, g, b := vdp.FrameRGBA[off], vdp.FrameRGBA[off+1], vdp.FrameRGBA[off+2]
		if r != wantR || g != wantG || b != wantB {
			t.Fatalf("%s (%d,%d) = RGB(%d,%d,%d), want RGB(%d,%d,%d)", label, x, y, r, g, b, wantR, wantG, wantB)
		}
	}
	yr, yg, yb, _ := BGR333ToRGBA(0x00EE)
	checkPx("PRI=0 PlaneA Through=0", 0, 0, yr, yg, yb)
	checkPx("PRI=0 PlaneA Through=1", 4, 0, 0, 255, 0)
	checkPx("PRI=0 Backdrop Through=0", 8, 0, 255, 0, 0)
	checkPx("PRI=0 Backdrop Through=1", 12, 0, 0, 255, 0)

	// Case 2: PRI=1 (32X front).
	// - Over opaque Plane A: Through=0 -> 32X red; Through=1 -> Genesis yellow.
	// - Over backdrop (/YS asserted): 32X always wins (red / green).
	vdp.SuperVDP.Priority = true
	vdp.RenderFrame()
	checkPx("PRI=1 PlaneA Through=0", 0, 0, 255, 0, 0)
	checkPx("PRI=1 PlaneA Through=1", 4, 0, yr, yg, yb)
	checkPx("PRI=1 Backdrop Through=0", 8, 0, 255, 0, 0)
	checkPx("PRI=1 Backdrop Through=1", 12, 0, 0, 255, 0)

	// Case 3: Genesis DisplayEnabled=false (entire screen is backdrop /YS asserted).
	// 32X must win unconditionally for both Through=0 and Through=1 regardless of PRI.
	vdp.DisplayEnabled = false
	vdp.SuperVDP.Priority = true
	vdp.RenderFrame()
	checkPx("DisplayOff PRI=1 Through=0", 0, 0, 255, 0, 0)
	checkPx("DisplayOff PRI=1 Through=1", 4, 0, 0, 255, 0)
	vdp.SuperVDP.Priority = false
	vdp.RenderFrame()
	checkPx("DisplayOff PRI=0 Through=0", 0, 0, 255, 0, 0)
	checkPx("DisplayOff PRI=0 Through=1", 4, 0, 0, 255, 0)
}

func TestSuperVDPRLEAndOverwrite(t *testing.T) {
	vdp := NewVDPRenderer()
	if err := vdp.SuperVDP.Configure(SuperVDPModeRLE, 320, 224, true, false); err != nil {
		t.Fatalf("Configure RLE: %v", err)
	}
	vdp.SuperVDP.SetCRAMEntry(1, 0x001F) // red
	vdp.SuperVDP.SetCRAMEntry(2, 0x7C00) // blue
	vdp.SuperVDP.SetLineTableEntry(0, 0x0100)
	// Scanline 0 RLE: 100 pixels of idx 1 (count-1=99), 220 pixels of idx 2 (count-1=219).
	vdp.SuperVDP.WriteFB16(0x0200, (99<<8)|1)
	vdp.SuperVDP.WriteFB16(0x0202, (219<<8)|2)
	vdp.SuperVDP.Flip()
	vdp.RenderFrame()

	p50 := 50 * 4
	if vdp.FrameRGBA[p50] != 255 || vdp.FrameRGBA[p50+2] != 0 {
		t.Fatalf("RLE pixel 50 = (%d,%d,%d), want red", vdp.FrameRGBA[p50], vdp.FrameRGBA[p50+1], vdp.FrameRGBA[p50+2])
	}
	p200 := 200 * 4
	if vdp.FrameRGBA[p200] != 0 || vdp.FrameRGBA[p200+2] != 255 {
		t.Fatalf("RLE pixel 200 = (%d,%d,%d), want blue", vdp.FrameRGBA[p200], vdp.FrameRGBA[p200+1], vdp.FrameRGBA[p200+2])
	}
}
