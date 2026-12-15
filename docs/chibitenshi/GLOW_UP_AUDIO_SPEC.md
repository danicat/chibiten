# Chibi Tenshi Glow-Up — Audio Specification

**Owner:** Lead Audio Composer (Domain 2)
**Parent Spec:** `docs/chibitenshi/GLOW_UP_MASTER_SPEC.md` (Playtest Issues #5 and #6)
**Skill Reference:** `/Users/petruzalek/.gemini/config/plugins/chibiten/skills/chibiten-sound/SKILL.md`

---

## 1. Goals & Playtest Issue Closure

1. **Stable, Musical Volume Across Every Song (Issue #5)**: Eliminate second-half volume spikes and harsh FM overdrive. Normalize YM2612 modulator TL macros, PSG envelopes, and per-channel BGM dynamics so perceived loudness stays balanced across Act 1, Act 2, and Act 3.
2. **60s–90s Loop Duration with 3-Act Structure (Issue #5)**: Expand and recompose all 5 gameplay stage themes and both boss themes to **60–90 seconds per loop** (target **67s–73s**) with three unmistakable musical acts:
   - **Act 1 (Exposition)**: Signature biome motif, primary lead timbre, and foundational groove.
   - **Act 2 (Development & Contrast)**: Harmonic modulation (relative minor/major or subdominant), fresh lead/pad orchestration (`sky_flute`, `cloud_strings`, `angel_bell`, `sky_epiano`), and rhythmic contrast at steady balanced volume.
   - **Act 3 (Climax & Turnaround)**: Thematic payoff with twin-lead harmonies or counter-melody interplay and a seamless loop turnaround — achieved through orchestration and register, never by blasting volume.
3. **Brand-New Original Stage 2 Theme (Issue #6)**: Replace `stage2_windmills.cmml` completely with an original composition that shares **zero** melody, rhythm, bass formula, or lead timbre with Stage 1 (`stage_sky_dash.cmml`).
4. **New Glow-Up SFX**: Append `sfxBossWarning` (`boss_warning`, CSB SFX 23, Go const 24) and `sfxAbilityUnlock` (`ability_unlock`, CSB SFX 24, Go const 25) to `chibitenshi_instruments.cmml` and `music.go`, keeping all existing song IDs (`0..11`) and SFX IDs (`0..22`) 100% backward-compatible.

---

## 2. Shared Instrument Bank & Volume Normalization Contract

File: `examples/chibitenshi/audio/chibitenshi_instruments.cmml`

All 12 `.cmml` song files MUST begin with `import "chibitenshi_instruments.cmml"` and MUST NOT define extra `inst fm`, `inst psg`, `macro`, or `sfx` blocks. Keep the exact 14 FM patches (`0..13`), 7 PSG patches (`0..6`), and 4 macros (`0..3`) in their existing order so `.csb` merging has 100% byte-identical tables.

### 2.1 Macro & PSG Envelope Normalization
Soften harsh modulator TL minima and loud PSG envelopes:
- `bright_swell`: `target = op1.tl`, `steps = [30, 28, 26, 24, 22, 24, 26, 28]`, `rate = 2t`, `loop = 0` (raised floor from `16` to `22` to prevent chorus gain spikes).
- `brass_stab`: `target = op1.tl`, `steps = [20, 22, 24, 26, 28]`, `rate = 1t` (raised attack floor from `12` to `20`).
- `warm_shimmer`: `target = op1.tl`, `steps = [28, 26, 24, 22, 24, 26]`, `rate = 3t`, `loop = 0`.
- `crystal_shimmer`: `target = op1.tl`, `steps = [26, 24, 22, 20, 22, 24, 26, 28]`, `rate = 2t`, `loop = 0`.
- `psg_sparkle`: `env = [11, 9, 7, 5, 4, 2, 1, 0]`, `arp = [0, 7, 12]`.
- `psg_chime`: `env = [10, 8, 6, 4, 2, 1, 0]`.

### 2.2 Strict BGM Mixing Ceiling (Zero `@ff` / `@fff` in BGM!)
To guarantee flat, pleasant perceived loudness across Act 1, Act 2, and Act 3:
- **`@ff` and `@fff` are FORBIDDEN in all BGM `arrange` blocks.** (Atomic SFX in `chibitenshi_instruments.cmml` may retain `@ff` so gameplay cues punch through cleanly.)
- **Per-channel ceilings in BGM**:
  - `fm1` (Bass): `@mf` in Act 1 & Act 2, max `@f` in Act 3.
  - `fm2` (Primary Lead): `@f` in Act 1 & Act 3, `@mf` in Act 2.
  - `fm3` (4-Note Special Mode Chords): `@mp` across all acts (4 summed operators stay warm without crowding leads).
  - `fm4` (Stereo Echo / Strings / Twin Lead):
    - Delay echo (`@delay=3t`): `@vol=-26` (never louder than `-24`).
    - Strings / Pad (Act 2): `@mp`.
    - Twin-Lead Harmony (Act 3): `@mf` (so `fm2 @f` + `fm4 @mf` matches Act 1 energy without spiking).
  - `fm5` (Counter-Melody): `@mp` in Act 2, `@mf` in Act 1 & Act 3.
  - `psg1` (Arpeggios): `@p` in Act 2, `@mp` in Act 1 & Act 3.
  - `psg2` (Chimes / Pings): `@p` or `@mp` max.
  - `psg3`: Always idle for zero-ducking SFX.
  - `noise`: Always include `noise psg_hats:` in every song.

### 2.3 New Atomic SFX (Appended at IDs 23 and 24)
Preserve SFX IDs `0..22` verbatim. Append:
- **CSB SFX 23 (`sfxBossWarning = 24`)**: `sfx "boss_warning"` (`prio = 10`) — dramatic low brass/bell gate-seal tolling chime (`fm hero_brass` low ominous descending fifth/octave + `psg psg_chime` resonating warning bell).
- **CSB SFX 24 (`sfxAbilityUnlock = 25`)**: `sfx "ability_unlock"` (`prio = 10`) — joyful ascending harp/bell arpeggio fanfare (`fm angel_bell` + `psg psg_sparkle` ascending D-major 9th arpeggio).

---

## 3. Master Track Schedule (60s–90s Gameplay & Boss Tracks)

Formula: `Duration (s) = Bars * 240 / BPM` (4/4 time).

| CSB ID | Go Const | File | Key (Act 1 / Act 2) | BPM | Bars | Target Dur | Mode |
| :---: | :--- | :--- | :--- | :---: | :---: | :---: | :---: |
| `0` | `songTitle = 1` | `title_tenshis_cloud.cmml` | F Major | 118 | 16 | 32.54 s | `@loop` (tame `@ff` -> `@f`) |
| `1` | `songStage1 = 2` | `stage_sky_dash.cmml` | D Major / B Minor & G Major | 142 | **40** | **67.61 s** | `@loop` |
| `2` | `songStageClear = 3` | `victory_reunion.cmml` | D Major | 132 | 3 | 5.45 s | One-off (unchanged) |
| `3` | `songCutscene = 4` | `story_sanctuary.cmml` | F Major | 98 | 16 | 39.18 s | `@loop` (unchanged) |
| `4` | `songStage2 = 5` | `stage2_windmills.cmml` | **F Major / D Minor & Bb Major** | **124** | **36** | **69.68 s** | `@loop` (**BRAND NEW**) |
| `5` | `songStage3 = 6` | `stage3_harbor.cmml` | E Minor / G Major & C Major | 134 | **40** | **71.64 s** | `@loop` |
| `6` | `songStage4 = 7` | `stage4_caverns.cmml` | A Minor / C Major & F Major | 146 | **44** | **72.33 s** | `@loop` |
| `7` | `songStage5 = 8` | `stage5_clocktower.cmml` | D Minor / D Major / D Minor | 152 | **44** | **69.47 s** | `@loop` |
| `8` | `songBoss = 9` | `boss_battle.cmml` | D Minor / G Minor & Eb Major | 156 | **44** | **67.69 s** | `@loop` |
| `9` | `songFinalBoss = 10` | `final_boss_nemu.cmml` | E Minor-Phrygian / A Minor | 166 | **48** | **69.40 s** | `@loop` |
| `10` | `songGameOver = 11` | `game_over.cmml` | D Minor | 78 | 4 | 12.31 s | One-off (unchanged) |
| `11` | `songEnding = 12` | `ending_five_chimes.cmml` | D Major | 126 | 32 | 60.95 s | `@loop` (tame `@ff` -> `@f`) |

---

## 4. Detailed 3-Act Blueprints

### 4.1 Stage 1 — `stage_sky_dash.cmml` (D Major, 142 BPM, 40 bars = 67.61s)
- **Act 1 (Bars 1–12, Exposition)**: `stage_a` (4) -> `stage_a2` (4) -> `stage_a3` (4). Keep Paprika's signature joyful D-major `hero_brass` motif (`F#5-A5-B5-A5...`), funky `slap_bass`, `angel_organ` stabs, and `sky_epiano`/`angel_bell` answers. `stage_a3` extends the exposition with a playful syncopated call-and-response turnaround into Act 2.
- **Act 2 (Bars 13–24, Development)**: `stage_b1` (4) -> `stage_b2` (4) -> `stage_b3` (4). Modulate into warm B Minor / G Major / E Minor; shift `fm2` to `sky_flute` (or soft `angel_bell`), `fm4` to legato `cloud_strings`, `fm5` to `sky_epiano` arpeggios, lighter bridge drums, building on `stage_b3` over A7 back into D Major.
- **Act 3 (Bars 25–40, Climax & Turnaround)**: `stage_c1` (4) -> `stage_c2` (4) -> `stage_c3` (4) -> `stage_turn` (4). Soaring D-major payoff with `hero_brass` (`@f`, `@macro(bright_swell)`), `joy_saw` twin-harmony (`@mf`) on `fm4`, `angel_bell` counter-melody (`@mf`), `psg2` chimes (`@mp`), and a crisp 4-bar cadence/turnaround looping seamlessly back to Bar 1.

### 4.2 Stage 2 (BRAND NEW) — `stage2_windmills.cmml` (F Major, 124 BPM, 36 bars = 69.68s)
- **Strict Anti-Overlap Rule**: ZERO `slap_bass`, ZERO `hero_brass`, ZERO `joy_saw`! Do NOT reuse any melodic motif, chord progression, or slap-bass rhythm from Stage 1.
- **Identity**: Sunlit windmill valley folk / baroque-fusion groove (`124 BPM`, F Major). Walking/bouncing `warm_bass`, airy `sky_flute` primary lead, sparkling `angel_bell` & `sky_epiano` harpsichord-style counter-arpeggios, warm `angel_organ` & `cloud_strings` 4-note chords, and a breezy brushed/syncopated acoustic-feel FM drum groove with light tom accents.
- **Act 1 (Bars 1–12, Sunlit Windmill Exposition)**: `wm_a1` (4) -> `wm_a2` (4) -> `wm_a3` (4). Catchy, lilting F-major folk-baroque `sky_flute` theme with dotted rhythms and Baroque leaps (`C5-F5-G5-A5...`), `warm_bass` melodic walking line, `sky_epiano` baroque counter-figurations, `angel_bell` echo/harmonies.
- **Act 2 (Bars 13–24, Golden Valley Development)**: `wm_b1` (4) -> `wm_b2` (4) -> `wm_b3` (4). Modulate to D Minor -> Bb Major -> C7. Hand the lead to `angel_bell` (`@mf` with `warm_shimmer`) over `cloud_strings` (`@mp`) and baroque `sky_epiano` harpsichord 16th-note runs, with half-time percussion that builds smoothly into Act 3.
- **Act 3 (Bars 25–36, Harvest Breeze Climax & Turnaround)**: `wm_c1` (4) -> `wm_c2` (4) -> `wm_turn` (4). Triumphant F-major return: `sky_flute` (`@f`) + `angel_bell` (`@mf`) twin-lead in 3rds/6ths, dancing `sky_epiano` counter-line, sparkling `psg1`/`psg2` chimes (`@mp`), and a graceful C7 -> F turnaround to Bar 1.

### 4.3 Stage 3 — `stage3_harbor.cmml` (E Minor / G Major, 134 BPM, 40 bars = 71.64s)
- **Act 1 (Bars 1–12, Harbor Nocturne Exposition)**: `harbor_a1` (4) -> `harbor_a2` (4) -> `harbor_a3` (4). E-minor pentatonic `sky_flute` lead, `warm_bass` pedal fifths, `sky_epiano` koto stabs, galloping FM6 toms.
- **Act 2 (Bars 13–24, Moonlit Reflection & Koto Breakdown)**: `harbor_b1` (4) -> `harbor_b2` (4) -> `harbor_b3` (4). Shift to luminous G Major / C Major with `angel_bell` lead, `cloud_strings` swells, and an extended plucked `sky_epiano` koto 16th-note showcase over tom-driven percussion.
- **Act 3 (Bars 25–40, Lantern Festival Climax & Turnaround)**: `harbor_c1` (4) -> `harbor_c2` (4) -> `harbor_c3` (4) -> `harbor_turn` (4). Soaring E-minor/G-major payoff with `sky_flute` (`@f`) + `hero_brass`/`angel_bell` harmony (`@mf`), rich tom fills, shimmering PSG lantern chimes (`@mp`), and clean B7 -> Em turnaround.

### 4.4 Stage 4 — `stage4_caverns.cmml` (A Minor / C Major, 146 BPM, 44 bars = 72.33s)
- **Act 1 (Bars 1–16, Crystal Shmup Exposition)**: `cav_a1` (4) -> `cav_a2` (4) -> `cav_a3` (4) -> `cav_pre` (4). High-velocity A-minor `clock_vibe` lead, driving `:16` `slap_bass`, `sky_epiano` crystal chords, and crisp `hero_brass` stabs.
- **Act 2 (Bars 17–28, Aurora Sanctuary Development)**: `cav_b1` (4) -> `cav_b2` (4) -> `cav_b3` (4). Luminous C-Major / F-Major modulation with `angel_bell` (`@mf`, `crystal_shimmer`), `cloud_strings` (`@mp`), and `sky_flute` counter-melody before pivoting via E7 back to A Minor.
- **Act 3 (Bars 29–44, Prism Overdrive & Turnaround)**: `cav_c1` (4) -> `cav_d_break` (4, asymmetric `3+3+3+3+4` shmup drum-break showcase!) -> `cav_c2` (4) -> `cav_turn` (4). Twin-lead `clock_vibe` (`@f`) + `joy_saw` (`@mf`), sparkling `:16` PSG crystal arps (`@mp`), and tight E7 -> Am loop turnaround.

### 4.5 Stage 5 — `stage5_clocktower.cmml` (D Minor -> D Major -> D Minor, 152 BPM, 44 bars = 69.47s)
- **Act 1 (Bars 1–16, Clocktower Ascent Exposition)**: `clk_intro` (4) -> `clk_a1` (4) -> `clk_a2` (4, Baroque harpsichord `:16` runs) -> `clk_pre` (4, dominant lift to A7). Twin `joy_saw` leads (`@f` / `@mf`), cathedral `angel_organ`, tolling `clock_vibe` bells.
- **Act 2 (Bars 17–28, Heroic D-Major Development)**: `clk_bridge_motif` (4, quoting Paprika's Motif!) -> `clk_bridge2` (4) -> `clk_bridge3` (4, warm `cloud_strings` + `sky_flute` sky reflection pivoting via A7 back to D Minor).
- **Act 3 (Bars 29–44, Neoclassical Climax & Turnaround)**: `clk_chorus1` (4) -> `clk_chorus2` (4) -> `clk_cadenza` (4, twin Baroque runs & clockwork bell tolls) -> `clk_outro` (4, grand turnaround to Bar 1).

### 4.6 Boss Battle — `boss_battle.cmml` (D Minor, 156 BPM, 44 bars = 67.69s)
- **Act 1 (Bars 1–16, Confrontation Exposition)**: `boss_intro` (4) -> `boss_a1` (4) -> `boss_a2` (4) -> `boss_a3` (4). Fierce syncopated D-minor `hero_brass` (`@f`), `slap_bass`, `angel_organ` stabs, `clock_vibe` off-beat accents.
- **Act 2 (Bars 17–28, Tactical Breakdown & Modulation)**: `boss_b1` (4) -> `boss_b2` (4) -> `boss_b3` (4). Modulate through G Minor -> Eb Major -> C#dim7 -> A7 with `clock_vibe` ticking, `cloud_strings` tension, and a driving snare/tom build.
- **Act 3 (Bars 29–44, Full-Power Showdown & Turnaround)**: `boss_c1` (4) -> `boss_d_duel` (4, gear-grinding tom duel) -> `boss_c2` (4) -> `boss_turn` (4). Twin `hero_brass` (`@f`) + `joy_saw` (`@mf`) harmony, crisp PSG tension pings (`@mp`), and seamless A7 -> Dm turnaround.

### 4.7 Final Boss (Count Nemu) — `final_boss_nemu.cmml` (E Minor / E Phrygian, 166 BPM, 48 bars = 69.40s)
- **Act 1 (Bars 1–16, Phrygian Overdrive Exposition)**: `nemu_intro` (4) -> `nemu_a1` (4) -> `nemu_a2` (4) -> `nemu_a3` (4). Relentless `:16` Phrygian bass, blazing twin `joy_saw` leads (`@f` / `@mf`), cathedral `angel_organ`, and Count Nemu's signature **Alarm-Bell Motif (`E5-F5-E5-B4`)** punctuating every 4th bar.
- **Act 2 (Bars 17–32, Midnight Clockwork Development)**: `nemu_b1` (4) -> `nemu_b2` (4) -> `nemu_clock1` (4) -> `nemu_clock2` (4). Modulate through A Minor / F Major / C Major with haunting `angel_bell` & `cloud_strings` counterpoint, ticking `n_beat_clock` drums, and rising harmonic tension back to B7 -> Em.
- **Act 3 (Bars 33–48, Lord of Naptime Finale & Turnaround)**: `nemu_c1` (4) -> `nemu_c2` (4) -> `nemu_c3` (4) -> `nemu_finale` (4). Peak neoclassical overdrive with twin `joy_saw` leads (`@f` / `@mf`), `angel_bell` alarm tolls, overdrive drums, and clean B7 -> Em turnaround.

---

## 5. Baking, Validation & Hardware Budget Contract

- **ROM Size Ceiling**: Total merged CSB1 sound bank MUST stay strictly `<= 65,536 bytes` (64 KB hard ceiling in `tools/bakeaudio/main.go`). Keep patterns structured and reusable so all 12 songs + 25 SFX fit comfortably.
- **Voice-Leading Guardrails**: Zero sustained minor 2nds (`diff == 1`), zero flat 9ths (`(upper - lower) % 12 == 1`), zero simultaneous natural/altered 5ths. Remember `psg_sparkle` has hardware `arp = [0, 7, 12]` (so keep `psg1` notes strictly consonant with the chord).
- **Mandatory Validation Commands**:
  1. `go run ./cmd/chibiten audio check examples/chibitenshi/audio/<file>.cmml` — zero errors, zero warnings.
  2. `go run ./examples/chibitenshi/tools/bakeaudio` — updates `examples/chibitenshi/soundbank.go` and prints per-song durations & total ROM size.
  3. `go test -v ./examples/chibitenshi/tools/bakeaudio/...` — verifies 12 songs, 25 SFX, 100% patch/macro/SFX parity, 60s–90s durations for Stages 1–5 + Boss + Final Boss, and ROM size <= 64 KB.
