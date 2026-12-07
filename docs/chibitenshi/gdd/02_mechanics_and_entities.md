# Chibi Tenshi: Combat, Mechanics, Enemies, Gizmos & Boss Design Specification

**Document ID:** `02_mechanics_and_entities.md`  
**Target Platform:** Sega Mega Drive / Genesis (`320x224`, 60 Hz NTSC, Strict Hardware Go via `chibiten`)  
**Physics Precision:** `physics.SubShift9` (`1 px = 512 subpixels = 1 << 9`, zero floating-point math)  
**Audio Hook Convention:** Z80 `.cmml` / `.csb` SFX IDs (exact channel/priority mapping defined in `04_audio_and_sound.md`)

---

## 1. Player Physics & Dual-Form Specification

Paprika's core gameplay loop preserves every feel-good detail of the Stage 1 foundation (`examples/chibitenshi/main.go`) and extends it into a full dual-form combat and traversal toolkit for all 5 stages.

### 1.1 3-Button Mega Drive Control Map

| Input | Cat-Girl Angel (`formCatGirl = 0`) | Pure Cat Angel (`formPureCat = 1`) |
|---|---|---|
| **Left / Right** | Run (`2.0 px/f`) | Fast Run (`3.0 px/f`) |
| **BtnA (Tap)** | Jump (`-5.0 px/f`); release early caps `VY` at `-2.0 px/f` | High Pounce Jump (`-6.0 px/f`); release early caps `VY` at `-2.0 px/f` |
| **BtnA (Hold in Air)** | Slow Flutter Glide (`+0.5 px/f` fall) / High Wind Updraft soar | Quick Flutter Glide (`+1.0 px/f` fall) / Gentle Updraft float |
| **BtnB (Empty)** | **Purr Wave** (`48 px` radius: stun, flip shells, reflect orbs, ring bells, pull treats) | **Cat Bat / Pounce Swipe** (`32 px` reach: snap resting ball into mouth, bat ball into fast shot, ring bells, melee boop unarmored/flipped foes) |
| **BtnB (Holding Ball)** | Drops ball early if pressed during `"WOAH!"` gag window | **Toss Paper Ball** (arc projectile, `1 DMG`, rings bells, bounces twice) |
| **BtnC** | Transform to **Pure Cat** (`24f` cooldown, `4f` hitstop) | Transform to **Cat-Girl** (blocked safely in `3-tile` Cat-Tunnels; triggers `"WOAH!"` gag if carrying ball) |
| **Start** | Open / Close Pause Menu (`RESUME`, `RESTART STAGE`, `STAGE SELECT`) | Open / Close Pause Menu |

### 1.2 Frame-Exact Physics Parameter Table (`60 Hz`, `physics.SubShift9`)

All body positions (`paprikaBody.X`, `paprikaBody.Y`) use `int32` shifted by `9` bits (`SubShift9`). Velocities (`VX`, `VY`) use `int16` shifted by `9` bits (`range: -64.0..+63.998 px/f`). Pixel coordinates derive via `px = int16(X >> 9)`, `py = int16(Y >> 9)`, and `footY = py + 8`.

| Parameter | Cat-Girl (`formCatGirl = 0`) | Pure Cat (`formPureCat = 1`) | SubShift9 Constant | Notes |
|---|---|---|---|---|
| **HitBox (`physics.Box`)** | `L:8, R:8, T:24, B:8` (`16x32 px`) | `L:12, R:12, T:16, B:8` (`24x24 px`) | Integer px | Cat-Girl = `2x4` tiles; Pure Cat = `3x3` tiles |
| **Run Speed (`VX`)** | `2.0 px/f` (`120 px/s`) | `3.0 px/f` (`180 px/s`) | `1024` / `1536` | Pure Cat runs 50% faster |
| **Jump Impulse (`VY`)** | `-5.0 px/f` (apex `50 px`, `20f`) | `-6.0 px/f` (apex `72 px`, `24f`) | `-2560` / `-3072` | Pure Cat clears 9-tile ledges; Cat-Girl clears 6.25 tiles |
| **Variable Jump Cap** | `-2.0 px/f` on `BtnA` release | `-2.0 px/f` on `BtnA` release | `-1024` | Short-hop height ~`18 px` (`2.25` tiles) |
| **Gravity (`g`)** | `+0.25 px/f^2` | `+0.25 px/f^2` | `128` (`1 << 7`) | Identical gravity curve for muscle memory |
| **Terminal Fall (`maxVY`)** | `+5.0 px/f` | `+5.0 px/f` | `2560` (`5 << 9`) | Applies when not fluttering |
| **Flutter Fall Cap** | `+0.5 px/f` (`4:1` glide ratio) | `+1.0 px/f` (`3:1` glide ratio) | `256` / `512` | Cat-Girl glides 16 tiles per 4-tile drop |
| **Updraft Lift (`BtnA`)** | `-0.375 px/f^2`, cap `-3.5 px/f` | `-0.125 px/f^2`, cap `-0.75 px/f` | `-192 / -1792` vs `-64 / -384` | High updrafts strongly reward Cat-Girl form |
| **Coyote Time** | `6f` (`0.10s`) | `6f` (`0.10s`) | `coyoteTimer = 6` | Grace frames after walking off ledge |
| **Jump Buffer** | `6f` (`0.10s`) | `6f` (`0.10s`) | `jumpBufTimer = 6` | Early `BtnA` press fires on landing frame |
| **Transform Cooldown** | `24f` (`0.40s`) | `24f` (`0.40s`) | `transformFrames = 24` | Plus `4f` crisp `hitstop` on successful swap |
| **Knockback Velocity** | `VX = ±2.0`, `VY = -3.0 px/f` | `VX = ±2.0`, `VY = -3.0 px/f` | `±1024`, `-1536` | `16f` horizontal control lock (`hurtLockTimer = 16`) |
| **Damage Invulnerability** | `90f` (`1.50s`) | `90f` (`1.50s`) | `invulnTimer = 90` | Blink sprite off when `(invulnTimer & 4) != 0` |
| **Pit Recovery Invuln** | `60f` (`1.00s`) | `60f` (`1.00s`) | `invulnTimer = 60` | Triggered at `py > 208` (below tile row 26) |

### 1.3 Cat-Tunnel Clearance & Safe Transform Guard

