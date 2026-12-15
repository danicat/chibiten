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
)

//chibiten:rodata
var stageSelectNames = [numStages]string{
	"1. SUNLIT SKY MEADOW",
	"2. HONEYCOMB WINDMILLS",
	"3. LANTERN CLOUD HARBOR",
	"4. CRYSTAL AURORA CAVERNS",
	"5. STARLIT CLOCKTOWER",
}

//chibiten:rodata
var stageSelectRows = [numStages]uint8{8, 10, 12, 14, 16}

//chibiten:rodata
var stageBadgeX = [numStages]int16{76, 114, 152, 190, 228}

//chibiten:rodata
var bossHudNames = [5]string{
	bossNone:        "BOSS        ",
	bossKingGrumble: "GRUMBLEPUFF ",
	bossTicktock:    "CPT TICKTOCK",
	bossCountNemu:   "COUNT NEMU  ",
	bossHoneybell:   "Q HONEYBELL ",
}

var (
	hudBannerShown bool
	hudBannerUpg   uint8
)

// abilityBannerText returns the uppercase ASCII banner label for an unlocked ability.
func abilityBannerText(upg uint8) string {
	switch upg {
	case upgStarClaws:
		return "STAR CLAWS UNLOCKED!"
	case upgTwinHalo:
		return "TWIN HALO UNLOCKED!"
	case upgPounceLunge:
		return "POUNCE LUNGE UNLOCKED!"
	case upgSeraphWave:
		return "SERAPH WAVE UNLOCKED!"
	default:
		return "ABILITY UNLOCKED!"
	}
}

// restorePauseHeader restores PlaneWindow Rows 3..4 for the Pause Menu header
// after the Ability Unlock HUD Banner closes or is interrupted by Pause.
func (g *chibiTenshiGame) restorePauseHeader(scr *chibiten.Screen) {
	topCell := chibiten.MakeTileCell(tileHudBarTop, 3, false, false, true).Raw()
	scr.MapFillRect(chibiten.PlaneWindow, topCell, 0, 3, 40, 2, 0)
	g.centerHudText(scr, chibiten.PlaneWindow, 4, "PAUSED")
}

// drawHud2Digits renders val (0..99) as two zero-padded uppercase HUD digits without division.
func (g *chibiTenshiGame) drawHud2Digits(scr *chibiten.Screen, plane chibiten.Plane, col, row, val uint8) {
	if val > 99 {
		val = 99
	}
	tens := uint8(0)
	ones := val
	for ones >= 10 {
		ones -= 10
		tens++
	}
	zeroTile := g.hudFont.Tile('0')
	scr.SetTile(plane, col, row, zeroTile+uint16(tens), 3, false, false, true)
	scr.SetTile(plane, col+1, row, zeroTile+uint16(ones), 3, false, false, true)
}

// drawFramedPanel draws a 9-slice bordered panel using tileDlgBoxTL..+7 and tileHudBarTop fill.
func drawFramedPanel(scr *chibiten.Screen, plane chibiten.Plane, x0, y0, x1, y1 uint8) {
	scr.SetTile(plane, x0, y0, tileDlgBoxTL, 3, false, false, true)
	scr.SetTile(plane, x1, y0, tileDlgBoxTL+2, 3, false, false, true)
	scr.SetTile(plane, x0, y1, tileDlgBoxTL+5, 3, false, false, true)
	scr.SetTile(plane, x1, y1, tileDlgBoxTL+7, 3, false, false, true)
	if x1 > x0+1 {
		innerW := uint16(x1 - x0 - 1)
		scr.MapFillRect(plane, chibiten.MakeTileCell(tileDlgBoxTL+1, 3, false, false, true).Raw(), uint16(x0+1), uint16(y0), innerW, 1, 0)
		scr.MapFillRect(plane, chibiten.MakeTileCell(tileDlgBoxTL+6, 3, false, false, true).Raw(), uint16(x0+1), uint16(y1), innerW, 1, 0)
		if y1 > y0+1 {
			innerH := uint16(y1 - y0 - 1)
			scr.MapFillRect(plane, chibiten.MakeTileCell(tileHudBarTop, 3, false, false, true).Raw(), uint16(x0+1), uint16(y0+1), innerW, innerH, 0)
		}
	}
	for y := y0 + 1; y < y1; y++ {
		scr.SetTile(plane, x0, y, tileDlgBoxTL+3, 3, false, false, true)
		scr.SetTile(plane, x1, y, tileDlgBoxTL+4, 3, false, false, true)
	}
}

