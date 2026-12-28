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

package discpack

import (
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten/audio/pcm"
	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/internal/bake"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
	"github.com/danicat/chibiten/tilemap"
)

func writeSynthPNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func writeSynthWAV(t *testing.T, path string, sampleRate uint32, channels, bitsPerSample uint16, samples []int16) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	bytesPerSample := int(bitsPerSample) / 8
	dataBytes := len(samples) * bytesPerSample
	buf := make([]byte, 44+dataBytes)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataBytes))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(buf[22:24], channels)
	binary.LittleEndian.PutUint32(buf[24:28], sampleRate)
	blockAlign := channels * (bitsPerSample / 8)
	binary.LittleEndian.PutUint32(buf[28:32], sampleRate*uint32(blockAlign))
	binary.LittleEndian.PutUint16(buf[32:34], blockAlign)
	binary.LittleEndian.PutUint16(buf[34:36], bitsPerSample)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataBytes))
	off := 44
	for _, s := range samples {
		if bitsPerSample == 8 {
			buf[off] = byte((int(s) >> 8) + 128)
			off++
		} else {
			binary.LittleEndian.PutUint16(buf[off:off+2], uint16(s))
			off += 2
		}
	}
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeJSONFixture(t *testing.T, path string, v any) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

// buildSyntheticAuthoringDir creates a strictly generic Mega CD authoring project
// with a Stage, 3-character bundled Sprite pack, 2-part Cutscene, CPCM SFX bank,
// and validated Red Book WAV audio tracks.
func buildSyntheticAuthoringDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	// Shared Red Book 44.1 kHz 16-bit stereo WAVs (64 stereo frames each).
	redBookSamples := make([]int16, 64*2)
	for i := range redBookSamples {
		redBookSamples[i] = int16((i % 16) * 500)
	}
	writeSynthWAV(t, filepath.Join(root, "audio", "stage01.wav"), 44100, 2, 16, redBookSamples)
	writeSynthWAV(t, filepath.Join(root, "audio", "boss01.wav"), 44100, 2, 16, redBookSamples)
	writeSynthWAV(t, filepath.Join(root, "audio", "cut01_p1.wav"), 44100, 2, 16, redBookSamples)
	writeSynthWAV(t, filepath.Join(root, "audio", "cut01_p2.wav"), 44100, 2, 16, redBookSamples)

	// 1. Stage 01 (STG01.CPK)
	stgDir := filepath.Join(root, "stages", "stage01")
	writeJSONFixture(t, filepath.Join(stgDir, "palettes.json"), map[string]any{
		"backdrop": "#000000",
		"palettes": []map[string]any{
			{"slot": 0, "name": "bg", "colors": []string{"#000000", "#24496D", "#496D92", "#92B6DB"}},
			{"slot": 1, "name": "fg", "colors": []string{"#000000", "#6D4924", "#B69249", "#DBDBDB"}},
		},
	})

	// 32x16 tileset PNG = 2 metatiles (16x16 each):
	// Metatile 0 (left 16x16): symmetric H-flipped 8x8 tile pair so dedup merges left & right halves.
	// Metatile 1 (right 16x16): diagonal hazard stripe.
	tsImg := image.NewNRGBA(image.Rect(0, 0, 32, 16))
	c1 := color.NRGBA{R: 0x6D, G: 0x49, B: 0x24, A: 255}
	c2 := color.NRGBA{R: 0xB6, G: 0x92, B: 0x49, A: 255}
	c3 := color.NRGBA{R: 0xDB, G: 0xDB, B: 0xDB, A: 255}
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			col := c1
			if x < 2 || y < 2 {
				col = c2
			}
			// TL tile of metatile 0
			tsImg.SetNRGBA(x, y, col)
			// TR tile = exact H-flip of TL (should deduplicate!)
			tsImg.SetNRGBA(8+(7-x), y, col)
			// BL tile = exact V-flip of TL (should deduplicate!)
			tsImg.SetNRGBA(x, 8+(7-y), col)
			// BR tile = exact HV-flip of TL (should deduplicate!)
			tsImg.SetNRGBA(8+(7-x), 8+(7-y), col)
		}
	}
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			if (x+y)%4 == 0 {
				tsImg.SetNRGBA(16+x, y, c3)
			} else {
				tsImg.SetNRGBA(16+x, y, c1)
			}
		}
	}
	writeSynthPNG(t, filepath.Join(stgDir, "tileset.png"), tsImg)

	// 16x16 parallax backdrop PNG
	bdImg := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	bg1 := color.NRGBA{R: 0x24, G: 0x49, B: 0x6D, A: 255}
	bg2 := color.NRGBA{R: 0x92, G: 0xB6, B: 0xDB, A: 255}
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			if y < 8 {
				bdImg.SetNRGBA(x, y, bg1)
			} else {
				bdImg.SetNRGBA(x, y, bg2)
			}
		}
	}
	writeSynthPNG(t, filepath.Join(stgDir, "backdrop.png"), bdImg)

	// Tiled 1.10 map.tmj with 4x2 metatiles, per-tile collision properties, and spawns objectgroup.
	writeJSONFixture(t, filepath.Join(stgDir, "map.tmj"), map[string]any{
		"width":       4,
		"height":      2,
		"tilewidth":   16,
		"tileheight":  16,
		"orientation": "orthogonal",
		"infinite":    false,
		"tilesets": []map[string]any{
			{
				"firstgid":   1,
				"name":       "stage01_meta",
				"image":      "tileset.png",
				"tilewidth":  16,
				"tileheight": 16,
				"columns":    2,
				"tilecount":  2,
				"tiles": []map[string]any{
					{
						"id": 0,
						"properties": []map[string]any{
							{"name": "collision", "type": "string", "value": "solid"},
						},
					},
					{
						"id": 1,
						"properties": []map[string]any{
							{"name": "collision", "type": "string", "value": "hazard"},
						},
					},
				},
			},
		},
		"layers": []map[string]any{
			{
				"name":   "metatiles",
				"type":   "tilelayer",
				"width":  4,
				"height": 2,
				"data": []uint32{
					0, 1, 1 | bake.TiledFlipH, 2,
					1, 1, 2, 1,
				},
			},
			{
				"name": "spawns",
				"type": "objectgroup",
				"objects": []map[string]any{
					{"id": 1, "name": "start", "type": "player", "x": 32, "y": 16, "width": 16, "height": 32},
					{
						"id": 2, "name": "foe_a", "type": "enemy", "x": 96, "y": 16, "width": 16, "height": 24,
						"properties": []map[string]any{
							{"name": "param", "type": "int", "value": 4},
							{"name": "patrol_min_x", "type": "int", "value": 64},
							{"name": "patrol_max_x", "type": "int", "value": 160},
						},
					},
					{"id": 3, "name": "guardian", "type": "boss", "x": 240, "y": 16, "width": 48, "height": 48},
				},
			},
		},
	})

	writeJSONFixture(t, filepath.Join(stgDir, "stage.json"), map[string]any{
		"schema":          SchemaStageV1,
		"id":              "stage01",
		"pack_name":       "STG01.CPK",
		"map":             "map.tmj",
		"palettes":        "palettes.json",
		"fg_palette_slot": 1,
		"bg_palette_slot": 0,
		"backdrop": map[string]any{
			"image":        "backdrop.png",
			"palette_slot": 0,
			"bands": []map[string]any{
				{"row_start": 0, "row_end": 7, "ratio_num": 1, "ratio_den": 4, "auto_speed": 1},
				{"row_start": 8, "row_end": 27, "ratio_num": 1, "ratio_den": 2, "auto_speed": 0},
			},
		},
		"audio": map[string]any{
			"stage_track": 2,
			"boss_track":  3,
			"stage_wav":   "../../audio/stage01.wav",
			"boss_wav":    "../../audio/boss01.wav",
		},
	})

	// 2. Multi-character Sprite Pack (HERO.CPK with 3 distinct characters)
	sprDir := filepath.Join(root, "sprites")
	heroes := []struct {
		name  string
		color color.NRGBA
		hex   string
	}{
		{"CHAR_A", color.NRGBA{R: 0xDB, G: 0x24, B: 0x49, A: 255}, "#DB2449"},
		{"CHAR_B", color.NRGBA{R: 0x24, G: 0x92, B: 0xDB, A: 255}, "#2492DB"},
		{"CHAR_C", color.NRGBA{R: 0x49, G: 0xDB, B: 0x49, A: 255}, "#49DB49"},
	}
	for _, h := range heroes {
		// 64x48 sheet = 2 frames of 32x48. Frame 1 is H-mirrored copy of Frame 0 to test part dedup!
		img := image.NewNRGBA(image.Rect(0, 0, 64, 48))
		white := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 255}
		for y := 8; y < 44; y++ {
			for x := 4; x < 24; x++ {
				col := h.color
				if x < 10 && y < 20 {
					col = white
				}
				img.SetNRGBA(x, y, col)
				// Mirrored second frame across 32px frame width
				img.SetNRGBA(32+(31-x), y, col)
			}
		}
		pngName := strings.ToLower(h.name) + ".png"
		writeSynthPNG(t, filepath.Join(sprDir, pngName), img)
		writeJSONFixture(t, filepath.Join(sprDir, strings.ToLower(h.name)+".sprite.json"), map[string]any{
			"schema":       SchemaSpriteV1,
			"name":         h.name,
			"pack_name":    "HERO.CPK",
			"image":        pngName,
			"palette_slot": 2,
			"colors":       []string{"#000000", h.hex, "#FFFFFF"},
			"frame_w":      32,
			"frame_h":      48,
			"anchor":       map[string]int{"x": 16, "y": 48},
			"frames": []map[string]any{
				{
					"index":   0,
					"hurtbox": map[string]int{"x": -8, "y": -40, "w": 16, "h": 40},
				},
				{
					"index":   1,
					"smear":   true,
					"hurtbox": map[string]int{"x": -8, "y": -40, "w": 16, "h": 40},
					"hitbox":  map[string]int{"x": 8, "y": -32, "w": 24, "h": 16},
				},
			},
			"clips": []map[string]any{
				{
					"name": "IDLE",
					"loop": true,
					"steps": []map[string]any{
						{"frame": 0, "ticks": 12},
						{"frame": 1, "ticks": 12, "smear": true},
					},
				},
			},
		})
	}

	// 3. Cutscene Pack (CUT01.CPK)
	cutDir := filepath.Join(root, "cutscenes", "cut01")
	writeJSONFixture(t, filepath.Join(cutDir, "palettes.json"), map[string]any{
		"palettes": []map[string]any{
			{"slot": 0, "colors": []string{"#000000", "#24246D", "#9292DB", "#FFFFFF"}},
			{"slot": 2, "colors": []string{"#000000", "#DB6D49", "#FFFFFF"}},
		},
	})
	panelImg := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	p1 := color.NRGBA{R: 0x24, G: 0x24, B: 0x6D, A: 255}
	p2 := color.NRGBA{R: 0x92, G: 0x92, B: 0xDB, A: 255}
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			if y < 16 {
				panelImg.SetNRGBA(x, y, p1)
			} else {
				panelImg.SetNRGBA(x, y, p2)
			}
		}
	}
	writeSynthPNG(t, filepath.Join(cutDir, "panel01.png"), panelImg)

	ovlImg := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	oc1 := color.NRGBA{R: 0xDB, G: 0x6D, B: 0x49, A: 255}
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			if x%2 == 0 {
				ovlImg.SetNRGBA(x, y, oc1)
			}
		}
	}
	writeSynthPNG(t, filepath.Join(cutDir, "overlays.png"), ovlImg)

	writeJSONFixture(t, filepath.Join(cutDir, "cutscene.json"), map[string]any{
		"schema":    SchemaCutsceneV1,
		"id":        "cut01",
		"pack_name": "CUT01.CPK",
		"palettes":  "palettes.json",
		"parts": []map[string]any{
			{
				"id":            "part1",
				"audio_wav":     "../../audio/cut01_p1.wav",
				"track":         4,
				"overlay_sheet": "overlays.png",
				"shots": []map[string]any{
					{
						"panel":  "panel01.png",
						"x":      0,
						"y":      0,
						"pan_x":  16,
						"frames": 120,
						"fx":     "fade_in",
						"overlays": []map[string]any{
							{"start_frame": 10, "frames": 30, "cel": 0, "x": 120, "y": 48, "w": 16, "h": 16},
						},
						"subtitles": []map[string]any{
							{"start_frame": 15, "frames": 90, "text": "The storm gathers over the northern ridge."},
						},
						"hblank_splits": []map[string]any{
							{"line": 80, "palette_slot": 0, "color_start": 1, "colors": []string{"#49246D", "#B692DB"}},
						},
					},
					{
						"panel":  "panel01.png",
						"x":      16,
						"y":      0,
						"frames": 60,
						"fx":     "flash",
					},
				},
			},
			{
				"id":        "part2",
				"audio_wav": "../../audio/cut01_p2.wav",
				"track":     5,
				"shots": []map[string]any{
					{
						"panel":  "panel01.png",
						"x":      0,
						"y":      0,
						"frames": 90,
						"fx":     "fade_out",
					},
				},
			},
		},
	})

	// 4. RF5C164 CPCM Sound Bank (SFX01.PCM) including +32767 peak samples to verify 0xFF clamping!
	pcmDir := filepath.Join(root, "pcm")
	sfxPeak := make([]int16, 400)
	for i := range sfxPeak {
		if i%2 == 0 {
			sfxPeak[i] = 32767 // encodes to 0xFF before clamping -> must clamp to 0xFE!
		} else {
			sfxPeak[i] = -32768
		}
	}
	sfxTone := make([]int16, 300)
	for i := range sfxTone {
		sfxTone[i] = int16(((i % 8) - 4) * 3000)
	}
	writeSynthWAV(t, filepath.Join(pcmDir, "slash.wav"), 16000, 1, 16, sfxPeak)
	writeSynthWAV(t, filepath.Join(pcmDir, "impact.wav"), 16000, 1, 16, sfxTone)
	writeJSONFixture(t, filepath.Join(pcmDir, "sfx01.pcm.json"), map[string]any{
		"schema":      SchemaPCMV1,
		"bank_name":   "SFX01.PCM",
		"sample_rate": 16000,
		"slots": []map[string]string{
			{"name": "slash", "wav": "slash.wav"},
			{"name": "impact", "wav": "impact.wav"},
		},
	})

	return root
}

