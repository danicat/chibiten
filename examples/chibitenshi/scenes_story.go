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
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/scene"
	"github.com/danicat/chibiten/ui"
)

//chibiten:rodata
var hopArc12 = [13]int16{0, -2, -3, -5, -5, -6, -6, -6, -5, -5, -3, -2, 0}

//chibiten:rodata
var stageClearBanners = [numStages]string{
	"STAGE 1 CLEAR!",
	"STAGE 2 CLEAR!",
	"STAGE 3 CLEAR!",
	"STAGE 4 CLEAR!",
	"STAGE 5 CLEAR!",
}

//chibiten:rodata
var maxValForWidth = [7]uint32{0, 9, 99, 999, 9999, 99999, 999999}

// ---------------------------------------------------------------------------
// Unified Cutscene & Boss Banter Dialogue Engine

func (g *chibiTenshiGame) initCutsceneBox() {
	box := getCutsceneBox(g.cutscene.cutID, g.cutscene.boxIdx)
	g.cutscene.charIdx = 0
	g.cutscene.drawnChars = 0
	g.cutscene.totalChars = uint16(len(box.line1) + len(box.line2) + len(box.line3))
	g.cutscene.typeDelay = 2
	g.cutscene.waitAdvance = g.cutscene.totalChars == 0
	g.cutscene.hopTimer = 12
	g.cutscene.boxDrawn = false
	g.cutscene.prevBoxIdx = g.cutscene.boxIdx
}

func (g *chibiTenshiGame) startCutscene(cutID, nextMode uint8) {
	g.cutscene = cutsceneState{
		active:   true,
		inStage:  false,
		cutID:    cutID,
		nextMode: nextMode,
		boxIdx:   0,
		boxCount: getCutsceneBoxCount(cutID),
		debounce: 6,
		hopTimer: 12,
	}
	g.initCutsceneBox()
	director.Go(modeCutscene, scene.FadeOut(2))
}

func (g *chibiTenshiGame) startInStageDialogue(cutID uint8, isNpc bool, lockIn uint8) {
	g.cutscene = cutsceneState{
		active:       true,
		inStage:      true,
		isNpc:        isNpc,
		cutID:        cutID,
		nextMode:     modePlay,
		boxIdx:       0,
		boxCount:     getCutsceneBoxCount(cutID),
		lockIn:       lockIn,
		hopTimer:     12,
		boxDrawn:     false,
		restorePlane: false,
	}
	g.initCutsceneBox()
}

func (g *chibiTenshiGame) startBossBanter(cutID uint8) {
	lock := uint8(6)
	if cutID == cutS5Phase3 {
		lock = 15
	}
	g.startInStageDialogue(cutID, false, lock)
}

func (g *chibiTenshiGame) startNpcDialogue(cutID uint8) {
	g.startInStageDialogue(cutID, true, 6)
}

func cutsceneCharAt(box cutsceneBox, idx uint16) byte {
	n1 := uint16(len(box.line1))
	if idx < n1 {
		return box.line1[idx]
	}
	idx -= n1
	n2 := uint16(len(box.line2))
	if idx < n2 {
		return box.line2[idx]
	}
	idx -= n2
	if idx < uint16(len(box.line3)) {
		return box.line3[idx]
	}
	return ' '
}

// stepCutsceneLogic advances typewriter cadence, voice blips, fast-complete,
// advance, and Start skip. Returns true when the cutscene finishes or is skipped.
func (g *chibiTenshiGame) stepCutsceneLogic() bool {
	if !g.cutscene.active {
		return true
	}
	if g.cutscene.hopTimer > 0 {
		g.cutscene.hopTimer--
	}
	if g.cutscene.lockIn > 0 {
		g.cutscene.lockIn--
	}
	if g.cutscene.debounce > 0 {
		g.cutscene.debounce--
	}

	if g.cutscene.lockIn == 0 && g.cutscene.debounce == 0 && input.JustPressed(0, input.BtnStart) {
		playSFX(sfxTextBlip)
		return true
	}

	actionPressed := g.cutscene.lockIn == 0 && g.cutscene.debounce == 0 &&
		(input.JustPressed(0, input.BtnA) ||
			input.JustPressed(0, input.BtnB) ||
			input.JustPressed(0, input.BtnC))

	if !g.cutscene.waitAdvance {
		if actionPressed {
			g.cutscene.charIdx = g.cutscene.totalChars
			g.cutscene.waitAdvance = true
			g.cutscene.debounce = 6
			return false
		}
		if g.cutscene.typeDelay > 0 {
			g.cutscene.typeDelay--
		}
		if g.cutscene.typeDelay == 0 && g.cutscene.charIdx < g.cutscene.totalChars {
			box := getCutsceneBox(g.cutscene.cutID, g.cutscene.boxIdx)
			ch := cutsceneCharAt(box, g.cutscene.charIdx)
			g.cutscene.charIdx++

			delay := uint8(2)
			if ch == ' ' {
				delay = 1
			} else {
				if ch == ',' {
					delay += 4
				} else if ch == '.' {
					// Shorten ellipsis dots to +4f each while keeping single periods at +8f.
					isEllipsis := false
					if g.cutscene.charIdx < g.cutscene.totalChars && cutsceneCharAt(box, g.cutscene.charIdx) == '.' {
						isEllipsis = true
					} else if g.cutscene.charIdx >= 2 && cutsceneCharAt(box, g.cutscene.charIdx-2) == '.' {
						isEllipsis = true
					}
					if isEllipsis {
						delay += 4
					} else {
						delay += 8
					}
				} else if ch == '!' || ch == '?' {
					delay += 8
				}
				if (g.cutscene.charIdx & 3) == 1 {
					playSFX(sfxTextBlip)
				}
			}
			g.cutscene.typeDelay = delay
			if g.cutscene.charIdx >= g.cutscene.totalChars {
				g.cutscene.waitAdvance = true
			}
		}
		return false
	}

	if actionPressed {
		playSFX(sfxTextBlip)
		g.cutscene.boxIdx++
		if g.cutscene.boxIdx >= g.cutscene.boxCount {
			return true
		}
		g.initCutsceneBox()
		g.cutscene.debounce = 6
	}
	return false
}

