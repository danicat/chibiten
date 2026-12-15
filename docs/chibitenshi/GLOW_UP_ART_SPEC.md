# Chibi Tenshi — Domain 1 Art & Sprite Specification

This specification defines the art direction, VRAM layout, multi-sprite piece tables, DMA offsets, and runtime drawing APIs owned by **Domain 1 (Art & Sprite Direction)**. All Domain 1 Specialists must follow these contracts verbatim.

---

## 1. Unified 1992 Sega Mega Drive Anime Art Direction (#1, #7)

Target visual craft: **1992 Sega Mega Drive anime action-platformer** (*Magical Taruruto-kun*, *Monster World IV*):

1. **Outlines**: 1px dark selective outlines (`Sel-Out`). Never wrap bright highlights (white wings, gold halo, snow-white fur, cream clouds) in thick pure-black (`cInk = 1`). All baked sprites must pass `bakeart.AuditSpriteV2` with `MaxBlackExtPct <= 35%`, `InteriorHoleCount == 0`, `StrayPixelCount == 0`, and `ExtBlackDoubleCount == 0`.
2. **Shading**: Crisp 2-step cel shading (base + shadow + focused specular highlight). Avoid noisy 1px checkerboard dithering on characters.
3. **Expressive Anime Eyes**: Preserve crisp `2x2`+ anime eyes with bright sclera catchlights across all characters (Paprika emerald `{8, 9}`, Shoyu golden-amber `{6, 7}`, Sophie seafoam-emerald `{12, 13}`, Bosses gold/amber `{6, 7}`).
4. **Foreground vs. Background Contrast**: Keep Plane B panoramas (Pal 0) calm, airy, and lower contrast so Plane A foreground terrain (Pal 3) and active sprites (Pal 1 & Pal 2) pop at a glance.
5. **Solid & Frontal-Priority Tile Hygiene**: Every solid collision tile and frontal-priority decorative tile (arches, pillars, foliage, hanging lanterns) must have non-zero pixels and zero unintended interior transparency holes.
6. **Palette 3 HUD Lock**: Every biome's `Pal3` must pass `bakeart.VerifyPal3HUDLock` (`1={0,0,1}`, `10={7,7,7}`, `11={5,6,7}`, `12={2,4,6}`).

---

## 2. Exact VRAM Allocation Table (Peak: 1,393 / 1,536 tiles)

| VRAM Tile Range | Count | Constant / Owner | Usage |
| :--- | ---: | :--- | :--- |
| `0` | 1 | `tileEmpty` (`art.go`) | Transparent |
| `1..308` | 308 | Active Biome Plane B | Deduplicated `32x20` panorama (Pal 0) |
| `309..320` | 12 | `tileWaterBase` (`art.go`) | `4x3` animated water / wind-mist / aurora / gears (4f DMA, Pal 0) |
| `321..450` | 130 | Active Biome Plane A | Terrain (`321..416`), bridge (`417..420`), ledge (`421..426`), flowers (`427..428`), bush (`429..432`), fence (`433..434`), shrine (`435..450`) (Pal 3) |
| `451..711` | 261 | `art.go` | HUD bar, hearts, stars, sparkles, feathers, fonts, food bowl, paper ball, star treat, transform sparkle |
| `712..755` | 44 | `art_shared_ext.go` | `artCombatV2Tiles` (claw slash, halo spin, seraph wave, NPC prompt, HUD relic icons) |
| `761..780` | 20 | `tileSlotShoyu` (`art.go`) | Dynamic `40x32` Shoyu DMA slot (Pal 2) |
| `781..800` | 20 | `tileSlotSophie` (`art.go`) | Dynamic `40x32` Sophie DMA slot (Pal 2) |
| `801..832` | 32 | Swappable Extra Plane A | `tileTunnelBase` (`801..812`), `tilePillarBase` (`813..828`), `tileHazardBase` (`829..832`) (Pal 3) |
| `833..1012` | 180 | `art_shared_ext.go` | JRPG 9-slice dialogue frame (`833..840`), boss bar (`841..846`), chimes, arrow (`849`), VFX, gizmos, badges, crown |
| `1025..1246` | 222 | `art_enemies.go` | 6 resident enemies (Pal 2) |
| `1247..1302` | 56 | `tileSlotBoss` (`art_bosses.go`) | Dynamic Boss DMA slot (King Grumblepuff 30t, **Queen Honeybell 36t**, Captain Ticktock 36t, Count Nemu 56t, Pal 2) |
| `1303..1334` | 32 | `tileBossFXBase` (`art_bosses.go`) | Swappable stage Boss FX (King GP 16t, **Queen Honeybell 16t**, Ticktock 16t, Count Nemu 32t, Pal 2) |
| `1336..1377` | 42 | `tileSlotPaprika` (`art.go`) | Dynamic Paprika DMA slot: **`48x48` Cat-Girl = 36 tiles** (`1,152 B/f`) or `56x48` Pure Cat = 42 tiles (`1,344 B/f`, Pal 1) |
| **`1378..1393`** | **16** | **`tileSlotPortrait` (`art_portraits.go`)** | **NEW: Dynamic `32x32` (`4x4`) JRPG dialogue portrait DMA slot (`512 B/f`, Pal 1 for Paprika, Pal 2 for all others)** |

