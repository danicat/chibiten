# Aether Vanguard: Game Design Document (GDD)

> **Game Title**: Aether Vanguard
> **Target 2D Genre**: Horizontal 2D Shoot-'Em-Up (Shmup)
> **Camera Projection & Spatial Model**: 2D Side-Profile (`320x224`, 40x28 tiles)
> **Simulation Model**: Real-Time Continuous, locked 60 FPS fixed timestep
> **Target Platform**: Sega CD / Mega CD (via Chibiten Tier-1 engine, `layout = "2m"`) with Desktop parity
> **Design Approach**: Scenario, pacing, effects, and audio first using clean placeholder silhouettes; drop-in CPAK asset boundaries for final pixel art later.

---

## Executive summary and elevator pitch

- **Elevator Pitch**: Plunge from hyperspace through a burning planetary atmosphere into a lightning-charged singularity to dismantle an orbital dreadnought, stealing enemy weapons with your Siphon Drone and unleashing timed drone bombs on a 6-button arcade stick.
- **Core Inspiration**: *Gaiares* (set-piece drama, atmosphere entry, black holes with lightning, weapon stealing, anime cutscenes), *Thunder Force IV* (speed shift, weapon switching, blistering 16-bit synth-rock), and *Sol-Feace* (Sega CD cinematic pacing and stereo PCM impact).
- **Target Mood & Pacing**: Dramatic, escalating 3.5-minute arcade run where the environment itself tells the story. Calm readable backgrounds, bold high-contrast ship silhouettes, crisp attack telegraphs, and zero filler waves.

---

## Why Sega CD? (Context-driven hardware use)

Every Sega CD hardware feature must serve a specific moment in the game. No gimmick modes and no 3D floor.

| Sega CD Capability | How Aether Vanguard Uses It In Context |
| :--- | :--- |
| **Background CD Streaming into 512 KB Sub-CPU PRG-RAM (`disc.Prefetcher`)** | Streams upcoming cutscenes (`INTRO.PAK`, `ENDING.PAK`) and stage acts (`ACT2.PAK`, `ACT3.PAK`, `BOSS.PAK`) silently while the player fights. Act transitions happen seamlessly in real time with zero loading screens and zero blank frames. |
| **CD Storage Capacity (`disc.OpenPack`)** | Supports multi-scene animated letterboxed cutscenes, three visually distinct act backdrops, an animated swirling black hole sequence, and a massive multi-part boss without cartridge ROM compression trade-offs. |
| **8-Channel Stereo RF5C164 PCM (`audio/pcm`)** | Drives punchy, stereo-panned explosions, hyperspace warp booms, charge-shot discharges, drone bomb shockwaves, forked lightning thunderclaps, radio comms chimes, and boss roars independently of the music chips. |
| **10-Channel YM2612 + PSG Synth (`audio/csb` via `.cmml`)** | Delivers a full 5-track 16-bit soundtrack with 4-note polyphonic FM3 chords, stereo delay echoes, and multi-section song arcs while keeping the CD optical laser 100% free for background data streaming (zero Red Book WAV tracks). |
| **Sega CD Backup RAM (`sram` / `_BURAM`)** | Saves Top-5 arcade high scores, best act reached, and weapon mastery records across console reboots. |

---

## Scenario design: Continuous 3-Act Orbital Plunge

The game flows as one continuous cinematic mission with seamless transitions streamed from CD:

```text
Boot -> Intro Cutscene -> Title Screen -> Act I (Warp-In Launch)
     -> Act II (Atmospheric Re-Entry) -> Act III (Singularity Horizon & Dreadnought Boss)
     -> Ending Cutscene -> Title Screen
```

### 1. Intro Cutscene (Letterboxed Widescreen, ~18s, skippable with Start)
- **Visuals**: 240x128 widescreen letterbox viewport with crisp typewriter radio dialogue below. Three short animated beats:
  1. **Command Briefing**: Pilot portrait silhouette + tactical orbital map showing a rogue singularity tearing open above the colony.
  2. **Hangar Launch**: Vanguard starfighter slides down the catapult rails, thrusters ignite, screen flashes white.
  3. **Hyperspace Jump**: Starfield stretches into long warp streaks as the ship enters fast-travel into Act I.
