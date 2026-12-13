# Specification 05: Sega CD (Mega-CD) Target

## 1. Overview

Chibiten compiles Strict Hardware Go v1 games into bootable Sega CD (Mega-CD) Mode 1 ISO-9660 disc images (`.iso`) and companion CUE sheets (`.cue`) using a pure-Go toolchain. Identical Tier-1 game code runs on Desktop/WASM (`!chibiten_console`) with honest hardware limits by default, on Mega Drive (`chibiten_target_md`), and on Sega CD (`chibiten_target_scd`).

The Sega CD pairs the Mega Drive Main 68000 (7.67 MHz) and Z80 (3.58 MHz) with a Sub 68000 (12.5 MHz), 256 KB of shared Word RAM (2M or 1M/1M double-buffered), 512 KB of Sub-CPU Program RAM, an 8-channel RF5C164 PCM chip, a hardware stamp-map rotation/scaling ASIC, 8 KB of internal Backup RAM, and a 1x CD-ROM / Red Book CD-DA drive.

---

## 2. Execution Models and Memory Map

Chibiten supports two Sega CD architecture modes (`-cd-mode=dual-cpu|single-cpu`):

### 2.0 Native Dual-CPU Mode (`segacd`, `-cd-mode=dual-cpu`)

The recommended architecture for Sega CD games splits logic across both 68000 CPUs via `github.com/danicat/chibiten/segacd`:

- **`./shared`**: Flat, value-only `FrameState` struct transferred across Word RAM.
- **`./sim` (`segacd.SubApp[F]`)**: Runs on the 12.5 MHz Sub-68K in 512 KB PRG-RAM (simulation, AI, physics, `disc.Cache`, direct `audio/pcm` RF5C164 SFX, `asic.Viewport`, `_BURAM`).
- **`./view` (`segacd.MainApp[F]`)**: Runs on the 7.67 MHz Main-68K in 64 KB WRAM (60 FPS VDP rendering, HBlank, pad polling, Z80 `.csb` audio cues).
- **Word RAM modes**: Defaults to pipelined **`segacd.Mode1M`** (`-cd-word-ram=1m`, two 128 KB banks swapped atomically each frame for lockstep-free parallelism). Games can opt into **`segacd.Mode2M`** (`-cd-word-ram=2m`, contiguous 256 KB Word RAM) or dynamic on-demand `1M -> 2M -> 1M` switching via `SubContext.RequestMode2M` / `RequestMode1M` for Graphics ASIC scenes.
- **Z80 audio (`MirroredCSBBytes`)**: `MemoryPlan.MirroredCSBBytes` mirrors identical `.csb` bank bytes at the top of both 1M Word RAM banks so Z80 FM/PSG playback stays glitch-free across VBlank bank flips with zero `BUSREQ` stalls.

### Single-CPU Layouts (`-cd-mode=single-cpu`, `-cd-layout=wram|2m`)

1. **`wram` (WRAM-resident + 1M/1M double-buffered Word RAM)**: Links Main-CPU `.text`, `.rodata`, `.data`, `.bss`, and stack into Main WRAM (`$FF0080-$FFFBFF`, ~63 KB limit). All 256 KB of Word RAM remain free for lock-free 1M/1M bank swapping (`$200000-$21FFFF` Main, `$0C0000-$0DFFFF` Sub) or a large `disc.Arena`, with zero Main-CPU stalls and uninterrupted 60 Hz VBlank/HBlank.
2. **`2m` (2M Word RAM `MAIN.BIN`)**: Default fallback when a single-CPU Main binary exceeds the ~63 KB WRAM budget. Links `MAIN.BIN` into 2M Word RAM at `$200000` with explicit linker reservations at the top of Word RAM (`disc.DefaultStageArenaCapacity = 32 KB` at `$20000..$27FFF`, plus disjoint windows for `asic.Viewport`, `disc.Prefetcher`, and `_BURAM` / `ReadFile` staging).

### 2.1 Main-CPU (7.67 MHz 68000, CD Boot Mode)

