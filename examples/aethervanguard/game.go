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
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/hw/mcd"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/sram"
	"github.com/danicat/chibiten/target"
)

// GameState tracks the active screen and phase of Aether Vanguard.
type GameState uint8

const (
	stateTitle       GameState = 0
	stateStage1      GameState = 1
	stateBossWarning GameState = 2
	stateBoss        GameState = 3
	stateVictory     GameState = 4
	stateGameOver    GameState = 5
)

// EnemyKind determines movement, firing pattern, and the weapon stolen by the Siphon Drone.
type EnemyKind uint8

const (
	enemyInterceptor   EnemyKind = 0
	enemySpreadTurret  EnemyKind = 1
	enemyHomingDrone   EnemyKind = 2
	enemyShieldCarrier EnemyKind = 3
	enemyRailStriker   EnemyKind = 4
	enemyAsteroid      EnemyKind = 5
)

// Enemy is a fixed-size stage enemy slot.
type Enemy struct {
	active      bool
	kind        EnemyKind
	x           int16
	y           int16
	baseY       int16
	vx          int8
	hp          int8
	fireTimer   uint8
	phase       uint8
	hitFlash    uint8
	chargeTimer uint8
}

// PickupKind identifies a collectible dropped by defeated carriers or waves.
type PickupKind uint8

const (
	pickupPower  PickupKind = 0
	pickupShield PickupKind = 1
)

// Pickup is a fixed-size collectible item slot.
type Pickup struct {
	active bool
	kind   PickupKind
	x      int16
	y      int16
	ttl    uint16
}

// Explosion is a brief sprite burst effect.
type Explosion struct {
	active bool
	x      int16
	y      int16
	timer  uint8
}

// DreadnoughtBoss models the multi-part Stage 1 boss with rotating core and destructible wings.
type DreadnoughtBoss struct {
	active      bool
	x           int16
	y           int16
	vy          int8
	coreHP      int16
	maxCoreHP   int16
	leftWingHP  int8
	rightWingHP int8
	phaseTimer  uint16
	angle       uint8
	scale       uint8
	hitFlash    uint8
}

// HighScoreEntry is one Top-5 arcade leaderboard row stored in Sega CD Backup RAM (_BURAM).
type HighScoreEntry struct {
	name  [3]byte
	score uint32
}

const (
	maxEnemies    = 12
	maxExplosions = 8
	maxPickups    = 4
	maxHighScores = 5

	sramOffset    = 0
	sramRecordLen = 4 + maxHighScores*7 // 4-byte magic + 5 * (3 name + 4 score) = 39 bytes

	// CD-DA Red Book tracks.
	trackTitle  uint16 = 2
	trackStage1 uint16 = 3
	trackBoss   uint16 = 4
)

// RF5C164 PCM SFX bank layout matching SFX_PCM.BIN from tools/genassets.
// Sample rate 16000 Hz; each slot starts on a 256-byte page boundary with a silent loop pad.
var (
	sfxStartPage = [4]uint8{0x00, 0x0C, 0x22, 0x45}
	sfxLoopAddr  = [4]uint16{0x0B40, 0x21E0, 0x4460, 0x6DA0}
)

type aetherGame struct {
	initialized bool
	vdpInit     bool
	planeDirty  bool
	hudDirty    bool

	state      GameState
	stateTimer uint16
	frame      uint32
	prevBtns   input.Button

	// Parallax / trench scroll accumulators.
	scrollA int16
	scrollB int16

	// Player state.
	playerX      int16
	playerY      int16
	playerBank   int8 // -1=banking up, 0=level, +1=banking down
	shakeTimer   uint8
	lives        uint8
	shield       uint8
	invulnTimer  uint8
	fireCooldown uint8
	weapon       WeaponKind
	weaponLevel  uint8
	drone        SiphonDrone

	// Scoring & progression.
	score        uint32
	combo        uint16
	comboTimer   uint8
	wave         uint8
	waveKills    uint8
	waveSpawned  uint8
	totalKills   uint16
	spawnTimer   uint8
	siphonSteals uint16
	bossDefeated bool
	sramSaved    bool

	// Fixed-size entity pools (zero heap allocations).
	enemies    [maxEnemies]Enemy
	pBullets   [maxPlayerBullets]Bullet
	eBullets   [maxEnemyBullets]Bullet
	explosions [maxExplosions]Explosion
	pickups    [maxPickups]Pickup
	boss       DreadnoughtBoss

	// RF5C164 PCM round-robin explosion channel (2..5) + load status.
	pcmLoaded    bool
	expPCMChan   uint8
	pcmPlayCount uint32

	// Zero-WRAM disc.Arena views for 16-bit art & stage assets.
	arena       disc.Arena
	skyData     string
	logoData    string
	heroData    string
	enemyData   string
	stage1Data  string
	trenchData  string
	vortexData  string
	bossData    string
	artLoaded   bool
	stageLoaded bool

	// Top-5 high score table persisted in Sega CD Backup RAM (_BURAM).
	highScores [maxHighScores]HighScoreEntry
}