// updateBossBanter runs active in-stage boss banter or NPC dialogue and returns
// true while gameplay should remain paused for the dialogue overlay.
func (g *chibiTenshiGame) updateBossBanter() bool {
	if !g.cutscene.active || !g.cutscene.inStage {
		return false
	}
	if g.stepCutsceneLogic() {
		g.cutscene.active = false
		g.cutscene.restorePlane = true
		if !g.cutscene.isNpc {
			g.startBossFightAfterBanter()
		}
	}
	return true
}

func (g *chibiTenshiGame) drawDialogueBoxFrame(scr *chibiten.Screen, baseCol uint8, box cutsceneBox) {
	// Top border (Row 19, Cols 1..38)
	scr.SetTile(chibiten.PlaneA, (baseCol+1)&63, 19, tileDlgBoxTL, 3, false, false, true)
	for c := uint8(2); c <= 37; c++ {
		scr.SetTile(chibiten.PlaneA, (baseCol+c)&63, 19, tileDlgBoxTL+1, 3, false, false, true)
	}
	scr.SetTile(chibiten.PlaneA, (baseCol+38)&63, 19, tileDlgBoxTL+2, 3, false, false, true)

	// Speaker nameplate on Row 19 Cols 4..22
	spk := getSpeakerName(box.speaker)
	if len(spk) > 0 {
		col := baseCol + 4
		scr.SetTile(chibiten.PlaneA, col&63, 19, g.hudFont.Tile(' '), 3, false, false, true)
		col++
		for i := 0; i < len(spk) && i < 17; i++ {
			scr.SetTile(chibiten.PlaneA, col&63, 19, g.hudFont.Tile(spk[i]), 3, false, false, true)
			col++
		}
		scr.SetTile(chibiten.PlaneA, col&63, 19, g.hudFont.Tile(' '), 3, false, false, true)
	}

	// Interior fill (Rows 20..24, Cols 1..38)
	for r := uint8(20); r <= 24; r++ {
		scr.SetTile(chibiten.PlaneA, (baseCol+1)&63, r, tileDlgBoxTL+3, 3, false, false, true)
		for c := uint8(2); c <= 37; c++ {
			scr.SetTile(chibiten.PlaneA, (baseCol+c)&63, r, tileHudBarTop, 3, false, false, true)
		}
		scr.SetTile(chibiten.PlaneA, (baseCol+38)&63, r, tileDlgBoxTL+4, 3, false, false, true)
	}

	// Bottom border (Row 25, Cols 1..38)
	scr.SetTile(chibiten.PlaneA, (baseCol+1)&63, 25, tileDlgBoxTL+5, 3, false, false, true)
	for c := uint8(2); c <= 37; c++ {
		scr.SetTile(chibiten.PlaneA, (baseCol+c)&63, 25, tileDlgBoxTL+6, 3, false, false, true)
	}
	scr.SetTile(chibiten.PlaneA, (baseCol+38)&63, 25, tileDlgBoxTL+7, 3, false, false, true)
}

func (g *chibiTenshiGame) drawDialogueChar(scr *chibiten.Screen, baseCol uint8, box cutsceneBox, idx uint16) {
	n1 := uint16(len(box.line1))
	if idx < n1 {
		col := (baseCol + 3 + uint8(idx)) & 63
		scr.SetTile(chibiten.PlaneA, col, 21, g.hudFont.Tile(box.line1[idx]), 3, false, false, true)
		return
	}
	idx -= n1
	n2 := uint16(len(box.line2))
	if idx < n2 {
		col := (baseCol + 3 + uint8(idx)) & 63
		scr.SetTile(chibiten.PlaneA, col, 22, g.hudFont.Tile(box.line2[idx]), 3, false, false, true)
		return
	}
	idx -= n2
	if idx < uint16(len(box.line3)) {
		col := (baseCol + 3 + uint8(idx)) & 63
		scr.SetTile(chibiten.PlaneA, col, 23, g.hudFont.Tile(box.line3[idx]), 3, false, false, true)
	}
}

func (g *chibiTenshiGame) drawDialogueOverlayAt(scr *chibiten.Screen, baseCol uint8) {
	box := getCutsceneBox(g.cutscene.cutID, g.cutscene.boxIdx)
	if !g.cutscene.boxDrawn || g.cutscene.prevBoxIdx != g.cutscene.boxIdx {
		g.drawDialogueBoxFrame(scr, baseCol, box)
		g.cutscene.boxDrawn = true
		g.cutscene.prevBoxIdx = g.cutscene.boxIdx
		g.cutscene.drawnChars = 0
	}
	for g.cutscene.drawnChars < g.cutscene.charIdx {
		g.drawDialogueChar(scr, baseCol, box, g.cutscene.drawnChars)
		g.cutscene.drawnChars++
	}
	caretCol := (baseCol + 36) & 63
	if g.cutscene.waitAdvance && (g.frame&16) == 0 {
		scr.SetTile(chibiten.PlaneA, caretCol, 24, tileDlgArrow, 2, false, false, true)
	} else {
		scr.SetTile(chibiten.PlaneA, caretCol, 24, tileHudBarTop, 3, false, false, true)
	}
}

