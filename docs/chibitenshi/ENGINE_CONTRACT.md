# Chibi Tenshi — Internal Engine & Gameplay Contract

**Status:** LOCKED for Engine Pod Waves 1, 2, and 3  
**Package:** `package main` in `examples/chibitenshi/`  
**Mandatory Header:** Every `.go` file MUST start with the exact 13-line Apache-2.0 header (`// Copyright 2026 Daniela Petruzalek`).

---

## 1. Strict Hardware Go Invariants (All Engine Files)

1. **Zero heap allocations**: Never use `make`, `append`, `new`, or `map`.
2. **Zero floats**: No `float32` or `float64` anywhere. Use `physics.SubShift9` (`1 << 9`), integer subpixels, or quarter-pixel ints.
3. **Zero closures / goroutines / method-value callbacks** in frame loops.
4. **Zero hot-path divisions/modulos**: Use shifts (`>> 1`, `>> 2`, `>> 3`), masks (`& 3`, `& 7`, `& 31`), or small subtraction loops.
5. **ROM data**: Mark immutable tables `//chibiten:rodata` or `const string`.
6. **VBlank DMA Stagger**:
   - During boss fights (`g.bossActive`), update Paprika's drawn `(form, act, animIdx)` only on even frames `(g.frame & 1) == 0` (so `drawCatGirl`/`drawPureCat` queues `0` DMA on odd frames).
   - Call `drawBossSprite(..., allowDMA)` with `allowDMA = (g.frame & 1) == 1` (or `true` during bulk/initial frame).
   - Companions and `tickBiomeWaterAnim` only queue DMA when `scr.PendingDMABytes() == 0`.
7. **Canonical Boss Arena Floor**: `arenaFloorY = 176` (`row 22`, `footY = 176`).
8. **Locked Audio Constants (`ARCHITECTURE.md` Section 3.3)**:
   - Songs: `songNone`, `songTitle`, `songStage1` (`songStage`), `songStageClear` (`songVictory`), `songCutscene`, `songStage2`, `songStage3`, `songStage4`, `songStage5`, `songBoss`, `songFinalBoss`, `songGameOver`, `songEnding`.
   - SFX: `sfxJump`, `sfxFlutter`, `sfxTransform`, `sfxFood`, `sfxStar`, `sfxPaper`, `sfxReunion`, `sfxStart`, `sfxPurrWave`, `sfxEnemyBonk`, `sfxEnemyDefeat`, `sfxOrbReflect`, `sfxPlayerHurt`, `sfxBounceCloud`, `sfxBellSwitch`, `sfxGateOpen`, `sfxCheckpoint`, `sfxBossHit`, `sfxBossDefeat`, `sfxTextBlip`, `sfxTunnelDeny`.
9. **Locked Art Symbols (`ARCHITECTURE.md` Section 2 & 3.2)**:
   - From `art.go`: `artPal0..3`, `bgPanoramaMap`, `artStaticTiles`, `waterAnimData`, `drawCatGirl`, `drawPureCat`, `drawShoyu`, `drawSophie`, `drawFoodBowl`, `drawPaperBall`, `drawStarTreat`, `drawTransformFX`, `drawTitleBanner`, `loadChibiTenshiAssets`, `actIdle..actWoah`, `compIdle`, `compWalk0`, `compHappy`, `catGirlW/H`, `pureCatW/H`, `companionW/H`, `tileWaterBase`, `tileMeadowBase`, `tileHudBarTop`, `tileHudBarBot`, `tileHeart`, `tileHudHeart`, `tileHudStar`, `tileSparkle0/1`, `tileFeather0/1`, `tileFontBase`, `tileHudFontBase`, `tileBushBase`, `tileFlowersBase`, `tileFenceBase`.
   - From `art_biome2..5.go`: `biomeNPal0`, `biomeNPal3`, `biomeNBgMap`, `biomeNBgTiles`, `biomeNWaterAnim`, `biomeNFgTiles`, `biomeNExtraTiles` (`N` = `2..5`).
   - From `art_shared_ext.go`: `stage1ExtraTiles`, `loadSharedExtAssets(scr *chibiten.Screen)`, plus exact VRAM tile constants `tileTunnelBase`, `tilePillarBase`, `tileHazardBase`, `tileDlgBoxTL` (`833..840`), `tileBossBarLeft` (`841..846`), `tileHudChimeEmpty`, `tileHudChimeLit`, `tileDlgArrow`, `tileUiBadgeCheck`, `tilePurrWave0`, `tilePurrWave1`, `tileOrbHostile`, `tileOrbReflected`, `tileSleepBubble0`, `tileMiniProj0`, `tileStarChime`, `tileBounceCloud0`, `tileUpdraft0`, `tileBellSwitch0`, `tileSlumberGate0`, `tileMovePlat0`, `tileCheckpoint0`, `tileStageBadgeBase`, `tileCrown100`.
   - From `art_enemies.go`: `loadEnemyAssets(scr *chibiten.Screen)`, `drawEnemySprite(scr *chibiten.Screen, kind uint8, x, y int16, frameIdx uint8, flip, prio bool)`.
   - From `art_bosses.go`: `loadBossFXForStage(scr *chibiten.Screen, stageIdx uint8)`, `resetBossDMA()`, `drawBossSprite(scr *chibiten.Screen, bossKind uint8, x, y int16, frameIdx uint8, flip, allowDMA, prio bool)`, `drawBossFXSprite(scr *chibiten.Screen, bossKind, fxKind uint8, x, y int16, frameIdx uint8, flip, prio bool)`.
   - **Important**: Render shared ext sprites (`PurrWave`, `Projectile`, `StarChime`, `BounceCloud`, `WindUpdraft`, `BellSwitch`, `SlumberGate`, `MovingPlat`, `Checkpoint`, `StageBadge`, `Crown100`) directly via `scr.AddSprite` using the locked VRAM tile constants in `render_sprites.go` / `ui_hud.go` so there is zero risk of helper parameter mismatch.
