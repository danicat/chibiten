# Chibi Tenshi: Art and Audio Direction Specification

**Document ID**: `GDD-04`
**Target Hardware**: Sega Mega Drive / Genesis (`320x224`, 4x16 RGB333 CRAM, 64 KB VRAM / 1,536 usable tiles, 80 SAT sprites, 7.2 KB NTSC VBlank DMA, YM2612 6-ch FM + SN76489 4-ch PSG via Z80 CSB driver)
**Baseline Reference**: `examples/chibitenshi/art.go`, `examples/chibitenshi/music.go`, `examples/chibitenshi/main.go`

---

## 1. Visual Pillar and Hardware Baseline

**Chibi Tenshi** targets authentic 1992 Sega Mega Drive anime-platformer craft in the tradition of *Magical Taruruto-kun*, *Crayon Shin-chan*, and *Monster World IV*: crisp `1px` dark-indigo outlines (`{0,0,1}`), expressive oversized anime eyes preserved during downsampling, calm low-contrast parallax skies, and high-saturation foreground characters that stay readable at 60 FPS on CRT and modern displays alike.

### Non-Negotiable Visual Invariants
1. **Paprika Stays Bowless**: Paprika's iconic silhouette is strictly preserved with no ribbons or bows. In Cat-Girl Angel form (`56x56`), she wears a golden halo, snow-white wings, jet-black cat ears and hair, bright lime-emerald eyes, and a sky-blue tunic. In Pure Cat Angel form (`56x40`), she is a jet-black void cat with golden halo, snow-white wings, and bright emerald eyes.
2. **Preserve Existing Cast Assets**: Keep all baked animation banks in `examples/chibitenshi/art.go` for **Paprika** (`actIdle` 4f, `actRun` 6f, `actJump` 4f, `actHappy` 1f, `actWoah` 1f in Cat-Girl; `actIdle` 4f, `actRun` 6f, `actJump` 4f in Pure Cat), **Shoyu** (`40x32`, 6 frames), and **Sophie** (`40x32`, 6 frames). Paprika's hurt recoil reuses `actWoah` (with 2-frame hardware sprite blink invulnerability) so zero additional hero ROM tiles are required.
3. **Locked Palettes for Zero Flicker**:
   - **Palette 1** is 100% locked across all 5 stages, title, cutscenes, and ending for Paprika.
   - **Palette 2** is 100% universal across all 5 stages for Companions (Shoyu, Sophie), Pickups, FX, Gizmos, Enemies, and Bosses so gameplay objects and HUD icons never shift hues between biomes.
   - **Palette 3** swaps foreground biome terrain on indices `2..9` and `13..15`, while indices `1`, `10`, `11`, and `12` remain 100% locked across all 5 stages to guarantee crisp Window HUD and dialogue readability.

---

## 2. RGB333 Master Palette Tables (All 5 Biomes)

Every color is specified as a 9-bit Mega Drive RGB333 triple `{R, G, B}` with each channel in `0..7`. Index `0` is always hardware transparent. Backdrop color (`scr.SetBackdrop(0, 1)`) always reads **Palette 0, Index 1**.

### 2.1 Locked Palettes (Universal Across Every Scene and Stage)

#### Palette 1: Paprika (LOCKED, Preserved Verbatim from `artPal1`)

| Idx | RGB333 | Hex Approx | Role |
| :---: | :---: | :---: | :--- |
| `0` | `{0, 0, 0}` | Transparent | Sprite transparency |
| `1` | `{0, 0, 1}` | `#000024` | Deep navy-black anime outline |
| `2` | `{1, 1, 2}` | `#242449` | Void-black hair and fur shadow |
| `3` | `{2, 2, 3}` | `#49496D` | Void-black hair and fur midtone |
| `4` | `{3, 3, 4}` | `#6D6D92` | Slate-indigo hair and fur highlight |
| `5` | `{7, 6, 5}` | `#FFDBB6` | Warm peach skin highlight |
| `6` | `{7, 5, 4}` | `#FFB692` | Warm peach skin midtone |
| `7` | `{7, 4, 4}` | `#FF9292` | Soft rose cheek blush and skin shadow |
| `8` | `{5, 7, 2}` | `#B6FF49` | Bright lime-emerald eye highlight |
| `9` | `{4, 6, 1}` | `#92DB24` | Emerald iris midtone |
| `10` | `{3, 6, 7}` | `#6DDBFF` | Sky-blue tunic highlight |
| `11` | `{1, 4, 6}` | `#2492DB` | Sky-blue tunic shadow |
| `12` | `{7, 7, 7}` | `#FFFFFF` | Snow-white angel wings and eye specular |
| `13` | `{5, 6, 7}` | `#B6DBFF` | Soft periwinkle wing feather shadow |
| `14` | `{7, 6, 1}` | `#FFDB24` | Radiant golden halo highlight |
| `15` | `{6, 4, 0}` | `#DB9200` | Warm amber-gold halo shadow |

#### Palette 2: Universal Cast, Props, Gizmos, Enemies, and Bosses (LOCKED, Preserved Verbatim from `artPal2`)

Keeping Palette 2 locked across all 5 stages ensures Shoyu, Sophie, HUD heart/star icons, Star Treats, Paper Balls, Gizmos, Enemies, and Bosses maintain identical color language and immediate gameplay recognition in every lighting condition.

| Idx | RGB333 | Hex Approx | Primary Assignments |
| :---: | :---: | :---: | :--- |
| `0` | `{0, 0, 0}` | Transparent | Sprite transparency |
| `1` | `{0, 0, 1}` | `#000024` | Crisp anime outline (matches Pal 1 and Pal 3) |
| `2` | `{1, 1, 2}` | `#242449` | Void-cat fur (Shoyu, Sophie), Count Nemu cloak shadow, Gear-Hopper chassis |
| `3` | `{2, 2, 3}` | `#49496D` | Fur highlight, iron gears, storm-cloud underside |
| `4` | `{7, 7, 7}` | `#FFFFFF` | Eye sclera, Paper Ball, Bounce Cloud, Feathers, Sparkles, Count Nemu trim |
| `5` | `{5, 6, 7}` | `#B6DBFF` | HUD icon pastel backing (`tileHudHeart`/`tileHudStar` matches Pal 3 `[11]`), steel sheen |
| `6` | `{7, 7, 1}` | `#FFFF24` | Star Treats, Star Chimes, Zippy Bee stripes, Bell Switch, Boss crowns, Shoyu/Sophie eyes |
| `7` | `{7, 4, 1}` | `#FF9224` | Food Bowl kibble, Captain Ticktock brass, Checkpoint Lantern glow, golden eyes |
| `8` | `{4, 2, 0}` | `#924900` | Food Bowl rim, Shell-Snorer shell, oak ship trim, bronze gears |
| `9` | `{7, 2, 4}` | `#FF4992` | Hearts, King Grumblepuff royal cape, Count Nemu velvet lining, hazard orb core |
| `10` | `{6, 1, 2}` | `#DB2449` | Heart shadow, angry blush, boss danger telegraph |
| `11` | `{7, 5, 6}` | `#FFB6DB` | Heart specular, Purr Wave pastel ring, Prism-Bat crystal core, Snooze-Turret blush |
| `12` | `{1, 7, 3}` | `#24FF6D` | Shell-Snorer moss, unlocked Slumber Gate gem, Wind Updraft mint spark |
| `13` | `{0, 4, 3}` | `#00926D` | Captain Ticktock sea-coat, jade trim, Shell-Snorer shadow |
| `14` | `{2, 6, 7}` | `#49DBFF` | Wind Updraft ribbons, Prism-Bat ice wing, sleep bubble Zzz, Purr Wave cyan rim |
| `15` | `{1, 3, 6}` | `#246DDB` | Grumblepuff body, Prism-Bat body, Count Nemu royal cloak, sealed Slumber Gate |

---

### 2.2 Per-Biome Swappable Palettes (Palette 0: Plane B Parallax and Palette 3: Plane A Foreground + HUD)

