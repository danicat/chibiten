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

//chibiten:title "CHIBI TENSHI"
//chibiten:overseas_title "CHIBI TENSHI"
//chibiten:copyright "(C)CHIBITEN 2026"
//chibiten:region JUE
//chibiten:sram

// Chibi Tenshi is a cozy 16-bit sky-cloud platformer dedicated to Paprika,
// an eternal chibi tenshi (little angel) void cat, reuniting with her void
// cat companions Shoyu and Sophie across a twilight starlight sanctuary.
//
// It is the flagship showcase of chibiten: three scenes (title, play,
// victory) driven by scene.Director with palette fades, a hardware-sprite
// cast, parallax scrolling, a window-plane HUD, FM + PSG music and SFX.
//
// Controls:
//   - Left / Right: run across the clouds
//   - A: jump; hold A in the air to glide
//   - B: fetch (toss the paper ball in your mouth, or bat nearby ones)
//   - C: transform between Cat-Girl Angel and Pure Cat Angel
//   - Start: begin, pause, or play again
//
// Run on desktop: go run ./examples/chibitenshi
// Build ROM:      go run ./cmd/chibiten build -o build/chibitenshi.md ./examples/chibitenshi
package main

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/physics"
	"github.com/danicat/chibiten/scene"
	"github.com/danicat/chibiten/sram"
	"github.com/danicat/chibiten/tilemap"
	"github.com/danicat/chibiten/ui"
)

const (
	worldW       = 240 // 1920 px wide (6 screens) sunlit sky sanctuary
	worldH       = 28  // 224 px
	numStars     = 20
	numBalls     = 6
	trailLen     = 32
	maxParticles = 12

	partSparkle uint8 = 1
	partFeather uint8 = 2
	partHeart   uint8 = 3

	modeTitle   uint8 = 1
	modePlay    uint8 = 2
	modeVictory uint8 = 3

	formCatGirl uint8 = 0
	formPureCat uint8 = 1

	transformFrames = 24
)

var (
	tenshiMagic = [4]byte{'P', 'A', 'P', '1'}
	tenshiStore = sram.SlotStore{
		BaseOffset:  0,
		SlotStride:  32,
		PayloadSize: 2,
		SlotCount:   1,
		Version:     1,
		Magic:       tenshiMagic,
	}

	// Subtle sine-like bob table for floating moons and star treats.
	bobTable = [8]int16{0, -1, -2, -2, -1, 0, 1, 1}
)

type starTreat struct {
	x, y      int16
	isFood    bool
	collected bool
}

type paperBall struct {
	x, y     int16
	vx, vy   int16 // 1/4 px fixed-point velocity for smooth playful bounces
	carried  bool
	cooldown uint8
}

type companion struct {
	x, y      int16 // center X, foot Y
	homeX     int16
	reunited  bool
	left      bool
	walking   bool
	walkHold  uint8
	heartTick uint8
}

type particle struct {
	x, y   int16
	vx, vy int8
	life   uint8
	kind   uint8
}

type chibiTenshiGame struct {
	started   bool
	assets    bool
	drawMode  uint8
	frame     uint16
	modeTimer uint16

	form           uint8
	titleForm      uint8
	trotTick       uint16
	facingLeft     bool
	moving         bool
	fluttering     bool
	paused         bool
	pauseShown     bool
	transformTimer uint8
	hitstop        uint8
	purrTimer      uint8
	happyTimer     uint8 // soft happy blush when eating food or reuniting
	woahTimer      uint8 // brief human-mouth paper-ball carry -> "WOAH!" drop gag!
	coyoteTimer    uint8 // grace frames after walking off a ledge
	jumpBufTimer   uint8 // buffered BtnA jump frames before landing
	carriedBall    int8  // index into balls, or -1 if empty mouth
	safeX          int16 // last safe grounded X for pit recovery
	safeY          int16 // last safe grounded Y for pit recovery
	camX           int16
	stars          uint16
	bestStars      uint16
	reunitedCnt    uint8
	shrineGlow     uint8
	hudStars       uint16
	hudHearts      uint8
	hudForm        uint8
	hudBall        int8

	scroller  tilemap.Scroller
	treats    [numStars]starTreat
	balls     [numBalls]paperBall
	shoyu     companion
	sophie    companion
	trailX    [trailLen]int16
	trailY    [trailLen]int16
	trailHd   uint8
	particles [maxParticles]particle
	partIdx   uint8
	font      ui.Font
	hudFont   ui.Font
}

var (
	tenshiGame  chibiTenshiGame
	paprikaBody physics.Body
	director    scene.Director
	gamePal     [chibiten.PaletteColors]chibiten.Color
)

func (g *chibiTenshiGame) spawnParticle(x, y int16, vx, vy int8, life, kind uint8) {
	p := &g.particles[g.partIdx]
	p.x = x
	p.y = y
	p.vx = vx
	p.vy = vy
	p.life = life
	p.kind = kind
	g.partIdx++
	if g.partIdx >= maxParticles {
		g.partIdx = 0
	}
}

func (g *chibiTenshiGame) loadBest() {
	var buf [2]byte
	if _, ok, err := tenshiStore.Load(0, buf[:]); err == nil && ok {
		g.bestStars = uint16(buf[0])<<8 | uint16(buf[1])
	}
}

func (g *chibiTenshiGame) saveBest() {
	if g.stars <= g.bestStars {
		return
	}
	g.bestStars = g.stars
	buf := [2]byte{byte(g.bestStars >> 8), byte(g.bestStars)}
	_ = tenshiStore.Save(0, buf[:])
}

func (g *chibiTenshiGame) setForm(f uint8) {
	g.form = f
	if f == formPureCat {
		paprikaBody.HitBox = physics.Box{Left: 12, Right: 12, Top: 16, Bottom: 8}
	} else {
		paprikaBody.HitBox = physics.Box{Left: 8, Right: 8, Top: 24, Bottom: 8}
	}
}