10. **Locked Level Symbols (`ARCHITECTURE.md` Section 3.4)**:
    - `getStageDesc(stageIdx uint8) *stageDesc`
    - `getStageMap(stageIdx uint8) *tilemap.Map`

---

## 2. Canonical Data Structures (`types.go`)

```go
const (
	numStages      = 5
	worldH         = 28
	maxTreats      = 36
	maxBalls       = 10
	maxEnemies     = 12
	maxGizmos      = 16
	maxProjs       = 10
	maxParticles   = 16
	trailLen       = 32

	transformFrames = 24
	maxHP           = 4
	startLives      = 3
	maxLives        = 9
	arenaFloorY     = 176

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
	eStateStunned   uint8 = 4
	eStateFlipped   uint8 = 5

	// Gizmo Kinds
	gizmoNone        uint8 = 0
	gizmoBounceCloud uint8 = 1
	gizmoWindUpdraft uint8 = 2
	gizmoBellSwitch  uint8 = 3
	gizmoSlumberGate uint8 = 4
	gizmoMovingPlat  uint8 = 5
	gizmoCheckpoint  uint8 = 6

	// Boss Kinds
	bossNone        uint8 = 0
	bossKingGrumble uint8 = 1
	bossTicktock    uint8 = 2
	bossCountNemu   uint8 = 3

	// Boss States
	bStateIdle       uint8 = 0
	bStateTelegraph  uint8 = 1
	bStateActive     uint8 = 2
	bStateRecover    uint8 = 3
	bStateTransition uint8 = 4
	bStateStunned    uint8 = 5
	bStateDefeat     uint8 = 6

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

	// Speaker IDs
	speakerNarrator    uint8 = 0
	speakerPaprika     uint8 = 1
	speakerShoyu       uint8 = 2
	speakerSophie      uint8 = 3
	speakerGrumblepuff uint8 = 4
	speakerTicktock    uint8 = 5
	speakerNemu        uint8 = 6

	// Save flags
	saveFlagGameCleared uint8 = 0x01
	saveFlagCrown100    uint8 = 0x02
	saveFlagAllReunited uint8 = 0x04
)
```

### Structs in `types.go`

