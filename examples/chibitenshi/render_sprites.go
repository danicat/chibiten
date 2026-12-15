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
	"github.com/danicat/chibiten/physics"
)

const (
	sprSize1x1 uint8 = 0x00
	sprSize1x4 uint8 = 0x03
	sprSize2x1 uint8 = 0x04
	sprSize2x2 uint8 = 0x05
	sprSize2x4 uint8 = 0x07
	sprSize3x2 uint8 = 0x09
	sprSize3x3 uint8 = 0x0A
	sprSize3x4 uint8 = 0x0B
	sprSize4x2 uint8 = 0x0D
	sprSize4x3 uint8 = 0x0E
	sprSize4x4 uint8 = 0x0F

	sprAttrPal2     uint16 = 0x4000 // Pal 2, prio = false (world sprites pass behind frontal Plane A props)
	sprAttrPal3     uint16 = 0x6000 // Pal 3, prio = false
	sprAttrPal2Prio uint16 = 0xC000
	sprAttrPal3Prio uint16 = 0xE000
	sprAttrHFlip    uint16 = 0x0800
	sprAttrVFlip    uint16 = 0x1000

	// dialogClipY marks the vertical cutoff (4px above Plane A dialogue Row 19 at Y=152)
	// below which world sprites are culled while an in-stage dialogue box is active.
	dialogClipY int16 = 148
)

//chibiten:rodata
var haloSpinOff = [4]uint16{0, 4, 8, 4}

//chibiten:rodata
var enemyTile9 = [4]uint16{0, 9, 18, 27}

//chibiten:rodata
var enemyTile12 = [4]uint16{0, 12, 24, 36}

//chibiten:rodata
var transformDiagTable = [24]int16{
	4, 4, 5, 6, 7, 7, 8, 9, 9, 10, 11, 11,
	12, 13, 14, 14, 15, 16, 16, 17, 18, 18, 19, 20,
}

// drawPlayTransformFX renders a twinkling 8-way 16-bit transformation starburst
// (inner burst expanding into an alternating cardinal/diagonal ring) with zero
// divisions and raw SAT writes so active gameplay stays at 60.00 FPS on 68000.
func drawPlayTransformFX(scr *chibiten.Screen, cx, cy int16, t uint8) {
	if t >= 24 {
		return
	}
	burstAttr := tileTransformSparkle0 | sprAttrPal2
	spAttr := tileSparkle0 | sprAttrPal2
	alt := (t & 2) != 0
	if alt {
		burstAttr = tileTransformSparkle1 | sprAttrPal2
		spAttr = tileSparkle1 | sprAttrPal2
	}
	x0 := cx - 4
	y0 := cy - 4
	if t < 12 {
		scr.AddSpriteRaw(cx-8, cy-8, sprSize2x2, burstAttr)
		r := int16(t) + 6
		if !alt {
			scr.AddSpriteRaw(x0-r, y0, sprSize1x1, spAttr)
			scr.AddSpriteRaw(x0+r, y0, sprSize1x1, spAttr)
		} else {
			scr.AddSpriteRaw(x0, y0-r, sprSize1x1, spAttr)
			scr.AddSpriteRaw(x0, y0+r, sprSize1x1, spAttr)
		}
		return
	}
	if !alt {
		r := int16(t) + 6
		scr.AddSpriteRaw(x0, y0-r, sprSize1x1, spAttr)
		scr.AddSpriteRaw(x0, y0+r, sprSize1x1, spAttr)
		scr.AddSpriteRaw(x0-r, y0, sprSize1x1, spAttr)
		scr.AddSpriteRaw(x0+r, y0, sprSize1x1, spAttr)
	} else {
		diag := transformDiagTable[t]
		scr.AddSpriteRaw(x0-diag, y0-diag, sprSize1x1, spAttr)
		scr.AddSpriteRaw(x0+diag, y0-diag, sprSize1x1, spAttr)
		scr.AddSpriteRaw(x0-diag, y0+diag, sprSize1x1, spAttr)
		scr.AddSpriteRaw(x0+diag, y0+diag, sprSize1x1, spAttr)
	}
}

func particleAttr(kind, life uint8) uint16 {
	switch kind {
	case partFeather:
		if (life & 8) != 0 {
			return tileFeather1 | sprAttrPal2Prio
		}
		return tileFeather0 | sprAttrPal2Prio
	case partHeart:
		return tileHeart | sprAttrPal2Prio
	case partStunStar:
		if (life & 2) != 0 {
			return tileSparkle1 | sprAttrPal2Prio
		}
		return tileSparkle0 | sprAttrPal2Prio
	case partZzz:
		return (tileFontBase + uint16('Z'-32)) | sprAttrPal3Prio
	default:
		if (life & 4) != 0 {
			return tileSparkle1 | sprAttrPal2Prio
		}
		return tileSparkle0 | sprAttrPal2Prio
	}
}

// drawOneCompanion renders one stationary friendly NPC (Shoyu or Sophie) with
// optional VBlank DMA streaming, boss-sideline lock, cheer hop, heart emote,
// interaction prompt, and dialogue-band clipping.
func (g *chibiTenshiGame) drawOneCompanion(
	scr *chibiten.Screen, c *companion, npcID uint8,
	slot uint16, bank string, lastKey *uint8,
	camX, camY, shakeY int16, frame uint16, allowDMA, clipDialog bool,
) {
	sx := c.x - camX
	if uint16(sx+32) >= uint16(chibiten.ScreenWidth+64) {
		return
	}
	cy := c.y - camY + shakeY
	if uint16(cy+16) >= uint16(chibiten.ScreenHeight+64) {
		return
	}
	bossLocked := g.arenaLocked && g.bossActive
	if allowDMA {
		frameIdx := compIdle
		if bossLocked {
			if c.heartTick > 0 || c.cheerTick > 0 {
				frameIdx = compHappy
			}
		} else if c.heartTick > 0 || c.cheerTick > 0 || (!g.arenaLocked && !clipDialog && g.nearNpc == npcID) {
			frameIdx = compHappy + uint8((frame>>4)&1)
		} else if (frame & 127) >= 112 {
			frameIdx = compIdle1
		}
		if frameIdx != *lastKey && scr.PendingDMABytes() == 0 {
			*lastKey = frameIdx
			scr.QueueTileDMA(slot, bank, compDMAOff[frameIdx], 20)
		}
	}
	if c.cheerTick > 0 {
		cy -= 3
	}
	showPrompt := !clipDialog && !g.arenaLocked && !g.cutscene.active && g.nearNpc == npcID
	if showPrompt {
		scr.AddSpriteRaw(sx-4, cy-36+bobTable[(frame>>2)&7], sprSize1x1, (tileNpcPrompt0+uint16((frame>>4)&1))|sprAttrPal2Prio)
	}
	if c.heartTick > 0 {
		hy := cy - 32
		if showPrompt {
			hy = cy - 44
		}
		hy += bobTable[(frame>>2)&7]
		if !clipDialog || hy+8 <= dialogClipY {
			scr.AddSpriteRaw(sx-4, hy, sprSize1x1, tileHeart|sprAttrPal2Prio)
		}
	}
	dx := sx - companionW/2
	dy := cy - companionH + 1
	drawCompanionSAT(scr, slot, dx, dy, c.left, false)
}

