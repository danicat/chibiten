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

package bake

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/hal/md"
)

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

func TestBGR333QuantizationAndPaletteColorParsing(t *testing.T) {
	// Transparent pixels (< 50% alpha) must map to index 0.
	if _, _, _, _, ok := QuantizeColorRGBA(color.NRGBA{R: 255, G: 128, B: 64, A: 0}); ok {
		t.Fatal("expected alpha=0 pixel to be transparent")
	}
	if _, _, _, _, ok := QuantizeColorRGBA(color.NRGBA{R: 255, G: 128, B: 64, A: 100}); ok {
		t.Fatal("expected alpha=100 pixel to be transparent")
	}

	// Opaque pixels quantize top 3 bits per channel (val >> 5) into 0000 BBB0 GGG0 RRR0.
	bgr, r3, g3, b3, ok := QuantizeColorRGBA(color.NRGBA{R: 255, G: 130, B: 64, A: 255})
	if !ok {
		t.Fatal("expected alpha=255 pixel to be opaque")
	}
	if r3 != 7 || g3 != 4 || b3 != 2 {
		t.Fatalf("got rgb333=(%d,%d,%d), want (7,4,2)", r3, g3, b3)
	}
	want := md.PackBGR333(7, 4, 2)
	if bgr != want || bgr != 0x048E {
		t.Fatalf("got BGR333=0x%04X, want 0x%04X", bgr, want)
	}

	// Verify manifest color formats produce matching BGR333 values.
	for _, tc := range []struct {
		in   string
		want uint16
	}{
		{"#FF8240", 0x048E},
		{"#F84", md.PackBGR333(7, 4, 2)},
		{"rgb333:7,4,2", 0x048E},
		{"0x048E", 0x048E},
	} {
		got, err := parseManifestColor(tc.in)
		if err != nil {
			t.Fatalf("parseManifestColor(%q): %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("parseManifestColor(%q) = 0x%04X, want 0x%04X", tc.in, got, tc.want)
		}
	}
}

func TestFourOrientationDeduplicationAndBlankTileZero(t *testing.T) {
	dir := t.TempDir()
	// Build a 40x8 PNG (5 tiles):
	// tile 0: completely transparent (must map to Tile 0 blank)
	// tile 1: asymmetric L-shape (identity)
	// tile 2: HFlip of tile 1
	// tile 3: VFlip of tile 1
	// tile 4: HFlip | VFlip of tile 1
	c1 := color.NRGBA{R: 224, G: 32, B: 32, A: 255}
	c2 := color.NRGBA{R: 32, G: 224, B: 224, A: 255}
	baseTile := [8][8]color.NRGBA{}
	for y := 0; y < 8; y++ {
		baseTile[y][0] = c1
		baseTile[y][1] = c1
	}
	baseTile[7][2] = c2
	baseTile[7][3] = c2
	baseTile[6][2] = c2

	writeTestPNG(t, filepath.Join(dir, "tiles.png"), 40, 8, func(x, y int) color.NRGBA {
		tx := x / 8
		lx := x % 8
		switch tx {
		case 0:
			return color.NRGBA{}
		case 1:
			return baseTile[y][lx]
		case 2:
			return baseTile[y][7-lx]
		case 3:
			return baseTile[7-y][lx]
		case 4:
			return baseTile[7-y][7-lx]
		default:
			return color.NRGBA{}
		}
	})

	m := &Manifest{
		Package: "assets",
		Cutscenes: []ImageSpec{
			{
				Name:    "orient_panel",
				Path:    "tiles.png",
				Palette: "0",
			},
		},
	}

	res, err := Bake(m, dir, Options{})
	if err != nil {
		t.Fatalf("Bake failed: %v", err)
	}
	sc := res.Project.Scenes[0]
	if sc.Pool.PatternCount() != 1 {
		t.Fatalf("expected 1 unique non-blank tile pattern after 4-orientation dedup, got %d", sc.Pool.PatternCount())
	}
	if sc.Pool.ActiveCount() != 2 {
		t.Fatalf("expected 2 active tiles (Tile 0 blank + 1 pattern), got %d", sc.Pool.ActiveCount())
	}

	img := res.Project.Images[0]
	wantPlacements := []TilePlacement{
		{TileID: 0, HFlip: false, VFlip: false},
		{TileID: 1, HFlip: false, VFlip: false},
		{TileID: 1, HFlip: true, VFlip: false},
		{TileID: 1, HFlip: false, VFlip: true},
		{TileID: 1, HFlip: true, VFlip: true},
	}
	for i, want := range wantPlacements {
		got := img.Placements[i]
		if got != want {
			t.Fatalf("tile %d placement = %+v, want %+v", i, got, want)
		}
		cell := binary.BigEndian.Uint16(img.CutsceneData[i*2 : i*2+2])
		wantCell := md.PackCell(want.TileID, 0, want.HFlip, want.VFlip, false)
		if cell != wantCell {
			t.Fatalf("cutscene cell %d = 0x%04X, want 0x%04X", i, cell, wantCell)
		}
	}
}

func TestFailFastPaletteOverflowOver15Colors(t *testing.T) {
	dir := t.TempDir()
	// 16x8 PNG: tile (0,0) has 15 distinct opaque colors; tile (1,0) introduces a 16th color.
	writeTestPNG(t, filepath.Join(dir, "overflow_pal.png"), 16, 8, func(x, y int) color.NRGBA {
		if x < 8 {
			idx := (y*8 + x) % 15
			return color.NRGBA{
				R: uint8((idx & 0x07) << 5),
				G: uint8(((idx >> 3) & 0x01) << 6),
				B: uint8(32),
				A: 255,
			}
		}
		// 16th distinct BGR333 color at tile (1, 0):
		return color.NRGBA{R: 224, G: 224, B: 224, A: 255}
	})

	m := &Manifest{
		Package: "assets",
		Tilesets: []ImageSpec{
			{Name: "bad_tiles", Path: "overflow_pal.png"},
		},
	}
	_, err := Bake(m, dir, Options{})
	if err == nil {
		t.Fatal("expected fail-fast error on > 15 opaque colors")
	}
	msg := err.Error()
	for _, want := range []string{"overflow_pal.png", "(1, 0)", "15 opaque colors", "0xEEE"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("palette overflow error missing %q:\n%s", want, msg)
		}
	}

	// Also verify explicit palette > 15 colors in manifest fails fast.
	var explicit16 []string
	for i := 0; i < 16; i++ {
		explicit16 = append(explicit16, "rgb333:"+string(rune('0'+(i%8)))+",0,"+string(rune('0'+(i/8))))
	}
	_, err = Bake(&Manifest{
		Package:  "assets",
		Palettes: []PaletteSpec{{Name: "too_many", Colors: explicit16}},
	}, dir, Options{})
	if err == nil || !strings.Contains(err.Error(), "max 15") {
		t.Fatalf("expected explicit >15 palette error, got: %v", err)
	}
}