```go
type starTreat struct {
	x, y      int16
	isFood    bool
	collected bool
	isDrop    bool // true for enemy-dropped Star Treats (do not exceed stageQuota)
}

type paperBall struct {
	x, y     int16
	vx, vy   int16 // 1/4 px fixed-point velocity
	carried  bool
	cooldown uint8
	armed    bool
	bounces  uint8
	consumed bool // true if consumed/inactive (e.g. boss arena refill slot)
}

type companion struct {
	x, y      int16
	homeX     int16
	reunited  bool
	left      bool
	walking   bool
	walkHold  uint8
	heartTick uint8
	cheerTick uint8 // boss hit cheer hop timer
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
	index            uint8
	name             string
	chimeName        string
	songID           uint8
	bossSongID       uint8
	widthTiles       uint16
	tilesROM         string
	attrROM          string
	parallax         tilemap.ParallaxConfig
	spawnX, spawnY   int16
	checkpointX      int16
	checkpointY      int16
	hasShoyuReunion  bool
	shoyuX, shoyuY   int16
	hasSophieReunion bool
	sophieX, sophieY int16
	arenaLockCol     uint16
	arenaStartCol    uint16
	bossKind         uint8
	climaxBellsReq   uint8
	chimeX, chimeY   int16
	dispenserX       int16
	dispenserY       int16
	starQuota        uint8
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
}

type gizmo struct {
	kind       uint8
	id         uint8
	mode       uint8
	active     bool
	triggered  bool
	x, y       int16
	homeX      int16
	homeY      int16
	rangePx    int16
	dx, dy     int16 // per-frame delta for MovingPlat carrying
	timer      uint16
	animTick   uint8
	gateOffset uint8 // 0..48 for SlumberGate
	dir        int8  // +1 / -1 patrol direction
}

type projectile struct {
	kind        uint8
	active      bool
	reflectable bool
	reflected   bool
	x, y        int16
	vx, vy      int16 // 1/4 px/f velocity
	life        uint16
	bounces     uint8
	orbitAngle  uint8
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
	timer        uint16
	facingLeft   bool
	shieldUp     bool
	beamActive   bool
	beamWarn     bool
	windDir      int8 // -1 left, +1 right, 0 off (Count Nemu Mega-Yawn)
	x, y         int16
	vx, vy       int16 // 1/4 px/f
	homeX, homeY int16
	targetX      int16
	targetY      int16
	reticleX     int16
	reticleTimer uint8
	nightcapX    int16
	nightcapY    int16
	nightcapVX   int16
	nightcapVY   int16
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
	cutID        uint8
	nextMode     uint8
	boxIdx       uint8
	boxCount     uint8
	charIdx      uint16 // printed character count across line1+line2+line3
	totalChars   uint16
	typeDelay    uint8
	waitAdvance  bool
	debounce     uint8
	lockIn       uint8 // 15f lock-in for cutS5Phase3
	hopTimer     uint8 // 12f speaker hop emote
	boxDrawn     bool
	restorePlane bool // true on frame right after in-stage banter closes
	drawnChars   uint16
	prevBoxIdx   uint8
}

type saveData struct {
	unlockedStage   uint8
	clearedMask     uint8
	flags           uint8
	lastPlayedStage uint8
	bestTreats      [numStages]uint8
	bestScoreDiv10  uint16
}
```

### `chibiTenshiGame` Fields (`types.go`)
All Engine files share these exact fields on `chibiTenshiGame`:
- Lifecycle & Mode: `started bool`, `assets bool`, `drawMode uint8`, `loadedStage uint8`, `frame uint16`, `modeTimer uint16`, `stageIdx uint8` (`0..4`), `nextStageIdx uint8`
- Title / Menus: `titleCursor uint8`, `titleConfirmErase bool`, `titleEraseCursor uint8`, `stageSelectCursor uint8`, `pauseCursor uint8`, `gameOverCursor uint8`, `titleForm uint8`, `creditsScroll uint16`, `creditsDone bool`
- Player State: `form uint8`, `trotTick uint16`, `facingLeft bool`, `moving bool`, `fluttering bool`, `paused bool`, `pauseShown bool`, `transformTimer uint8`, `blockedSwapTimer uint8`, `hitstop uint8`, `purrTimer uint8`, `catBatTimer uint8`, `happyTimer uint8`, `woahTimer uint8`, `coyoteTimer uint8`, `jumpBufTimer uint8`, `hurtLockTimer uint8`, `invulnTimer uint8`, `deathTimer uint8`, `carriedBall int8`, `safeX int16`, `safeY int16`, `onMovingPlat bool`, `camX int16`
- Health / Lives / Score / Progress: `hp uint8`, `lives uint8`, `score uint32`, `stageStars uint8`, `lifeStarCounter uint8`, `enemyDefeatCount uint8`, `reunitedCnt uint8`, `checkpointReached bool`, `checkpointX int16`, `checkpointY int16`, `arenaLocked bool`, `arenaSealX int16`, `bossActive bool`, `bossBanterPending uint8`, `climaxBellsRung uint8`, `chimeSpawned bool`, `chimeCollected bool`, `chimeX int16`, `chimeY int16`, `chimeTimer uint8`, `dispenserTimer uint16`, `dispenserTelegraph uint8`, `clearHeartBonus uint16`, `clearStarBonus uint16`, `stageClearedAllStars bool`
- Paprika DMA stagger cache: `paprikaDrawForm uint8`, `paprikaDrawAct uint8`, `paprikaDrawIdx uint8`
- HUD Dirty Cache: `hudHP uint8`, `hudLives uint8`, `hudStars uint8`, `hudQuota uint8`, `hudForm uint8`, `hudStage uint8`, `hudBossMode bool`, `hudBossHP uint8`, `hudPauseCursor uint8`
- Pools & Subsystems: `save saveData`, `scroller tilemap.Scroller`, `treatCount uint8`, `treats [maxTreats]starTreat`, `ballCount uint8`, `balls [maxBalls]paperBall`, `enemies [maxEnemies]enemy`, `gizmos [maxGizmos]gizmo`, `projs [maxProjs]projectile`, `boss bossState`, `cutscene cutsceneState`, `shoyu companion`, `sophie companion`, `trailX [trailLen]int16`, `trailY [trailLen]int16`, `trailHd uint8`, `particles [maxParticles]particle`, `partIdx uint8`, `font ui.Font`, `hudFont ui.Font`

