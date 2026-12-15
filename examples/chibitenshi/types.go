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
	"github.com/danicat/chibiten/scene"
	"github.com/danicat/chibiten/tilemap"
	"github.com/danicat/chibiten/ui"
)

const (
	numStages    = 5
	worldH       = 48
	maxTreats    = 36
	maxBalls     = 10
	maxEnemies   = 12
	maxGizmos    = 16
	maxProjs     = 10
	maxParticles = 4

	// Compile-time guard: enemy hit masks use uint16 bitsets (bits 0..15).
	_ uint8 = 16 - maxEnemies

	transformFrames        = 24
	maxHP                  = 4
	startLives             = 3
	maxLives               = 9
	arenaFloorY            = 336
	maxScore        uint32 = 655350

	// Particle kinds
	partSparkle  uint8 = 1
	partFeather  uint8 = 2
	partHeart    uint8 = 3
	partStunStar uint8 = 4
	partZzz      uint8 = 5

	// Scene Director Modes
	modeTitle       uint8 = 1
	modeStageSelect uint8 = 2
	modeCutscene    uint8 = 3
	modePlay        uint8 = 4
	modeStageClear  uint8 = 5
	modeGameOver    uint8 = 6
	modeEnding      uint8 = 7
	modeCredits     uint8 = 8

	// Player hitbox dimensions (aligned to 48x48 Angel and 40x32 Pure Cat sprites)
	girlHalfW  = 8
	girlTop    = 24
	girlBottom = 8
	girlH      = girlTop + girlBottom
	catHalfW   = 12
	catTop     = 16
	catBottom  = 8
	catH       = catTop + catBottom

	// Player Forms
	formCatGirl uint8 = 0
	formPureCat uint8 = 1

	// Enemy Kinds
	enemyNone         uint8 = 0
	enemyGrumblepuff  uint8 = 1
	enemyZippyBee     uint8 = 2
	enemySnoozeTurret uint8 = 3
	enemyShellSnorer  uint8 = 4
	enemyPrismBat     uint8 = 5
	enemyGearHopper   uint8 = 6

	// Enemy States
	eStatePatrol    uint8 = 0
	eStateTelegraph uint8 = 1
	eStateAction    uint8 = 2
	eStateRecover   uint8 = 3
	eStateFlipped   uint8 = 4

	// Gizmo Kinds
	gizmoNone        uint8 = 0
	gizmoBounceCloud uint8 = 1
	gizmoWindUpdraft uint8 = 2
	gizmoBellSwitch  uint8 = 3
	gizmoSlumberGate uint8 = 4
	gizmoMovingPlat  uint8 = 5
	gizmoCheckpoint  uint8 = 6
	gizmoStarShrine  uint8 = 7

	// Boss Kinds
	bossNone        uint8 = 0
	bossKingGrumble uint8 = 1
	bossTicktock    uint8 = 2
	bossCountNemu   uint8 = 3
	bossHoneybell   uint8 = 4

	// Boss States
	bStateIdle       uint8 = 0
	bStateTelegraph  uint8 = 1
	bStateActive     uint8 = 2
	bStateRecover    uint8 = 3
	bStateTransition uint8 = 4
	bStateStunned    uint8 = 5
	bStateDefeat     uint8 = 6
	bStateIntroPan   uint8 = 7

	// Projectile Kinds
	projNone        uint8 = 0
	projDreamOrb    uint8 = 1
	projSleepBubble uint8 = 2
	projPillowBolt  uint8 = 3
	projAlarmOrb    uint8 = 4
	projShockwave   uint8 = 5

	// Cutscene IDs
	cutIntro     uint8 = 0
	cutS1PreBoss uint8 = 1
	cutS1Clear   uint8 = 2
	cutS2Clear   uint8 = 3
	cutS3PreBoss uint8 = 4
	cutS3Clear   uint8 = 5
	cutS4Clear   uint8 = 6
	cutS5PreBoss uint8 = 7
	cutS5Phase3  uint8 = 8
	cutS5Defeat  uint8 = 9
	cutEnding    uint8 = 10
	cutSecret100 uint8 = 11
	// NPC dialogue IDs MUST stay contiguous in stage-major [Shoyu, Sophie] order:
	// interactWithNpc indexes cutNpcS1Shoyu + (stageIdx<<1) + (npcID-1).
	cutNpcS1Shoyu  uint8 = 12
	cutNpcS1Sophie uint8 = 13
	cutNpcS2Shoyu  uint8 = 14
	cutNpcS2Sophie uint8 = 15
	cutNpcS3Shoyu  uint8 = 16
	cutNpcS3Sophie uint8 = 17
	cutNpcS4Shoyu  uint8 = 18
	cutNpcS4Sophie uint8 = 19
	cutNpcS5Shoyu  uint8 = 20
	cutNpcS5Sophie uint8 = 21
	cutS2PreBoss   uint8 = 22
	cutAwareness   uint8 = 23

	// Speaker IDs
	speakerNarrator    uint8 = 0
	speakerPaprika     uint8 = 1
	speakerShoyu       uint8 = 2
	speakerSophie      uint8 = 3
	speakerGrumblepuff uint8 = 4
	speakerTicktock    uint8 = 5
	speakerNemu        uint8 = 6
	speakerHoneybell   uint8 = 7

	// Save flags
	saveFlagGameCleared uint8 = 0x01
	saveFlagCrown100    uint8 = 0x02
	saveFlagAllReunited uint8 = 0x04
)

