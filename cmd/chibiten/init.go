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
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func runInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outDir := fs.String("dir", "", "target directory (defaults to ./<name>)")
	chibitenPath := fs.String("chibiten-path", "", "optional local chibiten module path for go.mod replace directive")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	rest := fs.Args()
	if len(rest) != 1 {
		writeln(stderr, "chibiten init: expected project name (usage: chibiten init [-dir DIR] [-chibiten-path PATH] <name>)")
		return 1
	}
	name := strings.TrimSpace(rest[0])
	if name == "" || strings.ContainsAny(name, `/\ `) {
		writef(stderr, "chibiten init: invalid project name %q\n", name)
		return 1
	}

	targetDir := strings.TrimSpace(*outDir)
	if targetDir == "" {
		targetDir = name
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		writef(stderr, "chibiten init: create directory: %v\n", err)
		return 1
	}

	replacePath := strings.TrimSpace(*chibitenPath)
	if replacePath == "" {
		if wd, err := os.Getwd(); err == nil {
			if data, err := os.ReadFile(filepath.Join(wd, "go.mod")); err == nil && strings.Contains(string(data), "module github.com/danicat/chibiten\n") {
				replacePath = wd
			}
		}
	}

	title := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(name, "-", " "), "_", " "))
	if len(title) > 48 {
		title = title[:48]
	}

	var goMod strings.Builder
	fmt.Fprintf(&goMod, "module %s\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n", name)
	if replacePath != "" {
		abs, err := filepath.Abs(replacePath)
		if err == nil {
			replacePath = abs
		}
		fmt.Fprintf(&goMod, "\nreplace github.com/danicat/chibiten => %s\n", filepath.ToSlash(replacePath))
	}

	files := map[string]string{
		"go.mod":   goMod.String(),
		"main.go":  starterMainGo(title),
		"tiles.go": starterTilesGo,
	}
	for rel, content := range files {
		p := filepath.Join(targetDir, rel)
		if _, err := os.Stat(p); err == nil {
			writef(stderr, "chibiten init: refusing to overwrite existing file %s\n", p)
			return 1
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			writef(stderr, "chibiten init: write %s: %v\n", p, err)
			return 1
		}
	}

	writef(stdout, "Initialized Chibiten project %q in %s\n", name, targetDir)
	writef(stdout, "Next steps:\n  cd %s\n  chibiten check -profile .\n  chibiten build -o %s.md .\n", targetDir, name)
	return 0
}

func starterMainGo(title string) string {
	return fmt.Sprintf(`//chibiten:title "%s"
package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/input"
)

type Game struct {
	inited bool
	x, y   int16
	tick   uint16
}

var game = Game{x: 152, y: 104}

func (g *Game) Layout(outsideW, outsideH int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *Game) Step(scr *chibiten.Screen) error {
	if !g.inited {
		g.inited = true
		scr.BeginBulkLoad()
		scr.ConfigureMode(chibiten.Mode320x224, chibiten.PlaneSize64x32)
		scr.SetPaletteEntry(0, 0, chibiten.RGB(16, 24, 56))
		scr.SetPaletteEntry(0, 1, chibiten.RGB(48, 80, 160))
		scr.SetPaletteEntry(0, 2, chibiten.RGB(240, 224, 96))
		scr.SetPaletteEntry(0, 3, chibiten.RGB(255, 255, 255))
		scr.LoadTile(1, tileFloor)
		scr.LoadTile(2, tileHero)
		scr.ClearPlane(chibiten.PlaneA)
		scr.ClearPlane(chibiten.PlaneB)
		scr.MapFillRect(chibiten.PlaneA, scr.PackCell(1, 0, false, false, false), 0, 24, 40, 4, 0)
		scr.EndBulkLoad()
	}

	g.tick++
	if input.IsHeld(0, input.BtnLeft) && g.x > 8 {
		g.x -= 2
	}
	if input.IsHeld(0, input.BtnRight) && g.x < 304 {
		g.x += 2
	}
	if input.IsHeld(0, input.BtnUp) && g.y > 8 {
		g.y -= 2
	}
	if input.IsHeld(0, input.BtnDown) && g.y < 184 {
		g.y += 2
	}
	if input.JustPressed(0, input.BtnA) {
		audio.SetPSGTone(0, 160, 10)
	} else if input.JustReleased(0, input.BtnA) {
		audio.SilenceAll()
	}

	scr.ClearSprites()
	scr.AddSprite(g.x, g.y, 2, 1, 1, 0, false, false, true)
	scr.Commit()
	return nil
}

func main() {
	if err := chibiten.RunFrame(&game); err != nil {
		panic(err)
	}
}
`, title)
}

const starterTilesGo = `package main

var tileFloor = [32]byte{
	0x11, 0x11, 0x11, 0x11,
	0x13, 0x11, 0x11, 0x31,
	0x11, 0x11, 0x11, 0x11,
	0x11, 0x11, 0x11, 0x11,
	0x11, 0x11, 0x11, 0x11,
	0x11, 0x31, 0x13, 0x11,
	0x11, 0x11, 0x11, 0x11,
	0x11, 0x11, 0x11, 0x11,
}

var tileHero = [32]byte{
	0x00, 0x22, 0x22, 0x00,
	0x02, 0x23, 0x32, 0x20,
	0x22, 0x33, 0x33, 0x22,
	0x22, 0x22, 0x22, 0x22,
	0x22, 0x22, 0x22, 0x22,
	0x02, 0x22, 0x22, 0x20,
	0x00, 0x22, 0x22, 0x00,
	0x00, 0x02, 0x20, 0x00,
}
`
