# Chibi Tenshi — Master Technical Architecture & Interface Contract

**Status:** LOCKED for Phase 1C Parallel Production & Phase 2 Reduce  
**Package:** `package main` in `examples/chibitenshi/` (offline baker CLIs live in `examples/chibitenshi/tools/<name>/` as separate `package main` binaries so `chibiten check ./examples/chibitenshi` checks only the Mega Drive game package).  
**Mandatory License Header:** Every `.go` file MUST begin with the exact 13-line Apache-2.0 header (`// Copyright 2026 Daniela Petruzalek`).

---

## 1. Strict Hardware Go & Mega Drive Invariants

1. **Zero heap allocations**: Never use `make`, `append`, `new`, or `map` inside `examples/chibitenshi/*.go` (tools under `tools/` run on host only and may use standard Go).
2. **Zero floats in gameplay**: Use `physics.SubShift9` (`1 << 9 = 512`), integer subpixels, or `fixed.Q16_16`.
3. **ROM-resident data**: All tile banks (`const string`), level nametables/attrs (`const string`), biome palettes (`//chibiten:rodata`), spawn tables (`//chibiten:rodata`), dialogue scripts (`//chibiten:rodata`), and `chibitenshiSoundBank` (`const string`) MUST reside in ROM.
4. **No closures, goroutines, or method-value callbacks** in frame loops.
5. **No hot-path 68000 divisions/modulos**: Use shifts/bitmasks (`& 3`, `>> 2`) or small subtraction loops.
6. **60.00 FPS VBlank DMA budget (`< 7.2 KB/frame`)**:
   - Never queue both Paprika DMA and Boss DMA on the exact same frame (`(frame & 1) == 0` -> Paprika eligible; `(frame & 1) == 1` -> Boss eligible; Companion & Backdrop DMA only when `scr.PendingDMABytes() == 0`).
   - Boss arenas lock `camX` (`scroller` pauses column streaming -> `0 B` Plane A DMA during boss battles).
7. **Canonical Boss Arena Floor**: Solid floor sits at **`row 22`** (`y = 176 px`, `footY = 176`), matching Stage 1 meadow height (`6` base rows `22..27`).

---

## 2. Locked Master VRAM Tile Map (`1..1535`, Total Used = `1,334` / `1,536`)

Preserves `examples/chibitenshi/art.go` indices `1..800` verbatim!