// Collectible combat upgrades (stored in PAP2 SRAM byte flags upper nibble bits 4..7)
const (
	upgStarClaws     uint8 = 1 << 0 // S1 Shoyu: Claw Scratch 2 DMG, 40px reach, flips Shell-Snorers
	upgTwinHalo      uint8 = 1 << 1 // S2 Sophie: Halo Boomerang 136px range, 18f apex buzzsaw, Star Treat magnet
	upgPounceLunge   uint8 = 1 << 2 // S3 Shoyu: Pure Cat directional BtnB 10f Pounce Dash
	upgSeraphWave    uint8 = 1 << 3 // S4 Sophie: Halo Throw fires piercing 16x16 Seraph Crescent
	validUpgradeMask uint8 = 0x0F
)

// Halo Boomerang phases
const (
	haloOut    uint8 = 1
	haloHover  uint8 = 2
	haloReturn uint8 = 3
)

//chibiten:rodata
var bobTable = [8]int16{0, -1, -2, -2, -1, 0, 1, 1}

//chibiten:rodata
var sine16 = [16]int16{0, 6, 11, 15, 16, 15, 11, 6, 0, -6, -11, -15, -16, -15, -11, -6}

type starTreat struct {
	x, y      int16
	isFood    bool
	collected bool
	isDrop    bool // true for enemy-dropped Star Treats (do not exceed stageQuota)
	_         byte // pad to 8 B (shift-only indexing on 68000)
}

type paperBall struct {
	x, y     int16
	vx, vy   int16 // 1/4 px fixed-point velocity
	carried  bool
	cooldown uint8
	armed    bool
	bounces  uint8
	consumed bool    // true if consumed/inactive (e.g. boss arena refill slot)
	_        byte    // align to even offset before [2]byte on 68000
	_        [2]byte // pad to exact 16 B (LSL #4 indexing on 68000)
}

type companion struct {
	x, y      int16
	left      bool
	heartTick uint8
	cheerTick uint8 // boss hit cheer hop timer
	_         byte  // pad to 8 B
}

type particle struct {
	x, y   int16
	vx, vy int8
	life   uint8
	kind   uint8
}

type enemySpawn struct {
	kind       uint8
	x, y       int16
	patrolHalf int16
}

type gizmoSpawn struct {
	kind    uint8
	id      uint8
	mode    uint8
	x, y    int16
	rangePx int16
}