| Address Range | Size | Purpose |
|---|---|---|
| `$000000-$01FFFF` | 128 KB | Sega CD Boot ROM (BIOS) |
| `$020000-$03FFFF` | 128 KB | Sub-CPU PRG-RAM banked window (4 banks via `BK1..0`) |
| `$200000-$23FFFF` | 256 KB | **Word RAM (2M mode)**: `MAIN.BIN` (`.text`, `.rodata`, `.data` load copy) + upper Stage Arena (`-cd-layout=2m`) |
| `$200000-$21FFFF` | 128 KB | **Word RAM (1M/1M mode)**: Main-CPU active bank (`-cd-layout=wram`, swapped with Sub bank via `DMNA`/`RET`) |
| `$A12000-$A1202F` | 48 B | Gate Array registers (`RESET/BUSREQ`, `MEMMODE`, `COMM` flags & packets) |
| `$FF0000-$FF0003` | 4 B | VBlank frame counter (`vblank_count`) |
| `$FF0004-$FFFBFF` | ~63 KB | **Main WRAM**: `.data`/`.bss`/stack (`2m`), or full Main-CPU binary from `$FF0080` (`wram`) |
| `$FFFC00` | (pointer) | Initial Supervisor Stack Pointer (`SegaCDInitialSSP`) |
| `$FFFD00-$FFFFFF` | 768 B | Sega CD BIOS RAM interrupt jump table (preserved by boot stub) |

- In `-cd-layout=2m`, `MAIN.BIN` is linked with `CodeBase = $200000 + len(bootStub)` and `WRAMBase = $FF0004`.
- The top of 2M Word RAM is reserved for Sub-CPU staging windows: `disc.ReadFile` stages 2 KB sectors at `$23F800` (`256 KB - 2 KB`) and `sram` stages Backup RAM transfers at `$23E000` (`256 KB - 8 KB`). Free Word RAM between the end of `MAIN.BIN` and the staging slots backs `disc.Arena`.

### 2.2 Sub-CPU (12.5 MHz 68000)

| Address Range | Size | Purpose |
|---|---|---|
| `$000000-$005FFF` | 24 KB | Sub-CPU BIOS work area (`_BURAM` `$5F16`, `_BOOTSTAT` `$5F1C`, `_CDBIOS` `$5F22`) |
| `$006000-$07FFFF` | 488 KB | **PRG-RAM**: System Program (`SP`), built-in IPC driver, extended `-cd-sub`, or bare-metal `-cd-sub-raw` |
| `$080000-$0BFFFF` | 256 KB | Word RAM (2M mode, shared with Main-CPU via `DMNA`/`RET`) |
| `$0C0000-$0DFFFF` | 128 KB | Word RAM (1M/1M mode active Sub bank) |
| `$FF0000-$FF001F` | 32 B | RF5C164 PCM control registers (odd-byte addressing, stride 2) |
| `$FF2000-$FF3FFF` | 8 KB | RF5C164 Wave RAM window (4 KB odd-byte bank, 16 banks = 64 KB total) |
| `$FF8000-$FF8037` | 56 B | Sub-CPU Gate Array (`LED`, `MEMMODE`, `CDC`, `COMM`, `INT3`, `CDD`) |
| `$FF8058-$FF8066` | 16 B | Graphics ASIC stamp-map rotation/scaling registers |

---

## 3. ISO-9660 Mode 1 and CUE Format

Chibiten builds standard ISO-9660 Level 1 (8.3 uppercase root filenames, 2048-byte Mode 1 sectors) disc images in pure Go without external tools (`mkisofs`/`xorriso` are not required).

### 3.1 Disc Sector Layout

| LBA | Byte Offset | Contents |
|---|---|---|
| `0` | `$0000-$00FF` | Sega CD Disc Header (`SEGADISCSYSTEM  ` magic, volume/system names, IP/SP offsets & sizes) |
| `0` | `$0100-$01FF` | Standard Mega Drive header (`SEGA MEGA DRIVE `, copyright, titles, serial, region) |
| `0` | `$0200-$07FF` | Region Security Block (1,536 bytes; see Section 4) |
| `1..N` | `$0800+` | Initial Program (`IP`, loaded to Main WRAM `$FF0000`) followed by System Program (`SP`, loaded to Sub PRG-RAM `$006000`) |
| `16` | `$8000` | ISO-9660 Primary Volume Descriptor (`CD001`) |
| `17` | `$8800` | Volume Descriptor Set Terminator (`0xFF`, `CD001`) |
| `18-19` | `$9000` | L-Path Table (little-endian) and M-Path Table (big-endian) |
| `20+` | `$A000+` | Root Directory (`MAIN.BIN` + extra files from `-cd-dir`) and file data extents |

