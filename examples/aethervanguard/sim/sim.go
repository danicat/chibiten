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

// Package sim implements Aether Vanguard's 12.5 MHz Sega CD Sub-68K game
// simulation, asset caching, RF5C164 stereo PCM audio, Graphics ASIC Earth
// rendering, Backup RAM high scores, and hardware sprite list builder.
package sim

import (
	"github.com/danicat/chibiten/asic"
	"github.com/danicat/chibiten/audio/pcm"
	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/examples/aethervanguard/shared"
	"github.com/danicat/chibiten/segacd"
	"github.com/danicat/chibiten/sram"
)

// EnemyKind determines silhouette, movement, firing pattern, and TOZ stolen weapon.
type EnemyKind uint8

const (
	enemyInterceptor   EnemyKind = 0  // 48x32 starfighter
	enemySpreadTurret  EnemyKind = 1  // 32x32 gunship
	enemyHomingDrone   EnemyKind = 2  // 16x16 seeker
	enemyShieldCarrier EnemyKind = 3  // 32x32 armored carrier
	enemyRailStriker   EnemyKind = 4  // 32x16 telegraphed rail sniper
	enemyWreckage      EnemyKind = 5  // 32x32 burning atmospheric satellite wreckage
	enemyAsteroidLarge EnemyKind = 6  // 32x32 tough tumbling boulder (splits into 2 med)
	enemyAsteroidMed   EnemyKind = 7  // 16x16 destructible tumbling rock
	enemyLaserSat      EnemyKind = 8  // 32x32 Orbital Laser Defense Satellite
	enemyPodSat        EnemyKind = 9  // 16x16 Rotating Sensor Pod Satellite
	enemyStationTurret EnemyKind = 10 // 32x32 Station Defense Turret (flags&efTopMount => flipY)
)

// Enemy is laid out as EXACTLY 16 bytes on both host Go and 68000 (LSL #4 stride, zero MULU).
type Enemy struct {
	x           int16
	y           int16
	baseY       int16
	active      bool
	kind        EnemyKind
	flags       uint8
	vx          int8
	vy          int8
	hp          int8
	fireTimer   uint8
	phase       uint8
	hitFlash    uint8
	chargeTimer uint8
}

type PickupKind uint8

const (
	pickupPower  PickupKind = 0
	pickupShield PickupKind = 1
)

// Pickup occupies EXACTLY 8 bytes on both host Go and 68000 (LSL #3 stride).
type Pickup struct {
	x      int16
	y      int16
	ttl    uint16
	active bool
	kind   PickupKind
}

// Explosion occupies EXACTLY 8 bytes on both host Go and 68000 (LSL #3 stride).
type Explosion struct {
	x      int16
	y      int16
	active bool
	timer  uint8
	_      [2]byte
}

type dreadnoughtBoss struct {
	x           int16
	y           int16
	coreHP      int16
	maxCoreHP   int16
	phaseTimer  uint16
	active      bool
	vy          int8
	leftWingHP  int8
	rightWingHP int8
	hitFlash    uint8
	spreadCD    uint8
	railCD      uint8
	minionCD    uint8
}

const (
	maxEnemies    = 10
	maxExplosions = 8
	maxStationExp = 4
	maxPickups    = 4

	sramOffset    = 0
	sramRecordLen = 4 + shared.MaxHighScores*7 // "AV02" + 5 * (3 name + 4 score) = 39 bytes

	// Smooth transition duration (3.0s at 60 FPS, zero black screens).
	transDuration uint16 = 180

	// Drone Sacrifice Bomb recharge duration (EXACT 15 seconds at 60 FPS).
	droneBombRegenFrames uint16 = 900

	// Approaching Earth ASIC viewport scales.
	earthScaleFar     uint16 = 0x0A00 // Distant small blue-green globe
	earthScaleBeltEnd uint16 = 0x0580 // Looming closer across late Stage 1C Asteroid Belt
	earthScaleNear    uint16 = 0x02E0 // Full round sphere filling 64x64 ASIC viewport without cropping
)

// Sim implements segacd.SubApp[shared.FramePacket] on the 12.5 MHz Sega CD Sub-68K
// (and desktop/headless runners via segacd.Run / segacd.NewHeadlessRunner).
type Sim struct {
	state           uint8
	paused          bool
	stateTimer      uint16
	frame           uint32
	planeRebuildRev uint16

	// Stage sub-phases & zero-black-screen transitions.
	actPhase      uint8
	phaseTimer    uint16
	transProgress uint16
	planeSwapKind uint8
	planeSwapRow  uint8
	planeSwapRev  uint16

	// Cutscene & radio banner state.
	cutBeat           uint8
	radioID           uint8
	radioTimer        uint16
	warpDecel         uint8
	flashTimer        uint8
	bombWaveTimer     uint8
	bombKind          uint8
	bombDisabledFlash uint8
	bombX, bombY      int16

	// Stage-specific atmospheric & environmental FX.
	alarmPulse        uint8
	stationExplosions [maxStationExp]Explosion
	stationExpTimer   uint8
	stationExpCount   uint8
	reentryHeat       uint8
	gravityPulse      uint8
	gravityCycle      uint8

	// Act III Singularity Black Hole + Forked Lightning state.
	bhAnimFrame    uint8
	bhTileDirty    bool
	bhDrawRev      uint16
	lightningX     int16
	lightningTimer uint8
	lightningCD    uint16

	// Sub-68K Plane A / Plane B nametable builder & incremental row-swap state.
	planeRebuildPending bool
	titleBlinkOn        bool
	activeBGKind        uint8
	subSwapKind         uint8
	subSwapRow          uint8
	subSwapEnd          uint8
	activeFGKind        uint8
	fgSwapKind          uint8
	fgSwapRow           uint8
	fgSwapEnd           uint8
	earthBound          bool
	planeBuf            [shared.PlaneRebuildTotalBytes]byte

	// Parallax, Plane A foreground depth, and diagonal Stage 2 scroll accumulators.
	scrollFar   int16
	scrollMid   int16
	scrollNear  int16
	scrollFGX   int16
	scrollFGY   int16
	scrollDiagY int16

	// Saw-ring 3-frame animation state (for charged Orbital Saw sprites).
	sawTick  uint8
	sawPhase uint8

	// Player state & 6-button combat kit.
	playerX         int16
	playerY         int16
	playerBank      int8
	speedLevel      uint8
	chargeTimer     uint8
	chargeTier      uint8
	shakeTimer      uint8
	playerHitFlash  uint8
	lives           uint8
	shield          uint8
	invulnTimer     uint8
	fireCooldown    uint8
	weapon          uint8
	weaponMask      uint8
	weaponLevels    [5]uint8
	drone           siphonDrone
	droneRecharge   uint16
	droneBlockFlash uint8
	droneBlockSFXCD uint8
	droneBlocks     uint16

	// Progression & waves.
	score          uint32
	combo          uint16
	comboTimer     uint8
	waveSpawned    uint8
	actClearTimer  uint8
	bossPhase      uint8
	bossDyingTimer uint8
	totalKills     uint16
	spawnTimer     uint8
	siphonSteals   uint16
	bossDefeated   bool
	sramSaved      bool

	// Fixed-size entity pools + per-frame precomputed enemy AABB cache.
	enemies    [maxEnemies]Enemy
	enemyBoxes [maxEnemies]enemyAABB
	pBullets   [maxPlayerBullets]Bullet
	eBullets   [maxEnemyBullets]Bullet
	explosions [maxExplosions]Explosion
	pickups    [maxPickups]Pickup
	boss       dreadnoughtBoss

	// Palette snapshot & quantized dirty check (bumps PalRev ONLY when CRAM output changes!).
	pal0         [48]byte
	palMode      uint8
	palAlpha     uint8
	palFlash     uint8
	palRev       uint16
	prevPalMode  uint8
	prevPalQuant uint8
	prevPalFlash uint8
	prevPalAux   uint8

	// Direct Sub-68K RF5C164 stereo PCM SFX + mirrored .CSB music & cue state.
	sfx              pcm.Bank
	expPCMChan       uint8
	enemyShotSFXCD   uint8
	activeMusicBank  uint8
	pendingMusicBank uint8
	songID           uint8
	pendingSong      uint8
	csbBankRev       uint16
	songRev          uint16
	stopBGMRev       uint16
	stopBGM          bool
	songPlaying      bool
	musicSwapPending bool
	musicSwapDelay   uint8
	frameSFXCues     [shared.MaxSFXCues]uint8
	frameSFXCount    uint8

	// Sub-68K PRG-RAM dynamic disc cache & tile-stage streaming state.
	cache           disc.Cache
	boot            [bootEntries]string
	musData         [4]string
	act2BGData      string
	act2FGData      string
	voidBGData      string
	act3FGData      string
	bhAnimData      string
	bossData        string
	bootLoaded      bool
	bootStaged      bool
	act2Staged      bool
	act3Staged      bool
	bossStaged      bool
	streamKind      uint8
	streamStep      uint8
	stageRev        uint16
	stageReadyMask  uint8
	stageChunkKind  uint8
	stageChunkVRAM  uint16
	stageChunkCount uint16
	stageChunkBulk  bool
	stageChunkLast  bool

	// Direct Sub-68K 2M Graphics ASIC Approaching Planet Earth state.
	earthVP            asic.Viewport
	earthStamps        string
	earthMap           string
	earthPackLoaded    bool
	earthSceneUploaded bool
	earthActive        bool
	earthVisible       bool
	earthScale         uint16
	earthAngle         uint8
	earthX             int16
	earthY             int16
	earthCol           uint8
	earthRow           uint8
	earthFrameRev      uint16

	// Top-5 arcade high scores persisted in Sega CD Backup RAM (_BURAM).
	highScores [shared.MaxHighScores]shared.HighScoreEntry
}

// Init preloads all disc packs, .CSB banks, and stereo PCM SFX into Sub-68K
// PRG-RAM / RF5C164 Wave RAM, reads _BURAM high scores, and enters Intro.
func (s *Sim) Init(ctx *segacd.SubContext) error {
	s.streamStep = 8
	s.planeSwapRow = 28
	s.activeMusicBank = musIdxNone
	s.earthScale = earthScaleFar
	s.earthX = 216
	s.earthY = 96
	s.initDefaultHighScores()
	s.loadHighScores()
	if err := s.preloadDiscAssets(ctx); err != nil {
		return err
	}
	s.enterIntro()
	return nil
}

