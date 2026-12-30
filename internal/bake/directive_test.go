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
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/hal/md"
)

func TestParseAssetDirectiveValidAndIgnored(t *testing.T) {
	tests := []struct {
		name    string
		comment string
		found   bool
		want    DirectiveSpec
	}{
		{
			name:    "sprite full flags",
			comment: "//chibiten:sprite pal=2 frame=48x40 prio shadow highlight chroma=#ff00ff",
			found:   true,
			want: DirectiveSpec{
				Kind:      DirectiveSprite,
				Palette:   2,
				FrameW:    48,
				FrameH:    40,
				Priority:  true,
				Shadow:    true,
				Highlight: true,
				ChromaKey: "#FF00FF",
			},
		},
		{
			name:    "sprite defaults",
			comment: "// chibiten:sprite",
			found:   true,
			want: DirectiveSpec{
				Kind: DirectiveSprite,
			},
		},
		{
			name:    "plane A with scroll flags",
			comment: "//chibiten:plane A pal=1 hscroll=line vscroll=2tile prio chroma=#112233",
			found:   true,
			want: DirectiveSpec{
				Kind:      DirectivePlane,
				Plane:     PlaneRoleA,
				Palette:   1,
				HScroll:   md.HScrollLine,
				VScroll:   md.VScroll2Tile,
				Priority:  true,
				ChromaKey: "#112233",
			},
		},
		{
			name:    "plane B cell scroll",
			comment: "//chibiten:plane b hscroll=cell vscroll=plane",
			found:   true,
			want: DirectiveSpec{
				Kind:    DirectivePlane,
				Plane:   PlaneRoleB,
				HScroll: md.HScrollCell,
				VScroll: md.VScrollPlane,
			},
		},
		{
			name:    "plane window",
			comment: "//chibiten:plane window pal=3",
			found:   true,
			want: DirectiveSpec{
				Kind:    DirectivePlane,
				Plane:   PlaneRoleWindow,
				Palette: 3,
				HScroll: md.HScrollPlane,
				VScroll: md.VScrollPlane,
			},
		},
		{
			name:    "tileset",
			comment: "//chibiten:tileset pal=3 chroma=#00FF00",
			found:   true,
			want: DirectiveSpec{
				Kind:      DirectiveTileset,
				Palette:   3,
				ChromaKey: "#00FF00",
			},
		},
		{
			name:    "music",
			comment: "//chibiten:music",
			found:   true,
			want:    DirectiveSpec{Kind: DirectiveMusic},
		},
		{
			name:    "sfx",
			comment: "//chibiten:sfx",
			found:   true,
			want:    DirectiveSpec{Kind: DirectiveSFX},
		},
		{
			name:    "ignore rodata",
			comment: "//chibiten:rodata",
			found:   false,
		},
		{
			name:    "ignore align",
			comment: "//chibiten:align 256",
			found:   false,
		},
		{
			name:    "ignore overlay",
			comment: "//chibiten:overlay level:boss",
			found:   false,
		},
		{
			name:    "ignore asm",
			comment: "//chibiten:asm",
			found:   false,
		},
		{
			name:    "ignore title",
			comment: `//chibiten:title "SAMPLE GAME"`,
			found:   false,
		},
		{
			name:    "ignore sram",
			comment: "//chibiten:sram 0x200001 0x20FFFF",
			found:   false,
		},
		{
			name:    "ignore go:embed",
			comment: "//go:embed hero.png",
			found:   false,
		},
		{
			name:    "ignore normal comment",
			comment: "// player sprite asset",
			found:   false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, found, err := ParseAssetDirective(tc.comment)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if found != tc.found {
				t.Fatalf("found = %v, want %v", found, tc.found)
			}
			if found && got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestParseAssetDirectiveValidationErrors(t *testing.T) {
	badDirectives := []struct {
		name    string
		comment string
		wantSub string
	}{
		{"unknown sprite flag", "//chibiten:sprite bogus", "unknown flag"},
		{"unknown sprite option", "//chibiten:sprite hscroll=line", "unknown option"},
		{"sprite palette too high", "//chibiten:sprite pal=4", "palette"},
		{"sprite palette negative", "//chibiten:sprite pal=-1", "palette"},
		{"sprite frame zero", "//chibiten:sprite frame=0x16", "positive multiples of 8"},
		{"sprite frame non-multiple of 8", "//chibiten:sprite frame=12x16", "positive multiples of 8"},
		{"sprite frame malformed", "//chibiten:sprite frame=16", "WxH"},
		{"sprite bad chroma", "//chibiten:sprite chroma=magenta", "#RRGGBB"},
		{"sprite duplicate pal", "//chibiten:sprite pal=0 pal=1", "duplicate option"},
		{"plane missing name", "//chibiten:plane", "requires plane name"},
		{"plane invalid name", "//chibiten:plane C", "invalid plane"},
		{"plane invalid hscroll", "//chibiten:plane A hscroll=tile", "invalid hscroll"},
		{"plane invalid vscroll", "//chibiten:plane B vscroll=line", "invalid vscroll"},
		{"plane sprite-only shadow", "//chibiten:plane A shadow", "unknown flag"},
		{"tileset invalid flag", "//chibiten:tileset prio", "unknown flag"},
		{"music unexpected arg", "//chibiten:music loop", "takes no arguments"},
		{"sfx unexpected arg", "//chibiten:sfx rate=11025", "takes no arguments"},
	}

	for _, tc := range badDirectives {
		t.Run(tc.name, func(t *testing.T) {
			_, found, err := ParseAssetDirective(tc.comment)
			if !found {
				t.Fatalf("expected found=true for %q", tc.comment)
			}
			if err == nil {
				t.Fatalf("expected error for %q, got nil", tc.comment)
			}
			if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.wantSub)) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.wantSub)
			}
		})
	}
}

