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

//chibiten:title "RELIC RUN"
//chibiten:overseas_title "RELIC RUN"
//chibiten:copyright "(C)CHIBITEN 2026"
//chibiten:region JUE

// Relic Run is an original 16-bit side-scrolling action-platformer showcasing
// Chibiten's Tier-1 APIs: scrolling parallax ruins, sloped & one-way tilemap
// physics, Window HUD, multi-sprite composite actors with cohesive animations,
// patrol guardians, sparkling relic crystals, and scene fades.
//
// Run on desktop: go run ./examples/relicrun
// Build ROM:      go run ./cmd/chibiten build -o build/relicrun.md ./examples/relicrun
package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/physics"
	"github.com/danicat/chibiten/scene"
	"github.com/danicat/chibiten/sprite"
	"github.com/danicat/chibiten/tilemap"
	"github.com/danicat/chibiten/ui"
)

const (
	stageW = 96 // 3 full H40 screens (768 px)
	stageH = 28 // 224 px

	modePlay  uint8 = 0
	modeClear uint8 = 1

	clipIdle   uint16 = 0
	clipRun    uint16 = 1
	clipJumpUp uint16 = 2
	clipFall   uint16 = 3

	numGems    = 6
	numPatrols = 3
	maxHP      = 3

	tileSlash = tileFontBase + 10
)

var (
	digitGlyphs = [11][7]uint8{
		{0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E}, // 0
		{0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E}, // 1
		{0x0E, 0x11, 0x01, 0x06, 0x08, 0x10, 0x1F}, // 2
		{0x1E, 0x01, 0x01, 0x0E, 0x01, 0x01, 0x1E}, // 3
		{0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02}, // 4
		{0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E}, // 5
		{0x0E, 0x10, 0x1E, 0x11, 0x11, 0x11, 0x0E}, // 6
		{0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08}, // 7
		{0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E}, // 8
		{0x0E, 0x11, 0x11, 0x0F, 0x01, 0x02, 0x0C}, // 9
		{0x01, 0x02, 0x02, 0x04, 0x08, 0x08, 0x10}, // /
	}

	heroClips = [4]sprite.AnimClip{
		{StepOff: 0, StepCnt: 2, Loop: true},  // clipIdle: 2-frame breathing
		{StepOff: 2, StepCnt: 4, Loop: true},  // clipRun: 4-frame stride
		{StepOff: 6, StepCnt: 1, Loop: false}, // clipJumpUp: ascent pose
		{StepOff: 7, StepCnt: 1, Loop: false}, // clipFall: descent pose
	}
	heroSteps = [8]sprite.AnimStep{
		{FrameID: tileHeroBodyIdle0, Duration: 24},
		{FrameID: tileHeroBodyIdle1, Duration: 24},
		{FrameID: tileHeroBodyRun0, Duration: 6},
		{FrameID: tileHeroBodyRun1, Duration: 6},
		{FrameID: tileHeroBodyRun2, Duration: 6},
		{FrameID: tileHeroBodyRun3, Duration: 6},
		{FrameID: tileHeroBodyJump, Duration: 16},
		{FrameID: tileHeroBodyFall, Duration: 16},
	}

	gemBobTable = [4]int16{0, -1, 0, 1}
)

type gem struct {
	x, y      int16
	collected bool
}

type patrol struct {
	x, y     int16
	minX     int16
	maxX     int16
	vx       int16
	defeated bool
}

type relicRunGame struct {
	initialized bool
	facingLeft  bool
	anim        sprite.Animator
	tick        uint16
	camX        int16
	prevCol     int16
	relics      uint8
	hp          uint8
	invuln      uint8
	sfxTimer    uint8
	sfxPeriod   uint16
	clearTimer  uint8

	tiles  [stageW * stageH]uint16
	attrs  [stageW * stageH]uint8
	gems   [numGems]gem
	foes   [numPatrols]patrol
	font   ui.Font
	tmAttr [stageW * stageH]uint8
}

