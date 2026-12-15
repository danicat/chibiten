# Chibi Tenshi — Gameplay & Progression Domain Specification (Domain 3)

This specification defines the contracts, physics tuning, progression rules, and file boundaries for **Domain 3 (Gameplay & Progression)** in `examples/chibitenshi/`.

---

## 1. Owned Files & Single Writer Boundaries

- **Exclusive write ownership**:
  - `examples/chibitenshi/types.go` (Priority 1 — shared contract for all sibling domains)
  - `examples/chibitenshi/player.go`
  - `examples/chibitenshi/player_combat.go`
  - `examples/chibitenshi/player_npc.go`
  - `examples/chibitenshi/enemies.go`
  - `examples/chibitenshi/gizmos.go`
  - `examples/chibitenshi/save.go`
- **Cross-domain staging note**: `docs/chibitenshi/staging/cross_domain_gameplay.md`
- **Off-limits**: `art*.go`, `render_*.go`, `levels*.go`, `level_stage*.go`, `boss*.go`, `story_data.go`, `scenes_story.go`, `ui_hud.go`, `main.go`, `audio/**`, `music.go`, `soundbank.go`.

---

## 2. Shared Data Contract (`types.go` — Priority 1)

All new constants and struct fields match `GLOW_UP_MASTER_SPEC.md` Section 3:

### 2.1 Constants
- **Boss kinds**: add `bossHoneybell uint8 = 4`
- **Speaker IDs**: add `speakerHoneybell uint8 = 7`
- **Boss states**: add `bStateIntroPan uint8 = 7`
- **Gizmo kinds**: add `gizmoStarShrine uint8 = 7`
- **Cutscene IDs** (keep `cutNpcS1Shoyu..cutNpcS5Sophie` contiguous at `12..21`):
  - `cutS2PreBoss uint8 = 22`
  - `cutAwareness uint8 = 23`
- **Player hitbox dimensions** (aligned to the new `48x48` Angel sprite and `40x32` Pure Cat sprite):
  - `girlHalfW = 8`, `girlTop = 24`, `girlBottom = 8`, `girlH = girlTop + girlBottom` (`16x32` hitbox: sleek for `48x48`, taller than `24px` Cat-Tunnels)
  - `catHalfW = 12`, `catTop = 16`, `catBottom = 8`, `catH = catTop + catBottom` (`24x24` hitbox: fits through `24px` Cat-Tunnels)

