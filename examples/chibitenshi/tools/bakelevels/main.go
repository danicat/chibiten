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
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
)

const apacheHeader = `// Copyright 2026 Daniela Petruzalek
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
`

type stageSummary struct {
	stageNum int
	name     string
	width    int
	stars    int
	food     int
	balls    int
	enemies  int
	gizmos   int
	tunnels  int
	romBytes int
	status   string
}

func main() {
	stageFlag := flag.Int("stage", 0, "stage number to bake (0 = all 5 stages, 1..5 = single stage)")
	outDir := flag.String("out", "examples/chibitenshi", "output directory for level_stageN.go")
	validateOnly := flag.Bool("validate-only", false, "run level build & validation checks without writing files")
	flag.Parse()

	if *stageFlag < 0 || *stageFlag > 5 {
		fmt.Fprintf(os.Stderr, "bakelevels: invalid -stage %d (want 0 or 1..5)\n", *stageFlag)
		os.Exit(1)
	}

	var indices []int
	if *stageFlag == 0 {
		indices = []int{0, 1, 2, 3, 4}
	} else {
		indices = []int{*stageFlag - 1}
	}

	var allErrors []string
	var summaries []stageSummary
	totalStars, totalFood, totalBalls := 0, 0, 0

	type pendingEmit struct {
		stageNum int
		spec     StageSpec
		built    *BuiltStage
	}
	var toEmit []pendingEmit

	for _, idx := range indices {
		stageNum := idx + 1
		fn := stageBuilders[idx]
		if fn == nil {
			allErrors = append(allErrors, fmt.Sprintf("stage %d: no stage builder registered (missing spec_stage%d.go)", stageNum, stageNum))
			summaries = append(summaries, stageSummary{stageNum: stageNum, name: "<UNREGISTERED>", status: "FAIL"})
			continue
		}

		spec := fn()
		built, err := Build(spec)
		if err != nil {
			allErrors = append(allErrors, fmt.Sprintf("stage %d: build error: %v", stageNum, err))
			summaries = append(summaries, stageSummary{stageNum: stageNum, name: spec.Name, width: spec.WidthTiles, status: "FAIL"})
			continue
		}

		stars, food := countTreats(spec.Treats)
		totalStars += stars
		totalFood += food
		totalBalls += len(spec.Balls)

		errs := ValidateStage(spec, built)
		status := "PASS"
		if len(errs) > 0 {
			status = fmt.Sprintf("FAIL(%d)", len(errs))
			allErrors = append(allErrors, errs...)
		} else {
			toEmit = append(toEmit, pendingEmit{stageNum: stageNum, spec: spec, built: built})
		}

		summaries = append(summaries, stageSummary{
			stageNum: stageNum,
			name:     spec.Name,
			width:    spec.WidthTiles,
			stars:    stars,
			food:     food,
			balls:    len(spec.Balls),
			enemies:  len(spec.Enemies),
			gizmos:   len(spec.Gizmos),
			tunnels:  len(spec.CatTunnels),
			romBytes: len(built.TilesROM) + len(built.AttrROM),
			status:   status,
		})
	}

	if *stageFlag == 0 {
		if totalStars != 130 {
			allErrors = append(allErrors, fmt.Sprintf("cross-stage total Star Treats = %d, want 130", totalStars))
		}
		if totalFood != 15 {
			allErrors = append(allErrors, fmt.Sprintf("cross-stage total Food Bowls = %d, want 15", totalFood))
		}
		if totalBalls != 40 {
			allErrors = append(allErrors, fmt.Sprintf("cross-stage total Paper Balls = %d, want 40", totalBalls))
		}
	}

	printSummary(summaries, *stageFlag == 0, totalStars, totalFood, totalBalls)

	if len(allErrors) > 0 {
		fmt.Fprintln(os.Stderr, "\nVALIDATION FAILED:")
		for _, e := range allErrors {
			fmt.Fprintf(os.Stderr, "  - %s\n", e)
		}
		os.Exit(1)
	}

	if *validateOnly {
		fmt.Println("Validation passed (--validate-only: no files written).")
		return
	}

	for _, item := range toEmit {
		src, err := emitStageGo(item.stageNum, item.spec, item.built)
		if err != nil {
			fmt.Fprintf(os.Stderr, "bakelevels: format stage %d failed: %v\n", item.stageNum, err)
			os.Exit(1)
		}
		outPath := filepath.Join(*outDir, fmt.Sprintf("level_stage%d.go", item.stageNum))
		if err := os.WriteFile(outPath, src, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "bakelevels: write %s failed: %v\n", outPath, err)
			os.Exit(1)
		}
		fmt.Printf("Wrote %s (%d bytes)\n", outPath, len(src))
	}
}

func countTreats(treats []TreatSpec) (stars, food int) {
	for _, t := range treats {
		if t.IsFood {
			food++
		} else {
			stars++
		}
	}
	return stars, food
}

