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

//go:build !chibiten_md

package ebitenrt

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/internal/bake"
	"github.com/danicat/chibiten/internal/hal/md"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

func mustWritePNG(t *testing.T, dir, name string, img image.Image) string {
	t.Helper()
	p := filepath.Join(dir, name)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png %s: %v", name, err)
	}
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write png %s: %v", name, err)
	}
	return p
}

func mustWriteToneWAV(t *testing.T, dir, name string, sampleRate int, freqHz float64, frames int) string {
	t.Helper()
	numSamples := (sampleRate * frames) / 60
	pcm := make([]int16, numSamples)
	for i := 0; i < numSamples; i++ {
		s := math.Sin(2.0 * math.Pi * freqHz * float64(i) / float64(sampleRate))
		pcm[i] = int16(s * 24000.0)
	}
	dataBytes := uint32(numSamples * 2)
	buf := make([]byte, 44+dataBytes)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], 36+dataBytes)
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], 1)
	binary.LittleEndian.PutUint32(buf[24:28], uint32(sampleRate))
	binary.LittleEndian.PutUint32(buf[28:32], uint32(sampleRate*2))
	binary.LittleEndian.PutUint16(buf[32:34], 2)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], dataBytes)
	for i, s := range pcm {
		binary.LittleEndian.PutUint16(buf[44+i*2:46+i*2], uint16(s))
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, buf, 0o644); err != nil {
		t.Fatalf("write wav %s: %v", name, err)
	}
	return p
}

func bakeToRuntimeAssets(t *testing.T, set *bake.DirectiveBakeSet) ([]AssetDesc, []byte, *[4][16]uint16) {
	t.Helper()
	assets := make([]AssetDesc, len(set.Assets)+1)
	assets[0] = AssetDesc{Role: RoleNone}
	for _, a := range set.Assets {
		var desc AssetDesc
		desc.Role = a.Role
		desc.Pal = a.Spec.Palette
		if a.Spec.Priority {
			desc.Flags |= FlagPrio
		}
		if a.Spec.Shadow {
			desc.Flags |= FlagShadow
		}
		if a.Spec.Highlight {
			desc.Flags |= FlagHighlight
		}
		switch a.Spec.HScroll {
		case md.HScrollCell:
			desc.Flags |= FlagHCell
		case md.HScrollLine:
			desc.Flags |= FlagHLine
		}
		if a.Spec.VScroll == md.VScroll2Tile {
			desc.Flags |= FlagV2Tile
		}
		switch {
		case a.Plane != nil:
			desc.WidthPx = uint16(a.Plane.TilesW * 8)
			desc.HeightPx = uint16(a.Plane.TilesH * 8)
			desc.MapW = uint16(a.Plane.TilesW)
			desc.MapH = uint16(a.Plane.TilesH)
			desc.DataWords = a.Plane.NametableWords
		case a.Sprite != nil:
			// Use frame/sheet sizes from image bounds.
			raw, err := os.ReadFile(a.FilePath)
			if err != nil {
				t.Fatalf("read sprite %s: %v", a.FilePath, err)
			}
			img, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("decode sprite %s: %v", a.FilePath, err)
			}
			desc.WidthPx = uint16(img.Bounds().Dx())
			desc.HeightPx = uint16(img.Bounds().Dy())
			desc.FrameW = a.Sprite.FrameW
			desc.FrameH = a.Sprite.FrameH
			desc.FirstTile = a.Sprite.StartTile
			desc.TileCount = a.Sprite.TileCount
		case a.Audio != nil:
			desc.AudioFmt = uint8(a.Audio.Format)
			desc.AudioRate = uint16(a.Audio.SampleRate)
			desc.AudioBytes = a.Audio.Data
		}
		assets[a.AssetID] = desc
	}
	pals := set.Palettes
	return assets, set.TileBytes, &pals
}

