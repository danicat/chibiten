---
name: chibiten-cd
description: >
  Program Sega CD (Mega-CD) games in Strict Hardware Go with Chibiten. Covers
  dual-68000 + Z80 memory budgets, WRAM-resident 1M/1M double-buffered vs 2M
  Word RAM layouts, disc.Arena zero-WRAM asset streaming, real-hardware traps
  (single CD laser, Word RAM VDP DMA shift, Z80 BUSREQ, RF5C164 PCM, ASIC
  column-major output), custom Sub-CPU Go code, 3-axis build tags, honest
  desktop parity, and the Sega CD CLI workflow.
license: Apache-2.0
metadata:
  category: game-dev
  tags: "chibiten, segacd, megacd, megadrive, genesis, go, retro, 68000, rf5c164, asic"
  author: Daniela Petruzalek (daniela@danicat.dev)
  version: "0.2.3"
---

# Chibiten: Programming Sega CD (Mega-CD) in Strict Hardware Go

Use this skill when building, optimizing, or debugging Sega CD (Mega-CD) games with `github.com/danicat/chibiten`.

Chibiten builds bootable Mode 1 ISO-9660 disc images (`.iso`) and companion CUE sheets (`.cue`) in pure Go with zero C toolchains and no `mkisofs`/`xorriso`. The same Tier-1 Go codebase runs on Desktop/WASM (honest hardware limits by default) and on real Sega CD hardware.

---

## 1. CLI workflow and optional `chibiten.toml`

```bash
# Check Strict Hardware Go rules, WRAM/PRG-RAM budgets, and top 68000 hotspots
chibiten check -target segacd -profile -top 10 .

# Build a Native Dual-CPU Sega CD .iso + .cue (configured via chibiten.toml or flags)
chibiten build \
  -target segacd \
  -cd-mode dual-cpu \
  -cd-word-ram 1m \
  -cd-main ./view/cmd \
  -cd-sub ./sim/cmd \
  -region us \
  -cd-dir data \
  -o build/mygame.iso \
  .

# Build a single-CPU Sega CD .iso + .cue (WRAM-resident 1M/1M layout)
chibiten build \
  -target segacd \
  -cd-layout=wram \
  -region us \
  -cd-dir assets/disc \
  -cd-audio audio/stage1.wav,audio/boss.wav \
  -cd-bios /path/to/us_scd2_9306.bin \
  -o build/mygame.iso \
  .

# Verify headlessly in Genesis Plus GX (libretro) with scripted inputs and PNG captures
chibiten verify -frames 300 -shot 60,180,300 -out build/shots -input 120:start build/mygame.cue

# Build and launch in the detected emulator (ares recommended on macOS/arm64; BlastEm -D can hang on arm64 Sega CD)
chibiten run -target segacd .

# Generate a 128 KB clean-room Universal Sega CD BIOS (default x/palette intro, -directcolor 512-color intro, or -minimal)
chibiten bios build -o build/chibiten_cd_bios.bin
chibiten bios build -directcolor -o build/chibiten_cd_bios_dc.bin
chibiten bios build -minimal -o build/chibiten_cd_bios_min.bin

# Run in BlastEm with auto-configured Universal BIOS (-cd-bios universal auto-configures BlastEm only)
chibiten run -target segacd -cd-bios universal .

# Run desktop build without console caps (opt-in PC/Steam release mode)
CHIBITEN_UNRESTRICTED=1 chibiten run .
```

### Universal BIOS and emulators

- `chibiten bios` builds the 128 KB clean-room Universal BIOS with the Chibiten BIOS UI (run from the `chibiten` repo). Pass `-minimal` to emit the headless bootloader without the UI.
- `-cd-bios universal` on `chibiten run` auto-configures **BlastEm only**. For `ares` or other emulators, generate the BIOS with `chibiten bios` and point the emulator at the generated file directly.
- On macOS/arm64, **`ares` is recommended** for Sega CD testing because BlastEm `-D` can hang on arm64 Sega CD titles.

### CD-DA audio staging (`-cd-audio`)