**Palette 3 HUD Lock Check**: Across all 5 biomes below, Palette 3 fixes:
- Index `1` = `{0, 0, 1}` (font outline and dialogue frame ink)
- Index `10` = `{7, 7, 7}` (font fill and white highlights)
- Index `11` = `{5, 6, 7}` (pastel periwinkle HUD/dialogue fill, matching Pal 2 Index `5`)
- Index `12` = `{2, 4, 6}` (HUD bottom border and dialogue frame shadow)

#### Stage 1: SUNLIT SKY MEADOW (Preserved Verbatim from `artPal0` and `artPal3`)

| Idx | Pal 0 (Plane B Sky/Hills/River) | Pal 0 Role | Pal 3 (Plane A Meadow + HUD) | Pal 3 Role |
| :---: | :---: | :--- | :---: | :--- |
| `0` | `{2, 4, 7}` | Transparent ref | `{0, 0, 0}` | Transparent |
| `1` | `{2, 4, 7}` | Backdrop azure sky | `{0, 0, 1}` | **LOCKED** Ink outline |
| `2` | `{3, 5, 7}` | Mid sky azure | `{3, 7, 1}` | Sunlit emerald grass top |
| `3` | `{5, 6, 7}` | Horizon sky mist | `{1, 5, 1}` | Meadow grass midtone |
| `4` | `{7, 7, 7}` | Bright cumulus cloud | `{0, 3, 1}` | Deep foliage shadow |
| `5` | `{4, 5, 7}` | Cloud underside | `{7, 5, 4}` | Light sandstone earth |
| `6` | `{3, 4, 6}` | Distant periwinkle hills | `{6, 3, 2}` | Warm terracotta soil |
| `7` | `{2, 2, 5}` | Far ridge shadow | `{4, 2, 1}` | Deep earth strata |
| `8` | `{3, 6, 2}` | Distant sunny meadow | `{7, 5, 2}` | Sunlit oak bridge plank |
| `9` | `{1, 5, 1}` | Distant treeline mid | `{5, 3, 0}` | Oak bridge shadow |
| `10` | `{0, 3, 1}` | Distant treeline dark | `{7, 7, 7}` | **LOCKED** Font/HUD white |
| `11` | `{7, 3, 2}` | Distant cottage roof | `{5, 6, 7}` | **LOCKED** HUD pastel fill |
| `12` | `{7, 6, 5}` | Distant stone cream | `{2, 4, 6}` | **LOCKED** HUD border |
| `13` | `{3, 3, 5}` | Distant slate shadow | `{7, 3, 5}` | Wildflower rose petals |
| `14` | `{1, 3, 7}` | Flowing river deep blue | `{7, 7, 2}` | Daisy yellow and gazebo trim |
| `15` | `{0, 0, 1}` | Distant detail ink | `{2, 6, 7}` | Bluebells and shrine accents |

#### Stage 2: HONEYCOMB WINDMILLS (Golden-Amber Sunset Sky, Honey Timber, Terracotta Roofs)

| Idx | Pal 0 (Plane B Sunset/Windmills) | Pal 0 Role | Pal 3 (Plane A Timber/Roofs + HUD) | Pal 3 Role |
| :---: | :---: | :--- | :---: | :--- |
| `0` | `{7, 4, 2}` | Transparent ref | `{0, 0, 0}` | Transparent |
| `1` | `{7, 4, 2}` | Backdrop warm apricot sky | `{0, 0, 1}` | **LOCKED** Ink outline |
| `2` | `{7, 5, 3}` | Golden-peach mid sky | `{7, 6, 2}` | Honey-gold timber highlight |
| `3` | `{7, 6, 4}` | Cream sunset horizon | `{6, 4, 1}` | Honey-gold timber midtone |
| `4` | `{7, 7, 6}` | Sunlit cloud cream-white | `{4, 2, 0}` | Roasted oak timber shadow |
| `5` | `{7, 5, 5}` | Peach-rose cloud belly | `{7, 4, 2}` | Sun-baked terracotta bright |
| `6` | `{6, 3, 4}` | Mauve-rose distant ridges | `{6, 2, 1}` | Terracotta roof tile mid |
| `7` | `{4, 2, 3}` | Plum-ochre mesa shadow | `{4, 1, 1}` | Deep brick masonry shadow |
| `8` | `{6, 4, 1}` | Distant windmill sails | `{7, 7, 4}` | Cream windmill plaster wall |
| `9` | `{5, 3, 1}` | Honey-ochre far slopes | `{5, 5, 2}` | Weathered sailcloth shade |
| `10` | `{3, 2, 1}` | Distant tower silhouette | `{7, 7, 7}` | **LOCKED** Font/HUD white |
| `11` | `{7, 6, 2}` | Sunset disc and glints | `{5, 6, 7}` | **LOCKED** HUD pastel fill |
| `12` | `{6, 3, 2}` | Far terracotta roofs | `{2, 4, 6}` | **LOCKED** HUD border |
| `13` | `{5, 4, 5}` | Dusk lavender cloud shade | `{2, 6, 2}` | Sunlit clover and ivy vines |
| `14` | `{6, 5, 2}` | Animated amber wind-mist | `{7, 7, 1}` | Sunflower petals and bell brass |
| `15` | `{2, 1, 1}` | Warm sepia BG outline | `{3, 5, 6}` | Cool stone bevel contrast |

#### Stage 3: LANTERN CLOUD HARBOR (Twilight Indigo Dusk, Glowing Paper Lanterns, Teal Cloud Sea)

| Idx | Pal 0 (Plane B Dusk/Sea-of-Clouds) | Pal 0 Role | Pal 3 (Plane A Docks/Lanterns + HUD) | Pal 3 Role |
| :---: | :---: | :--- | :---: | :--- |
| `0` | `{1, 1, 4}` | Transparent ref | `{0, 0, 0}` | Transparent |
| `1` | `{1, 1, 4}` | Backdrop twilight indigo | `{0, 0, 1}` | **LOCKED** Ink outline |
| `2` | `{2, 1, 5}` | Dusk violet mid sky | `{5, 4, 3}` | Weathered dock plank light |
| `3` | `{3, 2, 5}` | Warm mauve horizon | `{4, 3, 2}` | Dock timber midtone |
| `4` | `{5, 4, 6}` | Twilight cloud rim | `{2, 1, 1}` | Wet piling shadow |
| `5` | `{3, 3, 5}` | Dusk cloud body | `{2, 6, 5}` | Sea-jade pagoda roof tile |
| `6` | `{2, 2, 4}` | Deep indigo cloud shade | `{1, 4, 4}` | Harbor stone midtone |
| `7` | `{1, 2, 3}` | Far harbor silhouettes | `{0, 2, 3}` | Deep harbor pier shadow |
| `8` | `{1, 4, 4}` | Animated teal sea highlight | `{7, 6, 2}` | Glowing lantern warm gold |
| `9` | `{0, 3, 4}` | Teal sea-of-clouds mid | `{7, 4, 1}` | Lantern paper amber glow |
| `10` | `{0, 2, 3}` | Deep teal cloud trough | `{7, 7, 7}` | **LOCKED** Font/HUD white |
| `11` | `{7, 6, 3}` | Distant lantern bright | `{5, 6, 7}` | **LOCKED** HUD pastel fill |
| `12` | `{7, 4, 1}` | Distant lantern halo | `{2, 4, 6}` | **LOCKED** HUD border |
| `13` | `{6, 2, 2}` | Distant crimson lantern | `{7, 2, 2}` | Lacquered crimson dock rail |
| `14` | `{3, 5, 5}` | Seafoam cloud crest | `{7, 7, 4}` | Lantern flame filament |
| `15` | `{0, 0, 2}` | Twilight silhouette ink | `{4, 3, 5}` | Dusk twilight stone highlight |

#### Stage 4: CRYSTAL AURORA CAVERNS (Midnight Navy, Cyan/Magenta Aurora, Amethyst & Ice Ledges)