func makeDigitTile(rows [7]uint8) [32]byte {
	var t [32]byte
	for y := 0; y < 8; y++ {
		var bits uint8
		if y < 7 {
			bits = rows[y]
		}
		var prevBits uint8
		if y > 0 && y-1 < 7 {
			prevBits = rows[y-1]
		}
		for x := 0; x < 8; x++ {
			px := byte(11) // HUD dark background
			if x >= 1 && x <= 5 && ((bits>>(5-x))&1) != 0 {
				px = 15 // crisp white digit
			} else if y > 0 && x >= 2 && x <= 6 && ((prevBits>>(6-x))&1) != 0 {
				px = 12 // subtle 1px drop shadow
			}
			off := y*4 + (x >> 1)
			if (x & 1) == 0 {
				t[off] |= px << 4
			} else {
				t[off] |= px
			}
		}
	}
	return t
}

func stoneBodyTile(tx, ty int) uint16 {
	if ((tx + ty) & 1) == 0 {
		return tileStoneA
	}
	return tileStoneB
}

func (g *relicRunGame) setCell(tx, ty int, tile uint16, attr uint8) {
	if tx < 0 || tx >= stageW || ty < 0 || ty >= stageH {
		return
	}
	idx := ty*stageW + tx
	g.tiles[idx] = tile
	g.attrs[idx] = attr
	g.tmAttr[idx] = attr
}

func (g *relicRunGame) attrAt(tx, ty int) uint8 {
	if tx < 0 || tx >= stageW {
		return physics.TileAttrSolid
	}
	if ty < 0 || ty >= stageH {
		return physics.TileAttrAir
	}
	return g.attrs[ty*stageW+tx]
}

func (g *relicRunGame) buildStage() {
	for i := range g.tiles {
		g.tiles[i] = tileEmpty
		g.attrs[i] = physics.TileAttrAir
		g.tmAttr[i] = tilemap.AttrAir
	}

	// Base floor across all 96 columns (rows 23..27).
	for x := 0; x < stageW; x++ {
		g.setCell(x, 23, tileStoneTop, physics.TileAttrSolid)
		for y := 24; y < stageH; y++ {
			g.setCell(x, y, stoneBodyTile(x, y), physics.TileAttrSolid)
		}
	}

	// Raised plateau with 45-degree ascending & descending slopes (x=18..33).
	g.setCell(18, 22, tileSlope45L, physics.TileAttrSlope45L)
	g.setCell(19, 21, tileSlope45L, physics.TileAttrSlope45L)
	for x := 18; x <= 33; x++ {
		g.setCell(x, 23, stoneBodyTile(x, 23), physics.TileAttrSolid)
	}
	for x := 19; x <= 32; x++ {
		g.setCell(x, 22, stoneBodyTile(x, 22), physics.TileAttrSolid)
	}
	for x := 20; x <= 31; x++ {
		g.setCell(x, 21, tileStoneTop, physics.TileAttrSolid)
	}
	g.setCell(32, 21, tileSlope45R, physics.TileAttrSlope45R)
	g.setCell(33, 22, tileSlope45R, physics.TileAttrSlope45R)

	// One-way elevated carved temple ledges (jump through from below, Down+Jump drop-through).
	g.buildOneWayPlatform(40, 48, 18)
	g.buildOneWayPlatform(54, 62, 15)
	g.buildOneWayPlatform(68, 76, 18)

	// 32x32 Carved Temple Goal Gate at x=88..91, y=19..22 (rests flush on floor row 23).
	for gy := 0; gy < 4; gy++ {
		for gx := 0; gx < 4; gx++ {
			t := tileGateBase + uint16(gy*4+gx)
			g.setCell(88+gx, 19+gy, t, physics.TileAttrAir)
		}
	}

	// Collectibles (6 sparkling 16x16 relic crystals along the path).
	g.gems = [numGems]gem{
		{x: 108, y: 164},
		{x: 200, y: 148},
		{x: 344, y: 124},
		{x: 456, y: 100},
		{x: 568, y: 124},
		{x: 660, y: 164},
	}

	// Patrol enemies (16x16 Ruin Guardian Slimes).
	g.foes = [numPatrols]patrol{
		{x: 224, y: 152, minX: 168, maxX: 240, vx: 1},
		{x: 440, y: 168, minX: 392, maxX: 492, vx: 1},
		{x: 620, y: 168, minX: 572, maxX: 660, vx: -1},
	}
}