func TestMakeAndParseAssetCookie(t *testing.T) {
	cookie := MakeAssetCookie(0x1234, CookieRoleSprite, CookieFlagPriority|0x02)
	want := [8]byte{'C', 'H', 'B', 'A', 0x12, 0x34, CookieRoleSprite, CookieFlagPriority | 0x02}
	if cookie != want {
		t.Fatalf("MakeAssetCookie = %x, want %x", cookie, want)
	}

	id, role, flags, ok := ParseAssetCookie(cookie[:])
	if !ok {
		t.Fatal("expected ParseAssetCookie ok=true")
	}
	if id != 0x1234 || role != CookieRoleSprite || flags != (CookieFlagPriority|0x02) {
		t.Fatalf("ParseAssetCookie got (%#x, %d, %#x)", id, role, flags)
	}

	if _, _, _, ok := ParseAssetCookie([]byte("CHBA\x00\x01\x01")); ok {
		t.Fatal("expected 7-byte slice to fail cookie check")
	}
	if _, _, _, ok := ParseAssetCookie([]byte("XXXX\x00\x01\x01\x00")); ok {
		t.Fatal("expected wrong magic to fail cookie check")
	}
}

func writeDirectiveTestPNG(t *testing.T, path string, w, h int, draw func(x, y int) color.NRGBA) {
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

func writeSolidWAV(t *testing.T, path string, sampleRate uint32, channels, bits uint16, frames int, sampleFn func(i, ch int) float64) {
	t.Helper()
	bytesPerSample := int(bits) / 8
	dataSize := frames * int(channels) * bytesPerSample
	buf := make([]byte, 44+dataSize)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataSize))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], channels)
	binary.LittleEndian.PutUint32(buf[24:28], sampleRate)
	binary.LittleEndian.PutUint32(buf[28:32], sampleRate*uint32(channels)*uint32(bytesPerSample))
	binary.LittleEndian.PutUint16(buf[32:34], channels*uint16(bytesPerSample))
	binary.LittleEndian.PutUint16(buf[34:36], bits)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataSize))

	off := 44
	for i := 0; i < frames; i++ {
		for ch := 0; ch < int(channels); ch++ {
			v := sampleFn(i, ch)
			if v > 1 {
				v = 1
			}
			if v < -1 {
				v = -1
			}
			switch bits {
			case 8:
				buf[off] = uint8(math.Round(v*127.0 + 128.0))
			case 16:
				s := int16(math.Round(v * 32767.0))
				binary.LittleEndian.PutUint16(buf[off:off+2], uint16(s))
			}
			off += bytesPerSample
		}
	}
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		t.Fatalf("write WAV %s: %v", path, err)
	}
}

func makeMinimalPSG_VGM() []byte {
	// 64-byte VGM 1.50 header + PSG tone + 1 NTSC frame wait + end.
	vgm := make([]byte, 0x40+7)
	copy(vgm[0:4], "Vgm ")
	binary.LittleEndian.PutUint32(vgm[0x04:0x08], uint32(len(vgm)-4))
	binary.LittleEndian.PutUint32(vgm[0x08:0x0C], 0x150)
	binary.LittleEndian.PutUint32(vgm[0x0C:0x10], 3579545)
	binary.LittleEndian.PutUint32(vgm[0x18:0x1C], 735)
	binary.LittleEndian.PutUint32(vgm[0x34:0x38], 0x0C) // data at 0x40
	p := 0x40
	vgm[p] = 0x50
	vgm[p+1] = 0x81 // PSG ch0 latch tone
	vgm[p+2] = 0x50
	vgm[p+3] = 0x04 // PSG ch0 data
	vgm[p+4] = 0x50
	vgm[p+5] = 0x92 // PSG ch0 atten=2
	vgm[p+6] = 0x62 // Wait 735 samples
	vgm = append(vgm, 0x66)
	binary.LittleEndian.PutUint32(vgm[0x04:0x08], uint32(len(vgm)-4))
	return vgm
}

