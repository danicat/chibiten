# 01. Story, World & Cutscene Design Specification

**Game**: *CHIBI TENSHI* (Sega Mega Drive / Genesis, 60 Hz NTSC)
**Document Owner**: Narrative & Cutscene Design Specialist
**Status**: Production-Ready GDD Specification

---

## 1. World Premise & Tone

*CHIBI TENSHI* is a bright, expressive 1992 Sega Mega Drive cozy action-platformer inspired by *Magical Taruruto-kun*, *Pulseman*, *Monster World IV*, and *Dynamite Headdy*. The world floats high above the clouds in the **Aether Sanctuary**, a sunlit sky haven kept lively and musical by five **Star Chimes**. Whenever the chimes ring across the sky realms, warm breezes blow, windmills turn, harbor lanterns glow, and sky-cats play with paper balls and star treats.

One peaceful morning, **Count Nemu**, a pompous and chronically sleepy Night-Owl Wizard, swoops in from his Starlit Clocktower. Exhausted by all the joyful daytime racket, he scoops up all five Star Chimes to enforce eternal **"NO-PLAY NAPTIME"** across every realm so he can snooze in total silence. His getaway gale scatters Paprika's two void-cat companions, **Shoyu** and **Sophie**, down into Sunlit Sky Meadow.

Paprika refuses to let the sky fall silent. Taking wing in both her **Cat-Girl Angel** and **Pure Cat Angel** forms, she flies off to reunite with Shoyu and Sophie, ring all five Star Chimes, and bonk some sense (and wakefulness) into Count Nemu.

The tone stays joyful, comedic, and warm from start to finish. Even the bosses are endearing nuisances rather than grim monsters, and defeating Count Nemu turns him into a yawning new friend who joins the victory picnic.

---

## 2. Character Voices & Speech Tics

Every speaking character has a distinct cadence so players recognize who is talking within three words, even without custom portrait VRAM tiles.

| Character | Role | Personality | Speech Tics & Vocabulary | Voice Blip SFX |
| :--- | :--- | :--- | :--- | :--- |
| **PAPRIKA** | Playable Hero (Cat-Girl Angel / Pure Cat Angel) | Cheerful, brave, affectionate, playful; loves Star Treats and Paper Balls. Never cruel, even to rivals. | `NYAA!`, `WHEEE!`, `BONK`, `STAR TREATS`, upbeat imperatives (`LET'S FLY!`). | `SFX_TALK_PAPRIKA` (bright high chirp, C6/E6, every 3 chars) |
| **SHOYU** | Companion Void Cat (Amber Eyes) | Bold, curious, scrappy, quick to pounce first and brag about his sharp ears and claws. | `MRROW!`, `HEY,`, `STAY SHARP!`, playful teasing (`SOGGY BULLY`, `WIND-UP TEACUP OWL`). | `SFX_TALK_SHOYU` (plucky mid-high blip, G5, every 3 chars) |
| **SOPHIE** | Companion Void Cat (Starry Eyes) | Gentle, warm, observant, attuned to wind, starlight, and the melody of the Star Chimes. | `MEW...`, gentle wonder (`LOOK DOWN THERE!`, `WARM BREEZE`, `SWEETER THAN EVER`). | `SFX_TALK_SOPHIE` (soft bell chime, B5, every 4 chars) |
| **KING GRUMBLEPUFF** | Stage 1 Guardian (Raincloud-Slime) | Puffed-up, grumpy, territorial, easily flustered when his nap is interrupted. | `GRUMBLE!`, `POOF OFF!`, `SHINY BELL`, `TINY KITTENS`. | `SFX_TALK_GRUMBLE` (low puffy rumble, C4, every 4 chars) |
| **CAPTAIN TICKTOCK** | Stage 3 Mid-Boss (Brass-and-Porcelain Owl-Automaton) | Stiff, formal, obsessed with harbor curfews and clockwork schedules; winds down politely on defeat. | `TICK-TOCK!`, `HALT,`, `CURFEW`, `ON SCHEDULE!`, `BZZT...`. | `SFX_TALK_TICKTOCK` (crisp metallic tick, A5, every 3 chars) |
| **COUNT NEMU** | Main Antagonist & Stage 5 Final Boss (Night-Owl Wizard) | Pompous, theatrical, perpetually drowsy ruler of "No-Play Naptime". Once his Golden Nightcap is bonked off, he becomes apologetic, polite, and funny. | `HOOT!`, `YAAAWN...`, `ZZZ!`, `NO-PLAY NAPTIME`, `OH MY FEATHERS...`, `SPLENDID!`. | `SFX_TALK_NEMU` (low drowsy owl hoot, D4, every 4 chars) |
| **NARRATOR** | Opening & Ending Storyteller | Storybook-warm, concise, classic 16-bit fairytale framing. | Plain declarative sentences (`HIGH ABOVE THE CLOUDS...`, `WARM SUNSHINE FILLS EVERY REALM.`). | `SFX_TALK_NARRATOR` (soft harp tick, E5, every 4 chars) |

---

## 3. Five-Act Story Arc Overview

Shoyu and Sophie are separated from Paprika in the opening, reunite with her in **Stage 1**, and travel alongside her as active visual companions and story voices across **Stages 2 through 5**. The sky lighting shifts smoothly from bright morning to dusk, aurora night, and starlit midnight before returning to morning sunlight in the ending.

| Act | Stage & Realm | Time of Day / Mood | Star Chime Objective | Story Beat |
| :--- | :--- | :--- | :--- | :--- |
| **Prologue** | Aether Sanctuary | Morning sunlight | All 5 stolen | Count Nemu steals the 5 Star Chimes and blows Shoyu & Sophie into the meadow. Paprika takes flight. |
| **Act 1** | **STAGE 1: SUNLIT SKY MEADOW** | Bright morning | **MEADOW STAR CHIME** | Paprika finds Shoyu & Sophie at the clearing, teams up with them for good, and bonks **King Grumblepuff** to restore the Meadow Star Chime. |
| **Act 2** | **STAGE 2: HONEYCOMB WINDMILLS** | Golden afternoon | **AMBER STAR CHIME** | Following the honey breeze, the trio clears the Great Windmill Bell chime gauntlet. The restored gusts carry them toward dusk clouds. |
| **Act 3** | **STAGE 3: LANTERN CLOUD HARBOR** | Warm twilight | **LANTERN STAR CHIME** | At the lantern-lit Flagship Pier, **Captain Ticktock** enforces an 8 o'clock curfew. Paprika unwinds his spring, relights the harbor, and reveals distant aurora ribbons. |
| **Act 4** | **STAGE 4: CRYSTAL AURORA CAVERNS** | Shimmering aurora night | **AURORA STAR CHIME** | The trio traverses glowing crystal tunnels and clears the Crystal Choir Gate chime gauntlet, awakening a rainbow starlight bridge to Count Nemu's tower. |
| **Act 5** | **STAGE 5: STARLIT CLOCKTOWER** | Midnight starfield | **CROWN STAR CHIME** | Atop the Observatory, Paprika battles **Count Nemu, Lord of Naptime**. In Phase 3 his Golden Nightcap wobbles and gets bonked off. Wide awake and sheepish, he apologizes and returns the final chime. |
| **Epilogue** | Aether Sanctuary | Morning sunlight | All 5 restored | All 5 Star Chimes ring in harmony. Paprika, Shoyu, Sophie, and a yawning Count Nemu share Star Treats, Food Bowls, and Paper Ball play, followed by the Mega Drive credits roll and secret 100% Star Treat bonus card. |