// drawCompanions renders stationary friendly NPCs Shoyu and Sophie in one call with
// boss-sideline zero-DMA locking, cheer hops, and bobbing interaction prompt cues.
// Pre-culls absent (x < 0) and off-screen companions to avoid 68000 stack frames on non-NPC frames.
func (g *chibiTenshiGame) drawCompanions(scr *chibiten.Screen, camX, camY, shakeY int16, frame uint16, allowDMA bool) {
	if g.shoyu.x >= 0 && uint16(g.shoyu.x-camX+32) < uint16(chibiten.ScreenWidth+64) && uint16(g.shoyu.y-camY+shakeY+16) < uint16(chibiten.ScreenHeight+64) {
		g.drawOneCompanion(scr, &g.shoyu, 1, tileSlotShoyu, shoyuFrameData, &lastShoyuKey, camX, camY, shakeY, frame, allowDMA, false)
	}
	if g.sophie.x >= 0 && uint16(g.sophie.x-camX+32) < uint16(chibiten.ScreenWidth+64) && uint16(g.sophie.y-camY+shakeY+16) < uint16(chibiten.ScreenHeight+64) {
		g.drawOneCompanion(scr, &g.sophie, 2, tileSlotSophie, sophieFrameData, &lastSophieKey, camX, camY, shakeY, frame, allowDMA, false)
	}
}

// drawPlayParticles renders active gameplay particles with cached camX/camY/shakeY and unsigned bounds checks.
func (g *chibiTenshiGame) drawPlayParticles(scr *chibiten.Screen, camX, camY, shakeY int16) {
	n := min(g.partCount, maxParticles)
	for i := uint8(0); i < n; i++ {
		p := &g.particles[i]
		sx := p.x - camX
		sy := p.y - camY + shakeY
		if uint16(sx+8) >= uint16(chibiten.ScreenWidth+8) || uint16(sy+8) >= uint16(chibiten.ScreenHeight+8) {
			continue
		}
		var attr uint16
		switch p.kind {
		case partFeather:
			if (p.life & 8) != 0 {
				attr = tileFeather1 | sprAttrPal2
			} else {
				attr = tileFeather0 | sprAttrPal2
			}
		case partHeart:
			attr = tileHeart | sprAttrPal2
		case partStunStar:
			if (p.life & 2) != 0 {
				attr = tileSparkle1 | sprAttrPal2
			} else {
				attr = tileSparkle0 | sprAttrPal2
			}
		case partZzz:
			attr = (tileFontBase + uint16('Z'-32)) | sprAttrPal3
		default:
			if (p.life & 4) != 0 {
				attr = tileSparkle1 | sprAttrPal2
			} else {
				attr = tileSparkle0 | sprAttrPal2
			}
		}
		scr.AddSpriteRaw(sx, sy, sprSize1x1, attr)
	}
}

// drawParticles emits floating sparkles, feathers, hearts, stun stars, and sleepy Zzzs
// for non-gameplay scenes (title, cutscenes, game over, credits).
func (g *chibiTenshiGame) drawParticles(scr *chibiten.Screen) {
	if !g.hasParticles || g.partCount == 0 {
		return
	}
	shakeY := int16(0)
	if g.boss.shakeTimer > 0 && (g.frame&1) != 0 {
		shakeY = 2
	}
	g.drawPlayParticles(scr, g.camX, g.camY, shakeY)
}

