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
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/internal/engine"
	"github.com/danicat/chibiten/sram"
)

// TestChibiTenshiMenusPauseGameOverAndSRAM verifies PAP2 SRAM persistence (including
// v2 upgrade bits), Stage Select unlocks/navigation, Pause Menu + Relics strip, and Game Over continue.
func TestChibiTenshiMenusPauseGameOverAndSRAM(t *testing.T) {
	// 1. PAP2 12-byte SRAM round-trip (with upgrades nibble) & eraseSave verification.
	engine.ResetDefaultDesktopSRAM()
	t.Cleanup(func() { engine.ResetDefaultDesktopSRAM() })
	resetGameGlobals()
	tenshiGame.loadSave()
	if tenshiGame.hasExistingSave() || tenshiGame.save.unlockedStage != 1 || tenshiGame.save.clearedMask != 0 || tenshiGame.save.upgrades != 0 {
		t.Fatalf("expected fresh empty save defaults, got %+v", tenshiGame.save)
	}

	allUpgrades := upgStarClaws | upgTwinHalo | upgPounceLunge | upgSeraphWave
	tenshiGame.save = saveData{
		unlockedStage:   4,
		clearedMask:     0x07,
		flags:           saveFlagAllReunited,
		upgrades:        allUpgrades,
		lastPlayedStage: 3,
		bestTreats:      [numStages]uint8{20, 22, 25, 10, 0},
		bestScoreDiv10:  1234,
	}
	tenshiGame.flushSave()

	var hdr [4]byte
	if err := sram.Read(0, hdr[:]); err != nil {
		t.Fatalf("sram.Read magic: %v", err)
	}
	if hdr != [4]byte{'P', 'A', 'P', '2'} {
		t.Fatalf("expected PAP2 SRAM header, got %q", hdr)
	}

	resetGameGlobals()
	tenshiGame.loadSave()
	if !tenshiGame.hasExistingSave() ||
		tenshiGame.save.unlockedStage != 4 ||
		tenshiGame.save.clearedMask != 0x07 ||
		tenshiGame.save.flags != saveFlagAllReunited ||
		tenshiGame.save.upgrades != allUpgrades ||
		tenshiGame.save.lastPlayedStage != 3 ||
		tenshiGame.save.bestTreats != [numStages]uint8{20, 22, 25, 10, 0} ||
		tenshiGame.save.bestScoreDiv10 != 1234 {
		t.Fatalf("PAP2 SRAM round-trip mismatch: got %+v", tenshiGame.save)
	}

	// Verify 100% crown bit auto-derives on load when total best stars == 130.
	tenshiGame.save.bestTreats = stageQuotasArray()
	tenshiGame.flushSave()
	resetGameGlobals()
	tenshiGame.loadSave()
	if (tenshiGame.save.flags & saveFlagCrown100) == 0 {
		t.Fatalf("expected saveFlagCrown100 on 130-star SRAM load, got flags=0x%02x", tenshiGame.save.flags)
	}

	// Verify eraseSave wipes progress & upgrades cleanly.
	tenshiGame.eraseSave()
	resetGameGlobals()
	tenshiGame.loadSave()
	if tenshiGame.hasExistingSave() || tenshiGame.save.unlockedStage != 1 || tenshiGame.totalBestStars() != 0 || tenshiGame.save.upgrades != 0 {
		t.Fatalf("expected eraseSave to restore fresh defaults, got %+v", tenshiGame.save)
	}

	// 2. Stage Select unlocks & navigation.
	sramPath := filepath.Join(t.TempDir(), "chibitenshi.srm")
	seedSRAM := engine.NewDesktopSRAMState(sramPath)
	engine.SetActiveDesktopSRAM(seedSRAM)
	tenshiGame.save = saveData{
		unlockedStage:   4,
		clearedMask:     0x07,
		flags:           saveFlagAllReunited,
		upgrades:        allUpgrades,
		lastPlayedStage: 2,
		bestTreats:      [numStages]uint8{20, 25, 18, 0, 0},
		bestScoreDiv10:  950,
	}
	tenshiGame.flushSave()

	s := newShowcaseWithSRAMFile(t, sramPath)
	s.waitSceneReady(modeTitle, 60)
	if !tenshiGame.hasExistingSave() || tenshiGame.save.upgrades != allUpgrades {
		t.Fatalf("expected Title screen to load persisted SRAM save & upgrades, got %+v", tenshiGame.save)
	}

	s.press(input.BtnDown)
	if tenshiGame.titleCursor != 1 {
		t.Fatalf("expected titleCursor=1 (STAGE SELECT), got %d", tenshiGame.titleCursor)
	}
	s.press(input.BtnA)
	s.waitSceneReady(modeStageSelect, 120)

	tenshiGame.stageSelectCursor = 4
	s.press(input.BtnA)
	if director.Transitioning() || director.ActiveMode != modeStageSelect {
		t.Fatalf("locked Stage 5 should not launch (mode=%d trans=%v)", director.ActiveMode, director.Transitioning())
	}

	tenshiGame.stageSelectCursor = 1
	for i := 0; i < 32 && (tenshiGame.frame&16) != 0; i++ {
		s.step(0)
	}
	s.qaShot("12_stage_select.png")

	s.press(input.BtnA)
	s.waitSceneReady(modePlay, 120)
	if tenshiGame.stageIdx != 1 {
		t.Fatalf("expected Stage Select to launch Stage 2 (idx=1), got %d", tenshiGame.stageIdx)
	}

	// 3. Pause Menu + Row 7 Upgrades Strip + RESTART STAGE dock restore.
	s.run(input.BtnRight, 32)
	s.press(input.BtnStart)
	if !tenshiGame.paused {
		t.Fatal("expected BtnStart to pause gameplay")
	}
	s.run(0, 4)
	if !tenshiGame.pauseShown || tenshiGame.hudUpgrades != allUpgrades || s.host.VDP.WinYCells != 11 {
		t.Fatalf("expected Pause Menu window docked to 11 rows with upgrades=0x%02x, got shown=%v hudUpgrades=0x%02x winY=%d",
			allUpgrades, tenshiGame.pauseShown, tenshiGame.hudUpgrades, s.host.VDP.WinYCells)
	}
	s.qaShot("11_pause_menu.png")

	s.press(input.BtnA)
	s.step(0)
	if tenshiGame.paused || s.host.VDP.WinYCells != 3 {
		t.Fatalf("expected RESUME to unpause and restore 3-row HUD dock, got paused=%v winY=%d",
			tenshiGame.paused, s.host.VDP.WinYCells)
	}

	// Option 1: RESTART STAGE resets stageStars AND restores 3-row VDP Window dock!
	tenshiGame.stageStars = 5
	s.press(input.BtnStart)
	s.run(0, 2)
	if s.host.VDP.WinYCells != 11 {
		t.Fatalf("expected Pause Menu to dock 11 rows before RESTART, got %d", s.host.VDP.WinYCells)
	}
	s.press(input.BtnDown)
	if tenshiGame.pauseCursor != 1 {
		t.Fatalf("expected pauseCursor=1 (RESTART STAGE), got %d", tenshiGame.pauseCursor)
	}
	s.press(input.BtnStart) // BtnStart also confirms Pause menu selection!
	s.run(0, 2)
	if tenshiGame.paused || tenshiGame.pauseShown || tenshiGame.stageStars != 0 || s.host.VDP.WinYCells != 3 {
		t.Fatalf("expected RESTART STAGE to unpause, reset stars, and restore 3-row HUD dock, got paused=%v shown=%v stars=%d winY=%d",
			tenshiGame.paused, tenshiGame.pauseShown, tenshiGame.stageStars, s.host.VDP.WinYCells)
	}

	// Option 2: STAGE SELECT pre-selects current stageIdx and returns cleanly to Starlight Map.
	s.press(input.BtnStart)
	s.press(input.BtnDown)
	s.press(input.BtnDown)
	if tenshiGame.pauseCursor != 2 {
		t.Fatalf("expected pauseCursor=2 (STAGE SELECT), got %d", tenshiGame.pauseCursor)
	}
	s.press(input.BtnA)
	s.waitSceneReady(modeStageSelect, 120)
	if tenshiGame.stageSelectCursor != 1 {
		t.Fatalf("expected Pause -> STAGE SELECT to pre-select current stage 1, got %d", tenshiGame.stageSelectCursor)
	}

	// 4. Game Over & unlimited friendly CONTINUE.
	tenshiGame.stageSelectCursor = 0
	s.press(input.BtnA)
	s.waitSceneReady(modePlay, 120)
	tenshiGame.lives = 1
	tenshiGame.hp = 1
	tenshiGame.invulnTimer = 0
	tenshiGame.damagePlayer(100)
	if tenshiGame.deathTimer == 0 {
		t.Fatal("expected lethal damage to start deathTimer")
	}
	s.waitSceneReady(modeGameOver, 180)
	s.run(0, 24)
	if n := s.nonBlack(); n < 15000 {
		t.Fatalf("Game Over screen looks blank: %d lit pixels", n)
	}
	s.qaShot("13_game_over.png")

	s.press(input.BtnDown)
	if tenshiGame.gameOverCursor != 1 {
		t.Fatalf("expected gameOverCursor=1, got %d", tenshiGame.gameOverCursor)
	}
	s.press(input.BtnUp)
	if tenshiGame.gameOverCursor != 0 {
		t.Fatalf("expected gameOverCursor=0 (CONTINUE), got %d", tenshiGame.gameOverCursor)
	}
	s.press(input.BtnA)
	s.waitSceneReady(modePlay, 120)
	if tenshiGame.lives != startLives || tenshiGame.hp != maxHP {
		t.Fatalf("expected Game Over CONTINUE to restore lives=%d hp=%d, got lives=%d hp=%d",
			startLives, maxHP, tenshiGame.lives, tenshiGame.hp)
	}
}