func TestBakeDiscPackFullProjectAutoDiscoveryAndRoundTrip(t *testing.T) {
	authDir := buildSyntheticAuthoringDir(t)
	outDir := filepath.Join(t.TempDir(), "baked")

	res, err := Bake(authDir, outDir, Options{})
	if err != nil {
		t.Fatalf("BakeDiscPack failed: %v", err)
	}
	if len(res.Stages) != 1 || len(res.SpritePacks) != 1 || len(res.Cutscenes) != 1 || len(res.PCMBanks) != 1 {
		t.Fatalf("unexpected artifact counts: stages=%d sprites=%d cutscenes=%d pcm=%d",
			len(res.Stages), len(res.SpritePacks), len(res.Cutscenes), len(res.PCMBanks))
	}

	// 1. Round-trip verify Stage CPAK via disc.OpenStagePack.
	stgRaw, err := os.ReadFile(filepath.Join(outDir, "STG01.CPK"))
	if err != nil {
		t.Fatalf("read STG01.CPK: %v", err)
	}
	stgView, err := disc.OpenStagePack(string(stgRaw))
	if err != nil {
		t.Fatalf("disc.OpenStagePack failed: %v", err)
	}
	shdr := stgView.Header()
	if shdr.WidthBlocks != 4 || shdr.HeightBlocks != 2 {
		t.Fatalf("stage map dims = %dx%d, want 4x2", shdr.WidthBlocks, shdr.HeightBlocks)
	}
	if shdr.StageTrack != 2 || shdr.BossTrack != 3 {
		t.Fatalf("stage audio tracks = (%d,%d), want (2,3)", shdr.StageTrack, shdr.BossTrack)
	}
	if shdr.SpawnCount != 3 {
		t.Fatalf("spawn count = %d, want 3", shdr.SpawnCount)
	}
	// Verify H/V deduplication collapsed metatile 0's 4 symmetric 8x8 tiles into 1 unique tile.
	if shdr.TileCount >= 8 {
		t.Fatalf("expected H/V tile deduplication to keep TileCount < 8, got %d", shdr.TileCount)
	}
	// Verify 4-bit collision attributes from Tiled 1.10 tileset tile properties.
	if got := stgView.CollisionAt(stgView.BlockAt(0, 0)); got != tilemap.AttrAir {
		t.Fatalf("block(0,0) collision = %d, want AttrAir (0)", got)
	}
	if got := stgView.CollisionAt(stgView.BlockAt(1, 0)); got != tilemap.AttrSolid {
		t.Fatalf("block(1,0) collision = %d, want AttrSolid (1)", got)
	}
	if got := stgView.CollisionAt(stgView.BlockAt(3, 0)); got != tilemap.AttrHazard {
		t.Fatalf("block(3,0) collision = %d, want AttrHazard (4)", got)
	}
	// Verify spawn patrol bounds & boss kind.
	enemySp, ok := stgView.Spawn(1)
	if !ok || enemySp.Kind != bake.SpawnKindEnemy || enemySp.Param != 4 || enemySp.PatrolMinX != 64 || enemySp.PatrolMaxX != 160 {
		t.Fatalf("unexpected enemy spawn: %+v ok=%v", enemySp, ok)
	}
	bossSp, ok := stgView.Spawn(2)
	if !ok || bossSp.Kind != SpawnKindBoss {
		t.Fatalf("unexpected boss spawn: %+v ok=%v", bossSp, ok)
	}
	// Verify parallax backdrop and bands.
	if shdr.BackdropW != 2 || shdr.BackdropH != 2 || shdr.ParallaxBandCount != 2 {
		t.Fatalf("unexpected backdrop/parallax header: %+v", shdr)
	}
	b0, ok := stgView.ParallaxBand(0)
	if !ok || b0.RowStart != 0 || b0.RowEnd != 7 || b0.RatioNum != 1 || b0.RatioDen != 4 || b0.AutoSpeed != 1 {
		t.Fatalf("unexpected parallax band 0: %+v ok=%v", b0, ok)
	}

	// 2. Round-trip verify Multi-Heroine Sprite CPAK via disc.OpenSpritePack.
	sprRaw, err := os.ReadFile(filepath.Join(outDir, "HERO.CPK"))
	if err != nil {
		t.Fatalf("read HERO.CPK: %v", err)
	}
	sprView, err := disc.OpenSpritePack(string(sprRaw))
	if err != nil {
		t.Fatalf("disc.OpenSpritePack failed: %v", err)
	}
	if sprView.Header().SheetCount != 3 {
		t.Fatalf("HERO.CPK sheet count = %d, want 3", sprView.Header().SheetCount)
	}
	for _, name := range []string{"CHAR_A", "CHAR_B", "CHAR_C"} {
		sm, ok := sprView.LookupSheet(name)
		if !ok {
			t.Fatalf("HERO.CPK missing bundled sheet %q", name)
		}
		if sm.FrameW != 32 || sm.FrameH != 48 || sm.AnchorX != 16 || sm.AnchorY != 48 || sm.FrameCount != 2 || sm.ClipCount != 1 {
			t.Fatalf("unexpected sheet %q metadata: %+v", name, sm)
		}
		fr1, ok := sprView.Frame(int(sm.FrameOff) + 1)
		if !ok || (fr1.Flags&disc.SpriteFrameFlagSmear) == 0 || fr1.Hitbox.W != 24 || fr1.Hurtbox.H != 40 {
			t.Fatalf("unexpected sheet %q frame 1: %+v", name, fr1)
		}
		clip0, ok := sprView.Clip(int(sm.ClipOff))
		if !ok || clip0.Name != "IDLE" || (clip0.Flags&disc.SpriteClipFlagLoop) == 0 || clip0.StepCnt != 2 {
			t.Fatalf("unexpected sheet %q clip 0: %+v", name, clip0)
		}
		step1, ok := sprView.Step(int(clip0.StepOff) + 1)
		if !ok || step1.FrameID != 1 || step1.Ticks != 12 || (step1.Flags&disc.SpriteStepFlagSmear) == 0 {
			t.Fatalf("unexpected sheet %q step 1: %+v", name, step1)
		}
	}

	// 3. Round-trip verify Cutscene CPAK via disc.OpenCutscenePack.
	cutRaw, err := os.ReadFile(filepath.Join(outDir, "CUT01.CPK"))
	if err != nil {
		t.Fatalf("read CUT01.CPK: %v", err)
	}
	cutView, err := disc.OpenCutscenePack(string(cutRaw))
	if err != nil {
		t.Fatalf("disc.OpenCutscenePack failed: %v", err)
	}
	chdr := cutView.Header()
	if chdr.PartCount != 2 || chdr.PanelCount != 1 || chdr.ShotCount != 3 || chdr.OverlayCueCount != 1 || chdr.SubtitleCount != 1 || chdr.HBlankSplitCount != 1 {
		t.Fatalf("unexpected cutscene header: %+v", chdr)
	}
	pt0, _ := cutView.Part(0)
	pt1, _ := cutView.Part(1)
	if pt0.AudioTrack != 4 || pt1.AudioTrack != 5 || pt0.TotalFrames != 180 || pt1.TotalFrames != 90 {
		t.Fatalf("unexpected cutscene parts: pt0=%+v pt1=%+v", pt0, pt1)
	}
	sub0, _ := cutView.Subtitle(0)
	subTxt, ok := cutView.SubtitleText(sub0)
	if !ok || subTxt != "The storm gathers over the northern ridge." {
		t.Fatalf("unexpected subtitle text: %q ok=%v", subTxt, ok)
	}
	sp0, _ := cutView.HBlankSplit(0)
	if sp0.Scanline != 80 || sp0.PaletteSlot != 0 || sp0.ColorStart != 1 || sp0.ColorCount != 2 {
		t.Fatalf("unexpected HBlank split: %+v", sp0)
	}

	// 4. Verify RF5C164 CPCM bank alignment, 0xFF clamping, and <= 64 KB limit.
	pcmRaw, err := os.ReadFile(filepath.Join(outDir, "SFX01.PCM"))
	if err != nil {
		t.Fatalf("read SFX01.PCM: %v", err)
	}
	if len(pcmRaw) > pcm.MaxBankBytes || (len(pcmRaw)&0xFF) != 0 {
		t.Fatalf("SFX01.PCM len=%d invalid (must be 256-byte aligned and <= %d)", len(pcmRaw), pcm.MaxBankBytes)
	}
	if string(pcmRaw[0:4]) != "CPCM" || pcmRaw[4] != pcm.FormatVersion || pcmRaw[5] != 2 {
		t.Fatalf("invalid CPCM header: magic=%q ver=%d slots=%d", string(pcmRaw[0:4]), pcmRaw[4], pcmRaw[5])
	}
	// Verify slot 0 payload (page 1 = offset 256, 400 samples) contains ZERO 0xFF bytes (clamped to 0xFE!)
	// and ends with a 32-byte 0xFF stop pad at loopAddr.
	slot0Start := int(pcmRaw[8]) << 8
	slot0Loop := int(binary.BigEndian.Uint16(pcmRaw[10:12]))
	if slot0Start != 256 || slot0Loop != 256+400 {
		t.Fatalf("slot 0 offsets = (start=%d, loop=%d), want (256, 656)", slot0Start, slot0Loop)
	}
	sawFE := false
	for i := slot0Start; i < slot0Loop; i++ {
		if pcmRaw[i] == 0xFF {
			t.Fatalf("slot 0 sample byte at offset %d was unclamped 0xFF", i)
		}
		if pcmRaw[i] == 0xFE {
			sawFE = true
		}
	}
	if !sawFE {
		t.Fatalf("expected +32767 peak samples in slot 0 to clamp to 0xFE")
	}
	for i := slot0Loop; i < slot0Loop+32; i++ {
		if pcmRaw[i] != 0xFF {
			t.Fatalf("slot 0 stop pad byte at %d = 0x%02X, want 0xFF", i, pcmRaw[i])
		}
	}
	psg := ebitenhost.NewPSGSynth(44100)
	ym := ebitenhost.NewYM2612Synth(44100)
	mixer := ebitenhost.NewAudioMixer(psg, ym)
	ebitenhost.SetActiveAudioMixer(mixer)
	t.Cleanup(func() { ebitenhost.SetActiveAudioMixer(nil) })

	var bank pcm.Bank
	if err := bank.LoadFromBytes(string(pcmRaw)); err != nil {
		t.Fatalf("pcm.Bank.LoadFromBytes failed: %v", err)
	}
	if bank.SlotCount() != 2 {
		t.Fatalf("loaded PCM bank SlotCount = %d, want 2", bank.SlotCount())
	}

	// 5. Verify Red Book CD-DA manifest (tracks 2, 3, 4, 5 sorted).
	if res.CDDAManifest == nil || len(res.CDDAManifest.Tracks) != 4 {
		t.Fatalf("expected 4 validated Red Book CD-DA tracks, got %+v", res.CDDAManifest)
	}
	for i, wantTrack := range []int{2, 3, 4, 5} {
		if res.CDDAManifest.Tracks[i].Track != wantTrack {
			t.Fatalf("cdda track[%d] = %d, want %d", i, res.CDDAManifest.Tracks[i].Track, wantTrack)
		}
	}
}