// drawBossBanterOverlay renders the in-stage dialogue box on Plane A or restores
// Rows 19..25 directly from ROM tilemap data in a single VBlank upon closing.
func (g *chibiTenshiGame) drawBossBanterOverlay(scr *chibiten.Screen) {
	baseCol := max(g.camX>>3, 0)
	if g.cutscene.restorePlane {
		m := g.activeStageMap()
		if m != nil && !m.IsChunked && m.HeightTiles == 32 {
			// Restore only the 38 columns dirtied by the dialogue box (baseCol+1..baseCol+38)
			// using direct shift indexing and batched MapHLine calls (zero 68000 multiplies).
			startX := baseCol + 1
			maxCols := int16(m.WidthTiles)
			tiles := m.Tiles
			col0 := uint16(startX & 63)
			firstLen := uint16(38)
			if col0+firstLen > 64 {
				firstLen = 64 - col0
			}
			secondLen := uint16(38) - firstLen
			for r := uint16(19); r <= 25; r++ {
				rowOff := int(r) << 1
				for c := range uint16(38) {
					tx := startX + int16(c)
					if tx >= 0 && tx < maxCols {
						off := (int(tx) << 6) | rowOff
						skyRowBuf[c] = (uint16(tiles[off]) << 8) | uint16(tiles[off+1])
					} else {
						skyRowBuf[c] = 0
					}
				}
				scr.MapHLine(chibiten.PlaneA, skyRowBuf[:firstLen], col0, r, firstLen)
				if secondLen > 0 {
					scr.MapHLine(chibiten.PlaneA, skyRowBuf[firstLen:38], 0, r, secondLen)
				}
			}
		} else if m != nil {
			for r := uint8(19); r <= 25; r++ {
				for c := int16(1); c <= 38; c++ {
					tx := baseCol + c
					scr.SetTileCell(chibiten.PlaneA, uint8(tx&63), r, chibiten.TileCellFromRaw(m.TileAt(tx, int16(r))))
				}
			}
		}
		g.cutscene.restorePlane = false
		return
	}
	if !g.cutscene.active || !g.cutscene.inStage {
		return
	}
	g.drawDialogueOverlayAt(scr, uint8(baseCol&63))
}

// ---------------------------------------------------------------------------
// Standalone Scenic Cutscene Mode

func (g *chibiTenshiGame) enterCutscene(scr *chibiten.Screen) {
	if !g.cutscene.active || g.cutscene.boxCount == 0 {
		g.cutscene.active = true
		g.cutscene.inStage = false
		g.cutscene.boxIdx = 0
		g.cutscene.boxCount = getCutsceneBoxCount(g.cutscene.cutID)
		g.initCutsceneBox()
	}

	biome := getCutsceneBiome(g.cutscene.cutID)
	g.loadStageAssets(scr, biome)
	g.buildBiomeSky(scr, biome)

	// Pre-seed boss VRAM slot during bulk load so cutscenes never flash stale/blank tiles.
	switch g.cutscene.cutID {
	case cutIntro:
		seedBossVRAM(scr, bossCountNemu, 0)
	case cutS3Clear:
		seedBossVRAM(scr, bossTicktock, 12)
	case cutEnding, cutSecret100:
		seedBossVRAM(scr, bossCountNemu, 15)
	}

	desc := getStageDesc(biome)
	g.scroller.StartRow = 0
	g.scroller.RowsPerFrame = 0
	g.scroller.Reset(scr, 0, 0, 0, desc.parallax)
	scr.HideWindow()
	scr.SetScroll(chibiten.PlaneA, 0, 0)

	// Top letterbox header bar (Rows 0..2)
	topCell := chibiten.MakeTileCell(tileHudBarTop, 3, false, false, true).Raw()
	botCell := chibiten.MakeTileCell(tileHudBarBot, 3, false, false, true).Raw()
	scr.MapFillRect(chibiten.PlaneA, topCell, 0, 0, 40, 2, 0)
	scr.MapFillRect(chibiten.PlaneA, botCell, 0, 2, 40, 1, 0)
	g.centerHudText(scr, chibiten.PlaneA, 1, getCutsceneHeader(g.cutscene.cutID))

	// Ground / cloud stage floor strip on Row 18
	for c := range uint8(40) {
		scr.SetTile(chibiten.PlaneA, c, 18, tileMeadowBase+uint16(c&15), 3, false, false, false)
	}

	// Bottom letterbox hint bar (Rows 26..27)
	scr.MapFillRect(chibiten.PlaneA, topCell, 0, 26, 40, 1, 0)
	scr.MapFillRect(chibiten.PlaneA, botCell, 0, 27, 40, 1, 0)
	g.centerHudText(scr, chibiten.PlaneA, 26, "A:NEXT   START:SKIP")

	if g.cutscene.cutID == cutSecret100 {
		g.centerText(scr, 6, "ALL STAR TREATS COLLECTED!")
	}

	// Pre-draw the 9-slice dialogue box on Rows 19..25
	box := getCutsceneBox(g.cutscene.cutID, g.cutscene.boxIdx)
	g.drawDialogueBoxFrame(scr, 0, box)
	g.cutscene.boxDrawn = true
	g.cutscene.prevBoxIdx = g.cutscene.boxIdx
	g.cutscene.drawnChars = 0

	g.paprikaDrawAct = actIdle
	g.paprikaDrawIdx = 0

	if g.cutscene.cutID == cutEnding || g.cutscene.cutID == cutSecret100 {
		playSong(songEnding)
	} else {
		playSong(songCutscene)
	}
}