// Update advances one 60 Hz simulation frame on Sub-68K and writes the complete
// flat presentation snapshot into out (Word RAM Bank 0 or 1).
func (s *Sim) Update(ctx *segacd.SubContext, in segacd.InputSnapshot, out *shared.FramePacket) error {
	s.frame++
	s.frameSFXCount = 0

	btns := in.Pad0
	pressed := btns &^ in.PrevPad0
	released := in.PrevPad0 &^ btns

	// Advance RF5C164 PCM ring (no-op on Sub-68K) and pending .CSB bank swaps.
	s.sfx.Step()
	if err := s.stepMusicBank(ctx); err != nil {
		return err
	}

	// Start button toggles Pause during active gameplay and transitions.
	pausedThisFrame := false
	if s.state >= shared.StateAct1 && s.state <= shared.StateBoss {
		if pressed&segacd.BtnStart != 0 {
			s.paused = !s.paused
			s.queueCSBSFX(shared.CSBSFXMenu)
			if s.paused {
				s.showRadio(shared.RadioPaused, 600)
			} else {
				s.radioTimer = 0
				s.radioID = shared.RadioNone
			}
			pausedThisFrame = true
		} else if s.paused {
			pausedThisFrame = true
		}
	}

	if !pausedThisFrame {
		s.stepSimulation(btns, pressed, released, in.PrevPad0)
	}

	// Stream at most one <= 2 KB tile-stage chunk (or one-time BOOT.PAK / PlaneRebuild bulk upload).
	stagedThisFrame := s.stepTileStage(ctx)

	// Drive dynamic 1M <-> 2M Word RAM switching and direct Sub-68K ASIC Earth rendering.
	s.stepEarthASIC(ctx, stagedThisFrame)

	// Recompute Palette 0 snapshot & bump PalRev only on actual quantized RGB333 change.
	s.computePaletteSnapshot()

	// Emit live Plane A/B row updates (<= 2 rows/frame) and precomputed Plane B parallax bands.
	if !pausedThisFrame {
		s.stepLivePlaneRows(out, stagedThisFrame)
	} else {
		out.PlaneRowCount = 0
	}
	s.buildParallax(out)

	// Populate ALL fields of *out (double-buffered 1M banks alternate every frame!).
	s.fillFramePacket(out)
	s.buildSprites(out)
	return nil
}

func (s *Sim) stepSimulation(btns, pressed, released, prevBtns segacd.Button) {
	s.stateTimer++
	if s.flashTimer > 0 {
		s.flashTimer--
	}
	if s.shakeTimer > 0 {
		s.shakeTimer--
	}
	if s.playerHitFlash > 0 {
		s.playerHitFlash--
	}
	if s.bombWaveTimer > 0 {
		s.bombWaveTimer--
	}
	if s.bombDisabledFlash > 0 {
		s.bombDisabledFlash--
	}
	if s.enemyShotSFXCD > 0 {
		s.enemyShotSFXCD--
	}
	if s.radioTimer > 0 {
		s.radioTimer--
		if s.radioTimer == 0 {
			s.radioID = shared.RadioNone
		}
	}

	// Advance 3-frame saw-spin animation timer (zero division).
	s.sawTick++
	if s.sawTick >= 3 {
		s.sawTick = 0
		s.sawPhase = (s.sawPhase + 1) & 3
	}

	switch s.state {
	case shared.StateIntro:
		s.updateIntro(pressed)
	case shared.StateTitle:
		if (s.frame & 1) == 0 {
			s.scrollFar--
		}
		s.scrollMid--
		if s.stateTimer >= 16 && pressed&segacd.BtnStart != 0 {
			s.startNewGame()
		}
	case shared.StateAct1:
		s.updateAct1(btns, pressed, released, prevBtns)
	case shared.StateTrans1To2:
		s.updateTrans1To2(btns, pressed, released, prevBtns)
	case shared.StateAct2:
		s.updateAct2(btns, pressed, released, prevBtns)
	case shared.StateTrans2To3:
		s.updateTrans2To3(btns, pressed, released, prevBtns)
	case shared.StateAct3:
		s.updateAct3(btns, pressed, released, prevBtns)
	case shared.StateBoss:
		s.updateBossState(btns, pressed, released, prevBtns)
	case shared.StateEnding:
		s.updateEnding(pressed)
	case shared.StateGameOver:
		s.scrollFar--
		s.updateExplosions()
		if pressed&segacd.BtnStart != 0 || s.stateTimer >= 240 {
			s.enterTitle()
		}
	}
}

func (s *Sim) fillFramePacket(out *shared.FramePacket) {
	out.Frame = s.frame
	out.Score = s.score

	out.PlaneRebuildRev = s.planeRebuildRev
	out.PhaseTimer = s.phaseTimer
	out.TransProgress = s.transProgress
	out.LightningX = s.lightningX
	out.PlaneSwapRev = s.planeSwapRev
	out.BHDrawRev = s.bhDrawRev
	out.Combo = s.combo
	out.DroneRecharge = s.droneRecharge
	out.DroneBlocks = s.droneBlocks
	out.BossHP = s.boss.coreHP
	out.BossMaxHP = s.boss.maxCoreHP
	out.ScrollFar = s.scrollFar
	out.ScrollMid = s.scrollMid
	out.ScrollNear = s.scrollNear
	out.ScrollFGX = s.scrollFGX
	out.ScrollFGY = s.scrollFGY
	out.ScrollDiagY = s.scrollDiagY
	out.PalRev = s.palRev
	out.StageRev = s.stageRev
	out.StageVRAMTile = s.stageChunkVRAM
	out.StageTileCount = s.stageChunkCount
	out.EarthFrameRev = s.earthFrameRev
	out.CSBBankRev = s.csbBankRev
	out.SongRev = s.songRev
	out.StopBGMRev = s.stopBGMRev

	out.State = s.state
	out.ActPhase = s.actPhase
	out.Paused = s.paused
	out.CutBeat = s.cutBeat
	out.RadioID = s.radioID
	out.AlarmPulse = s.alarmPulse
	out.ReentryHeat = s.reentryHeat
	out.GravityPulse = s.gravityPulse
	out.FlashTimer = s.flashTimer
	out.ShakeTimer = s.shakeTimer
	out.BHAnimFrame = s.bhAnimFrame
	out.LightningTimer = s.lightningTimer
	out.PlaneSwapKind = s.planeSwapKind
	out.PlaneSwapRow = s.planeSwapRow
	out.Shield = s.shield
	out.Lives = s.lives
	out.SpeedLevel = s.speedLevel
	out.Weapon = s.weapon
	out.WeaponMask = s.weaponMask
	out.ChargeTimer = s.chargeTimer
	out.ChargeTier = s.chargeTier
	out.BombKind = s.bombKind
	out.BombDisabledFlash = s.bombDisabledFlash
	out.DroneState = s.drone.state
	out.DroneBlockFlash = s.droneBlockFlash
	out.BossActive = s.state == shared.StateBoss && s.boss.active
	out.BossPhase = s.bossPhase
	out.PalMode = s.palMode
	out.PalAlpha = s.palAlpha
	out.PalFlash = s.palFlash
	out.StageKind = s.stageChunkKind
	out.StageBulk = s.stageChunkBulk
	out.StageLastChunk = s.stageChunkLast
	out.StageReadyMask = s.stageReadyMask
	out.EarthActive = s.earthVisible
	out.EarthRow = s.earthRow
	out.EarthCol = s.earthCol
	out.SongID = s.songID
	out.StopBGM = s.stopBGM
	out.SFXCount = s.frameSFXCount
	out.SRAMSaved = s.sramSaved

	out.WeaponLevels = s.weaponLevels
	out.SFXCues = s.frameSFXCues
	out.Pad0 = [3]uint8{}
	out.Pal0 = s.pal0
	out.HighScores = s.highScores
}

// --- Quantized Palette 0 Snapshot (zero wasted CRAM math on unchanged frames) ---

func scaleAlpha48(v uint16) uint8 {
	if v >= 48 {
		return 255
	}
	res := (v * 171) >> 5
	if res > 255 {
		return 255
	}
	return uint8(res)
}

func scaleAlpha180(v uint16) uint8 {
	if v >= 180 {
		return 255
	}
	res := (uint32(v) * 363) >> 8
	if res > 255 {
		return 255
	}
	return uint8(res)
}

func scaleAlpha110(v uint16) uint8 {
	if v >= 110 {
		return 255
	}
	res := (uint32(v) * 297) >> 7
	if res > 255 {
		return 255
	}
	return uint8(res)
}

func (s *Sim) earthApproachAlpha() uint8 {
	if s.earthScale == 0 || s.earthScale >= earthScaleFar {
		return 96
	}
	prog := earthScaleFar - s.earthScale
	a := 96 + (prog >> 2)
	if a > 255 {
		return 255
	}
	return uint8(a)
}

func (s *Sim) computePaletteSnapshot() {
	var flash uint8
	if s.flashTimer > 0 && (s.flashTimer&1) == 0 {
		if s.state == shared.StateAct3 || s.state == shared.StateBoss || s.state == shared.StateTrans2To3 {
			flash = shared.PalFlashSingularityBlue
		} else if s.playerHitFlash > 0 {
			flash = shared.PalFlashHeroHitCrimson
		} else {
			flash = shared.PalFlashWarmPlasma
		}
	} else if (s.state == shared.StateAct3 || s.state == shared.StateBoss) && s.lightningTimer > 12 && (s.lightningTimer&4) == 0 {
		flash = shared.PalFlashVioletTelegraph
	}

	var mode, alpha, quantAlpha, quantAux uint8

	switch s.state {
	case shared.StateAct1:
		switch s.actPhase {
		case 0:
			mode = shared.PalModeStation
			alpha = s.alarmPulse
			quantAlpha = s.alarmPulse >> 6
			if s.alarmPulse >= 144 {
				quantAux = 1
			}
		case 1:
			mode = shared.PalModeStationToSpace
			alpha = scaleAlpha48(s.phaseTimer)
			quantAlpha = alpha >> 4
		default:
			if s.earthPackLoaded && s.earthActive {
				mode = shared.PalModeBeltToEarth
				alpha = s.earthApproachAlpha()
				quantAlpha = alpha >> 4
			} else {
				mode = shared.PalModeSpaceBelt
			}
		}

	case shared.StateTrans1To2:
		mode = shared.PalModeSpaceToEarth
		alpha = scaleAlpha180(s.transProgress)
		if s.earthPackLoaded && s.earthActive {
			if a := s.earthApproachAlpha(); a > alpha {
				alpha = a
			}
		}
		quantAlpha = alpha >> 4

	case shared.StateAct2:
		mode = shared.PalModeEarthToReentry
		if s.actPhase != 0 {
			alpha = s.reentryHeat
		}
		quantAlpha = alpha >> 4

	case shared.StateTrans2To3:
		mode = shared.PalModeReentryToSingularity
		alpha = scaleAlpha110(s.transProgress)
		quantAlpha = alpha >> 4
		quantAux = s.reentryHeat >> 4

	case shared.StateAct3, shared.StateBoss:
		mode = shared.PalModeSingularity
		alpha = s.gravityPulse
		if s.gravityPulse >= 112 {
			boost := (s.gravityPulse - 112) >> 6
			if s.gravityPulse >= 160 {
				boost++
			}
			quantAlpha = 1 + boost
			wave := uint8((s.frame >> 2) & 3)
			blink := uint8(0)
			if s.gravityPulse >= 160 && (s.frame&4) == 0 {
				blink = 1
			}
			quantAux = (wave << 1) | blink
		}

	case shared.StateEnding:
		mode = shared.PalModeDawn
		flash = shared.PalFlashNone

	default:
		mode = shared.PalModeSpace
	}

	s.palMode = mode
	s.palAlpha = alpha
	s.palFlash = flash

	if s.palRev == 0 || mode != s.prevPalMode || quantAlpha != s.prevPalQuant || flash != s.prevPalFlash || quantAux != s.prevPalAux {
		s.palRev++
		s.prevPalMode = mode
		s.prevPalQuant = quantAlpha
		s.prevPalFlash = flash
		s.prevPalAux = quantAux
		s.evalPal0Bytes()
	}
}

