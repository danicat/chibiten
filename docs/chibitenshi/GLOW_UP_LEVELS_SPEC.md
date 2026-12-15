# Chibi Tenshi — Domain 4 Level Design & 2D Scrolling Specification

This specification governs Domain 4 (`tools/bakelevels/**`, `levels.go`, `level_stage1..5.go`, `render_stage.go`, `render_sprites.go`) for the Chibi Tenshi Mega Drive glow-up.

---

## 1. Stage Coordinate System & Hardware Budgets

- **Map Height**: `mapHeightTiles = 48` (`worldH = 48`, `384 px` tall, `maxCamY = 160 px`).
- **HUD Guardrail**: Playable world Y starts at `y >= 24` (world row `3`). Top 3 screen rows (`0..2`) are docked to the VDP Window plane.
- **Canonical Stage Dimensions & Collectibles**:

| Stage | Name | Width (tiles) | Height (tiles) | Boss | Companions | Star Shrine Upgrade | Stars / Food / Balls |
| :--- | :--- | :---: | :---: | :--- | :--- | :--- | :---: |
| 1 | `SUNLIT SKY MEADOW` | `240` | `48` | `bossKingGrumble` | Shoyu only (`SophieX = -1`) | `upgStarClaws` | `20 / 2 / 6` |
| 2 | `HONEYCOMB WINDMILLS` | `260` | `48` | `bossHoneybell` | Solo (`ShoyuX = -1, SophieX = -1`) | `upgTwinHalo` | `25 / 3 / 8` |
| 3 | `LANTERN CLOUD HARBOR` | `280` | `48` | `bossTicktock` | Sophie only (`ShoyuX = -1`) | `upgPounceLunge` | `25 / 3 / 8` |
| 4 | `CRYSTAL AURORA CAVERNS` | `280` | `48` | `bossNone` (2 Choir Bells) | Solo (`ShoyuX = -1, SophieX = -1`) | `upgSeraphWave` | `30 / 3 / 8` |
| 5 | `STARLIT CLOCKTOWER` | `300` | `48` | `bossCountNemu` | Shoyu & Sophie | None (`ShrineX = -1`) | `30 / 4 / 10` |

- **Arena & Boss Gate Geometry**:
  - `ArenaStartCol = WidthTiles - 40` (320 px wide arena)
  - `ArenaLockCol = WidthTiles - 37`
  - `BossGateCol = WidthTiles - 42` (visual frontal-priority Boss Gate arch in the telegraphed approach hallway `[WidthTiles-52 .. WidthTiles-41]`)
  - **Arena Floor**: Continuous solid ground at **world row `42`** (`y = 336`, solid rows `42..47`), clear headroom `rows 32..41`. When `camY = maxCamY = 160`, world `y = 336` sits at exact screen `y = 176` (screen row 22).

---

## 2. `tools/bakelevels` Upgrades (`builder.go`, `main.go`, `validate.go`)

### 2.1 Vertical Expansion (`mapHeightTiles = 48`)
- Set `mapHeightTiles = 48` and `worldH = 48` in `builder.go`.
- `TilesROM` size = `WidthTiles * 48 * 2` (`WidthTiles * 96` bytes, column-major big-endian `uint16`).
- `AttrROM` size = `WidthTiles * 24` bytes (column-major packed 4-bit nibbles, `AttrHighFirst: true`).
- `emitStageGo` emits `HeightTiles: 48` on `stageNMap`, and emits new `stageDesc` fields:
  - `heightTiles: 48`
  - `shrineX`, `shrineY`, `shrineUpgrade`
  - `bossGateCol`
- Allow `"bossHoneybell"` in `validBossConsts` and `"upgStarClaws"`, `"upgTwinHalo"`, `"upgPounceLunge"`, `"upgSeraphWave"`, `""`/`"0"` in `validUpgradeConsts`.

### 2.2 Frontal Priority Plane Props (`vdpWordPrio`)
- Add `vdpWordPrio(tileID uint16) uint16`:
  ```go
  func vdpWordPrio(tileID uint16) uint16 {
      if tileID == tileEmpty {
          return 0
      }
      return 0x8000 | 0x6000 | (tileID & 0x07FF)
  }
  ```