func (g *chibiTenshiGame) updateCutscene() {
	g.modeTimer++
	g.updateParticles()

	if (g.modeTimer & 15) == 0 {
		switch g.cutscene.cutID {
		case cutEnding, cutSecret100:
			px := int16(72 + ((g.modeTimer * 29) & 175))
			kind := partSparkle
			if (g.modeTimer & 32) != 0 {
				kind = partHeart
			}
			g.spawnParticle(px, 120, 0, -1, 44, kind)
		case cutS1Clear, cutS2Clear, cutS3Clear, cutS4Clear:
			px := int16(148 + ((g.modeTimer >> 2) & 23))
			g.spawnParticle(px, 68, 0, -1, 32, partSparkle)
		}
	}

	if director.Transitioning() {
		return
	}
	if g.stepCutsceneLogic() {
		g.cutscene.active = false
		switch g.cutscene.cutID {
		case cutIntro:
			g.stageIdx = 0
			g.checkpointReached = false
			director.Go(modePlay, scene.FadeOut(2))
		case cutS1Clear, cutS2Clear, cutS3Clear, cutS4Clear:
			g.stageIdx = g.nextStageIdx
			g.checkpointReached = false
			director.Go(modePlay, scene.FadeOut(2))
		case cutEnding:
			director.Go(modeCredits, scene.FadeOut(2))
		case cutSecret100:
			director.Go(modeTitle, scene.FadeOut(2))
		default:
			director.Go(g.cutscene.nextMode, scene.FadeOut(2))
		}
	}
}

func (g *chibiTenshiGame) drawCutscene(scr *chibiten.Screen) {
	g.scroller.Sync(scr, nil, g.frame)
	g.drawDialogueOverlayAt(scr, 0)
	g.drawParticles(scr)

	box := getCutsceneBox(g.cutscene.cutID, g.cutscene.boxIdx)
	hopY := int16(0)
	if g.cutscene.hopTimer <= 12 {
		hopY = hopArc12[g.cutscene.hopTimer]
	}

	bob := bobTable[(g.frame>>3)&7]
	propFrame := uint8(g.frame >> 4)

	// Floating Star Chimes, 100% Crown, and Ending Picnic Props
	switch g.cutscene.cutID {
	case cutEnding:
		// All 5 glowing Star Chimes arched above the Aether Sanctuary lawn
		scr.AddSprite(72, 60+bob, tileStarChime, 2, 2, 2, false, false, true)
		scr.AddSprite(112, 52-bob, tileStarChime, 2, 2, 2, false, false, true)
		scr.AddSprite(152, 48+bob, tileStarChime, 2, 2, 2, false, false, true)
		scr.AddSprite(192, 52-bob, tileStarChime, 2, 2, 2, false, false, true)
		scr.AddSprite(232, 60+bob, tileStarChime, 2, 2, 2, false, false, true)
		// Picnic props cleanly spaced between Sophie and Count Nemu:
		// Sophie -> Paper Ball -> Food Bowl -> Star Treat -> Count Nemu.
		drawPaperBall(scr, 158, 130, uint8(g.frame>>3), true)
		drawFoodBowl(scr, 178, 128, propFrame, true)
		drawStarTreat(scr, 198, 126+(bob>>1), propFrame, true)
	case cutSecret100:
		scr.AddSprite(152, 68+bob, tileCrown100, 2, 2, 2, false, false, true)
		scr.AddSprite(112, 72-bob, tileStarChime, 2, 2, 2, false, false, true)
		scr.AddSprite(192, 72-bob, tileStarChime, 2, 2, 2, false, false, true)
		drawStarTreat(scr, 174, 128+(bob>>1), propFrame, true)
	case cutIntro:
		if g.cutscene.boxIdx == 0 {
			scr.AddSprite(72, 60+bob, tileStarChime, 2, 2, 2, false, false, true)
			scr.AddSprite(112, 52-bob, tileStarChime, 2, 2, 2, false, false, true)
			scr.AddSprite(152, 48+bob, tileStarChime, 2, 2, 2, false, false, true)
			scr.AddSprite(192, 52-bob, tileStarChime, 2, 2, 2, false, false, true)
			scr.AddSprite(232, 60+bob, tileStarChime, 2, 2, 2, false, false, true)
			drawPaperBall(scr, 168, 130, uint8(g.frame>>3), true)
		} else if g.cutscene.boxIdx == 1 {
			scr.AddSprite(200, 62+bob, tileStarChime, 2, 2, 2, false, false, true)
			scr.AddSprite(264, 62-bob, tileStarChime, 2, 2, 2, false, false, true)
		} else {
			scr.AddSprite(152, 56+bob, tileStarChime, 2, 2, 2, false, false, true)
		}
	default:
		scr.AddSprite(152, 56+bob, tileStarChime, 2, 2, 2, false, false, true)
	}

	// Paprika at X=96, Y=145 (stagger DMA updates to even frames)
	py := int16(145)
	wantAct := actIdle
	wantIdx := uint8((g.frame >> 3) & 7)
	if box.speaker == speakerPaprika {
		py += hopY
		if g.cutscene.hopTimer > 0 {
			wantAct = actJump
			if g.cutscene.hopTimer > 8 {
				wantIdx = 0
			} else {
				wantIdx = 1
			}
		} else {
			wantAct = actHappy
			wantIdx = uint8((g.frame >> 3) & 3)
		}
	}
	if (g.frame & 1) == 0 {
		g.paprikaDrawAct = wantAct
		g.paprikaDrawIdx = wantIdx
	}
	drawPaprika(scr, formCatGirl, 96, py, g.paprikaDrawAct, g.paprikaDrawIdx, false, false)

	// Shoyu (X=48, Y=145) & Sophie (X=140, Y=145)
	showCompanions := true
	shoyuX := int16(48)
	sophieX := int16(140)
	if g.cutscene.cutID == cutIntro && g.cutscene.boxIdx == 3 {
		showCompanions = false
	} else if g.cutscene.cutID == cutIntro && g.cutscene.boxIdx == 2 {
		shoyuX = 32
		sophieX = 70
	}
	if showCompanions {
		sy := int16(145 - companionH)
		sFrame := compIdle
		if box.speaker == speakerShoyu {
			sy += hopY
			sFrame = compHappy + uint8((g.frame>>3)&1)
		} else if (g.frame & 127) >= 112 {
			sFrame = compIdle1
		}
		drawShoyu(scr, shoyuX-companionW/2, sy, sFrame, false, true)

		soy := int16(145 - companionH)
		soFrame := compIdle
		if box.speaker == speakerSophie {
			soy += hopY
			soFrame = compHappy + uint8((g.frame>>3)&1)
		} else if (g.frame & 127) >= 112 {
			soFrame = compIdle1
		}
		drawSophie(scr, sophieX-companionW/2, soy, soFrame, false, true)
	}

	// Boss / Count Nemu at X=248, Y=144 when relevant (DMA staggered on odd frames)
	bossKind := bossNone
	bossW := int16(64)
	bossH := int16(56)
	bossFrame := uint8((g.frame >> 4) & 3)
	bossHop := int16(0)

	switch g.cutscene.cutID {
	case cutIntro:
		if g.cutscene.boxIdx == 1 || g.cutscene.boxIdx == 2 {
			bossKind = bossCountNemu
			if box.speaker == speakerNemu {
				bossHop = hopY
				bossFrame = 4 + uint8((g.frame>>3)&1)
			}
		}
	case cutS3Clear:
		bossKind = bossTicktock
		bossW = 48
		bossH = 48
		bossFrame = 12 + uint8((g.frame>>4)&1)
		if box.speaker == speakerTicktock {
			bossHop = hopY
		}
	case cutEnding:
		bossKind = bossCountNemu
		bossFrame = 15
		if box.speaker == speakerNemu {
			bossHop = hopY
			if g.cutscene.boxIdx == 2 {
				bossFrame = 8 + uint8((g.frame>>4)&1)
			}
		}
	case cutSecret100:
		bossKind = bossCountNemu
		bossFrame = 15
		if box.speaker == speakerNemu {
			bossHop = hopY
		}
	}

	if bossKind != bossNone {
		allowDMA := ((g.frame&1) == 1 || g.modeTimer <= 2) && scr.PendingDMABytes() == 0
		bx := int16(248) - (bossW >> 1)
		by := int16(144) - bossH + bossHop
		drawBossSprite(scr, bossKind, bx, by, bossFrame, true, allowDMA, true)
	}

	g.tickBiomeWaterAnim(scr, getCutsceneBiome(g.cutscene.cutID))
}