Pure Cat fits cleanly inside `3-tile` (`24 px`) high tunnels (`Top:16 + Bottom:8 = 24 px`). Cat-Girl requires `4 tiles` (`32 px`, `Top:24 + Bottom:8 = 32 px`). Expanding upward inside a low tunnel must never clip Paprika into solid terrain.

1. **Pure Cat to Cat-Girl (`BtnC` ceiling check):**
   - Compute future top pixel `newTop = py - 24` and tile row `headRow = newTop >> 3`.
   - Inspect tile columns `colL = (px - 8) >> 3` through `colR = (px + 7) >> 3` in the active stage `tilemap.Map`.
   - If any tile at `(col, headRow)` has `tilemap.AttrSolid`, **block transformation**:
     - Stay in `formPureCat`, skip `hitstop`, do not spend `transformTimer`.
     - Play `sfxChirpBlocked` (gentle two-note chirp), set `blockedSwapTimer = 12` (ear-flatten squish), and spawn 1 sparkle above head (`px, py - 18`).
2. **Cat-Girl to Pure Cat (`BtnC` side-clearance check):**
   - Pure Cat's horizontal half-width widens by `4 px` per side (`8 -> 12`).
   - Check `(px - 12) >> 3` and `(px + 11) >> 3` across rows `(py - 16) >> 3 .. (py + 7) >> 3`.
   - If one side overlaps `AttrSolid` and the opposite side has at least `4 px` of open air, nudge `paprikaBody.X` away from the wall by `4 << SubShift9` and complete the swap smoothly.
   - If both sides are solid (inside a `2-tile` / `16 px` narrow chimney), block swap with `sfxChirpBlocked`.

### 1.4 Mouth-Carried Paper Ball & The `"WOAH!"` Drop Gag

1. **Auto-Pickup (Pure Cat):** While `form == formPureCat` and `carriedBall < 0`, overlapping any uncarried `paperBall` with `b.cooldown == 0` inside `[px-16..px+16, py-14..footY]` snaps the ball into Paprika's mouth (`b.carried = true`, `carriedBall = idx`, `sfxPaper`, 1 sparkle).
2. **`"WOAH!"` Gag on Transform:** Pressing `BtnC` (`Pure Cat -> Cat-Girl`) while `carriedBall >= 0`:
   - Sets `woahTimer = 42` (`0.70s`) while retaining `carriedBall` in her human mouth for the first `20f` (`woahTimer` counts `42` down to `23`).
   - At `woahTimer == 22`: drops ball forward (`x = px + dir`, `y = py - 14`, `vx = dir` where `dir = ±6` quarter-px/f = `±1.5 px/f`, `vy = -6`, `cooldown = 30`, `armed = false`), plays `sfxPaper`, spawns 1 sparkle.
   - During `woahTimer` `22..1`: renders `actWoah` wide-eyed face. Pressing `BtnB` before `woahTimer == 22` cancels the gag and tosses the ball immediately.

### 1.5 Combat Actions (`BtnB`) & Paper Ball Physics

Paper Balls retain Stage 1's smooth quarter-pixel fixed-point physics (`vx, vy` in `1/4 px/f`; gravity `+1` quarter-px/f^2, terminal `vy = 14`, horizontal wall bounce `vx = -(vx >> 1)`, floor bounce `vy = -(vy >> 1)` with friction `±2`). Two new fields elevate balls into reliable weapons: `armed bool` and `bounces uint8`.

| Action | Form | Cooldown / Active | Reach / Velocity | Damage & Effects |
|---|---|---|---|---|
| **Toss Paper Ball** | Pure Cat (holding ball) | `18f` ball re-pickup cooldown | Spawn `(px-22, py-8)` L / `(px+6, py-8)` R; `vx = ±10` (`±2.5 px/f`), `vy = -12` (`-3.0 px/f`) | Sets `armed = true, bounces = 0`. Deals **`1 DMG`** to enemies and bosses, rings **Bell Switches**. Stays armed through **2 clean bounces**; disarms on 3rd ground touch or enemy hit. |
| **Cat Bat / Pounce Swipe** | Pure Cat (empty-handed) | `20f` total (`8f` active, `12f` recovery) | `32 px` forward (`[px..px±32]`, `[py-16..py+10]`) | 1) **Neutral D-Pad near resting ball**: snaps ball into mouth (`carried = true`). 2) **Holding Left/Right near ball**: bats ball forward as a fast flat shot (`vx = ±12` = `±3.0 px/f`, `vy = -8`, `armed = true, bounces = 0`, `cooldown = 14`, `1 DMG`). 3) Rings Bell Switches. 4) Deals **`1 DMG`** paw-swipe to unarmored or flipped normal enemies (`0 DMG` to bosses). |
| **Purr Wave** | Cat-Girl (empty-handed) | `24f` total (`12f` active pulse, `12f` recovery) | `48 px` radius circle centered at `(px, py - 8)` (`dx*dx + dy*dy <= 2304`) | 1) **Stuns normal enemies** (`90f`, disables contact damage & movement). 2) **Flips armored Shell-Snorers** onto their backs (`180f`). 3) **Reflects Dream-Orbs** back toward foes/bosses at `±3.5 px/f` (turns orb gold, **`2 DMG`**, `3f` hitstop, `sfxDeflect`). 4) Rings Bell Switches. 5) Pulls Star Treats (`48 px` radius) and hops nearby Paper Balls gently (`vy = -6`). 6) Triggers `heartTick = 36` on reunited Shoyu & Sophie. |

---

## 2. HP, Lives, Pit Recovery, Checkpoints, Scoring & State Machines

### 2.1 Health, Healing & Hazard Rules

- **Player Max HP:** `4` Hearts (HUD icons on Window Plane row 1).
- **Damage:** Every enemy contact, projectile hit, boss contact, or spike/pit hazard deals exactly **`1` Heart**. No instant-kill spikes or unfair 2-heart hits.
- **Food Bowl (`isFood = true`):**
  - If `hp < 4`: restores `+2` Hearts (clamped to `4`), sets `happyTimer = 36`, plays `sfxFood`, spawns heart particle.
  - If `hp == 4`: grants **`+3` Star Treats** (counts toward stage treat tally and 1-UP counter), `+300` score, sets `happyTimer = 36`, plays `sfxFood`.