func pixelAt(vdp *ebitenhost.VDPRenderer, x, y int) (r, g, b, a uint8) {
	off := (y*ebitenhost.ScreenWidth + x) * 4
	return vdp.FrameRGBA[off], vdp.FrameRGBA[off+1], vdp.FrameRGBA[off+2], vdp.FrameRGBA[off+3]
}

func TestGeoMAndColorScaleTransforms(t *testing.T) {
	var g GeoM
	g.Translate(10, 20)
	if g.TX != 10 || g.TY != 20 || g.FlipX || g.FlipY {
		t.Fatalf("unexpected translate result: %+v", g)
	}
	g.Reset()
	if g != (GeoM{}) {
		t.Fatalf("Reset did not zero GeoM: %+v", g)
	}

	// Standard Ebitengine HFlip around origin shifted to (x, y):
	// Scale(-1, 1); Translate(x+w, y) -> drawX = TX - w = x.
	g.Scale(-1, 1)
	g.Translate(100+16, 40)
	if !g.FlipX || g.FlipY || g.TX != 116 || g.TY != 40 {
		t.Fatalf("unexpected Scale(-1,1)+Translate result: %+v", g)
	}

	// Center-pivot HFlip: Translate(-w/2, 0); Scale(-1, 1); Translate(x+w/2, y) -> TX = x+w.
	g.Reset()
	g.Translate(-8, 0)
	g.Scale(-1, 1)
	g.Translate(100+8, 40)
	if !g.FlipX || g.TX != 116 || g.TY != 40 {
		t.Fatalf("unexpected center-pivot flip result: %+v", g)
	}

	// Double Scale(-1, -1) restores FlipX/FlipY.
	g.Scale(-1, -1)
	if g.FlipX || !g.FlipY || g.TX != -116 || g.TY != -40 {
		t.Fatalf("unexpected second scale result: %+v", g)
	}

	var cs ColorScale
	cs.Scale(128, 255, 64, 255)
	if !cs.Active || cs.R != 128 || cs.G != 255 || cs.B != 64 {
		t.Fatalf("unexpected ColorScale.Scale: %+v", cs)
	}
	cs.Scale(128, 128, 255, 255)
	if cs.R != 64 || cs.G != 128 || cs.B != 64 {
		t.Fatalf("unexpected chained ColorScale.Scale: %+v", cs)
	}
	cs.Reset()
	if cs.Active || cs != (ColorScale{}) {
		t.Fatalf("ColorScale.Reset failed: %+v", cs)
	}
}

func TestDecodeCookieValidationAndBounds(t *testing.T) {
	assets := []AssetDesc{
		{Role: RoleNone},
		{Role: RoleSprite, WidthPx: 64, HeightPx: 32, FrameW: 16, FrameH: 16},
		{Role: RoleSFX, AudioFmt: AudioFmtPSG, AudioBytes: []byte{AudioOpEnd}},
	}
	Boot(assets, nil, nil)

	spCookie := bake.MakeAssetCookie(1, RoleSprite, 0)
	sp := DecodeAsset(spCookie[:])
	if sp.AssetID != 1 || sp.SubW != 64 || sp.SubH != 32 {
		t.Fatalf("unexpected DecodeAsset handle: %+v", sp)
	}
	sub := SubImage(sp, 16, 0, 32, 16)
	x0, y0, x1, y1 := Bounds(sub)
	if x0 != 0 || y0 != 0 || x1 != 16 || y1 != 16 {
		t.Fatalf("unexpected SubImage bounds: (%d,%d,%d,%d)", x0, y0, x1, y1)
	}
	sx0, sy0, sx1, sy1 := Bounds(ScreenImage())
	if sx0 != 0 || sy0 != 0 || sx1 != 320 || sy1 != 224 {
		t.Fatalf("unexpected ScreenImage bounds: (%d,%d,%d,%d)", sx0, sy0, sx1, sy1)
	}

	sfxCookie := bake.MakeAssetCookie(2, RoleSFX, 0)
	if got := DecodeAudio(sfxCookie[:]); got != 2 {
		t.Fatalf("DecodeAudio got %d want 2", got)
	}

	assertPanic := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Fatalf("%s: expected panic", name)
			}
		}()
		fn()
	}
	assertPanic("bad magic", func() { DecodeAsset([]byte("BAD!0001")) })
	assertPanic("short cookie", func() { DecodeAsset([]byte("CHBA")) })
	assertPanic("out of range ID", func() {
		bad := bake.MakeAssetCookie(99, RoleSprite, 0)
		DecodeAsset(bad[:])
	})
	assertPanic("DecodeAsset on SFX", func() { DecodeAsset(sfxCookie[:]) })
	assertPanic("DecodeAudio on Sprite", func() { DecodeAudio(spCookie[:]) })
}