---

## 3. Cross-File Function Contracts

### `types.go`
- `func (g *chibiTenshiGame) spawnParticle(x, y int16, vx, vy int8, life, kind uint8)`
- `func (g *chibiTenshiGame) addScore(pts uint32)`
- `func (g *chibiTenshiGame) setForm(f uint8)`
- `func (g *chibiTenshiGame) activeStageDesc() *stageDesc`
- `func (g *chibiTenshiGame) activeStageMap() *tilemap.Map`
- `func div10u32(v uint32) uint16` (zero-div subtraction/shift helper)

### `save.go`
- `func (g *chibiTenshiGame) initSaveDefaults()`
- `func (g *chibiTenshiGame) loadSave()`
- `func (g *chibiTenshiGame) flushSave()`
- `func (g *chibiTenshiGame) eraseSave()`
- `func (g *chibiTenshiGame) hasExistingSave() bool`
- `func (g *chibiTenshiGame) totalBestStars() uint16`
- `func (g *chibiTenshiGame) recordStageClearSave()`
- `func (g *chibiTenshiGame) recordCheckpointSave()`
- `func (g *chibiTenshiGame) recordPauseSave()`

### `story_data.go`
- `func getCutsceneHeader(cutID uint8) string`
- `func getCutsceneBoxCount(cutID uint8) uint8`
- `func getCutsceneBox(cutID, boxIdx uint8) cutsceneBox`
- `func getSpeakerName(spk uint8) string`
- `func isBossBanterCutscene(cutID uint8) bool`
- `func getCutsceneBiome(cutID uint8) uint8`
- `func getCreditsLineCount() uint8`
- `func getCreditsLine(idx uint8) string`

### `player.go`
- `func (g *chibiTenshiGame) resetStage(stageIdx uint8, useCheckpoint bool)`
- `func (g *chibiTenshiGame) updatePlay()`
- `func (g *chibiTenshiGame) updateParticles()`
- `func (g *chibiTenshiGame) damagePlayer(fromX int16)`
- `func (g *chibiTenshiGame) collectStarTreat(isDrop bool)`
- `func (g *chibiTenshiGame) dropBall(x, y, vx, vy int16, cooldown uint8, armed bool)`

### `enemies.go`
- `func (g *chibiTenshiGame) initStageEnemies(desc *stageDesc)`
- `func (g *chibiTenshiGame) updateEnemies(m *tilemap.Map)`
- `func (g *chibiTenshiGame) hitEnemyWithBall(b *paperBall) bool`
- `func (g *chibiTenshiGame) hitEnemyWithCatBat(cx, cy int16, facingLeft bool)`
- `func (g *chibiTenshiGame) applyPurrWaveToEnemiesAndProjs(cx, cy int16)`
- `func (g *chibiTenshiGame) spawnProjectile(kind uint8, x, y, vx, vy int16, reflectable bool)`
- `func (g *chibiTenshiGame) updateProjectiles(m *tilemap.Map)`

### `boss.go`
- `func (g *chibiTenshiGame) initStageBoss(desc *stageDesc)`
- `func (g *chibiTenshiGame) triggerArenaLock(desc *stageDesc)`
- `func (g *chibiTenshiGame) startBossFightAfterBanter()`
- `func (g *chibiTenshiGame) updateBossAndClimax(m *tilemap.Map, desc *stageDesc)`
- `func (g *chibiTenshiGame) damageBoss(dmg uint8, fromX int16, fromBall bool) bool`
- `func (g *chibiTenshiGame) hitBossWithBall(b *paperBall) bool`
- `func (g *chibiTenshiGame) onClimaxBellRung(desc *stageDesc)`
- `func (g *chibiTenshiGame) spawnStarChime(x, y int16)`