func TestBakeDirectiveAssetsPlanesSpritesAudioAndBudget(t *testing.T) {
	dir := t.TempDir()

	// 1. Large scrolling Plane A PNG: 768x224 (96x28 tiles) with H/V flipped tiles and chroma key.
	cRed := color.NRGBA{R: 224, G: 32, B: 32, A: 255}
	cBlue := color.NRGBA{R: 32, G: 64, B: 224, A: 255}
	cChroma := color.NRGBA{R: 255, G: 0, B: 255, A: 255}

	var pattern [8][8]color.NRGBA
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			pattern[y][x] = cChroma
		}
		pattern[y][0] = cRed
	}
	pattern[7][1] = cBlue
	pattern[7][2] = cBlue

	planeAPath := filepath.Join(dir, "plane_a.png")
	writeDirectiveTestPNG(t, planeAPath, 768, 224, func(x, y int) color.NRGBA {
		tx := x / 8
		ty := y / 8
		lx := x % 8
		ly := y % 8
		if tx == 95 && ty == 27 {
			return cChroma // fully transparent -> Tile 0
		}
		if tx%2 == 1 {
			lx = 7 - lx // HFlip
		}
		if ty%2 == 1 {
			ly = 7 - ly // VFlip
		}
		return pattern[ly][lx]
	})

	// 2. Large sprite sheet: 96x40 with 2 frames of 48x40 (6x5 tiles per frame).
	// Sub-chunks per frame: (0,0)=4x4, (1,0)=2x4, (0,1)=4x1, (1,1)=2x1 -> 30 tiles/frame, 60 tiles total.
	// Encode each tile's unique (tx, ty) coordinates as solid distinct color (or top-left pixel marker)
	// using 4 distinct colors so palette stays within 15 colors.
	spriteColors := [4]color.NRGBA{
		{R: 224, G: 224, B: 32, A: 255},
		{R: 32, G: 224, B: 64, A: 255},
		{R: 224, G: 128, B: 32, A: 255},
		{R: 160, G: 32, B: 224, A: 255},
	}
	spritePath := filepath.Join(dir, "boss.png")
	writeDirectiveTestPNG(t, spritePath, 96, 40, func(x, y int) color.NRGBA {
		tx := x / 8
		ty := y / 8
		lx := x % 8
		ly := y % 8
		// Encode unique pattern per (tx, ty) in row 0 pixels 0..7 so every tile is uniquely identifiable.
		if ly == 0 {
			bit := (tx*5 + ty) >> uint(lx)
			if (bit & 1) != 0 {
				return spriteColors[1]
			}
			return spriteColors[0]
		}
		return spriteColors[(tx+ty)%4]
	})

	// 3. WAV SFX (22050 Hz stereo 16-bit -> resampled to 11025 Hz mono 8-bit unsigned PCM).
	wavPath := filepath.Join(dir, "jump.wav")
	writeSolidWAV(t, wavPath, 22050, 2, 16, 2205, func(i, ch int) float64 {
		return math.Sin(2.0 * math.Pi * 440.0 * float64(i) / 22050.0)
	})

	// 4. VGM Music -> compiled to XGC.
	vgmPath := filepath.Join(dir, "bgm.vgm")
	if err := os.WriteFile(vgmPath, makeMinimalPSG_VGM(), 0o644); err != nil {
		t.Fatalf("write VGM: %v", err)
	}

	planeSpec, ok, err := ParseAssetDirective("//chibiten:plane A pal=0 hscroll=line vscroll=2tile prio chroma=#FF00FF")
	if err != nil || !ok {
		t.Fatalf("ParseAssetDirective plane: ok=%v err=%v", ok, err)
	}
	spriteSpec, ok, err := ParseAssetDirective("//chibiten:sprite pal=1 frame=48x40 shadow")
	if err != nil || !ok {
		t.Fatalf("ParseAssetDirective sprite: ok=%v err=%v", ok, err)
	}
	sfxSpec, ok, err := ParseAssetDirective("//chibiten:sfx")
	if err != nil || !ok {
		t.Fatalf("ParseAssetDirective sfx: ok=%v err=%v", ok, err)
	}
	musicSpec, ok, err := ParseAssetDirective("//chibiten:music")
	if err != nil || !ok {
		t.Fatalf("ParseAssetDirective music: ok=%v err=%v", ok, err)
	}

	set, err := BakeDirectiveAssets([]DirectiveAssetInput{
		{VarName: "levelMap", FilePath: planeAPath, Spec: planeSpec},
		{VarName: "bossSheet", FilePath: spritePath, Spec: spriteSpec},
		{VarName: "jumpSFX", FilePath: wavPath, Spec: sfxSpec},
		{VarName: "stageBGM", FilePath: vgmPath, Spec: musicSpec},
	}, DefaultMaxTilesPerScene)
	if err != nil {
		t.Fatalf("BakeDirectiveAssets failed: %v", err)
	}

	// Verify Plane A (> 512x256) deduplication and Tile 0 mapping.
	if set.PlaneA == nil {
		t.Fatal("expected PlaneA to be populated")
	}
	if set.PlaneA.TilesW != 96 || set.PlaneA.TilesH != 28 {
		t.Fatalf("PlaneA dims = %dx%d, want 96x28", set.PlaneA.TilesW, set.PlaneA.TilesH)
	}
	if len(set.PlaneA.NametableWords) != 96*28 {
		t.Fatalf("PlaneA nametable words = %d, want %d", len(set.PlaneA.NametableWords), 96*28)
	}
	if set.PlaneA.UniqueTilesAdded != 1 {
		t.Fatalf("PlaneA UniqueTilesAdded = %d, want 1 (H/V flip dedup + blank Tile 0)", set.PlaneA.UniqueTilesAdded)
	}
	// Cell (95,27) must be Tile 0 with priority bit set.
	lastIdx := 96*28 - 1
	if (set.PlaneA.NametableWords[lastIdx]&0x07FF) != 0 || (set.PlaneA.NametableWords[lastIdx]&0x8000) == 0 {
		t.Fatalf("PlaneA (95,27) cell = 0x%04X, expected tile=0 Prio=1", set.PlaneA.NametableWords[lastIdx])
	}
	// Cell (0,0) must be Tile 1 without flips and with Priority.
	cell00 := set.PlaneA.NametableWords[0]
	if (cell00&0x07FF) != 1 || (cell00&0x1800) != 0 || (cell00&0x8000) == 0 {
		t.Fatalf("PlaneA (0,0) cell = 0x%04X, expected tile=1 no-flip Prio=1", cell00)
	}
	// Cell (1,0) must have HFlip bit (bit 11 = 0x0800) and Priority (bit 15 = 0x8000).
	cell10 := set.PlaneA.NametableWords[1]
	if (cell10&0x07FF) != 1 || (cell10&0x0800) == 0 || (cell10&0x8000) == 0 {
		t.Fatalf("PlaneA (1,0) cell = 0x%04X, expected tile=1 HFlip=1 Prio=1", cell10)
	}
	// Cell (0,1) must have VFlip bit (bit 12 = 0x1000).
	cell01 := set.PlaneA.NametableWords[96]
	if (cell01&0x07FF) != 1 || (cell01&0x1000) == 0 {
		t.Fatalf("PlaneA (0,1) cell = 0x%04X, expected tile=1 VFlip=1", cell01)
	}

	// Verify Sprite sub-chunk column-major layout.
	sp := set.ByVar["bossSheet"].Sprite
	if sp == nil {
		t.Fatal("expected bossSheet Sprite")
	}
	if sp.StartTile != 2 || sp.TileCount != 60 || sp.FrameCount != 2 {
		t.Fatalf("sprite StartTile=%d TileCount=%d FrameCount=%d, want 2/60/2", sp.StartTile, sp.TileCount, sp.FrameCount)
	}
	if sp.FrameW != 48 || sp.FrameH != 40 || sp.SubChunkCols != 2 || sp.SubChunkRows != 2 {
		t.Fatalf("sprite dims=%dx%d chunks=%dx%d", sp.FrameW, sp.FrameH, sp.SubChunkCols, sp.SubChunkRows)
	}
	if len(sp.SubChunks) != 4 {
		t.Fatalf("len(SubChunks) = %d, want 4", len(sp.SubChunks))
	}
	// Check sub-chunk (1,0) = 2x4 tiles at offset (32, 0), TileOffset = 16.
	// First tile of sub-chunk (1,0) in Frame 1 (fx=1, tx=6+4=10, ty=0) should be at StartTile + 30 + 16 = 48.
	sc10 := sp.SubChunks[1]
	if sc10.OffsetX != 32 || sc10.OffsetY != 0 || sc10.WidthTiles != 2 || sc10.HeightTiles != 4 || sc10.TileOffset != 16 {
		t.Fatalf("SubChunk[1] = %+v", sc10)
	}
	// Verify column-major order inside Frame 0 sub-chunk (1,0): tile (tx=4, ty=1) is at col=0, row=1 -> TileOffset 16 + 1.
	patterns := set.TilePool.Patterns()
	// TileID 1-based -> patterns[slot-1]. Check row 0 nibbles encode (tx=4, ty=1) -> 4*5+1 = 21.
	tile41 := patterns[int(sp.StartTile)+16+1-1]
	if encodedRow0Marker(tile41) != 21 {
		t.Fatalf("Frame 0 SubChunk(1,0) col=0 row=1 decoded marker = %d, want 21 (tx=4, ty=1)", encodedRow0Marker(tile41))
	}
	// Next tile in column-major order must be (tx=4, ty=2) -> 4*5+2 = 22.
	tile42 := patterns[int(sp.StartTile)+16+2-1]
	if encodedRow0Marker(tile42) != 22 {
		t.Fatalf("Frame 0 SubChunk(1,0) col=0 row=2 decoded marker = %d, want 22 (tx=4, ty=2)", encodedRow0Marker(tile42))
	}

	// Verify WAV SFX resampled to 11025 Hz unsigned 8-bit PCM (2205 frames @ 22050 Hz -> 1103 frames).
	sfx := set.ByVar["jumpSFX"].Audio
	if sfx == nil || sfx.Format != DirectiveAudioPCM8U11025 || sfx.SampleRate != 11025 {
		t.Fatalf("unexpected SFX metadata: %+v", sfx)
	}
	if len(sfx.Data) != 1103 {
		t.Fatalf("resampled SFX length = %d, want 1103", len(sfx.Data))
	}

	// Verify VGM Music compiled to valid XGC.
	mus := set.ByVar["stageBGM"].Audio
	if mus == nil || mus.Format != DirectiveAudioXGC {
		t.Fatalf("unexpected Music metadata: %+v", mus)
	}
	if err := validateXGCBytes(mus.Data, "stageBGM"); err != nil {
		t.Fatalf("compiled Music XGC invalid: %v", err)
	}

	// Verify cookies.
	if gotID, gotRole, gotFlags, ok := ParseAssetCookie(set.ByVar["bossSheet"].Cookie[:]); !ok || gotID != 2 || gotRole != CookieRoleSprite || gotFlags != (CookieFlagShadow|0x01) {
		t.Fatalf("bossSheet cookie = (%d, %d, %#x, %v)", gotID, gotRole, gotFlags, ok)
	}

	// Verify Budget.
	b := set.Budget
	if b.VRAMTilesUsed != 62 || b.VRAMTileBudget != DefaultMaxTilesPerScene || b.VRAMBytesUsed != 62*32 {
		t.Fatalf("VRAM budget unexpected: %+v", b)
	}
	if b.CRAMPalettesUsed != 2 || b.CRAMColorsPerPal[0] != 2 || b.CRAMColorsPerPal[1] != 4 || b.CRAMColorsPerPal[2] != 0 || b.CRAMColorsPerPal[3] != 0 {
		t.Fatalf("CRAM budget unexpected: %+v", b)
	}
	if !b.PlaneAUsed || b.PlaneBUsed || b.WindowUsed {
		t.Fatalf("Plane flags unexpected: %+v", b)
	}
	if b.AssetROMBytes <= 0 || b.RawInputBytes <= 0 {
		t.Fatalf("ROM/Raw bytes unexpected: %+v", b)
	}
}

