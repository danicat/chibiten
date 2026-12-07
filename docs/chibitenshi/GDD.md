# CHIBI TENSHI — Master Game Design Document (GDD)

**Subtitle:** *The Five Star Chimes*  
**Platform:** Sega Mega Drive / Genesis (`320x224`, 60.00 Hz NTSC) & Native Desktop (Ebitengine) via **Chibiten (Strict Hardware Go)**  
**Status:** Signed Off — Ready for Phase 1B (`ARCHITECTURE.md` Lock) & Phase 1C Parallel Production  
**Owner:** Game Director Lead

---

## 1. Executive Vision & Creative Pillar

**Chibi Tenshi** elevates `examples/chibitenshi` from a single-stage showcase into a **production-grade, 5-level 16-bit Sega Mega Drive action-platformer** in the bright, expressive 1992 spirit of *Magical Taruruto-kun*, *Pulseman*, *Monster World IV*, and *Dynamite Headdy*.

- **Heart & Cast**: **Paprika** — an eternal chibi tenshi (little angel) void cat who transforms seamlessly between her bowless **Cat-Girl Angel** form (`56x56`) and her nimble **Pure Cat Angel** form (`56x40`) — teams up with her void cat companions **Shoyu** (bold, amber-eyed) and **Sophie** (gentle, starry-eyed) to rescue the five stolen **Star Chimes** of the **Aether Sanctuary**.
- **Antagonist & Tone**: **Count Nemu, Lord of Naptime** — a pompous, chronically sleepy Night-Owl Wizard in a star-studded Golden Nightcap and monocle — stole the five Star Chimes to enforce eternal *"NO-PLAY NAPTIME"* across the sky realms so he can nap in peace. The tone stays joyful, humorous, and cozy from start to finish; defeating Count Nemu bonks his Golden Nightcap off, waking him into a sheepish friend who joins the victory sky-picnic.
- **Core Gameplay Promise**: Every level gives crisp, tactile mechanical reasons to swap freely between **Cat-Girl Angel** (ultra-slow Flutter Glide, high Wind Updraft flight, wide **Purr Wave** to stun foes, flip armored shells, and deflect projectiles) and **Pure Cat Angel** (50% faster run, higher pounce jump, `3`-tile Cat-Tunnels, mouth-carried Paper Ball tosses and rapid Cat Bats, plus the beloved `"WOAH!"` mouth-drop gag).

---

## 2. Detailed Specification Suite

This master GDD locks the unified creative vision and cross-domain contracts. Full frame-exact, coordinate-exact, and palette-exact blueprints live in four single-owner specifications:

| Spec | Domain | File | Highlights |
| :--- | :--- | :--- | :--- |
| **GDD-01** | Story & Cutscenes | [`gdd/01_story_and_cutscenes.md`](gdd/01_story_and_cutscenes.md) | 5-act story arc, zero-portrait `40x28` cutscene engine (`12` extra VRAM tiles), complete uppercase ASCII `32..90` script (`113` dialogue lines, max `33 <= 34` chars), Game Over, Grand Ending, Credits & 100% Secret Card. |
| **GDD-02** | Mechanics, Enemies & Bosses | [`gdd/02_mechanics_and_entities.md`](gdd/02_mechanics_and_entities.md) | `SubShift9` dual-form physics, safe Cat-Tunnel transform guard, Purr Wave & Paper Ball combat, 4-Heart HP / Lives / Checkpoints / Unlimited Continues, 6 Enemies, 5 Gizmos, 3 multi-phase Bosses, `1,492 B` entity WRAM budget. |
| **GDD-03** | World & 5-Level Progression | [`gdd/03_world_and_levels.md`](gdd/03_world_and_levels.md) | All 5 stages (`30` zones total, `1,420` columns = `113.6 KB` ROM / `0 B` WRAM), jump-gap & `3`-tile Cat-Tunnel math, `130` Star Treats + `15` Food Bowls + `40` Paper Balls, companion trail/sideline rules, `PAP2` 12-byte SRAM & Stage Select. |
| **GDD-04** | Art & Audio Direction | [`gdd/04_art_and_audio_direction.md`](gdd/04_art_and_audio_direction.md) | 5-biome RGB333 4-palette master tables (Pal 1 & Pal 2 locked, Pal 3 HUD indices locked), 3-region VRAM map (`<= 1,211` active tiles peak), `chibiten-art` briefs, 12-song `.cmml`/`.csb` soundtrack (`CSB 0..11`), 21 atomic SFX (`CSB 0..20`). |