type stageDesc struct {
	chimeName        string
	songID           uint8
	bossSongID       uint8
	widthTiles       uint16
	heightTiles      uint16
	parallax         tilemap.ParallaxConfig
	spawnX, spawnY   int16
	checkpointX      int16
	checkpointY      int16
	shoyuX, shoyuY   int16
	sophieX, sophieY int16
	shrineX, shrineY int16
	bossGateCol      uint16
	arenaLockCol     uint16
	arenaStartCol    uint16
	bossKind         uint8
	climaxBellsReq   uint8
	shrineUpgrade    uint8
	starQuota        uint8
	chimeX, chimeY   int16
	dispenserX       int16
	dispenserY       int16
	treatCount       uint8
	treats           [maxTreats]starTreat
	ballCount        uint8
	balls            [maxBalls]paperBall
	enemyCount       uint8
	enemies          [maxEnemies]enemySpawn
	gizmoCount       uint8
	gizmos           [maxGizmos]gizmoSpawn
}

type enemy struct {
	kind       uint8
	state      uint8
	active     bool
	facingLeft bool
	hp         uint8
	invuln     uint8
	timer      uint16
	x, y       int16 // center X, foot/center Y (in px, subpixels via vx/vy >> 2)
	vx, vy     int16 // 1/4 px/f velocity
	homeX      int16
	homeY      int16
	patrolHalf int16
	phaseTick  uint8
	_          byte    // align to even offset before [8]byte on 68000
	_          [8]byte // pad to exact 32 B (LSL #5 indexing on 68000)
}

type gizmo struct {
	kind       uint8
	id         uint8
	mode       uint8
	active     bool
	triggered  bool
	dir        int8 // +1 / -1 patrol direction (placed before int16 fields to avoid interior pad)
	x, y       int16
	homeX      int16
	homeY      int16
	rangePx    int16
	dx, dy     int16 // per-frame delta for MovingPlat carrying
	timer      uint16
	animTick   uint8
	gateOffset uint8   // 0..48 for SlumberGate
	_          [8]byte // pad to exact 32 B (LSL #5 indexing on 68000)
}

type projectile struct {
	kind           uint8
	active         bool
	reflectable    bool
	reflected      bool
	superReflected bool  // true when reflected by Upgrade 4 Seraph Crescent -> deals 3 DMG
	life           uint8 // max 240 frames; packed before int16s for exact 16 B (LSL #4 on 68000)
	x, y           int16
	vx, vy         int16 // 1/4 px/f velocity
	bounces        uint8
	orbitAngle     uint8
}

type haloState struct {
	active        bool
	phase         uint8 // haloOut, haloHover, haloReturn
	facingLeft    bool
	twinSpin      bool   // launched with upgTwinHalo
	x, y          int16  // center pixel coordinates
	vx, vy        int16  // quarter-pixel velocity
	startX        int16  // launch X for range tracking
	timer         uint8  // safety timeout
	hoverTimer    uint8  // apex hang/buzzsaw frames
	hitMask       uint16 // enemies hit on current pass
	bossHitOut    bool   // boss hit on outward pass
	bossHitRet    bool   // boss hit on Twin-Spin hover/return pass
	shieldBounced bool   // already bounced off Ticktock's front shield on this pass
	_             byte
}

type seraphWave struct {
	active     bool
	facingLeft bool
	x, y       int16 // center pixel coordinates
	vx         int16 // quarter-pixel velocity (±14 = ±3.5 px/f)
	life       uint8
	bossHit    bool
	hitMask    uint16 // enemies pierced
}

type bossState struct {
	kind         uint8
	active       bool
	defeated     bool
	phase        uint8 // 1, 2, or 3
	hp           uint8
	maxHP        uint8
	state        uint8
	attackIdx    uint8
	subStep      uint8
	invuln       uint8
	hurtTimer    uint8 // dedicated hurt-recoil pose frames (separate from i-frames)
	facingLeft   bool
	shieldUp     bool
	beamActive   bool
	beamWarn     bool
	windDir      int8 // -1 left, +1 right, 0 off (Count Nemu Mega-Yawn)
	timer        uint16
	x, y         int16
	vx, vy       int16 // 1/4 px/f
	targetX      int16
	reticleX     int16
	nightcapX    int16
	nightcapY    int16
	nightcapVX   int16
	nightcapVY   int16
	reticleTimer uint8
	nightcapFly  bool
	shakeTimer   uint8
	frameIdx     uint8
}