- `chibiten build` strictly requires **44.1 kHz, 16-bit little-endian stereo PCM `.wav`** files for `-cd-audio` (or `audio_tracks` in `chibiten.toml`).
- The builder strips the RIFF header, pads each track to 2352-byte Red Book frames, and emits companion `.bin` audio tracks referenced by the generated `.cue` sheet.

### Optional `chibiten.toml`

Place a `chibiten.toml` at the project root to avoid repeating disc flags on every `check`, `build`, or `run`. Top-level keys (`title`, `target`, `region`) live outside `[segacd]`:

```toml
title = "MY SEGA CD GAME"
target = "segacd"
region = "us"                # "us", "eu", or "jp" (top-level key)

[segacd]
mode = "dual-cpu"            # "dual-cpu" or "single-cpu" (default)
word_ram = "1m"              # Dual-CPU Word RAM: "1m" (default) or "2m"
main_package = "./view/cmd"  # Dual-CPU Main-68K Go package
sub_package = "./sim/cmd"    # Dual-CPU Sub-68K Go package (or single-CPU custom SP)
data_dir = "assets/disc"     # files packed into the ISO-9660 root directory (8.3 uppercase)
audio_tracks = ["audio/stage1.wav", "audio/boss.wav"]
```

For single-CPU Sega CD builds, omit `mode`/`word_ram`/`main_package` and set `layout = "wram"` or `layout = "2m"` under `[segacd]`. Explicit CLI flags override `chibiten.toml`.

---

## 2. Dual-68000 + Z80 hardware budgets and memory map

The Sega CD pairs the Mega Drive Main 68000 (`7.67 MHz`) and Z80 (`3.58 MHz`) with a Sub 68000 (`12.5 MHz`), shared Word RAM, Sub PRG-RAM, an 8-channel RF5C164 PCM chip, a rotation/scaling Graphics ASIC, internal Backup RAM, and a 1x CD-ROM drive.

| Resource | Hardware Limit | Address / Notes |
| :--- | :--- | :--- |
| **Main 68K WRAM** | `64 KB` (`~63 KB` usable) | `$FF0004-$FFFBFF`. `$FFFD00-$FFFFFF` (768 B) is preserved for the Sega CD BIOS interrupt jump table. |
| **Word RAM (2M mode)** | `256 KB` | Main `$200000-$23FFFF` or Sub `$080000-$0BFFFF`. Single owner at a time via `DMNA`/`RET`. |
| **Word RAM (1M/1M mode)** | `2 x 128 KB` banks | Main `$200000-$21FFFF`, Sub `$0C0000-$0DFFFF`. Both CPUs work concurrently and swap banks on frame boundaries. |
| **Sub 68K PRG-RAM** | `512 KB` (`488 KB` usable) | `$006000-$07FFFF` for System Program (`SP`) and Sub-CPU data. `$000000-$005FFF` (24 KB) is Sub BIOS work RAM. |
| **RF5C164 Wave RAM** | `64 KB` | 8-channel `32.552 kHz` PCM. 16 x `4 KB` odd-byte banks at Sub `$FF2000-$FF3FFF`. |
| **Backup RAM (`_BURAM`)** | `8 KB` | Internal battery-backed save memory accessed by Sub-CPU `_BURAM` (`sram` package). |
| **1x CD-ROM Drive** | `150 KB/s` (`75` sectors/s) | 2048-byte Mode 1 sectors, ISO-9660 Level 1 root directory (8.3 names), ~100-500 ms seek. |
| **VDP / VRAM / CRAM / Z80** | Same as Mega Drive | `64 KB` VRAM, `4x16` CRAM, `80` sprites, `~7.2 KB` NTSC VBlank DMA, `8 KB` Z80 RAM (YM2612 + PSG). |

---

## 3. Execution models (`-cd-mode` and `-cd-layout`)

Pick the architecture that matches your CPU workload and memory budget:

