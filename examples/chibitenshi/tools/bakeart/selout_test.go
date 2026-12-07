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
	"image/color"
	"testing"
)

func TestV2PaprikaMultiSpriteRoundtrips(t *testing.T) {
	// 1. PiecesCatGirl64x64: 64 tiles = 2048 bytes (TL 0..15, TR 16..31, BL 32..47, BR 48..63)
	girl := NewCanvas(64, 64)
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			// Distinct pattern across all 4 quadrants.
			girl.Set(x, y, uint8(((x/8)*3+(y/8)*5+x+y)%15+1))
		}
	}
	rawGirl := EncodeMultiSprite(girl, PiecesCatGirl64x64)
	if len(rawGirl) != 2048 {
		t.Fatalf("PiecesCatGirl64x64 encoded to %d bytes, want 2048 (64 tiles)", len(rawGirl))
	}
	decGirl := DecodeMultiSprite(rawGirl, 64, 64, PiecesCatGirl64x64)
	for i := range girl.Pix {
		if girl.Pix[i] != decGirl.Pix[i] {
			t.Fatalf("PiecesCatGirl64x64 roundtrip mismatch at pix %d: got %d want %d", i, decGirl.Pix[i], girl.Pix[i])
		}
	}
	// Verify tile 16 starts at TR (32,0), tile 32 at BL (0,32), tile 48 at BR (32,32).
	if got := DecodeTile4bpp(rawGirl[16*32:17*32]).Get(0, 0); got != girl.Get(32, 0) {
		t.Fatalf("CatGirl64x64 TR tile 16 pixel (0,0) = %d, want %d", got, girl.Get(32, 0))
	}
	if got := DecodeTile4bpp(rawGirl[32*32:33*32]).Get(0, 0); got != girl.Get(0, 32) {
		t.Fatalf("CatGirl64x64 BL tile 32 pixel (0,0) = %d, want %d", got, girl.Get(0, 32))
	}
	if got := DecodeTile4bpp(rawGirl[48*32:49*32]).Get(0, 0); got != girl.Get(32, 32) {
		t.Fatalf("CatGirl64x64 BR tile 48 pixel (0,0) = %d, want %d", got, girl.Get(32, 32))
	}

	// 2. PiecesPureCat56x48: 42 tiles = 1344 bytes (TL 0..15, TR 16..27, BL 28..35, BR 36..41)
	cat := NewCanvas(56, 48)
	for y := 0; y < 48; y++ {
		for x := 0; x < 56; x++ {
			cat.Set(x, y, uint8(((x/8)*7+(y/8)*3+x*2+y)%15+1))
		}
	}
	rawCat := EncodeMultiSprite(cat, PiecesPureCat56x48)
	if len(rawCat) != 1344 {
		t.Fatalf("PiecesPureCat56x48 encoded to %d bytes, want 1344 (42 tiles)", len(rawCat))
	}
	decCat := DecodeMultiSprite(rawCat, 56, 48, PiecesPureCat56x48)
	for i := range cat.Pix {
		if cat.Pix[i] != decCat.Pix[i] {
			t.Fatalf("PiecesPureCat56x48 roundtrip mismatch at pix %d: got %d want %d", i, decCat.Pix[i], cat.Pix[i])
		}
	}
	// Verify tile 16 starts at TR (32,0), tile 28 at BL (0,32), tile 36 at BR (32,32).
	if got := DecodeTile4bpp(rawCat[16*32:17*32]).Get(0, 0); got != cat.Get(32, 0) {
		t.Fatalf("PureCat56x48 TR tile 16 pixel (0,0) = %d, want %d", got, cat.Get(32, 0))
	}
	if got := DecodeTile4bpp(rawCat[28*32:29*32]).Get(0, 0); got != cat.Get(0, 32) {
		t.Fatalf("PureCat56x48 BL tile 28 pixel (0,0) = %d, want %d", got, cat.Get(0, 32))
	}
	if got := DecodeTile4bpp(rawCat[36*32:37*32]).Get(0, 0); got != cat.Get(32, 32) {
		t.Fatalf("PureCat56x48 BR tile 36 pixel (0,0) = %d, want %d", got, cat.Get(32, 32))
	}
}

func TestAuditSelOutHarshBlackBoxFails(t *testing.T) {
	c := NewCanvas(24, 24)
	c.FillRect(5, 5, 14, 14, 12) // bright white body
	c.AutoOutline(1)             // harsh 100% pure-black outline

	a := AuditSelOut(c, SelOutOpts{})
	if a.Pass {
		t.Fatalf("expected harsh 100%% black outline to fail AuditSelOut, got Pass=true (pct=%d%%)", a.BlackExteriorPct)
	}
	if a.BlackExteriorPct != 100 {
		t.Fatalf("expected BlackExteriorPct=100, got %d", a.BlackExteriorPct)
	}
	if len(a.Reasons) == 0 {
		t.Fatalf("expected non-empty failure reasons")
	}
}