Total active peak VRAM = **`1,393` tiles** (`<= 1,536` budget, **143 tiles headroom**). Shrinking Cat-Girl from `64x64` (64 tiles) to `48x48` (36 tiles) frees 22 tiles inside the old `1336..1399` range (after accounting for 42-tile Pure Cat), cleanly housing the 16-tile `tileSlotPortrait` at `1378..1393` with 6 tiles to spare.

---

## 3. Paprika Angel `48x48` Scale & Horizontal Flying Poses (#2, #3)

### 3.1 Multi-Sprite Piece Layout (`bakeart/tiles.go`)
Add `PiecesCatGirl48x48`:
```go
PiecesCatGirl48x48 = []SpritePiece{
	{X: 0, Y: 0, WTiles: 4, HTiles: 4},  // 16 tiles (base+0)
	{X: 32, Y: 0, WTiles: 2, HTiles: 4}, // 8 tiles  (base+16)
	{X: 0, Y: 32, WTiles: 4, HTiles: 2}, // 8 tiles  (base+24)
	{X: 32, Y: 32, WTiles: 2, HTiles: 2},// 4 tiles  (base+32)
}
```
- Dimensions in `art.go`: `catGirlW, catGirlH = 48, 48` (36 tiles = `1,152 B/frame`).
- Target standing height inside `48x48`: `~44..46 px` tall, harmonizing with Pure Cat (`~34 px` tall inside `56x48`) and Shoyu/Sophie (`~29..31 px` tall inside `40x32`).
- DMA offset table in `art_draw.go`:
  ```go
  //chibiten:rodata
  var catGirlDMAOff = [8]uint16{0, 1152, 2304, 3456, 4608, 5760, 6912, 8064}
  ```
- SAT emission in `art_draw.go` (`emitPaprikaSAT` for Cat-Girl):
  - `!flip`: `(x, y, 4x4, base)`, `(x+32, y, 2x4, base+16)`, `(x, y+32, 4x2, base+24)`, `(x+32, y+32, 2x2, base+32)`
  - `flip`: `(x+16, y, 4x4, base)`, `(x, y, 2x4, base+16)`, `(x+16, y+32, 4x2, base+24)`, `(x, y+32, 2x2, base+32)`

### 3.2 Horizontal / Arched Flying Poses (`paprika/girl/jump.png`)
Re-author `examples/chibitenshi/assets/sprites/paprika/girl/jump.png` (`4x2` = 8 frames, facing RIGHT, reference: `examples/chibitenshi/assets/paprika_character_sheet.png`):
- **F0..F1**: Dynamic upward launch & rising apex (torso leaning forward ~30°, knees tucked, wings lifting).
- **F2..F3**: Smooth horizontal glide transition (body arched horizontally forward, legs tucked back, ribbon & sky-blue tunic streaming).
- **F4..F7**: 4-frame **horizontal/arched flutter-glide loop** (body horizontal/angled ~50–65° forward, legs playfully tucked back, angel wings cycling up -> mid -> down -> recovery, head/face locked to a single sub-pixel anchor so there is 0px head jitter). Paprika is **never** standing upright while flying or gliding!

