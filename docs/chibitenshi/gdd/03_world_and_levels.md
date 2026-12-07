# Chibi Tenshi GDD 03: World & 5-Level Progression Blueprint

This specification defines the complete 5-stage world architecture, Mega Drive tilemap geometry, jump-gap safety standards, zone-by-zone level layouts, companion rules, and battery SRAM progression for **Chibi Tenshi**. Every coordinate, gap width, ceiling height, collectible quota, and ROM table fits strictly within Sega Mega Drive hardware budgets (`320x224`, `HeightTiles: 32`, `<= 490` enemy+boss VRAM tiles per stage, zero heap allocations).

---

## 1. World Map & Difficulty Curve Overview

Paprika's sky-sanctuary adventure progresses across **5 distinct biomes** from bright morning meadows to the velvet midnight observatory of Count Nemu. Each stage introduces one signature traversal mechanic, escalates enemy synergy, and ends with either a **Boss Encounter** (Stages 1, 3, 5) or a **Set-Piece Bell Climax** (Stages 2, 4) awarding one of the five **Star Chimes**.

| Stage | Title (Uppercase HUD/Map) | Width (`Tiles` / `px` / `Screens`) | ROM Map Size (`Tiles` + `Attr`) | Signature Gizmos & Mechanics | Active Enemy Roster (Max 4/Stage) | Boss / Climax (`cols`) | Collectibles (`Stars` / `Food` / `Balls`) | Signature Form Showcase |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **1** | `SUNLIT SKY MEADOW` | `240` / `1920` / `6.0` | `19,200 B` | Bounce Clouds, First Cat-Tunnel, Bell-Switch Gate, Companion Reunions | Grumblepuff, Zippy Bee (`2`) | **King Grumblepuff** (`5 HP`, `cols 200..239`) + Meadow Star Chime | `20` / `2` / `6` (+dispenser) | Balanced dual-form onboarding & fetch loop |
| **2** | `HONEYCOMB WINDMILLS` | `280` / `2240` / `7.0` | `22,400 B` | Wind Updrafts, Bounce Clouds, Windmill Bell Gates, Timber Attic Tunnels | Grumblepuff, Zippy Bee, Snooze-Turret (`3`) | **The Great Windmill Bell** (3 Bell Switches, `cols 240..279`) + Amber Star Chime | `25` / `3` / `8` | **Cat-Girl Flutter** soaring on updrafts & orb deflection |
| **3** | `LANTERN CLOUD HARBOR` | `280` / `2240` / `7.0` | `22,400 B` | Moving Cloud Ferries, Under-Dock Cat-Tunnels, Harbor Bell Gate | Zippy Bee, Snooze-Turret, Shell-Snorer, Gear-Hopper (`4`) | **Captain Ticktock** Mid-Boss (`7 HP`, `cols 240..279`) + Lantern Star Chime | `25` / `3` / `8` (+dispenser) | **Cat-Girl Purr Wave** shell-flipping & ferry timing |
| **4** | `CRYSTAL AURORA CAVERNS` | `300` / `2400` / `7.5` | `24,000 B` | Prism Moving Platforms, Updraft Chimneys, Crystal Cat-Tunnel Maze, Thorn Hazards | Snooze-Turret, Shell-Snorer, Prism-Bat (`3`) | **The Crystal Choir Gate** (2 Prism Lifts + 2 Bells + Guards, `cols 260..299`) + Aurora Star Chime | `30` / `3` / `8` | **Pure Cat** secret vaults, 3-tile mazes & 7-tile pounces |
| **5** | `STARLIT CLOCKTOWER` | `320` / `2560` / `8.0` | `25,600 B` | Pendulum Ferries, Dual-Form Bell Vault, Updrafts, Bounce Clouds, Gear Hazards | Snooze-Turret, Shell-Snorer, Prism-Bat, Gear-Hopper (`4`) | **Count Nemu Observatory** (`10 HP`, 3 phases, `cols 280..319`) + Crown Star Chime | `30` / `4` / `10` (+dispenser) | Full mastery of both forms, gizmos & boss phasing |
| **ALL** | **5 STAGES TOTAL** | **`1,420` tiles (`11,360 px`)** | **`113,600 B` ROM (`0 B` WRAM)** | **All 6 Gizmos** | **5 enemy types (<=4 active/stage)** | **3 Bosses + 2 Set-Pieces** | **`130` / `15` / `40`** | **100% Crown at `130/130` Star Treats** |

### Difficulty & Reward Pacing
- **Extra Lives (`1UP`)**: Awarded every `50` cumulative Star Treats collected (`50` and `100` in a standard playthrough; `130` total across all 5 stages).
- **Food Bowls**: Dedicated `HP` recovery pickups (`+2 Hearts` + `happyTimer = 36` blush). Food Bowls do **not** inflate the `130` Star Treat quota; every stage places a guaranteed Food Bowl near the midpoint and/or directly before its Boss or Climax gate.
- **Stage 5 VRAM Guardrail**: Stage 5 omits Grumblepuff so only `4` standard enemy types (**Snooze-Turret, Shell-Snorer, Prism-Bat, Gear-Hopper**) plus **Count Nemu** share the stage's enemy+boss VRAM pool (`<= 490` tiles).

---

## 2. Platforming Geometry & Tile-Coordinate Standards

### 2.1 Viewport, HUD & Tilemap Streaming Contract
- **Resolution**: `320x224` (`40x28` tiles, `8x8` px per tile).
- **Window Plane HUD**: Locked to top `3` rows (`rows 0..2`, `y = 0..23 px`) via `scr.DockWindowTop(3)`.
- **Playable Area**: Rows `3..27` (`y = 24..223 px`, `25` visible gameplay rows).
- **ROM Map Format**: Flat column-major `tilemap.Map` (`IsChunked: false`, `HeightTiles: 32`, `VisibleRows: 28`).
  - Tile word offset for `(col, row)`: `(col*32 + row) * 2` (big-endian `uint16`).
  - Collision nibble offset for `(col, row)`: `col*16 + (row >> 1)` (`highFirst: true`, 2 tiles per byte).
  - Rows `28..31` are zero-padded ROM alignment rows never rendered on screen.
- **Scroller Streaming**: `tilemap.Scroller` configured with `StartRow: 3`, `RowsPerFrame: 13`, streaming `25` playable rows (`3..27`) across `2` frames at `<= 3 px/frame` scroll speed with zero frame drops.
- **Pit Recovery Threshold**: `py > 208` (body center `Y` below `208 px`, meaning `footY > 216 px` = below `row 26`). Dipping into a river or cloud-sea triggers sparkle-feather recovery to `(safeX, safeY - 12)` (`-1 Heart`, `60f` invulnerability; Stage 1 opening river remains gentle recovery if at `1 Heart` only? No: consistent across all stages, pit fall costs `1 Heart` and respawns at last grounded safe spot, or triggers stage retry from checkpoint at `0 Hearts`).

### 2.2 Vertical Row Band Architecture
All 5 stages adhere to consistent vertical bands so platform elevations remain readable under the 3-row HUD and clear of the pit boundary:

| VDP Row Band | Pixel `Y` Range | Role in Level Design | Design Constraint |
| :--- | :--- | :--- | :--- |
| **`Rows 0..2`** | `0..23` | Locked Window Plane HUD | Never place solid geometry or collectibles here. |
| **`Rows 3..6`** | `24..55` | Upper Sky / Cavern Roof Frame | Keep `rows 3..5` passable above high walkways so Paprika's `24 px` head clearance never clips the HUD edge. |
| **`Rows 7..11`** | `56..95` | High Canopy / Updraft Apex / Prism-Bat Perches / Secret Ledges | Maximum climbable floor surface is `row 10` (`y = 80`, leaving `7` open rows below HUD). |
| **`Rows 12..16`** | `96..135` | Upper Platforms / Windmill Rafters / Bonus Pure-Cat Shelves | Primary tier for secondary routes, Bell Switches, and Bounce Cloud landings. |
| **`Rows 17..22`** | `136..183` | Mid Terraces (`17..19`) & Main Ground (`20..22`) | Default walking floor is `row 20..22` (`footY = 160..176`, matching Stage 1 spawn `Y = 168`, `Bottom = 8`). |
| **`Rows 23..25`** | `184..207` | Sub-Surface Earth / Deep Crystal Vault Floor (`max row 25`) | Deepest safe walkable floor is `row 25` (`footY = 200`, `py = 192`, safe margin above `py > 208`). |
| **`Rows 26..27`** | `208..223` | River / Cloud-Sea / Clockwork Abyss | Pit recovery zone (`py > 208`). Animated water/cloud tiles sit on `rows 25..27` with `AttrAir`. |

### 2.3 Character Physics & Jump-Gap Safety Table
Physics uses `physics.SubShift9` (`512` subpixels/px), gravity `0.25 px/f^2`, max fall `5 px/f`, `6f` coyote time, and `6f` jump buffer:

| Metric | Cat-Girl Angel (`formCatGirl`) | Pure Cat Angel (`formPureCat`) | Level Design Enforcement Rule |
| :--- | :--- | :--- | :--- |
| **Hitbox (`L/R/T/B`)** | `8/8/24/8` (`16x32 px`, `2x4` tiles) | `12/12/16/8` (`24x24 px`, `3x3` tiles) | Standing clearance: Cat-Girl needs `>= 4` tiles (`5` comfortable); Pure Cat needs `>= 3` tiles. |
| **Run Speed** | `2 px/frame` | `3 px/frame` | Pure Cat clears wide horizontal gaps and speed-tunnels 50% faster. |
| **Jump Impulse & Apex** | `-5 px/f` -> `~48 px` (`6.0` tiles) | `-6 px/f` -> `~68 px` (`8.5` tiles) | Mandatory vertical steps never exceed **`5` tiles (`40 px`)** without a Bounce Cloud or Updraft. |
| **Flat Jump Distance** | `~80 px` (`10` tiles) | `~144 px` (`18` tiles) | Mandatory unassisted gaps never exceed **`8` tiles (`64 px`)**. |
| **Flutter Glide Reach** | `VY = +0.5 px/f` -> up to `~128 px` (`16` tiles) | `VY = +1.0 px/f` -> up to `~176 px` (`22` tiles) | Optional Flutter-assisted spans (e.g. Stage 4.5 spire) cap at `10` tiles with downward drop. |
| **Pure Cat Secret Ledge** | Unreachable without gizmo | Single pounce (`6..7` tiles vertical) | Hidden bonus ledges use **`7`-tile (`56 px`)** vertical steps. |
| **Bounce Cloud Lift** | `-8 px/f` (`~120 px` max; design `8..10` tiles) | `-8 px/f` (`~120 px` max; design `8..10` tiles) | Always place landing platform `6..9` tiles above the Bounce Cloud top. |
| **Wind Updraft Lift** | Holding `BtnA`: `-2.5 px/f` steady rise | Holding `BtnA`: `-1.0 px/f` slow hover | Updraft shafts are `2..4` tiles wide; Cat-Girl Flutter reaches top effortlessly. |

### 2.4 Cat-Tunnel (`3-Tile`) Specification
Every Cat-Tunnel across Stages 1 to 5 uses an identical, hardware-verified vertical cross-section:
- **Floor**: `AttrSolid` at `floorRow` (typically `row 22`, `row 20`, `row 14`, or `row 25`).
- **Open Passage**: `AttrAir` on `rows [floorRow - 3 .. floorRow - 1]` (exact **`3` tiles = `24 px`** vertical opening).
- **Ceiling**: `AttrSolid` at `row = floorRow - 4` (and above).
- **Transform Safety Lock**: Pressing `BtnC` while Pure Cat inspects tiles overlapping `[px - 8, px + 8]` at `row = floorRow - 4`. If any tile is `AttrSolid`, transformation to Cat-Girl is blocked cleanly with a soft chirp SFX and zero clipping.

### 2.5 Collision Attribute Nibble Mapping (`tilemap.Map.Attr`)
Packed `4`-bit nibbles match `github.com/danicat/chibiten/tilemap` constants:

| Nibble | Constant | Collision Behavior | Visual Usage |
| :--- | :--- | :--- | :--- |
| **`0`** | `tilemap.AttrAir` | Passable | Sky, arches, flowers, lanterns, animated river/cloud-sea (`rows 25..27`). |
| **`1`** | `tilemap.AttrSolid` | 4-sided solid wall/floor/ceiling | Ground, cliffs, bridge piers, masonry, Cat-Tunnel ceilings. |
| **`2`** | `tilemap.AttrOneWay` | Solid from above only (`VY >= 0`, `prevFootY <= tileTop`) | Cloud terraces, flower bridges, windmill rafters, ship rigging, crystal ledges. |
| **`3`** | `tilemap.AttrLadder` | Reserved (`chibiten/tilemap` standard) | Unused in Chibi Tenshi. |
| **`4`** | `tilemap.AttrHazard` | Solid/contact damage (`-1 Heart`, `60f` i-frames, gentle upward knockback) | Crystal thorns (Stage 4), exposed brass gear teeth (Stage 5). |

*Note*: Dynamic **Bell-Switch Gates** render as sprites/tile-overlays and enforce a dynamic solid AABB blocker until their paired Bell Switch is rung, keeping `tilemap.Map.Attr` 100% immutable in ROM.

### 2.6 Boss & Climax Camera Lock Standard
Every stage reserves its **final `40` columns** (`320 px`, exact 1 screen wide) as a self-contained Boss Arena or Set-Piece Climax:
- **Lock Trigger**: Crossing `col = WidthTiles - 37` (`3` tiles inside the arena) snaps and locks `scroller.CamX = (WidthTiles - 40) * 8`.
- **Entry Seal**: A thematic barrier spawns at `col = WidthTiles - 40` so Paprika cannot walk backward out of the lock.
- **No Bottomless Pits**: All 5 Stage finales have continuous `AttrSolid` floors across the entire `40`-column room so combat and Bell puzzles stay fair and focused.

---

## 3. Zone-by-Zone Stage Blueprints

Coordinate notation: `(cX, rY)` denotes tile column `X`, tile row `Y`. Pixel coordinates are `x = cX * 8`, `y = rY * 8` (ground surface `rY` means feet rest on `y = rY * 8`).

---