func TestBakeDiscPackExplicitManifest(t *testing.T) {
	authDir := buildSyntheticAuthoringDir(t)
	writeJSONFixture(t, filepath.Join(authDir, "discpack.json"), map[string]any{
		"schema": SchemaDiscPackV1,
		"stages": []string{"stages/stage01/stage.json"},
		"sprite_packs": []map[string]any{
			{
				"pack_name": "HERO.CPK",
				"sprites": []string{
					"sprites/char_a.sprite.json",
					"sprites/char_b.sprite.json",
				},
			},
		},
		"cutscenes": []string{"cutscenes/cut01/cutscene.json"},
		"pcm_banks": []string{"pcm/sfx01.pcm.json"},
	})

	outDir := filepath.Join(t.TempDir(), "baked_manifest")
	res, err := Bake(filepath.Join(authDir, "discpack.json"), outDir, Options{})
	if err != nil {
		t.Fatalf("BakeDiscPack explicit manifest failed: %v", err)
	}
	if len(res.SpritePacks) != 1 || res.SpritePacks[0].SheetCount != 2 {
		t.Fatalf("expected 2 bundled sheets in HERO.CPK, got %+v", res.SpritePacks)
	}
}

func TestBakeDiscPackRejectsPaletteOverflow(t *testing.T) {
	t.Run("more than 4 palettes", func(t *testing.T) {
		dir := t.TempDir()
		writeJSONFixture(t, filepath.Join(dir, "palettes.json"), map[string]any{
			"palettes": []map[string]any{
				{"slot": 0, "colors": []string{"#000000", "#FFFFFF"}},
				{"slot": 1, "colors": []string{"#000000", "#FFFFFF"}},
				{"slot": 2, "colors": []string{"#000000", "#FFFFFF"}},
				{"slot": 3, "colors": []string{"#000000", "#FFFFFF"}},
				{"slot": 4, "colors": []string{"#000000", "#FFFFFF"}},
			},
		})
		if _, err := loadDiscPaletteSet(filepath.Join(dir, "palettes.json")); err == nil || !strings.Contains(err.Error(), "4-palette CRAM limit") {
			t.Fatalf("expected 4-palette overflow error, got: %v", err)
		}
	})

	t.Run("16 colors without includes_transparent fails fast", func(t *testing.T) {
		dir := t.TempDir()
		colors16 := make([]string, 16)
		for i := range colors16 {
			colors16[i] = "#000000"
		}
		writeJSONFixture(t, filepath.Join(dir, "palettes.json"), map[string]any{
			"palettes": []map[string]any{
				{"slot": 0, "colors": colors16},
			},
		})
		if _, err := loadDiscPaletteSet(filepath.Join(dir, "palettes.json")); err == nil || !strings.Contains(err.Error(), "includes_transparent") {
			t.Fatalf("expected strict 15-opaque-color error, got: %v", err)
		}
	})

	t.Run("includes_transparent with 16 colors succeeds and rejects conflicting backdrop", func(t *testing.T) {
		dir := t.TempDir()
		colors16 := make([]string, 16)
		colors16[0] = "#24496D"
		for i := 1; i < 16; i++ {
			colors16[i] = "#FFFFFF"
		}
		writeJSONFixture(t, filepath.Join(dir, "ok16.json"), map[string]any{
			"palettes": []map[string]any{
				{"slot": 0, "includes_transparent": true, "colors": colors16},
			},
		})
		slots, err := loadDiscPaletteSet(filepath.Join(dir, "ok16.json"))
		if err != nil {
			t.Fatalf("expected 16 colors with includes_transparent to succeed, got: %v", err)
		}
		if slots[0].Colors[0] == 0 {
			t.Fatalf("expected index 0 to preserve #24496D, got 0x%04X", slots[0].Colors[0])
		}

		writeJSONFixture(t, filepath.Join(dir, "conflict.json"), map[string]any{
			"palettes": []map[string]any{
				{"slot": 0, "backdrop": "#000000", "includes_transparent": true, "colors": colors16},
			},
		})
		if _, err := loadDiscPaletteSet(filepath.Join(dir, "conflict.json")); err == nil || !strings.Contains(err.Error(), "cannot set both backdrop and includes_transparent") {
			t.Fatalf("expected conflicting backdrop error, got: %v", err)
		}
	})

	t.Run("more than 16 colors with includes_transparent fails fast", func(t *testing.T) {
		dir := t.TempDir()
		colors17 := make([]string, 17)
		for i := range colors17 {
			colors17[i] = "#000000"
		}
		writeJSONFixture(t, filepath.Join(dir, "palettes.json"), map[string]any{
			"palettes": []map[string]any{
				{"slot": 0, "includes_transparent": true, "colors": colors17},
			},
		})
		if _, err := loadDiscPaletteSet(filepath.Join(dir, "palettes.json")); err == nil || !strings.Contains(err.Error(), "16-color RGB333") {
			t.Fatalf("expected 16-color overflow error, got: %v", err)
		}
	})

	t.Run("PNG exceeds 15 opaque RGB333 colors", func(t *testing.T) {
		dir := t.TempDir()
		// 16x8 PNG with 16 distinct opaque RGB333 colors in an auto-palette sprite.
		img := image.NewNRGBA(image.Rect(0, 0, 16, 8))
		for i := 0; i < 16; i++ {
			r := uint8(((i >> 0) & 3) * 0x49)
			g := uint8(((i >> 2) & 3) * 0x49)
			b := uint8(((i >> 1) & 1) * 0x92)
			img.SetNRGBA(i, 0, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
		writeSynthPNG(t, filepath.Join(dir, "too_many.png"), img)
		spPath := filepath.Join(dir, "bad.sprite.json")
		writeJSONFixture(t, spPath, map[string]any{
			"schema":    SchemaSpriteV1,
			"name":      "BADPAL",
			"pack_name": "BADPAL.CPK",
			"image":     "too_many.png",
			"frame_w":   16,
			"frame_h":   8,
		})
		if _, err := Bake(spPath, filepath.Join(dir, "out"), Options{}); err == nil || !strings.Contains(err.Error(), "exceeds 15 opaque colors") {
			t.Fatalf("expected 15 opaque color overflow error, got: %v", err)
		}
	})
}

func TestBakeDiscPackRejectsInvalidISO83Names(t *testing.T) {
	badNames := []string{
		"stg01.cpk",     // lowercase
		"STAGE0001.CPK", // base > 8
		"STG01.CPAK",    // ext > 3
		"STG-01.CPK",    // hyphen disallowed in ISO-9660 Level 1
		"SUB/STG01.CPK", // subdirectory
		"STG01.CPK;1",   // version suffix
		"",              // empty
	}
	for _, name := range badNames {
		if err := ValidateISO83OutputName(name); err == nil {
			t.Errorf("expected ValidateISO83OutputName(%q) to fail", name)
		}
	}
	for _, okName := range []string{"STG01.CPK", "HERO.CPK", "CUT_01.CPK", "SFX01.PCM", "A.B"} {
		if err := ValidateISO83OutputName(okName); err != nil {
			t.Errorf("expected ValidateISO83OutputName(%q) to succeed, got %v", okName, err)
		}
	}
}

func TestBakeDiscPackRejectsVBlankDMAOverflow(t *testing.T) {
	t.Run("sprite frame exceeds 7.2 KB minus SAT and cell HScroll overhead", func(t *testing.T) {
		dir := t.TempDir()
		// 128x104 px = 16x13 = 208 unique non-blank tiles -> 208 * 32 = 6,656 B
		// + 752 B overhead (640 B SAT + 112 B cell HScroll) = 7,408 B > 7,200 B!
		img := image.NewNRGBA(image.Rect(0, 0, 128, 104))
		c := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 255}
		for y := 0; y < 104; y++ {
			for x := 0; x < 128; x++ {
				img.SetNRGBA(x, y, c)
			}
		}
		writeSynthPNG(t, filepath.Join(dir, "huge.png"), img)
		spPath := filepath.Join(dir, "huge.sprite.json")
		writeJSONFixture(t, spPath, map[string]any{
			"schema":    SchemaSpriteV1,
			"name":      "HUGE",
			"pack_name": "HUGE.CPK",
			"image":     "huge.png",
			"frame_w":   128,
			"frame_h":   104,
		})
		_, err := Bake(spPath, filepath.Join(dir, "out"), Options{})
		if err == nil || !strings.Contains(err.Error(), "NTSC VBlank DMA budget") || !strings.Contains(err.Error(), "80-sprite SAT") {
			t.Fatalf("expected NTSC VBlank DMA overflow error mentioning SAT overhead, got: %v", err)
		}
	})

	t.Run("cutscene active_dma shot exceeds VBlank DMA budget", func(t *testing.T) {
		dir := t.TempDir()
		// 160x88 px with 220 unique non-blank tiles (7,040 B + 752 B = 7,792 B > 7,200 B).
		img := image.NewNRGBA(image.Rect(0, 0, 160, 88))
		c := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 255}
		tileID := 1
		for ty := 0; ty < 11; ty++ {
			for tx := 0; tx < 20; tx++ {
				// Stamp unique binary pattern inside each 8x8 tile.
				for bit := 0; bit < 12; bit++ {
					if (tileID & (1 << bit)) != 0 {
						img.SetNRGBA(tx*8+(bit%8), ty*8+(bit/8), c)
					}
				}
				// Ensure non-symmetric so H/V dedup never merges tiles.
				img.SetNRGBA(tx*8, ty*8+7, c)
				tileID++
			}
		}
		writeSynthPNG(t, filepath.Join(dir, "panel.png"), img)
		cutPath := filepath.Join(dir, "cut.cutscene.json")
		writeJSONFixture(t, cutPath, map[string]any{
			"schema":    SchemaCutsceneV1,
			"pack_name": "CUTDMA.CPK",
			"parts": []map[string]any{
				{
					"shots": []map[string]any{
						{"panel": "panel.png", "frames": 60, "active_dma": true},
					},
				},
			},
		})
		_, err := Bake(cutPath, filepath.Join(dir, "out"), Options{})
		if err == nil || !strings.Contains(err.Error(), "NTSC VBlank DMA budget") {
			t.Fatalf("expected active_dma VBlank overflow error, got: %v", err)
		}
	})

	t.Run("cutscene overlay cue exceeds VBlank DMA budget", func(t *testing.T) {
		dir := t.TempDir()
		img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		img.SetNRGBA(0, 0, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 255})
		writeSynthPNG(t, filepath.Join(dir, "panel.png"), img)
		ovlImg := image.NewNRGBA(image.Rect(0, 0, 128, 104))
		ovlImg.SetNRGBA(0, 0, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 255})
		writeSynthPNG(t, filepath.Join(dir, "ovl.png"), ovlImg)
		cutPath := filepath.Join(dir, "cut_ovl.cutscene.json")
		writeJSONFixture(t, cutPath, map[string]any{
			"schema":    SchemaCutsceneV1,
			"pack_name": "CUTOVL.CPK",
			"parts": []map[string]any{
				{
					"overlay_sheet": "ovl.png",
					"shots": []map[string]any{
						{
							"panel":  "panel.png",
							"frames": 60,
							"overlays": []map[string]any{
								// 128x104 px = 208 tiles = 6,656 B + 752 B overhead = 7,408 B > 7,200 B!
								{"start_frame": 0, "frames": 30, "cel": 0, "x": 0, "y": 0, "w": 128, "h": 104},
							},
						},
					},
				},
			},
		})
		_, err := Bake(cutPath, filepath.Join(dir, "out"), Options{})
		if err == nil || !strings.Contains(err.Error(), "NTSC VBlank DMA budget") {
			t.Fatalf("expected overlay VBlank overflow error, got: %v", err)
		}
	})

	t.Run("cutscene frame-0 active_dma panel plus overlay collides over VBlank DMA budget", func(t *testing.T) {
		dir := t.TempDir()
		// Panel: 120 tiles = 3,840 B (alone: 3,840 + 752 = 4,592 <= 7,200 OK).
		// Frame-0 overlay: 96x80 = 120 tiles = 3,840 B (alone: OK).
		// Combined frame 0: 7,680 + 752 = 8,432 > 7,200 -> MUST FAIL!
		img := image.NewNRGBA(image.Rect(0, 0, 120, 64)) // 15x8 = 120 unique tiles
		c1 := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 255}
		c2 := color.NRGBA{R: 0xDB, G: 0x24, B: 0x24, A: 255}
		tid := 1
		for ty := 0; ty < 8; ty++ {
			for tx := 0; tx < 15; tx++ {
				img.SetNRGBA(tx*8, ty*8, c2)
				img.SetNRGBA(tx*8+1, ty*8, c2)
				img.SetNRGBA(tx*8, ty*8+1, c1)
				for bit := 0; bit < 10; bit++ {
					if (tid & (1 << bit)) != 0 {
						img.SetNRGBA(tx*8+2+(bit%6), ty*8+2+(bit/6), c1)
					}
				}
				tid++
			}
		}
		writeSynthPNG(t, filepath.Join(dir, "panel.png"), img)
		ovlImg := image.NewNRGBA(image.Rect(0, 0, 96, 80))
		ovlImg.SetNRGBA(0, 0, c1)
		writeSynthPNG(t, filepath.Join(dir, "ovl.png"), ovlImg)

		cutPath := filepath.Join(dir, "cut_f0.cutscene.json")
		writeJSONFixture(t, cutPath, map[string]any{
			"schema":    SchemaCutsceneV1,
			"pack_name": "CUTF0.CPK",
			"parts": []map[string]any{
				{
					"overlay_sheet": "ovl.png",
					"shots": []map[string]any{
						{
							"panel":      "panel.png",
							"frames":     60,
							"active_dma": true,
							"overlays": []map[string]any{
								{"start_frame": 0, "frames": 10, "cel": 0, "x": 0, "y": 0, "w": 96, "h": 80},
							},
						},
					},
				},
			},
		})
		_, err := Bake(cutPath, filepath.Join(dir, "out"), Options{})
		if err == nil || !strings.Contains(err.Error(), "combined active DMA") || !strings.Contains(err.Error(), "NTSC VBlank DMA budget") {
			t.Fatalf("expected frame-0 active_dma + overlay collision error, got: %v", err)
		}
	})

	t.Run("sprite frame within 7.2 KB minus overhead succeeds", func(t *testing.T) {
		dir := t.TempDir()
		// 160x80 px = 20x10 = 200 tiles -> 6,400 B + 752 B overhead = 7,152 B <= 7,200 B!
		img := image.NewNRGBA(image.Rect(0, 0, 160, 80))
		c := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 255}
		for y := 0; y < 80; y++ {
			for x := 0; x < 160; x++ {
				img.SetNRGBA(x, y, c)
			}
		}
		writeSynthPNG(t, filepath.Join(dir, "ok.png"), img)
		spPath := filepath.Join(dir, "ok.sprite.json")
		writeJSONFixture(t, spPath, map[string]any{
			"schema":    SchemaSpriteV1,
			"name":      "OKSPR",
			"pack_name": "OKSPR.CPK",
			"image":     "ok.png",
			"frame_w":   160,
			"frame_h":   80,
		})
		if _, err := Bake(spPath, filepath.Join(dir, "out"), Options{}); err != nil {
			t.Fatalf("expected 200-tile frame (7152 B total <= 7200 B) to pass, got: %v", err)
		}
	})
}