func encodedRow0Marker(tile [md.TileBytes]byte) int {
	val := 0
	// In spritePath draw func, spriteColors[1] has R=32,G=224,B=64 (index 2 in pal 1 if spriteColors[0] was pixel 0 or vice-versa).
	// Wait: pixel (0,0) is bit 0 of (tx*5+ty), so compare against the nibble of spriteColors[1] vs spriteColors[0].
	// Specifically, for tx=0,ty=0 marker=0 -> bit 0..7 are all 0 (c0). Let's detect bit 1 vs 0 by comparing nibble != nibble0 where nibble0 is known?
	// Even simpler: check tile[0]..tile[3] directly against spriteColors[1] index!
	// Wait: in boss.png at (tx=0,ty=0), marker=0 so all 8 pixels of row 0 use spriteColors[0], which is color index 1!
	for lx := 0; lx < 8; lx++ {
		nib := tilePixel(tile, lx, 0)
		if nib == 2 {
			val |= 1 << uint(lx)
		}
	}
	return val
}

func TestBakeDirectiveFailFastConstraints(t *testing.T) {
	dir := t.TempDir()

	// 1. > 15 opaque colors in one palette slot must fail fast.
	overPalPath := filepath.Join(dir, "16colors.png")
	writeDirectiveTestPNG(t, overPalPath, 16, 8, func(x, y int) color.NRGBA {
		// 16 distinct BGR333 colors along x=0..15.
		r := uint8((x & 0x07) << 5)
		g := uint8(((x >> 3) & 0x01) << 7)
		return color.NRGBA{R: r, G: g, B: 32, A: 255}
	})
	tsSpec, _, _ := ParseAssetDirective("//chibiten:tileset pal=0")
	_, err := BakeDirectiveAssets([]DirectiveAssetInput{
		{VarName: "tooManyColors", FilePath: overPalPath, Spec: tsSpec},
	}, DefaultMaxTilesPerScene)
	if err == nil || !strings.Contains(err.Error(), "exceeds 15 opaque colors") {
		t.Fatalf("expected >15 colors error, got: %v", err)
	}

	// 2. Two Plane A directives must fail fast.
	smallPlanePath := filepath.Join(dir, "plane.png")
	writeDirectiveTestPNG(t, smallPlanePath, 8, 8, func(x, y int) color.NRGBA {
		return color.NRGBA{R: 255, A: 255}
	})
	planeASpec, _, _ := ParseAssetDirective("//chibiten:plane A")
	_, err = BakeDirectiveAssets([]DirectiveAssetInput{
		{VarName: "plane1", FilePath: smallPlanePath, Spec: planeASpec},
		{VarName: "plane2", FilePath: smallPlanePath, Spec: planeASpec},
	}, DefaultMaxTilesPerScene)
	if err == nil || !strings.Contains(err.Error(), "multiple Plane A") {
		t.Fatalf("expected duplicate Plane A error, got: %v", err)
	}

	// 3. Non-multiple-of-8 PNG must fail fast.
	oddPNG := filepath.Join(dir, "odd.png")
	writeDirectiveTestPNG(t, oddPNG, 12, 8, func(x, y int) color.NRGBA { return color.NRGBA{R: 255, A: 255} })
	_, err = BakeDirectiveAssets([]DirectiveAssetInput{
		{VarName: "badPlane", FilePath: oddPNG, Spec: planeASpec},
	}, DefaultMaxTilesPerScene)
	if err == nil || !strings.Contains(err.Error(), "positive multiples of 8") {
		t.Fatalf("expected non-multiple-of-8 error, got: %v", err)
	}

	// 4. Sprite sheet not divisible by frame size must fail fast.
	spPath := filepath.Join(dir, "sp.png")
	writeDirectiveTestPNG(t, spPath, 24, 16, func(x, y int) color.NRGBA { return color.NRGBA{G: 255, A: 255} })
	spSpec, _, _ := ParseAssetDirective("//chibiten:sprite frame=16x16")
	_, err = BakeDirectiveAssets([]DirectiveAssetInput{
		{VarName: "badSprite", FilePath: spPath, Spec: spSpec},
	}, DefaultMaxTilesPerScene)
	if err == nil || !strings.Contains(err.Error(), "not divisible by frame size") {
		t.Fatalf("expected frame divisibility error, got: %v", err)
	}

	// 5. Invalid WAV / XGC must fail fast.
	badWAV := filepath.Join(dir, "bad.wav")
	if err := os.WriteFile(badWAV, []byte("NOT_A_WAV"), 0o644); err != nil {
		t.Fatal(err)
	}
	sfxSpec, _, _ := ParseAssetDirective("//chibiten:sfx")
	_, err = BakeDirectiveAssets([]DirectiveAssetInput{
		{VarName: "badSFX", FilePath: badWAV, Spec: sfxSpec},
	}, DefaultMaxTilesPerScene)
	if err == nil {
		t.Fatal("expected invalid WAV error")
	}

	badXGC := filepath.Join(dir, "bad.xgc")
	if err := os.WriteFile(badXGC, []byte("short"), 0o644); err != nil {
		t.Fatal(err)
	}
	musicSpec, _, _ := ParseAssetDirective("//chibiten:music")
	_, err = BakeDirectiveAssets([]DirectiveAssetInput{
		{VarName: "badMus", FilePath: badXGC, Spec: musicSpec},
	}, DefaultMaxTilesPerScene)
	if err == nil {
		t.Fatal("expected invalid XGC error")
	}

	// 6. Sprite <= 32x32 frame layout & VRAM budget overflow.
	sp32Path := filepath.Join(dir, "sp32.png")
	writeDirectiveTestPNG(t, sp32Path, 32, 32, func(x, y int) color.NRGBA { return color.NRGBA{B: 255, A: 255} })
	sp32Spec, _, _ := ParseAssetDirective("//chibiten:sprite")
	// 16 tiles + Tile 0 = 17 tiles; maxTiles=16 must fail fast!
	_, err = BakeDirectiveAssets([]DirectiveAssetInput{
		{VarName: "sp32", FilePath: sp32Path, Spec: sp32Spec},
	}, 16)
	if err == nil || !strings.Contains(err.Error(), "exceeds VRAM tile budget") {
		t.Fatalf("expected VRAM budget overflow error, got: %v", err)
	}
}