// drawPlaySprites renders all gameplay sprites and VFX for modePlay while respecting
// the Mega Drive VBlank DMA stagger contract (Paprika on even frames, Boss on odd
// frames, backdrop water animation only when no column or sprite DMA is pending)
// and keeping peak hardware SAT sprites <= 64.
func (g *chibiTenshiGame) drawPlaySprites(scr *chibiten.Screen, streamed bool) {
	if g.cutscene.active && g.cutscene.inStage {
		g.drawPlaySpritesDialog(scr, streamed)
		return
	}

	camX := g.camX
	camY := g.camY
	frame := g.frame
	shakeY := int16(0)
	if g.boss.shakeTimer > 0 && (frame&1) != 0 {
		shakeY = 2
	}

	px := int16(paprikaBody.X>>physics.SubShift9) - camX
	footY := int16(paprikaBody.Y>>physics.SubShift9) + 9 - camY + shakeY

	// 1. Transform burst, Claw Slash, Halo Boomerang, Seraph Crescent, and Particles.
	if g.transformTimer > 0 {
		drawPlayTransformFX(scr, px, footY-18, transformFrames-g.transformTimer)
	}
	if g.scratchTimer > 6 {
		var clawOff uint16
		if g.scratchTimer <= 10 {
			clawOff = 12
		} else if g.scratchTimer <= 14 {
			clawOff = 6
		}
		attr := (tileClawSlash0 + clawOff) | sprAttrPal2
		sx := px + 14
		tipX := sx + 20
		if g.facingLeft {
			sx = px - 38
			tipX = sx - 4
			attr |= sprAttrHFlip
		}
		scr.AddSpriteRaw(sx, footY-26, sprSize3x2, attr)
		if (g.save.upgrades&upgStarClaws) != 0 || g.lungeTimer > 0 {
			spAttr := tileSparkle0 | sprAttrPal2
			if (frame & 2) != 0 {
				spAttr = tileSparkle1 | sprAttrPal2
			}
			scr.AddSpriteRaw(tipX, footY-22, sprSize1x1, spAttr)
		}
	}
	if g.halo.active {
		hx := g.halo.x - camX - 8
		hy := g.halo.y - camY + shakeY - 8
		if uint16(hx+16) < uint16(chibiten.ScreenWidth+16) && uint16(hy+16) < uint16(chibiten.ScreenHeight+16) {
			hAttr := (tileHaloSpin0 + haloSpinOff[(frame>>1)&3]) | sprAttrPal2
			scr.AddSpriteRaw(hx, hy, sprSize2x2, hAttr)
			if g.halo.twinSpin && g.halo.phase == haloHover {
				spAttr := tileSparkle0 | sprAttrPal2
				if (frame & 2) != 0 {
					spAttr = tileSparkle1 | sprAttrPal2
				}
				scr.AddSpriteRaw(hx+4, hy-6, sprSize1x1, spAttr)
			}
		}
	}
	if g.seraph.active {
		sx := g.seraph.x - camX - 8
		sy := g.seraph.y - camY + shakeY - 8
		if uint16(sx+16) < uint16(chibiten.ScreenWidth+16) && uint16(sy+16) < uint16(chibiten.ScreenHeight+16) {
			sOff := uint16(0)
			if (frame & 4) != 0 {
				sOff = 4
			}
			sAttr := (tileSeraphWave0 + sOff) | sprAttrPal2
			if g.seraph.facingLeft {
				sAttr |= sprAttrHFlip
			}
			scr.AddSpriteRaw(sx, sy, sprSize2x2, sAttr)
		}
	}
	if g.hasParticles && g.partCount > 0 {
		g.drawPlayParticles(scr, camX, camY, shakeY)
	}

	// 2. Paprika (DMA-staggered to even frames during boss fights and off column-stream frames).
	if (g.invulnTimer & 4) == 0 {
		allowPaprikaDMA := (!g.bossActive && !streamed) || (g.bossActive && (frame&1) == 0)
		if allowPaprikaDMA {
			var act, animIdx uint8
			if g.form == formCatGirl {
				if g.hurtLockTimer > 0 {
					act = actHurt
					animIdx = uint8((frame >> 2) & 1)
				} else if g.woahTimer > 22 {
					act = actWoah
					animIdx = uint8((frame >> 2) & 1)
				} else if g.woahTimer > 0 {
					act = actWoah
					animIdx = 2 + uint8((frame>>2)&1)
				} else if g.haloThrowAnim > 0 {
					act = actAttack
					if g.haloThrowAnim > 15 {
						animIdx = 0
					} else if g.haloThrowAnim > 12 {
						animIdx = 1
					} else if g.haloThrowAnim > 9 {
						animIdx = 2
					} else if g.haloThrowAnim > 6 {
						animIdx = 3
					} else if g.haloThrowAnim > 3 {
						animIdx = 4
					} else {
						animIdx = 5
					}
				} else if !paprikaBody.Grounded {
					act = actJump
					if g.fluttering {
						animIdx = 4 + uint8((frame>>3)&3)
					} else if paprikaBody.VY < -int16(2<<physics.SubShift9) {
						animIdx = 0
					} else if paprikaBody.VY < int16(1<<physics.SubShift9) {
						animIdx = 1
					} else {
						animIdx = 2 + uint8((frame>>4)&1)
					}
				} else if g.moving {
					act = actRun
					animIdx = g.trotTick >> 2
				} else if g.happyTimer > 0 {
					act = actHappy
					animIdx = uint8((frame >> 3) & 3)
				} else {
					act = actIdle
					animIdx = uint8((frame >> 3) & 7)
				}
			} else {
				if g.scratchTimer > 0 && g.carriedBall < 0 {
					act = actAttack
					if g.scratchTimer > 15 {
						animIdx = 0
					} else if g.scratchTimer > 12 {
						animIdx = 1
					} else if g.scratchTimer > 9 {
						animIdx = 2
					} else if g.scratchTimer > 6 {
						animIdx = 3
					} else if g.scratchTimer > 3 {
						animIdx = 4
					} else {
						animIdx = 5
					}
				} else if !paprikaBody.Grounded {
					act = actJump
					if g.fluttering {
						animIdx = 2 + uint8((frame>>3)&1)
					} else if paprikaBody.VY < -int16(2<<physics.SubShift9) {
						animIdx = 0
					} else if paprikaBody.VY < int16(1<<physics.SubShift9) {
						animIdx = 1
					} else {
						animIdx = 4 + uint8((frame>>4)&1)
					}
				} else if g.moving {
					act = actRun
					animIdx = g.trotTick >> 2
				} else {
					act = actIdle
					animIdx = uint8((frame >> 3) & 7)
				}
			}
			g.paprikaDrawAct = act
			g.paprikaDrawIdx = animIdx
		}
		drawFootY := footY
		if g.blockedSwapTimer > 0 {
			drawFootY += 2
		}
		if allowPaprikaDMA {
			queuePaprikaDMA(scr, g.form, g.paprikaDrawAct, g.paprikaDrawIdx, g.carriedBall >= 0)
		}
		emitPaprikaSAT(scr, px, drawFootY, g.facingLeft, false)
	}

	// 3. Companions (Shoyu & Sophie); defer DMA off odd boss-DMA frames to avoid VBlank spikes.
	allowCompDMA := !streamed && (!g.bossActive || (frame&1) == 0)
	g.drawCompanions(scr, camX, camY, shakeY, frame, allowCompDMA)

	// 4. Active Boss & Boss FX (Boss DMA strictly staggered to odd frames).
	if g.dispenserTelegraph > 0 || g.boss.active || (g.arenaLocked && g.boss.kind != bossNone && !g.boss.defeated) {
		g.drawBossAndFX(scr, shakeY)
	}

	// 5. Active Enemies.
	if !(g.arenaLocked && g.bossActive) {
		g.drawEnemies(scr, camX, camY, shakeY, frame, streamed)
	}

	// 6. Active Projectiles.
	if g.hasProjs {
		g.drawProjectiles(scr, shakeY)
	}

	// 7. Interactive Stage Gizmos.
	if g.gizmoCount > 0 && !(g.arenaLocked && g.bossActive && !g.hasArenaGizmos) &&
		camX+chibiten.ScreenWidth+12 > g.gizmoMinX && camX-60 <= g.gizmoMaxX {
		g.drawGizmos(scr, shakeY)
	}

	// 8. Star Chime Reward Pickup.
	if g.chimeSpawned && !g.chimeCollected {
		cx := g.chimeX - camX
		cy := g.chimeY - camY + bobTable[(frame>>2)&7] + shakeY
		if cx >= -24 && cx < chibiten.ScreenWidth+24 && cy >= -24 && cy < chibiten.ScreenHeight+24 {
			scr.AddSpriteRaw(cx-8, cy-8, sprSize2x2, tileStarChime|sprAttrPal2)
			ang := (frame >> 2) & 15
			angCos := (ang + 4) & 15
			ox := sine16[angCos]
			oy := sine16[ang] >> 1
			spAttr := tileSparkle0 | sprAttrPal2
			if (frame & 4) != 0 {
				spAttr = tileSparkle1 | sprAttrPal2
			}
			scr.AddSpriteRaw(cx+ox-4, cy+oy-4, sprSize1x1, spAttr)
			scr.AddSpriteRaw(cx-ox-4, cy-oy-4, sprSize1x1, spAttr|sprAttrHFlip)
		}
	}

	// 9. Star Treats, Food Bowls, and Paper Balls.
	if !(g.arenaLocked && g.bossActive) {
		if (!streamed && (g.visTreatDirty || camX < g.visTreatCamX-84 || camX > g.visTreatCamX+84)) || camX < g.visTreatCamX-120 || camX > g.visTreatCamX+120 {
			g.rebuildVisTreats()
		}
		if g.visTreatOverflow || g.visTreatCount > 0 {
			bob := bobTable[(frame>>3)&7]
			starBob := bob - camY + shakeY
			foodBob := (bob >> 1) - camY + shakeY
			starAttr := tileStarTreat0 | sprAttrPal2
			if (frame & 16) != 0 {
				starAttr = tileStarTreat1 | sprAttrPal2
			}
			if !g.visTreatOverflow {
				cnt := g.visTreatCount
				for k := uint8(0); k < cnt; k++ {
					t := &g.treats[g.visTreats[k]]
					if t.collected {
						continue
					}
					sx := t.x - camX
					if uint16(sx+16) >= uint16(chibiten.ScreenWidth+16) {
						continue
					}
					if t.isFood {
						sy := t.y + foodBob
						if uint16(sy+16) >= uint16(chibiten.ScreenHeight+16) {
							continue
						}
						foodAttr := tileFoodBowl0 | sprAttrPal2
						if (frame & 16) != 0 {
							foodAttr = tileFoodBowl1 | sprAttrPal2
						}
						scr.AddSpriteRaw(sx, sy, sprSize2x2, foodAttr)
					} else {
						sy := t.y + starBob
						if uint16(sy+16) >= uint16(chibiten.ScreenHeight+16) {
							continue
						}
						scr.AddSpriteRaw(sx, sy, sprSize2x2, starAttr)
					}
				}
			} else {
				foodAttr := tileFoodBowl0 | sprAttrPal2
				if (frame & 16) != 0 {
					foodAttr = tileFoodBowl1 | sprAttrPal2
				}
				g.drawTreatsOverflow(scr, camX, starBob, foodBob, starAttr, foodAttr)
			}
		}
	}
	ballMinSX := int16(-16)
	if g.arenaLocked {
		sealSX := g.arenaSealX - camX
		if sealSX > ballMinSX {
			ballMinSX = sealSX
		}
	}
	if (!streamed && (g.visBallDirty || camX < g.visBallCamX-96 || camX > g.visBallCamX+96)) || camX < g.visBallCamX-120 || camX > g.visBallCamX+120 {
		g.rebuildVisBalls()
	}
	if g.visBallOverflow || g.visBallCount > 0 {
		ballYOff := shakeY - camY
		ballAttr := tilePaperBall0 | sprAttrPal2
		if (frame & 4) != 0 {
			ballAttr = tilePaperBall1 | sprAttrPal2
		}
		if !g.visBallOverflow {
			cnt := g.visBallCount
			for k := uint8(0); k < cnt; k++ {
				b := &g.balls[g.visBalls[k]]
				if b.carried || b.consumed {
					continue
				}
				sx := b.x - camX
				if sx < ballMinSX || sx >= chibiten.ScreenWidth {
					continue
				}
				sy := b.y + ballYOff
				if uint16(sy+16) >= uint16(chibiten.ScreenHeight+16) {
					continue
				}
				scr.AddSpriteRaw(sx, sy, sprSize2x2, ballAttr)
			}
		} else {
			g.drawBallsOverflow(scr, camX, ballMinSX, ballYOff, ballAttr)
		}
	}

	// 10. Animated backdrop water/sky DMA only when no column or sprite DMA is pending.
	if !streamed {
		g.tickBiomeWaterAnim(scr, g.stageIdx)
	}
}

