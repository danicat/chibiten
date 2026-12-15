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

import "github.com/danicat/chibiten/sram"

const (
	savePayloadSize        = 12
	totalStarQuota  uint16 = 130
	validStageMask  uint8  = 0x1F
	validSaveFlags  uint8  = saveFlagGameCleared | saveFlagCrown100 | saveFlagAllReunited
)

//chibiten:rodata
var tenshiStore = sram.SlotStore{
	BaseOffset:  0,
	BackupBase:  64,
	SlotStride:  32,
	PayloadSize: savePayloadSize,
	SlotCount:   1,
	Version:     2,
	Magic:       [4]byte{'P', 'A', 'P', '2'},
}

func stageStarQuota(stageIdx uint8) uint8 {
	return getStageDesc(stageIdx).starQuota
}

func (g *chibiTenshiGame) initSaveDefaults() {
	g.save = saveData{
		unlockedStage:   1,
		lastPlayedStage: 1,
	}
}

func (g *chibiTenshiGame) loadSave() {
	g.initSaveDefaults()

	var buf [savePayloadSize]byte
	n, ok, err := tenshiStore.Load(0, buf[:])
	if err != nil || !ok || n < savePayloadSize {
		return
	}

	unlocked := buf[0]
	if unlocked < 1 {
		unlocked = 1
	} else if unlocked > numStages {
		unlocked = numStages
	}

	cleared := buf[1] & validStageMask
	// Ensure unlockedStage is always >= next stage after highest cleared stage.
	for i := range uint8(numStages) {
		if (cleared & (uint8(1) << i)) != 0 {
			need := i + 2
			if need > numStages {
				need = numStages
			}
			if need > unlocked {
				unlocked = need
			}
		}
	}
	g.save.unlockedStage = unlocked
	g.save.clearedMask = cleared
	g.save.flags = buf[2] & validSaveFlags
	g.save.upgrades = (buf[2] >> 4) & validUpgradeMask

	lastPlayed := buf[3]
	if lastPlayed < 1 {
		lastPlayed = 1
	} else if lastPlayed > unlocked {
		lastPlayed = unlocked
	}
	g.save.lastPlayedStage = lastPlayed

	for i := range uint8(numStages) {
		treats := buf[4+i]
		quota := stageStarQuota(i)
		if treats > quota {
			treats = quota
		}
		g.save.bestTreats[i] = treats
	}

	g.save.bestScoreDiv10 = (uint16(buf[9]) << 8) | uint16(buf[10])

	if g.totalBestStars() >= totalStarQuota {
		g.save.flags |= saveFlagCrown100
	} else {
		g.save.flags &^= saveFlagCrown100
	}
}

func (g *chibiTenshiGame) flushSave() {
	var buf [savePayloadSize]byte
	buf[0] = g.save.unlockedStage
	buf[1] = g.save.clearedMask
	buf[2] = (g.save.flags & validSaveFlags) | ((g.save.upgrades & validUpgradeMask) << 4)
	buf[3] = g.save.lastPlayedStage
	for i := range g.save.bestTreats {
		buf[4+i] = g.save.bestTreats[i]
	}
	buf[9] = byte(g.save.bestScoreDiv10 >> 8)
	buf[10] = byte(g.save.bestScoreDiv10)
	buf[11] = 0
	g.saveWriteFailed = tenshiStore.Save(0, buf[:]) != nil
}

func (g *chibiTenshiGame) eraseSave() {
	g.initSaveDefaults()
	g.saveWriteFailed = tenshiStore.Erase(0) != nil
}

func (g *chibiTenshiGame) hasExistingSave() bool {
	return g.save.clearedMask != 0 ||
		g.totalBestStars() > 0 ||
		g.save.unlockedStage > 1 ||
		g.save.flags != 0 ||
		g.save.upgrades != 0 ||
		g.save.bestScoreDiv10 > 0
}

func (g *chibiTenshiGame) totalBestStars() uint16 {
	var total uint16
	for i := range g.save.bestTreats {
		total += uint16(g.save.bestTreats[i])
	}
	return total
}

func (g *chibiTenshiGame) updateStageBestRecords() {
	if g.stageIdx < numStages {
		stars := g.stageStars
		quota := stageStarQuota(g.stageIdx)
		if stars > quota {
			stars = quota
		}
		if stars > g.save.bestTreats[g.stageIdx] {
			g.save.bestTreats[g.stageIdx] = stars
		}
	}

	scoreDiv10 := div10u32(g.score)
	if scoreDiv10 > g.save.bestScoreDiv10 {
		g.save.bestScoreDiv10 = scoreDiv10
	}

	if g.totalBestStars() >= totalStarQuota {
		g.save.flags |= saveFlagCrown100
	}
}

func (g *chibiTenshiGame) recordStageClearSave() {
	if g.stageIdx >= numStages {
		return
	}

	g.save.clearedMask |= uint8(1) << g.stageIdx

	nextStage := min(g.stageIdx+2, numStages)
	if nextStage > g.save.unlockedStage {
		g.save.unlockedStage = nextStage
	}
	g.save.lastPlayedStage = nextStage

	var milestoneMask uint8
	switch g.stageIdx {
	case 0:
		milestoneMask = upgStarClaws
	case 1:
		milestoneMask = upgTwinHalo
	case 2:
		milestoneMask = upgPounceLunge
	case 3:
		milestoneMask = upgSeraphWave
	}
	if milestoneMask != 0 && (g.save.upgrades&milestoneMask) == 0 {
		g.save.upgrades |= milestoneMask
		g.abilityBannerID = milestoneMask
		g.abilityBannerTimer = 150
	}

	if g.stageIdx == numStages-1 {
		g.save.flags |= saveFlagGameCleared
	}
	desc := getStageDesc(g.stageIdx)
	bothPresent := desc != nil && desc.shoyuX >= 0 && desc.sophieX >= 0
	if g.npcSpoken[0] && g.npcSpoken[1] && (g.stageIdx == numStages-1 || bothPresent) {
		g.save.flags |= saveFlagAllReunited
	}

	g.updateStageBestRecords()
	g.flushSave()
}

func (g *chibiTenshiGame) grantUpgrade(mask uint8) bool {
	added := (mask & validUpgradeMask) &^ g.save.upgrades
	if added == 0 {
		return false
	}
	g.save.upgrades |= added
	g.flushSave()
	return true
}

func (g *chibiTenshiGame) unlockAbility(mask uint8, fx, fy int16) bool {
	if !g.grantUpgrade(mask) {
		return false
	}
	g.abilityBannerID = mask & validUpgradeMask
	g.abilityBannerTimer = 150
	g.addScore(500)
	playSFX(sfxAbilityUnlock)
	g.spawnParticle(fx-8, fy-4, -1, -1, 24, partSparkle)
	g.spawnParticle(fx+8, fy-4, 1, -1, 24, partSparkle)
	g.spawnParticle(fx, fy-12, 0, -1, 30, partHeart)
	return true
}

func (g *chibiTenshiGame) recordProgressSave() {
	if g.stageIdx >= numStages {
		return
	}
	g.save.lastPlayedStage = g.stageIdx + 1
	g.updateStageBestRecords()
	g.flushSave()
}
