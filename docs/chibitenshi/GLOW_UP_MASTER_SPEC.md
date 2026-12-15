# Chibi Tenshi — Complete Glow-Up Master Specification

This master specification governs the 50-agent hierarchical `swarm-coding` redesign of **Chibi Tenshi** (`examples/chibitenshi/`). Every Domain Lead and Specialist must adhere to the contracts, shared constants, hardware budgets, and disjoint file ownership defined here.

---

## 1. Playtest Bug Closure Matrix (All 19 Issues)

| # | Playtest Issue | Owner Domain | Concrete Resolution |
| :--- | :--- | :--- | :--- |
| 1 | Sprites lack polish & consistent art direction | Domain 1 (Art) | Unified 1992 Sega Mega Drive anime style (*Magical Taruruto-kun* / *Monster World IV*): consistent 1px dark selout outlines, 2-step cel shading, shared eye-preserving downsample pipeline across all cast, enemies, bosses, and tiles. |
| 2 | Paprika Angel form too big vs. other sprites | Domain 1 (Art) | Resize Paprika Angel (Cat-Girl) form from `64x64` (64 tiles) to **`48x48` (`6x6` tiles = 36 tiles/frame, 1,152 B/frame)** so she harmonizes with Pure Cat (`40x32`, 20 tiles) and companions (`40x32`, 20 tiles). |
| 3 | Paprika flying in Angel form shouldn't be standing | Domain 1 (Art) + Domain 3 (Gameplay) | Author dedicated **horizontal/arched flying & flutter-glide poses** (tucked legs, angled torso, beating angel wings, flowing ribbon) for `girlJump` / `girlFlutter` frames and drive them during airborne glide/flight. |
| 4 | Little incentive to use Angel form (Cat form superior) | Domain 3 (Gameplay) | Rebalance forms with distinct, indispensable roles: Angel form gets brisk walk (`2.65 px/f`), true horizontal hover-flight (`3.0 px/f` air cruise), superior Halo Boomerang (ranged combat, aerial enemies, distant Bell Switches, projectile reflect, treat magnet), and Seraph Wave. Pure Cat specializes in `24px` Cat-Tunnels, ground sprint (`3.25 px/f`), high vertical jump/pounce, and close-quarters Claw Scratch / paper-ball carry. |
| 5 | Music repetitive & abuses volume in second part; needs 60–90s 3-act arc | Domain 2 (Audio) | Normalize FM Total Level (TL) and PSG volume envelopes across all sections (stable perceived loudness, zero second-half volume spikes). Recompose stage & boss tracks to **60s–90s** with explicit **3-Act structure** (Act 1 Exposition -> Act 2 Contrasting Development/Bridge -> Act 3 Soaring Climax & Turnaround). |
| 6 | Stage 2 music is a re-hash of Stage 1 | Domain 2 (Audio) | Compose a brand-new, original Stage 2 theme (`stage2_windmills.cmml`) with distinct key (F Major), tempo (`124 BPM`), breezy folk-waltz/swing groove, and flute/bell/harpsichord palette. |
| 7 | Level design has mismatched styles fighting each other | Domain 1 (Art) + Domain 4 (Levels) | Harmonize all 5 biome tilesets (Pal 0 sky/parallax + Pal 3 foreground terrain/props) under one cohesive 16-bit painterly anime style with calm low-contrast backdrops and crisp foreground silhouettes. |
| 8 | Text parts visually unappealing -> JRPG character frames & animations | Domain 1 (Art) + Domain 6 (Story/UI) | Build an authentic 16-bit JRPG dialogue box: beveled ornamental frame, speaker nameplate tab, **32x32 (`4x4` tile) framed character portrait** with live 2-frame talking/blink animation synced to typewriter cadence, plus animated advance chevron. |
| 9 | Stages too short and lack variety | Domain 4 (Levels) | Expand all 5 stages to **`240–300` tiles wide × `48` tiles tall** (`1920–2400 px × 384 px`) with distinct 3-act level architecture (Intro -> Multi-path Horizontal+Vertical Exploration -> Climax Gauntlet -> Boss Approach Hallway). |
| 10 | Boss battle transition sudden / looks like a glitch | Domain 5 (Bosses) + Domain 4 (Levels) | Add a telegraphed **Boss Approach Hallway & Gate**, smooth camera pan (`2 px/f`) into the arena, gate-seal rumble + `sfxBossWarning`, BGM fade/stop, dramatic boss entrance animation, JRPG pre-boss portrait banter, and smooth boss HP bar fill before combat starts. |
| 11 | Stage 2 misses a boss; bosses are repetitive | Domain 5 (Bosses) + Domain 1 (Art) | Add **Stage 2 Boss: Queen Honeybell** (`bossHoneybell = 4`) with unique honeycomb-shield, wind-updraft, and nectar-wave mechanics. Overhaul King Grumblepuff, Captain Ticktock, and Count Nemu with 3 distinct telegraphed patterns each and clear Angel/Cat form counterplay. |
| 12 | Upgrades come too fast and too easily | Domain 3 (Gameplay) + Domain 4 (Levels) | Remove free main-path NPC handouts. Gate the 4 abilities behind **Stage boss clears & hidden Star Shrine exploration chests** requiring Star Treat thresholds or Cat-Tunnel + Angel-Flight puzzles. |
| 13 | Shoyu and Sophie shouldn't appear in every stage & boss fight | Domain 6 (Story/UI) + Domain 4 (Levels) + Domain 5 (Bosses) | Make companion presence optional per stage (`shoyuX < 0` / `sophieX < 0` disables them). Stage 1: Shoyu rescue/reunion; Stage 2: Solo Paprika; Stage 3: Sophie harbor beat; Stage 4: Solo Paprika; Stage 5: Full trio reunion at finale. Remove forced boss-sideline appearances on Stages 2–4. |
| 14 | Shoyu and Sophie sprites lack consistency | Domain 1 (Art) | Re-author and re-bake Shoyu and Sophie under the exact same unified art direction, outline thickness, eye preservation, and `40x32` scale as Paprika Pure Cat. |
| 15 | Stage progression unlocks abilities & encourages exploration | Domain 3 (Gameplay) + Domain 4 (Levels) | Place optional Star Shrines, high sky alcoves (Angel Flight / Twin Halo), and secret low tunnels (Pure Cat / Pounce Lunge) in every stage, rewarding exploration and replayability. |
| 16 | Vertical scrolling as well as horizontal scrolling | Domain 4 (Levels) | Upgrade stages to `48` tiles tall (`384 px`, `MaxCamY = 160 px`) with smooth `camY` camera tracking and 68K-safe bidirectional Plane A column + row streaming on `PlaneSize64x32` (zero extra VRAM!). |
| 17 | More parallax scrolling without breaking background animation | Domain 4 (Levels) | Upgrade every stage to **5–7 Plane B horizontal parallax bands** plus subtle vertical parallax (`ScrollYB = camY >> 2`), keeping the 4-frame `QueueTileDMA` animated water/backdrop strip cleanly bounded and artifact-free. |
| 18 | Occasional frontal plane with priority over sprites | Domain 4 (Levels) | Support `ForegroundArch` / `ForegroundFoliage` props in `bakelevels` stamped onto Plane A with **VDP priority bit set (`0x8000`)**, while standard gameplay sprites render with `prio = false` so Paprika naturally passes *behind* foreground pillars, arches, hanging lanterns, and tall grass. |
| 19 | Happy tone + Paprika dedication & feline low-grade lymphoma awareness note | Domain 6 (Story/UI) | Preserve the warm, joyful adventure tone throughout gameplay and epilogue. Add a serene, dignified, unhurried **Paprika Dedication & Feline Low-Grade Lymphoma Awareness** screen in the Ending/Credits sequence inviting cat guardians to watch for early signs (weight loss, chronic vomiting/diarrhea, appetite/energy changes) and seek early vet screening. |