// --- Hitboxes & Coordinates ---

func (s *Sim) playerCenterX() int16 { return s.playerX + 8 }
func (s *Sim) playerCenterY() int16 { return s.playerY + 8 }

func enemyCenterAndRadius(e *Enemy) (cx, cy, rx, ry int16) {
	switch e.kind {
	case enemyInterceptor:
		return e.x + 8, e.y + 8, 16, 10
	case enemySpreadTurret:
		return e.x + 8, e.y + 8, 13, 12
	case enemyHomingDrone:
		return e.x + 4, e.y + 4, 7, 7
	case enemyShieldCarrier:
		return e.x + 8, e.y + 8, 14, 13
	case enemyRailStriker:
		return e.x + 8, e.y + 4, 14, 7
	case enemyWreckage:
		return e.x + 8, e.y + 8, 12, 12
	case enemyAsteroidLarge:
		return e.x + 8, e.y + 8, 14, 14
	case enemyAsteroidMed:
		return e.x + 4, e.y + 4, 7, 7
	case enemyLaserSat:
		return e.x + 8, e.y + 8, 13, 13
	case enemyPodSat:
		return e.x + 4, e.y + 4, 7, 7
	case enemyStationTurret:
		return e.x + 8, e.y + 8, 12, 12
	default:
		return e.x + 8, e.y + 8, 12, 12
	}
}

// --- Sega CD Backup RAM (_BURAM) Top-5 High Scores ---

var defaultHighScores = [shared.MaxHighScores]shared.HighScoreEntry{
	{Name: [3]byte{'G', 'A', 'I'}, Score: 12000},
	{Name: [3]byte{'V', 'G', 'D'}, Score: 9000},
	{Name: [3]byte{'S', 'O', 'L'}, Score: 6000},
	{Name: [3]byte{'M', 'C', 'D'}, Score: 3500},
	{Name: [3]byte{'C', 'A', 'T'}, Score: 1500},
}

func (s *Sim) initDefaultHighScores() {
	s.highScores = defaultHighScores
}

func (s *Sim) loadHighScores() {
	var raw [sramRecordLen]byte
	if err := sram.Read(sramOffset, raw[:]); err != nil {
		return
	}
	if raw[0] != 'A' || raw[1] != 'V' || raw[2] != '0' || raw[3] != '2' {
		return
	}
	off := 4
	for i := 0; i < shared.MaxHighScores; i++ {
		s.highScores[i].Name[0] = raw[off]
		s.highScores[i].Name[1] = raw[off+1]
		s.highScores[i].Name[2] = raw[off+2]
		s.highScores[i].Score = uint32(raw[off+3])<<24 |
			uint32(raw[off+4])<<16 |
			uint32(raw[off+5])<<8 |
			uint32(raw[off+6])
		off += 7
	}
}