// drawPlaySpritesDialog renders the scene while an in-stage NPC or boss banter
// dialogue box covers Plane A Rows 19..25 (Y>=152). World sprites entering the
// dialogue band (bottom > dialogClipY) are culled so collectibles, enemies, and
// effects never bleed over the dialogue frame or text, while keeping Paprika,
// companions, and active boss cleanly visible (masking lower pixels behind the
// high-priority Plane A box if they stand near the bottom).
func (g *chibiTenshiGame) drawPlaySpritesDialog(scr *chibiten.Screen, streamed bool) {
	camX := g.camX
	camY := g.camY
	frame := g.frame

	// 1. Above-box particles (hearts, sparkles, emotes).
	if g.hasParticles && g.partCount > 0 {
		n := min(g.partCount, maxParticles)
		for i := uint8(0); i < n; i++ {
			p := &g.particles[i]
			sx := p.x - camX
			sy := p.y - camY
			if sx < -8 || sx >= chibiten.ScreenWidth || sy < -8 || sy+8 > dialogClipY {
				continue
			}
			scr.AddSpriteRaw(sx, sy, sprSize1x1, particleAttr(p.kind, p.life))
		}
	}

	// 2. Paprika (low priority so frontal Plane A props and the high-priority Plane A dialogue box mask her cleanly).
	px := int16(paprikaBody.X>>physics.SubShift9) - camX
	footY := int16(paprikaBody.Y>>physics.SubShift9) + 9 - camY
	act := actIdle
	animIdx := uint8((frame >> 3) & 7)
	if g.form == formCatGirl && g.happyTimer > 0 {
		act = actHappy
		animIdx = uint8((frame >> 3) & 3)
	}
	allowPaprikaDMA := !streamed && (frame&1) == 0
	if allowPaprikaDMA {
		g.paprikaDrawAct = act
		g.paprikaDrawIdx = animIdx
		queuePaprikaDMA(scr, g.form, act, animIdx, g.carriedBall >= 0)
	}
	emitPaprikaSAT(scr, px, footY, g.facingLeft, false)

	// 3. Companions (Shoyu & Sophie) and above-box hearts.
	allowCompDMA := !streamed && (frame&1) == 0
	if g.shoyu.x >= 0 {
		g.drawOneCompanion(scr, &g.shoyu, 1, tileSlotShoyu, shoyuFrameData, &lastShoyuKey, camX, camY, 0, frame, allowCompDMA, true)
	}
	if g.sophie.x >= 0 {
		g.drawOneCompanion(scr, &g.sophie, 2, tileSlotSophie, sophieFrameData, &lastSophieKey, camX, camY, 0, frame, allowCompDMA, true)
	}

	// 4. Boss (during pre-boss, mid-fight, or Count Nemu defeat banter).
	if g.boss.kind != bossNone && (g.boss.active || (g.arenaLocked && !g.boss.defeated) || g.cutscene.cutID == cutS5Defeat) {
		var halfW, height int16
		switch g.boss.kind {
		case bossKingGrumble:
			halfW, height = 24, 40
		case bossHoneybell:
			halfW, height = 24, 48
		case bossTicktock:
			halfW, height = 24, 48
		case bossCountNemu:
			halfW, height = 32, 56
		}
		if halfW > 0 {
			bx := g.boss.x - camX - halfW
			by := g.boss.y - height - camY
			if bx >= -64 && bx < chibiten.ScreenWidth+64 && by >= -64 && by < chibiten.ScreenHeight+16 {
				allowBossDMA := (frame&1) == 1 && scr.PendingDMABytes() == 0
				drawBossSprite(scr, g.boss.kind, bx, by, g.boss.frameIdx, g.boss.facingLeft, allowBossDMA, false)
			}
		}
	}

	// 5. Above-box Star Treats & Food Bowls.
	if !(g.arenaLocked && g.bossActive) {
		bob := bobTable[(frame>>3)&7]
		starAttr := tileStarTreat0 | sprAttrPal2
		foodAttr := tileFoodBowl0 | sprAttrPal2
		if (frame & 16) != 0 {
			starAttr = tileStarTreat1 | sprAttrPal2
			foodAttr = tileFoodBowl1 | sprAttrPal2
		}
		for i := uint8(0); i < g.treatCount && i < maxTreats; i++ {
			t := &g.treats[i]
			if t.collected {
				continue
			}
			tx := t.x - camX
			if tx < -16 || tx >= chibiten.ScreenWidth {
				continue
			}
			if t.isFood {
				ty := t.y - camY + (bob >> 1)
				if ty >= -16 && ty+16 <= dialogClipY {
					scr.AddSpriteRaw(tx, ty, sprSize2x2, foodAttr)
				}
			} else {
				ty := t.y - camY + bob
				if ty >= -16 && ty+16 <= dialogClipY {
					scr.AddSpriteRaw(tx, ty, sprSize2x2, starAttr)
				}
			}
		}
	}

	// 6. Above-box Paper Balls.
	ballAttr := tilePaperBall0 | sprAttrPal2
	if (frame & 4) != 0 {
		ballAttr = tilePaperBall1 | sprAttrPal2
	}
	for i := uint8(0); i < g.ballCount && i < maxBalls; i++ {
		b := &g.balls[i]
		if b.carried || b.consumed {
			continue
		}
		bx := b.x - camX
		by := b.y - camY
		if bx < -16 || bx >= chibiten.ScreenWidth || by < -16 || by+16 > dialogClipY {
			continue
		}
		if g.arenaLocked && b.x < g.arenaSealX {
			continue
		}
		scr.AddSpriteRaw(bx, by, sprSize2x2, ballAttr)
	}

	// 7. Above-box Gizmos.
	if g.gizmoCount > 0 {
		for i := uint8(0); i < g.gizmoCount && i < maxGizmos; i++ {
			z := &g.gizmos[i]
			if !z.active || z.kind == gizmoNone {
				continue
			}
			gx := z.x - camX
			if gx < -60 || gx >= chibiten.ScreenWidth+12 {
				continue
			}
			gy := z.y - camY
			switch z.kind {
			case gizmoBounceCloud:
				if gx >= -32 && gy >= -16 && gy+16 <= dialogClipY {
					drawBounceCloud(scr, gx, gy, 0, false)
				}
			case gizmoWindUpdraft:
				if gx >= -24 {
					drawWindUpdraftGizmo(scr, gx, gy, z.rangePx, frame, dialogClipY)
				}
			case gizmoBellSwitch:
				if gx >= -16 && gy >= -16 && gy+16 <= dialogClipY {
					var f uint16
					if z.triggered {
						f = 2
					}
					scr.AddSpriteRaw(gx, gy, sprSize2x2, (tileBellSwitch0+(f<<2))|sprAttrPal2)
				}
			case gizmoSlumberGate:
				if gx >= -16 && !(z.gateOffset >= 48 && z.mode == 0) {
					drawSlumberGateGizmo(scr, gx, gy-int16(z.gateOffset), dialogClipY)
				}
			case gizmoMovingPlat:
				if gy >= -16 && gy+16 <= dialogClipY {
					drawMovingPlat(scr, gx, gy, uint8(frame), false)
				}
			case gizmoCheckpoint:
				if gx >= -32 && gy >= -32 && gy+32 <= dialogClipY {
					drawCheckpointShrine(scr, gx, gy, z.triggered || g.checkpointReached, false)
				}
			case gizmoStarShrine:
				if gx >= -32 && gy >= -32 && gy+32 <= dialogClipY {
					drawCheckpointShrine(scr, gx-4, gy, z.triggered, false)
				}
			}
		}
	}

	if !streamed {
		g.tickBiomeWaterAnim(scr, g.stageIdx)
	}
}