func (g *relicRunGame) buildOneWayPlatform(x0, x1, y int) {
	for x := x0; x <= x1; x++ {
		t := tileOneWayM
		if x == x0 {
			t = tileOneWayL
		} else if x == x1 {
			t = tileOneWayR
		}
		g.setCell(x, y, t, physics.TileAttrOneWay)
	}
}

func (g *relicRunGame) resetPlayer() {
	heroBody = physics.Body{
		X:        32 << physics.SubShift9,
		Y:        172 << physics.SubShift9,
		HitBox:   physics.Box{Left: 5, Right: 5, Top: 11, Bottom: 12},
		Grounded: true,
	}
	g.facingLeft = false
	g.anim.Reset(clipIdle)
	g.tick = 0
	g.camX = 0
	g.prevCol = -1
	g.relics = 0
	g.hp = maxHP
	g.invuln = 0
	g.clearTimer = 0
	g.buildStage()
}

func (g *relicRunGame) triggerSFX(period uint16, dur uint8) {
	g.sfxPeriod = period
	g.sfxTimer = dur
}

func (g *relicRunGame) drawColumn(scr *chibiten.Screen, col int16) {
	if col < 0 || col >= stageW {
		return
	}
	planeX := uint8(col & 63)
	for y := uint8(2); y < stageH; y++ {
		t := g.tiles[int(y)*stageW+int(col)]
		scr.SetTile(chibiten.PlaneA, planeX, y, t, 1, false, false, false)
	}
}

func (g *relicRunGame) Update() error {
	if !g.initialized {
		stageDirector.Start(modePlay)
		g.resetPlayer()
		audio.SilenceAll()
	}

	g.tick++

	if g.sfxTimer > 0 {
		audio.SetPSGTone(0, g.sfxPeriod, 3)
		g.sfxTimer--
		if g.sfxTimer == 0 {
			audio.SetPSGTone(0, 0, 15)
		}
	}

	if stageDirector.ActiveMode == modeClear {
		g.clearTimer++
		if g.clearTimer > 45 || input.JustPressed(0, input.BtnStart) {
			g.resetPlayer()
			stageDirector.Go(modePlay, scene.FadeOut(2))
		}
		return nil
	}

	// Horizontal run control.
	const runSpeed = int16(2 << physics.SubShift9)
	if input.IsHeld(0, input.BtnLeft) {
		heroBody.VX = -runSpeed
		g.facingLeft = true
	} else if input.IsHeld(0, input.BtnRight) {
		heroBody.VX = runSpeed
		g.facingLeft = false
	} else {
		heroBody.VX = 0
	}

	// Jump and Down+Jump one-way drop-through.
	checkOneWay := true
	if heroBody.Grounded && input.JustPressed(0, input.BtnA) {
		if input.IsHeld(0, input.BtnDown) {
			checkOneWay = false
			heroBody.Grounded = false
			heroBody.VY = int16(2 << physics.SubShift9)
		} else {
			heroBody.VY = -int16(5 << physics.SubShift9)
			heroBody.Grounded = false
			g.triggerSFX(120, 7)
		}
	}

	heroBody.ApplyGravity(int16(1<<(physics.SubShift9-2)), int16(6<<physics.SubShift9))
	_ = physics.ResolveChunkBody(&heroBody, g.attrAt, physics.SubShift9, checkOneWay)

	// Update multi-frame hero animation clip.
	if !heroBody.Grounded {
		if heroBody.VY < 0 {
			g.anim.Play(clipJumpUp)
		} else {
			g.anim.Play(clipFall)
		}
	} else if heroBody.VX != 0 {
		g.anim.Play(clipRun)
	} else {
		g.anim.Play(clipIdle)
	}
	g.anim.Update(heroClips[:], heroSteps[:])

	px := int16(heroBody.X >> physics.SubShift9)
	py := int16(heroBody.Y >> physics.SubShift9)

	// Camera smoothly follows player within stage bounds.
	targetCam := px - 140
	if targetCam < 0 {
		targetCam = 0
	}
	maxCam := int16(stageW*8 - chibiten.ScreenWidth)
	if targetCam > maxCam {
		targetCam = maxCam
	}
	g.camX = targetCam

	// Collect 16x16 relic crystals.
	for i := 0; i < numGems; i++ {
		if g.gems[i].collected {
			continue
		}
		if physics.OverlapAABB(int32(px-5), int32(py-11), int32(px+5), int32(py+12),
			int32(g.gems[i].x+2), int32(g.gems[i].y+2), int32(g.gems[i].x+14), int32(g.gems[i].y+14)) {
			g.gems[i].collected = true
			g.relics++
			g.triggerSFX(70, 9)
		}
	}

	// Update 16x16 patrol Ruin Guardian Slimes.
	if g.invuln > 0 {
		g.invuln--
	}
	for i := 0; i < numPatrols; i++ {
		if g.foes[i].defeated {
			continue
		}
		g.foes[i].x += g.foes[i].vx
		if g.foes[i].x <= g.foes[i].minX {
			g.foes[i].vx = 1
		} else if g.foes[i].x >= g.foes[i].maxX {
			g.foes[i].vx = -1
		}
		if physics.OverlapAABB(int32(px-5), int32(py-11), int32(px+5), int32(py+12),
			int32(g.foes[i].x+2), int32(g.foes[i].y+2), int32(g.foes[i].x+14), int32(g.foes[i].y+16)) {
			if heroBody.VY > 0 && py+12 < g.foes[i].y+10 {
				g.foes[i].defeated = true
				heroBody.VY = -int16(4 << physics.SubShift9)
				g.triggerSFX(95, 8)
			} else if g.invuln == 0 {
				g.invuln = 45
				g.triggerSFX(240, 10)
				if g.hp > 1 {
					g.hp--
				} else {
					g.resetPlayer()
					break
				}
			}
		}
	}

	// Goal gate trigger at x >= 712 (center of 32x32 temple gate).
	if px >= 712 && !stageDirector.Transitioning() {
		g.triggerSFX(55, 14)
		stageDirector.Go(modeClear, scene.FadeOut(2))
	}
	return nil
}