---

## 2. Shared Hardware Budgets & Architecture Contracts

All code MUST pass `chibiten check -profile -top 10 ./examples/chibitenshi` and stay inside Mega Drive limits:

- **WRAM**: `<= 40 KB` static + stack (hard limit `64 KB`). All level maps, sprite banks, portrait banks, and `.csb` audio live in ROM (`const string` or `//chibiten:rodata`).
- **VRAM**: `<= 1536` pattern slots (64 KB total).
  - `1..320`: Active biome Plane B panorama + animated water (`tileWaterBase`).
  - `321..460`: Active biome Plane A foreground terrain & props (including frontal-priority decorative tiles).
  - `tileSlotPaprika`: `36` tiles (`48x48` Cat-Girl Angel, down from 64 — **saves 28 VRAM tiles!**).
  - `tileSlotShoyu` / `tileSlotSophie`: `20` tiles each (`40x32`).
  - `tileSlotPortrait` (NEW, carved from freed Paprika slots): `16` tiles (`32x32` JRPG dialogue portrait, streamed via `QueueTileDMA` only when speaker or talk-frame changes).
  - `tileSlotBoss`: dynamic boss slot (`<= 56` tiles).
- **NTSC VBlank DMA**: `<= 7.2 KB/frame`. Paprika Angel frame DMA drops from `2,048 B` to `1,152 B`! Portrait DMA is only `512 B` and runs during paused dialogue.
- **Sprites (SAT)**: `<= 80` total, `<= 20` per scanline, `0` scanline overflows in headless tests.
- **Strict Hardware Go**: No `make`, `append`, `map`, `new`, floats, closures, or goroutines in runtime code.