func (g *aetherGame) Layout(outsideWidth, outsideHeight int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *aetherGame) initIfNeeded() {
	if g.initialized {
		return
	}
	g.initialized = true
	g.initDefaultHighScores()
	g.loadHighScores()
	g.loadDiscArt()
	g.enterTitle()
}

// loadDiscArt streams all 16-bit 4bpp RGB333 art and stage data into the zero-WRAM
// disc.Arena once at boot, strictly before starting CD-DA Track 02 (single-laser rule).
func (g *aetherGame) loadDiscArt() {
	if g.artLoaded {
		return
	}
	g.arena.Reset()
	if s, err := g.arena.Load("SKY.DAT"); err == nil {
		g.skyData = s
	}
	if s, err := g.arena.Load("LOGO.DAT"); err == nil {
		g.logoData = s
	}
	if s, err := g.arena.Load("HERO.DAT"); err == nil {
		g.heroData = s
	}
	if s, err := g.arena.Load("ENEMY.DAT"); err == nil {
		g.enemyData = s
	}
	if s, err := g.arena.Load("BOSS.DAT"); err == nil {
		g.bossData = s
	}
	if s, err := g.arena.Load("STAGE1.DAT"); err == nil {
		g.stage1Data = s
	}
	if s, err := g.arena.Load("TRENCH.DAT"); err == nil {
		g.trenchData = s
	}
	if s, err := g.arena.Load("VORTEX.DAT"); err == nil {
		g.vortexData = s
	}
	g.loadPCMBank()
	g.artLoaded = len(g.skyData) > 0 && len(g.logoData) > 0 && len(g.heroData) > 0
	g.stageLoaded = len(g.stage1Data) > 0 && len(g.trenchData) > 0 && len(g.bossData) > 0
}

func (g *aetherGame) initDefaultHighScores() {
	g.highScores[0] = HighScoreEntry{name: [3]byte{'V', 'G', 'D'}, score: 10000}
	g.highScores[1] = HighScoreEntry{name: [3]byte{'S', 'Y', 'L'}, score: 7500}
	g.highScores[2] = HighScoreEntry{name: [3]byte{'G', 'A', 'I'}, score: 5000}
	g.highScores[3] = HighScoreEntry{name: [3]byte{'M', 'C', 'D'}, score: 3000}
	g.highScores[4] = HighScoreEntry{name: [3]byte{'C', 'A', 'T'}, score: 1500}
}

func (g *aetherGame) loadHighScores() {
	var raw [sramRecordLen]byte
	if err := sram.Read(sramOffset, raw[:]); err != nil {
		return
	}
	if raw[0] != 'A' || raw[1] != 'V' || raw[2] != '0' || raw[3] != '1' {
		return
	}
	off := 4
	for i := 0; i < maxHighScores; i++ {
		g.highScores[i].name[0] = raw[off]
		g.highScores[i].name[1] = raw[off+1]
		g.highScores[i].name[2] = raw[off+2]
		g.highScores[i].score = uint32(raw[off+3])<<24 |
			uint32(raw[off+4])<<16 |
			uint32(raw[off+5])<<8 |
			uint32(raw[off+6])
		off += 7
	}
}

func (g *aetherGame) saveHighScores() bool {
	var raw [sramRecordLen]byte
	raw[0] = 'A'
	raw[1] = 'V'
	raw[2] = '0'
	raw[3] = '1'
	off := 4
	for i := 0; i < maxHighScores; i++ {
		raw[off] = g.highScores[i].name[0]
		raw[off+1] = g.highScores[i].name[1]
		raw[off+2] = g.highScores[i].name[2]
		sc := g.highScores[i].score
		raw[off+3] = byte(sc >> 24)
		raw[off+4] = byte(sc >> 16)
		raw[off+5] = byte(sc >> 8)
		raw[off+6] = byte(sc)
		off += 7
	}
	if err := sram.Write(sramOffset, raw[:]); err != nil {
		return false
	}
	if err := sram.Commit(); err != nil {
		return false
	}
	g.sramSaved = true
	return true
}