func TestPlaneStreamingBandParallaxWindowSpritesAndColorScale(t *testing.T) {
	dir := t.TempDir()

	// 1. Plane A (768x224 = 96x28 tiles): solid color blocks at columns 0, 40, and 80.
	planeAImg := image.NewNRGBA(image.Rect(0, 0, 768, 224))
	cRed := color.NRGBA{R: 224, G: 0, B: 0, A: 255}
	cGreen := color.NRGBA{R: 0, G: 224, B: 0, A: 255}
	cBlue := color.NRGBA{R: 0, G: 0, B: 224, A: 255}
	fillBlock := func(img *image.NRGBA, x0, y0, w, h int, c color.NRGBA) {
		for y := y0; y < y0+h; y++ {
			for x := x0; x < x0+w; x++ {
				img.SetNRGBA(x, y, c)
			}
		}
	}
	fillBlock(planeAImg, 0, 40, 8, 8, cRed)
	fillBlock(planeAImg, 320, 40, 8, 8, cGreen)
	fillBlock(planeAImg, 640, 40, 8, 8, cBlue)
	planeAPath := mustWritePNG(t, dir, "stage.png", planeAImg)

	// 2. Plane B (512x224) with two distinct horizontal bands at y=64..72 (row 8) and y=96..104 (row 12).
	planeBImg := image.NewNRGBA(image.Rect(0, 0, 512, 224))
	cYellow := color.NRGBA{R: 224, G: 224, B: 0, A: 255}
	cCyan := color.NRGBA{R: 0, G: 224, B: 224, A: 255}
	fillBlock(planeBImg, 16, 64, 8, 8, cYellow)
	fillBlock(planeBImg, 32, 96, 8, 8, cCyan)
	planeBPath := mustWritePNG(t, dir, "bg.png", planeBImg)

	// 3. Window (320x24): top HUD bar filled with magenta.
	winImg := image.NewNRGBA(image.Rect(0, 0, 320, 24))
	cMagenta := color.NRGBA{R: 224, G: 0, B: 224, A: 255}
	fillBlock(winImg, 0, 0, 320, 24, cMagenta)
	winPath := mustWritePNG(t, dir, "hud.png", winImg)

	// 4. Sprite (96x40, frame=48x40 -> 2 frames > 32x32 testing multi-chunk + HFlip):
	// Frame 0: left 8x8 white at (0,0), right 8x8 orange at (40,0).
	// Frame 1: solid purple 48x40.
	spImg := image.NewNRGBA(image.Rect(0, 0, 96, 40))
	cWhite := color.NRGBA{R: 224, G: 224, B: 224, A: 255}
	cOrange := color.NRGBA{R: 224, G: 128, B: 0, A: 255}
	cPurple := color.NRGBA{R: 160, G: 32, B: 224, A: 255}
	fillBlock(spImg, 0, 0, 8, 8, cWhite)
	fillBlock(spImg, 40, 0, 8, 8, cOrange)
	fillBlock(spImg, 48, 0, 48, 40, cPurple)
	spPath := mustWritePNG(t, dir, "sprite.png", spImg)

	set, err := bake.BakeDirectiveAssets([]bake.DirectiveAssetInput{
		{
			VarName:  "stagePNG",
			FilePath: planeAPath,
			Spec:     bake.DirectiveSpec{Kind: bake.DirectivePlane, Plane: bake.PlaneRoleA, Palette: 0},
		},
		{
			VarName:  "bgPNG",
			FilePath: planeBPath,
			Spec:     bake.DirectiveSpec{Kind: bake.DirectivePlane, Plane: bake.PlaneRoleB, Palette: 1, HScroll: md.HScrollCell},
		},
		{
			VarName:  "hudPNG",
			FilePath: winPath,
			Spec:     bake.DirectiveSpec{Kind: bake.DirectivePlane, Plane: bake.PlaneRoleWindow, Palette: 2, Priority: true},
		},
		{
			VarName:  "spPNG",
			FilePath: spPath,
			Spec:     bake.DirectiveSpec{Kind: bake.DirectiveSprite, Palette: 3, FrameW: 48, FrameH: 40, Priority: true, Shadow: true},
		},
	}, int(md.MaxVRAMTiles))
	if err != nil {
		t.Fatalf("BakeDirectiveAssets failed: %v", err)
	}

	assets, tileBytes, palettes := bakeToRuntimeAssets(t, set)
	Boot(assets, tileBytes, palettes)

	cStage := set.ByVar["stagePNG"].Cookie
	cBG := set.ByVar["bgPNG"].Cookie
	cHUD := set.ByVar["hudPNG"].Cookie
	cSp := set.ByVar["spPNG"].Cookie

	stageH := DecodeAsset(cStage[:])
	bgH := DecodeAsset(cBG[:])
	hudH := DecodeAsset(cHUD[:])
	spH := DecodeAsset(cSp[:])

	camX := int16(0)
	flipSprite := false
	fadeHalf := false
	justPressedSeen := false

	adapter := NewHeadlessAdapter(
		func() error {
			if KeyPressed(uint16(input.BtnRight)) {
				camX += 8
			}
			if KeyJustPressed(uint16(input.BtnA)) {
				justPressedSeen = true
			}
			return nil
		},
		func(screen ImageHandle) {
			Fill(32, 64, 192)

			var opA DrawImageOptions
			opA.GeoM.Translate(-camX, 0)
			if fadeHalf {
				opA.ColorScale.Scale(128, 128, 128, 255)
			}
			DrawImage(stageH, &opA)

			// Two parallax bands on Plane B:
			// y=64..72 scrolled by 16px (yellow block at x=16 appears at x=0)
			// y=96..104 scrolled by 24px (cyan block at x=32 appears at x=8)
			band1 := SubImage(bgH, 0, 64, 512, 72)
			var opB1 DrawImageOptions
			opB1.GeoM.Translate(-16, 64)
			DrawImage(band1, &opB1)

			band2 := SubImage(bgH, 0, 96, 512, 104)
			var opB2 DrawImageOptions
			opB2.GeoM.Translate(-24, 96)
			DrawImage(band2, &opB2)

			DrawImage(hudH, nil)

			frame0 := SubImage(spH, 0, 0, 48, 40)
			var opS DrawImageOptions
			if flipSprite {
				opS.GeoM.Scale(-1, 1)
				opS.GeoM.Translate(100+48, 120)
			} else {
				opS.GeoM.Translate(100, 120)
			}
			DrawImage(frame0, &opS)
		},
		func(w, h int) (int, int) {
			return chibiten.ScreenWidth, chibiten.ScreenHeight
		},
	)

	host := chibiten.NewHeadlessHost(adapter)
	if err := host.Step(input.BtnA, 0); err != nil {
		t.Fatalf("Step 0 failed: %v", err)
	}
	if !justPressedSeen {
		t.Fatalf("KeyJustPressed(BtnA) did not trigger")
	}

	// Verify HighlightShadow was enabled by FlagShadow on sprite.
	if !host.VDP.HighlightShadow {
		t.Fatalf("expected HighlightShadow enabled for FlagShadow sprite")
	}

	// Verify Window HUD rendered magenta at (4, 4) with 0 sprites needed.
	r, g, b, _ := pixelAt(host.VDP, 4, 4)
	if r < 180 || g > 40 || b < 180 {
		t.Fatalf("expected magenta Window HUD at (4,4), got rgb=(%d,%d,%d)", r, g, b)
	}

	// Verify Fill(32, 64, 192) -> BGR333(1, 2, 6) backdrop at empty pixel (200, 200)
	// Note HighlightShadow dims non-prio pixels by >> 1, so check backdrop CRAM directly.
	if got := host.VDP.CRAM[0][0]; got != md.PackBGR333(1, 2, 6) {
		t.Fatalf("expected CRAM[0][0]=%04x, got %04x", md.PackBGR333(1, 2, 6), got)
	}

	// Verify Plane A at camX=0 shows red block at (4, 44).
	r, g, b, _ = pixelAt(host.VDP, 4, 44)
	if r < 90 || g > 20 || b > 20 {
		t.Fatalf("expected red Plane A block at (4,44), got rgb=(%d,%d,%d)", r, g, b)
	}

	// Verify Plane B band 1 (yellow at x=16, scrolled -16 -> screen x=0..7, y=64..71).
	r, g, b, _ = pixelAt(host.VDP, 4, 68)
	if r < 90 || g < 90 || b > 20 {
		t.Fatalf("expected yellow Plane B band 1 at (4,68), got rgb=(%d,%d,%d)", r, g, b)
	}
	// Verify Plane B band 2 (cyan at x=32, scrolled -24 -> screen x=8..15, y=96..103).
	r, g, b, _ = pixelAt(host.VDP, 12, 100)
	if r > 20 || g < 90 || b < 90 {
		t.Fatalf("expected cyan Plane B band 2 at (12,100), got rgb=(%d,%d,%d)", r, g, b)
	}

	// Verify unflipped 48x40 prio sprite at (100, 120): white at (104, 124), orange at (144, 124).
	r, g, b, _ = pixelAt(host.VDP, 104, 124)
	if r < 200 || g < 200 || b < 200 {
		t.Fatalf("expected white sprite left edge at (104,124), got rgb=(%d,%d,%d)", r, g, b)
	}
	r, g, b, _ = pixelAt(host.VDP, 144, 124)
	if r < 200 || g < 100 || g > 180 || b > 20 {
		t.Fatalf("expected orange sprite right edge at (144,124), got rgb=(%d,%d,%d)", r, g, b)
	}

	// Step camera right across 640px (80 steps of 8px) to prove nametable ring buffer column streaming!
	flipSprite = true
	fadeHalf = true
	for i := 0; i < 80; i++ {
		if err := host.Step(input.BtnRight, 0); err != nil {
			t.Fatalf("Step scroll %d failed: %v", i, err)
		}
	}
	// At camX=640, blue block at world x=640 must appear at screen (4, 44), scaled by 50% ColorScale!
	r, g, b, _ = pixelAt(host.VDP, 4, 44)
	if r > 20 || g > 20 || b == 0 {
		t.Fatalf("expected streamed blue Plane A block at camX=640 (4,44), got rgb=(%d,%d,%d)", r, g, b)
	}
	// Check CRAM palette 0 entries were scaled down compared to unscaled base palette.
	pal0Color := host.VDP.CRAM[0][1]
	if pal0Color >= palettes[0][1] {
		t.Fatalf("expected ColorScale to dim CRAM[0][1] below %04x, got %04x", palettes[0][1], pal0Color)
	}

	// Disable ColorScale and verify palette restores cleanly.
	fadeHalf = false
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step restore failed: %v", err)
	}
	if host.VDP.CRAM[0][1] != palettes[0][1] {
		t.Fatalf("expected ColorScale restore CRAM[0][1]=%04x, got %04x", palettes[0][1], host.VDP.CRAM[0][1])
	}

	// Verify HFlipped 48x40 sprite: orange is now on left (104, 124) and white on right (144, 124)!
	r, g, b, _ = pixelAt(host.VDP, 104, 124)
	if r < 200 || g < 100 || g > 180 || b > 20 {
		t.Fatalf("expected flipped orange sprite at (104,124), got rgb=(%d,%d,%d)", r, g, b)
	}
	r, g, b, _ = pixelAt(host.VDP, 144, 124)
	if r < 200 || g < 200 || b < 200 {
		t.Fatalf("expected flipped white sprite at (144,124), got rgb=(%d,%d,%d)", r, g, b)
	}

	// Scroll back left all the way to camX=0 and verify red block re-streams cleanly.
	for i := 0; i < 80; i++ {
		camX -= 8
		if err := host.Step(0, 0); err != nil {
			t.Fatalf("Step scroll back %d failed: %v", i, err)
		}
	}
	r, g, b, _ = pixelAt(host.VDP, 4, 44)
	if r < 90 || g > 20 || b > 20 {
		t.Fatalf("expected red Plane A block restored at camX=0 (4,44), got rgb=(%d,%d,%d)", r, g, b)
	}
}

