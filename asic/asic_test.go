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

//go:build !chibiten_md && !chibiten_scd_sub

package asic

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/internal/compiler"
)

func buildTestScene() (string, string) {
	// 2 stamps: stamp 0 blank, stamp 1 solid color 5 (0x55 bytes).
	stamps := make([]byte, 256)
	for i := 128; i < 256; i++ {
		stamps[i] = 0x55
	}
	// 16x16 stamp map all pointing to stamp 1.
	stampMap := make([]byte, StampMapBytes)
	for i := 0; i < StampMapBytes; i += 2 {
		stampMap[i] = 0x00
		stampMap[i+1] = 0x01
	}
	return string(stamps), string(stampMap)
}

func buildCenteredPlanetScene() (string, string) {
	// Stamp 0 blank; stamp 1 solid color 7 (0x77 bytes).
	stamps := make([]byte, 256)
	for i := 128; i < 256; i++ {
		stamps[i] = 0x77
	}
	// 16x16 stamp map: center 8x8 stamps (rows 4..11, cols 4..11 = 128x128 px around (128,128)) use stamp 1.
	stampMap := make([]byte, StampMapBytes)
	for sy := 4; sy < 12; sy++ {
		for sx := 4; sx < 12; sx++ {
			off := (sy*16 + sx) * 2
			stampMap[off] = 0x00
			stampMap[off+1] = 0x01
		}
	}
	return string(stamps), string(stampMap)
}

func sampleHostImgPixel(vp *Viewport, x, y int) uint8 {
	dstTile := (x>>3)*int(vp.rows) + (y >> 3)
	dstOff := dstTile*32 + (y&7)*4 + ((x & 7) >> 1)
	b := hostImg[dstOff]
	if (x & 1) == 0 {
		return b >> 4
	}
	return b & 0x0F
}

func TestViewportPerspectiveAndAffineParity(t *testing.T) {
	vp := NewViewport(256, 80, 960)
	if vp.Cols() != 32 || vp.Rows() != 10 || vp.TotalTiles() != 320 {
		t.Fatalf("unexpected dims: cols=%d rows=%d total=%d", vp.Cols(), vp.Rows(), vp.TotalTiles())
	}

	stamps, stampMap := buildTestScene()
	if err := vp.LoadScene(stamps, stampMap); err != nil {
		t.Fatalf("LoadScene: %v", err)
	}

	var scr chibiten.Screen
	vp.BindPlane(&scr, chibiten.PlaneB, 4, 18, 0, false)

	// 3 chunks complete 1 perspective frame (112 + 112 + 96 = 320 tiles).
	for f := 0; f < 3; f++ {
		vp.RenderPerspective(&scr, Perspective{CamX: 128, CamZ: 48, ScrollY: uint16(f * 4)})
	}
	if vp.FramesRendered() != 1 {
		t.Fatalf("FramesRendered after 3 perspective steps = %d, want 1", vp.FramesRendered())
	}
	nonZero := 0
	for i := 0; i < int(vp.TotalTiles())*32; i++ {
		if hostImg[i] != 0 {
			nonZero++
		}
	}
	if nonZero == 0 {
		t.Fatal("expected non-zero rendered pixels in perspective output")
	}

	// Next call starts an affine frame.
	vp.RenderAffine(&scr, Affine{CenterX: 128, CenterY: 128, ScaleX: 0x0100, ScaleY: 0x0100, Angle: 32})
	if vp.FramesRendered() != 2 {
		t.Fatalf("FramesRendered after affine step = %d, want 2", vp.FramesRendered())
	}
}