### Stage 1: `SUNLIT SKY MEADOW`
- **Width**: `240` tiles (`1920 px`, `6` screens, `cols 0..239`)
- **Checkpoint**: `col 124, row 20` (`x = 992, y = 160`)
- **Boss Camera Lock**: `camX = 1600` (`cols 200..239`)
- **Active Enemies (`2` types)**: Grumblepuff, Zippy Bee | **Boss**: King Grumblepuff (`5 HP`)
- **Collectibles**: `20` Star Treats, `2` Food Bowls, `6` Paper Balls (+ arena dispenser)

| Zone | `Col` Range | Ground / Elevation & Key Geometry | Gizmos, Cat-Tunnels & Companions | Enemies | Collectibles (`Stars` / `Food` / `Balls`) |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **1.1 Opening Meadow** | `0..39` | Flat meadow `r22` (`0..39`); one-way flower cloud `c18..25, r18` (`4`-tile step). Spawn at `(4.5, r22)` (`x=36, y=168`). | Tutorial signpost `(c8, r21)`. | `1` Grumblepuff (`c26..36, r22`). | **3 Stars**: `(12,20)`, `(20,16)`, `(23,16)`<br>**0 Food**<br>**1 Ball**: `#1 (14,21)` |
| **1.2 Flower Bridge & River** | `40..79` | River `c46..73, r25..27`. West bank `c40..46, r22` -> Pier `c47..51, r20` -> `4`-tile gap -> Island `c56..63, r20` + cloud perch `c58..61, r15` (`5`-tile step) -> `5`-tile gap -> East pier `c69..73, r20` -> Bank `c74..79, r22`. | Animated sunlit river tiles (`rows 25..27`). | `1` Zippy Bee (`c52..64, r17`), `1` Grumblepuff (`c74..79, r22`). | **4 Stars**: `(49,18)`, `(59,13)`, `(60,13)`, `(71,18)`<br>**0 Food**<br>**1 Ball**: `#2 (57,19)` |
| **1.3 Shoyu's Terrace & First Cat-Tunnel** | `80..119` | Steps `c80..87, r22` -> `c88..95, r19` (`3`-tile step) -> Shoyu Terrace `c96..111, r18` (`AttrOneWay` top; solid arch ceiling `r18` on `c94..111`) -> exit `c112..119, r20`. High Pure-Cat bonus cloud `c100..107, r11` (`7`-tile step). | **Cat-Tunnel 1A**: `c94..111`, floor `r22`, open `r19..21` (`3` tiles), ceiling `r18`.<br>**Shoyu Reunion**: `(c103, r18)` (`x=824, y=144`). | `1` Grumblepuff (`c82..87, r22`), `1` Zippy Bee (`c112..119, r16`). | **4 Stars**: `(99,20)`, `(105,20)` [tunnel], `(103,9)` [Pure Cat ledge], `(115,18)`<br>**1 Food**: `#1 (108,21)` [tunnel]<br>**1 Ball**: `#3 (97,17)` |
| **1.4 Checkpoint Lantern Shrine & Bounce Cloud Terrace** | `120..159` | Shrine terrace `c120..129, r20`. River canyon `c130..149`. High cloud `c137..144, r14`; lower safety island `c138..143, r20`. East cliff `c151..159, r17`. | **Checkpoint Shrine**: `(c124, r20)`.<br>**Bounce Cloud #1**: `(c133, r22)` (`8`-tile lift to `r14`).<br>**Bounce Cloud #2**: `(c147, r21)` (lifts to `c151, r17`). | `2` Zippy Bees (`c135..143, r12`; `c146..154, r16`), `1` Grumblepuff (`c152..158, r17`). | **4 Stars**: `(133,16)`, `(140,12)`, `(142,12)`, `(147,15)`<br>**0 Food**<br>**1 Ball**: `#4 (127,19)` |
| **1.5 Sophie's Garden & Bell-Switch Gate** | `160..199` | Garden `c160..176, r20` -> ground `c177..199, r22`. Gazebo perch `c179..183, r17` (`AttrOneWay`). Pure-Cat alcove `c186..190` (floor `r22`, open `r19..21`, ceiling `r18`). Pre-boss deck `c194..199, r22`. | **Sophie Reunion**: `(c168, r20)` (`x=1344, y=160`).<br>**Bell Switch**: `(c184, r14)` opens **Slumber Gate** at `(c192, r16..21)`. | `2` Grumblepuffs (`c177..185, r22`; `c186..191, r22`), `1` Zippy Bee (`c182..190, r12`). | **5 Stars**: `(164,18)`, `(172,18)`, `(181,15)`, `(188,20)`, `(196,19)`<br>**1 Food**: `#2 (194,21)` [pre-boss]<br>**2 Balls**: `#5 (171,19)`, `#6 (196,21)` |
| **1.6 King Grumblepuff Boss Arena** | `200..239` | Locked 40-col flat arena `c200..239, r22`. Two symmetrical cloud perches (`AttrOneWay`): West `c206..212, r17` and East `c227..233, r17` (`5`-tile step). | Entry lock `c203`; seal `c200`. **Ball Dispenser**: `(c204, r21)`. **Shoyu** `(c201, r20)`, **Sophie** `(c238, r20)`. **Meadow Star Chime**: `(c220, r19)`. | **Boss: King Grumblepuff** (`5 HP`, spawn `c228, r22`). | **0 Stars** / **0 Food** / **0 Fixed Balls** (dispenser active) |

#### Stage 1 Key Diagrams: Zone 1.3 (Shoyu & First Cat-Tunnel) and Zone 1.6 (King Grumblepuff Arena)
```text
ZONE 1.3 (cols 88..119)                         ZONE 1.6 BOSS ARENA (cols 200..239, camX=1600)
r09        * (Pure Cat 7-tile secret)           r14
r11      ======                                 r15
r15                                             r17 |     =======               =======      |
r17            [SHOYU]                          r18 |                                        |
r18    o=================                       r19 |                   [CHIME]              |
r19 ===################## (ceiling r18)         r20 |[SHOYU]                         [SOPHIE]|
r20    |   *     *    F | (3-tile Cat-Tunnel)   r21 |   [DISP]                  [KING GP]    |
r22 ===+================+======                 r22 ==========================================
   88   94       105  111  119                      200  204    212    220    227  233     239
Legend: === Solid | ---/=== OneWay | ### Tunnel Ceiling | * Star | F Food | o Ball
```

---

### Stage 2: `HONEYCOMB WINDMILLS`
- **Width**: `280` tiles (`2240 px`, `7` screens, `cols 0..279`)
- **Checkpoint**: `col 144, row 20` (`x = 1152, y = 160`)
- **Climax Camera Lock**: `camX = 1920` (`cols 240..279`)
- **Active Enemies (`3` types)**: Grumblepuff, Zippy Bee, Snooze-Turret | **Climax**: The Great Windmill Bell (3 Bell Switches)
- **Collectibles**: `25` Star Treats, `3` Food Bowls, `8` Paper Balls

