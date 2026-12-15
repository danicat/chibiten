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

import "github.com/danicat/chibiten"

var (
	lastPaprikaKey  uint16 = 0xFFFF
	lastShoyuKey    uint8  = 0xFF
	lastSophieKey   uint8  = 0xFF
	lastBossDMAKey  uint16 = 0xFFFF
	lastPortraitKey uint8  = 0xFF
)

//chibiten:rodata
var catGirlDMAOff = [8]uint16{0, 1152, 2304, 3456, 4608, 5760, 6912, 8064}

//chibiten:rodata
var pureCatDMAOff = [8]uint16{0, 1344, 2688, 4032, 5376, 6720, 8064, 9408}

//chibiten:rodata
var compDMAOff = [8]uint16{0, 640, 1280, 1920, 2560, 3200, 3840, 4480}

//chibiten:rodata
var kingGrumbleDMAOff = [12]uint16{0, 960, 1920, 2880, 3840, 4800, 5760, 6720, 7680, 8640, 9600, 10560}

//chibiten:rodata
var ticktockDMAOff = [14]uint16{0, 1152, 2304, 3456, 4608, 5760, 6912, 8064, 9216, 10368, 11520, 12672, 13824, 14976}

//chibiten:rodata
var countNemuDMAOff = [16]uint16{0, 1792, 3584, 5376, 7168, 8960, 10752, 12544, 14336, 16128, 17920, 19712, 21504, 23296, 25088, 26880}

//chibiten:rodata
var honeybellDMAOff = [12]uint16{0, 1152, 2304, 3456, 4608, 5760, 6912, 8064, 9216, 10368, 11520, 12672}

// loadChibiTenshiAssets bulk-loads Stage 1 palettes, static tiles, and initial dynamic slots.
// Call inside scr.BeginBulkLoad() / scr.EndBulkLoad().
func loadChibiTenshiAssets(scr *chibiten.Screen) {
	for i := uint8(0); i < 16; i++ {
		scr.SetPaletteColor(0, i, artPal0[i][0], artPal0[i][1], artPal0[i][2])
		scr.SetPaletteColor(1, i, artPal1[i][0], artPal1[i][1], artPal1[i][2])
		scr.SetPaletteColor(2, i, artPal2[i][0], artPal2[i][1], artPal2[i][2])
		scr.SetPaletteColor(3, i, artPal3[i][0], artPal3[i][1], artPal3[i][2])
	}
	scr.LoadTilesBulk(1, artStaticTiles)
	// Seed initial dynamic slots so frame 0 is immediately valid.
	scr.QueueTileDMA(tileSlotPaprika, paprikaGirlIdleData, 0, 36)
	scr.QueueTileDMA(tileSlotShoyu, shoyuFrameData, 0, 20)
	scr.QueueTileDMA(tileSlotSophie, sophieFrameData, 0, 20)
	lastPaprikaKey = 0
	lastShoyuKey = 0
	lastSophieKey = 0
	lastPortraitKey = 0xFF
}

// loadSharedExtAssets bulk-loads the resident shared extended tile banks
// (VRAM 833..1024 shared ext and 712..755 v2 combat/NPC/HUD).
func loadSharedExtAssets(scr *chibiten.Screen) {
	scr.LoadTilesBulk(tileDlgBoxTL, artSharedExtTiles)
	scr.LoadTilesBulk(tileClawSlash0, artCombatV2Tiles)
}

// loadEnemyAssets bulk-loads all 222 static enemy tiles into VRAM 1025..1246 at boot.
func loadEnemyAssets(scr *chibiten.Screen) {
	scr.LoadTilesBulk(tileEnemyGrumble, artEnemiesTiles)
}

