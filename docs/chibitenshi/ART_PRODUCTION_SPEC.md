# Chibi Tenshi: Art Production Specification & Interface Lock

**Owner:** Lead Art Director  
**Contracts:** `docs/chibitenshi/ARCHITECTURE.md` (Sections 2 & 3.2), `docs/chibitenshi/gdd/04_art_and_audio_direction.md` (Sections 1 to 4)

---

## 1. Non-Negotiable Hardware & Code Rules

1. **Apache-2.0 Header**: Every `.go` file in `examples/chibitenshi/` and `examples/chibitenshi/tools/bakeart/` MUST start with the exact 13-line header (`// Copyright 2026 Daniela Petruzalek`).
2. **Strict Hardware Go (game package `examples/chibitenshi/*.go`)**:
   - Zero heap allocations (`make`, `append`, `new`, `map` forbidden).
   - Zero floating-point math.
   - All tile banks are ROM `const string` (exact 32 bytes per 8x8 4bpp tile).
   - All lookup arrays (`biomeNPal0`, `biomeNPal3`, `biomeNBgMap`) MUST carry `//chibiten:rodata` directly above each `var` declaration so they stay in ROM with zero WRAM cost.
3. **Locked Palettes**:
   - **Palette 1 (`artPal1`)**: Locked verbatim for Paprika.
   - **Palette 2 (`artPal2`)**: Locked verbatim for Companions, Pickups, FX, Gizmos, Enemies, and Bosses.
   - **Palette 3 (`biomeNPal3`)**: Indices `1` (`{0,0,1}`), `10` (`{7,7,7}`), `11` (`{5,6,7}`), and `12` (`{2,4,6}`) are 100% locked across all 5 stages for crisp Window HUD and dialogue contrast.
4. **4bpp Tile Packing Order**:
   - **Plane A / Plane B tilesets & panoramas**: Row-major (`for ty := 0; ty < hTiles; ty++ { for tx := 0; tx < wTiles; tx++ { ... } }`).
   - **Hardware Sprites (`scr.AddSprite(..., w, h, ...)`)**: Column-major WITHIN each individual hardware sprite block (`for tx := 0; tx < w; tx++ { for ty := 0; ty < h; ty++ { ... } }`).
   - Each 8x8 tile is 32 bytes: 8 rows x 4 bytes/row, high nibble = left pixel (`x`), low nibble = right pixel (`x+1`).

---

## 2. Exact Exported Signatures & Byte Lengths

### 2.1 Existing `examples/chibitenshi/art.go` (`1..800`)
- Preserve ALL existing constants, vars, functions, and tile indices `1..800` verbatim.
- Only fix pixel-level defects (stray pixels, transparency holes, baseline jitter) explicitly flagged by the Sprite QC Reviewer after inspecting `docs/chibitenshi/qa/cast_audit.png`.

### 2.2 Biomes `examples/chibitenshi/art_biome2.go` .. `art_biome5.go`
For `N` in `{2, 3, 4, 5}`, export:
```go
//chibiten:rodata
var biomeNPal0 = [16][3]uint8{...} // Exact GDD-04 Pal 0

//chibiten:rodata
var biomeNPal3 = [16][3]uint8{...} // Exact GDD-04 Pal 3 (indices 1, 10, 11, 12 locked)

//chibiten:rodata
var biomeNBgMap = [20][32]uint16{...} // Tile indices 1..<=308; row 19 uses repeatable horizon fill at [19][0]

const biomeNBgTiles = "..."    // <= 308 * 32 bytes (tile 1 at offset 0)
const biomeNWaterAnim = "..."  // Exactly 4 * 12 * 32 = 1536 bytes (4 frames of 4x3 row-major animated strip)
const biomeNFgTiles = "..."    // Exactly 130 * 32 = 4160 bytes for VRAM 321..450
const biomeNExtraTiles = "..." // Exactly 32 * 32 = 1024 bytes for VRAM 801..832
```