| Idx | Pal 0 (Plane B Aurora/Spires) | Pal 0 Role | Pal 3 (Plane A Crystal/Ice + HUD) | Pal 3 Role |
| :---: | :---: | :--- | :---: | :--- |
| `0` | `{0, 0, 3}` | Transparent ref | `{0, 0, 0}` | Transparent |
| `1` | `{0, 0, 3}` | Backdrop midnight navy | `{0, 0, 1}` | **LOCKED** Ink outline |
| `2` | `{0, 1, 4}` | Deep arctic indigo | `{4, 7, 7}` | Glacial ice ledge bright |
| `3` | `{1, 2, 5}` | Starry cobalt mid-band | `{2, 5, 6}` | Frosted crystal midtone |
| `4` | `{3, 7, 6}` | Cyan-mint aurora ribbon | `{1, 3, 5}` | Deep glacial ice shadow |
| `5` | `{1, 5, 5}` | Teal aurora mid veil | `{6, 4, 7}` | Luminous amethyst highlight |
| `6` | `{5, 3, 7}` | Magenta-violet aurora | `{4, 2, 6}` | Amethyst crystal rock mid |
| `7` | `{3, 1, 5}` | Deep amethyst aurora veil | `{2, 1, 4}` | Deep cavern amethyst shade |
| `8` | `{4, 5, 7}` | Distant ice spire edge | `{3, 4, 6}` | Frosted basalt stone light |
| `9` | `{2, 3, 6}` | Distant crystal pillar | `{2, 2, 4}` | Cavern basalt shadow |
| `10` | `{1, 1, 4}` | Far stalactite silhouette | `{7, 7, 7}` | **LOCKED** Font/HUD white |
| `11` | `{7, 6, 7}` | Starlight and ice glint | `{5, 6, 7}` | **LOCKED** HUD pastel fill |
| `12` | `{6, 4, 7}` | Lavender crystal facet | `{2, 4, 6}` | **LOCKED** HUD border |
| `13` | `{2, 4, 6}` | Animated glacial pool mid | `{7, 4, 6}` | Magenta prism bridge glow |
| `14` | `{4, 7, 7}` | Animated pool shimmer | `{3, 7, 4}` | Bioluminescent aurora moss |
| `15` | `{0, 0, 1}` | Cavern obsidian ink | `{7, 7, 5}` | Starlight crystal glint |

#### Stage 5: STARLIT CLOCKTOWER (Royal Velvet Night, Crescent Moon & Brass Gears, Celestial Marble)

| Idx | Pal 0 (Plane B Moon/Clockwork) | Pal 0 Role | Pal 3 (Plane A Marble/Gold + HUD) | Pal 3 Role |
| :---: | :---: | :--- | :---: | :--- |
| `0` | `{1, 0, 3}` | Transparent ref | `{0, 0, 0}` | Transparent |
| `1` | `{1, 0, 3}` | Backdrop royal velvet night | `{0, 0, 1}` | **LOCKED** Ink outline |
| `2` | `{2, 0, 4}` | Deep plum upper sky | `{7, 6, 7}` | Celestial marble bright |
| `3` | `{3, 1, 5}` | Royal purple horizon | `{5, 5, 6}` | Celestial marble midtone |
| `4` | `{7, 7, 5}` | Giant crescent moon core | `{3, 3, 5}` | Carved marble shadow |
| `5` | `{7, 6, 3}` | Warm moonlight halo | `{7, 6, 1}` | Gilded brass trim bright |
| `6` | `{6, 4, 1}` | Distant brass gear rim | `{6, 4, 0}` | Polished brass midtone |
| `7` | `{4, 3, 1}` | Brass clockwork mid | `{4, 2, 0}` | Aged bronze shadow |
| `8` | `{3, 2, 1}` | Distant gear shadow | `{4, 2, 6}` | Royal velvet masonry light |
| `9` | `{4, 3, 6}` | Starlit nebula cloud rim | `{2, 1, 4}` | Clocktower arch shadow |
| `10` | `{2, 2, 4}` | Night cloud body | `{7, 7, 7}` | **LOCKED** Font/HUD white |
| `11` | `{1, 1, 3}` | Distant spire silhouette | `{5, 6, 7}` | **LOCKED** HUD pastel fill |
| `12` | `{5, 4, 7}` | Lilac nebula wisp | `{2, 4, 6}` | **LOCKED** HUD border |
| `13` | `{7, 5, 2}` | Animated gear tooth glint | `{7, 2, 4}` | Royal crimson carpet/banner |
| `14` | `{3, 2, 5}` | Animated lower nebula sea | `{7, 7, 3}` | Starlight brass specular |
| `15` | `{0, 0, 1}` | Midnight silhouette ink | `{2, 5, 7}` | Celestial sapphire inlay |

---

## 3. VRAM Partitioning and Per-Stage Swap Budget

The Mega Drive VDP provides `1,536` usable 4bpp tiles (`1..1535`, with tile `0` reserved transparent). To keep every stage strictly `<= 1,450` active tiles and prevent fragmentation, VRAM is divided into **three fixed regions**.

### 3.1 Master VRAM Tile Map (`1..1535`)

| Region | Tile Range | Tile Count | Load Policy | Contents |
| :--- | :---: | :---: | :--- | :--- |
| **Region A: Biome World** | `1..550` | `550` max | Swapped per stage inside `BeginBulkLoad`/`EndBulkLoad` | Plane B Panorama (`1..320`), Animated Backdrop 4x3 DMA slot (`321..332`), Plane A Biome Tileset (`333..550`) |
| **Region B: Shared Core** | `551..960` | `410` fixed | Loaded ONCE at boot; never overwritten during gameplay | HUD & Dialogue Chrome (`551..568`), Fonts (`569..686`), Pickups/FX/Projectiles (`687..750`), 5 Gizmos & UI Badges (`751..871`), Dynamic Cast DMA Slots (`872..960`) |
| **Region C: Active Combat** | `961..1450` | `490` max | Swapped per stage (or Title Logo on Title Screen) | Active Stage Enemies (static tiles) + Active Stage Boss DMA Slot + Boss FX |
| **Headroom / Reserve** | `1451..1535` | `85` free | Unallocated safety buffer | Cutscene portrait DMA bursts, future expansion, VDP safety margin |

### 3.2 Detailed Region Breakdown

#### Region A (`1..550`, Swappable per Stage)
- `1..320` (`320` tiles max): **Plane B Parallax Panorama** (`32x20` deduplicated tile sheet; Stage 1 uses `308`).
- `321..332` (`12` tiles): **Animated Backdrop `4x3` DMA Slot** (4 ROM frames streamed via `QueueTileDMA` every 8 frames = `384 B/tick`).
- `333..550` (`218` tiles max): **Plane A Foreground Tileset**:
  - `333..428` (`96` tiles): `16x6` varied ground, grass/ice/marble overhang, and subterranean strata.
  - `429..440` (`12` tiles): Elevated one-way ledges (`3x2` x 2 biome variants).
  - `441..444` (`4` tiles): Biome bridge / walkway (`2x2`).
  - `445..456` (`12` tiles): **Cat-Tunnel Ceiling and Low Archway** (`4x3`: solid low ceiling + chamfered arch + small paw-print cue sign).
  - `457..472` (`16` tiles): Solid pillars, cliff walls, and interior masonry (`4x4`).
  - `473..488` (`16` tiles): Stage Landmark / Goal Shrine (`4x4`).
  - `489..550` (`62` tiles): Biome decorative props (flowers, bushes, lanterns, windmill vanes, crystals, brass gears, fences).

#### Region B (`551..960`, Resident Shared Core = `410` tiles)
- `551..568` (`18` tiles): Window HUD top/bottom fill (`2`), 9-slice Dialogue Box border (`8`), Boss HP Bar segments + caps (`6`), HUD Star Chime empty/lit icons (`2`).
- `569..627` (`59` tiles): `tileFontBase` (Pal 3 transparent-bg outlined ASCII `32..90`).
- `628..686` (`59` tiles): `tileHudFontBase` (Pal 3 pastel-bg HUD and dialogue ASCII `32..90`).
- `687..750` (`64` tiles):
  - `687..694` (`8` tiles): `tileHeart`, `tileHudHeart`, `tileHudStar`, `tileMouthPaper`, `tileSparkle0..1`, `tileFeather0..1`.
  - `695..702` (`8` tiles): **Purr Wave** (`16x16` sonic ring, 2 frames).
  - `703..710` (`8` tiles): Shared Projectiles: Sleep Bubble `8x8` (2f), Bee Stinger / Mini Gear `8x8` (2f), Boss Energy Orb `16x16` (1f, flips/spins).
  - `711..750` (`40` tiles): Food Bowl (`8`), Paper Ball (`8`), Star Treat (`8`), Transform Sparkle (`8`), Celestial Star Chime (`8`), each `16x16` x 2 frames.