### Native Dual-CPU (`github.com/danicat/chibiten/segacd`, `-cd-mode=dual-cpu`)
The recommended architecture for full Sega CD games, splitting work across both 68000s (~20 MHz combined):
- **`./shared`**: Defines a flat, value-only `FrameState` struct passed across Word RAM.
- **`./sim` (`segacd.SubApp[F]`)**: Runs on the 12.5 MHz Sub-68K in 512 KB PRG-RAM (gameplay simulation, AI, physics, `disc.Cache`, direct `audio/pcm` RF5C164 SFX, `asic.Viewport`, and `_BURAM` saves).
- **`./view` (`segacd.MainApp[F]`)**: Runs on the 7.67 MHz Main-68K in 64 KB WRAM (60 FPS VDP rendering, HBlank, pad polling, and Z80 `.csb` audio cues).
- **Word RAM modes**: Defaults to pipelined **`segacd.Mode1M`** (two 128 KB banks swapped atomically each frame, +1 frame latency, lockstep-free parallelism). Opt into **`segacd.Mode2M`** (contiguous 256 KB Word RAM) or dynamic on-demand `1M -> 2M -> 1M` switching via `SubContext.RequestMode2M` / `RequestMode1M` for Graphics ASIC scenes.
- **Z80 audio with `MirroredCSBBytes`**: Set `MemoryPlan.MirroredCSBBytes` to mirror identical `.csb` bank bytes at the top of both 1M Word RAM banks so Z80 FM/PSG playback stays glitch-free across VBlank bank flips with zero `BUSREQ` stalls.
- See `examples/aethervanguard` for a complete Dual-CPU 1M/1M reference game.

### Single-CPU WRAM-resident + 1M/1M Word RAM (`-cd-layout=wram`)
High-performance single-CPU path when Main-CPU code and data fit in Main WRAM:
- Main-CPU `.text`, `.rodata`, `.data`, `.bss`, and stack link into Main WRAM (`$FF0080-$FFFBFF`, ~63 KB ceiling).
- All `256 KB` of Word RAM stay free for `1M/1M` double-buffered banks (`mcd.SetWordRAM1M`, `mcd.SwapWordRAM1M`, `mcd.WordRAM1MCellImageAddr`) or a large `disc.Arena`.
- Sub-CPU can stream CD sectors or render ASIC frames into its 128 KB bank while Main-CPU runs at 60 FPS with uninterrupted VBlank and HBlank.
- Keep art, maps, and audio off Main `.rodata` and load them per stage from disc via `disc.Arena` and `mcd.LoadPCMFromDisc`.

### Single-CPU 2M Word RAM `MAIN.BIN` (`-cd-layout=2m`)
Fallback when a single-CPU Main binary exceeds the ~63 KB WRAM budget.
- `MAIN.BIN` links at `$200000` in 2M Word RAM. `disc.DefaultStageArenaCapacity` is **32 KB** (`0x08000`: `$20000..$27FFF` offset, `$220000..$227FFF` on Main-CPU). That leaves `$28000..$2FFFF` (32 KB) for `asic.Viewport`, `$30000..$37FFF` (32 KB) for `disc.Prefetcher` stage packs, `$38000..$3DFFF` (24 KB) for persistent music banks, and the top **8 KB** (`$3E000..$3FFFF` / `$23E000..$23FFFF`) for `_BURAM` and single-sector `disc.ReadFile` staging (`$23F800`, 2 KB).
- Handing Word RAM to Sub-CPU unmaps Main-CPU `.text`, so `SendIPCWithWordRAM` executes out of a WRAM trampoline that masks interrupts (`SR=$0700`) and holds Z80 `BUSREQ` until Sub-CPU returns Word RAM.
- Restrict disc reads, Backup RAM commits, and ASIC renders to scene transitions or loading screens so gameplay never stalls.

### Future: Mode 1 (Cart + CD)
Cartridge ROM at `$000000` paired with Sega CD hardware will give full cartridge ROM space alongside uncontended 256 KB Word RAM. Not yet implemented.

---

## 4. Portable Sega CD packages