func TestBakeDiscPackCutscenePanelPoolLimit1088(t *testing.T) {
	makeUniqueTilePanel := func(wTiles, hTiles int) *image.NRGBA {
		img := image.NewNRGBA(image.Rect(0, 0, wTiles*8, hTiles*8))
		c1 := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 255}
		c2 := color.NRGBA{R: 0xDB, G: 0x24, B: 0x24, A: 255}
		tileID := 1
		for ty := 0; ty < hTiles; ty++ {
			for tx := 0; tx < wTiles; tx++ {
				img.SetNRGBA(tx*8+0, ty*8+0, c2)
				img.SetNRGBA(tx*8+1, ty*8+0, c2)
				img.SetNRGBA(tx*8+0, ty*8+1, c1)
				for bit := 0; bit < 12; bit++ {
					if (tileID & (1 << bit)) != 0 {
						img.SetNRGBA(tx*8+2+(bit%6), ty*8+2+(bit/6), c1)
					}
				}
				tileID++
			}
		}
		return img
	}

	t.Run("32x32 1024-tile scrolling panel fits within 1088-tile budget", func(t *testing.T) {
		dir := t.TempDir()
		writeSynthPNG(t, filepath.Join(dir, "scroll32.png"), makeUniqueTilePanel(32, 32))
		cutPath := filepath.Join(dir, "cut_ok.cutscene.json")
		writeJSONFixture(t, cutPath, map[string]any{
			"schema":    SchemaCutsceneV1,
			"pack_name": "CUT1024.CPK",
			"parts": []map[string]any{
				{"shots": []map[string]any{{"panel": "scroll32.png", "frames": 60}}},
			},
		})
		res, err := Bake(cutPath, filepath.Join(dir, "out"), Options{})
		if err != nil {
			t.Fatalf("expected 1024-tile scrolling panel to succeed under 1088-tile cap, got: %v", err)
		}
		if res.Cutscenes[0].MaxPanelTiles != 1024 {
			t.Fatalf("MaxPanelTiles = %d, want 1024", res.Cutscenes[0].MaxPanelTiles)
		}
	})

	t.Run("1120 unique tiles exceeds 1088-tile panel pool budget", func(t *testing.T) {
		dir := t.TempDir()
		// 35x32 = 1,120 distinct asymmetric 8x8 tiles (> 1,088-tile panel pool!).
		writeSynthPNG(t, filepath.Join(dir, "bigpanel.png"), makeUniqueTilePanel(35, 32))
		cutPath := filepath.Join(dir, "cut.cutscene.json")
		writeJSONFixture(t, cutPath, map[string]any{
			"schema":    SchemaCutsceneV1,
			"pack_name": "CUTBIG.CPK",
			"parts": []map[string]any{
				{
					"shots": []map[string]any{
						{"panel": "bigpanel.png", "frames": 60},
					},
				},
			},
		})
		_, err := Bake(cutPath, filepath.Join(dir, "out"), Options{})
		if err == nil || !strings.Contains(err.Error(), "1088-tile panel pool budget") {
			t.Fatalf("expected 1088-tile panel pool overflow error, got: %v", err)
		}
	})
}

