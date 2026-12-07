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

package bakeart

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAllBiomePal3HUDLocks(t *testing.T) {
	pals := []struct {
		name string
		pal  [16][3]uint8
	}{
		{"Stage1Pal3", Stage1Pal3},
		{"Biome2Pal3", Biome2Pal3},
		{"Biome3Pal3", Biome3Pal3},
		{"Biome4Pal3", Biome4Pal3},
		{"Biome5Pal3", Biome5Pal3},
	}
	for _, tc := range pals {
		if err := VerifyPal3HUDLock(tc.pal); err != nil {
			t.Errorf("%s failed HUD lock: %v", tc.name, err)
		}
	}
	bad := Stage1Pal3
	bad[11] = [3]uint8{0, 0, 0}
	if err := VerifyPal3HUDLock(bad); err == nil {
		t.Errorf("expected error for broken HUD lock, got nil")
	}
}

func TestCanvasHygieneAndPrimitives(t *testing.T) {
	c := NewCanvas(24, 24)
	c.FillRect(4, 4, 12, 12, 6)
	c.Set(8, 8, 0)  // interior hole
	c.Set(22, 2, 7) // isolated stray pixel
	c.Set(0, 20, 7)
	c.Set(1, 20, 7) // 2px stray sliver

	a := c.AuditSprite()
	if a.InteriorHoleCount != 1 {
		t.Fatalf("expected 1 interior hole, got %d", a.InteriorHoleCount)
	}
	if a.StrayPixelCount != 3 {
		t.Fatalf("expected 3 stray pixels (1+2), got %d", a.StrayPixelCount)
	}

	filled := c.FillInteriorHoles(6)
	if filled != 1 || c.Get(8, 8) != 6 {
		t.Fatalf("FillInteriorHoles failed: filled=%d val=%d", filled, c.Get(8, 8))
	}
	removed := c.RemoveStrayPixels()
	if removed != 3 {
		t.Fatalf("RemoveStrayPixels removed %d, want 3", removed)
	}
	a2 := c.AuditSprite()
	if a2.InteriorHoleCount != 0 || a2.StrayPixelCount != 0 {
		t.Fatalf("expected clean sprite after fixes, got holes=%d strays=%d", a2.InteriorHoleCount, a2.StrayPixelCount)
	}

	c.AutoOutline(1)
	if c.Get(3, 4) != 1 || c.Get(4, 4) != 6 {
		t.Fatalf("AutoOutline did not preserve fill or add border: (3,4)=%d (4,4)=%d", c.Get(3, 4), c.Get(4, 4))
	}
}

func TestTileEncodeDecodeRoundtrips(t *testing.T) {
	// Row-major plane
	plane := NewCanvas(32, 24)
	plane.FillEllipse(16, 12, 10, 7, 9)
	plane.DrawLine(0, 0, 31, 23, 14)
	rawPlane := EncodePlaneRowMajor(plane)
	decPlane := DecodePlaneRowMajor(rawPlane, 4, 3)
	for i := range plane.Pix {
		if plane.Pix[i] != decPlane.Pix[i] {
			t.Fatalf("plane roundtrip mismatch at %d: got %d want %d", i, decPlane.Pix[i], plane.Pix[i])
		}
	}

	// Col-major single sprite
	spr := NewCanvas(24, 32)
	spr.FillCircle(12, 16, 9, 12)
	rawSpr := EncodeSpriteColMajor(spr)
	decSpr := DecodeSpriteColMajor(rawSpr, 3, 4)
	for i := range spr.Pix {
		if spr.Pix[i] != decSpr.Pix[i] {
			t.Fatalf("sprite roundtrip mismatch at %d", i)
		}
	}

	// Multi-sprite 56x56
	hero := NewCanvas(56, 56)
	hero.FillTriangle(10, 50, 28, 6, 48, 50, 10)
	rawHero := EncodeMultiSprite(hero, PiecesCatGirl56x56)
	if len(rawHero) != 49*32 {
		t.Fatalf("expected 49*32=%d bytes, got %d", 49*32, len(rawHero))
	}
	decHero := DecodeMultiSprite(rawHero, 56, 56, PiecesCatGirl56x56)
	for i := range hero.Pix {
		if hero.Pix[i] != decHero.Pix[i] {
			t.Fatalf("multisprite roundtrip mismatch at %d", i)
		}
	}
}

func TestDeduplicatePanorama(t *testing.T) {
	p := NewCanvas(256, 160)
	p.Fill(1)
	p.FillRect(0, 80, 256, 80, 2)
	m, b, n, err := DeduplicatePanorama(p, 308)
	if err != nil {
		t.Fatalf("DeduplicatePanorama failed: %v", err)
	}
	if n != 2 || len(b) != 64 {
		t.Fatalf("expected 2 unique tiles (64 bytes), got %d (%d bytes)", n, len(b))
	}
	if m[0][0] != 1 || m[19][0] != 2 {
		t.Fatalf("unexpected tile indices: top=%d bottom=%d", m[0][0], m[19][0])
	}
}

func TestRemoveEdgeSliversAndWriteFormattedGo(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	// Interior solid subject (5x5 = 25 px, does not touch border).
	for y := 5; y < 10; y++ {
		for x := 5; x < 10; x++ {
			img.SetNRGBA(x, y, color.NRGBA{200, 100, 50, 255})
		}
	}
	// Small 2-pixel sliver touching the left edge.
	img.SetNRGBA(0, 2, color.NRGBA{255, 0, 0, 255})
	img.SetNRGBA(1, 2, color.NRGBA{255, 0, 0, 255})

	removed := RemoveEdgeSliversNRGBA(img, 4)
	if removed != 2 {
		t.Fatalf("RemoveEdgeSliversNRGBA removed %d px, want 2", removed)
	}
	if img.NRGBAAt(0, 2).A != 0 || img.NRGBAAt(1, 2).A != 0 {
		t.Fatalf("edge sliver pixels were not cleared")
	}
	if img.NRGBAAt(7, 7).A != 255 {
		t.Fatalf("interior subject pixel was unexpectedly cleared")
	}

	out := filepath.Join(t.TempDir(), "sub", "gen.go")
	if err := WriteFormattedGo(out, []byte("package p\nconst   x=1\n")); err != nil {
		t.Fatalf("WriteFormattedGo failed: %v", err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read written file: %v", err)
	}
	if !strings.Contains(string(got), "const x = 1") {
		t.Fatalf("expected formatted Go output, got:\n%s", got)
	}
}

func TestRenderBiomeQASheetSmoke(t *testing.T) {
	p := NewCanvas(256, 160)
	p.Fill(1)
	bgMap, bgTiles, _, err := DeduplicatePanorama(p, 308)
	if err != nil {
		t.Fatalf("dedup: %v", err)
	}
	water := make([]byte, 4*12*32)
	fg := make([]byte, 130*32)
	extra := make([]byte, 32*32)
	img := RenderBiomeQASheet("TEST BIOME", Stage1Pal0, Stage1Pal3, bgMap, bgTiles, water, fg, extra)
	if img.Bounds().Dx() < 1024 || img.Bounds().Dy() < 600 {
		t.Fatalf("unexpected biome QA sheet dimensions: %v", img.Bounds())
	}
}