**Plane A `biomeNFgTiles` layout (`130` tiles, VRAM `321..450`, row-major per piece):**
- `0..95` (`321..416`, `16x6`): Overhanging top ground surface (row 0) + subterranean strata (rows 1..5), seamless across col `15|0`.
- `96..99` (`417..420`, `2x2`): Bridge (`topL, topR, botL, botR`).
- `100..105` (`421..426`, `3x2`): Elevated one-way ledge (`topL, topMid, topR, botL, botMid, botR`).
- `106..107` (`427..428`, `2x1`): `decorA` (small ground prop).
- `108..111` (`429..432`, `2x2`): `decorB` (medium standing prop).
- `112..113` (`433..434`, `2x1`): `decorC` (repeatable fence/railing).
- `114..129` (`435..450`, `4x4`): Goal Shrine landmark.

**Plane A `biomeNExtraTiles` & `stage1ExtraTiles` layout (`32` tiles, VRAM `801..832`, row-major per piece):**
- `0..11` (`801..812`, `4x3`): `tileTunnelBase` Cat-Tunnel ceiling & low archway with unmistakable carved paw-print keystone cue.
- `12..27` (`813..828`, `4x4`): `tilePillarBase` Solid wall/pillar masonry (left, mid1, mid2, right x top, mid1, mid2, base).
- `28..31` (`829..832`, `2x2`): `tileHazardBase` Biome hazard trim (bramble thorns / gear teeth / crystal spikes / brass gears).

### 2.3 Shared Extended Art `examples/chibitenshi/art_shared_ext.go` (`801..832` S1 + `833..1024`)
- Constants matching `ARCHITECTURE.md` lines 45 to 73 (`tileTunnelBase` through `tileCrown100`).
- `const stage1ExtraTiles = "..."` (`32 * 32 = 1024` bytes, Pal 3 Stage 1 colors).
- `const artSharedExtTiles = "..."` (`192 * 32 = 6144` bytes for VRAM `833..1024`).
  - `833..840` (`8` tiles, Pal 3): Dialogue 9-slice border (`TL, T, TR, L, R, BL, B, BR`; pastel interior `11`, border `12`, dark ink `1`, white inner rim `10`).
  - `841..846` (`6` tiles, Pal 3/2): Boss HP bar (`capL`, `empty`, `half`, `full`, `capR`, `nameplateCap`).
  - `847..848` (`2` tiles, Pal 2): `tileHudChimeEmpty`, `tileHudChimeLit` (non-transparent Window HUD tiles filled with Pal 2 index `5` `{5,6,7}`!).
  - `849` (`1` tile, Pal 2): `tileDlgArrow` (pastel-backed `{5,6,7}` golden advance caret).
  - `850` (`1` tile, Pal 2): `tileUiBadgeCheck` (transparent sprite checkmark / star pip).
  - `851..858` (`8` tiles, Pal 2): Purr Wave `16x16` (`2x2` col-major) x 2 frames.
  - `859..862` (`4` tiles, Pal 2): Hostile Dream-Orb `16x16` (`2x2` col-major).
  - `863..866` (`4` tiles, Pal 2): Purr-Reflected Gold Dream-Orb `16x16` (`2x2` col-major).
  - `867..868` (`2` tiles, Pal 2): Sleep Bubble `8x8` x 2 frames.
  - `869..870` (`2` tiles, Pal 2): Mini Projectile (stinger/mini-gear) `8x8` x 2 frames.
  - `871..874` (`4` tiles, Pal 2): Star Chime pickup `16x16` (`2x2` col-major).
  - `875..898` (`24` tiles, Pal 2): Bounce Cloud `32x16` (`4x2` col-major) x 3 frames (idle, compressed, rebound).
  - `899..916` (`18` tiles, Pal 2): Wind Updraft `24x16` (`3x2` col-major) x 3 frames (tiles vertically).
  - `917..928` (`12` tiles, Pal 2): Bell Switch `16x16` (`2x2` col-major) x 3 frames (idle, swinging, glowing).
  - `929..940` (`12` tiles, Pal 2): Slumber Gate: `top` `2x2` (`929..932`), `bar0` `2x1` (`933..934`), `bar1` `2x1` (`935..936`), `bot` `2x2` (`937..940`).
  - `941..956` (`16` tiles, Pal 2): Moving Platform: `left` `2x2` (`941..944`), `mid` `2x2` (`945..948`), `right` `2x2` (`949..952`), `wing` `2x2` (`953..956`).
  - `957..988` (`32` tiles, Pal 2): Checkpoint Lantern Shrine `32x32` (`4x4` col-major) x 2 frames (unlit, lit).
  - `989..1008` (`20` tiles, Pal 2): 5 Stage Select `16x16` (`2x2` col-major) biome badges (S1..S5).
  - `1009..1012` (`4` tiles, Pal 2): `100%` Completion Crown `16x16` (`2x2` col-major).
  - `1013..1024` (`12` tiles): Zero-filled reserve padding.