func TestBakeDiscPackRejectsPCMWaveRAMOverflow(t *testing.T) {
	dir := t.TempDir()
	// 66,000 samples at 16 kHz = 66,000 encoded RF5C164 bytes > 64 KB Wave RAM!
	huge := make([]int16, 66000)
	for i := range huge {
		huge[i] = 1000
	}
	writeSynthWAV(t, filepath.Join(dir, "long.wav"), 16000, 1, 16, huge)
	pcmPath := filepath.Join(dir, "big.pcm.json")
	writeJSONFixture(t, pcmPath, map[string]any{
		"schema":      SchemaPCMV1,
		"bank_name":   "BIG.PCM",
		"sample_rate": 16000,
		"slots":       []map[string]string{{"name": "long", "wav": "long.wav"}},
	})
	_, err := Bake(pcmPath, filepath.Join(dir, "out"), Options{})
	if err == nil || !strings.Contains(err.Error(), "64 KB Wave RAM") {
		t.Fatalf("expected 64 KB Wave RAM overflow error, got: %v", err)
	}
}

func TestBakeDiscPackRejectsInvalidRedBookWAV(t *testing.T) {
	cases := []struct {
		name string
		rate uint32
		ch   uint16
		bits uint16
	}{
		{"wrong_sample_rate", 22050, 2, 16},
		{"mono_channel", 44100, 1, 16},
		{"wrong_bit_depth", 44100, 2, 8},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			samples := make([]int16, 64*int(tc.ch))
			writeSynthWAV(t, filepath.Join(dir, "bad.wav"), tc.rate, tc.ch, tc.bits, samples)
			cddaPath := filepath.Join(dir, "cdda.json")
			writeJSONFixture(t, cddaPath, map[string]any{
				"schema": SchemaCDDAV1,
				"tracks": []map[string]any{
					{"track": 2, "id": "bad", "wav": "bad.wav"},
				},
			})
			_, err := Bake(cddaPath, filepath.Join(dir, "out"), Options{})
			if err == nil || !strings.Contains(err.Error(), "44100 Hz 16-bit stereo PCM") {
				t.Fatalf("expected Red Book WAV error for %s, got: %v", tc.name, err)
			}
		})
	}

	t.Run("missing_wav_file", func(t *testing.T) {
		dir := t.TempDir()
		cddaPath := filepath.Join(dir, "cdda.json")
		writeJSONFixture(t, cddaPath, map[string]any{
			"schema": SchemaCDDAV1,
			"tracks": []map[string]any{
				{"track": 2, "id": "missing", "wav": "nope.wav"},
			},
		})
		if _, err := Bake(cddaPath, filepath.Join(dir, "out"), Options{}); err == nil {
			t.Fatal("expected error for missing WAV file")
		}
	})
}

