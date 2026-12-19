---
name: chibiten
description: >
  Program 2D retro games in Strict Hardware Go with Chibiten for native desktop
  (Ebitengine) and bare-metal Sega Mega Drive / Genesis ROMs (MC68000 + Z80).
  Covers CLI workflows, Strict Hardware Go compiler rules, VDP/VRAM/DMA budgets,
  Tier-1 packages, headless testing, and BlastEm 60 FPS verification.
license: Apache-2.0
metadata:
  category: game-dev
  tags: "chibiten, megadrive, genesis, go, retro, 68000, vdp, ebitengine"
  author: Daniela Petruzalek (daniela@danicat.dev)
  version: "0.2.0"
---

# Chibiten: Programming Strict Hardware Go for Desktop and Sega Mega Drive

Use this skill when building, structuring, debugging, testing, or compiling games with `github.com/danicat/chibiten`.

Chibiten compiles a single Go codebase two ways:
1. **Desktop / WebAssembly**: Runs natively via Ebitengine with a faithful VDP + YM2612 + SN76489 simulator (`go run .` or `chibiten run .`).
2. **Bare-metal Sega Mega Drive ROM**: Compiles directly to MC68000 + Z80 machine code with zero C toolchain dependencies (`chibiten build -o game.md .`).

## Companion skills

| Skill | When to use it |
| :--- | :--- |
| **`chibiten-art`** | Designing characters, generating sprite sheets, quantizing RGB333 palettes, baking 4bpp tiles, parallax backdrops, and multi-sprite VBlank DMA streaming. |
| **`chibiten-sound`** | Composing YM2612 4-op FM + SN76489 PSG soundtracks, writing FM patches, stereo panning, LFO vibrato, pitch-swept SFX, and `.csb` Z80 sound banks. |
| **`chibiten-hw`** | Opt-in Tier-2 Mega Drive hardware escape hatches (`github.com/danicat/chibiten/hw/md` and `github.com/danicat/chibiten/hw/z80`). |
| **`chibiten-cd`** | Building Sega CD (Mega-CD) `.iso`/`.cue` games: Native Dual-CPU `segacd` (`SubApp`/`MainApp`, `Mode1M`/`Mode2M`, `MirroredCSBBytes`), `disc.Arena`, `asic.Viewport`, `audio/pcm`, CD-DA, `_BURAM`, and custom Sub-CPU Go code. |

---

## 1. CLI workflow

```bash
# Scaffold a new Strict Hardware Go project
chibiten init mygame && cd mygame

# Bake assets from a manifest JSON (optional -o FILE and -pkg PKG)
chibiten bake -o art_gen.go -pkg main manifest.json

# Verify Strict Hardware Go rules, WRAM/VRAM budgets, and top 68000 hotspots
chibiten check -profile -top 10 .

# Run natively on desktop (Ebitengine)
chibiten run .

# Compile a bare-metal Sega Mega Drive ROM (or pass -target segacd for Sega CD .iso + .cue)
chibiten build -o build/mygame.md .

# Verify headlessly in Genesis Plus GX (libretro) with scripted inputs and PNG captures
chibiten verify -frames 300 -shot 60,180,300 -out build/shots -input 120:start build/mygame.md

# Run the compiled ROM in BlastEm (if installed)
blastem build/mygame.md

# Author, check, live-play, and bake Mega Drive music & SFX
chibiten audio presets
chibiten audio check audio/stage1.cmml
chibiten audio live audio/stage1.cmml
chibiten audio bake -o audio/stage1.csb audio/stage1.cmml

# Diagnose toolchain and emulator environment
chibiten doctor
```

Always run `chibiten check -profile .` after code changes before claiming Mega Drive compatibility.

## 1b. Discovery-first rule (use Chibiten's real abstractions, never micro-patch workarounds)