| Zone | `Col` Range | Ground / Elevation & Key Geometry | Gizmos & Cat-Tunnels | Enemies | Collectibles (`Stars` / `Food` / `Balls`) |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **2.1 Sunlit Mill Yard** | `0..45` | Yard `c0..45, r22`; mill porch `c18..31, r19` (`3`-tile step); barn loft `c24..34, r15` (`AttrOneWay`, `4`-tile step). | **Intro Wind Updraft**: `c38..40, r11..22` (safe floor below; teaches Cat-Girl Flutter lift). | `1` Grumblepuff (`c18..30, r19`), `1` Zippy Bee (`c32..42, r14`). | **4 Stars**: `(12,20)`, `(26,13)`, `(39,15)`, `(39,12)`<br>**0 Food**<br>**1 Ball**: `#1 (16,21)` |
| **2.2 First Updraft Shaft** | `46..91` | Chasm `c52..85`. West ledge `c46..51, r19`; Balcony A `c60..66, r14`; Lower safety deck `c65..69, r21`; Balcony B `c76..81, r12`; East entry `c86..91, r16`. All gaps `3..4` tiles from updraft columns. | **Updraft #1**: `c54..57, r10..27`.<br>**Updraft #2**: `c70..73, r8..27`.<br>**Updraft #3**: `c83..85, r11..27`. | `2` Zippy Bees (`c56..66, r12`; `c72..82, r10`), `1` Snooze-Turret (`c79, r12`, first encounter!). | **5 Stars**: `(55,15)`, `(63,12)`, `(71,11)`, `(78,10)`, `(84,13)`<br>**1 Food**: `#1 (67,20)` [lower deck]<br>**1 Ball**: `#2 (62,13)` |
| **2.3 High Rafters & Pure-Cat Attic Secret** | `92..139` | Two-tier mill interior: main floor `c92..139, r22`; mid rafters `c106..114, r17` (`AttrOneWay`); attic launch ledge `c96..103, r14`. | **Bounce Cloud**: `(c95, r21)` lifts to `r14`.<br>**Bell Switch**: `(c116, r14)` opens **Mill Gate** `(c124, r17..21)`.<br>**Cat-Tunnel 2A (Attic)**: `c104..132`, floor `r14`, open `r11..13` (`3` tiles), solid roof `r10`; drops behind gate at `c134`. | `2` Grumblepuffs (`c98..112, r22`; `c126..136, r22`), `1` Snooze-Turret (`c118, r22`). | **5 Stars**: `(108,12)`, `(115,12)`, `(122,12)` [attic]; `(100,19)`, `(130,20)` [main]<br>**1 Food**: `#2 (128,13)` [attic]<br>**2 Balls**: `#3 (102,21)`, `#4 (110,16)` |
| **2.4 Checkpoint Mill Shrine** | `140..185` | Shrine terrace `c140..151, r20`. Gap `c152..163`. Mill Roof `c164..173, r15` (with lower floor `c164..173, r20`). `6`-tile gap `c174..179` -> East Balcony `c180..185, r18`. | **Checkpoint Shrine**: `(c144, r20)`.<br>**Bounce Clouds**: `(c155, r22)` & `(c161, r20)`.<br>**Cat-Tunnel 2B**: `c165..172`, floor `r20`, open `r17..19`, ceiling `r16`. | `1` Zippy Bee (`c154..164, r14`), `1` Grumblepuff (`c165..172, r15`), `1` Snooze-Turret (`c182, r18`). | **4 Stars**: `(155,15)`, `(168,13)`, `(169,18)` [tunnel], `(176,15)`<br>**0 Food**<br>**1 Ball**: `#5 (148,19)` |
| **2.5 Breezy Bridge Gauntlet** | `186..239` | Suspension bridges (`AttrOneWay, r19`) joining 3 pylons (`c196..203`, `c214..221`, `c232..239`, `r19`). Bonus Pure-Cat perch `c214..221, r12` (`7`-tile step above Pylon 2). | **Updraft #4**: `c206..209, r10..27`.<br>**Updraft #5**: `c224..227, r10..27`. | `2` Snooze-Turrets (`c200, r19`; `c218, r19`), `2` Zippy Bees (`c204..214, r15`; `c222..232, r14`), `1` Grumblepuff (`c233..238, r19`). | **4 Stars**: `(191,17)`, `(207,13)`, `(217,10)` [bonus], `(225,13)`<br>**1 Food**: `#3 (235,18)` [pre-climax]<br>**2 Balls**: `#6 (198,18)`, `#7 (216,18)` |
| **2.6 The Great Windmill Bell Climax** | `240..279` | Locked 40-col stone mill court `c240..279, r23` (no pits). West Rafter `c244..250, r16`; Crown Beam `c256..264, r10`; East Rafter `c269..276, r16` (all `AttrOneWay`). Sealed pedestal `c258..262, r21`. | **3 Bell Switches**: West `(246,13)`, Crown `(260,7)`, East `(274,13)`.<br>**Bounce Clouds**: `(244,22)`, `(275,22)`.<br>**Center Updraft**: `c258..261, r6..23`.<br>Unlocks **Amber Star Chime** `(c260, r20)`. | `2` Snooze-Turrets (`c249, r16`; `c270, r16`), `1` Zippy Bee (`c252..268, r9`). | **3 Stars**: `(247,11)`, `(260,5)`, `(273,11)`<br>**0 Food**<br>**1 Ball**: `#8 (253,22)` |

#### Stage 2 Key Diagram: Zone 2.6 (The Great Windmill Bell Climax)
```text
ZONE 2.6 GREAT WINDMILL BELL CLIMAX (cols 240..279, camX=1920)
r05 |                   *                    |
r07 |                  [B2]                  |  [B1],[B2],[B3] = 3 Bell Switches
r09 |             ~ ~ (BEE) ~ ~              |  ^^^^ = Center Wind Updraft (c258..261)
r10 |               =========                |  (BC) = Bounce Cloud
r11 |      *            ^              *     |
r13 |     [B1]          ^            [B3]    |
r16 |    ======(T)      ^        (T)=======  |  (T)  = Snooze-Turret
r20 |                   ^ [AMBER CHIME]      |
r22 |   (BC)       o    ^              (BC)  |  o    = Paper Ball #8
r23 ==========================================
    240  244  250  253 258..261     270 275 279
```

---

### Stage 3: `LANTERN CLOUD HARBOR`
- **Width**: `280` tiles (`2240 px`, `7` screens, `cols 0..279`)
- **Checkpoint**: `col 144, row 19` (`x = 1152, y = 152`)
- **Boss Camera Lock**: `camX = 1920` (`cols 240..279`)
- **Active Enemies (`4` types)**: Zippy Bee, Snooze-Turret, Shell-Snorer, Gear-Hopper | **Mid-Boss**: Captain Ticktock (`7 HP`)
- **Collectibles**: `25` Star Treats, `3` Food Bowls, `8` Paper Balls

