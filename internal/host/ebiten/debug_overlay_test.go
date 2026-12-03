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
	"strings"
	"testing"
)

func TestDebugOverlayHUDAndVRAM(t *testing.T) {
	vdp := NewVDPRenderer()
	vdp.CRAM[0][1] = 0x000E // pure red
	vdp.CRAM[1][2] = 0x00E0 // pure green
	var solidTile [32]byte
	for i := range solidTile {
		solidTile[i] = 0x11
	}
	vdp.LoadTile(1, solidTile)
	vdp.WriteSATEntry(0, 128+20, (1<<10)|(1<<8)|1, 1, 128+32) // 16x16 at (32,20), linked to 1
	vdp.WriteSATEntry(1, 128+60, 0, 1, 128+80)                // 8x8 at (80,60), end of chain

	if got := vdp.ActiveSpriteCount(); got != 2 {
		t.Fatalf("ActiveSpriteCount = %d, want 2", got)
	}

	vdp.RenderFrame()
	vdp.LastFrameOverflowLines[10] = true
	vdp.RenderDebugOverlay(DebugOverlayHUD)

	// Top-left corner of sprite 0 bounding box (32,20) should be overlay green (64,255,128).
	boxOff := (20*ScreenWidth + 32) * 4
	if vdp.FrameRGBA[boxOff] != 64 || vdp.FrameRGBA[boxOff+1] != 255 || vdp.FrameRGBA[boxOff+2] != 128 {
		t.Fatalf("SAT box pixel = (%d,%d,%d), want (64,255,128)",
			vdp.FrameRGBA[boxOff], vdp.FrameRGBA[boxOff+1], vdp.FrameRGBA[boxOff+2])
	}

	// Scanline 10 overflow marker at right edge should be bright red.
	ovOff := (10*ScreenWidth + ScreenWidth - 1) * 4
	if vdp.FrameRGBA[ovOff] != 255 || vdp.FrameRGBA[ovOff+1] != 48 || vdp.FrameRGBA[ovOff+2] != 48 {
		t.Fatalf("overflow marker pixel = (%d,%d,%d), want (255,48,48)",
			vdp.FrameRGBA[ovOff], vdp.FrameRGBA[ovOff+1], vdp.FrameRGBA[ovOff+2])
	}

	// CRAM swatch [0][1] at origin (2,204) + (1+4, 1+0) = (7, 205) should be red.
	cramOff := (205*ScreenWidth + 7) * 4
	if vdp.FrameRGBA[cramOff] < 200 || vdp.FrameRGBA[cramOff+1] != 0 || vdp.FrameRGBA[cramOff+2] != 0 {
		t.Fatalf("CRAM[0][1] swatch pixel = (%d,%d,%d), want red",
			vdp.FrameRGBA[cramOff], vdp.FrameRGBA[cramOff+1], vdp.FrameRGBA[cramOff+2])
	}

	// VRAM atlas mode renders tile 1 at row 0, col 1 -> originX=(320-256)/2=32, bx=40, by=20.
	vdp.RenderFrame()
	vdp.RenderDebugOverlay(DebugOverlayVRAM)
	atlasOff := (20*ScreenWidth + 40) * 4
	if vdp.FrameRGBA[atlasOff] < 200 || vdp.FrameRGBA[atlasOff+1] != 0 {
		t.Fatalf("VRAM atlas tile 1 pixel = (%d,%d,%d), want red",
			vdp.FrameRGBA[atlasOff], vdp.FrameRGBA[atlasOff+1], vdp.FrameRGBA[atlasOff+2])
	}

	status := FormatDebugStatus(vdp, DebugStats{
		LastFrameDMABytes: 1024,
		PendingDMABytes:   256,
		DMABudget:         4096,
	}, DebugOverlayHUD)
	for _, want := range []string{"H40", "SAT 2/80", "DMA 1024/4096B (+256B)", "[F7/F12:HUD]"} {
		if !strings.Contains(status, want) {
			t.Fatalf("FormatDebugStatus = %q, missing %q", status, want)
		}
	}
}
