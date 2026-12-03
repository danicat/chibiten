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

//chibiten:title "STARBLADE"
//chibiten:overseas_title "STARBLADE ARCADE"
//chibiten:copyright "(C)CHIBITEN 2026"
//chibiten:region JUE
//chibiten:sram

// Starblade is an original horizontal arcade shoot-'em-up showcasing Chibiten's
// Tier-1 APIs: 3-layer parallax scrolling, multi-sprite 16-bit composite actors,
// fixed-capacity actor pools, fixed-point motion, FM+PSG audio, Window-plane HUD,
// and checksummed SRAM high scores.
//
// Run on desktop: go run ./examples/starblade
// Build ROM:      go run ./cmd/chibiten build -o build/starblade.md ./examples/starblade
package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/actor"
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/fixed"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/physics"
	"github.com/danicat/chibiten/sram"
	"github.com/danicat/chibiten/ui"
)

const (
	maxBullets = 12
	maxBooms   = 8

	enemyDrone  uint8 = 1
	enemyDiver  uint8 = 2
	enemyTurret uint8 = 3
	enemyBoss   uint8 = 4

	bossMaxHP uint8 = 18
)

var (
	saveMagic = [4]byte{'S', 'T', 'B', '1'}
	bgmFnums  = [16]uint16{
		644, 644, 766, 859, 644, 644, 965, 859,
		723, 723, 859, 965, 1083, 965, 859, 766,
	}
	bassPatch = audio.FMPatch{
		ALG: 2,
		FB:  6,
		PAN: 0xC0,
		Ops: [4]audio.FMOperator{
			{MUL: 1, TL: 26, AR: 31, D1R: 12, D1L: 4, RR: 8},
			{MUL: 2, TL: 30, AR: 31, D1R: 14, D1L: 5, RR: 8},
			{MUL: 1, TL: 24, AR: 31, D1R: 10, D1L: 3, RR: 8},
			{MUL: 1, TL: 6, AR: 31, D1R: 8, D1L: 2, RR: 9},
		},
	}
	highScoreStore = sram.SlotStore{
		BaseOffset:  0,
		SlotStride:  32,
		PayloadSize: 4,
		SlotCount:   1,
		Version:     1,
		Magic:       saveMagic,
	}

	// Minimal 5x7 digit glyphs (0..9) encoded as 7 row bitmasks (bits 4..0).
	digitGlyphs = [10][7]uint8{
		{0x0E, 0x11, 0x13, 0x15, 0x19, 0x11, 0x0E},
		{0x04, 0x0C, 0x04, 0x04, 0x04, 0x04, 0x0E},
		{0x0E, 0x11, 0x01, 0x06, 0x08, 0x10, 0x1F},
		{0x1E, 0x01, 0x01, 0x0E, 0x01, 0x01, 0x1E},
		{0x02, 0x06, 0x0A, 0x12, 0x1F, 0x02, 0x02},
		{0x1F, 0x10, 0x1E, 0x01, 0x01, 0x11, 0x0E},
		{0x0E, 0x10, 0x1E, 0x11, 0x11, 0x11, 0x0E},
		{0x1F, 0x01, 0x02, 0x04, 0x08, 0x08, 0x08},
		{0x0E, 0x11, 0x11, 0x0E, 0x11, 0x11, 0x0E},
		{0x0E, 0x11, 0x11, 0x0F, 0x01, 0x02, 0x0C},
	}
)

type bullet struct {
	active bool
	beam   bool
	x, y   fixed.Q16_16
	vx     fixed.Q16_16
}

type boom struct {
	active bool
	x, y   int16
	timer  uint8
}

