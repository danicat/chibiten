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
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
)

func (g *Game) drawBGBand(screen *ebiten.Image, bandIdx, y0, shift int) {
	wrapped := shift & (bgWidth - 1)
	band := g.bgBands[bandIdx]

	var op ebiten.DrawImageOptions
	op.GeoM.Translate(float64(-wrapped), float64(y0))
	if g.fadeTick < fadeFrames {
		op.ColorScale.Scale(
			float32(g.fadeTick)/float32(fadeFrames),
			float32(g.fadeTick)/float32(fadeFrames),
			float32(g.fadeTick)/float32(fadeFrames),
			1,
		)
	}
	screen.DrawImage(band, &op)

	if bgWidth-wrapped < screenWidth {
		var opWrap ebiten.DrawImageOptions
		opWrap.GeoM.Translate(float64(bgWidth-wrapped), float64(y0))
		if g.fadeTick < fadeFrames {
			opWrap.ColorScale.Scale(
				float32(g.fadeTick)/float32(fadeFrames),
				float32(g.fadeTick)/float32(fadeFrames),
				float32(g.fadeTick)/float32(fadeFrames),
				1,
			)
		}
		screen.DrawImage(band, &opWrap)
	}
}

func (g *Game) drawSpriteFrame(screen *ebiten.Image, frameIdx, sx, sy int, flipX bool) {
	if sx <= -16 || sx >= screenWidth || sy <= -16 || sy >= screenHeight {
		return
	}
	frame := g.frames[frameIdx]

	var op ebiten.DrawImageOptions
	if flipX {
		op.GeoM.Scale(-1, 1)
		op.GeoM.Translate(float64(sx+16), float64(sy))
	} else {
		op.GeoM.Translate(float64(sx), float64(sy))
	}
	if g.fadeTick < fadeFrames {
		op.ColorScale.Scale(
			float32(g.fadeTick)/float32(fadeFrames),
			float32(g.fadeTick)/float32(fadeFrames),
			float32(g.fadeTick)/float32(fadeFrames),
			1,
		)
	}
	screen.DrawImage(frame, &op)
}

func (g *Game) Draw(screen *ebiten.Image) {
	if !g.loaded {
		return
	}

	screen.Fill(color.RGBA{R: 12, G: 18, B: 44, A: 255})

	// Multi-band Plane B horizontal parallax via SubImage cell bands.
	g.drawBGBand(screen, 0, 24, (g.cameraX>>3)+(g.tick>>2))
	g.drawBGBand(screen, 1, 72, g.cameraX>>2)
	g.drawBGBand(screen, 2, 136, g.cameraX>>1)

	// Scrolling 768px Plane A world.
	var stageOp ebiten.DrawImageOptions
	stageOp.GeoM.Translate(float64(-g.cameraX), 0)
	if g.fadeTick < fadeFrames {
		stageOp.ColorScale.Scale(
			float32(g.fadeTick)/float32(fadeFrames),
			float32(g.fadeTick)/float32(fadeFrames),
			float32(g.fadeTick)/float32(fadeFrames),
			1,
		)
	}
	screen.DrawImage(g.stageImg, &stageOp)

	// Active gems (deterministic iteration 0..numGems-1 backed by g.gems map).
	for id := 0; id < numGems; id++ {
		gx := gemStartX[id] - g.cameraX
		if gx <= -16 || gx >= screenWidth {
			continue
		}
		if _, active := g.gems[id]; !active {
			continue
		}
		gy := gemStartY[id] + bobWaveLUT[(g.tick+id*11)&63]
		g.drawSpriteFrame(screen, 4, gx, gy, false)
	}

	// Player projectiles.
	for i := 0; i < len(g.shots); i++ {
		s := g.shots[i]
		g.drawSpriteFrame(screen, 5, s.X-g.cameraX, s.Y, s.VX < 0)
	}

	// Enemy drones.
	droneFrame := 6
	if ((g.tick >> 3) & 1) != 0 {
		droneFrame = 7
	}
	for i := 0; i < numDrones; i++ {
		if !g.drones[i].Alive {
			continue
		}
		dy := g.drones[i].Y + bobWaveLUT[(g.tick+i*20)&63]
		g.drawSpriteFrame(screen, droneFrame, g.drones[i].X-g.cameraX, dy, g.drones[i].Dir < 0)
	}

	// Player sprite.
	playerFrame := 0
	if !g.onGround {
		playerFrame = 3
	} else if g.moving {
		if ((g.tick >> 3) & 1) == 0 {
			playerFrame = 1
		} else {
			playerFrame = 2
		}
	}
	g.drawSpriteFrame(screen, playerFrame, g.playerX-g.cameraX, g.playerYSub/posScale, g.facingLeft)

	// Window Plane HUD banner (0 sprites).
	if g.fadeTick < fadeFrames || g.hudFlash > 0 {
		var hudOp ebiten.DrawImageOptions
		if g.fadeTick < fadeFrames {
			hudOp.ColorScale.Scale(
				float32(g.fadeTick)/float32(fadeFrames),
				float32(g.fadeTick)/float32(fadeFrames),
				float32(g.fadeTick)/float32(fadeFrames),
				1,
			)
		} else if (g.hudFlash & 4) != 0 {
			hudOp.ColorScale.Scale(1, 1, 0.5, 1)
		}
		screen.DrawImage(g.hudImg, &hudOp)
	} else {
		screen.DrawImage(g.hudImg, nil)
	}
}