### 3.2 Companion CUE Sheet

`chibiten build -target segacd` writes `<output>.cue` alongside `<output>.iso`:

```cue
FILE "game.iso" BINARY
  TRACK 01 MODE1/2048
    INDEX 01 00:00:00
FILE "bgm01.wav" WAVE
  TRACK 02 AUDIO
    PREGAP 00:02:00
    INDEX 01 00:00:00
```

- Track 01 is always `MODE1/2048` pointing to the `.iso` file.
- Optional Red Book CD-DA audio tracks (`-cd-audio track2.wav,track3.bin`) map to Tracks `02..99` (`WAVE` for `.wav`, `BINARY` for raw PCM `.bin`), with a standard 2-second `PREGAP 00:02:00` before Track 02.

---

## 4. Clean-Room BIOS and Region Security Block Handling

Retail Sega CD BIOSes verify a region-specific security block in LBA 0 (`$0200-$07FF`) before booting `IP`. Chibiten **never** bundles copyrighted Sega BIOS or security code.

### 4.1 Security Block Modes

1. **Default (clean-room stub)**: When neither `-cd-bios` nor `-cd-security` is passed, Chibiten emits a clean-room branch stub at `$0200-$07FF`. This works for unit tests, ISO inspection, and clean-room or security-free BIOSes.
2. **Local BIOS extraction (`-cd-bios /path/to/bios.bin`)**: Reads a user-supplied 128 KB Sega CD BIOS ROM locally at build time and extracts the matching US/EU/JP security block into `$0200-$07FF`.
3. **Raw security block (`-cd-security /path/to/sec.bin`)**: Embeds a caller-provided security block (up to `0x600` bytes) directly into `$0200-$07FF`.

Passing both `-cd-bios` and `-cd-security` fails fast with an error.

### 4.2 Clean-Room Universal BIOS (`chibiten bios`)

`chibiten bios [-o chibiten_cd_bios.bin]` generates a 128 KB clean-room universal Sega CD BIOS ROM in pure Go for local emulator testing without requiring copyrighted retail firmware.

---

## 5. Real-Hardware Rules and Automatic Compensations

1. **Word RAM VDP DMA 1-Word Pipeline Shift**: Real Sega CD VDP DMA sourced from Word RAM (`$200000-$23FFFF`) shifts transfers by 1 word due to the Gate Array pipeline. Under `chibiten_scd`, `internal/hal/md` (`vdp_scd.go`) detects Word RAM sources automatically, DMAs from `srcAddr+2`, and writes the first word manually after DMA while preserving 128 KB bank splitting across `$220000`. Plain Mega Drive builds (`!chibiten_scd`) incur zero extra instructions.
2. **Z80 `BUSREQ` Safety on 2M Word RAM Handoffs**: In `-cd-layout=2m`, the WRAM trampoline (`SendIPCWithWordRAM`) asserts Z80 `BUSREQ` (`$A11100`) and waits for grant before setting `DMNA=1`, then releases `BUSREQ` after `RET=1`. This prevents Z80 `.csb` audio drivers from reading unmapped Word RAM during Sub-CPU transfers.
3. **Single CD Laser Policy**: One optical pickup serves both ISO-9660 data and Red Book CD-DA audio. Any `disc.FileSize`, `disc.ReadFile`, or `disc.Arena.Load` stops active CD-DA playback and synchronizes `audio.GetTrackState()` to `TrackStopped` on both Sega CD and Desktop (unless `-unrestricted` is enabled).
4. **RF5C164 PCM Constraints**: Samples are 8-bit **sign-magnitude** (bit 7 = sign, bits 6..0 = magnitude). Byte `0xFF` is the hardware loop/end sentinel (clamp payload samples `0xFF -> 0xFE` and terminate one-shots with `0xFF` plus a silent loop pad). Wave RAM (64 KB) uses 16 x 4 KB odd-byte banks at `$FF2000-$FF3FFF` with 256-byte page-aligned start addresses. Use `CmdPCMLoadDisc` (`mcd.LoadPCMFromDisc`) to stream samples directly from ISO -> Sub-CPU -> Wave RAM without touching Main Word RAM.
5. **ASIC Column-Major Dot-to-Cell Output**: The Graphics ASIC renders pixels into Word RAM in VDP **column-major** 8x8 tile cell order (vertical tile strips), matching VDP sprite/strip DMA layout rather than row-major scanlines.