type cutsceneBox struct {
	speaker uint8
	line1   string
	line2   string
	line3   string
}

type cutsceneState struct {
	active       bool
	inStage      bool
	isNpc        bool
	cutID        uint8
	nextMode     uint8
	boxIdx       uint8
	boxCount     uint8
	typeDelay    uint8
	waitAdvance  bool
	debounce     uint8
	lockIn       uint8 // 15f lock-in for cutS5Phase3
	hopTimer     uint8 // 12f speaker hop emote
	boxDrawn     bool
	restorePlane bool // true on frame right after in-stage banter closes
	prevBoxIdx   uint8
	_            byte
	charIdx      uint16 // printed character count across line1+line2+line3
	totalChars   uint16
	drawnChars   uint16
}

type saveData struct {
	bestScoreDiv10  uint16
	unlockedStage   uint8
	clearedMask     uint8
	flags           uint8
	upgrades        uint8
	lastPlayedStage uint8
	bestTreats      [numStages]uint8
}

type chibiTenshiGame struct {
	// Lifecycle & Mode (1-byte fields grouped to avoid 68K alignment gaps)
	started      bool
	assets       bool
	drawMode     uint8
	loadedStage  uint8
	stageIdx     uint8
	nextStageIdx uint8
	frame        uint16
	modeTimer    uint16

	// Title / Menus / Credits
	titleCursor           uint8
	titleConfirmErase     bool
	titleEraseCursor      uint8
	titleSwapTimer        uint8
	titleMenuDirty        bool
	stageSelectCursor     uint8
	stageSelectPrevCursor uint8
	pauseCursor           uint8
	gameOverCursor        uint8
	gameOverPrevCursor    uint8
	gameOverZzzTimer      uint8
	gameOverPromptShown   bool
	stageClearPromptShown bool
	titleForm             uint8
	creditsDone           bool
	saveWriteFailed       bool
	creditsScroll         uint16
	creditsLastRow        uint16
	creditsHoldTimer      uint16

	// Player State
	form             uint8
	trotTick         uint8
	facingLeft       bool
	moving           bool
	fluttering       bool
	jumpCutAllowed   bool
	paused           bool
	pauseShown       bool
	transformTimer   uint8
	blockedSwapTimer uint8
	hitstop          uint8
	scratchTimer     uint8
	scratchBossHit   bool
	lungeTimer       uint8
	haloThrowAnim    uint8
	happyTimer       uint8
	woahTimer        uint8
	coyoteTimer      uint8
	jumpBufTimer     uint8
	hurtLockTimer    uint8
	invulnTimer      uint8
	deathTimer       uint8
	carriedBall      int8
	onMovingPlat     bool
	scratchHitMask   uint16
	safeX            int16
	safeY            int16
	camX             int16
	camY             int16
	maxCamY          int16

	// Health / Lives / Score / Progress
	score                uint32
	hp                   uint8
	lives                uint8
	stageStars           uint8
	lifeStarCounter      uint8
	enemyDefeatCount     uint8
	nearNpc              uint8 // 0=none, 1=Shoyu, 2=Sophie
	checkpointReached    bool
	arenaLocked          bool
	bossActive           bool
	bossGateClosed       bool
	bossIntroTimer       uint8
	shrineCollected      bool
	portraitSpeaker      uint8
	portraitFrame        uint8
	abilityBannerTimer   uint8
	abilityBannerID      uint8
	climaxBellsRung      uint8
	chimeSpawned         bool
	chimeCollected       bool
	chimeTimer           uint8
	dispenserTimer       uint8
	dispenserTelegraph   uint8
	stageClearedAllStars bool
	npcSpoken            [2]bool
	checkpointX          int16
	checkpointY          int16
	arenaSealX           int16
	chimeX               int16
	chimeY               int16
	clearHeartBonus      uint16
	clearStarBonus       uint16

	// Paprika DMA stagger cache
	paprikaDrawAct uint8
	paprikaDrawIdx uint8

	// HUD Dirty Cache
	hudHP          uint8
	hudLives       uint8
	hudStars       uint8
	hudQuota       uint8
	hudForm        uint8
	hudStage       uint8
	hudBossMode    bool
	hudBossHP      uint8
	hudPauseCursor uint8
	hudUpgrades    uint8

	// Pools & Subsystems
	save       saveData
	scroller   tilemap.Scroller
	treatCount uint8
	ballCount  uint8
	enemyCount uint8
	gizmoCount uint8
	partIdx    uint8
	partCount  uint8
	treats     [maxTreats]starTreat
	balls      [maxBalls]paperBall
	enemies    [maxEnemies]enemy
	gizmos     [maxGizmos]gizmo
	projs      [maxProjs]projectile
	halo       haloState
	seraph     seraphWave
	boss       bossState
	cutscene   cutsceneState
	shoyu      companion
	sophie     companion
	particles  [maxParticles]particle
	font       ui.Font
	hudFont    ui.Font

	// Empty-pool fast-path flags and spatial caches (zero-allocation 68K perf).
	hasParticles      bool
	hasProjs          bool
	hasUpdrafts       bool
	hasSlumberGates   bool
	hasArenaGizmos    bool
	timedBellActive   bool
	hasActiveBalls    bool
	nearTreatDirty    bool
	nearTreatOverflow bool
	nearTreatCount    uint8
	visTreatDirty     bool
	visTreatOverflow  bool
	visTreatCount     uint8
	visEnemyDirty     bool
	visEnemyOverflow  bool
	visEnemyCount     uint8
	visBallDirty      bool
	visBallOverflow   bool
	visBallCount      uint8
	_                 byte
	gizmoMinX         int16
	gizmoMaxX         int16
	gateMinX          int16
	gateMaxX          int16
	nearTreatX        int16
	visTreatCamX      int16
	visEnemyCamX      int16
	visBallCamX       int16
	nearTreats        [16]uint8
	visTreats         [16]uint8
	visEnemies        [8]uint8
	visBalls          [6]uint8
}