- Functions:
  - `func loadSharedExtAssets(scr *chibiten.Screen)` (calls `scr.LoadTilesBulk(tileDlgBoxTL, artSharedExtTiles)`).
  - `func drawPurrWave(scr *chibiten.Screen, x, y int16, frame uint8, flip, prio bool)`
  - `func drawProjectile(scr *chibiten.Screen, kind uint8, x, y int16, frame uint8, reflected, flip, prio bool)`
  - `func drawStarChime(scr *chibiten.Screen, x, y int16, frame uint8, prio bool)`
  - `func drawBounceCloud(scr *chibiten.Screen, x, y int16, state uint8, prio bool)`
  - `func drawWindUpdraft(scr *chibiten.Screen, x, y int16, heightTiles uint8, frame uint8, prio bool)`
  - `func drawBellSwitch(scr *chibiten.Screen, x, y int16, state uint8, prio bool)`
  - `func drawSlumberGate(scr *chibiten.Screen, x, y int16, heightPx int16, unlocked bool, frame uint8, prio bool)`
  - `func drawMovingPlat(scr *chibiten.Screen, x, y int16, frame uint8, prio bool)`
  - `func drawCheckpointShrine(scr *chibiten.Screen, x, y int16, lit bool, prio bool)`
  - `func drawStageBadge(scr *chibiten.Screen, stageIdx uint8, x, y int16, prio bool)`
  - `func drawCrown100(scr *chibiten.Screen, x, y int16, prio bool)`

### 2.4 Enemies `examples/chibitenshi/art_enemies.go` (`1025..1246`, Pal 2)
- Constants matching `ARCHITECTURE.md` lines 76 to 83.
- `const artEnemiesTiles = "..."` (`222 * 32 = 7104` bytes), every frame packed column-major:
  - Grumblepuff: `24x24` (`3x3`) x 4f = 36 tiles (`1025..1060`)
  - Zippy Bee: `24x24` (`3x3`) x 3f = 27 tiles (`1061..1087`)
  - Snooze-Turret: `24x24` (`3x3`) x 3f = 27 tiles (`1088..1114`)
  - Shell-Snorer: `32x24` (`4x3`) x 4f = 48 tiles (`1115..1162`)
  - Prism-Bat: `24x24` (`3x3`) x 4f = 36 tiles (`1163..1198`)
  - Gear-Hopper: `24x32` (`3x4`) x 4f = 48 tiles (`1199..1246`)
- Functions:
  - `func loadEnemyAssets(scr *chibiten.Screen)` (calls `scr.LoadTilesBulk(tileEnemyGrumble, artEnemiesTiles)`).
  - `func drawEnemySprite(scr *chibiten.Screen, kind uint8, x, y int16, frameIdx uint8, flip, prio bool)` (handles `kind` 1..6 directly using `enemyGrumblepuff..enemyGearHopper` or `1..6` values).
  - Note: Do NOT redeclare `enemyGrumblepuff` constants if `types.go` owns them! Wait: during Phase 1C parallel Map, `types.go` is owned by the Engine Pod and may not exist yet! To avoid duplicate constant declarations at merge time while still compiling cleanly once merged, use `const` names prefixed with `artEnemy...` OR literal `1..6` with clear comments matching `types.go` (`1=Grumblepuff, 2=ZippyBee, 3=SnoozeTurret, 4=ShellSnorer, 5=PrismBat, 6=GearHopper`)! Same for `art_bosses.go` (`1=KingGrumble, 2=Ticktock, 3=CountNemu`) and `drawProjectile` (`1=DreamOrb, 2=SleepBubble, 3=PillowBolt, 4=AlarmOrb, 5=Shockwave`)! That guarantees ZERO symbol collisions with `types.go`!