func TestSetActiveScreenZeroAllocAndBottomWindowHScrollLine(t *testing.T) {
	dir := t.TempDir()
	fillRect := func(img *image.NRGBA, x0, y0, w, h int, c color.NRGBA) {
		for y := y0; y < y0+h; y++ {
			for x := x0; x < x0+w; x++ {
				img.SetNRGBA(x, y, c)
			}
		}
	}

	planeB := image.NewNRGBA(image.Rect(0, 0, 512, 224))
	fillRect(planeB, 16, 32, 8, 8, color.NRGBA{R: 0, G: 224, B: 64, A: 255})
	planeBPath := mustWritePNG(t, dir, "bg_line.png", planeB)

	winImg := image.NewNRGBA(image.Rect(0, 0, 320, 24))
	fillRect(winImg, 0, 0, 320, 24, color.NRGBA{R: 224, G: 224, B: 0, A: 255})
	winPath := mustWritePNG(t, dir, "hud_bot.png", winImg)

	spImg := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	fillRect(spImg, 0, 0, 16, 16, color.NRGBA{R: 224, G: 64, B: 64, A: 255})
	spPath := mustWritePNG(t, dir, "sp16.png", spImg)

	set, err := bake.BakeDirectiveAssets([]bake.DirectiveAssetInput{
		{
			VarName:  "bgLine",
			FilePath: planeBPath,
			Spec:     bake.DirectiveSpec{Kind: bake.DirectivePlane, Plane: bake.PlaneRoleB, Palette: 0, HScroll: md.HScrollLine},
		},
		{
			VarName:  "hudBot",
			FilePath: winPath,
			Spec:     bake.DirectiveSpec{Kind: bake.DirectivePlane, Plane: bake.PlaneRoleWindow, Palette: 1, Priority: true},
		},
		{
			VarName:  "sp16",
			FilePath: spPath,
			Spec:     bake.DirectiveSpec{Kind: bake.DirectiveSprite, Palette: 2, FrameW: 16, FrameH: 16},
		},
	}, int(md.MaxVRAMTiles))
	if err != nil {
		t.Fatalf("BakeDirectiveAssets failed: %v", err)
	}

	assets, tileBytes, palettes := bakeToRuntimeAssets(t, set)
	Boot(assets, tileBytes, palettes)
	bgH := DecodeAsset(set.ByVar["bgLine"].Cookie[:])
	hudH := DecodeAsset(set.ByVar["hudBot"].Cookie[:])
	spH := DecodeAsset(set.ByVar["sp16"].Cookie[:])

	var releasedSeen bool
	adapter := NewHeadlessAdapter(
		func() error {
			if KeyJustReleased(uint16(input.BtnB)) {
				releasedSeen = true
			}
			return nil
		},
		func(screen ImageHandle) {
			band := SubImage(bgH, 0, 32, 512, 40)
			var opB DrawImageOptions
			opB.GeoM.Translate(-16, 32)
			DrawImage(band, &opB)

			var opW DrawImageOptions
			opW.GeoM.Translate(0, 200)
			DrawImage(hudH, &opW)

			var opS DrawImageOptions
			opS.GeoM.Translate(40, 60)
			DrawImage(spH, &opS)
		},
		nil,
	)

	host := chibiten.NewHeadlessHost(adapter)
	if err := host.Step(input.BtnB, 0); err != nil {
		t.Fatalf("Step press failed: %v", err)
	}
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step release failed: %v", err)
	}
	if !releasedSeen {
		t.Fatalf("KeyJustReleased(BtnB) did not trigger")
	}

	// Verify HScrollLine scrolled y=32..39 by 16px (green at x=16 appears at x=4).
	r, g, b, _ := pixelAt(host.VDP, 4, 36)
	if r > 20 || g < 200 || b > 90 {
		t.Fatalf("expected green HScrollLine pixel at (4,36), got rgb=(%d,%d,%d)", r, g, b)
	}
	// Verify bottom Window HUD rendered yellow at y=204.
	r, g, b, _ = pixelAt(host.VDP, 10, 204)
	if r < 200 || g < 200 || b > 20 {
		t.Fatalf("expected yellow bottom Window HUD at (10,204), got rgb=(%d,%d,%d)", r, g, b)
	}

	// Verify zero heap allocation in hot frame loop using SetActiveScreen.
	var scr chibiten.Screen
	SetActiveScreen(&scr)
	BeginDraw()
	EndFrame()

	allocs := testing.AllocsPerRun(20, func() {
		BeginFrame()
		BeginDraw()
		var op DrawImageOptions
		op.GeoM.Translate(20, 30)
		DrawImage(spH, &op)
		EndFrame()
	})
	if allocs != 0 {
		t.Fatalf("expected 0 allocations per frame, got %.1f", allocs)
	}
}

