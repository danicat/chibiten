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
	"testing"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

func TestBiome3Pal3HUDLock(t *testing.T) {
	if err := bakeart.VerifyPal3HUDLock(bakeart.Biome3Pal3); err != nil {
		t.Fatalf("VerifyPal3HUDLock failed: %v", err)
	}
}

func TestBiome3PanoramaBudgetAndSeams(t *testing.T) {
	pano := buildPanorama()
	if pano.W != 256 || pano.H != 160 {
		t.Fatalf("panorama size = %dx%d, want 256x160", pano.W, pano.H)
	}
	bgMap, bgTiles, uniqueCount, err := bakeart.DeduplicatePanorama(pano, 308)
	if err != nil {
		t.Fatalf("DeduplicatePanorama failed: %v", err)
	}
	if uniqueCount > 308 {
		t.Fatalf("uniqueCount = %d, want <= 308", uniqueCount)
	}
	if len(bgTiles) != uniqueCount*32 {
		t.Fatalf("len(bgTiles) = %d, want %d", len(bgTiles), uniqueCount*32)
	}
	// Row 19 must be a uniform repeatable horizon tile.
	horizon := bgMap[19][0]
	for tx := 1; tx < 32; tx++ {
		if bgMap[19][tx] != horizon {
			t.Fatalf("row 19 col %d tile %d != horizon tile %d", tx, bgMap[19][tx], horizon)
		}
	}
	// Verify zero transparent pixels in Plane B panorama.
	for y := 0; y < pano.H; y++ {
		for x := 0; x < pano.W; x++ {
			if pano.Get(x, y) == 0 {
				t.Fatalf("panorama has transparent pixel at (%d,%d)", x, y)
			}
		}
	}
}

func TestBiome3WaterAnim(t *testing.T) {
	water := buildWaterAnim()
	if len(water) != 4*12*32 {
		t.Fatalf("len(waterAnim) = %d, want %d", len(water), 4*12*32)
	}
	for tile := 0; tile < 48; tile++ {
		nonZero := false
		for _, b := range water[tile*32 : (tile+1)*32] {
			if b != 0 {
				nonZero = true
				break
			}
		}
		if !nonZero {
			t.Fatalf("waterAnim tile %d is blank", tile)
		}
	}
}

func TestBiome3PlaneASolidHygieneAndSelOutV2(t *testing.T) {
	ground := buildGround16x6()
	bridge := buildBridge2x2()
	ledge := buildLedge3x2()
	decorA := buildDecorA2x1()
	decorB := buildDecorB2x2()
	decorC := buildDecorC2x1()
	shrine := buildShrine4x4()
	tunnel := buildCatTunnel4x3()
	pillar := buildPillar4x4()
	hazard := buildHazard2x2()

	// Solid collision areas must have zero transparent pixels.
	checkSolid := func(name string, c *bakeart.Canvas, w, h int) {
		t.Helper()
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if c.Get(x, y) == 0 {
					t.Fatalf("solid %s has transparent hole at (%d,%d)", name, x, y)
				}
			}
		}
	}
	checkSolid("ground", ground, ground.W, ground.H)
	checkSolid("pillar", pillar, pillar.W, pillar.H)
	checkSolid("tunnel-lintel", tunnel, tunnel.W, 16)

	// Every encoded Plane A and Extra tile must be non-zero.
	var fgTiles []byte
	for _, c := range []*bakeart.Canvas{ground, bridge, ledge, decorA, decorB, decorC, shrine} {
		fgTiles = append(fgTiles, bakeart.EncodePlaneRowMajor(c)...)
	}
	if len(fgTiles) != 130*32 {
		t.Fatalf("len(fgTiles) = %d, want %d", len(fgTiles), 130*32)
	}
	var extraTiles []byte
	for _, c := range []*bakeart.Canvas{tunnel, pillar, hazard} {
		extraTiles = append(extraTiles, bakeart.EncodePlaneRowMajor(c)...)
	}
	if len(extraTiles) != 32*32 {
		t.Fatalf("len(extraTiles) = %d, want %d", len(extraTiles), 32*32)
	}
	for _, bank := range []struct {
		name string
		data []byte
	}{
		{"fgTiles", fgTiles},
		{"extraTiles", extraTiles},
	} {
		n := len(bank.data) / 32
		for i := 0; i < n; i++ {
			nonZero := false
			for _, b := range bank.data[i*32 : (i+1)*32] {
				if b != 0 {
					nonZero = true
					break
				}
			}
			if !nonZero {
				t.Fatalf("%s tile %d is blank", bank.name, i)
			}
		}
	}

	// AuditSpriteV2 on every prop & landmark.
	pieces := []struct {
		name           string
		c              *bakeart.Canvas
		seamMask       uint8
		allowOpenHoles bool
	}{
		{"bridge", bridge, bakeart.SeamLeft | bakeart.SeamRight, true},
		{"ledge", ledge, 0, false},
		{"decorA", decorA, bakeart.SeamBottom, false},
		{"decorB", decorB, bakeart.SeamBottom, false},
		{"decorC", decorC, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamBottom, false},
		{"shrine", shrine, bakeart.SeamBottom, true},
		{"tunnel", tunnel, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamBottom, false},
		{"pillar", pillar, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamBottom, false},
		{"hazard", hazard, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamBottom, false},
	}
	for _, p := range pieces {
		v2 := bakeart.AuditSpriteV2(p.c, bakeart.SelOutOpts{
			InkIdx:         1,
			MaxBlackExtPct: 35,
			AllowSeamMask:  p.seamMask,
		})
		if v2.Hygiene.StrayPixelCount > 0 {
			t.Errorf("%s: stray pixels = %d", p.name, v2.Hygiene.StrayPixelCount)
		}
		if !p.allowOpenHoles && v2.Hygiene.InteriorHoleCount > 0 {
			t.Errorf("%s: unintended interior holes = %d", p.name, v2.Hygiene.InteriorHoleCount)
		}
		if !v2.SelOut.Pass {
			t.Errorf("%s: SelOut failed: %v", p.name, v2.SelOut.Reasons)
		}
	}
}