// setupPlayWindow pre-frames the 3-row HUD bar (rows 0..2) and the expandable
// 11-row Pause Menu (row 3 top pad, row 4 PAUSED, rows 5..7 menu, row 8 gap,
// row 9 upgrades strip, row 10 bottom border) on PlaneWindow, then docks rows 0..2.
func (g *chibiTenshiGame) setupPlayWindow(scr *chibiten.Screen) {
	topCell := chibiten.MakeTileCell(tileHudBarTop, 3, false, false, true).Raw()
	botCell := chibiten.MakeTileCell(tileHudBarBot, 3, false, false, true).Raw()
	scr.MapFillRect(chibiten.PlaneWindow, topCell, 0, 0, 40, 2, 0)
	scr.MapFillRect(chibiten.PlaneWindow, botCell, 0, 2, 40, 1, 0)
	scr.MapFillRect(chibiten.PlaneWindow, topCell, 0, 3, 40, 7, 0)
	scr.MapFillRect(chibiten.PlaneWindow, botCell, 0, 10, 40, 1, 0)

	g.centerHudText(scr, chibiten.PlaneWindow, 4, "PAUSED")
	g.hudFont.DrawText(scr, chibiten.PlaneWindow, 13, 5, "  RESUME")
	g.hudFont.DrawText(scr, chibiten.PlaneWindow, 13, 6, "  RESTART STAGE")
	g.hudFont.DrawText(scr, chibiten.PlaneWindow, 13, 7, "  STAGE SELECT")
	g.pauseShown = false
	hudBannerShown = false
	hudBannerUpg = 0
	g.drawHUDStatic(scr)
	scr.DockWindowTop(3)
}

// drawHUDStatic invalidates all HUD dirty caches and draws static labels on Window Row 1.
func (g *chibiTenshiGame) drawHUDStatic(scr *chibiten.Screen) {
	g.hudHP = 0xFF
	g.hudLives = 0xFF
	g.hudStars = 0xFF
	g.hudQuota = 0xFF
	g.hudForm = 0xFF
	g.hudStage = 0xFF
	g.hudBossMode = false
	g.hudBossHP = 0xFF
	g.hudPauseCursor = 0xFF
	g.hudUpgrades = 0xFF

	g.hudFont.DrawText(scr, chibiten.PlaneWindow, 6, 1, "L:")
}

// drawPauseUpgrades populates Window Row 9 with the centered Upgrade Inventory Strip.
func (g *chibiTenshiGame) drawPauseUpgrades(scr *chibiten.Screen) {
	topCell := chibiten.MakeTileCell(tileHudBarTop, 3, false, false, true).Raw()
	scr.MapFillRect(chibiten.PlaneWindow, topCell, 0, 9, 40, 1, 0)
	g.hudUpgrades = g.save.upgrades
	if g.save.upgrades == 0 {
		g.centerHudText(scr, chibiten.PlaneWindow, 9, "RELICS: NONE YET")
		return
	}
	if (g.save.upgrades & upgStarClaws) != 0 {
		scr.SetTile(chibiten.PlaneWindow, 3, 9, tileRelicIcon0, 2, false, false, true)
		g.hudFont.DrawText(scr, chibiten.PlaneWindow, 5, 9, "CLAW+")
	}
	if (g.save.upgrades & upgTwinHalo) != 0 {
		scr.SetTile(chibiten.PlaneWindow, 12, 9, tileRelicIcon0+1, 2, false, false, true)
		g.hudFont.DrawText(scr, chibiten.PlaneWindow, 14, 9, "HALO+")
	}
	if (g.save.upgrades & upgPounceLunge) != 0 {
		scr.SetTile(chibiten.PlaneWindow, 21, 9, tileRelicIcon0+2, 2, false, false, true)
		g.hudFont.DrawText(scr, chibiten.PlaneWindow, 23, 9, "DASH")
	}
	if (g.save.upgrades & upgSeraphWave) != 0 {
		scr.SetTile(chibiten.PlaneWindow, 29, 9, tileRelicIcon0+3, 2, false, false, true)
		g.hudFont.DrawText(scr, chibiten.PlaneWindow, 31, 9, "SERAPH")
	}
}