- **`segacd`**: Native Dual-CPU runtime (`SubApp`, `MainApp`, `MemoryPlan`, `Mode1M`, `Mode2M`, `MirroredCSBBytes`) with identical Desktop/Headless parity.
- **`disc`**: Zero-WRAM ISO-9660 streaming via `disc.Arena` (`Load`, `Reset`, `Used`, `Capacity`, `Epoch`), `disc.ReadFile` / `disc.FileSize`, `disc.Cache` (Sub-CPU PRG-RAM cache), and `disc.Prefetcher`. Filenames must follow ISO-9660 Level 1 root rules (uppercase 8.3, no subdirectories), enforced on Desktop by default.
- **`asic`**: Portable `asic.Viewport` for Sega CD Graphics ASIC rotation, scaling, and Mode-7 perspective with a matching Desktop/WASM software rasterizer.
- **`audio/pcm`**: Tier-1 8-channel stereo RF5C164 PCM SFX bank (`CPCM` v1 format, 256-byte page-aligned sign-magnitude waveforms with `0xFF` stop pads).
- **`audio/z80sram`**: Self-contained Z80 SRAM-resident FM/PSG music driver (`Z8SR` bank format) that runs inside Z80 RAM without reading Word RAM or cartridge ROM.
- **`target`**: Compile-time console capability flags (`HasCDDA`, `HasDisc`, `HasPCM`, `HasASIC`, `HasBackupRAM`, `IsSegaCD`, `Unrestricted`).
- **`hw/mcd`**: Tier-2 opt-in Sega CD Gate Array, Word RAM, COMM IPC, RF5C164 PCM, and Graphics ASIC escape hatch.
- **`x/palette` & `x/directcolor`**: Experimental opt-in VDP extensions for Shadow/Highlight (~183 shades), CRAM-dot-free HBlank raster palette splits, and 512-color Direct Color CRAM DMA (including zero-WRAM Word RAM 1M/1M surfaces).

### Zero-WRAM asset streaming (`disc.Arena` and `disc.ReadFile`)

Never copy whole tile banks, maps, or sprite sheets into Main WRAM (`64 KB`). Stream them into Word RAM with `disc.Arena`:

- **`disc.Arena`**:
  - `Load(name string) (string, error)`: reads an ISO-9660 file into the Word RAM Stage Arena and returns an immutable `string` view backed by `reg.MakeString(addr, len)`. Uses **0 bytes of Main WRAM**.
  - Pass the returned `string` directly to `tilemap.Map`, `sprite.Sheet`, `scr.LoadTileString`, or `scr.QueueTileDMA`.
  - `Reset()`: reclaims the arena at scene transitions. On Desktop, epoch tracking catches any stale slice/string read after `Reset()` immediately.
  - `Used() uint32` and `Capacity() uint32`: inspect arena headroom during development.
- **`disc.ReadFile` / `disc.FileSize`**:
  - Use for small structured data that must live in a WRAM buffer.

### Reference Sega CD examples