---

## 6. Lockstep Gate Array COMM IPC Protocol

Main-CPU (`internal/hal/mcd`) and the Sub-CPU SP driver communicate over the Gate Array communication registers:

- **Main-CPU**: `MainFlag` (`$A1200E`, R/W), `SubFlag` (`$A1200F`, RO), `COMCMD0..7` (`$A12010-$A1201F`, R/W), `COMSTAT0..7` (`$A12020-$A1202F`, RO).
- **Sub-CPU**: `MainFlag` (`$FF800E`, RO), `SubFlag` (`$FF800F`, R/W), `COMCMD0..7` (`$FF8010-$FF801F`, RO), `COMSTAT0..7` (`$FF8020-$FF802F`, R/W).

### 6.1 Five-Step Lockstep Handshake

Sequence numbers range from `0x02` to `0xFF` (`IPCSeqMin = 0x02`) so they never collide with `IPCFlagIdle (0x00)` or `IPCFlagBusy (0x01)`.

1. **Idle**: `SubFlag == 0x00`.
2. **Request**: Main waits for `SubFlag == 0x00`, writes `COMCMD0` (command ID) and `COMCMD1..7` (arguments), then sets `MainFlag = seq`.
3. **Execute**: Sub detects `MainFlag != 0`, sets `SubFlag = 0x01` (busy), runs the command, writes `COMSTAT0` (status: `0x0000` OK, `0x0002` NotFound, `0xFFFF` Err) and `COMSTAT1..7` (results), then sets `SubFlag = MainFlag`.
4. **Acknowledge**: Main waits for `SubFlag == seq`, reads `COMSTAT0..7`, and clears `MainFlag = 0x00`.
5. **Release**: Sub waits for `MainFlag == 0x00`, then clears `SubFlag = 0x00`.

### 6.2 Canonical Command Table

| Cmd ID | Name | Arguments (`COMCMD1..7`) | Response (`COMSTAT1..7`) |
|---|---|---|---|
| `0x0001` | `CmdPing` | none | `STAT1 = 0x4344` (`"CD"`) |
| `0x0010` | `CmdCDPlay` | `CMD1=track (1..99)`, `CMD2=loop (0/1)` | none |
| `0x0011` | `CmdCDStop` | none | none |
| `0x0012` | `CmdCDPause` | `CMD1=1` pause, `0` resume | none |
| `0x0013` | `CmdCDFade` | `CMD1=target level`, `CMD2=fade rate` (`_CDBIOS` `FDRSET`/`FDRCHG`) | none |
| `0x0020` | `CmdReadSectors` | `CMD1..2=LBA (u32)`, `CMD3=count`, `CMD4..5=Word RAM dst offset` | none |
| `0x0021` | `CmdFindFile` | `CMD1..6=12-byte 8.3 name` | `STAT1..2=LBA (u32)`, `STAT3..4=size (u32)` |
| `0x0030` | `CmdBURAMRead` | `CMD1=offset`, `CMD2=len`, `CMD3..4=Word RAM dst offset` | none |
| `0x0031` | `CmdBURAMWrite` | `CMD1=offset`, `CMD2=len`, `CMD3..4=Word RAM src offset` | none |
| `0x0040` | `CmdPCMUpload` | `CMD1=Wave RAM addr`, `CMD2=len`, `CMD3..4=Word RAM src offset` | none |
| `0x0041` | `CmdPCMPlay` | `CMD1=(ch<<8)\|env`, `CMD2=(pan<<8)\|startMSB`, `CMD3=freqStep`, `CMD4=loopAddr` | none |
| `0x0042` | `CmdPCMStop` | `CMD1=channel stop bitmask` | none |
| `0x0043` | `CmdPCMLoadDisc` | `CMD1..2=LBA (u32)`, `CMD3=len`, `CMD4=Wave RAM dst addr` (direct ISO -> Wave RAM) | none |
| `0x0050` | `CmdASICRender` | `CMD1=flags`, `CMD2=mapBase/4`, `CMD3=imgBase/4`, `CMD4=traceBase/4`, `CMD5=hDot`, `CMD6=vDot`, `CMD7=(vCell<<8)\|imgOffset` | none |
| `0x8000+` | User commands | Dispatched to custom Go handler when built with `-cd-sub` | User-defined |