// drawHUD incrementally updates dirty HUD fields on PlaneWindow Row 1 and
// manages the docked Pause Menu height and selection cursor.
func (g *chibiTenshiGame) drawHUD(scr *chibiten.Screen) {
	// Cols 1..4: 4 Hearts.
	if g.hp != g.hudHP {
		g.hudHP = g.hp
		for i := range uint8(maxHP) {
			if i < g.hp {
				scr.SetTile(chibiten.PlaneWindow, 1+i, 1, tileHudHeart, 2, false, false, true)
			} else {
				scr.SetTile(chibiten.PlaneWindow, 1+i, 1, tileHudBarTop, 3, false, false, true)
			}
		}
	}

	// Col 8: Lives digit (L:X).
	if g.lives != g.hudLives {
		g.hudLives = g.lives
		d := min(g.lives, 9)
		scr.SetTile(chibiten.PlaneWindow, 8, 1, g.hudFont.Tile('0'+d), 3, false, false, true)
	}

	// Handle Exploration <-> Boss HUD mode switch on Cols 15..38.
	if g.bossActive != g.hudBossMode {
		g.hudBossMode = g.bossActive
		topCell := chibiten.MakeTileCell(tileHudBarTop, 3, false, false, true).Raw()
		scr.MapFillRect(chibiten.PlaneWindow, topCell, 15, 1, 25, 1, 0)
		if g.bossActive {
			kind := g.boss.kind
			if int(kind) >= len(bossHudNames) {
				kind = bossNone
			}
			g.hudFont.DrawText(scr, chibiten.PlaneWindow, 16, 1, bossHudNames[kind])
			scr.SetTile(chibiten.PlaneWindow, 28, 1, g.hudFont.Tile(':'), 3, false, false, true)
			g.hudBossHP = 0xFF
		} else {
			g.hudStage = 0xFF
			g.hudStars = 0xFF
			g.hudQuota = 0xFF
			g.hudForm = 0xFF
		}
	}

	// Cols 10..13: Active Form (GIRL / CAT ), and Cols 30..36 action hint when not in boss fight.
	formKey := g.form & 1
	if g.carriedBall >= 0 {
		formKey |= 2
	}
	if g.form == formPureCat {
		if (g.save.upgrades & (upgStarClaws | upgPounceLunge)) != 0 {
			formKey |= 4
		}
	} else {
		if (g.save.upgrades & (upgTwinHalo | upgSeraphWave)) != 0 {
			formKey |= 4
		}
	}
	if formKey != g.hudForm {
		g.hudForm = formKey
		if g.form == formPureCat {
			g.hudFont.DrawText(scr, chibiten.PlaneWindow, 10, 1, "CAT ")
		} else {
			g.hudFont.DrawText(scr, chibiten.PlaneWindow, 10, 1, "GIRL")
		}
		if !g.bossActive {
			if g.carriedBall >= 0 {
				g.hudFont.DrawText(scr, chibiten.PlaneWindow, 30, 1, "B:TOSS ")
			} else if g.form == formPureCat {
				if (g.save.upgrades & (upgStarClaws | upgPounceLunge)) != 0 {
					g.hudFont.DrawText(scr, chibiten.PlaneWindow, 30, 1, "B:CLAW+")
				} else {
					g.hudFont.DrawText(scr, chibiten.PlaneWindow, 30, 1, "B:CLAW ")
				}
			} else {
				if (g.save.upgrades & (upgTwinHalo | upgSeraphWave)) != 0 {
					g.hudFont.DrawText(scr, chibiten.PlaneWindow, 30, 1, "B:HALO+")
				} else {
					g.hudFont.DrawText(scr, chibiten.PlaneWindow, 30, 1, "B:HALO ")
				}
			}
		}
	}

	if !g.bossActive {
		// Exploration HUD (Cols 16..26): S1..S5, Star icon, XX/YY.
		if g.stageIdx != g.hudStage {
			g.hudStage = g.stageIdx
			st := g.stageIdx
			if st >= numStages {
				st = 0
			}
			scr.SetTile(chibiten.PlaneWindow, 16, 1, g.hudFont.Tile('S'), 3, false, false, true)
			scr.SetTile(chibiten.PlaneWindow, 17, 1, g.hudFont.Tile('1'+st), 3, false, false, true)
			scr.SetTile(chibiten.PlaneWindow, 20, 1, tileHudStar, 2, false, false, true)
		}

		quota := g.activeStageDesc().starQuota
		if g.stageStars != g.hudStars || quota != g.hudQuota {
			g.hudStars = g.stageStars
			g.hudQuota = quota
			g.drawHud2Digits(scr, chibiten.PlaneWindow, 22, 1, g.stageStars)
			scr.SetTile(chibiten.PlaneWindow, 24, 1, g.hudFont.Tile('/'), 3, false, false, true)
			g.drawHud2Digits(scr, chibiten.PlaneWindow, 25, 1, quota)
		}
	} else {
		// Boss HUD (Cols 29..38): 10 zero-sprite HP pips.
		if g.boss.hp != g.hudBossHP {
			g.hudBossHP = g.boss.hp
			for i := range uint8(10) {
				if i < g.boss.hp {
					scr.SetTile(chibiten.PlaneWindow, 29+i, 1, tileBossBarLeft+3, 2, false, false, true)
				} else if i < g.boss.maxHP {
					scr.SetTile(chibiten.PlaneWindow, 29+i, 1, tileBossBarLeft+1, 2, false, false, true)
				} else {
					scr.SetTile(chibiten.PlaneWindow, 29+i, 1, tileHudBarTop, 3, false, false, true)
				}
			}
		}
	}

	// Pause Menu and Ability Unlock Banner window dock management.
	// Pause Menu always takes precedence over the Ability Unlock Banner.
	if g.paused != g.pauseShown {
		g.pauseShown = g.paused
		if g.paused {
			if hudBannerShown {
				hudBannerShown = false
				hudBannerUpg = 0
				g.restorePauseHeader(scr)
			}
			scr.DockWindowTop(11)
			g.hudPauseCursor = 0xFF
			g.hudUpgrades = 0xFF
		} else if g.abilityBannerTimer == 0 {
			scr.DockWindowTop(3)
		}
	}
	if !g.paused {
		wantBanner := g.abilityBannerTimer > 0
		if wantBanner && (!hudBannerShown || hudBannerUpg != g.abilityBannerID) {
			hudBannerShown = true
			hudBannerUpg = g.abilityBannerID
			topCell := chibiten.MakeTileCell(tileHudBarTop, 3, false, false, true).Raw()
			botCell := chibiten.MakeTileCell(tileHudBarBot, 3, false, false, true).Raw()
			scr.MapFillRect(chibiten.PlaneWindow, topCell, 0, 3, 40, 1, 0)
			g.centerHudText(scr, chibiten.PlaneWindow, 3, abilityBannerText(g.abilityBannerID))
			scr.MapFillRect(chibiten.PlaneWindow, botCell, 0, 4, 40, 1, 0)
			scr.DockWindowTop(5)
		} else if !wantBanner && hudBannerShown {
			hudBannerShown = false
			hudBannerUpg = 0
			g.restorePauseHeader(scr)
			scr.DockWindowTop(3)
		}
	}
	if g.paused && g.pauseCursor != g.hudPauseCursor {
		g.hudPauseCursor = g.pauseCursor
		for row := range uint8(3) {
			ch := byte(' ')
			if row == g.pauseCursor {
				ch = '>'
			}
			scr.SetTile(chibiten.PlaneWindow, 13, 5+row, g.hudFont.Tile(ch), 3, false, false, true)
		}
	}
	if g.paused && g.save.upgrades != g.hudUpgrades {
		g.drawPauseUpgrades(scr)
	}
}