---

## 3. The 5-Level Adventure Overview

| Stage | Realm Name (HUD / Map) | Width (`Cols` / `px`) | Time of Day & Palette Mood | Signature Gizmos | Active Enemies (Max 4) | Stage Climax / Boss | Reward Chime | Collectibles (`Stars`/`Food`/`Balls`) |
| :---: | :--- | :---: | :--- | :--- | :--- | :--- | :--- | :---: |
| **1** | `SUNLIT SKY MEADOW` | `240` / `1920` | Bright azure morning, cumulus clouds, emerald turf, sunlit river | Bounce Clouds, First Cat-Tunnel, Bell-Switch Gate, Shoyu & Sophie Reunions | Grumblepuff, Zippy Bee (`2`) | **King Grumblepuff** (`5 HP`, 2 phases, `cols 200..239`) | **MEADOW STAR CHIME** | `20` / `2` / `6` (+disp) |
| **2** | `HONEYCOMB WINDMILLS` | `280` / `2240` | Golden-amber sunset, peach clouds, honey timber, terracotta roofs | Wind Updrafts, Bounce Clouds, Mill Bell Gates, Timber Attic Tunnels | Grumblepuff, Zippy Bee, Snooze-Turret (`3`) | **The Great Windmill Bell** (3 Bell Switches, `cols 240..279`) | **AMBER STAR CHIME** | `25` / `3` / `8` |
| **3** | `LANTERN CLOUD HARBOR` | `280` / `2240` | Twilight indigo dusk, glowing paper lanterns, teal cloud-sea | Moving Cloud Ferries, Under-Dock Cat-Tunnels, Dual Bell Gate | Zippy Bee, Snooze-Turret, Shell-Snorer, Gear-Hopper (`4`) | **Captain Ticktock** Mid-Boss (`7 HP`, 2 phases, `cols 240..279`) | **LANTERN STAR CHIME** | `25` / `3` / `8` (+disp) |
| **4** | `CRYSTAL AURORA CAVERNS` | `300` / `2400` | Midnight navy, cyan/magenta aurora curtains, amethyst & ice | Prism Moving Platforms, Updraft Chimneys, Dual-Tier Cat-Tunnel Vault | Snooze-Turret, Shell-Snorer, Prism-Bat (`3`) | **The Crystal Choir Gate** (2 Prism Lifts + 2 Bells, `cols 260..299`) | **AURORA STAR CHIME** | `30` / `3` / `8` |
| **5** | `STARLIT CLOCKTOWER` | `320` / `2560` | Royal velvet night, crescent moon, brass gears, celestial marble | Pendulum Ferries, Dual-Form Bell Vault, Updrafts, Bounce Clouds | Snooze-Turret, Shell-Snorer, Prism-Bat, Gear-Hopper (`4`) | **Count Nemu, Lord of Naptime** (`10 HP`, 3 phases, `cols 280..319`) | **CROWN STAR CHIME** | `30` / `4` / `10` (+disp) |
| **ALL** | **5 STAGES TOTAL** | **`1,420` cols** | **Morning -> Sunset -> Dusk -> Aurora -> Midnight -> Morning** | **All 5 Gizmo Families** | **6 Archetypes (`<= 4`/stage)** | **3 Multi-Phase Bosses + 2 Climax Set-Pieces** | **5 Star Chimes** | **`130` / `15` / `40`** |

---

## 4. Core Gameplay & Dual-Form Mastery