// loadBossFXForStage loads the active stage boss FX bank into VRAM tileBossFXBase (1303)
// and seeds frame 0 of that stage's boss into tileSlotBoss (1247).
// Call inside scr.BeginBulkLoad() / scr.EndBulkLoad().
func loadBossFXForStage(scr *chibiten.Screen, stageIdx uint8) {
	switch stageIdx {
	case 0: // Stage 1: King Grumblepuff (16 tiles)
		scr.LoadTilesBulk(tileBossFXBase, bossFXKingGrumble)
		seedBossVRAM(scr, bossKingGrumble, 0)
	case 1: // Stage 2: Queen Honeybell (16 tiles)
		scr.LoadTilesBulk(tileBossFXBase, bossFXHoneybell)
		seedBossVRAM(scr, bossHoneybell, 0)
	case 2: // Stage 3: Captain Ticktock (16 tiles)
		scr.LoadTilesBulk(tileBossFXBase, bossFXTicktock)
		seedBossVRAM(scr, bossTicktock, 0)
	case 4: // Stage 5: Count Nemu (32 tiles)
		scr.LoadTilesBulk(tileBossFXBase, bossFXCountNemu)
		seedBossVRAM(scr, bossCountNemu, 0)
	default:
		resetBossDMA()
	}
}

// seedBossVRAMForStage ensures tileSlotBoss holds frame 0 of stageIdx's boss when already loaded.
func seedBossVRAMForStage(scr *chibiten.Screen, stageIdx uint8) {
	switch stageIdx {
	case 0:
		seedBossVRAM(scr, bossKingGrumble, 0)
	case 1:
		seedBossVRAM(scr, bossHoneybell, 0)
	case 2:
		seedBossVRAM(scr, bossTicktock, 0)
	case 4:
		seedBossVRAM(scr, bossCountNemu, 0)
	}
}

// resetBossDMA invalidates the cached boss DMA key on stage enter or boss switch.
func resetBossDMA() {
	lastBossDMAKey = 0xFFFF
}

// bossWrapMod12 reduces v to 0..11 using binary subtraction (zero DIVU.W on 68000).
func bossWrapMod12(v uint8) uint8 {
	if v >= 192 {
		v -= 192
	}
	if v >= 96 {
		v -= 96
	}
	if v >= 48 {
		v -= 48
	}
	if v >= 24 {
		v -= 24
	}
	if v >= 12 {
		v -= 12
	}
	return v
}

// bossWrapMod14 reduces v to 0..13 using binary subtraction (zero DIVU.W on 68000).
func bossWrapMod14(v uint8) uint8 {
	if v >= 224 {
		v -= 224
	}
	if v >= 112 {
		v -= 112
	}
	if v >= 56 {
		v -= 56
	}
	if v >= 28 {
		v -= 28
	}
	if v >= 14 {
		v -= 14
	}
	return v
}

// seedBossVRAM queues bossKind's frameIdx into tileSlotBoss if not already resident.
// Call inside scr.BeginBulkLoad() / scr.EndBulkLoad() before cutscenes, credits, or boss stages.
func seedBossVRAM(scr *chibiten.Screen, bossKind, frameIdx uint8) {
	switch bossKind {
	case bossKingGrumble:
		idx := bossWrapMod12(frameIdx)
		key := uint16(0x0100) | uint16(idx)
		if key != lastBossDMAKey {
			lastBossDMAKey = key
			scr.QueueTileDMA(tileSlotBoss, kingGrumbleFrames, kingGrumbleDMAOff[idx], 30)
		}
	case bossTicktock:
		idx := bossWrapMod14(frameIdx)
		key := uint16(0x0200) | uint16(idx)
		if key != lastBossDMAKey {
			lastBossDMAKey = key
			scr.QueueTileDMA(tileSlotBoss, captainTicktockFrames, ticktockDMAOff[idx], 36)
		}
	case bossCountNemu:
		idx := frameIdx & 15
		key := uint16(0x0300) | uint16(idx)
		if key != lastBossDMAKey {
			lastBossDMAKey = key
			scr.QueueTileDMA(tileSlotBoss, countNemuFrames, countNemuDMAOff[idx], 56)
		}
	case bossHoneybell:
		idx := bossWrapMod12(frameIdx)
		key := uint16(0x0400) | uint16(idx)
		if key != lastBossDMAKey {
			lastBossDMAKey = key
			scr.QueueTileDMA(tileSlotBoss, queenHoneybellFrames, honeybellDMAOff[idx], 36)
		}
	}
}