---

## 7. Build Tags, Capabilities, and Two-Tier API

### 7.1 3-Axis Build Tags

Chibiten sets orthogonal build tags on every console compilation (while keeping legacy `chibiten_md`, `chibiten_scd`, and `chibiten_scd_sub` aliases):

- **Environment**: `chibiten_console` (use `!chibiten_console` to guard Desktop/WASM code so coprocessor builds never compile host code).
- **Target platform**: `chibiten_target_md`, `chibiten_target_scd`.
- **CPU core**: `chibiten_cpu_m68k`, `chibiten_cpu_sub68k`, `chibiten_cpu_z80`.

### 7.2 Tier-1 Portable Packages (Recommended)

Normal games stay on Tier-1 packages so the same code runs on Desktop/WASM, Mega Drive, and Sega CD:

| Package | Desktop (`!chibiten_console`) | Sega CD (`chibiten_target_scd`) |
|---|---|---|
| `target` (`HasCDDA`, `HasDisc`, `HasPCM`, `HasASIC`, `HasBackupRAM`, `IsConsole`, `IsMegaDrive`, `IsSegaCD`, `Unrestricted`) | Runtime `var`s (`CHIBITEN_TARGET`, `CHIBITEN_UNRESTRICTED=1`) | Compile-time `const`s (68K `.rodata` DCE strips dead branches and assets) |
| `segacd` (`SubApp`, `MainApp`, `MemoryPlan`, `Mode1M`, `Mode2M`, `MirroredCSBBytes`) | Frame-locked Desktop/Headless Dual-CPU runner with identical `MemoryPlan` validation | Native Dual-CPU runtime (`MAIN.BIN` in Main WRAM + `SUB.BIN` in Sub PRG-RAM) over Word RAM and Gate Array COMM |
| `disc` (`FileSize`, `ReadFile`, `disc.Arena`, `disc.Cache`, `disc.Prefetcher`) | Host dir (`disc.SetRootDir`) or `fs.FS` (`disc.SetFS`); enforces 8.3 root paths and `Arena` reset epochs | Sub-CPU ISO-9660 lookup + `_CDBIOS` sector read; `disc.Arena` returns zero-WRAM Word RAM `string` views via `reg.MakeString` |
| `asic` (`asic.Viewport`) | Software stamp-map rotation, scaling, and Mode-7 perspective rasterizer | Hardware Sega CD Graphics ASIC (`$FF8058-$FF8066`) with column-major Dot-to-Cell Word RAM output |
| `audio` (`PlayTrack`, `PauseTrack`, `ResumeTrack`, `StopTrack`, `FadeTrack`, `CurrentTrack`, `GetTrackState`) | Frame-locked software CD-DA streamer inside `AudioMixer`; stops on disc access by default | Sub-CPU `_CDBIOS` Red Book CD-DA playback + `FDRSET`/`FDRCHG` fader; stops on disc access |
| `audio/pcm` (`CPCM` v1 banks) | Software 8-channel `RF5C164Synth` inside `AudioMixer` | Direct 8-channel stereo Ricoh RF5C164 PCM hardware (`64 KB` Wave RAM, sign-magnitude, `0xFF` sentinel) |
| `audio/z80sram` (`Z8SR` banks) | Software FM/PSG playback parity | Self-contained Z80 SRAM-resident FM/PSG driver (runs inside 8 KB Z80 RAM without Word RAM bus reads) |
| `sram` (`Size`, `Read`, `Write`, `Clear`, `Commit`) | Host save file / headless SRAM buffer | 8 KB internal Backup RAM via Sub-CPU `_BURAM` |
| `x/palette` & `x/directcolor` (opt-in extensions) | Desktop/Headless Shadow/Highlight, HBlank palette splits, and 512-color CRAM DMA overlay | Hardware Shadow/Highlight (~183 shades), CRAM-dot-free HBlank splits, and 512-color Direct Color CRAM DMA (including zero-WRAM 1M/1M Word RAM surfaces) |

