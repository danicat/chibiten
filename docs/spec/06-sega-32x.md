# Specification 06: Sega 32X and 32X CD Target Architecture

## Executive Summary

Chibiten can support **Sega 32X** (`.32x` cartridges) and **Sega 32X CD** (`.iso` + `.cue` discs) in pure Go with zero external C toolchains by extending the existing multi-CPU SSA IR (`ir.Program`, `ir.CPUUnit`), adding a pure-Go Hitachi SH-2 backend (`internal/arch/sh2`), and pairing a portable Tier-1 `s32x` runtime with honest-by-default Desktop Ebitengine parity and headless **PicoDrive** libretro verification.

Three architectural decisions govern the design:

1. **Pure-Go SH-2 backend alongside MC68000 and Z80**: Compile `ArchSH2Master` and `ArchSH2Slave` `CPUUnit` graphs directly to big-endian SH7604 machine code with static delay-slot scheduling and PC-relative literal pool placement, matching Chibiten's zero-C-toolchain model.
2. **SH-2 owns the 32X VDP; Main-68K owns the Mega Drive VDP and I/O**: Setting `FM = 1` permanently after boot eliminates 32X VDP bus contention. On **32X CD**, the cartridge slot is empty, so all SH-2 code and data live inside the 256 KB SDRAM and stream from ISO-9660 via `Sub-68K -> Word RAM -> Main-68K -> DREQ FIFO -> SH-2 DMAC`.
3. **Honest desktop parity and PicoDrive verification**: Extend Ebitengine's VDP renderer and `AudioMixer` with a SuperVDP compositor (`PRI`/`Through` mixing, 128 KB framebuffer cap) and quantized PWM synth, and route `chibiten verify` to `picodrive_libretro` (since Genesis Plus GX does not emulate 32X).

---

## 1. Compiler, Linking, and Packaging Pipeline

### 1.1 Multi-CPU Compilation Flow

Chibiten's existing `internal/ir` package already models `ArchM68k`, `ArchSub68k`, `ArchSH2Master`, `ArchSH2Slave`, and `ArchZ80`. Extending `internal/compiler` for `-target 32x` and `-target 32xcd` compiles each CPU core as an isolated `CPUUnit` under orthogonal build tags, then links and packages the images into a single ROM or disc:

```text
  Strict Hardware Go Source
         │
         ├──► chibiten_cpu_m68k       ──► internal/arch/m68k ──► Main-68K image (WRAM / 0x880000)
         ├──► chibiten_cpu_z80        ──► internal/arch/z80  ──► Z80 .csb / audio driver (8 KB)
         ├──► chibiten_cpu_sh2_master ──► internal/arch/sh2  ──► Master SH-2 image (ROM / SDRAM)
         ├──► chibiten_cpu_sh2_slave  ──► internal/arch/sh2  ──► Slave SH-2 image (ROM / SDRAM)
         └──► chibiten_cpu_sub68k     ──► internal/arch/m68k ──► Sub-68K SP image (32X CD only)
                                                                       │
                      ┌────────────────────────────────────────────────┴───────────────┐
                      ▼                                                                ▼
         internal/rom/s32x.go                                           internal/rom/segacd.go
         Bootable .32x ROM (MARS header)                                Bootable 32X CD .iso + .cue
```

Two execution modes mirror Chibiten's Sega CD design (`-32x-mode=multi-cpu|single-cpu`):

- **Multi-CPU mode (`multi-cpu`, recommended)**: Games supply distinct packages (or `s32x.MainApp`, `s32x.MasterApp`, `s32x.SlaveApp`, plus `segacd.SubApp` on 32X CD) communicating through typed `FrameState` structs in uncached SDRAM and `COMM0-7` doorbells.
- **Single-CPU mode (`single-cpu`)**: Games remain single-core `main68k` Go gameplay packages and drive `s32x.FrameSurface` and `audio/pwm` through a Chibiten-provided prebuilt SH-2 service binary linked automatically onto Master/Slave SH-2.