func TestBakeDiscPackAuditHardeningInvariants(t *testing.T) {
	t.Run("sprite sheets have self-contained per-sheet tile slices", func(t *testing.T) {
		dir := t.TempDir()
		// Two sheets in the same pack with identical pixels must NOT share TileOff across sheets!
		img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				img.SetNRGBA(x, y, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 255})
			}
		}
		writeSynthPNG(t, filepath.Join(dir, "same.png"), img)
		for _, name := range []string{"HERO1", "HERO2"} {
			writeJSONFixture(t, filepath.Join(dir, strings.ToLower(name)+".sprite.json"), map[string]any{
				"schema":    SchemaSpriteV1,
				"name":      name,
				"pack_name": "HERO.CPK",
				"image":     "same.png",
				"frame_w":   16,
				"frame_h":   16,
			})
		}
		outDir := filepath.Join(dir, "out")
		if _, err := Bake(dir, outDir, Options{}); err != nil {
			t.Fatalf("Bake failed: %v", err)
		}
		raw, err := os.ReadFile(filepath.Join(outDir, "HERO.CPK"))
		if err != nil {
			t.Fatal(err)
		}
		sv, err := disc.OpenSpritePack(string(raw))
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < int(sv.Header().SheetCount); i++ {
			sh, _ := sv.Sheet(i)
			if sh.TileCount == 0 {
				t.Fatalf("sheet %q has TileCount=0; expected self-contained tiles", sh.Name)
			}
			for f := 0; f < int(sh.FrameCount); f++ {
				fr, _ := sv.Frame(int(sh.FrameOff) + f)
				for p := 0; p < int(fr.PartCnt); p++ {
					part, _ := sv.Part(int(fr.PartOff) + p)
					if part.TileOff < sh.TileOff || part.TileOff+uint16(part.WTiles)*uint16(part.HTiles) > sh.TileOff+sh.TileCount {
						t.Fatalf("sheet %q part %d tile range [%d..%d) escapes sheet tile range [%d..%d)",
							sh.Name, p, part.TileOff, part.TileOff+uint16(part.WTiles)*uint16(part.HTiles), sh.TileOff, sh.TileOff+sh.TileCount)
					}
				}
			}
		}
	})

	t.Run("stage external .tsj single-join, lazy tiles, and bgLayer priority isolation", func(t *testing.T) {
		dir := t.TempDir()
		tsDir := filepath.Join(dir, "tilesets")
		// 32x16 tileset: metatile 0 used in map, metatile 1 NEVER used (should be lazily skipped!).
		tsImg := image.NewNRGBA(image.Rect(0, 0, 32, 16))
		c1 := color.NRGBA{R: 0xDB, G: 0x92, B: 0x49, A: 255}
		c2 := color.NRGBA{R: 0x49, G: 0x92, B: 0xDB, A: 255}
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				tsImg.SetNRGBA(x, y, c1)
				tsImg.SetNRGBA(16+x, y, c2) // unused metatile 1
			}
		}
		writeSynthPNG(t, filepath.Join(tsDir, "atlas.png"), tsImg)
		writeJSONFixture(t, filepath.Join(tsDir, "stage.tsj"), map[string]any{
			"name":       "ext_ts",
			"image":      "atlas.png", // relative to tilesets/stage.tsj
			"tilewidth":  16,
			"tileheight": 16,
			"columns":    2,
			"tilecount":  2,
			"tiles": []map[string]any{
				{"id": 0, "properties": []map[string]any{{"name": "collision", "type": "string", "value": "solid"}}},
			},
		})
		writeJSONFixture(t, filepath.Join(dir, "map.tmj"), map[string]any{
			"width":       2,
			"height":      1,
			"tilewidth":   16,
			"tileheight":  16,
			"orientation": "orthogonal",
			"tilesets":    []map[string]any{{"firstgid": 1, "source": "tilesets/stage.tsj"}},
			"layers": []map[string]any{
				{"name": "metatiles", "type": "tilelayer", "width": 2, "height": 1, "data": []uint32{1, 1}},
				{"name": "backdrop", "type": "tilelayer", "width": 2, "height": 1, "data": []uint32{1, 0}},
			},
		})
		stgPath := filepath.Join(dir, "stage.json")
		writeJSONFixture(t, stgPath, map[string]any{
			"schema":      SchemaStageV1,
			"pack_name":   "EXTTS.CPK",
			"map":         "map.tmj",
			"fg_priority": true, // must NOT leak to backdrop layer!
		})
		outDir := filepath.Join(dir, "out")
		res, err := Bake(stgPath, outDir, Options{})
		if err != nil {
			t.Fatalf("external .tsj bake failed: %v", err)
		}
		// Metatile 0 is uniform c1 -> deduplicates to exactly 1 tile; unused metatile 1 must NOT be allocated!
		if res.Stages[0].TileCount != 1 {
			t.Fatalf("expected lazy allocation TileCount=1 (skipping unused metatile 1), got %d", res.Stages[0].TileCount)
		}
		raw, _ := os.ReadFile(filepath.Join(outDir, "EXTTS.CPK"))
		sv, err := disc.OpenStagePack(string(raw))
		if err != nil {
			t.Fatal(err)
		}
		fgCell := sv.MetatileQuad(sv.BlockAt(0, 0))[0]
		bgCell := sv.BackdropCell(0, 0)
		if (fgCell & (1 << 15)) == 0 {
			t.Fatalf("expected fgCell priority bit set, got 0x%04X", fgCell)
		}
		if (bgCell & (1 << 15)) != 0 {
			t.Fatalf("FGPriority leaked into backdrop cell: 0x%04X", bgCell)
		}
	})

	t.Run("cutscene multi-part overlays, overlay_sheets, and strict cue validation", func(t *testing.T) {
		dir := t.TempDir()
		panel := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		panel.SetNRGBA(0, 0, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 255})
		writeSynthPNG(t, filepath.Join(dir, "p.png"), panel)

		ovlA := image.NewNRGBA(image.Rect(0, 0, 32, 16)) // 4x2 tiles = two 16x16 cels
		ovlA.SetNRGBA(1, 1, color.NRGBA{R: 0xDB, G: 0x49, B: 0x24, A: 255})
		ovlA.SetNRGBA(17, 1, color.NRGBA{R: 0x49, G: 0xDB, B: 0x24, A: 255})
		writeSynthPNG(t, filepath.Join(dir, "ovl_a.png"), ovlA)

		ovlB := image.NewNRGBA(image.Rect(0, 0, 16, 16)) // 2x2 tiles = one 16x16 cel
		ovlB.SetNRGBA(2, 2, color.NRGBA{R: 0x24, G: 0x49, B: 0xDB, A: 255})
		writeSynthPNG(t, filepath.Join(dir, "ovl_b.png"), ovlB)

		// Valid multi-part cutscene with overlay_sheets + OverlayMapByteOff + self-contained per-part overlay tiles.
		okPath := filepath.Join(dir, "ok.cutscene.json")
		writeJSONFixture(t, okPath, map[string]any{
			"schema":    SchemaCutsceneV1,
			"pack_name": "CUTMULTI.CPK",
			"parts": []map[string]any{
				{
					"overlay_sheets": []string{"ovl_a.png", "ovl_b.png"},
					"shots": []map[string]any{
						{
							"panel":  "p.png",
							"frames": 60,
							"overlays": []map[string]any{
								{"start_frame": 0, "frames": 20, "sheet": 0, "cel": 1, "x": 10, "y": 10, "w": 16, "h": 16},
								{"start_frame": 25, "frames": 20, "sheet": 1, "cel": 0, "x": 20, "y": 10, "w": 16, "h": 16},
							},
						},
					},
				},
				{
					"overlay_sheet": "ovl_a.png",
					"shots": []map[string]any{
						{"panel": "p.png", "frames": 30},
					},
				},
			},
		})
		outDir := filepath.Join(dir, "out_ok")
		if _, err := Bake(okPath, outDir, Options{}); err != nil {
			t.Fatalf("multi-sheet cutscene bake failed: %v", err)
		}
		raw, _ := os.ReadFile(filepath.Join(outDir, "CUTMULTI.CPK"))
		cv, err := disc.OpenCutscenePack(string(raw))
		if err != nil {
			t.Fatal(err)
		}
		p0, _ := cv.Part(0)
		p1, _ := cv.Part(1)
		if p0.OverlaySheetCount != 2 || p1.OverlaySheetCount != 1 {
			t.Fatalf("unexpected overlay sheet counts: p0=%+v p1=%+v", p0, p1)
		}
		if p1.OverlayMapByteOff == 0 || p1.OverlayTileOff == 0 || p1.OverlayTileCount == 0 {
			t.Fatalf("expected self-contained part 1 overlay offsets, got %+v", p1)
		}
		if tiles, ok := cv.PartOverlayTiles(1); !ok || len(tiles) != int(p1.OverlayTileCount)*32 {
			t.Fatalf("PartOverlayTiles(1) invalid: ok=%v len=%d", ok, len(tiles))
		}
		if smap, ok := cv.OverlaySheetMap(1); !ok || len(smap) != 2*2*2 {
			t.Fatalf("OverlaySheetMap(1) invalid: ok=%v len=%d", ok, len(smap))
		}
		cue1, _ := cv.OverlayCue(1)
		if cue1.SheetIdx != 1 || cue1.Cel != 0 {
			t.Fatalf("unexpected cue1: %+v", cue1)
		}

		// Reject overlay when part has no overlay sheet.
		noSheet := filepath.Join(dir, "nosheet.cutscene.json")
		writeJSONFixture(t, noSheet, map[string]any{
			"schema":    SchemaCutsceneV1,
			"pack_name": "NOSHT.CPK",
			"parts": []map[string]any{{
				"shots": []map[string]any{{
					"panel":    "p.png",
					"frames":   60,
					"overlays": []map[string]any{{"start_frame": 0, "frames": 10, "cel": 0, "x": 0, "y": 0, "w": 16, "h": 16}},
				}},
			}},
		})
		if _, err := Bake(noSheet, filepath.Join(dir, "out_ns"), Options{}); err == nil || !strings.Contains(err.Error(), "no overlay_sheet") {
			t.Fatalf("expected missing overlay_sheet error, got %v", err)
		}

		// Reject OOB cel index.
		badCel := filepath.Join(dir, "badcel.cutscene.json")
		writeJSONFixture(t, badCel, map[string]any{
			"schema":    SchemaCutsceneV1,
			"pack_name": "BADCEL.CPK",
			"parts": []map[string]any{{
				"overlay_sheet": "ovl_b.png", // 16x16 -> only cel 0 is valid!
				"shots": []map[string]any{{
					"panel":    "p.png",
					"frames":   60,
					"overlays": []map[string]any{{"start_frame": 0, "frames": 10, "cel": 1, "x": 0, "y": 0, "w": 16, "h": 16}},
				}},
			}},
		})
		if _, err := Bake(badCel, filepath.Join(dir, "out_bc"), Options{}); err == nil || !strings.Contains(err.Error(), "cel 1 out of range") {
			t.Fatalf("expected OOB cel error, got %v", err)
		}

		// Reject start_frame >= shot.Frames.
		badStart := filepath.Join(dir, "badstart.cutscene.json")
		writeJSONFixture(t, badStart, map[string]any{
			"schema":    SchemaCutsceneV1,
			"pack_name": "BADST.CPK",
			"parts": []map[string]any{{
				"overlay_sheet": "ovl_b.png",
				"shots": []map[string]any{{
					"panel":    "p.png",
					"frames":   30,
					"overlays": []map[string]any{{"start_frame": 30, "frames": 10, "cel": 0, "x": 0, "y": 0, "w": 16, "h": 16}},
				}},
			}},
		})
		if _, err := Bake(badStart, filepath.Join(dir, "out_bs"), Options{}); err == nil || !strings.Contains(err.Error(), "invalid timing") {
			t.Fatalf("expected start_frame >= shot.Frames error, got %v", err)
		}
	})

	t.Run("track 1 rejected for CD-DA audio", func(t *testing.T) {
		dir := t.TempDir()
		panel := image.NewNRGBA(image.Rect(0, 0, 8, 8))
		writeSynthPNG(t, filepath.Join(dir, "p.png"), panel)
		cutPath := filepath.Join(dir, "tr1.cutscene.json")
		writeJSONFixture(t, cutPath, map[string]any{
			"schema":    SchemaCutsceneV1,
			"pack_name": "TR1.CPK",
			"parts":     []map[string]any{{"track": 1, "shots": []map[string]any{{"panel": "p.png", "frames": 10}}}},
		})
		if _, err := Bake(cutPath, filepath.Join(dir, "out"), Options{}); err == nil || !strings.Contains(err.Error(), "track 1 is reserved") {
			t.Fatalf("expected track 1 reserved error, got %v", err)
		}
	})

	t.Run("relative inputPath emits relative cdda_manifest paths and malformed JSON fails discovery", func(t *testing.T) {
		workDir := t.TempDir()
		authSub := filepath.Join(workDir, "auth")
		writeSynthWAV(t, filepath.Join(authSub, "audio", "t02.wav"), 44100, 2, 16, make([]int16, 64))
		writeJSONFixture(t, filepath.Join(authSub, "cdda.json"), map[string]any{
			"schema": SchemaCDDAV1,
			"tracks": []map[string]any{{"track": 2, "id": "t02", "wav": "audio/t02.wav"}},
		})

		origWD, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chdir(workDir); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chdir(origWD) })

		res, err := Bake("auth", filepath.Join(workDir, "baked"), Options{})
		if err != nil {
			t.Fatalf("relative Bake failed: %v", err)
		}
		if got := res.CDDAManifest.Tracks[0].WAVPath; got != "audio/t02.wav" {
			t.Fatalf("expected relative WAVPath %q, got %q", "audio/t02.wav", got)
		}

		// Adding a malformed .json file inside auth/ must fail discovery fast.
		if err := os.WriteFile(filepath.Join(authSub, "broken.json"), []byte("{bad json"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Bake("auth", filepath.Join(workDir, "baked2"), Options{}); err == nil || !strings.Contains(err.Error(), "invalid JSON") {
			t.Fatalf("expected invalid JSON discovery error, got %v", err)
		}
	})
}