var (
	tenshiGame  chibiTenshiGame
	paprikaBody physics.Body
	director    scene.Director
	gamePal     [chibiten.PaletteColors]chibiten.Color
)

func (g *chibiTenshiGame) clearParticles() {
	for i := range g.particles {
		g.particles[i].life = 0
	}
	g.partIdx = 0
	g.partCount = 0
	g.hasParticles = false
}

func (g *chibiTenshiGame) spawnParticle(x, y int16, vx, vy int8, life, kind uint8) {
	if life == 0 {
		return
	}
	var slot uint8
	if g.partCount < maxParticles {
		slot = g.partCount
		g.partCount++
	} else {
		slot = g.partIdx & (maxParticles - 1)
		g.partIdx++
	}
	p := &g.particles[slot]
	p.x = x
	p.y = y
	p.vx = vx
	p.vy = vy
	p.life = life
	p.kind = kind
	g.hasParticles = true
}

func (g *chibiTenshiGame) addScore(pts uint32) {
	if pts >= maxScore || g.score >= maxScore-pts {
		g.score = maxScore
		return
	}
	g.score += pts
}

func (g *chibiTenshiGame) setForm(f uint8) {
	g.form = f
	if f == formPureCat {
		paprikaBody.HitBox = physics.Box{Left: catHalfW, Right: catHalfW, Top: catTop, Bottom: catBottom}
	} else {
		paprikaBody.HitBox = physics.Box{Left: girlHalfW, Right: girlHalfW, Top: girlTop, Bottom: girlBottom}
	}
}

func (g *chibiTenshiGame) activeStageDesc() *stageDesc {
	return getStageDesc(g.stageIdx)
}