func (g *chibiTenshiGame) drawTreatsOverflow(scr *chibiten.Screen, camX, starBob, foodBob int16, starAttr, foodAttr uint16) {
	for i := uint8(0); i < g.treatCount && i < maxTreats; i++ {
		t := &g.treats[i]
		if t.collected {
			continue
		}
		sx := t.x - camX
		if sx < -16 || sx >= chibiten.ScreenWidth {
			continue
		}
		if t.isFood {
			sy := t.y + foodBob
			if uint16(sy+16) < uint16(chibiten.ScreenHeight+16) {
				scr.AddSpriteRaw(sx, sy, sprSize2x2, foodAttr)
			}
		} else {
			sy := t.y + starBob
			if uint16(sy+16) < uint16(chibiten.ScreenHeight+16) {
				scr.AddSpriteRaw(sx, sy, sprSize2x2, starAttr)
			}
		}
	}
}

func (g *chibiTenshiGame) drawBallsOverflow(scr *chibiten.Screen, camX, ballMinSX, yOff int16, ballAttr uint16) {
	for i := uint8(0); i < g.ballCount && i < maxBalls; i++ {
		b := &g.balls[i]
		if b.carried || b.consumed {
			continue
		}
		sx := b.x - camX
		if sx < ballMinSX || sx >= chibiten.ScreenWidth {
			continue
		}
		sy := b.y + yOff
		if uint16(sy+16) >= uint16(chibiten.ScreenHeight+16) {
			continue
		}
		scr.AddSpriteRaw(sx, sy, sprSize2x2, ballAttr)
	}
}

// rebuildVisBalls caches uncarried, unconsumed ball indices within [camX-144, camX+448].
func (g *chibiTenshiGame) rebuildVisBalls() {
	lo := g.camX - 144
	hi := g.camX + chibiten.ScreenWidth + 128
	if g.arenaLocked && g.arenaSealX > lo {
		lo = g.arenaSealX
	}
	cnt := uint8(0)
	overflow := false
	for i := uint8(0); i < g.ballCount && i < maxBalls; i++ {
		b := &g.balls[i]
		if b.carried || b.consumed || b.x < lo || b.x >= hi {
			continue
		}
		if int(cnt) < len(g.visBalls) {
			g.visBalls[cnt] = i
			cnt++
		} else {
			overflow = true
			break
		}
	}
	g.visBallCount = cnt
	g.visBallOverflow = overflow
	g.visBallCamX = g.camX
	g.visBallDirty = false
}

// rebuildVisTreats caches uncollected treat indices within [camX-144, camX+448]
// so drawPlaySprites skips scanning off-screen stage treats every frame on 68000.
func (g *chibiTenshiGame) rebuildVisTreats() {
	lo := g.camX - 144
	hi := g.camX + chibiten.ScreenWidth + 128
	cnt := uint8(0)
	overflow := false
	for i := uint8(0); i < g.treatCount && i < maxTreats; i++ {
		t := &g.treats[i]
		if t.collected || t.x < lo || t.x >= hi {
			continue
		}
		if int(cnt) < len(g.visTreats) {
			g.visTreats[cnt] = i
			cnt++
		} else {
			overflow = true
			break
		}
	}
	g.visTreatCount = cnt
	g.visTreatOverflow = overflow
	g.visTreatCamX = g.camX
	g.visTreatDirty = false
}