| VRAM Range | Count | Owner File | Load Policy | Contents |
| :--- | :---: | :--- | :--- | :--- |
| `0` | 1 | Hardware | Always blank | Transparent tile `tileEmpty` |
| `1..308` | 308 | `art.go` (S1), `art_biome2..5.go` (S2..S5) | **Swapped per stage** (`BeginBulkLoad`) | Stage Plane B Parallax Panorama (`32x20` deduplicated tiles) |
| `309..320` | 12 | `art.go` (S1), `art_biome2..5.go` (S2..S5) | **DMA per stage** (`tileWaterBase`) | Animated `4x3` backdrop (`4` frames in ROM) |
| `321..450` | 130 | `art.go` (S1), `art_biome2..5.go` (S2..S5) | **Swapped per stage** (`BeginBulkLoad`) | Stage Plane A Foreground Tileset (`16x6` ground `321..416`, bridge `417..420`, ledge `421..426`, decorA `427..428`, decorB `429..432`, decorC `433..434`, goal shrine `435..450`) |
| `451..711` | 261 | `art.go` (UNTOUCHED indices) | **Resident at boot** | HUD bar/icons (`451..460`), `tileFontBase` (`461..519`), `tileHudFontBase` (`520..578`), Title Logo (`579..679`), Food/Ball/Star/TransformFX (`680..711`) |
| `712..800` | 89 | `art.go` (UNTOUCHED indices) | **Resident DMA slots** | `tileSlotPaprika = 712` (49), `tileSlotShoyu = 761` (20), `tileSlotSophie = 781` (20) |
| `801..832` | 32 | `art_shared_ext.go` (S1), `art_biome2..5.go` (S2..S5) | **Swapped per stage** (`BeginBulkLoad`) | Biome Extra FG: Cat-Tunnel Ceiling & Paw Arch (`801..812`, 12), Solid Pillar/Wall (`813..828`, 16), Hazard/Thorn/Gear Trim (`829..832`, 4) |
| `833..1024` | 192 | `art_shared_ext.go` | **Resident at boot** | Dialogue 9-slice (`833..840`), Boss HP Bar (`841..846`), Chime HUD/Arrow/Lock (`847..850`), Purr Wave (`851..858`), Projectiles & Chime Pickup (`859..874`), Bounce Cloud (`875..898`), Wind Updraft (`899..916`), Bell Switch (`917..928`), Slumber Gate (`929..940`), Moving Platform (`941..956`), Checkpoint Shrine (`957..988`), Stage Select Badges & 100% Crown (`989..1024`) |
| `1025..1246` | 222 | `art_enemies.go` | **Resident at boot** | ALL 6 Enemies statically loaded: Grumblepuff `1025..1060` (36), Zippy Bee `1061..1087` (27), Snooze-Turret `1088..1114` (27), Shell-Snorer `1115..1162` (48), Prism-Bat `1163..1198` (36), Gear-Hopper `1199..1246` (48) |
| `1247..1302` | 56 | `art_bosses.go` | **Dynamic Boss DMA slot** | `tileSlotBoss = 1247`: King Grumblepuff (30), Captain Ticktock (36), Count Nemu (56) |
| `1303..1334` | 32 | `art_bosses.go` | **Swapped per stage** (`BeginBulkLoad`) | Active Boss FX (`tileBossFXBase = 1303`): King GP (16), Ticktock (16), Count Nemu (32) |
| `1335..1535` | 201 | Reserve | Free headroom | Safety buffer (`201` unused VRAM tiles) |

### Exact Exported Tile Constants (`art_shared_ext.go`, `art_enemies.go`, `art_bosses.go`)
```go
// In art_shared_ext.go:
const (
	tileTunnelBase     uint16 = 801 // 12 tiles (4x3): Cat-tunnel ceiling & paw keystone arch (swapped per stage)
	tilePillarBase     uint16 = 813 // 16 tiles (4x4): Solid wall/pillar masonry (swapped per stage)
	tileHazardBase     uint16 = 829 // 4 tiles (2x2): Hazard thorns / brass gear teeth (swapped per stage)

	tileDlgBoxTL       uint16 = 833 // 833..840: 9-slice border TL, T, TR, L, R, BL, B, BR (Pal 3)
	tileBossBarLeft    uint16 = 841 // 841..846: Boss HP capL, empty, half, full, capR, nameplate cap (Pal 3/2)
	tileHudChimeEmpty  uint16 = 847 // Pal 2 pastel-backed HUD unlit chime
	tileHudChimeLit    uint16 = 848 // Pal 2 pastel-backed HUD lit chime
	tileDlgArrow       uint16 = 849 // Pal 2 blinking dialogue advance caret
	tileUiBadgeCheck   uint16 = 850 // Pal 2 stage-cleared checkmark / lock pip

	tilePurrWave0      uint16 = 851 // 851..854: Pal 2 16x16 Purr Wave frame 0
	tilePurrWave1      uint16 = 855 // 855..858: Pal 2 16x16 Purr Wave frame 1
	tileOrbHostile     uint16 = 859 // 859..862: Pal 2 16x16 hostile Dream-Orb
	tileOrbReflected   uint16 = 863 // 863..866: Pal 2 16x16 Purr-reflected gold Dream-Orb
	tileSleepBubble0   uint16 = 867 // 867..868: Pal 2 8x8 sleep bubble (2f)
	tileMiniProj0      uint16 = 869 // 869..870: Pal 2 8x8 bee stinger / mini gear (2f)
	tileStarChime      uint16 = 871 // 871..874: Pal 2 16x16 Star Chime reward pickup

	tileBounceCloud0   uint16 = 875 // 875..898: Pal 2 32x16 Bounce Cloud x 3f (8 tiles/f)
	tileUpdraft0       uint16 = 899 // 899..916: Pal 2 24x16 Wind Updraft x 3f (6 tiles/f)
	tileBellSwitch0    uint16 = 917 // 917..928: Pal 2 16x16 Bell Switch x 3f (4 tiles/f)
	tileSlumberGate0   uint16 = 929 // 929..940: Pal 2 Slumber Gate (top 2x2, bar0 2x1, bar1 2x1, bot 2x2)
	tileMovePlat0      uint16 = 941 // 941..956: Pal 2 48x16 Moving Platform (left 2x2, mid 2x2, right 2x2, wing 2x2)
	tileCheckpoint0    uint16 = 957 // 957..988: Pal 2 32x32 Checkpoint Lantern Shrine x 2f (16 tiles/f)
	tileStageBadgeBase uint16 = 989 // 989..1008: 5 stage select 16x16 badges (4 tiles each)
	tileCrown100       uint16 = 1009 // 1009..1012: Pal 2 16x16 100% completion crown
)

// In art_enemies.go:
const (
	tileEnemyGrumble   uint16 = 1025 // 24x24 (9 tiles) x 4f = 36 tiles (1025..1060)
	tileEnemyBee       uint16 = 1061 // 24x24 (9 tiles) x 3f = 27 tiles (1061..1087)
	tileEnemyTurret    uint16 = 1088 // 24x24 (9 tiles) x 3f = 27 tiles (1088..1114)
	tileEnemyShell     uint16 = 1115 // 32x24 (12 tiles) x 4f = 48 tiles (1115..1162)
	tileEnemyBat       uint16 = 1163 // 24x24 (9 tiles) x 4f = 36 tiles (1163..1198)
	tileEnemyGear      uint16 = 1199 // 24x32 (12 tiles) x 4f = 48 tiles (1199..1246)
)

// In art_bosses.go:
const (
	tileSlotBoss   uint16 = 1247 // 1247..1302: dynamic 56-tile Boss DMA slot
	tileBossFXBase uint16 = 1303 // 1303..1334: 32-tile swappable active Boss FX
)
```

