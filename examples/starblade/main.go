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
// fixed-capacity actor pools, fixed-point motion, Z80 CSB FM+PSG soundtrack and
// atomic SFX, Window-plane HUD, and checksummed SRAM high scores.
//
// Run on desktop: go run ./examples/starblade
// Build ROM:      go run ./cmd/chibiten build -o build/starblade.md ./examples/starblade
package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/actor"
	"github.com/danicat/chibiten/fixed"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/sram"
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
	saveMagic      = [4]byte{'S', 'T', 'B', '1'}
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
	x, y   int16
	vx     int16
}

type boom struct {
	active bool
	x, y   int16
	timer  uint8
}

type starbladeGame struct {
	initialized  bool
	frame        uint16
	scrollX      int16
	shipX        fixed.Q16_16
	shipY        fixed.Q16_16
	shipBank     int8
	fireCD       uint8
	charge       uint8
	invuln       uint8
	lives        uint8
	score        uint32
	highScore    uint32
	combo        uint8
	waveTimer    uint16
	waveSub      uint8
	bulletCount  uint8
	boomCount    uint8
	bossActive   bool
	bossHP       uint8
	bossFlash    uint8
	shakeTimer   uint8
	victoryTimer uint8

	// Cached HUD values to avoid redundant per-frame VRAM tile writes on 68000.
	hudDrawn      bool
	hudScore      uint32
	hudHighScore  uint32
	hudLives      uint8
	hudCharge     uint8
	hudBossActive bool
	hudBossHP     uint8

	enemies actor.Pool
	bullets [maxBullets]bullet
	booms   [maxBooms]boom

	scrollInit bool
	prevFarB   int16
	prevMidB   int16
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
	g.bulletCount = 0
	g.boomCount = 0
	g.bossActive = false
	g.bossHP = 0
	g.bossFlash = 0
	g.shakeTimer = 0
	g.victoryTimer = 0
	g.hudDrawn = false
	g.enemies.Clear()
	g.bullets = [maxBullets]bullet{}
	g.booms = [maxBooms]boom{}
	if g.initialized {
		playSong(songStage)
	}
}

func (g *starbladeGame) spawnBullet(beam bool) {
	for i := 0; i < maxBullets; i++ {
		if !g.bullets[i].active {
			bx := int16(g.shipX.Int()) + 26
			by := int16(g.shipY.Int()) + 4
			vx := int16(6)
			if beam {
				bx = int16(g.shipX.Int()) + 24
				by = int16(g.shipY.Int())
				vx = 8
			}
			g.bullets[i] = bullet{
				active: true,
				beam:   beam,
				x:      bx,
				y:      by,
				vx:     vx,
			}
			g.bulletCount++
			if beam {
				playSFX(sfxBeam)
			} else {
				playSFX(sfxLaser)
			}
			return
		}
	}
}

