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

package checker

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/hal/md"
)

func encodeTestPNGBytes(t *testing.T, w, h int, draw func(x, y int) color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, draw(x, y))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func encodeTestWAVBytes(t *testing.T, sampleRate uint32, samples []uint8) []byte {
	t.Helper()
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(36+len(samples)))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, sampleRate)
	_ = binary.Write(&buf, binary.LittleEndian, sampleRate)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(8))
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(len(samples)))
	buf.Write(samples)
	return buf.Bytes()
}

func writeAssetBytes(t *testing.T, dir, rel string, data []byte) {
	t.Helper()
	full := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
	if err := os.WriteFile(full, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func writeEbitenTempModule(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	rootMod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatalf("read root go.mod: %v", err)
	}
	rootSum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatalf("read root go.sum: %v", err)
	}
	goMod := strings.Replace(string(rootMod), "module github.com/danicat/chibiten", "module testgame", 1) +
		"\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.sum"), rootSum, 0o644); err != nil {
		t.Fatalf("write go.sum: %v", err)
	}
	for name, src := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", name, err)
		}
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

func TestEbitenSubsetValidGameAndDirectiveBake(t *testing.T) {
	root := repoRoot(t)
	dir := writeEbitenTempModule(t, root, map[string]string{
		"main.go": `package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/png"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

//chibiten:plane A pal=0
//go:embed assets/stage.png
var stagePNG []byte

//chibiten:plane B pal=1 hscroll=cell
//go:embed assets/bg.png
var bgPNG []byte

//chibiten:plane window pal=2
//go:embed assets/hud.png
var hudPNG []byte

//chibiten:sprite pal=3 frame=16x16
//go:embed assets/sprites.png
var spritesPNG []byte

//chibiten:sfx
//go:embed assets/jump.wav
var jumpWAV []byte

var sinLUT [16]int16

func init() {
	for i := 0; i < 16; i++ {
		sinLUT[i] = int16(math.Sin(float64(i)*0.25) * 16.0)
	}
}

type Shot struct {
	X, Y int16
}

type Game struct {
	stageImg  *ebiten.Image
	bgImg     *ebiten.Image
	hudImg    *ebiten.Image
	spriteImg *ebiten.Image
	audioCtx  *audio.Context
	jumpSFX   *audio.Player
	shots     []Shot
	gems      map[int]uint8
	x         int16
	fade      uint8
	inited    bool
}

func (g *Game) ensureInit() {
	if g.inited {
		return
	}
	g.inited = true
	g.gems = make(map[int]uint8, 8)
	g.shots = make([]Shot, 0, 8)
	g.gems[1] = 1
	rawStage, _, _ := image.Decode(bytes.NewReader(stagePNG))
	g.stageImg = ebiten.NewImageFromImage(rawStage)
	rawBG, _ := png.Decode(bytes.NewReader(bgPNG))
	g.bgImg = ebiten.NewImageFromImage(rawBG)
	rawHUD, _, _ := image.Decode(bytes.NewReader(hudPNG))
	g.hudImg = ebiten.NewImageFromImage(rawHUD)
	rawSpr, _, _ := image.Decode(bytes.NewReader(spritesPNG))
	g.spriteImg = ebiten.NewImageFromImage(rawSpr)
	g.audioCtx = audio.NewContext(44100)
	s, _ := wav.DecodeWithSampleRate(44100, bytes.NewReader(jumpWAV))
	g.jumpSFX, _ = g.audioCtx.NewPlayer(s)
}

func (g *Game) Update() error {
	g.ensureInit()
	if ebiten.IsKeyPressed(ebiten.KeyArrowRight) {
		g.x += 2
	}
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) {
		g.shots = append(g.shots, Shot{X: g.x, Y: 100})
		_ = g.jumpSFX.Rewind()
		g.jumpSFX.Play()
	}
	if inpututil.IsKeyJustReleased(ebiten.KeyZ) && g.jumpSFX.IsPlaying() {
		g.jumpSFX.Pause()
	}
	if g.fade < 255 {
		g.fade += 15
	}
	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	if g.fade < 128 {
		screen.Fill(color.Black)
	} else if g.fade < 200 {
		screen.Fill(color.NRGBA{R: 16, G: 32, B: 64, A: 255})
	} else {
		screen.Fill(color.RGBA{R: 32, G: 64, B: 128, A: 255})
	}
	var op ebiten.DrawImageOptions
	op.GeoM.Reset()
	op.GeoM.Translate(float64(-int(g.x)), 0)
	op.ColorScale.Reset()
	op.ColorScale.Scale(float32(g.fade)/255.0, 1.0, 1.0, 1)
	screen.DrawImage(g.stageImg, &op)

	band := g.bgImg.SubImage(image.Rect(0, 0, 64, 8)).(*ebiten.Image)
	var bgOp ebiten.DrawImageOptions
	bgOp.GeoM.Translate(float64(-int(g.x>>1)), 0)
	screen.DrawImage(band, &bgOp)

	screen.DrawImage(g.hudImg, nil)

	frame := g.spriteImg.SubImage(image.Rect(0, 0, 16, 16)).(*ebiten.Image)
	b := frame.Bounds()
	pt := image.Pt(b.Dx(), b.Dy())
	var spOp ebiten.DrawImageOptions
	spOp.GeoM.Scale(-1, 1)
	spOp.GeoM.Translate(float64(int(g.x)+pt.X), float64(100+sinLUT[0]))
	screen.DrawImage(frame, &spOp)
}

func (g *Game) Layout(ow, oh int) (int, int) {
	return 320, 224
}

func main() {
	ebiten.SetWindowSize(640, 448)
	ebiten.SetWindowTitle("Ebiten Subset Test")
	ebiten.SetTPS(60)
	var g Game
	_ = ebiten.RunGame(&g)
}
`,
	})

	writeAssetBytes(t, dir, "assets/stage.png", encodeTestPNGBytes(t, 64, 32, func(x, y int) color.NRGBA {
		if (x+y)%4 == 0 {
			return color.NRGBA{R: 200, G: 100, B: 40, A: 255}
		}
		return color.NRGBA{R: 40, G: 80, B: 160, A: 255}
	}))
	writeAssetBytes(t, dir, "assets/bg.png", encodeTestPNGBytes(t, 64, 32, func(x, y int) color.NRGBA {
		return color.NRGBA{R: 32, G: 64, B: 192, A: 255}
	}))
	writeAssetBytes(t, dir, "assets/hud.png", encodeTestPNGBytes(t, 64, 16, func(x, y int) color.NRGBA {
		return color.NRGBA{R: 224, G: 224, B: 224, A: 255}
	}))
	writeAssetBytes(t, dir, "assets/sprites.png", encodeTestPNGBytes(t, 32, 16, func(x, y int) color.NRGBA {
		if x%16 == 0 || y%16 == 0 {
			return color.NRGBA{R: 255, G: 224, B: 0, A: 255}
		}
		return color.NRGBA{A: 0}
	}))
	writeAssetBytes(t, dir, "assets/jump.wav", encodeTestWAVBytes(t, 11025, []uint8{128, 180, 220, 128, 60, 128}))

	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("expected valid Ebitengine-subset game to pass, got:\n%v", err)
	}
	if !res.UsesEbitenSubset {
		t.Fatalf("expected UsesEbitenSubset=true")
	}
	if res.DirectiveBake == nil {
		t.Fatalf("expected non-nil DirectiveBake")
	}
	if len(res.DirectiveBake.Assets) != 5 {
		t.Fatalf("expected 5 baked directive assets, got %d", len(res.DirectiveBake.Assets))
	}
	if !res.HWProfile.VRAM.HasExactBake || !res.HWProfile.VRAM.PlaneAUsed || !res.HWProfile.VRAM.PlaneBUsed || !res.HWProfile.VRAM.WindowUsed {
		t.Fatalf("unexpected VRAM profile: %+v", res.HWProfile.VRAM)
	}
	if !res.HWProfile.CRAM.HasExactBake || res.HWProfile.CRAM.PalettesUsed != 4 {
		t.Fatalf("unexpected CRAM profile: %+v", res.HWProfile.CRAM)
	}
	if res.HWProfile.ROM.AssetROMBytes == 0 || res.HWProfile.ROM.SSF2Enabled {
		t.Fatalf("unexpected ROM profile: %+v", res.HWProfile.ROM)
	}
	if res.EstWRAMBytes >= 4096 {
		t.Fatalf("expected compact WRAM footprint (excluding Ebitengine internals), got %d B", res.EstWRAMBytes)
	}
}

