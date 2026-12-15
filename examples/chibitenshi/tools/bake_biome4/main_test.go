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
	"bytes"
	"testing"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

func TestBiome4Pal3HUDLock(t *testing.T) {
	if err := bakeart.VerifyPal3HUDLock(bakeart.Biome4Pal3); err != nil {
		t.Fatalf("Biome4Pal3 HUD lock failed: %v", err)
	}
}

func TestBiome4PanoramaWrapAndBudget(t *testing.T) {
	pano := buildPanorama()
	if err := verifyPanoramaWrap(pano, bakeart.Biome4Pal0); err != nil {
		t.Fatalf("panorama wrap check failed: %v", err)
	}
	bgMap, bgTiles, uniqueTiles, err := bakeart.DeduplicatePanorama(pano, 308)
	if err != nil {
		t.Fatalf("panorama deduplication failed: %v", err)
	}
	if uniqueTiles > 308 {
		t.Fatalf("uniqueTiles = %d, exceeds 308 budget", uniqueTiles)
	}
	if len(bgTiles) != uniqueTiles*32 {
		t.Fatalf("bgTiles len = %d, want %d", len(bgTiles), uniqueTiles*32)
	}
	horizonIdx := bgMap[19][0]
	for col := 1; col < 32; col++ {
		if bgMap[19][col] != horizonIdx {
			t.Fatalf("row 19 col %d has tile %d, want uniform horizon tile %d", col, bgMap[19][col], horizonIdx)
		}
	}
}

func TestBiome4WaterAndTilesetHygiene(t *testing.T) {
	water := buildWaterAnim()
	if len(water) != 1536 {
		t.Fatalf("waterAnim len = %d, want 1536", len(water))
	}

	ground := buildGround16x6()
	bridge := buildBridge2x2()
	ledge := buildLedge3x2()
	decorA := buildDecorA2x1()
	decorB := buildDecorB2x2()
	decorC := buildDecorC2x1()
	shrine := buildShrine4x4()
	tunnel := buildTunnel4x3()
	pillar := buildPillar4x4()
	hazard := buildHazard2x2()

	if err := verifyOpaqueRegion("ground", ground, 0, ground.H); err != nil {
		t.Fatal(err)
	}
	if err := verifyOpaqueRegion("pillar", pillar, 0, pillar.H); err != nil {
		t.Fatal(err)
	}
	if err := verifyOpaqueRegion("tunnel-ceiling", tunnel, 0, 16); err != nil {
		t.Fatal(err)
	}

	props := []struct {
		name       string
		c          *bakeart.Canvas
		wrapHoriz  bool
		allowHoles bool
		seamMask   uint8
	}{
		{"bridge", bridge, true, false, bakeart.SeamLeft | bakeart.SeamRight},
		{"ledge", ledge, false, false, 0},
		{"decorA", decorA, false, false, bakeart.SeamBottom},
		{"decorB", decorB, false, false, bakeart.SeamBottom},
		{"decorC", decorC, true, true, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamBottom},
		{"shrine", shrine, false, true, bakeart.SeamBottom},
		{"tunnel", tunnel, false, false, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamTop | bakeart.SeamBottom},
		{"pillar", pillar, false, false, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamTop | bakeart.SeamBottom},
		{"hazard", hazard, false, false, bakeart.SeamBottom},
	}

	for _, p := range props {
		if err := verifyNonBlankTiles(p.name, p.c); err != nil {
			t.Fatal(err)
		}
		if err := verifyPropOutlines(p.name, p.c, p.wrapHoriz); err != nil {
			t.Fatal(err)
		}
		hyg := p.c.AuditSprite()
		if !p.allowHoles && hyg.InteriorHoleCount > 0 {
			t.Fatalf("%s has %d unintended interior transparency holes", p.name, hyg.InteriorHoleCount)
		}
		if hyg.StrayPixelCount > 0 {
			t.Fatalf("%s has %d stray pixels", p.name, hyg.StrayPixelCount)
		}
		sel := bakeart.AuditSelOut(p.c, bakeart.SelOutOpts{
			InkIdx:         1,
			MaxBlackExtPct: 60,
			AllowSeamMask:  p.seamMask,
		})
		if !sel.Pass {
			t.Fatalf("%s failed sel-out audit: %v", p.name, sel.Reasons)
		}

		// 4bpp round-trip integrity check.
		enc := bakeart.EncodePlaneRowMajor(p.c)
		dec := bakeart.DecodePlaneRowMajor(enc, p.c.W/8, p.c.H/8)
		if !bytes.Equal(dec.Pix, p.c.Pix) {
			t.Fatalf("%s failed 4bpp EncodePlaneRowMajor/DecodePlaneRowMajor round-trip", p.name)
		}
	}
}