---

## 3. Canonical Go Type & Function Contracts (`package main`)

### 3.1 Core Game & Stage Contracts (`types.go`, owned by Engine Pod)
```go
const (
	numStages      = 5
	worldH         = 28
	maxTreats      = 36 // Stage 4/5 have 30 stars + 3-4 food bowls = 34 max
	maxBalls       = 10 // Stage 5 has 10 balls
	maxEnemies     = 12
	maxGizmos      = 16
	maxProjs       = 10
	maxParticles   = 16
	trailLen       = 32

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
	enemyNone        uint8 = 0
	enemyGrumblepuff uint8 = 1
	enemyZippyBee    uint8 = 2
	enemySnoozeTurret uint8 = 3
	enemyShellSnorer uint8 = 4
	enemyPrismBat    uint8 = 5
	enemyGearHopper  uint8 = 6

	// Gizmo Kinds
	gizmoNone         uint8 = 0
	gizmoBounceCloud  uint8 = 1
	gizmoWindUpdraft  uint8 = 2
	gizmoBellSwitch   uint8 = 3
	gizmoSlumberGate  uint8 = 4
	gizmoMovingPlat   uint8 = 5
	gizmoCheckpoint   uint8 = 6

	// Boss Kinds
	bossNone          uint8 = 0
	bossKingGrumble   uint8 = 1 // Stage 1 (5 HP, 2 phases)
	bossTicktock      uint8 = 2 // Stage 3 (7 HP, 2 phases)
	bossCountNemu     uint8 = 3 // Stage 5 (10 HP, 3 phases)

	// Projectile Kinds
	projNone        uint8 = 0
	projDreamOrb    uint8 = 1 // Reflectable by Purr Wave -> reflected=true (2 DMG)
	projSleepBubble uint8 = 2
	projPillowBolt  uint8 = 3
	projAlarmOrb    uint8 = 4
	projShockwave   uint8 = 5

	// Cutscene IDs (matches GDD-01)
	cutIntro       uint8 = 0
	cutS1PreBoss   uint8 = 1
	cutS1Clear     uint8 = 2
	cutS2Clear     uint8 = 3
	cutS3PreBoss   uint8 = 4
	cutS3Clear     uint8 = 5
	cutS4Clear     uint8 = 6
	cutS5PreBoss   uint8 = 7
	cutS5Phase3    uint8 = 8
	cutS5Defeat    uint8 = 9
	cutEnding      uint8 = 10
	cutSecret100   uint8 = 11
)

type enemySpawn struct {
	kind       uint8
	x, y       int16
	patrolHalf int16 // +/- px around homeX (0 = default)
}

type gizmoSpawn struct {
	kind      uint8
	id        uint8 // Gate ID / Bell targetID
	mode      uint8 // Bell: 0=perm, 1=timed(300f); MovingPlat: 0=horiz, 1=vert; Updraft: height in tiles
	x, y      int16
	rangePx   int16 // MovingPlat travel range or Updraft pixel height
}

// stageDesc is immutable ROM metadata describing one of the 5 stages.
type stageDesc struct {
	index          uint8  // 0..4
	name           string // Uppercase ASCII <= 24 chars, e.g. "SUNLIT SKY MEADOW"
	chimeName      string // e.g. "MEADOW STAR CHIME"
	songID         uint8  // music.go constant (songStage1..songStage5)
	bossSongID     uint8  // songBoss or songFinalBoss (0 if climax set-piece)
	widthTiles     uint16 // 240, 280, 280, 300, 320
	tilesROM       string // Column-major VDP nametable words (widthTiles * 32 * 2 bytes)
	attrROM        string // Packed 4-bit collision nibbles (widthTiles * 16 bytes, highFirst)
	parallax       tilemap.ParallaxConfig
	spawnX, spawnY int16
	checkpointX    int16
	checkpointY    int16
	hasShoyuReunion  bool
	shoyuX, shoyuY   int16
	hasSophieReunion bool
	sophieX, sophieY int16
	arenaLockCol   uint16 // Column triggering camera lock (widthTiles - 37)
	arenaStartCol  uint16 // Locked camera column (widthTiles - 40)
	bossKind       uint8  // bossNone (for S2/S4 bell climaxes) or bossKingGrumble/bossTicktock/bossCountNemu
	climaxBellsReq uint8  // >0 for S2 (3) and S4 (2) climax bell gauntlets
	chimeX, chimeY int16  // Goal Star Chime reward coordinates
	dispenserX     int16  // Boss/climax arena paper-ball dispenser X (0 = none)
	dispenserY     int16
	starQuota      uint8  // Exact count of isFood==false Star Treats in stage (20,25,25,30,30)
	treatCount     uint8
	treats         [maxTreats]starTreat
	ballCount      uint8
	balls          [maxBalls]paperBall
	enemyCount     uint8
	enemies        [maxEnemies]enemySpawn
	gizmoCount     uint8
	gizmos         [maxGizmos]gizmoSpawn
}
```

