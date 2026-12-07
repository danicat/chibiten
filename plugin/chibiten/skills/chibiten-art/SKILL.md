---
name: chibiten-art
description: >
  Recommended 16-bit Sega Mega Drive art and sprite pipeline for Chibiten games.
  Covers reference-driven generation, Character Sheets vs. per-action Sprite
  Sheets, chroma-key rules, uniform frame scaling, eye-preserving downsampling,
  RGB333 palette design, parallax backdrops, animated water, and VBlank DMA baking.
license: Apache-2.0
metadata:
  category: game-dev
  tags: "chibiten, pixel-art, sprites, megadrive, rgb333, palettes, dma, tileset"
  author: Daniela Petruzalek (daniela@danicat.dev)
  version: "0.1.2"
---

# Chibiten Art: 16-Bit Sega Mega Drive Art and Sprite Pipeline

Use this skill when designing characters, generating sprite sheets, authoring parallax backdrops or tilesets, quantizing RGB333 palettes, or baking 4bpp VRAM/DMA art for `github.com/danicat/chibiten`.

Target authentic 1992 Sega Mega Drive visual craft (in the spirit of *Magical Taruruto-kun* and *Crayon Shin-chan*): crisp black anime outlines, expressive readable eyes, rich multi-layered foreground tiles, and calm, readable backgrounds that make foreground sprites pop.

---

## 1. The 10 golden rules of the Chibiten art pipeline

Follow these rules in order for every character and art asset:

1. **Character Sheet and Sprite Sheet are distinct artifacts**:
   - A **Character Sheet** is high-resolution 2D concept art for **one character** showing full-body turnarounds (front, side, 3/4, back), expression headshots, alternate forms, costume/prop breakdowns, and color swatches. Never mix pixel sprites or multiple characters into a Character Sheet.
2. **One or more Sprite Sheets per character**:
   - Never pack multiple characters into the same generated sprite sheet. Give every character dedicated per-action sheet(s) so each animation has room for clean anatomy and consistent proportions.
3. **6 to 8 poses per action**:
   - Every core action (idle, run, jump/fly, attack) should target `6` to `8` distinct frames so movement feels fluid at 60 FPS. Dynamic VBlank `QueueTileDMA` streams 6-to-8 frame ROM banks effortlessly without blowing static VRAM, avoiding the choppy look of 4-frame loops.
4. **Design sprite sheets first, optimize later**:
   - Author full-detail, full-frame sprite sheets before applying VRAM/DMA optimization (such as tile deduplication or dynamic `QueueTileDMA` frame streaming).
5. **Single-side lateral design plus runtime mirroring**:
   - For side-view characters, design one consistent facing direction (e.g., facing right) and flip at runtime via hardware `HFlip`, unless the character is asymmetrical.
6. **Fixed horizontal and vertical baseline alignment**:
   - Keep the character's ground baseline and horizontal anchor fixed across all frames in a sheet. Never bake vertical jump whitespace under airborne sprites; vertical and horizontal displacement belongs in the physics engine.
7. **Follow the canonical pipeline**:
   ```text
   (reference image -> character sheet -> N per-action sheets [6-8 frames]) * X characters
     -> 1+ master sheets -> cut -> programmatic downsample, quantize & pixel craft QA -> hw sprites
   ```
   - Never ask an image generator to fake-quantize directly to Mega Drive 4bpp resolution. Generate crisp high-res per-action sheets, then cut, downsample, quantize, and inspect/touch up pixels into exact `8x8` 4bpp tiles.
8. **Always use a strictly unused chroma-key background color**:
   - Pick a solid chroma-key background that does **not** appear anywhere on the character. For example, never use chroma green (`#00FF00`) for a green-eyed character; use pure magenta (`#FF00FF`), pure blue (`#0000FF`), or pure orange (`#FF6600`) instead.
9. **Enforce uniform scale across all sheets of a character form**:
   - Compute a single shared scale factor across **every per-action sheet** of a character form (idle, run, jump, attack, carry), not just within one sheet. Auto-fitting each frame or each sheet independently makes idle sprites look giant next to running sprites and causes limbs to shrink and grow mid-animation.
10. **Pass reference images directly to the generator**:
    - Always pass actual reference images (mascot art, character sheet, and 16-bit style references) directly to `nano-banana` (`inputImages`, up to 14 images) or `gemini-api-cli` (`-i`) instead of relying on text prompts alone.

