# Specification 03: Chibiten Engine API and Layered Profiles

## 1. Overview

`github.com/danicat/chibiten` provides an Ebitengine-shaped Go game engine API designed so identical game source runs natively on desktop (via Ebitengine) and compiles via Chibiten into bare-metal Sega Mega Drive, Sega CD, and Sega 32X binaries.

Unlike general-purpose Ebitengine software rendering, `chibiten.Screen` exposes hardware-authentic VDP concepts (BGR333 palettes, 8x8 4bpp tiles, Plane A, Plane B, Window, scroll tables, and a 80-entry Sprite Attribute Table) so desktop builds behave deterministically like real hardware.

## 2. Core `Game` Lifecycle Interface

Every Chibiten game implements the Ebitengine-shaped `chibiten.Game` interface:

```go
package chibiten

type Game interface {
    Update() error
    Draw(screen *Screen)
    Layout(outsideWidth, outsideHeight int) (screenWidth, screenHeight int)
}

func RunGame(game Game) error
```

- `Layout(outsideWidth, outsideHeight int) (int, int)`: Returns logical resolution `(320, 224)` for H40 NTSC Mega Drive targets. Desktop Ebitengine scales this virtual framebuffer cleanly to the window size with crisp nearest-neighbor pixel scaling.
- `Update() error`: Advances deterministic game simulation at 60 Hz (one frame per NTSC VBlank). Returning a non-nil static error halts `RunGame`.
- `Draw(screen *Screen)`: Records tile updates, plane cell writes, palette changes, scroll offsets, Window clip bounds, and sprite entries for the current frame, concluding with (or implicitly triggering at frame end) `screen.Commit()`.
- On console targets, `chibiten check` devirtualizes `Game` statically into direct calls (`(*MyGame).Update`, `(*MyGame).Draw`, `(*MyGame).Layout`) with zero interface tables.

## 3. Explicit `Screen` API

`Screen` mirrors the Mega Drive VDP H40 (320x224) architecture directly while keeping all buffers statically sized inside 64 KB WRAM and 64 KB VRAM.

### 3.1 Colors and 9-Bit BGR333 Palettes
The VDP stores 4 palettes of 16 colors each in CRAM (64 total colors). Index `0` of every palette is transparent on Planes A, B, Window, and Sprites; the visible screen backdrop uses the color set by `SetBackdrop(pal, idx)` (VDP Reg 7).

```go
type PaletteID uint8 // 0..3
type Color uint16    // Packed BGR333: 0000 BBB0 GGG0 RRR0

func RGB333(r, g, b uint8) Color   // Channels clamped/masked to 0..7
func FromRGB8(r, g, b uint8) Color // Quantizes 8-bit RGB to 3-bit channels (val >> 5)

func (s *Screen) SetColor(pal PaletteID, idx uint8, c Color)
func (s *Screen) SetPalette(pal PaletteID, colors *[16]Color)
func (s *Screen) SetBackdrop(pal PaletteID, idx uint8)
```

### 3.2 Tile Loading (`8x8` 4bpp)
VRAM tiles occupy `0x0000-0xBFFF` (48 KB = 1,536 tiles at 32 bytes per tile). **Tile `0` is permanently blank (all zero nibbles)** for clean transparency and clearing.

```go
const MaxTiles = 1536

func (s *Screen) LoadTile(tileID uint16, pixels *[32]byte)
func (s *Screen) LoadTiles(startTileID uint16, packedBytes []byte)
```

- Attempting to overwrite `tileID == 0` or write past `tileID >= 1536` fails fast (panics on desktop simulator / traps in debug console builds).
- In Milestone 2, `chibiten bake` produces pre-packed 4bpp tile slices directly in `.rodata` so `LoadTiles` becomes a zero-conversion VDP DMA copy.

### 3.3 Scroll Planes, Window, and Scrolling
Plane A (`64x32` cells), Plane B (`64x32` cells), and Window (`64x32` cells) each hold `uint16` name-table cells matching the VDP hardware layout (`Priority | Palette | VFlip | HFlip | TileID`):

```go
type PlaneID uint8

const (
    PlaneA PlaneID = iota
    PlaneB
    PlaneWindow
)

type Cell uint16 // bit 15: Priority, 14..13: Palette, 12: VFlip, 11: HFlip, 10..0: TileID

func MakeCell(tileID uint16, pal PaletteID, hFlip, vFlip, highPriority bool) Cell

func (s *Screen) SetCell(plane PlaneID, x, y uint16, cell Cell)
func (s *Screen) FillPlane(plane PlaneID, cell Cell)
func (s *Screen) SetHScroll(plane PlaneID, px int16)
func (s *Screen) SetHScrollLine(plane PlaneID, line uint16, px int16)
func (s *Screen) SetVScroll(plane PlaneID, px int16)
func (s *Screen) SetVScrollColumn(plane PlaneID, col2Tiles uint16, px int16)
func (s *Screen) SetWindow(hCells uint8, rightSide bool, vCells uint8, bottomSide bool)
```