- Extend `PropPlacement` with `Prio bool` and `Height int` (optional, default `4` for arches/pillars):
  - Existing kinds (`"flowers"`, `"bush"`, `"fence"`, `"shrine"`) respect `Prio: true` by stamping with `vdpWordPrio` instead of `vdpWord` (strictly `AttrAir`, never overwriting solid/one-way/hazard cells).
  - Add frontal architectural kinds (always `AttrAir`, stamped with `vdpWordPrio` when `Prio: true` or by default for `"fg_*"`):
    - `"fg_pillar"`: `2` cols wide × `Height` rows tall (default 6) using `tilePillarBase`, standing on `GroundRow` (`GroundRow-Height .. GroundRow-1`).
    - `"fg_arch"`: `Span` cols wide (default 4) × `Height` rows tall (default 5) — 1-col left pillar, 1-col right pillar (`tilePillarBase`), and 1-row overhead lintel (`tileTunnelBase`) across the top, all `vdpWordPrio` + `AttrAir`. Used for scenic arches and the Boss Gate at `BossGateCol`!
    - `"fg_beam"`: `Span` cols wide × `1` row overhead hanging beam (`tileTunnelBase + 8 + (dx&3)`) at `GroundRow - Height` (e.g. hanging harbor lanterns / clocktower trusses), `vdpWordPrio` + `AttrAir`.

### 2.3 Validation Rules (`validate.go`)
- Update `canonicalStageWidths = [5]int{240, 260, 280, 280, 300}`.
- Update ROM byte checks: `len(TilesROM) == WidthTiles * 96`, `len(AttrROM) == WidthTiles * 24`.
- Update Arena floor check to rows `42..47` and entry clearance check to rows `39..41`.
- Validate `BossGateCol == WidthTiles - 42`.
- Validate `ParallaxBands` count is in `[5, 7]` (and `<= maxParallaxBands = 8`), covering rows `0..28` contiguously with zero gaps or overlaps.
- **Optional Companions**: Skip companion checks when `x < 0` (meaning companion is absent in this stage). Enforce exact Master Spec presence:
  - Stage 1: Shoyu present, Sophie absent (`SophieX < 0`)
  - Stage 2: Both absent
  - Stage 3: Shoyu absent, Sophie present
  - Stage 4: Both absent
  - Stage 5: Both present
- **Optional Star Shrine**: When `ShrineX >= 0`, check HUD guardrail (`ShrineY >= 24`), bounds, before arena, walkable floor at `ShrineY`, and no solid/hazard clipping in `[ShrineX-12..ShrineX+11] x [ShrineY-24..ShrineY-1]`.
- Update `validateJumpGaps` and `validateReachability` to scan full `worldH = 48` rows (`r := 4; r < worldH; r++`).
- Add a unit test file `tools/bakelevels/validate_test.go` verifying all 5 stages build and pass `ValidateStage` with 0 errors, plus verifying `vdpWordPrio` bit `0x8000` is present in every stage's `TilesROM`.

---

## 3. 2D Plane A Scroller & Multi-Band Parallax (`render_stage.go`)

### 3.1 68K-Safe 2D Plane A Scroller on `PlaneSize64x32`
- Zero extra VRAM, zero heap allocations, zero 68000 `MULU.W` instructions.
- Package-level state in `render_stage.go`:
  - `plane2DColBuf [32]uint16`
  - `plane2DRowBuf [64]uint16`
  - `plane2DCol0, plane2DCol1 int16` (currently loaded world column range)
  - `plane2DRow0, plane2DRow1 int16` (currently loaded world row range)
  - `plane2DValid bool`
- Fast ROM tile read for `HeightTiles == 48`:
  - `off := ((int(wc) << 5) + (int(wc) << 4) + int(wr)) << 1` (`(wc*48 + wr)*2`).
  - Fallback to `m.TileAt(wc, wr)` if `m.HeightTiles != 48`.