func (g *aetherGame) recordHighScore(score uint32) {
	if score == 0 {
		return
	}
	for i := 0; i < maxHighScores; i++ {
		if score > g.highScores[i].score {
			for j := maxHighScores - 1; j > i; j-- {
				g.highScores[j] = g.highScores[j-1]
			}
			g.highScores[i] = HighScoreEntry{
				name:  [3]byte{'A', 'C', 'E'},
				score: score,
			}
			g.saveHighScores()
			return
		}
	}
}

func (g *aetherGame) enterTitle() {
	g.state = stateTitle
	g.stateTimer = 0
	g.planeDirty = true
	g.hudDirty = true
	g.clearEntities()
	_ = audio.PlayTrack(trackTitle, true)
}

func (g *aetherGame) clearEntities() {
	for i := 0; i < maxEnemies; i++ {
		g.enemies[i].active = false
	}
	for i := 0; i < maxPlayerBullets; i++ {
		g.pBullets[i].active = false
	}
	for i := 0; i < maxEnemyBullets; i++ {
		g.eBullets[i].active = false
	}
	for i := 0; i < maxExplosions; i++ {
		g.explosions[i].active = false
	}
	for i := 0; i < maxPickups; i++ {
		g.pickups[i].active = false
	}
	g.boss.active = false
}

// loadStage1Assets ensures all disc assets and RF5C164 PCM banks are resident
// before starting CD-DA Track 03 (strict single-laser hygiene).
func (g *aetherGame) loadStage1Assets() {
	g.loadDiscArt()

	// Single-laser rule: start CD-DA Track 03 only after all disc reads finish.
	_ = audio.PlayTrack(trackStage1, true)
}

func (g *aetherGame) loadPCMBank() {
	if g.pcmLoaded {
		return
	}
	if target.IsConsole {
		info, err := mcd.FindISOFile("SFX_PCM.BIN")
		if err == nil && info.Size > 0 && info.Size <= 0xFFFF {
			if err := mcd.LoadPCMFromDisc(info.LBA, 0, uint16(info.Size)); err == nil {
				g.pcmLoaded = true
			}
		}
		return
	}
	// Desktop parity: stream SFX_PCM.BIN through disc.Arena and upload to software RF5C164.
	if pcmStr, err := g.arena.Load("SFX_PCM.BIN"); err == nil && len(pcmStr) > 0 {
		// Copy in 1 KB chunks using a stack buffer (zero heap alloc, Strict Hardware Go).
		var chunk [1024]byte
		total := len(pcmStr)
		for off := 0; off < total; off += len(chunk) {
			n := total - off
			if n > len(chunk) {
				n = len(chunk)
			}
			for i := 0; i < n; i++ {
				chunk[i] = pcmStr[off+i]
			}
			if err := mcd.UploadPCM(uint16(off), 0, chunk[:n]); err != nil {
				return
			}
		}
		g.pcmLoaded = true
	}
}

func (g *aetherGame) startNewGame() {
	g.clearEntities()
	g.playerX = 44
	g.playerY = 104
	g.lives = 3
	g.shield = 3
	g.invulnTimer = 30
	g.fireCooldown = 0
	g.weapon = weaponPulse
	g.weaponLevel = 1
	g.playerBank = 0
	g.shakeTimer = 0
	g.drone = SiphonDrone{
		state: droneDocked,
		x:     34,
		y:     108,
	}
	g.score = 0
	g.combo = 1
	g.comboTimer = 0
	g.wave = 1
	g.waveKills = 0
	g.waveSpawned = 0
	g.totalKills = 0
	g.spawnTimer = 12
	g.siphonSteals = 0
	g.bossDefeated = false
	g.sramSaved = false

	g.loadStage1Assets()

	g.state = stateStage1
	g.stateTimer = 0
	g.planeDirty = true
	g.hudDirty = true
}