- **Checkpoint Lantern Shrine:** On first touch, saves `(checkpointX, checkpointY)`, restores `+1` Heart (up to `4`), lights lantern, plays `sfxCheckpoint`.
- **Pit Recovery (`py > 208`):**
  - `safeX, safeY` updates every 4 frames (`(frame & 3) == 0`) ONLY when `Grounded`, not standing on a moving platform, and both foot corners (`px-6`, `px+6`) rest above solid/one-way tiles.
  - Falling past `py > 208` deducts `1` Heart:
    - If `hp > 0`: teleports Paprika to `(safeX, max(24, safeY-12))`, sets `VX = 0`, `VY = -3.0 px/f`, `invulnTimer = 60`, plays `sfxFlutter`, spawns 2 sparkles + 2 feathers.
    - If `hp == 0`: triggers Life Loss (`48f` tumble puff -> decrement `lives` -> respawn at Checkpoint Lantern Shrine or Stage Start with `hp = 4`).

### 2.2 Lives, Star Treat 1-UP Loop & Scoring

- **Starting Lives:** `3` (maximum `9`).
- **Star Treat 1-UP Loop:** Collecting any Star Treat increments `stageStars` and `lifeStarCounter`. Whenever `lifeStarCounter >= 50`, subtract `50`, increment `lives` (capped at `9`), play `sfxOneUp`, and emit a rising heart + sparkle burst.
- **Score Table:**

| Event | Points | Notes |
|---|---|---|
| Star Treat collected | `+100` | `+1` toward 50-treat 1-UP |
| Food Bowl (when at full HP) | `+300` | Plus `+3` Star Treats |
| Enemy defeated (Paper Ball / Cat Bat) | `+200` | Normal enemies |
| Enemy defeated (Reflected Dream-Orb) | `+400` | Style bonus for Purr Wave reflection |
| Bell Switch rung (first time) | `+150` | Opens linked Slumber Gate |
| Boss defeated | `+2000` | Stage 1 (`2000`), Stage 3 (`3000`), Stage 5 (`5000`) |
| Stage Clear Heart Bonus | `+250 x remaining HP` | Awarded on Stage Clear tally |
| Stage Clear Star Bonus | `+500` | Awarded if all Star Treats in stage collected |

### 2.3 Companion Trail-Follow & Boss Sideline Rule

- **Stage 1:** Shoyu and Sophie wait on meadow clouds, wander `±20 px` around `homeX`, and join Paprika's 32-entry distance-sampled `trailX/trailY` ring buffer upon reunion (Shoyu at `trailHd - 10`, Sophie at `trailHd - 20`).
- **Stages 2–5:** Shoyu and Sophie start reunited and trail Paprika from the first frame of each stage. They are purely non-combat companions (never take damage, never block projectiles).
- **Boss Arena Sideline Ducking:** When `bossActive` turns `true` (camera locks on a `40x28` boss arena), Shoyu and Sophie smoothly lerp to safe left-sideline perches (`Shoyu: x = arenaLeft + 16, y = 192`; `Sophie: x = arenaLeft + 32, y = 192`). While perched:
  - Both switch to static `compIdle` / `compHappy` poses (`0` VBlank DMA uploads per frame), hopping with `heartTick = 30` whenever Paprika lands a hit on the boss.
  - Total SAT cost for both companions: `2` hardware sprites (`1` each, `24x24` = `3x3` tiles).

### 2.4 Pause Menu, Game Over & Unlimited Friendly Continues

- **Pause Menu (`Start` during `modePlay`):**
  - Freezes gameplay and pauses Z80 BGM (`csb.PauseBGM(true)`).
  - Expands Window Plane dock cleanly from `3` rows (`0..2`) to `8` rows (`0..7`) with pre-framed pastel border (zero Plane A damage).
  - Menu items (uppercase ASCII `32..90`, `Up/Down` moves `*` cursor, `BtnA` or `Start` selects):
    - Row 4: `* RESUME`
    - Row 5: `  RESTART STAGE` (resets stage to start with full `4` Hearts, current lives)
    - Row 6: `  STAGE SELECT` (returns to unlocked Stage Select hub)
- **Game Over (`lives == 0`):**
  - Transitions via palette fade to `modeGameOver` (Paprika napping on a twilight cloud with ZZZ sparkles).
  - Options (`Up/Down` + `BtnA` / `Start`):
    - `CONTINUE` (unlimited friendly continues: restores `lives = 3, hp = 4`, restarts current stage from Stage Start, preserves SRAM unlocks and best scores).
    - `STAGE SELECT` (returns to Stage Select screen with `lives = 3`).

### 2.5 Fixed-Size WRAM Entity Budgets (Strict Hardware Go)

All pools live in package-level fixed arrays inside `tenshiGame` (zero `make`, `append`, or `map`).