### 3.2 Art Pod Exported Contracts
Every art file exports clean ROM banks + pure draw/load helpers:
- **`art.go`** (existing, indices `1..800` preserved):
  - Keeps all existing functions & constants (`artPal0..3`, `bgPanoramaMap`, `artStaticTiles`, `waterAnimData`, `drawCatGirl`, `drawPureCat`, `drawShoyu`, `drawSophie`, `drawFoodBowl`, `drawPaperBall`, `drawStarTreat`, `drawTransformFX`, `drawTitleBanner`, `tickWaterAnim`, `loadChibiTenshiAssets`).
  - Exports `stage1BgTiles`, `stage1FgTiles` helpers or allows `loadBiomeAssets(scr, stageIdx)` to reload Stage 1 directly from `artStaticTiles`!
- **`art_biome2.go`, `art_biome3.go`, `art_biome4.go`, `art_biome5.go`**:
  Each exports (replacing `N` with `2`, `3`, `4`, `5`):
  - `var biomeNPal0 = [16][3]uint8{...}` (exact RGB333 from `GDD-04`)
  - `var biomeNPal3 = [16][3]uint8{...}` (exact RGB333 from `GDD-04`, indices `1, 10, 11, 12` LOCKED!)
  - `var biomeNBgMap = [20][32]uint16{...}` (tile indices `1..308`)
  - `const biomeNBgTiles = "..."` (`<= 308` tiles, 32 bytes/tile)
  - `const biomeNWaterAnim = "..."` (`4 * 12 * 32 = 1536` bytes: 4 frames of `4x3` animated backdrop)
  - `const biomeNFgTiles = "..."` (`130 * 32 = 4160` bytes for VRAM `321..450`)
  - `const biomeNExtraTiles = "..."` (`32 * 32 = 1024` bytes for VRAM `801..832`: Cat-Tunnel `12`, Pillar `16`, Hazard `4`)
