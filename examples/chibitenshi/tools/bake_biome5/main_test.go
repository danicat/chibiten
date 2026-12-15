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

func TestBiome5Pal3HUDLock(t *testing.T) {
	if err := bakeart.VerifyPal3HUDLock(bakeart.Biome5Pal3); err != nil {
		t.Fatalf("VerifyPal3HUDLock failed: %v", err)
	}
}

func TestBiome5PanoramaBudgetAndHorizon(t *testing.T) {
	pano := buildPanorama()
	bgMap, bgTiles, uniqueTiles, err := bakeart.DeduplicatePanorama(pano, 308)
	if err != nil {
		t.Fatalf("DeduplicatePanorama failed: %v", err)
	}
	if uniqueTiles > 308 {
		t.Fatalf("uniqueTiles=%d exceeds 308 budget", uniqueTiles)
	}
	if len(bgTiles) != uniqueTiles*32 {
		t.Fatalf("bgTiles len=%d, want %d", len(bgTiles), uniqueTiles*32)
	}
	horizonID := bgMap[19][0]
	for col := 1; col < 32; col++ {
		if bgMap[19][col] != horizonID {
			t.Fatalf("bgMap[19][%d]=%d != bgMap[19][0]=%d", col, bgMap[19][col], horizonID)
		}
	}
}

func TestBiome5WaterAnim(t *testing.T) {
	water := buildWaterAnim()
	if len(water) != 1536 {
		t.Fatalf("waterAnim len=%d, want 1536", len(water))
	}
}

func TestBiome5PlaneAAuditV2(t *testing.T) {
	cases := []struct {
		name       string
		canvas     *bakeart.Canvas
		checkHoles bool
		seamMask   uint8
	}{
		{"ground16x6", buildGround16x6(), true, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamBottom},
		{"bridge2x2", buildBridge2x2(), true, bakeart.SeamLeft | bakeart.SeamRight},
		{"ledge3x2", buildLedge3x2(), true, 0},
		{"decorA2x1", buildDecorA2x1(), true, bakeart.SeamBottom},
		{"decorB2x2", buildDecorB2x2(), true, bakeart.SeamBottom},
		{"decorC2x1", buildDecorC2x1(), false, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamBottom},
		{"shrine4x4", buildShrine4x4(), true, bakeart.SeamBottom},
		{"tunnel4x3", buildTunnel4x3(), true, bakeart.SeamLeft | bakeart.SeamRight},
		{"pillar4x4", buildPillar4x4(), true, bakeart.SeamBottom},
		{"hazard2x2", buildHazard2x2(), true, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamBottom},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkNoBlankTiles(tc.name, tc.canvas); err != nil {
				t.Fatalf("blank tile check failed: %v", err)
			}
			v2 := bakeart.AuditSpriteV2(tc.canvas, bakeart.SelOutOpts{
				InkIdx:         1,
				MaxBlackExtPct: 35,
				AllowSeamMask:  tc.seamMask,
			})
			if v2.Hygiene.StrayPixelCount > 0 {
				t.Fatalf("%s has %d stray pixels: %v", tc.name, v2.Hygiene.StrayPixelCount, v2.Hygiene.StrayPixelCoords)
			}
			if tc.checkHoles && v2.Hygiene.InteriorHoleCount > 0 {
				t.Fatalf("%s has %d interior transparency holes: %v", tc.name, v2.Hygiene.InteriorHoleCount, v2.Hygiene.InteriorHoleCoords)
			}
			if !v2.SelOut.Pass {
				t.Fatalf("%s failed SelOut V2 audit: %v", tc.name, v2.SelOut.Reasons)
			}
		})
	}
}