// TestMenusAndSRAMRegressions covers Title Erase Save modal, Pause BtnB/fade-freeze,
// and SRAM backup recovery + self-healing + field clamping.
func TestMenusAndSRAMRegressions(t *testing.T) {
	t.Run("TitleEraseSaveModalFlow", func(t *testing.T) {
		sramPath := filepath.Join(t.TempDir(), "erase.srm")
		seedSRAM := engine.NewDesktopSRAMState(sramPath)
		engine.SetActiveDesktopSRAM(seedSRAM)
		tenshiGame.save = saveData{unlockedStage: 3, clearedMask: 0x03, lastPlayedStage: 2, bestScoreDiv10: 500}
		tenshiGame.flushSave()

		s := newShowcaseWithSRAMFile(t, sramPath)
		s.waitSceneReady(modeTitle, 60)
		// Move cursor to row 2 (NEW GAME) and press BtnA -> opens erase confirmation modal.
		s.press(input.BtnDown)
		s.press(input.BtnDown)
		s.press(input.BtnA)
		if !tenshiGame.titleConfirmErase {
			t.Fatal("expected NEW GAME with existing save to open titleConfirmErase modal")
		}
		// Pressing BtnB cancels cleanly without erasing.
		s.press(input.BtnB)
		if tenshiGame.titleConfirmErase || !tenshiGame.hasExistingSave() {
			t.Fatalf("expected BtnB to cancel erase modal, got confirm=%v hasSave=%v",
				tenshiGame.titleConfirmErase, tenshiGame.hasExistingSave())
		}
		// Re-open, select YES (cursor 1), and confirm -> erases SRAM and transitions to cutIntro!
		s.press(input.BtnA)
		s.press(input.BtnRight)
		if tenshiGame.titleEraseCursor != 1 {
			t.Fatalf("expected titleEraseCursor=1 (YES), got %d", tenshiGame.titleEraseCursor)
		}
		s.press(input.BtnA)
		if tenshiGame.hasExistingSave() || !director.Transitioning() {
			t.Fatalf("expected YES to erase save and start intro transition, got hasSave=%v trans=%v",
				tenshiGame.hasExistingSave(), director.Transitioning())
		}
	})

	t.Run("PauseBtnBAndFadeOutFreeze", func(t *testing.T) {
		s := newShowcase(t)
		s.startStageDirect(0)
		s.press(input.BtnStart)
		if !tenshiGame.paused {
			t.Fatal("expected paused=true")
		}
		// BtnB resumes cleanly.
		s.press(input.BtnB)
		if tenshiGame.paused {
			t.Fatal("expected BtnB to unpause gameplay")
		}
		// Pause -> STAGE SELECT freezes player position during fade-out!
		s.press(input.BtnStart)
		s.press(input.BtnDown)
		s.press(input.BtnDown)
		pxBefore := paprikaBody.X
		s.step(input.BtnA)
		s.run(input.BtnRight, 6)
		if paprikaBody.X != pxBefore {
			t.Fatalf("gameplay moved during fade-out transition: X %d -> %d", pxBefore, paprikaBody.X)
		}
	})

	t.Run("SRAMBackupRecoverySelfHealAndClamping", func(t *testing.T) {
		engine.ResetDefaultDesktopSRAM()
		t.Cleanup(func() { engine.ResetDefaultDesktopSRAM() })
		resetGameGlobals()

		// Save valid data with out-of-range fields to verify clamping + backup recovery.
		tenshiGame.save = saveData{
			unlockedStage:   1, // deliberately lower than clearedMask implies (stage 1..2 cleared -> unlock 3!)
			clearedMask:     0x03,
			lastPlayedStage: 5, // deliberately higher than unlockedStage!
			bestTreats:      [numStages]uint8{99, 25, 0, 0, 0},
			bestScoreDiv10:  420,
		}
		tenshiGame.flushSave()

		// Corrupt primary SRAM slot (bytes 0..15) so SlotStore must recover from BackupBase (64)
		// AND self-heal the primary slot!
		var junk [16]byte
		for i := range junk {
			junk[i] = 0xFF
		}
		if err := sram.Write(0, junk[:]); err != nil {
			t.Fatalf("corrupt primary SRAM: %v", err)
		}

		resetGameGlobals()
		tenshiGame.loadSave()
		if tenshiGame.save.unlockedStage != 3 {
			t.Fatalf("expected clearedMask=0x03 to reconcile unlockedStage=3, got %d", tenshiGame.save.unlockedStage)
		}
		if tenshiGame.save.lastPlayedStage != 3 {
			t.Fatalf("expected lastPlayedStage clamped to unlockedStage=3, got %d", tenshiGame.save.lastPlayedStage)
		}
		if tenshiGame.save.bestTreats[0] != stageStarQuota(0) {
			t.Fatalf("expected bestTreats[0] clamped to quota %d, got %d", stageStarQuota(0), tenshiGame.save.bestTreats[0])
		}
		// Verify SlotStore.Load self-healed primary slot magic back to PAP2!
		var hdr [4]byte
		if err := sram.Read(0, hdr[:]); err != nil {
			t.Fatalf("sram.Read after self-heal: %v", err)
		}
		if hdr != [4]byte{'P', 'A', 'P', '2'} {
			t.Fatalf("expected primary slot self-healed to PAP2, got %q", hdr)
		}
	})
}