func TestAudioPCM8UAndPSGPlayback(t *testing.T) {
	dir := t.TempDir()
	wavPath := mustWriteToneWAV(t, dir, "jump.wav", 11025, 440.0, 4)

	set, err := bake.BakeDirectiveAssets([]bake.DirectiveAssetInput{
		{
			VarName:  "jumpWAV",
			FilePath: wavPath,
			Spec:     bake.DirectiveSpec{Kind: bake.DirectiveSFX},
		},
	}, int(md.MaxVRAMTiles))
	if err != nil {
		t.Fatalf("BakeDirectiveAssets WAV failed: %v", err)
	}

	assets, tileBytes, palettes := bakeToRuntimeAssets(t, set)
	// Also append a PSG bytecode SFX asset at next ID.
	psgID := uint16(len(assets))
	assets = append(assets, AssetDesc{
		Role:     RoleSFX,
		AudioFmt: AudioFmtPSG,
		AudioBytes: []byte{
			AudioOpTone, 0, 0x00, 0xE0, 2,
			AudioOpWait, 3,
			AudioOpEnd,
		},
	})
	Boot(assets, tileBytes, palettes)

	wavCookie := set.ByVar["jumpWAV"].Cookie
	wavID := DecodeAudio(wavCookie[:])

	triggered := false
	adapter := NewHeadlessAdapter(
		func() error {
			if !triggered {
				triggered = true
				PlayAudio(wavID)
			}
			return nil
		},
		func(screen ImageHandle) {},
		func(w, h int) (int, int) {
			return chibiten.ScreenWidth, chibiten.ScreenHeight
		},
	)

	host := chibiten.NewHeadlessHost(adapter)
	samples := host.RenderAudioSamples(6)
	var peak int16
	for _, s := range samples {
		if s < 0 {
			s = -s
		}
		if s > peak {
			peak = s
		}
	}
	if peak < 100 {
		t.Fatalf("expected audible synthesized PSG tone from AudioFmtPCM8U WAV, got peak=%d", peak)
	}
	if IsAudioPlaying(wavID) {
		t.Fatalf("expected 4-frame WAV SFX to finish after 6 frames")
	}

	// Test PauseAudio and PSG bytecode playback.
	PlayAudio(psgID)
	if !IsAudioPlaying(psgID) {
		t.Fatalf("expected PSG SFX to report playing")
	}
	PauseAudio(psgID)
	if IsAudioPlaying(psgID) {
		t.Fatalf("expected PSG SFX to stop after PauseAudio")
	}
}