func TestViewportAffineNoWrapAndNonSquareCenter(t *testing.T) {
	stamps, stampMap := buildCenteredPlanetScene()

	for _, dims := range [][2]uint16{{64, 64}, {80, 64}} {
		w, h := dims[0], dims[1]
		vp := NewViewport(w, h, 1456)
		if err := vp.LoadScene(stamps, stampMap); err != nil {
			t.Fatalf("%dx%d LoadScene: %v", w, h, err)
		}
		var scr chibiten.Screen

		// Zoom far out (Scale = 0x0C00 = 12.0x) with NoWrap=true:
		// 128px planet shrinks to ~10x10 px right at (w/2, h/2), with zero tiling in corners!
		vp.RenderAffine(&scr, Affine{
			CenterX: 128,
			CenterY: 128,
			ScaleX:  0x0C00,
			ScaleY:  0x0C00,
			Angle:   16,
			NoWrap:  true,
		})
		if vp.FramesRendered() != 1 {
			t.Fatalf("%dx%d FramesRendered = %d, want 1 (single-VBlank 60 FPS)", w, h, vp.FramesRendered())
		}
		if got := sampleHostImgPixel(&vp, int(w/2), int(h/2)); got != 7 {
			t.Fatalf("%dx%d center pixel (%d,%d) = %d, want 7", w, h, w/2, h/2, got)
		}
		// Outer 12px border must be 100% transparent (0) when NoWrap=true.
		for y := 0; y < int(h); y++ {
			for x := 0; x < int(w); x++ {
				if x < 12 || x >= int(w)-12 || y < 12 || y >= int(h)-12 {
					if px := sampleHostImgPixel(&vp, x, y); px != 0 {
						t.Fatalf("%dx%d NoWrap=true leaked wrapped pixel %d at (%d,%d)", w, h, px, x, y)
					}
				}
			}
		}

		// With NoWrap=false (RPT=1), the same 12x zoom-out MUST wrap into the outer border.
		vp.RenderAffine(&scr, Affine{
			CenterX: 128,
			CenterY: 128,
			ScaleX:  0x0C00,
			ScaleY:  0x0C00,
			Angle:   0,
			NoWrap:  false,
		})
		borderHits := 0
		for y := 0; y < 12; y++ {
			for x := 0; x < int(w); x++ {
				if sampleHostImgPixel(&vp, x, y) != 0 {
					borderHits++
				}
			}
		}
		if borderHits == 0 {
			t.Fatalf("%dx%d NoWrap=false expected wrapped pixels in outer border", w, h)
		}
	}
}

func TestViewport64x64And80x64ZeroVBlankSpills(t *testing.T) {
	stamps, stampMap := buildCenteredPlanetScene()
	for _, dims := range [][2]uint16{{64, 64}, {80, 64}} {
		w, h := dims[0], dims[1]
		game := &testASICGame{
			vp:       NewViewport(w, h, 1456),
			stamps:   stamps,
			stampMap: stampMap,
		}
		host := chibiten.NewHeadlessHost(game)
		for f := 0; f < 10; f++ {
			if err := host.Step(0, 0); err != nil {
				t.Fatalf("%dx%d frame %d Step error: %v", w, h, f, err)
			}
		}
		if game.lastSpills != 0 {
			t.Fatalf("%dx%d VBlankSpillCount = %d, want 0", w, h, game.lastSpills)
		}
		if game.vp.FramesRendered() != 10 {
			t.Fatalf("%dx%d FramesRendered = %d, want 10 (60 FPS single-VBlank)", w, h, game.vp.FramesRendered())
		}
	}
}

type testASICGame struct {
	vp         Viewport
	stamps     string
	stampMap   string
	loaded     bool
	frame      uint16
	lastSpills uint32
}

func (g *testASICGame) Layout(w, h int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }
func (g *testASICGame) Update() error {
	g.frame++
	return nil
}
func (g *testASICGame) Draw(s *chibiten.Screen) {
	if !g.loaded {
		g.loaded = true
		s.BeginBulkLoad()
		s.SetPaletteColor(0, 7, 1, 5, 7)
		if err := g.vp.LoadScene(g.stamps, g.stampMap); err != nil {
			panic(err)
		}
		g.vp.BindPlane(s, chibiten.PlaneB, 16, 10, 0, false)
		s.EndBulkLoad()
	}
	scale := uint16(0x0800) - g.frame*0x0080
	g.vp.RenderAffine(s, Affine{
		CenterX: 128,
		CenterY: 128,
		ScaleX:  scale,
		ScaleY:  scale,
		Angle:   uint8(g.frame * 4),
		NoWrap:  true,
	})
	g.lastSpills = s.VBlankSpillCount()
	s.Commit()
}