Before writing custom low-level drivers, map builders, or scroll loops, inspect Chibiten's Tier-1 packages and `examples/`:
- **Levels, scrolling, and parallax (`tilemap`)**: Never allocate `[W*H]` tile/collision arrays in WRAM or build levels procedurally bit-by-bit inside `resetRun()`. Bake stage nametables and 4-bit collision nibbles into ROM `const` strings bound to `tilemap.Map` (column-major `HeightTiles: 32`) or `tilemap.ChunkMap`, store entity spawn tables in `//chibiten:rodata`, and drive incremental 8-row Plane A column streaming + declarative Plane B parallax with `tilemap.Scroller` (`Reset`, `StreamInitial`, `SetCamX`, `Sync`) and `tilemap.ParallaxConfig`.
- **Physics (`physics`)**: Resolve collisions directly against the ROM-backed map (`body.MoveAndCollide(&stageMap, physics.SubShift9, true)` or `physics.ResolveChunkMapBody`) instead of wrapping a RAM array in an indirect callback.
- **Scene direction (`scene`)**: Use `scene.Director` with CRAM fades (`FadeOut` / `Fader.StartIn`) to cleanly separate Title, Play, and Victory scenes and reset `tilemap.Scroller` inside `BeginBulkLoad` / `EndBulkLoad`.
- **Sound (`audio/csb`)**: Use `.cmml` + `github.com/danicat/chibiten/audio/csb` (Z80 multi-CPU sound bank) as the default for game music and SFX instead of hand-rolling a 68K step sequencer over raw `audio.FMNoteOn`. See `chibiten-sound` and `examples/chibitenshi/audio/`.
- **Extended color & HBlank gradients (`x/palette`, `x/directcolor`)**: Use `x/palette` for Shadow/Highlight (~183 shades) and CRAM-dot-free double-buffered HBlank sky gradients (see `examples/chibitenshi` and `examples/cdbios`), or `x/directcolor` for 512-color Sega CD `1M/1M` CRAM DMA. Both have zero cost when unused.
- **Fast headless `-race` tests (`HeadlessHost`)**: For long gameplay/progression tests that do not assert synthesized PCM or per-frame pixels, call `host.SetAudioSynthesis(false)` and `host.SetVideoRender(false)` (calling `host.VDP.RenderFrame()` only on frames where you inspect `FrameRGBA`).
- **Stop and audit architecture on slowdowns or WRAM bloat**: If a simple stage burns >10 KB of WRAM or drops frames during scrolling, do not keep micro-patching hot loops. Check whether you bypassed `tilemap.Scroller`, ROM-backed `tilemap.Map`, or `audio/csb`.

---

## 2. Sega Mega Drive hardware budgets

Respect these hard console limits from day one:

| Resource | Hardware Limit | Engineering Guidance |
| :--- | :--- | :--- |
| **Work RAM (WRAM)** | `64 KB` | Store read-only tables, tile banks, and music data in ROM (`string` constants or `//chibiten:rodata`). Avoid large stack locals. |
| **Video RAM (VRAM)** | `64 KB` (`2048` tiles; `1536` usable pattern slots after planes/SAT) | Keep tile `0` locked blank. Stream large sprite animations into fixed VRAM slots via `scr.QueueTileDMA`. |
| **Color RAM (CRAM)** | `4` palettes x `16` colors | 9-bit RGB333 (`0..7` per channel). Index `0` in every palette is transparent. |
| **Sprites (SAT)** | `80` sprites max (`20` per scanline, `320 px` sprite pixels/line) | Call `scr.ClearSprites()` once per frame and emit active sprites with `scr.AddSprite(...)`. |
| **NTSC VBlank DMA** | `~7.2 KB` per frame (`~225` tiles/frame) | Use `scr.BeginBulkLoad()` / `scr.EndBulkLoad()` on scene loads, and `scr.QueueTileDMA(...)` for per-frame animation updates. |
| **Display Resolution** | `320x224` (H40) or `256x224` (H32) | Default to `chibiten.Mode320x224` with `chibiten.PlaneSize64x32`. |

---

## 3. Strict Hardware Go rules and 68K compiler gotchas

Chibiten compiles Go to bare-metal MC68000 with **zero garbage collector and zero heap allocation**. Follow these rules strictly:

1. **No heap allocations**: Never call `make`, `append`, `new`, or use `map` in game code. Use fixed-size `[N]T` arrays in package-level globals or bounded structs.
2. **No floating-point math in gameplay**: Use `github.com/danicat/chibiten/fixed` (`Q16_16` / `Q8_8`) or integer subpixels (`x << 4`) instead of `float32`/`float64`.
3. **ROM-resident data and separate runtime helpers**: Store baked tile banks, maps, strings, DMA offset tables, and music sequences as `string` constants or `//chibiten:rodata` variables so they stay in ROM instead of burning `64 KB` WRAM. Keep runtime draw functions in hand-written files (for example, `art_draw.go`) separate from baker-generated ROM data files, and index animation frames through `//chibiten:rodata` byte-offset tables rather than `frameIdx * frameBytes` to avoid 68000 `MULU.W` instructions and keep `.data` WRAM near zero.
4. **No goroutines or closures in the frame loop**: Never spawn goroutines or capture closures inside `Update`, `Draw`, or `Step`.
5. **Pass package-level functions, never method values, as callbacks**: On the 68K backend, passing a bound method value (such as `g.tileAttr`) to a higher-order helper like `physics.ResolveChunkBody` can hang on hardware. Always pass a plain package-level function (`tileAttr`) instead.
6. **Keep frame-loop state flat and deterministic**: Avoid reflection, `fmt`, `strings`, or dynamic interfaces in runtime code. Go's integer `min` and `max` builtins (`int8`/`uint8`/`int16`/`uint16`/`int32`/`uint32`) lower natively on 68K and are safe in hot loops.
7. **Design for zero cross-call inlining on 68000**: The 68K compiler does not inline across function calls. Pre-cull off-screen or inactive sprites and enemies *before* calling per-entity helpers with large argument lists, and defer spatial cache rebuilds off `streamed == true` tile-column streaming frames so column writes and entity scans never stack on the same frame.
8. **Maintain VDP and deferred-DMA invariants**:
   - When sprite DMA is staggered across even/odd frames or deferred during column streaming, emit hardware SAT dimensions from the **currently resident VRAM cache key** (such as `lastHeroKey`), not the logical gameplay form, so form swaps never render mismatched tiles for a frame.
   - Cap wide horizontal sprite strips (beams, waves, laser bars) well below the VDP's `20` sprites / `320 px` per-scanline ceiling.
   - Any menu that expands `scr.DockWindowTop(...)` (such as a Pause menu) must explicitly restore the HUD row height on *every* exit path, including stage restarts.

---

## 4. Core architecture and Tier-1 API cheat sheet

Default to Tier-1 portable packages. Only drop to Tier-2 (`hw/md`, `hw/mcd`, `hw/z80`) when direct register, Gate Array, or custom Z80 control is explicitly required.

### Core (`github.com/danicat/chibiten`)
- Implement `Game` (`Update() error`, `Draw(*Screen)`, `Layout(w, h int) (int, int)`) or `FrameGame` (`Step(*Screen) error`, `Layout`).
- **Display & Palettes**:
  - `scr.ConfigureMode(chibiten.Mode320x224, chibiten.PlaneSize64x32)`
  - `scr.SetPaletteColor(pal, idx, r3, g3, b3)` (RGB333 values `0..7`)
  - `scr.SetBackdrop(pal, idx)`
- **Tiles & Planes**:
  - `scr.BeginBulkLoad()` / `scr.EndBulkLoad()` during scene setup or transitions.
  - `scr.LoadTile(slot, tileBytes)` or `scr.LoadTileString(slot, romStr, byteOff)` for static VRAM tiles.
  - `scr.SetTile(plane, col, row, attr)` where `plane` is `PlaneA`, `PlaneB`, or `PlaneWindow`, and `attr` packs tile index, palette (`0..3`), `HFlip`, `VFlip`, and priority.
  - `scr.DockWindowTop(rows)` to lock a non-scrolling HUD strip (use 3 rows for clean top margin and bottom border).
- **Scrolling & Parallax**:
  - `scr.SetScroll(plane, x, y)`
  - `scr.SetHScrollStripRange(plane, startRow, endRow, scrollX)` for multi-band daytime sky/cloud/hill/water parallax without needing custom HBlank ISRs.