func (g *relicRunGame) initPalettes(scr *chibiten.Screen) {
	// Palette 0: Twilight sky, distant pillars, vines, Window HUD.
	scr.SetPaletteColor(0, 0, 0, 0, 1)
	scr.SetPaletteColor(0, 1, 1, 1, 3)
	scr.SetPaletteColor(0, 2, 1, 2, 4)
	scr.SetPaletteColor(0, 3, 2, 3, 5)
	scr.SetPaletteColor(0, 4, 3, 4, 6)
	scr.SetPaletteColor(0, 5, 1, 2, 3)
	scr.SetPaletteColor(0, 6, 2, 3, 4)
	scr.SetPaletteColor(0, 7, 3, 4, 5)
	scr.SetPaletteColor(0, 8, 1, 3, 2)
	scr.SetPaletteColor(0, 9, 2, 5, 3)
	scr.SetPaletteColor(0, 10, 4, 6, 4)
	scr.SetPaletteColor(0, 11, 0, 0, 1)
	scr.SetPaletteColor(0, 12, 2, 2, 3)
	scr.SetPaletteColor(0, 13, 5, 5, 6)
	scr.SetPaletteColor(0, 14, 7, 6, 3)
	scr.SetPaletteColor(0, 15, 7, 7, 7)

	// Palette 1: Foreground temple stone masonry, moss, gold carvings, runes.
	scr.SetPaletteColor(1, 1, 1, 1, 1)
	scr.SetPaletteColor(1, 2, 2, 2, 2)
	scr.SetPaletteColor(1, 3, 3, 3, 2)
	scr.SetPaletteColor(1, 4, 4, 4, 3)
	scr.SetPaletteColor(1, 5, 5, 5, 4)
	scr.SetPaletteColor(1, 6, 6, 6, 5)
	scr.SetPaletteColor(1, 7, 7, 7, 6)
	scr.SetPaletteColor(1, 8, 1, 3, 1)
	scr.SetPaletteColor(1, 9, 2, 4, 2)
	scr.SetPaletteColor(1, 10, 3, 6, 2)
	scr.SetPaletteColor(1, 11, 4, 2, 1)
	scr.SetPaletteColor(1, 12, 6, 4, 1)
	scr.SetPaletteColor(1, 13, 7, 6, 2)
	scr.SetPaletteColor(1, 14, 1, 4, 5)
	scr.SetPaletteColor(1, 15, 4, 7, 7)

	// Palette 2: Hero Explorer (ochre hat, teal tunic, crimson scarf/cape, gold buckle).
	scr.SetPaletteColor(2, 1, 1, 0, 1)
	scr.SetPaletteColor(2, 2, 4, 2, 1)
	scr.SetPaletteColor(2, 3, 6, 4, 2)
	scr.SetPaletteColor(2, 4, 7, 6, 4)
	scr.SetPaletteColor(2, 5, 6, 4, 3)
	scr.SetPaletteColor(2, 6, 7, 5, 4)
	scr.SetPaletteColor(2, 7, 7, 7, 6)
	scr.SetPaletteColor(2, 8, 0, 3, 3)
	scr.SetPaletteColor(2, 9, 1, 5, 5)
	scr.SetPaletteColor(2, 10, 3, 7, 6)
	scr.SetPaletteColor(2, 11, 4, 0, 1)
	scr.SetPaletteColor(2, 12, 6, 1, 1)
	scr.SetPaletteColor(2, 13, 7, 3, 2)
	scr.SetPaletteColor(2, 14, 7, 6, 1)
	scr.SetPaletteColor(2, 15, 2, 2, 4)

	// Palette 3: Ruin Guardian Slimes, Sparkling Relic Crystals, Goal Portal.
	scr.SetPaletteColor(3, 1, 1, 0, 1)
	scr.SetPaletteColor(3, 2, 1, 3, 1)
	scr.SetPaletteColor(3, 3, 2, 5, 2)
	scr.SetPaletteColor(3, 4, 4, 7, 3)
	scr.SetPaletteColor(3, 5, 6, 7, 5)
	scr.SetPaletteColor(3, 6, 6, 1, 1)
	scr.SetPaletteColor(3, 7, 7, 4, 1)
	scr.SetPaletteColor(3, 8, 4, 1, 4)
	scr.SetPaletteColor(3, 9, 6, 2, 6)
	scr.SetPaletteColor(3, 10, 7, 5, 7)
	scr.SetPaletteColor(3, 11, 0, 4, 6)
	scr.SetPaletteColor(3, 12, 2, 6, 7)
	scr.SetPaletteColor(3, 13, 6, 7, 7)
	scr.SetPaletteColor(3, 14, 7, 6, 1)
	scr.SetPaletteColor(3, 15, 7, 7, 7)
}