func TestRelocateStampMapWordAndWordRAMOffset(t *testing.T) {
	// Stamp ID 0 must always stay 0 (hardware transparent dot).
	if got, err := RelocateStampMapWord(0x0000, DefaultWordRAM2MOffset); err != nil || got != 0x0000 {
		t.Fatalf("RelocateStampMapWord(0x0000, 0x28000) = (0x%04X, %v), want (0x0000, nil)", got, err)
	}
	// HFlip (0x8000) + ID 1 at $28000 (baseID = 0x500 = 1280) => 0x8501.
	if got, err := RelocateStampMapWord(0x8001, DefaultWordRAM2MOffset); err != nil || got != 0x8501 {
		t.Fatalf("RelocateStampMapWord(0x8001, 0x28000) = (0x%04X, %v), want (0x8501, nil)", got, err)
	}
	// HFlip + Rot 270 (0xE000) + max local ID 127 (0x007F) => 0xE57F (1407 <= 2047).
	if got, err := RelocateStampMapWord(0xE07F, DefaultWordRAM2MOffset); err != nil || got != 0xE57F {
		t.Fatalf("RelocateStampMapWord(0xE07F, 0x28000) = (0x%04X, %v), want (0xE57F, nil)", got, err)
	}
	// Overflow beyond 11-bit stamp ID (2047) must fail fast with ErrInvalidScene.
	if _, err := RelocateStampMapWord(0x07FF, DefaultWordRAM2MOffset); err != ErrInvalidScene {
		t.Fatalf("RelocateStampMapWord overflow err = %v, want ErrInvalidScene", err)
	}

	vp := NewViewport(64, 64, 1456)
	vp.SetWordRAMOffset(DefaultWordRAM2MOffset)
	if vp.WordRAMOffset() != DefaultWordRAM2MOffset {
		t.Fatalf("WordRAMOffset() = 0x%X, want 0x%X", vp.WordRAMOffset(), DefaultWordRAM2MOffset)
	}
	// Reject unaligned offset and oversized 2M viewport (> 384 tiles).
	for _, badOff := range []uint32{0x28100, 0x39000} {
		func(off uint32) {
			defer func() {
				if recover() == nil {
					t.Fatalf("SetWordRAMOffset(0x%X) expected panic", off)
				}
			}()
			vp.SetWordRAMOffset(off)
		}(badOff)
	}
	big := NewViewport(256, 128, 960) // 512 tiles > Max2MTiles (384)
	big.SetWordRAMOffset(DefaultWordRAM2MOffset)
	stamps, stampMap := buildTestScene()
	if err := big.LoadScene(stamps, stampMap); err != ErrInvalidConfig {
		t.Fatalf("512-tile 2M LoadScene err = %v, want ErrInvalidConfig", err)
	}
}