// resetRun restores a fresh run from ROM spawn tables (treats, balls, companions, Paprika).
func (g *chibiTenshiGame) resetRun() {
	paprikaBody = physics.Body{
		X:        36 << physics.SubShift9,
		Y:        168 << physics.SubShift9,
		Grounded: true,
	}
	g.setForm(formCatGirl)
	g.facingLeft = false
	g.moving = false
	g.fluttering = false
	g.paused = false
	g.pauseShown = false
	g.transformTimer = 0
	g.hitstop = 0
	g.trotTick = 0
	g.purrTimer = 0
	g.happyTimer = 0
	g.woahTimer = 0
	g.coyoteTimer = 0
	g.jumpBufTimer = 0
	g.carriedBall = -1
	g.safeX = 36
	g.safeY = 168
	g.camX = 0
	g.stars = 0
	g.reunitedCnt = 0
	g.shrineGlow = 0
	for i := 0; i < trailLen; i++ {
		g.trailX[i] = 36
		g.trailY[i] = 176
	}
	g.trailHd = 0
	for i := range g.particles {
		g.particles[i].life = 0
	}
	g.partIdx = 0

	g.treats = stage1TreatSpawns
	g.balls = stage1BallSpawns
	g.shoyu = companion{x: stage1ShoyuX, y: stage1ShoyuY, homeX: stage1ShoyuX}
	g.sophie = companion{x: stage1SophieX, y: stage1SophieY, homeX: stage1SophieX, left: true}
}

func (g *chibiTenshiGame) updateParticles() {
	for i := range g.particles {
		p := &g.particles[i]
		if p.life == 0 {
			continue
		}
		p.life--
		if (g.frame & 1) == 0 {
			p.x += int16(p.vx)
			p.y += int16(p.vy)
		}
	}
}

func (g *chibiTenshiGame) Update() error {
	if !g.started {
		g.started = true
		g.loadBest()
		g.resetRun()
		initAudio()
		director.Start(modeTitle)
	}

	g.frame++
	tickAudio()

	switch director.ActiveMode {
	case modeTitle:
		g.updateTitle()
	case modePlay:
		g.updatePlay()
	default:
		g.updateVictory()
	}
	return nil
}

func (g *chibiTenshiGame) updateTitle() {
	g.modeTimer++
	g.updateParticles()
	if g.transformTimer > 0 {
		g.transformTimer--
	}
	// Paprika shows off both forms with a sparkle burst.
	if g.modeTimer%150 == 0 {
		g.titleForm ^= 1
		g.transformTimer = transformFrames
		playSFX(sfxTransform)
	}
	if !director.Transitioning() && (input.JustPressed(0, input.BtnStart) || input.JustPressed(0, input.BtnA)) {
		playSFX(sfxStart)
		director.Go(modePlay, scene.FadeOut(2))
	}
}

func (g *chibiTenshiGame) updateVictory() {
	g.modeTimer++
	g.updateParticles()
	if g.modeTimer%14 == 0 {
		x := int16(40 + int(g.modeTimer*37)%240)
		g.spawnParticle(x, 150, 0, -1, 60, partHeart)
	}
	if g.modeTimer > 90 && !director.Transitioning() &&
		(input.JustPressed(0, input.BtnStart) || input.JustPressed(0, input.BtnA)) {
		playSFX(sfxStart)
		director.Go(modePlay, scene.FadeOut(2))
	}
}

// dropBall releases the carried paper ball at (x, y) with velocity (vx, vy).
func (g *chibiTenshiGame) dropBall(x, y, vx, vy int16, cooldown uint8) {
	b := &g.balls[g.carriedBall]
	b.carried = false
	b.cooldown = cooldown
	b.x = x
	b.y = y
	b.vx = vx
	b.vy = vy
	g.carriedBall = -1
}

// wander makes an unreunited companion stroll gently around her home cloud.
func (c *companion) wander(frame uint16) {
	c.walking = false
	if c.reunited || ((frame>>7)&1) != 0 {
		return
	}
	c.walking = true
	if (frame & 1) != 0 {
		return
	}
	if c.left {
		c.x--
		if c.x <= c.homeX-20 {
			c.left = false
		}
	} else {
		c.x++
		if c.x >= c.homeX+20 {
			c.left = true
		}
	}
}

// follow makes a reunited companion lerp smoothly toward Paprika's trail
// on reunion without snapping, then track the trail tightly with minimal CPU cost.
func (c *companion) follow(tx, ty int16) {
	dx := tx - c.x
	dy := ty - c.y
	if dx == 0 && dy == 0 {
		if c.walkHold > 0 {
			c.walkHold--
		}
		c.walking = c.walkHold > 0
		return
	}
	c.walkHold = 10
	c.walking = true
	if dx > 4 || dx < -4 {
		c.left = dx < 0
		c.x += dx >> 2
	} else {
		if dx != 0 {
			c.left = dx < 0
		}
		c.x = tx
	}
	if dy > 4 || dy < -4 {
		c.y += dy >> 2
	} else {
		c.y = ty
	}
}