---

## 4. Cutscene Presentation Engine Specification

### 4.1 Hardware Budget & Zero-Portrait Strategy

Cutscenes use **one unified Plane A dialogue box engine** and reuse live in-game character sprites on a calm scrolling Plane B realm backdrop. No portrait tiles are baked into VRAM.

- **Screen Resolution**: `320x224` (`40x28` tiles, columns `0..39`, rows `0..27`).
- **Font Character Set**: Uppercase ASCII `32..90` ONLY (`A-Z`, `0-9`, space, `!`, `.`, `,`, `:`, `?`, `-`, `/`, `'`, `(`, `)`). Strictly zero lowercase letters, zero brackets (`[` `]`), zero curly quotes, zero em-dashes, zero Unicode.
- **Extra VRAM Cost**: Strictly **12 tiles** (`384 bytes`) beyond the shared HUD font (`59` tiles):
  - `8` box border tiles (TL, T, TR, L, R, BL, B, BR).
  - `1` solid dark interior fill tile.
  - `2` speaker nameplate cap tiles (left notch, right notch).
  - `1` blinking down-arrow advance caret tile.
- **CRAM Palette Mapping**:
  - **Palette 0**: Realm Plane B scenic backdrop.
  - **Palette 1**: LOCKED Paprika sprite palette.
  - **Palette 2**: Companions (Shoyu, Sophie), Bosses, Count Nemu, Star Chimes, Props, FX.
  - **Palette 3**: Dialogue box chrome + high-contrast text (indices `10..12`: crisp white text, warm gold speaker tag, soft sky accent; dark navy/indigo fill index).
- **SAT Sprite Usage**: Peak `<= 24` hardware sprites during any cutscene (`<= 12` per scanline), well below the 80 SAT / 20 scanline Mega Drive limits.
- **WRAM Footprint**: `<= 48 bytes` of runtime `CutsceneState` struct. All scripts live in ROM as immutable `const` tables.

### 4.2 Unified `40x28` Screen Layout

The engine supports two modes that share the exact same 7-row dialogue box (`Rows 19..25`, `Cols 1..38`):

1. **Standalone Scenic Mode** (`CUT_INTRO`, `CUT_S1_CLEAR`, `CUT_S2_CLEAR`, `CUT_S3_CLEAR`, `CUT_S4_CLEAR`, `CUT_ENDING`, `CUT_SECRET_100`): Window Plane (`Plane W`) is disabled (`rows = 0`). Rows `0..2` show a dark letterbox bar with the centered chapter title on Row `1`. Rows `3..18` (`128 px` tall) display the scrolling Plane B backdrop and staged character sprites. Rows `26..27` show the bottom letterbox bar with the control hint on Row `26`.
2. **In-Stage Boss Banter Overlay Mode** (`CUT_S1_PREBOSS`, `CUT_S3_PREBOSS`, `CUT_S5_PREBOSS`, `CUT_S5_PHASE3`, `CUT_S5_DEFEAT`): Window HUD stays visible on Rows `0..2`. Camera scrolling is locked to the 1-screen boss arena, actors pause in place on Rows `3..18`, and the 7-row dialogue box draws cleanly onto Plane A at `Rows 19..25`. When the banter ends, `Rows 19..25` restore directly from the ROM `tilemap.Map` in a single VBlank (zero WRAM tile backup buffer).

```text
Col: 0123456789012345678901234567890123456789 (40 cols)
R00: [======= DARK LETTERBOX / HUD R0 ======]
R01: [     PROLOGUE: THE SILENT SKY         ]  <-- Centered Chapter Header (or HUD R1)
R02: [======= DARK LETTERBOX / HUD R2 ======]
R03: |                                      |
 ..  |   SCENIC PLANE B BACKDROP            |  16 tiles (128 px) tall stage
R08: |             (CHIME SLOT)             |  Center Aerial Slot: X=160, Y=64
 ..  |                                      |
R14: |  [SHOYU] [PAPRIKA]       [NEMU/BOSS] |  Ground Actor Slots: Y=112..120
R18: |~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~~|  Cloud/Arena Floor Line
R19:  +--<PAPRIKA>-------------------------+   Box Top Border + Speaker Nameplate
R20:  |                                    |   8 px top inner padding
R21:  |  LINE 1 TEXT UP TO 34 CHARS MAX..  |   Cols 3..36 (34 chars max)
R22:  |  LINE 2 TEXT UP TO 34 CHARS MAX..  |   Cols 3..36 (34 chars max)
R23:  |  LINE 3 TEXT UP TO 34 CHARS MAX..  |   Cols 3..36 (34 chars max)
R24:  |                                 v  |   8 px bottom padding + blinking caret (Col 36)
R25:  +------------------------------------+   Box Bottom Border (Cols 1..38)
R26: [         A:NEXT   START:SKIP          ]  Bottom Letterbox Hint (Standalone Mode)
R27: [======================================]
```

### 4.3 Actor Sprite Staging & Speaker Emote

To identify the active speaker instantly without portrait tiles:

- **Default Scenic Coordinates**:
  - `SLOT_HERO` (Paprika): `X = 96, Y = 112` (facing right).
  - `SLOT_ALLY_1` (Shoyu): `X = 48, Y = 120` (facing right).
  - `SLOT_ALLY_2` (Sophie): `X = 140, Y = 120` (facing right, or `X = 68` when facing right beside Paprika).
  - `SLOT_FOE` (Count Nemu / Boss): `X = 248, Y = 108` (facing left).
  - `SLOT_CHIME` (Floating Star Chime): `X = 160, Y = 64` (gentle `+/- 4 px` sine bob).
- **Speaker Highlight Emote**: On frame `0` of every non-narrator dialogue box, the speaking actor plays a `12`-frame hop (`-6 px` parabolic arc) and switches to their expressive talk/flap animation frame while non-speaking actors stay in calm idle.

### 4.4 Typewriter Cadence, Input & Skip Rules (60 Hz NTSC)

- **Base Typewriter Rate**: `2` frames per visible character (`30 chars/sec`).
- **Punctuation Micro-Pauses**:
  - Space (`' '`): `1` frame (silent, no voice blip).
  - Comma (`,`): `+4` extra frames.
  - Period (`.`), Exclamation (`!`), Question (`?`): `+8` extra frames (for `...`, pause `+4` frames per dot).
- **Blinking Caret (`Row 24, Col 36`)**: Hidden while typing; once the last character prints, toggles visible every `20` frames (`3` toggles/sec).
- **Advance / Fast-Complete (`BtnA`, `BtnB`, or `BtnC`)**:
  - **While typing**: Pressing any action button immediately prints all remaining characters in the box and enters the `WAIT_ADVANCE` state with a `6`-frame input debounce (prevents accidental double-skip).
  - **In `WAIT_ADVANCE`**: Pressing any action button plays `SFX_UI_ADVANCE` and moves to the next box (or ends the cutscene).