func (g *relicRunGame) initBackground(scr *chibiten.Screen) {
	// Plane B: smooth twilight sky gradient with 2-tile wide vine-draped pillars.
	for y := uint8(2); y < stageH; y++ {
		sky := tileSky3
		switch {
		case y <= 5:
			sky = tileSky0
		case y == 6:
			sky = tileSky01
		case y <= 11:
			sky = tileSky1
		case y == 12:
			sky = tileSky12
		case y <= 17:
			sky = tileSky2
		case y == 18:
			sky = tileSky23
		}
		for x := uint8(0); x < 64; x++ {
			colMod := x & 7
			t := sky
			switch colMod {
			case 2:
				if y == 2 {
					t = tilePillarCapL
				} else if y == 5 || y == 10 || y == 15 {
					t = tilePillarVineL
				} else {
					t = tilePillarL
				}
			case 3:
				if y == 2 {
					t = tilePillarCapR
				} else if y == 5 || y == 10 || y == 15 {
					t = tilePillarVineR
				} else {
					t = tilePillarR
				}
			case 5:
				if y == 2 {
					t = tileVineTop
				} else if y == 3 {
					t = tileVineMid
				} else if y == 4 {
					t = tileVineTip
				}
			case 6:
				if (x&8) != 0 && y == 2 {
					t = tileVineTop
				} else if (x&8) != 0 && y == 3 {
					t = tileVineTip
				}
			}
			scr.SetTile(chibiten.PlaneB, x, y, t, 0, false, false, false)
		}
	}

	// Window HUD backdrop & bottom border trim.
	for x := uint8(0); x < 40; x++ {
		scr.SetTile(chibiten.PlaneWindow, x, 0, tileHudBg, 0, false, false, true)
		scr.SetTile(chibiten.PlaneWindow, x, 1, tileHudBorder, 0, false, false, true)
	}
	scr.SetTile(chibiten.PlaneWindow, 32, 0, tileHudGem, 3, false, false, true)
	scr.SetTile(chibiten.PlaneWindow, 35, 0, tileSlash, 0, false, false, true)
}