// queuePaprikaDMA streams the active Paprika frame into tileSlotPaprika when its cache key changes.
// Single source of truth shared by gameplay, dialogue, title, cutscene, and credits renderers.
func queuePaprikaDMA(scr *chibiten.Screen, form, act, animIdx uint8, carrying bool) {
	var bank string
	var idx uint8
	if form == formPureCat {
		if carrying {
			switch act {
			case actRun:
				bank = paprikaCatCarryRunData
				idx = animIdx & 7
			case actJump:
				bank = paprikaCatCarryJumpData
				idx = animIdx
				if idx >= 6 {
					idx = 5
				}
			default:
				bank = paprikaCatCarryIdleData
				idx = animIdx & 7
			}
		} else {
			switch act {
			case actRun:
				bank = paprikaCatRunData
				idx = animIdx & 7
			case actJump:
				bank = paprikaCatJumpData
				idx = animIdx
				if idx >= 6 {
					idx = 5
				}
			case actAttack:
				bank = paprikaCatAttackData
				idx = animIdx
				if idx >= 6 {
					idx = 5
				}
			default:
				bank = paprikaCatIdleData
				idx = animIdx & 7
			}
		}
		key := uint16(0x0100) | uint16(act)<<4 | uint16(idx)
		if carrying {
			key |= 0x0200
		}
		if key != lastPaprikaKey {
			lastPaprikaKey = key
			scr.QueueTileDMA(tileSlotPaprika, bank, pureCatDMAOff[idx], 42)
		}
		return
	}

	switch act {
	case actRun:
		bank = paprikaGirlRunData
		idx = animIdx & 7
	case actJump:
		bank = paprikaGirlJumpData
		idx = animIdx & 7
	case actHappy:
		bank = paprikaGirlHappyData
		idx = animIdx & 3
	case actHurt:
		bank = paprikaGirlHurtData
		idx = animIdx & 1
	case actAttack:
		bank = paprikaGirlAttackData
		idx = animIdx
		if idx >= 6 {
			idx = 5
		}
	case actWoah:
		bank = paprikaGirlWoahData
		idx = animIdx & 3
	default:
		bank = paprikaGirlIdleData
		idx = animIdx & 7
	}
	key := uint16(act)<<4 | uint16(idx)
	if key != lastPaprikaKey {
		lastPaprikaKey = key
		scr.QueueTileDMA(tileSlotPaprika, bank, catGirlDMAOff[idx], 36)
	}
}

// emitPaprikaSAT emits Paprika's 4 hardware SAT sprites using the form currently resident in
// tileSlotPaprika (derived strictly from lastPaprikaKey bit 8 so deferred DMA never mixes
// 48x48 Cat-Girl SAT layout with 56x48 Pure Cat VRAM tiles).
func emitPaprikaSAT(scr *chibiten.Screen, cx, footY int16, flip, prio bool) {
	if (lastPaprikaKey & 0x0100) != 0 {
		base := tileSlotPaprika | 0x2000 // Palette 1
		if prio {
			base |= 0x8000
		}
		if flip {
			base |= sprAttrHFlip
		}
		x := cx - pureCatW/2
		y := footY - pureCatH
		if !flip {
			scr.AddSpriteRaw(x, y, sprSize4x4, base)
			scr.AddSpriteRaw(x+32, y, sprSize3x4, base+16)
			scr.AddSpriteRaw(x, y+32, sprSize4x2, base+28)
			scr.AddSpriteRaw(x+32, y+32, sprSize3x2, base+36)
		} else {
			scr.AddSpriteRaw(x+24, y, sprSize4x4, base)
			scr.AddSpriteRaw(x, y, sprSize3x4, base+16)
			scr.AddSpriteRaw(x+24, y+32, sprSize4x2, base+28)
			scr.AddSpriteRaw(x, y+32, sprSize3x2, base+36)
		}
		return
	}

	base := tileSlotPaprika | 0x2000 // Palette 1
	if prio {
		base |= 0x8000
	}
	if flip {
		base |= sprAttrHFlip
	}
	x := cx - catGirlW/2
	y := footY - catGirlH
	if !flip {
		scr.AddSpriteRaw(x, y, sprSize4x4, base)
		scr.AddSpriteRaw(x+32, y, sprSize2x4, base+16)
		scr.AddSpriteRaw(x, y+32, sprSize4x2, base+24)
		scr.AddSpriteRaw(x+32, y+32, sprSize2x2, base+32)
	} else {
		scr.AddSpriteRaw(x+16, y, sprSize4x4, base)
		scr.AddSpriteRaw(x, y, sprSize2x4, base+16)
		scr.AddSpriteRaw(x+16, y+32, sprSize4x2, base+24)
		scr.AddSpriteRaw(x, y+32, sprSize2x2, base+32)
	}
}