func (g *chibiTenshiGame) updatePlay() {
	if !director.Transitioning() && input.JustPressed(0, input.BtnStart) {
		g.paused = !g.paused
		pauseAudio(g.paused)
		if g.paused {
			g.saveBest()
		}
	}
	if g.paused {
		return
	}
	if g.hitstop > 0 {
		g.hitstop--
		return
	}
	g.modeTimer++

	cat := g.form == formPureCat
	px := int16(paprikaBody.X >> physics.SubShift9)
	py := int16(paprikaBody.Y >> physics.SubShift9)

	// BtnC: transform with a sparkle burst, a brief hitstop and a chime.
	if g.transformTimer > 0 {
		g.transformTimer--
	}
	if input.JustPressed(0, input.BtnC) && g.transformTimer == 0 {
		if cat {
			g.setForm(formCatGirl)
			if g.carriedBall >= 0 {
				// Keep the paper ball in her human mouth briefly, then drop it with a "WOAH!" face!
				g.woahTimer = 42
			}
		} else {
			g.setForm(formPureCat)
			g.woahTimer = 0
		}
		g.transformTimer = transformFrames
		g.hitstop = 4
		playSFX(sfxTransform)
		g.spawnParticle(px-6, py-14, -1, -1, 20, partSparkle)
		g.spawnParticle(px+6, py-14, 1, -1, 20, partSparkle)
		return
	}
	if g.woahTimer > 0 {
		g.woahTimer--
		if g.woahTimer == 22 && g.carriedBall >= 0 {
			dir := int16(6)
			if g.facingLeft {
				dir = -6
			}
			g.dropBall(px+dir, py-14, dir, -6, 30)
			playSFX(sfxPaper)
			g.spawnParticle(px+dir, py-18, 0, -1, 18, partSparkle)
		}
	}

	// Horizontal movement: the pure cat is faster.
	moveSpeed := int16(2 << physics.SubShift9)
	if cat {
		moveSpeed = int16(3 << physics.SubShift9)
	}
	g.moving = false
	if input.IsHeld(0, input.BtnLeft) {
		paprikaBody.VX = -moveSpeed
		g.facingLeft = true
		g.moving = true
	} else if input.IsHeld(0, input.BtnRight) {
		paprikaBody.VX = moveSpeed
		g.facingLeft = false
		g.moving = true
	} else {
		paprikaBody.VX = 0
	}
	if g.moving && paprikaBody.Grounded {
		g.trotTick++
		if g.trotTick >= 24 {
			g.trotTick = 0
		}
	}

	// BtnA: jump (with 6-frame coyote time, 6-frame jump buffer, variable jump height),
	// then hold to flutter-glide on the way down.
	if paprikaBody.Grounded {
		g.coyoteTimer = 6
	} else if g.coyoteTimer > 0 {
		g.coyoteTimer--
	}
	if input.JustPressed(0, input.BtnA) {
		g.jumpBufTimer = 6
	} else if g.jumpBufTimer > 0 {
		g.jumpBufTimer--
	}
	g.fluttering = false
	if g.jumpBufTimer > 0 && g.coyoteTimer > 0 {
		if cat {
			paprikaBody.VY = -int16(6 << physics.SubShift9)
		} else {
			paprikaBody.VY = -int16(5 << physics.SubShift9)
		}
		paprikaBody.Grounded = false
		g.coyoteTimer = 0
		g.jumpBufTimer = 0
		playSFX(sfxJump)
		g.spawnParticle(px-8, py-4, -1, 1, 22, partFeather)
		g.spawnParticle(px+6, py-4, 1, 1, 22, partFeather)
	} else if !paprikaBody.Grounded && !input.IsHeld(0, input.BtnA) && paprikaBody.VY < -int16(2<<physics.SubShift9) {
		// Variable jump height: releasing BtnA early cuts upward velocity for short hops.
		paprikaBody.VY = -int16(2 << physics.SubShift9)
	} else if !paprikaBody.Grounded && input.IsHeld(0, input.BtnA) && paprikaBody.VY > 0 {
		g.fluttering = true
		if cat {
			paprikaBody.VY = int16(1 << physics.SubShift9)
		} else {
			paprikaBody.VY = int16(1 << (physics.SubShift9 - 1))
		}
		if (g.frame & 15) == 0 {
			playSFX(sfxFlutter)
		}
		if (g.frame & 7) == 0 {
			vx := int8(-1)
			if (g.frame & 8) != 0 {
				vx = 1
			}
			g.spawnParticle(px, py-6, vx, 1, 24, partFeather)
		}
	}

	// BtnB: fetch. Toss the paper ball in her mouth, or purr and bat nearby balls.
	if input.JustPressed(0, input.BtnB) && g.purrTimer == 0 {
		if g.carriedBall >= 0 {
			g.woahTimer = 0
			if g.facingLeft {
				g.dropBall(px-22, py-8, -10, -12, 18)
			} else {
				g.dropBall(px+6, py-8, 10, -12, 18)
			}
			playSFX(sfxPaper)
		} else {
			g.purrTimer = 24
			playSFX(sfxStar)
			g.spawnParticle(px-4, py-34, 0, -1, 26, partHeart)
			for i := 0; i < numBalls; i++ {
				b := &g.balls[i]
				dx := b.x - px
				dy := b.y - py
				if !b.carried && dx >= -40 && dx <= 40 && dy >= -32 && dy <= 32 {
					b.vy = -10
					b.vx = 8
					if g.facingLeft {
						b.vx = -8
					}
					b.cooldown = 14
				}
			}
			if g.shoyu.reunited {
				g.shoyu.heartTick = 36
			}
			if g.sophie.reunited {
				g.sophie.heartTick = 36
			}
		}
	}
	if g.purrTimer > 0 {
		g.purrTimer--
	}
	if g.happyTimer > 0 {
		g.happyTimer--
	}

	paprikaBody.ApplyGravity(int16(1<<(physics.SubShift9-2)), int16(5<<physics.SubShift9))
	_, _ = paprikaBody.MoveAndCollide(&stage1Map, physics.SubShift9, true)
	const minX = int32(12) << physics.SubShift9
	const maxX = int32(worldW*8-12) << physics.SubShift9
	if paprikaBody.X < minX {
		paprikaBody.X = minX
		paprikaBody.VX = 0
	} else if paprikaBody.X > maxX {
		paprikaBody.X = maxX
		paprikaBody.VX = 0
	}

	// Track last safe grounded spot and recover cleanly with sparkles if Paprika dips below the river.
	px = int16(paprikaBody.X >> physics.SubShift9)
	py = int16(paprikaBody.Y >> physics.SubShift9)
	if paprikaBody.Grounded && (g.frame&3) == 0 {
		g.safeX = px
		g.safeY = py
	}
	if py > 208 {
		respawnY := g.safeY - 12
		if respawnY < 24 {
			respawnY = 24
		}
		paprikaBody.X = int32(g.safeX) << physics.SubShift9
		paprikaBody.Y = int32(respawnY) << physics.SubShift9
		paprikaBody.VX = 0
		paprikaBody.VY = -int16(3 << physics.SubShift9)
		paprikaBody.Grounded = false
		g.coyoteTimer = 0
		px = g.safeX
		py = respawnY
		playSFX(sfxFlutter)
		g.spawnParticle(px-8, py-6, -1, -1, 22, partSparkle)
		g.spawnParticle(px+8, py-6, 1, -1, 22, partSparkle)
		g.spawnParticle(px-4, py, -1, 1, 20, partFeather)
		g.spawnParticle(px+4, py, 1, 1, 20, partFeather)
	}
	footY := py + 8

	// Distance-based trail: only record samples when Paprika moves so Shoyu and Sophie
	// hold their spacing behind her when idle instead of collapsing onto her pixel.
	tdx := px - g.trailX[g.trailHd]
	tdy := footY - g.trailY[g.trailHd]
	if tdx >= 2 || tdx <= -2 || tdy >= 2 || tdy <= -2 {
		g.trailHd = (g.trailHd + 1) & (trailLen - 1)
		g.trailX[g.trailHd] = px
		g.trailY[g.trailHd] = footY
	}

	g.updateParticles()

	// Smooth camera follow.
	targetCam := px - 140
	if targetCam < 0 {
		targetCam = 0
	}
	maxCam := int16(worldW*8 - chibiten.ScreenWidth)
	if targetCam > maxCam {
		targetCam = maxCam
	}
	g.camX = targetCam

	// Collect treats (wider radius while purring).
	reach := int16(12)
	if g.purrTimer > 0 {
		reach = 30
	}
	rx0 := px - reach
	rx1 := px + reach
	ry0 := py - reach
	ry1 := py + reach
	for i := 0; i < numStars; i++ {
		t := &g.treats[i]
		if t.collected {
			continue
		}
		if rx1 > t.x && rx0 < t.x+16 && ry1 > t.y && ry0 < t.y+16 {
			t.collected = true
			g.stars++
			if t.isFood {
				g.happyTimer = 36 // Paprika loves food: happy blush!
				playSFX(sfxFood)
				g.spawnParticle(t.x+4, t.y, 0, -1, 22, partHeart)
			} else {
				playSFX(sfxStar)
				g.spawnParticle(t.x+4, t.y+2, 0, -1, 18, partSparkle)
			}
		}
	}

	// Paper balls bounce around; the pure cat pounces and carries one in her mouth.
	for i := 0; i < numBalls; i++ {
		b := &g.balls[i]
		if b.cooldown > 0 {
			b.cooldown--
		}
		if b.carried {
			continue
		}
		if b.vx != 0 || b.vy != 0 {
			nextX := b.x + (b.vx >> 2)
			if nextX < 8 {
				b.x = 8
				b.vx = -(b.vx >> 1)
			} else if nextX > worldW*8-24 {
				b.x = worldW*8 - 24
				b.vx = -(b.vx >> 1)
			} else if b.vx > 0 && stage1Map.AttrAtTile((nextX+14)>>3, (b.y+8)>>3) == tilemap.AttrSolid {
				b.vx = -(b.vx >> 1)
			} else if b.vx < 0 && stage1Map.AttrAtTile((nextX+2)>>3, (b.y+8)>>3) == tilemap.AttrSolid {
				b.vx = -(b.vx >> 1)
			} else {
				b.x = nextX
			}
			b.y += b.vy >> 2
			b.vy++
			if b.vy > 14 {
				b.vy = 14
			}
			footTileX := (b.x + 8) >> 3
			footTileY := (b.y + 13) >> 3
			if b.vy > 0 && stage1Map.AttrAtTile(footTileX, footTileY) != tilemap.AttrAir {
				b.y = footTileY*8 - 13
				b.vy = -(b.vy >> 1)
				if b.vy > -3 {
					b.vy = 0
				}
				if b.vx > 0 {
					b.vx -= 2
					if b.vx < 0 {
						b.vx = 0
					}
				} else if b.vx < 0 {
					b.vx += 2
					if b.vx > 0 {
						b.vx = 0
					}
				}
			}
			if b.y > 208 {
				b.x = stage1BallSpawns[i].x
				b.y = stage1BallSpawns[i].y
				b.vy = 0
				b.vx = 0
				b.cooldown = 18
				g.spawnParticle(b.x+4, b.y, 0, -1, 18, partSparkle)
			}
		}
		if cat && g.carriedBall < 0 && b.cooldown == 0 &&
			px+16 > b.x && px-16 < b.x+16 && footY > b.y && py-14 < b.y+16 {
			b.carried = true
			b.vx = 0
			b.vy = 0
			g.carriedBall = int8(i)
			playSFX(sfxPaper)
			g.spawnParticle(b.x+4, b.y, 0, -1, 16, partSparkle)
		}
	}

	// Reunite with Shoyu and Sophie, or deliver a fetched paper ball to them.
	g.meet(&g.shoyu, px, py, footY, 4)
	g.meet(&g.sophie, px, py, footY, -4)
	g.shoyu.wander(g.frame)
	g.sophie.wander(g.frame)
	if g.shoyu.reunited {
		idx := (g.trailHd - 10) & (trailLen - 1)
		g.shoyu.follow(g.trailX[idx], g.trailY[idx])
	}
	if g.sophie.reunited {
		idx := (g.trailHd - 20) & (trailLen - 1)
		g.sophie.follow(g.trailX[idx], g.trailY[idx])
	}
	if g.shoyu.heartTick > 0 {
		g.shoyu.heartTick--
	}
	if g.sophie.heartTick > 0 {
		g.sophie.heartTick--
	}

	// Starlight Moon Shrine celebration at the eastern sanctuary (also accepts a fetched paper ball).
	if px >= stage1ShrineX {
		played := false
		if g.carriedBall >= 0 {
			g.dropBall(stage1ShrineX+20, stage1ShrineY, 0, -8, 90)
			g.happyTimer = 50
			playSFX(sfxReunion)
			played = true
		}
		if g.shrineGlow == 0 {
			g.shoyu.heartTick = 60
			g.sophie.heartTick = 60
			g.happyTimer = 60
			if !played {
				playSFX(sfxReunion)
			}
			g.spawnParticle(stage1ShrineX+16, stage1ShrineY-10, -1, -1, 32, partSparkle)
			g.spawnParticle(stage1ShrineX+40, stage1ShrineY-10, 1, -1, 32, partSparkle)
			g.spawnParticle(stage1ShrineX+28, stage1ShrineY-20, 0, -1, 36, partHeart)
		}
		if g.shrineGlow < 120 {
			g.shrineGlow++
		}
		if (g.frame & 15) == 0 {
			ox := int16(12 + ((g.frame >> 2) & 31))
			kind := partSparkle
			if (g.frame & 16) != 0 {
				kind = partHeart
			}
			g.spawnParticle(stage1ShrineX+ox, stage1ShrineY-8, 0, -1, 28, kind)
		}
	}

	// Everyone collected and reunited: celebrate.
	if g.stars >= numStars && g.shoyu.reunited && g.sophie.reunited && !director.Transitioning() {
		g.saveBest()
		director.Go(modeVictory, scene.FadeOut(2))
	}
}