// updatePauseMenu handles D-Pad navigation, B resume, and A/Start selection in the Pause Menu.
func (g *chibiTenshiGame) updatePauseMenu() {
	if director.Transitioning() {
		return
	}
	if input.JustPressed(0, input.BtnUp) {
		if g.pauseCursor == 0 {
			g.pauseCursor = 2
		} else {
			g.pauseCursor--
		}
		playSFX(sfxTextBlip)
		return
	}
	if input.JustPressed(0, input.BtnDown) {
		g.pauseCursor++
		if g.pauseCursor >= 3 {
			g.pauseCursor = 0
		}
		playSFX(sfxTextBlip)
		return
	}
	if input.JustPressed(0, input.BtnB) {
		g.paused = false
		g.pauseCursor = 0
		pauseAudio(false)
		playSFX(sfxTextBlip)
		return
	}
	if input.JustPressed(0, input.BtnA) || input.JustPressed(0, input.BtnStart) {
		choice := g.pauseCursor
		g.paused = false
		g.pauseCursor = 0
		switch choice {
		case 0:
			// RESUME
			pauseAudio(false)
			playSFX(sfxStart)
		case 1:
			// RESTART STAGE
			pauseAudio(false)
			playSFX(sfxStart)
			g.resetStage(g.stageIdx, false)
			playSong(g.activeStageDesc().songID)
		case 2:
			// STAGE SELECT (keep stage BGM paused during fade-out)
			g.stageSelectCursor = g.stageIdx
			g.recordProgressSave()
			playSFX(sfxStart)
			director.Go(modeStageSelect, scene.FadeOut(2))
		}
	}
}