func TestBakeDirectiveSmallSpriteColumnMajorAndSharedPalette(t *testing.T) {
	dir := t.TempDir()
	// 16x16 sprite (2x2 tiles) + 8x8 tileset sharing pal=2 (max 15 colors total).
	spPath := filepath.Join(dir, "hero.png")
	cA := color.NRGBA{R: 224, G: 0, B: 0, A: 255}
	cB := color.NRGBA{R: 0, G: 224, B: 0, A: 255}
	cC := color.NRGBA{R: 0, G: 0, B: 224, A: 255}
	cD := color.NRGBA{R: 224, G: 224, B: 0, A: 255}
	writeDirectiveTestPNG(t, spPath, 16, 16, func(x, y int) color.NRGBA {
		tx, ty := x/8, y/8
		switch {
		case tx == 0 && ty == 0:
			return cA
		case tx == 0 && ty == 1:
			return cB
		case tx == 1 && ty == 0:
			return cC
		default:
			return cD
		}
	})
	tsPath := filepath.Join(dir, "shared_ts.png")
	writeDirectiveTestPNG(t, tsPath, 8, 8, func(x, y int) color.NRGBA {
		return color.NRGBA{R: 224, G: 224, B: 224, A: 255}
	})

	spSpec, _, _ := ParseAssetDirective("//chibiten:sprite pal=2")
	tsSpec, _, _ := ParseAssetDirective("//chibiten:tileset pal=2")

	set, err := BakeDirectiveAssets([]DirectiveAssetInput{
		{VarName: "hero", FilePath: spPath, Spec: spSpec},
		{VarName: "ts", FilePath: tsPath, Spec: tsSpec},
	}, 2048)
	if err != nil {
		t.Fatalf("BakeDirectiveAssets: %v", err)
	}
	sp := set.ByVar["hero"].Sprite
	if sp.SubChunkCols != 1 || sp.SubChunkRows != 1 || sp.FrameW != 16 || sp.FrameH != 16 {
		t.Fatalf("small sprite metadata = %+v", sp)
	}
	// Palette indices are assigned in row-major encoding order: (0,0)=1, (1,0)=2, (0,1)=3, (1,1)=4.
	// Sprite VRAM tiles are emitted in column-major order: (0,0)=1, (0,1)=3, (1,0)=2, (1,1)=4.
	patterns := set.TilePool.Patterns()
	for i, wantNib := range []uint8{1, 3, 2, 4} {
		if got := tilePixel(patterns[int(sp.StartTile)+i-1], 0, 0); got != wantNib {
			t.Fatalf("tile slot +%d nibble = %d, want %d", i, got, wantNib)
		}
	}
	if set.Budget.CRAMPalettesUsed != 1 || set.Budget.CRAMColorsPerPal[2] != 5 {
		t.Fatalf("shared palette 2 budget = %+v", set.Budget)
	}
}