func (g *chibiTenshiGame) activeStageMap() *tilemap.Map {
	return getStageMap(g.stageIdx)
}

// div10u32 computes min(v/10, 65535) without emitting a 68000 32-bit divide instruction.
func div10u32(v uint32) uint16 {
	if v >= maxScore {
		return 65535
	}
	var q uint16
	for v >= 100000 {
		v -= 100000
		q += 10000
	}
	for v >= 10000 {
		v -= 10000
		q += 1000
	}
	for v >= 1000 {
		v -= 1000
		q += 100
	}
	for v >= 100 {
		v -= 100
		q += 10
	}
	for v >= 10 {
		v -= 10
		q++
	}
	return q
}

func abs16(v int16) int16 {
	if v < 0 {
		return -v
	}
	return v
}

// stageHeightPx returns the vertical playfield height in pixels for desc.
func stageHeightPx(desc *stageDesc) int16 {
	if desc != nil && desc.heightTiles > 0 {
		return int16(desc.heightTiles << 3)
	}
	return worldH << 3
}

// mapHeightPx returns the vertical playfield height in pixels for m.
func mapHeightPx(m *tilemap.Map) int16 {
	if m != nil && m.HeightTiles > 0 {
		return int16(m.HeightTiles << 3)
	}
	return worldH << 3
}

// stageAttrAtTile returns the 4-bit collision attribute for 32-row or 48-row
// Chibi Tenshi stage maps (AttrHighFirst == true) without 68000 32-bit multiply.
func stageAttrAtTile(m *tilemap.Map, tx, ty int16) uint8 {
	if m == nil || tx < 0 || ty < 0 || tx >= int16(m.WidthTiles) {
		return tilemap.AttrAir
	}
	var colBase int
	var hTiles int16
	if m.HeightTiles == 48 {
		colBase = (int(tx) << 4) + (int(tx) << 3)
		hTiles = 48
	} else {
		colBase = int(tx) << 4
		hTiles = 32
	}
	if ty >= hTiles {
		return tilemap.AttrAir
	}
	off := colBase + (int(ty) >> 1)
	if off >= len(m.Attr) {
		return tilemap.AttrAir
	}
	b := m.Attr[off]
	if (ty & 1) == 0 {
		return b >> 4
	}
	return b & 0x0F
}

// stageAttrAtPx returns the 4-bit collision attribute at world pixel (wx, wy)
// for 32-row or 48-row Chibi Tenshi stage maps without 68000 32-bit multiply.
func stageAttrAtPx(m *tilemap.Map, wx, wy int16) uint8 {
	if m == nil || wx < 0 || wy < 0 {
		return tilemap.AttrAir
	}
	tx := wx >> 3
	ty := wy >> 3
	if tx >= int16(m.WidthTiles) {
		return tilemap.AttrAir
	}
	var colBase int
	var hTiles int16
	if m.HeightTiles == 48 {
		colBase = (int(tx) << 4) + (int(tx) << 3)
		hTiles = 48
	} else {
		colBase = int(tx) << 4
		hTiles = 32
	}
	if ty >= hTiles {
		return tilemap.AttrAir
	}
	off := colBase + (int(ty) >> 1)
	if off >= len(m.Attr) {
		return tilemap.AttrAir
	}
	b := m.Attr[off]
	if (ty & 1) == 0 {
		return b >> 4
	}
	return b & 0x0F
}

