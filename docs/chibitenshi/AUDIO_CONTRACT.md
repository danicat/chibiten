# Chibi Tenshi — Audio Production Contract

**Owner:** Lead Audio Director  
**References:** `docs/chibitenshi/ARCHITECTURE.md` (Section 3.3), `docs/chibitenshi/gdd/04_art_and_audio_direction.md` (Sections 5 & 6), `plugin/chibiten/skills/chibiten-sound/SKILL.md`

---

## 1. Locked Shared Instrument Bank (`examples/chibitenshi/audio/chibitenshi_instruments.cmml`)

Every song file (all 12 `.cmml` scores) MUST begin with `import "chibitenshi_instruments.cmml"`.
Never define extra `inst fm`, `inst psg`, `macro`, or `sfx` blocks inside individual song files, so `FMPatches`, `PSGPatches`, `Macros`, and `SFX` tables remain 100% byte-identical across all 12 songs during `.csb` merging.

### 1.1 FM Patches (14 total, fixed order)
Fixed drum patches first (`0..3`), followed by the 10 melodic/harmonic voices (`4..13`), preserving every name used by the 3 baseline songs:
1. `ym2612_kick` (`preset = ym2612_kick`)
2. `ym2612_snare` (`preset = ym2612_snare`)
3. `ym2612_tom` (`preset = ym2612_tom`)
4. `ym2612_hat` (`preset = ym2612_hat`)
5. `warm_bass` (`preset = ym2612_bass`, `fb = 5`)
6. `slap_bass` (`preset = ym2612_slap_bass`, `fb = 6`, `op1 { tl = 20, d1r = 14 }`)
7. `angel_bell` (`preset = ym2612_bell`, `fb = 4`, `ams = 1`, `pms = 2`)
8. `hero_brass` (`preset = ym2612_brass`, `fb = 6`, `ams = 1`, `pms = 2`)
9. `joy_saw` (`preset = ym2612_saw_lead`, `fb = 6`, `ams = 1`, `pms = 2`)
10. `sky_epiano` (`preset = ym2612_epiano`, `fb = 3`) *(GDD-04 `dx_epiano`)*
11. `angel_organ` (`preset = ym2612_organ`, `fb = 2`) *(GDD-04 `ch3_organ`)*
12. `cloud_strings` (`preset = ym2612_strings`, `fb = 4`) *(GDD-04 `lush_strings`)*
13. `sky_flute` (`preset = ym2612_flute`, `fb = 3`, `pms = 2`)
14. `clock_vibe` (`preset = ym2612_bell`, bright detuned clockwork/aurora vibraphone variant)

### 1.2 PSG Patches (5 total, fixed order)
1. `psg_sparkle` (`preset = psg_arp`, `env = [13, 10, 8, 6, 4, 2, 1, 0]`, `arp = [0, 7, 12]`) *(GDD-04 `psg_arp`)*
2. `psg_chime` (`preset = psg_bell`, `env = [12, 9, 6, 4, 2, 1, 0]`) *(GDD-04 `psg_bell`)*
3. `psg_hats` (`preset = psg_hat`)
4. `psg_open_hat` (`preset = psg_open_hat`)
5. `psg_swoosh` (`preset = psg_laser`)

### 1.3 Live YM2612 TL Macros (4 total, fixed order)
1. `bright_swell` (`op1.tl`, `[30, 26, 22, 18, 16, 18, 22, 26]`, `rate = 2t`, `loop = 0`)
2. `warm_shimmer` (`op1.tl`, `[28, 26, 24, 22, 24, 26]`, `rate = 3t`, `loop = 0`)
3. `brass_stab` (`op1.tl`, snappy attack bite for Stage 2/Boss brass hits)
4. `crystal_shimmer` (`op1.tl`, gentle shimmer for Stage 4 aurora/clockwork bells)

---

## 2. Master 12-Song Index Table (`tools/bakeaudio/main.go` & `music.go`)