func TestDrawPlaneExitsHScrollLineCleanly(t *testing.T) {
	dir := t.TempDir()
	planeB := image.NewNRGBA(image.Rect(0, 0, 512, 224))
	for y := 32; y < 40; y++ {
		for x := 16; x < 24; x++ {
			planeB.SetNRGBA(x, y, color.NRGBA{R: 0, G: 224, B: 64, A: 255})
		}
	}
	planeBPath := mustWritePNG(t, dir, "bg_exit_line.png", planeB)

	set, err := bake.BakeDirectiveAssets([]bake.DirectiveAssetInput{
		{
			VarName:  "bgLine",
			FilePath: planeBPath,
			Spec:     bake.DirectiveSpec{Kind: bake.DirectivePlane, Plane: bake.PlaneRoleB, Palette: 0, HScroll: md.HScrollLine},
		},
	}, int(md.MaxTiles))
	if err != nil {
		t.Fatalf("BakeDirectiveAssets failed: %v", err)
	}
	assets, tileBytes, palettes := bakeToRuntimeAssets(t, set)
	Boot(assets, tileBytes, palettes)
	bgH := DecodeAsset(set.ByVar["bgLine"].Cookie[:])

	useSubBand := true
	adapter := NewHeadlessAdapter(
		nil,
		func(screen ImageHandle) {
			if useSubBand {
				band := SubImage(bgH, 0, 32, 512, 40)
				var op DrawImageOptions
				op.GeoM.Translate(-16, 32)
				DrawImage(band, &op)
			} else {
				var op DrawImageOptions
				op.GeoM.Translate(0, 0)
				DrawImage(bgH, &op)
			}
		},
		nil,
	)

	host := chibiten.NewHeadlessHost(adapter)
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step 1 (HScrollLine): %v", err)
	}
	if host.VDP.HScrollMode != ebitenhost.HScrollLine {
		t.Fatalf("Step 1 HScrollMode = %v, want HScrollLine", host.VDP.HScrollMode)
	}
	if r, g, b, _ := pixelAt(host.VDP, 4, 36); r > 20 || g < 200 || b > 90 {
		t.Fatalf("Step 1 scrolled green pixel at (4,36) = (%d,%d,%d)", r, g, b)
	}

	// Switch back to full-plane draw: must call ClearHScrollLines and exit HScrollLine mode!
	useSubBand = false
	if err := host.Step(0, 0); err != nil {
		t.Fatalf("Step 2 (full plane): %v", err)
	}
	if host.VDP.HScrollMode != ebitenhost.HScrollFull {
		t.Fatalf("Step 2 HScrollMode = %v, want HScrollFull after exiting HScrollLine", host.VDP.HScrollMode)
	}
	// Green block is now back at un-scrolled x=16..23, NOT stuck at x=0..7.
	if r, g, b, _ := pixelAt(host.VDP, 4, 36); g > 50 {
		t.Fatalf("Step 2 stale HScrollLine pixel at (4,36) = (%d,%d,%d), want cleared", r, g, b)
	}
	if r, g, b, _ := pixelAt(host.VDP, 20, 36); r > 20 || g < 200 || b > 90 {
		t.Fatalf("Step 2 un-scrolled green pixel at (20,36) = (%d,%d,%d)", r, g, b)
	}
}

func TestEnsureUploadedOver1536TilesFailsFastWithoutOverlap(t *testing.T) {
	// 1536 tiles + locked tile 0 = 1537 > 1536: would overlap Plane A at 0xC000.
	oversized := make([]byte, int(chibiten.MaxTiles)*32)
	Boot([]AssetDesc{{Role: RoleNone}}, oversized, nil)

	var scr chibiten.Screen
	SetActiveScreen(&scr)
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("expected panic when 1+tileCount > 1536 overlaps Plane A, got none")
		}
	}()
	BeginDraw()
}