- `751..871` (`121` tiles): **5 Shared Gizmos + UI Badges (Universal Pal 2)**:
  - `751..774` (`24` tiles): **Bounce Cloud** (`32x16` = 8 tiles x 3 frames: idle, compressed, rebound).
  - `775..792` (`18` tiles): **Wind Updraft** (`24x16` = 6 tiles x 3 frames, tiled vertically 4x for `24x64` column).
  - `793..804` (`12` tiles): **Bell Switch** (`16x16` = 4 tiles x 3 frames: idle, swinging, glowing active).
  - `805..816` (`12` tiles): **Slumber Gate** (`16x48` composed from `2x2` top crest + `2x1` repeating shimmer bars x 2f + `2x2` base).
  - `817..832` (`16` tiles): **Moving Platform** (`48x16` composed from `2x2` left cap + `2x2` center + `2x2` right cap + `2x2` wing/thruster FX).
  - `833..856` (`24` tiles): **Checkpoint Lantern Shrine** (`32x16` static post = 8 tiles + `32x16` upper lantern x 2 frames unlit/lit = 16 tiles).
  - `857..871` (`15` tiles): Stage Select biome badges, padlock/checkmark pips, dialogue advance arrow.
- `872..960` (`89` tiles): **Dynamic Hero & Companion `QueueTileDMA` Slots**:
  - `872..920` (`49` tiles): `tileSlotPaprika` (`56x56` Cat-Girl = 49 tiles, or `56x40` Pure Cat = 35 tiles).
  - `921..940` (`20` tiles): `tileSlotShoyu` (`40x32` Shoyu).
  - `941..960` (`20` tiles): `tileSlotSophie` (`40x32` Sophie).

### 3.3 Per-Stage VRAM Proof Table (Strict `<= 1,450` Active Tiles, `<= 490` Enemy+Boss Tiles)

Regular enemies fit statically in Region C with zero per-frame DMA overhead. All three bosses use a single **dynamic `QueueTileDMA` Boss Slot** in Region C so multi-state boss animation banks stay in ROM.

| Scene / Stage | Region A (Biome) | Region B (Shared) | Region C: Enemies (Static) | Region C: Boss / Special | Region C Subtotal (`<= 490`) | **Total Active VRAM (`<= 1,450`)** | Free Tiles (`1535 - Total`) |
| :--- | :---: | :---: | :--- | :--- | :---: | :---: | :---: |
| **Title Screen** | `450` | `410` | None | Title Logo (`101`) + Cast FX (`24`) | `125` | **`985`** | `550` |
| **Stage 1: Sunlit Sky Meadow** | `470` | `410` | Grumblepuff (`36`) + Zippy Bee (`27`) | King Grumblepuff DMA (`30`) + FX (`16`) | `109` | **`989`** | `546` |
| **Stage 2: Honeycomb Windmills** | `510` | `410` | Grumblepuff (`36`) + Zippy Bee (`27`) + Snooze-Turret (`36`) | Great Windmill Bell FX (`32`) | `131` | **`1,051`** | `484` |
| **Stage 3: Lantern Cloud Harbor** | `520` | `410` | Zippy Bee (`27`) + Snooze-Turret (`36`) + Shell-Snorer (`48`) + Gear-Hopper (`48`) | Captain Ticktock DMA (`36`) + FX (`16`) | `211` | **`1,141`** | `394` |
| **Stage 4: Crystal Aurora Caverns** | `535` | `410` | Snooze-Turret (`36`) + Shell-Snorer (`48`) + Prism-Bat (`36`) | Crystal Choir Gate FX (`32`) | `152` | **`1,097`** | `438` |
| **Stage 5: Starlit Clocktower** | `545` | `410` | Snooze-Turret (`36`) + Shell-Snorer (`48`) + Prism-Bat (`36`) + Gear-Hopper (`48`) | Count Nemu DMA (`56`) + FX (`32`) | `256` | **`1,211`** | `324` |

### 3.4 VBlank DMA and SAT Sprite Budgets

- **NTSC VBlank DMA Ceiling**: `7,372 bytes/frame` (`7.2 KB`).
  - `tileSlotPaprika` update: `1,568 bytes` (`49` tiles) max; Pure Cat: `1,120 bytes` (`35` tiles).
  - Active Boss DMA update: King Grumblepuff `960 B` (`30` tiles), Captain Ticktock `1,152 B` (`36` tiles), Count Nemu `1,792 B` (`56` tiles).
  - Companion DMA (`Shoyu` or `Sophie`): `640 bytes` (`20` tiles), gated by `scr.PendingDMABytes() == 0` (deferred 1 frame if Paprika or Boss streams on the same tick).
  - Animated Backdrop (`4x3`): `384 bytes` (`12` tiles), gated by `scr.PendingDMABytes() == 0`.
  - **Worst-Case Simultaneous Peak** (Paprika + Count Nemu + SAT `640 B` + CRAM `128 B`): **`4,128 bytes` (`4.03 KB`)**, staying under **56%** of the NTSC VBlank budget.
- **SAT Hardware Sprites Ceiling**: `80` max (`20`/scanline), target `<= 64` peak.
  - Paprika (`4..5`) + Shoyu (`2`) + Sophie (`2`) + Final Boss Count Nemu (`4`) + 6 on-screen enemies (`6`) + gizmos/pickups/projectiles (`20`) + particles (`12`) = **`51` peak hardware sprites**.

---

## 4. Art Direction Briefs (Chibiten-Art 10 Golden Rules)

All new art assets follow the canonical `chibiten-art` pipeline:
1. High-resolution **Character Sheet** first (one character per sheet, full turnarounds + expressions, never mixed with pixel sprites) for all 3 Bosses and distinct enemies.
2. Dedicated **per-action Sprite Sheets** (one character per sheet, `4..6` frames for heroes/bosses, `3..4` frames for compact enemies).
3. **Single-side right-facing design** mirrored via hardware `HFlip` at runtime.
4. **Fixed ground baseline and uniform scale factor** across all frames of an actor (never tight-crop per frame).
5. **Strictly unused chroma-key background** per actor + exterior edge flood-fill + 4-connected edge-sliver removal + weighted anime-eye color preservation + `anim_qa.png` contact sheet inspection before baking to 4bpp ROM strings.
6. **Direct image reference grounding**: Pass Paprika's canonical Character Sheet and Stage 1 art references directly to the generator on every new enemy, boss, tileset, and panorama pass.

### 4.1 Enemy Roster (6 Enemies, Universal Pal 2)