| Zone | `Col` Range | Ground / Elevation & Key Geometry | Gizmos & Cat-Tunnels | Enemies | Collectibles (`Stars` / `Food` / `Balls`) |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **3.1 Dusk Pier** | `0..45` | Timber pier `c0..45, r21` over teal cloud-sea `r25..27`. Overhead rigging `c18..28, r16` (`AttrOneWay`, `5`-tile step). | Illuminated paper lantern posts (BG parallax + FG posts). | `1` Shell-Snorer (`c22..34, r21`, Purr Wave flip tutorial!), `1` Zippy Bee (`c34..43, r15`). | **4 Stars**: `(10,19)`, `(22,14)`, `(25,14)`, `(38,19)`<br>**0 Food**<br>**1 Ball**: `#1 (14,20)` |
| **3.2 Lantern Ferry Crossing** | `46..91` | Cloud-sea channel `c50..85`. West wharf `c46..49, r21`; Mid Buoy Dock `c66..71, r20`; Pure-Cat buoy perch `c66..71, r13` (`7`-tile pounce); East wharf `c86..91, r20`. | **Cloud Ferry #1**: `4`-tile horiz `c52..64, r20` (`1 px/f`).<br>**Cloud Ferry #2**: `4`-tile horiz `c73..83, r18` (`1 px/f`). | `2` Zippy Bees (`c54..64, r15`; `c74..84, r14`), `1` Gear-Hopper (`c86..91, r20`, first encounter!). | **5 Stars**: `(58,17)`, `(68,11)`, `(70,11)` [bonus], `(78,15)`, `(88,18)`<br>**0 Food**<br>**1 Ball**: `#2 (68,19)` |
| **3.3 Under-Dock Cat-Tunnel & Bell Gate** | `92..139` | Double-deck pier: Upper deck `c92..139, r18`; lower boat-slip `c96..101, r22` & exit `c130..135, r22`. | **Cat-Tunnel 3A (Under-Dock)**: `c102..129`, floor `r22`, open `r19..21`, ceiling `r18`.<br>**Dual Bell Switches**: Upper `(118,14)` OR Tunnel `(122,20)` opens **Harbor Gate** `(c126, r13..17)`.<br>**Bounce Cloud**: `(c133, r22)` lifts to `r18`. | `1` Shell-Snorer (`c104..116, r18`), `1` Gear-Hopper (`c118..125, r18`), `1` Snooze-Turret (`c137, r18`). | **5 Stars**: `(108,20)`, `(115,20)` [tunnel]; `(106,15)`, `(114,15)` [deck]; `(133,16)`<br>**1 Food**: `#1 (126,21)` [tunnel]<br>**2 Balls**: `#3 (100,21)`, `#4 (112,17)` |
| **3.4 Checkpoint Harbor Shrine** | `140..185` | Lighthouse quay `c140..153, r19`; Crane beam `c163..172, r14` (`AttrOneWay`); `5`-tile gap -> Warehouse roof `c178..185, r16`. Lower safety pier `c162..177, r22`. | **Checkpoint Shrine**: `(c144, r19)`.<br>**Vertical Cloud Ferry #3**: `c157..160`, `r21 <-> r14`.<br>**Bounce Cloud**: `(c175, r22)` lifts to `r16`. | `1` Gear-Hopper (`c164..171, r22`), `1` Zippy Bee (`c164..174, r11`), `1` Snooze-Turret (`c182, r16`). | **5 Stars**: `(158,13)`, `(166,12)`, `(169,12)`, `(170,20)`, `(180,14)`<br>**1 Food**: `#2 (167,21)` [lower pier]<br>**2 Balls**: `#5 (149,18)`, `#6 (164,21)` |
| **3.5 Twin-Lantern Docks** | `186..239` | Barge 1 `c190..209, r20` (with turret tower `c204..208, r16`) -> `5`-tile gap `c210..214` -> Barge 2 `c215..232, r20` -> Pre-boss gangplank `c233..239, r21`. | Lantern chain sightlines highlighting Purr Wave orb-to-shell combos. | `2` Shell-Snorers (`c194..204, r20`; `c224..230, r20`), `1` Snooze-Turret (`c206, r16`), `1` Gear-Hopper (`c217..224, r20`), `1` Zippy Bee (`c218..230, r14`). | **6 Stars**: `(195,18)`, `(206,14)`, `(212,17)`, `(220,18)`, `(227,18)`, `(235,18)`<br>**1 Food**: `#3 (236,20)` [pre-boss]<br>**2 Balls**: `#7 (192,19)`, `#8 (234,20)` |
| **3.6 Captain Ticktock Mid-Boss Arena** | `240..279` | Locked 40-col flagship deck `c240..279, r22`. Ship Rigging (`AttrOneWay`): West Yard `c245..251, r17`, Center Crow's Nest `c257..263, r14`, East Yard `c269..275, r17`. | Entry lock `c243`; seal `c240`. **Ball Dispenser**: `(c243, r21)`. **Shoyu** `(c241, r20)`, **Sophie** `(c278, r20)`. **Lantern Star Chime**: `(c260, r19)`. | **Mid-Boss: Captain Ticktock** (`7 HP`, spawn `c268, r22`). | **0 Stars** / **0 Food** / **0 Fixed Balls** (dispenser active) |

#### Stage 3 Key Diagram: Zone 3.6 (Captain Ticktock Mid-Boss Arena)
```text
ZONE 3.6 CAPTAIN TICKTOCK ARENA (cols 240..279, camX=1920)
r14 |                 =======                |  Crow's Nest (c257..263, r14)
r15 |                                        |
r17 |     =======                 =======    |  West & East Mast Yards (r17, 5-tile step)
r19 |                   [CHIME]              |
r20 |[SHOYU]                         [SOPHIE]|
r21 |  [DISP]                   [TICKTOCK]   |
r22 ==========================================
    240  243  251   257   263   269  275   279
```

---

### Stage 4: `CRYSTAL AURORA CAVERNS`
- **Width**: `300` tiles (`2400 px`, `7.5` screens, `cols 0..299`)
- **Checkpoint**: `col 154, row 18` (`x = 1232, y = 144`)
- **Climax Camera Lock**: `camX = 2080` (`cols 260..299`)
- **Active Enemies (`3` types)**: Snooze-Turret, Shell-Snorer, Prism-Bat | **Climax**: The Crystal Choir Gate
- **Collectibles**: `30` Star Treats, `3` Food Bowls, `8` Paper Balls

