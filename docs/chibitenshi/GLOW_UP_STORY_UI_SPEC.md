# Chibi Tenshi — Domain 6: Narrative, JRPG Dialogue UI & Dedication Spec

This specification governs Domain 6 (`story_data.go`, `scenes_story.go`, `ui_hud.go`, `main.go`) for the Chibi Tenshi glow-up. It closes playtest issues **#8**, **#12 (HUD banner)**, **#13 (story & companion pacing)**, and **#19 (Paprika Dedication & Feline Low-Grade Lymphoma Awareness)**.

---

## 1. Universal Text & Hardware Contracts

1. **Strict Bitmap Font Range (`ASCII 32..90`)**:
   - Every displayed string in `story_data.go`, `scenes_story.go`, `ui_hud.go`, and `main.go` MUST use only uppercase ASCII bytes `32..90` (`' '` through `'Z'`).
   - Never use lowercase letters, `[` `]` `_` `~`, or non-ASCII punctuation.
2. **Strict Hardware Go**:
   - All story tables, headers, speaker names, credits, and tribute pages MUST be `//chibiten:rodata` fixed-size arrays (`[N]T`).
   - Zero heap allocations (`make`, `append`, `map`, `new`), zero floats, zero closures, zero 68000 division instructions.
3. **Disjoint File Ownership**:
   - Domain 6 edits ONLY:
     - `examples/chibitenshi/story_data.go`
     - `examples/chibitenshi/scenes_story.go`
     - `examples/chibitenshi/ui_hud.go`
     - `examples/chibitenshi/main.go`
   - Never edit `types.go`, `art_draw.go`, `levels*.go`, `player*.go`, `boss*.go`, or `audio/**`. Record cross-domain hooks in `docs/chibitenshi/staging/cross_domain_story.md`.

---

## 2. JRPG Dialogue Frame & Animated Portrait UI (#8)

### 2.1 Box & Portrait Geometry (`scenes_story.go`)
- **Outer Frame**: `Cols 1..38`, `Rows 19..25` on `PlaneA` (Pal 3, Prio `true`), wrapping columns with `& 63`.
  - Top border (`Row 19`): `tileDlgBoxTL` (Col 1), `tileDlgBoxTL+1` (Cols 2..37), `tileDlgBoxTL+2` (Col 38).
  - Bottom border (`Row 25`): `tileDlgBoxTL+5` (Col 1), `tileDlgBoxTL+6` (Cols 2..37), `tileDlgBoxTL+7` (Col 38).
  - Side borders (`Rows 20..24`): `tileDlgBoxTL+3` (Col 1), `tileDlgBoxTL+4` (Col 38).
  - Interior fill (`Rows 20..24`, `Cols 2..37`): `tileHudBarTop` (Pal 3, Prio `true`).
- **Portrait Sub-Frame** (when `box.speaker != speakerNarrator`):
  - Occupies `Cols 2..7`, `Rows 20..24`.
  - Draw vertical bevel divider at `Col 7` (`Rows 20..24`) using `tileDlgBoxTL+3` (Pal 3, Prio `true`) to separate the portrait pane (`Cols 2..6`, `40x40 px`) from the text pane (`Cols 8..37`).
  - Render the 32x32 (`4x4` tile) animated character portrait centered inside `Cols 2..6`, `Rows 20..24`:
    - `portraitX := int16(20)` (4 px horizontal margin inside `16..55`).
    - `portraitY := int16(164)` (4 px vertical margin inside `160..199`), adding `hopY >> 1` when `g.cutscene.hopTimer > 0` for a crisp entrance hop cue.
    - Call Domain 1's portrait helper every frame in `drawDialogueOverlayAt`:
      ```go
      drawDialoguePortrait(scr, box.speaker, !g.cutscene.waitAdvance, portraitX, portraitY, g.frame)
      ```
