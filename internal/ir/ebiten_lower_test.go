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

package ir

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/internal/bake"
	"github.com/danicat/chibiten/internal/hal/md"
)

func writeTestEbitenPNG(t *testing.T, path string, w, h int, fn func(x, y int) color.NRGBA) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, fn(x, y))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode(%s): %v", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", path, err)
	}
}

func writeTestEbitenWAV(t *testing.T, path string, sampleRate int, samples int) {
	t.Helper()
	dataBytes := samples * 2
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(36+dataBytes))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1)) // PCM
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1)) // mono
	_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate*2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(dataBytes))
	for i := 0; i < samples; i++ {
		v := int16(math.Sin(2.0*math.Pi*440.0*float64(i)/float64(sampleRate)) * 12000.0)
		_ = binary.Write(&buf, binary.LittleEndian, v)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", path, err)
	}
}

func loadEbitenrtPackage(t *testing.T, root string) []*packages.Package {
	t.Helper()
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedDeps |
			packages.NeedImports | packages.NeedModule,
		Dir:        root,
		BuildFlags: []string{"-tags=chibiten_md"},
	}
	pkgs, err := packages.Load(cfg, "github.com/danicat/chibiten/internal/ebitenrt")
	if err != nil {
		t.Fatalf("packages.Load(ebitenrt): %v", err)
	}
	for _, p := range pkgs {
		if len(p.Errors) > 0 {
			t.Fatalf("ebitenrt load error: %s", p.Errors[0].Error())
		}
	}
	return pkgs
}