| Enemy | Canvas / SAT | Static VRAM | Frames & Action Breakdown | Chroma Key | Visual Silhouette & Personality Brief |
| :--- | :---: | :---: | :--- | :---: | :--- |
| **Grumblepuff** | `24x24` (`1` sprite: `3x3`) | `36` tiles | **4f**: `0..1` bobbing patrol, `2` puffed-up grumpy cheek telegraph, `3` starry-eyed dizzy bonk | `#00FF00` (pure green; zero green on sprite) | Round grumpy storm-cloud puffball in royal indigo (`15`) and charcoal (`3`) with furrowed brow, tiny pink cheeks (`9`), and a little curled lightning-tuft on top. Cozy storybook rival, never grotesque. |
| **Zippy Bee** | `24x24` (`1` sprite: `3x3`) | `27` tiles | **3f**: `0..1` rapid translucent wing-flap hover, `2` forward tilted stinger dart | `#FF00FF` (pure magenta; zero pink/magenta on sprite) | Plump chubby bumblebee with bright lemon-gold (`6`) and void-black (`2`) stripes, snowy white wings (`4..5`), determined slanted eyes, and a tiny gleaming gold stinger. |
| **Snooze-Turret** | `24x24` (`1` sprite: `3x3`) | `27` tiles | **3f**: `0` dozing nightcap idle, `1` cheek-puff inhale telegraph (8f warning), `2` bubble-spit recoil | `#00FF00` (pure green) | Squat floating dream-pillow turret (`4..5`) wearing a floppy cobalt nightcap (`15`) with a gold pom-pom (`6`) and rosy cheeks (`11`). Spits cyan `8x8` sleep bubbles (`14`). |
| **Shell-Snorer** | `32x24` (`1` sprite: `4x3`) | `48` tiles | **4f**: `0..1` lumbering waddle, `2` fully tucked invulnerable bronze shell (Purr Wave flips it!), `3` startled peeking eyes | `#FF00FF` (pure magenta) | Wide sleepy tortoise-snail with a thick chestnut-bronze spiral shell (`7..8`), emerald moss tuft (`12..13`), and droopy half-closed eyelids (`4`, `6`). Wide horizontal silhouette immediately reads as armored. |
| **Prism-Bat** | `24x24` (`1` sprite: `3x3`) | `36` tiles | **4f**: `0` upside-down crystal cocoon perch, `1..2` fluttering diamond-wing swoop, `3` bright cyan/pink flash telegraph | `#00FF00` (pure green) | Cute faceted crystal bat with cobalt body (`15`), luminous cyan diamond wings (`14`, `4`), and a glowing rose-pink prism heart on its chest (`9`, `11`). Pops brightly against dark cavern tiles. |
| **Gear-Hopper** | `24x32` (`1` sprite: `3x4`) | `48` tiles | **4f**: `0` coiled brass spring crouch, `1` stretched upward spring-leap, `2` mid-air spinning gear tuck, `3` unwound dizzy bonk | `#FF00FF` (pure magenta) | Tall wind-up clockwork mouse-bot made of slate iron (`2..3`), gleaming gold/amber cog ears (`6..7`), and a coiled brass spring leg (`7..8`). Vertical `24x32` profile contrasts cleanly with round flyers. |

### 4.2 Boss Roster (3 Bosses, Universal Pal 2, Dynamic `QueueTileDMA` Slots)

#### Stage 1 Boss: King Grumblepuff (`48x40`)
- **Canvas & SAT**: `48x40` (`6x5` = `30`-tile DMA slot; `4` hardware sprites: `32x32` + `16x32` + `32x8` + `16x8`).
- **Chroma Key**: `#00FF00` (pure green).
- **Silhouette & Character Design**: Giant pompous storm-cloud monarch twice Paprika's girth, wearing a tilted golden crown (`6..7`), a fluttering rose-crimson velvet cape (`9..10`) pinned with a gold clasp, puffy white eyebrows (`4`), and big grumpy eyes.
- **ROM Animation Bank (`12` frames = `11,520 bytes` in ROM)**:
  - `0..3` (`4f`): Royal floating bounce & cape flutter (Idle/Move).
  - `4..5` (`2f`): Crown glint + cheeks puffed red (Slam / Orb Telegraph).
  - `6..7` (`2f`): Heavy ground-pound squish & rising rebound.
  - `8..9` (`2f`): Puff-exhale launching reflectable Sleep Orbs.
  - `10` (`1f`): Crown popped upward, comical wide-eyed hurt recoil.
  - `11` (`1f`): Crown spinning overhead, swirling dizzy defeat pose before poofing into feathers and golden stars.
- **Custom Boss FX (`16` static tiles)**: Ground shockwave cloud puff (`16x16` x 2f) + falling mini-raindrop/spark (`8x8` x 2f) + bouncing crown prop (`16x16` x 1f).

#### Stage 3 Mid-Boss: Captain Ticktock (`48x48`)
- **Canvas & SAT**: `48x48` (`6x6` = `36`-tile DMA slot; `4` hardware sprites: `32x32` + `16x32` + `32x16` + `16x16`).
- **Chroma Key**: `#FF00FF` (pure magenta; eyes use gold `6..7` and coat uses sea-teal `12..13`).
- **Silhouette & Character Design**: Swaggering clockwork owl-captain of the Lantern Cloud Harbor wearing a tall navy-and-gold tricorne hat (`2..3`, `6`), a sea-teal brass-buttoned greatcoat (`12..13`), a glowing amber monocle (`7`), and a brass pocket-watch belly (`6..8`).
- **ROM Animation Bank (`14` frames = `16,128 bytes` in ROM)**:
  - `0..3` (`4f`): Strutting deck stance & flapping coat tails (Idle/Patrol).
  - `4..5` (`2f`): Hat tip + monocle gleam (Wind-up Telegraph).
  - `6..8` (`3f`): Swooping harbor dash across arena with brass wings flared.
  - `9..10` (`2f`): Swinging brass anchor-pendulum / tossing rhythmic bell-orbs.
  - `11` (`1f`): Monocle popped off, ruffled feathers (Hurt).
  - `12..13` (`2f`): Dizzy wind-up key spinning out on his back (Vulnerable / Defeat salute).
- **Custom Boss FX (`16` static tiles)**: Swinging brass anchor-bell (`16x16` x 2f) + lantern ember burst (`8x8` x 2f) + wind-up key spin (`16x16` x 1f).

#### Stage 5 Final Boss: Count Nemu, Lord of Naptime (`64x56`)
- **Canvas & SAT**: `64x56` (`8x7` = `56`-tile DMA slot; `4` hardware sprites: `32x32` + `32x32` + `32x24` + `32x24`).
- **Chroma Key**: `#00FF00` (pure green; zero green on Count Nemu).
- **Silhouette & Character Design**: Pompous, chronically sleepy Night-Owl Wizard floating on a plush snow-white pillow-cloud (`4..5`), wrapped in a billowing royal-indigo star-cloak (`2`, `15`) lined with crimson velvet (`9..10`), wearing a tilted star-studded **Golden Nightcap** (`6..7` with golden pom-pom) and a gleaming amber **monocle** (`7`) over big drowsy owl eyes (`6`). Designed to feel grand, theatrical, and comically whimsical in true 1992 Mega Drive final-boss fashion while matching Paprika's cozy storybook world.
- **ROM Animation Bank (`16` frames = `28,672 bytes` in ROM)**:
  - `0..3` (`4f`): Regal floating pillow-hover, cloak billowing, monocle glint (Phase 1 Idle).
  - `4..5` (`2f`): Cloak dramatic sweep + finger-snap telegraph (Pillow-Bolt / Dream-Orb Triad).
  - `6..7` (`2f`): Phase 2 Alarm-Bell Ring & Crescent Dive swoop pose.
  - `8..9` (`2f`): Sleepy wide-open Yawn (Phase 2 recovery & Phase 3 Mega-Yawn Wind Gust!).
  - `10..11` (`2f`): Star-Teleport vanish swirl (wrapping starry cloak around face).
  - `12..13` (`2f`): Phase 3 Golden Nightcap wobbling wildly + full lullaby aura.
  - `14` (`1f`): Dramatic flinch, monocle bouncing on chain, surprised owl eyes (Hurt).
  - `15` (`1f`): Bare-headed (Golden Nightcap bonked off!), wide-awake ruffled feathers, sheepish apologetic owl pose (Defeat!).
- **Custom Boss FX (`32` static tiles)**: Bouncy Pillow-Bolt (`16x16` x 2f = 8 tiles), Alarm-Bell Orb (`16x16` x 2f = 8 tiles), Teleport Reticle (`16x16` x 2f = 8 tiles), Flying Golden Nightcap (`16x16` x 2f = 8 tiles).

### 4.3 Interactive Gizmos (5 Gizmos, Universal Pal 2)