// drawBossAndFX renders the active stage boss (or pre-boss banter boss) with odd-frame
// DMA stagger plus Lantern Beam, Teleport Reticle, Flying Nightcap, Mega-Yawn wind,
// and Paper Ball Dispenser telegraph FX.
func (g *chibiTenshiGame) drawBossAndFX(scr *chibiten.Screen, shakeY int16) {
	desc := g.activeStageDesc()
	// Sealed Boss Gate visual at desc.bossGateCol when boss encounter is active.
	if g.bossGateClosed && desc != nil && desc.bossGateCol > 0 {
		gx := int16(desc.bossGateCol<<3) - g.camX
		gy := bossFloorY(desc) - 48 - g.camY + shakeY
		if gx >= -16 && gx < chibiten.ScreenWidth {
			drawSlumberGateGizmo(scr, gx, gy, chibiten.ScreenHeight+16)
		}
	}

	// Paper Ball Dispenser sparkle telegraph (used in boss and climax arenas).
	if g.dispenserTelegraph > 0 {
		if desc != nil && desc.dispenserX > 0 {
			dx := desc.dispenserX - g.camX
			dy := desc.dispenserY - g.camY + shakeY
			if dx >= -16 && dx < chibiten.ScreenWidth+16 && dy >= -16 && dy < chibiten.ScreenHeight+16 {
				spAttr := tileSparkle0 | sprAttrPal2
				if (g.frame & 2) != 0 {
					spAttr = tileSparkle1 | sprAttrPal2
				}
				off := int16(g.dispenserTelegraph >> 2)
				scr.AddSpriteRaw(dx-4-off, dy-8, sprSize1x1, spAttr)
				scr.AddSpriteRaw(dx-4+off, dy-8, sprSize1x1, spAttr)
			}
		}
	}

	if g.boss.kind == bossNone {
		return
	}
	if !g.boss.active && !(g.arenaLocked && !g.boss.defeated) {
		return
	}

	var halfW, height int16
	switch g.boss.kind {
	case bossKingGrumble:
		halfW, height = 24, 40
	case bossHoneybell:
		halfW, height = 24, 48
	case bossTicktock:
		halfW, height = 24, 48
	case bossCountNemu:
		halfW, height = 32, 56
	default:
		return
	}

	bx := g.boss.x - g.camX - halfW
	by := g.boss.y - height - g.camY + shakeY
	// Keep the boss visible during hitstop so the hurt pose reads cleanly before blinking.
	bossBlink := g.hitstop == 0 && g.boss.invuln > 0 && (g.boss.invuln&4) != 0
	if !bossBlink && bx >= -64 && bx < chibiten.ScreenWidth+64 && by >= -64 && by < chibiten.ScreenHeight+16 {
		drawBossSprite(scr, g.boss.kind, bx, by, g.boss.frameIdx, g.boss.facingLeft, (g.frame&1) == 1, false)
		if g.boss.state == bStateStunned {
			spAttr := tileSparkle0 | sprAttrPal2
			if (g.frame & 4) != 0 {
				spAttr = tileSparkle1 | sprAttrPal2
			}
			ox := sine16[(g.frame>>1)&15]
			scr.AddSpriteRaw(bx+halfW+ox-4, by-8, sprSize1x1, spAttr)
			scr.AddSpriteRaw(bx+halfW-ox-4, by-6, sprSize1x1, spAttr|sprAttrHFlip)
		}
		if g.boss.kind == bossTicktock && g.boss.shieldUp && (g.frame&8) == 0 {
			shX := bx + halfW + 16
			if g.boss.facingLeft {
				shX = bx + halfW - 24
			}
			scr.AddSpriteRaw(shX, by+18, sprSize1x1, tileSparkle1|sprAttrPal2)
		}
		if g.boss.kind == bossHoneybell && g.boss.shieldUp {
			ang := uint8((g.frame >> 2) & 15)
			ox := sine16[(ang+4)&15] + 6
			oy := sine16[ang]
			spAttr := tileSparkle0 | sprAttrPal2
			if (g.frame & 4) != 0 {
				spAttr = tileSparkle1 | sprAttrPal2
			}
			scr.AddSpriteRaw(bx+halfW+ox-4, by+20+oy-4, sprSize1x1, spAttr)
			scr.AddSpriteRaw(bx+halfW-ox-4, by+20-oy-4, sprSize1x1, spAttr|sprAttrHFlip)
		}
	}

	floorY := bossFloorY(desc)

	// Queen Honeybell dive reticle & Windmill Gale wind streaks.
	if g.boss.kind == bossHoneybell {
		if g.boss.reticleTimer > 0 {
			rx := g.boss.reticleX - g.camX - 8
			ry := floorY - 16 - g.camY + shakeY
			if rx >= -16 && rx < chibiten.ScreenWidth && ry >= -16 && ry < chibiten.ScreenHeight {
				drawBossFXSprite(scr, bossHoneybell, 0, rx, ry, uint8((g.frame>>2)&1), false, false)
			}
		}
		if g.boss.windDir != 0 {
			shift := int16((g.frame << 2) & 255)
			if g.boss.windDir < 0 {
				shift = 256 - shift
			}
			wx1 := 24 + shift
			wx2 := 24 + ((shift + 128) & 255)
			wy1 := floorY - 36 - g.camY + shakeY
			wy2 := floorY - 72 - g.camY + shakeY
			if uint16(wy1+8) < uint16(chibiten.ScreenHeight+8) {
				scr.AddSpriteRaw(wx1, wy1, sprSize1x1, tileSparkle1|sprAttrPal2)
			}
			if uint16(wy2+8) < uint16(chibiten.ScreenHeight+8) {
				scr.AddSpriteRaw(wx2, wy2, sprSize1x1, tileSparkle0|sprAttrPal2)
			}
		}
	}

	// Captain Ticktock Lantern Beam warning & active floor strip.
	// Uses exact bossBeamBounds() and caps active beam to <= 6 sprites (<= 96px on scanlines 156..171)
	// so Mega Drive VDP per-scanline limits (20 sprites / 320px) are never exceeded.
	if g.boss.kind == bossTicktock && (g.boss.beamActive || g.boss.beamWarn) {
		beamL, beamR := g.bossBeamBounds()
		x0 := max(beamL-g.camX, int16(0))
		x1 := min(beamR-g.camX-16, int16(chibiten.ScreenWidth-16))
		beamY := floorY - 20 - g.camY + shakeY
		if g.boss.beamActive && x0 <= x1 && beamY >= -16 && beamY < chibiten.ScreenHeight {
			baseAttr := tileOrbHostile | sprAttrPal2
			if (g.frame & 4) != 0 {
				baseAttr |= sprAttrVFlip
			}
			flipH := (g.frame & 2) != 0
			startX := x0
			if (g.frame & 2) != 0 {
				startX += 16
			}
			emitted := 0
			for x := startX; x <= x1 && emitted < 6; x += 32 {
				attr := baseAttr
				if flipH {
					attr |= sprAttrHFlip
				}
				scr.AddSpriteRaw(x, beamY, sprSize2x2, attr)
				flipH = !flipH
				emitted++
			}
		} else if g.boss.beamWarn && (g.frame&4) == 0 && x0 <= x1 && beamY >= -16 && beamY < chibiten.ScreenHeight {
			ef := uint8((g.frame >> 3) & 1)
			emitted := 0
			for x := x0 + 4; x <= x1+8 && emitted < 8; x += 32 {
				drawBossFXSprite(scr, bossTicktock, 1, x, beamY+4, ef, false, false)
				emitted++
			}
		}
	}

	// Count Nemu floor teleport reticle, flying Golden Nightcap, and Mega-Yawn wind streaks.
	if g.boss.kind == bossCountNemu {
		if g.boss.reticleTimer > 0 {
			rx := g.boss.reticleX - g.camX - 8
			ry := floorY - 16 - g.camY + shakeY
			if rx >= -16 && rx < chibiten.ScreenWidth && ry >= -16 && ry < chibiten.ScreenHeight {
				drawBossFXSprite(scr, bossCountNemu, 2, rx, ry, uint8((g.frame>>2)&1), false, false)
			}
		}
		if g.boss.nightcapFly {
			nx := g.boss.nightcapX - g.camX - 8
			ny := g.boss.nightcapY - 8 - g.camY + shakeY
			if nx >= -16 && nx < chibiten.ScreenWidth && ny >= -16 && ny < chibiten.ScreenHeight {
				drawBossFXSprite(scr, bossCountNemu, 3, nx, ny, uint8((g.frame>>2)&1), (g.frame&4) != 0, false)
			}
		}
		if g.boss.windDir != 0 {
			shift := int16((g.frame << 2) & 255)
			if g.boss.windDir < 0 {
				shift = 256 - shift
			}
			wx1 := 24 + shift
			wx2 := 24 + ((shift + 128) & 255)
			wy1 := floorY - 36 - g.camY + shakeY
			wy2 := floorY - 64 - g.camY + shakeY
			if uint16(wy1+8) < uint16(chibiten.ScreenHeight+8) {
				scr.AddSpriteRaw(wx1, wy1, sprSize1x1, tileSparkle1|sprAttrPal2)
			}
			if uint16(wy2+8) < uint16(chibiten.ScreenHeight+8) {
				scr.AddSpriteRaw(wx2, wy2, sprSize1x1, tileSparkle0|sprAttrPal2)
			}
		}
	}
}

