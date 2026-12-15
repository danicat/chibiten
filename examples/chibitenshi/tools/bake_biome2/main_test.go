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

func TestBiome2ArtInvariants(t *testing.T) {
	if err := bakeart.VerifyPal3HUDLock(bakeart.Biome2Pal3); err != nil {
		t.Fatalf("VerifyPal3HUDLock failed: %v", err)
	}

	pano := buildPanorama()
	if err := verifyPanoramaWrap(pano, bakeart.Biome2Pal0); err != nil {
		t.Fatalf("verifyPanoramaWrap failed: %v", err)
	}
	if err := verifyStripTransitions(pano, bakeart.Biome2Pal0); err != nil {
		t.Fatalf("verifyStripTransitions failed: %v", err)
	}
	bgMap, bgTiles, uniqueCount, err := bakeart.DeduplicatePanorama(pano, 308)
	if err != nil {
		t.Fatalf("DeduplicatePanorama failed: %v", err)
	}
	if uniqueCount > 308 {
		t.Fatalf("unique Plane B tiles = %d, want <= 308", uniqueCount)
	}
	if len(bgTiles) != uniqueCount*32 {
		t.Fatalf("bgTiles len = %d, want %d", len(bgTiles), uniqueCount*32)
	}
	horizonTile := bgMap[19][0]
	for tx := 1; tx < 32; tx++ {
		if bgMap[19][tx] != horizonTile {
			t.Fatalf("row 19 col %d tile %d != %d", tx, bgMap[19][tx], horizonTile)
		}
	}

	waterAnim, waterFrames := buildWaterAnim()
	if len(waterAnim) != 4*12*32 {
		t.Fatalf("waterAnim len = %d, want %d", len(waterAnim), 4*12*32)
	}
	if err := verifyWaterAnimWrap(waterFrames, bakeart.Biome2Pal0); err != nil {
		t.Fatalf("verifyWaterAnimWrap failed: %v", err)
	}

	items := []struct {
		name           string
		c              *bakeart.Canvas
		tileWrapX      bool
		fullOpaqueRows int
		seamMask       uint8
	}{
		{"ground", buildGround16x6(), true, 6, bakeart.SeamLeft | bakeart.SeamRight | bakeart.SeamBottom},
		{"bridge", buildBridge2x2(), true, 1, bakeart.SeamLeft | bakeart.SeamRight},
		{"ledge", buildLedge3x2(), false, 0, 0},
		{"decorA", buildDecorA2x1(), false, 0, 0},
		{"decorB", buildDecorB2x2(), false, 0, 0},
		{"decorC", buildDecorC2x1(), true, 1, bakeart.SeamLeft | bakeart.SeamRight},
		{"shrine", buildShrine4x4(), false, 0, 0},
		{"tunnel", buildTunnel4x3(), false, 2, 0},
		{"pillar", buildPillar4x4(), false, 4, 0},
		{"hazard", buildHazard2x2(), true, 0, bakeart.SeamLeft | bakeart.SeamRight},
	}

	for _, it := range items {
		t.Run(it.name, func(t *testing.T) {
			if err := verifyTileCompleteness(it.name, it.c, it.fullOpaqueRows); err != nil {
				t.Fatalf("tile completeness failed: %v", err)
			}
			enc := bakeart.EncodePlaneRowMajor(it.c)
			if err := verifyPlaneRoundTrip(it.name, it.c, enc); err != nil {
				t.Fatalf("4bpp round-trip failed: %v", err)
			}
			audit := bakeart.AuditSpriteV2(it.c, bakeart.SelOutOpts{
				InkIdx:         1,
				MaxBlackExtPct: 35,
				AllowSeamMask:  it.seamMask,
			})
			if !audit.Pass {
				t.Fatalf("AuditSpriteV2 failed: %v", audit.Reasons)
			}
			if err := verifySelOutHygiene(it.name, it.c, it.tileWrapX); err != nil {
				t.Fatalf("sel-out hygiene failed: %v", err)
			}
		})
	}
}