| CSB ID | Go Constant (`music.go`) | File (`examples/chibitenshi/audio/`) | Key | BPM | Bars | Mode |
| :---: | :--- | :--- | :--- | :---: | :---: | :---: |
| `0` | `songTitle = 1` | `title_tenshis_cloud.cmml` *(preserved)* | F Major | 118 | 16 | `@loop` |
| `1` | `songStage1 = 2` (`songStage = 2`) | `stage_sky_dash.cmml` *(preserved)* | D Major | 142 | 16 | `@loop` |
| `2` | `songStageClear = 3` (`songVictory = 3`) | `victory_reunion.cmml` *(preserved)* | D Major | 132 | 3 | One-off |
| `3` | `songCutscene = 4` | `story_sanctuary.cmml` | F Major | 98 | 16 | `@loop` |
| `4` | `songStage2 = 5` | `stage2_windmills.cmml` | G Major | 136 | 24 | `@loop` |
| `5` | `songStage3 = 6` | `stage3_harbor.cmml` | E Minor / G Major | 134 | 24 | `@loop` |
| `6` | `songStage4 = 7` | `stage4_caverns.cmml` | A Minor / C Major | 146 | 24 | `@loop` |
| `7` | `songStage5 = 8` | `stage5_clocktower.cmml` | D Minor -> D Major | 152 | 32 | `@loop` |
| `8` | `songBoss = 9` | `boss_battle.cmml` | D Minor | 156 | 24 | `@loop` |
| `9` | `songFinalBoss = 10` | `final_boss_nemu.cmml` | E Minor / Phrygian | 166 | 32 | `@loop` |
| `10` | `songGameOver = 11` | `game_over.cmml` | D Minor | 78 | 4 | One-off |
| `11` | `songEnding = 12` | `ending_five_chimes.cmml` | D Major | 126 | 32 | `@loop` |

---

## 3. Master 23-SFX Index Table (`chibitenshi_instruments.cmml` & `music.go`)

- `0..7` (`sfxJump = 1` .. `sfxStart = 8`): Preserved verbatim from baseline `chibitenshi_instruments.cmml`.
- `8..22` (`sfxHaloThrow = 9` .. `sfxUpgradeGet = 23`):
  - `8`: `"halo_throw"` (`sfxHaloThrow = 9`, alias `sfxPurrWave = 9`, prio 7; `angel_bell` + `psg_sparkle` golden boomerang whoosh-chime)
  - `9`: `"enemy_bonk"` (`sfxEnemyBonk = 10`, prio 8)
  - `10`: `"enemy_defeat"` (`sfxEnemyDefeat = 11`, prio 8)
  - `11`: `"orb_reflect"` (`sfxOrbReflect = 12`, prio 8)
  - `12`: `"player_hurt"` (`sfxPlayerHurt = 13`, prio 10)
  - `13`: `"bounce_cloud"` (`sfxBounceCloud = 14`, prio 6)
  - `14`: `"bell_switch"` (`sfxBellSwitch = 15`, prio 9)
  - `15`: `"gate_open"` (`sfxGateOpen = 16`, prio 9)
  - `16`: `"checkpoint"` (`sfxCheckpoint = 17`, prio 9)
  - `17`: `"boss_hit"` (`sfxBossHit = 18`, prio 9)
  - `18`: `"boss_defeat"` (`sfxBossDefeat = 19`, prio 10)
  - `19`: `"text_blip"` (`sfxTextBlip = 20`, prio 3)
  - `20`: `"tunnel_deny"` (`sfxTunnelDeny = 21`, prio 5)
  - `21`: `"claw_scratch"` (`sfxClawScratch = 22`, prio 7; `fm ym2612_hat` triple-claw transient snap + `psg psg_swoosh` `920Hz->280Hz:95ms @curve=exp` — 1 FM + 1 PSG for Z80 2-slot parity)
  - `22`: `"upgrade_get"` (`sfxUpgradeGet = 23`, prio 10; `hero_brass` + `psg_sparkle` `D5->F#5->A5->D6->F#6`, `420ms`)

---

## 4. Universal Composition & Validation Guardrails

1. Keep `psg3` idle in all 12 songs for zero-ducking SFX.
2. Include `noise psg_hats:` (even a silent rest bar if tacet, as in `game_over.cmml`) and avoid introducing undeclared drum/PSG presets so every compiled `.csb` has identical `FMPatches`, `PSGPatches`, and `Macros`.
3. Use all active YM2612 FM channels (`fm1..fm6`, including 4-note FM3 Special Mode chords `[...]` and `@delay=3t` stereo echo or twin harmony on `fm4`) + `psg1`/`psg2`/`noise`.
4. Respect voice-leading rules: zero sustained minor 2nds (`diff == 1`), zero flat 9ths (`(upper - lower) % 12 == 1`), zero simultaneous natural/altered 5ths. Tie cross-bar sustains with `~`, use `@staccato` + explicit `R:8`/`R:16` release gaps on Ch3 chord stabs.
5. Every song MUST pass `go run ./cmd/chibiten audio check <file>` with zero errors.
6. Every `.go` file MUST start with the exact 13-line Apache-2.0 header (`// Copyright 2026 Daniela Petruzalek`).