### 1.2 Pure-Go Hitachi SH-2 Backend (`internal/arch/sh2`)

The Hitachi SH7604 is a 32-bit big-endian RISC CPU with fixed 16-bit instructions. `internal/arch/sh2` implements five stages:

1. **Calling Convention & Register Allocator**:
   - `R0`: return value / scratch / `GBR`-indexed base.
   - `R1-R3`: caller-saved scratch.
   - `R4-R7`: first four 32-bit arguments (caller-saved); spill args on 4-byte aligned stack.
   - `R8-R13`: callee-saved (`MOV.L Rn, @-R15` in prologue).
   - `R14` (`FP`, optional), `R15` (`SP`, 4-byte aligned), `PR` (link register, saved in non-leaf functions).
2. **Arithmetic Lowering**:
   - 32-bit `+`, `-`, bitwise, shifts, and `MUL.L` / `DMULS.L` / `DMULU.L` lower to native SH-2 instructions.
   - 32-bit `/` and `%` lower to a per-core `DIV0S`/`DIV1` runtime helper (32-step shift-subtract) or an IRQ-guarded SH7604 MMIO divider (`0xFFFFFF00-0xFFFFFF1F`) helper so an interrupt handler on the same core can never clobber an in-flight division.
3. **Branch Delay Slot Scheduler**:
   - Every delayed control-flow instruction (`BRA`, `BSR`, `JMP`, `JSR`, `RTS`, `RTE`, `BT/S`, `BF/S`, `BRAF`, `BSRF`) executes the following 16-bit instruction before branching.
   - The emitter fills the slot with a safe independent preceding instruction or emits `NOP` (`0x0009`). Branches, `TRAPA`, `PC`-relative loads, and `SR` writes before `RTE` are statically rejected inside delay slots.
4. **PC-Relative Literal Pool Placer**:
   - 32-bit immediates and global/function addresses emit `MOV.L @(disp8, PC), Rn` (4-byte aligned, max reach `+1,020` bytes) and 16-bit constants emit `MOV.W @(disp8, PC), Rn` (2-byte aligned, max reach `+510` bytes).
   - A post-selection layout pass flushes literal pools immediately after unconditional `BRA`/`RTS` instructions and inserts short `BRA` trampolines whenever a basic block chain approaches the displacement limit.
5. **MMIO & Cache Barriers**:
   - `reg.Read8/16/32` and `reg.Write8/16/32` emit exact `MOV.B`, `MOV.W`, `MOV.L` instructions with strict ordering barriers.
   - `dma.Invalidate(addr, size)` emits associative cache purge writes (`0x40000000 | (addr & 0x1FFFFFF0)`) across covered 16-byte cache lines; `dma.Clean` acts as a compiler write barrier (SH-2 cached space is write-through).

### 1.3 Linking & Packaging

#### Sega 32X Cartridge (`.32x`, `internal/rom/s32x.go`)

| ROM Offset | Size | Contents |
|---|---|---|
| `0x000000-0x0000FF` | 256 B | 68000 Exception Vector Table (routed through `$880000` window once `ADEN=1`) |
| `0x000100-0x0001FF` | 256 B | Standard SEGA Header (`"SEGA 32X        "`, title, serial, 16-bit checksum at `0x18E`, region) |
| `0x000200-0x0003BF` | 448 B | 68000 ICD/MARS boot stub (`"MARS"` check at `0xA130EC`, `ADEN=1`, `RES` release, `COMM0/1` handshake) |
| `0x0003C0-0x0003FF` | 64 B | **MARS Boot Header**: module name (`0x3C0`), version (`0x3D0`), SDRAM copy src (`0x3D4`), dst (`0x3D8`), size (`0x3DC`), Master PC (`0x3E0`), Slave PC (`0x3E4`), Master VBR (`0x3E8`), Slave VBR (`0x3EC`) |
| `0x000400+` | variable | Main-68K `.text`/`.rodata` (fixed 512 KB window at `0x880000`), Master/Slave SH-2 `.text`/`.rodata` (XIP at `0x02000000+`), initial SDRAM `.data` load image, and Z80 `.csb` banks |