// ---------------------------------------------------------------------------
// Stage Clear Tally Screen

// drawUintNoDiv prints an unsigned integer onto PlaneA with zero 68000 division instructions.
func drawUintNoDiv(scr *chibiten.Screen, f *ui.Font, x, y uint8, val uint32, width uint8, zeroPad bool) {
	if width == 0 {
		width = 1
	}
	if width > 6 {
		width = 6
	}
	limit := maxValForWidth[width]
	if val > limit {
		val = limit
	}
	var digits [6]byte
	var d5, d4, d3, d2, d1 uint8
	for val >= 100000 {
		val -= 100000
		d5++
	}
	for val >= 10000 {
		val -= 10000
		d4++
	}
	for val >= 1000 {
		val -= 1000
		d3++
	}
	for val >= 100 {
		val -= 100
		d2++
	}
	for val >= 10 {
		val -= 10
		d1++
	}
	digits[0] = '0' + d5
	digits[1] = '0' + d4
	digits[2] = '0' + d3
	digits[3] = '0' + d2
	digits[4] = '0' + d1
	digits[5] = '0' + byte(val)

	start := 6 - int(width)
	padChar := byte(' ')
	if zeroPad {
		padChar = '0'
	}
	seenNonZero := false
	for i := range int(width) {
		ch := digits[start+i]
		if ch != '0' || i == int(width)-1 {
			seenNonZero = true
		}
		if !seenNonZero {
			ch = padChar
		}
		scr.SetTile(chibiten.PlaneA, (x+uint8(i))&63, y&31, f.Tile(ch), f.Pal, false, false, f.Prio)
	}
}