func printSummary(rows []stageSummary, showTotals bool, totalStars, totalFood, totalBalls int) {
	fmt.Printf("%-5s %-24s %5s %5s %4s %5s %5s %6s %7s %8s %s\n",
		"STAGE", "NAME", "WIDTH", "STARS", "FOOD", "BALLS", "ENEM", "GIZMOS", "TUNNELS", "ROM_B", "STATUS")
	for _, r := range rows {
		fmt.Printf("%-5d %-24s %5d %5d %4d %5d %5d %6d %7d %8d %s\n",
			r.stageNum, r.name, r.width, r.stars, r.food, r.balls, r.enemies, r.gizmos, r.tunnels, r.romBytes, r.status)
	}
	if showTotals {
		fmt.Printf("TOTAL %-24s %5s %5d %4d %5d\n", "(All 5 Stages)", "", totalStars, totalFood, totalBalls)
	}
}

func emitStageGo(stageNum int, spec StageSpec, built *BuiltStage) ([]byte, error) {
	var buf bytes.Buffer

	bossSong := spec.BossSongConst
	if bossSong == "" {
		bossSong = "songNone"
	}
	bossConst := spec.BossConst
	if bossConst == "" {
		bossConst = "bossNone"
	}
	shrineUpgrade := spec.ShrineUpgrade
	if shrineUpgrade == "" {
		shrineUpgrade = "0"
	}
	stars, _ := countTreats(spec.Treats)

	buf.WriteString(apacheHeader)
	buf.WriteString("\n// Code generated by examples/chibitenshi/tools/bakelevels; DO NOT EDIT.\n\n")
	buf.WriteString("package main\n\n")
	buf.WriteString("import \"github.com/danicat/chibiten/tilemap\"\n\n")

	fmt.Fprintf(&buf, "// stage%dMap binds tilemap.Scroller and physics.Body.MoveAndCollide directly to\n", stageNum)
	fmt.Fprintf(&buf, "// ROM-resident Stage %d nametable and collision data with zero WRAM map storage.\n", stageNum)
	fmt.Fprintf(&buf, "//chibiten:rodata\n")
	fmt.Fprintf(&buf, "var stage%dMap = tilemap.Map{\n", stageNum)
	fmt.Fprintf(&buf, "\tWidthTiles:    %d,\n", spec.WidthTiles)
	fmt.Fprintf(&buf, "\tHeightTiles:   %d,\n", mapHeightTiles)
	fmt.Fprintf(&buf, "\tVisibleRows:   %d,\n", visibleRows)
	fmt.Fprintf(&buf, "\tTiles:         stage%dTilesROM,\n", stageNum)
	fmt.Fprintf(&buf, "\tAttr:          stage%dAttrROM,\n", stageNum)
	fmt.Fprintf(&buf, "\tAttrHighFirst: true,\n")
	fmt.Fprintf(&buf, "}\n\n")

	fmt.Fprintf(&buf, "//chibiten:rodata\n")
	fmt.Fprintf(&buf, "var stage%dDesc = stageDesc{\n", stageNum)
	fmt.Fprintf(&buf, "\tchimeName:   %q,\n", spec.ChimeName)
	fmt.Fprintf(&buf, "\tsongID:      %s,\n", spec.SongConst)
	fmt.Fprintf(&buf, "\tbossSongID:  %s,\n", bossSong)
	fmt.Fprintf(&buf, "\twidthTiles:  %d,\n", spec.WidthTiles)
	fmt.Fprintf(&buf, "\theightTiles: %d,\n", mapHeightTiles)
	fmt.Fprintf(&buf, "\tparallax: tilemap.ParallaxConfig{\n")
	fmt.Fprintf(&buf, "\t\tCount: %d,\n", len(spec.ParallaxBands))
	fmt.Fprintf(&buf, "\t\tBands: [tilemap.MaxParallaxBands]tilemap.ParallaxBand{\n")
	for _, band := range spec.ParallaxBands {
		buf.WriteString("\t\t\t{")
		fmt.Fprintf(&buf, "StartRow: %d, EndRow: %d", band.StartRow, band.EndRow)
		if band.UseCam {
			fmt.Fprintf(&buf, ", UseCam: true, CamShift: %d", band.CamShift)
		}
		if band.AutoRight {
			fmt.Fprintf(&buf, ", AutoRight: true, AutoShift: %d", band.AutoShift)
		}
		if band.AutoLeft {
			fmt.Fprintf(&buf, ", AutoLeft: true, AutoShift: %d", band.AutoShift)
		}
		if band.AutoMask != 0 {
			fmt.Fprintf(&buf, ", AutoMask: %d", band.AutoMask)
		}
		buf.WriteString("},\n")
	}
	fmt.Fprintf(&buf, "\t\t},\n")
	fmt.Fprintf(&buf, "\t},\n")

	fmt.Fprintf(&buf, "\tspawnX:           %d,\n", spec.SpawnX)
	fmt.Fprintf(&buf, "\tspawnY:           %d,\n", spec.SpawnY)
	fmt.Fprintf(&buf, "\tcheckpointX:      %d,\n", spec.CheckpointX)
	fmt.Fprintf(&buf, "\tcheckpointY:      %d,\n", spec.CheckpointY)
	fmt.Fprintf(&buf, "\tshoyuX:           %d,\n", spec.ShoyuX)
	fmt.Fprintf(&buf, "\tshoyuY:           %d,\n", spec.ShoyuY)
	fmt.Fprintf(&buf, "\tsophieX:          %d,\n", spec.SophieX)
	fmt.Fprintf(&buf, "\tsophieY:          %d,\n", spec.SophieY)
	fmt.Fprintf(&buf, "\tarenaLockCol:     %d,\n", spec.ArenaLockCol)
	fmt.Fprintf(&buf, "\tarenaStartCol:    %d,\n", spec.ArenaStartCol)
	fmt.Fprintf(&buf, "\tbossGateCol:      %d,\n", spec.BossGateCol)
	fmt.Fprintf(&buf, "\tshrineX:          %d,\n", spec.ShrineX)
	fmt.Fprintf(&buf, "\tshrineY:          %d,\n", spec.ShrineY)
	fmt.Fprintf(&buf, "\tshrineUpgrade:    %s,\n", shrineUpgrade)
	fmt.Fprintf(&buf, "\tbossKind:         %s,\n", bossConst)
	fmt.Fprintf(&buf, "\tclimaxBellsReq:   %d,\n", spec.ClimaxBellsReq)
	fmt.Fprintf(&buf, "\tchimeX:           %d,\n", spec.ChimeX)
	fmt.Fprintf(&buf, "\tchimeY:           %d,\n", spec.ChimeY)
	fmt.Fprintf(&buf, "\tdispenserX:       %d,\n", spec.DispenserX)
	fmt.Fprintf(&buf, "\tdispenserY:       %d,\n", spec.DispenserY)
	fmt.Fprintf(&buf, "\tstarQuota:        %d,\n", stars)

	fmt.Fprintf(&buf, "\ttreatCount: %d,\n", len(spec.Treats))
	fmt.Fprintf(&buf, "\ttreats: [maxTreats]starTreat{\n")
	for _, tr := range spec.Treats {
		fmt.Fprintf(&buf, "\t\t{x: %d, y: %d, isFood: %t},\n", tr.X, tr.Y, tr.IsFood)
	}
	fmt.Fprintf(&buf, "\t},\n")

	fmt.Fprintf(&buf, "\tballCount: %d,\n", len(spec.Balls))
	fmt.Fprintf(&buf, "\tballs: [maxBalls]paperBall{\n")
	for _, bl := range spec.Balls {
		fmt.Fprintf(&buf, "\t\t{x: %d, y: %d},\n", bl.X, bl.Y)
	}
	fmt.Fprintf(&buf, "\t},\n")

	fmt.Fprintf(&buf, "\tenemyCount: %d,\n", len(spec.Enemies))
	fmt.Fprintf(&buf, "\tenemies: [maxEnemies]enemySpawn{\n")
	for _, en := range spec.Enemies {
		fmt.Fprintf(&buf, "\t\t{kind: %s, x: %d, y: %d, patrolHalf: %d},\n", en.Kind, en.X, en.Y, en.PatrolHalf)
	}
	fmt.Fprintf(&buf, "\t},\n")

	fmt.Fprintf(&buf, "\tgizmoCount: %d,\n", len(spec.Gizmos))
	fmt.Fprintf(&buf, "\tgizmos: [maxGizmos]gizmoSpawn{\n")
	for _, gz := range spec.Gizmos {
		fmt.Fprintf(&buf, "\t\t{kind: %s, id: %d, mode: %d, x: %d, y: %d, rangePx: %d},\n",
			gz.Kind, gz.ID, gz.Mode, gz.X, gz.Y, gz.RangePx)
	}
	fmt.Fprintf(&buf, "\t},\n")
	fmt.Fprintf(&buf, "}\n\n")

	fmt.Fprintf(&buf, "// stage%dTilesROM stores %dx%d column-major big-endian VDP nametable words in ROM.\n",
		stageNum, spec.WidthTiles, mapHeightTiles)
	writeHexStringConst(&buf, fmt.Sprintf("stage%dTilesROM", stageNum), built.TilesROM)
	buf.WriteString("\n")

	fmt.Fprintf(&buf, "// stage%dAttrROM stores %dx%d column-major packed 4-bit collision nibbles (highFirst) in ROM.\n",
		stageNum, spec.WidthTiles, mapHeightTiles/2)
	writeHexStringConst(&buf, fmt.Sprintf("stage%dAttrROM", stageNum), built.AttrROM)

	return format.Source(buf.Bytes())
}

func writeHexStringConst(buf *bytes.Buffer, constName string, data []byte) {
	const bytesPerLine = 24
	fmt.Fprintf(buf, "const %s = \"\" +\n", constName)
	for off := 0; off < len(data); off += bytesPerLine {
		end := off + bytesPerLine
		if end > len(data) {
			end = len(data)
		}
		buf.WriteString("\t\"")
		for i := off; i < end; i++ {
			fmt.Fprintf(buf, "\\x%02x", data[i])
		}
		if end < len(data) {
			buf.WriteString("\" +\n")
		} else {
			buf.WriteString("\"\n")
		}
	}
}