func TestBakeDirective1024x512PlaneWindowXGCAnd8BitWAV(t *testing.T) {
	dir := t.TempDir()

	// 1024x512 Plane B (128x64 tiles = 8192 nametable words) with 2 alternating tiles.
	planeBPath := filepath.Join(dir, "world.png")
	c1 := color.NRGBA{R: 32, G: 160, B: 224, A: 255}
	c2 := color.NRGBA{R: 224, G: 224, B: 224, A: 255}
	writeDirectiveTestPNG(t, planeBPath, 1024, 512, func(x, y int) color.NRGBA {
		if ((x/8)+(y/8))%2 == 0 {
			return c1
		}
		return c2
	})

	// 16x16 Window plane.
	winPath := filepath.Join(dir, "hud.png")
	writeDirectiveTestPNG(t, winPath, 16, 16, func(x, y int) color.NRGBA {
		return c2
	})

	// 11025 Hz 8-bit unsigned mono WAV exact pass-through.
	wav8Path := filepath.Join(dir, "blip.wav")
	writeSolidWAV(t, wav8Path, 11025, 1, 8, 128, func(i, ch int) float64 {
		if i%2 == 0 {
			return 0.5
		}
		return -0.5
	})

	// Pre-compiled XGC music file.
	xgcBytes, err := VGMToXGC(makeMinimalPSG_VGM())
	if err != nil {
		t.Fatalf("VGMToXGC: %v", err)
	}
	xgcPath := filepath.Join(dir, "track.xgc")
	if err := os.WriteFile(xgcPath, xgcBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	planeBSpec, _, _ := ParseAssetDirective("//chibiten:plane B pal=0 hscroll=plane vscroll=plane")
	winSpec, _, _ := ParseAssetDirective("//chibiten:plane window pal=0")
	sfxSpec, _, _ := ParseAssetDirective("//chibiten:sfx")
	musicSpec, _, _ := ParseAssetDirective("//chibiten:music")

	set, err := BakeDirectiveAssets([]DirectiveAssetInput{
		{VarName: "bgMap", FilePath: planeBPath, Spec: planeBSpec},
		{VarName: "hudWin", FilePath: winPath, Spec: winSpec},
		{VarName: "blipSFX", FilePath: wav8Path, Spec: sfxSpec},
		{VarName: "trackBGM", FilePath: xgcPath, Spec: musicSpec},
	}, DefaultMaxTilesPerScene)
	if err != nil {
		t.Fatalf("BakeDirectiveAssets: %v", err)
	}

	if set.PlaneB == nil || set.PlaneB.TilesW != 128 || set.PlaneB.TilesH != 64 || len(set.PlaneB.NametableWords) != 8192 {
		t.Fatalf("PlaneB 1024x512 unexpected: %+v", set.PlaneB)
	}
	if set.Window == nil || set.Window.TilesW != 2 || set.Window.TilesH != 2 {
		t.Fatalf("Window unexpected: %+v", set.Window)
	}
	if !set.Budget.PlaneBUsed || !set.Budget.WindowUsed || set.Budget.PlaneAUsed {
		t.Fatalf("Budget plane flags unexpected: %+v", set.Budget)
	}
	if got := len(set.ByVar["blipSFX"].Audio.Data); got != 128 {
		t.Fatalf("8-bit 11025 Hz WAV len = %d, want 128", got)
	}
	if got := set.ByVar["trackBGM"].Audio.Data; len(got) != len(xgcBytes) {
		t.Fatalf("XGC len = %d, want %d", len(got), len(xgcBytes))
	}
}

func TestBakeDirectiveInvalidPaletteReturnsError(t *testing.T) {
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "tile.png")
	writeDirectiveTestPNG(t, pngPath, 8, 8, func(x, y int) color.NRGBA {
		return color.NRGBA{R: 255, A: 255}
	})

	cases := []struct {
		name string
		spec DirectiveSpec
	}{
		{name: "plane", spec: DirectiveSpec{Kind: DirectivePlane, Plane: "A", Palette: 4}},
		{name: "tileset", spec: DirectiveSpec{Kind: DirectiveTileset, Palette: 4}},
		{name: "sprite", spec: DirectiveSpec{Kind: DirectiveSprite, Palette: 255}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := BakeDirectiveAssets([]DirectiveAssetInput{
				{VarName: "asset", FilePath: pngPath, Spec: tc.spec},
			}, DefaultMaxTilesPerScene)
			if err == nil || !strings.Contains(err.Error(), "out of range") {
				t.Fatalf("expected palette out-of-range error, got: %v", err)
			}
		})
	}
}

func TestGunzipBytesRejectsOversizedDecompression(t *testing.T) {
	var buf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	if err != nil {
		t.Fatalf("gzip.NewWriterLevel: %v", err)
	}
	chunk := make([]byte, 1024*1024)
	for i := 0; i < (maxGunzipBytes/(1024*1024))+1; i++ {
		if _, err := gw.Write(chunk); err != nil {
			t.Fatalf("gzip write: %v", err)
		}
	}
	if err := gw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}

	_, err = gunzipBytes(buf.Bytes(), "bomb.vgz")
	if err == nil || !strings.Contains(err.Error(), "exceeds maximum size") {
		t.Fatalf("expected oversized gzip error, got: %v", err)
	}
}

func TestDecompressZX0EliasOverflowReturnsError(t *testing.T) {
	// 15 bytes of zeros + 0x02 triggers 63 zero control bits in readElias.
	exploit := []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x02}
	if _, err := DecompressZX0(exploit); err == nil {
		t.Fatal("expected error for Elias gamma overflow stream, got nil")
	}
}