- **Audio**: Tense sci-fi Intro theme + stereo PCM radio chirps and warp ignition roar.

### 2. Title Screen
- **Visuals**: Clean full-screen cobalt nebula and drifting starfield. Centered title emblem in the upper third, player ship and orbiting Siphon Drone cruising in open mid-space, blinking `PRESS START` and compact Top-5 `_BURAM` leaderboard cleanly anchored below with zero visual overlap.
- **Audio**: Heroic 10-channel Title Fanfare.

### 3. Act I: Warp-In Launch & Orbital Blockade (~55s)
- **Color Script**: Deep cobalt space (`#000024`), cool steel, cyan plasma highlights, crisp starfield.
- **Set-Piece Beats**:
  - **0s to 5s (Fast-Travel Entry)**: Ship warps in from the left with stretched high-speed parallax lines that smoothly decelerate to normal cruise speed while `ACT 1: ORBITAL BLOCKADE` flashes briefly.
  - **5s to 35s (Blockade Waves)**: Four tight, readable enemy formations teaching the Siphon loop: Interceptor squadrons (Pulse), Twin-Cannon Gunships (Spread), Hunter-Seeker packs (Homing), and Armored Shield Carriers (Orbital).
  - **35s to 55s (Orbital Break)**: Heavy vanguard escort wave while `ACT2.PAK` finishes background prefetching in Sub-CPU PRG-RAM. Brief letterboxed radio alert pops cleanly at the bottom edge (`"ENTERING UPPER ATMOSPHERE!"`), triggering the seamless plunge into Act II.

### 4. Act II: Atmospheric Re-Entry Firestorm (~55s)
- **Color Script**: Dramatic smooth palette transition from cobalt space into searing plasma orange, burnt crimson, and incandescent gold-white clouds.
- **Set-Piece Beats**:
  - **0s to 8s (Re-Entry Ignition)**: Multi-band parallax accelerates dramatically. HBlank raster heat-shimmer ripples the lower cloud deck. Plasma friction sparks streak across the nose of the ship and enemy hulls.
  - **8s to 40s (Firestorm Gauntlet)**: Burning orbital wreckage drifts diagonally down-left as environmental hazards while Railgun Strikers (telegraphed laser lock-on lines before firing) and Shield Carriers assault from the flame deck.
  - **40s to 55s (Eye of the Storm)**: Clouds part and darken into deep violet as gravitational distortion pulls debris toward the right edge of the screen. `ACT3.PAK` and `BOSS.PAK` stage silently from PRG-RAM with zero pause.

### 5. Act III: Singularity Horizon & Dreadnought Climax (~75s)
- **Color Script**: Deep indigo/violet void, incandescent white-gold accretion disc, stark electric-cyan forked lightning.
- **Set-Piece Beats**:
  - **0s to 15s (The Black Hole)**: A massive swirling **Black Hole** dominates the right-center background, smoothly animating its spinning accretion disc via CD-streamed tile frames and palette cycling while HBlank lensing bends scanlines subtly near the horizon. Periodic **forked lightning bolts** telegraph with a brief violet flicker, then arc violently from the singularity with a stereo RF5C164 PCM thunderclap!
  - **15s to 22s (Boss Reveal)**: Brief radio warning (`"WARNING: DREADNOUGHT CORE EMERGING"`) as the multi-part Dreadnought emerges directly from the black hole's event horizon.
  - **22s to 75s (Multi-Phase Boss Fight)**:
    - **Phase 1**: Destructible upper and lower armored wings fire spread volleys and deploy Hunter-Seekers.
    - **Phase 2 (Wings Destroyed)**: Core exposes; gravitational pull gently tugs the player ship slightly right (countered cleanly with `A` Speed Boost!) while periodic singularity lightning arcs sweep safe corridors.
    - **Siphon Opportunity**: Launching the Siphon Drone (`C`) onto the exposed core steals the devastating **MEGA BEAM** weapon.
    - **Boss Defeat**: Cascading stereo PCM explosions, white flash, singularity collapse, seamless transition into Ending Cutscene.