### `gizmos.go`
- `func (g *chibiTenshiGame) initStageGizmos(desc *stageDesc)`
- `func (g *chibiTenshiGame) updateGizmos(m *tilemap.Map, desc *stageDesc)`
- `func (g *chibiTenshiGame) ringBellAt(cx, cy, radius int16) bool`
- `func (g *chibiTenshiGame) resolveSlumberGatesForPlayer()`
- `func (g *chibiTenshiGame) ballHitsClosedGate(b *paperBall) bool`
- `func (g *chibiTenshiGame) isPlayerInUpdraft() bool`
- `func (g *chibiTenshiGame) activateNemuPhase3Updrafts(arenaLeft int16)`

### `render_stage.go`
- `func (g *chibiTenshiGame) loadStageAssets(scr *chibiten.Screen, stageIdx uint8)`
- `func (g *chibiTenshiGame) buildBiomeSky(scr *chibiten.Screen, stageIdx uint8)`
- `func (g *chibiTenshiGame) tickBiomeWaterAnim(scr *chibiten.Screen, stageIdx uint8)`
- `func buildMeadowStage(scr *chibiten.Screen, topY uint8)`

### `render_sprites.go`
- `func drawPaprika(scr *chibiten.Screen, form uint8, cx, footY int16, act, animIdx uint8, flip, carrying bool)`
- `func (g *chibiTenshiGame) paprikaAnim() (uint8, uint8)`
- `func (g *chibiTenshiGame) drawCompanion(scr *chibiten.Screen, c *companion, isShoyu bool)`
- `func (g *chibiTenshiGame) drawParticles(scr *chibiten.Screen)`
- `func (g *chibiTenshiGame) drawPlaySprites(scr *chibiten.Screen, streamed bool)`

### `ui_hud.go`
- `func (g *chibiTenshiGame) setupPlayWindow(scr *chibiten.Screen)`
- `func (g *chibiTenshiGame) drawHUDStatic(scr *chibiten.Screen)`
- `func (g *chibiTenshiGame) drawHUD(scr *chibiten.Screen)`
- `func (g *chibiTenshiGame) updatePauseMenu()`
- `func (g *chibiTenshiGame) enterStageSelect(scr *chibiten.Screen)`
- `func (g *chibiTenshiGame) updateStageSelect()`
- `func (g *chibiTenshiGame) drawStageSelect(scr *chibiten.Screen)`

### `scenes_story.go`
- `func (g *chibiTenshiGame) startCutscene(cutID, nextMode uint8)`
- `func (g *chibiTenshiGame) startBossBanter(cutID uint8)`
- `func (g *chibiTenshiGame) updateBossBanter() bool`
- `func (g *chibiTenshiGame) drawBossBanterOverlay(scr *chibiten.Screen)`
- `func (g *chibiTenshiGame) enterCutscene(scr *chibiten.Screen)`
- `func (g *chibiTenshiGame) updateCutscene()`
- `func (g *chibiTenshiGame) drawCutscene(scr *chibiten.Screen)`
- `func (g *chibiTenshiGame) enterStageClear(scr *chibiten.Screen)`
- `func (g *chibiTenshiGame) updateStageClear()`
- `func (g *chibiTenshiGame) drawStageClear(scr *chibiten.Screen)`
- `func (g *chibiTenshiGame) enterGameOver(scr *chibiten.Screen)`
- `func (g *chibiTenshiGame) updateGameOver()`
- `func (g *chibiTenshiGame) drawGameOver(scr *chibiten.Screen)`
- `func (g *chibiTenshiGame) enterEnding(scr *chibiten.Screen)`
- `func (g *chibiTenshiGame) updateEnding()`
- `func (g *chibiTenshiGame) drawEnding(scr *chibiten.Screen)`
- `func (g *chibiTenshiGame) enterCredits(scr *chibiten.Screen)`
- `func (g *chibiTenshiGame) updateCredits()`
- `func (g *chibiTenshiGame) drawCredits(scr *chibiten.Screen)`

### `main.go`
- `func (g *chibiTenshiGame) centerText(scr *chibiten.Screen, plane chibiten.Plane, y uint8, s string)`
- `func (g *chibiTenshiGame) centerHudText(scr *chibiten.Screen, plane chibiten.Plane, y uint8, s string)`
- `func (g *chibiTenshiGame) Update() error`
- `func (g *chibiTenshiGame) Draw(scr *chibiten.Screen)`
- `func (g *chibiTenshiGame) Layout(w, h int) (int, int)`
- `func main()`