- **Cutscene Skip (`BtnStart`)**:
  - Pressing `BtnStart` during any cutscene immediately triggers a `12`-frame palette fade-out (or instant box close in boss banter) and transitions cleanly to gameplay or the next screen.
  - On `CUT_S5_PHASE3`, if the player holds buttons mid-combat, enforce a `15`-frame lock-in before `BtnA`/`BtnB`/`BtnC` can dismiss the 2-box banter so players never skip it accidentally while attacking.
- **Credits Scroll (`SCR_CREDITS`)**:
  - Scrolls upward at `1 px` every `2` frames (`30 px/sec`).
  - Holding `BtnA` doubles scroll speed to `60 px/sec`.
  - Pressing `BtnStart` jumps directly to the final `THE END!` / `CUT_SECRET_100` check.

### 4.5 Strict Hardware Go Data Schema (ROM-Backed)

```go
type SpeakerID uint8

const (
	SpeakerNarrator SpeakerID = iota
	SpeakerPaprika
	SpeakerShoyu
	SpeakerSophie
	SpeakerGrumblepuff
	SpeakerTicktock
	SpeakerNemu
)

type CutsceneBox struct {
	Speaker SpeakerID
	Line1   string // Max 34 chars, uppercase ASCII 32..90
	Line2   string // Max 34 chars, uppercase ASCII 32..90
	Line3   string // Max 34 chars, uppercase ASCII 32..90 ("" if 2-line box)
}
```

All `CutsceneBox` tables are declared as package-level read-only ROM data (`//chibiten:rodata` or constant slices of string literals), consuming zero WRAM.

---

## 5. Complete Ready-to-Code Script

Every string below is verified strictly `<= 34` characters and strictly uppercase ASCII `32..90` (`A-Z`, `0-9`, space, `!`, `.`, `,`, `:`, `?`, `-`, `/`, `'`, `(`, `)`).

### 5.1 Opening Intro Cutscene (`CUT_INTRO`)

- **Mode**: Standalone Scenic (`PROLOGUE: THE SILENT SKY`)
- **BGM**: Gentle Sanctuary Music (`BGM_INTRO_CALM`) shifting to playful mischief sting (`BGM_NEMU_THEME`) on `01-B`.

**Box `01-A`** (Speaker: `NARRATOR` | Staging: Sunlit Aether Sanctuary, 5 Star Chimes glowing above; Paprika, Shoyu, and Sophie batting a Paper Ball)
```text
HIGH ABOVE THE CLOUDS SHINES
THE AETHER SANCTUARY, HOME OF
FIVE MAGICAL STAR CHIMES.
```

**Box `01-B`** (Speaker: `COUNT NEMU` | Staging: Count Nemu swoops from right, swirling the 5 Star Chimes into his starry cloak; sky dims slightly)
```text
HOOT... TOO MUCH PLAYTIME!
I CLAIM THESE FIVE STAR CHIMES
FOR ETERNAL NO-PLAY NAPTIME!
```

**Box `01-C`** (Speaker: `SHOYU` | Staging: Wind gust spirals Shoyu and Sophie off the cloud edge toward the lower left; Paprika reaches out)
```text
MRROW! HANG ON, SOPHIE!
THE WIND IS BLOWING US TOWARD
SUNLIT SKY MEADOW! HELP, PAPRIKA!
```