### 6. Ending Cutscene (Letterboxed Widescreen, ~15s)
- **Visuals**: Singularity collapses into a tranquil sunrise over the saved orbital ring, Vanguard ship cruises into clear blue sky, mission score summary + `_BURAM` high-score save confirmation, returning cleanly to Title Screen.
- **Audio**: Triumphant Victory Fanfare.

---

## Core gameplay loop, mechanics, and 6-button controls

### 30-Second Core Loop
1. **Position & Pace**: Shift ship speed (`A`) to thread enemy bullets or push forward aggressively.
2. **Acquire & Switch**: Launch the Siphon Drone (`C`) onto high-value enemies to steal their weapon into your permanent run arsenal, then switch freely (`X`) between collected weapons to counter the current formation.
3. **Fire or Charge**: Use Rapid Fire (`Y`) for sustained pressure, or hold Shoot (`B`) to charge a piercing high-damage blast while dodging.
4. **Emergency Escape**: Trigger Drone Bomb (`Z`) when cornered to detonate the Siphon Drone in a screen-clearing shockwave. The drone enters a 6-second HUD recharge bar before regenerating, creating a clear risk/reward choice (no drone shield or stealing while recharging).

### 6-Button Mega Drive Controller Mapping

| Button | Action | Gameplay Behavior |
| :--- | :--- | :--- |
| **D-Pad** | Move | Crisp 8-way movement with 3-frame ship banking (`Up`, `Level`, `Down`). |
| **A** | Speed / Thrusters | Cycles 3 ship speeds (`1: Precision`, `2: Cruise`, `3: Overdrive`) with distinct thruster flame length and brief speed HUD indicator. |
| **B** | Shoot / Charge | Tap to fire one shot; hold to charge the ship's forward emitter (visual + audio charge rise), release for a piercing **Plasma Charge Blast**. |
| **C** | Siphon Drone | Launches the drone forward to latch onto the nearest enemy, stealing its weapon into your arsenal (or upgrading an owned weapon up to Lv3). Press again to recall. While docked in front/beside the ship, the drone absorbs minor enemy shots. |
| **X** | Weapon Select | Cycles through all unlocked weapons in your arsenal (`PULSE`, `SPREAD`, `HOMING`, `ORBIT`, `MEGA`). |
| **Y** | Rapid Fire | Auto-fires the active weapon smoothly at its optimal fire rate while held. |
| **Z** | Drone Bomb | Detonates the Siphon Drone in an expanding shockwave that clears all enemy bullets and deals heavy screen-wide damage. Drone goes offline and visibly recharges over 6 seconds (`360 frames`). |
| **Start** | Pause / Skip | Pauses gameplay (freezes sim, dims screen, mutes BGM via `csb.PauseBGM`) or skips active cutscenes. |

*(3-button fallback note: if a 3-button pad is connected on hardware, `A` = Speed/Weapon Cycle, `B` = Fire/Charge, `C` = Drone, `A+C` = Drone Bomb.)*

### Stealable Weapon Arsenal (5 Classes, Lv1 to Lv3)
1. **PULSE** *(default)*: Fast forward twin plasma bolts; reliable DPS.
2. **SPREAD** *(stolen from Twin-Cannon Gunships & Railgun Strikers)*: Wide 3-to-5-way fan for crowd control.
3. **HOMING** *(stolen from Hunter-Seeker Drones)*: Tracking micro-missiles that curve toward off-axis threats.
4. **ORBIT** *(stolen from Armored Shield Carriers)*: Rotating energy spheres that shred close threats and add defensive coverage.
5. **MEGA BEAM** *(stolen from Dreadnought Core)*: Massive piercing beam lance that melts armor.

