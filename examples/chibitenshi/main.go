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

//chibiten:title "CHIBI TENSHI"
//chibiten:overseas_title "CHIBI TENSHI"
//chibiten:copyright "(C)CHIBITEN 2026"
//chibiten:region JUE
//chibiten:sram

// Chibi Tenshi is a 5-stage 16-bit sky-sanctuary platformer for the Sega Mega Drive
// dedicated to Paprika, a chibi tenshi (little angel) void cat, adventuring alongside
// Shoyu and Sophie to recover the five Star Chimes from Count Nemu.
//
// Controls:
//   - Left / Right: move across the sky sanctuary
//   - Up: talk to Shoyu & Sophie for tips, heals, and upgrades
//   - A: jump; hold A in the air to flutter-glide or ride wind updrafts
//   - B: Cat-Girl Halo Boomerang / Pure Cat Claw Scratch & paper-ball toss
//   - C: transform between Cat-Girl Angel and Pure Cat Angel
//   - Start: confirm, pause, or skip cutscenes
//
// Run on desktop: go run ./examples/chibitenshi
// Build ROM:      go run ./cmd/chibiten build -o build/chibitenshi.md ./examples/chibitenshi
package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/scene"
	"github.com/danicat/chibiten/ui"
)

func (g *chibiTenshiGame) Layout(_, _ int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func main() {
	if err := chibiten.Run(&tenshiGame); err != nil {
		panic(err)
	}
}

func drawCenteredText(scr *chibiten.Screen, f *ui.Font, plane chibiten.Plane, y uint8, s string) {
	col := uint8(0)
	if len(s) < 40 {
		col = uint8((40 - len(s)) >> 1)
	}
	f.DrawText(scr, plane, col, y, s)
}

// centerText draws s horizontally centered on a 40-column screen using the standard font.
func (g *chibiTenshiGame) centerText(scr *chibiten.Screen, y uint8, s string) {
	drawCenteredText(scr, &g.font, chibiten.PlaneA, y, s)
}

// centerHudText draws s horizontally centered on a 40-column screen using the pastel HUD font.
func (g *chibiTenshiGame) centerHudText(scr *chibiten.Screen, plane chibiten.Plane, y uint8, s string) {
	drawCenteredText(scr, &g.hudFont, plane, y, s)
}

func (g *chibiTenshiGame) Update() error {
	if !g.started {
		g.started = true
		g.loadedStage = 0xFF
		g.lives = startLives
		g.loadSave()
		initAudio()
		director.Start(modeTitle)
	}

	g.frame++

	// Wait until Draw has entered the initial scene before processing input.
	if g.drawMode == 0 {
		return nil
	}

	switch director.ActiveMode {
	case modeTitle:
		g.updateTitle()
	case modeStageSelect:
		g.updateStageSelect()
	case modeCutscene:
		g.updateCutscene()
	case modePlay:
		if !director.Transitioning() {
			g.updatePlay()
		}
	case modeStageClear:
		g.updateStageClear()
	case modeGameOver:
		g.updateGameOver()
	case modeEnding:
		g.updateEnding()
	case modeCredits:
		g.updateCredits()
	default:
		g.updateTitle()
	}
	return nil
}

func (g *chibiTenshiGame) Draw(scr *chibiten.Screen) {
	if !g.assets {
		g.assets = true
		scr.ConfigureMode(chibiten.Mode320x224, chibiten.PlaneSize64x32)
		scr.BeginBulkLoad()
		loadChibiTenshiAssets(scr)
		loadSharedExtAssets(scr)
		loadEnemyAssets(scr)
		scr.EndBulkLoad()
		g.font = ui.Font{BaseTile: tileFontBase, ASCIIBase: 32, Pal: 3, Prio: true}
		g.hudFont = ui.Font{BaseTile: tileHudFontBase, ASCIIBase: 32, Pal: 3, Prio: true}
	}

	step := director.Advance(scr, false)
	if step.DoEnter {
		g.enterScene(scr, step.EnterMode)
	} else if !director.Transitioning() {
		director.Fader.Step(scr, false)
	}

	scr.ClearSprites()
	switch g.drawMode {
	case modeTitle:
		g.drawTitle(scr)
	case modeStageSelect:
		g.drawStageSelect(scr)
	case modeCutscene:
		g.drawCutscene(scr)
	case modePlay:
		g.drawPlay(scr)
	case modeStageClear:
		g.drawStageClear(scr)
	case modeGameOver:
		g.drawGameOver(scr)
	case modeEnding:
		g.drawEnding(scr)
	case modeCredits:
		g.drawCredits(scr)
	default:
		g.drawTitle(scr)
	}
	g.syncBiomeSkyRaster(scr)
}

// enterScene rebuilds VDP planes and biome assets while blanked, then fades in.
func (g *chibiTenshiGame) enterScene(scr *chibiten.Screen, mode uint8) {
	clearBiomeSkyRaster(scr)
	scr.BeginBulkLoad()
	scr.ClearPlane(chibiten.PlaneA)
	scr.ClearPlane(chibiten.PlaneB)
	scr.ClearPlane(chibiten.PlaneWindow)
	scr.ClearHScrollStrips(chibiten.PlaneB)
	g.modeTimer = 0
	g.camX = 0
	g.pauseShown = false
	g.clearParticles()
	scr.SetScroll(chibiten.PlaneA, 0, 0)
	scr.SetScroll(chibiten.PlaneB, 0, 0)
	scr.HideWindow()

	switch mode {
	case modeTitle:
		g.loadStageAssets(scr, 0)
		g.buildBiomeSky(scr, 0)
		g.scroller.StartRow = 0
		g.scroller.RowsPerFrame = 0
		g.scroller.Reset(scr, 0, 0, 0, getStageDesc(0).parallax)
		drawTitleBanner(scr, 9, 1)
		buildMeadowStage(scr, 18)
		g.titleForm = formCatGirl
		g.transformTimer = 0
		g.titleSwapTimer = 0
		g.titleCursor = 0
		g.titleConfirmErase = false
		g.titleEraseCursor = 0
		g.titleMenuDirty = true
		g.drawTitleMenu(scr)
		g.centerHudText(scr, chibiten.PlaneA, 24, "A:JUMP  B:CLAW/HALO  C:SWAP")
		g.centerHudText(scr, chibiten.PlaneA, 26, "(C) 2026 DANIELA PETRUZALEK")
		playSong(songTitle)

	case modeStageSelect:
		g.enterStageSelect(scr)

	case modeCutscene:
		g.enterCutscene(scr)

	case modePlay:
		g.loadStageAssets(scr, g.stageIdx)
		g.buildBiomeSky(scr, g.stageIdx)
		g.resetStage(g.stageIdx, false)
		g.scroller.StartRow = 3
		g.scroller.RowsPerFrame = 13
		desc := g.activeStageDesc()
		m := g.activeStageMap()
		g.scroller.Reset(scr, m.WorldWidthPx()-chibiten.ScreenWidth, 0, 0, desc.parallax)
		g.scroller.SetCamX(g.camX)
		g.scroller.StreamInitial(scr, m)
		g.setupPlayWindow(scr)
		playSong(desc.songID)

	case modeStageClear:
		g.enterStageClear(scr)

	case modeGameOver:
		g.enterGameOver(scr)

	case modeEnding:
		g.enterEnding(scr)

	case modeCredits:
		g.enterCredits(scr)
	}

	director.Fader.StartIn(scr, &gamePal, 2)
	scr.EndBulkLoad()
	g.drawMode = mode
}

// ---------------------------------------------------------------------------
// Title Screen (Showcase Animation, Save-Aware Menu & Erase Save Confirm)

func (g *chibiTenshiGame) startFreshCampaign() {
	g.lives = startLives
	g.score = 0
	g.lifeStarCounter = 0
	g.stageIdx = 0
	g.checkpointReached = false
	g.startCutscene(cutIntro, modePlay)
}

func (g *chibiTenshiGame) clampedLastPlayedStage() uint8 {
	maxUnlocked := g.save.unlockedStage
	if maxUnlocked < 1 {
		maxUnlocked = 1
	} else if maxUnlocked > numStages {
		maxUnlocked = numStages
	}
	st := g.save.lastPlayedStage
	if st < 1 {
		st = 1
	} else if st > maxUnlocked {
		st = maxUnlocked
	}
	return st
}

func (g *chibiTenshiGame) updateTitle() {
	g.modeTimer++
	g.updateParticles()
	if g.transformTimer > 0 {
		g.transformTimer--
	}

	if director.Transitioning() {
		return
	}

	// Paprika auto-transforms every 150 frames using a zero-division counter.
	g.titleSwapTimer++
	if g.titleSwapTimer >= 150 {
		g.titleSwapTimer = 0
		g.titleForm ^= 1
		g.transformTimer = transformFrames
		playSFX(sfxTransform)
		g.spawnParticle(154, 128, -1, -1, 20, partSparkle)
		g.spawnParticle(166, 128, 1, -1, 20, partSparkle)
	}

	// Inline erase-save confirmation prompt when selecting NEW GAME over an existing save.
	if g.titleConfirmErase {
		if input.JustPressed(0, input.BtnLeft) || input.JustPressed(0, input.BtnRight) {
			g.titleEraseCursor ^= 1
			g.titleMenuDirty = true
			playSFX(sfxTextBlip)
			return
		}
		if input.JustPressed(0, input.BtnB) {
			g.titleConfirmErase = false
			g.titleEraseCursor = 0
			g.titleMenuDirty = true
			playSFX(sfxTextBlip)
			return
		}
		if input.JustPressed(0, input.BtnA) || input.JustPressed(0, input.BtnStart) {
			if g.titleEraseCursor == 1 {
				g.eraseSave()
				g.titleConfirmErase = false
				g.titleEraseCursor = 0
				g.titleCursor = 0
				g.titleMenuDirty = true
				playSFX(sfxStart)
				g.startFreshCampaign()
			} else {
				g.titleConfirmErase = false
				g.titleEraseCursor = 0
				g.titleMenuDirty = true
				playSFX(sfxTextBlip)
			}
		}
		return
	}

	hasSave := g.hasExistingSave()
	optCount := uint8(2)
	if hasSave {
		optCount = 3
	}

	if input.JustPressed(0, input.BtnUp) {
		if g.titleCursor == 0 {
			g.titleCursor = optCount - 1
		} else {
			g.titleCursor--
		}
		g.titleMenuDirty = true
		playSFX(sfxTextBlip)
		return
	}
	if input.JustPressed(0, input.BtnDown) {
		g.titleCursor++
		if g.titleCursor >= optCount {
			g.titleCursor = 0
		}
		g.titleMenuDirty = true
		playSFX(sfxTextBlip)
		return
	}

	if input.JustPressed(0, input.BtnA) || input.JustPressed(0, input.BtnStart) {
		if !hasSave {
			if g.titleCursor == 0 {
				playSFX(sfxStart)
				g.startFreshCampaign()
			} else {
				g.stageSelectCursor = 0
				playSFX(sfxStart)
				director.Go(modeStageSelect, scene.FadeOut(2))
			}
			return
		}

		switch g.titleCursor {
		case 0:
			// CONTINUE STAGE X
			g.stageIdx = g.clampedLastPlayedStage() - 1
			g.lives = startLives
			g.score = 0
			g.lifeStarCounter = 0
			g.checkpointReached = false
			playSFX(sfxStart)
			director.Go(modePlay, scene.FadeOut(2))
		case 1:
			// STAGE SELECT
			g.stageSelectCursor = g.clampedLastPlayedStage() - 1
			playSFX(sfxStart)
			director.Go(modeStageSelect, scene.FadeOut(2))
		default:
			// NEW GAME -> inline erase confirmation
			g.titleConfirmErase = true
			g.titleEraseCursor = 0
			g.titleMenuDirty = true
			playSFX(sfxTextBlip)
		}
	}
}

func (g *chibiTenshiGame) drawTitleMenu(scr *chibiten.Screen) {
	if director.Transitioning() {
		return
	}
	if g.titleMenuDirty {
		fillCell := chibiten.MakeTileCell(tileHudBarTop, 3, false, false, true).Raw()
		scr.MapFillRect(chibiten.PlaneA, fillCell, 0, 20, 40, 3, 0)
		if g.titleConfirmErase {
			g.hudFont.DrawText(scr, chibiten.PlaneA, 6, 21, "ERASE SAVE DATA?    NO   YES")
			g.centerHudText(scr, chibiten.PlaneA, 22, "A:CONFIRM   B:CANCEL")
		} else if g.hasExistingSave() {
			st := g.clampedLastPlayedStage()
			g.hudFont.DrawText(scr, chibiten.PlaneA, 12, 20, "CONTINUE  STAGE ")
			scr.SetTile(chibiten.PlaneA, 28, 20, g.hudFont.Tile('0'+st), 3, false, false, true)
			g.hudFont.DrawText(scr, chibiten.PlaneA, 12, 21, "STAGE SELECT")
			g.hudFont.DrawText(scr, chibiten.PlaneA, 12, 22, "NEW GAME")
		} else {
			g.hudFont.DrawText(scr, chibiten.PlaneA, 14, 21, "NEW GAME")
			g.hudFont.DrawText(scr, chibiten.PlaneA, 14, 22, "STAGE SELECT")
		}
		g.titleMenuDirty = false
	}

	if g.titleConfirmErase {
		noTile := tileHudBarTop
		yesTile := tileHudBarTop
		if g.titleEraseCursor == 0 {
			noTile = g.hudFont.Tile('>')
		} else {
			yesTile = g.hudFont.Tile('>')
		}
		scr.SetTile(chibiten.PlaneA, 24, 21, noTile, 3, false, false, true)
		scr.SetTile(chibiten.PlaneA, 29, 21, yesTile, 3, false, false, true)
		return
	}

	if g.hasExistingSave() {
		for i := range uint8(3) {
			tile := tileHudBarTop
			if i == g.titleCursor {
				tile = g.hudFont.Tile('>')
			}
			scr.SetTile(chibiten.PlaneA, 10, 20+i, tile, 3, false, false, true)
		}
		return
	}

	for i := range uint8(2) {
		tile := tileHudBarTop
		if i == g.titleCursor {
			tile = g.hudFont.Tile('>')
		}
		scr.SetTile(chibiten.PlaneA, 12, 21+i, tile, 3, false, false, true)
	}
}

func (g *chibiTenshiGame) drawTitle(scr *chibiten.Screen) {
	g.scroller.Sync(scr, nil, g.frame)
	g.drawTitleMenu(scr)

	if g.transformTimer > 0 {
		drawPlayTransformFX(scr, 160, 120, transformFrames-g.transformTimer)
	}
	g.drawParticles(scr)

	act := actIdle
	animIdx := uint8((g.frame >> 3) & 7)
	if g.titleForm == formCatGirl && (g.frame&128) != 0 {
		act = actHappy
		animIdx = uint8((g.frame >> 3) & 3)
	}
	drawPaprika(scr, g.titleForm, 160, 145, act, animIdx, false, false)

	if (g.save.flags & saveFlagCrown100) != 0 {
		crownBob := bobTable[(g.frame>>3)&7]
		drawCrown100(scr, 184, 100+crownBob, true)
	}

	compFrame := compIdle
	if (g.frame & 64) != 0 {
		compFrame = compHappy + uint8((g.frame>>4)&1)
	} else if (g.frame & 63) >= 48 {
		compFrame = compIdle1
	}
	drawSophie(scr, 76, 145-companionH, compFrame, false, true)
	drawShoyu(scr, 204, 145-companionH, compFrame, true, true)

	g.tickBiomeWaterAnim(scr, 0)
}

// ---------------------------------------------------------------------------
// Active Stage Play Renderer

func (g *chibiTenshiGame) drawPlay(scr *chibiten.Screen) {
	m := g.activeStageMap()
	if abs16(g.camX-g.scroller.CamX) > 32 {
		scr.BeginBulkLoad()
		g.scroller.SetCamX(g.camX)
		g.scroller.StreamInitial(scr, m)
		scr.EndBulkLoad()
	} else {
		g.scroller.SetCamX(g.camX)
	}
	streamMap := m
	if (g.cutscene.active && g.cutscene.inStage) || g.cutscene.restorePlane {
		// Freeze Plane A column streaming while an in-stage dialogue box owns Rows 19..25.
		streamMap = nil
	}
	streamed := g.scroller.Sync(scr, streamMap, g.frame)
	if !streamed || g.paused || g.paused != g.pauseShown || g.bossActive || g.bossActive != g.hudBossMode {
		g.drawHUD(scr)
	}
	g.drawBossBanterOverlay(scr)
	g.drawPlaySprites(scr, streamed)
}