### 7.3 Tier-2 Hardware Escape Hatch (`hw/mcd`)

Import `github.com/danicat/chibiten/hw/mcd` only when direct Sega CD hardware access is required:

- **Gate Array & Word RAM**: Sub-CPU reset/bus control, PRG-RAM bank switching, 2M/1M Word RAM ownership handoff (`DMNA`/`RET`), 1M/1M helpers (`SetWordRAM1M`, `SwapWordRAM1M`, `WordRAM1MCellImageAddr`), Level 4 HBlank vector mirror (`$A12006`), and Sub-CPU `INT2`.
- **COMM IPC**: Raw `SendIPCCommand` and `SendIPCWithWordRAM` packets, `Ping`, `FadeCDDA`, `FindISOFile`, `ReadCDSector`, `ReadBURAM`, `WriteBURAM`.
- **RF5C164 PCM**: 8-channel 32.552 kHz sample upload (`UploadPCM`, `LoadPCMFromDisc`) and playback control (via IPC on Main-CPU or direct odd-byte MMIO on Sub-CPU).
- **Graphics ASIC**: Hardware stamp-map rotation/scaling (`$FF8058-$FF8066`) and `ASICTraceEntry` fixed-point helpers.
- **Custom Sub-CPU Programs**: Pass `-cd-sub ./subpkg` to extend the built-in SP dispatcher (handling custom `0x8000+` commands and a tick hook while keeping `disc`/`audio`/`sram` intact), or add `-cd-sub-raw` (`-cd-sub ./subpkg -cd-sub-raw`) for a bare-metal `$006000` Go `package main` takeover.

---

## 8. Honest-by-Default Desktop/WASM Parity

Desktop and WASM builds enforce Sega CD hardware limits by default so regressions are caught without an emulator:

- **Unified Frame-Locked `AudioMixer`**: Mixes YM2612 + PSG + software 44.1 kHz stereo CD-DA + software 8-channel RF5C164 PCM (sign-magnitude, `0xFF` loop sentinel, 64 KB Wave RAM bounds) in lockstep with game frames, including in headless `RenderPCM16` captures.
- **7.2 KB NTSC VBlank DMA Cap**: `run_desktop.go` enforces the Mega Drive/Sega CD VBlank DMA budget (`7200` bytes + extended VBlank lines, minus CRAM/SAT/HScroll/nametable overhead), deferring excess transfers to the next frame and counting spills.
- **Single-Laser & ISO 8.3 Enforcement**: Disc reads stop active CD-DA playback and reject subdirectories or non-8.3 filenames.
- **Opt-In PC/Steam Bypass (`-unrestricted`)**: Setting `CHIBITEN_UNRESTRICTED=1`, passing `-unrestricted`, or calling `target.SetUnrestricted(true)` lifts the 7.2 KB VBlank DMA cap, ISO 8.3 path restriction, and single-laser CD-DA stop for uncapped commercial PC releases.

---

## 9. CLI Commands and `chibiten.toml`

### `chibiten check`
Validate Strict Hardware Go v1 rules, Main WRAM / Sub PRG-RAM budgets, and top `N` 68000 `.text` hotspots / `.rodata` symbols:
```bash
chibiten check -target segacd -profile -top 10 ./examples/aethervanguard
chibiten check -target segacd -profile ./examples/cddemo
```

### `chibiten build`
Compile a single-CPU or Dual-CPU Sega CD game to `.iso` + `.cue`:
```bash
# Native Dual-CPU (reads chibiten.toml or explicit flags)
chibiten build -target segacd -o build/aethervanguard.iso ./examples/aethervanguard

# Single-CPU with explicit flags
chibiten build \
  -target segacd \
  -cd-layout=wram \
  -region us \
  -cd-dir examples/cddemo/data \
  -cd-audio track02.wav,track03.wav \
  -cd-bios /path/to/us_scd2_9306.bin \
  -o build/cddemo.iso \
  ./examples/cddemo
```