func TestEbitenSubsetRejectsDisallowedAPIsAndOps(t *testing.T) {
	root := repoRoot(t)
	dir := writeEbitenTempModule(t, root, map[string]string{
		"main.go": `package main

import (
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

type G struct {
	off *ebiten.Image
}

func (g *G) Update() error {
	_ = ebiten.IsKeyPressed(ebiten.KeyF12)
	_ = audio.NewContext(0)
	if g.off == nil {
		g.off = ebiten.NewImage(16, 16)
	}
	return nil
}

func (g *G) Draw(screen *ebiten.Image) {
	ebitenutil.DebugPrint(screen, "hi")
	vector.DrawFilledRect(screen, 0, 0, 10, 10, color.White, false)
	var op ebiten.DrawImageOptions
	op.GeoM.Rotate(0.5)
	op.GeoM.Skew(1, 0)
	op.GeoM.Scale(2, 1)
	screen.DrawTriangles(nil, nil, g.off, nil)
	screen.DrawRectShader(16, 16, nil, nil)
	var x interface{} = 1
	_ = x.(int)
}

func (g *G) Layout(ow, oh int) (int, int) { return 320, 224 }

func main() {
	_ = ebiten.RunGame(&G{})
}
`,
	})

	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err == nil {
		t.Fatal("expected Ebitengine-subset validation errors")
	}
	if res == nil {
		t.Fatalf("expected diagnostics, got load error: %v", err)
	}
	assertHasCode(t, res, CHB050, "ebitenutil")
	assertHasCode(t, res, CHB050, "vector")
	assertHasCode(t, res, CHB050, "ebiten.NewImage")
	assertHasCode(t, res, CHB051, "GeoM.Rotate")
	assertHasCode(t, res, CHB051, "GeoM.Skew")
	assertHasCode(t, res, CHB051, "GeoM.Scale(2)")
	assertHasCode(t, res, CHB051, "DrawTriangles")
	assertHasCode(t, res, CHB051, "DrawRectShader")
	assertHasCode(t, res, CHB056, "KeyF12")
	assertHasCode(t, res, CHB057, "sample rate")
	assertHasCode(t, res, CHB040, "type assertion")
}