---

## 4. Shoyu & Sophie Consistency (#14)

- Harmonize `examples/chibitenshi/assets/sprites/companions/shoyu.png` and `sophie.png` (`4x2` = 8 frames each: `0..1` idle/blink, `2..5` 4-frame walk, `6..7` happy) and their `bake_cast` downsampling + retouches.
- Canvas: `40x32` (20 tiles = `640 B/frame`, `Pal2Universal`).
- Enforce matching kitten proportions (`~29..31 px` tall), 1px sel-out outlines, 2-step cel shading, and bright `2x2`+ anime eyes (Shoyu golden `{6,7}`, Sophie emerald `{12,13}`) matching Paprika Pure Cat.

---

## 5. JRPG Character Portraits (`art_portraits.go` + `art_draw.go`, #8)

### 5.1 Baker & ROM Bank (`examples/chibitenshi/tools/bake_portraits/` -> `examples/chibitenshi/art_portraits.go`)
- Exports:
  - `const tileSlotPortrait uint16 = 1378 // 1378..1393: dynamic 16-tile (32x32) JRPG portrait DMA slot`
  - 7 ROM string constants (each `2 frames × 16 tiles × 32 B = 1,024 bytes`, column-major `4x4` sprite encoding, total `7,168 bytes`):
    - `portraitPaprikaFrames` (Pal 1 `Pal1Paprika`)
    - `portraitShoyuFrames` (Pal 2 `Pal2Universal`)
    - `portraitSophieFrames` (Pal 2 `Pal2Universal`)
    - `portraitGrumblepuffFrames` (Pal 2 `Pal2Universal`)
    - `portraitTicktockFrames` (Pal 2 `Pal2Universal`)
    - `portraitNemuFrames` (Pal 2 `Pal2Universal`)
    - `portraitHoneybellFrames` (Pal 2 `Pal2Universal`)
- Frame 0 = neutral / mouth closed; Frame 1 = talking / expressive mouth open (synced to dialogue typewriter).
- Every portrait frame is `32x32` with an expressive bust/headshot, crisp anime eyes, and passes `AuditSpriteV2` + round-trip `DecodeSpriteColMajor`.

### 5.2 Runtime API (`examples/chibitenshi/art_draw.go`)
```go
//chibiten:rodata
var portraitDMAOff = [2]uint16{0, 512}

func resetPortraitDMA()

// drawDialoguePortrait streams speakerID's 32x32 (4x4) portrait into tileSlotPortrait
// only when speaker or talk-frame changes, then emits 1 priority-high HW sprite at (x, y).
// speakerID 0 (Narrator) draws nothing.
func drawDialoguePortrait(scr *chibiten.Screen, speakerID uint8, talking bool, x, y int16, frame uint8)
```
- Palette selection: `speakerPaprika` (`1`) uses Palette `1`; speakers `2..7` use Palette `2`.
- Talking cadence: when `talking` is true, `pFrame = (frame >> 3) & 1`; otherwise `pFrame = 0`.

---

## 6. Stage 2 Boss: Queen Honeybell (`bossHoneybell = 4`, #11)

### 6.1 Boss Sprite Bank (`examples/chibitenshi/tools/bake_bosses/` -> `examples/chibitenshi/art_bosses.go`)
- **Size**: `48x48` (`6x6 = 36` tiles = `1,152 B/frame`), `bakeart.PiecesBossTick48x48` layout, `Pal2Universal`, facing RIGHT.
- **Frames**: 12 frames (`13,824 bytes` total) stored in `const queenHoneybellFrames`:
  - `F0..F1`: Royal Hover Idle (golden honeycomb crown, amber/gold bee-queen tunic & stripes, fluttering translucent ice/cyan wings)
  - `F2..F3`: Wind-Updraft Hover (wide wing downstroke creating updraft gust)
  - `F4..F5`: Honeycomb Shield Telegraph & Guard (glowing golden hexagonal barrier raised)
  - `F6..F7`: Nectar-Wave / Stinger Swoop Telegraph & Dive
  - `F8..F9`: Stunned / Shield Broken (dizzy eyes, tilted crown)
  - `F10..F11`: Defeat / Cheerful Royal Bow (humble bow, rosy cheeks)
