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
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

func (g *Game) playJumpSFX() {
	if g.jumpPlayer == nil {
		return
	}
	_ = g.jumpPlayer.Rewind()
	g.jumpPlayer.Play()
}

func (g *Game) fireShot() {
	if len(g.shots) >= maxShots {
		return
	}
	vx := shotSpeed
	sx := g.playerX + 12
	if g.facingLeft {
		vx = -shotSpeed
		sx = g.playerX - 8
	}
	py := g.playerYSub / posScale
	g.shots = append(g.shots, Shot{
		X:  sx,
		Y:  py + 4,
		VX: vx,
	})
	g.playJumpSFX()
}

func (g *Game) collectGemsAt(px, py int) {
	for id := range g.gems {
		if id < 0 || id >= numGems {
			continue
		}
		gx := gemStartX[id]
		gy := gemStartY[id]
		dx := px - gx
		if dx < 0 {
			dx = -dx
		}
		dy := py - gy
		if dy < 0 {
			dy = -dy
		}
		if dx < 14 && dy < 14 {
			kind := int(g.gems[id])
			g.score += gemScoreTable[kind]
			delete(g.gems, id)
		}
	}
	if len(g.gems) == 0 {
		g.score += gemScoreTable[5]
		g.hudFlash = 24
		for i := 0; i < numGems; i++ {
			g.gems[i] = uint8(i % 5)
		}
	}
}

func (g *Game) Update() error {
	g.ensureLoaded()
	g.tick++
	if g.fadeTick < fadeFrames {
		g.fadeTick++
	}
	if g.hudFlash > 0 {
		g.hudFlash--
	}

	g.moving = false
	if ebiten.IsKeyPressed(ebiten.KeyArrowLeft) {
		g.playerX -= moveSpeed
		if g.playerX < 8 {
			g.playerX = 8
		}
		g.facingLeft = true
		g.moving = true
	} else if ebiten.IsKeyPressed(ebiten.KeyArrowRight) {
		g.playerX += moveSpeed
		if g.playerX > stageWidth-24 {
			g.playerX = stageWidth - 24
		}
		g.facingLeft = false
		g.moving = true
	}

	if inpututil.IsKeyJustPressed(ebiten.KeySpace) && g.onGround {
		g.velYSub = jumpVel
		g.onGround = false
		g.playJumpSFX()
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyZ) {
		g.fireShot()
	}

	prevBottom := g.playerYSub/posScale + 16
	if !g.onGround {
		g.velYSub += gravityAcc
		g.playerYSub += g.velYSub
	} else {
		// Check if still supported by ground or a platform.
		py := g.playerYSub / posScale
		if py < groundY {
			supported := false
			for i := 0; i < len(stagePlatforms); i++ {
				p := stagePlatforms[i]
				if g.playerX+12 > p.X && g.playerX+4 < p.X+p.W && py+16 == p.Y {
					supported = true
					break
				}
			}
			if !supported {
				g.onGround = false
			}
		}
	}

	newBottom := g.playerYSub/posScale + 16
	if g.velYSub >= 0 {
		for i := 0; i < len(stagePlatforms); i++ {
			p := stagePlatforms[i]
			if g.playerX+12 > p.X && g.playerX+4 < p.X+p.W {
				if prevBottom <= p.Y && newBottom >= p.Y {
					g.playerYSub = (p.Y - 16) * posScale
					g.velYSub = 0
					g.onGround = true
					break
				}
			}
		}
	}

	if g.playerYSub >= groundY*posScale {
		g.playerYSub = groundY * posScale
		g.velYSub = 0
		g.onGround = true
	}

	// Update drones.
	for i := 0; i < numDrones; i++ {
		if !g.drones[i].Alive {
			continue
		}
		g.drones[i].X += g.drones[i].Dir
		if g.drones[i].X <= g.drones[i].MinX {
			g.drones[i].X = g.drones[i].MinX
			g.drones[i].Dir = 1
		} else if g.drones[i].X >= g.drones[i].MaxX {
			g.drones[i].X = g.drones[i].MaxX
			g.drones[i].Dir = -1
		}
	}

	// Update projectiles and check drone hits.
	dst := 0
	for i := 0; i < len(g.shots); i++ {
		s := g.shots[i]
		s.X += s.VX
		keep := s.X >= g.cameraX-16 && s.X <= g.cameraX+screenWidth+16
		if keep {
			for d := 0; d < numDrones; d++ {
				if !g.drones[d].Alive {
					continue
				}
				dx := s.X - g.drones[d].X
				if dx < 0 {
					dx = -dx
				}
				dy := s.Y - (g.drones[d].Y + bobWaveLUT[(g.tick+d*20)&63])
				if dy < 0 {
					dy = -dy
				}
				if dx < 14 && dy < 14 {
					g.drones[d].Alive = false
					g.score += gemScoreTable[5]
					keep = false
					break
				}
			}
		}
		if keep {
			g.shots[dst] = s
			dst++
		}
	}
	g.shots = g.shots[:dst]

	// Check gem collection every 4th frame (28x28 hitbox vs 8px max travel in 4 frames).
	if (g.tick & 3) == 0 {
		g.collectGemsAt(g.playerX, g.playerYSub/posScale)
	}

	// Smooth camera tracking across the 768px world.
	targetCam := g.playerX - screenWidth/2 + 8
	if targetCam < 0 {
		targetCam = 0
	}
	if targetCam > stageWidth-screenWidth {
		targetCam = stageWidth - screenWidth
	}
	diff := targetCam - g.cameraX
	if diff > 4 {
		g.cameraX += (diff + 3) >> 2
	} else if diff < -4 {
		g.cameraX += (diff - 3) >> 2
	} else {
		g.cameraX = targetCam
	}

	return nil
}
