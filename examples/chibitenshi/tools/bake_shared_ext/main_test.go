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

func TestStage1ExtraTilesHygieneAndRoundTrip(t *testing.T) {
	s1Tunnel := buildStage1Tunnel()
	s1Pillar := buildStage1Pillar()
	s1Hazard := buildStage1Hazard()

	if err := auditStage1ExtraTiles(s1Tunnel, s1Pillar, s1Hazard); err != nil {
		t.Fatalf("auditStage1ExtraTiles failed: %v", err)
	}

	// Verify AuditSpriteV2 <= 35% black exterior, 0 holes, 0 strays, 0 doubles.
	v2Tunnel := bakeart.AuditSpriteV2(s1Tunnel, bakeart.SelOutOpts{
		MaxBlackExtPct: 35,
		AllowSeamMask:  bakeart.SeamLeft | bakeart.SeamRight,
	})
	if !v2Tunnel.Pass {
		t.Fatalf("S1_TUNNEL AuditSpriteV2 failed: %v", v2Tunnel.Reasons)
	}
	v2Hazard := bakeart.AuditSpriteV2(s1Hazard, bakeart.SelOutOpts{
		MaxBlackExtPct: 35,
		AllowSeamMask:  bakeart.SeamBottom,
	})
	if !v2Hazard.Pass {
		t.Fatalf("S1_HAZARD AuditSpriteV2 failed: %v", v2Hazard.Reasons)
	}

	// Verify exact 1024-byte bank size (32 tiles) and 4bpp round-trip integrity.
	encT := bakeart.EncodePlaneRowMajor(s1Tunnel)
	encP := bakeart.EncodePlaneRowMajor(s1Pillar)
	encH := bakeart.EncodePlaneRowMajor(s1Hazard)
	if got := len(encT) + len(encP) + len(encH); got != 32*32 {
		t.Fatalf("stage1ExtraTiles len = %d, want 1024", got)
	}

	for _, tc := range []struct {
		name string
		c    *bakeart.Canvas
		enc  []byte
	}{
		{"S1_TUNNEL", s1Tunnel, encT},
		{"S1_PILLAR", s1Pillar, encP},
		{"S1_HAZARD", s1Hazard, encH},
	} {
		dec := bakeart.DecodePlaneRowMajor(tc.enc, tc.c.W/8, tc.c.H/8)
		if !bytes.Equal(dec.Pix, tc.c.Pix) {
			t.Fatalf("%s 4bpp plane round-trip mismatch", tc.name)
		}
	}
}

func TestDlgBox9SliceSeamsAndArrow(t *testing.T) {
	dlg := buildDlgBoxTiles()
	tl, top, tr, left, right, bl, bot, br := dlg[0], dlg[1], dlg[2], dlg[3], dlg[4], dlg[5], dlg[6], dlg[7]

	// Check 4bpp sprite round-trip and exact 32B/tile encoding.
	for i, tile := range dlg {
		enc := bakeart.EncodeSpriteColMajor(tile)
		if len(enc) != 32 {
			t.Fatalf("dlgTiles[%d] encoded len = %d, want 32", i, len(enc))
		}
		dec := bakeart.DecodeSpriteColMajor(enc, 1, 1)
		if !bytes.Equal(dec.Pix, tile.Pix) {
			t.Fatalf("dlgTiles[%d] 4bpp round-trip mismatch", i)
		}
	}

	// Check pixel-perfect seam continuity between corners and edges.
	for y := 0; y < 8; y++ {
		if tl.Get(7, y) != top.Get(0, y) {
			t.Fatalf("TL->T seam mismatch at y=%d: got %d vs %d", y, tl.Get(7, y), top.Get(0, y))
		}
		if top.Get(7, y) != tr.Get(0, y) {
			t.Fatalf("T->TR seam mismatch at y=%d: got %d vs %d", y, top.Get(7, y), tr.Get(0, y))
		}
		if bl.Get(7, y) != bot.Get(0, y) {
			t.Fatalf("BL->B seam mismatch at y=%d: got %d vs %d", y, bl.Get(7, y), bot.Get(0, y))
		}
		if bot.Get(7, y) != br.Get(0, y) {
			t.Fatalf("B->BR seam mismatch at y=%d: got %d vs %d", y, bot.Get(7, y), br.Get(0, y))
		}
	}
	for x := 0; x < 8; x++ {
		if tl.Get(x, 7) != left.Get(x, 0) {
			t.Fatalf("TL->L seam mismatch at x=%d: got %d vs %d", x, tl.Get(x, 7), left.Get(x, 0))
		}
		if left.Get(x, 7) != bl.Get(x, 0) {
			t.Fatalf("L->BL seam mismatch at x=%d: got %d vs %d", x, left.Get(x, 7), bl.Get(x, 0))
		}
		if tr.Get(x, 7) != right.Get(x, 0) {
			t.Fatalf("TR->R seam mismatch at x=%d: got %d vs %d", x, tr.Get(x, 7), right.Get(x, 0))
		}
		if right.Get(x, 7) != br.Get(x, 0) {
			t.Fatalf("R->BR seam mismatch at x=%d: got %d vs %d", x, right.Get(x, 7), br.Get(x, 0))
		}
	}

	// Verify smooth pastel fill index 11 (0xB) on interior edges.
	if top.Get(0, 7) != 11 || bot.Get(0, 0) != 11 || left.Get(7, 0) != 11 || right.Get(0, 0) != 11 {
		t.Fatalf("dialogue 9-slice interior fill must be Pal 3 index 11")
	}

	// Verify tileDlgArrow (849, Pal 2): 100% opaque (64/64) and 4bpp round-trip exact.
	arrow := buildDlgArrow()
	if got := arrow.AuditSprite().NonZeroPixels; got != 64 {
		t.Fatalf("tileDlgArrow NonZeroPixels = %d, want 64 (opaque)", got)
	}
	encArr := bakeart.EncodeSpriteColMajor(arrow)
	if len(encArr) != 32 {
		t.Fatalf("tileDlgArrow encoded len = %d, want 32", len(encArr))
	}
	if decArr := bakeart.DecodeSpriteColMajor(encArr, 1, 1); !bytes.Equal(decArr.Pix, arrow.Pix) {
		t.Fatalf("tileDlgArrow 4bpp round-trip mismatch")
	}
}