// drawOneEnemy emits a single active enemy sprite (and flipped-shell sparkle cue) with
// unified animation framing and centered Y alignment for flying enemies.
// Caller (drawEnemies) pre-filters active, blink, and viewport bounds.
func drawOneEnemy(scr *chibiten.Screen, e *enemy, camX, camY, shakeY int16, frame uint16) {
	sx := e.x - camX
	sy := e.y - camY + shakeY
	var halfW, yOff int16
	var tile uint16
	var sizeBits uint8
	st := e.state
	phase := frame + uint16(e.phaseTick)
	switch e.kind {
	case enemyGrumblepuff:
		halfW, yOff, sizeBits = 12, 24, sprSize3x3
		var f uint8
		if st == eStateTelegraph || st == eStateAction {
			f = 2
		} else {
			f = uint8((phase >> 3) & 1)
		}
		tile = tileEnemyGrumble + enemyTile9[f]
	case enemyZippyBee:
		// Flyers anchor e.y at hitbox center (y-12..y+12), so top of 24x24 sprite is y-12.
		halfW, yOff, sizeBits = 12, 12, sprSize3x3
		var f uint8
		if st == eStateTelegraph || st == eStateAction {
			f = 2
		} else {
			f = uint8((phase >> 2) & 1)
		}
		tile = tileEnemyBee + enemyTile9[f]
	case enemySnoozeTurret:
		halfW, yOff, sizeBits = 12, 24, sprSize3x3
		var f uint8
		if st == eStateTelegraph {
			f = 1
		} else if st == eStateAction {
			f = 2
		}
		tile = tileEnemyTurret + enemyTile9[f]
	case enemyShellSnorer:
		halfW, yOff, sizeBits = 16, 24, sprSize4x3
		var f uint8
		if st == eStateFlipped {
			if e.timer <= 30 {
				f = 2 + uint8((frame>>2)&1)
			} else {
				f = 2 + uint8((frame>>3)&1)
			}
		} else {
			f = uint8((phase >> 4) & 1)
		}
		tile = tileEnemyShell + enemyTile12[f]
	case enemyPrismBat:
		halfW, yOff, sizeBits = 12, 12, sprSize3x3
		var f uint8
		if st == eStateTelegraph {
			f = 3
		} else if st == eStateAction || st == eStateRecover {
			f = 1 + uint8((phase>>2)&1)
		}
		tile = tileEnemyBat + enemyTile9[f]
	case enemyGearHopper:
		halfW, yOff, sizeBits = 12, 32, sprSize3x4
		var f uint8
		if st == eStateAction {
			if e.vy < 0 {
				f = 1
			} else {
				f = 2
			}
		}
		tile = tileEnemyGear + enemyTile12[f]
	default:
		return
	}

	attr := tile | sprAttrPal2
	if e.facingLeft {
		attr |= sprAttrHFlip
	}
	scr.AddSpriteRaw(sx-halfW, sy-yOff, sizeBits, attr)

	if st == eStateFlipped {
		spAttr := tileSparkle0 | sprAttrPal2
		if (frame & 4) != 0 {
			spAttr = tileSparkle1 | sprAttrPal2
		}
		ox := bobTable[(frame>>2)&7]
		scr.AddSpriteRaw(sx-4+ox, sy-yOff-6, sprSize1x1, spAttr)
	}
}

// drawEnemies culls and renders active stage enemies using the spatial visEnemies cache.
func (g *chibiTenshiGame) drawEnemies(scr *chibiten.Screen, camX, camY, shakeY int16, frame uint16, streamed bool) {
	if (!streamed && (g.visEnemyDirty || camX < g.visEnemyCamX-72 || camX > g.visEnemyCamX+72)) || camX < g.visEnemyCamX-120 || camX > g.visEnemyCamX+120 {
		g.rebuildVisEnemies(camX)
	}
	if !g.visEnemyOverflow && g.visEnemyCount == 0 {
		return
	}
	if !g.visEnemyOverflow {
		cnt := g.visEnemyCount
		for k := uint8(0); k < cnt; k++ {
			e := &g.enemies[g.visEnemies[k]]
			if !e.active || (e.invuln&4) != 0 || uint16(e.x-camX+16) >= uint16(chibiten.ScreenWidth+32) || uint16(e.y-camY+shakeY+16) >= uint16(chibiten.ScreenHeight+48) {
				continue
			}
			drawOneEnemy(scr, e, camX, camY, shakeY, frame)
		}
		return
	}
	for i := uint8(0); i < g.enemyCount && i < maxEnemies; i++ {
		e := &g.enemies[i]
		if !e.active || (e.invuln&4) != 0 || uint16(e.x-camX+16) >= uint16(chibiten.ScreenWidth+32) || uint16(e.y-camY+shakeY+16) >= uint16(chibiten.ScreenHeight+48) {
			continue
		}
		drawOneEnemy(scr, e, camX, camY, shakeY, frame)
	}
}