- **`art_shared_ext.go`**:
  - `const stage1ExtraTiles = "..."` (`32 * 32` bytes for Stage 1 Cat-Tunnel hedge arch, meadow stone pillar, bramble trim in `801..832`)
  - `const artSharedExtTiles = "..."` (`192 * 32` bytes for VRAM `833..1024`, loaded ONCE at boot by `loadSharedExtAssets(scr *chibiten.Screen)`)
  - Draw helpers: `drawPurrWave`, `drawProjectile`, `drawStarChime`, `drawBounceCloud`, `drawWindUpdraft`, `drawBellSwitch`, `drawSlumberGate`, `drawMovingPlat`, `drawCheckpointShrine`, `drawStageBadge`, `drawCrown100`
- **`art_enemies.go`**:
  - `const artEnemiesTiles = "..."` (`222 * 32` bytes for VRAM `1025..1246`, loaded ONCE at boot by `loadEnemyAssets(scr *chibiten.Screen)`)
  - Draw helper: `drawEnemySprite(scr *chibiten.Screen, kind uint8, x, y int16, frameIdx uint8, flip, prio bool)`
- **`art_bosses.go`**:
  - `func loadBossFXForStage(scr *chibiten.Screen, stageIdx uint8)` (loads active boss FX into `tileBossFXBase = 1303` inside `BeginBulkLoad`)
  - `func resetBossDMA()` (resets cached boss DMA key on stage enter)
  - `func drawBossSprite(scr *chibiten.Screen, bossKind uint8, x, y int16, frameIdx uint8, flip, allowDMA, prio bool)` (streams into `tileSlotBoss = 1247` ONLY when `frameIdx` changes AND `allowDMA` is true)
  - `func drawBossFXSprite(scr *chibiten.Screen, bossKind, fxKind uint8, x, y int16, frameIdx uint8, flip, prio bool)`

### 3.3 Audio Pod Exported Contracts (`music.go` + `soundbank.go`)
```go
// Songs (CSB IDs 0..11 -> Go constants 1..12)
const (
	songNone       uint8 = 0
	songTitle      uint8 = 1  // CSB 0: Tenshi's Cloud
	songStage1     uint8 = 2  // CSB 1: Paprika's Sky Dash (also alias songStage = songStage1)
	songStage      uint8 = 2
	songStageClear uint8 = 3  // CSB 2: Reunited Under the Sky (also alias songVictory = songStageClear)
	songVictory    uint8 = 3
	songCutscene   uint8 = 4  // CSB 3: Whispers of the Sanctuary
	songStage2     uint8 = 5  // CSB 4: Honeycomb Breeze
	songStage3     uint8 = 6  // CSB 5: Lantern Harbor Nocturne
	songStage4     uint8 = 7  // CSB 6: Aurora Prism Dash
	songStage5     uint8 = 8  // CSB 7: Starlit Clocktower Ascent
	songBoss       uint8 = 9  // CSB 8: Grumble & Gears!
	songFinalBoss  uint8 = 10 // CSB 9: Lord of Naptime (Count Nemu)
	songGameOver   uint8 = 11 // CSB 10: Sleepy Cloud Sigh
	songEnding     uint8 = 12 // CSB 11: Five Chimes, Endless Sky
)

// SFX (CSB IDs 0..20 -> Go constants 1..21)
const (
	sfxJump        uint8 = 1
	sfxFlutter     uint8 = 2
	sfxTransform   uint8 = 3
	sfxFood        uint8 = 4
	sfxStar        uint8 = 5
	sfxPaper       uint8 = 6
	sfxReunion     uint8 = 7
	sfxStart       uint8 = 8
	sfxPurrWave    uint8 = 9
	sfxEnemyBonk   uint8 = 10
	sfxEnemyDefeat uint8 = 11
	sfxOrbReflect  uint8 = 12
	sfxPlayerHurt  uint8 = 13
	sfxBounceCloud uint8 = 14
	sfxBellSwitch  uint8 = 15
	sfxGateOpen    uint8 = 16
	sfxCheckpoint  uint8 = 17
	sfxBossHit     uint8 = 18
	sfxBossDefeat  uint8 = 19
	sfxTextBlip    uint8 = 20
	sfxTunnelDeny  uint8 = 21
)
```
Exports: `initAudio()`, `playSong(id uint8)`, `pauseAudio(paused bool)`, `playSFX(id uint8)`, `tickAudio()`, and `const chibitenshiSoundBank = "..."` in `soundbank.go`.