func (g *aetherGame) Update() error {
	g.initIfNeeded()
	g.frame++

	btns := input.PadState(0)
	pressed := btns &^ g.prevBtns
	g.prevBtns = btns

	switch g.state {
	case stateTitle:
		g.scrollA--
		g.scrollB -= 2
		g.stateTimer++
		if pressed&input.BtnStart != 0 {
			g.startNewGame()
		}

	case stateStage1:
		g.scrollA--
		g.scrollB -= 3
		g.stateTimer++
		g.updatePlayer(btns, pressed)
		g.updateSiphonDrone()
		g.updateStage1Waves()
		g.updateEnemies()
		g.updateBullets()
		g.updatePlayerBulletCollisions()
		g.updatePickups()
		g.updateExplosions()
		g.stepSubCPUTrench()

	case stateBossWarning:
		g.scrollA -= 2
		g.scrollB -= 4
		g.stateTimer++
		g.updatePlayer(btns, pressed)
		g.updateSiphonDrone()
		g.updateBullets()
		g.updatePickups()
		g.updateExplosions()
		if g.stateTimer == 45 {
			g.playSFXWarning()
		}
		if g.stateTimer >= 90 {
			g.enterBossFight()
		}

	case stateBoss:
		g.scrollA--
		g.scrollB -= 2
		g.stateTimer++
		g.updatePlayer(btns, pressed)
		g.updateSiphonDrone()
		g.updateBoss()
		g.updateEnemies()
		g.updateBullets()
		g.updatePlayerBulletCollisions()
		g.updatePickups()
		g.updateExplosions()
		g.stepSubCPUBoss()

	case stateVictory, stateGameOver:
		g.scrollA--
		g.scrollB--
		g.stateTimer++
		g.updateExplosions()
		if pressed&input.BtnStart != 0 || g.stateTimer >= 240 {
			g.enterTitle()
		}
	}

	return nil
}

func (g *aetherGame) updatePlayer(btns, pressed input.Button) {
	if g.invulnTimer > 0 {
		g.invulnTimer--
	}
	if g.fireCooldown > 0 {
		g.fireCooldown--
	}
	if g.comboTimer > 0 {
		g.comboTimer--
		if g.comboTimer == 0 {
			g.combo = 1
		}
	}

	if g.shakeTimer > 0 {
		g.shakeTimer--
	}

	const speed int16 = 3
	g.playerBank = 0
	if btns&input.BtnLeft != 0 && g.playerX > 12 {
		g.playerX -= speed
	}
	if btns&input.BtnRight != 0 && g.playerX < 288 {
		g.playerX += speed
	}
	if btns&input.BtnUp != 0 && g.playerY > 24 {
		g.playerY -= speed
		g.playerBank = -1
	}
	if btns&input.BtnDown != 0 && g.playerY < 196 {
		g.playerY += speed
		g.playerBank = 1
	}

	if btns&input.BtnA != 0 {
		g.fireActiveWeapon()
	}
	if pressed&input.BtnB != 0 {
		g.triggerSiphonDrone()
	}
}

type waveEntry struct {
	delay uint8
	kind  EnemyKind
	y     int16
}

// Authored 4-wave Stage 1 formation script (6, 7, 7, 8 enemies = 28 total).
var stage1WaveCounts = [4]uint8{6, 7, 7, 8}

var stage1Waves = [4][8]waveEntry{
	// Wave 1: Vanguard V-Wing + Spread Gunship + Carrier
	{
		{delay: 12, kind: enemyInterceptor, y: 104},
		{delay: 14, kind: enemyInterceptor, y: 68},
		{delay: 0, kind: enemyInterceptor, y: 140},
		{delay: 24, kind: enemySpreadTurret, y: 104},
		{delay: 18, kind: enemyInterceptor, y: 48},
		{delay: 0, kind: enemyShieldCarrier, y: 152},
	},
	// Wave 2: Seeker Swarm + Railgun Striker + Carrier
	{
		{delay: 12, kind: enemyHomingDrone, y: 56},
		{delay: 0, kind: enemyHomingDrone, y: 152},
		{delay: 22, kind: enemyRailStriker, y: 104},
		{delay: 18, kind: enemyShieldCarrier, y: 80},
		{delay: 20, kind: enemyHomingDrone, y: 60},
		{delay: 0, kind: enemyHomingDrone, y: 148},
		{delay: 16, kind: enemySpreadTurret, y: 112},
	},
	// Wave 3: Asteroid Belt Ambush + Railgun Strikers
	{
		{delay: 10, kind: enemyAsteroid, y: 64},
		{delay: 16, kind: enemyAsteroid, y: 144},
		{delay: 14, kind: enemyRailStriker, y: 48},
		{delay: 0, kind: enemyRailStriker, y: 160},
		{delay: 20, kind: enemyInterceptor, y: 92},
		{delay: 10, kind: enemyInterceptor, y: 120},
		{delay: 18, kind: enemyShieldCarrier, y: 104},
	},
	// Wave 4: Imperial Armada Assault
	{
		{delay: 10, kind: enemySpreadTurret, y: 60},
		{delay: 0, kind: enemySpreadTurret, y: 148},
		{delay: 22, kind: enemyRailStriker, y: 96},
		{delay: 10, kind: enemyRailStriker, y: 128},
		{delay: 18, kind: enemyHomingDrone, y: 48},
		{delay: 0, kind: enemyHomingDrone, y: 164},
		{delay: 18, kind: enemyAsteroid, y: 108},
		{delay: 14, kind: enemyShieldCarrier, y: 80},
	},
}