Flags specific to `-target segacd` (aliases: `mcd`, `megacd`):
- `-cd-mode=single-cpu|dual-cpu`: Select single-CPU (default) or Native Dual-CPU (`segacd`) architecture.
- `-cd-word-ram=1m|2m`: Dual-CPU Word RAM mode (`1m` default or `2m`).
- `-cd-main PKG`: Dual-CPU Main-68K Go package (overrides `[segacd].main_package`).
- `-cd-layout=wram|2m`: Single-CPU Main layout (`wram` WRAM-resident or `2m` Word RAM `MAIN.BIN`).
- `-region us|eu|jp`: Disc region (default `us`).
- `-cd-dir DIR`: Include all files in `DIR` in the ISO-9660 root directory.
- `-cd-audio FILE1,FILE2`: Append `.wav` or `.bin` CD-DA tracks (`TRACK 02..99`) to the `.cue`.
- `-cd-bios PATH`: Extract the region security block locally from a user-supplied 128 KB Sega CD BIOS.
- `-cd-security PATH`: Embed a raw region security block (`<= 0x600` bytes).
- `-cd-sub PKG`: Sub-CPU Go package (Dual-CPU `sim` package, or single-CPU SP extension).
- `-cd-sub-raw`: When combined with `-cd-sub PKG`, compile a bare-metal Go Sub-CPU `package main` replacing the `$006000` SP completely.

### `chibiten verify`
Run headless Genesis Plus GX (libretro) verification against a compiled `.md` ROM or `.cue` sheet with scripted joypad inputs, audio RMS reporting, and PNG frame captures:
```bash
chibiten verify -frames 300 -shot 60,180,300 -out build/shots -input 120:start build/aethervanguard.cue
```

### `chibiten run`
Build `.iso` + `.cue` and launch the `.cue` in the detected emulator (`blastem`, `ares`, `mednafen`, or `retroarch`):
```bash
chibiten run -target segacd -cd-dir examples/cddemo/data -cd-bios /path/to/bios.bin ./examples/cddemo
```

### `chibiten bios`
Generate a 128 KB clean-room universal Sega CD BIOS ROM (or pass `-minimal` for the headless bootloader):
```bash
chibiten bios -o build/chibiten_cd_bios.bin
```

### Optional `chibiten.toml`
Projects may declare Sega CD build defaults in `chibiten.toml`. Top-level keys (`title`, `target`, `region`) belong outside `[segacd]`, and explicit CLI flags override manifest values:

```toml
title = "AETHER VANGUARD"
target = "segacd"
region = "us"

[segacd]
mode = "dual-cpu"
word_ram = "1m"
main_package = "./view/cmd"
sub_package = "./sim/cmd"
data_dir = "data"
audio_tracks = ["audio/stage1.wav"]
```

### `chibiten doctor`
Verify Go toolchain, emulator availability, and Sega CD builder readiness:
```bash
chibiten doctor ./examples/cddemo
```

### Reference Sega CD Examples
- `examples/aethervanguard`: Native Dual-CPU 1M/1M space shooter (`segacd`, `disc.Cache`, `audio/pcm`, `asic.Viewport`, Z80 `.csb`, `_BURAM`).
- `examples/cddemo`: Single-CPU Tier-1 Sega CD showcase (`disc`, Red Book CD-DA, `sram` Backup RAM).
- `examples/cdbios`: Clean-room Universal Sega CD BIOS UI (`x/palette`, `x/directcolor`, `audio/z80sram`).

---

## 10. Emulator Setup (BlastEm and ares)

Chibiten's `run` and `doctor` commands auto-detect `blastem`, `ares`, `mednafen`, and `retroarch` on `PATH` as well as standard macOS `/Applications` paths.

- **BlastEm**: Place your legally obtained Sega CD BIOS (`us_scd2_9306.bin`, `eu_mcd2_9306.bin`, or `jp_mcd1_9112.bin`) or a `chibiten bios` image in BlastEm's BIOS directory and configure it in `blastem.cfg`. Always pass the `.cue` file (not `.iso` alone) so CD-DA tracks are mounted.
- **ares**: Open Settings -> Firmware -> Mega CD and assign the matching region BIOS ROM, then load the generated `.cue` sheet.
- **Booting on retail BIOSes**: Pass `-cd-bios /path/to/your_bios.bin` (matching `-region us|eu|jp`) when building so the disc's LBA 0 security block satisfies the BIOS check.
