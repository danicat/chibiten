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

package main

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

	"github.com/danicat/chibiten/internal/rom"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func TestCLICheckAndBuildErrors(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	goMod := "module clitest\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	goodSrc := `package main

import (
	"github.com/danicat/chibiten"
)

type G struct{}
func (G) Layout(w, h int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }
func (G) Update() error               { return nil }
func (G) Draw(s *chibiten.Screen)     { s.Commit() }

var g G
func main() { _ = chibiten.Run(&g) }
`
	if err := os.WriteFile(filepath.Join(tmp, "main.go"), []byte(goodSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	var out, errBuf bytes.Buffer
	if code := run([]string{"check", "."}, &out, &errBuf); code != 0 {
		t.Fatalf("check failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "OK") {
		t.Fatalf("expected OK output from check, got: %s", out.String())
	}

	// Build Mega Drive ROM.
	outROM := filepath.Join(tmp, "build", "game.md")
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"build", "-target=megadrive", "-o", outROM, "."}, &out, &errBuf); code != 0 {
		t.Fatalf("build megadrive failed (%d): %s", code, errBuf.String())
	}
	romBytes, err := os.ReadFile(outROM)
	if err != nil {
		t.Fatalf("read built ROM: %v", err)
	}
	if string(romBytes[0x100:0x110]) != "SEGA MEGA DRIVE " {
		t.Fatalf("missing SEGA header in CLI built ROM")
	}
	if binary.BigEndian.Uint32(romBytes[0x04:0x08]) != 0x000200 {
		t.Fatalf("unexpected reset PC in CLI built ROM")
	}

	// Build -target=32x must succeed and emit a valid SEGA 32X ROM.
	out32X := filepath.Join(tmp, "game.32x")
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"build", "-target=32x", "-o", out32X, "."}, &out, &errBuf); code != 0 {
		t.Fatalf("build 32x failed (%d): %s", code, errBuf.String())
	}
	rom32X, err := os.ReadFile(out32X)
	if err != nil {
		t.Fatalf("read built 32X ROM: %v", err)
	}
	if string(rom32X[0x100:0x110]) != "SEGA 32X        " {
		t.Fatalf("missing SEGA 32X header in CLI built ROM, got %q", string(rom32X[0x100:0x110]))
	}

	// Build unsupported target must fail fast.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"build", "-target=saturn", "."}, &out, &errBuf); code == 0 {
		t.Fatalf("expected build -target=saturn to fail fast")
	}

	// Bad Strict Hardware Go source must fail check with CHB code.
	badSrc := `package main
import "fmt"
func main() { fmt.Println("hi") }
`
	if err := os.WriteFile(filepath.Join(tmp, "main.go"), []byte(badSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"check", "."}, &out, &errBuf); code == 0 {
		t.Fatalf("expected check to fail on fmt import")
	}
	if !strings.Contains(errBuf.String(), "CHB001") {
		t.Fatalf("expected CHB001 diagnostic, got: %s", errBuf.String())
	}
}

func TestCLIBuildSRAMTitleAndBakeCommand(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	goMod := "module clibake\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create a small PNG tileset and manifest.json.
	artDir := filepath.Join(tmp, "art")
	if err := os.MkdirAll(artDir, 0o755); err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 16, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			if x == 0 || y == 7 {
				img.SetNRGBA(x, y, color.NRGBA{R: 224, G: 128, B: 64, A: 255})
				img.SetNRGBA(15-x, y, color.NRGBA{R: 224, G: 128, B: 64, A: 255})
			}
		}
	}
	pngPath := filepath.Join(artDir, "tiles.png")
	f, err := os.Create(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()

	manifest := `{
  "package": "assets",
  "palettes": [{"name": "stage", "slot": 1}],
  "tilesets": [{"name": "stage_tiles", "path": "tiles.png", "palette": "stage"}]
}`
	manifestPath := filepath.Join(artDir, "manifest.json")
	if err := os.WriteFile(manifestPath, []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	// 1. Test `chibiten bake` CLI output and generated file.
	outGen := filepath.Join(tmp, "assets", "assets_gen.go")
	var out, errBuf bytes.Buffer
	if code := run([]string{"bake", "-o", outGen, manifestPath}, &out, &errBuf); code != 0 {
		t.Fatalf("chibiten bake failed (%d): %s", code, errBuf.String())
	}
	bakeOut := out.String()
	for _, want := range []string{outGen, "tiles=1 unique", "2 active", "palettes=[stage(slot=1 colors=1)]"} {
		if !strings.Contains(bakeOut, want) {
			t.Fatalf("bake output missing %q:\n%s", want, bakeOut)
		}
	}

	// Write main.go importing the baked assets package, then verify check + build -sram -title.
	mainSrc := `package main

import (
	"clibake/assets"
	"github.com/danicat/chibiten"
)

type G struct{ inited bool }
func (G) Layout(w, h int) (int, int) { return chibiten.ScreenWidth, chibiten.ScreenHeight }
func (G) Update() error               { return nil }
func (g *G) Draw(s *chibiten.Screen) {
	if !g.inited {
		g.inited = true
		s.LoadTile(1, assets.SceneTilePattern(assets.SceneDefault, 1))
	}
	s.Commit()
}

var g G
func main() { _ = chibiten.Run(&g) }
`
	if err := os.WriteFile(filepath.Join(tmp, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	errBuf.Reset()
	if code := run([]string{"check", "./assets", "."}, &out, &errBuf); code != 0 {
		t.Fatalf("chibiten check on baked assets failed (%d): %s", code, errBuf.String())
	}

	outROM := filepath.Join(tmp, "build", "lunaris.md")
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"build", "-target=megadrive", "-sram", "-title", "LUNARIS LEGEND", "-o", outROM, "."}, &out, &errBuf); code != 0 {
		t.Fatalf("chibiten build -sram -title failed (%d): %s", code, errBuf.String())
	}

	romBytes, err := os.ReadFile(outROM)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(romBytes[0x120:0x150]), "LUNARIS LEGEND") {
		t.Fatalf("domestic title = %q, want prefix LUNARIS LEGEND", string(romBytes[0x120:0x150]))
	}
	if !strings.HasPrefix(string(romBytes[0x150:0x180]), "LUNARIS LEGEND") {
		t.Fatalf("overseas title = %q, want prefix LUNARIS LEGEND", string(romBytes[0x150:0x180]))
	}
	if got := string(romBytes[0x1B0:0x1B2]); got != "RA" {
		t.Fatalf("SRAM magic = %q, want RA", got)
	}
	if got := binary.BigEndian.Uint16(romBytes[0x1B2:0x1B4]); got != 0xF820 {
		t.Fatalf("SRAM flags = 0x%04X, want 0xF820", got)
	}
	if got := binary.BigEndian.Uint32(romBytes[0x1B4:0x1B8]); got != 0x00200001 {
		t.Fatalf("SRAM start = 0x%08X, want 0x00200001", got)
	}
	if got := binary.BigEndian.Uint32(romBytes[0x1B8:0x1BC]); got != 0x0020FFFF {
		t.Fatalf("SRAM end = 0x%08X, want 0x0020FFFF", got)
	}
	if hdrSum := binary.BigEndian.Uint16(romBytes[0x18E:0x190]); hdrSum != rom.ComputeChecksum(romBytes) {
		t.Fatalf("ROM checksum mismatch: header=0x%04X computed=0x%04X", hdrSum, rom.ComputeChecksum(romBytes))
	}

	// Verify `chibiten bake` fails fast on missing manifest.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"bake", filepath.Join(tmp, "missing.json")}, &out, &errBuf); code == 0 {
		t.Fatal("expected chibiten bake on missing manifest to fail fast")
	}
}

func TestCLICheckProfileAndSpillWarnings(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	goMod := "module cliprofile\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	src := `package main

//chibiten:overlay scene:title
var titleBuf [1024]byte

//chibiten:overlay scene:stage
var stageBuf [2048]byte

var spilledTable = [128]byte{1, 2, 3}
var ptr *byte

func useTitle() { titleBuf[0] = 1 }
func useStage() { stageBuf[0] = 2 }

func main() {
	ptr = &spilledTable[0]
	useTitle()
	useStage()
}
`
	if err := os.WriteFile(filepath.Join(tmp, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	// Without -profile: OK on stdout, spill warning on stderr.
	var out, errBuf bytes.Buffer
	if code := run([]string{"check", "."}, &out, &errBuf); code != 0 {
		t.Fatalf("check failed (%d): %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "OK (.)") {
		t.Fatalf("expected OK on stdout, got: %s", out.String())
	}
	if strings.Contains(out.String(), "WRAM Profile:") {
		t.Fatalf("did not expect WRAM Profile without -profile flag, got: %s", out.String())
	}
	if !strings.Contains(errBuf.String(), "WARNING:") || !strings.Contains(errBuf.String(), "spilledTable") {
		t.Fatalf("expected spill warning on stderr, got: %s", errBuf.String())
	}

	// With -profile: detailed WRAM breakdown on stdout and spill warning on stderr.
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"check", "-profile", "."}, &out, &errBuf); code != 0 {
		t.Fatalf("check -profile failed (%d): %s", code, errBuf.String())
	}
	profileOut := out.String()
	for _, want := range []string{
		"OK (.)",
		"WRAM Profile:",
		".data=",
		".bss=",
		"overlay saved=1024 B",
		"headroom=",
		"VRAM Profile:",
		"CRAM Profile:",
		"ROM Profile:",
		"SSF2=disabled",
		"Top ",
		"stageBuf",
		"spilledTable",
	} {
		if !strings.Contains(profileOut, want) {
			t.Fatalf("check -profile output missing %q:\n%s", want, profileOut)
		}
	}
	if !strings.Contains(errBuf.String(), "WARNING:") || !strings.Contains(errBuf.String(), "spilledTable") {
		t.Fatalf("expected spill warning on stderr with -profile, got: %s", errBuf.String())
	}
}

func TestCLICheckProfileEbitenSubsetAllFourBudgets(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	rootMod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	rootSum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	goMod := strings.Replace(string(rootMod), "module github.com/danicat/chibiten", "module cliebiten", 1) +
		"\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "go.sum"), rootSum, 0o644); err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 224, G: 64, B: 32, A: 255})
		}
	}
	f, err := os.Create(filepath.Join(tmp, "hero.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()

	src := `package main

import (
	"bytes"
	_ "embed"
	"image"
	_ "image/png"

	"github.com/hajimehoshi/ebiten/v2"
)

//chibiten:sprite pal=0 frame=16x16
//go:embed hero.png
var heroPNG []byte

type Game struct{ img *ebiten.Image }
func (g *Game) Update() error {
	if g.img == nil {
		raw, _, _ := image.Decode(bytes.NewReader(heroPNG))
		g.img = ebiten.NewImageFromImage(raw)
	}
	return nil
}
func (g *Game) Draw(screen *ebiten.Image) { screen.DrawImage(g.img, nil) }
func (g *Game) Layout(ow, oh int) (int, int) { return 320, 224 }

func main() { _ = ebiten.RunGame(&Game{}) }
`
	if err := os.WriteFile(filepath.Join(tmp, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	var out, errBuf bytes.Buffer
	if code := run([]string{"check", "-profile", "."}, &out, &errBuf); code != 0 {
		t.Fatalf("check -profile failed (%d): %s", code, errBuf.String())
	}
	profileOut := out.String()
	for _, want := range []string{
		"WRAM Profile:",
		"VRAM Profile:",
		"tiles (",
		"CRAM Profile:",
		"1 / 4 palettes",
		"ROM Profile:",
		"assets=",
		"SSF2=disabled",
	} {
		if !strings.Contains(profileOut, want) {
			t.Fatalf("ebiten check -profile missing %q:\n%s", want, profileOut)
		}
	}
}

func TestCLIBuildCommentDirectivesAndFlagOverrides(t *testing.T) {
	root := repoRoot(t)
	tmp := t.TempDir()
	goMod := "module clidirectives\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	src := `//chibiten:title "DIRECTIVE TITLE"
//chibiten:overseas_title "DIRECTIVE OVERSEAS"
//chibiten:copyright "(C)TEST2026.NOV"
//chibiten:serial "GM 99887766-01"
//chibiten:region JUE
//chibiten:sram 0x200001 0x203FFF
package main

func main() {}
`
	if err := os.WriteFile(filepath.Join(tmp, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	// 1. Build without -title / -sram flags -> directives populate ROM header.
	out1 := filepath.Join(tmp, "build", "dir.md")
	var out, errBuf bytes.Buffer
	if code := run([]string{"build", "-target=megadrive", "-o", out1, "."}, &out, &errBuf); code != 0 {
		t.Fatalf("build from directives failed (%d): %s", code, errBuf.String())
	}
	rb1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(rb1[0x110:0x120]), "(C)TEST2026.NOV") {
		t.Fatalf("copyright = %q, want (C)TEST2026.NOV", string(rb1[0x110:0x120]))
	}
	if !strings.HasPrefix(string(rb1[0x120:0x150]), "DIRECTIVE TITLE") {
		t.Fatalf("domestic title = %q, want DIRECTIVE TITLE", string(rb1[0x120:0x150]))
	}
	if !strings.HasPrefix(string(rb1[0x150:0x180]), "DIRECTIVE OVERSEAS") {
		t.Fatalf("overseas title = %q, want DIRECTIVE OVERSEAS", string(rb1[0x150:0x180]))
	}
	if !strings.HasPrefix(string(rb1[0x180:0x18E]), "GM 99887766-01") {
		t.Fatalf("serial = %q, want GM 99887766-01", string(rb1[0x180:0x18E]))
	}
	if !strings.HasPrefix(string(rb1[0x1F0:0x200]), "JUE") {
		t.Fatalf("region = %q, want JUE", string(rb1[0x1F0:0x200]))
	}
	if string(rb1[0x1B0:0x1B2]) != "RA" ||
		binary.BigEndian.Uint32(rb1[0x1B4:0x1B8]) != 0x00200001 ||
		binary.BigEndian.Uint32(rb1[0x1B8:0x1BC]) != 0x00203FFF {
		t.Fatalf("unexpected SRAM header from directive: % X", rb1[0x1B0:0x1BC])
	}
	if hdrSum := binary.BigEndian.Uint16(rb1[0x18E:0x190]); hdrSum != rom.ComputeChecksum(rb1) {
		t.Fatalf("ROM checksum mismatch")
	}

	// 2. Build with explicit -title and -sram=false -> CLI overrides directives.
	out2 := filepath.Join(tmp, "build", "override.md")
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"build", "-target=megadrive", "-title", "CLI OVERRIDE", "-sram=false", "-o", out2, "."}, &out, &errBuf); code != 0 {
		t.Fatalf("build with overrides failed (%d): %s", code, errBuf.String())
	}
	rb2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(rb2[0x120:0x150]), "CLI OVERRIDE") {
		t.Fatalf("domestic title = %q, want CLI OVERRIDE", string(rb2[0x120:0x150]))
	}
	if string(rb2[0x1B0:0x1BC]) != "            " {
		t.Fatalf("expected -sram=false to override directive, got % X", rb2[0x1B0:0x1BC])
	}
}