---

## 2. Programmatic cutting, cleanup, and downsampling

When writing a Go baker script to convert high-res sprite sheets into Mega Drive 4bpp ROM banks (`art.go`):

1. **Exterior flood-fill chroma removal**:
   - Flood-fill from the four edges of each cell rather than blindly stripping every pixel matching the chroma hue inside the sprite. If a character has eyes or details close to the chroma hue, disable interior pocket/fringe stripping for that character so eyes never turn transparent.
2. **Connected-component edge-sliver filtering**:
   - After cutting a grid cell, run a 4-connected component pass and discard tiny disconnected slivers touching the left/right cell border. This eliminates stray wing tips or tail pixels bleeding in from neighboring frames in the sheet.
3. **Weighted anime-eye preservation**:
   - Standard box or nearest-neighbor downsampling can crush `2x2` anime eyes into dark outline pixels. During downsampling, give bright eye colors (amber, emerald, yellow-green, sclera white) higher voting weight inside `8x8` downsample buckets so eyes stay crisp and expressive at `40x32` or `56x56`.
4. **Shared baseline anchoring**:
   - Anchor standing/walking/running frames to the bottom baseline of the sprite canvas (`dstY = canvasH - scaledH`), and apply a consistent `+1px` to `+2px` foot-seating offset in gameplay rendering so feet rest naturally in overhanging grass rather than hovering above it.
5. **Zoomed pixel-art QA & zero-blank solid tile checks**:
   - Always output an `anim_qa.png` contact sheet plus a zoomed audit image (`4x` to `6x`) from the baker showing every quantized frame on a neutral backdrop, and visually inspect eyes, contrast, hairlines, stray single pixels, and cross-action scale continuity before compiling the ROM. Never blindly trust raw algorithmic downsampling without pixel-level inspection.
   - For stage props and solid tiles (tunnels, ceilings, ledges), assert in the baker that every solid collision tile has non-zero pixels and zero unintended interior transparency holes so levels never have invisible solid walls.
   - Keep generated ROM data files pure (with `// Code generated ...; DO NOT EDIT.` headers and `//chibiten:rodata` DMA offset tables) and keep hand-written runtime draw functions in a separate file (such as `art_draw.go`) so re-running bakers never overwrites runtime code.

---

## 3. Mega Drive 4x16 RGB333 palette and VRAM strategy

The Mega Drive VDP provides **4 palettes x 16 colors** (9-bit RGB333, values `0..7` per channel, index `0` transparent):

- **Suggested 4-palette split**:
  - **Palette 0 (World / Sky / Parallax)**: Sky gradient stops, cloud whites/shadows, distant periwinkle hills, water blues, and ground/foliage greens.
  - **Palette 1 (Foreground Terrain / Props)**: Lush grass highlights/shadows, terracotta earth strata, weathered rock, wood bridges, flowers, and fences.
  - **Palette 2 (Hero & Companions)**: Rich dark outline, jet-black/indigo fur & hair ramp, skin tone, white wings, sky-blue tunic, gold halo, pink bow, and bright eye colors.
  - **Palette 3 (HUD, Title Logo & FX)**: Pastel HUD bar fill, crisp font outline/fill, golden stars, heart reds, and sparkle accents.
- **Avoid mismatched HUD icon backgrounds**:
  - Window-plane HUD tiles (`tileHudHeart`, `tileHudStar`) are non-transparent plane tiles, not sprites. Fill their background pixels with the exact RGB333 color used by the HUD bar (`tileHudBarTop`), and keep a separate transparent sprite tile (`tileHeart`) for floating in-world hearts.
- **Multi-hardware-sprite VBlank DMA streaming**:
  - Mega Drive hardware sprites max out at `32x32` (`4x4` tiles). Build larger, expressive anime characters by tiling 2 to 4 hardware sprites (e.g., `56x56` = four sprites / `49` tiles, `40x32` = two sprites / `20` tiles).
  - Reserve fixed VRAM tile slots for each active character (`heroSlot`, `companion1Slot`, `companion2Slot`) and store all animation frames in ROM `string` banks.
  - On each frame, call `scr.QueueTileDMA(slot, bankStr, dmaOffTable[frameIdx], frameTiles)` **only when `frameIdx` changes**, indexing a `//chibiten:rodata` byte-offset table instead of computing `frameIdx * frameBytes` (which emits a slow 68000 `MULU.W`). This keeps static VRAM usage low (`~700` to `900` tiles out of `1536`) while supporting dozens of smooth animation frames well inside the `7.2 KB` NTSC VBlank DMA budget.