// meet handles Paprika touching a companion: first touch reunites, later touches
// accept a fetched paper ball. dir is the gift's horizontal kick.
func (g *chibiTenshiGame) meet(c *companion, px, py, footY, dir int16) {
	if px+12 <= c.x-16 || px-12 >= c.x+16 || footY <= c.y-20 || py-14 >= c.y {
		return
	}
	if !c.reunited {
		c.reunited = true
		c.heartTick = 48
		g.happyTimer = 40
		g.reunitedCnt++
		playSFX(sfxReunion)
		g.spawnParticle(c.x-4, c.y-28, 0, -1, 28, partHeart)
	}
	if g.carriedBall >= 0 {
		g.dropBall(c.x-8, c.y-16, dir, -8, 90)
		c.heartTick = 48
		g.happyTimer = 40
		playSFX(sfxReunion)
		g.spawnParticle(c.x-4, c.y-28, 0, -1, 28, partHeart)
	}
}

func (g *chibiTenshiGame) Layout(w, h int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func main() {
	if err := chibiten.Run(&tenshiGame); err != nil {
		panic(err)
	}
}

// ---------------------------------------------------------------------------
// Rendering

var skyRowBuf [64]uint16

// buildSky stamps the 32x20 daytime sky panorama onto Plane B (rows 0..19),
// extends the distant hill horizon across rows 20..21 so river water never bleeds
// behind row-22 meadow banks, and fills rows 22..27 with the staggered animated river.
func (g *chibiTenshiGame) buildSky(scr *chibiten.Screen) {
	for y := uint16(0); y < 20; y++ {
		for x := uint16(0); x < 64; x++ {
			skyRowBuf[x] = bgPanoramaMap[y][x&31]
		}
		scr.MapHLine(chibiten.PlaneB, skyRowBuf[:], 0, y, 64)
	}
	for y := uint16(20); y < 22; y++ {
		for x := uint16(0); x < 64; x++ {
			skyRowBuf[x] = 299
		}
		scr.MapHLine(chibiten.PlaneB, skyRowBuf[:], 0, y, 64)
	}
	for y := uint16(22); y < worldH; y++ {
		wy := (y % 3) * 4
		for x := uint16(0); x < 64; x++ {
			wx := (x + y*3) & 3
			skyRowBuf[x] = tileWaterBase + wy + wx
		}
		scr.MapHLine(chibiten.PlaneB, skyRowBuf[:], 0, y, 64)
	}
}

// buildMeadowStage draws a full-width sunlit grass meadow with bushes,
// wildflowers and picket fences above a clean pastel Taruruto-style footer panel.
func buildMeadowStage(scr *chibiten.Screen, topY uint8) {
	for x := uint8(0); x < 40; x++ {
		tx := uint16(x & 15)
		scr.SetTile(chibiten.PlaneA, x, topY, tileMeadowBase+tx, 3, false, false, false)
		scr.SetTile(chibiten.PlaneA, x, topY+1, tileHudBarBot, 3, false, false, true)
		for y := topY + 2; y < worldH; y++ {
			scr.SetTile(chibiten.PlaneA, x, y, tileHudBarTop, 3, false, false, true)
		}
	}
	// Decorative bushes, wildflowers and picket fences flanking the stage.
	bushX := [2]uint8{2, 36}
	for _, bx := range bushX {
		scr.SetTile(chibiten.PlaneA, bx, topY-2, tileBushBase, 3, false, false, false)
		scr.SetTile(chibiten.PlaneA, bx+1, topY-2, tileBushBase+1, 3, false, false, false)
		scr.SetTile(chibiten.PlaneA, bx, topY-1, tileBushBase+2, 3, false, false, false)
		scr.SetTile(chibiten.PlaneA, bx+1, topY-1, tileBushBase+3, 3, false, false, false)
	}
	flowerX := [4]uint8{5, 11, 27, 33}
	for _, fx := range flowerX {
		scr.SetTile(chibiten.PlaneA, fx, topY-1, tileFlowersBase, 3, false, false, false)
		scr.SetTile(chibiten.PlaneA, fx+1, topY-1, tileFlowersBase+1, 3, false, false, false)
	}
	for x := uint8(7); x <= 10; x++ {
		scr.SetTile(chibiten.PlaneA, x, topY-1, tileFenceBase+uint16(x&1), 3, false, false, false)
	}
	for x := uint8(29); x <= 32; x++ {
		scr.SetTile(chibiten.PlaneA, x, topY-1, tileFenceBase+uint16(x&1), 3, false, false, false)
	}
}

// centerText draws s horizontally centered on a 40-column screen.
func (g *chibiTenshiGame) centerText(scr *chibiten.Screen, plane chibiten.Plane, y uint8, s string) {
	g.font.DrawText(scr, plane, uint8((40-len(s))>>1), y, s)
}

// centerHudText draws s centered using the pastel-backed HUD font.
func (g *chibiTenshiGame) centerHudText(scr *chibiten.Screen, plane chibiten.Plane, y uint8, s string) {
	g.hudFont.DrawText(scr, plane, uint8((40-len(s))>>1), y, s)
}

// drawBestStars draws "BEST XX/20" centered on row y using the pastel HUD font.
func (g *chibiTenshiGame) drawBestStars(scr *chibiten.Screen, plane chibiten.Plane, y uint8) {
	g.hudFont.DrawText(scr, plane, 15, y, "BEST ")
	g.hudFont.DrawUint(scr, plane, 20, y, uint32(g.bestStars), 2, true)
	g.hudFont.DrawText(scr, plane, 22, y, "/20")
}

// enterScene rebuilds planes for mode while the display is blanked, then fades in.
func (g *chibiTenshiGame) enterScene(scr *chibiten.Screen, mode uint8) {
	scr.BeginBulkLoad()
	scr.ClearPlane(chibiten.PlaneA)
	scr.ClearPlane(chibiten.PlaneB)
	scr.ClearPlane(chibiten.PlaneWindow)
	scr.ClearHScrollStrips(chibiten.PlaneB)
	g.buildSky(scr)
	g.modeTimer = 0
	g.camX = 0
	g.pauseShown = false
	scr.SetScroll(chibiten.PlaneA, 0, 0)
	scr.HideWindow()

	switch mode {
	case modeTitle:
		g.titleForm = formCatGirl
		g.transformTimer = 0
		g.scroller.StartRow = 0
		g.scroller.RowsPerFrame = 0
		g.scroller.Reset(scr, 0, 0, 0, stage1Parallax)
		drawTitleBanner(scr, 9, 1)
		buildMeadowStage(scr, 18)
		g.drawBestStars(scr, chibiten.PlaneA, 21)
		g.centerHudText(scr, chibiten.PlaneA, 23, "A:JUMP  B:FETCH  C:SWAP")
		g.centerHudText(scr, chibiten.PlaneA, 25, "CHIBITEN  DANICAT.DEV")
		g.centerHudText(scr, chibiten.PlaneA, 26, "(C) 2026 DANIELA PETRUZALEK")
		playSong(songTitle)
	case modePlay:
		g.resetRun()
		g.scroller.StartRow = 3
		g.scroller.RowsPerFrame = 13
		g.scroller.Reset(scr, stage1Map.WorldWidthPx()-chibiten.ScreenWidth, 0, 0, stage1Parallax)
		g.scroller.StreamInitial(scr, &stage1Map)
		for x := uint8(0); x < 40; x++ {
			scr.SetTile(chibiten.PlaneWindow, x, 0, tileHudBarTop, 3, false, false, true)
			scr.SetTile(chibiten.PlaneWindow, x, 1, tileHudBarTop, 3, false, false, true)
			scr.SetTile(chibiten.PlaneWindow, x, 2, tileHudBarBot, 3, false, false, true)
			// Pre-frame the compact pastel pause banner on rows 3..5.
			scr.SetTile(chibiten.PlaneWindow, x, 3, tileHudBarTop, 3, false, false, true)
			scr.SetTile(chibiten.PlaneWindow, x, 4, tileHudBarTop, 3, false, false, true)
			scr.SetTile(chibiten.PlaneWindow, x, 5, tileHudBarBot, 3, false, false, true)
		}
		g.centerHudText(scr, chibiten.PlaneWindow, 4, "PAUSED - PRESS START")
		g.drawHUDStatic(scr)
		scr.DockWindowTop(3)
		playSong(songStage)
	default:
		g.scroller.Reset(scr, 0, 0, 0, stage1Parallax)
		buildMeadowStage(scr, 20)
		g.centerText(scr, chibiten.PlaneA, 4, "REUNITED UNDER THE SKY")
		g.drawBestStars(scr, chibiten.PlaneA, 22)
		g.centerHudText(scr, chibiten.PlaneA, 26, "CHIBITEN  DANICAT.DEV")
		for i := range g.particles {
			g.particles[i].life = 0
		}
		playSong(songVictory)
	}

	director.Fader.StartIn(scr, &gamePal, 2)
	scr.EndBulkLoad()
	g.drawMode = mode
}

func (g *chibiTenshiGame) Draw(scr *chibiten.Screen) {
	if !g.assets {
		g.assets = true
		scr.ConfigureMode(chibiten.Mode320x224, chibiten.PlaneSize64x32)
		scr.BeginBulkLoad()
		loadChibiTenshiAssets(scr)
		for i := uint8(0); i < chibiten.PaletteColors; i++ {
			gamePal[i] = scr.PaletteColor(i>>4, i&15)
		}
		scr.SetBackdrop(0, 1)
		scr.EndBulkLoad()
		g.font = ui.Font{BaseTile: tileFontBase, ASCIIBase: 32, Pal: 3, Prio: true}
		g.hudFont = ui.Font{BaseTile: tileHudFontBase, ASCIIBase: 32, Pal: 3, Prio: true}
	}

	director.Advance(scr, false)
	if !director.Transitioning() {
		director.Fader.Step(scr, false)
	}
	if g.drawMode != director.ActiveMode && !director.Transitioning() {
		g.enterScene(scr, director.ActiveMode)
	}

	scr.ClearSprites()
	switch g.drawMode {
	case modeTitle:
		g.drawTitle(scr)
	case modePlay:
		g.drawPlay(scr)
	default:
		g.drawVictory(scr)
	}
}

// drawParticles emits floating sparkles, feathers and hearts.
func (g *chibiTenshiGame) drawParticles(scr *chibiten.Screen) {
	for i := range g.particles {
		p := &g.particles[i]
		if p.life == 0 {
			continue
		}
		sx := p.x - g.camX
		if sx < -8 || sx >= chibiten.ScreenWidth {
			continue
		}
		var tile uint16
		switch p.kind {
		case partFeather:
			tile = tileFeather0
			if (p.life & 8) != 0 {
				tile = tileFeather1
			}
		case partHeart:
			tile = tileHeart
		default:
			tile = tileSparkle0
			if (p.life & 4) != 0 {
				tile = tileSparkle1
			}
		}
		scr.AddSprite(sx, p.y, tile, 1, 1, 2, false, false, true)
	}
}

// drawPaprika draws Paprika in form at world-screen position (cx, footY)
// using dynamic VBlank-DMA streaming for 4-6 frames per action.
func drawPaprika(scr *chibiten.Screen, form uint8, cx, footY int16, act, animIdx uint8, flip, carrying bool) {
	if form == formPureCat {
		drawPureCat(scr, cx-pureCatW/2, footY-pureCatH, act, animIdx, flip, carrying, true)
	} else {
		drawCatGirl(scr, cx-catGirlW/2, footY-catGirlH, act, animIdx, flip, carrying, true)
	}
}

func (g *chibiTenshiGame) drawTitle(scr *chibiten.Screen) {
	g.scroller.Sync(scr, nil, g.frame)

	// Blinking PRESS START prompt on the pastel footer panel.
	if (g.frame & 63) < 44 {
		g.centerHudText(scr, chibiten.PlaneA, 20, "PRESS START")
	} else {
		g.centerHudText(scr, chibiten.PlaneA, 20, "           ")
	}

	if g.transformTimer > 0 {
		drawTransformFX(scr, 160, 120, transformFrames-g.transformTimer)
	}
	g.drawParticles(scr)

	act := actIdle
	animIdx := uint8((g.frame >> 4) & 3)
	if g.titleForm == formCatGirl && (g.frame&128) != 0 {
		act = actHappy
	}
	drawPaprika(scr, g.titleForm, 160, 146, act, animIdx, false, false)

	compFrame := compIdle
	if (g.frame & 64) != 0 {
		compFrame = compHappy
	}
	drawSophie(scr, 76, 146-companionH, compFrame, false, true)
	drawShoyu(scr, 204, 146-companionH, compFrame, true, true)
}

func (g *chibiTenshiGame) drawVictory(scr *chibiten.Screen) {
	g.scroller.Sync(scr, nil, g.frame)

	if g.modeTimer > 90 {
		if (g.frame & 32) == 0 {
			g.centerHudText(scr, chibiten.PlaneA, 24, "PRESS START TO PLAY AGAIN")
		} else {
			g.centerHudText(scr, chibiten.PlaneA, 24, "                         ")
		}
	}

	g.drawParticles(scr)
	hb := bobTable[(g.frame>>2)&7]
	scr.AddSprite(214, 118+hb, tileHeart, 1, 1, 2, false, false, true)
	scr.AddSprite(102, 118-hb, tileHeart, 1, 1, 2, false, false, true)
	scr.AddSprite(156, 98+hb, tileHeart, 1, 1, 2, false, false, true)
	act := actHappy
	if g.form == formPureCat {
		act = actIdle
	}
	drawPaprika(scr, g.form, 160, 162, act, uint8((g.frame>>4)&3), false, false)
	drawShoyu(scr, 204, 162-companionH, compHappy, true, true)
	drawSophie(scr, 76, 162-companionH, compHappy, false, true)
}

// paprikaAnim picks the current action and frame index (4-6 frames per action).
func (g *chibiTenshiGame) paprikaAnim() (uint8, uint8) {
	if g.form == formCatGirl && g.woahTimer > 0 && g.woahTimer <= 22 {
		return actWoah, 0
	}
	if !paprikaBody.Grounded {
		return actJump, uint8((g.frame >> 2) & 3)
	}
	if g.moving {
		return actRun, uint8(g.trotTick >> 2)
	}
	if g.happyTimer > 0 && g.form == formCatGirl {
		return actHappy, 0
	}
	return actIdle, uint8((g.frame >> 4) & 3)
}

func (g *chibiTenshiGame) drawCompanion(scr *chibiten.Screen, c *companion, isShoyu bool) {
	sx := c.x - g.camX
	if sx < -32 || sx >= chibiten.ScreenWidth+32 {
		return
	}
	frameIdx := compIdle
	if c.walking {
		// Pure 4-frame walk cycle (frames 1..4), staggered by +1/+2 frames so Shoyu
		// and Sophie never collide with Paprika's VBlank DMA upload on the same frame.
		phase := g.frame + 1
		if !isShoyu {
			phase = g.frame + 2
		}
		frameIdx = compWalk0 + uint8((phase>>2)&3)
	} else if c.heartTick > 0 {
		frameIdx = compHappy
	}
	if c.heartTick > 0 {
		hb := bobTable[(g.frame>>2)&7]
		scr.AddSprite(sx-4, c.y-32+hb, tileHeart, 1, 1, 2, false, false, true)
	}
	if isShoyu {
		drawShoyu(scr, sx-companionW/2, c.y-companionH+2, frameIdx, c.left, true)
	} else {
		drawSophie(scr, sx-companionW/2, c.y-companionH+2, frameIdx, c.left, true)
	}
}

func (g *chibiTenshiGame) drawPlay(scr *chibiten.Screen) {
	// Stream newly exposed Plane A columns incrementally (8 rows/frame) and update
	// declarative 6-band Plane B parallax strips via tilemap.Scroller.
	g.scroller.SetCamX(g.camX)
	streamed := g.scroller.Sync(scr, &stage1Map, g.frame)

	g.drawHUD(scr)

	px := int16(paprikaBody.X>>physics.SubShift9) - g.camX
	footY := int16(paprikaBody.Y>>physics.SubShift9) + 10

	// Transform burst, purr ring and particles.
	if g.transformTimer > 0 {
		drawTransformFX(scr, px, footY-18, transformFrames-g.transformTimer)
	}
	if g.purrTimer > 0 {
		r := int16(26 - g.purrTimer)
		sp := tileSparkle0
		if (g.frame & 4) != 0 {
			sp = tileSparkle1
		}
		scr.AddSprite(px-18-r, footY-22, sp, 1, 1, 2, false, false, true)
		scr.AddSprite(px+12+r, footY-22, sp, 1, 1, 2, false, false, true)
		scr.AddSprite(px-4, footY-56-(r>>1), tileHeart, 1, 1, 2, false, false, true)
	}
	// Shrine celebratory aura/sparkles at the Eastern Sky Gazebo once visited.
	if g.shrineGlow > 0 {
		shx := stage1ShrineX + 32 - g.camX
		if shx >= -24 && shx < chibiten.ScreenWidth+24 {
			bob := bobTable[(g.frame>>2)&7]
			sp := tileSparkle0
			if (g.frame & 4) != 0 {
				sp = tileSparkle1
			}
			scr.AddSprite(shx-18, stage1ShrineY-18+bob, sp, 1, 1, 2, false, false, true)
			scr.AddSprite(shx+10, stage1ShrineY-18-bob, sp, 1, 1, 2, false, false, true)
			scr.AddSprite(shx-4, stage1ShrineY-28+bob, tileHeart, 1, 1, 2, false, false, true)
		}
	}
	g.drawParticles(scr)

	act, animIdx := g.paprikaAnim()
	drawPaprika(scr, g.form, px, footY, act, animIdx, g.facingLeft, g.carriedBall >= 0)

	g.drawCompanion(scr, &g.shoyu, true)
	g.drawCompanion(scr, &g.sophie, false)
	// Queue water animation only on frames with no column streaming or sprite DMA pending.
	if !streamed {
		tickWaterAnim(scr, g.frame)
	}

	// Star treats, food bowls and paper balls.
	starBob := bobTable[(g.frame>>3)&7]
	frame := uint8(g.frame >> 4)
	for i := 0; i < numStars; i++ {
		t := &g.treats[i]
		sx := t.x - g.camX
		if t.collected || sx < -16 || sx >= chibiten.ScreenWidth {
			continue
		}
		if t.isFood {
			drawFoodBowl(scr, sx, t.y+(starBob>>1), frame, true)
		} else {
			drawStarTreat(scr, sx, t.y+starBob, frame, true)
		}
	}
	for i := 0; i < numBalls; i++ {
		b := &g.balls[i]
		sx := b.x - g.camX
		if b.carried || sx < -16 || sx >= chibiten.ScreenWidth {
			continue
		}
		drawPaperBall(scr, sx, b.y, uint8(g.frame>>2), true)
	}
}

// drawHUDStatic draws the Taruruto-style pastel HUD labels on row 1 (leaving
// row 0 as a clean top margin and row 2 as the bottom border).
func (g *chibiTenshiGame) drawHUDStatic(scr *chibiten.Screen) {
	scr.SetTile(chibiten.PlaneWindow, 1, 1, tileHudStar, 2, false, false, true)
	g.hudFont.DrawText(scr, chibiten.PlaneWindow, 5, 1, "/20")
	scr.SetTile(chibiten.PlaneWindow, 10, 1, tileHudHeart, 2, false, false, true)
	g.hudFont.DrawText(scr, chibiten.PlaneWindow, 13, 1, "/3")
	g.hudFont.DrawText(scr, chibiten.PlaneWindow, 17, 1, "FORM")
	g.hudStars = 0xFFFF
	g.hudHearts = 0xFF
	g.hudForm = 0xFF
	g.hudBall = -2
}

// drawHUD refreshes the top bar values (treats, hearts, form, action hint) when they change.
func (g *chibiTenshiGame) drawHUD(scr *chibiten.Screen) {
	if g.stars != g.hudStars {
		g.hudStars = g.stars
		tens := uint16(0)
		ones := g.stars
		for ones >= 10 {
			ones -= 10
			tens++
		}
		scr.SetTile(chibiten.PlaneWindow, 3, 1, tileHudFontBase+uint16('0'-32)+tens, 3, false, false, true)
		scr.SetTile(chibiten.PlaneWindow, 4, 1, tileHudFontBase+uint16('0'-32)+ones, 3, false, false, true)
	}
	if g.reunitedCnt != g.hudHearts {
		g.hudHearts = g.reunitedCnt
		scr.SetTile(chibiten.PlaneWindow, 12, 1, tileHudFontBase+uint16('0'-32)+uint16(g.reunitedCnt+1), 3, false, false, true)
	}
	if g.form != g.hudForm {
		g.hudForm = g.form
		if g.form == formPureCat {
			g.hudFont.DrawText(scr, chibiten.PlaneWindow, 22, 1, "CAT ")
		} else {
			g.hudFont.DrawText(scr, chibiten.PlaneWindow, 22, 1, "GIRL")
		}
	}
	hasBall := int8(0)
	if g.carriedBall >= 0 {
		hasBall = 1
	}
	if hasBall != g.hudBall {
		g.hudBall = hasBall
		if hasBall != 0 {
			g.hudFont.DrawText(scr, chibiten.PlaneWindow, 32, 1, "B:TOSS")
		} else {
			g.hudFont.DrawText(scr, chibiten.PlaneWindow, 32, 1, "C:SWAP")
		}
	}

	// Pause banner: expand the pre-framed pastel window strip cleanly over rows 3..5.
	if g.paused != g.pauseShown {
		g.pauseShown = g.paused
		if g.paused {
			scr.DockWindowTop(6)
		} else {
			scr.DockWindowTop(3)
		}
	}
}
