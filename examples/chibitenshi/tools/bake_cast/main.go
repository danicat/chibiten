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
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

type bankSpec struct {
	constName  string
	labelPref  string
	rawFrames  []*bakeart.Canvas
	frames     []*bakeart.Canvas
	pieces     []bakeart.SpritePiece
	pal        [16][3]uint8
	wantBytes  int
	selOutOpts bakeart.SelOutOpts
	isPal2     bool
	grounded   bool
}

func mustSlice(spritesDir, filename string, cols, rows int, bank string, airborne, isPal2 bool) []slicedCell {
	cells, err := sliceSpriteSheet(sheetSpec{
		path:     filepath.Join(spritesDir, filename),
		cols:     cols,
		rows:     rows,
		bank:     bank,
		airborne: airborne,
		isPal2:   isPal2,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
		os.Exit(1)
	}
	return cells
}

func cloneFrames(src []*bakeart.Canvas) []*bakeart.Canvas {
	out := make([]*bakeart.Canvas, len(src))
	for i, c := range src {
		out[i] = c.Clone()
	}
	return out
}

func main() {
	artPath := flag.String("art", "examples/chibitenshi/art.go", "path to examples/chibitenshi/art.go")
	spritesDir := flag.String("sprites", "examples/chibitenshi/assets/sprites", "directory containing character sprite PNG sheets")
	gridsDir := flag.String("grids", "examples/chibitenshi/tools/bake_cast/grids", "directory containing stage1_grass_top.txt")
	qaPath := flag.String("qa", "build/qa/cast_qa.png", "output path for 4x checkerboard QA contact sheet")
	zoomPath := flag.String("zoom", "build/qa/cast_zoom.png", "output path for 6x zoomed close-up QA sheet")
	auditPath := flag.String("audit", "build/qa/cast_consistency_audit.png", "output path for 4x cross-bank scale & flutter consistency audit strip")
	qaOnly := flag.Bool("qa-only", false, "render QA sheets and run audits without writing art.go")
	dumpFrame := flag.String("dump", "", "optional bank:frame (e.g. 'GIRL IDLE:0') to dump ASCII canvas")
	flag.Parse()

	// 1. Slice & uniformly downsample all 40 Paprika Cat-Girl frames (48x48, Pal 1).
	girlIdleCells := mustSlice(*spritesDir, "paprika/girl/idle.png", 4, 2, "GIRL IDLE", false, false)
	girlRunCells := mustSlice(*spritesDir, "paprika/girl/run.png", 4, 2, "GIRL RUN", false, false)
	girlJumpCells := mustSlice(*spritesDir, "paprika/girl/jump.png", 4, 2, "GIRL JUMP", true, false)
	girlAtkCells := mustSlice(*spritesDir, "paprika/girl/attack.png", 3, 2, "GIRL ATK", false, false)
	girlHappyCells := mustSlice(*spritesDir, "paprika/girl/happy.png", 4, 1, "GIRL HPY", true, false)
	woahHurtCells := mustSlice(*spritesDir, "paprika/girl/woah_hurt.png", 3, 2, "GIRL WOAH", false, false)
	for i := 4; i < 6; i++ {
		woahHurtCells[i].bank = "GIRL HURT"
		woahHurtCells[i].frameIdx = i - 4
	}

	// Normalize all 7 Cat-Girl banks to canonical standing GIRL IDLE chibi head & body scale (~45px tall inside 48x48).
	girlRefH := avgCellHeight(girlIdleCells, []int{0, 1, 2, 3, 4, 5, 6, 7})
	for i := range girlRunCells {
		girlRunCells[i].sheetScale = 1.03
	}
	for i := range girlAtkCells {
		girlAtkCells[i].sheetScale = 1.06
	}
	normalizeSheetScale(girlHappyCells, []int{0, 3}, girlRefH*1.05)

	// Normalize horizontal/arched jump & flutter-glide frames to match GIRL IDLE head scale
	// (calibrating from F0 launch height so horizontal flying poses keep identical head proportions)
	// and lock F2..F7 (glide transition + flutter-glide loop) to ONE exact sub-pixel face anchor for 0px head jitter!
	normalizeSheetScale(girlJumpCells, []int{0}, girlRefH*0.95)
	const (
		girlFlyFaceDstX = 30.0
		girlFlyFaceDstY = 19.0
	)
	for i := 0; i < len(girlJumpCells); i++ {
		if cx, cy, ok := measureCellFaceCentroid(girlJumpCells[i]); ok {
			girlJumpCells[i].useEyeAnchor = true
			girlJumpCells[i].anchorSrcX = cx
			girlJumpCells[i].anchorSrcY = cy
			girlJumpCells[i].anchorDstX = girlFlyFaceDstX
			switch i {
			case 0:
				girlJumpCells[i].anchorDstY = 19.0 // launch
			case 1:
				girlJumpCells[i].anchorDstY = 17.0 // rising apex (2px lift)
			default:
				// F2..F3 horizontal glide transition & F4..F7 flutter-glide loop: locked to identical head (cx, cy)!
				girlJumpCells[i].anchorDstY = girlFlyFaceDstY
			}
		}
	}

	girlCells := make([]slicedCell, 0, 40)
	girlCells = append(girlCells, girlIdleCells...)
	girlCells = append(girlCells, girlRunCells...)
	girlCells = append(girlCells, girlJumpCells...)
	girlCells = append(girlCells, girlAtkCells...)
	girlCells = append(girlCells, girlHappyCells...)
	girlCells = append(girlCells, woahHurtCells...)

	// Compute shared uniform scale from standing idle/run/attack/woah height (~44-46px tall inside 48x48).
	girlTargetScale := 45.0 / girlRefH
	girlRawAll, girlScale := downsampleFormUniform(girlCells, 48, 48, bakeart.Pal1Paprika, downsampleOpts{
		eyeColors:   []uint8{8, 9},
		isPal2:      false,
		targetScale: girlTargetScale,
	})
	cgIdleRaw := girlRawAll[0:8]
	cgRunRaw := girlRawAll[8:16]
	cgJumpRaw := girlRawAll[16:24]
	cgAttackRaw := girlRawAll[24:30]
	cgHappyRaw := girlRawAll[30:34]
	cgWoahRaw := girlRawAll[34:38]
	cgHurtRaw := girlRawAll[38:40]

	// 2. Slice & uniformly downsample all 50 Paprika Pure Cat frames (56x48, Pal 1).
	catIdleCells := mustSlice(*spritesDir, "paprika/cat/idle.png", 4, 2, "CAT IDLE", false, false)
	catRunCells := mustSlice(*spritesDir, "paprika/cat/run.png", 4, 2, "CAT RUN", false, false)
	catJumpCells := mustSlice(*spritesDir, "paprika/cat/jump.png", 3, 2, "CAT JUMP", true, false)
	catAtkCells := mustSlice(*spritesDir, "paprika/cat/attack.png", 3, 2, "CAT ATK", false, false)
	catCarryIdleCells := mustSlice(*spritesDir, "paprika/cat/carry_idle.png", 4, 2, "CARRY IDL", false, false)
	catCarryRunCells := mustSlice(*spritesDir, "paprika/cat/carry_run.png", 4, 2, "CARRY RUN", false, false)
	catCarryJumpCells := mustSlice(*spritesDir, "paprika/cat/carry_jump.png", 3, 2, "CARRY JMP", true, false)

	// Lock ALL 7 Pure Cat banks to CAT RUN's cute sleek kitten scale (~32-36px tall, matching Shoyu & Sophie).
	// Base catTargetScale preserves CAT RUN's exact beloved kitten dimensions; every other Pure Cat sheet is
	// calibrated to match CAT RUN's head height (~13-15px) and torso scale with zero idle/carry/jump/attack pop.
	catIdleRefH := avgCellHeight(catIdleCells, []int{0, 1, 2, 3, 4, 5, 6, 7})
	const catIdleKittenMult = 34.0 / 45.0
	for i := range catIdleCells {
		catIdleCells[i].sheetScale = catIdleKittenMult
	}
	normalizeSheetScale(catCarryIdleCells, []int{0, 1, 2, 3, 4, 5, 6, 7}, catIdleRefH*catIdleKittenMult*0.94)
	for i := range catRunCells {
		catRunCells[i].sheetScale = 1.0
	}
	for i := range catCarryRunCells {
		catCarryRunCells[i].sheetScale = (1536.0 / 1728.0) * 1.05
	}
	for i := range catJumpCells {
		catJumpCells[i].sheetScale = (1536.0 / 1548.0) * 0.79
	}
	normalizeSheetScale(catAtkCells, []int{0, 1, 2, 3, 4, 5}, catIdleRefH*catIdleKittenMult)
	for i := range catCarryJumpCells {
		catCarryJumpCells[i].sheetScale = 0.72
	}

	catCells := make([]slicedCell, 0, 50)
	catCells = append(catCells, catIdleCells...)
	catCells = append(catCells, catRunCells...)
	catCells = append(catCells, catJumpCells...)
	catCells = append(catCells, catAtkCells...)
	catCells = append(catCells, catCarryIdleCells...)
	catCells = append(catCells, catCarryRunCells...)
	catCells = append(catCells, catCarryJumpCells...)

	catTargetScale := 45.0 / catIdleRefH
	catRawAll, catScale := downsampleFormUniform(catCells, 56, 48, bakeart.Pal1Paprika, downsampleOpts{
		eyeColors:   []uint8{8, 9},
		isPal2:      false,
		targetScale: catTargetScale,
	})
	pcIdleRaw := catRawAll[0:8]
	pcRunRaw := catRawAll[8:16]
	pcJumpRaw := catRawAll[16:22]
	pcAttackRaw := catRawAll[22:28]
	pcCarryIdleRaw := catRawAll[28:36]
	pcCarryRunRaw := catRawAll[36:44]
	pcCarryJumpRaw := catRawAll[44:50]

	// 3. Slice & uniformly downsample all 16 companion frames (Shoyu & Sophie, 40x32, Pal 2).
	shoyuCells := mustSlice(*spritesDir, "companions/shoyu.png", 4, 2, "SHOYU", false, true)
	shoyuRaw, shoyuScale := downsampleFormUniform(shoyuCells, 40, 32, bakeart.Pal2Universal, downsampleOpts{
		eyeColors: []uint8{6, 7},
		isPal2:    true,
	})

	sophieCells := mustSlice(*spritesDir, "companions/sophie.png", 4, 2, "SOPHIE", false, true)
	// Harmonize Sophie's 4-frame walk cycle (F2..F5) height (~29-31px) to match Shoyu and Pure Cat kitten scale.
	for i := 2; i <= 5; i++ {
		sophieCells[i].sheetScale = 1.09
	}
	sophieRaw, sophieScale := downsampleFormUniform(sophieCells, 40, 32, bakeart.Pal2Universal, downsampleOpts{
		eyeColors: []uint8{12, 13},
		isPal2:    true,
	})

	fmt.Printf("Shared Uniform Scales: Girl=%.5f (48x48) | Cat=%.5f (56x48) | Shoyu=%.5f (40x32) | Sophie=%.5f (40x32)\n\n",
		girlScale, catScale, shoyuScale, sophieScale)

	// 4. Validate the Stage 1 organic meadow grass top row grid (128x8 = 16 tiles, tiles 321..336).
	grassPath := filepath.Join(*gridsDir, "stage1_grass_top.txt")
	grassFrames, err := loadASCIIGridBank(grassPath, 1, meadowTopRowTiles*8, 8)
	if err != nil {
		fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
		os.Exit(1)
	}
	grassCanvas := grassFrames[0]

	strictOpts := bakeart.SelOutOpts{InkIdx: 1, MaxBlackExtPct: 35}

	banks := []bankSpec{
		{"paprikaGirlIdleData", "GIRL IDLE", cgIdleRaw, cloneFrames(cgIdleRaw), bakeart.PiecesCatGirl48x48, bakeart.Pal1Paprika, 8 * 1152, strictOpts, false, true},
		{"paprikaGirlRunData", "GIRL RUN", cgRunRaw, cloneFrames(cgRunRaw), bakeart.PiecesCatGirl48x48, bakeart.Pal1Paprika, 8 * 1152, strictOpts, false, true},
		{"paprikaGirlJumpData", "GIRL JUMP", cgJumpRaw, cloneFrames(cgJumpRaw), bakeart.PiecesCatGirl48x48, bakeart.Pal1Paprika, 8 * 1152, strictOpts, false, false},
		{"paprikaGirlAttackData", "GIRL ATK", cgAttackRaw, cloneFrames(cgAttackRaw), bakeart.PiecesCatGirl48x48, bakeart.Pal1Paprika, 6 * 1152, strictOpts, false, true},
		{"paprikaGirlHappyData", "GIRL HPY", cgHappyRaw, cloneFrames(cgHappyRaw), bakeart.PiecesCatGirl48x48, bakeart.Pal1Paprika, 4 * 1152, strictOpts, false, false},
		{"paprikaGirlWoahData", "GIRL WOAH", cgWoahRaw, cloneFrames(cgWoahRaw), bakeart.PiecesCatGirl48x48, bakeart.Pal1Paprika, 4 * 1152, strictOpts, false, true},
		{"paprikaGirlHurtData", "GIRL HURT", cgHurtRaw, cloneFrames(cgHurtRaw), bakeart.PiecesCatGirl48x48, bakeart.Pal1Paprika, 2 * 1152, strictOpts, false, true},
		{"paprikaCatIdleData", "CAT IDLE", pcIdleRaw, cloneFrames(pcIdleRaw), bakeart.PiecesPureCat56x48, bakeart.Pal1Paprika, 8 * 1344, strictOpts, false, true},
		{"paprikaCatRunData", "CAT RUN", pcRunRaw, cloneFrames(pcRunRaw), bakeart.PiecesPureCat56x48, bakeart.Pal1Paprika, 8 * 1344, strictOpts, false, true},
		{"paprikaCatJumpData", "CAT JUMP", pcJumpRaw, cloneFrames(pcJumpRaw), bakeart.PiecesPureCat56x48, bakeart.Pal1Paprika, 6 * 1344, strictOpts, false, false},
		{"paprikaCatAttackData", "CAT ATK", pcAttackRaw, cloneFrames(pcAttackRaw), bakeart.PiecesPureCat56x48, bakeart.Pal1Paprika, 6 * 1344, strictOpts, false, true},
		{"paprikaCatCarryIdleData", "CARRY IDL", pcCarryIdleRaw, cloneFrames(pcCarryIdleRaw), bakeart.PiecesPureCat56x48, bakeart.Pal1Paprika, 8 * 1344, strictOpts, false, true},
		{"paprikaCatCarryRunData", "CARRY RUN", pcCarryRunRaw, cloneFrames(pcCarryRunRaw), bakeart.PiecesPureCat56x48, bakeart.Pal1Paprika, 8 * 1344, strictOpts, false, true},
		{"paprikaCatCarryJumpData", "CARRY JMP", pcCarryJumpRaw, cloneFrames(pcCarryJumpRaw), bakeart.PiecesPureCat56x48, bakeart.Pal1Paprika, 6 * 1344, strictOpts, false, false},
		{"shoyuFrameData", "SHOYU", shoyuRaw, cloneFrames(shoyuRaw), bakeart.PiecesCompanion40x32, bakeart.Pal2Universal, 8 * 640, strictOpts, true, true},
		{"sophieFrameData", "SOPHIE", sophieRaw, cloneFrames(sophieRaw), bakeart.PiecesCompanion40x32, bakeart.Pal2Universal, 8 * 640, strictOpts, true, true},
	}

	encoded := make(map[string][]byte, len(banks))
	summaries := make([]bankAuditSummary, 0, len(banks))
	totalFrames := 0
	totalBytes := 0
	maxBlackPct := 0
	minOpaqueKeep := 100.0
	minCanvasKeep := 100.0
	var failures []string

	for bi := range banks {
		b := &banks[bi]
		var buf []byte
		bankMinOpaque := 100.0
		bankSumOpaque := 0.0
		bankMinCanvas := 100.0
		bankMaxExtB := 0
		bankMinExtB := 100
		bankMetrics := make([]frameScaleMetrics, len(b.frames))

		for fIdx, c := range b.frames {
			totalFrames++
			applySurgicalRetouch(c, b.labelPref, fIdx, b.isPal2, b.grounded)
			bankMetrics[fIdx] = measureFrameMetrics(c, b.labelPref)
			pres := computePreservation(b.rawFrames[fIdx], c)
			if pres.opaqueKeepPct < bankMinOpaque {
				bankMinOpaque = pres.opaqueKeepPct
			}
			if pres.canvasKeepPct < bankMinCanvas {
				bankMinCanvas = pres.canvasKeepPct
			}
			bankSumOpaque += pres.opaqueKeepPct
			if pres.opaqueKeepPct < minOpaqueKeep {
				minOpaqueKeep = pres.opaqueKeepPct
			}
			if pres.canvasKeepPct < minCanvasKeep {
				minCanvasKeep = pres.canvasKeepPct
			}

			aud := bakeart.AuditSpriteV2(c, b.selOutOpts)
			if aud.SelOut.BlackExteriorPct > maxBlackPct {
				maxBlackPct = aud.SelOut.BlackExteriorPct
			}
			if aud.SelOut.BlackExteriorPct > bankMaxExtB {
				bankMaxExtB = aud.SelOut.BlackExteriorPct
			}
			if aud.SelOut.BlackExteriorPct < bankMinExtB {
				bankMinExtB = aud.SelOut.BlackExteriorPct
			}
			status := "OK"
			if !aud.Pass {
				status = "FAIL"
				failures = append(failures, fmt.Sprintf("%s F%d: %s", b.labelPref, fIdx, strings.Join(aud.Reasons, "; ")))
			}
			if pres.opaqueKeepPct < 92.0 {
				failures = append(failures, fmt.Sprintf("%s F%d: opaque preservation %.1f%% < 92.0%% (%d px changed)",
					b.labelPref, fIdx, pres.opaqueKeepPct, pres.changedPx))
			}

			if *dumpFrame == fmt.Sprintf("%s:%d", b.labelPref, fIdx) {
				dumpASCII(fmt.Sprintf("%s F%d", b.labelPref, fIdx), c)
			}

			fmt.Printf("%-10s F%d | %2dx%2d | H:%d S:%d Y:%2d | ExtB:%2d%% D:%d | Keep:%5.1f%%(opq) %5.1f%%(all) Δ:%2dpx | %s\n",
				b.labelPref, fIdx, c.W, c.H,
				aud.Hygiene.InteriorHoleCount, aud.Hygiene.StrayPixelCount, aud.Hygiene.MaxY,
				aud.SelOut.BlackExteriorPct, aud.SelOut.ExtBlackDoubleCount,
				pres.opaqueKeepPct, pres.canvasKeepPct, pres.changedPx, status)

			frameBytes := bakeart.EncodeMultiSprite(c, b.pieces)
			dec := bakeart.DecodeMultiSprite(frameBytes, c.W, c.H, b.pieces)
			if !bytes.Equal(dec.Pix, c.Pix) {
				failures = append(failures, fmt.Sprintf("%s F%d: 4bpp multi-sprite round-trip mismatch", b.labelPref, fIdx))
			}
			buf = append(buf, frameBytes...)
		}
		fmt.Printf("  ==> %-10s SUMMARY | ExtB:%2d%%..%2d%% | OpqKeep min:%5.1f%% avg:%5.1f%% | CanvasKeep min:%5.1f%%\n",
			b.labelPref, bankMinExtB, bankMaxExtB, bankMinOpaque, bankSumOpaque/float64(len(b.frames)), bankMinCanvas)
		summaries = append(summaries, bankAuditSummary{
			bankName:      b.labelPref,
			minExtB:       bankMinExtB,
			maxExtB:       bankMaxExtB,
			minOpaqueKeep: bankMinOpaque,
			avgOpaqueKeep: bankSumOpaque / float64(len(b.frames)),
			minCanvasKeep: bankMinCanvas,
			metrics:       bankMetrics,
		})

		if len(buf) != b.wantBytes {
			failures = append(failures, fmt.Sprintf("%s: encoded %d bytes, want %d bytes", b.constName, len(buf), b.wantBytes))
		}
		encoded[b.constName] = buf
		totalBytes += len(buf)
	}

	makeCell := func(label string, c *bakeart.Canvas, pal [16][3]uint8) bakeart.QACell {
		return bakeart.QACell{
			Label:        label,
			Canvas:       c,
			Pal:          pal,
			ShowBaseline: true,
			ShowSelOut:   true,
			SelOutOpts:   strictOpts,
		}
	}

	makeRow := func(prefix string, frames []*bakeart.Canvas, pal [16][3]uint8) []bakeart.QACell {
		row := make([]bakeart.QACell, len(frames))
		for i, f := range frames {
			row[i] = makeCell(fmt.Sprintf("%s F%d", prefix, i), f, pal)
		}
		return row
	}

	woahHurtRow := make([]bakeart.QACell, 0, 6)
	for i, f := range banks[5].frames {
		woahHurtRow = append(woahHurtRow, makeCell(fmt.Sprintf("GIRL WOAH F%d", i), f, bakeart.Pal1Paprika))
	}
	for i, f := range banks[6].frames {
		woahHurtRow = append(woahHurtRow, makeCell(fmt.Sprintf("GIRL HURT F%d", i), f, bakeart.Pal1Paprika))
	}

	rows := [][]bakeart.QACell{
		makeRow("GIRL IDLE", banks[0].frames, bakeart.Pal1Paprika),
		makeRow("GIRL RUN", banks[1].frames, bakeart.Pal1Paprika),
		makeRow("GIRL JUMP", banks[2].frames, bakeart.Pal1Paprika),
		makeRow("GIRL ATK", banks[3].frames, bakeart.Pal1Paprika),
		makeRow("GIRL HAPPY", banks[4].frames, bakeart.Pal1Paprika),
		woahHurtRow,
		makeRow("CAT IDLE", banks[7].frames, bakeart.Pal1Paprika),
		makeRow("CAT RUN", banks[8].frames, bakeart.Pal1Paprika),
		makeRow("CAT JUMP", banks[9].frames, bakeart.Pal1Paprika),
		makeRow("CAT ATK", banks[10].frames, bakeart.Pal1Paprika),
		makeRow("CARRY IDL", banks[11].frames, bakeart.Pal1Paprika),
		makeRow("CARRY RUN", banks[12].frames, bakeart.Pal1Paprika),
		makeRow("CARRY JMP", banks[13].frames, bakeart.Pal1Paprika),
		makeRow("SHOYU", banks[14].frames, bakeart.Pal2Universal),
		makeRow("SOPHIE", banks[15].frames, bakeart.Pal2Universal),
	}

	if *qaPath != "" {
		sheet := bakeart.RenderSpriteContactSheet("CHIBI TENSHI V6 REAL ANIME CAST QA (106 FRAMES - 4X CHECKERBOARD + SEL-OUT)", rows, 4)
		if err := bakeart.SavePNG(*qaPath, sheet); err != nil {
			fmt.Fprintf(os.Stderr, "error saving QA PNG: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("\nSaved QA contact sheet: %s (%dx%d)\n", *qaPath, sheet.Bounds().Dx(), sheet.Bounds().Dy())
	}

	if *zoomPath != "" {
		zoomRows := [][]bakeart.QACell{
			makeRow("GIRL IDLE", banks[0].frames[:4], bakeart.Pal1Paprika),
			makeRow("GIRL IDLE", banks[0].frames[4:8], bakeart.Pal1Paprika),
			makeRow("GIRL JUMP", banks[2].frames[4:8], bakeart.Pal1Paprika),
			makeRow("CAT IDLE", banks[7].frames[:4], bakeart.Pal1Paprika),
			makeRow("CAT RUN", banks[8].frames[:4], bakeart.Pal1Paprika),
			makeRow("CARRY IDL", banks[11].frames[:4], bakeart.Pal1Paprika),
			makeRow("SHOYU", banks[14].frames[:4], bakeart.Pal2Universal),
			makeRow("SOPHIE", banks[15].frames[:4], bakeart.Pal2Universal),
		}
		// Fix frame labels for second halves (F4..F7)
		for i := 0; i < 4; i++ {
			zoomRows[1][i].Label = fmt.Sprintf("GIRL IDLE F%d", i+4)
			zoomRows[2][i].Label = fmt.Sprintf("GIRL FLY F%d", i+4)
		}
		zoomImg := bakeart.RenderSpriteContactSheet("CHIBI TENSHI V6 6X CLOSE-UP QA (EYES / EARS / FLUTTER / KITTEN SCALE)", zoomRows, 6)
		if err := bakeart.SavePNG(*zoomPath, zoomImg); err != nil {
			fmt.Fprintf(os.Stderr, "error saving zoom QA PNG: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Saved 6x zoom sheet: %s (%dx%d)\n", *zoomPath, zoomImg.Bounds().Dx(), zoomImg.Bounds().Dy())
	}

	if *auditPath != "" {
		auditImg := renderConsistencyAuditSheet(banks, grassCanvas)
		if err := bakeart.SavePNG(*auditPath, auditImg); err != nil {
			fmt.Fprintf(os.Stderr, "error saving consistency audit PNG: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Saved scale consistency audit strip: %s (%dx%d)\n", *auditPath, auditImg.Bounds().Dx(), auditImg.Bounds().Dy())
	}

	printBankScaleTable(summaries)

	fmt.Printf("Audit summary: %d frames, %d total ROM bytes (%d tiles), max ExtBlack=%d%%, min OpqKeep=%.1f%%, min CanvasKeep=%.1f%%\n",
		totalFrames, totalBytes, totalBytes/32, maxBlackPct, minOpaqueKeep, minCanvasKeep)

	if len(failures) > 0 {
		fmt.Fprintf(os.Stderr, "\nAUDIT FAILED (%d issue(s)):\n", len(failures))
		for _, f := range failures {
			fmt.Fprintf(os.Stderr, "  - %s\n", f)
		}
		os.Exit(1)
	}

	if *qaOnly {
		return
	}

	if err := writeUpdatedArtGo(*artPath, grassPath, banks, encoded); err != nil {
		fmt.Fprintf(os.Stderr, "error updating %s: %v\n", *artPath, err)
		os.Exit(1)
	}
	fmt.Printf("Successfully updated %s (106 real anime v6 cast frames + Stage 1 grass top tiles 321..336 patched!)\n", *artPath)
}

func dumpASCII(title string, c *bakeart.Canvas) {
	fmt.Printf("\n=== %s (%dx%d) ===\n", title, c.W, c.H)
	fmt.Print("    ")
	for x := 0; x < c.W; x++ {
		fmt.Printf("%d", (x/10)%10)
	}
	fmt.Println()
	fmt.Print("    ")
	for x := 0; x < c.W; x++ {
		fmt.Printf("%d", x%10)
	}
	fmt.Println()
	for y := 0; y < c.H; y++ {
		fmt.Printf("%2d: ", y)
		for x := 0; x < c.W; x++ {
			v := c.Get(x, y)
			if v == 0 {
				fmt.Print(".")
			} else {
				fmt.Printf("%X", v)
			}
		}
		fmt.Println()
	}
	fmt.Println()
}

func extractVerbatimBlock(src, startMarker, endMarker, label string) (string, error) {
	sIdx := strings.Index(src, startMarker)
	if sIdx < 0 {
		return "", fmt.Errorf("could not find start marker for %s: %q", label, startMarker)
	}
	var raw string
	if endMarker == "" {
		raw = src[sIdx:]
	} else {
		eIdx := strings.Index(src[sIdx:], endMarker)
		if eIdx < 0 {
			return "", fmt.Errorf("could not find end marker for %s: %q", label, endMarker)
		}
		raw = src[sIdx : sIdx+eIdx]
	}
	block := strings.TrimSpace(raw)
	if block == "" {
		return "", fmt.Errorf("extracted empty block for %s", label)
	}
	return block, nil
}

func writeUpdatedArtGo(artPath, grassPath string, banks []bankSpec, encoded map[string][]byte) error {
	rawBytes, err := os.ReadFile(artPath)
	if err != nil {
		return fmt.Errorf("read existing %s: %w", artPath, err)
	}
	orig := string(rawBytes)

	// Extract static Stage 1 world art: bgPanoramaMap, titleLogoMap, artStaticTiles, waterAnimData.
	staticWorld, err := extractVerbatimBlock(orig, "//chibiten:rodata\nvar bgPanoramaMap = [20][32]uint16{", "const paprikaGirlIdleData =", "static world art")
	if err != nil {
		return err
	}
	for _, sym := range []string{"var bgPanoramaMap", "var titleLogoMap", "const artStaticTiles", "const waterAnimData"} {
		if !strings.Contains(staticWorld, sym) {
			return fmt.Errorf("static world block missing required symbol %q", sym)
		}
	}

	// Patch Stage 1 meadow grass top row (tiles 321..336 = 512 bytes at offset 10240) from stage1_grass_top.txt.
	staticWorld, err = patchMeadowGrassTopRow(staticWorld, grassPath)
	if err != nil {
		return fmt.Errorf("patch Stage 1 meadow grass top row: %w", err)
	}

	// Extract palettes verbatim: artPal0..artPal3 (to EOF).
	staticPals, err := extractVerbatimBlock(orig, "//chibiten:rodata\nvar artPal0 = [16][3]uint8{", "", "palettes")
	if err != nil {
		return err
	}
	for _, sym := range []string{"var artPal0", "var artPal1", "var artPal2", "var artPal3"} {
		if !strings.Contains(staticPals, sym) {
			return fmt.Errorf("palette block missing required symbol %q", sym)
		}
	}

	var sb strings.Builder
	sb.WriteString(bakeart.ApacheHeader)
	sb.WriteString(`
// Code generated by examples/chibitenshi/tools/bake_cast; DO NOT EDIT.

package main

// Chibi Tenshi v6 16-bit Mega Drive art assets: bright daytime sky & meadow
// multi-plane parallax world plus dynamic VBlank-DMA multi-sprite real anime
// cast (106 frames across 16 ROM banks: 48x48 Cat-Girl with 0px-locked horizontal
// flutter glide loop, 56x48 Pure Cat unified to cute kitten scale with dedicated
// paper-ball carry & claw scratch banks, and 40x32 Shoyu & Sophie) downsampled
// from 2K cel-shaded anime sheets with surgical pixel retouches.

// Action selectors for Paprika (Cat-Girl and Pure Cat forms).
const (
	actIdle   uint8 = 0
	actRun    uint8 = 1
	actJump   uint8 = 2
	actHappy  uint8 = 3
	actWoah   uint8 = 4
	actAttack uint8 = 5
	actHurt   uint8 = 6
)

// Companion animation frame indices (0..1=idle/blink, 2..5=4-frame walk, 6..7=happy).
const (
	compIdle  uint8 = 0
	compIdle1 uint8 = 1
	compWalk0 uint8 = 2
	compHappy uint8 = 6
)

// Sprite dimensions in pixels.
const (
	catGirlW, catGirlH = 48, 48 // 6x6 = 36 tiles = 1152 B/frame (4 HW sprites: 4x4, 2x4, 4x2, 2x2)
	pureCatW, pureCatH = 56, 48 // 7x6 = 42 tiles = 1344 B/frame (4 HW sprites: 4x4, 3x4, 4x2, 3x2)
	companionW         = 40
	companionH         = 32
)

const (
	tileEmpty             uint16 = 0    // transparent
	tileWaterBase         uint16 = 309  // Pal 0 4x3 staggered animated flowing river (4 frames via QueueTileDMA)
	tileMeadowBase        uint16 = 321  // Pal 3 16x6 lush hand-crafted grass, earth & stonework
	tileBridgeBase        uint16 = 417  // Pal 3 2x2 sunlit wooden garden bridge
	tileLedgeBase         uint16 = 421  // Pal 3 3x2 elevated grassy garden ledge
	tileFlowersBase       uint16 = 427  // Pal 3 2x1 blooming wildflowers
	tileBushBase          uint16 = 429  // Pal 3 2x2 lush leafy garden bush
	tileFenceBase         uint16 = 433  // Pal 3 2x1 white wooden picket fence
	tileShrineBase        uint16 = 435  // Pal 3 4x4 sunlit garden gazebo shrine
	tileHudBarTop         uint16 = 451  // Pal 3 pastel periwinkle HUD top fill
	tileHudBarBot         uint16 = 452  // Pal 3 pastel periwinkle HUD bottom border
	tileHeart             uint16 = 453  // Pal 2 transparent glossy outlined heart sprite
	tileHudHeart          uint16 = 454  // Pal 2 pastel-backed HUD heart
	tileHudStar           uint16 = 455  // Pal 2 pastel-backed HUD star
	tileSparkle0          uint16 = 457  // Pal 2 8x8 sparkle 0
	tileSparkle1          uint16 = 458  // Pal 2 8x8 sparkle 1
	tileFeather0          uint16 = 459  // Pal 2 8x8 angel feather 0
	tileFeather1          uint16 = 460  // Pal 2 8x8 angel feather 1
	tileFontBase          uint16 = 461  // Pal 3 outlined font ASCII 32..90
	tileHudFontBase       uint16 = 520  // Pal 3 pastel-bg HUD font ASCII 32..90
	tileFoodBowl0         uint16 = 680  // Pal 2 16x16 food bowl 0
	tileFoodBowl1         uint16 = 684  // Pal 2 16x16 food bowl 1
	tilePaperBall0        uint16 = 688  // Pal 2 16x16 paper ball 0
	tilePaperBall1        uint16 = 692  // Pal 2 16x16 paper ball 1
	tileStarTreat0        uint16 = 696  // Pal 2 16x16 star treat 0
	tileStarTreat1        uint16 = 700  // Pal 2 16x16 star treat 1
	tileTransformSparkle0 uint16 = 704  // Pal 2 16x16 transform sparkle 0
	tileTransformSparkle1 uint16 = 708  // Pal 2 16x16 transform sparkle 1
	tileSlotShoyu         uint16 = 761  // Pal 2 dynamic 20-tile DMA slot (40x32 Shoyu)
	tileSlotSophie        uint16 = 781  // Pal 2 dynamic 20-tile DMA slot (40x32 Sophie)
	tileSlotPaprika       uint16 = 1336 // Pal 1 dynamic 42-tile DMA slot (1336..1377: 48x48 girl [36t] or 56x48 cat [42t])
)

`)
	sb.WriteString(staticWorld)
	sb.WriteString("\n\n")

	for _, b := range banks {
		sb.WriteString(bakeart.FormatGoStringConst(b.constName, encoded[b.constName]))
		sb.WriteString("\n")
	}

	sb.WriteString(staticPals)
	sb.WriteString("\n")

	return bakeart.WriteFormattedGo(artPath, []byte(sb.String()))
}