func TestEbitenSubsetDirectiveAndBudgetErrors(t *testing.T) {
	root := repoRoot(t)

	// 1. Invalid directive option (CHB052) and bad PNG (CHB053).
	dir1 := writeTempModule(t, root, map[string]string{
		"main.go": `package main

import _ "embed"

//chibiten:sprite pal=9
//go:embed a.png
var sprA []byte

//chibiten:sprite pal=0
//go:embed bad.png
var badPNG []byte

func main() { _, _ = sprA, badPNG }
`,
	})
	writeAssetBytes(t, dir1, "a.png", encodeTestPNGBytes(t, 8, 8, func(x, y int) color.NRGBA {
		return color.NRGBA{R: 255, A: 255}
	}))
	writeAssetBytes(t, dir1, "bad.png", []byte("not-a-png"))
	res1, err1 := LoadAndCheck(Config{Dir: dir1}, ".")
	if err1 == nil || res1 == nil {
		t.Fatalf("expected CHB052/CHB053 errors, got res=%v err=%v", res1, err1)
	}
	assertHasCode(t, res1, CHB052, "palette")

	// 2. Bad PNG only -> CHB053.
	dirBadPNG := writeTempModule(t, root, map[string]string{
		"main.go": `package main

import _ "embed"

//chibiten:sprite pal=0
//go:embed bad.png
var badPNG []byte

func main() { _ = badPNG }
`,
	})
	writeAssetBytes(t, dirBadPNG, "bad.png", []byte("not-a-png"))
	resBadPNG, _ := LoadAndCheck(Config{Dir: dirBadPNG}, ".")
	assertHasCode(t, resBadPNG, CHB053, "decode PNG")

	// 3. Duplicate Plane A and >15 colors -> CHB054.
	dirDup := writeTempModule(t, root, map[string]string{
		"main.go": `package main

import _ "embed"

//chibiten:plane A pal=0
//go:embed p1.png
var p1 []byte

//chibiten:plane A pal=1
//go:embed p2.png
var p2 []byte

func main() { _, _ = p1, p2 }
`,
	})
	png8x8 := encodeTestPNGBytes(t, 8, 8, func(x, y int) color.NRGBA {
		return color.NRGBA{R: 32, G: 64, B: 96, A: 255}
	})
	writeAssetBytes(t, dirDup, "p1.png", png8x8)
	writeAssetBytes(t, dirDup, "p2.png", png8x8)
	resDup, _ := LoadAndCheck(Config{Dir: dirDup}, ".")
	assertHasCode(t, resDup, CHB054, "multiple Plane A")

	dirPal := writeTempModule(t, root, map[string]string{
		"main.go": `package main

import _ "embed"

//chibiten:tileset pal=0
//go:embed many.png
var many []byte

func main() { _ = many }
`,
	})
	// 16 distinct BGR333 opaque colors in a 16x8 PNG (8x8 = 64 pixels -> easily >15 unique BGR333 colors).
	writeAssetBytes(t, dirPal, "many.png", encodeTestPNGBytes(t, 16, 8, func(x, y int) color.NRGBA {
		idx := (y*16 + x) % 20
		r := uint8((idx % 4) * 72)
		g := uint8(((idx / 4) % 5) * 60)
		if r == 0 && g == 0 {
			r = 255
		}
		return color.NRGBA{R: r, G: g, B: 36, A: 255}
	}))
	resPal, _ := LoadAndCheck(Config{Dir: dirPal}, ".")
	assertHasCode(t, resPal, CHB054, "15 opaque")

	// 4. VRAM tile budget overflow (> MaxVRAMTiles = 2048) -> CHB055.
	dirVRAM := writeTempModule(t, root, map[string]string{
		"main.go": `package main

import _ "embed"

//chibiten:sprite pal=0 frame=16x16
//go:embed huge.png
var huge []byte

func main() { _ = huge }
`,
	})
	// 512x272 = 64x34 tiles = 2176 contiguous sprite tiles > 2048.
	writeAssetBytes(t, dirVRAM, "huge.png", encodeTestPNGBytes(t, 512, 272, func(x, y int) color.NRGBA {
		return color.NRGBA{R: 224, G: 32, B: 32, A: 255}
	}))
	resVRAM, _ := LoadAndCheck(Config{Dir: dirVRAM}, ".")
	assertHasCode(t, resVRAM, CHB055, "")
}