### 2.2 Struct Extensions
- `stageDesc`:
  - `heightTiles uint16` (`0` defaults to `worldH = 28`; `48` for vertical-scrolling stages)
  - `shrineX, shrineY int16` (`< 0` or `shrineUpgrade == 0` means no Star Shrine)
  - `shrineUpgrade uint8` (upgrade bit unlocked by this stage's Star Shrine / boss)
  - `bossGateCol uint16` (boss approach gate column before `arenaLockCol`)
- `chibiTenshiGame`:
  - `camY int16`, `maxCamY int16`
  - `bossIntroTimer uint8`, `bossGateClosed bool`
  - `portraitSpeaker uint8`, `portraitFrame uint8`
  - `abilityBannerTimer uint8`, `abilityBannerID uint8`
  - `shrineCollected bool`

### 2.3 Multi-Height Stage Collision Helpers (32-row & 48-row, Zero 68K `MULU`)
- Add `stageColBase(m *tilemap.Map, tx int16) (int, int16)`:
  - `m.HeightTiles == 48`: `((int(tx) << 4) + (int(tx) << 3)), 48` (24 bytes/col, shift+add only)
  - `m.HeightTiles == 32` or `0`: `int(tx) << 4, 32` (16 bytes/col)
  - Other even heights: `int(tx) * (int(m.HeightTiles) >> 1), int16(m.HeightTiles)`
- Add `stageHeightPx(desc *stageDesc) int16` and `mapHeightPx(m *tilemap.Map) int16` so pit checks and vertical bounds scale cleanly between 28-tile (`224px`) and 48-tile (`384px`) stages.
- Replace `colBase | (int(ty) >> 1)` with `colBase + (int(ty) >> 1)` in `stageAttrAtTile`, `stageProbeWall`, `stageProbeFloor`, and `stageProbeCeiling` because `colBase` is a multiple of 24 on 48-row maps (bit 3 can overlap).

---

## 3. Dual-Form Parity & Angel Flight (`player.go`, `player_combat.go`)

All velocities use `physics.SubShift9` (`1 px/f = 512`), zero floats:

| Parameter | Angel (Cat-Girl) | Pure Cat |
| :--- | :--- | :--- |
| Walk speed | `1357` (`2.65 px/f`) | `1664` (`3.25 px/f`) |
| Jump velocity | `-2816` (`-5.5 px/f`) | `-3072` (`-6.0 px/f`) |
| Air hover-glide (`BtnA` held falling) | `g.fluttering = true`, cruise `1536` (`3.0 px/f`, `+256` with `upgSeraphWave`), descent `128` (`0.25 px/f`) | Disabled (cannot glide across wide sky gaps) |
| Wind Updraft (`BtnA` held) | `g.fluttering = true`, lift cap `-1792` (`-3.5 px/f`), horizontal cruise `1536` | Mild buoyancy cap `-384` (`-0.75 px/f`), no flight |
| Hitbox | `16x32` (`girlHalfW=8`, `girlTop=24`, `girlBottom=8`) | `24x24` (`catHalfW=12`, `catTop=16`, `catBottom=8`, fits `24px` tunnels) |
| Primary `BtnB` | Halo Boomerang: `104px` base range (`144px` Twin-Spin), `±18` (`4.5 px/f`), flips Shell-Snorers, reflects orbs, rings distant Bells, **collects touched Star Treats from Stage 1** (`upgTwinHalo` adds `28px` magnet pull) | Claw Scratch (`32px`/`40px`), Pounce Lunge dash (`upgPounceLunge`), Paper Ball carry & toss |

---

## 4. 2D Camera (`camX` + `camY`) (`player.go`)

- `clampCameraY(py, worldHPx int16) int16`: centers Paprika at `py - 120`, clamped to `[0, max(worldHPx - chibiten.ScreenHeight, 0)]`.
- `updateCameraY(py, worldHPx int16)`:
  - Vertical deadzone `[84, 152]` in screen space (below the `24px` 3-row top HUD).
  - Smooth follow step: up to `3 px/f` upward (`4 px/f` when grounded), up to `4 px/f` downward so falling players always see platforms below.
  - Clamped strictly to `[0, g.maxCamY]`.
- `resetStage` initializes `g.maxCamY` and snaps `g.camY = clampCameraY(sy, worldHPx)`.

---

## 5. Earned Ability Progression & Optional Companions (`player_npc.go`, `gizmos.go`, `save.go`)

- **No free NPC upgrade handouts**: Remove `grantNpcRelic` calls from `interactWithNpc` in `player_npc.go`. Talking to Shoyu or Sophie rewards companionship heals (`healPlayer(2)` / `healPlayer(maxHP)`) or `giftPaperBallAndStars`.
- **Optional companions (`x < 0`)**:
  - `updateCompanions`: skip Shoyu when `g.shoyu.x < 0`, skip Sophie when `g.sophie.x < 0` (zero facing updates, zero prompts, zero ghost interactions).
  - `placeCompanionsForArena`: only place companions whose `stageDesc` coordinate is `>= 0`; set absent companions to `x = -100`.
  - `cheerCompanions` and `collectTreatItem`: guard particle/heart ticks on `x >= 0`.
- **Star Shrines (`gizmoStarShrine`)**:
  - In `initStageGizmos`: populate any `gizmoStarShrine` from `desc.gizmos`; if `desc.shrineUpgrade != 0 && desc.shrineX > 0` and none was in `desc.gizmos`, append a `gizmoStarShrine` at `(desc.shrineX, desc.shrineY)` with `mode = desc.shrineUpgrade`. Mark `triggered = true` if `(g.save.upgrades & z.mode) != 0`.
  - In `updateGizmos`: touching an untriggered `gizmoStarShrine` calls `g.unlockAbility(z.mode, z.x+12, z.y+8)`.
- **Ability unlock helper (`save.go`)**:
  - `g.unlockAbility(mask uint8, fx, fy int16) bool` grants the upgrade via `g.grantUpgrade(mask)` (persisted to SRAM), sets `g.abilityBannerID = mask` and `g.abilityBannerTimer = 150`, awards `+500` score, spawns sparkle/heart particles, and plays `sfxUpgradeGet` (Reduce hook to switch to `sfxAbilityUnlock` once Domain 2 lands `music.go`).
  - `recordStageClearSave()` continues to unlock each stage's milestone upgrade (`S1: upgStarClaws`, `S2: upgTwinHalo`, `S3: upgPounceLunge`, `S4: upgSeraphWave`) as the boss-clear path.

---

## 6. Strict Hardware Go Compliance

- Zero heap allocations (`make`, `append`, `new`, `map`).
- Zero floating-point math (`float32`/`float64`).
- Zero goroutines or closures in frame loops.
- Zero 68000 `MULU`/`DIVU` instructions in hot loops (shift/add only).
- Package verification: `go test -race ./examples/chibitenshi/...` and `chibiten check -profile -top 10 ./examples/chibitenshi`.