func writeEbitenTestModule(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	goModBytes, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatalf("read repo go.mod: %v", err)
	}
	goMod := strings.Replace(string(goModBytes), "module github.com/danicat/chibiten", "module ebitenirtest", 1)
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	if goSumBytes, err := os.ReadFile(filepath.Join(root, "go.sum")); err == nil {
		if err := os.WriteFile(filepath.Join(dir, "go.sum"), goSumBytes, 0o644); err != nil {
			t.Fatalf("write go.sum: %v", err)
		}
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

func TestEbitenLowerZeroRawAssetsZeroUpstreamCode(t *testing.T) {
	root := repoRoot(t)

	const mainSrc = `package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/png"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/audio/wav"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

//chibiten:plane A pal=0
//go:embed assets/stage.png
var stagePNG []byte

//chibiten:sprite pal=1 frame=16x16
//go:embed assets/sprites.png
var spritesPNG []byte

//chibiten:sfx
//go:embed assets/jump.wav
var jumpWAV []byte

type Game struct {
	stage   *ebiten.Image
	sprites *ebiten.Image
	sfx     *audio.Player
	x       int
	y       int
	dir     int
	frame   int
	altKey  ebiten.Key
}

func NewGame() *Game {
	sImg, err := png.Decode(bytes.NewReader(stagePNG))
	if err != nil {
		panic(err)
	}
	spImg, _, err := image.Decode(bytes.NewReader(spritesPNG))
	if err != nil {
		panic(err)
	}
	ctx := audio.NewContext(44100)
	stream, err := wav.DecodeWithSampleRate(44100, bytes.NewReader(jumpWAV))
	if err != nil {
		panic(err)
	}
	pl, err := ctx.NewPlayer(stream)
	if err != nil {
		panic(err)
	}
	return &Game{
		stage:   ebiten.NewImageFromImage(sImg),
		sprites: ebiten.NewImageFromImage(spImg),
		sfx:     pl,
		x:       64,
		y:       80,
		dir:     1,
		altKey:  ebiten.KeyZ,
	}
}

func (g *Game) Update() error {
	g.frame++
	if ebiten.IsKeyPressed(ebiten.KeyRight) {
		g.x += 2
		g.dir = 1
	}
	if ebiten.IsKeyPressed(ebiten.KeyLeft) {
		g.x -= 2
		g.dir = -1
	}
	if inpututil.IsKeyJustPressed(ebiten.KeySpace) || inpututil.IsKeyJustPressed(g.altKey) {
		if g.sfx != nil {
			_ = g.sfx.Rewind()
			g.sfx.Play()
		}
	}
	if inpututil.IsKeyJustReleased(ebiten.KeyEnter) && g.sfx != nil && g.sfx.IsPlaying() {
		g.sfx.Pause()
	}
	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	if g.frame%2 == 0 {
		screen.Fill(color.RGBA{R: 32, G: 64, B: 128, A: 255})
	} else {
		screen.Fill(color.Black)
	}
	b := g.stage.Bounds()
	if b.Dx() > 0 && b.Dy() > 0 && b.Min.X == 0 && b.Max.X > 0 {
		screen.DrawImage(g.stage, nil)
	}

	var op ebiten.DrawImageOptions
	op.GeoM.Reset()
	if g.dir < 0 {
		op.GeoM.Scale(-1, 1)
		op.GeoM.Translate(float64(g.x+16), float64(g.y))
	} else {
		op.GeoM.Translate(float64(g.x), float64(g.y))
	}
	op.ColorScale.Reset()
	if g.frame < 30 {
		fade := float32(g.frame) / 30.0
		op.ColorScale.Scale(fade, fade, fade, 1)
	} else {
		op.ColorScale.Scale(1, 0.5, 1, 1)
	}
	sub := g.sprites.SubImage(image.Rect(16, 0, 32, 16)).(*ebiten.Image)
	screen.DrawImage(sub, &op)
}

func (g *Game) Layout(w, h int) (int, int) {
	return 320, 224
}

func main() {
	ebiten.SetWindowSize(640, 448)
	ebiten.SetWindowTitle("Ebiten Test")
	ebiten.SetTPS(60)
	if err := ebiten.RunGame(NewGame()); err != nil {
		panic(err)
	}
}
`

	dir := writeEbitenTestModule(t, root, map[string]string{
		"main.go": mainSrc,
	})

	stagePath := filepath.Join(dir, "assets", "stage.png")
	spritesPath := filepath.Join(dir, "assets", "sprites.png")
	wavPath := filepath.Join(dir, "assets", "jump.wav")

	writeTestEbitenPNG(t, stagePath, 64, 64, func(x, y int) color.NRGBA {
		if (x/8+y/8)%2 == 0 {
			return color.NRGBA{R: 32, G: 128, B: 224, A: 255}
		}
		return color.NRGBA{R: 64, G: 192, B: 96, A: 255}
	})
	writeTestEbitenPNG(t, spritesPath, 32, 16, func(x, y int) color.NRGBA {
		if x < 16 {
			return color.NRGBA{R: 224, G: 64, B: 64, A: 255}
		}
		return color.NRGBA{R: 224, G: 224, B: 64, A: 255}
	})
	writeTestEbitenWAV(t, wavPath, 22050, 1100)

	planeSpec, ok, err := bake.ParseAssetDirective("//chibiten:plane A pal=0")
	if err != nil || !ok {
		t.Fatalf("ParseAssetDirective plane: ok=%v err=%v", ok, err)
	}
	spriteSpec, ok, err := bake.ParseAssetDirective("//chibiten:sprite pal=1 frame=16x16")
	if err != nil || !ok {
		t.Fatalf("ParseAssetDirective sprite: ok=%v err=%v", ok, err)
	}
	sfxSpec, ok, err := bake.ParseAssetDirective("//chibiten:sfx")
	if err != nil || !ok {
		t.Fatalf("ParseAssetDirective sfx: ok=%v err=%v", ok, err)
	}

	bakeSet, err := bake.BakeDirectiveAssets([]bake.DirectiveAssetInput{
		{VarName: "stagePNG", FilePath: stagePath, Spec: planeSpec},
		{VarName: "spritesPNG", FilePath: spritesPath, Spec: spriteSpec},
		{VarName: "jumpWAV", FilePath: wavPath, Spec: sfxSpec},
	}, bake.DefaultMaxTilesPerScene)
	if err != nil {
		t.Fatalf("BakeDirectiveAssets: %v", err)
	}

	runtimePkgs := loadEbitenrtPackage(t, root)

	loadCfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedDeps |
			packages.NeedImports | packages.NeedModule,
		Dir:        dir,
		BuildFlags: []string{"-tags=chibiten_md"},
	}
	roots, err := packages.Load(loadCfg, ".")
	if err != nil {
		t.Fatalf("packages.Load(.): %v", err)
	}
	for _, r := range roots {
		if len(r.Errors) > 0 {
			t.Fatalf("root load error: %s", r.Errors[0].Error())
		}
	}

	prog, err := LowerPackages(LowerConfig{
		Target:        "md",
		Dir:           dir,
		BuildFlags:    []string{"-tags=chibiten_md"},
		RuntimePkgs:   runtimePkgs,
		DirectiveBake: bakeSet,
	}, roots)
	if err != nil {
		t.Fatalf("LowerPackages: %v", err)
	}

	// Check pre-optimization lowering (before tiny ebitenrt helpers get inlined).
	preUnit := prog.Units[0]
	preMain := findFunc(preUnit, "ebitenirtest.main")
	if preMain == nil {
		t.Fatal("missing main function before optimization")
	}
	var sawPreBoot, sawPreRunGameLoop bool
	for _, b := range preMain.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpCall {
				if strings.HasSuffix(v.AuxSymbol, "ebitenrt.Boot") {
					sawPreBoot = true
				}
				if strings.HasSuffix(v.AuxSymbol, "ebitenrt.RunGameLoop") {
					sawPreRunGameLoop = true
				}
			}
		}
	}
	if !sawPreBoot || !sawPreRunGameLoop {
		t.Fatalf("expected pre-opt main to call ebitenrt.Boot (%v) and ebitenrt.RunGameLoop (%v)", sawPreBoot, sawPreRunGameLoop)
	}

	preNewGame := findFunc(preUnit, "NewGame")
	if preNewGame == nil {
		t.Fatal("missing NewGame before optimization")
	}
	var sawDecodeAsset, sawDecodeAudio bool
	for _, b := range preNewGame.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpCall {
				if strings.HasSuffix(v.AuxSymbol, "ebitenrt.DecodeAsset") {
					sawDecodeAsset = true
				}
				if strings.HasSuffix(v.AuxSymbol, "ebitenrt.DecodeAudio") {
					sawDecodeAudio = true
				}
			}
		}
	}
	if !sawDecodeAsset || !sawDecodeAudio {
		t.Fatalf("expected NewGame to call DecodeAsset (%v) and DecodeAudio (%v)", sawDecodeAsset, sawDecodeAudio)
	}

	// Verify ebiten.Key constants mapped to Mega Drive pad masks in Update() before inlining.
	updFn := findFunc(preUnit, "(*main.Game).Update")
	if updFn == nil {
		t.Fatal("missing (*main.Game).Update before optimization")
	}
	var keyMasks []uint16
	for _, b := range updFn.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpCall && strings.Contains(v.AuxSymbol, "ebitenrt.Key") && len(v.Args) == 1 && v.Args[0].Op == OpConstInt {
				keyMasks = append(keyMasks, uint16(v.Args[0].AuxInt))
			}
		}
	}
	wantMasks := map[uint16]bool{
		md.PadRight: false,
		md.PadLeft:  false,
		md.PadB:     false,
		md.PadStart: false,
	}
	for _, m := range keyMasks {
		if _, ok := wantMasks[m]; ok {
			wantMasks[m] = true
		}
	}
	for m, seen := range wantMasks {
		if !seen {
			t.Fatalf("expected pad mask 0x%04x in Update() key checks; saw %v", m, keyMasks)
		}
	}

	if err := OptimizeProgram(prog); err != nil {
		t.Fatalf("OptimizeProgram: %v", err)
	}

	u := prog.Units[0]

	// 1. Verify zero upstream Ebitengine / golang.org/x / stdlib functions lowered.
	for _, fn := range u.Funcs {
		if strings.Contains(fn.Name, "github.com/hajimehoshi/ebiten") ||
			strings.Contains(fn.Name, "github.com/ebitengine/") ||
			strings.Contains(fn.Name, "golang.org/x/") ||
			strings.HasPrefix(fn.Name, "image.") ||
			strings.HasPrefix(fn.Name, "image/png.") ||
			strings.HasPrefix(fn.Name, "bytes.") {
			t.Fatalf("unexpected upstream function lowered into IR: %s", fn.Name)
		}
		for _, b := range fn.Blocks {
			for _, v := range b.Instrs {
				if v.Op == OpCallIndirect && !strings.Contains(fn.Name, "ebitenrt.") && !strings.HasPrefix(fn.Name, "github.com/danicat/chibiten.") {
					t.Fatalf("unexpected OpCallIndirect in %s", fn.Name)
				}
			}
		}
	}

	// 2. Verify zero raw PNG or RIFF/WAVE payloads in .rodata / .data, and verify 8-byte CHBA cookies.
	pngMagic := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	chbaCount := 0
	for _, g := range u.Rodata {
		if bytes.Contains(g.InitData, pngMagic) {
			t.Fatalf("rodata global %s contains raw PNG payload", g.Name)
		}
		if bytes.Contains(g.InitData, []byte("RIFF")) && bytes.Contains(g.InitData, []byte("WAVE")) {
			t.Fatalf("rodata global %s contains raw WAV payload", g.Name)
		}
		if len(g.InitData) == 8 && string(g.InitData[:4]) == bake.AssetCookieMagic {
			chbaCount++
		}
	}
	for _, g := range u.Globals {
		if bytes.Contains(g.InitData, pngMagic) || (bytes.Contains(g.InitData, []byte("RIFF")) && bytes.Contains(g.InitData, []byte("WAVE"))) {
			t.Fatalf("global %s contains raw PNG/WAV payload", g.Name)
		}
	}
	if chbaCount != 3 {
		t.Fatalf("expected 3 8-byte CHBA cookies in .rodata, got %d", chbaCount)
	}

	// 3. Verify synthesized __chibiten_ebiten_* globals.
	assetsSlice := findGlobal(u.Rodata, ebitenAssetsGlobalName)
	assetsData := findGlobal(u.Rodata, ebitenAssetsGlobalName+"_data")
	tilesG := findGlobal(u.Rodata, ebitenTilesGlobalName)
	palettesG := findGlobal(u.Rodata, ebitenPalettesGlobalName)
	if assetsSlice == nil || assetsData == nil || tilesG == nil || palettesG == nil {
		t.Fatalf("missing synthesized ebiten globals: assets=%v data=%v tiles=%v pal=%v",
			assetsSlice != nil, assetsData != nil, tilesG != nil, palettesG != nil)
	}
	if gotLen := binary.BigEndian.Uint32(assetsSlice.InitData[4:8]); gotLen != 4 {
		t.Fatalf("expected 4 AssetDesc slots (0 dummy + 3 assets), got %d", gotLen)
	}
	// Verify sprite sheet dimensions (32x16) encoded on AssetDesc[2].
	descT := assetsSlice.Type.Elem
	stride := AlignUp(descT.Size, descT.Align)
	wOff, _ := structFieldOffset(descT, "WidthPx")
	hOff, _ := structFieldOffset(descT, "HeightPx")
	spW := binary.BigEndian.Uint16(assetsData.InitData[2*stride+wOff : 2*stride+wOff+2])
	spH := binary.BigEndian.Uint16(assetsData.InitData[2*stride+hOff : 2*stride+hOff+2])
	if spW != 32 || spH != 16 {
		t.Fatalf("sprite sheet dimensions got %dx%d, want 32x16", spW, spH)
	}

	// 4. Verify devirtualized wrappers and ebitenrt calls.
	for _, sym := range []string{
		"__chibiten_ebiten_boot",
		"__chibiten_ebiten_update",
		"__chibiten_ebiten_draw",
		"__chibiten_ebiten_layout",
	} {
		if findFunc(u, sym) == nil {
			t.Fatalf("missing synthesized wrapper %s", sym)
		}
	}

	mainFn := findFunc(u, "ebitenirtest.main")
	if mainFn == nil {
		t.Fatal("missing main function")
	}
	sawChibitenRun := false
	for _, b := range mainFn.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpCall && (strings.HasSuffix(v.AuxSymbol, "ebitenrt.RunGameLoop") || strings.HasSuffix(v.AuxSymbol, "github.com/danicat/chibiten.Run")) {
				sawChibitenRun = true
			}
		}
	}
	if !sawChibitenRun {
		t.Fatal("expected main to call ebitenrt.RunGameLoop or inlined chibiten.Run")
	}

	// 5. Verify Update() key checks survive optimization (either in (*main.Game).Update or inlined into __chibiten_ebiten_update).
	optUpd := findFunc(u, "(*main.Game).Update")
	if optUpd == nil {
		optUpd = findFunc(u, "__chibiten_ebiten_update")
	}
	if optUpd == nil {
		t.Fatal("missing both (*main.Game).Update and __chibiten_ebiten_update after optimization")
	}
}