- [`examples/aethervanguard`](https://github.com/danicat/chibiten/tree/main/examples/aethervanguard): Native Dual-CPU 1M/1M space shooter (`segacd.SubApp`/`MainApp`, `disc.Cache`, `audio/pcm`, `asic.Viewport`, Z80 `.csb` music, `_BURAM`).
- [`examples/cddemo`](https://github.com/danicat/chibiten/tree/main/examples/cddemo): Single-CPU Tier-1 Sega CD showcase (`disc`, Red Book CD-DA, `sram` Backup RAM, parallax starfield).
- [`examples/cdbios`](https://github.com/danicat/chibiten/tree/main/examples/cdbios): Clean-room Universal Sega CD BIOS UI in Strict Hardware Go (`x/palette`, `x/directcolor`, `audio/z80sram`).

---

## 5. Real-hardware rules and traps

1. **Single CD laser**: One optical pickup serves both ISO-9660 data and Red Book CD-DA audio. Calling `disc.FileSize`, `disc.ReadFile`, or `disc.Arena.Load` stops active CD-DA playback immediately and updates `audio.GetTrackState()` to `TrackStopped` (mirrored on Desktop by default).
   - **Rule**: Load all stage tiles, maps, and RF5C164 PCM banks first, then call `audio.PlayTrack(track, loop)`. Before loading the next stage, fade out with `audio.FadeTrack(level, rate)`.
2. **Word RAM VDP DMA 1-word pipeline shift**: On real Sega CD hardware, VDP DMA sourced from Word RAM (`$200000-$23FFFF`) shifts data by 1 word due to the Gate Array pipeline.
   - Under `chibiten_scd`, Chibiten's VDP HAL (`internal/hal/md`) compensates automatically (DMA from `srcAddr+2`, manual write of the first word, preserving 128 KB bank splits at `$220000`) with zero overhead on plain Mega Drive builds.
   - **Rule**: Always transfer Word RAM assets through `Screen` or `hw/md` DMA helpers; never poke raw VDP DMA registers with a Word RAM source unless you apply the 1-word fixup yourself.
3. **Z80 CSB `BUSREQ` safety**: In `-cd-layout=2m`, handing Word RAM to Sub-CPU unmaps `$200000-$23FFFF`. Chibiten's WRAM trampoline asserts Z80 `BUSREQ` (`$A11100`) before setting `DMNA=1` and releases it after `RET=1`, preventing Z80 `.csb` drivers from reading unmapped Word RAM.
   - **Rule**: For sound effects that must fire during heavy Word RAM swaps, use RF5C164 PCM or switch to `-cd-layout=wram`.
4. **RF5C164 PCM hardware quirks**:
   - **Sign-magnitude 8-bit PCM**: Bit 7 is sign (`1` positive, `0` negative) and bits `6..0` are magnitude (`0x00..0x7F`). Standard signed or unsigned 8-bit PCM plays distorted unless converted.
   - **`0xFF` loop/end sentinel**: Reading `0xFF` jumps the channel to its `LoopAddr` (`LS`). Clamp sample payloads (`0xFF -> 0xFE`) and end one-shot sounds with `0xFF` pointing into a silent loop pad.
   - **Odd-byte 4 KB banks**: Wave RAM (`64 KB`) is mapped as 16 x `4 KB` banks at Sub `$FF2000-$FF3FFF` using odd-byte addresses (stride 2, byte writes only). Channel start addresses (`ST`) are 256-byte page aligned.
   - **Direct disc streaming**: Prefer `mcd.LoadPCMFromDisc` (`CmdPCMLoadDisc = 0x0043`) to stream PCM samples directly from ISO -> Sub-CPU -> RF5C164 Wave RAM without touching Main Word RAM.
5. **Graphics ASIC column-major Dot-to-Cell output**:
   - The ASIC writes rendered pixels into Word RAM in VDP **column-major** 8x8 tile cell order (vertical strips of tiles), not row-major scanline order.
   - Set `VCell` to the output height in tiles and build your VDP nametable in matching column-major order so each ASIC render DMAs cleanly to VRAM. In 1M/1M mode, locate the output bank with `mcd.WordRAM1MCellImageAddr`.
6. **Sub-CPU ISR and Gate Array concurrency**:
   - **Mask interrupts (`SR=$0700`) around shared CDD/CDC state**: On Sub-CPU, Level 5 CDC interrupts preempt Level 4 CDD interrupts. Mask interrupts (`SR=$0700`) whenever updating shared CDD/CDC state or patching `$005F34`.
   - **Clear `DMNA` (bit 1) on Main-CPU `$A12003` RMW**: When doing read-modify-write updates to `$A12003` (such as `mcd.SetPRGBank`), clear bit 1 (`DMNA`) before writing back so you do not trigger an unintended Word RAM handoff.
   - **`mcd.SubReturnWordRAM()` mode behavior**: In `1M/1M` mode, `SubReturnWordRAM()` toggles `RET` to swap banks; in `2M` mode, it sets `RET=1` to hand Word RAM back to Main-CPU.
7. **Backup RAM (`_BURAM`) save names and capacity**:
   - Save names are exact **11-byte keys**. Preserve raw `0x00` padding bytes and never normalize them to spaces (`0x20`), or `_BURAM` lookups will miss existing saves.
   - Internal Backup RAM holds **10 directory slots** and **125 usable 64-byte blocks**.

---

## 6. Custom Sub-CPU Go code, 3-axis build tags, and `target.Has*`

### Custom Sub-CPU packages (`-cd-sub` and `-cd-sub-raw`)
- **Extend by default (`-cd-sub ./subpkg`)**: Keeps Chibiten's built-in SP IPC dispatcher alive (`disc`, `audio` CD-DA + fader, `sram`, RF5C164 PCM, Graphics ASIC). Routes custom command IDs (`0x8000+`) to `main.HandleCommand` and idle ticks to `main.Tick`. Both hooks must use the exact `func()` signature (`func HandleCommand()`, `func Tick()`). Use this unless you need to replace the OS layer.
- **Bare-metal takeover (`-cd-sub ./subpkg -cd-sub-raw`)**: `-cd-sub-raw` is a boolean flag combined with `-cd-sub ./subpkg` (not `-cd-sub-raw ./subpkg`). Compiles your Go `package main` as the entire `$006000` System Program, leaving you in direct control of the Gate Array `COMM` loop, `_CDBIOS`, `_BURAM`, and RF5C164.

### 3-axis build tags
Chibiten passes orthogonal 3-axis build tags so shared packages never mix host and coprocessor code:

| Axis | Tags | Meaning |
| :--- | :--- | :--- |
| **Environment** | `chibiten_console` | Set on all bare-metal console builds. Gate Desktop/WASM code with `!chibiten_console`. |
| **Target** | `chibiten_target_md`, `chibiten_target_scd` | Active console platform (legacy aliases `chibiten_md`, `chibiten_scd` remain set). |
| **CPU core** | `chibiten_cpu_m68k`, `chibiten_cpu_sub68k`, `chibiten_cpu_z80` | Active processor (`chibiten_scd_sub` remains as an alias for `chibiten_cpu_sub68k`). |

### Portable capability checks (`github.com/danicat/chibiten/target`)
Branch cleanly between Mega Drive and Sega CD inside Tier-1 game code without duplicating files:

```go
if target.HasCDDA {
    _ = audio.PlayTrack(2, true)
} else {
    csb.PlayBGM(0)
}
```

Available flags: `target.HasCDDA`, `target.HasDisc`, `target.HasPCM`, `target.HasASIC`, `target.HasBackupRAM`, `target.IsConsole`, `target.IsMegaDrive`, `target.IsSegaCD`, and `target.Unrestricted`.
- On console builds, these are compile-time `const` booleans. Chibiten's 68K `.rodata` dead-code elimination strips unreachable branches and their `.rodata` assets completely with 0-cycle overhead.
- On Desktop/WASM, they are runtime `var`s configured via `CHIBITEN_TARGET=md|scd` or `target.SetDesktopTarget("scd")`.

---

## 7. Honest-by-default Desktop/WASM parity and `-unrestricted`

Desktop and WASM builds mirror Sega CD hardware constraints by default so bugs surface during `go test` and `chibiten run .`, not after burning a disc:

- **Unified frame-locked `AudioMixer`**: Mixes YM2612 + PSG + software 44.1 kHz stereo CD-DA (loop, pause, stop, fade) + software 8-channel RF5C164 PCM (sign-magnitude, `0xFF` sentinel, 64 KB Wave RAM bounds) together in lockstep, including inside headless `RenderPCM16` captures.
- **7.2 KB NTSC VBlank DMA cap**: Excess `QueueTileDMA` transfers spill to the next frame and increment the VBlank spill counter, matching real Mega Drive VDP timing.
- **Fast `-race` headless simulation tests**: Call `runner.SetAudioSynthesis(false)` and `runner.SetVideoRender(false)` on `segacd.HeadlessRunner` (or `chibiten.HeadlessHost`) in long gameplay tests that do not inspect PCM audio or every RGBA frame (call `runner.Host().VDP.RenderFrame()` right before reading `FrameRGBA`).
- **Pipelined `Mode2M` `ASICImage()` contract**: When using pipelined `Mode2M`, pass `ctx.ASICImage()` directly to `Screen.QueueTileDMA32` (VBlank DMA) rather than reading pixel bytes on Main-68K during `Draw()`.
- **Single-laser policy & ISO 8.3 paths**: Disc reads stop active CD-DA playback and reject non-8.3 or nested paths.

### Opt-in commercial PC/Steam bypass (`-unrestricted`)
When shipping an uncapped Desktop or Steam build from the same codebase, opt out of console caps explicitly via `CHIBITEN_UNRESTRICTED=1`, `-unrestricted`, or `target.SetUnrestricted(true)`. Never enable unrestricted mode during console verification.