func (g *aetherGame) updateStage1Waves() {
	if g.spawnTimer > 0 {
		g.spawnTimer--
	}
	wIdx := g.wave - 1
	if wIdx > 3 {
		wIdx = 3
	}
	count := stage1WaveCounts[wIdx]
	for g.waveSpawned < count && g.spawnTimer == 0 {
		entry := stage1Waves[wIdx][g.waveSpawned]
		g.spawnEnemy(entry.kind, 316, entry.y)
		g.waveSpawned++
		if g.waveSpawned < count {
			g.spawnTimer = stage1Waves[wIdx][g.waveSpawned].delay
		}
	}

	// Advance wave once all wave enemies are defeated.
	if g.waveSpawned >= count && g.activeEnemyCount() == 0 {
		if g.wave < 4 {
			g.wave++
			g.waveSpawned = 0
			g.spawnTimer = stage1Waves[g.wave-1][0].delay
			g.hudDirty = true
		} else {
			g.enterBossWarning()
		}
	}
}

func (g *aetherGame) spawnEnemy(kind EnemyKind, x, y int16) {
	for i := 0; i < maxEnemies; i++ {
		if !g.enemies[i].active {
			hp := int8(3)
			vx := int8(-2)
			fireTimer := uint8(32)
			switch kind {
			case enemySpreadTurret:
				hp = 5
				vx = -1
				fireTimer = 36
			case enemyHomingDrone:
				hp = 2
				vx = -2
				fireTimer = 40
			case enemyShieldCarrier:
				hp = 6
				vx = -1
				fireTimer = 44
			case enemyRailStriker:
				hp = 4
				vx = -3
				fireTimer = 28
			case enemyAsteroid:
				hp = 7
				vx = -1
				fireTimer = 255
			}
			g.enemies[i] = Enemy{
				active:    true,
				kind:      kind,
				x:         x,
				y:         y,
				baseY:     y,
				vx:        vx,
				hp:        hp,
				fireTimer: fireTimer,
				phase:     uint8(i * 3),
			}
			return
		}
	}
}

func (g *aetherGame) activeEnemyCount() uint8 {
	var n uint8
	for i := 0; i < maxEnemies; i++ {
		if g.enemies[i].active {
			n++
		}
	}
	return n
}