// enterStageSelect builds the Starlight Map Stage Select panel over Stage 1's sky backdrop.
func (g *chibiTenshiGame) enterStageSelect(scr *chibiten.Screen) {
	g.loadStageAssets(scr, 0)
	g.buildBiomeSky(scr, 0)

	g.scroller.StartRow = 0
	g.scroller.RowsPerFrame = 0
	g.scroller.Reset(scr, 0, 0, 0, getStageDesc(0).parallax)

	if g.stageSelectCursor >= numStages {
		g.stageSelectCursor = 0
	}
	g.stageSelectPrevCursor = 0xFF

	drawFramedPanel(scr, chibiten.PlaneA, 1, 2, 38, 25)
	g.centerHudText(scr, chibiten.PlaneA, 3, "STARLIGHT MAP")

	for i := range uint8(numStages) {
		row := stageSelectRows[i]
		g.hudFont.DrawText(scr, chibiten.PlaneA, 4, row, stageSelectNames[i])
		if i+1 <= g.save.unlockedStage {
			chimeTile := tileHudChimeEmpty
			if (g.save.clearedMask & (uint8(1) << i)) != 0 {
				chimeTile = tileHudChimeLit
			}
			scr.SetTile(chibiten.PlaneA, 30, row, chimeTile, 2, false, false, true)
			quota := stageStarQuota(i)
			g.drawHud2Digits(scr, chibiten.PlaneA, 32, row, g.save.bestTreats[i])
			scr.SetTile(chibiten.PlaneA, 34, row, g.hudFont.Tile('/'), 3, false, false, true)
			g.drawHud2Digits(scr, chibiten.PlaneA, 35, row, quota)
		} else {
			g.hudFont.DrawText(scr, chibiten.PlaneA, 31, row, "LOCKED")
		}
	}

	total := g.totalBestStars()
	if (g.save.flags & saveFlagCrown100) != 0 {
		g.hudFont.DrawText(scr, chibiten.PlaneA, 3, 20, "TOTAL STARS: ")
		drawUintNoDiv(scr, &g.hudFont, 16, 20, uint32(total), 3, true)
		scr.SetTile(chibiten.PlaneA, 19, 20, g.hudFont.Tile('/'), 3, false, false, true)
		drawUintNoDiv(scr, &g.hudFont, 20, 20, uint32(totalStarQuota), 3, true)
		g.hudFont.DrawText(scr, chibiten.PlaneA, 23, 20, " 100% CROWN!")
	} else {
		g.hudFont.DrawText(scr, chibiten.PlaneA, 10, 20, "TOTAL STARS: ")
		drawUintNoDiv(scr, &g.hudFont, 23, 20, uint32(total), 3, true)
		scr.SetTile(chibiten.PlaneA, 26, 20, g.hudFont.Tile('/'), 3, false, false, true)
		drawUintNoDiv(scr, &g.hudFont, 27, 20, uint32(totalStarQuota), 3, true)
	}

	g.centerHudText(scr, chibiten.PlaneA, 23, "A/START:PLAY   B:BACK")
	playSong(songTitle)
}