- `SetWindow` maps directly to VDP Reg 17 and Reg 18 (`hCells` in units of 2 tiles `0..20`, `vCells` in units of 1 tile `0..28`). Wherever Window is active, it replaces Plane A cleanly without sprite or Plane B interference (ideal for fixed HUDs).

### 3.4 Hardware Sprites (`80` Max, Strict `20`-Per-Scanline Limit)
```go
type SpriteSize uint8 // Encodes width (1..4 tiles) x height (1..4 tiles)

const (
    Sprite1x1 SpriteSize = 0x00
    Sprite2x2 SpriteSize = 0x05
    Sprite3x3 SpriteSize = 0x0A
    Sprite4x4 SpriteSize = 0x0F
    // All 16 hardware combinations 1x1 through 4x4 supported
)

func (s *Screen) ClearSprites()
func (s *Screen) AddSprite(x, y int16, size SpriteSize, baseCell Cell) bool
```

- `x` and `y` use logical screen coordinates (`0..319`, `0..223`), internally biased by the VDP `+128` hardware offset.
- Up to **80** sprites may be active in the SAT (`0xF000-0xF3FF`). `AddSprite` returns `false` once all 80 SAT slots are filled (zero silent reallocation).
- Hardware link fields (`next = index + 1`, last sprite `next = 0`) are generated automatically in submission order (first submitted = highest priority).

### 3.5 `Commit()`
```go
func (s *Screen) Commit()
```
- Flushes dirty palettes (CRAM), queued tile uploads (VRAM), dirty nametable runs, HScroll table, VSRAM, and SAT to the VDP during VBlank via `tinytamago` DMA staging buffers.
- Calling `Draw(screen)` automatically commits at frame end if `Commit()` was not yet invoked explicitly, while explicit `screen.Commit()` allows split-phase loads (such as scene transitions).

## 4. `Input` API

```go
type Button uint16

const (
    ButtonUp Button = 1 << iota
    ButtonDown
    ButtonLeft
    ButtonRight
    ButtonA
    ButtonB
    ButtonC
    ButtonStart
    ButtonX
    ButtonY
    ButtonZ
    ButtonMode
)

type PadState struct {
    Held        Button
    Prev        Button
    IsSixButton bool
    Connected   bool
}

func (p *PadState) Pressed(b Button) bool
func (p *PadState) JustPressed(b Button) bool
func (p *PadState) JustReleased(b Button) bool

func Pad(port uint8) *PadState // port 0 (Player 1) or port 1 (Player 2)
```

- On Mega Drive, `internal/hal` polls Port 1 and Port 2 once per VBlank using the 8-edge TH protocol (detecting 3-button vs 6-button pads cleanly).
- On desktop Ebitengine, keyboard and connected gamepads map deterministically to `Pad(0)` and `Pad(1)` (`IsSixButton` configurable via host flag/hotkey so both 3-button fallback and 6-button quick-switch paths are testable).

## 5. `Audio` API

`Audio` exposes tiered hardware audio while maintaining identical calls on desktop (via Ebitengine audio PCM synthesizer/mixer) and target hardware:

1. **Tier 1: SN76489 PSG (Available on all profiles)**:
   - `PlayPSGTone(channel uint8, divider uint16, attenuation uint8)` (`channel 0..2`, `attenuation 0..15` where `15` is silent)
   - `PlayPSGNoise(shiftRate uint8, white bool, attenuation uint8)`
   - `SilencePSG()`
2. **Tier 2: YM2612 FM + DAC + VGM Player (Available on all profiles)**:
   - `PlayVGM(bgm AssetID, loop bool)`
   - `PlayFMSFX(sfx AssetID, channel uint8)`
   - `PlayDACSample(pcm AssetID)` (uses YM2612 Channel 6 DAC on MD)
3. **Tier 3: Expansion Audio (Capability-gated)**:
   - `CDAudio` (`ProfileMCD`): Red Book CD-DA track playback (`PlayTrack`, `StopTrack`, `SetVolume`) and RF5C164 8-channel hardware PCM (`LoadPCMWave`, `PlayPCMChannel`).
   - `PWMAudio` (`ProfileM32X`): Stereo 2-channel 32X PWM stream submission.

## 6. `Save` API

Persistent save storage abstracts battery-backed cartridge SRAM (`ProfileMD`) and Sega CD Backup RAM (`ProfileMCD`) behind a common fixed-buffer interface:

```go
type SaveRAM interface {
    Capacity() uint32
    Read(offset uint32, dst []byte) error
    Write(offset uint32, src []byte) error
    Commit() error
}
```

- On `ProfileMD`: Unlocks `0xA130F1`, reads/writes odd-byte stride SRAM (`0x200001+`), and locks ROM mapping back cleanly.
- On `ProfileMCD`: Routes through Sega CD Backup RAM BIOS (`_BRMREAD` / `_BRMWRITE`).
- On Desktop: Persists atomically to a local `.srm` / `.brm` save file alongside the executable or working directory.

## 7. Desktop Ebitengine Host Simulation Rules

The desktop host (`github.com/danicat/chibiten/host_desktop.go`, build tag `desktop`) is a strict hardware simulator, not a permissive software canvas:

1. **Exact Resolution**: Internal offscreen framebuffer is strictly `320x224` (`H40` NTSC).
2. **BGR333 Color Quantization**: Every palette entry passes through `RGB333` truncation (`3 bits/channel`) and expands via `(c << 5) | (c << 2) | (c >> 1)` so desktop colors match real Mega Drive VDP output.
3. **Strict VRAM Budget & Tile 0 Rule**: Allocates an exact 64 KB simulated VRAM array (`[65536]byte`) with Tile `0` locked to zeros. Writing past tile `1535` panics immediately with a clear VRAM budget error.
4. **Scanline-Accurate Layer Compositing**: Evaluates scanlines `y = 0..223` in exact VDP priority order (`Backdrop -> Low Plane B -> Low Plane A/Window -> Low Sprite -> High Plane B -> High Plane A/Window -> High Sprite`), applying per-line `HScroll` and column `VScroll` offsets and Window rectangular clipping.
5. **Strict 20-Sprites-Per-Scanline and 320-Sprite-Pixel Cutoff**:
   - During scanline `y` evaluation, iterates sprites in link order (`0..79`).
   - Tracks `spritesOnLine` (max **20**) and `spritePixelsOnLine` (max **320** in H40).
   - Once either limit is reached for scanline `y`, all remaining sprites on scanline `y` are **dropped** (matching hardware sprite masking/dropout) and an internal `ScanlineOverflowCount` telemetry metric increments (optional `--debug-vdp` HUD indicator highlights overflow lines in red on desktop).
6. **Hardware Timing Fidelity**: Enforces `Update` and `Draw` separation and simulates `Commit()` snapshot transfer so mutating buffers mid-scanline behaves identically to hardware.

## 8. Layered `Profile` and Optional Capability Interfaces

Chibiten avoids lowest-common-denominator compromises and avoids fracturing into incompatible engines by using a **core Mega Drive baseline plus typed capability layering**:

### 8.1 Profiles
- `ProfileMD`: Base Sega Mega Drive. Provides `Screen`, `Input`, `Audio` (PSG + YM2612), and `SaveRAM` (Cartridge SRAM if configured).
- `ProfileMCD`: Mega Drive + Sega CD. Adds `CDStorage`, `CDAudio` (CD-DA + RF5C164 PCM), `ASIC` (Rotation/Scaling), and Backup RAM `SaveRAM`.
- `ProfileM32X`: Mega Drive + Sega 32X. Adds `OverlayFB` (dual 128 KB 8-bit/15-bit/RLE overlay framebuffers) and `PWMAudio`.

### 8.2 Optional Capability Interfaces
Games query capabilities through `chibiten.Context` (or top-level capability accessors):

```go
type CDStorage interface {
    ReadSector(lba uint32, dst []byte) error
    StreamReady(handle uint16) bool
}

type CDAudio interface {
    PlayTrack(track uint8, loop bool) error
    StopTrack()
    PlayPCM(channel uint8, sample AssetID, loop bool) error
}

type ASIC interface {
    RenderStampMap(params ASICParams, dstTileOffset uint16) error
}

type OverlayFB interface {
    SetMode(mode OverlayMode)
    SetPaletteColor(idx uint8, bgr555 uint16)
    Clear(val uint16)
    PlotRect(x, y, w, h int16, color uint16)
    Flip()
}

type PWMAudio interface {
    QueueStereoSamples(lrPairs []uint16) int
}
```

At compile time, `chibiten check` and closed-world devirtualization inspect capability queries (`ctx.OverlayFB()`, `ctx.CDAudio()`, etc.):
- When compiling for `ProfileMD`, unused expansion queries resolve to `(nil, false)` at compile time and dead code branches are stripped completely from the Mega Drive ROM!
- When compiling for `ProfileMCD` or `ProfileM32X`, queried capabilities bind statically to the active profile implementation.

### 8.3 Built-In Coprocessor Services vs Custom Go Coprocessor Packages
Chibiten separates two usage tiers for expansion CPUs:

1. **Built-In Coprocessor Services (Zero Custom Multi-CPU Code Required)**:
   - Games targeting `ProfileMCD` or `ProfileM32X` can remain single-core `main68k` Go gameplay packages and call `CDAudio`, `CDStorage`, `ASIC`, `OverlayFB`, or `PWMAudio` directly.
   - Chibiten links prebuilt minimal firmware services onto `sub68k` (CDC streaming, Backup RAM, RF5C164 mixing, ASIC driving) or `sh2_master` / `sh2_slave` (framebuffer blit/RLE/particle commands and PWM DMA feeding) driven automatically over Chibiten's built-in `Mailbox` RPC protocol.
2. **Optional Custom Go Coprocessor Packages (v2 `//chibiten:cpu`)**:
   - Games needing custom Sub-CPU AI/decompression or custom SH-2 3D software rasterizers supply functions/packages tagged `//chibiten:cpu sub68k`, `sh2_master`, or `sh2_slave`, spawned statically via `go` in `main()`, communicating via typed `make(chan T, N)` mailboxes.
   - Custom coprocessor workers coexist cleanly alongside built-in hardware drivers and run as real goroutines on desktop.