- **Speaker Nameplate Tab**:
  - When `len(spk) > 0` (`box.speaker != speakerNarrator`), draw a framed tab on `Row 19` aligned above the text pane:
    - `Col 7`: `tileDlgBoxTL` (left tab cap)
    - `Col 8`: `' '`
    - `Cols 9 .. 8+len(spk)`: `spk` (max 16 chars)
    - `Col 9+len(spk)`: `' '`
    - `Col 10+len(spk)`: `tileDlgBoxTL+2` (right tab cap)
- **Text Pane & Strict Line-Length Cap**:
  - With portrait (`box.speaker != speakerNarrator`): text starts at `Col 8` (`baseCol + 8`), Rows `21`, `22`, `23`.
  - Narrator (`box.speaker == speakerNarrator`): no portrait and no Col 7 divider; text starts at `Col 5` (`baseCol + 5`), Rows `21`, `22`, `23`.
  - **HARD LIMIT**: Every `line1`, `line2`, and `line3` in `story_data.go` MUST be **`<= 29` characters** (`Cols 8..36`, leaving `Col 37` as right margin and `Col 38` as border).
- **Advance Chevron**:
  - `Row 24`, `Col 36` (`(baseCol + 36) & 63`): blink `tileDlgArrow` (Pal 2, Prio `true`) on `(g.frame & 16) == 0` when `g.cutscene.waitAdvance` is true; otherwise draw `tileHudBarTop`.

---

## 3. Companion Narrative Restructure & Queen Honeybell (#13)

### 3.1 Cutscene IDs (Defined in `story_data.go`)
Keep all existing IDs (`0..21`) unchanged and add:
```go
const (
	cutS2PreBoss uint8 = 22
	cutAwareness uint8 = 23
)
```
Expand `speakerNames` to `[8]string` with `speakerHoneybell: "QUEEN HONEYBELL"`.

### 3.2 Stage-by-Stage Companion Pacing
| Stage | Companions Present | Pre-Boss Banter | Clear Cutscene |
| :--- | :--- | :--- | :--- |
| **Stage 1: Sunlit Sky Meadow** | **Shoyu** only | `cutS1PreBoss`: Paprika + Shoyu vs. King Grumblepuff | `cutS1Clear`: Paprika + Shoyu (Shoyu guards Meadow Chime; Paprika flies to Windmills) |
| **Stage 2: Honeycomb Windmills** | **Solo Paprika** | `cutS2PreBoss` (NEW): Paprika vs. **Queen Honeybell** (`speakerHoneybell`) | `cutS2Clear`: Solo Paprika + friendly Queen Honeybell pointing toward Lantern Cloud Harbor |
| **Stage 3: Lantern Cloud Harbor** | **Sophie** only | `cutS3PreBoss`: Paprika + Sophie vs. Captain Ticktock | `cutS3Clear`: Paprika + Sophie + unwound Captain Ticktock |
| **Stage 4: Crystal Aurora Caverns** | **Solo Paprika** | *(No boss)* | `cutS4Clear`: Solo Paprika opening the starlight bridge to Count Nemu's Clocktower |
| **Stage 5: Starlit Clocktower** | **Shoyu & Sophie (Full Trio)** | `cutS5PreBoss`, `cutS5Phase3`, `cutS5Defeat` | `cutEnding`: Full trio + friendly Count Nemu Sky Picnic |

- Update `drawCutscene` and `drawStageClear` in `scenes_story.go` so companion sprites match this table (never force Shoyu/Sophie into Stages 2 or 4, nor Sophie into Stage 1, nor Shoyu into Stage 3).
- Update `npcDialogueBoxes` in `story_data.go` so all 10 entries are `<= 29` chars per line and reflect earned progression (tips, hearts, encouragement—no free main-path ability handouts).
- Add `"QUEEN HONEYBELL"` to `creditsLines` in `story_data.go`.

---

## 4. Ability Unlock HUD Banner & Stage 2 Boss HUD (#12, #15)

In `ui_hud.go`:
1. Expand `bossHudNames` to `[5]string` adding:
   - `bossHoneybell: "Q HONEYBELL "` (12 chars).