func TestHWProfileTraditionalAndSSF2(t *testing.T) {
	root := repoRoot(t)
	dir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

//chibiten:rodata
var bigLUT = [4500000]byte{1, 2, 3}

func main() {
	_ = bigLUT[0]
}
`,
	})
	res, err := LoadAndCheck(Config{Dir: dir}, ".")
	if err != nil {
		t.Fatalf("expected SSF2-sized rodata game to pass checker, got:\n%v", err)
	}
	if res.HWProfile.VRAM.HasExactBake || res.HWProfile.VRAM.MaxTiles != int(md.MaxTiles) {
		t.Fatalf("unexpected traditional VRAM profile: %+v", res.HWProfile.VRAM)
	}
	if !res.HWProfile.ROM.SSF2Enabled || res.HWProfile.ROM.SSF2Banks < 9 {
		t.Fatalf("expected SSF2Enabled=true with >=9 banks for 4.5 MB rodata, got %+v", res.HWProfile.ROM)
	}

	// Over 32 MB must trigger CHB058.
	overDir := writeTempModule(t, root, map[string]string{
		"main.go": `package main

//chibiten:rodata
var hugeLUT = [34000000]byte{1}

func main() {
	_ = hugeLUT[0]
}
`,
	})
	overRes, overErr := LoadAndCheck(Config{Dir: overDir}, ".")
	if overErr == nil || overRes == nil {
		t.Fatal("expected CHB058 for >32 MB ROM")
	}
	assertHasCode(t, overRes, CHB058, "32 MB")
}