- **Sprites & Dynamic VBlank DMA**:
  - `scr.ClearSprites()` at the start of `Draw`.
  - `scr.AddSprite(x, y, sizeW, sizeH, attr)` where `sizeW`/`sizeH` are `1..4` tiles (`8..32 px`). Assemble larger characters (e.g., `56x56` or `40x32`) from 2 to 4 adjacent hardware sprites.
  - `scr.QueueTileDMA(dstTile, romString, byteOff, tileCount)` to stream the active animation frame (or animated water frame) into reserved VRAM slots during VBlank. Track the last uploaded frame per actor and only queue DMA when the frame actually changes.

### Gameplay Packages
- **Input (`github.com/danicat/chibiten/input`)**: `IsHeld(0, input.BtnRight)`, `JustPressed(0, input.BtnA)`, `JustReleased(0, input.BtnB)`. Supports 3-button and 6-button Mega Drive pads (`BtnA`, `BtnB`, `BtnC`, `BtnStart`, `BtnUp/Down/Left/Right`).
- **Physics (`github.com/danicat/chibiten/physics`)**: `Body`, `Box`, `ResolveChunkBody`, `ResolveChunkMapBody`, `OverlapAABB`, slopes, conveyors, and one-way platforms. Always pass a package-level `func(col, row int) physics.TileAttr` callback.
- **Scenes (`github.com/danicat/chibiten/scene`)**: `Director`, `State`, CRAM `FadeIn` / `FadeOut`, and `Wipe` transitions across title, play, pause, and victory modes.
- **Actors (`github.com/danicat/chibiten/actor`)**: Fixed-capacity entity pools (`Pool`) and 2D spawners with zero heap allocation.
- **Sprites & Tilemaps (`chibiten/sprite`, `chibiten/tilemap`)**: Metasprites, animation clips, scrolling planes, and chunked `32x24` maps.
- **UI (`chibiten/ui`)**: Bitmap fonts, HUD bars, 9-slice boxes, and dialog text boxes.
- **Fixed-Point Math (`chibiten/fixed`)**: `Q16_16`, `Q8_8`, and integer sine/cosine lookup tables.
- **SaveRAM (`chibiten/sram`)**: `SlotStore` for checksummed, versioned battery-backed saves. When `BackupBase != 0`, `Load` automatically recovers from the backup slot on primary corruption and self-heals the primary slot.
- **Compression (`chibiten/compress`)**: Zero-heap `ZX0UnpackString` (LZ77) and `UFTCUnpackString` (4x4 block random access) ROM decompression intrinsics.
- **Target Capabilities (`chibiten/target`)**: Compile-time console capability flags (`HasCDDA`, `HasDisc`, `HasPCM`, `HasASIC`, `HasBackupRAM`, `IsSegaCD`, `Unrestricted`).
- **Sega CD Portable Packages (`chibiten/segacd`, `chibiten/disc`, `chibiten/asic`, `chibiten/audio/pcm`, `chibiten/audio/z80sram`)**: Native Dual-CPU `SubApp`/`MainApp` runtime (default `Mode1M`, opt-in `Mode2M`, `MirroredCSBBytes`), zero-WRAM ISO-9660 streaming (`disc.Arena`, `disc.Cache`), hardware Graphics ASIC `asic.Viewport`, 8-channel stereo RF5C164 PCM (`audio/pcm`), and self-contained Z80 SRAM FM/PSG banks (`audio/z80sram`). See `chibiten-cd` for full details.
- **Experimental Opt-In Extensions (`chibiten/x/palette`, `chibiten/x/directcolor`)**: Shadow/Highlight mode (~183 shades), CRAM-dot-free HBlank raster palette splits, and 512-color Direct Color CRAM DMA (including zero-WRAM Word RAM 1M/1M surfaces).

---

## 5. Testing and 60 FPS ROM verification

Verify every game on both desktop and real emulated Mega Drive hardware:

1. **Deterministic headless tests**: Drive the game with `chibiten.NewHeadlessHost(&game)` and `host.Step(p0, p1)` to test gameplay loops, pause, state transitions, and screenshot captures under `go test -v -race`. Assert `host.VDP.ScanlineOverflowCount == 0` during sprite-heavy combat/beams and `host.VDP.WinYCells` on Pause/HUD window transitions.
2. **Static compliance and hotspot check**: Run `chibiten check -profile -top 10 .` to verify Strict Hardware Go rules, estimate WRAM/PRG-RAM/stack/ROM `.rodata`, and inspect the top `N` 68000 `.text` functions (instruction counts, `Mul/Div`, calls, loops, stack) and `.rodata` symbols.
3. **Headless Genesis Plus GX verification (`chibiten verify`)**: Run `chibiten verify -frames 300 -shot 60,180,300 -out build/shots -input 120:start build/mygame.md` (or `.cue` for Sega CD) to verify video output, unique colors, audio RMS, and scripted joypad progression headlessly.
4. **ROM build & real gameplay BlastEm 60 FPS verification**: Compile with `chibiten build` and test in BlastEm under **real gameplay stress** (as in `examples/chibitenshi/blastem_test.go`): use `mdtest.StartBlastEm` (which isolates `XDG_DATA_HOME`, enforces packet timeouts, returns `mdtest.ErrBlastEmNotFound`, and cleanly kills hung emulators) and `BuildResult.GlobalFieldOffset` (supports nested struct paths such as `"boss.active"`). Inject real controller inputs (Start, continuous scrolling, jumping, transforming, active boss DMA stress, Z80 music + SFX), assert actual gameplay progress (`camX`, collectibles, active actors), and inspect VDP `VCounter` (`0xC00008`) to verify VBlank headroom. Never treat a stationary title-screen-only FPS check as proof that gameplay runs smoothly.

---

## 6. Reference examples in this repository

- [`examples/aethervanguard`](https://github.com/danicat/chibiten/tree/main/examples/aethervanguard): Native Dual-CPU 1M/1M Sega CD space shooter (`segacd.SubApp`/`MainApp`, `Mode1M`, `MirroredCSBBytes`, `disc.Cache`, `audio/pcm` RF5C164 SFX, `asic.Viewport`, Z80 `.csb`, `_BURAM`).
- [`examples/cddemo`](https://github.com/danicat/chibiten/tree/main/examples/cddemo): Single-CPU Tier-1 Sega CD showcase (`disc`, Red Book CD-DA, `sram` Backup RAM, parallax starfield).
- [`examples/cdbios`](https://github.com/danicat/chibiten/tree/main/examples/cdbios): Clean-room Universal Sega CD BIOS UI (`x/palette`, `x/directcolor`, `audio/z80sram`, `<= 63.5 KB` Main-CPU ROM).
- [`examples/chibitenshi`](https://github.com/danicat/chibiten/tree/main/examples/chibitenshi): Showcase 5-stage platformer with 3 bosses, 4 upgrades, `64x64` / `56x48` 6-to-8 frame `QueueTileDMA` streaming, ROM-backed `tilemap.Map` + `Scroller`, animated water, per-row parallax, 3-row Window HUD / 11-row Pause Menu, `scene.Director` CRAM fades, self-healing `sram.SlotStore`, and a multi-track 10-channel Z80 `.cmml`/`.csb` soundtrack.
- [`examples/starblade`](https://github.com/danicat/chibiten/tree/main/examples/starblade): Horizontal arcade shoot-'em-up (3-layer parallax, `actor.Pool`, `fixed`, `audio`, `sram`).
- [`examples/relicrun`](https://github.com/danicat/chibiten/tree/main/examples/relicrun): Side-scrolling action-platformer (`tilemap`, `physics` slopes & one-way platforms, `ui`, `sprite`, `scene`).
- [`examples/ebiten_starter`](https://github.com/danicat/chibiten/tree/main/examples/ebiten_starter): Standard `github.com/hajimehoshi/ebiten/v2` compatibility starter that compiles to a Mega Drive ROM.
- [`examples/recipes/`](https://github.com/danicat/chibiten/tree/main/examples/recipes): Minimal single-feature recipes (`parallax`, `sprite_hud`, `sram_save`, `audio_sfx`).