2. Add a crisp, non-intrusive **Ability Unlock HUD Banner** on `PlaneWindow` Rows `3..4`:
   - Driven by `g.abilityBannerTimer > 0` and `g.abilityBannerUpg` (cross-domain fields in `types.go`; see `staging/cross_domain_story.md`).
   - While `!g.paused && g.abilityBannerTimer > 0`:
     - Dock `PlaneWindow` to 5 rows (`scr.DockWindowTop(5)`).
     - Draw centered banner text on `PlaneWindow` Row 3 (`tileHudBarTop` fill) and `tileHudBarBot` border on Row 4:
       - `upgStarClaws` -> `"STAR CLAWS UNLOCKED!"`
       - `upgTwinHalo` -> `"TWIN HALO UNLOCKED!"`
       - `upgPounceLunge` -> `"POUNCE LUNGE UNLOCKED!"`
       - `upgSeraphWave` -> `"SERAPH WAVE UNLOCKED!"`
   - When `g.abilityBannerTimer == 0` (or when opening Pause Menu):
     - Restore `PlaneWindow` Row 3 blank fill and Row 4 `"PAUSED"` header, and dock back to 3 rows (`scr.DockWindowTop(3)`) when not paused.
   - Track local dirty state (`hudBannerShown bool`, `hudBannerUpg uint8` as package-level vars in `ui_hud.go` so `types.go` needs no extra cache fields).

---

## 5. Paprika Dedication & Feline Low-Grade Lymphoma Awareness Tribute (#19)

### 5.1 Scene Flow (`main.go` & `scenes_story.go`)
- Define `const modeAwareness uint8 = 9` in `scenes_story.go` and wire `modeAwareness` in `main.go` (`Update`, `Draw`, `enterScene`).
- Keep the entire game, `cutEnding` (Sky Picnic), and `modeCredits` roll **warm, joyful, and celebratory**.
- At the close of `modeCredits`:
  - `finishCredits()`: if `(g.save.flags & saveFlagCrown100) != 0`, run `g.startCutscene(cutSecret100, modeAwareness)`; otherwise transition directly to `modeAwareness` (`director.Go(modeAwareness, scene.FadeOut(2))`).
  - `cutSecret100` completion transitions to `modeAwareness`.
  - If `startCutscene(cutAwareness, ...)` is ever called, route directly to `modeAwareness`.
  - `modeAwareness` exits to `modeTitle` after the player advances past Page 2.

### 5.2 Serene Full-Screen Layout (`enterAwareness`, `updateAwareness`, `drawAwareness`)
- **Backdrop**: Stage 5 starry night sky (`biome = 4`), slow parallax, gentle drifting sparkle & heart particles.
- **Portrait**: Centered framed 32x32 portrait of Paprika (`Cols 17..22`, `Rows 1..6`, sprite at `X=144, Y=16`) rendered with `drawDialoguePortrait(scr, speakerPaprika, false, 144, 16, g.frame)` (peaceful idle/blink, never talking).
- **Tribute Panel**: `drawFramedPanel(scr, chibiten.PlaneA, 2, 7, 37, 26)` (inner text width 34 chars, all lines `<= 32` chars, uppercase ASCII `32..90`).
- **2 Unhurried Pages** (user advances manually with `BtnA` or `BtnStart`, 30-frame input debounce per page so nobody skips it by accident):
  - **Page 0 (`awarenessPage0Lines`)**: Dedicated *In Loving Memory of Paprika*, the real little angel cat who inspired Chibi Tenshi and passed away from feline low-grade lymphoma. Footer: `"PRESS A OR START: NEXT"`.
  - **Page 1 (`awarenessPage1Lines`)**: Compassionate *Feline Low-Grade Lymphoma* awareness note listing early signs (**gradual weight loss**, **chronic vomiting or diarrhea**, **appetite or energy changes**) and encouraging early veterinary checkups and abdominal ultrasound because caught early, this treatable condition can give beloved cats many more happy, healthy years. Footer: `"PRESS A OR START: TITLE"`.
- **Music**: Calm `songEnding`.