func TestAuditSelOutFlagsExteriorDoublesNotInteriorPupils(t *testing.T) {
	// Clean sel-out sprite with an intentional 2x2 black eye pupil inside the face.
	c := NewCanvas(24, 24)
	c.FillCircle(12, 12, 8, 5) // peach face
	// Intentional 2x2 black eye pupil deep inside the face (not touching transparent 0).
	c.FillRect(10, 10, 2, 2, 1)
	AutoSelOut(c, SelOutMapPal1, 1)

	cleanAudit := AuditSelOut(c, SelOutOpts{})
	if cleanAudit.ExtBlackDoubleCount != 0 {
		t.Fatalf("interior 2x2 eye pupil should NOT be flagged as exterior double, got %v", cleanAudit.ExtBlackDoubles)
	}
	if !cleanAudit.Pass {
		t.Fatalf("expected properly sel-outlined sprite with interior pupil to pass, got reasons: %v", cleanAudit.Reasons)
	}

	// Now inject a jagged 2x2 black exterior clump at the bottom-left outline.
	c.FillRect(3, 12, 2, 2, 1)
	badAudit := AuditSelOut(c, SelOutOpts{})
	if badAudit.Pass {
		t.Fatalf("expected exterior 2x2 black double to fail AuditSelOut")
	}
	if badAudit.ExtBlackDoubleCount == 0 {
		t.Fatalf("expected ExtBlackDoubleCount > 0, got 0")
	}

	// Prune the exterior double with a sel-out replacement.
	pruned := PruneExtBlackDoubles(c, 1, func(x, y int) uint8 { return 7 })
	if pruned == 0 {
		t.Fatalf("expected PruneExtBlackDoubles to modify at least 1 pixel")
	}
	fixedAudit := AuditSelOut(c, SelOutOpts{})
	if fixedAudit.ExtBlackDoubleCount != 0 {
		t.Fatalf("expected 0 exterior doubles after pruning, got %d (%v)", fixedAudit.ExtBlackDoubleCount, fixedAudit.ExtBlackDoubles)
	}
	// Verify interior eye pupil remained untouched.
	for dy := 0; dy < 2; dy++ {
		for dx := 0; dx < 2; dx++ {
			if c.Get(10+dx, 10+dy) != 1 {
				t.Fatalf("interior eye pupil at (%d,%d) was altered to %d", 10+dx, 10+dy, c.Get(10+dx, 10+dy))
			}
		}
	}
}

func TestAutoSelOutAndSoftenBlackOutline(t *testing.T) {
	// Multi-material sprite using Pal1Paprika: gold halo, white wing, peach cheek, sky tunic.
	c := NewCanvas(32, 32)
	c.FillRect(10, 4, 12, 3, 14)   // gold halo
	c.FillRect(4, 10, 6, 8, 12)    // white wing
	c.FillRect(10, 8, 12, 10, 5)   // peach face
	c.FillRect(10, 18, 12, 10, 10) // sky tunic

	AutoSelOut(c, SelOutMapPal1, 1)

	// Top of gold halo -> amber 15
	if got := c.Get(15, 3); got != 15 {
		t.Fatalf("halo top sel-out = %d, want 15 (amber)", got)
	}
	// Top & left of white wing -> periwinkle 13
	if got := c.Get(6, 9); got != 13 {
		t.Fatalf("wing top sel-out = %d, want 13 (periwinkle)", got)
	}
	if got := c.Get(3, 14); got != 13 {
		t.Fatalf("wing left sel-out = %d, want 13 (periwinkle)", got)
	}
	// Side of sky tunic -> deep sky 11
	if got := c.Get(22, 22); got != 11 {
		t.Fatalf("tunic right sel-out = %d, want 11 (deep sky)", got)
	}
	// Bottom underside of tunic -> deep ink 1
	if got := c.Get(15, 28); got != 1 {
		t.Fatalf("tunic bottom underside = %d, want 1 (ink)", got)
	}
	// Diagonal corner outside halo (9,3) must remain empty (zero corner bloat).
	if got := c.Get(9, 3); got != 0 {
		t.Fatalf("diagonal corner (9,3) = %d, want 0 (no L-corner bloat)", got)
	}

	v2 := AuditSpriteV2(c, SelOutOpts{})
	if !v2.Pass {
		t.Fatalf("AutoSelOut sprite failed AuditSpriteV2: %v", v2.Reasons)
	}

	// Now test SoftenBlackOutline on a harsh black-outlined Pal2Universal cloud/star sprite.
	cloud := NewCanvas(24, 24)
	cloud.FillEllipse(12, 12, 8, 6, 4) // snow white cloud (Pal2 [4])
	cloud.AutoOutline(1)               // harsh black outline
	before := AuditSelOut(cloud, SelOutOpts{})
	if before.Pass {
		t.Fatalf("harsh black cloud should fail before SoftenBlackOutline")
	}

	SoftenBlackOutline(cloud, SelOutMapPal2, 1)
	after := AuditSelOut(cloud, SelOutOpts{})
	if !after.Pass {
		t.Fatalf("cloud should pass after SoftenBlackOutline, got pct=%d%% doubles=%d reasons=%v",
			after.BlackExteriorPct, after.ExtBlackDoubleCount, after.Reasons)
	}
	// Top of cloud should now be periwinkle 5, bottom underside should preserve ink 1.
	if got := cloud.Get(12, 5); got != 5 {
		t.Fatalf("softened cloud top = %d, want 5 (periwinkle)", got)
	}
	if got := cloud.Get(12, 19); got != 1 {
		t.Fatalf("softened cloud bottom underside = %d, want 1 (ink)", got)
	}
}