- **Linker segments**: SH-2 `.text` and `.rodata` execute in place (XIP) from cached Cartridge ROM (`0x02000000+`) or copy hot routines into cached SDRAM (`0x06000000+`). Master and Slave receive disjoint `.data`, `.bss`, and stack regions inside the 256 KB SDRAM, plus an explicitly carved uncached shared region (`0x26000000+`).
- **Checksum**: Standard 16-bit big-endian word sum from `0x000200` to `romEnd`, patched at `0x00018E` (validated by the 32X internal ICD boot ROM).

#### Sega 32X CD Disc (`.iso` + `.cue`, `internal/rom/segacd.go`)

- Uses the standard Sega CD ISO-9660 Mode 1 + CUE layout (`LBA 0` `SEGADISCSYSTEM  ` header + region security block + `IP` + `SP`).
- Adds `SH2.BIN` (combined Master + Slave SDRAM image with a compact Chibiten header specifying Master/Slave entry PCs, VBRs, `.data` size, and `.bss` range) to the ISO-9660 root directory alongside `MAIN.BIN` and game data packs.
- At boot, `IP` checks `0xA130EC == "MARS"`. If absent, `IP` renders a built-in "Sega 32X Required" screen on the Mega Drive VDP instead of hanging. If present, `IP` asserts `ADEN=1`, instructs `SP` to load `SH2.BIN` into Word RAM, streams `SH2.BIN` from Word RAM into SH-2 SDRAM via the **68K-to-SH2 DREQ FIFO** (`0xA15106-0xA1510E`), and waits for Master (`"M_OK"`) and Slave (`"S_OK"`) in `COMM0`/`COMM1`.

---

## 2. Memory Maps, CPU Synchronization, and Real-Hardware Traps

### 2.1 Sega 32X Cartridge Memory Budgets

| Processor | Address Range | Size | Usage |
|---|---|---|---|
| **Main 68000** (7.67 MHz) | `0x880000-0x8FFFFF` | 512 KB | Fixed Cart ROM window (`ADEN=1, RV=0`) |
| | `0x900000-0x9FFFFF` | 1 MB | Banked Cart ROM window (`RegBankSet` `0xA15104` selects 1 MB slice 0..3) |
| | `0xA15100-0xA153FF` | 768 B | 32X Adapter, `COMM0-7`, DREQ FIFO, PWM, 32X VDP/CRAM (when `FM=0`) |
| | `0xFF0000-0xFFFFFF` | 64 KB | Main 68K WRAM (`.data`, `.bss`, stack, VDP DMA staging) |
| **Master & Slave SH-2** (23.01 MHz each) | `0x02000000-0x023FFFFF` (`0x22...` uncached) | 4 MB | Cartridge ROM (XIP `.text` and `.rodata`) |
| | `0x04000000-0x0401FFFF` (`0x24...` uncached) | 128 KB | Active Draw Framebuffer DRAM (`+0x20000` Overwrite Image) |
| | `0x06000000-0x0603FFFF` (`0x26...` uncached) | 256 KB | **Shared SDRAM** (Master/Slave `.data`/`.bss`/stacks, shared mailboxes, PWM DMA rings) |
| | `0x20004000-0x200043FF` | 1 KB | Uncached 32X System, `COMM0-7`, PWM, 32X VDP (`0x4100`), 32X CRAM (`0x4200`) |
| | `0x40000000-0x5FFFFFFF` | — | Associative Cache Purge space (16-byte line invalidation) |
| | `0xC0000000-0xC00007FF` | 2 KB | Per-CPU on-chip scratchpad RAM (when CCR split mode `TW=1`: 2 KB cache + 2 KB RAM) |
| **Z80** (3.58 MHz) | `0xA00000-0xA01FFF` | 8 KB | Z80 RAM (`.csb` FM/PSG driver, YM2612 + SN76489) |

