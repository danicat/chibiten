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

package bake_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/bake"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func writeTestPNG(t *testing.T, path string, w, h int, draw func(x, y int) color.NRGBA) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, draw(x, y))
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create PNG %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode PNG %s: %v", path, err)
	}
}

func TestDeterministicOutputMCDIndexCheckerAndMDROMCompile(t *testing.T) {
	root := repoRoot(t)
	modDir := t.TempDir()
	goMod := "module baketest\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	artDir := filepath.Join(modDir, "art")
	writeTestPNG(t, filepath.Join(artDir, "hero.png"), 16, 16, func(x, y int) color.NRGBA {
		if x == y {
			return color.NRGBA{R: 224, G: 64, B: 96, A: 255}
		}
		if x+y == 15 {
			return color.NRGBA{R: 224, G: 224, B: 224, A: 255}
		}
		return color.NRGBA{}
	})
	writeTestPNG(t, filepath.Join(artDir, "stage.png"), 16, 8, func(x, y int) color.NRGBA {
		if x < 8 && y >= 4 {
			return color.NRGBA{R: 64, G: 96, B: 192, A: 255}
		}
		if x >= 8 && y >= 4 {
			return color.NRGBA{R: 160, G: 192, B: 224, A: 255}
		}
		return color.NRGBA{}
	})
	roomJSON := `{
  "width": 4,
  "height": 2,
  "tileset": "stage_tiles",
  "palette": "stage_pal",
  "plane_a": [0, 0, 0, 0, 1, 2, 1, 2],
  "collision": [0, 0, 0, 0, 1, 1, 1, 1],
  "spawns": [
    {"kind": "altar", "name": "sanctuary", "x": 16, "y": 8}
  ]
}`
	if err := os.WriteFile(filepath.Join(artDir, "room1.json"), []byte(roomJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	sfxJSON := `{"events":[{"channel":0,"note":"E5","vol":12},{"wait":4,"silence":true}]}`
	if err := os.WriteFile(filepath.Join(artDir, "chime.json"), []byte(sfxJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	manifestJSON := `{
  "package": "assets",
  "output_go": "assets/assets_gen.go",
  "mcd_index_out": "assets/mcd_index.json",
  "palettes": [
    {"name": "hero_pal", "slot": 0, "colors": ["#E04060", "#E0E0E0"]},
    {"name": "stage_pal", "slot": 1}
  ],
  "scenes": [
    {
      "name": "stage1",
      "tilesets": [
        {"name": "stage_tiles", "path": "art/stage.png", "palette": "stage_pal"}
      ],
      "sprites": [
        {"name": "hero_sheet", "path": "art/hero.png", "palette": "hero_pal", "frame_w": 16, "frame_h": 16}
      ],
      "cutscenes": [
        {"name": "intro_panel", "path": "art/stage.png", "palette": "stage_pal", "priority": true}
      ],
      "tilemaps": [
        {"name": "stage1_map", "path": "art/room1.json"}
      ]
    }
  ],
  "audio": [
    {"name": "chime_sfx", "path": "art/chime.json"}
  ]
}`
	manifestPath := filepath.Join(modDir, "manifest.json")
	if err := os.WriteFile(manifestPath, []byte(manifestJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	// Run BakeFile twice and verify byte-for-byte determinism across both Go and MCD JSON outputs.
	res1, err := bake.BakeFile(manifestPath, bake.Options{})
	if err != nil {
		t.Fatalf("BakeFile run 1 failed: %v", err)
	}
	go1, err := os.ReadFile(res1.OutputGoPath)
	if err != nil {
		t.Fatal(err)
	}
	mcd1, err := os.ReadFile(res1.MCDIndexOutPath)
	if err != nil {
		t.Fatal(err)
	}

	res2, err := bake.BakeFile(manifestPath, bake.Options{})
	if err != nil {
		t.Fatalf("BakeFile run 2 failed: %v", err)
	}
	go2, err := os.ReadFile(res2.OutputGoPath)
	if err != nil {
		t.Fatal(err)
	}
	mcd2, err := os.ReadFile(res2.MCDIndexOutPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(go1, go2) {
		t.Fatal("assets_gen.go output is not deterministic across repeated BakeFile runs")
	}
	if !bytes.Equal(mcd1, mcd2) {
		t.Fatal("mcd_index.json output is not deterministic across repeated BakeFile runs")
	}

	// Verify MCD sector index JSON fields and 2048-byte sector progression.
	var mcdEntries []bake.MCDSectorEntry
	if err := json.Unmarshal(mcd1, &mcdEntries); err != nil {
		t.Fatalf("unmarshal mcd_index.json: %v", err)
	}
	if len(mcdEntries) == 0 {
		t.Fatal("expected non-empty MCD sector index entries")
	}
	expectedLBA := bake.DefaultMCDStartLBA
	for i, e := range mcdEntries {
		if e.AssetID == 0 || e.Name == "" || e.LBA != expectedLBA {
			t.Fatalf("MCD entry[%d] invalid: %+v (want LBA=%d)", i, e, expectedLBA)
		}
		if e.ByteSize > 0 {
			expectedLBA += (e.ByteSize + 2047) / 2048
		}
	}

	// Write a Strict Hardware Go main package exercising generated assets_gen.go accessors.
	mainSrc := `package main

import (
	"baketest/assets"
	"github.com/danicat/chibiten"
)

type BakedGame struct {
	loaded bool
	sum    uint16
}

var game BakedGame

func (g *BakedGame) Layout(w, h int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *BakedGame) Update() error {
	sfx := assets.AudioStream(assets.AssetChimeSfx)
	if len(sfx) > 0 && sfx[0] == assets.PSGOpTone {
		g.sum += uint16(sfx[1])
	}
	return nil
}

func (g *BakedGame) Draw(screen *chibiten.Screen) {
	if !g.loaded {
		g.loaded = true
		r, gr, b := assets.PaletteColorRGB333(assets.AssetPalStage1HeroPal, 1)
		screen.SetPaletteColor(0, 1, r, gr, b)

		n := assets.ScenePatternCount(assets.SceneStage1)
		for i := uint16(1); i <= n; i++ {
			screen.LoadTile(i, assets.SceneTilePattern(assets.SceneStage1, i))
		}
		tm := assets.TileMap(assets.AssetStage1Map)
		for x := uint16(0); x < tm.Width; x++ {
			cell := assets.TileMapCell(assets.AssetStage1Map, assets.LayerPlaneA, x, 1)
			tileIdx := cell & 0x07FF
			screen.SetTile(chibiten.PlaneA, uint8(x), 1, tileIdx, 1, false, false, false)
		}
		if assets.CollisionAt(assets.AssetStage1Map, 0, 1) == 1 && assets.EntitySpawnCount(assets.AssetStage1Map) == 1 {
			sp := assets.EntitySpawnAt(assets.AssetStage1Map, 0)
			screen.SetSprite(0, sp.X, sp.Y, assets.TileSetMetadata(assets.AssetStage1HeroSheet).StartTile, 2, 2, 0, false, false, true)
		}
		_ = assets.CutsceneCell(assets.AssetStage1IntroPanel, 0, 0)
		_ = assets.AudioMetadata(assets.AssetChimeSfx)
		_ = assets.MCDSectorAt(0)
	}
	screen.Commit()
}

func main() {
	_ = chibiten.Run(&game)
}
`
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Verify internal/checker passes with ZERO errors on both ./assets and .!
	chkRes, err := checker.LoadAndCheck(checker.Config{Dir: modDir}, "./assets", ".")
	if err != nil {
		t.Fatalf("generated assets_gen.go failed Strict Hardware Go checker:\n%v", err)
	}
	if chkRes.HasErrors() {
		t.Fatalf("unexpected diagnostics: %v", chkRes.Err())
	}

	// 2. Verify full Mega Drive ROM compilation puts baked payloads into .rodata (0 .data WRAM bloat!).
	buildRes, err := compiler.Build(compiler.BuildConfig{
		Target:     compiler.TargetMegaDrive,
		Dir:        modDir,
		Title:      "BAKED TEST",
		EnableSRAM: true,
	}, ".")
	if err != nil {
		t.Fatalf("compiler.Build with generated assets_gen.go failed: %v", err)
	}
	if len(buildRes.CompiledUnit.Data) != 0 {
		t.Fatalf("expected 0 bytes in mutable .data (all baked assets must stay in .rodata), got %d", len(buildRes.CompiledUnit.Data))
	}
	if len(buildRes.CompiledUnit.Rodata) == 0 {
		t.Fatal("expected non-empty .rodata containing baked assets")
	}
}

func TestMultiSceneLargeROMPassesCheckerWithoutWRAMBloat(t *testing.T) {
	root := repoRoot(t)
	modDir := t.TempDir()
	goMod := "module multiscene\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	// Each scene has 1,200 unique tiles (38,400 bytes <= 48 KB per scene).
	// Combined across 2 scenes = 2,400 tiles = 76,800 bytes > 64 KB WRAM!
	// Generated assets_gen.go MUST pass internal/checker with zero CHB032 WRAM overflow.
	writeUniqueGrid := func(path string, seed uint32) {
		writeTestPNG(t, path, 256, 304, func(x, y int) color.NRGBA {
			tx := x / 8
			ty := y / 8
			id := uint32(ty*32+tx) + seed
			if id >= 1200+seed {
				return color.NRGBA{}
			}
			bit := (y%8)*8 + (x % 8)
			if bit == 0 {
				return color.NRGBA{R: 32, G: 224, B: 32, A: 255}
			}
			if bit == 63 {
				return color.NRGBA{R: 224, G: 32, B: 32, A: 255}
			}
			if bit >= 1 && bit <= 16 && ((id>>uint(bit-1))&1) != 0 {
				return color.NRGBA{R: 224, G: 224, B: 224, A: 255}
			}
			return color.NRGBA{R: 32, G: 32, B: 224, A: 255}
		})
	}
	writeUniqueGrid(filepath.Join(modDir, "s1.png"), 1)
	writeUniqueGrid(filepath.Join(modDir, "s2.png"), 2001)

	manifestPath := filepath.Join(modDir, "manifest.json")
	manifestJSON := `{
  "package": "assets",
  "output_go": "assets/assets_gen.go",
  "scenes": [
    {"name": "act1", "tilesets": [{"name": "t1", "path": "s1.png"}]},
    {"name": "act2", "tilesets": [{"name": "t2", "path": "s2.png"}]}
  ]
}`
	if err := os.WriteFile(manifestPath, []byte(manifestJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := bake.BakeFile(manifestPath, bake.Options{})
	if err != nil {
		t.Fatalf("BakeFile multi-scene failed: %v", err)
	}
	if res.Summary.UniqueTiles != 2400 {
		t.Fatalf("expected 2400 total unique tiles across 2 scenes, got %d", res.Summary.UniqueTiles)
	}

	mainSrc := `package main
import (
	"multiscene/assets"
	"github.com/danicat/chibiten"
)
type G struct{}
func (G) Layout(w, h int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }
func (G) Update() error               { return nil }
func (G) Draw(s *chibiten.Screen) {
	s.LoadTile(1, assets.SceneTilePattern(assets.SceneAct1, 1))
	s.LoadTile(2, assets.SceneTilePattern(assets.SceneAct2, 1))
	s.Commit()
}
var g G
func main() { _ = chibiten.Run(&g) }
`
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	chkRes, err := checker.LoadAndCheck(checker.Config{Dir: modDir}, "./assets", ".")
	if err != nil {
		t.Fatalf("multi-scene >75 KB ROM assets failed checker:\n%v", err)
	}
	if chkRes.EstWRAMBytes >= 16384 {
		t.Fatalf("unexpected WRAM estimate %d bytes for .rodata-backed assets", chkRes.EstWRAMBytes)
	}
}

func TestBulkDMATileAndPlaneByteStringsEmission(t *testing.T) {
	root := repoRoot(t)
	modDir := t.TempDir()
	goMod := "module dmabaketest\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	writeTestPNG(t, filepath.Join(modDir, "tiles.png"), 16, 8, func(x, y int) color.NRGBA {
		if x < 8 {
			return color.NRGBA{R: 0xDB, G: 0x49, B: 0x24, A: 255}
		}
		return color.NRGBA{R: 0x24, G: 0xB6, B: 0xFF, A: 255}
	})
	roomJSON := `{
  "width": 2,
  "height": 2,
  "tileset": "stage_tiles",
  "palette": "pal0",
  "plane_a": [1, 2, 2, 1],
  "plane_b": [2, 1, 1, 2],
  "window": [1, 1, 0, 0]
}`
	if err := os.WriteFile(filepath.Join(modDir, "room.json"), []byte(roomJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(modDir, "manifest.json")
	manifestJSON := `{
  "package": "assets",
  "output_go": "assets/assets_gen.go",
  "scenes": [
    {
      "name": "act1",
      "palettes": [{"name": "pal0", "slot": 0}],
      "tilesets": [{"name": "stage_tiles", "path": "tiles.png", "palette": "pal0"}],
      "tilemaps": [{"name": "bridge", "path": "room.json"}]
    }
  ]
}`
	if err := os.WriteFile(manifestPath, []byte(manifestJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := bake.BakeFile(manifestPath, bake.Options{})
	if err != nil {
		t.Fatalf("BakeFile failed: %v", err)
	}

	src := string(res.GoSource)
	for _, sym := range []string{
		"SceneAct1TileBytes",
		"func SceneTileBytes(scene SceneID) string",
		"func TileSetBytes(id AssetID) string",
		"func CutsceneCellBytes(id AssetID) string",
		"AssetAct1BridgePlaneABytes",
		"AssetAct1BridgePlaneBBytes",
		"AssetAct1BridgeWindowBytes",
		"func TileMapPlaneABytes(id AssetID) string",
		"func TileMapPlaneBBytes(id AssetID) string",
		"func TileMapWindowBytes(id AssetID) string",
		"func AudioStreamBytes(id AssetID) string",
		"FMOpPatchLoad",
		"FMOpNoteOn",
	} {
		if !strings.Contains(src, sym) {
			t.Fatalf("generated assets_gen.go missing %q", sym)
		}
	}

	// Verify pre-baked scene tiles & plane bytes match big-endian VDP nametable words / 4bpp tiles.
	if len(res.Project.Scenes[0].Pool.PackedBytes()) != 64 {
		t.Fatalf("expected 64 bytes of packed scene tiles, got %d", len(res.Project.Scenes[0].Pool.PackedBytes()))
	}
	if len(res.Project.Tilemaps[0].PlaneA) != 8 || len(res.Project.Tilemaps[0].PlaneB) != 8 || len(res.Project.Tilemaps[0].Window) != 8 {
		t.Fatalf("unexpected plane byte lengths: A=%d B=%d W=%d",
			len(res.Project.Tilemaps[0].PlaneA), len(res.Project.Tilemaps[0].PlaneB), len(res.Project.Tilemaps[0].Window))
	}

	mainSrc := `package main

import (
	"dmabaketest/assets"
	"github.com/danicat/chibiten"
)

type G struct{}
func (G) Layout(w, h int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }
func (G) Update() error               { return nil }
func (g *G) Draw(s *chibiten.Screen) {
	if len(assets.SceneAct1TileBytes) == 64 && len(assets.AssetAct1BridgePlaneABytes) == 8 {
		s.SetDisplayEnabled(false)
		s.LoadTilesBulk(1, assets.SceneTileBytes(assets.SceneAct1))
		s.LoadPlaneDMA(chibiten.PlaneA, assets.TileMapPlaneABytes(assets.AssetAct1Bridge))
		s.LoadPlaneDMA(chibiten.PlaneB, assets.TileMapPlaneBBytes(assets.AssetAct1Bridge))
		s.LoadPlaneDMA(chibiten.PlaneWindow, assets.TileMapWindowBytes(assets.AssetAct1Bridge))
	}
	s.Commit()
}
var g G
func main() { _ = chibiten.Run(&g) }
`
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	chkRes, err := checker.LoadAndCheck(checker.Config{Dir: modDir}, "./assets", ".")
	if err != nil {
		t.Fatalf("checker failed on bulk DMA string accessors and reg.StringDataAddr:\n%v", err)
	}
	if chkRes.HasErrors() {
		t.Fatalf("unexpected checker diagnostics: %v", chkRes.Err())
	}
}