### 4.1 3-Button Mega Drive Controls
- **`Left / Right`**: Run (`2.0 px/f` Cat-Girl, `3.0 px/f` Pure Cat).
- **`BtnA`**: Jump (`-5.0 px/f` Cat-Girl / `-6.0 px/f` Pure Cat; `6f` coyote time, `6f` jump buffer, early release caps `VY` at `-2.0 px/f`). Hold in midair to **Flutter Glide** (`+0.5 px/f` Cat-Girl / `+1.0 px/f` Pure Cat); Cat-Girl soars strongly inside **Wind Updrafts** (`-3.5 px/f` cap).
- **`BtnB`**:
  - *Pure Cat carrying Paper Ball*: **Toss Paper Ball** (`vx = ±10`, `vy = -12` quarter-px/f, `1 DMG`, armed through `2` bounces, rings Bell Switches).
  - *Pure Cat empty-handed*: **Cat Bat** (`32 px` reach; neutral D-pad snaps ground ball into mouth; directional input bats ball forward at `vx = ±12`; deals `1 DMG` paw-boop to unarmored/flipped normal enemies).
  - *Cat-Girl empty-handed*: **Purr Wave** (`48 px` radius, `24f` cooldown; stuns normal foes `90f`, flips armored **Shell-Snorers** `180f`, reflects hostile **Dream-Orbs** at `±3.5 px/f` for **`2 DMG`** + `3f` hitstop, rings adjacent Bell Switches, magnet-pulls Star Treats).
- **`BtnC`**: **Transform** (`Cat-Girl <-> Pure Cat`, `24f` cooldown, `4f` hitstop). Preserves the **`42f` `"WOAH!"` mouth-drop gag** when shifting to Cat-Girl while carrying a ball. Blocked safely inside `3`-tile (`24 px`) **Cat-Tunnels** via tile-ceiling clearance check (`sfxTunnelDeny`, zero clipping).
- **`Start`**: Pause Menu (`RESUME`, `RESTART STAGE`, `STAGE SELECT`) on an expanded Window Plane strip (`rows 0..7`).

### 4.2 Progression, Recovery & Persistence
- **Health & Lives**: `4` Max Hearts. Food Bowls restore `+2` Hearts (or grant `+3` Star Treats when full). Checkpoint Lantern Shrines save mid-stage respawn and heal `+1` Heart. Pit falls (`py > 208`) cost `1` Heart and sparkle-recover Paprika to `(safeX, safeY - 12)` with `60f` invulnerability. Start with `3` Lives (max `9`; `+1 UP` per `50` cumulative Star Treats). At `0` Lives, `SCR_GAMEOVER` (`NAPTIME? NOT YET!`) offers unlimited friendly **Continues**, **Stage Select**, or **Title Screen**.
- **Companions**: Shoyu and Sophie are reunited in Stage 1 (`cols 103` & `168`) and accompany Paprika along her `32`-sample distance trail across Stages 2–5. During locked `40`-column Boss/Climax arenas, Shoyu perches on the west sideline (`arenaLeft + 12`) and Sophie perches on the east sideline (`arenaRight - 12`), cheering with `compIdle`/`compHappy` poses (`0` VBlank DMA uploads).
- **Battery SRAM (`PAP2`)**: 12-byte payload (`sram.SlotStore`, `Magic: 'P','A','P','2'`, `Version: 2`, `BackupBase: 64`) storing `unlockedStage (1..5)`, `clearedMask`, `flags` (`GAME_CLEARED`, `CROWN_100`, `ALL_REUNITED`), `lastPlayedStage`, `bestTreats[5]`, and `bestScoreDiv10`. Collecting `130/130` Star Treats unlocks `CUT_SECRET_100` and a golden Title Screen crown.

---

## 5. Director Sign-Off & Cross-Spec Reconciliation Locks

To guarantee zero ambiguity for Phase 1B (`ARCHITECTURE.md`) and Phase 1C production leads, the following canonical decisions override any minor wording differences across individual sub-specs:

1. **Count Nemu's Canonical Design**: Night-Owl Wizard floating on a plush pillow-cloud in a star-studded royal-indigo cloak, **Golden Nightcap** (with pom-pom), and monocle. Phase 3 (`HP <= 3`) wobbles his Golden Nightcap; the final hit bonks it off, transitioning to `CUT_S5_DEFEAT`.
2. **Boss Arena Floor & Stage 5 Observatory Layout**: Standard Boss Arena solid floor sits at **`row 22`** (`y = 176`, matching Stage 1 meadow height with `6` decorative base rows `22..27` and ample headroom under the 3-row HUD). Stage 5's Observatory Arena (`cols 280..319`) features **2 edge Bounce Clouds** (`cols 283..286` & `313..316`), **2 mid brass balconies** (`r17`), **1 Center Wind Updraft** (`cols 298..300`, activating in Phase 3 for Mega-Yawn counterplay), and guaranteed `2`-ball dispenser refills (`150f`).
3. **Cutscene Box & Boss HP Bar Placement**:
   - All Standalone Scenic Cutscenes and In-Stage Boss Banter Overlays render the unified 7-row dialogue box (`Rows 19..25`, `Cols 1..38`, max `34` chars × `3` lines, uppercase ASCII `32..90`) on Plane A using Pal 3's locked HUD chrome (`12` border/caret tiles in Region B).
   - Active Boss HP Bar renders on Window Plane **Row 1, Columns `16..38`** (`12`-char uppercase name + `:` + up to `10` HP pips), costing `0` hardware sprites.