| Zone | `Col` Range | Ground / Elevation & Key Geometry | Gizmos & Cat-Tunnels | Enemies | Collectibles (`Stars` / `Food` / `Balls`) |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **4.1 Aurora Rim** | `0..47` | Snow-crystal ledge `c0..47, r21`; crystal steps `c16..24, r17` (`4`-tile step) -> `c26..33, r14` (`3`-tile step). Cavern roof arch `c28..47, r3..6`. | Glowing aurora prism pillars (parallax backdrop). | `1` Prism-Bat (`c36, r7`, first swoop tutorial!), `1` Shell-Snorer (`c28..42, r21`). | **4 Stars**: `(12,19)`, `(20,15)`, `(30,12)`, `(42,19)`<br>**0 Food**<br>**1 Ball**: `#1 (18,20)` |
| **4.2 Prism Bridge & Prism-Bat Perches** | `48..99` | Chasm `c52..93`. Ledge `c48..51, r21`; Spire A `c64..69, r19` (plus Pure-Cat crown `c64..69, r12`, `7`-tile step); Spire B `c78..83, r15`; East Rim `c94..99, r18`. | **Prism Platform #1**: horiz `c53..62, r20`.<br>**Prism Platform #2**: vert `c72..75, r20 <-> r14`.<br>**Prism Platform #3**: horiz `c85..92, r16`. | `2` Prism-Bats (`c58, r7`; `c88, r7`), `1` Snooze-Turret (`c81, r15`, chasm orb-deflect duel!). | **6 Stars**: `(57,17)`, `(66,17)`, `(73,12)`, `(80,13)`, `(88,13)`, `(96,16)`<br>**1 Food**: `#1 (66,11)` [Pure Cat crown]<br>**1 Ball**: `#2 (66,18)` |
| **4.3 Low Crystal Cat-Tunnel Maze** | `100..149` | Upper route: ledges `c100..112, r14` -> `5`-tile gap -> `c117..129, r13` -> `5`-tile gap -> `c134..149, r16`. Lower route: dual-tier Pure Cat tunnel labyrinth. | **Bounce Clouds**: `(102,18)` [to upper route], `(146,22)` [exit tunnel].<br>**Cat-Tunnel 4A**: `c106..143`, floor `r22`, open `r19..21`, ceiling `r18`.<br>**Secret Vault 4B**: drop `c120..126` -> `c114..134`, floor `r25` (safe!), open `r22..24`, ceiling `r21`. | `1` Shell-Snorer (`c118..128, r13`), `1` Prism-Bat (`c138, r7`), `1` Snooze-Turret (`c142, r16`). | **7 Stars**: `(110,20)`, `(136,20)` [4A]; `(117,23)`, `(122,23)`, `(127,23)`, `(131,23)` [4B vault]; `(123,11)` [upper]<br>**0 Food**<br>**2 Balls**: `#3 (104,21)`, `#4 (124,24)` |
| **4.4 Checkpoint Prism Shrine** | `150..199` | Terrace `c150..162, r18`; West ledge `c163..170, r19`; `6`-tile chasm; Center Island `c177..185, r18` (+ Pure-Cat shelf `c177..185, r11`, `7`-tile step); `6`-tile chasm; East Rim `c192..199, r17`. | **Checkpoint Shrine**: `(c154, r18)`.<br>**Prism Platform #4**: `c171..176, r19`.<br>**Prism Platform #5**: `c186..191, r17`. | `2` Snooze-Turrets (`c183, r18`; `c195, r17`), `1` Prism-Bat (`c173, r7`). | **5 Stars**: `(166,17)`, `(179,9)`, `(183,9)` [shelf], `(188,14)`, `(196,15)`<br>**1 Food**: `#2 (181,10)` [shelf]<br>**2 Balls**: `#5 (158,17)`, `#6 (179,17)` |
| **4.5 Vertical Updraft Spire** | `200..259` | Floor `c200..219, r23` with `AttrHazard` crystal spikes `c215..217, r22`; Balcony 1 `c210..219, r11` -> `10`-tile downward Flutter span -> Balcony 2 `c224..231, r15`; spikes `c236..238, r22`; Aurora Bridge `c239..249, r10` -> descent `c251..259, r18`. | **Updraft Chimney #1**: `c204..207, r8..23`.<br>**Updraft Chimney #2**: `c233..236, r7..22`. | `2` Prism-Bats (`c214, r6`; `c244, r6`), `1` Shell-Snorer (`c240..248, r10`), `1` Snooze-Turret (`c255, r18`). | **5 Stars**: `(205,13)`, `(215,9)`, `(227,13)`, `(234,11)`, `(244,8)`<br>**1 Food**: `#3 (257,17)` [pre-climax]<br>**1 Ball**: `#7 (226,14)` |
| **4.6 The Crystal Choir Gate Climax** | `260..299` | Locked 40-col crystal hall `c260..299, r23` (no pits). West Bell Perch `c262..268, r13`; East Bell Perch `c291..297, r13`; Center Dais `c276..283, r20`. | **2 Vert Prism Platforms**: West `c264..267` & East `c292..295` (`r20 <-> r13`).<br>**2 Choir Bell Switches**: `(265,10)` & `(294,10)`.<br>Unlocks **Aurora Star Chime** `(c280, r19)`. | `2` Shell-Snorers (`c268..275, r23`; `c284..291, r23`), `1` Prism-Bat (`c280, r6`). | **3 Stars**: `(265,8)`, `(280,12)`, `(294,8)`<br>**0 Food**<br>**1 Ball**: `#8 (272,22)` |

#### Stage 4 Key Diagram: Zone 4.3 (Crystal Cat-Tunnel Maze & Secret Vault)
```text
ZONE 4.3 CRYSTAL CAT-TUNNEL MAZE (cols 100..149)
r11                    *
r13              ============= (Shell-Snorer)       (Prism-Bat r7)
r14  =============                   ==================
r18 (BC)  ###################################### (ceiling r18)
r20   o   |  *          |    |            *    | (3-tile Cat-Tunnel 4A)
r21       +-------------+    +-----------------+
r22 ======#########     |    |     #############====== (BC at c146)
r23          |  *    *  |  o |  *    *   | (3-tile Secret Vault 4B)
r25          ============================= (safe solid floor r25, py=192)
    100  106        117 120 126     134  143  149
```

---