### Win & Loss Rules
- **Health & Lives**: 3 Lives, 3 Energy Shield pips per life (short 1-second invulnerability with rapid 2-frame blink on hit so the ship never vanishes). Shield carriers drop Shield/Power orbs.
- **Victory**: Destroy the Dreadnought Core in Act III -> Ending Cutscene + `_BURAM` high score save.
- **Defeat**: Lose all 3 lives -> brief Game Over screen with score + `_BURAM` save -> return to Title Screen.

---

## Visual art direction and placeholder-first pipeline

### Readability & Contrast Rules
- **Calm, layered backgrounds**: Backgrounds use cohesive mid/dark value ramps per Act so bright foreground ships, cyan/gold player shots, and bright coral-red enemy bullets read instantaneously at 60 FPS.
- **Zero visual noise**: Remove all old procedural girder clutter (`-ZIT` tiles) and remove the half-screen 3D floor. Every pixel on screen has a clear depth role.
- **Placeholder-First Craft**: In this vertical slice, all ships, portraits, wreckage, and cutscenes use clean, hand-crafted high-contrast geometric silhouettes (crisp dark outlines, 4-step shading ramps, clear directional noses, animated thruster/charge states) packed into the exact final CPAK bundles (`BOOT.PAK`, `CUTSCENE.PAK`, `ACT2.PAK`, `ACT3.PAK`, `BOSS.PAK`). When final pixel art is generated later via `game-art` (`image_generate` -> `sprite_normalize`), it drops straight into the same pack slots with zero gameplay code changes.

### Mega Drive 4x16 RGB333 Palette Allocation
- **Palette 0 (Background & Act Atmosphere)**: Dynamic per-act palette (`Cobalt Space` -> `Re-Entry Plasma` -> `Singularity Violet`), cycled smoothly during transitions and lightning flashes.
- **Palette 1 (Player, Siphon Drone & UI Text)**: Crisp white/silver/cyan hero ramp, thruster amber, and legible outlined HUD font.
- **Palette 2 (Enemy Fleet & Dreadnought Boss)**: High-contrast crimson, gunmetal steel, and glowing reactor yellow so hostiles separate cleanly from every act backdrop.
- **Palette 3 (Projectiles, Charge Glow, Explosions & Lightning)**: High-luminance coral/red enemy bullets (impossible to miss), incandescent white-cyan lightning, fiery explosion ramp, and gold pickups.

### Entity Animation Tags (for Drop-In Final Art)
- **Hero Starfighter (`48x32`)**: `bank_up`, `level_cruise`, `bank_down`, `charge_glow`
- **Siphon Drone (`16x16`)**: `orbit_spin` (4 frames), `latch_drain`, `bomb_flash`
- **Enemies**: `interceptor` (`32x24`), `gunship` (`32x32`), `seeker` (`16x16`, 2 frames), `carrier` (`32x32`), `striker` (`32x16`, charge telegraph), `wreckage` (`32x32`, tumbling)
- **Dreadnought Boss (`128x96`)**: 12 hardware sprites (4x3 grid) + pulsing exposed core
- **Singularity Black Hole (`96x96` Plane B animated region)**: 4-to-6 CD-streamed rotation frames + palette cycle + forked lightning overlay sprites

---

## Audio and music architecture (18 hardware channels, zero WAV tracks)

### 10-Channel YM2612 + PSG Soundtrack (`.cmml` -> `audio/csb`)
All 5 tracks are authored in `.cmml`, verified with `chibiten audio check` for exact barlines and consonance, and merged into one shared `.csb` sound bank:

| Song ID | Scene | Tempo & Key | Musical Character |
| :--- | :--- | :--- | :--- |
| `0` | **Intro Cutscene** | `98 BPM`, D Minor | Atmospheric FM strings, glassy E-piano pulse, crystalline bell motif, light restrained percussion. |
| `1` | **Title Fanfare** | `116 BPM`, D Minor / F Major | Heroic space-opera FM brass & bell melody with `@delay=3t` stereo echo, 4-note polyphonic chords, warm bass. |
| `2` | **Act I & II Stage Anthem** | `148 BPM`, E Minor | *Gaiares* / *Thunder Force IV* driving synth-rock: slap bass octave groove, cutting FM saw lead + stereo echo, 4-note organ stabs, 4-section arc (`A -> A' -> Bridge -> Chorus`). |
| `3` | **Act III Black Hole & Boss** | `166 BPM`, E Phrygian | High-intensity twin-lead FM guitar & saw metal, ominous dark power chords, double-kick FM drums. |
| `4` | **Ending / Victory** | `124 BPM`, E Major | Triumphant ascending brass and bell fanfare resolving cleanly over lush 4-note chords. |

### 8-Channel Stereo RF5C164 PCM SFX (`sfx_synthesize` -> `audio/pcm` CPCM Bank)
Synthesized via `sfx_synthesize` (tuned to E minor / D minor) and packed into `SFX_PCM.BIN` via `pcm.BuildBank`:

| Slot | Cue | Channel Strategy | Trigger |
| :--- | :--- | :--- | :--- |
| `0` | `laser` | Ch 0 | Weapon fire |
| `1` | `charge_blast` | Ch 1 | Released `B` Charge Shot |
| `2` | `siphon` | Ch 1 | Siphon Drone launch / lock-on / steal |
| `3` | `explosion` | Ch 2..5 (round-robin, stereo-panned by screen X) | Enemy & boss destruction |
| `4` | `drone_bomb` | Ch 6 (full stereo) | `Z` Drone Bomb shockwave |
| `5` | `thunder` | Ch 6 (stereo-panned) | Act III Black Hole forked lightning strike |
| `6` | `warp_radio` | Ch 7 | Hyperspace warp boom & cutscene radio alert |
| `7` | `boss_roar` | Ch 7 | Dreadnought emergence & phase shift |

---

## Scene flow, HUD, and Chibiten Tier-1 architecture

### Scene State Machine
`stateIntro` -> `stateTitle` -> `stateAct1` -> `stateAct2` -> `stateAct3` -> `stateBoss` -> `stateEnding` (plus `statePause` overlay and `stateGameOver`).

### Clean HUD Layout (Top 2 Rows Only, Zero Playfield Overlap)
- **Row 0**: `SCR:000000  WPN:PULSE 1  SPD:2  SH:3 LV:3`
- **Row 1**: Left: `DRONE:[====]` (solid ready bar or recharging progress bar after `Z` Bomb) + `CHG:[===]` when holding `B`. Right: `BOSS:[########]` during Act III Boss Fight.

### Chibiten Engine & Performance Guarantees
- **Layout**: `layout = "2m"` (256 KB Word RAM for Main-CPU, full-speed IR optimization, zero `-Os` throttling, zero per-frame Word RAM `DMNA` handoffs).
- **100% Tier-1 APIs**: `chibiten`, `input` (6-button), `disc` (`OpenPack` + `Prefetcher`), `audio/csb`, `audio/pcm`, `sram`. Zero `hw/mcd` or `internal/hal/reg` imports in game code.
- **Locked 60 FPS Budget**:
  - Compact inner collision loops (early-out active checks, zero nested `nearestHostile` calls per frame).
  - Active-display VBlank DMA limited strictly to small dirty updates (HUD tiles, occasional Black Hole animation frame swap well under 2 KB/VBlank) -> **0 VBlank spills** verified in automated 600+ frame headless progression tests.
- **Verification**:
  - `chibiten audio check` on all 5 `.cmml` songs.
  - Headless progression test walking `Intro -> Title -> Act I -> Act II -> Act III -> Boss -> Ending` with `VBlankSpillCount() == 0` and `_BURAM` round-trip verification.
  - Full repo `go test -count=1 ./...`, `golangci-lint run ./...`, `addlicense`, Sega CD ISO build, and live playtest in `ares --system "Mega CD"`.