| Gizmo | Dimensions | VRAM Tiles | Frames & Visual Signifier |
| :--- | :---: | :---: | :--- |
| **Bounce Cloud** | `32x16` | `24` (`3f`) | Plump snow-white cushion cloud (`4..5`) with subtle gold star emblem (`6`) on front so players immediately distinguish bouncy clouds from solid ledges. Squishes flat on contact (`f1`), springs tall (`f2`). |
| **Wind Updraft** | `24x64` (4x `24x16`) | `18` (`3f`) | Translucent upward-curling sky-cyan (`14`) and white (`4`) wind ribbons with tiny emerald leaf/sparkle flecks (`12`). Scrolls seamlessly every 5 frames so lift height (`64px`) is crystal clear. |
| **Bell Switch** | `16x16` | `12` (`3f`) | Hanging golden sanctuary bell (`6..7`) with crimson ribbon (`9`). Unhit = matte amber; hit by Paper Ball, Purr Wave, or stomp = rings sideways (`f1`) then glows bright lemon-gold (`f2`). |
| **Slumber Gate** | `16x48` (tiled) | `12` | Vertical dream-barricade with sleeping cobalt crescent emblem (`15`) and iron bars (`2..3`). When linked Bell Switch rings, emblem flips to bright emerald (`12`) and gate slides upward into ceiling over 24 frames. |
| **Moving Platform** | `48x16` (3-piece) | `16` | Gilded white-and-gold cloud-raft (`4..7`) flanked by tiny flapping angel wing-tips (`4`, `14`) on left and right caps so direction and bounds read cleanly at a glance. |
| **Checkpoint Lantern Shrine** | `32x32` | `24` | Cute cat-eared stone lantern post (`3..5`, `8`). Unlit = cool slate glass; activated = warm glowing amber-gold flame (`6..7`) with rising sparkle particles (`tileSparkle0..1`). |

### 4.4 Biome Tilesets and 6-Strip Plane B Parallax Panoramas

All 5 stages share a consistent **6-band horizontal parallax architecture** via `tilemap.ParallaxConfig` (`SetHScrollStripRange` on Plane B). Gameplay occupies rows `3..27` beneath the 3-row Window HUD (`0..2`).

| Strip | Plane B Rows | Scroll Speed vs. Camera | Auto-Drift | Visual Role Across All 5 Biomes |
| :---: | :---: | :---: | :---: | :--- |
| **Strip 0** | `0..5` | `1/16x` | `+1px / 8f` | High sky clouds, distant moons, stars, upper aurora veil |
| **Strip 1** | `6..9` | `1/8x` | `+1px / 4f` | Mid cloud bank, windmill silhouette tops, aurora ribbons, giant distant clockwork gears |
| **Strip 2** | `10..13` | `1/6x` | `0` | Distant mountain ridges, harbor islands, cavern crystal spires, clocktower skyline |
| **Strip 3** | `14..17` | `1/4x` | `0` | Mid-distant rolling hills, village rooftops, suspended harbor docks, mid brass cogs |
| **Strip 4** | `18..21` | `1/3x` | `0` | Near treeline, cliff horizon, wooden harbor pilings, crystal stalagmites, marble parapets |
| **Strip 5** | `22..27` | `1/2x` | `+1px / 6f` | Animated `4x3` DMA strip: river (S1), amber cloud-wind (S2), teal cloud sea (S3), glacial pool (S4), cosmic nebula (S5) |

#### Per-Biome Plane A Tileset & Cat-Tunnel Cue Specs
Every stage includes a biome-themed **Cat-Tunnel Ceiling** (`24px` / `3-tile` gap height allowing only `Pure Cat` form, blocking `Cat-Girl` form) marked with a tiny carved paw-print keystone (`8x8` motif built into the arch tile) so players recognize transform-gated paths instantly:
1. **Stage 1 (Sunlit Sky Meadow)**: Lush overhanging emerald turf, diagonal sandstone/terracotta strata, sunlit oak bridges, picket fences, wildflowers, gazebo shrine. Cat-tunnel = mossy garden hedge arch.
2. **Stage 2 (Honeycomb Windmills)**: Honey-gold timber decking, terracotta shingled rooftops, cream plaster windmill walls with spinning decorative wood vanes, sunflower boxes. Cat-tunnel = wooden loft crawlspace under terracotta eaves.
3. **Stage 3 (Lantern Cloud Harbor)**: Weathered plank piers, sea-jade pagoda eaves, crimson lacquered railings, glowing hanging paper lanterns on poles. Cat-tunnel = low timber boat-dock underpass hung with mini-lanterns.
4. **Stage 4 (Crystal Aurora Caverns)**: Frosted glacial ice ledges, faceted amethyst pillars, glowing magenta prism bridges, bioluminescent moss tufts. Cat-tunnel = natural amethyst crystal crawl-fissure.
5. **Stage 5 (Starlit Clocktower)**: Celestial white-lilac marble walkways, gilded brass gear-railings, royal crimson carpet runners, sapphire star-inlay masonry. Cat-tunnel = ornate brass clock-duct archway.

### 4.5 UI, HUD, Dialogue Boxes, and Cutscene Visuals

- **Window HUD (Rows `0..2`, `40x3` tiles, Pal 3)**:
  - Row `0..1`: Pastel fill (`tileHudBarTop`, Pal 3 index `11` `{5,6,7}`), Row `2`: Bottom bevel (`tileHudBarBot`, Pal 3 index `12` `{2,4,6}`).
  - Displays: Paprika HP Hearts (`tileHudHeart`, 3 to 5 max), Star Treats (`tileHudStar` + 2-digit counter), Stage ID (`ST 1-5`), Active Form tag (`GIRL` / `CAT`), and Boss HP Bar (during boss encounters, replaces Stage/Form region on Row `1` columns `22..38` with a 12-tile gold-and-crimson segmented meter).
- **Dialogue Box (Window Plane Rows `20..26` or `3..8` top-docked)**:
  - Framed with the 9-slice Pal 3 border (`553..560`), pastel interior (`tileHudBarTop`), and `tileHudFontBase` uppercase ASCII (`32..90`).
  - Max **34 characters per line**, **3 lines per page**, with a blinking golden arrow (`tileDialogueArrow`, Pal 2) in the bottom-right corner.
- **Stage Select Screen**:
  - Calm Plane B sky backdrop + 5 framed biome badge cards (`4x3` tiles each) arranged in a gentle arc, displaying Stage Name, Star Chime lit/unlit icon (`tileHudChimeLit`), and Best Star count.

---

## 5. Complete 10-Channel Soundtrack Specification (`.cmml` + `.csb`)

All music and SFX compile via `chibiten audio bake` into a single merged Z80 ROM sound bank (`soundbank.go`), executed autonomously by the Z80 coprocessor (`audio/csb`) using all 6 YM2612 FM channels + 3 SN76489 PSG channels + 1 PSG noise channel.

### 5.1 Multi-Song `.csb` Patch Alignment Rule (Mandatory)

To prevent multi-song drum/patch index drift during `csb.Decode` bank merging, **all 12 `.cmml` song files MUST `import "instruments.cmml"`** as their sole instrument/macro/SFX definition file, and `instruments.cmml` MUST declare the 4 FM drum patches explicitly at the top in fixed order:

```text
inst fm ym2612_kick  { preset = ym2612_kick }
inst fm ym2612_snare { preset = ym2612_snare }
inst fm ym2612_tom   { preset = ym2612_tom }
inst fm ym2612_hat   { preset = ym2612_hat }
```

#### Shared `instruments.cmml` Master Instrument Roster
- **FM Drums (4)**: `ym2612_kick`, `ym2612_snare`, `ym2612_tom`, `ym2612_hat` (fixed indices `0..3`).
- **FM Melodic/Harmonic (10)**:
  - `slap_bass` (`ym2612_slap_bass`): Punchy 16-bit funky bass for Stages 1, 2, 4, and Bosses.
  - `warm_bass` (`ym2612_bass`): Round melodic bass for Title, Cutscene, Stage 3, Game Over, Ending.
  - `hero_brass` (`ym2612_brass`): Bright heroic synth-brass lead (Stages 1, 2, Clear, Boss, Ending).
  - `angel_bell` (`ym2612_bell`): Shimmering celesta/bell for Title, Cutscene, Stage 4, Alarm-Bell motif.
  - `sky_flute` (`ym2612_flute`): Breathy anime flute for Title, Cutscene, Stage 2, Stage 3 lead.
  - `dx_epiano` (`ym2612_epiano`): Sparkling DX7 E-piano / plucked koto-harp ostinato.
  - `ch3_organ` (`ym2612_organ`): YM2612 Ch3 Special Mode 4-note polyphonic chords (stabs and cathedral pads).
  - `lush_strings` (`ym2612_strings`): Warm stereo pad / harmonic bed.
  - `joy_saw` (`ym2612_saw_lead`): Soaring arcade twin-lead for choruses, Stage 5, and Bosses.
  - `clock_vibe` (`ym2612_bell` bright detuned variant): Crisp crystalline vibraphone / clockwork chime.