### Stage 5: `STARLIT CLOCKTOWER`
- **Width**: `320` tiles (`2560 px`, `8` screens, `cols 0..319`)
- **Checkpoint**: `col 168, row 20` (`x = 1344, y = 160`)
- **Boss Camera Lock**: `camX = 2240` (`cols 280..319`)
- **Active Enemies (`4` types, VRAM <= 490)**: Snooze-Turret, Shell-Snorer, Prism-Bat, Gear-Hopper | **Final Boss**: Count Nemu (`10 HP`, 3 phases)
- **Collectibles**: `30` Star Treats, `4` Food Bowls (including #4 directly before Boss gate), `10` Paper Balls (+ arena dispenser)

| Zone | `Col` Range | Ground / Elevation & Key Geometry | Gizmos & Cat-Tunnels | Enemies | Collectibles (`Stars` / `Food` / `Balls`) |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **5.1 Clocktower Courtyard** | `0..51` | Courtyard `c0..51, r22`; clock arches `c16..23, r18` (`4`-tile step) -> `c28..37, r15` (`3`-tile step). High Pure-Cat parapet `c28..37, r8` (`7`-tile step from `r15`). | Moonlit clockface parapet framing the entrance. | `1` Gear-Hopper (`c17..23, r18`), `1` Shell-Snorer (`c38..48, r22`). | **5 Stars**: `(10,20)`, `(20,16)`, `(31,6)`, `(34,6)` [parapet], `(44,20)`<br>**1 Food**: `#1 (33,14)`<br>**2 Balls**: `#1 (12,21)`, `#2 (36,21)` |
| **5.2 Pendulum Ferry & Gear-Hopper Bridges** | `52..107` | Clock shaft `c56..101` (`AttrHazard` gear teeth rim `r24` below). Terrace `c52..55, r20`; Gear Bridge A `c69..77, r18`; Gear Bridge B `c88..95, r17`; `4`-tile jump -> Vault Entry `c100..107, r19`. | **Pendulum Ferry #1**: horiz `c58..67, r19`.<br>**Pendulum Ferry #2**: horiz `c79..86, r16`. | `2` Gear-Hoppers (`c70..76, r18`; `c88..93, r17`), `1` Snooze-Turret (`c94, r17`), `1` Prism-Bat (`c82, r7`). | **6 Stars**: `(62,16)`, `(73,15)`, `(82,13)`, `(91,14)`, `(97,15)`, `(104,17)`<br>**0 Food**<br>**2 Balls**: `#3 (71,17)`, `#4 (102,18)` |
| **5.3 Chiming Bell-Switch Vault** | `108..163` | Dual-level vault: main floor `c108..163, r22`; upper gallery `c114..136, r16`; secret niche `c142..152, r11` (`5`-tile lift from `r16`). | **Bell A** `(128,13)` [Cat-Girl Purr Wave] opens **Gate A** `(c136, r17..21)`.<br>**Cat-Tunnel 5A (Clock Duct)**: `c139..154`, floor `r22`, open `r19..21`, ceiling `r18`; **Bell B** `(148,20)` inside duct opens **Gate B** `(c156, r17..21)`.<br>**Bounce Cloud**: `(138,16)` -> niche `r11`. | `2` Shell-Snorers (`c118..130, r16`; `c114..128, r22`), `1` Snooze-Turret (`c133, r16`), `1` Prism-Bat (`c150, r7`). | **6 Stars**: `(120,20)`, `(126,14)`, `(144,20)`, `(150,20)` [duct]; `(145,9)`, `(149,9)` [niche]<br>**1 Food**: `#2 (147,10)` [niche]<br>**2 Balls**: `#5 (116,21)`, `#6 (140,21)` |
| **5.4 Checkpoint Star Shrine** | `164..219` | Moonlit balcony `c164..175, r20`; Belfry Arch `c183..192, r14` (`AttrOneWay`); Gear Tower `c201..210, r16` (with lower floor `r22`); Royal landing `c215..219, r18`. | **Checkpoint Shrine**: `(c168, r20)`.<br>**Bounce Clouds**: `(179,22)`, `(213,21)`.<br>**Pendulum Ferry #3**: vert `c195..198, r18 <-> r12`.<br>**Cat-Tunnel 5B**: `c202..209`, floor `r22`, open `r19..21`, ceiling `r18`. | `1` Prism-Bat (`c188, r6`), `1` Gear-Hopper (`c202..209, r16`), `1` Snooze-Turret (`c217, r18`). | **6 Stars**: `(179,15)`, `(187,12)`, `(196,10)`, `(205,14)`, `(205,20)` [tunnel], `(213,15)`<br>**1 Food**: `#3 (207,21)` [tunnel]<br>**2 Balls**: `#7 (172,19)`, `#8 (203,15)` |
| **5.5 Royal Ascent** | `220..279` | Terrace `c220..231, r19`; Upper Clock Balcony `c240..249, r12` (`AttrOneWay`); Flutter drop to Bounce Cloud; Observatory Antechamber `c264..279, r20` (royal carpet staging deck). | **Updraft #1**: `c234..237, r8..27`.<br>**Bounce Cloud #3**: `(c255, r21)`.<br>**Updraft #2**: `c258..261, r9..27`.<br>Boss Gate `(c279)`. | `1` Shell-Snorer (`c222..230, r19`), `1` Gear-Hopper (`c241..248, r12`), `2` Prism-Bats (`c244, r6`; `c260, r6`), `1` Snooze-Turret (`c266, r20`). | **7 Stars**: `(226,17)`, `(235,11)`, `(243,10)`, `(247,10)`, `(255,14)`, `(259,11)`, `(271,18)`<br>**1 Food**: `#4 (274,19)` [right before Boss gate!]<br>**2 Balls**: `#9 (224,18)`, `#10 (276,19)` |
| **5.6 Count Nemu Observatory Arena** | `280..319` | Locked 40-col observatory `c280..319, r22`. Tiered `AttrOneWay` platforms: West Balcony `c284..290, r17`, East Balcony `c309..315, r17`, Center Crescent Dais `c296..303, r13`. | Entry lock `c283`; seal `c280`. **Ball Dispenser**: `(c283, r21)`. **Phase 3 Side Updrafts**: `c282..283` & `c316..317` (`r9..22`, active when `HP <= 3`). **Shoyu** `(c281, r20)`, **Sophie** `(c318, r20)`. **Crown Star Chime**: `(c300, r19)`. | **Final Boss: Count Nemu** (`10 HP`, 3 phases: `10..7`, `6..4`, `3..1`, spawn `c308, r19`). | **0 Stars** / **0 Food** / **0 Fixed Balls** (dispenser active) |

#### Stage 5 Key Diagram: Zone 5.6 (Count Nemu Observatory Arena)
```text
ZONE 5.6 COUNT NEMU OBSERVATORY ARENA (cols 280..319, camX=2240)
r09 | ^                                    ^ |  ^ = Phase 3 Side Updrafts (HP <= 3)
r13 | ^              ========              ^ |  Center Crescent Dais (c296..303, r13)
r15 | ^                                    ^ |
r17 | ^  =======                  =======  ^ |  West & East Brass Balconies (r17)
r19 | ^               [CROWN]     [NEMU]   ^ |  Count Nemu floats/perches across tiers
r20 |[SHOYU]                         [SOPHIE]|  Invulnerable cheer perches
r21 |  [DISP]                                |  Paper Ball Dispenser (120f cooldown)
r22 ==========================================  Continuous solid velvet floor
    280 283   290   296    303  309   315  319
```

---

## 4. Companion (Shoyu & Sophie) Stage Rules

Shoyu (tuxedo void cat) and Sophie (silky void cat) are central to Paprika's heart and remain active throughout all 5 stages while preserving hardware SAT and combat readability.

### 4.1 Stage 1: Reunion Arc (Preserved & Expanded)
- **Initial State**: Both companions start unreunited (`reunited = false`), gently patrolling `homeX +/- 20 px`:
  - **Shoyu**: `(col 103, row 18)` (`x = 824, y = 144`) on Shoyu's Terrace (Zone 1.3).
  - **Sophie**: `(col 168, row 20)` (`x = 1344, y = 160`) in Sophie's Garden (Zone 1.5).
- **Reunion Trigger**: Touching a companion plays `sfxReunion`, sets `happyTimer = 36`, bursts hearts, sets `reunited = true`, and binds the companion to Paprika's `32`-sample distance trail (`Shoyu` at `(trailHd - 10) & 31`, `Sophie` at `(trailHd - 20) & 31`).
- **Fetch Interaction**: Delivering or batting a Paper Ball into a companion makes them bat it playfully upward with a heart pop!
- **Boss Gate Auto-Join**: If Paprika somehow bypassed a companion terrace and crosses `col 203` into King Grumblepuff's arena, any unreunited companion hops cleanly through the west gate to their sideline cheer spot so both void cats celebrate the victory.

### 4.2 Stages 2 to 5: Accompany & Trail Behavior
- **Pre-Reunited at Stage Start**: Shoyu and Sophie spawn reunited beside Paprika at `col 2..4` of Stages 2, 3, 4, and 5, immediately following her `32`-sample trail.
- **Traversal Fidelity**: Because trail coordinates record Paprika's valid pixel positions `(px, footY)`, both companions pass smoothly through `3`-tile Cat-Tunnels, ride Wind Updrafts, and cross Moving Ferries without ever snagging on geometry or falling into pits.
- **Zero Combat Interference**: Companions are strictly invulnerable, carry no collision hitbox against enemies or projectiles, and emit synchronized hearts (`heartTick = 36`) whenever Paprika triggers `BtnB` Purr Wave or eats a Food Bowl.

### 4.3 Boss & Climax Sideline Cheering
- **Camera Lock Trigger** (`col >= WidthTiles - 37` in Stages 1 through 5):
  - **Shoyu** smoothly lerps to the arena's **west sideline perch** (`col = WidthTiles - 39, row = 20`).
  - **Sophie** smoothly lerps to the arena's **east sideline perch** (`col = WidthTiles - 2, row = 20`).
- **Why**: Keeps the central playfield uncluttered during fast boss telegraphs and keeps scanline sprite counts safely below the 20-sprite/scanline hardware limit.
- **Cheer Reactions**: Whenever Paprika damages a boss or shatters a Climax Bell seal, both companions hop (`-3 px` bounce for `18f`) and spawn heart particles (`partHeart`).
- **Stage Clear**: Claiming any **Star Chime** calls Shoyu and Sophie back to flank Paprika (`x +/- 28 px`) for the Stage Clear fanfare!

---

## 5. SRAM Save Format & Stage Select Unlock Flow

Battery-backed persistence upgrades the prototype `PAP1` store (`2` bytes) to **`PAP2`** using `github.com/danicat/chibiten/sram.SlotStore` with automatic redundant backup mirroring.

### 5.1 `sram.SlotStore` Configuration
```go
var (
    tenshiMagic = [4]byte{'P', 'A', 'P', '2'}
    tenshiStore = sram.SlotStore{
        BaseOffset:  0,
        BackupBase:  64, // automatic redundant mirror slot on power-loss recovery
        SlotStride:  32, // 10-byte SlotHeaderSize + 12-byte payload = 22 bytes <= 32
        PayloadSize: 12,
        SlotCount:   1,
        Version:     2,
        Magic:       tenshiMagic,
    }
)
```
- **Total Battery SRAM Used**: `96` bytes (`0..31` primary slot, `64..95` backup mirror).
- **Header Verification**: `sram.SlotStore` validates `Magic ('P','A','P','2')`, `Version (2)`, `PayloadSize (12)`, and `Checksum16`. If primary fails checksum, `Load` transparently recovers from `BackupBase`.

### 5.2 Exact 12-Byte Save Payload Layout

| Byte Offset | Field Name | Type | Range / Encoding | Description |
| :--- | :--- | :--- | :--- | :--- |
| **`0`** | `unlockedStage` | `uint8` | `1..5` (default `1`) | Highest unlocked stage index. Clearing Stage `N` sets `unlockedStage = max(unlockedStage, min(N+1, 5))`. |
| **`1`** | `clearedMask` | `uint8` | Bitmask `0x00..0x1F` | Bit `0` = Stage 1 cleared, Bit `1` = Stage 2, Bit `2` = Stage 3, Bit `3` = Stage 4, Bit `4` = Stage 5. |
| **`2`** | `flags` | `uint8` | Bitfield | `0x01`: `GAME_CLEARED` (Count Nemu defeated)<br>`0x02`: `CROWN_100` (all `130/130` Star Treats collected)<br>`0x04`: `ALL_REUNITED` (Shoyu & Sophie reunited in Stage 1)<br>`0x08..0x80`: Reserved (`0`). |
| **`3`** | `lastPlayedStage` | `uint8` | `1..5` (default `1`) | Most recently played/unlocked stage; launched directly by `CONTINUE`. |
| **`4`** | `bestTreats[0]` | `uint8` | `0..20` | Stage 1 best Star Treats. |
| **`5`** | `bestTreats[1]` | `uint8` | `0..25` | Stage 2 best Star Treats. |
| **`6`** | `bestTreats[2]` | `uint8` | `0..25` | Stage 3 best Star Treats. |
| **`7`** | `bestTreats[3]` | `uint8` | `0..30` | Stage 4 best Star Treats. |
| **`8`** | `bestTreats[4]` | `uint8` | `0..30` | Stage 5 best Star Treats. |
| **`9..10`** | `bestScoreDiv10` | `uint16` (BE) | `0..65535` | Best run score divided by `10` (big-endian; represents up to `655,350` points). |
| **`11`** | `reserved` | `uint8` | `0x00` | Reserved for future compatibility. |

- **Derived Total Star Treats**: Computed dynamically as `bestTreats[0] + bestTreats[1] + bestTreats[2] + bestTreats[3] + bestTreats[4]` (`0..130`) so total treats can never desync from per-stage records.
- **Auto-Save Triggers**: Written via `tenshiStore.Save(0, payload[:])` on: (1) Stage Clear (updates `clearedMask`, `unlockedStage`, `bestTreats[s]`, `flags`), (2) Checkpoint activation (updates `lastPlayedStage` & `bestTreats[s]` if beaten), and (3) Pause menu exit.

### 5.3 Title Screen -> New Game / Continue / Stage Select Flow
All strings strictly obey the Mega Drive uppercase ASCII `32..90` font table and `<= 34` chars per box line:

1. **Title Screen Menu**:
   - **Fresh Cartridge** (`clearedMask == 0 && totalTreats == 0 && unlockedStage == 1`):
     ```text
     > NEW GAME
       STAGE SELECT
     ```
   - **Existing Save Found**:
     ```text
     > CONTINUE  STAGE 3
       STAGE SELECT
       NEW GAME
     ```
     - Selecting `CONTINUE` fades directly into `lastPlayedStage` (or next uncleared stage if `lastPlayedStage` was just beaten).
     - Selecting `NEW GAME` with an existing save opens an inline confirm prompt: `ERASE SAVE DATA?  > NO   YES`. Choosing `YES` resets the 12-byte payload to defaults, saves to SRAM, and starts Stage 1 with the opening story intro.
2. **Stage Select Screen (`40x28` Tile Layout)**:
   ```text
   +--------------------------------------+
   |          STARLIGHT MAP               |
   |                                      |
   | > 1. SUNLIT SKY MEADOW   *  20/20    |
   |   2. HONEYCOMB WINDMILLS *  23/25    |
   |   3. LANTERN HARBOR         14/25    |
   |   4. CRYSTAL CAVERNS     LOCKED      |
   |   5. STARLIT CLOCKTOWER  LOCKED      |
   |                                      |
   | TOTAL STARS: 057/130                 |
   | A/START: PLAY          B: BACK       |
   +--------------------------------------+
   ```
   - **Icons & Badges**: `*` marks a cleared stage; `LOCKED` stages cannot be launched (pressing `BtnA` plays a soft deny chirp). When `flags & 0x02 != 0` (`130/130` Star Treats), the bottom status reads `TOTAL STARS: 130/130  100% CROWN!` and a golden crown sprite gleams beside Paprika on the Title screen.
   - **Controls**: `Up`/`Down` moves cursor across Stages `1..5`; `BtnA` or `BtnStart` fades into the selected unlocked stage; `BtnB` returns to Title.