func (g *starbladeGame) spawnBoom(x, y int16) {
	for i := 0; i < maxBooms; i++ {
		if !g.booms[i].active {
			g.booms[i] = boom{active: true, x: x, y: y, timer: 18}
			g.boomCount++
			playSFX(sfxExplosion)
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
			g.victoryTimer = 0
			playSong(songBoss)
			playSFX(sfxBossAlarm)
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

func enemySize(typeID uint8) (int16, int16) {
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
		initAudio()
		playSong(songStage)
	}

	g.frame++
	g.scrollX += 2

	if g.victoryTimer > 0 {
		g.victoryTimer--
		if g.victoryTimer == 0 && !g.bossActive {
			playSong(songStage)
		}
	}

	// 8-way fixed-point movement with diagonal speed normalization + banking pose state.
	dx := int8(0)
	dy := int8(0)
	if input.IsHeld(0, input.BtnLeft) {
		dx = -1
	} else if input.IsHeld(0, input.BtnRight) {
		dx = 1
	}
	g.shipBank = 0
	if input.IsHeld(0, input.BtnUp) {
		dy = -1
		g.shipBank = -1
	} else if input.IsHeld(0, input.BtnDown) {
		dy = 1
		g.shipBank = 1
	}
	speed := fixed.Q16_16(2<<16 + 1<<15) // 2.5 px/frame cardinal
	if dx != 0 && dy != 0 {
		speed = fixed.Q16_16(1<<16 + 3<<14) // 1.75 px/frame diagonal
	}
	if dx < 0 {
		g.shipX -= speed
	} else if dx > 0 {
		g.shipX += speed
	}
	if dy < 0 {
		g.shipY -= speed
	} else if dy > 0 {
		g.shipY += speed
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
			if g.charge == 18 {
				playSFX(sfxPowerup)
			}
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
	if g.shakeTimer > 0 {
		g.shakeTimer--
	}

	// Advance bullets.
	if g.bulletCount > 0 {
		rem := g.bulletCount
		for i := 0; i < maxBullets && rem > 0; i++ {
			b := &g.bullets[i]
			if !b.active {
				continue
			}
			rem--
			b.x += b.vx
			if b.x > chibiten.ScreenWidth+16 {
				b.active = false
				g.bulletCount--
			}
		}
	}

	g.spawnWave()

	// Advance enemies and check collisions using native 16-bit integer AABB checks.
	sx := int16(g.shipX.Int())
	sy := int16(g.shipY.Int())
	px1, py1, px2, py2 := sx+6, sy+3, sx+26, sy+13
	eRem := g.enemies.ActiveCount
	for i := uint8(0); i < actor.MaxActors && eRem > 0; i++ {
		e := &g.enemies.Actors[i]
		if !e.Active {
			continue
		}
		eRem--
		e.Timer++
		if e.User[0] > 0 {
			e.User[0]--
		}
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
			if e.WorldY() < sy {
				e.Y += fixed.FromInt(1)
			} else if e.WorldY() > sy {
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
				playSong(songStage)
			}
			continue
		}

		ew, eh := enemySize(e.TypeID)
		ex2 := ex + ew
		ey2 := ey + eh

		// Bullet vs enemy AABB (inlined 16-bit integer comparisons for 68000 speed).
		killed := false
		if g.bulletCount > 0 {
			bRem := g.bulletCount
			for bi := 0; bi < maxBullets && bRem > 0; bi++ {
				b := &g.bullets[bi]
				if !b.active {
					continue
				}
				bRem--
				bx := b.x
				by := b.y
				bw := int16(16)
				bh := int16(8)
				dmg := uint8(1)
				if b.beam {
					bw = 24
					bh = 16
					dmg = 4
				}
				if bx < ex2 && bx+bw > ex && by < ey2 && by+bh > ey {
					// Charged plasma beams pierce regular enemies; consumed on boss hit or normal lasers.
					if !b.beam || e.TypeID == enemyBoss {
						b.active = false
						g.bulletCount--
					}
					if e.HP <= dmg {
						g.spawnBoom(ex, ey)
						pts := uint32(100) * uint32(g.combo)
						isBoss := e.TypeID == enemyBoss
						if isBoss {
							g.spawnBoom(ex+16, ey+8)
							g.spawnBoom(ex+28, ey+14)
							pts = 1000
							g.bossActive = false
							g.bossHP = 0
							g.bossFlash = 0
							g.shakeTimer = 18
							g.waveTimer = 0
							g.victoryTimer = 150
							playSong(songVictory)
						}
						g.score += pts
						if g.score > g.highScore {
							if isBoss {
								g.saveHighScore()
							} else {
								g.highScore = g.score
							}
						}
						if g.combo < 8 {
							g.combo++
							if g.combo == 8 {
								playSFX(sfxPowerup)
							}
						}
						g.enemies.Despawn(i)
						killed = true
						break
					}
					e.HP -= dmg
					playSFX(sfxHit)
					if e.TypeID == enemyBoss {
						g.bossHP = e.HP
						g.bossFlash = 6
						g.shakeTimer = 3
					} else {
						e.User[0] = 4
					}
				}
			}
		}
		if killed {
			continue
		}

		// Player vs enemy AABB (forgiving arcade core inside 32x16 starfighter).
		if g.invuln == 0 && px1 < ex2 && px2 > ex && py1 < ey2 && py2 > ey {
			g.spawnBoom(sx+8, sy)
			g.combo = 1
			g.invuln = 60
			g.shakeTimer = 10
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

var scorePow10 = [6]uint32{100000, 10000, 1000, 100, 10, 1}

func drawScore6(scr *chibiten.Screen, x uint8, v uint32) {
	if v > 999999 {
		v = 999999
	}
	for i := uint8(0); i < 6; i++ {
		p := scorePow10[i]
		d := uint16(0)
		for v >= p {
			v -= p
			d++
		}
		scr.SetTile(chibiten.PlaneWindow, x+i, 0, tileFont+d, 0, false, false, true)
	}
}

func (g *starbladeGame) drawHUD(scr *chibiten.Screen) {
	if !g.hudDrawn || g.score != g.hudScore {
		drawScore6(scr, 1, g.score)
		g.hudScore = g.score
	}
	if !g.hudDrawn || g.highScore != g.hudHighScore {
		drawScore6(scr, 12, g.highScore)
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
			bars := g.bossHP >> 1
			if bars > 10 {
				bars = 10
			}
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
			c := g.charge
			bars := uint8(0)
			for c >= 3 {
				c -= 3
				bars++
			}
			if bars > 10 {
				bars = 10
			}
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
	rem := g.enemies.ActiveCount
	for i := uint8(0); i < actor.MaxActors && rem > 0; i++ {
		e := &g.enemies.Actors[i]
		if !e.Active {
			continue
		}
		rem--
		ex := e.WorldX()
		ey := e.WorldY()
		pal := uint8(2)
		if e.User[0] > 0 && (e.User[0]&1) != 0 {
			pal = 3
		}
		switch e.TypeID {
		case enemyDrone:
			// 16x16 composite Sine Drone: spinning core sprite + armored gyro hull.
			coreTile := tileDroneCore0
			if (e.Timer>>2)&1 != 0 {
				coreTile = tileDroneCore1
			}
			scr.AddSprite(ex+4, ey+4, coreTile, 1, 1, pal, false, false, true)
			scr.AddSprite(ex, ey, tileDroneHull, 2, 2, pal, false, false, true)

		case enemyDiver:
			// 24x16 composite Dive Striker: hull + separate animated exhaust flame.
			scr.AddSprite(ex, ey, tileDiverHull, 3, 2, pal, false, false, true)
			exTile := tileDiverEx0
			if (e.Timer>>2)&1 != 0 {
				exTile = tileDiverEx1
			}
			scr.AddSprite(ex+20, ey+4, exTile, 1, 1, pal, false, false, true)

		case enemyTurret:
			// 16x16 Armored Deck Turret: dual cannon barrel + heavy armored base.
			recoil := int16(0)
			if (e.Timer>>3)&1 != 0 {
				recoil = 1
			}
			scr.AddSprite(ex-6+recoil, ey+2, tileTurretGun, 2, 1, pal, false, false, true)
			scr.AddSprite(ex, ey, tileTurretBase, 2, 2, pal, false, false, true)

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
	}

	// 3-layer cell-row parallax: far nebula/planet (0.25x), mid trusses (0.5x), station deck (1.0x).
	shake := int16(0)
	if g.shakeTimer > 0 {
		if (g.shakeTimer & 1) != 0 {
			shake = 2
		} else {
			shake = -2
		}
	}
	farB := -(g.scrollX >> 2) + shake
	midB := -(g.scrollX >> 1) + shake
	if !g.scrollInit || farB != g.prevFarB {
		scr.SetHScrollStripRange(chibiten.PlaneB, 2, 12, farB)
		g.prevFarB = farB
	}
	if !g.scrollInit || midB != g.prevMidB {
		scr.SetHScrollStripRange(chibiten.PlaneB, 12, 23, midB)
		g.prevMidB = midB
	}
	g.scrollInit = true
	scr.SetScroll(chibiten.PlaneA, -g.scrollX+shake, 0)

	g.drawHUD(scr)

	// Hardware SAT priority (front-to-back): explosions, player composite, projectiles, enemies.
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
	g.drawPlayerSprites(scr)
	if g.bulletCount > 0 {
		rem := g.bulletCount
		for i := 0; i < maxBullets && rem > 0; i++ {
			b := &g.bullets[i]
			if !b.active {
				continue
			}
			rem--
			if b.beam {
				beamTile := tileBeam0
				if (g.frame>>2)&1 != 0 {
					beamTile = tileBeam1
				}
				scr.AddSprite(b.x, b.y, beamTile, 3, 2, 1, false, false, true)
			} else {
				scr.AddSprite(b.x, b.y, tileLaser, 2, 1, 1, false, false, true)
			}
		}
	}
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