func TestRelocateStampMapWord32AndLayouts(t *testing.T) {
	// Transparent stamp ID 0 stays 0 (preserving HFlip/Rot bits).
	if got, err := RelocateStampMapWord32(0x8000, DefaultWordRAM2MOffset); err != nil || got != 0x8000 {
		t.Fatalf("RelocateStampMapWord32(0x8000, 0x28000) = (0x%04X, %v), want (0x8000, nil)", got, err)
	}
	// Base=0, logical 32x32 stamp #1 -> hardware bits 10..2 = 1<<2 = 0x0004 (1*512 = 4*128).
	if got, err := RelocateStampMapWord32(0x0001, 0); err != nil || got != 0x0004 {
		t.Fatalf("RelocateStampMapWord32(0x0001, 0) = (0x%04X, %v), want (0x0004, nil)", got, err)
	}
	// Base=0x28000 (320 * 512B), HFlip + Rot90 (0xA000) + logical stamp #1 -> idx=321 -> (321<<2)=0x0504 -> 0xA504.
	if got, err := RelocateStampMapWord32(0xA001, DefaultWordRAM2MOffset); err != nil || got != 0xA504 {
		t.Fatalf("RelocateStampMapWord32(0xA001, 0x28000) = (0x%04X, %v), want (0xA504, nil)", got, err)
	}
	// Mode dispatcher selects +(base>>7) for 16x16 and +(base>>9)<<2 for 32x32.
	if got, err := RelocateStampMapWordForMode(0x8001, DefaultWordRAM2MOffset, false); err != nil || got != 0x8501 {
		t.Fatalf("RelocateStampMapWordForMode(16x16) = (0x%04X, %v), want (0x8501, nil)", got, err)
	}
	if got, err := RelocateStampMapWordForMode(0x8001, DefaultWordRAM2MOffset, true); err != nil || got != 0x8504 {
		t.Fatalf("RelocateStampMapWordForMode(32x32) = (0x%04X, %v), want (0x8504, nil)", got, err)
	}
	// Overflow (>511) and unaligned base (<512 B boundary) fail fast.
	if _, err := RelocateStampMapWord32(0x01FF, DefaultWordRAM2MOffset); err != ErrInvalidScene {
		t.Fatalf("RelocateStampMapWord32 overflow err = %v, want ErrInvalidScene", err)
	}
	if _, err := RelocateStampMapWord32(0x0001, 0x00100); err != ErrInvalidScene {
		t.Fatalf("RelocateStampMapWord32 unaligned err = %v, want ErrInvalidScene", err)
	}

	// Verify exact hardware stamp map byte sizes across all 4 modes.
	if StampMapByteSize(false, false) != 512 ||
		StampMapByteSize(true, false) != 128 ||
		StampMapByteSize(false, true) != 131072 ||
		StampMapByteSize(true, true) != 32768 {
		t.Fatalf("unexpected StampMapByteSize values")
	}

	// Verify SetWordRAMLayout alignment checks and ResolveWordRAMLayout defaults.
	vp := NewViewport(80, 64, 960)
	vp.SetStampSize32(true)
	vp.SetMapLarge(true)
	if err := vp.SetWordRAMLayout(0x00000, 0x20000, 0x28000, 0x29000); err != nil {
		t.Fatalf("SetWordRAMLayout valid 32x32/4096 failed: %v", err)
	}
	sOff, mOff, tOff, iOff := vp.ResolveWordRAMLayout()
	if sOff != 0x00000 || mOff != 0x20000 || tOff != 0x28000 || iOff != 0x29000 || vp.ImageBufferOffset() != 0x29000 {
		t.Fatalf("ResolveWordRAMLayout = (0x%X, 0x%X, 0x%X, 0x%X)", sOff, mOff, tOff, iOff)
	}
	// Misaligned 32 KB stamp map must fail fast.
	if err := vp.SetWordRAMLayout(0x00000, 0x21000, 0x29000, 0x2A000); err != ErrInvalidConfig {
		t.Fatalf("SetWordRAMLayout misaligned map = %v, want ErrInvalidConfig", err)
	}
}