func TestFailFastVRAMBudgetOver1536Tiles(t *testing.T) {
	dir := t.TempDir()
	// Draw a PNG with 1,536 unique non-blank 8x8 tiles (256x384 px = 32x48 tiles = 1,536 tiles).
	// Plus blank Tile 0, total active tiles = 1,537 > 1,536 limit -> must fail fast on tile 1535 at (31, 47).
	drawUniqueTiles := func(x, y int) color.NRGBA {
		tx := x / 8
		ty := y / 8
		id := ty*32 + tx + 1 // 1..1536
		lx := x % 8
		ly := y % 8
		bit := ly*8 + lx
		if bit < 12 && ((id>>uint(bit))&1) != 0 {
			return color.NRGBA{R: 224, G: 224, B: 224, A: 255}
		}
		if bit == 63 {
			// Break 4-orientation symmetry uniquely in bottom-right corner using pixel color 2.
			return color.NRGBA{R: 224, G: 32, B: 32, A: 255}
		}
		// Keep top-left corner fixed color 1 so flipping always produces a distinct pattern.
		if bit == 0 {
			return color.NRGBA{R: 32, G: 224, B: 32, A: 255}
		}
		return color.NRGBA{R: 32, G: 32, B: 224, A: 255}
	}

	overflowPath := filepath.Join(dir, "huge_1537.png")
	writeTestPNG(t, overflowPath, 256, 384, drawUniqueTiles)

	_, err := Bake(&Manifest{
		Package: "assets",
		Scenes: []SceneSpec{
			{
				Name:     "over_vram",
				Tilesets: []ImageSpec{{Name: "huge", Path: "huge_1537.png"}},
			},
		},
	}, dir, Options{})
	if err == nil {
		t.Fatal("expected fail-fast error when active tiles exceed 1,536")
	}
	msg := err.Error()
	for _, want := range []string{"over_vram", "1536", "48 KB", "huge_1537.png", "(31, 47)"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("VRAM overflow error missing %q:\n%s", want, msg)
		}
	}

	// Make the final tile (31, 47) blank so we have exactly 1,535 patterns + Tile 0 = 1,536 active tiles -> must pass!
	exactPath := filepath.Join(dir, "exact_1536.png")
	writeTestPNG(t, exactPath, 256, 384, func(x, y int) color.NRGBA {
		if x/8 == 31 && y/8 == 47 {
			return color.NRGBA{}
		}
		return drawUniqueTiles(x, y)
	})
	res, err := Bake(&Manifest{
		Package: "assets",
		Scenes: []SceneSpec{
			{
				Name:     "exact_vram",
				Tilesets: []ImageSpec{{Name: "fit", Path: "exact_1536.png"}},
			},
		},
	}, dir, Options{})
	if err != nil {
		t.Fatalf("expected 1,535 unique + Tile 0 = 1,536 active tiles to fit, got: %v", err)
	}
	if res.Summary.ActiveTiles != 1536 || res.Summary.UniqueTiles != 1535 {
		t.Fatalf("unexpected counts: %+v", res.Summary)
	}
}

func TestRoomMapBakingTMJAndJSONWithSpawnsAndCollision(t *testing.T) {
	dir := t.TempDir()
	// 16x8 tileset PNG: tile 0 = asymmetric pattern, tile 1 = HFlip of tile 0.
	c1 := color.NRGBA{R: 224, G: 192, B: 64, A: 255}
	writeTestPNG(t, filepath.Join(dir, "ruins.png"), 16, 8, func(x, y int) color.NRGBA {
		tx := x / 8
		lx := x % 8
		isLit := (lx == 0) || (y == 7 && lx < 4)
		if tx == 1 {
			isLit = ((7 - lx) == 0) || (y == 7 && (7-lx) < 4)
		}
		if isLit {
			return c1
		}
		return color.NRGBA{}
	})

	// Tiled .tmj map (4x2 8x8 tiles):
	// PlaneA: tile 1 (gid=1), tile 2 (gid=2 -> dedups to tile 1 HFlip!), tile 1 with Tiled HFlip (gid=0x80000001), empty (0).
	// PlaneB: tile 1 with VFlip (gid=0x40000001).
	// Window: tile 1.
	// Collision: row 1 solid.
	// Entities: player, door -> room2, altar, switch.
	tmj := `{
  "width": 4,
  "height": 2,
  "tilewidth": 8,
  "tileheight": 8,
  "orientation": "orthogonal",
  "tilesets": [
    {
      "firstgid": 1,
      "name": "ruins",
      "image": "ruins.png",
      "tilewidth": 8,
      "tileheight": 8,
      "columns": 2,
      "tilecount": 2
    }
  ],
  "layers": [
    {
      "name": "PlaneA",
      "type": "tilelayer",
      "width": 4,
      "height": 2,
      "data": [1, 2, 2147483649, 0, 1, 0, 0, 0],
      "properties": [
        {"name": "palette", "type": "int", "value": 1},
        {"name": "priority", "type": "bool", "value": false}
      ]
    },
    {
      "name": "PlaneB",
      "type": "tilelayer",
      "width": 4,
      "height": 2,
      "data": [1073741825, 0, 0, 0, 0, 0, 0, 0],
      "properties": [
        {"name": "palette", "type": "int", "value": 2}
      ]
    },
    {
      "name": "Window",
      "type": "tilelayer",
      "width": 4,
      "height": 1,
      "data": [1, 0, 0, 0],
      "properties": [
        {"name": "palette", "type": "int", "value": 0},
        {"name": "priority", "type": "bool", "value": true}
      ]
    },
    {
      "name": "Collision",
      "type": "tilelayer",
      "width": 4,
      "height": 2,
      "data": [0, 0, 0, 0, 1, 1, 1, 1]
    },
    {
      "name": "Entities",
      "type": "objectgroup",
      "objects": [
        {"id": 1, "name": "hero_start", "type": "player", "x": 16, "y": 8, "width": 16, "height": 24},
        {"id": 2, "name": "east_gate", "type": "door", "x": 24, "y": 0, "width": 8, "height": 16, "properties": [{"name": "target_room", "type": "string", "value": "room2"}]},
        {"id": 3, "name": "sanctuary", "type": "altar", "x": 8, "y": 8, "width": 16, "height": 16},
        {"id": 4, "name": "belfry_lever", "type": "switch", "x": 20, "y": 8, "width": 8, "height": 8, "properties": [{"name": "param", "type": "int", "value": 7}]}
      ]
    }
  ]
}`
	if err := os.WriteFile(filepath.Join(dir, "room1.tmj"), []byte(tmj), 0o644); err != nil {
		t.Fatal(err)
	}

	// Second room in Chibiten JSON format.
	room2JSON := `{
  "width": 4,
  "height": 2,
  "tileset": "ruins",
  "palette_id": 1,
  "plane_a": [1, 2, 0, 0, 1, 1, 1, 1],
  "collision": [0, 0, 0, 0, 1, 1, 1, 1],
  "spawns": [
    {"kind": "door", "name": "west_gate", "x": 0, "y": 8, "w": 8, "h": 16, "target": "room1"}
  ]
}`
	if err := os.WriteFile(filepath.Join(dir, "room2.json"), []byte(room2JSON), 0o644); err != nil {
		t.Fatal(err)
	}

	m := &Manifest{
		Package: "assets",
		Palettes: []PaletteSpec{
			{Name: "hud", Slot: ptrInt(0), Colors: []string{"#E0C040"}},
			{Name: "fg", Slot: ptrInt(1), Colors: []string{"#E0C040"}},
			{Name: "bg", Slot: ptrInt(2), Colors: []string{"#E0C040"}},
		},
		Tilesets: []ImageSpec{
			{Name: "ruins", Path: "ruins.png", Palette: "fg"},
		},
		Tilemaps: []TilemapSpec{
			{Name: "room1", Path: "room1.tmj"},
			{Name: "room2", Path: "room2.json"},
		},
	}

	res, err := Bake(m, dir, Options{})
	if err != nil {
		t.Fatalf("Bake room maps failed: %v", err)
	}
	if len(res.Project.Tilemaps) != 2 {
		t.Fatalf("expected 2 baked tilemaps, got %d", len(res.Project.Tilemaps))
	}

	r1 := res.Project.Tilemaps[0]
	r2 := res.Project.Tilemaps[1]
	// Check PlaneA cell (0,0), (1,0), (2,0), (3,0).
	cell00 := binary.BigEndian.Uint16(r1.PlaneA[0:2])
	cell10 := binary.BigEndian.Uint16(r1.PlaneA[2:4])
	cell20 := binary.BigEndian.Uint16(r1.PlaneA[4:6])
	cell30 := binary.BigEndian.Uint16(r1.PlaneA[6:8])
	if cell00 != md.PackCell(1, 1, false, false, false) {
		t.Fatalf("PlaneA (0,0) = 0x%04X, want 0x%04X", cell00, md.PackCell(1, 1, false, false, false))
	}
	if cell10 != md.PackCell(1, 1, true, false, false) {
		t.Fatalf("PlaneA (1,0) dedup HFlip = 0x%04X, want 0x%04X", cell10, md.PackCell(1, 1, true, false, false))
	}
	if cell20 != md.PackCell(1, 1, true, false, false) {
		t.Fatalf("PlaneA (2,0) Tiled HFlip = 0x%04X, want 0x%04X", cell20, md.PackCell(1, 1, true, false, false))
	}
	if cell30 != 0 {
		t.Fatalf("PlaneA (3,0) blank = 0x%04X, want 0", cell30)
	}

	// Check PlaneB VFlip and Window Priority.
	pb00 := binary.BigEndian.Uint16(r1.PlaneB[0:2])
	if pb00 != md.PackCell(1, 2, false, true, false) {
		t.Fatalf("PlaneB (0,0) = 0x%04X, want 0x%04X", pb00, md.PackCell(1, 2, false, true, false))
	}
	win00 := binary.BigEndian.Uint16(r1.Window[0:2])
	if win00 != md.PackCell(1, 0, false, false, true) {
		t.Fatalf("Window (0,0) = 0x%04X, want 0x%04X", win00, md.PackCell(1, 0, false, false, true))
	}

	// Check collision grid and cross-room spawn TargetID resolution.
	if r1.Collision[0] != 0 || r1.Collision[4] != 1 {
		t.Fatalf("unexpected collision grid %v", r1.Collision)
	}
	if len(r1.Spawns) != 4 {
		t.Fatalf("expected 4 spawns in room1, got %d", len(r1.Spawns))
	}
	if r1.Spawns[0].Kind != SpawnKindPlayer || r1.Spawns[1].Kind != SpawnKindDoor ||
		r1.Spawns[1].TargetID != r2.AssetID || r1.Spawns[2].Kind != SpawnKindAltar ||
		r1.Spawns[3].Kind != SpawnKindSwitch || r1.Spawns[3].Param != 7 {
		t.Fatalf("unexpected spawns: %+v", r1.Spawns)
	}
	if r2.Spawns[0].TargetID != r1.AssetID {
		t.Fatalf("expected room2 door target to resolve to room1 AssetID %d, got %d", r1.AssetID, r2.Spawns[0].TargetID)
	}
}