func TestDiscPackFailFastHardeningAudit(t *testing.T) {
	t.Run("conflicting sprite palette and inline colors rejected", func(t *testing.T) {
		dir := t.TempDir()
		img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		writeSynthPNG(t, filepath.Join(dir, "hero.png"), img)
		writeJSONFixture(t, filepath.Join(dir, "pal.json"), map[string]any{
			"palettes": []map[string]any{{"slot": 0, "colors": []string{"#FF0000"}}},
		})
		spPath := filepath.Join(dir, "hero.sprite.json")
		writeJSONFixture(t, spPath, map[string]any{
			"schema":  SchemaSpriteV1,
			"name":    "HERO",
			"image":   "hero.png",
			"frame_w": 16,
			"frame_h": 16,
			"palette": "pal.json",
			"colors":  []string{"#00FF00"},
		})
		if _, err := Bake(spPath, filepath.Join(dir, "out"), Options{}); err == nil || !strings.Contains(err.Error(), "cannot specify both palette") {
			t.Fatalf("expected conflicting palette error, got %v", err)
		}
	})

	t.Run("duplicate sprite frame metadata index rejected", func(t *testing.T) {
		dir := t.TempDir()
		img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		writeSynthPNG(t, filepath.Join(dir, "hero.png"), img)
		spPath := filepath.Join(dir, "hero.sprite.json")
		writeJSONFixture(t, spPath, map[string]any{
			"schema":       SchemaSpriteV1,
			"name":         "HERO",
			"image":        "hero.png",
			"frame_w":      16,
			"frame_h":      16,
			"auto_palette": true,
			"frames": []map[string]any{
				{"index": 0, "smear": true},
				{"index": 0, "smear": false},
			},
		})
		if _, err := Bake(spPath, filepath.Join(dir, "out"), Options{}); err == nil || !strings.Contains(err.Error(), "duplicate frames[]") {
			t.Fatalf("expected duplicate frame metadata error, got %v", err)
		}
	})

	t.Run("out-of-range int16 sprite anchor and hitbox rejected", func(t *testing.T) {
		dir := t.TempDir()
		img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		writeSynthPNG(t, filepath.Join(dir, "hero.png"), img)
		spPath := filepath.Join(dir, "hero.sprite.json")
		writeJSONFixture(t, spPath, map[string]any{
			"schema":       SchemaSpriteV1,
			"name":         "HERO",
			"image":        "hero.png",
			"frame_w":      16,
			"frame_h":      16,
			"auto_palette": true,
			"anchor":       map[string]int{"x": 40000, "y": 16},
		})
		if _, err := Bake(spPath, filepath.Join(dir, "out"), Options{}); err == nil || !strings.Contains(err.Error(), "out of int16 range") {
			t.Fatalf("expected int16 range error for anchor.x, got %v", err)
		}
	})

	t.Run("parallax ratio_den > 32767 rejected and omitted stage id defaults cleanly in cdda manifest", func(t *testing.T) {
		dir := t.TempDir()
		tsImg := image.NewNRGBA(image.Rect(0, 0, 16, 16))
		writeSynthPNG(t, filepath.Join(dir, "tiles.png"), tsImg)
		writeSynthWAV(t, filepath.Join(dir, "bgm.wav"), 44100, 2, 16, make([]int16, 64))
		writeJSONFixture(t, filepath.Join(dir, "map.tmj"), map[string]any{
			"width": 2, "height": 2, "tilewidth": 16, "tileheight": 16,
			"tilesets": []map[string]any{{"firstgid": 1, "image": "tiles.png", "tilewidth": 16, "tileheight": 16}},
			"layers":   []map[string]any{{"name": "fg", "type": "tilelayer", "width": 2, "height": 2, "data": []int{1, 1, 1, 1}}},
		})

		// First: ratio_den = 65536 would wrap int16 to 0 (68000 divide-by-zero) — must fail fast.
		badStage := filepath.Join(dir, "bad.stage.json")
		writeJSONFixture(t, badStage, map[string]any{
			"schema":       SchemaStageV1,
			"pack_name":    "STG01.CPK",
			"map":          "map.tmj",
			"auto_palette": true,
			"backdrop": map[string]any{
				"bands": []map[string]any{{"row_start": 0, "row_end": 7, "ratio_num": 1, "ratio_den": 65536}},
			},
		})
		if _, err := Bake(badStage, filepath.Join(dir, "out_bad"), Options{}); err == nil || !strings.Contains(err.Error(), "ratio_den") {
			t.Fatalf("expected ratio_den range error, got %v", err)
		}

		// Second: omitted stage id must default to pack basename ("STG01_bgm"), not "_bgm".
		okStage := filepath.Join(dir, "ok.stage.json")
		writeJSONFixture(t, okStage, map[string]any{
			"schema":       SchemaStageV1,
			"pack_name":    "STG01.CPK",
			"map":          "map.tmj",
			"auto_palette": true,
			"audio":        map[string]any{"stage_wav": "bgm.wav"},
		})
		res, err := Bake(okStage, filepath.Join(dir, "out_ok"), Options{})
		if err != nil {
			t.Fatalf("Bake stage with omitted id failed: %v", err)
		}
		if len(res.CDDAManifest.Tracks) != 1 || res.CDDAManifest.Tracks[0].ID != "STG01_bgm" {
			t.Fatalf("expected defaulted CD-DA track id STG01_bgm, got %+v", res.CDDAManifest.Tracks)
		}
	})

	t.Run("cutscene active_dma accounts for panel nametable DMA and rejects int16 overflow", func(t *testing.T) {
		dir := t.TempDir()
		// 40x28 full-screen panel (320x224) with 180 distinct tiles:
		// tiles alone = 180*32 = 5,760 B (+ 752 B SAT/HScroll = 6,512 B <= 7,200 B),
		// but with 40*28*2 = 2,240 B nametable DMA, total = 8,752 B > 7,200 B!
		panel := image.NewNRGBA(image.Rect(0, 0, 320, 224))
		palColors := [15]color.NRGBA{
			{R: 255, G: 0, B: 0, A: 255},
			{R: 0, G: 255, B: 0, A: 255},
			{R: 0, G: 0, B: 255, A: 255},
			{R: 255, G: 255, B: 0, A: 255},
			{R: 255, G: 0, B: 255, A: 255},
			{R: 0, G: 255, B: 255, A: 255},
			{R: 255, G: 255, B: 255, A: 255},
			{R: 128, G: 0, B: 0, A: 255},
			{R: 0, G: 128, B: 0, A: 255},
			{R: 0, G: 0, B: 128, A: 255},
			{R: 128, G: 128, B: 0, A: 255},
			{R: 128, G: 0, B: 128, A: 255},
			{R: 0, G: 128, B: 128, A: 255},
			{R: 192, G: 192, B: 192, A: 255},
			{R: 64, G: 64, B: 64, A: 255},
		}
		for tIdx := 0; tIdx < 180; tIdx++ {
			tx := tIdx % 40
			ty := tIdx / 40
			for py := 0; py < 8; py++ {
				for px := 0; px < 8; px++ {
					bit := (tIdx >> uint((py*8+px)%8)) & 1
					c := palColors[(tIdx+bit)%15]
					if py == 0 && px == 0 {
						c = palColors[tIdx%15]
					} else if py == 0 && px == 1 {
						c = palColors[(tIdx/15)%15]
					}
					panel.SetNRGBA(tx*8+px, ty*8+py, c)
				}
			}
		}
		writeSynthPNG(t, filepath.Join(dir, "big.png"), panel)
		cutPath := filepath.Join(dir, "big.cutscene.json")
		writeJSONFixture(t, cutPath, map[string]any{
			"schema":       SchemaCutsceneV1,
			"pack_name":    "BIG.CPK",
			"auto_palette": true,
			"parts": []map[string]any{{
				"shots": []map[string]any{{
					"panel":      "big.png",
					"frames":     30,
					"active_dma": true,
				}},
			}},
		})
		if _, err := Bake(cutPath, filepath.Join(dir, "out_dma"), Options{}); err == nil || !strings.Contains(err.Error(), "nametable") {
			t.Fatalf("expected active_dma nametable VBlank DMA budget error, got %v", err)
		}

		// Out-of-range int16 shot coordinate must also fail fast.
		small := image.NewNRGBA(image.Rect(0, 0, 8, 8))
		writeSynthPNG(t, filepath.Join(dir, "small.png"), small)
		badCoord := filepath.Join(dir, "coord.cutscene.json")
		writeJSONFixture(t, badCoord, map[string]any{
			"schema":    SchemaCutsceneV1,
			"pack_name": "CRD.CPK",
			"parts": []map[string]any{{
				"shots": []map[string]any{{"panel": "small.png", "frames": 10, "pan_x": 50000}},
			}},
		})
		if _, err := Bake(badCoord, filepath.Join(dir, "out_coord"), Options{}); err == nil || !strings.Contains(err.Error(), "out of int16 range") {
			t.Fatalf("expected int16 range error for shot.pan_x, got %v", err)
		}
	})
}