---

## 3. Shared Data Contracts (`examples/chibitenshi/types.go` — Owned Exclusively by Domain 3)

All domains rely on these exact constants and struct extensions:

### 3.1 Boss & Speaker Constants
```go
const (
	bossNone        uint8 = 0
	bossKingGrumble uint8 = 1
	bossTicktock    uint8 = 2
	bossCountNemu   uint8 = 3
	bossHoneybell   uint8 = 4 // NEW: Stage 2 Boss (Queen Honeybell)
)

const (
	speakerNarrator    uint8 = 0
	speakerPaprika     uint8 = 1
	speakerShoyu       uint8 = 2
	speakerSophie      uint8 = 3
	speakerGrumblepuff uint8 = 4
	speakerTicktock    uint8 = 5
	speakerNemu        uint8 = 6
	speakerHoneybell   uint8 = 7 // NEW: Stage 2 Boss speaker
)
```

### 3.2 Boss Intro Transition States
```go
const (
	bStateIdle       uint8 = 0
	bStateTelegraph  uint8 = 1
	bStateActive     uint8 = 2
	bStateRecover    uint8 = 3
	bStateTransition uint8 = 4
	bStateStunned    uint8 = 5
	bStateDefeat     uint8 = 6
	bStateIntroPan   uint8 = 7 // NEW: Smooth camera pan + boss gate seal + entrance
)
```

### 3.3 Vertical + Horizontal Scrolling (`camY` & Stage Dimensions)
- `worldH` becomes per-stage or `48` tiles (`384 px` tall, `maxCamY = 160 px` with 3-row top HUD `24px` + `200px` playfield).
- `chibiTenshiGame` adds:
  - `camY int16` (vertical camera offset in world pixels, clamped to `[0, maxCamY]`)
  - `maxCamY int16`
  - `bossIntroTimer uint8`
  - `bossGateClosed bool`
  - `portraitSpeaker uint8`
  - `portraitFrame uint8`