func TestAuditSelOutAllowSeamMask(t *testing.T) {
	// Tile touching bottom canvas edge with black pixels along y=7.
	c := NewCanvas(8, 8)
	c.FillRect(1, 1, 6, 7, 12)
	for x := 1; x < 7; x++ {
		c.Set(x, 7, 1)
	}
	// Without SeamBottom, y=7 counts as exterior black pixels.
	noSeam := AuditSelOut(c, SelOutOpts{})
	withSeam := AuditSelOut(c, SelOutOpts{AllowSeamMask: SeamBottom})
	if withSeam.BlackExteriorPixels >= noSeam.BlackExteriorPixels {
		t.Fatalf("AllowSeamMask SeamBottom did not exclude bottom seam pixels: without=%d with=%d",
			noSeam.BlackExteriorPixels, withSeam.BlackExteriorPixels)
	}
}

func TestRenderSpriteContactSheetShowSelOutSizesAndBorders(t *testing.T) {
	// Clean 64x64, clean 56x48, clean 16x16, and failing harsh-black 8x8.
	bigGirl := NewCanvas(64, 64)
	bigGirl.FillCircle(32, 22, 16, 5)
	bigGirl.FillRect(20, 38, 24, 24, 10)
	AutoSelOut(bigGirl, SelOutMapPal1, 1)

	pureCat := NewCanvas(56, 48)
	pureCat.FillEllipse(28, 24, 18, 16, 3)
	AutoSelOut(pureCat, SelOutMapPal1, 1)

	star := NewCanvas(16, 16)
	star.FillCircle(8, 8, 5, 6)
	AutoSelOut(star, SelOutMapPal2, 1)

	harshSmall := NewCanvas(8, 8)
	harshSmall.FillRect(2, 2, 4, 4, 4)
	harshSmall.AutoOutline(1)

	rows := [][]QACell{
		{
			{Label: "GIRL 64X64", Canvas: bigGirl, Pal: Pal1Paprika, ShowBaseline: true, ShowSelOut: true},
			{Label: "CAT 56X48", Canvas: pureCat, Pal: Pal1Paprika, ShowBaseline: true, ShowSelOut: true},
		},
		{
			{Label: "STAR 16X16", Canvas: star, Pal: Pal2Universal, ShowBaseline: true, ShowSelOut: true},
			{Label: "HARSH 8X8", Canvas: harshSmall, Pal: Pal2Universal, ShowBaseline: true, ShowSelOut: true},
		},
	}

	img := RenderSpriteContactSheet("V2 SEL-OUT QA SHEET", rows, 4)
	if img.Bounds().Dx() < 500 || img.Bounds().Dy() < 400 {
		t.Fatalf("unexpected QA sheet size: %v", img.Bounds())
	}

	// Verify orange border pixel {255, 148, 32, 255} is present for the failing harshSmall cell.
	wantOrange := color.NRGBA{R: 255, G: 148, B: 32, A: 255}
	foundOrange := false
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y && !foundOrange; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.NRGBAAt(x, y) == wantOrange {
				foundOrange = true
				break
			}
		}
	}
	if !foundOrange {
		t.Fatalf("expected orange sel-out warning border for harsh-black cell in QA sheet")
	}
}