func TestDirectSubCPUMode32x32And4096x4096Parity(t *testing.T) {
	// 1. 32x32 stamps on 256x256 map (8x8 entries = 128 B): center 4x4 stamps = 128x128 px around (128,128).
	stamps32 := make([]byte, 1024) // stamp 0 blank (512 B), stamp 1 solid color 9 (512 B)
	for i := 512; i < 1024; i++ {
		stamps32[i] = 0x99
	}
	map32Small := make([]byte, StampMapBytes32Small)
	for sy := 2; sy < 6; sy++ {
		for sx := 2; sx < 6; sx++ {
			off := (sy*8 + sx) * 2
			map32Small[off+1] = 1
		}
	}

	vpSmall := NewViewport(80, 64, 960)
	vpSmall.SetStampSize32(true)
	if err := vpSmall.LoadScene(string(stamps32), string(map32Small)); err != nil {
		t.Fatalf("32x32/256 LoadScene: %v", err)
	}
	if err := vpSmall.RenderAffineDirect(Affine{
		CenterX: 128,
		CenterY: 128,
		ScaleX:  0x0800,
		ScaleY:  0x0800,
		Angle:   24,
		NoWrap:  true,
	}); err != nil {
		t.Fatalf("32x32/256 RenderAffineDirect: %v", err)
	}
	if got := sampleHostImgPixel(&vpSmall, 40, 32); got != 9 {
		t.Fatalf("32x32/256 center pixel (40,32) = %d, want 9", got)
	}
	if got := sampleHostImgPixel(&vpSmall, 0, 0); got != 0 {
		t.Fatalf("32x32/256 NoWrap corner pixel (0,0) = %d, want 0", got)
	}
	if err := vpSmall.RenderPerspectiveDirect(Perspective{CamX: 128, CamY: 64, CamZ: 48, ScrollY: 16}); err != nil {
		t.Fatalf("32x32/256 RenderPerspectiveDirect: %v", err)
	}
	if vpSmall.FramesRendered() != 2 {
		t.Fatalf("32x32/256 FramesRendered = %d, want 2", vpSmall.FramesRendered())
	}

	// 2. 32x32 stamps on 4096x4096 map (128x128 entries = 32 KB): stamp 1 placed at (2048, 2048) => grid cell (64, 64).
	map32Large := make([]byte, StampMapBytes32Large)
	for sy := 62; sy < 66; sy++ {
		for sx := 62; sx < 66; sx++ {
			off := (sy*128 + sx) * 2
			map32Large[off+1] = 1
		}
	}
	vpLarge := NewViewport(64, 64, 960)
	vpLarge.SetStampSize32(true)
	vpLarge.SetMapLarge(true)
	if err := vpLarge.LoadScene(string(stamps32), string(map32Large)); err != nil {
		t.Fatalf("32x32/4096 LoadScene: %v", err)
	}
	if err := vpLarge.RenderAffineDirect(Affine{
		CenterX: 2048,
		CenterY: 2048,
		ScaleX:  0x0100,
		ScaleY:  0x0100,
		Angle:   0,
		NoWrap:  true,
	}); err != nil {
		t.Fatalf("32x32/4096 RenderAffineDirect: %v", err)
	}
	if got := sampleHostImgPixel(&vpLarge, 32, 32); got != 9 {
		t.Fatalf("32x32/4096 center pixel (32,32) = %d, want 9", got)
	}
	if len(vpLarge.DesktopImageBytes()) != int(vpLarge.TotalTiles())*32 {
		t.Fatalf("DesktopImageBytes len = %d, want %d", len(vpLarge.DesktopImageBytes()), int(vpLarge.TotalTiles())*32)
	}
}