type starbladeGame struct {
	initialized bool
	frame       uint16
	scrollX     int16
	shipX       fixed.Q16_16
	shipY       fixed.Q16_16
	shipBank    int8
	fireCD      uint8
	charge      uint8
	invuln      uint8
	lives       uint8
	score       uint32
	highScore   uint32
	combo       uint8
	waveTimer   uint16
	waveSub     uint8
	bgmTick     uint8
	bgmIdx      uint8
	bulletCount uint8
	boomCount   uint8
	bossActive  bool
	bossHP      uint8
	bossFlash   uint8
	sfxLaser    uint8
	sfxBoom     uint8

	// Cached HUD values to avoid redundant per-frame VRAM tile writes on 68000.
	hudDrawn       bool
	hudScore       uint32
	hudHighScore   uint32
	hudLives       uint8
	hudCharge      uint8
	hudBossActive  bool
	hudBossHP      uint8

	enemies actor.Pool
	bullets [maxBullets]bullet
	booms   [maxBooms]boom
	font    ui.Font
}

func makeDigitTile(rows [7]uint8) [32]byte {
	var t [32]byte
	for y := 0; y < 7; y++ {
		bits := rows[y]
		for x := 0; x < 8; x++ {
			var px byte
			if x >= 1 && x <= 5 && ((bits>>(5-x))&1) != 0 {
				px = 15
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

func (g *starbladeGame) loadHighScore() {
	var payload [4]byte
	if _, ok, err := highScoreStore.Load(0, payload[:]); err == nil && ok {
		g.highScore = uint32(payload[0])<<24 | uint32(payload[1])<<16 | uint32(payload[2])<<8 | uint32(payload[3])
	}
}

func (g *starbladeGame) saveHighScore() {
	if g.score <= g.highScore {
		return
	}
	g.highScore = g.score
	payload := [4]byte{
		byte(g.highScore >> 24),
		byte(g.highScore >> 16),
		byte(g.highScore >> 8),
		byte(g.highScore),
	}
	_ = highScoreStore.Save(0, payload[:])
}

func (g *starbladeGame) resetRun() {
	g.shipX = fixed.FromInt(40)
	g.shipY = fixed.FromInt(98)
	g.shipBank = 0
	g.fireCD = 0
	g.charge = 0
	g.invuln = 45
	g.lives = 3
	g.score = 0
	g.combo = 1
	g.waveTimer = 0
	g.waveSub = 0
	g.bgmTick = 0
	g.bgmIdx = 0
	g.bulletCount = 0
	g.boomCount = 0
	g.bossActive = false
	g.bossHP = 0
	g.bossFlash = 0
	g.hudDrawn = false
	g.enemies.Clear()
	g.bullets = [maxBullets]bullet{}
	g.booms = [maxBooms]boom{}
}

func (g *starbladeGame) spawnBullet(beam bool) {
	for i := 0; i < maxBullets; i++ {
		if !g.bullets[i].active {
			bx := g.shipX + fixed.FromInt(26)
			by := g.shipY + fixed.FromInt(4)
			vx := fixed.FromInt(6)
			if beam {
				bx = g.shipX + fixed.FromInt(24)
				by = g.shipY
				vx = fixed.FromInt(8)
			}
			g.bullets[i] = bullet{
				active: true,
				beam:   beam,
				x:      bx,
				y:      by,
				vx:     vx,
			}
			g.bulletCount++
			g.sfxLaser = 8
			return
		}
	}
}

func (g *starbladeGame) spawnBoom(x, y int16) {
	for i := 0; i < maxBooms; i++ {
		if !g.booms[i].active {
			g.booms[i] = boom{active: true, x: x, y: y, timer: 18}
			g.boomCount++
			g.sfxBoom = 12
			return
		}
	}
}

func (g *starbladeGame) spawnWave() {
	g.waveTimer++
	g.waveSub++
	if g.waveSub >= 75 {
		g.waveSub = 0
	}
	// Spawn 48x32 Dreadnought mini-boss at frame 150 if not active.
	if g.waveTimer == 150 && !g.bossActive {
		if idx := g.enemies.Spawn(enemyBoss, 318, 86, 0); idx >= 0 {
			e := &g.enemies.Actors[idx]
			e.HP = bossMaxHP
			e.VX = fixed.FromInt(-1)
			g.bossActive = true
			g.bossHP = bossMaxHP
			g.bossFlash = 0
		}
		return
	}
	if g.bossActive {
		// Periodic escort drone pair while fighting the mini-boss.
		if (g.waveTimer & 63) == 48 {
			for i := int16(0); i < 2; i++ {
				if idx := g.enemies.Spawn(enemyDrone, 322+i*20, 44+i*92, 0); idx >= 0 {
					e := &g.enemies.Actors[idx]
					e.HP = 2
					e.VX = fixed.FromInt(-2)
					e.State = uint8(i * 4)
				}
			}
		}
		return
	}
	switch g.waveSub {
	case 15:
		// Pattern 1: 3 sine-wave armored drones.
		for i := int16(0); i < 3; i++ {
			if idx := g.enemies.Spawn(enemyDrone, 320+i*22, 46+i*40, 0); idx >= 0 {
				e := &g.enemies.Actors[idx]
				e.HP = 2
				e.VX = fixed.FromInt(-2)
				e.State = uint8(i * 3)
			}
		}
	case 40:
		// Pattern 2: 2 fast dive strikers.
		for i := int16(0); i < 2; i++ {
			if idx := g.enemies.Spawn(enemyDiver, 320+i*28, 42+i*88, 0); idx >= 0 {
				e := &g.enemies.Actors[idx]
				e.HP = 2
				e.VX = fixed.FromInt(-3)
			}
		}
	case 60:
		// Pattern 3: Armored deck turret riding the orbital station deck.
		if idx := g.enemies.Spawn(enemyTurret, 320, 170, 0); idx >= 0 {
			e := &g.enemies.Actors[idx]
			e.HP = 3
			e.VX = fixed.FromInt(-2)
		}
	}
}

func (g *starbladeGame) stepAudio() {
	if g.bgmTick == 0 {
		audio.FMNoteOff(0)
		audio.FMNoteOn(0, 3, bgmFnums[g.bgmIdx&15], 0)
		g.bgmIdx = (g.bgmIdx + 1) & 15
	}
	g.bgmTick++
	if g.bgmTick >= 10 {
		g.bgmTick = 0
	}
	if g.sfxLaser > 0 {
		audio.SetPSGTone(0, uint16(64)+uint16(8-g.sfxLaser)*22, 3)
		g.sfxLaser--
		if g.sfxLaser == 0 {
			audio.SetPSGTone(0, 0, 15)
		}
	}
	if g.sfxBoom > 0 {
		vol := uint8(12 - g.sfxBoom)
		if vol > 14 {
			vol = 14
		}
		audio.SetPSGNoise(6, vol)
		g.sfxBoom--
		if g.sfxBoom == 0 {
			audio.SetPSGNoise(6, 15)
		}
	}
}

func enemySize(typeID uint8) (int32, int32) {
	switch typeID {
	case enemyDiver:
		return 24, 16
	case enemyBoss:
		return 48, 32
	default:
		return 16, 16
	}
}

func (g *starbladeGame) Update() error {
	if !g.initialized {
		g.loadHighScore()
		g.resetRun()
		audio.SilenceAll()
		audio.SetFMPatch(0, bassPatch)
		audio.SetFMPan(0, 3)
	}

	g.frame++
	g.scrollX += 2

	// 8-way fixed-point movement + banking pose state.
	speed := fixed.Q16_16(2<<16 + 1<<15) // 2.5 px/frame
	if input.IsHeld(0, input.BtnLeft) {
		g.shipX -= speed
	}
	if input.IsHeld(0, input.BtnRight) {
		g.shipX += speed
	}
	g.shipBank = 0
	if input.IsHeld(0, input.BtnUp) {
		g.shipY -= speed
		g.shipBank = -1
	} else if input.IsHeld(0, input.BtnDown) {
		g.shipY += speed
		g.shipBank = 1
	}
	if g.shipX < fixed.FromInt(16) {
		g.shipX = fixed.FromInt(16)
	}
	if g.shipX > fixed.FromInt(276) {
		g.shipX = fixed.FromInt(276)
	}
	if g.shipY < fixed.FromInt(22) {
		g.shipY = fixed.FromInt(22)
	}
	if g.shipY > fixed.FromInt(166) {
		g.shipY = fixed.FromInt(166)
	}

	// Primary fire + charge beam on BtnA / BtnB.
	if g.fireCD > 0 {
		g.fireCD--
	}
	if input.IsHeld(0, input.BtnA) {
		if g.fireCD == 0 {
			g.spawnBullet(false)
			g.fireCD = 8
		}
	}
	if input.IsHeld(0, input.BtnB) {
		if g.charge < 30 {
			g.charge++
		}
	} else if g.charge > 0 {
		g.spawnBullet(g.charge >= 18)
		g.charge = 0
	}

	if g.invuln > 0 {
		g.invuln--
	}
	if g.bossFlash > 0 {
		g.bossFlash--
	}

	// Advance bullets.
	if g.bulletCount > 0 {
		for i := 0; i < maxBullets; i++ {
			if !g.bullets[i].active {
				continue
			}
			g.bullets[i].x += g.bullets[i].vx
			if g.bullets[i].x.Int() > chibiten.ScreenWidth+16 {
				g.bullets[i].active = false
				g.bulletCount--
			}
		}
	}

	g.spawnWave()

	// Advance enemies and check collisions.
	sx := int32(g.shipX.Int())
	sy := int32(g.shipY.Int())
	for i := uint8(0); i < actor.MaxActors; i++ {
		e := &g.enemies.Actors[i]
		if !e.Active {
			continue
		}
		e.Timer++
		switch e.TypeID {
		case enemyDrone:
			e.X += e.VX
			phase := uint8((e.Timer>>3)+uint16(e.State)) & 3
			if phase < 2 {
				e.Y += fixed.FromInt(1)
			} else {
				e.Y -= fixed.FromInt(1)
			}
		case enemyDiver:
			e.X += e.VX
			if e.WorldY() < int16(sy) {
				e.Y += fixed.FromInt(1)
			} else if e.WorldY() > int16(sy) {
				e.Y -= fixed.FromInt(1)
			}
		case enemyTurret:
			e.X += e.VX
		case enemyBoss:
			if e.WorldX() > 244 {
				e.X += e.VX
			} else {
				if (e.Timer>>5)&1 == 0 {
					e.Y += fixed.FromInt(1)
				} else {
					e.Y -= fixed.FromInt(1)
				}
				if e.WorldY() < 34 {
					e.Y = fixed.FromInt(34)
				}
				if e.WorldY() > 134 {
					e.Y = fixed.FromInt(134)
				}
			}
		}

		ex := e.WorldX()
		ey := e.WorldY()
		if ex < -48 {
			g.enemies.Despawn(i)
			if e.TypeID == enemyBoss {
				g.bossActive = false
			}
			continue
		}

		ew, eh := enemySize(e.TypeID)

		// Bullet vs enemy AABB.
		killed := false
		if g.bulletCount > 0 {
			for bi := 0; bi < maxBullets; bi++ {
				if !g.bullets[bi].active {
					continue
				}
				bx := int32(g.bullets[bi].x.Int())
				by := int32(g.bullets[bi].y.Int())
				bw := int32(16)
				bh := int32(8)
				dmg := uint8(1)
				if g.bullets[bi].beam {
					bw = 24
					bh = 16
					dmg = 4
				}
				if physics.OverlapAABB(bx, by, bx+bw, by+bh, int32(ex), int32(ey), int32(ex)+ew, int32(ey)+eh) {
					g.bullets[bi].active = false
					g.bulletCount--
					if e.HP <= dmg {
						g.spawnBoom(ex, ey)
						pts := uint32(100) * uint32(g.combo)
						if e.TypeID == enemyBoss {
							g.spawnBoom(ex+16, ey+8)
							g.spawnBoom(ex+28, ey+14)
							pts = 1000
							g.bossActive = false
							g.bossHP = 0
							g.bossFlash = 0
							g.waveTimer = 0
						}
						g.score += pts
						if g.combo < 8 {
							g.combo++
						}
						g.saveHighScore()
						g.enemies.Despawn(i)
						killed = true
						break
					}
					e.HP -= dmg
					if e.TypeID == enemyBoss {
						g.bossHP = e.HP
						g.bossFlash = 6
					}
				}
			}
		}
		if killed {
			continue
		}

		// Player vs enemy AABB (forgiving arcade core inside 32x16 starfighter).
		if g.invuln == 0 && physics.OverlapAABB(sx+6, sy+3, sx+26, sy+13, int32(ex), int32(ey), int32(ex)+ew, int32(ey)+eh) {
			g.spawnBoom(int16(sx+8), int16(sy))
			g.combo = 1
			g.invuln = 60
			if g.lives > 1 {
				g.lives--
			} else {
				g.saveHighScore()
				g.resetRun()
				break
			}
		}
	}

	if g.boomCount > 0 {
		for i := 0; i < maxBooms; i++ {
			if g.booms[i].active {
				g.booms[i].timer--
				if g.booms[i].timer == 0 {
					g.booms[i].active = false
					g.boomCount--
				}
			}
		}
	}

	g.stepAudio()
	return nil
}

func buildOrbitalPlanes(scr *chibiten.Screen) {
	// Plane B far layer (rows 2..11): organic deep starfield + nebula clouds.
	for y := uint8(2); y < 12; y++ {
		for x := uint8(0); x < 64; x++ {
			h := (uint16(x)*37 + uint16(y)*73) ^ (uint16(x)*13 + uint16(y)*7)
			switch h & 31 {
			case 0, 9:
				scr.SetTile(chibiten.PlaneB, x, y, tileStarA, 0, false, false, false)
			case 3:
				scr.SetTile(chibiten.PlaneB, x, y, tileStarB, 0, false, false, false)
			case 17:
				scr.SetTile(chibiten.PlaneB, x, y, tileStarC, 0, false, false, false)
			}
		}
	}

	// Distant nebula cloud clusters on Plane B.
	for i := uint8(0); i < 6; i++ {
		scr.SetTile(chibiten.PlaneB, 6+i, 4+(i&1), tileNebula0+uint16(i&3), 0, (i&2) != 0, false, false)
		scr.SetTile(chibiten.PlaneB, 42+i, 7-(i&1), tileNebula0+uint16((i+1)&3), 0, false, (i&2) != 0, false)
	}

	// 32x32 Crescent Gas-Giant Planet on Plane B (cols 24..27, rows 3..6).
	for ty := uint8(0); ty < 4; ty++ {
		for tx := uint8(0); tx < 4; tx++ {
			scr.SetTile(chibiten.PlaneB, 24+tx, 3+ty, tilePlanet+uint16(ty*4+tx), 0, false, false, false)
		}
	}

	// Plane B mid layer (rows 12..22): mid stars + distant orbital superstructure silhouettes.
	for y := uint8(12); y < 19; y++ {
		for x := uint8(0); x < 64; x++ {
			h := (uint16(x)*53 + uint16(y)*29) ^ (uint16(x) * 11)
			if (h & 31) == 5 {
				scr.SetTile(chibiten.PlaneB, x, y, tileStarA, 0, false, false, false)
			} else if (h & 63) == 19 {
				scr.SetTile(chibiten.PlaneB, x, y, tileStarB, 0, false, false, false)
			}
		}
	}
	for x := uint8(0); x < 64; x++ {
		switch x & 7 {
		case 1:
			scr.SetTile(chibiten.PlaneB, x, 19, tileTruss0, 0, false, false, false)
			scr.SetTile(chibiten.PlaneB, x, 20, tileTruss2, 0, false, false, false)
			scr.SetTile(chibiten.PlaneB, x, 21, tileTruss2, 0, false, false, false)
			scr.SetTile(chibiten.PlaneB, x, 22, tileTruss3, 0, false, false, false)
		case 2, 3, 4:
			scr.SetTile(chibiten.PlaneB, x, 20, tileTruss1, 0, false, false, false)
			scr.SetTile(chibiten.PlaneB, x, 21, tileTruss3, 0, false, false, false)
			scr.SetTile(chibiten.PlaneB, x, 22, tileTruss2, 0, false, false, false)
		case 5:
			scr.SetTile(chibiten.PlaneB, x, 21, tileTruss0, 0, false, false, false)
			scr.SetTile(chibiten.PlaneB, x, 22, tileTruss3, 0, false, false, false)
		default:
			scr.SetTile(chibiten.PlaneB, x, 22, tileTruss1, 0, false, false, false)
		}
	}

	// Plane A foreground orbital station deck (rows 23..27).
	for x := uint8(0); x < 64; x++ {
		if (x & 3) == 1 {
			scr.SetTile(chibiten.PlaneA, x, 23, tileDeckTop1, 0, false, false, false)
		} else {
			scr.SetTile(chibiten.PlaneA, x, 23, tileDeckTop0, 0, false, false, false)
		}

		switch x & 3 {
		case 0:
			scr.SetTile(chibiten.PlaneA, x, 24, tileDeckMid0, 0, false, false, false)
		case 1:
			scr.SetTile(chibiten.PlaneA, x, 24, tileDeckMid1, 0, false, false, false)
		case 2:
			scr.SetTile(chibiten.PlaneA, x, 24, tileDeckMid0, 0, true, false, false)
		default:
			scr.SetTile(chibiten.PlaneA, x, 24, tileDeckVent, 0, false, false, false)
		}

		if (x & 1) == 0 {
			scr.SetTile(chibiten.PlaneA, x, 25, tileDeckPipe, 0, false, false, false)
		} else {
			scr.SetTile(chibiten.PlaneA, x, 25, tileDeckBay, 0, false, false, false)
		}

		if (x & 1) == 0 {
			scr.SetTile(chibiten.PlaneA, x, 26, tileDeckBot0, 0, false, false, false)
			scr.SetTile(chibiten.PlaneA, x, 27, tileDeckBot1, 0, false, false, false)
		} else {
			scr.SetTile(chibiten.PlaneA, x, 26, tileDeckBot1, 0, false, false, false)
			scr.SetTile(chibiten.PlaneA, x, 27, tileDeckBot0, 0, false, false, false)
		}
	}

	// Window HUD metallic divider on row 1.
	for x := uint8(0); x < 40; x++ {
		scr.SetTile(chibiten.PlaneWindow, x, 1, tileHudBorder, 0, false, false, true)
	}
}

func (g *starbladeGame) drawHUD(scr *chibiten.Screen) {
	if !g.hudDrawn || g.score != g.hudScore {
		g.font.DrawUint(scr, chibiten.PlaneWindow, 1, 0, g.score, 6, true)
		g.hudScore = g.score
	}
	if !g.hudDrawn || g.highScore != g.hudHighScore {
		g.font.DrawUint(scr, chibiten.PlaneWindow, 12, 0, g.highScore, 6, true)
		g.hudHighScore = g.highScore
	}
	if !g.hudDrawn || g.lives != g.hudLives {
		for i := uint8(0); i < 3; i++ {
			if i < g.lives {
				scr.SetTile(chibiten.PlaneWindow, 21+i, 0, tileLifeIcon, 1, false, false, true)
			} else {
				scr.SetTile(chibiten.PlaneWindow, 21+i, 0, tileEmpty, 0, false, false, true)
			}
		}
		g.hudLives = g.lives
	}

	// Right gauge: Boss HP bar when boss is active, otherwise plasma charge gauge.
	if !g.hudDrawn || g.bossActive != g.hudBossActive || (g.bossActive && g.bossHP != g.hudBossHP) || (!g.bossActive && g.charge != g.hudCharge) {
		if g.bossActive {
			bars := uint8((uint16(g.bossHP) * 10) / uint16(bossMaxHP))
			if bars == 0 && g.bossHP > 0 {
				bars = 1
			}
			for i := uint8(0); i < 10; i++ {
				if i < bars {
					scr.SetTile(chibiten.PlaneWindow, 28+i, 0, tileBarFill, 2, false, false, true)
				} else {
					scr.SetTile(chibiten.PlaneWindow, 28+i, 0, tileBarEmpty, 0, false, false, true)
				}
			}
		} else {
			bars := uint8((uint16(g.charge) * 10) / 30)
			for i := uint8(0); i < 10; i++ {
				if i < bars {
					scr.SetTile(chibiten.PlaneWindow, 28+i, 0, tileBarFill, 1, false, false, true)
				} else {
					scr.SetTile(chibiten.PlaneWindow, 28+i, 0, tileBarEmpty, 0, false, false, true)
				}
			}
		}
		g.hudBossActive = g.bossActive
		g.hudBossHP = g.bossHP
		g.hudCharge = g.charge
	}
	g.hudDrawn = true
}

func (g *starbladeGame) drawPlayerSprites(scr *chibiten.Screen) {
	if g.invuln > 0 && (g.invuln&2) != 0 {
		return
	}
	sx := int16(g.shipX.Int())
	sy := int16(g.shipY.Int())

	// Glowing nose charge-orb sprite when charging BtnB.
	if g.charge >= 6 {
		orbTile := tileOrb0
		if (g.frame>>2)&1 != 0 {
			orbTile = tileOrb1
		}
		scr.AddSprite(sx+26, sy, orbTile, 2, 2, 1, false, false, true)
	}

	// Main 32x16 Starfighter hull with 3 banking poses.
	shipTile := tileShipLevel
	if g.shipBank < 0 {
		shipTile = tileShipUp
	} else if g.shipBank > 0 {
		shipTile = tileShipDown
	}
	scr.AddSprite(sx, sy, shipTile, 4, 2, 1, false, false, true)

	// Separate animated flickering cyan/gold engine thruster flame sprite.
	thrustTile := tileThrust0
	if (g.frame>>2)&1 != 0 {
		thrustTile = tileThrust1
	}
	scr.AddSprite(sx-14, sy+4, thrustTile, 2, 1, 1, false, false, true)
}

func (g *starbladeGame) drawEnemySprites(scr *chibiten.Screen) {
	for i := uint8(0); i < actor.MaxActors; i++ {
		e := &g.enemies.Actors[i]
		if !e.Active {
			continue
		}
		ex := e.WorldX()
		ey := e.WorldY()
		switch e.TypeID {
		case enemyDrone:
			// 16x16 composite Sine Drone: spinning core sprite + armored gyro hull.
			coreTile := tileDroneCore0
			if (e.Timer>>2)&1 != 0 {
				coreTile = tileDroneCore1
			}
			scr.AddSprite(ex+4, ey+4, coreTile, 1, 1, 2, false, false, true)
			scr.AddSprite(ex, ey, tileDroneHull, 2, 2, 2, false, false, true)

		case enemyDiver:
			// 24x16 composite Dive Striker: hull + separate animated exhaust flame.
			scr.AddSprite(ex, ey, tileDiverHull, 3, 2, 2, false, false, true)
			exTile := tileDiverEx0
			if (e.Timer>>2)&1 != 0 {
				exTile = tileDiverEx1
			}
			scr.AddSprite(ex+20, ey+4, exTile, 1, 1, 2, false, false, true)

		case enemyTurret:
			// 16x16 Armored Deck Turret: dual cannon barrel + heavy armored base.
			recoil := int16(0)
			if (e.Timer>>3)&1 != 0 {
				recoil = 1
			}
			scr.AddSprite(ex-6+recoil, ey+2, tileTurretGun, 2, 1, 2, false, false, true)
			scr.AddSprite(ex, ey, tileTurretBase, 2, 2, 2, false, false, true)

		case enemyBoss:
			// 48x32 Multi-Sprite Dreadnought Mini-Boss (5 hardware sprites + hit flash).
			bossPal := uint8(2)
			if g.bossFlash > 0 && (g.bossFlash&1) != 0 {
				bossPal = 3
			}
			coreTile := tileBossCore0
			if (e.Timer>>3)&1 != 0 {
				coreTile = tileBossCore1
			}
			podShift := int16(0)
			if (e.Timer>>3)&1 != 0 {
				podShift = -1
			}
			// Pulsing core + twin weapon pods + front 32x32 hull + rear 16x32 bridge.
			scr.AddSprite(ex+12, ey+8, coreTile, 2, 2, bossPal, false, false, true)
			scr.AddSprite(ex+6+podShift, ey-4, tileBossPod, 2, 1, bossPal, false, false, true)
			scr.AddSprite(ex+6+podShift, ey+28, tileBossPod, 2, 1, bossPal, false, true, true)
			scr.AddSprite(ex, ey, tileBossFront, 4, 4, bossPal, false, false, true)
			scr.AddSprite(ex+32, ey, tileBossRear, 2, 4, bossPal, false, false, true)
		}
	}
}

func (g *starbladeGame) Draw(scr *chibiten.Screen) {
	if !g.initialized {
		g.initialized = true
		scr.ConfigureMode(chibiten.Mode320x224, chibiten.PlaneSize64x32)
		scr.BeginBulkLoad()
		loadAllArt(scr)
		buildOrbitalPlanes(scr)
		scr.DockWindowTop(2)
		scr.EndBulkLoad()

		g.font = ui.Font{BaseTile: tileFont, ASCIIBase: '0', Pal: 0, Prio: true}
	}

	// 3-layer cell-row parallax: far nebula/planet (0.25x), mid trusses (0.5x), station deck (1.0x).
	scr.SetHScrollStripRange(chibiten.PlaneB, 2, 12, -(g.scrollX >> 2))
	scr.SetHScrollStripRange(chibiten.PlaneB, 12, 23, -(g.scrollX >> 1))
	scr.SetHScrollStripRange(chibiten.PlaneA, 23, 28, -g.scrollX)

	g.drawHUD(scr)

	// Hardware sprites: explosions, projectiles, player composite, enemy composites.
	scr.ClearSprites()
	if g.boomCount > 0 {
		for i := 0; i < maxBooms; i++ {
			if !g.booms[i].active {
				continue
			}
			bTile := tileBoom2
			if g.booms[i].timer > 12 {
				bTile = tileBoom0
			} else if g.booms[i].timer > 6 {
				bTile = tileBoom1
			}
			scr.AddSprite(g.booms[i].x, g.booms[i].y, bTile, 2, 2, 2, false, false, true)
		}
	}
	if g.bulletCount > 0 {
		for i := 0; i < maxBullets; i++ {
			if !g.bullets[i].active {
				continue
			}
			bx := int16(g.bullets[i].x.Int())
			by := int16(g.bullets[i].y.Int())
			if g.bullets[i].beam {
				beamTile := tileBeam0
				if (g.frame>>2)&1 != 0 {
					beamTile = tileBeam1
				}
				scr.AddSprite(bx, by, beamTile, 3, 2, 1, false, false, true)
			} else {
				scr.AddSprite(bx, by, tileLaser, 2, 1, 1, false, false, true)
			}
		}
	}
	g.drawPlayerSprites(scr)
	g.drawEnemySprites(scr)
}

func (g *starbladeGame) Layout(w, h int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

var starGame starbladeGame

func main() {
	if err := chibiten.Run(&starGame); err != nil {
		panic(err)
	}
}