func (g *chibiTenshiGame) enterStageClear(scr *chibiten.Screen) {
	st := g.stageIdx
	if st >= numStages {
		st = 0
	}
	g.loadStageAssets(scr, st)
	g.buildBiomeSky(scr, st)

	desc := getStageDesc(st)
	g.scroller.StartRow = 0
	g.scroller.RowsPerFrame = 0
	g.scroller.Reset(scr, 0, 0, 0, desc.parallax)
	scr.HideWindow()
	scr.SetScroll(chibiten.PlaneA, 0, 0)
	g.stageClearPromptShown = false

	// Meadow / stage ground at Row 18 + pastel tally panel on Rows 20..27
	buildMeadowStage(scr, 18)

	// Centered stage clear header & restored Star Chime banner
	g.centerText(scr, 3, stageClearBanners[st])
	chimeLen := len(desc.chimeName) + 10 // len(" RESTORED!") == 10
	chimeCol := uint8(0)
	if chimeLen < 40 {
		chimeCol = uint8((40 - chimeLen) >> 1)
	}
	g.font.DrawText(scr, chibiten.PlaneA, chimeCol, 5, desc.chimeName)
	g.font.DrawText(scr, chibiten.PlaneA, chimeCol+uint8(len(desc.chimeName)), 5, " RESTORED!")

	// Tally breakdown on the pastel panel (Rows 20..24)
	g.hudFont.DrawText(scr, chibiten.PlaneA, 14, 20, "STARS: ")
	drawUintNoDiv(scr, &g.hudFont, 21, 20, uint32(g.stageStars), 2, true)
	g.hudFont.DrawText(scr, chibiten.PlaneA, 23, 20, "/")
	drawUintNoDiv(scr, &g.hudFont, 24, 20, uint32(desc.starQuota), 2, true)

	g.hudFont.DrawText(scr, chibiten.PlaneA, 11, 21, "HEART BONUS: ")
	drawUintNoDiv(scr, &g.hudFont, 24, 21, uint32(g.clearHeartBonus), 4, false)

	g.hudFont.DrawText(scr, chibiten.PlaneA, 11, 22, "STAR BONUS:  ")
	drawUintNoDiv(scr, &g.hudFont, 24, 22, uint32(g.clearStarBonus), 4, false)

	g.hudFont.DrawText(scr, chibiten.PlaneA, 11, 23, "TOTAL SCORE: ")
	drawUintNoDiv(scr, &g.hudFont, 24, 23, g.score, 6, true)

	if g.stageClearedAllStars {
		g.centerHudText(scr, chibiten.PlaneA, 24, "ALL STARS! PERFECT!")
	}

	playSong(songStageClear)
}

func (g *chibiTenshiGame) updateStageClear() {
	g.modeTimer++
	g.updateParticles()

	if (g.modeTimer & 15) == 0 {
		hx := int16(48 + ((g.modeTimer * 37) & 223))
		g.spawnParticle(hx, 140, 0, -1, 56, partHeart)
	}

	if g.modeTimer > 90 && !director.Transitioning() &&
		(input.JustPressed(0, input.BtnA) || input.JustPressed(0, input.BtnStart)) {
		playSFX(sfxStart)
		switch g.stageIdx {
		case 0:
			g.nextStageIdx = 1
			g.startCutscene(cutS1Clear, modePlay)
		case 1:
			g.nextStageIdx = 2
			g.startCutscene(cutS2Clear, modePlay)
		case 2:
			g.nextStageIdx = 3
			g.startCutscene(cutS3Clear, modePlay)
		case 3:
			g.nextStageIdx = 4
			g.startCutscene(cutS4Clear, modePlay)
		default:
			director.Go(modeEnding, scene.FadeOut(2))
		}
	}
}

func (g *chibiTenshiGame) drawStageClear(scr *chibiten.Screen) {
	g.scroller.Sync(scr, nil, g.frame)

	if g.modeTimer > 90 {
		wantShow := (g.frame & 32) == 0
		if wantShow != g.stageClearPromptShown {
			g.stageClearPromptShown = wantShow
			if wantShow {
				g.centerHudText(scr, chibiten.PlaneA, 26, "PRESS A OR START TO CONTINUE")
			} else {
				g.centerHudText(scr, chibiten.PlaneA, 26, "                            ")
			}
		}
	}

	g.drawParticles(scr)

	bob := bobTable[(g.frame>>2)&7]
	// Bobbing Star Chime reward above Paprika
	scr.AddSprite(152, 64+bob, tileStarChime, 2, 2, 2, false, false, true)
	scr.AddSprite(118, 92-bob, tileHeart, 1, 1, 2, false, false, true)
	scr.AddSprite(194, 92+bob, tileHeart, 1, 1, 2, false, false, true)

	// Celebratory Paprika + Shoyu + Sophie on the Row 18 meadow
	act := actHappy
	animIdx := uint8((g.frame >> 3) & 3)
	if g.form == formPureCat {
		act = actIdle
		animIdx = uint8((g.frame >> 3) & 7)
	}
	drawPaprika(scr, g.form, 160, 145, act, animIdx, false, false)
	cheerFrame := compHappy + uint8((g.frame>>3)&1)
	drawSophie(scr, 96-companionW/2, 145-companionH, cheerFrame, false, true)
	drawShoyu(scr, 224-companionW/2, 145-companionH, cheerFrame, true, true)

	g.tickBiomeWaterAnim(scr, g.stageIdx)
}

// ---------------------------------------------------------------------------
// Game Over Screen (Cozy Catnap Continue)

