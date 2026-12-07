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
)

// placeCompanionsForArena moves Shoyu and Sophie onto the boss-arena sidelines.
func (g *chibiTenshiGame) placeCompanionsForArena(arenaLeft int16) {
	g.shoyu.x = arenaLeft + 24
	g.shoyu.y = arenaFloorY
	g.shoyu.left = false
	g.sophie.x = arenaLeft + 296
	g.sophie.y = arenaFloorY
	g.sophie.left = true
	g.nearNpc = 0
}

// cheerCompanions triggers a synchronized sideline cheer hop and hearts from Shoyu and Sophie.
func (g *chibiTenshiGame) cheerCompanions() {
	g.shoyu.cheerTick = 24
	g.sophie.cheerTick = 24
	g.shoyu.heartTick = 32
	g.sophie.heartTick = 32
	g.spawnParticle(g.shoyu.x, g.shoyu.y-28, 0, -1, 20, partHeart)
	g.spawnParticle(g.sophie.x, g.sophie.y-28, 0, -1, 20, partHeart)
}

// spawnNpcPaperBall drops a fresh Paper Ball from an NPC gift, reusing a consumed slot,
// allocating up to maxBalls, or recycling the farthest off-screen uncarried ball.
func (g *chibiTenshiGame) spawnNpcPaperBall(x, y int16, playSound bool) {
	slot := -1
	limit := min(g.ballCount, maxBalls)
	for i := range limit {
		if g.balls[i].consumed {
			slot = int(i)
			break
		}
	}
	if slot < 0 && g.ballCount < maxBalls {
		slot = int(g.ballCount)
		g.ballCount++
	}
	if slot < 0 {
		bestDist := int16(-1)
		for i := range limit {
			b := &g.balls[i]
			if b.carried {
				continue
			}
			d := abs16(b.x - x)
			if b.x+16 < g.camX || b.x > g.camX+chibiten.ScreenWidth {
				d += 4096
			}
			if d > bestDist {
				bestDist = d
				slot = int(i)
			}
		}
	}
	if slot < 0 {
		return
	}
	g.balls[slot] = paperBall{
		x:        x - 8,
		y:        y,
		vx:       0,
		vy:       -6,
		carried:  false,
		cooldown: 12,
		armed:    false,
		bounces:  0,
		consumed: false,
	}
	g.hasActiveBalls = true
	g.visBallDirty = true
	if playSound {
		playSFX(sfxPaper)
	}
}

func (g *chibiTenshiGame) grantNpcRelic(mask uint8, nx, ny int16) {
	if g.grantUpgrade(mask) {
		playSFX(sfxUpgradeGet)
		g.spawnParticle(nx-8, ny-22, -1, -1, 24, partSparkle)
		g.spawnParticle(nx+8, ny-22, 1, -1, 24, partSparkle)
	} else {
		playSFX(sfxTextBlip)
	}
}

func (g *chibiTenshiGame) healPlayer(amount uint8) {
	g.hp = min(g.hp+amount, maxHP)
	playSFX(sfxFood)
}

func (g *chibiTenshiGame) giftPaperBallAndStars(nx, ny int16) {
	g.spawnNpcPaperBall(nx, ny-20, false)
	got1UP := g.collectStarTreat(true)
	got1UP = g.collectStarTreat(true) || got1UP
	got1UP = g.collectStarTreat(true) || got1UP
	if !got1UP {
		playSFX(sfxStar)
	}
}

// interactWithNpc triggers Shoyu or Sophie's stage dialogue and one-time-per-stage reward.
func (g *chibiTenshiGame) interactWithNpc(npcID uint8) {
	if (npcID != 1 && npcID != 2) || g.stageIdx >= numStages {
		return
	}
	cutID := cutNpcS1Shoyu + (g.stageIdx << 1) + (npcID - 1)
	g.startNpcDialogue(cutID)
	g.happyTimer = 36

	var nx, ny int16
	if npcID == 1 {
		g.shoyu.heartTick = 48
		g.shoyu.cheerTick = 18
		nx = g.shoyu.x
		ny = g.shoyu.y
	} else {
		g.sophie.heartTick = 48
		g.sophie.cheerTick = 18
		nx = g.sophie.x
		ny = g.sophie.y
	}
	g.spawnParticle(nx, ny-28, 0, -1, 24, partHeart)

	if g.npcSpoken[npcID-1] {
		playSFX(sfxTextBlip)
		return
	}
	g.npcSpoken[npcID-1] = true
	switch g.stageIdx {
	case 0:
		if npcID == 1 {
			g.grantNpcRelic(upgStarClaws, nx, ny)
		} else {
			g.healPlayer(2)
		}
	case 1:
		if npcID == 1 {
			g.giftPaperBallAndStars(g.shoyu.x, g.shoyu.y)
		} else {
			g.grantNpcRelic(upgTwinHalo, nx, ny)
		}
	case 2:
		if npcID == 1 {
			g.grantNpcRelic(upgPounceLunge, nx, ny)
		} else {
			g.healPlayer(2)
		}
	case 3:
		if npcID == 1 {
			g.giftPaperBallAndStars(g.shoyu.x, g.shoyu.y)
		} else {
			g.grantNpcRelic(upgSeraphWave, nx, ny)
		}
	case 4:
		if npcID == 1 {
			g.healPlayer(2)
		} else {
			g.healPlayer(maxHP)
		}
	}
}

// updateCompanions keeps stationary friendly NPCs Shoyu and Sophie at their scenic stage
// perches (or boss-arena sidelines) with zero following and zero paper-ball stealing.
func (g *chibiTenshiGame) updateCompanions(desc *stageDesc, px, footY int16, held input.Button) {
	if !g.arenaLocked {
		var near uint8
		var sdxAbs int16 = 32767
		sdx := px - g.shoyu.x
		if sdx >= -96 && sdx <= 96 {
			g.shoyu.left = sdx < 0
			if sdx >= -36 && sdx <= 36 {
				sdy := footY - g.shoyu.y
				if sdy >= -28 && sdy <= 28 {
					sdxAbs = abs16(sdx)
					near = 1
				}
			}
		}
		pdx := px - g.sophie.x
		if pdx >= -96 && pdx <= 96 {
			g.sophie.left = pdx < 0
			if pdx >= -36 && pdx <= 36 {
				pdy := footY - g.sophie.y
				if pdy >= -28 && pdy <= 28 {
					pdxAbs := abs16(pdx)
					if near == 0 || pdxAbs < sdxAbs {
						near = 2
					}
				}
			}
		}
		g.nearNpc = near

		if near != 0 && paprikaBody.Grounded && !g.cutscene.active && g.deathTimer == 0 && (held&input.BtnUp) != 0 && input.JustPressed(0, input.BtnUp) {
			g.interactWithNpc(near)
		}
	} else {
		_ = desc
		g.nearNpc = 0
	}

	if g.shoyu.cheerTick > 0 {
		g.shoyu.cheerTick--
	}
	if g.sophie.cheerTick > 0 {
		g.sophie.cheerTick--
	}
	if g.shoyu.heartTick > 0 {
		g.shoyu.heartTick--
	}
	if g.sophie.heartTick > 0 {
		g.sophie.heartTick--
	}
}