func (g *relicRunGame) drawHeroSprites(scr *chibiten.Screen) {
	if g.invuln != 0 && (g.invuln&2) != 0 {
		return
	}
	px := int16(heroBody.X >> physics.SubShift9)
	py := int16(heroBody.Y >> physics.SubShift9)
	hx := px - g.camX - 8
	hy := py - 12

	bodyTile := g.anim.FrameID(heroClips[:], heroSteps[:])

	// Choose head frame and subtle vertical bobbing synced to breathing/stride.
	headTile := tileHeroHeadNormal
	headBobY := int16(0)
	if !heroBody.Grounded || heroBody.VX != 0 {
		headTile = tileHeroHeadAction
	}
	switch bodyTile {
	case tileHeroBodyIdle1:
		headBobY = 1
	case tileHeroBodyRun1, tileHeroBodyRun3:
		headBobY = -1
	}

	// Fluttering crimson scarf/cape positioned behind the explorer's shoulders.
	capeTile := tileHeroCape1
	if !heroBody.Grounded || heroBody.VX != 0 {
		if (g.tick & 4) != 0 {
			capeTile = tileHeroCape2
		}
	} else if (g.tick & 16) != 0 {
		capeTile = tileHeroCape2
	}
	capeX := hx - 5
	if g.facingLeft {
		capeX = hx + 13
	}
	capeY := hy + 7 + headBobY
	if !heroBody.Grounded {
		if heroBody.VY < 0 {
			capeY = hy + 9
		} else {
			capeY = hy + 5
		}
	}

	// Emit composite sprites front-to-back (lower SAT index draws in front).
	scr.AddSprite(hx, hy+headBobY, headTile, 2, 2, 2, g.facingLeft, false, true)
	scr.AddSprite(hx, hy+8, bodyTile, 2, 2, 2, g.facingLeft, false, true)
	scr.AddSprite(capeX, capeY, capeTile, 1, 2, 2, g.facingLeft, false, true)
}

func (g *relicRunGame) drawWorldSprites(scr *chibiten.Screen) {
	// 16x16 Sparkling/Rotating Relic Crystals (2 sprites each: sparkle + crystal).
	gemBob := gemBobTable[(g.tick>>4)&3]
	gemShimmer := (g.tick & 8) != 0
	gemTile := tileGem1
	spkTile := tileSparkle1
	if gemShimmer {
		gemTile = tileGem2
		spkTile = tileSparkle2
	}
	for i := 0; i < numGems; i++ {
		if g.gems[i].collected {
			continue
		}
		sx := g.gems[i].x - g.camX
		if sx < -16 || sx >= chibiten.ScreenWidth {
			continue
		}
		sy := g.gems[i].y + gemBob
		spkX := sx + 10
		spkY := sy - 2
		if gemShimmer {
			spkX = sx - 2
			spkY = sy + 8
		}
		scr.AddSprite(spkX, spkY, spkTile, 1, 1, 3, false, false, true)
		scr.AddSprite(sx, sy, gemTile, 2, 2, 3, false, false, true)
	}

	// 16x16 Ruin Guardian Slimes (2 sprites each: bobbing ancient crest + squish/stretch body).
	slimeStretch := (g.tick & 16) != 0
	slimeBody := tileSlimeSquish
	slimeCrest := tileSlimeCrest1
	hopY := int16(0)
	if slimeStretch {
		slimeBody = tileSlimeStretch
		slimeCrest = tileSlimeCrest2
		hopY = -2
	}
	for i := 0; i < numPatrols; i++ {
		if g.foes[i].defeated {
			continue
		}
		sx := g.foes[i].x - g.camX
		if sx < -16 || sx >= chibiten.ScreenWidth {
			continue
		}
		sy := g.foes[i].y + hopY
		flip := g.foes[i].vx < 0
		scr.AddSprite(sx, sy-2, slimeCrest, 2, 1, 3, flip, false, true)
		scr.AddSprite(sx, sy, slimeBody, 2, 2, 3, flip, false, true)
	}

	// 32x32 Carved Temple Goal Gate animated sprites (golden flame + runic portal vortex).
	gateX := int16(88*8) - g.camX
	if gateX > -32 && gateX < chibiten.ScreenWidth {
		portalTile := tilePortal1
		flameTile := tileGateFlame1
		if (g.tick & 8) != 0 {
			portalTile = tilePortal2
			flameTile = tileGateFlame2
		}
		scr.AddSprite(gateX+8, 146, flameTile, 2, 1, 3, false, false, true)
		scr.AddSprite(gateX+8, 164, portalTile, 2, 2, 3, false, false, false)
	}
}