// drawPaprika draws Paprika in form at screen-space position (cx, footY)
// using dynamic VBlank-DMA streaming for 6-8 frames per action.
func drawPaprika(scr *chibiten.Screen, form uint8, cx, footY int16, act, animIdx uint8, flip, carrying bool) {
	queuePaprikaDMA(scr, form, act, animIdx, carrying)
	emitPaprikaSAT(scr, cx, footY, flip, true)
}

func drawCompanionSAT(scr *chibiten.Screen, slot uint16, x, y int16, flip, prio bool) {
	attr := slot | 0x4000 // Palette 2
	if prio {
		attr |= 0x8000
	}
	if flip {
		attr |= sprAttrHFlip
		scr.AddSpriteRaw(x+8, y, sprSize4x4, attr)
		scr.AddSpriteRaw(x, y, sprSize1x4, attr+16)
		return
	}
	scr.AddSpriteRaw(x, y, sprSize4x4, attr)
	scr.AddSpriteRaw(x+32, y, sprSize1x4, attr+16)
}

func drawShoyu(scr *chibiten.Screen, x, y int16, frameIdx uint8, flip, prio bool) {
	idx := frameIdx & 7
	if idx != lastShoyuKey && scr.PendingDMABytes() == 0 {
		lastShoyuKey = idx
		scr.QueueTileDMA(tileSlotShoyu, shoyuFrameData, compDMAOff[idx], 20)
	}
	drawCompanionSAT(scr, tileSlotShoyu, x, y, flip, prio)
}

func drawSophie(scr *chibiten.Screen, x, y int16, frameIdx uint8, flip, prio bool) {
	idx := frameIdx & 7
	if idx != lastSophieKey && scr.PendingDMABytes() == 0 {
		lastSophieKey = idx
		scr.QueueTileDMA(tileSlotSophie, sophieFrameData, compDMAOff[idx], 20)
	}
	drawCompanionSAT(scr, tileSlotSophie, x, y, flip, prio)
}

func drawFoodBowl(scr *chibiten.Screen, x, y int16, frame uint8, prio bool) {
	tile := tileFoodBowl0
	if (frame & 1) != 0 {
		tile = tileFoodBowl1
	}
	scr.AddSprite(x, y, tile, 2, 2, 2, false, false, prio)
}

func drawPaperBall(scr *chibiten.Screen, x, y int16, frame uint8, prio bool) {
	tile := tilePaperBall0
	if (frame & 1) != 0 {
		tile = tilePaperBall1
	}
	scr.AddSprite(x, y, tile, 2, 2, 2, false, false, prio)
}

func drawStarTreat(scr *chibiten.Screen, x, y int16, frame uint8, prio bool) {
	tile := tileStarTreat0
	if (frame & 1) != 0 {
		tile = tileStarTreat1
	}
	scr.AddSprite(x, y, tile, 2, 2, 2, false, false, prio)
}

// drawTitleBanner stamps the 22x8 (176x64) 16-bit arcade CHIBI TENSHI logo
// with angel wings, golden halo, and sparkles onto PlaneA at tile (tx, ty).
func drawTitleBanner(scr *chibiten.Screen, tx, ty uint8) {
	for ry := uint8(0); ry < 8; ry++ {
		for rx := uint8(0); rx < 22; rx++ {
			t := titleLogoMap[ry][rx]
			if t != 0 {
				scr.SetTile(chibiten.PlaneA, tx+rx, ty+ry, t, 2, false, false, true)
			}
		}
	}
}