- **FX Bank**: `const bossFXHoneybell` (`16 tiles = 512 bytes`, loaded into `tileBossFXBase` on `stageIdx == 1`):
  - `fxKind 0` (tiles `0..7`): `16x16 x 2f` Golden Honeycomb Hex / Nectar Wave
  - `fxKind 1` (tiles `8..9`): `8x8 x 2f` Amber Nectar Drop / Pollen Spark
  - `fxKind 2` (tiles `10..13`): `16x16 x 1f` Royal Honeybell Crown / Wind Swirl
  - Tiles `14..15`: zero padding (2 tiles)

### 6.2 Runtime Wiring (`examples/chibitenshi/art_draw.go`)
- `honeybellDMAOff = [12]uint16{0, 1152, 2304, 3456, 4608, 5760, 6912, 8064, 9216, 10368, 11520, 12672}`
- `loadBossFXForStage` `case 1`: load `bossFXHoneybell` into `tileBossFXBase` and `seedBossVRAM(scr, bossHoneybell, 0)`
- `seedBossVRAMForStage` `case 1`: `seedBossVRAM(scr, bossHoneybell, 0)`
- `seedBossVRAM` `case bossHoneybell`: `idx := bossWrapMod12(frameIdx)`, `key := uint16(0x0400) | uint16(idx)`, DMA `36` tiles
- `drawBossSprite` `case bossHoneybell`: `48x48` 4-sprite layout (matches `bossTicktock`)
- `drawBossFXSprite` `case bossHoneybell`: shares the 16-tile FX layout with `bossKingGrumble` and `bossTicktock`

---

## 7. Biome Tileset & Shared UI Harmonization (#7, #8, #18)

1. **`bake_shared_ext` (`art_shared_ext.go`)**:
   - Upgrade `tileDlgBoxTL..BR` (`833..840`) to a crisp beveled 16-bit JRPG ornamental border and `tileDlgArrow` (`849`) to a clean animated advance chevron.
   - Audit `stage1ExtraTiles` (`tileTunnelBase`, `tilePillarBase`, `tileHazardBase`) for crisp sel-out and zero unintended interior transparency holes on solid/frontal tiles.
2. **`bake_biome2..5` (`art_biome2..5.go`)**:
   - Harmonize Plane B (Pal 0) sky/parallax contrast vs. Plane A (Pal 3) foreground terrain and props across all 4 biomes so Stages 1–5 feel like one cohesive 1992 Sega Mega Drive game.
   - Enforce `VerifyPal3HUDLock`, `<= 308` unique Plane B tiles, and zero unintended transparency holes on every solid and frontal-priority tile (`tileTunnelBase`, `tilePillarBase`, `tileMeadowBase`, `tileBridgeBase`, `tileLedgeBase`, `tileBushBase`, `tileShrineBase`).
3. **`bake_enemies` (`art_enemies.go`)**:
   - Audit and harmonize all 6 enemies (22 frames, 222 tiles) for consistent 1px sel-out outlines, 2-step cel shading, and crisp anime eyes.

---

## 8. Strict Hardware Go & Verification Checklist

- Every generated `art*.go` file must begin with `bakeart.ApacheHeader` and `// Code generated ...; DO NOT EDIT.`.
- Zero `make`, `append`, `map`, floats, closures, or goroutines in `art_draw.go`.
- All DMA offset tables in `art_draw.go` must carry `//chibiten:rodata`.
- Every Specialist must run its package-scoped baker + `go test ./examples/chibitenshi/tools/<pkg>/...` and return terminal output as proof.