func (g *aetherGame) updateEnemies() {
	for i := 0; i < maxEnemies; i++ {
		e := &g.enemies[i]
		if !e.active {
			continue
		}
		e.phase++
		if e.hitFlash > 0 {
			e.hitFlash--
		}

		switch e.kind {
		case enemyInterceptor:
			e.x += int16(e.vx)
			e.y = e.baseY + int16(sin16[(e.phase>>2)&15])*2
		case enemyHomingDrone:
			e.x += int16(e.vx)
			if (e.phase & 1) == 0 {
				if g.playerY > e.y+4 {
					e.y += 2
				} else if g.playerY < e.y-4 {
					e.y -= 2
				}
			}
		case enemySpreadTurret, enemyShieldCarrier:
			e.x += int16(e.vx)
			if e.x < 236 && e.x > 168 && (e.phase&1) == 0 {
				e.x++ // hover briefly while firing
			}
		case enemyRailStriker:
			if e.chargeTimer > 0 {
				// Pause in firing lane while charging railgun!
				e.chargeTimer--
				if e.chargeTimer == 0 && e.x > 48 && e.x < 304 {
					g.spawnEnemyBullet(e.x-6, e.y+6, -6, 0)
					g.spawnEnemyBullet(e.x-14, e.y+6, -6, 0)
					e.fireTimer = 64
				}
			} else {
				e.x += int16(e.vx)
				if e.x < 252 && e.x > 140 && e.fireTimer == 0 {
					e.chargeTimer = 26
				}
			}
		case enemyAsteroid:
			e.x += int16(e.vx)
			if (e.phase & 3) == 0 {
				if (i & 1) == 0 {
					e.y++
				} else {
					e.y--
				}
			}
			if e.y < 28 {
				e.y = 28
			} else if e.y > 184 {
				e.y = 184
			}
		}

		if e.kind != enemyAsteroid && e.kind != enemyRailStriker {
			if e.fireTimer > 0 {
				e.fireTimer--
			} else if e.x > 64 && e.x < 304 {
				switch e.kind {
				case enemySpreadTurret:
					g.spawnEnemyBullet(e.x-2, e.y+6, -3, 0)
					g.spawnEnemyBullet(e.x-2, e.y+6, -3, -1)
					g.spawnEnemyBullet(e.x-2, e.y+6, -3, 1)
					e.fireTimer = 58
				case enemyShieldCarrier:
					g.spawnEnemyBullet(e.x-2, e.y+2, -3, 0)
					g.spawnEnemyBullet(e.x-2, e.y+12, -3, 0)
					e.fireTimer = 54
				default:
					vy := int8(0)
					if g.playerY > e.y+12 {
						vy = 1
					} else if g.playerY < e.y-12 {
						vy = -1
					}
					g.spawnEnemyBullet(e.x-2, e.y+6, -4, vy)
					e.fireTimer = 48
				}
			}
		} else if e.kind == enemyRailStriker && e.fireTimer > 0 {
			e.fireTimer--
		}

		// Collision with player.
		if g.invulnTimer == 0 && abs16(e.x-g.playerX) < 14 && abs16(e.y-g.playerY) < 14 {
			g.hitPlayer()
			g.damageEnemy(i, 4)
		}

		if e.x < -24 {
			e.active = false
		}
	}
}

func (g *aetherGame) updatePlayerBulletCollisions() {
	for i := 0; i < maxPlayerBullets; i++ {
		b := &g.pBullets[i]
		if !b.active {
			continue
		}
		// Check regular enemies.
		for j := 0; j < maxEnemies; j++ {
			e := &g.enemies[j]
			if !e.active {
				continue
			}
			if abs16(b.x-(e.x+8)) < 16 && abs16(b.y-(e.y+8)) < 14 {
				// MEGA BEAM pierces regular enemies!
				if b.kind != uint8(weaponMegaBeam) {
					b.active = false
				}
				g.damageEnemy(j, int8(b.dmg))
				if !b.active {
					break
				}
			}
		}
		if !b.active {
			continue
		}
		// Check Dreadnought Boss parts.
		if g.state == stateBoss && g.boss.active {
			g.checkBossBulletHit(b)
		}
	}
}

func (g *aetherGame) damageEnemy(idx int, dmg int8) {
	e := &g.enemies[idx]
	if !e.active {
		return
	}
	e.hp -= dmg
	e.hitFlash = 3
	if e.hp <= 0 {
		ex, ey := e.x, e.y
		kind := e.kind
		e.active = false
		g.waveKills++
		g.totalKills++
		g.spawnExplosion(ex, ey)
		g.playSFXExplosion(ex)
		g.shakeTimer = 5
		if kind == enemyAsteroid || kind == enemySpreadTurret {
			g.addScore(250)
		} else {
			g.addScore(150)
		}
		if kind == enemyShieldCarrier {
			if g.shield < 3 {
				g.spawnPickup(pickupShield, ex, ey)
			} else {
				g.spawnPickup(pickupPower, ex, ey)
			}
		} else if (g.totalKills & 7) == 0 {
			g.spawnPickup(pickupPower, ex, ey)
		}
	}
}

func (g *aetherGame) spawnPickup(kind PickupKind, x, y int16) {
	for i := 0; i < maxPickups; i++ {
		if !g.pickups[i].active {
			g.pickups[i] = Pickup{
				active: true,
				kind:   kind,
				x:      x,
				y:      y,
				ttl:    360,
			}
			return
		}
	}
}

func (g *aetherGame) updatePickups() {
	for i := 0; i < maxPickups; i++ {
		p := &g.pickups[i]
		if !p.active {
			continue
		}
		p.x--
		if p.ttl > 0 {
			p.ttl--
		}
		if p.ttl == 0 || p.x < -16 {
			p.active = false
			continue
		}
		if abs16(p.x-g.playerX) < 18 && abs16(p.y-g.playerY) < 18 {
			p.active = false
			if p.kind == pickupShield {
				if g.shield < 4 {
					g.shield++
				} else {
					g.addScore(500)
				}
			} else {
				if g.weaponLevel < 3 {
					g.weaponLevel++
				} else {
					g.addScore(500)
				}
			}
			g.addScore(200)
			g.playSFXSiphon()
			g.hudDirty = true
		}
	}
}