// drawBossSprite streams the active boss frame into tileSlotBoss when changed and allowDMA is true,
// then emits the 4 hardware sprites with exact mirrored HFlip offsets (Universal Pal 2).
func drawBossSprite(scr *chibiten.Screen, bossKind uint8, x, y int16, frameIdx uint8, flip, allowDMA, prio bool) {
	if allowDMA {
		seedBossVRAM(scr, bossKind, frameIdx)
	}
	base := tileSlotBoss
	switch bossKind {
	case bossKingGrumble: // 48x40, 30 tiles/frame
		if !flip {
			scr.AddSprite(x, y, base, 4, 4, 2, false, false, prio)
			scr.AddSprite(x+32, y, base+16, 2, 4, 2, false, false, prio)
			scr.AddSprite(x, y+32, base+24, 4, 1, 2, false, false, prio)
			scr.AddSprite(x+32, y+32, base+28, 2, 1, 2, false, false, prio)
		} else {
			scr.AddSprite(x+16, y, base, 4, 4, 2, true, false, prio)
			scr.AddSprite(x, y, base+16, 2, 4, 2, true, false, prio)
			scr.AddSprite(x+16, y+32, base+24, 4, 1, 2, true, false, prio)
			scr.AddSprite(x, y+32, base+28, 2, 1, 2, true, false, prio)
		}
	case bossTicktock, bossHoneybell: // 48x48, 36 tiles/frame
		if !flip {
			scr.AddSprite(x, y, base, 4, 4, 2, false, false, prio)
			scr.AddSprite(x+32, y, base+16, 2, 4, 2, false, false, prio)
			scr.AddSprite(x, y+32, base+24, 4, 2, 2, false, false, prio)
			scr.AddSprite(x+32, y+32, base+32, 2, 2, 2, false, false, prio)
		} else {
			scr.AddSprite(x+16, y, base, 4, 4, 2, true, false, prio)
			scr.AddSprite(x, y, base+16, 2, 4, 2, true, false, prio)
			scr.AddSprite(x+16, y+32, base+24, 4, 2, 2, true, false, prio)
			scr.AddSprite(x, y+32, base+32, 2, 2, 2, true, false, prio)
		}
	case bossCountNemu: // 64x56, 56 tiles/frame
		if !flip {
			scr.AddSprite(x, y, base, 4, 4, 2, false, false, prio)
			scr.AddSprite(x+32, y, base+16, 4, 4, 2, false, false, prio)
			scr.AddSprite(x, y+32, base+32, 4, 3, 2, false, false, prio)
			scr.AddSprite(x+32, y+32, base+44, 4, 3, 2, false, false, prio)
		} else {
			scr.AddSprite(x+32, y, base, 4, 4, 2, true, false, prio)
			scr.AddSprite(x, y, base+16, 4, 4, 2, true, false, prio)
			scr.AddSprite(x+32, y+32, base+32, 4, 3, 2, true, false, prio)
			scr.AddSprite(x, y+32, base+44, 4, 3, 2, true, false, prio)
		}
	}
}

// drawBossFXSprite emits a stage-loaded boss FX sprite from tileBossFXBase (1303, Pal 2).
//
//	bossKind 1 (King Grumblepuff): fxKind 0=shockwave(16x16x2), 1=raindrop(8x8x2), 2=crown(16x16x1)
//	bossKind 2 (Captain Ticktock): fxKind 0=anchor-bell(16x16x2), 1=ember(8x8x2), 2=windup-key(16x16x1)
//	bossKind 3 (Count Nemu):       fxKind 0=pillow(16x16x2), 1=alarm(16x16x2), 2=reticle(16x16x2), 3=nightcap(16x16x2)
//	bossKind 4 (Queen Honeybell):  fxKind 0=honeycomb(16x16x2), 1=nectar(8x8x2), 2=crown(16x16x1)
func drawBossFXSprite(scr *chibiten.Screen, bossKind, fxKind uint8, x, y int16, frameIdx uint8, flip, prio bool) {
	f := uint16(frameIdx & 1)
	switch bossKind {
	case bossKingGrumble, bossTicktock, bossHoneybell: // Shared 16-tile FX slot layout
		switch fxKind {
		case 0:
			scr.AddSprite(x, y, tileBossFXBase+(f<<2), 2, 2, 2, flip, false, prio)
		case 1:
			scr.AddSprite(x, y, tileBossFXBase+8+f, 1, 1, 2, flip, false, prio)
		case 2:
			scr.AddSprite(x, y, tileBossFXBase+10, 2, 2, 2, flip, false, prio)
		}
	case bossCountNemu: // 32-tile FX bank: 4 x 16x16x2f
		if fxKind < 4 {
			scr.AddSprite(x, y, tileBossFXBase+(uint16(fxKind)<<3)+(f<<2), 2, 2, 2, flip, false, prio)
		}
	}
}