- **PSG Patches (5)**: `psg_arp` (`env=[13,10,8,6,4,2,1,0]`, `arp=[0,7,12]`), `psg_bell` (long crystal decay), `psg_sparkle` (fast octave chime), `psg_swoosh` (SFX pitch-sweep tone), `psg_hats` (white-noise hi-hat/shaker).
- **Live FM TL Macros (3)**: `bright_swell` (modulator TL ramp on held leads), `brass_stab` (snappy attack bite), `crystal_shimmer` (subtle tremolo on aurora bells).

### 5.2 Master Soundtrack Table (CSB Song IDs `0..11`)

Go constant mapping in `music.go`: `songNone = 0`, `songID = CSB_ID + 1` (`1..12`), calling `csb.PlayBGM(id - 1)`.

| CSB ID | Go Const | Title | Scene | Key | BPM | Bars | Mode | Arranging Archetype (`chibiten-sound`) |
| :---: | :--- | :--- | :--- | :--- | :---: | :---: | :---: | :--- |
| **`0`** | `songTitle` | **Tenshi's Cloud** *(existing)* | Title / Stage Select | F Major | `118` | `16` | `@loop` | Bright Platformer / Angelic Adventure |
| **`1`** | `songStage1` | **Paprika's Sky Dash** *(existing)* | Stage 1: Sunlit Sky Meadow | D Major | `142` | `16` | `@loop` | Bright Platformer / Angelic Adventure |
| **`2`** | `songStageClear` | **Reunited Under the Sky** *(existing)* | Stage Clear Fanfare | D Major | `132` | `3` | One-off | Bright Platformer / Angelic Adventure |
| **`3`** | `songCutscene` | **Whispers of the Sanctuary** | Story & Sanctuary Cutscenes | F Major | `98` | `16` | `@loop` | Bright Platformer / Angelic Adventure (Sanctuary) |
| **`4`** | `songStage2` | **Honeycomb Breeze** | Stage 2: Honeycomb Windmills | G Major | `136` | `24` | `@loop` | Urban Club Groove (Upbeat Sunset Remix) |
| **`5`** | `songStage3` | **Lantern Harbor Nocturne** | Stage 3: Lantern Cloud Harbor | E Minor / G Major | `134` | `24` | `@loop` | East-Asian Action |
| **`6`** | `songStage4` | **Aurora Prism Dash** | Stage 4: Crystal Aurora Caverns | A Minor / C Major | `146` | `24` | `@loop` | Sci-Fi Shmup |
| **`7`** | `songStage5` | **Starlit Clocktower Ascent** | Stage 5: Starlit Clocktower | D Minor -> D Major | `152` | `32` | `@loop` | Neoclassical Action |
| **`8`** | `songBoss` | **Grumble & Gears!** | Stage 1 & Stage 3 Bosses | D Minor | `156` | `24` | `@loop` | Sci-Fi Shmup / Driving Boss |
| **`9`** | `songFinalBoss` | **Lord of Naptime (Count Nemu)** | Stage 5 Final Boss | E Minor / E Phrygian | `166` | `32` | `@loop` | Neoclassical Action (Overdrive) |
| **`10`** | `songGameOver` | **Sleepy Cloud Sigh** | Game Over | D Minor | `78` | `4` | One-off | Gentle Minor Cadence |
| **`11`** | `songEnding` | **Five Chimes, Endless Sky** | Grand Ending & Credits | D Major | `126` | `32` | `@loop` | Bright Platformer / Soaring Medley |

### 5.3 Per-Song 10-Channel Instrumentation Matrix

| CSB | `fm1` (Bass) | `fm2` (Lead L) | `fm3` (4-Note Chords) | `fm4` (Echo R / Harmony) | `fm5` (Counter R) | `fm6` (FM Drums) | `psg1` | `psg2` | `noise` |
| :---: | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **`0`** | `warm_bass` | `angel_bell` | `dx_epiano` pads | `lush_strings` | `sky_flute` | Soft `kick`/`hat` | `psg_arp` | `psg_bell` | Soft `psg_hats` |
| **`1`** | `slap_bass` | `hero_brass` | `ch3_organ` stabs | `@delay=3t` / `joy_saw` | `dx_epiano` | Full upbeat kit | `psg_arp` | `psg_sparkle` | Crisp 16th hats |
| **`2`** | `slap_bass` | `hero_brass` | `ch3_organ` triumph | `angel_bell` oct | `joy_saw` 3rds | Snare roll + crash | `psg_arp` | `psg_sparkle` | Accent crash |
| **`3`** | `warm_bass` | `angel_bell` | `lush_strings` / `dx_epiano` | `@delay=3t` bell echo | `sky_flute` legato | Light brushed `hat` | `psg_bell` | Sparse chimes | Quiet pulse |
| **`4`** | `slap_bass` (funk) | `hero_brass` (`@vib`) | `ch3_organ` syncopated | `@delay=3t` Koshiro echo | `sky_flute` + `dx_epiano` | Bouncy funk groove | `psg_arp` | Staccato 5ths | 909 open/closed |
| **`5`** | `warm_bass` (pedal) | `sky_flute` (pentatonic) | `dx_epiano` plucked | `@delay=3t` flute echo | `dx_epiano` koto-arp | Galloping `tom` fills | `psg_bell` | High shimmer | Shaker 16ths |
| **`6`** | `slap_bass` (`:16`) | `clock_vibe` / `angel_bell` | `dx_epiano` shimmer | `@delay=3t` echo + `joy_saw` | `hero_brass` stabs | Asymmetric drum breaks | `:16` `psg_arp` | Crystal octave | Crisp 16th hats |
| **`7`** | `slap_bass` (`:16` oct) | `joy_saw` (Lead A) | `ch3_organ` cathedral | `joy_saw` (Twin 3rds/6ths) | `dx_epiano` Baroque runs | Driving double-time | `:16` `psg_arp` | Bell tolling | Tight 16th hats |
| **`8`** | `slap_bass` (syncop) | `hero_brass` (`brass_stab`) | `ch3_organ` crunch | `joy_saw` aggressive | `clock_vibe` off-beat | Heavy `kick`/`snare` | Fast minor arp | Tension accent | Driving hats |
| **`9`** | `slap_bass` (`:16` oct) | `joy_saw` (Phrygian A) | `ch3_organ` dramatic | `joy_saw` (Twin Lead B) | `angel_bell` alarm motif | Clockwork `tom`/snare | Frantic `:16` arp | Alarm chime | Relentless hats |
| **`10`** | `warm_bass` | `sky_flute` sigh | `dx_epiano` soft min7 | `lush_strings` | `angel_bell` final chime | Tacet (soft rim tick) | Slow descending | Tacet | Tacet |
| **`11`** | `warm_bass` -> `slap` | `hero_brass` + `sky_flute` | `ch3_organ` + `lush_strings` | `@delay=3t` / `joy_saw` | `angel_bell` Title quote | Warm celebratory kit | Sparkling arp | Counter-chime | Airy hats |