func (g *chibiTenshiGame) enterGameOver(scr *chibiten.Screen) {
	// Warm twilight Lantern Cloud Harbor sky (Stage 3, index 2)
	g.loadStageAssets(scr, 2)
	g.buildBiomeSky(scr, 2)

	desc := getStageDesc(2)
	g.scroller.StartRow = 0
	g.scroller.RowsPerFrame = 0
	g.scroller.Reset(scr, 0, 0, 0, desc.parallax)
	scr.HideWindow()
	scr.SetScroll(chibiten.PlaneA, 0, 0)

	g.gameOverCursor = 0
	g.gameOverPrevCursor = 0xFF
	g.gameOverPromptShown = true
	g.gameOverZzzTimer = 15

	// Header over calm dark twilight sky (Row 2).
	g.centerText(scr, 2, "NAPTIME? NOT YET!")

	// Grounded twilight harbor pier deck at Row 12 (y=96) with flanking pier railings/lanterns.
	for c := uint8(0); c < 40; c++ {
		scr.SetTile(chibiten.PlaneA, c, 12, tileMeadowBase+uint16(c&15), 3, false, false, false)
	}
	for c := uint8(2); c <= 7; c++ {
		scr.SetTile(chibiten.PlaneA, c, 11, tileFenceBase+uint16(c&1), 3, false, false, false)
	}
	for c := uint8(32); c <= 37; c++ {
		scr.SetTile(chibiten.PlaneA, c, 11, tileFenceBase+uint16(c&1), 3, false, false, false)
	}
	scr.SetTile(chibiten.PlaneA, 8, 11, tileFlowersBase, 3, false, false, false)
	scr.SetTile(chibiten.PlaneA, 9, 11, tileFlowersBase+1, 3, false, false, false)
	scr.SetTile(chibiten.PlaneA, 30, 11, tileFlowersBase, 3, false, false, false)
	scr.SetTile(chibiten.PlaneA, 31, 11, tileFlowersBase+1, 3, false, false, false)

	// Framed 9-slice pastel panel for 100% crisp Game Over message & menu readability.
	drawFramedPanel(scr, chibiten.PlaneA, 2, 13, 37, 26)
	g.centerHudText(scr, chibiten.PlaneA, 15, "PAPRIKA NEEDS A QUICK CATNAP,")
	g.centerHudText(scr, chibiten.PlaneA, 16, "THEN RIGHT BACK TO THE SKIES!")
	g.hudFont.DrawText(scr, chibiten.PlaneA, 14, 18, "CONTINUE")
	g.hudFont.DrawText(scr, chibiten.PlaneA, 14, 20, "STAGE SELECT")
	g.hudFont.DrawText(scr, chibiten.PlaneA, 14, 22, "TITLE SCREEN")
	g.centerHudText(scr, chibiten.PlaneA, 24, "PRESS START OR A TO WAKE UP!")

	playSong(songGameOver)
}

func (g *chibiTenshiGame) updateGameOver() {
	g.modeTimer++
	g.updateParticles()

	if g.gameOverZzzTimer == 0 {
		g.gameOverZzzTimer = 30
		g.spawnParticle(170, 56, 1, -1, 48, partZzz)
	} else {
		g.gameOverZzzTimer--
	}

	if director.Transitioning() {
		return
	}

	if input.JustPressed(0, input.BtnUp) {
		if g.gameOverCursor == 0 {
			g.gameOverCursor = 2
		} else {
			g.gameOverCursor--
		}
		playSFX(sfxTextBlip)
	} else if input.JustPressed(0, input.BtnDown) {
		g.gameOverCursor++
		if g.gameOverCursor > 2 {
			g.gameOverCursor = 0
		}
		playSFX(sfxTextBlip)
	}

	if input.JustPressed(0, input.BtnA) || input.JustPressed(0, input.BtnStart) {
		playSFX(sfxStart)
		g.lives = startLives
		g.hp = maxHP
		g.score = 0
		g.lifeStarCounter = 0
		g.checkpointReached = false
		switch g.gameOverCursor {
		case 0: // Unlimited friendly CONTINUE
			director.Go(modePlay, scene.FadeOut(2))
		case 1: // STAGE SELECT
			g.stageSelectCursor = g.stageIdx
			director.Go(modeStageSelect, scene.FadeOut(2))
		default: // TITLE SCREEN
			director.Go(modeTitle, scene.FadeOut(2))
		}
	}
}

func (g *chibiTenshiGame) drawGameOver(scr *chibiten.Screen) {
	g.scroller.Sync(scr, nil, g.frame)

	// Menu cursor at Col 12 on Rows 18, 20, 22 inside the pastel 9-slice panel.
	if g.gameOverCursor != g.gameOverPrevCursor {
		g.gameOverPrevCursor = g.gameOverCursor
		for i := range uint8(3) {
			row := 18 + (i << 1)
			tile := tileHudBarTop
			if i == g.gameOverCursor {
				tile = g.hudFont.Tile('>')
			}
			scr.SetTile(chibiten.PlaneA, 12, row, tile, 3, false, false, true)
		}
	}

	// Subtle blink on footer prompt (Row 24) inside the pastel panel.
	wantPrompt := (g.frame & 63) < 48
	if wantPrompt != g.gameOverPromptShown {
		g.gameOverPromptShown = wantPrompt
		if wantPrompt {
			g.centerHudText(scr, chibiten.PlaneA, 24, "PRESS START OR A TO WAKE UP!")
		} else {
			g.centerHudText(scr, chibiten.PlaneA, 24, "                            ")
		}
	}

	g.drawParticles(scr)

	// Pure Cat Angel taking a cozy catnap between Shoyu and Sophie on the Row 12 harbor pier.
	drawPaprika(scr, formPureCat, 160, 97, actIdle, uint8((g.frame>>4)&7), false, false)

	compFrame := compIdle
	if g.gameOverCursor == 0 && (g.frame&64) != 0 {
		compFrame = compHappy + uint8((g.frame>>4)&1)
	} else if (g.frame & 127) >= 112 {
		compFrame = compIdle1
	}
	drawShoyu(scr, 92, 97-companionH, compFrame, false, true)
	drawSophie(scr, 188, 97-companionH, compFrame, true, true)

	// Bobbing heart cursor pip beside the active menu choice.
	hb := bobTable[(g.frame>>3)&7]
	cursorY := int16(18+(g.gameOverCursor<<1))<<3 + (hb >> 1)
	scr.AddSprite(80, cursorY, tileHeart, 1, 1, 2, false, false, true)

	g.tickBiomeWaterAnim(scr, 2)
}

// ---------------------------------------------------------------------------
// Grand Ending Mode (Aether Sanctuary Sky Picnic -> Credits)

func (g *chibiTenshiGame) enterEnding(scr *chibiten.Screen) {
	g.cutscene = cutsceneState{
		active:   true,
		inStage:  false,
		cutID:    cutEnding,
		nextMode: modeCredits,
		boxIdx:   0,
		boxCount: getCutsceneBoxCount(cutEnding),
		debounce: 6,
		hopTimer: 12,
	}
	g.initCutsceneBox()
	g.enterCutscene(scr)
}

