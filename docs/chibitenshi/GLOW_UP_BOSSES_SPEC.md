# Chibi Tenshi — Domain 5 Boss & Encounter Design Specification

This specification governs Domain 5 (`boss.go`, `boss_grumblepuff.go`, `boss_honeybell.go`, `boss_ticktock.go`, `boss_nemu.go`). It resolves Playtest Issues **#10** (dramatic boss transition), **#11** (new Stage 2 Boss Queen Honeybell + non-repetitive 3-pattern boss overhaul), and **#13-bosses** (no forced companion sidelines).

---

## 1. Strict Hardware Go & Console Budget Rules

Every Specialist in Domain 5 MUST follow these hard rules:
- **Zero heap allocations**: Never use `make`, `append`, `map`, or `new`.
- **Zero floating-point math**: Use integer pixel / quarter-pixel (`stepQuarterPx`) math and `//chibiten:rodata` lookup tables (`bossSwoopArc64`, `sine16`, `bobTable`).
- **Zero `DIVU.W` / 32-bit multiply in hot loops**: Use bit shifts (`<<`, `>>`) and `moveToward16` / `clampBossX` / `aimQuarterVel11`.
- **Zero closures or goroutines**.
- **Single Writer boundary**: Edit ONLY your assigned `.go` file. Do not edit `types.go`, `player*.go`, `levels*.go`, `render_*.go`, `art*.go`, `story_data.go`, `music.go`, or `*_test.go`.

---

## 2. Dynamic Arena Floor & Vertical-Scroll Compatibility

Stages are expanding from `28` tiles (`224 px`) to `48` tiles (`384 px`, `maxCamY = 160 px`). Never hardcode `arenaFloorY = 176` or absolute Y values like `52`, `72`, `96`, `112`, `136`, or `-64` in boss AI.

`boss.go` provides two shared helpers:
```go
// bossFloorY derives the world-space arena floor Y from stageDesc.
func bossFloorY(desc *stageDesc) int16 {
	if desc == nil {
		return arenaFloorY
	}
	if desc.chimeY > 0 {
		return desc.chimeY + 24
	}
	if desc.spawnY > 0 {
		return desc.spawnY + 8
	}
	return arenaFloorY
}

// bossArenaCamY computes the target vertical camera offset that frames floorY at screen Y=176.
func (g *chibiTenshiGame) bossArenaCamY(floorY int16) int16 {
	target := floorY - 176
	if target < 0 {
		return 0
	}
	if target > g.maxCamY {
		return g.maxCamY
	}
	return target
}
```
All boss hover altitudes, dive apexes, beam Y bounds, projectile spawn heights, and off-screen teleport heights MUST be computed relative to `floorY := bossFloorY(desc)`:
- Low hover: `floorY - 40`
- Mid hover: `floorY - 64`
- High hover: `floorY - 80` (Honeybell orbit: `floorY - 88`)
- Apex hover: `floorY - 104`
- High dive start: `floorY - 124`
- Off-screen top (teleport/entrance): `floorY - 240`

---

## 3. Dramatic Boss Approach & Transition Sequence (`bStateIntroPan`) (#10)

Eliminate the 1-frame camera snap when crossing `desc.arenaLockCol`:

1. **`triggerArenaLock(desc)` in `boss.go`**:
   - Sets `g.arenaLocked = true`, `g.arenaSealX = int16(desc.arenaStartCol) << 3`.
   - Does **NOT** snap `g.camX` or `g.camY` on boss stages.
   - Clears all projectiles (`g.clearAllProjectiles()`), zeros `paprikaBody.VX = 0`, `g.lungeTimer = 0`, stops stage BGM (`playSong(songNone)`), and plays `playSFX(sfxBossWarning)`.
   - Sets `g.bossGateClosed = true`, `g.bossIntroTimer = 90`, `g.boss.shakeTimer = 12`, `g.bossActive = true`, `g.boss.active = true`, `g.boss.state = bStateIntroPan`, `g.boss.timer = 90`, `g.boss.invuln = 0`.
   - Positions the boss at its entrance start point:
     - `bossKingGrumble`: `(arenaSealX + 224, floorY - 180)`
     - `bossHoneybell`: `(arenaSealX + 356, floorY - 120)`
     - `bossTicktock`: `(arenaSealX + 224, floorY - 180)`
     - `bossCountNemu`: `(arenaSealX + 224, floorY - 140)`
   - **No Forced Companion Sidelines (#13)**: Calls `g.placePresentCompanionsForArena(g.arenaSealX, floorY)` (a local helper in `boss.go` that only moves `g.shoyu` if `g.shoyu.x >= 0` and only moves `g.sophie` if `g.sophie.x >= 0`). Never teleports absent companions (`x < 0`) into the arena!
2. **`updateBossIntroPan(desc)` in `boss.go`**:
   - Runs at the top of `updateBossAndClimax` whenever `g.boss.state == bStateIntroPan`.
   - Smoothly pans `g.camX = moveToward16(g.camX, g.arenaSealX, 2)` and `g.camY = moveToward16(g.camY, g.bossArenaCamY(floorY), 2)`.
   - Animates each boss's dramatic entrance during the 90-frame pan:
     - **King Grumblepuff**: descends at `4 px/f` to `floorY`, lands with `shakeTimer = 6`, `playSFX(sfxEnemyBonk)`, and dust sparkles.
     - **Queen Honeybell**: swoops in from right (`x` toward `arenaSealX + 224` at `3 px/f`, `y` toward `floorY - 84` with gentle `sine16` weave) trailing golden sparkles.
     - **Captain Ticktock**: drops at `4 px/f` to `floorY`, lands with `shakeTimer = 8`, `playSFX(sfxBellSwitch)`, and raises `b.shieldUp = true`.
     - **Count Nemu**: descends gently at `2 px/f` to `floorY - 64` while emitting swirling `partSparkle` / `partFeather` particles.
   - Decrements `g.bossIntroTimer` and `b.timer`.
   - Once `g.bossIntroTimer == 0 && g.camX == g.arenaSealX && g.camY == targetCamY`:
     - Sets `b.state = bStateIdle`, `b.active = false` (so contact damage cannot trigger during dialogue).
     - Launches the stage's JRPG pre-boss banter:
       - `bossKingGrumble` -> `cutS1PreBoss`
       - `bossHoneybell` -> `cutS2PreBoss`
       - `bossTicktock` -> `cutS3PreBoss`
       - `bossCountNemu` -> `cutS5PreBoss`
   - `startBossFightAfterBanter()` then plays `desc.bossSongID` and sets `b.active = true`, `b.state = bStateTelegraph`, `b.timer = 30`.
3. **Safe Companion Cheering (#13)**:
   - `g.cheerPresentCompanions()` in `boss.go` replaces direct `g.cheerCompanions()` calls in `damageBoss` and `onClimaxBellRung`: only sets `cheerTick`/`heartTick` and spawns `partHeart` for `g.shoyu` when `g.shoyu.x >= 0`, and for `g.sophie` when `g.sophie.x >= 0`.

---

## 4. Shared Boss Constants & Hooks in `boss.go`

- Extend `bossHurtFrame` from `[4]uint8` to `[5]uint8`:
  ```go
  const (
      honeybellFrameHover0  uint8 = 0
      honeybellFrameGuard0  uint8 = 4
      honeybellFrameGust0   uint8 = 6
      honeybellFrameDive0   uint8 = 8
      honeybellFrameHurt    uint8 = 10
      honeybellFrameDizzy0  uint8 = 11
      honeybellFrameDefeat  uint8 = 13
  )

  //chibiten:rodata
  var bossHurtFrame = [5]uint8{
      bossNone:        0,
      bossKingGrumble: grumbleFrameHurt,
      bossTicktock:    ticktockFrameHurt,
      bossCountNemu:   nemuFrameHurt,
      bossHoneybell:   honeybellFrameHurt,
  }
  ```
- `bossCanBeHit()` MUST exclude `bStateIntroPan` in addition to `bStateIdle`, `bStateTransition`, `bStateDefeat`, and `g.boss.y <= floorY - 220` (use `g.boss.y > floorY - 220` or `g.boss.state != bStateIntroPan` rather than `g.boss.y > 0` so negative/high-altitude check works with vertical scroll!).
- `bossHitBox()` and `bossCenter()` handle `bossHoneybell`:
  - `bossHitBox()`: `x-18, y-44, x+18, y-4`
  - `bossCenter()`: `x, y-24`
- **Honeycomb Shield (`honeybellShieldBlocks`)**:
  - When `g.boss.kind == bossHoneybell && g.boss.shieldUp`:
    - `hitBossWithBall` and `hitBossWithClaw` are deflected (`playSFX(sfxEnemyBonk)` + sparkle).
    - `hitBossWithHalo` and `hitBossWithSeraph` **shatter** `g.boss.shieldUp = false` (`playSFX(sfxOrbReflect)` + dual sparkles) and proceed to deal damage!
    - Reflected orb (`damageBoss(dmg, true)`) shatters `g.boss.shieldUp = false` and stuns Queen Honeybell (`bStateStunned`, `timer = 60`).
- `initStageBoss(desc)` initializes `g.bossGateClosed = false`, `g.bossIntroTimer = 0`, and handles `bossHoneybell` (`maxHP = 7`, `hp = 7`, `phase = 1`, `x = arenaLeft + 224`, `y = floorY - 84`, `facingLeft = true`, `shieldUp = true`).
- `updateBossAndClimax` dispatches `bossHoneybell` -> `g.updateQueenHoneybell(desc, px, py)` and uses `floorY := bossFloorY(desc)` for Ticktock's Lantern-Beam hazard check (`floorY - 20` to `floorY - 4`) and `updateFlyingNightcap(floorY)`.
- `damageBoss` handles `bossHoneybell` defeat (`2500` score, `timer = 90`) and Phase 2 transition (`phase == 1 && hp <= 3` -> `phase = 2`, `bStateTransition`, `timer = 48`, `invuln = 60`, `shakeTimer = 6`, `shieldUp = false`, `windDir = 0`, `reticleTimer = 0`).
- `damageBoss` also adds `bossKingGrumble` reflected-orb stun (`fromReflectedOrb` -> `bStateStunned`, `timer = 54`) and `bossKingGrumble` Phase 2 threshold `hp <= 3` (with `maxHP = 6`).

---

## 5. Individual Boss Encounter Designs (#11)

### 5.1 Stage 1 — King Grumblepuff (`boss_grumblepuff.go`, 6 HP, 2 Phases)
Cycles cleanly through **3 distinct attacks** (`attackIdx = 0 -> 1 -> 2 -> 0`):
- **Pattern 0 — Storm-Cloud Bounce**: Telegraphed crouch (`24f`), high leaping arc (`vx = ±7`, `vy = -22` P1; 2 chained hops `vx = ±10`, `vy = -24` P2) with landing shake and dust sparkles. *Counterplay*: Pure Cat sprints under the arc and scratches on landing.
- **Pattern 1 — Thunder-Puff Shockwave Roll**: Telegraphed puff-up (`28f`) with crackle sparkles, then rolls low along `floorY` (`vx = ±10` P1, `±13` P2), bouncing off arena walls once; in Phase 2 emits a floor `projShockwave` on wall bounce. *Counterplay*: Angel Form flutters overhead and tosses Halo Boomerang down.
- **Pattern 2 — Nectar-Storm Orb Volley**: Telegraphed inhale (`30f`), fires reflectable `projDreamOrb` at `floorY - 20` (Phase 2 adds a second high orb at `floorY - 48`). Reflecting an orb triggers `bStateStunned` (`54f`) with dizzy stars! *Counterplay*: Angel Form Halo reflects orb -> swap to Pure Cat for Claw punish.
- Supports `bStateStunned` recovery with `partStunStar` particles.

### 5.2 Stage 2 (NEW) — Queen Honeybell (`boss_honeybell.go`, 7 HP, 2 Phases)
Cycles cleanly through **3 distinct aerial windmill patterns** (`attackIdx = 0 -> 1 -> 2 -> 0`):
- **Pattern 0 — Honeycomb Shield Hover**: Orbits overhead at `floorY - 88` (`b.shieldUp = true`) using smooth `sine16` sway (Phase 2: faster figure-8 swoop across `[minX..maxX]`). Fires golden reflectable nectar orbs (`projDreamOrb`) aimed toward Paprika via `aimQuarterVel11` (1 orb in P1, twin staggered orbs in P2). *Counterplay*: Angel Form Halo Boomerang shatters her Honeycomb Shield or reflects the golden orb to stun her!
- **Pattern 1 — Windmill Gale & Updrafts**: Moves to opposite arena edge (`arenaSealX + 56` or `arenaSealX + 264`) at `floorY - 68`, telegraphs (`30f`) with swirling petals, then activates `b.windDir = ±1` (`96f` P1, `108f` P2) while releasing sweeping pollen waves (`projSleepBubble` low at `floorY - 20` and reflectable `projDreamOrb` mid at `floorY - 52`). Also activates any Stage 2 arena updraft gizmos (`gizmoWindUpdraft`) if present! *Counterplay*: Angel Form Flight rides the wind/updrafts cleanly above the sweeping pollen waves.
- **Pattern 2 — Royal Dive-Sting & Dizzy Recovery**: Ascends to `floorY - 120`, locks `b.targetX = clampBossX(px, minX, maxX)`, displays a clear 32-frame dive reticle (`b.reticleX = b.targetX`, `b.reticleTimer = 32`), then dives diagonally to `(b.targetX, floorY)` (Phase 2: quick aerial feint swoop followed by the committed dive). On floor impact (`y >= floorY`), `b.shakeTimer = 4`, `playSFX(sfxEnemyBonk)`, and she enters **`bStateStunned`** (`66f` P1, `54f` P2) stuck/dizzy on the ground with orbiting `partStunStar`! *Counterplay*: Dodge the dive, then swap to Pure Cat for a juicy Claw Scratch / Pounce Lunge punish!

### 5.3 Stage 3 — Captain Ticktock (`boss_ticktock.go`, 7 HP, 2 Phases)
Cycles cleanly through **3 distinct patterns** per phase (`attackIdx = 0 -> 1 -> 2 -> 0`), all relative to `floorY`:
- **Pattern 0 — Shielded March (P1) / Hovering Gear-Dash (P2)**:
  - P1: Raises brass shield (`shieldUp = true`) and marches (`vx = ±6`) along `floorY` (`64f`). Vulnerable from behind!
  - P2: Smooth 64-entry LUT `bossSwoopArc64` aerial dash at `floorY - 80 + arc` (`vx = ±16`).
- **Pattern 1 — Twin Pendulum Volley**:
  - Lowers shield (`shieldUp = false`), telegraphs (`28f`), fires staggered pair of reflectable `projDreamOrb` (P1: horizontal at `floorY - 24` and `floorY - 44`; P2: aimed via `aimQuarterVel11`). Reflecting an orb triggers `bStateStunned`!
- **Pattern 2 — Lantern-Beam Sweep (P1) / Bell-Chime Shockwave Slam (P2)**:
  - P1: Telegraphs (`36f` `beamWarn`), fires floor-hugging Lantern-Beam (`40f`, `floorY - 20`..`floorY - 4`), rewarding Angel Form hover.
  - P2: Rises to `(arenaSealX + 160, floorY - 104)`, slams onto `floorY` releasing twin outward `projShockwave` + a reflectable `projDreamOrb`, then recovers briefly dizzy on the floor.

### 5.4 Stage 5 — Count Nemu (`boss_nemu.go`, 10 HP, 3 Phases)
Every phase cycles through **3 distinct attacks** (`attackIdx = 0 -> 1 -> 2 -> 0`), all relative to `floorY`:
- **Phase 1 (10..7 HP)**:
  - `0`: **Pillow-Bolt Arc Toss** (twin arcing `projPillowBolt`).
  - `1`: **Crescent Swoop** (smooth 64-entry LUT aerial dip from `floorY - 124`, dipping `96 px` down to `floorY - 28`, followed by sleepy yawn recovery at `floorY - 40`).
  - `2`: **Dream-Orb Triad** (3-way reflectable `projDreamOrb` fan from center `floorY - 72`).
- **Phase 2 (6..4 HP)**:
  - `0`: **Alarm-Bell Orbit Ring** (3 orbiting `projAlarmOrb` around `(b.x, b.y - 28)`, launched sequentially with 3rd golden orb reflectable).
  - `1`: **Crescent Dive** (high-speed corner-to-corner dip with sleepy yawn recovery at `floorY - 40`).
  - `2`: **Pillow-Storm Spread** (3 arcing `projPillowBolt` + 1 aimed reflectable `projDreamOrb`).
- **Phase 3 (3..1 HP)**:
  - `0`: **Mega-Yawn Wind Gust** (`b.windDir = ±1` at `floorY - 48`, launching 2 staggered reflectable `projDreamOrb` at `floorY - 56` and `floorY - 28`).
  - `1`: **Star-Teleport Reticle Drops x2** (vanishes to `floorY - 240`, locks `b.reticleX`, slams from `floorY - 152` to `floorY` releasing twin outward reflectable `projDreamOrb`, with sleepy yawn punish window).
  - `2`: **Astral Alarm Volley** (summons 3-orb Alarm Ring at `floorY - 76` and fires them faster while Phase 3 updrafts reward Angel Form hover-reflection).