// drawBounceCloud draws the 32x16 Bounce Cloud gizmo (state: 0=idle, 1=compressed, 2=rebound).
func drawBounceCloud(scr *chibiten.Screen, x, y int16, state uint8, prio bool) {
	if state >= 3 {
		state = 0
	}
	tile := tileBounceCloud0 + (uint16(state) << 3)
	scr.AddSprite(x, y, tile, 4, 2, 2, false, false, prio)
}

// drawMovingPlat draws the 48x16 gilded cloud-raft Moving Platform with flapping angel wing-tips.
func drawMovingPlat(scr *chibiten.Screen, x, y int16, frame uint8, prio bool) {
	var wy int16
	switch (frame >> 2) & 3 {
	case 1:
		wy = -2
	case 2:
		wy = -1
	}
	scr.AddSprite(x, y, tileMovePlat0, 2, 2, 2, false, false, prio)
	scr.AddSprite(x+16, y, tileMovePlat0+4, 2, 2, 2, false, false, prio)
	scr.AddSprite(x+32, y, tileMovePlat0+8, 2, 2, 2, false, false, prio)
	scr.AddSprite(x-12, y+wy, tileMovePlat0+12, 2, 2, 2, false, false, prio)
	scr.AddSprite(x+44, y+wy, tileMovePlat0+12, 2, 2, 2, true, false, prio)
}

// drawCheckpointShrine draws the 32x32 cat-eared stone Checkpoint Lantern Shrine (unlit or lit).
func drawCheckpointShrine(scr *chibiten.Screen, x, y int16, lit bool, prio bool) {
	tile := tileCheckpoint0
	if lit {
		tile = tileCheckpoint0 + 16
	}
	scr.AddSprite(x, y, tile, 4, 4, 2, false, false, prio)
}

// drawStageBadge draws one of the 5 Stage Select 16x16 biome badges (stageIdx 0..4).
func drawStageBadge(scr *chibiten.Screen, stageIdx uint8, x, y int16, prio bool) {
	if stageIdx >= 5 {
		stageIdx = 0
	}
	tile := tileStageBadgeBase + (uint16(stageIdx) << 2)
	scr.AddSprite(x, y, tile, 2, 2, 2, false, false, prio)
}

// drawCrown100 draws the 16x16 100% completion jeweled golden crown.
func drawCrown100(scr *chibiten.Screen, x, y int16, prio bool) {
	scr.AddSprite(x, y, tileCrown100, 2, 2, 2, false, false, prio)
}

const (
	sprAttrPal1Prio uint16 = 0xA000
)

// resetPortraitDMA invalidates the cached portrait DMA key on dialogue or scene reset.
func resetPortraitDMA() {
	lastPortraitKey = 0xFF
}

// drawDialoguePortrait streams speakerID's 48x64 (6x8 tile = 48 tiles) anime bust portrait into
// tileSlotPortrait only when speaker or talk-frame changes, then emits 4 priority-high HW SAT
// sprites (4x4, 2x4, 4x4, 2x4) at (x, y). speakerID 0 (Narrator) or unknown IDs draw nothing.
func drawDialoguePortrait(scr *chibiten.Screen, speakerID uint8, talking bool, x, y int16, frame uint8) {
	if speakerID < speakerPaprika || speakerID > speakerHoneybell {
		return
	}
	pFrame := uint8(0)
	if talking && ((frame>>3)&1) != 0 {
		pFrame = 1
	}
	idx := ((speakerID - 1) << 1) | pFrame
	if idx != lastPortraitKey {
		lastPortraitKey = idx
		scr.QueueTileDMA(tileSlotPortrait, portraitFrameData, portraitDMAOff[idx], 48)
	}
	base := tileSlotPortrait | sprAttrPal2Prio
	if speakerID == speakerPaprika {
		base = tileSlotPortrait | sprAttrPal1Prio
	}
	scr.AddSpriteRaw(x, y, sprSize4x4, base)
	scr.AddSpriteRaw(x+32, y, sprSize2x4, base+16)
	scr.AddSpriteRaw(x, y+32, sprSize4x4, base+24)
	scr.AddSpriteRaw(x+32, y+32, sprSize2x4, base+40)
}