- `stageDesc` adds:
  - `heightTiles uint16` (e.g. `48`)
  - `shoyuX, shoyuY int16` (`< 0` means Shoyu is NOT present in this stage)
  - `sophieX, sophieY int16` (`< 0` means Sophie is NOT present in this stage)
  - `shrineX, shrineY int16` (optional Star Shrine exploration relic coordinate; `< 0` if none)
  - `shrineUpgrade uint8` (upgrade bit unlocked by this stage's shrine/boss)
  - `bossGateCol uint16` (visual boss gate column before `arenaLockCol`)

### 3.4 Frontal Priority Plane Contract
- In `bakelevels`, `vdpWordPrio(tileID)` sets bit 15 (`0x8000 | 0x6000 | (tileID & 0x07FF)`).
- In `render_sprites.go`, normal world gameplay sprites (Paprika, companions, enemies, collectibles, particles) use `prio = false` (`0x4000` / `0x6000` without `0x8000`) so they pass naturally **behind** `vdpWordPrio` frontal Plane A tiles (arches, hanging lanterns, foreground grass/pillars), while remaining **in front of** normal Plane A terrain (`prio = false`) and Plane B sky (`prio = false`)!
- Dialogue portraits, UI prompts, and HUD elements use `prio = true` (or Window plane) so they always sit cleanly above everything.

### 3.5 Audio IDs (Owned by Domain 2)
- Keep existing `song*` and `sfx*` IDs backward-compatible, adding:
  - `sfxBossWarning` (dramatic low brass/bell chime when boss gate seals)
  - `sfxAbilityUnlock` (joyful ascending arpeggio fanfare on ability unlock)
  - `songAwareness` (optional gentle serene loop or reuse `songEnding` at calm dynamics for the Paprika tribute screen)

### 3.6 Cutscene IDs (Owned by Domain 6)
- Add `cutS2PreBoss` (Queen Honeybell intro banter) and `cutAwareness` (Paprika Dedication & Feline Low-Grade Lymphoma Awareness tribute screen).

---

## 4. Swarm Org Chart & Disjoint File Ownership (`DOP = 50`)

| Domain | Lead Role | DOP Slice | Exclusive File Ownership |
| :--- | :--- | :--- | :--- |
| **Domain 1** | Lead Art & Sprite Director | `10` (1 Lead + 9 Spec) | `docs/chibitenshi/GLOW_UP_ART_SPEC.md`, `tools/bake_cast/**`, `tools/bakeart/**`, `tools/bake_bosses/**`, `tools/bake_enemies/**`, `tools/bake_shared_ext/**`, `tools/bake_biome2..5/**`, `assets/**`, `art*.go` (except `render_*.go`) |
| **Domain 2** | Lead Audio Composer | `8` (1 Lead + 7 Spec) | `docs/chibitenshi/GLOW_UP_AUDIO_SPEC.md`, `audio/*.cmml`, `tools/bakeaudio/**`, `soundbank.go`, `music.go` |
| **Domain 3** | Lead Gameplay & Progression Engineer | `8` (1 Lead + 7 Spec) | `docs/chibitenshi/GLOW_UP_GAMEPLAY_SPEC.md`, `types.go`, `player.go`, `player_combat.go`, `player_npc.go`, `enemies.go`, `gizmos.go`, `save.go` |
| **Domain 4** | Lead Level & Scrolling Architect | `10` (1 Lead + 9 Spec) | `docs/chibitenshi/GLOW_UP_LEVELS_SPEC.md`, `tools/bakelevels/**`, `levels.go`, `level_stage1..5.go`, `render_stage.go`, `render_sprites.go` |
| **Domain 5** | Lead Boss & Encounter Designer | `6` (1 Lead + 5 Spec) | `docs/chibitenshi/GLOW_UP_BOSSES_SPEC.md`, `boss.go`, `boss_grumblepuff.go`, `boss_honeybell.go`, `boss_ticktock.go`, `boss_nemu.go` |
| **Domain 6** | Lead Narrative & JRPG UI Engineer | `7` (1 Lead + 6 Spec) | `docs/chibitenshi/GLOW_UP_STORY_UI_SPEC.md`, `story_data.go`, `scenes_story.go`, `ui_hud.go`, `main.go` |
| **Reduce** | Integration & QA Specialist (post-Map) | `1` (after Map) | Reconcile any `staging/` notes, update tests (`*_test.go`), run `go test -race`, `chibiten check -profile`, `chibiten build`, and `chibiten verify`. |

> **Single Writer Rule**: No Specialist may edit a file outside its Domain's exclusive list. If a Specialist needs a change in a sibling domain's file (for example, a new field in `types.go`), it writes a concise request note to `docs/chibitenshi/staging/cross_domain_<domain>.md` for the Reduce Integration Specialist to reconcile.