- `resetPlayScroller2D(scr *chibiten.Screen, m *tilemap.Map, desc *stageDesc)`:
  - Sets `g.maxCamY = m.WorldHeightPx() - chibiten.ScreenHeight` (`160`).
  - Clamps `g.camY` to `[0, g.maxCamY]`.
  - Resets `g.scroller` with `maxCamX = m.WorldWidthPx() - chibiten.ScreenWidth`, `scrollYA = g.camY`, `scrollYB = clampScrollYB(g.camY)`, `desc.parallax`.
  - Computes initial window `[col0..col1] x [row0..row1]` (`col0 = max((camX>>3)-2, 0)`, `col1 = min((camX>>3)+42, w-1)`, `row0 = max((camY>>3)+2, 0)`, `row1 = min((camY>>3)+28, h-1)`).
  - Synchronously streams all columns in `[col0..col1]` across `[row0..row1]` using wrapped `MapVLine`.
- `syncPlayScroller2D(scr *chibiten.Screen, m *tilemap.Map) bool`:
  - Updates `g.scroller.SetCamX(g.camX)`, `g.scroller.ScrollYA = g.camY`, `g.scroller.ScrollYB = clampScrollYB(g.camY)`.
  - Calls `g.scroller.Sync(scr, nil, g.frame)` to update `SetScroll(PlaneA, -camX, camY)`, `SetScroll(PlaneB, planeBX, ScrollYB)`, and all Plane B HScroll parallax strips.
  - If `m == nil`, returns `false` (frozen during dialogue).
  - If `!plane2DValid` or jump `abs16(wantCol0-plane2DCol0) > 4 || abs16(wantRow0-plane2DRow0) > 4`, performs bulk reload via `BeginBulkLoad`/`EndBulkLoad`.
  - Otherwise streams up to 2 incoming columns (`MapVLine`, wrapped at `32`) and up to 2 incoming rows (`MapHLine`, wrapped at `64`), returning `true` if any tiles were written.

### 3.2 Plane B Vertical Parallax & Clean Animated Water
- `clampScrollYB(camY int16) int16`: returns `min(camY>>2, 32)` (`0..32` px = `0..4` tiles).
- `buildBiomeSky`: fills all **32 rows** (`0..31`) of Plane B:
  - Rows `0..19`: 32x20 biome panorama (`pano[y][x&31]`).
  - Rows `20..22`: horizon extension (`pano[19][x&31]`).
  - Rows `23..31`: 9 rows of staggered `4x3` animated water (`tileWaterBase + wy + wx`).
- At max `ScrollYB = 32` (`4` tiles), screen row `27` displays Plane B row `31` — **zero wrap into row 0**, zero water bleed into terrain, and full 4-frame `QueueTileDMA` water animation!

---

## 4. Vertical Camera & Frontal Depth Sprites (`render_sprites.go`)

- **Vertical Camera Offset**: Subtract `camY := g.camY` from every world sprite's Y coordinate (`sy = wy - camY + shakeY`), and cull off-screen vertical sprites (`uint16(sy+h) >= uint16(chibiten.ScreenHeight+h)`).
- **Frontal Priority Depth**:
  - Add `sprAttrPal2 = 0x4000` and `sprAttrPal3 = 0x6000` (priority bit 15 = `0`).
  - All normal world gameplay sprites (Paprika, companions, enemies, boss, boss FX, projectiles, gizmos, treats, food bowls, paper balls, chime, particles, transform FX, claw slash, halo, seraph wave) render with `prio = false` so they pass **behind** frontal Plane A `vdpWordPrio` props while remaining **in front of** regular Plane A terrain (`prio = false`) and Plane B sky!
  - Interaction prompts (`tileNpcPrompt0`), hearts/UI icons above dialogue, and title/menu overlays remain `prio = true` (`sprAttrPal2Prio` / `sprAttrPal3Prio`).
- **Optional Companions**: In `drawCompanions` and `drawPlaySpritesDialog`, skip Shoyu when `g.shoyu.x < 0` and skip Sophie when `g.sophie.x < 0`.
- **Stage 2 Boss (`bossHoneybell`)**: Support `bossHoneybell` (`halfW = 24, height = 48`) in `drawBossAndFX` and `drawPlaySpritesDialog`.
- **Star Shrine Beacon**: When `desc.shrineX >= 0` and `(g.save.upgrades & desc.shrineUpgrade) == 0`, render a subtle bobbing star-sparkle sprite at `(desc.shrineX - camX, desc.shrineY - 28 - camY + shakeY)` (`prio = false`) to highlight the hidden Star Shrine.