func TestSegaCD2MAndWRAMCompileASICViewport(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(wd)

	for _, layout := range []string{compiler.SegaCDLayout2M, compiler.SegaCDLayoutWRAM} {
		t.Run(layout, func(t *testing.T) {
			modDir := t.TempDir()
			goMod := "module asiccompilecheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + repoRoot + "\n"
			if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
				t.Fatal(err)
			}
			mainSrc := `package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/asic"
)

type G struct {
	vp    asic.Viewport
	ready bool
	angle uint8
}

var (
	stampBlob = "0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF" +
		"0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF" +
		"0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF" +
		"0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF"
	mapBlob = "0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF" +
		"0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF" +
		"0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF" +
		"0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF" +
		"0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF" +
		"0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF" +
		"0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF" +
		"0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF0123456789ABCDEF"
)

func (g *G) Layout(w, h int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }
func (g *G) Update() error {
	g.angle += 2
	return nil
}
func (g *G) Draw(s *chibiten.Screen) {
	if !g.ready {
		g.ready = true
		g.vp = asic.NewViewport(64, 64, 1456)
		_ = g.vp.LoadScene(stampBlob, mapBlob)
		g.vp.BindPlane(s, chibiten.PlaneB, 16, 10, 0, false)
	}
	g.vp.RenderAffine(s, asic.Affine{
		CenterX: 128,
		CenterY: 128,
		ScaleX:  0x0400,
		ScaleY:  0x0400,
		Angle:   g.angle,
		NoWrap:  true,
	})
	g.vp.RenderPerspective(s, asic.Perspective{CamX: 128, CamZ: 48})
	s.Commit()
}

var g G

func main() {
	_ = chibiten.Run(&g)
}
`
			if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
				t.Fatal(err)
			}
			res, err := compiler.Build(compiler.BuildConfig{
				Dir:          modDir,
				Target:       compiler.TargetSegaCD,
				SegaCDLayout: layout,
			}, ".")
			if err != nil {
				t.Fatalf("compiler.Build(SegaCD layout=%s) failed: %v", layout, err)
			}
			if len(res.ROM) == 0 {
				t.Fatalf("expected non-empty Sega CD ISO for layout=%s", layout)
			}
		})
	}
}

func TestSub68KCompileASICDriver(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(wd)
	modDir := t.TempDir()
	goMod := "module subasiccheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + repoRoot + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := "//go:build chibiten_md && chibiten_scd\n\npackage main\n\nfunc main() {}\n"
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(modDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	subSrc := `//go:build chibiten_scd_sub

package main

import "github.com/danicat/chibiten/asic"

var vp asic.Viewport

func main() {
	vp = asic.NewViewport(80, 64, 960)
	vp.SetStampSize32(true)
	vp.SetMapLarge(false)
	_ = vp.LoadScene("0123", "0123")
	_ = vp.RenderAffineDirect(asic.Affine{CenterX: 128, CenterY: 128, ScaleX: 0x0100, ScaleY: 0x0100, Angle: 12, NoWrap: true})
	_ = vp.RenderPerspectiveDirect(asic.Perspective{CamX: 128, CamZ: 48})
	vp.Sync()
}
`
	if err := os.WriteFile(filepath.Join(subDir, "main.go"), []byte(subSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.Build(compiler.BuildConfig{
		Target:           compiler.TargetSegaCD,
		Dir:              modDir,
		Title:            "SUB ASIC CHECK",
		SegaCDSubPackage: "./sub",
	}, "."); err != nil {
		t.Fatalf("Sub-68K compile asic direct driver failed:\n%v", err)
	}
}

func TestLoadSceneRejectsStampLayoutOverlap(t *testing.T) {
	// 32x32 small default layout places stamps at $28000 and map at $2C000 (+16 KB).
	vp := NewViewport(64, 64, 960)
	vp.SetStampSize32(true)
	map32Small := string(make([]byte, StampMapBytes32Small))
	if err := vp.LoadScene(string(make([]byte, 0x4000)), map32Small); err != nil {
		t.Fatalf("exact 16 KB stamps should fit: %v", err)
	}
	if err := vp.LoadScene(string(make([]byte, 0x4001)), map32Small); err != ErrInvalidScene {
		t.Fatalf("overlapping stamps got %v, want ErrInvalidScene", err)
	}

	// Custom layout where trace sits 4 KB after stamps.
	vpCustom := NewViewport(64, 64, 960)
	if err := vpCustom.SetWordRAMLayout(0x00000, 0x10000, 0x01000, 0x20000); err != nil {
		t.Fatalf("SetWordRAMLayout: %v", err)
	}
	map16Small := string(make([]byte, StampMapBytes16Small))
	if err := vpCustom.LoadScene(string(make([]byte, 0x1001)), map16Small); err != ErrInvalidScene {
		t.Fatalf("stamps overlapping traceOff got %v, want ErrInvalidScene", err)
	}
}