### 2.2 Sega 32X CD Memory Budgets and Bus Topology

On **32X CD**, the cartridge slot is empty (`0x02000000` Cart ROM does not exist). The system operates as a 4-CPU (+Z80) pipeline with a strict bus boundary between the Sega CD side and the 32X side:

```text
  [CD-ROM] ──► [Sub-68K: 512 KB PRG-RAM, RF5C164 PCM, ASIC, _BURAM]
                      │
                      ▼ (256 KB Word RAM: 1M/1M or 2M via DMNA/RET)
               [Main-68K: 64 KB WRAM, MD VDP, Joypads, Z80]
                      │
                      ▼ (DREQ FIFO 0xA15106-0xA1510E + COMM0-7)
               [Master SH-2 + Slave SH-2: 256 KB SDRAM, 2x128 KB FB, PWM]
```

**32X CD SDRAM Budget (256 KB total, code + data + buffers)**:
Because SH-2 code cannot XIP from ROM on 32X CD, `s32x.MemoryPlan` enforces a hard 256 KB SDRAM budget covering:
- Resident SH-2 runtime + Master/Slave `.text` and `.rodata` (swappable per scene via DREQ overlays from ISO-9660).
- Master and Slave `.data`, `.bss`, and stacks (optionally placing hot stacks in each SH-2's 2 KB `0xC0000000` scratchpad).
- Uncached `FrameState` + mailbox rings (`0x26xxxxxx`, 16-byte aligned).
- PWM DMA double buffers (e.g. 2 x 1.5 KB for 22 kHz stereo at 60 Hz).

### 2.3 32X VDP Framebuffer Modes and SuperVDP Mixing

The 32X VDP provides two 128 KB DRAM framebuffers (`FB0`/`FB1`) swapped on VBlank via `FS` (`0x2000410A`), a 256-entry 15-bit BGR555 CRAM (`0x20004200`, format `T BBBBB GGGGG RRRRR`), a per-scanline Line Table (`0x04000000-0x040001FF`, 256 word offsets), and hardware Auto-Fill (`0x20004104-0x20004108`).

| Mode (`0x20004100` bits 1..0) | Pixel Format | Max Safe Resolution in 128 KB | Best Use Case |
|---|---|---|---|
| `0` — Blank | Pass-through | — | Pure Genesis VDP scenes |
| `1` — Packed Pixel | 8-bit index into 256-color BGR555 CRAM | `320x224` (71,680 B + 512 B line table) | Sprites, 2D layers, textured 3D, parallax |
| `2` — Direct Color | 15-bit BGR555 (`T BBBBB GGGGG RRRRR`) | **`320x200`** (128,000 B + 512 B line table) or `256x224` (114,688 B) | High-color art, lighting, gouraud 3D, cutscenes |
| `3` — RLE | `(count-1: u8, colorIdx: u8)` runs per scanline | `320x224` (variable size per line) | Flat-shaded polygons, vector art, compressed FMV |

**SuperVDP Mixing (`PRI` bit + `Through` bit)**:
- `PRI = 0` (`RegVDPMode` bit 7): Genesis VDP is in front; 32X pixels appear behind Genesis non-transparent pixels, or in front where the 32X pixel/CRAM entry sets `Through = 1` (bit 15).
- `PRI = 1`: 32X VDP is in front; Genesis VDP pokes through only where the 32X pixel/CRAM entry sets `Through = 1` (ideal for a crisp Genesis Plane A/Window HUD over a 32X framebuffer).

### 2.4 PWM Audio Architecture

- Registers: `RegPWMCtrl` (`0x20004030`), `RegPWMCycle` (`0x20004032`), `RegPWML` (`0x20004034`), `RegPWMR` (`0x20004036`), `RegPWMMono` (`0x20004038`).
- Sample rate is `23,011,360 Hz / (cycle - 1)` (e.g. `cycle = 1044` yields ~22,041 Hz with ~10 bits of effective pulse-width resolution; `cycle = 522` yields ~44.1 kHz at ~9 bits).
- **Recommended driver**: Slave SH-2 (or Master SH-2 DMAC Channel 1) feeds the 4-deep L/R hardware FIFOs via PWM DREQ interrupts from a double-buffered SDRAM ring (`~368` stereo sample pairs per 60 Hz frame at 22 kHz), mixed in hardware with Mega Drive YM2612 FM, SN76489 PSG, and (on 32X CD) RF5C164 PCM + Red Book CD-DA.

### 2.5 CPU Synchronization Rules

1. **VDP Ownership (`FM = 1`)**: Set `FM = 1` once during boot so SH-2s permanently own the 32X VDP and CRAM; Main-68K never touches `0xA15180+` after handoff.
2. **COMM Register Partitioning (`COMM0-COMM7`, 8 x 16-bit)**:
   - `COMM0` (`0x20004020`): Main-68K -> Master SH-2 command/frame sequence + pad bitmask trigger.
   - `COMM1` (`0x20004022`): Master SH-2 -> Main-68K ack / status (`"M_OK"` at boot).
   - `COMM2` (`0x20004024`): Master SH-2 -> Slave SH-2 job dispatch / frame barrier.
   - `COMM3` (`0x20004026`): Slave SH-2 -> Master SH-2 completion ack (`"S_OK"` at boot).
   - `COMM4-COMM7`: Inline payload arguments or 32X CD DREQ transfer length/checksum handshakes.
3. **Doorbell Interrupts**: Main-68K flips `INTM`/`INTS` (`0xA15102`) after updating `COMM0` to wake a sleeping SH-2 (`SLEEP` instruction) without busy-polling SDRAM. On real 32X silicon, SH-2 `0x20004002` is the Boot-ROM-only Standby Change Register (application writes prohibited), so Master-to-Slave dispatch writes `COMM2` (`0x20004024`) without touching `0x20004002`.
4. **Shared SDRAM Coherency**: Every cross-CPU struct (`FrameState`, mailboxes, job descriptors) lives in **uncached SDRAM (`0x26000000+`)** aligned to 16-byte cache lines. Bulk read-only buffers read through cached space (`0x06000000+`) must call `dma.Invalidate` before reading newly produced data.

### 2.6 Known Real-Hardware Traps

| Trap | Hardware Cause | Chibiten Mitigation |
|---|---|---|
| **SH-2 cache incoherency** | Two 4 KB caches with zero hardware snooping | Force shared mailboxes/flags onto `0x26xxxxxx`; emit `0x40000000` purge on `dma.Invalidate` |
| **320x224 Direct Color overflow** | `320 * 224 * 2 = 143,360 B > 131,072 B` (128 KB FB) | `s32x.FrameSurface` caps Direct Color at `320x200` (or `256x224`) at compile/init time unless `-unrestricted` |
| **`RV = 1` stalls both SH-2s** | Setting `RV = 1` (`0xA15107`) for 68K Cart-ROM VDP DMA freezes SH-2 ROM fetches | Keep `RV = 0` during gameplay; source MD VDP DMAs from Main WRAM (or Word RAM on 32X CD) |
| **32X CRAM active-display snow** | Writing `0x20004200` outside VBlank/HBlank corrupts scanout | Buffer palette writes in SDRAM and flush strictly inside VBlank before `Flip()` |
| **Framebuffer byte-write & Overwrite Image** | Normal FB (`0x24000000`) writes `0x00`; Overwrite Image (`0x24020000`) skips `0x00`/`0x0000`; byte writes incur DRAM RMW penalty | Expose explicit `BlitOpaque` (16-bit word writes to normal FB) vs `BlitTransparent` (Overwrite Image) |
| **Master/Slave bus thrashing** | Both SH-2s share one 16-bit SDRAM and FB DRAM bus | Keep hot loops in 4 KB cache / 2 KB `0xC0000000` scratchpad; partition FB writes by scanline band |
| **PWM FIFO underrun/overrun** | 4-sample hardware FIFO drops on full or clicks on empty | Drive PWM via SH-2 DMAC + PWM DREQ from a double-buffered SDRAM ring |
| **32X CD missing 32X hardware** | Booting a 32X CD disc on a bare Sega CD lacks `0xA15100` | `IP` checks `0xA130EC == "MARS"` and shows a clean MD VDP fallback screen |

---

## 3. Two-Tier API, Build Tags, Desktop Parity, and Verification

### 3.1 Build Tags and `target` Capabilities

Extend Chibiten's 3-axis build tags with zero breaking changes to Mega Drive or Sega CD:

- **Environment**: `chibiten_console` (`!chibiten_console` for Desktop/WASM)
- **Target platform**: `chibiten_target_md`, `chibiten_target_scd`, **`chibiten_target_32x`**, **`chibiten_target_32xcd`** (a `32xcd` build enables `chibiten_target_scd`, `chibiten_target_32x`, and `chibiten_target_32xcd` together)
- **CPU core**: `chibiten_cpu_m68k`, `chibiten_cpu_sub68k`, `chibiten_cpu_z80`, **`chibiten_cpu_sh2`**, **`chibiten_cpu_sh2_master`**, **`chibiten_cpu_sh2_slave`**

Add compile-time `const` flags on console (and runtime `var`s via `CHIBITEN_TARGET=32x|32xcd` on Desktop) to `github.com/danicat/chibiten/target`:
- `Has32X`, `HasSuperVDP`, `HasPWM`, `Is32X`, `Is32XCD`.

### 3.2 Tier-1 Portable APIs vs. Tier-2 `hw/32x`

| Tier | Package | Responsibility |
|---|---|---|
| **Tier-1 (Portable)** | `chibiten/s32x` | `MainApp[F]`, `MasterApp[F]`, `SlaveApp[F]` runtime; `MemoryPlan` 256 KB SDRAM validator; `FrameSurface` (Packed 8-bit, Direct 15-bit, RLE, `PRI`/`Through`, Auto-Fill `Clear`, `Flip`, line-table scroll) |
| **Tier-1 (Portable)** | `chibiten/audio/pwm` | Stereo PWM audio stream (`Init(sampleRate)`, `Submit(samples)`, `Volume`); compiles to SH-2 DMAC PWM driver on hardware and quantized `AudioMixer` synth on Desktop |
| **Tier-1 (Portable)** | `chibiten/bake` | New 32X asset formats: 256-color BGR555 palettes, 8-bit packed pixel sheets, 15-bit direct-color bitmaps, scanline RLE frames, and 11/22 kHz PWM audio banks |
| **Tier-2 (Escape Hatch)** | `chibiten/hw/32x` | Direct 68K (`0xA15100+`) and SH-2 (`0x20004000+`) register access, `COMM0-7`, DREQ FIFO (`68S`/`RV`), SH-2 `CCR`/cache purge/`0xC0000000` scratchpad, SH-2 DMAC, raw Framebuffer + Overwrite Image + Line Table pointers, raw PWM FIFO |

### 3.3 Honest-by-Default Desktop Ebitengine Parity

- **SuperVDP Compositor (`internal/host/ebiten/vdp_render.go`)**: Renders the existing Mega Drive VDP frame (BGR333) and composites the active 32X `FrameSurface` (BGR555) pixel-by-pixel according to `PRI` and `Through` bits. Enforces 128 KB framebuffer capacity (rejecting `320x224` Direct Color) and VBlank-only `Flip()` / CRAM updates by default (`-unrestricted` lifts caps for PC/Steam releases).
- **Frame-Locked PWM Synth (`internal/host/ebiten`)**: Adds a cycle-quantized stereo PWM channel inside `AudioMixer` locked to the 60 Hz frame step alongside YM2612, PSG, RF5C164, and CD-DA.
- **Deterministic Multi-CPU Runner**: Runs `MainApp`, `MasterApp`, and `SlaveApp` in lockstep per frame on Desktop, validating `MemoryPlan` budgets and copying `FrameState` by value so shared-memory aliasing bugs fail immediately without an emulator.

### 3.4 Headless Emulator Verification (`chibiten verify`)

Genesis Plus GX does **not** emulate Sega 32X. Chibiten's verification and run tooling will integrate **PicoDrive** and **ares**:

- **`chibiten verify` (`internal/mdtest/libretro`)**: Auto-select `picodrive_libretro` (`.dylib`/`.so`) whenever the target is `32x`/`32xcd` or the content path ends in `.32x`, while retaining `genesis_plus_gx_libretro` for Mega Drive and Sega CD. Supports identical `-frames`, `-input`, `-shot`, PNG capture, and audio RMS assertions.
- **`chibiten run` & `chibiten doctor`**: Detect `ares` (highest-accuracy 32X/32X CD emulator) and `retroarch` + `picodrive_libretro`, reporting missing 32X/CD core or BIOS setup clearly.

---

## 4. Phased Implementation Roadmap

Each milestone is independently testable and gated by headless `chibiten verify` runs in PicoDrive.

| Milestone | Scope & Key Deliverables | Verification Exit Gate |
|---|---|---|
| **M1: SH-2 Backend & `.32x` Bootloader** | Implement `internal/arch/sh2` (ISA encoder, regalloc, delay-slot scheduler, literal pools, linker), `internal/rom/s32x.go` (MARS `0x0003C0` header + checksum), 68K+SH-2 boot handshake (`M_OK`/`S_OK`), `-target 32x` in `compiler`/`cli`, and PicoDrive core discovery in `internal/mdtest/libretro`. | Pure-Go `.32x` ROM boots headlessly in PicoDrive, completes `M_OK`/`S_OK` handshake, and fills a solid BGR555 test color from Master SH-2. |
| **M2: 32X VDP Framebuffer & Desktop Parity** | Implement `hw/32x` VDP/CRAM/Auto-Fill primitives, Tier-1 `s32x.FrameSurface` (Packed 8-bit, Direct 15-bit `<=320x200`, RLE, `PRI`/`Through`, line-table scroll), `chibiten bake` BGR555/RLE formats, and Ebitengine SuperVDP compositor. | Automated pixel-parity test matches Desktop Ebitengine PNGs against PicoDrive PNGs across all three bitmap modes composited with Genesis Plane A/B. |
| **M3: Dual SH-2 Sync & `MemoryPlan`** | Implement `s32x.MainApp`/`MasterApp`/`SlaveApp` runtime, `s32x.MemoryPlan` 256 KB SDRAM validator, `COMM0-7` + `CMD` IRQ doorbells, uncached `0x26xxxxxx` mailboxes, `dma.Invalidate` purge lowering, and 68K-to-SH2 DREQ FIFO streaming. | Dual SH-2 split-band renderer (Master upper half, Slave lower half) verified headlessly in PicoDrive with zero cache-coherency artifacts. |
| **M4: Stereo PWM Audio & Mixer Parity** | Implement `hw/32x` PWM registers + SH-2 DMAC double-buffered PWM feeder, Tier-1 `chibiten/audio/pwm`, `chibiten bake` PWM sample encoding, and Ebitengine `AudioMixer` PWM synth. | `chibiten verify` confirms active PWM audio RMS with zero dropout frames mixed alongside YM2612 FM and SN76489 PSG. |
| **M5: 32X CD Target (`-target 32xcd`)** | Wire 4-CPU (+Z80) compilation (`Main-68K` + `Sub-68K` + `Master/Slave SH-2`), `SH2.BIN` ISO packaging + DREQ boot-loader from Word RAM to SDRAM, `"MARS"`-absent MD fallback screen, `chibiten_target_32xcd` build tags, and `chibiten.toml` `[s32x]` config. | Bootable 32X CD `.iso`/`.cue` streams assets via `ISO -> Sub-68K -> Word RAM -> DREQ -> SH-2 SDRAM` and passes PicoDrive headless video + audio verification. |
