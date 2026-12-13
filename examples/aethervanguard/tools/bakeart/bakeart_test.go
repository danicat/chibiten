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

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/asic"
	"github.com/danicat/chibiten/disc"
)

func TestBakedPAKsAndVRAMBudgets(t *testing.T) {
	if vramTotalUsed > 1450 {
		t.Fatalf("vramTotalUsed = %d, want <= 1450", vramTotalUsed)
	}
	if vramASICBase < vramTotalUsed || vramASICBase+vramASICReserved > maxVRAMTiles {
		t.Fatalf("ASIC reserved tiles %d..%d invalid (used=%d max=%d)",
			vramASICBase, vramASICBase+vramASICReserved-1, vramTotalUsed, maxVRAMTiles)
	}

	dataDir := filepath.Join("..", "..", "data")
	cases := []struct {
		file    string
		entries int
	}{
		{"BOOT.PAK", 9},
		{"ACT2.PAK", 4},
		{"ACT3.PAK", 5},
		{"BOSS.PAK", 1},
		{"EARTH_SC.PAK", 3},
	}

	for _, tc := range cases {
		raw, err := os.ReadFile(filepath.Join(dataDir, tc.file))
		if err != nil {
			t.Fatalf("read %s: %v", tc.file, err)
		}
		if len(raw) > maxPackBytes {
			t.Fatalf("%s size = %d B exceeds %d B Sega CD staging cap", tc.file, len(raw), maxPackBytes)
		}
		pack, err := disc.OpenPack(string(raw))
		if err != nil {
			t.Fatalf("OpenPack(%s): %v", tc.file, err)
		}
		if pack.Count() != tc.entries {
			t.Fatalf("%s entry count = %d, want %d", tc.file, pack.Count(), tc.entries)
		}
		for i := 0; i < tc.entries; i++ {
			e, ok := pack.Entry(i)
			if !ok || len(e) == 0 {
				t.Fatalf("%s entry %d missing or empty", tc.file, i)
			}
		}
	}
}

type earthASICTestGame struct {
	vp     asic.Viewport
	stamps string
	sMap   string
	scale  uint16
	angle  uint8
	loaded bool
	spills uint32
}

func (g *earthASICTestGame) Update() error { return nil }
func (g *earthASICTestGame) Layout(int, int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *earthASICTestGame) Draw(screen *chibiten.Screen) {
	if !g.loaded {
		g.loaded = true
		for c := uint8(0); c < 16; c++ {
			rgb := earthOrbitPalette[c]
			screen.SetPaletteColor(0, c, rgb[0], rgb[1], rgb[2])
		}
		screen.SetBackdrop(0, 0)
		g.vp.BindPlane(screen, chibiten.PlaneB, 16, 10, 0, false)
	}
	g.vp.RenderAffine(screen, asic.Affine{
		CenterX: 128,
		CenterY: 128,
		ScaleX:  g.scale,
		ScaleY:  g.scale,
		Angle:   g.angle,
		NoWrap:  true,
	})
	g.spills = screen.VBlankSpillCount()
}

func TestEarthSCPAKRendersInASICViewportWithZeroSpills(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "data", "EARTH_SC.PAK"))
	if err != nil {
		t.Fatalf("read EARTH_SC.PAK: %v", err)
	}
	pack, err := disc.OpenPack(string(raw))
	if err != nil {
		t.Fatalf("OpenPack(EARTH_SC.PAK): %v", err)
	}
	stamps, ok0 := pack.Entry(0)
	sMap, ok1 := pack.Entry(1)
	pal, ok2 := pack.Entry(2)
	if !ok0 || !ok1 || !ok2 {
		t.Fatalf("EARTH_SC.PAK missing required entries: %v %v %v", ok0, ok1, ok2)
	}
	if len(pal) != 48 {
		t.Fatalf("EARTHPAL len = %d, want 48", len(pal))
	}
	// Stamp 0 MUST be 128 zero bytes for Sega CD transparent stamp contract.
	for i := 0; i < earthASICStampBytes; i++ {
		if stamps[i] != 0 {
			t.Fatalf("stamp 0 byte %d = 0x%02x, want 0x00", i, stamps[i])
		}
	}

	for _, vpSize := range [][2]uint16{{64, 64}, {80, 64}} {
		vp := asic.NewViewport(vpSize[0], vpSize[1], vramASICBase)
		if err := vp.LoadScene(stamps, sMap); err != nil {
			t.Fatalf("LoadScene(%dx%d): %v", vpSize[0], vpSize[1], err)
		}
		g := &earthASICTestGame{vp: vp, stamps: stamps, sMap: sMap, scale: 0x0A00}
		host := chibiten.NewHeadlessHost(g)

		// Step across distant -> mid -> close approach zoom scales (NoWrap=true).
		var prevNonBG int
		for _, sc := range []uint16{0x0A00, 0x0500, 0x0280} {
			g.scale = sc
			g.angle += 8
			if err := host.Step(0, 0); err != nil {
				t.Fatalf("Step(%dx%d scale=0x%04x): %v", vpSize[0], vpSize[1], sc, err)
			}
			if g.spills != 0 {
				t.Fatalf("VBlankSpillCount = %d for %dx%d ASIC viewport, want 0", g.spills, vpSize[0], vpSize[1])
			}
			// Count non-backdrop pixels inside the viewport region (x=128..128+w, y=80..80+h).
			nonBG := 0
			bgR, bgG, bgB := host.VDP.FrameRGBA[0], host.VDP.FrameRGBA[1], host.VDP.FrameRGBA[2]
			for y := 80; y < 80+int(vpSize[1]); y++ {
				for x := 128; x < 128+int(vpSize[0]); x++ {
					off := (y*chibiten.ScreenWidth + x) * 4
					if host.VDP.FrameRGBA[off] != bgR || host.VDP.FrameRGBA[off+1] != bgG || host.VDP.FrameRGBA[off+2] != bgB {
						nonBG++
					}
				}
			}
			if nonBG == 0 {
				t.Fatalf("Earth ASIC %dx%d at scale 0x%04x rendered 0 non-backdrop pixels", vpSize[0], vpSize[1], sc)
			}
			if prevNonBG > 0 && nonBG <= prevNonBG {
				t.Fatalf("Earth ASIC %dx%d did not grow as scale tightened (prev=%d cur=%d)", vpSize[0], vpSize[1], prevNonBG, nonBG)
			}
			prevNonBG = nonBG
		}
	}
}