func TestPSGAudioBakingJSONAndVGM(t *testing.T) {
	dir := t.TempDir()

	// 1. JSON SFX sequence with note name, envelope, noise, wait, silence.
	sfxJSON := `{
  "loop": false,
  "notes": [
    {"channel": 0, "note": "A4", "frames": 6, "envelope": [14, 10, 6]}
  ],
  "events": [
    {"wait": 2, "channel": 3, "noise_mode": 4, "vol": 9},
    {"wait": 3, "channel": 3, "vol": 4},
    {"wait": 2, "silence": true}
  ]
}`
	if err := os.WriteFile(filepath.Join(dir, "slash.json"), []byte(sfxJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Construct a valid binary VGM 1.50 stream (plus gzipped .vgz variant) with loop offset.
	// Header 0x40 bytes, SN76489 clock = 3579545, data starts at 0x40.
	vgm := make([]byte, 0x40)
	copy(vgm[0:4], "Vgm ")
	binary.LittleEndian.PutUint32(vgm[0x08:0x0C], 0x00000150)
	binary.LittleEndian.PutUint32(vgm[0x0C:0x10], 3579545)
	// Data offset relative to 0x34 -> 0x40 - 0x34 = 0x0C.
	binary.LittleEndian.PutUint32(vgm[0x34:0x38], 0x0C)

	var body []byte
	// Frame 0: tone ch0 period=140 (0x08C -> low=0x0C, high=0x08), atten=2 (vol 13)
	body = append(body, 0x50, 0x8C, 0x50, 0x08, 0x50, 0x92)
	body = append(body, 0x62) // wait 735 samples (1 frame)
	loopPoint := len(vgm) + len(body)
	// Loop target: noise mode=4, atten=5; then wait 2 frames (1470 samples); then noise atten=9 only.
	body = append(body, 0x50, 0xE4, 0x50, 0xF5)
	body = append(body, 0x61, 0xBE, 0x05) // 1470 = 0x05BE (2 frames)
	body = append(body, 0x50, 0xF9)       // noise atten=9 (no mode change!)
	body = append(body, 0x62)             // wait 1 frame
	body = append(body, 0x66)             // end of sound data
	vgm = append(vgm, body...)
	binary.LittleEndian.PutUint32(vgm[0x04:0x08], uint32(len(vgm)-4))
	binary.LittleEndian.PutUint32(vgm[0x1C:0x20], uint32(loopPoint-0x1C))

	if err := os.WriteFile(filepath.Join(dir, "theme.vgm"), vgm, 0o644); err != nil {
		t.Fatal(err)
	}
	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	if _, err := gw.Write(vgm); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "theme.vgz"), gzBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	m := &Manifest{
		Package: "assets",
		Audio: []AudioSpec{
			{Name: "slash_sfx", Path: "slash.json"},
			{Name: "stage_bgm", Path: "theme.vgm"},
			{Name: "stage_bgm_gz", Path: "theme.vgz"},
		},
	}
	res, err := Bake(m, dir, Options{})
	if err != nil {
		t.Fatalf("Bake audio failed: %v", err)
	}
	if len(res.Project.Audio) != 3 {
		t.Fatalf("expected 3 audio streams, got %d", len(res.Project.Audio))
	}

	// Verify VGM and VGZ produce identical bytecode streams with accurate loop offset.
	bgm := res.Project.Audio[1]
	bgmGZ := res.Project.Audio[2]
	if !bytes.Equal(bgm.Data, bgmGZ.Data) {
		t.Fatalf("VGM and VGZ bytecode mismatch: %x vs %x", bgm.Data, bgmGZ.Data)
	}
	if !bgm.HasLoop || bgm.FrameCount != 4 || bgm.LoopOffset == 0 {
		t.Fatalf("unexpected BGM metadata: %+v", bgm)
	}
	// First instruction: PSGOpTone ch=0, period=140 (0x00, 0x8C), atten=2, then PSGOpWait 1.
	wantPrefix := []byte{PSGOpTone, 0, 0x00, 0x8C, 2, PSGOpWait, 1}
	if !bytes.HasPrefix(bgm.Data, wantPrefix) {
		t.Fatalf("BGM stream prefix = % X, want % X", bgm.Data, wantPrefix)
	}
	if int(bgm.LoopOffset) != len(wantPrefix) {
		t.Fatalf("BGM LoopOffset = %d, want %d", bgm.LoopOffset, len(wantPrefix))
	}
	// After 2-frame wait at loop target, noise attenuation update must emit PSGOpAtten (not PSGOpNoise!).
	afterLoop := bgm.Data[bgm.LoopOffset:]
	wantAfterLoop := []byte{PSGOpNoise, 4, 5, PSGOpWait, 2, PSGOpAtten, 3, 9, PSGOpWait, 1, PSGOpLoop, 0, byte(bgm.LoopOffset)}
	if !bytes.Equal(afterLoop, wantAfterLoop) {
		t.Fatalf("BGM loop body = % X, want % X", afterLoop, wantAfterLoop)
	}

	// Verify VGM with zero PSG writes fails fast.
	badVGM := make([]byte, 0x42)
	copy(badVGM[0:4], "Vgm ")
	binary.LittleEndian.PutUint32(badVGM[0x08:0x0C], 0x00000100)
	badVGM[0x40] = 0x62
	badVGM[0x41] = 0x66
	if err := os.WriteFile(filepath.Join(dir, "nop.vgm"), badVGM, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Bake(&Manifest{
		Package: "assets",
		Audio:   []AudioSpec{{Name: "bad", Path: "nop.vgm"}},
	}, dir, Options{}); err == nil {
		t.Fatal("expected fail-fast error on VGM with zero PSG writes")
	}
}

func TestTMJ16x16MetatileExpansionAndDiagonalFlipError(t *testing.T) {
	dir := t.TempDir()
	// 16x16 PNG = 1 metatile of 2x2 8x8 tiles.
	writeTestPNG(t, filepath.Join(dir, "meta.png"), 16, 16, func(x, y int) color.NRGBA {
		if x < 8 && y < 8 {
			return color.NRGBA{R: 224, G: 0, B: 0, A: 255}
		}
		if x >= 8 && y < 8 {
			return color.NRGBA{R: 0, G: 224, B: 0, A: 255}
		}
		if x < 8 && y >= 8 {
			return color.NRGBA{R: 0, G: 0, B: 224, A: 255}
		}
		return color.NRGBA{R: 224, G: 224, B: 0, A: 255}
	})

	tmj16 := `{
  "width": 1,
  "height": 1,
  "tilewidth": 16,
  "tileheight": 16,
  "orientation": "orthogonal",
  "tilesets": [{"firstgid": 1, "name": "meta", "image": "meta.png", "tilewidth": 16, "tileheight": 16, "columns": 1, "tilecount": 1}],
  "layers": [{"name": "PlaneA", "type": "tilelayer", "width": 1, "height": 1, "data": [2147483649]}]
}`
	if err := os.WriteFile(filepath.Join(dir, "meta.tmj"), []byte(tmj16), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Bake(&Manifest{
		Package:  "assets",
		Tilemaps: []TilemapSpec{{Name: "meta_room", Path: "meta.tmj"}},
	}, dir, Options{})
	if err != nil {
		t.Fatalf("16x16 TMJ failed: %v", err)
	}
	tm := res.Project.Tilemaps[0]
	if tm.Width != 2 || tm.Height != 2 {
		t.Fatalf("expected 2x2 expanded 8x8 map, got %dx%d", tm.Width, tm.Height)
	}
	// Original 8x8 tiles: (0,0)=tile 1, (1,0)=tile 2, (0,1)=tile 3, (1,1)=tile 4.
	// With HFlip on the 16x16 metatile, left/right columns swap and each cell carries HFlip!
	c00 := binary.BigEndian.Uint16(tm.PlaneA[0:2])
	c10 := binary.BigEndian.Uint16(tm.PlaneA[2:4])
	if c00 != md.PackCell(2, 0, true, false, false) || c10 != md.PackCell(1, 0, true, false, false) {
		t.Fatalf("unexpected HFlipped 16x16 expansion top row: c00=0x%04X c10=0x%04X", c00, c10)
	}

	// Diagonal flip flag (0x20000000 | 1 = 536870913) must fail fast.
	tmjDiag := `{
  "width": 1,
  "height": 1,
  "tilewidth": 8,
  "tileheight": 8,
  "orientation": "orthogonal",
  "tilesets": [{"firstgid": 1, "name": "meta", "image": "meta.png", "tilewidth": 8, "tileheight": 8, "columns": 2, "tilecount": 4}],
  "layers": [{"name": "PlaneA", "type": "tilelayer", "width": 1, "height": 1, "data": [536870913]}]
}`
	if err := os.WriteFile(filepath.Join(dir, "diag.tmj"), []byte(tmjDiag), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Bake(&Manifest{
		Package:  "assets",
		Tilemaps: []TilemapSpec{{Name: "diag_room", Path: "diag.tmj"}},
	}, dir, Options{}); err == nil || !strings.Contains(err.Error(), "diagonal") {
		t.Fatalf("expected diagonal flip fail-fast error, got: %v", err)
	}
}

func TestBGR333TrueSnapAndFailFastOptions(t *testing.T) {
	dir := t.TempDir()
	// Verify true DAC level snapping (0x00, 0x24, 0x49, 0x6D, 0x92, 0xB6, 0xDB, 0xFF)
	// and that >15 colors still fails fast when auto_palette is false.
	writeTestPNG(t, filepath.Join(dir, "true_bgr.png"), 8, 8, func(x, y int) color.NRGBA {
		if x == 0 && y == 0 {
			return color.NRGBA{R: 0xFF, G: 0xDB, B: 0xB6, A: 255} // rgb333 = (7, 6, 5)
		}
		if x == 1 && y == 0 {
			return color.NRGBA{R: 30, G: 19, B: 18, A: 255} // nearest to (0x24, 0x24, 0x00) -> rgb333 = (1, 1, 0)
		}
		return color.NRGBA{}
	})

	res, err := Bake(&Manifest{
		Package: "assets",
		Tilesets: []ImageSpec{
			{Name: "true_snap", Path: "true_bgr.png", Quantize: "bgr333"},
		},
	}, dir, Options{})
	if err != nil {
		t.Fatalf("Bake bgr333 failed: %v", err)
	}
	pal := res.Project.Palettes[0]
	if pal.ColorCount != 2 {
		t.Fatalf("expected 2 colors, got %d", pal.ColorCount)
	}
	if pal.Colors[1] != md.PackBGR333(7, 6, 5) {
		t.Fatalf("color 1 = 0x%04X, want 0x%04X", pal.Colors[1], md.PackBGR333(7, 6, 5))
	}
	if pal.Colors[2] != md.PackBGR333(1, 1, 0) {
		t.Fatalf("color 2 = 0x%04X, want 0x%04X", pal.Colors[2], md.PackBGR333(1, 1, 0))
	}

	// Verify >15 BGR333 colors still fails fast when auto_palette is false.
	writeTestPNG(t, filepath.Join(dir, "many.png"), 16, 8, func(x, y int) color.NRGBA {
		idx := y*16 + x
		if idx < 16 {
			r := uint8((idx & 7) * 36)
			g := uint8(((idx >> 3) & 1) * 73)
			return color.NRGBA{R: r, G: g, B: 0, A: 255}
		}
		return color.NRGBA{}
	})
	if _, err := Bake(&Manifest{
		Package:  "assets",
		Tilesets: []ImageSpec{{Name: "many", Path: "many.png", Quantize: "bgr333"}},
	}, dir, Options{}); err == nil || !strings.Contains(err.Error(), "15 opaque colors") {
		t.Fatalf("expected fail-fast >15 color error under bgr333 without auto_palette, got: %v", err)
	}

	// Verify invalid quantize/scale/target_width fail fast.
	for _, bad := range []ImageSpec{
		{Name: "bad_q", Path: "true_bgr.png", Quantize: "floyd"},
		{Name: "bad_s", Path: "true_bgr.png", ScaleMode: "lanczos"},
		{Name: "bad_w", Path: "true_bgr.png", TargetWidth: 30, TargetHeight: 32},
		{Name: "bad_ck", Path: "true_bgr.png", ChromaKey: "magenta"},
	} {
		if _, err := Bake(&Manifest{Package: "assets", Tilesets: []ImageSpec{bad}}, dir, Options{}); err == nil {
			t.Fatalf("expected fail-fast validation error for spec %+v", bad)
		}
	}
}

func TestAutoPaletteAndBayer4Quantization(t *testing.T) {
	dir := t.TempDir()
	// 1. High-color 64x32 gradient image with transparent border (<50% alpha).
	writeTestPNG(t, filepath.Join(dir, "grad.png"), 64, 32, func(x, y int) color.NRGBA {
		if x < 2 || y < 2 || x >= 62 || y >= 30 {
			return color.NRGBA{R: 200, G: 100, B: 50, A: 64} // transparent cutout border
		}
		return color.NRGBA{
			R: uint8((x * 255) / 63),
			G: uint8((y * 255) / 31),
			B: uint8(((x + y) * 255) / 94),
			A: 255,
		}
	})

	// Test auto_palette with bgr333 and bayer4.
	resBGR, err := Bake(&Manifest{
		Package: "assets",
		Cutscenes: []ImageSpec{
			{Name: "panel_bgr", Path: "grad.png", Quantize: "bgr333", AutoPalette: true},
		},
	}, dir, Options{})
	if err != nil {
		t.Fatalf("auto_palette bgr333 failed: %v", err)
	}
	palBGR := resBGR.Project.Palettes[0]
	if palBGR.ColorCount == 0 || palBGR.ColorCount > MaxOpaqueColorsPerPalette {
		t.Fatalf("auto_palette color count %d out of 1..15", palBGR.ColorCount)
	}
	if palBGR.Colors[0] != 0 {
		t.Fatalf("expected index 0 transparent/0, got 0x%04X", palBGR.Colors[0])
	}
	// Transparent border pixel (0,0) must encode as nibble 0.
	if resBGR.Project.Scenes[0].Pool.Patterns()[0][0]>>4 != 0 {
		t.Fatalf("expected transparent pixel (0,0) to map to index 0, got %d", resBGR.Project.Scenes[0].Pool.Patterns()[0][0]>>4)
	}

	resBayer1, err := Bake(&Manifest{
		Package: "assets",
		Cutscenes: []ImageSpec{
			{Name: "panel_bayer", Path: "grad.png", Quantize: "bayer4", AutoPalette: true},
		},
	}, dir, Options{})
	if err != nil {
		t.Fatalf("auto_palette bayer4 failed: %v", err)
	}
	resBayer2, err := Bake(&Manifest{
		Package: "assets",
		Cutscenes: []ImageSpec{
			{Name: "panel_bayer", Path: "grad.png", Quantize: "bayer4", AutoPalette: true},
		},
	}, dir, Options{})
	if err != nil {
		t.Fatalf("auto_palette bayer4 run 2 failed: %v", err)
	}
	if !bytes.Equal(resBayer1.GoSource, resBayer2.GoSource) {
		t.Fatal("auto_palette + bayer4 output is not deterministic")
	}

	// 2. Explicit 2-color palette (black, white) with bayer4 on a 16x16 ramp 0..255.
	writeTestPNG(t, filepath.Join(dir, "ramp.png"), 16, 16, func(x, y int) color.NRGBA {
		v := uint8((x * 255) / 15)
		return color.NRGBA{R: v, G: v, B: v, A: 255}
	})
	resRamp, err := Bake(&Manifest{
		Package: "assets",
		Palettes: []PaletteSpec{
			{Name: "bw", Slot: ptrInt(0), Colors: []string{"#000000", "#FFFFFF"}},
		},
		Cutscenes: []ImageSpec{
			{Name: "ramp", Path: "ramp.png", Palette: "bw", Quantize: "bayer4"},
		},
	}, dir, Options{})
	if err != nil {
		t.Fatalf("explicit 2-color bayer4 failed: %v", err)
	}
	// Verify left column (x=0 -> black) maps to index 1, right column (x=15 -> white) maps to index 2,
	// and middle columns (x=7,8) exhibit ordered dithering mixing indices 1 and 2.
	imgRamp := resRamp.Project.Images[0]
	var sawMid1, sawMid2 bool
	for y := 0; y < 16; y++ {
		tx0 := imgRamp.Placements[(y/8)*2+0]
		pat0 := resRamp.Project.Scenes[0].Pool.Patterns()[tx0.TileID-1]
		leftPix := tilePixel(flipTile(pat0, tx0.HFlip, tx0.VFlip), 0, y%8)
		if leftPix != 1 {
			t.Fatalf("expected x=0 black pixel to map to index 1, got %d at y=%d", leftPix, y)
		}
		midPix := tilePixel(flipTile(pat0, tx0.HFlip, tx0.VFlip), 7, y%8)
		if midPix == 1 {
			sawMid1 = true
		} else if midPix == 2 {
			sawMid2 = true
		}
		tx1 := imgRamp.Placements[(y/8)*2+1]
		pat1 := resRamp.Project.Scenes[0].Pool.Patterns()[tx1.TileID-1]
		rightPix := tilePixel(flipTile(pat1, tx1.HFlip, tx1.VFlip), 7, y%8)
		if rightPix != 2 {
			t.Fatalf("expected x=15 white pixel to map to index 2, got %d at y=%d", rightPix, y)
		}
	}
	if !sawMid1 || !sawMid2 {
		t.Fatalf("expected ordered Bayer4 dithering in mid-ramp (saw1=%v saw2=%v)", sawMid1, sawMid2)
	}

	// Without explicit palette or auto_palette, >15 color bayer4 must fail fast.
	if _, err := Bake(&Manifest{
		Package:   "assets",
		Cutscenes: []ImageSpec{{Name: "fail_bayer", Path: "grad.png", Quantize: "bayer4"}},
	}, dir, Options{}); err == nil {
		t.Fatal("expected fail-fast error for >15 color bayer4 without explicit or auto_palette")
	}
}

func TestDownscaleBoxNearestAndChromaKey(t *testing.T) {
	dir := t.TempDir()
	// 120x120 high-res artwork (non-multiple of 8) with magenta chroma key (#FF00FF)
	// and a rich shaded core, downscaled via box filter to 32x32 sprite frame.
	writeTestPNG(t, filepath.Join(dir, "hires_sprite.png"), 120, 120, func(x, y int) color.NRGBA {
		dx := x - 60
		dy := y - 60
		if dx*dx+dy*dy > 40*40 {
			return color.NRGBA{R: 255, G: 0, B: 255, A: 255} // magenta chroma key
		}
		return color.NRGBA{
			R: uint8(160 + (x*95)/120),
			G: uint8(40 + (y*120)/120),
			B: 48,
			A: 255,
		}
	})

	// Also test nearest downscale 64x64 -> 32x32 with alpha cutout.
	writeTestPNG(t, filepath.Join(dir, "hires_near.png"), 64, 64, func(x, y int) color.NRGBA {
		if x < 16 || x >= 48 || y < 16 || y >= 48 {
			return color.NRGBA{}
		}
		return color.NRGBA{R: 0x24, G: 0x92, B: 0xDB, A: 255}
	})

	res, err := Bake(&Manifest{
		Package: "assets",
		Sprites: []ImageSpec{
			{
				Name:         "hero_hd",
				Path:         "hires_sprite.png",
				TargetWidth:  32,
				TargetHeight: 32,
				FrameW:       32,
				FrameH:       32,
				ChromaKey:    "#FF00FF",
				Quantize:     "bayer4",
				AutoPalette:  true,
			},
			{
				Name:         "badge_near",
				Path:         "hires_near.png",
				TargetWidth:  32,
				TargetHeight: 32,
				ScaleMode:    "nearest",
				FrameW:       32,
				FrameH:       32,
				Quantize:     "bgr333",
				AutoPalette:  true,
			},
		},
	}, dir, Options{})
	if err != nil {
		t.Fatalf("downscale Bake failed: %v", err)
	}

	hero := res.Project.Images[0]
	if hero.WidthTiles != 4 || hero.HeightTiles != 4 || hero.FrameW != 32 || hero.FrameH != 32 || hero.FrameCount != 1 {
		t.Fatalf("unexpected downscaled sprite dims: %+v", hero)
	}
	// Corner tile (0,0) pixel (0,0) was magenta chroma key -> must be transparent nibble 0.
	if hero.TileBytes[0]>>4 != 0 {
		t.Fatalf("expected chroma_key corner to be transparent index 0, got %d", hero.TileBytes[0]>>4)
	}
	// Ensure no palette color picked magenta (#FF00FF -> 0xE0E).
	magentaBGR := md.PackBGR333(7, 0, 7)
	for i := 1; i <= hero.Palette.ColorCount; i++ {
		if hero.Palette.Colors[i] == magentaBGR {
			t.Fatalf("chroma_key magenta 0x%04X leaked into palette slot %d", magentaBGR, i)
		}
	}

	badge := res.Project.Images[1]
	if badge.WidthTiles != 4 || badge.HeightTiles != 4 {
		t.Fatalf("unexpected nearest-downscaled dims: %dx%d", badge.WidthTiles, badge.HeightTiles)
	}
	if badge.TileBytes[0]>>4 != 0 {
		t.Fatalf("expected alpha cutout corner to be transparent index 0, got %d", badge.TileBytes[0]>>4)
	}
}

func TestYM2612FMAndPSGAudioBaking(t *testing.T) {
	dir := t.TempDir()

	// Multi-channel FM + PSG score with unsorted events across frames,
	// YM2612 patch table, PatchLoad, NoteOn (explicit block/fnum + note name A4),
	// NoteOff, Pan, PSG Tone/Noise/Atten, and loop_frame after initial PatchLoad.
	scoreA := `{
  "loop": true,
  "loop_frame": 1,
  "total_frames": 10,
  "patches": [
    {
      "name": "brass",
      "alg": 4,
      "fb": 5,
      "pan": "lr",
      "ops": [
        {"dt": 1, "mul": 2, "tl": 24, "rs": 1, "ar": 31, "am": 0, "d1r": 8, "d2r": 4, "d1l": 3, "rr": 7, "ssg": 0},
        {"dt": 0, "mul": 1, "tl": 12, "rs": 0, "ar": 28, "am": 1, "d1r": 6, "d2r": 2, "d1l": 2, "rr": 8, "ssg": 0},
        {"dt": 7, "mul": 1, "tl": 20, "rs": 0, "ar": 30, "am": 0, "d1r": 5, "d2r": 1, "d1l": 4, "rr": 6, "ssg": 8},
        {"dt": 0, "mul": 2, "tl": 10, "rs": 1, "ar": 31, "am": 0, "d1r": 7, "d2r": 3, "d1l": 2, "rr": 9, "ssg": 0}
      ]
    }
  ],
  "events": [
    {"frame": 5, "type": "fm_note_off", "ch": 0},
    {"frame": 1, "type": "fm_note_on", "ch": 0, "note": "A4", "vel": 110},
    {"frame": 0, "type": "fm_patch_load", "ch": 0, "patch": "brass"},
    {"frame": 1, "type": "fm_note_on", "ch": 3, "patch": 0, "block": 3, "fnum": 720, "vel": 96},
    {"frame": 3, "type": "fm_pan", "ch": 3, "pan": "l"},
    {"frame": 1, "type": "psg_tone", "ch": 0, "period": 254, "vol": 12},
    {"frame": 3, "type": "psg_noise", "noise_mode": 4, "atten": 6},
    {"frame": 5, "type": "psg_atten", "ch": 0, "atten": 15}
  ]
}`
	// Same events in reversed order at identical frames -> must yield byte-identical output.
	scoreB := `{
  "loop": true,
  "loop_frame": 1,
  "total_frames": 10,
  "patches": {
    "brass": {
      "alg": 4,
      "fb": 5,
      "pan": 3,
      "ops": [
        {"dt": 1, "mul": 2, "tl": 24, "rs": 1, "ar": 31, "am": 0, "d1r": 8, "d2r": 4, "d1l": 3, "rr": 7, "ssg": 0},
        {"dt": 0, "mul": 1, "tl": 12, "rs": 0, "ar": 28, "am": 1, "d1r": 6, "d2r": 2, "d1l": 2, "rr": 8, "ssg": 0},
        {"dt": 7, "mul": 1, "tl": 20, "rs": 0, "ar": 30, "am": 0, "d1r": 5, "d2r": 1, "d1l": 4, "rr": 6, "ssg": 8},
        {"dt": 0, "mul": 2, "tl": 10, "rs": 1, "ar": 31, "am": 0, "d1r": 7, "d2r": 3, "d1l": 2, "rr": 9, "ssg": 0}
      ]
    }
  },
  "events": [
    {"frame": 0, "type": "fm_patch_load", "ch": 0, "patch": "brass"},
    {"frame": 1, "type": "fm_note_on", "ch": 0, "note": "A4", "vel": 110},
    {"frame": 1, "type": "fm_note_on", "ch": 3, "patch": "brass", "block": 3, "fnum": 720, "vel": 96},
    {"frame": 1, "type": "psg_tone", "ch": 0, "period": 254, "vol": 12},
    {"frame": 3, "type": "fm_pan", "ch": 3, "pan": "l"},
    {"frame": 3, "type": "psg_noise", "noise_mode": 4, "atten": 6},
    {"frame": 5, "type": "fm_note_off", "ch": 0},
    {"frame": 5, "type": "psg_atten", "ch": 0, "atten": 15}
  ]
}`
	if err := os.WriteFile(filepath.Join(dir, "boss_a.json"), []byte(scoreA), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "boss_b.json"), []byte(scoreB), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Bake(&Manifest{
		Package: "assets",
		Audio: []AudioSpec{
			{Name: "boss_a", Path: "boss_a.json"},
			{Name: "boss_b", Path: "boss_b.json"},
		},
	}, dir, Options{})
	if err != nil {
		t.Fatalf("Bake FM+PSG audio failed: %v", err)
	}
	audA := res.Project.Audio[0]
	audB := res.Project.Audio[1]
	if !bytes.Equal(audA.Data, audB.Data) {
		t.Fatalf("FM+PSG bytecode mismatch between equivalent scores:\n% X\nvs\n% X", audA.Data, audB.Data)
	}
	if !audA.HasLoop || audA.FrameCount != 10 {
		t.Fatalf("unexpected FM audio metadata: %+v", audA)
	}
	// Frame 0: FMOpPatchLoad (32 bytes) + PSGOpWait 1 (2 bytes) -> LoopOffset = 34.
	if audA.LoopOffset != 34 {
		t.Fatalf("LoopOffset = %d, want 34", audA.LoopOffset)
	}

	// Verify exact byte encoding of frame 0 PatchLoad and frame 1 NoteOn(A4 -> block=4, fnum=1083).
	wantPatch := []byte{
		FMOpPatchLoad, 0,
		(5 << 3) | 4, 0xC0,
		(1 << 4) | 2, 24, (1 << 6) | 31, 8, 4, (3 << 4) | 7, 0,
		(0 << 4) | 1, 12, 28, 0x80 | 6, 2, (2 << 4) | 8, 0,
		(7 << 4) | 1, 20, 30, 5, 1, (4 << 4) | 6, 8,
		(0 << 4) | 2, 10, (1 << 6) | 31, 7, 3, (2 << 4) | 9, 0,
	}
	if !bytes.HasPrefix(audA.Data, wantPatch) {
		t.Fatalf("PatchLoad bytes = % X, want prefix % X", audA.Data[:32], wantPatch)
	}
	if audA.Data[32] != PSGOpWait || audA.Data[33] != 1 {
		t.Fatalf("expected wait 1 before loop point, got % X", audA.Data[32:34])
	}
	// At offset 34 (loop point): FMOpNoteOn ch=0, A4 (block=4, fnum=1083=0x43B -> hi=(4<<3)|4=0x24, lo=0x3B), vel=110.
	wantNoteA4 := []byte{FMOpNoteOn, 0, 0x24, 0x3B, 110}
	if !bytes.Equal(audA.Data[34:39], wantNoteA4) {
		t.Fatalf("NoteOn A4 bytes = % X, want % X", audA.Data[34:39], wantNoteA4)
	}
	// Channel 3 auto-loaded patch 0 (32 bytes) followed by NoteOn (block=3, fnum=720=0x2D0 -> hi=0x1A, lo=0xD0, vel=96).
	if audA.Data[39] != FMOpPatchLoad || audA.Data[40] != 3 {
		t.Fatalf("expected ch3 auto PatchLoad, got % X", audA.Data[39:41])
	}
	wantNoteCh3 := []byte{FMOpNoteOn, 3, 0x1A, 0xD0, 96}
	if !bytes.Equal(audA.Data[71:76], wantNoteCh3) {
		t.Fatalf("NoteOn ch3 bytes = % X, want % X", audA.Data[71:76], wantNoteCh3)
	}

	// Verify fail-fast validation on invalid FM inputs.
	badScores := []struct {
		name string
		json string
	}{
		{"bad_ch", `{"events":[{"frame":0,"type":"fm_note_off","ch":6}]}`},
		{"bad_vel", `{"events":[{"frame":0,"type":"fm_note_on","ch":0,"block":4,"fnum":1083,"vel":128}]}`},
		{"bad_block", `{"events":[{"frame":0,"type":"fm_note_on","ch":0,"block":8,"fnum":1083}]}`},
		{"bad_fnum", `{"events":[{"frame":0,"type":"fm_note_on","ch":0,"block":4,"fnum":2048}]}`},
		{"bad_patch", `{"events":[{"frame":0,"type":"fm_patch_load","ch":0,"patch":"missing"}]}`},
		{"bad_ops", `{"patches":[{"name":"p","alg":0,"fb":0,"ops":[]}],"events":[{"frame":0,"type":"fm_patch_load","ch":0,"patch":"p"}]}`},
		{"bad_mix", `{"events":[{"frame":0,"type":"fm_note_off","ch":0},{"wait":2,"type":"fm_note_off","ch":0}]}`},
	}
	for _, tc := range badScores {
		p := filepath.Join(dir, tc.name+".json")
		if err := os.WriteFile(p, []byte(tc.json), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Bake(&Manifest{
			Package: "assets",
			Audio:   []AudioSpec{{Name: tc.name, Path: tc.name + ".json"}},
		}, dir, Options{}); err == nil {
			t.Fatalf("expected fail-fast error for %s", tc.name)
		}
	}
}

func TestJSONPatchTableUnmarshalAndLookup(t *testing.T) {
	const fourOps = `[
		{"dt": 0, "mul": 1, "tl": 20, "rs": 0, "ar": 31, "am": 0, "d1r": 4, "d2r": 1, "d1l": 2, "rr": 7, "ssg": 0},
		{"dt": 0, "mul": 1, "tl": 10, "rs": 0, "ar": 31, "am": 0, "d1r": 4, "d2r": 1, "d1l": 2, "rr": 7, "ssg": 0},
		{"dt": 0, "mul": 1, "tl": 20, "rs": 0, "ar": 31, "am": 0, "d1r": 4, "d2r": 1, "d1l": 2, "rr": 7, "ssg": 0},
		{"dt": 0, "mul": 1, "tl": 10, "rs": 0, "ar": 31, "am": 0, "d1r": 4, "d2r": 1, "d1l": 2, "rr": 7, "ssg": 0}
	]`

	t.Run("empty_and_null", func(t *testing.T) {
		var empty jsonPatchTable
		if err := empty.UnmarshalJSON([]byte("   ")); err != nil {
			t.Fatalf("UnmarshalJSON empty: %v", err)
		}
		if len(empty.byIndex) != 0 || empty.byName != nil {
			t.Fatalf("empty patch table mutated state: byIndex=%d byName=%v", len(empty.byIndex), empty.byName)
		}

		var nullTbl jsonPatchTable
		if err := nullTbl.UnmarshalJSON([]byte("null")); err != nil {
			t.Fatalf("UnmarshalJSON null: %v", err)
		}
		if len(nullTbl.byIndex) != 0 || nullTbl.byName != nil {
			t.Fatalf("null patch table mutated state: byIndex=%d byName=%v", len(nullTbl.byIndex), nullTbl.byName)
		}

		raw := []byte(`{"patches": null, "events": [{"frame": 0, "type": "fm_note_off", "ch": 0}]}`)
		stream, _, _, _, err := compileJSONAudio(raw, "null_patches.json", nil)
		if err != nil {
			t.Fatalf("compileJSONAudio with null patches: %v", err)
		}
		want := []byte{FMOpNoteOff, 0, PSGOpEnd}
		if !bytes.Equal(stream, want) {
			t.Fatalf("stream = % X, want % X", stream, want)
		}
	})

	t.Run("array_form_resolves_name_and_id", func(t *testing.T) {
		raw := []byte(`{
			"patches": [
				{"name": "pad", "alg": 2, "fb": 1, "ops": ` + fourOps + `},
				{"name": "lead", "id": "lead_id", "alg": 5, "fb": 3, "ops": ` + fourOps + `},
				{"id": "bass_id", "alg": 1, "fb": 2, "ops": ` + fourOps + `}
			],
			"events": [
				{"frame": 0, "type": "fm_patch_load", "ch": 0, "patch": "lead_id"},
				{"frame": 0, "type": "fm_patch_load", "ch": 1, "patch": "bass_id"}
			]
		}`)

		var seq jsonAudioSeq
		if err := json.Unmarshal(raw, &seq); err != nil {
			t.Fatalf("json.Unmarshal array patches: %v", err)
		}
		if len(seq.Patches.byIndex) != 3 {
			t.Fatalf("byIndex len = %d, want 3", len(seq.Patches.byIndex))
		}
		for key, wantIdx := range map[string]int{
			"pad":     0,
			"lead":    1,
			"lead_id": 1,
			"bass_id": 2,
		} {
			got, ok := seq.Patches.byName[key]
			if !ok || got != wantIdx {
				t.Fatalf("byName[%q] = (%d, %v), want (%d, true)", key, got, ok, wantIdx)
			}
		}
		if _, ok := seq.Patches.byName[""]; ok {
			t.Fatalf("empty key unexpectedly registered in byName: %v", seq.Patches.byName)
		}

		stream, _, _, _, err := compileJSONAudio(raw, "array_id.json", nil)
		if err != nil {
			t.Fatalf("compileJSONAudio array id lookup: %v", err)
		}
		// Each FMOpPatchLoad is 32 bytes: [FMOpPatchLoad, ch, fbAlg, pan, 28 op bytes].
		if len(stream) < 64 {
			t.Fatalf("stream len = %d, want >= 64", len(stream))
		}
		if stream[0] != FMOpPatchLoad || stream[1] != 0 || stream[2] != ((3<<3)|5) {
			t.Fatalf("ch0 patch load header = % X, want % X", stream[:3], []byte{FMOpPatchLoad, 0, (3 << 3) | 5})
		}
		if stream[32] != FMOpPatchLoad || stream[33] != 1 || stream[34] != ((2<<3)|1) {
			t.Fatalf("ch1 patch load header = % X, want % X", stream[32:35], []byte{FMOpPatchLoad, 1, (2 << 3) | 1})
		}
	})

	t.Run("map_form_defaults_name_and_resolves_key_and_id", func(t *testing.T) {
		raw := []byte(`{
			"patches": {
				"alpha": {"id": "p_alpha", "alg": 3, "fb": 2, "ops": ` + fourOps + `},
				"beta":  {"name": "Custom Beta", "alg": 6, "fb": 4, "ops": ` + fourOps + `},
				"gamma": {"id": "p_gamma", "alg": 7, "fb": 5, "ops": ` + fourOps + `}
			},
			"events": [
				{"frame": 0, "type": "fm_patch_load", "ch": 0, "patch": "alpha"},
				{"frame": 0, "type": "fm_patch_load", "ch": 1, "patch": "p_alpha"},
				{"frame": 0, "type": "fm_patch_load", "ch": 2, "patch": "p_gamma"}
			]
		}`)

		var seq jsonAudioSeq
		if err := json.Unmarshal(raw, &seq); err != nil {
			t.Fatalf("json.Unmarshal map patches: %v", err)
		}
		if len(seq.Patches.byIndex) != 3 {
			t.Fatalf("byIndex len = %d, want 3", len(seq.Patches.byIndex))
		}
		if seq.Patches.byIndex[0].Name != "alpha" {
			t.Fatalf("byIndex[0].Name = %q, want %q", seq.Patches.byIndex[0].Name, "alpha")
		}
		if seq.Patches.byIndex[1].Name != "Custom Beta" {
			t.Fatalf("byIndex[1].Name = %q, want %q", seq.Patches.byIndex[1].Name, "Custom Beta")
		}
		if seq.Patches.byIndex[2].Name != "gamma" {
			t.Fatalf("byIndex[2].Name = %q, want %q", seq.Patches.byIndex[2].Name, "gamma")
		}
		for key, wantIdx := range map[string]int{
			"alpha":   0,
			"p_alpha": 0,
			"beta":    1,
			"gamma":   2,
			"p_gamma": 2,
		} {
			got, ok := seq.Patches.byName[key]
			if !ok || got != wantIdx {
				t.Fatalf("byName[%q] = (%d, %v), want (%d, true)", key, got, ok, wantIdx)
			}
		}
		if _, ok := seq.Patches.byName[""]; ok {
			t.Fatalf("empty key unexpectedly registered in byName: %v", seq.Patches.byName)
		}

		stream, _, _, _, err := compileJSONAudio(raw, "map_id.json", nil)
		if err != nil {
			t.Fatalf("compileJSONAudio map key/id lookup: %v", err)
		}
		if len(stream) < 96 {
			t.Fatalf("stream len = %d, want >= 96", len(stream))
		}
		if stream[0] != FMOpPatchLoad || stream[1] != 0 || stream[2] != ((2<<3)|3) {
			t.Fatalf("ch0 patch load header = % X, want % X", stream[:3], []byte{FMOpPatchLoad, 0, (2 << 3) | 3})
		}
		if stream[32] != FMOpPatchLoad || stream[33] != 1 || stream[34] != ((2<<3)|3) {
			t.Fatalf("ch1 patch load header = % X, want % X", stream[32:35], []byte{FMOpPatchLoad, 1, (2 << 3) | 3})
		}
		if stream[64] != FMOpPatchLoad || stream[65] != 2 || stream[66] != ((5<<3)|7) {
			t.Fatalf("ch2 patch load header = % X, want % X", stream[64:67], []byte{FMOpPatchLoad, 2, (5 << 3) | 7})
		}
	})
}

func TestBakeAudioAssetMagicByteFormatDetection(t *testing.T) {
	dir := t.TempDir()

	// Build a minimal valid VGM 1.50 stream with one PSG tone write and one frame wait.
	vgm := make([]byte, 0x40)
	copy(vgm[0:4], "Vgm ")
	binary.LittleEndian.PutUint32(vgm[0x08:0x0C], 0x00000150)
	binary.LittleEndian.PutUint32(vgm[0x0C:0x10], 3579545)
	binary.LittleEndian.PutUint32(vgm[0x34:0x38], 0x0C)
	body := []byte{
		0x50, 0x8C, 0x50, 0x08, 0x50, 0x92, // ch0 period=140, atten=2
		0x62, // wait 1 NTSC frame
		0x66, // end of sound data
	}
	vgm = append(vgm, body...)
	binary.LittleEndian.PutUint32(vgm[0x04:0x08], uint32(len(vgm)-4))

	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	if _, err := gw.Write(vgm); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}

	files := map[string][]byte{
		"ref.vgm":     vgm,
		"raw_vgm.bin": vgm,           // uncompressed VGM with non-.vgm/.vgz extension
		"gz_vgm.bin":  gzBuf.Bytes(), // gzipped VGM with non-.vgz extension (.bin)
		"gz_vgm.vgm":  gzBuf.Bytes(), // gzipped VGM with .vgm extension
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	res, err := Bake(&Manifest{
		Package: "assets",
		Audio: []AudioSpec{
			{Name: "ref", Path: "ref.vgm"},
			{Name: "raw_bin", Path: "raw_vgm.bin"},
			{Name: "gz_bin", Path: "gz_vgm.bin"},
			{Name: "gz_vgm", Path: "gz_vgm.vgm"},
		},
	}, dir, Options{})
	if err != nil {
		t.Fatalf("Bake magic-byte audio failed: %v", err)
	}

	ref := res.Project.Audio[0]
	wantData := []byte{PSGOpTone, 0, 0x00, 0x8C, 2, PSGOpWait, 1, PSGOpEnd}
	if !bytes.Equal(ref.Data, wantData) {
		t.Fatalf("ref stream = % X, want % X", ref.Data, wantData)
	}
	for _, aud := range res.Project.Audio[1:] {
		if !bytes.Equal(aud.Data, ref.Data) {
			t.Fatalf("%s bytecode = % X, want % X", aud.Name, aud.Data, ref.Data)
		}
		if aud.FrameCount != ref.FrameCount || aud.HasLoop != ref.HasLoop {
			t.Fatalf("%s metadata = (frames=%d loop=%v), want (frames=%d loop=%v)",
				aud.Name, aud.FrameCount, aud.HasLoop, ref.FrameCount, ref.HasLoop)
		}
	}

	// Short non-gzip / non-VGM payloads must fail cleanly without panicking on magic-byte checks.
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"short_1b.bin", []byte{0x1F}},
		{"short_3b.bin", []byte("Vgm")},
	} {
		if err := os.WriteFile(filepath.Join(dir, tc.name), tc.data, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Bake(&Manifest{
			Package: "assets",
			Audio:   []AudioSpec{{Name: tc.name, Path: tc.name}},
		}, dir, Options{}); err == nil {
			t.Fatalf("expected error for truncated audio %s", tc.name)
		}
	}
}