### 5.4 Musical Direction Notes and Harmonic Guardrails
- **Leitmotif Threading**:
  - **Paprika's Motif** (ascending D-F#-A-B-A leap from *Paprika's Sky Dash*) returns in heroic D Major during Stage 5's bridge modulation (Bar 17) and forms the soaring B-section climax of Song `11` (*Five Chimes, Endless Sky*).
  - **Sanctuary Motif** (airy F-A-C-G celesta phrase from *Tenshi's Cloud*) anchors Song `3` (*Whispers of the Sanctuary*) and opens Song `11` before lifting into D Major.
  - **Count Nemu's Alarm-Bell Motif** (`E5-F5-E5-B4` Phrygian chime on `fm5` `angel_bell`) punctuates every 4th bar of Song `9` (*Lord of Naptime*), foreshadowing his bell projectiles.
- **Voice-Leading Compliance**: Strictly forbid sustained minor 2nds (`diff == 1`), flat 9ths (`(upper - lower) % 12 == 1`), and simultaneous natural/altered fifths across `fm1..fm5` and `psg1..psg2`. Tie cross-bar sustains with `~` and use `@staccato` + explicit `R:8`/`R:16` release gaps on Ch3 chord stabs.
- **ROM Size Target**: Total compiled multi-song `.csb` bank (12 songs + 21 SFX) targets **`<= 36 KB` ROM** (0 KB gameplay WRAM).

---

## 6. Complete Key-Matched Atomic SFX Roster (CSB SFX `0..20`)

All SFX are authored inside `examples/chibitenshi/audio/instruments.cmml` using atomic `sfx "..."` blocks with explicit `prio` (`1..10`) so gameplay cues cleanly borrow channels from active BGM without cutting off bass or drums. Melodic pickups and chimes are tuned to **D Major / A Major / F Major** friendly pentatonic intervals (`D`, `E`, `F#`, `A`, `B`) so they harmonize cleanly across all 5 stages.

### 6.1 Preserved Baseline SFX (`0..7`, Go Constants `1..8`)

| CSB ID | Go Const | Prio | Channels | Acoustic Character (Preserved from Baseline) |
| :---: | :--- | :---: | :--- | :--- |
| **`0`** | `sfxJump` | `6` | `psg` (`psg_swoosh`) | Crisp upward exponential sweep (`210Hz -> 660Hz`, `140ms`). |
| **`1`** | `sfxFlutter` | `4` | `psg` + `noise` | Airy high PSG puff (`520Hz -> 780Hz`) + brief feather rustle (`85ms`). |
| **`2`** | `sfxTransform` | `9` | `fm` (`angel_bell`) + `psg` (`psg_sparkle`) | Radiant ascending angelic triad (`D5-F#5-A5-D6`, `370ms`). |
| **`3`** | `sfxFood` | `7` | `fm` (`angel_bell`) + `psg` | Warm happy double-chime (`A5 -> D6`) + playful nibble tick (`210ms`). |
| **`4`** | `sfxStar` | `7` | `fm` (`angel_bell`) + `psg` (`psg_sparkle`) | Sparkling high tonic triad (`D6-F#6-A6`, `180ms`). |
| **`5`** | `sfxPaper` | `5` | `noise` + `psg` | Soft crumpled paper rustle + cute bouncy boop (`110ms`). |
| **`6`** | `sfxReunion` | `10` | `fm` (`hero_brass`) + `psg` (`psg_sparkle`) | Celebratory 4-note reunion flourish (`D5-F#5-A5-D6`, `420ms`). |
| **`7`** | `sfxStart` | `10` | `fm` (`angel_bell`) + `psg` (`psg_sparkle`) | Bright arcade confirm bell (`A5 -> D6`, `260ms`). |

### 6.2 New Campaign, Combat, Gizmo, and UI SFX (`8..20`, Go Constants `9..21`)

| CSB ID | Go Const | Prio | Channels | Pitch, Envelope, and Duration Spec |
| :---: | :--- | :---: | :--- | :--- |
| **`8`** | `sfxPurrWave` | `7` | `fm` (`sky_flute` + `@vib`) + `psg` (`psg_sparkle`) | Resonant purring upward glide (`D4 -> A4 -> D5`) with rapid vibrato (`@vib(1t,2t,4)`) + airy harmonic shimmer (`160ms`). |
| **`9`** | `sfxEnemyBonk` | `8` | `fm` (`ym2612_tom`) + `psg` (`psg_swoosh`) | Punchy comedic tom impact + elastic upward boing (`180Hz -> 520Hz` exp, `110ms`). |
| **`10`** | `sfxEnemyDefeat` | `8` | `fm` (`angel_bell`) + `noise` + `psg` | Crisp pop-poof noise burst (`45ms`) + bright ascending triad (`D5:45ms A5:45ms D6:90ms`, `180ms` total). |
| **`11`** | `sfxOrbReflect` | `8` | `fm` (`clock_vibe`) + `psg` (`psg_swoosh`) | Sharp crystal ping (`A5 -> E6`, `60ms` each) layered with upward PSG rebound zip (`340Hz -> 980Hz`, `130ms`). |
| **`12`** | `sfxPlayerHurt` | `10` | `fm` (`joy_saw`) + `noise` | Urgent descending minor wobble (`F4:55ms D4:55ms A3:110ms`) + muffled noise bump (`220ms`); priority `10` guarantees instant feedback. |
| **`13`** | `sfxBounceCloud` | `6` | `psg` (`psg_swoosh`) + `noise` | Elastic rubbery spring bend (`160Hz -> 720Hz` exp, `150ms`) + gentle cloud-puff noise attack (`35ms`). |
| **`14`** | `sfxBellSwitch` | `9` | `fm` (`angel_bell`) + `psg` (`psg_bell`) | Pure resonant temple/sanctuary bell strike (`A5` FM + `E6` PSG fifth overtone with smooth tail, `280ms`). |
| **`15`** | `sfxGateOpen` | `9` | `fm` (`warm_bass`) + `noise` + `psg` (`psg_bell`) | Brief low stone-slide rumble (`140ms`) resolving into a clean 3-note unlock chime (`D5-F#5-A5`, `320ms` total). |
| **`16`** | `sfxCheckpoint` | `9` | `noise` + `fm` (`angel_bell`) + `psg` (`psg_sparkle`) | Soft lantern flame whoosh (`50ms`) + serene 4-note celesta arpeggio (`A5-B5-D6-F#6`, `300ms`). |
| **`17`** | `sfxBossHit` | `9` | `fm` (`ym2612_snare` + `hero_brass`) + `noise` | Heavy metallic-brass crunch (`D3` FM stab + crisp noise snap, `190ms`) clearly weightier than `sfxEnemyBonk`. |
| **`18`** | `sfxBossDefeat` | `10` | `fm` (`ym2612_kick` + `angel_bell`) + `noise` + `psg` | 3 rapid cascading pop-explosions (`0ms, 140ms, 280ms`) flowering into a triumphant ascending bell-sparkle cascade (`D5-F#5-A5-D6-F#6`, `650ms`). |
| **`19`** | `sfxTextBlip` | `3` | `psg` (`psg_bell` at `@mp`) | Feather-light typewriter blip (`A5:35ms`, low priority `3`) that never interrupts BGM leads or gameplay SFX. |
| **`20`** | `sfxTunnelDeny` | `5` | `psg` (`psg_swoosh`) | Playful muted double-boop (`G4:45ms -> E4:65ms`, `110ms`) when Cat-Girl bumps a Pure-Cat-only tunnel, nudging players to press `C` to transform. |

---

## 7. Production Pipeline Checklist and Verification Gates

Before merging any new art or audio asset into `examples/chibitenshi/`:
1. **Palette Verification**: Confirm every baked tileset and sprite quantizes strictly to its assigned RGB333 table (`Pal 0..3`), and verify `Pal 1` and `Pal 3 [1, 10, 11, 12]` remain byte-identical across all 5 stages.
2. **Contact Sheet Visual QA**: Generate and inspect `anim_qa.png` for every new enemy, boss, and gizmo checking scale uniformity, baseline anchoring, crisp anime eyes, and zero chroma-key holes or edge slivers.
3. **VRAM & DMA Audit**: Verify per-stage `BeginBulkLoad` totals remain `<= 1,450` tiles (`<= 550` Region A, `410` Region B, `<= 490` Region C) and peak VBlank DMA remains `< 7.2 KB/frame` via `chibiten check -profile .`.
4. **Audio Validation**: Run `chibiten audio check` on every `.cmml` file (validating exact 64-bit rational barlines and voice-leading), verify identical `FMPatches`/`PSGPatches`/`Macros` across all 12 songs during `.csb` merge, and spot-check desktop/BlastEm Z80 register parity.