func (g *chibiTenshiGame) updateEnding() {
	g.updateCutscene()
}

func (g *chibiTenshiGame) drawEnding(scr *chibiten.Screen) {
	g.drawCutscene(scr)
}

// ---------------------------------------------------------------------------
// Mega Drive Credits Roll & 100% Secret Card Check

func (g *chibiTenshiGame) streamCreditsRow(scr *chibiten.Screen, rowIdx uint16) {
	planeRow := uint8((rowIdx + 28) & 31)
	if rowIdx < uint16(getCreditsLineCount()) {
		line := getCreditsLine(uint8(rowIdx))
		if len(line) > 0 {
			col := uint8(0)
			if len(line) < 40 {
				col = uint8((40 - len(line)) >> 1)
			}
			end := col + uint8(len(line))
			if col > 0 {
				scr.MapFillRect(chibiten.PlaneA, 0, 0, uint16(planeRow), uint16(col), 1, 0)
			}
			g.font.DrawText(scr, chibiten.PlaneA, col, planeRow, line)
			if end < 40 {
				scr.MapFillRect(chibiten.PlaneA, 0, uint16(end), uint16(planeRow), uint16(40-end), 1, 0)
			}
			return
		}
	}
	scr.MapFillRect(chibiten.PlaneA, 0, 0, uint16(planeRow), 40, 1, 0)
}

func (g *chibiTenshiGame) finishCredits() {
	if (g.save.flags & saveFlagCrown100) != 0 {
		g.startCutscene(cutSecret100, modeTitle)
	} else {
		director.Go(modeTitle, scene.FadeOut(2))
	}
}

func (g *chibiTenshiGame) enterCredits(scr *chibiten.Screen) {
	g.loadStageAssets(scr, 0)
	g.buildBiomeSky(scr, 0)
	seedBossVRAM(scr, bossCountNemu, 15)

	desc := getStageDesc(0)
	g.scroller.StartRow = 0
	g.scroller.RowsPerFrame = 0
	g.scroller.Reset(scr, 0, 0, 0, desc.parallax)
	scr.HideWindow()
	scr.ClearPlane(chibiten.PlaneA)
	scr.SetScroll(chibiten.PlaneA, 0, 0)

	g.creditsScroll = 0
	g.creditsDone = false
	g.creditsLastRow = 0
	g.creditsHoldTimer = 0
	g.paprikaDrawAct = actRun
	g.paprikaDrawIdx = 0

	// Pre-stream line 0 onto offscreen row 28 so it rises smoothly at scroll=1.
	g.streamCreditsRow(scr, 0)
	playSong(songEnding)
}

func (g *chibiTenshiGame) updateCredits() {
	g.modeTimer++
	g.updateParticles()

	if (g.modeTimer & 31) == 0 {
		px := int16(32 + ((g.modeTimer * 29) & 255))
		kind := partSparkle
		if (g.modeTimer & 32) != 0 {
			kind = partHeart
		}
		g.spawnParticle(px, 184, 0, -1, 48, kind)
	}

	if !director.Transitioning() && input.JustPressed(0, input.BtnStart) {
		playSFX(sfxStart)
		g.finishCredits()
		return
	}

	endScroll := (uint16(getCreditsLineCount()) + 16) << 3
	if !g.creditsDone {
		if input.IsHeld(0, input.BtnA) || (g.modeTimer&1) == 0 {
			g.creditsScroll++
		}
		if g.creditsScroll >= endScroll {
			g.creditsScroll = endScroll
			g.creditsDone = true
			g.creditsHoldTimer = 0
		}
		return
	}

	g.creditsHoldTimer++
	if !director.Transitioning() && (g.creditsHoldTimer >= 120 || input.JustPressed(0, input.BtnA)) {
		playSFX(sfxStart)
		g.finishCredits()
	}
}

func (g *chibiTenshiGame) drawCredits(scr *chibiten.Screen) {
	g.scroller.Sync(scr, nil, g.frame)
	scr.SetScroll(chibiten.PlaneA, 0, int16(g.creditsScroll))

	curRow := g.creditsScroll >> 3
	for g.creditsLastRow < curRow {
		g.creditsLastRow++
		g.streamCreditsRow(scr, g.creditsLastRow)
	}

	g.drawParticles(scr)

	// Bottom cast parade: Paprika, Shoyu, Sophie, and friendly Count Nemu
	bob := bobTable[(g.frame>>3)&7]
	if (g.frame & 1) == 0 {
		g.paprikaDrawAct = actRun
		g.paprikaDrawIdx = uint8((g.frame >> 2) & 7)
	}
	drawPaprika(scr, formCatGirl, 112, 212, g.paprikaDrawAct, g.paprikaDrawIdx, false, false)

	walkFrame := compWalk0 + uint8((g.frame>>3)&3)
	drawShoyu(scr, 56-companionW/2, 212-companionH, walkFrame, false, true)
	drawSophie(scr, 168-companionW/2, 212-companionH, walkFrame, false, true)

	allowBossDMA := ((g.frame&1) == 1 || g.modeTimer <= 2) && scr.PendingDMABytes() == 0
	drawBossSprite(scr, bossCountNemu, 244-32, 212-56+bob, 15, true, allowBossDMA, true)

	// Floating Star Chimes framing the parade
	scr.AddSprite(16, 176+bob, tileStarChime, 2, 2, 2, false, false, true)
	scr.AddSprite(288, 176-bob, tileStarChime, 2, 2, 2, false, false, true)

	g.tickBiomeWaterAnim(scr, 0)
}