| Pool / Struct | Struct Size | Capacity | Total WRAM | Notes |
|---|---|---|---|---|
| `enemies [12]enemy` | `24 B` | `12` | `288 B` | Active stage enemies (loaded from ROM spawn table) |
| `projs [10]projectile` | `18 B` | `10` | `180 B` | Dream-Orbs, Pillow-Bolts, Alarm-Orbs, Shockwaves |
| `gizmos [16]gizmo` | `20 B` | `16` | `320 B` | Bounce Clouds, Updrafts, Bells, Gates, Platforms, Shrines |
| `boss bossState` | `64 B` | `1` | `64 B` | Active boss AI, phase, weakpoint & attack timers |
| `balls [8]paperBall` | `16 B` | `8` | `128 B` | World & arena Paper Balls (`+2` over Stage 1's 6) |
| `treats [32]starTreat` | `8 B` | `32` | `256 B` | Star Treats & Food Bowls per stage |
| `particles [16]particle` | `8 B` | `16` | `128 B` | Sparkles, feathers, hearts, stun stars, puffs |
| `trailX, trailY [32]int16` | `4 B` | `32` | `128 B` | Companion ring-buffer trail |
| **Total Entity WRAM** | | | **`1,492 B`** | `< 1.5 KB` of `20 KB` target (`64 KB` HW limit) |

---

## 3. Complete Enemy Bestiary (6 Archetypes)

Every enemy uses Palette 2 (shared Companions/Enemies/Props/FX palette) and static VRAM sheets to avoid per-enemy VBlank DMA congestion. Max 3–4 enemy types appear concurrently in any stage section.

### 3.1 Master Enemy Specification Table

| # | Enemy | Sprite Size (HW Sprites) | HitBox (`WxH` px) | HP | Speed (`px/f`) | Paper Ball (`1 DMG`) | Purr Wave (`48 px`) | Deflected Orb (`2 DMG`) | Stages | Max Active | Static VRAM |
|---|---|---|---|---|---|---|---|---|---|---|---|
| 1 | **Grumblepuff** | `24x24` (`1` spr `3x3`) | `18x18` | `1` | `0.75` patrol / `1.25` hop | Defeats (`1 DMG`) | Stuns `90f` | Defeats (`2 DMG`) | 1, 2, 5 | `4` | `36` tiles (`4f`) |
| 2 | **Zippy Bee** | `24x24` (`1` spr `3x3`) | `16x16` | `1` | `1.50` horiz + sine | Defeats (`1 DMG`) | Stuns `90f` (drops to hover) | Defeats (`2 DMG`) | 1, 2, 3 | `4` | `27` tiles (`3f`) |
| 3 | **Snooze-Turret** | `24x24` (`1` spr `3x3`) | `18x20` | `2` | `0` (stationary) | `1 DMG` (`20f` invuln) | Stuns `90f` + reflects orb | Instant KO (`2 DMG`) | 2, 3, 4, 5 | `3` | `36` tiles (`4f`) |
| 4 | **Shell-Snorer** | `32x24` (`1` spr `4x3`) | `26x18` | `2` | `0.50` crawl | **Blocked** from front; `1 DMG` when flipped | **Flips** onto back (`180f`) | Flips + `2 DMG` KO | 3, 4, 5 | `3` | `48` tiles (`4f`) |
| 5 | **Prism-Bat** | `24x24` (`1` spr `3x3`) | `16x16` | `1` | `2.00` swoop | Defeats (`1 DMG`) | Stuns `90f` | Defeats (`2 DMG`) | 4, 5 | `4` | `36` tiles (`4f`) |
| 6 | **Gear-Hopper** | `24x32` (`1` spr `3x4`) | `16x26` | `2` | `1.50` leap | `1 DMG` (`20f` invuln) | Stuns `90f` | Instant KO (`2 DMG`) | 3, 5 | `3` | `48` tiles (`4f`) |

*Shared Projectile VRAM:* **Dream-Orb** (`16x16 px`, `1` HW sprite `2x2`, `2` frames: hostile purple-pink + Purr-reflected gold) = **`8` static tiles** shared by Snooze-Turret and all 3 Bosses.

### 3.2 Individual Enemy AI State Machines & Drops

All defeated enemies pop with `sfxEnemyPop`, spawn 2 sparkle particles, award score, and have a deterministic drop table: every 3rd enemy defeated in a stage drops `1` Star Treat (`isFood = false`), guaranteeing cozy resource replenishment without RNG clutter.

#### 1. Grumblepuff (`24x24`, 1 HP)
- **Visual Role:** Grumpy storm-gray puffball with tiny furrowed eyebrows.
- **States:**
  - `PATROL`: Walks horizontally at `0.75 px/f`, turning around at solid walls, patrol bounds (`homeX ± 48 px`), or ledge edges (`AttrAir` 1 tile ahead of feet).
  - `HOP_TELEGRAPH (18f)`: Squishes flat (`squish` frame) whenever Paprika comes within `80 px` horizontally.
  - `HOP (28f)`: Small playful arc (`vx = ±1.25 px/f`, `vy = -3.5 px/f`, gravity `0.25 px/f^2`) -> `24f` recovery cooldown before next hop.
  - `STUNNED (90f)`: Blinks dizzy stars; contact hitbox disabled.

#### 2. Zippy Bee (`24x24`, 1 HP)
- **Visual Role:** Plump striped sky-bee buzzing across cloud gaps.
- **States:**
  - `SWOOP`: Flies horizontally at `1.50 px/f` across `homeX ± 64 px`, oscillating vertically via 16-entry ROM sine table (`±16 px` amplitude, period `64f`). Reverses facing at patrol endpoints.
  - `TELEGRAPH_DIP (16f)`: If Paprika passes within `56 px` horizontally and below, wings buzz fast (`2f` toggle) and bee dips `12 px` lower on its next sine trough.
  - `STUNNED (90f)`: Freezes in mid-air gently bobbing; safe to jump past or bonk with a tossed Paper Ball.

#### 3. Snooze-Turret (`24x24`, 2 HP)
- **Visual Role:** Sleepy pastel puff-flower / nightcap turret perched on ledges.
- **States:**
  - `DOZE (72f)`: Faces Paprika whenever she is within `176 px` horizontally (`±11` tiles).
  - `PUFF_TELEGRAPH (30f)`: Cheeks puff wide (`puffTelegraph` frame, flashes subtle highlight on frames `20..30`, plays soft `sfxPuffWarn`).
  - `FIRE (12f)`: Spits 1 `16x16` **Dream-Orb** horizontally at `2.0 px/f` (`vy = 0`, lifetime `150f` or wall hit). Returns to `DOZE`.
  - `STUNNED (90f)`: Stops firing and closes eyes; takes `1 DMG` from Paper Ball or Cat Bat, or instant `2 DMG` KO if Paprika reflects its own Dream-Orb back with Cat-Girl's Purr Wave!

#### 4. Shell-Snorer (`32x24`, 2 HP)
- **Visual Role:** Heavy armored doze-beetle wearing a ribbed starry shell (teaches dual-form combat!).
- **States:**
  - `CRAWL`: Creeps at `0.50 px/f` across ledges (`homeX ± 56 px`), turning at walls or edges.
  - **Armor Rule:** While upright (`CRAWL`), any Paper Ball or Cat Bat bounces harmlessly off its shell (`b.vx = -b.vx`, `sfxClink`, 1 spark, `0 DMG`).
  - `FLIPPED (180f)`: Triggered immediately when hit by Cat-Girl's **Purr Wave** (`48 px` radius). Launches upward `-2.5 px/f`, flips onto its rounded back exposing its soft belly (`flipped0`/`flipped1` wiggling legs), disables contact damage, and becomes vulnerable to Paper Balls (`1 DMG`), Cat Bat (`1 DMG`), or reflected orbs (`2 DMG`). At `30f` remaining, wiggles faster to telegraph righting itself (`RIGHTING`, `12f` hop back to `CRAWL`).

#### 5. Prism-Bat (`24x24`, 1 HP)
- **Visual Role:** Crystalline twilight wisp-bat hanging from cavern ceilings and clocktower arches.
- **States:**
  - `PERCH`: Hangs motionless at `(homeX, homeY)` until Paprika enters horizontal trigger band `|px - homeX| <= 72 px` and `py > homeY`.
  - `WAKE_TELEGRAPH (20f)`: Eyes gleam and wings unfurl (`sfxChirpWarn`).
  - `SWOOP`: Dives diagonally at `vx = ±2.0 px/f`, `vy = +2.0 px/f` for `28f`, then curves smoothly upward (`vy = -1.5 px/f` for `32f`) to a ceiling hover, pauses `30f`, and re-perches.
  - `STUNNED (90f)`: Drops `16 px` and hovers dizzily.

#### 6. Gear-Hopper (`24x32`, 2 HP)
- **Visual Role:** Brass-and-enamel wind-up spring toy hopping rhythmically across viaducts and gears.
- **States:**
  - `COIL_TELEGRAPH (24f)`: Compresses spring (`coil` frame) on rhythm (`every 60f`), telegraphing jump direction (always toward Paprika if within `140 px`, else patrolling `homeX ± 64 px`).
  - `LEAP (32f)`: Springs high (`vx = ±1.50 px/f`, `vy = -4.75 px/f`, gravity `0.25 px/f^2`).
  - `LAND (16f)`: Touches down with soft metallic click (`land` frame) before next `COIL_TELEGRAPH`.
  - `STUNNED (90f)`: Spring uncoils comically; loses contact damage and pauses hopping.

---

## 4. Interactive Stage Gizmos Specification (5 Gizmos)

All gizmos are placed in ROM stage descriptor tables and loaded into `g.gizmos [16]gizmo` on stage entry. Total static VRAM across all 5 gizmos combined is **`88` tiles** (Palette 2 or Palette 3).

| # | Gizmo | Dimensions (HW Sprites) | Static VRAM | Collision / Trigger | Cat-Girl Interaction | Pure Cat Interaction |
|---|---|---|---|---|---|---|
| 1 | **Bounce Cloud** | `32x16 px` (`1` spr `4x2`) | `16` tiles (`2f`: idle, squish) | Top surface `[x+2..x+30, y..y+8]` when `VY >= 0` | Launches `VY = -8.0 px/f` passive, `-10.0 px/f` holding `BtnA` (`6f` buffer); transitions smoothly into high Flutter Glide | Same launch (`-8.0` / `-10.0 px/f`); reaches high Cat-Tunnel entrances & boss ceilings. Bounces Paper Balls (`vy = -16` quarter-px/f) |
| 2 | **Wind Updraft** | `24x64..160 px` (`2..3` spr `2x2` ribbons) | `8` tiles (`2f` swirling ribbon) | Column AABB `[x..x+24, y..y+h]` | Holding `BtnA` accelerates upward (`-0.375 px/f^2`, max `-3.5 px/f`) to soar up entire vertical shafts; no `BtnA` halves gravity | Holding `BtnA` floats gently (`-0.75 px/f` max); too slow for high shafts, signaling Cat-Girl swap. Lifts Paper Balls (`vy = -6`) |
| 3 | **Bell Switch & Slumber Gate** | Bell `16x16` (`1` spr); Gate `16x48` (`2` spr `2x3`) | `8` (Bell `2f`) + `12` (Gate) = `20` tiles | Bell hit by Paper Ball, Purr Wave (`48 px`), or Cat Bat (`32 px`). Gate solid `[x..x+16, y..y+48]` when closed | Purr Wave rings nearby Bells through thin walls or at mid-range | Tosses/bats Paper Balls across chasms or through Cat-Tunnels to ring distant Bells |
| 4 | **Moving Cloud / Prism Platform** | `48x16 px` (`2` spr: `4x2` + `2x2`) | `12` tiles (biome-themed) | One-way top `[x..x+48, y..y+6]` when `VY >= 0` and prev `footY <= y+4` | Carries `paprikaBody` cleanly (`+dx, +dy` applied pre-collision); safe launch pad for Flutter Glides | Carries `paprikaBody` and resting Paper Balls cleanly without slip; `1.0..1.5 px/f` patrol with `24f` endpoint pause |
| 5 | **Checkpoint Lantern Shrine** | `32x32 px` (`1` spr `4x4`) | `32` tiles (`2f`: unlit, lit) | Overlap `[x+4..x+28, y..y+32]` | First touch lights lantern, saves `(x+16, y+24)` respawn, heals `+1` Heart, plays `sfxCheckpoint` | Identical activation, heal, and respawn save |

### 4.1 Bell Switch & Slumber Gate Rules
- **Linkage:** Each Bell Switch stores `targetID uint8` matching one or more Slumber Gates (`gizmo.id`).
- **Opening Motion:** On ring, Bell animates swinging (`24f`, `sfxBell`, golden note sparkles) and linked Gate slides upward `48 px` over `24f` (`2 px/f`). Collision disables once `gateOffset >= 24 px`.
- **Variants:**
  - `mode = 0` (**Permanent**): Used in Stages 1–3; stays open permanently once rung.
  - `mode = 1` (**Timed `300f` / `5.0s`**): Optional challenge switches in Stages 4–5; gate blinks rapidly during final `90f` with rhythmic tick SFX before closing smoothly (never crushes Paprika: if Paprika overlaps closing gate, pushes her cleanly to the nearest open side!).

---

## 5. Multi-Phase Boss Fight Blueprints

### 5.1 Shared Boss Arena Architecture & Hardware Contracts

1. **Locked Arena Geometry (`40x28` tiles = `320x224 px`):**
   - Window Plane HUD occupies rows `0..2` (`y = 0..23`).
   - Solid arena floor sits at tile row `24` (`y = 192`, `footY = 192`), with decorative base rows `24..27`.
   - Solid side walls occupy columns `0..1` (`x = 0..15`) and `38..39` (`x = 304..319`), yielding a clean `288x168 px` combat interior (`x = 16..304`, `y = 24..192`).
   - Camera locks (`camX = arenaStartX`, `scroller` streaming paused -> **`0` BG column DMA tiles/frame** during boss fights!).
2. **Guaranteed Paper Ball Dispenser Rule:**
   - Every boss arena maintains up to **`2` active Paper Balls** (`arenaBallCap = 2`).
   - Whenever active arena ball count drops below `2` (consumed on boss hit or knocked out), a stage-themed dispenser starts a `150f` (`2.5s`) refill timer, shows a `24f` sparkle telegraph at its spawn spot, and drops a fresh ball (`sfxPaper`). Players can **never** run out of ammunition.
3. **Boss Invulnerability & Phase Guard:**
   - Every damaging hit (`1 DMG` Paper Ball, `2 DMG` Purr-reflected Dream-Orb) grants `bossInvuln = 45f` (`0.75s` blink), `hitstop = 5f`, `sfxBossHit`, and 3 sparkles.
   - Crossing a Phase HP threshold immediately cancels the current attack, sets `bossInvuln = 60f`, runs the boss's Phase Transition animation (`48f..60f`), and starts the next phase cleanly.
4. **Boss HP HUD Bar (Window Plane Row 1, Columns `0..39`):**
   Replaces the stage Star counter cleanly during `bossActive == true` using `0` extra hardware sprites (only `2` HUD tiles: `tileBossPipFull`, `tileBossPipEmpty`):

```text
Col: 0 1 2 3 4 5 6 7 8 9 10..13 14 15 16.......27 28 29........38 39
     [ H H H H   L : 3   G I R L      GRUMBLEPUFF :  # # # # #     ]
     [ H H H H   L : 3   C A T        CAPT TICKTK :  # # # # # # # ]
     [ H H H H   L : 3   G I R L      COUNT NEMU  :  ##########    ]
```

- Cols `1..4`: Paprika's `4` Hearts (Pal 2).
- Cols `6..8`: Lives (`L:3`, Pal 3).
- Cols `10..13`: Active Form (`GIRL` or `CAT `, Pal 3).
- Cols `16..27`: Uppercase Boss Name (`12` chars max, Pal 3).
- Col `28`: `:` separator.
- Cols `29..38`: `10` HP pip slots (`#` = filled pip, `.` = depleted pip, blank past `bossMaxHP`).

---

### 5.2 Boss 1: KING GRUMBLEPUFF (Stage 1 Guardian)

- **Role:** Overgrown storm-puff hogging the Meadow Star Chime at the end of Sunlit Cloud Meadow.
- **Sprite & VRAM:** `48x40 px` (`4` HW sprites: `4x4 + 2x4 + 4x1 + 2x1`), **`30`-tile dynamic DMA slot** (odd-frame upload stagger so Paprika and Boss never collide in VBlank).
- **HP & Phases:** **`5 HP`** total. Phase 1 (`5..3 HP`), Phase 2 (`2..1 HP`).
- **Hitbox & Weak Point:** `36x32 px` (`x+6..x+42, y+8..y+40`). Vulnerable everywhere when `bossInvuln == 0` (`1 DMG` Paper Ball, `2 DMG` reflected Dream-Orb).
- **Arena Layout:** Flat meadow floor (`y = 192`), two low side stone steps (`x = 24..56, y = 160` and `x = 264..296, y = 160`), meadow-cloud ball dispensers at `x = 40` and `x = 272`.

| Phase | Attack State | Telegraph | Active | Recovery | Mechanics & Counterplay |
|---|---|---|---|---|---|
| **P1** (`5..3`) | **Storm Hop** | `24f` squash | `44f` arc (`vx = ±1.75`, `vy = -5.5`) | `20f` thud (`2f` shake) | Jumps toward Paprika twice in sequence; Pure Cat dashes underneath easily (`3.0 px/f`). |
| **P1** (`5..3`) | **Dream-Orb Puff** | `30f` cheeks inflate + eye flash | `12f` spits `1` Dream-Orb (`2.25 px/f`, `y = 172`) | `36f` exhale | Prime Cat-Girl **Purr Wave** reflection (`2 DMG`!) or jump-toss Paper Ball (`1 DMG`). |
| **Trans.** (`HP <= 2`) | **Storm Tantrum** | `48f` puffs crimson-purple | `0f` | Invuln `60f` | Roars `sfxBossRoar`, shakes meadow, begins Phase 2. |
| **P2** (`2..1`) | **Triple Bounce Slam** | `24f` angry coil | `3 x 32f` rapid hops (`vx = ±2.5`, `vy = -6.0`) | `42f` dizzy stars (`4f` shake on 3rd slam) | 3rd slam drops `1` bonus Paper Ball from canopy (up to cap `2`) and leaves King dizzy for easy counter-toss! |
| **P2** (`2..1`) | **Twin Dream-Orb Puff** | `32f` double cheek puff | `2` orbs `18f` apart (low `y=172`, mid `y=148`) | `36f` exhale | Cat-Girl can flutter-reflect either orb for an instant `2 DMG` finish! |

- **Pattern Loop:** P1: `Storm Hop -> Storm Hop -> Dream-Orb Puff`. P2: `Triple Bounce Slam -> Twin Dream-Orb Puff`.
- **Defeat (`90f`):** Comedic deflating squeak (`sfxBossDefeat`), shrinks into a tiny harmless grumpy cloud puff that floats off the top-right screen, drops the **Meadow Star Chime** at `(160, 160)`, and Shoyu & Sophie run in cheering.

---

### 5.3 Boss 2: CAPTAIN TICKTOCK (Stage 3 Mid-Boss)

- **Role:** Wind-up brass owl-knight guarding the Lantern Star Chime atop the Lantern Clockwork Viaduct.
- **Sprite & VRAM:** `48x48 px` (`4` HW sprites: `4x4 + 2x4 + 4x2 + 2x2`), **`36`-tile dynamic DMA slot** + `16` static tiles for Lantern-Beam & Chime Shockwave FX.
- **HP & Phases:** **`7 HP`** total. Phase 1 (`7..4 HP`), Phase 2 (`3..1 HP`).
- **Hitbox & Weak Point:**
  - Body HitBox: `32x40 px` (`x+8..x+40, y+8..y+48`).
  - **Front Brass Shield (Phase 1 March only):** `12x32 px` on facing side blocks frontal Paper Balls (`sfxClink`, `0 DMG`).
  - **Two Ways to Beat Shield:** (1) Reflect his Dream-Orb with Cat-Girl's **Purr Wave** (`2 DMG` + triggers **`75f` Shield-Stun** dropping his guard), OR (2) vault behind him via side ledges/center updraft and toss a Pure Cat Paper Ball at his exposed **back wind-up key** (`1 DMG`)!
- **Arena Layout:** Clockwork bridge floor (`y = 192`), two mid brass ledges (`x = 48..96, y = 136` and `x = 224..272, y = 136`), one center **Wind Updraft** (`x = 148..172, y = 64..192`), and gear-chute Paper Ball dispensers at `x = 32` and `x = 280`.

| Phase | Attack State | Telegraph | Active | Recovery | Mechanics & Counterplay |
|---|---|---|---|---|---|
| **P1** (`7..4`) | **Shielded March** | `18f` visor clank | `72f` march toward Paprika (`1.25 px/f`, shield up) | `18f` halt | Jump over via ledges or Cat-Girl Updraft soar to hit his back wind-up key with a Paper Ball! |
| **P1** (`7..4`) | **Dream-Orb Volley** | `36f` raises lantern + glint | `2` Dream-Orbs `20f` apart (`2.5 px/f`, `y = 168`) | `40f` lantern cool-down (shield lowered) | Deflect either orb with Purr Wave for `2 DMG` + `75f` Shield-Stun! |
| **P1** (`7..4`) | **Lantern-Beam Sweep** | `36f` amber beam lock-on line (`y = 172..188`) | `40f` solid floor-level light beam (`y = 172..188`) | `36f` cool-down (shield lowered) | Stand on brass ledges (`y = 136`) or Flutter above beam; toss Paper Ball downward during recovery. |
| **Trans.** (`HP <= 3`) | **Gear Overdrive** | `48f` shield clangs off, brass wings unfold | `0f` | Invuln `60f` | Shield permanently removed; Ticktock takes flight for Phase 2! |
| **P2** (`3..1`) | **Hovering Gear-Dash** | `28f` rises to `y = 112` with whir SFX | `56f` swooping dash across arena (`4.0 px/f`, dips to `y = 160`) | `30f` hover brake | Jump/flutter over swoop or duck beneath side wing arc; hit with upward Paper Ball during brake. |
| **P2** (`3..1`) | **Bell-Chime Shockwave Hop** | `24f` flies to center (`x = 160, y = 88`) | `36f` dive slam -> spawns twin floor `16x16` shockwaves (`±2.5 px/f`) + `1` Dream-Orb | `48f` wind-up key slows down (wide open!) | Leap onto brass ledge to clear shockwaves; reflect orb or pelt with Paper Balls during `48f` wind-down. |

- **Pattern Loop:** P1: `Shielded March -> Dream-Orb Volley -> Shielded March -> Lantern-Beam Sweep`. P2: `Hovering Gear-Dash -> Bell-Chime Shockwave Hop`.
- **Defeat (`96f`):** Brass wind-up key pops off spinning across the floor, Ticktock puffs a tiny steam heart, gives a gallant knightly salute, glides upward off-screen, and reveals the **Lantern Star Chime** at `(160, 144)`.

---

### 5.4 Boss 3: COUNT NEMU, LORD OF NAPTIME (Stage 5 Grand Final Boss)

- **Role:** Sleepy theatrical Night-Owl Wizard atop the Starlit Clocktower Observatory, guarding the **Crown Star Chime**.
- **Sprite & VRAM:** `64x56 px` (`4` HW sprites: `4x4 + 4x4 + 4x3 + 4x3`), **`56`-tile dynamic DMA slot** + `24` static tiles (`Pillow-Bolt` `8`, `Alarm-Bell Orb` `8`, `Flying Golden Nightcap / Reticle` `8`).
- **HP & Phases:** **`10 HP`** total. Phase 1 (`10..7 HP`), Phase 2 (`6..4 HP`), Phase 3 (`3..1 HP`).
- **Hitbox & Weak Point:** Core body `40x44 px` (`x+12..x+52, y+10..y+54`). Pillow-cloud beneath is decorative (non-damaging edge). Vulnerable during all non-teleport, non-invulnerable states (`1 DMG` Paper Ball, `2 DMG` reflected Dream-Orb or golden Alarm-Orb).
- **Arena Layout:** Starlit observatory floor (`y = 192`), **2 Bounce Clouds** on arena edges (`x = 24..56, y = 176` and `x = 264..296, y = 176`), **1 Center Wind Updraft** (`x = 148..172, y = 48..192`, dormant in Phases 1–2, ignites automatically in Phase 3!), and twin starry Paper Ball pedestals at `x = 76` and `x = 228`.

| Phase | Attack State | Telegraph | Active | Recovery | Mechanics & Counterplay |
|---|---|---|---|---|---|
| **P1** (`10..7`) | **Pillow-Bolt Toss** | `28f` cape flourish (`y = 96..136` hover) | `2` bouncy `16x16` Pillow-Bolts (`vx = ±2.0`, 2 floor bounces) | `36f` figure-8 float | Weave between hops as Pure Cat; bounce off edge Bounce Clouds to hurl arc Paper Balls (`1 DMG`). |
| **P1** (`10..7`) | **Dream-Orb Triad** | `32f` snaps fingers with star spark | `3` fanned Dream-Orbs (`2.25 px/f`: left-low, mid, right-low) | `40f` hover pause | Stand center as Cat-Girl and fire **Purr Wave** to reflect an orb straight up for **`2 DMG`**! |
| **Trans. 1** (`HP <= 6`) | **Crescent Flourish** | `54f` cape swirls, observatory stars flare | `0f` | Invuln `60f` | Enters Phase 2. |
| **P2** (`6..4`) | **Alarm-Bell Ring** | `30f` summons `3` orbiting `16x16` Alarm-Orbs (`r = 40 px`) | `60f` orbit, then launches 1 every `18f` (`2.75 px/f`, aimed at Paprika) | `30f` hover | Dodge first two red bells; the 3rd **golden** Alarm-Orb is deflectable via Purr Wave (`2 DMG`)! |
| **P2** (`6..4`) | **Crescent Dive** | `36f` rises to top corner (`y = 56`) + crescent gleam | `64f` sweeping U-dive across floor (`dips to y = 164`) to opposite corner | `54f` **Sleepy Yawn** at center-low (`y = 148`) | Launch off edge **Bounce Cloud + Cat-Girl Flutter** to sail cleanly above the dive, then land and pelt Nemu while he yawns! |
| **Trans. 2** (`HP <= 3`) | **Midnight Chime** | `60f` clocktower tolls; center **Wind Updraft** activates! | `0f` | Invuln `60f` | Final phase showcases total mastery of both forms. |
| **P3** (`3..1`) | **Mega-Yawn Wind Gust** | `36f` giant inhale on left or right side | `120f` horizontal gust (`1.75 px/f` push across arena) + `2` drifting Dream-Orbs (`40f` apart) | `36f` exhale sigh | **Dual-Form Choice:** Pure Cat (`3.0 px/f`) sprints straight into the wind (`+1.25 px/f` net) to toss Paper Balls, OR Cat-Girl rides the center **Wind Updraft** above the wind and Purr-reflects the drifting Dream-Orbs for `2 DMG`! |
| **P3** (`3..1`) | **Star-Teleport Drops** | `24f` star vanish + `24f` floor target reticle | `30f` pillow-drop slam (spawns `1` left + `1` right Dream-Orb on landing) | `42f` drowsy recovery | Step off reticle, then either Purr-reflect a landing Dream-Orb or toss a Paper Ball during recovery. Repeats `2x` per cycle. |

- **Pattern Loop:** P1: `Pillow-Bolt Toss -> Dream-Orb Triad`. P2: `Alarm-Bell Ring -> Crescent Dive (with Sleepy Yawn)`. P3: `Mega-Yawn Wind Gust -> Star-Teleport Drop (x2)`.
- **Defeat Sequence (`120f`):**
  - Final blow (`HP -> 0`) triggers `8f` heroic hitstop and bonks Count Nemu's **Golden Nightcap** (`16x16` sprite) spinning high into the observatory sky (`sfxBossDefeat`)!
  - Nemu drops onto a tiny plush cloud rubbing his head sheepishly, hands over to the victory dialogue sequence, and returns the **Crown Star Chime** to the sky.

---

## 6. Hardware Verification: Per-Stage VRAM, DMA & Peak SAT Budgets

### 6.1 Enemy + Boss VRAM Audit (Ceiling: `<= 490` Tiles/Stage)

| Stage | Loaded Enemies (Static Tiles) | Shared / Boss FX Tiles | Boss Dynamic DMA Slot | Stage Total (Enemies + Boss) | Budget Margin (`490` Max) |
|---|---|---|---|---|---|
| **Stage 1** | Grumblepuff (`36`) + Zippy Bee (`27`) | Dream-Orb (`8`) | King Grumblepuff (`30`) | **`101` tiles** | `389` tiles spare |
| **Stage 2** | Grumblepuff (`36`) + Zippy Bee (`27`) + Snooze-Turret (`36`) | Dream-Orb (`8`) | None (`0`) | **`107` tiles** | `383` tiles spare |
| **Stage 3** | Zippy Bee (`27`) + Snooze-Turret (`36`) + Shell-Snorer (`48`) + Gear-Hopper (`48`) | Dream-Orb (`8`) + Beam/Wave (`16`) | Captain Ticktock (`36`) | **`219` tiles** | `271` tiles spare |
| **Stage 4** | Snooze-Turret (`36`) + Shell-Snorer (`48`) + Prism-Bat (`36`) | Dream-Orb (`8`) | None (`0`) | **`128` tiles** | `362` tiles spare |
| **Stage 5** | Snooze-Turret (`36`) + Shell-Snorer (`48`) + Prism-Bat (`36`) + Gear-Hopper (`48`) | Dream-Orb (`8`) + Nemu FX (`24`) | Count Nemu (`56`) | **`256` tiles** | `234` tiles spare |

*Interactive Gizmos add at most `88` tiles per stage (shared across all 5 gizmo types), keeping total stage VRAM strictly below the `1,450`-tile active target (`1,536` usable hardware limit).*

### 6.2 VBlank DMA Stagger Contract (NTSC Limit: `7.2 KB` / Frame)

- **Even Frames (`(frame & 1) == 0`):** Paprika dynamic sprite upload (`<= 24` tiles = `768 B`, only when animation frame changes) + `tilemap.Scroller` column slice during scrolling (`0` during locked boss arenas).
- **Odd Frames (`(frame & 1) == 1`):** Active Boss dynamic sprite upload (`30..56` tiles = `960..1,792 B`, only on frame change every `8..12` frames).
- **Boss Arena Peak DMA:** `56 tiles` (`1,792 B`) + SAT (`640 B`) + CRAM (`128 B`) = **`2,560 B`** (`35.5%` of NTSC `7.2 KB` VBlank DMA budget).

### 6.3 Peak SAT Hardware Sprite Budget (Target: `<= 64`, Hard Limit: `80`)

Worst-case frame occurs during **Stage 5: Count Nemu Phase 3** with maximum particles and Purr Wave active simultaneously:

| Actor / Layer | Max Hardware Sprites | Notes |
|---|---|---|
| Paprika (active form + Transform/Purr FX) | `6` | `2` body + up to `4` burst/ring sprites |
| Shoyu & Sophie (arena sideline) | `2` | `1` each (`3x3` tiles), cheering on left edge |
| Count Nemu (`64x56`) | `4` | `4x4 + 4x4 + 4x3 + 4x3` |
| Active Boss Projectiles & Reticle/Nightcap | `6` | Up to `3` Alarm-Orbs + `2` Dream-Orbs + `1` FX |
| Arena Paper Balls | `2` | `1` each (`2x2`), capped at `2` in boss arenas |
| Arena Gizmos (2 Bounce Clouds + 1 Updraft) | `5` | `2` clouds (`4x2`) + `3` wind ribbons (`2x2`) |
| Active Particle Ring Buffer (`maxParticles`) | `16` | Sparkles, feathers, hearts (`1x1`) |
| **Worst-Case Boss Frame Total** | **`41` sprites** | **`23` sprites under `64` target (`39` under `80` HW limit); `<= 12` per scanline (`20` HW limit)** |