### 3.4 Level Pod Exported Contracts (`levels.go` + `level_stage1..5.go`)
- `levels.go` exports:
  - `func getStageDesc(stageIdx uint8) *stageDesc` (returns pointer to ROM/rodata `stage1Desc..stage5Desc`)
  - `func getStageMap(stageIdx uint8) *tilemap.Map` (returns pointer to `stage1Map..stage5Map` with zero WRAM copy)
- `level_stage1.go`..`level_stage5.go` each export `var stageNDesc stageDesc` and `var stageNMap tilemap.Map` (all tile/attr strings in ROM `const`s!).

---

## 4. Phase 1C Parallel Production Org Chart (`DOP Budget = 50`, Active Peak = `40`)

| Domain Lead | DOP Slice | Single-Writer Target Files | Mandatory QC Gate |
| :--- | :---: | :--- | :--- |
| **1. Lead Art Director** | **12** (1 Lead + 11 Specialists) | `tools/bakeart/*`, `art.go` (audit/polish only), `art_biome2..5.go`, `art_shared_ext.go`, `art_enemies.go`, `art_bosses.go` | **2 Dedicated Pedantic Art QC Reviewers** inspect 4x checker-bg `*_qa.png` contact sheets via `read_file` -> `REJECT/Refine` loop until `APPROVE`! |
| **2. Lead Audio Director** | **10** (1 Lead + 9 Specialists) | `audio/*.cmml`, `tools/bakeaudio/*`, `soundbank.go`, `music.go` | **Audio QA & Mix Specialist** runs `chibiten audio check` on all 12 songs, verifies identical patch tables, merges CSB (`<= 36 KB` ROM), reports proof. |
| **3. Lead Level Designer** | **8** (1 Lead + 7 Specialists) | `tools/bakelevels/*`, `levels.go`, `level_stage1..5.go` | **Level Flow & Reachability Auditor** verifies all 5 stages: jump gaps, 3-tile Cat-Tunnels, row-22 boss arenas, `130/15/40` collectibles, zero overlaps. |
| **4. Lead Gameplay & Engine Architect** | **11** (1 Lead + 10 Specialists) | `types.go`, `save.go`, `player.go`, `enemies.go`, `boss.go`, `gizmos.go`, `render_stage.go`, `render_sprites.go`, `ui_hud.go`, `scenes_story.go`, `story_data.go`, `main.go` | Enforces Strict Hardware Go (zero heap/float/closures, staggered DMA, <=64 SAT, Apache-2.0 headers). |
| **Phase 2: Lead Verification & Hardware QA** | **6** (1 Lead + 5 Specialists, launched in Reduce) | `chibitenshi_test.go`, `docs/chibitenshi/qa/final_*.png`, `build/chibitenshi.md` | Full Reduce merge, stub purge, `go test -race`, `golangci-lint`, `addlicense -check`, `chibiten check -profile`, visual PNG audit of every stage/boss/cutscene, BlastEm 60.00 FPS active-gameplay proof! |