func (g *aetherGame) enterBossWarning() {
	g.state = stateBossWarning
	g.stateTimer = 0
	g.planeDirty = true
	g.hudDirty = true
	// Fade out Stage 1 CD-DA BGM and trigger RF5C164 red-alert siren.
	_ = audio.FadeTrack(0, 16)
	g.playSFXWarning()
}

func (g *aetherGame) enterBossFight() {
	g.state = stateBoss
	g.stateTimer = 0
	g.planeDirty = true
	g.hudDirty = true

	g.boss = DreadnoughtBoss{
		active:      true,
		x:           310,
		y:           88,
		vy:          1,
		coreHP:      40,
		maxCoreHP:   40,
		leftWingHP:  14,
		rightWingHP: 14,
		scale:       16,
	}
	// Restore CD-DA volume and start Track 04 Boss Theme.
	_ = audio.FadeTrack(0x0400, 0)
	_ = audio.PlayTrack(trackBoss, true)
}

func (g *aetherGame) updateBoss() {
	b := &g.boss
	if !b.active {
		return
	}
	b.phaseTimer++
	b.angle += 3
	if b.hitFlash > 0 {
		b.hitFlash--
	}

	// Entry glide into arena.
	if b.x > 236 {
		b.x -= 2
		return
	}

	// Vertical patrol + pulsing scale for ASIC rotation/zoom showcase.
	b.y += int16(b.vy)
	if b.y < 36 {
		b.vy = 1
	} else if b.y > 148 {
		b.vy = -1
	}
	b.scale = uint8(16 + (sin16[(b.phaseTimer>>3)&15] >> 2))

	// Attack pattern cycles every 64 frames (bitwise mask, zero 68000 division).
	if (b.phaseTimer & 63) == 0 {
		// Core aimed spread volley.
		g.spawnEnemyBullet(b.x-4, b.y+16, -4, 0)
		g.spawnEnemyBullet(b.x-4, b.y+16, -3, -2)
		g.spawnEnemyBullet(b.x-4, b.y+16, -3, 2)
		// Active wing cannons add flanking plasma shots.
		if b.leftWingHP > 0 {
			g.spawnEnemyBullet(b.x+4, b.y-10, -4, -1)
		}
		if b.rightWingHP > 0 {
			g.spawnEnemyBullet(b.x+4, b.y+40, -4, 1)
		}
	}

	// Periodically deploy an escort drone so the player can siphon weapons mid-boss!
	if (b.phaseTimer&127) == 64 && g.activeEnemyCount() < 2 {
		kind := EnemyKind(1 + ((b.phaseTimer >> 7) & 2))
		g.spawnEnemy(kind, b.x-8, b.y+12)
	}
}

func (g *aetherGame) checkBossBulletHit(b *Bullet) {
	boss := &g.boss
	// Upper (left) wing cannon.
	if boss.leftWingHP > 0 && abs16(b.x-(boss.x+12)) < 14 && abs16(b.y-(boss.y-8)) < 12 {
		b.active = false
		boss.leftWingHP -= int8(b.dmg)
		boss.hitFlash = 4
		if boss.leftWingHP <= 0 {
			g.spawnExplosion(boss.x+8, boss.y-12)
			g.playSFXExplosion(boss.x)
			g.addScore(1000)
		}
		return
	}
	// Lower (right) wing cannon.
	if boss.rightWingHP > 0 && abs16(b.x-(boss.x+12)) < 14 && abs16(b.y-(boss.y+38)) < 12 {
		b.active = false
		boss.rightWingHP -= int8(b.dmg)
		boss.hitFlash = 4
		if boss.rightWingHP <= 0 {
			g.spawnExplosion(boss.x+8, boss.y+34)
			g.playSFXExplosion(boss.x)
			g.addScore(1000)
		}
		return
	}
	// Central rotating core.
	if abs16(b.x-(boss.x+16)) < 18 && abs16(b.y-(boss.y+16)) < 18 {
		b.active = false
		boss.coreHP -= int16(b.dmg)
		boss.hitFlash = 4
		g.hudDirty = true
		if boss.coreHP <= 0 {
			g.defeatBoss()
		}
	}
}