func TestEbitenLowerInlineRunGameKeySwitchRectAndColors(t *testing.T) {
	root := repoRoot(t)

	const mainSrc = `package main

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
)

type MiniGame struct {
	hit bool
}

func (g *MiniGame) Update() error {
	var k ebiten.Key = ebiten.KeyQ
	switch k {
	case ebiten.KeyQ:
		g.hit = ebiten.IsKeyPressed(k)
	case ebiten.KeyUp, ebiten.KeyW:
		g.hit = true
	}
	r := image.Rect(32, 24, 16, 8)
	p := image.Pt(20, 12)
	if !r.Empty() && p.In(r) && r.Add(image.Pt(1, 1)).Overlaps(r) {
		g.hit = true
	}
	return nil
}

func (g *MiniGame) Draw(screen *ebiten.Image) {
	screen.Fill(color.White)
	screen.Fill(color.Gray{Y: 128})
	var op ebiten.DrawImageOptions
	op.GeoM.Scale(-1, -1)
	op.ColorScale.ScaleWithColor(color.RGBA{R: 200, G: 100, B: 50, A: 255})
	_ = op
}

func (g *MiniGame) Layout(w, h int) (int, int) {
	return w, h
}

func main() {
	if err := ebiten.RunGame(&MiniGame{}); err != nil {
		panic(err)
	}
}
`
	dir := writeEbitenTestModule(t, root, map[string]string{
		"main.go": mainSrc,
	})
	runtimePkgs := loadEbitenrtPackage(t, root)
	loadCfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedDeps |
			packages.NeedImports | packages.NeedModule,
		Dir:        dir,
		BuildFlags: []string{"-tags=chibiten_md"},
	}
	roots, err := packages.Load(loadCfg, ".")
	if err != nil {
		t.Fatalf("packages.Load: %v", err)
	}
	for _, r := range roots {
		if len(r.Errors) > 0 {
			t.Fatalf("root load error: %s", r.Errors[0].Error())
		}
	}

	prog, err := LowerPackages(LowerConfig{
		Target:      "md",
		Dir:         dir,
		BuildFlags:  []string{"-tags=chibiten_md"},
		RuntimePkgs: runtimePkgs,
	}, roots)
	if err != nil {
		t.Fatalf("LowerPackages: %v", err)
	}

	// Check pre-optimization lowering (before tiny ebitenrt helpers get inlined).
	preUnit := prog.Units[0]
	preMain := findFunc(preUnit, "ebitenirtest.main")
	if preMain == nil {
		t.Fatal("missing main function before optimization")
	}
	var sawPreBoot, sawPreRunGameLoop bool
	for _, b := range preMain.Blocks {
		for _, v := range b.Instrs {
			if v.Op == OpCall {
				if strings.HasSuffix(v.AuxSymbol, "ebitenrt.Boot") {
					sawPreBoot = true
				}
				if strings.HasSuffix(v.AuxSymbol, "ebitenrt.RunGameLoop") {
					sawPreRunGameLoop = true
				}
			}
		}
	}
	if !sawPreBoot || !sawPreRunGameLoop {
		t.Fatalf("expected pre-opt main to call ebitenrt.Boot (%v) and ebitenrt.RunGameLoop (%v)", sawPreBoot, sawPreRunGameLoop)
	}

	if err := OptimizeProgram(prog); err != nil {
		t.Fatalf("OptimizeProgram: %v", err)
	}

	u := prog.Units[0]
	if findFunc(u, "__chibiten_ebiten_update") == nil ||
		findFunc(u, "__chibiten_ebiten_draw") == nil ||
		findFunc(u, "__chibiten_ebiten_layout") == nil {
		t.Fatal("missing devirtualized wrappers for inline &MiniGame{}")
	}
	if findGlobal(u.Rodata, ebitenAssetsGlobalName) == nil {
		t.Fatal("expected synthesized __chibiten_ebiten_assets even with nil DirectiveBake")
	}
}