### 2.5 Bosses `examples/chibitenshi/art_bosses.go` (`1247..1334`, Pal 2)
- Constants: `tileSlotBoss uint16 = 1247`, `tileBossFXBase uint16 = 1303`.
- Dynamic DMA banks (multi-sprite piece-sequential, col-major within each piece):
  - King Grumblepuff (`48x40`, 30 tiles/f = 960 B/f, 12f = 11,520 B): `4x4` + `2x4` + `4x1` + `2x1`.
  - Captain Ticktock (`48x48`, 36 tiles/f = 1,152 B/f, 14f = 16,128 B): `4x4` + `2x4` + `4x2` + `2x2`.
  - Count Nemu (`64x56`, 56 tiles/f = 1,792 B/f, 16f = 28,672 B): `4x4` + `4x4` + `4x3` + `4x3`.
- Static Boss FX banks (swapped into `tileBossFXBase = 1303` per stage inside `BeginBulkLoad`):
  - Stage 0 (King Grumblepuff, `16` tiles): shockwave `16x16` x 2f (`0..7`), spark/raindrop `8x8` x 2f (`8..9`), bouncing crown `16x16` x 1f (`10..13`), pad (`14..15`).
  - Stage 2 (Captain Ticktock, `16` tiles): anchor-bell `16x16` x 2f (`0..7`), lantern ember `8x8` x 2f (`8..9`), wind-up key `16x16` x 1f (`10..13`), pad (`14..15`).
  - Stage 4 (Count Nemu, `32` tiles): pillow-bolt `16x16` x 2f (`0..7`), alarm-bell orb `16x16` x 2f (`8..15`), teleport reticle `16x16` x 2f (`16..23`), flying nightcap `16x16` x 2f (`24..31`).
- Functions:
  - `func loadBossFXForStage(scr *chibiten.Screen, stageIdx uint8)`
  - `func resetBossDMA()`
  - `func drawBossSprite(scr *chibiten.Screen, bossKind uint8, x, y int16, frameIdx uint8, flip, allowDMA, prio bool)`
  - `func drawBossFXSprite(scr *chibiten.Screen, bossKind, fxKind uint8, x, y int16, frameIdx uint8, flip, prio bool)`

---

## 3. Mandatory 4x Checkerboard QA Contact Sheet Standard

Every asset file MUST produce a corresponding `docs/chibitenshi/qa/*_qa.png` rendered via `examples/chibitenshi/tools/bakeart/`:
- **Checkerboard Background**: Alternating `#FF00FF` and `#181818` at `4x4` output pixels (= 1 native Mega Drive pixel per checker square) so every 1px stray pixel, 1px interior transparency hole, and outline pixel is unmistakably visible.
- **Scale**: `4x` nearest-neighbor for all sprites, gizmos, UI chrome, and Plane A tilesets; `2x` nearest-neighbor for full `512x160` 2x-wrapped Plane B panoramas.
- **Annotations**: Crisp cell borders, frame index labels (`0`, `1`, ...), bottom baseline ruler ticks (for animation continuity), and vertical seam marker at col `31|0` on wrapped panoramas and col `15|0` on wrapped ground strips.
- **Automated Hygiene Gate**: `bakeart` reports isolated 1px stray pixels, interior 0-index transparency holes (4-connected transparent pockets NOT reachable from the sprite boundary), and per-frame baseline Y values before any sheet is handed to QC Reviewers.