// drawProjectiles renders all active enemy and boss projectiles using locked VRAM tiles
// and stage-loaded tileBossFXBase boss projectile art.
func (g *chibiTenshiGame) drawProjectiles(scr *chibiten.Screen, shakeY int16) {
	for i := 0; i < maxProjs; i++ {
		p := &g.projs[i]
		if !p.active || p.kind == projNone {
			continue
		}
		sx := p.x - g.camX
		sy := p.y - g.camY + shakeY
		if sx < -16 || sx >= chibiten.ScreenWidth+16 || sy < -16 || sy >= chibiten.ScreenHeight+16 {
			continue
		}

		switch p.kind {
		case projDreamOrb:
			attr := tileOrbHostile | sprAttrPal2
			if p.reflected {
				attr = tileOrbReflected | sprAttrPal2
			}
			if (g.frame & 4) != 0 {
				attr |= sprAttrHFlip
			}
			scr.AddSpriteRaw(sx-8, sy-8, sprSize2x2, attr)
		case projSleepBubble:
			attr := (tileSleepBubble0 + uint16((g.frame>>3)&1)) | sprAttrPal2
			scr.AddSpriteRaw(sx-4, sy-4, sprSize1x1, attr)
		case projPillowBolt:
			if g.boss.kind == bossCountNemu {
				drawBossFXSprite(scr, bossCountNemu, 0, sx-8, sy-8, uint8((g.frame>>2)&1), (g.frame&4) != 0, false)
			} else {
				attr := tileOrbHostile | sprAttrPal2
				if (g.frame & 4) != 0 {
					attr |= sprAttrHFlip
				}
				scr.AddSpriteRaw(sx-8, sy-8, sprSize2x2, attr)
			}
		case projAlarmOrb:
			if p.reflectable || p.reflected {
				scr.AddSpriteRaw(sx-8, sy-8, sprSize2x2, tileOrbReflected|sprAttrPal2)
			} else if g.boss.kind == bossCountNemu {
				drawBossFXSprite(scr, bossCountNemu, 1, sx-8, sy-8, uint8((g.frame>>2)&1), false, false)
			} else {
				scr.AddSpriteRaw(sx-8, sy-8, sprSize2x2, tileOrbHostile|sprAttrPal2)
			}
		case projShockwave:
			if g.boss.kind == bossKingGrumble {
				drawBossFXSprite(scr, bossKingGrumble, 0, sx-8, sy-8, uint8((g.frame>>2)&1), p.vx < 0, false)
			} else {
				attr := tileShockwave0 | sprAttrPal2
				if (g.frame & 4) != 0 {
					attr = tileShockwave1 | sprAttrPal2
				}
				if p.vx < 0 {
					attr |= sprAttrHFlip
				}
				scr.AddSpriteRaw(sx-8, sy-8, sprSize2x2, attr)
			}
		}
	}
}

func drawWindUpdraftGizmo(scr *chibiten.Screen, sx, sy, rangePx int16, frame uint16, clipY int16) {
	span := rangePx
	if span < 32 {
		span = 64
	}
	var step, t, ribbons int16
	if span >= 112 {
		step = 64
		t = int16(frame & 63)
		ribbons = 2
		if span >= 144 {
			ribbons = 3
		}
	} else {
		step = 32
		t = int16(frame & 31)
		ribbons = 2
		if span >= 80 {
			ribbons = 3
		}
	}
	topY := sy - span
	ry := sy - 16 - t
	for r := int16(0); r < ribbons; r++ {
		if ry >= topY && ry >= 24 && ry+16 <= clipY {
			f := uint16(((frame >> 3) + uint16(r)) & 3)
			if f == 3 {
				f = 1
			}
			scr.AddSpriteRaw(sx, ry, sprSize3x2, (tileUpdraft0+(f<<2)+(f<<1))|sprAttrPal2)
		}
		ry -= step
	}
}

func drawSlumberGateGizmo(scr *chibiten.Screen, sx, gy, clipY int16) {
	if gy >= 24 && gy+16 <= clipY {
		scr.AddSpriteRaw(sx, gy, sprSize2x2, tileSlumberGate0|sprAttrPal2)
	}
	if gy+16 >= 24 && gy+24 <= clipY {
		scr.AddSpriteRaw(sx, gy+16, sprSize2x1, (tileSlumberGate0+4)|sprAttrPal2)
	}
	if gy+24 >= 24 && gy+32 <= clipY {
		scr.AddSpriteRaw(sx, gy+24, sprSize2x1, (tileSlumberGate0+6)|sprAttrPal2)
	}
	if gy+32 >= 24 && gy+48 <= clipY {
		scr.AddSpriteRaw(sx, gy+32, sprSize2x2, (tileSlumberGate0+8)|sprAttrPal2)
	}
}

// drawGizmos culls and renders interactive stage gizmos directly from locked VRAM constants.
func (g *chibiTenshiGame) drawGizmos(scr *chibiten.Screen, shakeY int16) {
	minX := g.camX - 60
	maxX := g.camX + chibiten.ScreenWidth + 12
	for i := uint8(0); i < g.gizmoCount && i < maxGizmos; i++ {
		z := &g.gizmos[i]
		if !z.active || z.kind == gizmoNone || z.x < minX || z.x >= maxX {
			continue
		}
		sx := z.x - g.camX
		sy := z.y - g.camY + shakeY

		switch z.kind {
		case gizmoBounceCloud:
			if sx < -32 || sx >= chibiten.ScreenWidth || uint16(sy+16) >= uint16(chibiten.ScreenHeight+16) {
				continue
			}
			var f uint8
			squishY := int16(0)
			if z.animTick > 8 {
				f = 1
				squishY = 2
			} else if z.animTick > 0 {
				f = 2
			}
			drawBounceCloud(scr, sx, sy+squishY, f, false)

		case gizmoWindUpdraft:
			if sx < -24 || sx >= chibiten.ScreenWidth || sy < 24 {
				continue
			}
			drawWindUpdraftGizmo(scr, sx, sy, z.rangePx, g.frame, chibiten.ScreenHeight+16)

		case gizmoBellSwitch:
			if sx < -16 || sx >= chibiten.ScreenWidth || uint16(sy+16) >= uint16(chibiten.ScreenHeight+16) {
				continue
			}
			var f uint16
			attr := sprAttrPal2
			if z.animTick > 0 {
				f = 1 + uint16((g.frame>>2)&1)
				if (g.frame & 4) != 0 {
					attr |= sprAttrHFlip
				}
			} else if z.triggered {
				f = 2
			}
			scr.AddSpriteRaw(sx, sy, sprSize2x2, (tileBellSwitch0+(f<<2))|attr)

		case gizmoSlumberGate:
			if sx < -16 || sx >= chibiten.ScreenWidth || sy >= chibiten.ScreenHeight+64 || sy+48 < 24 {
				continue
			}
			// Timed gate blinks rapidly during its final 90 frames before closing.
			if z.mode == 1 && z.triggered && z.timer > 0 && z.timer <= 90 && (g.frame&4) != 0 {
				continue
			}
			if z.gateOffset >= 48 && z.mode == 0 {
				continue
			}
			drawSlumberGateGizmo(scr, sx, sy-int16(z.gateOffset), chibiten.ScreenHeight+16)

		case gizmoMovingPlat:
			if uint16(sy+16) >= uint16(chibiten.ScreenHeight+16) {
				continue
			}
			drawMovingPlat(scr, sx, sy, uint8(g.frame), false)

		case gizmoCheckpoint:
			if sx < -32 || sx >= chibiten.ScreenWidth || uint16(sy+32) >= uint16(chibiten.ScreenHeight+32) {
				continue
			}
			drawCheckpointShrine(scr, sx, sy, z.triggered || g.checkpointReached, false)

		case gizmoStarShrine:
			if sx < -32 || sx >= chibiten.ScreenWidth || uint16(sy+32) >= uint16(chibiten.ScreenHeight+32) {
				continue
			}
			drawCheckpointShrine(scr, sx-4, sy, z.triggered, false)
			if !z.triggered {
				bob := bobTable[(g.frame>>2)&7]
				scr.AddSpriteRaw(sx+4, sy-14+bob, sprSize2x2, tileStarChime|sprAttrPal2)
			}
		}
	}
}