4. **Canonical Audio Constant IDs (`.cmml` -> `.csb`)**:
   - **Songs (`CSB 0..11`, Go `1..12`)**: `0` `songTitle`, `1` `songStage1`, `2` `songStageClear`, `3` `songCutscene` (also plays for `CUT_INTRO` & intermissions), `4` `songStage2`, `5` `songStage3`, `6` `songStage4`, `7` `songStage5`, `8` `songBoss` (Stage 1 & Stage 3 bosses), `9` `songFinalBoss` (Count Nemu), `10` `songGameOver`, `11` `songEnding`.
   - **SFX (`CSB 0..20`, Go `1..21`)**: Preserves `0..7` (`sfxJump..sfxStart`) and adds `8` `sfxPurrWave`, `9` `sfxEnemyBonk`, `10` `sfxEnemyDefeat`, `11` `sfxOrbReflect`, `12` `sfxPlayerHurt`, `13` `sfxBounceCloud`, `14` `sfxBellSwitch`, `15` `sfxGateOpen`, `16` `sfxCheckpoint`, `17` `sfxBossHit`, `18` `sfxBossDefeat`, `19` `sfxTextBlip` (used by all cutscene speakers with per-speaker cadence spacing), `20` `sfxTunnelDeny`.
5. **Paprika Visual Invariant**: Bowless chibi anime cat-girl angel (`56x56`) and pure void cat angel (`56x40`), golden halo, white wings, emerald eyes, sky-blue tunic. Existing `examples/chibitenshi/art.go` animation banks for Paprika, Shoyu, and Sophie are preserved verbatim.

---

## 6. Mega Drive Hardware Budget Verification Summary

| Resource | Mega Drive Hard Limit | Studio Production Target | Signed-Off GDD Peak | Margin / Proof |
| :--- | :--- | :--- | :--- | :--- |
| **ROM** | `4.0 MB` | `<= 2.5 MB` | `~0.9 MB` (Maps `114 KB`, Audio `<= 36 KB`, Cast/Boss/Biome ROM banks `~720 KB`) | Well inside budget |
| **WRAM** | `64 KB` | `<= 20 KB` | `~3.2 KB` runtime state (`1,492 B` entity pools + `48 B` cutscene + `scroller`/core) | `< 16%` of target |
| **VRAM** | `1,536` usable tiles (`1..1535`) | `<= 1,450` active/stage | **`1,211` tiles** worst-case (Stage 5: `545` Biome + `410` Core + `256` Enemies/Boss) | `239` below target (`324` free) |
| **Enemy + Boss VRAM** | `<= 490` tiles/stage | `<= 490` tiles/stage | **`256` tiles** worst-case (Stage 5: `168` enemies + `56` Count Nemu DMA + `32` FX) | `234` tiles spare |
| **CRAM** | `4 x 16` RGB333 | 4 locked/biome roles | Pal 0 Biome BG, Pal 1 LOCKED Paprika, Pal 2 LOCKED Universal Cast/Foes/FX, Pal 3 Biome FG + LOCKED HUD (`1, 10, 11, 12`) | Zero HUD/hero flicker |
| **SAT (Sprites)** | `80` max (`20`/scanline) | `<= 64` peak | **`41..51` sprites** peak (Stage 5 Phase 3, `<= 12`/scanline) | `13+` sprites below target |
| **NTSC VBlank DMA** | `7.2 KB` / frame | `0` slow frames at `60.00 FPS` | **`2.56 KB`–`4.03 KB`** worst-case with odd/even Boss-Paprika DMA stagger | `< 56%` of NTSC ceiling |
