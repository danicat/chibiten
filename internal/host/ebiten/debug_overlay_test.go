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

import "testing"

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
	beforeHUD := vdp.FrameRGBA
	vdp.LastFrameOverflowLines[10] = true
	vdp.RenderDebugOverlay(DebugOverlayHUD)
	if vdp.FrameRGBA == beforeHUD {
		t.Fatal("RenderDebugOverlay(DebugOverlayHUD) did not modify FrameRGBA")
	}

	vdp.RenderFrame()
	beforeVRAM := vdp.FrameRGBA
	vdp.RenderDebugOverlay(DebugOverlayVRAM)
	if vdp.FrameRGBA == beforeVRAM {
		t.Fatal("RenderDebugOverlay(DebugOverlayVRAM) did not modify FrameRGBA")
	}
}