func (g *relicRunGame) Draw(scr *chibiten.Screen) {
	if !g.initialized {
		g.initialized = true
		scr.ConfigureMode(chibiten.Mode320x224, chibiten.PlaneSize64x32)
		scr.BeginBulkLoad()

		g.initPalettes(scr)
		for i := uint16(0); i < artTileCount; i++ {
			scr.LoadTile(1+i, artTiles[i])
		}
		for d := uint16(0); d < 11; d++ {
			scr.LoadTile(tileFontBase+d, makeDigitTile(digitGlyphs[d]))
		}

		g.initBackground(scr)
		for c := int16(0); c < 44; c++ {
			g.drawColumn(scr, c)
		}
		g.prevCol = 0

		scr.DockWindowTop(2)
		scr.EndBulkLoad()
		g.font = ui.Font{BaseTile: tileFontBase, ASCIIBase: '0', Pal: 0, Prio: true}
	}

	stageDirector.Advance(scr, false)

	// Stream newly exposed tilemap columns into Plane A as camera scrolls.
	curCol := g.camX >> 3
	if g.prevCol < 0 {
		for c := curCol; c <= curCol+42; c++ {
			g.drawColumn(scr, c)
		}
	} else if curCol > g.prevCol {
		for c := g.prevCol + 42; c <= curCol+42; c++ {
			g.drawColumn(scr, c)
		}
	} else if curCol < g.prevCol {
		for c := curCol; c < g.prevCol; c++ {
			g.drawColumn(scr, c)
		}
	}
	g.prevCol = curCol

	// Parallax background (0.5x) and foreground tilemap (1.0x).
	scr.SetScroll(chibiten.PlaneB, -(g.camX >> 1), 0)
	scr.SetScroll(chibiten.PlaneA, -g.camX, 0)

	// Window HUD: Crimson Hearts (left) and Relic counter 00/06 (right).
	for i := uint8(0); i < maxHP; i++ {
		t := tileHudHeartEmpty
		if i < g.hp {
			t = tileHudHeartFull
		}
		scr.SetTile(chibiten.PlaneWindow, 2+i, 0, t, 2, false, false, true)
	}
	g.font.DrawUint(scr, chibiten.PlaneWindow, 33, 0, uint32(g.relics), 2, true)
	g.font.DrawUint(scr, chibiten.PlaneWindow, 36, 0, numGems, 2, true)

	// Multi-sprite entities: hero explorer, sparkling crystals, guardian slimes, goal gate.
	scr.ClearSprites()
	g.drawHeroSprites(scr)
	g.drawWorldSprites(scr)
}

func (g *relicRunGame) Layout(w, h int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

var (
	relicGame     relicRunGame
	stageDirector scene.Director
	heroBody      physics.Body
)

func main() {
	if err := chibiten.Run(&relicGame); err != nil {
		panic(err)
	}
}