func (g *aetherGame) defeatBoss() {
	bx, by := g.boss.x, g.boss.y
	g.boss.active = false
	g.bossDefeated = true
	g.spawnExplosion(bx, by)
	g.spawnExplosion(bx+16, by+12)
	g.spawnExplosion(bx+8, by+24)
	g.playSFXExplosion(bx)
	g.addScore(5000)
	g.recordHighScore(g.score)

	g.state = stateVictory
	g.stateTimer = 0
	g.planeDirty = true
	g.hudDirty = true
	_ = audio.FadeTrack(0, 12)
}

func (g *aetherGame) hitPlayer() {
	if g.invulnTimer > 0 {
		return
	}
	g.playSFXExplosion(g.playerX)
	g.spawnExplosion(g.playerX, g.playerY)
	g.combo = 1
	g.comboTimer = 0
	g.invulnTimer = 45
	g.hudDirty = true

	if g.shield > 0 {
		g.shield--
		return
	}
	if g.lives > 1 {
		g.lives--
		g.shield = 3
		return
	}
	g.lives = 0
	g.recordHighScore(g.score)
	g.state = stateGameOver
	g.stateTimer = 0
	g.planeDirty = true
	_ = audio.FadeTrack(0, 16)
}

func (g *aetherGame) addScore(base uint32) {
	g.score += base * uint32(g.combo)
	if g.combo < 8 {
		g.combo++
	}
	g.comboTimer = 90
	g.hudDirty = true
}

func (g *aetherGame) spawnExplosion(x, y int16) {
	for i := 0; i < maxExplosions; i++ {
		if !g.explosions[i].active {
			g.explosions[i] = Explosion{
				active: true,
				x:      x,
				y:      y,
				timer:  16,
			}
			return
		}
	}
}

func (g *aetherGame) updateExplosions() {
	for i := 0; i < maxExplosions; i++ {
		if !g.explosions[i].active {
			continue
		}
		if g.explosions[i].timer > 0 {
			g.explosions[i].timer--
		}
		if g.explosions[i].timer == 0 {
			g.explosions[i].active = false
		}
	}
}

// --- RF5C164 8-Channel Stereo PCM SFX ---

// Precomputed RF5C164 frequency step for 16,000 Hz (avoids 32-bit division per shot on 68000).
const sfxFreqStep uint16 = 0x03F0

func (g *aetherGame) playPCMSlot(ch uint8, slot uint8, env uint8, pan uint8) {
	if !g.pcmLoaded {
		return
	}
	_ = mcd.PlayPCM(mcd.PCMChannel{
		Channel:  ch,
		Env:      env,
		Pan:      pan,
		FreqStep: sfxFreqStep,
		LoopAddr: sfxLoopAddr[slot],
		StartMSB: sfxStartPage[slot],
	})
	g.pcmPlayCount++
}

func (g *aetherGame) playSFXLaser() {
	g.playPCMSlot(0, 0, 0xC8, mcd.PackPCMPan(12, 12))
}

func (g *aetherGame) playSFXSiphon() {
	g.playPCMSlot(1, 1, 0xE0, mcd.PackPCMPan(13, 13))
}

func (g *aetherGame) playSFXExplosion(screenX int16) {
	// Stereo pan based on enemy/target X coordinate (0..320 -> right 3..13, left 14..4).
	cx := screenX
	if cx < 0 {
		cx = 0
	} else if cx > 320 {
		cx = 320
	}
	right := uint8(3 + (uint16(cx) >> 5))
	left := uint8(17 - right)
	ch := uint8(2 + (g.expPCMChan & 3))
	g.expPCMChan++
	g.playPCMSlot(ch, 2, 0xF0, mcd.PackPCMPan(left, right))
}

func (g *aetherGame) playSFXWarning() {
	g.playPCMSlot(6, 3, 0xFF, mcd.PackPCMPan(15, 15))
}

// --- Sub-CPU Coprocessor ASIC Dispatch ---
// In 2M Word RAM layout, Main-CPU owns Word RAM for code + disc.Arena DMA streaming
// of pre-baked TRENCH.DAT / VORTEX.DAT frames, so Sub-CPU ASIC IPC is skipped during
// active gameplay to keep Main-CPU locked at 60 FPS.

func (g *aetherGame) stepSubCPUTrench() {}

func (g *aetherGame) stepSubCPUBoss() {}