func (s *Sim) saveHighScores() bool {
	var raw [sramRecordLen]byte
	raw[0] = 'A'
	raw[1] = 'V'
	raw[2] = '0'
	raw[3] = '2'
	off := 4
	for i := 0; i < shared.MaxHighScores; i++ {
		raw[off] = s.highScores[i].Name[0]
		raw[off+1] = s.highScores[i].Name[1]
		raw[off+2] = s.highScores[i].Name[2]
		sc := s.highScores[i].Score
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
	s.sramSaved = true
	return true
}

func (s *Sim) recordHighScore(score uint32) {
	if score == 0 {
		return
	}
	for i := 0; i < shared.MaxHighScores; i++ {
		if score > s.highScores[i].Score {
			for j := shared.MaxHighScores - 1; j > i; j-- {
				s.highScores[j] = s.highScores[j-1]
			}
			s.highScores[i] = shared.HighScoreEntry{
				Name:  [3]byte{'A', 'C', 'E'},
				Score: score,
			}
			s.saveHighScores()
			return
		}
	}
}

func (s *Sim) clearEntities() {
	for i := 0; i < maxEnemies; i++ {
		s.enemies[i].active = false
		s.enemyBoxes[i].active = false
	}
	for i := 0; i < maxPlayerBullets; i++ {
		s.pBullets[i].active = false
	}
	for i := 0; i < maxEnemyBullets; i++ {
		s.eBullets[i].active = false
	}
	for i := 0; i < maxExplosions; i++ {
		s.explosions[i].active = false
	}
	for i := 0; i < maxStationExp; i++ {
		s.stationExplosions[i].active = false
	}
	for i := 0; i < maxPickups; i++ {
		s.pickups[i].active = false
	}
	s.boss.active = false
}

func (s *Sim) clearEnemyBullets() {
	for i := 0; i < maxEnemyBullets; i++ {
		s.eBullets[i].active = false
	}
}

func (s *Sim) showRadio(id uint8, dur uint16) {
	s.radioID = id
	s.radioTimer = dur
}

func (s *Sim) startPlaneSwap(kind uint8) {
	s.planeSwapKind = kind
	s.planeSwapRow = 0
	s.planeSwapRev++
}

// --- Scene & Stage Transitions ---

func (s *Sim) enterIntro() {
	s.state = shared.StateIntro
	s.paused = false
	s.stateTimer = 0
	s.cutBeat = 0
	s.radioID = shared.RadioNone
	s.radioTimer = 0
	s.flashTimer = 0
	s.shakeTimer = 0
	s.playerHitFlash = 0
	s.bombDisabledFlash = 0
	s.alarmPulse = 0
	s.reentryHeat = 0
	s.gravityPulse = 0
	s.bossDyingTimer = 0
	s.earthActive = false
	s.scrollFGX = 0
	s.scrollFGY = 0
	s.scrollDiagY = 0
	s.planeSwapKind = shared.PlaneSwapNone
	s.planeSwapRow = 28
	s.clearEntities()
	s.planeRebuildRev++
	s.planeRebuildPending = true
	s.requestMusic(musIdxMenu, shared.SongMenuIntro)
	s.sfx.Play(1, shared.PCMSFXSiphonLaunch, 0xC8, pcmPanCenter)
}

func (s *Sim) enterTitle() {
	s.state = shared.StateTitle
	s.paused = false
	s.stateTimer = 0
	s.radioID = shared.RadioNone
	s.radioTimer = 0
	s.flashTimer = 0
	s.shakeTimer = 0
	s.playerHitFlash = 0
	s.bombDisabledFlash = 0
	s.alarmPulse = 0
	s.reentryHeat = 0
	s.gravityPulse = 0
	s.bossDyingTimer = 0
	s.earthActive = false
	s.scrollFGX = 0
	s.scrollFGY = 0
	s.scrollDiagY = 0
	s.planeSwapKind = shared.PlaneSwapNone
	s.planeSwapRow = 28
	s.clearEntities()
	s.planeRebuildRev++
	s.planeRebuildPending = true
	s.requestMusic(musIdxMenu, shared.SongMenuTitle)
}

func (s *Sim) startNewGame() {
	s.clearEntities()
	s.paused = false
	s.playerX = 56
	s.playerY = 104
	s.playerBank = 0
	s.speedLevel = 2 // Cruise default
	s.chargeTimer = 0
	s.chargeTier = 0
	s.playerHitFlash = 0
	s.lives = 3
	s.shield = 3
	s.invulnTimer = 0
	s.fireCooldown = 0

	// Collect-First Weapon Arsenal: start strictly with default Pulse Lv 1 only!
	s.weapon = shared.WeaponPulse
	s.weaponMask = 1 << shared.WeaponPulse
	s.weaponLevels = [5]uint8{1, 0, 0, 0, 0}

	s.drone = siphonDrone{
		state: shared.DroneDocked,
		x:     s.playerX + 34,
		y:     s.playerY + 8,
	}
	s.droneRecharge = 0
	s.droneBlockFlash = 0
	s.droneBlockSFXCD = 0
	s.droneBlocks = 0
	s.bombWaveTimer = 0
	s.bombKind = 0
	s.bombDisabledFlash = 0
	s.enemyShotSFXCD = 0
	s.score = 0
	s.combo = 1
	s.comboTimer = 0
	s.actPhase = 0
	s.phaseTimer = 0
	s.transProgress = 0
	s.planeSwapKind = shared.PlaneSwapNone
	s.planeSwapRow = 28
	s.waveSpawned = 0
	s.actClearTimer = 0
	s.bossPhase = 0
	s.bossDyingTimer = 0
	s.totalKills = 0
	s.spawnTimer = 42
	s.siphonSteals = 0
	s.bossDefeated = false
	s.sramSaved = false
	s.act2Staged = false
	s.act3Staged = false
	s.bossStaged = false
	s.stageReadyMask &= shared.StageReadyBoot
	s.earthActive = false
	s.earthSceneUploaded = false
	s.earthScale = earthScaleFar
	s.earthAngle = 0
	s.earthX = 216
	s.earthY = 96
	s.scrollFGX = 0
	s.scrollFGY = 0
	s.scrollDiagY = 0
	s.streamStep = 8
	s.warpDecel = 36
	s.alarmPulse = 128
	s.stationExpTimer = 4
	s.stationExpCount = 0
	s.reentryHeat = 0
	s.gravityPulse = 0
	s.gravityCycle = 0
	s.lightningTimer = 0
	s.lightningCD = 130
	s.flashTimer = 0
	s.shakeTimer = 6
	s.showRadio(shared.RadioStage1, 150)

	s.state = shared.StateAct1
	s.stateTimer = 0
	s.planeRebuildRev++
	s.planeRebuildPending = true
	s.requestMusic(musIdxS1, shared.SongS1Escape)
	s.queueCSBSFX(shared.CSBSFXMenu)
}

func (s *Sim) enterTrans1To2() {
	s.state = shared.StateTrans1To2
	s.stateTimer = 0
	s.transProgress = 0
	s.actPhase = 0
	s.phaseTimer = 0
	s.waveSpawned = 0
	s.actClearTimer = 0
	s.alarmPulse = 0
	s.reentryHeat = 0
	s.clearEnemyBullets()
	s.startPlaneSwap(shared.PlaneSwapEarth)
	s.showRadio(shared.RadioEarthOrbit, 170)
	s.sfx.Play(1, shared.PCMSFXSiphonLaunch, 0xD0, pcmPanCenter)
	s.earthActive = true
	if s.earthScale == 0 || s.earthScale > earthScaleFar {
		s.earthScale = earthScaleFar
	}
	s.triggerAct2Stream()
}

func (s *Sim) enterAct2() {
	s.state = shared.StateAct2
	s.stateTimer = 0
	s.actPhase = 0
	s.phaseTimer = 0
	s.waveSpawned = 0
	s.actClearTimer = 0
	s.spawnTimer = 40
	s.reentryHeat = 0
	s.scrollDiagY = 0
	// Full-width curved Earth horizon has taken over Plane B -> return to pipelined 1M/1M!
	s.earthActive = false
	s.showRadio(shared.RadioStage2, 150)
	s.requestMusic(musIdxS2, shared.SongS2Earth)
	s.triggerAct2Stream()
}

func (s *Sim) enterTrans2To3() {
	s.state = shared.StateTrans2To3
	s.stateTimer = 0
	s.transProgress = 0
	s.actPhase = 0
	s.phaseTimer = 0
	s.waveSpawned = 0
	s.actClearTimer = 0
	s.gravityCycle = 0
	s.earthActive = false
	s.clearEnemyBullets()
	s.startPlaneSwap(shared.PlaneSwapSingularity)
	s.showRadio(shared.RadioGravity, 170)
	s.sfx.Play(6, shared.PCMSFXThunder, 0xEC, pcmPanCenter)
	s.triggerAct3Stream()
}

func (s *Sim) enterAct3() {
	s.state = shared.StateAct3
	s.stateTimer = 0
	s.actPhase = 0
	s.phaseTimer = 0
	s.waveSpawned = 0
	s.actClearTimer = 0
	s.spawnTimer = 44
	s.reentryHeat = 0
	s.earthActive = false
	s.scrollFGY = 0
	s.scrollDiagY = 0
	s.lightningCD = 110
	s.lightningTimer = 0
	s.showRadio(shared.RadioStage3, 150)
	s.requestMusic(musIdxS3, shared.SongS3Void)
	s.triggerAct3Stream()
	s.triggerBossStream()
}

func (s *Sim) enterBossFight() {
	s.state = shared.StateBoss
	s.stateTimer = 0
	s.bossPhase = 0
	s.bossDyingTimer = 0
	s.earthActive = false
	s.showRadio(shared.RadioBossWarn, 150)
	s.boss = dreadnoughtBoss{
		active:      true,
		x:           316,
		y:           104,
		vy:          1,
		coreHP:      132,
		maxCoreHP:   132,
		leftWingHP:  36,
		rightWingHP: 36,
		spreadCD:    60,
		railCD:      54,
		minionCD:    90,
	}
	s.requestMusic(musIdxS3, shared.SongS3Boss)
	s.sfx.Play(7, shared.PCMSFXBossRoar, 0xFF, pcmPanCenter)
}

func (s *Sim) enterEnding() {
	s.state = shared.StateEnding
	s.stateTimer = 0
	s.cutBeat = 0
	s.radioID = shared.RadioNone
	s.radioTimer = 0
	s.flashTimer = 0
	s.shakeTimer = 0
	s.playerHitFlash = 0
	s.bombDisabledFlash = 0
	s.lightningTimer = 0
	s.gravityPulse = 0
	s.reentryHeat = 0
	s.bossDyingTimer = 0
	s.earthActive = false
	s.scrollFGX = 0
	s.scrollFGY = 0
	s.scrollDiagY = 0
	s.planeSwapKind = shared.PlaneSwapNone
	s.planeSwapRow = 28
	s.clearEntities()
	s.recordHighScore(s.score)
	s.planeRebuildRev++
	s.planeRebuildPending = true
	s.requestMusic(musIdxS3, shared.SongS3Ending)
}

// --- Cutscenes & Combat Common Loop ---

func (s *Sim) updateIntro(pressed segacd.Button) {
	if (s.frame & 1) == 0 {
		s.scrollFar--
	}
	if s.cutBeat == 2 {
		s.scrollMid -= 5
	} else {
		s.scrollMid--
	}
	if pressed&segacd.BtnStart != 0 {
		s.queueCSBSFX(shared.CSBSFXMenu)
		s.enterTitle()
		return
	}
	if s.stateTimer == 210 && s.cutBeat == 0 {
		s.cutBeat = 1
		s.planeRebuildRev++
	s.planeRebuildPending = true
		s.sfx.Play(1, shared.PCMSFXSiphonLaunch, 0xC8, pcmPanCenter)
	} else if s.stateTimer == 420 && s.cutBeat == 1 {
		s.cutBeat = 2
		s.flashTimer = 4
		s.planeRebuildRev++
	s.planeRebuildPending = true
		s.sfx.Play(1, shared.PCMSFXChargeLv1, 0xE8, pcmPanCenter)
	} else if s.stateTimer >= 600 {
		s.enterTitle()
	}
}

func (s *Sim) updateEnding(pressed segacd.Button) {
	if (s.frame & 1) == 0 {
		s.scrollFar--
	}
	s.scrollMid--
	if (s.stateTimer >= 60 && pressed&segacd.BtnStart != 0) || s.stateTimer >= 480 {
		s.enterTitle()
	}
}

func (s *Sim) updateCombatCommon(btns, pressed, released, prevBtns segacd.Button) {
	s.updatePlayer(btns, pressed, released, prevBtns)
	s.refreshEnemyAABBs()
	s.updateSiphonDrone()
	s.updateBullets()
	if s.state == shared.StateGameOver {
		return
	}
	s.updatePickups()
	s.updateExplosions()
	s.updateEnemies()
	if s.state == shared.StateGameOver {
		return
	}
	s.refreshEnemyAABBs()
	s.updatePlayerBulletCollisions()
}

// --- Stage 1: Station Escape -> Armada Pursuit -> Asteroid Belt ---

func (s *Sim) updateAct1(btns, pressed, released, prevBtns segacd.Button) {
	s.phaseTimer++

	if s.warpDecel > 0 {
		s.warpDecel--
		boost := int16(1 + (s.warpDecel >> 4))
		s.scrollFar -= boost
		s.scrollMid -= boost + 1
		s.scrollNear -= boost << 1
		s.scrollFGX -= (boost << 1) + 2
	} else if s.actPhase == 0 {
		s.scrollFar--
		s.scrollMid -= 2
		s.scrollNear -= 3
		s.scrollFGX -= 4
	} else if s.actPhase == 1 {
		if (s.frame & 1) == 0 {
			s.scrollFar--
		}
		s.scrollMid--
		s.scrollNear -= 2
		s.scrollFGX -= 3
	} else {
		if (s.frame & 1) == 0 {
			s.scrollFar--
		}
		s.scrollMid--
		s.scrollNear -= 2
		s.scrollFGX -= 4
	}

	if s.actPhase == 2 && s.waveSpawned >= 12 && s.earthPackLoaded {
		if !s.earthActive {
			s.earthActive = true
			s.earthScale = earthScaleFar
		}
		if s.earthScale > earthScaleBeltEnd {
			if s.earthScale > earthScaleBeltEnd+4 {
				s.earthScale -= 4
			} else {
				s.earthScale = earthScaleBeltEnd
			}
		}
		if (s.frame & 7) == 0 {
			s.earthAngle++
		}
	}

	s.updateStationEscapeFX()
	s.updateCombatCommon(btns, pressed, released, prevBtns)
	if s.state == shared.StateGameOver {
		return
	}
	s.updateAct1Waves()
}

func (s *Sim) updateStationEscapeFX() {
	for i := 0; i < maxStationExp; i++ {
		se := &s.stationExplosions[i]
		if !se.active {
			continue
		}
		se.x--
		se.timer--
		if se.timer == 0 {
			se.active = false
		}
	}

	if s.actPhase != 0 {
		if s.alarmPulse > 4 {
			s.alarmPulse -= 4
		} else {
			s.alarmPulse = 0
		}
		return
	}

	ph := uint8(s.frame & 63)
	if ph < 32 {
		s.alarmPulse = ph << 3
	} else {
		s.alarmPulse = (63 - ph) << 3
	}

	if s.stationExpTimer > 0 {
		s.stationExpTimer--
		return
	}
	s.stationExpTimer = 11
	sx := int16(10 + ((s.frame * 13) & 31))
	sy := int16(30 + ((s.frame * 47) & 127) + ((s.frame * 11) & 31))
	s.spawnStationExplosion(sx, sy)
	if s.stationExpCount >= 2 {
		s.stationExpCount = 0
		s.playSFXExplosionLg(sx)
	} else {
		s.stationExpCount++
	}
}

func (s *Sim) spawnStationExplosion(x, y int16) {
	for i := 0; i < maxStationExp; i++ {
		if !s.stationExplosions[i].active {
			s.stationExplosions[i] = Explosion{x: x, y: y, active: true, timer: 16}
			return
		}
	}
}

func (s *Sim) updateAct1Waves() {
	switch s.actPhase {
	case 0:
		if !s.stepWaveTable(act1PhaseAWaves[:]) {
			return
		}
		if s.activeEnemyCount() <= 1 {
			if s.actClearTimer < 24 {
				s.actClearTimer++
				return
			}
			s.actPhase = 1
			s.phaseTimer = 0
			s.waveSpawned = 0
			s.actClearTimer = 0
			s.spawnTimer = 36
			s.flashTimer = 6
			s.shakeTimer = 14
			s.spawnStationExplosion(16, 56)
			s.spawnStationExplosion(28, 112)
			s.spawnStationExplosion(20, 168)
			s.playSFXExplosionLg(20)
			s.requestMusic(musIdxS1, shared.SongS1Armada)
			s.startPlaneSwap(shared.PlaneSwapSpace)
			s.showRadio(shared.RadioArmada, 140)
		}

	case 1:
		if !s.stepWaveTable(act1PhaseBWaves[:]) {
			return
		}
		if s.activeEnemyCount() <= 1 {
			if s.actClearTimer < 24 {
				s.actClearTimer++
				return
			}
			s.actPhase = 2
			s.phaseTimer = 0
			s.waveSpawned = 0
			s.actClearTimer = 0
			s.spawnTimer = 34
			s.showRadio(shared.RadioAsteroidBelt, 150)
			s.sfx.Play(1, shared.PCMSFXSiphonLaunch, 0xC8, pcmPanCenter)
		}

	default:
		if !s.stepWaveTable(act1PhaseCWaves[:]) {
			return
		}
		if s.activeEnemyCount() == 0 {
			if s.actClearTimer < 30 {
				s.actClearTimer++
				return
			}
			s.enterTrans1To2()
		}
	}
}

// --- Smooth Transition 1 -> 2 ---

func (s *Sim) updateTrans1To2(btns, pressed, released, prevBtns segacd.Button) {
	s.triggerAct2Stream()
	s.transProgress++

	if (s.frame & 1) == 0 {
		s.scrollFar--
	}
	s.scrollMid--
	s.scrollNear -= 2
	s.scrollFGX -= 3

	if s.earthPackLoaded {
		s.earthActive = true
		if s.earthScale > earthScaleNear {
			step := uint16(5)
			if s.earthScale > earthScaleBeltEnd {
				step = 10
			}
			if s.earthScale > earthScaleNear+step {
				s.earthScale -= step
			} else {
				s.earthScale = earthScaleNear
			}
		}
		if (s.frame & 3) == 0 {
			s.earthAngle++
		}
	}

	s.updateCombatCommon(btns, pressed, released, prevBtns)
	if s.state == shared.StateGameOver {
		return
	}
	if s.transProgress >= transDuration {
		s.enterAct2()
	}
}

// --- Stage 2: Earth Orbital Satellites & Diagonal Atmospheric Re-Entry ---

func (s *Sim) updateAct2(btns, pressed, released, prevBtns segacd.Button) {
	s.triggerAct2Stream()
	s.phaseTimer++

	if s.actPhase == 0 {
		if (s.frame & 1) == 0 {
			s.scrollFar--
		}
		s.scrollMid--
		s.scrollNear -= 2
		s.scrollFGX -= 2
		s.scrollFGY += 2
		s.scrollDiagY = 0
		s.reentryHeat = 0
	} else {
		s.earthActive = false
		s.scrollFar--
		s.scrollMid -= 2
		s.scrollNear -= 3
		s.scrollFGX -= 3
		s.scrollFGY += 3
		s.scrollDiagY += 2
		s.updateReentryHeat()
	}

	s.updateCombatCommon(btns, pressed, released, prevBtns)
	if s.state == shared.StateGameOver {
		return
	}
	s.updateAct2Waves()
}

func (s *Sim) updateReentryHeat() {
	pt := s.phaseTimer
	switch {
	case pt < 360:
		s.reentryHeat = uint8((pt * 182) >> 8)
	case pt < 1040:
		osc := uint8(sin16[(s.frame>>2)&15] + 8)
		s.reentryHeat = 238 + osc
	default:
		d := pt - 1040
		if d > 400 {
			d = 400
		}
		s.reentryHeat = uint8(255 - ((d * 61) >> 8))
	}
	if s.reentryHeat >= 220 && (s.frame&63) == 0 && s.shakeTimer == 0 {
		s.shakeTimer = 2
	}
}

func (s *Sim) updateAct2Waves() {
	switch s.actPhase {
	case 0:
		if !s.stepWaveTable(act2PhaseAWaves[:]) {
			return
		}
		if s.activeEnemyCount() <= 1 {
			if s.actClearTimer < 26 {
				s.actClearTimer++
				return
			}
			s.actPhase = 1
			s.phaseTimer = 0
			s.waveSpawned = 0
			s.actClearTimer = 0
			s.spawnTimer = 38
			s.shakeTimer = 10
			s.earthActive = false
			s.requestMusic(musIdxS2, shared.SongS2Reentry)
			s.showRadio(shared.RadioReentry, 160)
			s.sfx.Play(1, shared.PCMSFXSiphonLaunch, 0xD8, pcmPanCenter)
		}

	default:
		if !s.stepWaveTable(act2PhaseBWaves[:]) {
			return
		}
		if s.activeEnemyCount() == 0 {
			if s.actClearTimer < 30 {
				s.actClearTimer++
				return
			}
			s.enterTrans2To3()
		}
	}
}

// --- Smooth Transition 2 -> 3 ---

func (s *Sim) updateTrans2To3(btns, pressed, released, prevBtns segacd.Button) {
	s.triggerAct3Stream()
	s.triggerBossStream()
	s.transProgress++

	if s.reentryHeat > 2 {
		s.reentryHeat -= 2
	} else {
		s.reentryHeat = 0
	}
	tp := s.transProgress
	if tp > transDuration {
		tp = transDuration
	}
	s.gravityPulse = uint8((tp * 183) >> 8)

	if (s.frame & 1) == 0 {
		s.scrollFar--
	}
	s.scrollMid--
	s.scrollNear -= 2
	s.scrollFGX -= 3

	s.updateCombatCommon(btns, pressed, released, prevBtns)
	if s.state == shared.StateGameOver {
		return
	}
	if s.transProgress >= transDuration {
		s.enterAct3()
	}
}

// --- Stage 3: Singularity Horizon ---

func (s *Sim) updateAct3(btns, pressed, released, prevBtns segacd.Button) {
	s.triggerAct3Stream()
	s.triggerBossStream()
	s.phaseTimer++

	if (s.frame & 1) == 0 {
		s.scrollFar--
	}
	s.scrollMid--
	s.scrollNear -= 2
	s.scrollFGX -= 3

	s.stepSingularityEnvironment()
	if s.state == shared.StateGameOver {
		return
	}
	s.updateCombatCommon(btns, pressed, released, prevBtns)
	if s.state == shared.StateGameOver {
		return
	}
	s.updateAct3Waves()
}

func (s *Sim) updateAct3Waves() {
	switch s.actPhase {
	case 0:
		if !s.stepWaveTable(act3PhaseAWaves[:]) {
			return
		}
		if s.activeEnemyCount() <= 1 {
			if s.actClearTimer < 26 {
				s.actClearTimer++
				return
			}
			s.actPhase = 1
			s.phaseTimer = 0
			s.waveSpawned = 0
			s.actClearTimer = 0
			s.spawnTimer = 38
			s.showRadio(shared.RadioEventHorizon, 150)
			s.sfx.Play(6, shared.PCMSFXThunder, 0xEC, pcmPanCenter)
		}

	default:
		if !s.stepWaveTable(act3PhaseBWaves[:]) {
			return
		}
		if s.activeEnemyCount() == 0 {
			if s.actClearTimer < 36 {
				s.actClearTimer++
				return
			}
			s.enterBossFight()
		}
	}
}

// --- Boss State ---

func (s *Sim) updateBossState(btns, pressed, released, prevBtns segacd.Button) {
	s.triggerBossStream()
	if (s.frame & 1) == 0 {
		s.scrollFar--
	}
	s.scrollMid--
	s.scrollNear -= 2
	s.scrollFGX -= 3

	if s.bossDyingTimer > 0 {
		s.updateBossDeathSequence()
		return
	}

	s.stepSingularityEnvironment()
	if s.state == shared.StateGameOver {
		return
	}
	s.updateBoss()
	s.updateCombatCommon(btns, pressed, released, prevBtns)
}

func (s *Sim) updateBossDeathSequence() {
	s.bossDyingTimer--
	s.updateExplosions()
	s.refreshEnemyAABBs()
	s.updateBullets()
	s.shakeTimer = 6
	s.boss.hitFlash = 4
	if (s.bossDyingTimer & 7) == 0 {
		ox := int16(((s.bossDyingTimer * 19) & 63)) - 32
		oy := int16(((s.bossDyingTimer * 29) & 63)) - 32
		s.spawnExplosion(s.boss.x+ox, s.boss.y+oy)
		s.playSFXExplosionLg(s.boss.x + ox)
	}
	if s.bossDyingTimer == 0 {
		s.boss.active = false
		s.enterEnding()
	}
}

func (s *Sim) stepSingularityEnvironment() {
	if (s.frame & 7) == 0 {
		s.bhAnimFrame = (s.bhAnimFrame + 1) & 3
		s.bhTileDirty = true
	}

	step := uint8(1)
	if (s.state == shared.StateAct3 && s.actPhase == 1) || (s.state == shared.StateBoss && s.bossPhase >= 2) {
		step = 2
	}
	s.gravityCycle += step
	cyc := s.gravityCycle
	switch {
	case cyc < 96:
		s.gravityPulse = 32 + (cyc >> 1)
	case cyc < 160:
		s.gravityPulse = 80 + ((cyc - 96) << 1)
	case cyc < 224:
		d := cyc - 160
		s.gravityPulse = 208 + ((d + (d << 1)) >> 2)
	default:
		d := cyc - 224
		s.gravityPulse = 255 - ((d << 3) - d)
	}

	pullEnabled := s.state == shared.StateAct3 || (s.state == shared.StateBoss && s.bossPhase >= 1)
	if pullEnabled && s.gravityPulse >= 160 {
		pullMask := uint32(3)
		if step >= 2 {
			pullMask = 1
		}
		if (s.frame&pullMask) == 0 && s.playerX < 276 {
			s.playerX++
		}
		if (s.frame & 7) == 0 {
			pcy := s.playerCenterY()
			if pcy < 100 && s.playerY < 196 {
				s.playerY++
			} else if pcy > 108 && s.playerY > 24 {
				s.playerY--
			}
		}
	}

	if s.lightningTimer > 0 {
		s.lightningTimer--
		if s.lightningTimer == 12 {
			s.flashTimer = 4
			s.shakeTimer = 6
			s.sfx.PlayPanned(6, shared.PCMSFXThunder, 0xF0, s.lightningX)
		}
		if s.lightningTimer > 0 && s.lightningTimer <= 12 && s.invulnTimer == 0 {
			if abs16(s.playerCenterX()-s.lightningX) < 18 {
				s.hitPlayer()
			}
		}
	} else if s.lightningCD > 0 {
		s.lightningCD--
	} else {
		s.lightningX = 96 + int16((s.frame*37)&127) + int16((s.frame*13)&31)
		s.lightningTimer = 48
		s.lightningCD = 185
		if step >= 2 {
			s.lightningCD = 145
		}
	}
}

// --- 6-Button Player Controls ---

func (s *Sim) updatePlayer(btns, pressed, released, prevBtns segacd.Button) {
	if s.invulnTimer > 0 {
		s.invulnTimer--
	}
	if s.fireCooldown > 0 {
		s.fireCooldown--
	}
	if s.comboTimer > 0 {
		s.comboTimer--
		if s.comboTimer == 0 {
			s.combo = 1
		}
	}
	if s.droneRecharge > 0 {
		s.droneRecharge--
		if s.droneRecharge == 0 {
			s.drone.state = shared.DroneDocked
			s.drone.x = s.playerX + 34
			s.drone.y = s.playerY + 8
			s.queueCSBSFX(shared.CSBSFXSiphon)
		}
	}

	// A = Speed / Thruster Shift (1=Precision, 2=Cruise, 3=Overdrive).
	if pressed&segacd.BtnA != 0 {
		s.speedLevel++
		if s.speedLevel > 3 {
			s.speedLevel = 1
		}
		s.queueCSBSFX(shared.CSBSFXMenu)
	}

	// X = Cycle Weapon Arsenal strictly across owned weapons.
	if pressed&segacd.BtnX != 0 {
		s.cycleWeapon()
	}

	// Z (or 3-button hold A + press C) = Sacrifice Bomb.
	bombPressed := (pressed & segacd.BtnZ) != 0
	if !bombPressed && (prevBtns&segacd.BtnA != 0) && (btns&segacd.BtnA != 0) && (pressed&segacd.BtnC != 0) {
		bombPressed = true
	}
	if bombPressed {
		s.triggerSacrificeBomb()
	}

	speed := int16(2)
	if s.speedLevel == 1 {
		speed = 1 + int16(s.frame&1)
	} else if s.speedLevel == 3 {
		speed = 3
	}

	s.playerBank = 0
	if btns&segacd.BtnLeft != 0 && s.playerX > 16 {
		s.playerX -= speed
	}
	if btns&segacd.BtnRight != 0 && s.playerX < 284 {
		s.playerX += speed
	}
	if btns&segacd.BtnUp != 0 && s.playerY > 24 {
		s.playerY -= speed
		s.playerBank = -1
	}
	if btns&segacd.BtnDown != 0 && s.playerY < 192 {
		s.playerY += speed
		s.playerBank = 1
	}

	// Y = Rapid Fire.
	if btns&segacd.BtnY != 0 {
		s.fireActiveWeapon()
	}

	// B = Shoot (tap) / Multi-Tier Weapon-Specific Charged Shot (hold -> release).
	maxTier := s.weaponLevels[s.weapon]
	if maxTier < 1 {
		maxTier = 1
	} else if maxTier > 3 {
		maxTier = 3
	}
	maxCharge := chargeTier1Frames
	if maxTier == 2 {
		maxCharge = chargeTier2Frames
	} else if maxTier >= 3 {
		maxCharge = chargeTier3Frames
	}

	if pressed&segacd.BtnB != 0 {
		s.fireActiveWeapon()
		s.chargeTimer = 1
		s.chargeTier = 0
	} else if btns&segacd.BtnB != 0 {
		if s.chargeTimer < maxCharge {
			s.chargeTimer++
			newTier := uint8(0)
			if s.chargeTimer >= chargeTier3Frames && maxTier >= 3 {
				newTier = 3
			} else if s.chargeTimer >= chargeTier2Frames && maxTier >= 2 {
				newTier = 2
			} else if s.chargeTimer >= chargeTier1Frames {
				newTier = 1
			}
			if newTier > s.chargeTier {
				s.chargeTier = newTier
				s.queueCSBSFX(shared.CSBSFXChargeTick)
			}
		}
	} else if released&segacd.BtnB != 0 {
		if s.chargeTier >= 1 {
			s.fireChargeBlast()
		}
		s.chargeTimer = 0
		s.chargeTier = 0
	} else if s.chargeTimer > 0 || s.chargeTier > 0 {
		s.chargeTimer = 0
		s.chargeTier = 0
	}

	// C = Launch / Recall TOZ Siphon Drone (when not recharging and not triggering A+C bomb).
	if !bombPressed && pressed&segacd.BtnC != 0 && s.droneRecharge == 0 && s.drone.state != shared.DroneOffline {
		s.triggerSiphonDrone()
	}
}

func (s *Sim) cycleWeapon() {
	if (s.weaponMask &^ (1 << shared.WeaponPulse)) == 0 {
		s.queueCSBSFX(shared.CSBSFXDisabled)
		return
	}
	next := s.weapon
	for step := uint8(0); step < 5; step++ {
		next++
		if next >= 5 {
			next = 0
		}
		if (s.weaponMask&(1<<next)) != 0 && s.weaponLevels[next] > 0 {
			if next != s.weapon {
				s.weapon = next
				s.chargeTimer = 0
				s.chargeTier = 0
				s.queueCSBSFX(shared.CSBSFXMenu)
			}
			return
		}
	}
}

// triggerSacrificeBomb executes the 4-rule Sacrifice Bomb mechanic:
//   - Rule 1: Sacrifice selected stolen weapon (or highest-index stolen weapon if Pulse selected).
//   - Rule 2: If only Pulse remains and TOZ Drone is online, sacrifice Drone (900-frame / 15s recharge).
//   - Rule 3: If only Pulse remains and Drone is offline, bomb is DISABLED (flash + CSBSFXDisabled).
//   - Rule 4: Boss is never instant-killed unless coreHP <= maxCoreHP/4.
func (s *Sim) triggerSacrificeBomb() {
	stolenMask := s.weaponMask &^ (1 << shared.WeaponPulse)
	if stolenMask != 0 {
		var sacrificed uint8
		if s.weapon != shared.WeaponPulse && (stolenMask&(1<<s.weapon)) != 0 {
			sacrificed = s.weapon
		} else {
			for w := int(shared.WeaponMegaBeam); w >= int(shared.WeaponSpread); w-- {
				if (stolenMask & (1 << uint8(w))) != 0 {
					sacrificed = uint8(w)
					break
				}
			}
		}
		s.weaponMask &^= 1 << sacrificed
		s.weaponLevels[sacrificed] = 0
		if s.weapon == sacrificed {
			s.weapon = shared.WeaponPulse
			next := sacrificed
			for step := uint8(0); step < 5; step++ {
				next++
				if next >= 5 {
					next = 0
				}
				if (s.weaponMask&(1<<next)) != 0 && s.weaponLevels[next] > 0 {
					s.weapon = next
					break
				}
			}
		}
		s.chargeTimer = 0
		s.chargeTier = 0
		s.bombKind = 0
		s.bombX = s.playerCenterX()
		s.bombY = s.playerCenterY()
	} else if s.drone.state != shared.DroneOffline && s.droneRecharge == 0 {
		s.bombKind = 1
		s.bombX = s.drone.x
		s.bombY = s.drone.y
		s.drone.state = shared.DroneOffline
		s.drone.hasStolen = false
		s.drone.targetIdx = -1
		s.droneBlockFlash = 0
		s.droneRecharge = droneBombRegenFrames
	} else {
		s.bombDisabledFlash = 24
		s.queueCSBSFX(shared.CSBSFXDisabled)
		return
	}

	s.bombWaveTimer = 24
	s.flashTimer = 8
	s.shakeTimer = 16
	s.clearEnemyBullets()

	for i := 0; i < maxEnemies; i++ {
		if s.enemies[i].active {
			s.damageEnemy(i, 24)
		}
	}

	if s.state == shared.StateBoss && s.boss.active && s.bossDyingTimer == 0 {
		boss := &s.boss
		boss.hitFlash = 12
		if boss.coreHP <= (boss.maxCoreHP >> 2) {
			boss.leftWingHP = 0
			boss.rightWingHP = 0
			s.defeatBoss()
		} else {
			hadWings := boss.leftWingHP > 0 || boss.rightWingHP > 0
			if boss.leftWingHP > 0 {
				boss.leftWingHP -= 24
				if boss.leftWingHP <= 0 {
					boss.leftWingHP = 0
					s.spawnExplosion(boss.x-8, boss.y-28)
					s.playSFXExplosionLg(boss.x)
					s.addScore(1000)
				}
			}
			if boss.rightWingHP > 0 {
				boss.rightWingHP -= 24
				if boss.rightWingHP <= 0 {
					boss.rightWingHP = 0
					s.spawnExplosion(boss.x-8, boss.y+28)
					s.playSFXExplosionLg(boss.x)
					s.addScore(1000)
				}
			}
			coreDmg := int16(20)
			if hadWings {
				coreDmg = 10
			}
			if boss.coreHP > coreDmg {
				boss.coreHP -= coreDmg
			} else {
				boss.coreHP = 1
			}
		}
	}

	s.sfx.Play(6, shared.PCMSFXWeaponBomb, 0xFF, pcmPanCenter)
}

// --- Enemies, Asteroids, Satellites & Station Turrets ---

func (s *Sim) activeEnemyCount() uint8 {
	var n uint8
	for i := 0; i < maxEnemies; i++ {
		if s.enemies[i].active {
			n++
		}
	}
	return n
}

func (s *Sim) spawnEnemy(kind EnemyKind, x, y int16) {
	s.spawnEnemyWithFlags(kind, x, y, 0)
}

func (s *Sim) spawnEnemyWithFlags(kind EnemyKind, x, y int16, flags uint8) {
	for i := 0; i < maxEnemies; i++ {
		if !s.enemies[i].active {
			hp := int8(3)
			vx := int8(-1)
			vy := int8(0)
			fireDelay := uint8(50)
			switch kind {
			case enemySpreadTurret:
				hp = 6
				vx = -1
			case enemyHomingDrone:
				hp = 3
				vx = -2
				fireDelay = 54
			case enemyShieldCarrier:
				hp = 8
				vx = -1
			case enemyRailStriker:
				hp = 5
				vx = -1
				fireDelay = 40
			case enemyWreckage:
				hp = 5
				vx = -2
				vy = 1
				if flags&efAltPath != 0 {
					vx = -3
				}
			case enemyAsteroidLarge:
				hp = 10
				vx = -1
				vy = 1
				if flags&efAltPath != 0 {
					vy = -1
				}
			case enemyAsteroidMed:
				hp = 4
				vx = -2
				vy = 1
				if flags&efAltPath != 0 {
					vy = -1
				}
			case enemyLaserSat:
				hp = 7
				vx = -1
				fireDelay = 42
			case enemyPodSat:
				hp = 4
				vx = -1
				fireDelay = 48
			case enemyStationTurret:
				hp = 5
				vx = -2
				fireDelay = 34
			}
			s.enemies[i] = Enemy{
				x:         x,
				y:         y,
				baseY:     y,
				active:    true,
				kind:      kind,
				flags:     flags,
				vx:        vx,
				vy:        vy,
				hp:        hp,
				fireTimer: fireDelay,
			}
			s.setEnemyAABB(i)
			return
		}
	}
}

func (s *Sim) updateEnemies() {
	pcx, pcy := s.playerCenterX(), s.playerCenterY()
	gravityPull := (s.state == shared.StateAct3 || s.state == shared.StateBoss) && s.gravityPulse >= 160

	for i := 0; i < maxEnemies; i++ {
		e := &s.enemies[i]
		if !e.active {
			continue
		}
		e.phase += 2
		if e.hitFlash > 0 {
			e.hitFlash--
		}

		sinVal := int16(sin16[(e.phase>>4)&15])
		if e.flags&efAltPath != 0 {
			sinVal = -sinVal
		}

		switch e.kind {
		case enemyInterceptor:
			e.x += int16(e.vx)
			if (s.frame & 1) == 0 {
				e.x--
			}
			e.y = e.baseY + (sinVal << 1)

		case enemySpreadTurret:
			if e.x > 246 {
				e.x += int16(e.vx)
			} else if (s.frame & 3) == 0 {
				e.x--
			}
			e.y = e.baseY + sinVal

		case enemyHomingDrone:
			e.x += int16(e.vx)
			if (s.frame & 1) == 0 {
				if pcy > e.y+6 {
					e.y++
				} else if pcy < e.y-2 {
					e.y--
				}
			}

		case enemyShieldCarrier:
			e.x += int16(e.vx)
			e.y = e.baseY + (sinVal << 1)

		case enemyRailStriker:
			if e.x > 256 {
				e.x += int16(e.vx)
			} else if e.chargeTimer == 0 && e.fireTimer == 0 {
				e.chargeTimer = 40
			} else if e.chargeTimer > 0 {
				e.chargeTimer--
				if e.chargeTimer == 0 {
					s.spawnEnemyBulletKind(e.x-6, e.y+2, -5, 0, 1)
					s.spawnEnemyBulletKind(e.x-16, e.y+2, -5, 0, 1)
					e.fireTimer = 78
					s.sfx.PlayPanned(5, shared.PCMSFXLaserZap, 0xD8, e.x)
				}
			} else if (s.frame & 1) == 0 {
				e.x--
			}

		case enemyWreckage:
			e.x += int16(e.vx)
			if (s.frame & 1) == 0 {
				e.y += int16(e.vy)
			}
			if e.y > 224 {
				e.active = false
				continue
			}

		case enemyAsteroidLarge:
			e.x += int16(e.vx)
			if (s.frame & 3) == 0 {
				e.y += int16(e.vy)
				if e.y < 32 {
					e.vy = 1
				} else if e.y > 176 {
					e.vy = -1
				}
			}
			if gravityPull && (s.frame&3) == 0 {
				if e.y < 96 {
					e.y++
				} else if e.y > 104 {
					e.y--
				}
			}

		case enemyAsteroidMed:
			e.x += int16(e.vx)
			if (s.frame & 1) == 0 {
				e.y += int16(e.vy)
				if e.y < 24 {
					e.vy = 1
				} else if e.y > 192 {
					e.vy = -1
				}
			}
			if gravityPull && (s.frame&3) == 0 {
				if e.y < 96 {
					e.y++
				} else if e.y > 104 {
					e.y--
				}
			}

		case enemyLaserSat:
			if e.x > 248 {
				e.x += int16(e.vx)
			} else if e.chargeTimer == 0 && e.fireTimer == 0 {
				e.chargeTimer = 46
			} else if e.chargeTimer > 0 {
				e.chargeTimer--
				if e.chargeTimer == 0 {
					s.spawnEnemyBulletKind(e.x-4, e.y+6, -6, 0, 1)
					s.spawnEnemyBulletKind(e.x-14, e.y+6, -6, 0, 1)
					s.spawnEnemyBulletKind(e.x-24, e.y+6, -6, 0, 1)
					e.fireTimer = 86
					s.sfx.PlayPanned(5, shared.PCMSFXLaserZap, 0xE0, e.x)
				}
			} else if (s.frame & 3) == 0 {
				e.x--
			}
			e.y = e.baseY + (sinVal >> 1)

		case enemyPodSat:
			e.x += int16(e.vx)
			e.y = e.baseY + (sinVal << 1) + sinVal

		case enemyStationTurret:
			e.x += int16(e.vx)
		}

		switch e.kind {
		case enemyWreckage, enemyAsteroidLarge, enemyAsteroidMed:
		case enemyRailStriker, enemyLaserSat:
			if e.fireTimer > 0 {
				e.fireTimer--
			}
		default:
			if e.fireTimer > 0 {
				e.fireTimer--
			} else if e.x > 48 && e.x < 306 {
				s.fireEnemyWeapon(e, pcx, pcy)
			}
		}

		ecx, ecy, erx, ery := enemyCenterAndRadius(e)
		if s.invulnTimer == 0 && hitBox(ecx-pcx, ecy-pcy, erx+12, ery+8) {
			s.hitPlayer()
			s.damageEnemy(i, 4)
		}

		if e.x < -36 {
			e.active = false
		}
	}
}

func (s *Sim) fireEnemyWeapon(e *Enemy, pcx, pcy int16) {
	ecx, ecy, _, _ := enemyCenterAndRadius(e)
	switch e.kind {
	case enemySpreadTurret:
		s.spawnEnemyBullet(ecx-10, ecy-2, -2, 0)
		s.spawnEnemyBullet(ecx-10, ecy-2, -2, -1)
		s.spawnEnemyBullet(ecx-10, ecy-2, -2, 1)
		e.fireTimer = 78

	case enemyShieldCarrier:
		s.spawnEnemyBullet(ecx-10, ecy-6, -2, 0)
		s.spawnEnemyBullet(ecx-10, ecy+4, -2, 0)
		e.fireTimer = 72

	case enemyPodSat:
		if (e.phase & 32) == 0 {
			s.spawnEnemyBullet(ecx-2, ecy-2, -2, -2)
			s.spawnEnemyBullet(ecx-2, ecy-2, -2, 2)
			s.spawnEnemyBullet(ecx-2, ecy-2, -3, 0)
		} else {
			vy := int8(0)
			if pcy > ecy+10 {
				vy = 1
			} else if pcy < ecy-10 {
				vy = -1
			}
			s.spawnEnemyBullet(ecx-2, ecy-2, -3, vy)
		}
		e.fireTimer = 64

	case enemyStationTurret:
		vy := int8(-2)
		if e.flags&efTopMount != 0 {
			vy = 2
		}
		vx := int8(-2)
		if pcx > ecx {
			vx = 1
		}
		s.spawnEnemyBullet(ecx-2, ecy-2, vx, vy)
		s.spawnEnemyBullet(ecx-2, ecy-2, vx-1, vy)
		e.fireTimer = 56

	default:
		vy := int8(0)
		if pcy > ecy+12 {
			vy = 1
		} else if pcy < ecy-12 {
			vy = -1
		}
		s.spawnEnemyBullet(ecx-8, ecy-2, -3, vy)
		e.fireTimer = 64
	}
	s.playEnemyShotSFX(ecx)
}

func playerBulletHitbox(b *Bullet) (bcx, bcy, brx, bry int16) {
	switch b.kind {
	case shared.WeaponMegaBeam:
		return b.x + 16, b.y + 8, 16, 10
	case bulletChargedPulse:
		return b.x + 16, b.y + 8, 18, 10
	case bulletChargedSpread:
		return b.x + 16, b.y + 16, 18, 16
	case bulletChargedHoming:
		return b.x + 14, b.y + 8, 14, 10
	case bulletChargedOrbital:
		return b.x + 16, b.y + 16, 18, 18
	case bulletChargedMega:
		if b.tier >= 3 {
			return b.x - 12, b.y + 16, 46, 18
		}
		if b.tier == 2 {
			return b.x + 2, b.y + 16, 32, 16
		}
		return b.x + 16, b.y + 16, 18, 16
	default:
		return b.x + 8, b.y + 4, 10, 8
	}
}

// updatePlayerBulletCollisions uses the per-frame precomputed s.enemyBoxes array
// so the 20x10 inner loop executes ZERO multi-return enemyCenterAndRadius calls!
func (s *Sim) updatePlayerBulletCollisions() {
	for i := 0; i < maxPlayerBullets; i++ {
		b := &s.pBullets[i]
		if !b.active {
			continue
		}
		bcx, bcy, brx, bry := playerBulletHitbox(b)

		enemyHitReady := true
		if b.kind == bulletChargedOrbital && (b.age&1) != 0 {
			enemyHitReady = false
		}

		if enemyHitReady {
			for j := 0; j < maxEnemies; j++ {
				box := &s.enemyBoxes[j]
				if !box.active {
					continue
				}
				dx := bcx - box.cx
				if dx < 0 {
					dx = -dx
				}
				if dx >= box.rx+brx {
					continue
				}
				dy := bcy - box.cy
				if dy < 0 {
					dy = -dy
				}
				if dy >= box.ry+bry {
					continue
				}
				if b.kind == bulletChargedSpread {
					s.burstNovaBullet(b)
					b.active = false
				} else if !b.pierce {
					b.active = false
				}
				s.damageEnemy(j, int8(b.dmg))
				if !b.active {
					break
				}
			}
		}
		if !b.active {
			continue
		}
		if s.state == shared.StateBoss && s.boss.active && s.bossDyingTimer == 0 {
			s.checkBossBulletHit(b, bcx, bcy, brx, bry)
		}
	}
}

func isLargeEnemy(kind EnemyKind) bool {
	switch kind {
	case enemySpreadTurret, enemyShieldCarrier, enemyRailStriker,
		enemyWreckage, enemyAsteroidLarge, enemyLaserSat:
		return true
	default:
		return false
	}
}

func (s *Sim) damageEnemy(idx int, dmg int8) {
	e := &s.enemies[idx]
	if !e.active {
		return
	}
	e.hp -= dmg
	e.hitFlash = 3
	if e.hp <= 0 {
		ex, ey := e.x, e.y
		ecx, ecy, _, _ := enemyCenterAndRadius(e)
		kind := e.kind
		e.active = false
		s.enemyBoxes[idx].active = false
		s.totalKills++
		s.spawnExplosion(ecx, ecy)
		if isLargeEnemy(kind) {
			s.playSFXExplosionLg(ecx)
		} else {
			s.playSFXExplosionSm(ecx)
		}
		s.shakeTimer = 4
		switch kind {
		case enemyAsteroidLarge:
			s.addScore(300)
			if dmg < 12 && ex > 36 && ex < 308 {
				s.spawnEnemyWithFlags(enemyAsteroidMed, ex, ey-6, 0)
				s.spawnEnemyWithFlags(enemyAsteroidMed, ex+6, ey+10, efAltPath)
			}
		case enemyLaserSat, enemyWreckage, enemySpreadTurret:
			s.addScore(250)
		default:
			s.addScore(150)
		}
		if kind == enemyShieldCarrier {
			if s.shield < 3 {
				s.spawnPickup(pickupShield, ecx, ecy)
			} else {
				s.spawnPickup(pickupPower, ecx, ecy)
			}
		} else if (s.totalKills & 7) == 0 {
			s.spawnPickup(pickupPower, ecx, ecy)
		}
	} else {
		s.queueCSBSFX(shared.CSBSFXHit)
	}
}

func (s *Sim) spawnPickup(kind PickupKind, x, y int16) {
	for i := 0; i < maxPickups; i++ {
		if !s.pickups[i].active {
			s.pickups[i] = Pickup{x: x, y: y, ttl: 360, active: true, kind: kind}
			return
		}
	}
}

func (s *Sim) updatePickups() {
	pcx, pcy := s.playerCenterX(), s.playerCenterY()
	for i := 0; i < maxPickups; i++ {
		p := &s.pickups[i]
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
		if hitBox(p.x-pcx, p.y-pcy, 22, 18) {
			p.active = false
			if p.kind == pickupShield {
				if s.shield < 4 {
					s.shield++
				} else {
					s.addScore(500)
				}
			} else {
				if s.weaponLevels[s.weapon] > 0 && s.weaponLevels[s.weapon] < 3 {
					s.weaponLevels[s.weapon]++
				} else {
					s.addScore(500)
				}
			}
			s.addScore(200)
			s.queueCSBSFX(shared.CSBSFXPickup)
		}
	}
}

// --- Multi-Phase Dreadnought Boss ---

func (s *Sim) updateBoss() {
	b := &s.boss
	if !b.active {
		return
	}
	b.phaseTimer++
	if b.hitFlash > 0 {
		b.hitFlash--
	}

	if b.x > 240 {
		b.x--
		return
	}

	wantPhase := uint8(0)
	if (b.leftWingHP <= 0 && b.rightWingHP <= 0) || b.coreHP <= 44 {
		wantPhase = 2
	} else if b.leftWingHP <= 0 || b.rightWingHP <= 0 || b.coreHP <= 88 {
		wantPhase = 1
	}
	if wantPhase > s.bossPhase {
		s.bossPhase = wantPhase
		s.flashTimer = 6
		s.shakeTimer = 12
		s.sfx.Play(7, shared.PCMSFXBossRoar, 0xFF, pcmPanCenter)
		if s.bossPhase == 1 {
			s.showRadio(shared.RadioBossOverdrive, 130)
		} else {
			s.showRadio(shared.RadioBossMeltdown, 140)
		}
	}

	moveTick := (s.frame & 1) == 0
	if s.bossPhase >= 2 {
		moveTick = true
	}
	if moveTick {
		b.y += int16(b.vy)
		if b.y < 52 {
			b.vy = 1
		} else if b.y > 160 {
			b.vy = -1
		}
	}

	if b.spreadCD > 0 {
		b.spreadCD--
	} else {
		if s.bossPhase >= 2 {
			b.spreadCD = 54
		} else if s.bossPhase == 1 {
			b.spreadCD = 68
		} else {
			b.spreadCD = 78
		}
		s.spawnEnemyBullet(b.x-22, b.y-2, -3, 0)
		s.spawnEnemyBullet(b.x-22, b.y-2, -2, -1)
		s.spawnEnemyBullet(b.x-22, b.y-2, -2, 1)
		if s.bossPhase >= 1 {
			s.spawnEnemyBullet(b.x-22, b.y-2, -2, -2)
			s.spawnEnemyBullet(b.x-22, b.y-2, -2, 2)
		}
		if b.leftWingHP > 0 {
			s.spawnEnemyBullet(b.x-12, b.y-30, -3, -1)
		}
		if b.rightWingHP > 0 {
			s.spawnEnemyBullet(b.x-12, b.y+28, -3, 1)
		}
		s.playEnemyShotSFX(b.x - 22)
	}

	if s.bossPhase >= 1 {
		if b.railCD > 0 {
			b.railCD--
		} else {
			b.railCD = 108
			s.spawnEnemyBulletKind(b.x-24, b.y-10, -5, 0, 1)
			s.spawnEnemyBulletKind(b.x-24, b.y+10, -5, 0, 1)
			s.sfx.PlayPanned(5, shared.PCMSFXLaserZap, 0xE8, b.x-24)
		}
	}

	if b.minionCD > 0 {
		b.minionCD--
	} else {
		if s.bossPhase >= 2 {
			b.minionCD = 135
		} else {
			b.minionCD = 180
		}
		if s.activeEnemyCount() < 2 {
			s.spawnEnemy(enemyHomingDrone, b.x-20, b.y)
		}
	}

	if s.invulnTimer == 0 {
		pcx, pcy := s.playerCenterX(), s.playerCenterY()
		if hitBox(pcx-b.x, pcy-b.y, 48, 34) {
			s.hitPlayer()
		} else if b.leftWingHP > 0 && hitBox(pcx-(b.x-8), pcy-(b.y-32), 34, 16) {
			s.hitPlayer()
		} else if b.rightWingHP > 0 && hitBox(pcx-(b.x-8), pcy-(b.y+32), 34, 16) {
			s.hitPlayer()
		}
	}
}

func (s *Sim) hitBossWing(b *Bullet, bcx, bcy, brx, bry int16, hp *int8, wy int16) bool {
	boss := &s.boss
	if *hp > 0 && hitBox(bcx-(boss.x-8), bcy-wy, 14+brx, 10+bry) {
		if b.kind == bulletChargedSpread {
			s.burstNovaBullet(b)
			b.active = false
		} else if !b.pierce {
			b.active = false
		}
		*hp -= int8(b.dmg)
		boss.hitFlash = 4
		if *hp <= 0 {
			*hp = 0
			s.spawnExplosion(boss.x-8, wy)
			s.playSFXExplosionLg(boss.x)
			s.shakeTimer = 10
			s.addScore(1000)
		} else {
			s.queueCSBSFX(shared.CSBSFXHit)
		}
		return true
	}
	return false
}

func (s *Sim) checkBossBulletHit(b *Bullet, bcx, bcy, brx, bry int16) {
	if b.pierce {
		if (b.kind == bulletChargedOrbital || b.kind == bulletChargedMega) && (b.age&3) != 0 {
			return
		}
		if b.kind == bulletChargedPulse && (b.age&1) != 0 {
			return
		}
	}

	boss := &s.boss
	if s.hitBossWing(b, bcx, bcy, brx, bry, &boss.leftWingHP, boss.y-28) ||
		s.hitBossWing(b, bcx, bcy, brx, bry, &boss.rightWingHP, boss.y+28) {
		return
	}
	if hitBox(bcx-(boss.x-10), bcy-boss.y, 18+brx, 18+bry) {
		if b.kind == bulletChargedSpread {
			s.burstNovaBullet(b)
			b.active = false
		} else if !b.pierce {
			b.active = false
		}
		boss.coreHP -= int16(b.dmg)
		boss.hitFlash = 4
		if boss.coreHP <= 0 {
			s.defeatBoss()
		} else {
			s.queueCSBSFX(shared.CSBSFXHit)
		}
	}
}

func (s *Sim) defeatBoss() {
	if s.bossDyingTimer > 0 {
		return
	}
	bx, by := s.boss.x, s.boss.y
	s.boss.coreHP = 0
	s.bossDefeated = true
	s.bossDyingTimer = 90
	s.lightningTimer = 0
	s.clearEnemyBullets()
	for i := 0; i < maxEnemies; i++ {
		s.enemies[i].active = false
		s.enemyBoxes[i].active = false
	}
	s.spawnExplosion(bx-12, by-12)
	s.spawnExplosion(bx+8, by)
	s.spawnExplosion(bx-4, by+16)
	s.playSFXExplosionLg(bx)
	s.sfx.Play(7, shared.PCMSFXBossRoar, 0xFF, pcmPanCenter)
	s.flashTimer = 6
	s.shakeTimer = 18
	s.addScore(5000)
	s.showRadio(shared.RadioBossDestroyed, 90)
}

func (s *Sim) hitPlayer() {
	if s.invulnTimer > 0 || s.state == shared.StateGameOver || s.state == shared.StateEnding || s.bossDyingTimer > 0 {
		return
	}
	s.invulnTimer = 60
	s.playerHitFlash = 14
	s.flashTimer = 4
	s.combo = 1
	s.shakeTimer = 12
	cx, cy := s.playerCenterX(), s.playerCenterY()
	s.spawnExplosion(cx, cy)
	s.playSFXExplosionLg(cx)

	if s.shield > 0 {
		s.shield--
		return
	}
	if s.lives > 1 {
		s.lives--
		s.shield = 3
		return
	}
	s.lives = 0
	s.earthActive = false
	s.recordHighScore(s.score)
	s.state = shared.StateGameOver
	s.stateTimer = 0
	s.planeRebuildRev++
	s.planeRebuildPending = true
	s.stopMusic()
}

func (s *Sim) addScore(base uint32) {
	s.score += base * uint32(s.combo)
	if s.combo < 8 {
		s.combo++
	}
	s.comboTimer = 90
}

func (s *Sim) spawnExplosion(x, y int16) {
	for i := 0; i < maxExplosions; i++ {
		if !s.explosions[i].active {
			s.explosions[i] = Explosion{x: x, y: y, active: true, timer: 14}
			return
		}
	}
}

func (s *Sim) updateExplosions() {
	for i := 0; i < maxExplosions; i++ {
		if !s.explosions[i].active {
			continue
		}
		s.explosions[i].timer--
		if s.explosions[i].timer == 0 {
			s.explosions[i].active = false
		}
	}
}