**Box `01-D`** (Speaker: `PAPRIKA` | Staging: Paprika's golden halo flashes bright; white angel wings spread wide as she launches rightward)
```text
NO-PLAY NAPTIME? NO WAY, HOOTY!
I WILL FIND SHOYU AND SOPHIE,
AND RING ALL FIVE STAR CHIMES!
```

---

### 5.2 Stage 1 Pre-Boss & Reunion Banter (`CUT_S1_PREBOSS`)

- **Mode**: In-Stage Boss Banter Overlay (Meadow Boss Clearing; HUD remains on Rows `0..2`)
- **Trigger**: Paprika crosses the Boss Clearing gate in Stage 1 (`SUNLIT SKY MEADOW`). Shoyu and Sophie run in from the right to reunite, then King Grumblepuff drops down from the storm cloud above.

**Box `02-A`** (Speaker: `SOPHIE` | Staging: Sophie hops beside Paprika, pointing toward the sparkling Meadow Star Chime behind the storm shadow)
```text
MEW... PAPRIKA! YOU FOUND US!
THE MEADOW STAR CHIME IS RIGHT
AHEAD, BEHIND THAT BIG CLOUD!
```

**Box `02-B`** (Speaker: `SHOYU` | Staging: Shoyu lands boldly between Paprika and the boss spot, tail puffed)
```text
MRROW! WE ARE STICKING WITH YOU
THE WHOLE WAY! LET'S SHOW THAT
SOGGY BULLY WHO'S BOSS!
```

**Box `02-C`** (Speaker: `KING GRUMBLEPUFF` | Staging: King Grumblepuff bounces down with a `4`-frame screen shake, puffing static sparks)
```text
GRUMBLE! QUIET, TINY KITTENS!
COUNT NEMU GAVE ME THIS SHINY
BELL FOR MY NAP! POOF OFF!
```

**Box `02-D`** (Speaker: `PAPRIKA` | Staging: Paprika flashes her halo and readies a Paper Ball; Shoyu and Sophie cheer from the left edge)
```text
NYAA! NO HOGGING STAR CHIMES!
TIME TO BONK SOME SUNSHINE BACK
INTO THIS GRUMPY CLOUD!
```

---

### 5.3 Stage 1 -> Stage 2 Intermission (`CUT_S1_CLEAR`)

- **Mode**: Standalone Scenic (`STAGE 1: SUNLIT SKY MEADOW`)
- **Staging**: King Grumblepuff deflates into a tiny apologetic puff and drifts offscreen; the Meadow Star Chime chimes above Paprika, Shoyu, and Sophie as golden windmill silhouettes appear on the right horizon.

**Box `03-A`** (Speaker: `PAPRIKA`)
```text
WHEEE! THE MEADOW STAR CHIME IS
SINGING AGAIN! THAT'S ONE DOWN,
FOUR MORE TO GO!
```

**Box `03-B`** (Speaker: `SOPHIE`)
```text
MEW... HEAR THAT WARM BREEZE?
THE AMBER STAR CHIME IS CALLING
FROM THE HONEYCOMB WINDMILLS!
```

**Box `03-C`** (Speaker: `SHOYU`)
```text
MRROW! SMELLS LIKE SWEET HONEY
AND STAR TREATS! RACE YOU TO
THE GREAT WINDMILL BELL!
```

---

### 5.4 Stage 2 -> Stage 3 Intermission (`CUT_S2_CLEAR`)

- **Mode**: Standalone Scenic (`STAGE 2: HONEYCOMB WINDMILLS`)
- **Staging**: The Great Windmill Bell rings with the Amber Star Chime. Golden wind ribbons lift Paprika, Shoyu, and Sophie across a sunset gradient toward glowing floating lanterns in the distance.

**Box `04-A`** (Speaker: `PAPRIKA`)
```text
NYAA! WHAT A GOLDEN GUST!
THE AMBER STAR CHIME WOKE UP
EVERY WINDMILL IN THE SKY!
```

**Box `04-B`** (Speaker: `SOPHIE`)
```text
LOOK DOWN THERE! FLOATING SHIPS
AND PAPER LANTERNS! THAT MUST BE
LANTERN CLOUD HARBOR.
```

**Box `04-C`** (Speaker: `SHOYU`)
```text
HEY, MY EARS HEAR LOUD TICKING!
COUNT NEMU MUST HAVE LEFT A
GUARD AT THE DOCKS! STAY SHARP!
```

---

### 5.5 Stage 3 Pre-Boss Banter (`CUT_S3_PREBOSS`)

- **Mode**: In-Stage Boss Banter Overlay (Lantern Flagship Pier; HUD remains on Rows `0..2`)
- **Trigger**: Paprika reaches the Flagship Pier deck in Stage 3 (`LANTERN CLOUD HARBOR`). **Captain Ticktock** marches into frame with rhythmic gear clicks.

**Box `05-A`** (Speaker: `CAPTAIN TICKTOCK` | Staging: Captain Ticktock snaps a brass salute and taps his pocket-watch baton)
```text
TICK-TOCK! HALT, SKY TRESPASSERS!
HARBOR CURFEW BEGAN AT EIGHT
O'CLOCK! ALL CATS TO BED NOW!
```

**Box `05-B`** (Speaker: `SHOYU` | Staging: Shoyu hops indignantly beside Paprika)
```text
MRROW! SINCE WHEN DO CATS OBEY
BEDTIME?! ESPECIALLY FROM A
WIND-UP TEACUP OWL!
```

**Box `05-C`** (Speaker: `CAPTAIN TICKTOCK` | Staging: Steam puffs from Captain Ticktock's brass shoulders as the Lantern Star Chime glows behind him)
```text
INSOLENCE! MY BRASS SPRINGS ARE
WOUND TO MAXIMUM! THE LANTERN
STAR CHIME STAYS ON SCHEDULE!
```

**Box `05-D`** (Speaker: `PAPRIKA` | Staging: Paprika twirls into action stance)
```text
NYAA! SORRY, CAPTAIN CLOCKWORK,
OUR SCHEDULE SAYS IT'S TIME TO
RING THAT LANTERN STAR CHIME!
```

---

### 5.6 Stage 3 -> Stage 4 Intermission (`CUT_S3_CLEAR`)

- **Mode**: Standalone Scenic (`STAGE 3: LANTERN CLOUD HARBOR`)
- **Staging**: Captain Ticktock's mainspring pops softly; he tips his cap and ticks gently on the dock. The Lantern Star Chime illuminates the twilight sky, revealing green-and-violet aurora streams arching toward crystal cavern peaks.

**Box `06-A`** (Speaker: `CAPTAIN TICKTOCK`)
```text
BZZT... SPRING UNWOUND...
CURFEW CANCELED... HAVE A VERY
PUNCTUAL EVENING, MISS ANGEL...
```

**Box `06-B`** (Speaker: `SOPHIE`)
```text
MEW... OH! THE HARBOR LANTERNS
ARE GLOWING BRIGHT AGAIN! AND
LOOK AT THOSE AURORA RIBBONS!
```

**Box `06-C`** (Speaker: `PAPRIKA`)
```text
THREE STAR CHIMES SAVED! ONLY
TWO LEFT! NEXT STOP: CRYSTAL
AURORA CAVERNS! LET'S FLY!
```

---

### 5.7 Stage 4 -> Stage 5 Intermission (`CUT_S4_CLEAR`)

- **Mode**: Standalone Scenic (`STAGE 4: CRYSTAL AURORA CAVERNS`)
- **Staging**: The Crystal Choir Gate chimes with the Aurora Star Chime. A shimmering starlight bridge unfurls upward toward the silhouette of Count Nemu's towering **Starlit Clocktower**.

**Box `07-A`** (Speaker: `SOPHIE`)
```text
MEW... THE CRYSTAL CHOIR GATE
BUILT A BRIDGE OF STARLIGHT
STRAIGHT TO THE CLOCKTOWER!
```

**Box `07-B`** (Speaker: `SHOYU`)
```text
MRROW! THERE'S COUNT NEMU'S
STARLIT CLOCKTOWER! HE STILL
HAS THE LAST CROWN STAR CHIME!
```

**Box `07-C`** (Speaker: `PAPRIKA`)
```text
FOUR CHIMES RINGING! ONE BIG
OWL LEFT TO WAKE UP! HOLD ON
TIGHT, SHOYU AND SOPHIE!
```

---

### 5.8 Stage 5 Final Boss Banter (`CUT_S5_PREBOSS`, `CUT_S5_PHASE3`, `CUT_S5_DEFEAT`)

- **Mode**: In-Stage Boss Banter Overlay (Starlit Clocktower Observatory; HUD remains on Rows `0..2`).

#### Pre-Boss Confrontation (`CUT_S5_PREBOSS`)

**Box `08-A`** (Speaker: `COUNT NEMU` | Staging: Count Nemu floats down from the grand clockface, adjusting his monocle with a dramatic yawn)
```text
YAAAWN... HOOT! YOU LITTLE CATS
AGAIN?! DO YOU KNOW HOW HARD IT
IS TO NAP WITH CHIMES RINGING?
```

**Box `08-B`** (Speaker: `COUNT NEMU` | Staging: Count Nemu holds up the Crown Star Chime; golden pillow-clouds and star orbs orbit him)
```text
BEHOLD THE CROWN STAR CHIME!
AS LORD OF NAPTIME, I SENTENCE
THIS WHOLE SKY TO SILENCE! ZZZ!
```

**Box `08-C`** (Speaker: `PAPRIKA` | Staging: Paprika hovers forward, halo blazing bright)
```text
NYAA! NAPS ARE NICE, COUNT NEMU,
BUT FRIENDS AND PLAYTIME MAKE
THE SKY SHINE! GIVE IT BACK!
```

#### Phase 3 Mid-Fight Banter (`CUT_S5_PHASE3`)

- **Trigger**: Count Nemu drops to Phase 3 (`<= 33%` HP). His Golden Nightcap tilts sideways and sparkles wildly. Enforces a `15`-frame input lock-in before action buttons can advance.

**Box `08-D`** (Speaker: `COUNT NEMU` | Staging: Count Nemu grabs at his tilting Golden Nightcap while his monocle bounces on its chain)
```text
WHOA-HOOT! WATCH THE NIGHTCAP!
MY GOLDEN POM-POM HOLDS ALL MY
NAP MAGIC! FULL LULLABY POWER!
```

**Box `08-E`** (Speaker: `SHOYU` | Staging: Shoyu hops excitedly on the observatory rail)
```text
MRROW! HIS GOLDEN NIGHTCAP IS
SLIPPING! ONE BIG BONK, PAPRIKA!
```

#### Final Boss Defeat Banter (`CUT_S5_DEFEAT`)

- **Trigger**: Final hit bonks the Golden Nightcap clean off Count Nemu's head with a comedic `SFX_NIGHTCAP_BONK` pop. His feathers puff up in wide-eyed surprise as he gently floats to the floor.

**Box `08-F`** (Speaker: `COUNT NEMU` | Staging: Count Nemu blinks wide awake, feathers ruffled, catching his monocle)
```text
HOOT?! MY NIGHTCAP... I'M AWAKE!
OH MY FEATHERS... I WAS SO
CRANKY WITHOUT MY COZY NAP!
```

**Box `08-G`** (Speaker: `COUNT NEMU` | Staging: Count Nemu bows politely and offers the glowing Crown Star Chime to Paprika)
```text
PLEASE FORGIVE THIS SILLY OWL.
HERE IS THE CROWN STAR CHIME.
MAYBE PLAYTIME IS NOT SO BAD...
```

**Box `08-H`** (Speaker: `PAPRIKA` | Staging: Paprika catches the Crown Star Chime happily; Shoyu and Sophie rush in waving)
```text
NYAA! OF COURSE WE FORGIVE YOU!
COME TO THE AETHER SANCTUARY!
WE HAVE STAR TREATS AND SUNBEAMS!
```

---

### 5.9 Game Over & Continue Screen Copy (`SCR_GAMEOVER`)

- **Presentation**: Calm twilight sky Plane B. Center sprite shows Paprika curled up in **Pure Cat Angel** form taking a cozy catnap (`Z` sprites drifting up every `30` frames), while Shoyu and Sophie gently tap her shoulder when `CONTINUE` is highlighted.
- **BGM**: Soft music-box lullaby (`BGM_GAMEOVER_COZY`).

| Screen Element | Tile Row | Alignment | Exact Copy (ASCII 32..90) | Chars |
| :--- | :--- | :--- | :--- | :--- |
| Top Banner | Row `5` | Centered | `NAPTIME? NOT YET!` | `17` |
| Flavor Line 1 | Row `13` | Centered | `PAPRIKA NEEDS A QUICK CATNAP,` | `29` |
| Flavor Line 2 | Row `14` | Centered | `THEN RIGHT BACK TO THE SKIES!` | `29` |
| Menu Option 1 | Row `17` | Col `14` (cursor Col `12`) | `CONTINUE` | `8` |
| Menu Option 2 | Row `19` | Col `14` (cursor Col `12`) | `STAGE SELECT` | `12` |
| Menu Option 3 | Row `21` | Col `14` (cursor Col `12`) | `TITLE SCREEN` | `12` |
| Footer Prompt | Row `25` | Centered | `PRESS START OR A TO WAKE UP!` | `28` |

---

### 5.10 Grand Ending, Credits Roll & 100% Secret Bonus

#### Grand Ending Cutscene (`CUT_ENDING`)

- **Mode**: Standalone Scenic (`EPILOGUE: AETHER SANCTUARY`)
- **Staging**: Sunlit morning returns to the Aether Sanctuary. All 5 Star Chimes glow above the cloud lawn. Paprika, Shoyu, Sophie, and a smiling Count Nemu gather around overflowing Food Bowls, Star Treats, and a bouncing Paper Ball.

**Box `10-A`** (Speaker: `NARRATOR`)
```text
ALL FIVE STAR CHIMES RING OUT
ACROSS THE AETHER SANCTUARY!
WARM SUNSHINE FILLS EVERY REALM.
```

**Box `10-B`** (Speaker: `SOPHIE`)
```text
MEW... THE CHIMES SOUND SWEETER
THAN EVER! FOOD BOWLS AND STAR
TREATS ARE READY FOR EVERYONE!
```

**Box `10-C`** (Speaker: `COUNT NEMU`)
```text
HOOT... THESE STAR TREATS ARE
SPLENDID! PLAY FIRST, NAP AFTER
IN A SUNBEAM... YAAAWN... ZZZ!
```

**Box `10-D`** (Speaker: `PAPRIKA`)
```text
WHEEE! BEST SKY PICNIC EVER!
THANK YOU FOR FLYING WITH US,
FRIEND! SEE YOU NEXT PLAYTIME!
```

#### Mega Drive Credits Roll (`SCR_CREDITS`)

Smooth vertical Plane A scroll (`30 px/sec`, `60 px/sec` while holding `BtnA`) over the sunlit sky parallax while Paprika, Shoyu, Sophie, a tiny mini-puff King Grumblepuff, a saluting Captain Ticktock, and Count Nemu parade along the bottom cloud lawn. Every line is centered dynamically at `col = (40 - len) / 2`.

```text
CHIBI TENSHI
THE FIVE STAR CHIMES

- GAME CAST -
PAPRIKA - THE CHIBI TENSHI
SHOYU - AMBER-EYED PAL
SOPHIE - STARRY-EYED PAL
KING GRUMBLEPUFF
CAPTAIN TICKTOCK
COUNT NEMU, LORD OF NAPTIME

- PRODUCTION STAFF -
CREATED AND DIRECTED BY
DANIELA PETRUZALEK

ENGINE AND 68K TOOLCHAIN
CHIBITEN ENGINE

GAME AND LEVEL DESIGN
CHIBI TENSHI DESIGN TEAM

16-BIT PIXEL ARTWORK
CHIBI TENSHI ART TEAM

FM AND PSG SOUNDTRACK
CHIBI TENSHI AUDIO TEAM

SPECIAL THANKS TO
SHOYU, SOPHIE, AND
EVERY COZY VOID CAT

(C) 2026 DANIELA PETRUZALEK
BUILT FOR SEGA MEGA DRIVE
POWERED BY CHIBITEN GO

THE END!
```

#### Secret 100% Star Treat Bonus Card (`CUT_SECRET_100`)

- **Trigger**: Displays right after `THE END!` when the player has collected every Star Treat across all 5 stages.
- **Mode**: Standalone Scenic (`PERFECT STAR TREAT MASTER!`), featuring a golden sparkle burst above Paprika and a centered banner on Row `6`: `ALL STAR TREATS COLLECTED!`.

**Box `10-S1`** (Speaker: `PAPRIKA`)
```text
NYAA! YOU FOUND EVERY SINGLE
STAR TREAT IN ALL FIVE REALMS!
YOU ARE A TRUE SKY ANGEL!
```

**Box `10-S2`** (Speaker: `COUNT NEMU`)
```text
HOOT! EVEN MY SECRET MIDNIGHT
SNACK STASH?! WELL PLAYED!
SWEET DREAMS, STAR CHAMPION!
```

---

## 6. Line-Length & Character-Set Audit Table

Every single displayed line in the entire game script is audited below against the two hard Mega Drive font rules:
1. **Length**: Strictly `<= 34` characters.
2. **Charset**: Strictly uppercase ASCII `32..90` (`A-Z`, `0-9`, space, `!`, `.`, `,`, `:`, `?`, `-`, `/`, `'`, `(`, `)`).

### 6.1 Dialogue Script Audit

| Scene ID | Box ID | Speaker | Line | Exact String | Len | Pass |
| :--- | :--- | :--- | :--- | :--- | :---: | :---: |
| `CUT_INTRO` | `01-A` | `NARRATOR` | 1 | `HIGH ABOVE THE CLOUDS SHINES` | 28 | PASS |
| `CUT_INTRO` | `01-A` | `NARRATOR` | 2 | `THE AETHER SANCTUARY, HOME OF` | 29 | PASS |
| `CUT_INTRO` | `01-A` | `NARRATOR` | 3 | `FIVE MAGICAL STAR CHIMES.` | 25 | PASS |
| `CUT_INTRO` | `01-B` | `COUNT NEMU` | 1 | `HOOT... TOO MUCH PLAYTIME!` | 26 | PASS |
| `CUT_INTRO` | `01-B` | `COUNT NEMU` | 2 | `I CLAIM THESE FIVE STAR CHIMES` | 30 | PASS |
| `CUT_INTRO` | `01-B` | `COUNT NEMU` | 3 | `FOR ETERNAL NO-PLAY NAPTIME!` | 28 | PASS |
| `CUT_INTRO` | `01-C` | `SHOYU` | 1 | `MRROW! HANG ON, SOPHIE!` | 23 | PASS |
| `CUT_INTRO` | `01-C` | `SHOYU` | 2 | `THE WIND IS BLOWING US TOWARD` | 29 | PASS |
| `CUT_INTRO` | `01-C` | `SHOYU` | 3 | `SUNLIT SKY MEADOW! HELP, PAPRIKA!` | 33 | PASS |
| `CUT_INTRO` | `01-D` | `PAPRIKA` | 1 | `NO-PLAY NAPTIME? NO WAY, HOOTY!` | 31 | PASS |
| `CUT_INTRO` | `01-D` | `PAPRIKA` | 2 | `I WILL FIND SHOYU AND SOPHIE,` | 29 | PASS |
| `CUT_INTRO` | `01-D` | `PAPRIKA` | 3 | `AND RING ALL FIVE STAR CHIMES!` | 30 | PASS |
| `CUT_S1_PREBOSS` | `02-A` | `SOPHIE` | 1 | `MEW... PAPRIKA! YOU FOUND US!` | 29 | PASS |
| `CUT_S1_PREBOSS` | `02-A` | `SOPHIE` | 2 | `THE MEADOW STAR CHIME IS RIGHT` | 30 | PASS |
| `CUT_S1_PREBOSS` | `02-A` | `SOPHIE` | 3 | `AHEAD, BEHIND THAT BIG CLOUD!` | 29 | PASS |
| `CUT_S1_PREBOSS` | `02-B` | `SHOYU` | 1 | `MRROW! WE ARE STICKING WITH YOU` | 31 | PASS |
| `CUT_S1_PREBOSS` | `02-B` | `SHOYU` | 2 | `THE WHOLE WAY! LET'S SHOW THAT` | 30 | PASS |
| `CUT_S1_PREBOSS` | `02-B` | `SHOYU` | 3 | `SOGGY BULLY WHO'S BOSS!` | 23 | PASS |
| `CUT_S1_PREBOSS` | `02-C` | `KING GRUMBLEPUFF` | 1 | `GRUMBLE! QUIET, TINY KITTENS!` | 29 | PASS |
| `CUT_S1_PREBOSS` | `02-C` | `KING GRUMBLEPUFF` | 2 | `COUNT NEMU GAVE ME THIS SHINY` | 29 | PASS |
| `CUT_S1_PREBOSS` | `02-C` | `KING GRUMBLEPUFF` | 3 | `BELL FOR MY NAP! POOF OFF!` | 26 | PASS |
| `CUT_S1_PREBOSS` | `02-D` | `PAPRIKA` | 1 | `NYAA! NO HOGGING STAR CHIMES!` | 29 | PASS |
| `CUT_S1_PREBOSS` | `02-D` | `PAPRIKA` | 2 | `TIME TO BONK SOME SUNSHINE BACK` | 31 | PASS |
| `CUT_S1_PREBOSS` | `02-D` | `PAPRIKA` | 3 | `INTO THIS GRUMPY CLOUD!` | 23 | PASS |
| `CUT_S1_CLEAR` | `03-A` | `PAPRIKA` | 1 | `WHEEE! THE MEADOW STAR CHIME IS` | 31 | PASS |
| `CUT_S1_CLEAR` | `03-A` | `PAPRIKA` | 2 | `SINGING AGAIN! THAT'S ONE DOWN,` | 31 | PASS |
| `CUT_S1_CLEAR` | `03-A` | `PAPRIKA` | 3 | `FOUR MORE TO GO!` | 16 | PASS |
| `CUT_S1_CLEAR` | `03-B` | `SOPHIE` | 1 | `MEW... HEAR THAT WARM BREEZE?` | 29 | PASS |
| `CUT_S1_CLEAR` | `03-B` | `SOPHIE` | 2 | `THE AMBER STAR CHIME IS CALLING` | 31 | PASS |
| `CUT_S1_CLEAR` | `03-B` | `SOPHIE` | 3 | `FROM THE HONEYCOMB WINDMILLS!` | 29 | PASS |
| `CUT_S1_CLEAR` | `03-C` | `SHOYU` | 1 | `MRROW! SMELLS LIKE SWEET HONEY` | 30 | PASS |
| `CUT_S1_CLEAR` | `03-C` | `SHOYU` | 2 | `AND STAR TREATS! RACE YOU TO` | 28 | PASS |
| `CUT_S1_CLEAR` | `03-C` | `SHOYU` | 3 | `THE GREAT WINDMILL BELL!` | 24 | PASS |
| `CUT_S2_CLEAR` | `04-A` | `PAPRIKA` | 1 | `NYAA! WHAT A GOLDEN GUST!` | 25 | PASS |
| `CUT_S2_CLEAR` | `04-A` | `PAPRIKA` | 2 | `THE AMBER STAR CHIME WOKE UP` | 28 | PASS |
| `CUT_S2_CLEAR` | `04-A` | `PAPRIKA` | 3 | `EVERY WINDMILL IN THE SKY!` | 26 | PASS |
| `CUT_S2_CLEAR` | `04-B` | `SOPHIE` | 1 | `LOOK DOWN THERE! FLOATING SHIPS` | 31 | PASS |
| `CUT_S2_CLEAR` | `04-B` | `SOPHIE` | 2 | `AND PAPER LANTERNS! THAT MUST BE` | 32 | PASS |
| `CUT_S2_CLEAR` | `04-B` | `SOPHIE` | 3 | `LANTERN CLOUD HARBOR.` | 21 | PASS |
| `CUT_S2_CLEAR` | `04-C` | `SHOYU` | 1 | `HEY, MY EARS HEAR LOUD TICKING!` | 31 | PASS |
| `CUT_S2_CLEAR` | `04-C` | `SHOYU` | 2 | `COUNT NEMU MUST HAVE LEFT A` | 27 | PASS |
| `CUT_S2_CLEAR` | `04-C` | `SHOYU` | 3 | `GUARD AT THE DOCKS! STAY SHARP!` | 31 | PASS |
| `CUT_S3_PREBOSS` | `05-A` | `CAPTAIN TICKTOCK` | 1 | `TICK-TOCK! HALT, SKY TRESPASSERS!` | 33 | PASS |
| `CUT_S3_PREBOSS` | `05-A` | `CAPTAIN TICKTOCK` | 2 | `HARBOR CURFEW BEGAN AT EIGHT` | 28 | PASS |
| `CUT_S3_PREBOSS` | `05-A` | `CAPTAIN TICKTOCK` | 3 | `O'CLOCK! ALL CATS TO BED NOW!` | 29 | PASS |
| `CUT_S3_PREBOSS` | `05-B` | `SHOYU` | 1 | `MRROW! SINCE WHEN DO CATS OBEY` | 30 | PASS |
| `CUT_S3_PREBOSS` | `05-B` | `SHOYU` | 2 | `BEDTIME?! ESPECIALLY FROM A` | 27 | PASS |
| `CUT_S3_PREBOSS` | `05-B` | `SHOYU` | 3 | `WIND-UP TEACUP OWL!` | 19 | PASS |
| `CUT_S3_PREBOSS` | `05-C` | `CAPTAIN TICKTOCK` | 1 | `INSOLENCE! MY BRASS SPRINGS ARE` | 31 | PASS |
| `CUT_S3_PREBOSS` | `05-C` | `CAPTAIN TICKTOCK` | 2 | `WOUND TO MAXIMUM! THE LANTERN` | 29 | PASS |
| `CUT_S3_PREBOSS` | `05-C` | `CAPTAIN TICKTOCK` | 3 | `STAR CHIME STAYS ON SCHEDULE!` | 29 | PASS |
| `CUT_S3_PREBOSS` | `05-D` | `PAPRIKA` | 1 | `NYAA! SORRY, CAPTAIN CLOCKWORK,` | 31 | PASS |
| `CUT_S3_PREBOSS` | `05-D` | `PAPRIKA` | 2 | `OUR SCHEDULE SAYS IT'S TIME TO` | 30 | PASS |
| `CUT_S3_PREBOSS` | `05-D` | `PAPRIKA` | 3 | `RING THAT LANTERN STAR CHIME!` | 29 | PASS |
| `CUT_S3_CLEAR` | `06-A` | `CAPTAIN TICKTOCK` | 1 | `BZZT... SPRING UNWOUND...` | 25 | PASS |
| `CUT_S3_CLEAR` | `06-A` | `CAPTAIN TICKTOCK` | 2 | `CURFEW CANCELED... HAVE A VERY` | 30 | PASS |
| `CUT_S3_CLEAR` | `06-A` | `CAPTAIN TICKTOCK` | 3 | `PUNCTUAL EVENING, MISS ANGEL...` | 31 | PASS |
| `CUT_S3_CLEAR` | `06-B` | `SOPHIE` | 1 | `MEW... OH! THE HARBOR LANTERNS` | 30 | PASS |
| `CUT_S3_CLEAR` | `06-B` | `SOPHIE` | 2 | `ARE GLOWING BRIGHT AGAIN! AND` | 29 | PASS |
| `CUT_S3_CLEAR` | `06-B` | `SOPHIE` | 3 | `LOOK AT THOSE AURORA RIBBONS!` | 29 | PASS |
| `CUT_S3_CLEAR` | `06-C` | `PAPRIKA` | 1 | `THREE STAR CHIMES SAVED! ONLY` | 29 | PASS |
| `CUT_S3_CLEAR` | `06-C` | `PAPRIKA` | 2 | `TWO LEFT! NEXT STOP: CRYSTAL` | 28 | PASS |
| `CUT_S3_CLEAR` | `06-C` | `PAPRIKA` | 3 | `AURORA CAVERNS! LET'S FLY!` | 26 | PASS |
| `CUT_S4_CLEAR` | `07-A` | `SOPHIE` | 1 | `MEW... THE CRYSTAL CHOIR GATE` | 29 | PASS |
| `CUT_S4_CLEAR` | `07-A` | `SOPHIE` | 2 | `BUILT A BRIDGE OF STARLIGHT` | 27 | PASS |
| `CUT_S4_CLEAR` | `07-A` | `SOPHIE` | 3 | `STRAIGHT TO THE CLOCKTOWER!` | 27 | PASS |
| `CUT_S4_CLEAR` | `07-B` | `SHOYU` | 1 | `MRROW! THERE'S COUNT NEMU'S` | 27 | PASS |
| `CUT_S4_CLEAR` | `07-B` | `SHOYU` | 2 | `STARLIT CLOCKTOWER! HE STILL` | 28 | PASS |
| `CUT_S4_CLEAR` | `07-B` | `SHOYU` | 3 | `HAS THE LAST CROWN STAR CHIME!` | 30 | PASS |
| `CUT_S4_CLEAR` | `07-C` | `PAPRIKA` | 1 | `FOUR CHIMES RINGING! ONE BIG` | 28 | PASS |
| `CUT_S4_CLEAR` | `07-C` | `PAPRIKA` | 2 | `OWL LEFT TO WAKE UP! HOLD ON` | 28 | PASS |
| `CUT_S4_CLEAR` | `07-C` | `PAPRIKA` | 3 | `TIGHT, SHOYU AND SOPHIE!` | 24 | PASS |
| `CUT_S5_PREBOSS` | `08-A` | `COUNT NEMU` | 1 | `YAAAWN... HOOT! YOU LITTLE CATS` | 31 | PASS |
| `CUT_S5_PREBOSS` | `08-A` | `COUNT NEMU` | 2 | `AGAIN?! DO YOU KNOW HOW HARD IT` | 31 | PASS |
| `CUT_S5_PREBOSS` | `08-A` | `COUNT NEMU` | 3 | `IS TO NAP WITH CHIMES RINGING?` | 30 | PASS |
| `CUT_S5_PREBOSS` | `08-B` | `COUNT NEMU` | 1 | `BEHOLD THE CROWN STAR CHIME!` | 28 | PASS |
| `CUT_S5_PREBOSS` | `08-B` | `COUNT NEMU` | 2 | `AS LORD OF NAPTIME, I SENTENCE` | 30 | PASS |
| `CUT_S5_PREBOSS` | `08-B` | `COUNT NEMU` | 3 | `THIS WHOLE SKY TO SILENCE! ZZZ!` | 31 | PASS |
| `CUT_S5_PREBOSS` | `08-C` | `PAPRIKA` | 1 | `NYAA! NAPS ARE NICE, COUNT NEMU,` | 32 | PASS |
| `CUT_S5_PREBOSS` | `08-C` | `PAPRIKA` | 2 | `BUT FRIENDS AND PLAYTIME MAKE` | 29 | PASS |
| `CUT_S5_PREBOSS` | `08-C` | `PAPRIKA` | 3 | `THE SKY SHINE! GIVE IT BACK!` | 28 | PASS |
| `CUT_S5_PHASE3` | `08-D` | `COUNT NEMU` | 1 | `WHOA-HOOT! WATCH THE NIGHTCAP!` | 30 | PASS |
| `CUT_S5_PHASE3` | `08-D` | `COUNT NEMU` | 2 | `MY GOLDEN POM-POM HOLDS ALL MY` | 30 | PASS |
| `CUT_S5_PHASE3` | `08-D` | `COUNT NEMU` | 3 | `NAP MAGIC! FULL LULLABY POWER!` | 30 | PASS |
| `CUT_S5_PHASE3` | `08-E` | `SHOYU` | 1 | `MRROW! HIS GOLDEN NIGHTCAP IS` | 29 | PASS |
| `CUT_S5_PHASE3` | `08-E` | `SHOYU` | 2 | `SLIPPING! ONE BIG BONK, PAPRIKA!` | 32 | PASS |
| `CUT_S5_DEFEAT` | `08-F` | `COUNT NEMU` | 1 | `HOOT?! MY NIGHTCAP... I'M AWAKE!` | 32 | PASS |
| `CUT_S5_DEFEAT` | `08-F` | `COUNT NEMU` | 2 | `OH MY FEATHERS... I WAS SO` | 26 | PASS |
| `CUT_S5_DEFEAT` | `08-F` | `COUNT NEMU` | 3 | `CRANKY WITHOUT MY COZY NAP!` | 27 | PASS |
| `CUT_S5_DEFEAT` | `08-G` | `COUNT NEMU` | 1 | `PLEASE FORGIVE THIS SILLY OWL.` | 30 | PASS |
| `CUT_S5_DEFEAT` | `08-G` | `COUNT NEMU` | 2 | `HERE IS THE CROWN STAR CHIME.` | 29 | PASS |
| `CUT_S5_DEFEAT` | `08-G` | `COUNT NEMU` | 3 | `MAYBE PLAYTIME IS NOT SO BAD...` | 31 | PASS |
| `CUT_S5_DEFEAT` | `08-H` | `PAPRIKA` | 1 | `NYAA! OF COURSE WE FORGIVE YOU!` | 31 | PASS |
| `CUT_S5_DEFEAT` | `08-H` | `PAPRIKA` | 2 | `COME TO THE AETHER SANCTUARY!` | 29 | PASS |
| `CUT_S5_DEFEAT` | `08-H` | `PAPRIKA` | 3 | `WE HAVE STAR TREATS AND SUNBEAMS!` | 33 | PASS |
| `CUT_ENDING` | `10-A` | `NARRATOR` | 1 | `ALL FIVE STAR CHIMES RING OUT` | 29 | PASS |
| `CUT_ENDING` | `10-A` | `NARRATOR` | 2 | `ACROSS THE AETHER SANCTUARY!` | 28 | PASS |
| `CUT_ENDING` | `10-A` | `NARRATOR` | 3 | `WARM SUNSHINE FILLS EVERY REALM.` | 32 | PASS |
| `CUT_ENDING` | `10-B` | `SOPHIE` | 1 | `MEW... THE CHIMES SOUND SWEETER` | 31 | PASS |
| `CUT_ENDING` | `10-B` | `SOPHIE` | 2 | `THAN EVER! FOOD BOWLS AND STAR` | 30 | PASS |
| `CUT_ENDING` | `10-B` | `SOPHIE` | 3 | `TREATS ARE READY FOR EVERYONE!` | 30 | PASS |
| `CUT_ENDING` | `10-C` | `COUNT NEMU` | 1 | `HOOT... THESE STAR TREATS ARE` | 29 | PASS |
| `CUT_ENDING` | `10-C` | `COUNT NEMU` | 2 | `SPLENDID! PLAY FIRST, NAP AFTER` | 31 | PASS |
| `CUT_ENDING` | `10-C` | `COUNT NEMU` | 3 | `IN A SUNBEAM... YAAAWN... ZZZ!` | 30 | PASS |
| `CUT_ENDING` | `10-D` | `PAPRIKA` | 1 | `WHEEE! BEST SKY PICNIC EVER!` | 28 | PASS |
| `CUT_ENDING` | `10-D` | `PAPRIKA` | 2 | `THANK YOU FOR FLYING WITH US,` | 29 | PASS |
| `CUT_ENDING` | `10-D` | `PAPRIKA` | 3 | `FRIEND! SEE YOU NEXT PLAYTIME!` | 30 | PASS |
| `CUT_SECRET_100` | `10-S1` | `PAPRIKA` | 1 | `NYAA! YOU FOUND EVERY SINGLE` | 28 | PASS |
| `CUT_SECRET_100` | `10-S1` | `PAPRIKA` | 2 | `STAR TREAT IN ALL FIVE REALMS!` | 30 | PASS |
| `CUT_SECRET_100` | `10-S1` | `PAPRIKA` | 3 | `YOU ARE A TRUE SKY ANGEL!` | 25 | PASS |
| `CUT_SECRET_100` | `10-S2` | `COUNT NEMU` | 1 | `HOOT! EVEN MY SECRET MIDNIGHT` | 29 | PASS |
| `CUT_SECRET_100` | `10-S2` | `COUNT NEMU` | 2 | `SNACK STASH?! WELL PLAYED!` | 26 | PASS |
| `CUT_SECRET_100` | `10-S2` | `COUNT NEMU` | 3 | `SWEET DREAMS, STAR CHAMPION!` | 28 | PASS |

### 6.2 Headers, UI Copy & Credits Roll Audit Summary

| Category | Longest String | Max Len | Limit | Charset Check | Status |
| :--- | :--- | :---: | :---: | :--- | :---: |
| Dialogue Lines (`113` total) | `SUNLIT SKY MEADOW! HELP, PAPRIKA!` / `TICK-TOCK! HALT, SKY TRESPASSERS!` / `WE HAVE STAR TREATS AND SUNBEAMS!` | `33` | `<= 34` | Uppercase ASCII `32..90` only | **PASS** |
| Chapter Headers (`8` total) | `STAGE 4: CRYSTAL AURORA CAVERNS` | `31` | `<= 34` | Uppercase ASCII `32..90` only | **PASS** |
| Speaker Tags (`6` total) | `KING GRUMBLEPUFF` / `CAPTAIN TICKTOCK` | `16` | `<= 24` | Uppercase ASCII `32..90` only | **PASS** |
| Game Over & Prompts (`8` total) | `PAPRIKA NEEDS A QUICK CATNAP,` / `THEN RIGHT BACK TO THE SKIES!` | `29` | `<= 34` | Uppercase ASCII `32..90` only | **PASS** |
| Credits Roll (`27` lines) | `COUNT NEMU, LORD OF NAPTIME` / `(C) 2026 DANIELA PETRUZALEK` | `27` | `<= 34` | Uppercase ASCII `32..90` only | **PASS** |
| Control Hint Bar (`1` line) | `A:NEXT   START:SKIP` | `19` | `<= 34` | Uppercase ASCII `32..90` only | **PASS** |