// stageProbeWall reports whether any tile in [topY, botY) at world X wx is AttrSolid
// on a 32-row or 48-row Chibi Tenshi stage map without 68000 32-bit multiply.
func stageProbeWall(m *tilemap.Map, wx, topY, botY int16) bool {
	if m == nil || wx < 0 || topY >= botY {
		return false
	}
	tx := wx >> 3
	if tx >= int16(m.WidthTiles) {
		return false
	}
	var colBase int
	var hTiles int16
	if m.HeightTiles == 48 {
		colBase = (int(tx) << 4) + (int(tx) << 3)
		hTiles = 48
	} else {
		colBase = int(tx) << 4
		hTiles = 32
	}
	ty0 := topY >> 3
	if ty0 < 0 {
		ty0 = 0
	}
	ty1 := (botY - 1) >> 3
	if ty1 < ty0 {
		return false
	}
	if ty1 >= hTiles {
		ty1 = hTiles - 1
	}
	attr := m.Attr
	if colBase+(int(ty1)>>1) >= len(attr) {
		return false
	}
	for ty := ty0; ty <= ty1; ty++ {
		b := attr[colBase+(int(ty)>>1)]
		var a uint8
		if (ty & 1) == 0 {
			a = b >> 4
		} else {
			a = b & 0x0F
		}
		if a == tilemap.AttrSolid {
			return true
		}
	}
	return false
}

// stageProbeFloor scans downward from startY up to startY+maxDist at world X wx
// on a 32-row or 48-row Chibi Tenshi stage map without 68000 32-bit multiply.
func stageProbeFloor(m *tilemap.Map, wx, startY, maxDist int16, includeOneWay bool) (int16, bool) {
	if m == nil || wx < 0 || maxDist < 0 {
		return 0, false
	}
	tx := wx >> 3
	if tx >= int16(m.WidthTiles) {
		return 0, false
	}
	var colBase int
	var hTiles int16
	if m.HeightTiles == 48 {
		colBase = (int(tx) << 4) + (int(tx) << 3)
		hTiles = 48
	} else {
		colBase = int(tx) << 4
		hTiles = 32
	}
	ty0 := startY >> 3
	if ty0 < 0 {
		ty0 = 0
	}
	tyMax := (startY + maxDist) >> 3
	if tyMax < ty0 {
		return 0, false
	}
	if tyMax >= hTiles {
		tyMax = hTiles - 1
	}
	attr := m.Attr
	if colBase+(int(tyMax)>>1) >= len(attr) {
		return 0, false
	}
	for ty := ty0; ty <= tyMax; ty++ {
		b := attr[colBase+(int(ty)>>1)]
		var a uint8
		if (ty & 1) == 0 {
			a = b >> 4
		} else {
			a = b & 0x0F
		}
		if a == tilemap.AttrSolid {
			return ty << 3, true
		}
		if includeOneWay && a == tilemap.AttrOneWay {
			top := ty << 3
			if top >= startY {
				return top, true
			}
		}
	}
	return 0, false
}

// stageProbeCeiling reports whether any tile in [leftX, rightX] at world Y wy is AttrSolid
// on a 32-row or 48-row Chibi Tenshi stage map without 68000 32-bit multiply.
func stageProbeCeiling(m *tilemap.Map, leftX, rightX, wy int16) bool {
	if m == nil || wy < 0 || leftX > rightX {
		return false
	}
	tx0 := leftX >> 3
	if tx0 < 0 {
		tx0 = 0
	}
	tx1 := rightX >> 3
	if tx1 < tx0 {
		return false
	}
	w := int16(m.WidthTiles)
	if tx1 >= w {
		tx1 = w - 1
	}
	if tx1 < tx0 {
		return false
	}
	var colBase, endBase, colStride int
	var hTiles int16
	if m.HeightTiles == 48 {
		colBase = (int(tx0) << 4) + (int(tx0) << 3)
		endBase = (int(tx1) << 4) + (int(tx1) << 3)
		colStride = 24
		hTiles = 48
	} else {
		colBase = int(tx0) << 4
		endBase = int(tx1) << 4
		colStride = 16
		hTiles = 32
	}
	ty := wy >> 3
	if ty >= hTiles {
		return false
	}
	rowOff := int(ty) >> 1
	attr := m.Attr
	if endBase+rowOff >= len(attr) {
		return false
	}
	isEven := (ty & 1) == 0
	for tx := tx0; tx <= tx1; tx++ {
		b := attr[colBase+rowOff]
		var a uint8
		if isEven {
			a = b >> 4
		} else {
			a = b & 0x0F
		}
		if a == tilemap.AttrSolid {
			return true
		}
		colBase += colStride
	}
	return false
}