// updateStageSelect handles stage selection, launching unlocked stages, and returning to Title.
func (g *chibiTenshiGame) updateStageSelect() {
	g.modeTimer++
	if director.Transitioning() {
		return
	}
	if input.JustPressed(0, input.BtnUp) {
		if g.stageSelectCursor == 0 {
			g.stageSelectCursor = numStages - 1
		} else {
			g.stageSelectCursor--
		}
		playSFX(sfxTextBlip)
		return
	}
	if input.JustPressed(0, input.BtnDown) {
		g.stageSelectCursor++
		if g.stageSelectCursor >= numStages {
			g.stageSelectCursor = 0
		}
		playSFX(sfxTextBlip)
		return
	}
	if input.JustPressed(0, input.BtnB) {
		playSFX(sfxTextBlip)
		director.Go(modeTitle, scene.FadeOut(2))
		return
	}
	if input.JustPressed(0, input.BtnA) || input.JustPressed(0, input.BtnStart) {
		if g.stageSelectCursor+1 <= g.save.unlockedStage {
			g.stageIdx = g.stageSelectCursor
			g.lives = startLives
			g.score = 0
			g.lifeStarCounter = 0
			g.checkpointReached = false
			playSFX(sfxStart)
			director.Go(modePlay, scene.FadeOut(2))
		} else {
			playSFX(sfxTunnelDeny)
		}
	}
}

// drawStageSelect animates parallax, the selection cursor, stage badges, and the 100% crown.
func (g *chibiTenshiGame) drawStageSelect(scr *chibiten.Screen) {
	g.scroller.Sync(scr, nil, g.frame)
	g.tickBiomeWaterAnim(scr, 0)

	if g.stageSelectCursor != g.stageSelectPrevCursor {
		g.stageSelectPrevCursor = g.stageSelectCursor
		for i := range uint8(numStages) {
			row := stageSelectRows[i]
			ch := byte(' ')
			if i == g.stageSelectCursor {
				ch = '>'
			}
			scr.SetTile(chibiten.PlaneA, 2, row, g.hudFont.Tile(ch), 3, false, false, true)
		}
	}

	bob := bobTable[(g.frame>>3)&7] >> 1
	for i := range uint8(numStages) {
		by := int16(36)
		if i == g.stageSelectCursor {
			by += bob
		}
		drawStageBadge(scr, i, stageBadgeX[i], by, true)
	}

	if (g.save.flags & saveFlagCrown100) != 0 {
		drawCrown100(scr, 282, 156+bob, true)
	}
}