---

## 4. Backgrounds, parallax, ground tiles, and animated water

- **Keep backgrounds calm and grounded**:
  - High-contrast urban clutter behind a title logo or player character destroys readability. Favor airy sky gradients, soft wispy cumulus clouds, hazy low-contrast distant mountains/hills, and a gentle meadow horizon so foreground characters and UI pop immediately.
- **Multi-band parallax**:
  - Use `scr.SetHScrollStripRange(chibiten.PlaneB, startRow, endRow, scrollX)` to scroll upper clouds, mid cloud sea, distant hills, and lower water/meadow strips at staggered speeds.
- **Varied ground tiles**:
  - Bake a multi-tile foreground ground sheet (e.g., `16x6` tiles) with overhanging grass blades, diagonal earth strata, stonework, pebbles, and moss crevices rather than repeating a single flat dirt tile.
- **Flowing animated water**:
  - Avoid repeating an identical `8x8` ripple tile. Bake a staggered `4x3` (`32x24` px) water patch across `4` animation frames with misaligned foam highlights, and stream the active water frame via `scr.QueueTileDMA` every `8` to `10` frames.

---

## 5. Baking with `chibiten bake` and ROM compression

For manifest-driven projects or compressed ROM streams:

- **Tile format**: `8x8` pixels, 4bpp (`32` bytes/tile, 2 pixels per byte, index `0` transparent).
- **`chibiten bake <manifest.json>`**: Generates ROM-resident Go `string` constants and `//chibiten:rodata` tables from PNGs, tilemaps, and audio files.
- **Compression (`github.com/danicat/chibiten/compress`)**:
  - **ZX0 (`compress.ZX0UnpackString`)**: General-purpose LZ77 compression for static tile sheets and level maps (lowers to inline MC68000 assembly).
  - **UFTC (`compress.UFTCUnpackString`)**: Fast random-access 4x4 block dictionary compression for streaming sprite frames.
- Always load static scene tiles inside `scr.BeginBulkLoad()` ... `scr.EndBulkLoad()`, and verify final VRAM/WRAM budgets with `chibiten check -profile .`.

---

## 6. Common failure modes and guardrails

| Failure Mode | Root Cause | Prevention |
| :--- | :--- | :--- |
| **Generic or inconsistent pixel art** | Text-only prompts without visual references, or asking the generator to fake 16-bit pixel art directly. | Pass actual reference images (`nano-banana` `inputImages` / `gemini-api-cli -i`) including the Character Sheet and 16-bit style benchmarks; downsample programmatically. |
| **Transparent holes in eyes or accessories** | Chroma-key background color overlaps character colors (e.g., chroma green on green eyes) or interior color stripping runs unchecked. | Pick a strictly unused chroma color; use exterior edge flood-fill and disable interior pocket stripping for characters with matching eye/accessory colors. |
| **Character shrinks/grows between actions** | Auto-fitting each animation frame or each per-action sheet independently to its own tight bounding box. | Lock one shared scale factor across **all** per-action sheets of a character form and anchor torso/feet to a fixed baseline. |
| **Stray pixels at sprite edges** | Adjacent frames in a generated grid sheet bleed across cell boundaries. | Run 4-connected component filtering to discard small slivers touching left/right cell edges. |
| **Muddy or missing anime eyes** | Standard box/nearest-neighbor downsampling crushes `2x2` eye pixels into dark outlines. | Give eye pigments higher voting weight during downsampling, inspect a `4x` to `6x` zoomed audit sheet, and fix eye contrast directly when needed. |
| **Invisible solid level tiles** | A multi-tile prop (such as a tunnel arch) leaves one of its solid-collision tiles completely transparent. | Audit every solid prop tile in the baker for non-zero pixels and zero interior transparency holes. |
| **Noisy, unreadable title or stage** | Over-correcting for detail with high-contrast urban clutter behind logos and sprites. | Keep backgrounds calm, airy, and lower contrast (sky gradients, soft clouds, hazy distant hills) so foreground sprites and HUD pop cleanly. |

