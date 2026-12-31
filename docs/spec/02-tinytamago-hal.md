# Specification 02: TinyTamaGo Hardware Abstraction Layer (HAL)

## 1. Overview

`tinytamago` (`internal/hal`) is Chibiten's zero-allocation bare-metal hardware abstraction layer, adapting the `reg` MMIO and `dma` region design patterns of TamaGo for 64 KB RAM consoles without any Go heap, GC, or OS runtime dependencies.

TinyTamaGo provides:
1. Compiler-recognized fixed-width `reg` MMIO and CPU control intrinsics.
2. Static `dma` buffer pools with explicit cache `Clean` and `Invalidate` hooks.
3. Complete memory maps, register definitions, and low-level drivers for Sega Mega Drive (Milestone 1) plus Sega CD and Sega 32X expansion hardware (Milestone 2).

On desktop builds (`desktop` build tag), `tinytamago` is bypassed or backed by the host simulator; on hardware builds (`megadrive`, `megacd`, `mega32x`), `reg` and `dma` lower directly to native machine instructions and fixed physical addresses.

## 2. Bare-Metal `reg` Intrinsics (`internal/hal/reg`)

Memory-mapped hardware registers on Sega consoles are sensitive to access width, order, and side effects. For example, a 16-bit write to VDP control (`0xC00004`) configures a VDP register, whereas a 32-bit write sets a VRAM/CRAM/VSRAM transfer address, and reading VDP status clears pending VBlank/sprite-overflow flags.

### 2.1 Fixed-Width MMIO Primitives
The `reg` package exposes the following primitives, recognized directly by the Chibiten SSA IR and backend emitters:

```go
package reg

func Read8(addr uintptr) uint8
func Write8(addr uintptr, val uint8)

func Read16(addr uintptr) uint16
func Write16(addr uintptr, val uint16)

func Read32(addr uintptr) uint32
func Write32(addr uintptr, val uint32)
```

**Mandatory Compiler Guarantees**:
1. **No Elimination**: Every `Read*` and `Write*` call executes even if the returned value is unused (`_ = reg.Read16(vdpCtrl)`).
2. **No Reordering**: `reg` operations act as strict compiler memory barriers; the optimizer and register allocator must never reorder two `reg` accesses relative to each other or across `DisableInterrupts`, `EnableInterrupts`, `WaitVBlank`, or `dma` cache hooks.
3. **No Merging**: Two adjacent `Write16(0xC00004, a)` and `Write16(0xC00006, b)` must never be fused into a single `Write32`, and a `Write32` must never be split arbitrarily except where the target CPU bus natively sequences big-endian 16-bit halves (`MOVE.L` on 68000 writes upper word first, then lower word, which matches VDP 32-bit command expectation).
4. **No Widening or Narrowing**: `Read8`/`Write8` always emit byte transfers (`MOVE.B` on 68000, `MOV.B` on SH-2); `Read16`/`Write16` emit word transfers (`MOVE.W` / `MOV.W`); `Read32`/`Write32` emit longword transfers (`MOVE.L` / `MOV.L`).

### 2.2 CPU Control Intrinsics
```go
func Nop()
func DisableInterrupts() uint16
func EnableInterrupts(prev uint16)
func WaitVBlank()
```

- `Nop()`: Emits hardware `NOP` (1 instruction, used for joypad TH settle delays and bus timing). Must never be dead-code eliminated.
- `DisableInterrupts() uint16`: On 68000, reads the current Status Register (`MOVE.W SR, d0`) and sets interrupt mask level 7 (`ORI.W #$0700, SR` or `MOVE.W #$2700, SR`), returning the previous `SR`. On SH-2, saves `SR` and sets `IMASK` bits 7..4 to `0xF` (`0x00F0`).
- `EnableInterrupts(prev uint16)`: Restores the saved `SR` (`MOVE.W d0, SR` on 68000; `LDC r0, SR` on SH-2).
- `WaitVBlank()`: Suspends or polls safely until the next vertical blank interval:
  - On 68000: Uses VBlank interrupt handshake (`vblankFlag` set by level-6 VInt handler plus `STOP #$2000` with interrupts enabled, or VDP status bit 3 edge sync) so the CPU idles cleanly without missing frames.

## 3. Static `dma` Buffer Pools and Cache Hooks (`internal/hal/dma`)

Unlike standard TamaGo's heap-backed `dma` package (`container/list` + `map`), TinyTamaGo `dma` operates strictly on compile-time static memory pools with zero dynamic allocation.

### 3.1 Static Buffer Regions
A `dma.Pool` wraps a fixed-size `.bss` or shared-RAM backing array carved linearly or via fixed slot indices:

```go
type Region struct {
    Base uintptr
    Size uint32
}

func Clean(addr uintptr, size uint32)
func Invalidate(addr uintptr, size uint32)
```

**Target Staging Pools**:
- **Mega Drive WRAM Staging**: Pre-allocated WRAM buffers for VDP DMA transfers during VBlank:
  - SAT mirror: 640 bytes (80 sprites x 8 bytes)
  - HScroll mirror: 896 bytes (224 scanlines x 4 bytes)
  - Palette CRAM mirror: 128 bytes (4 palettes x 16 colors x 2 bytes)
  - VSRAM mirror: 80 bytes (40 words)
  - Dynamic tile/nametable ring staging queue: fixed compile-time capacity (e.g. 2 KB to 4 KB configurable by profile)
- **Sega CD Word RAM Pool**: Fixed 256 KB buffer (`2M` mode) or dual 128 KB ping-pong banks (`1M` mode) owned exclusively by one CPU at a time via `DMNA`/`RET` handoff.
- **Sega 32X Shared SDRAM Pool**: Fixed slots inside uncached (`0x26000000+`) or cached (`0x06000000+`) 256 KB SDRAM, aligned to 16-byte SH-2 cache lines.

### 3.2 Cache Coherency Hooks (`Clean` and `Invalidate`)
- **Motorola 68000 (`main68k`, `sub68k`)**: The base 68000 has no instruction or data cache. `dma.Clean` and `dma.Invalidate` emit zero instructions while acting as compiler memory barriers so buffered writes complete before hardware DMA or Gate Array handoffs.
- **Hitachi SH-2 (`sh2_master`, `sh2_slave`)**: Each SH-2 has a 4 KB 4-way set-associative cache with **no hardware cache snooping** between Master SH-2, Slave SH-2, and the 68000.
  - Note: SH-2 cache is write-through in normal cached mode, meaning `Clean` acts as a write-buffer/sync barrier while `Invalidate` is critical before reading data written by the other SH-2 or 68000!
  - `dma.Invalidate(addr, size)` issues associative cache purge writes (`0x40000000 | (addr & 0x1FFFFFF0)`) across covered 16-byte cache lines (or flips CCR cache purge bit for full invalidation on large regions) before reading from cached aliases (`0x06000000+`).
  - Cross-CPU mailboxes and lock-free flags should read/write through the **uncached** mirror (`0x26000000+` for SDRAM, `0x20004020+` for `COMM0-7`) so stale cache lines can never occur.

## 4. Sega Mega Drive Hardware Specification

### 4.1 Complete 68000 Memory Map (24-bit Address Space)

| Address Range | Size | Target / Function | Access Notes |
|---|---:|---|---|
| `0x000000-0x3FFFFF` | 4 MB | Cartridge ROM (`.text` and `.rodata`) | Read-only direct execution (XIP). Upper 2 MB (`0x200000+`) switchable with SRAM via `0xA130F1`. |
| `0x200001-0x3FFFFF` (odd) | up to 64 KB | Battery-backed Cartridge SRAM | 8-bit SRAM wired to D0..D7 (odd addresses only, stride `+2`). Unlocked via `0xA130F1`. |
| `0x400000-0x9FFFFF` | 6 MB | Expansion / Reserved / 32X ROM windows | Unused on standalone MD; mapped by 32X (`0x840000-0x9FFFFF`) or Sega CD Mode 1 (`0x400000-0x7FFFFF`). |
| `0xA00000-0xA01FFF` | 8 KB | Z80 Work RAM | Accessible to 68000 only while Z80 bus is granted (`0xA11100`) and reset released (`0xA11200`). |
| `0xA04000-0xA04003` | 4 B | YM2612 FM Sound Chip | Port I (`0xA04000`/`0xA04001`), Port II (`0xA04002`/`0xA04003`). Requires Z80 bus grant. |
| `0xA10000-0xA1001F` | 32 B | Version, Region, and I/O Controller Ports | Odd-byte register space (see Section 4.4). |
| `0xA11100-0xA11101` | 2 B | Z80 Bus Request (`BUSREQ`) | Write `0x0100` to request, `0x0000` to release; read bit 8 (`0` = bus granted). |
| `0xA11200-0xA11201` | 2 B | Z80 Reset (`RESET`) | Write `0x0000` to assert reset, `0x0100` to release reset. |
| `0xA12000-0xA120FF` | 256 B | Sega CD Gate Array & Comm Registers | Active when Sega CD attached. |
| `0xA130F1` | 1 B | Cartridge SRAM Bank / Protect Register | Bit 0: `1` enables SRAM over `0x200000+`; Bit 1: `1` write-protects SRAM. |
| `0xA14000-0xA14003` | 4 B | TMSS Security Register | Write `"SEGA"` (`0x53454741`) on hardware version `!= 0` before accessing VDP. |
| `0xA15100-0xA153FF` | 768 B | Sega 32X Adapter Control, COMM, and 32X VDP | Active when Sega 32X attached. |
| `0xC00000-0xC0001F` | 32 B | VDP Ports & SN76489 PSG | Canonical VDP/PSG window (mirrored in `0xC00000-0xDFFFFF`). |
| `0xFF0000-0xFFFFFF` | 64 KB | Main 68000 Work RAM (WRAM) | `.data`, `.bss`, DMA staging pools, and descending stack (`SP` init `0x00000000` or `0x01000000` wrapping to `0xFFFFFF`). |

### 4.2 VDP Ports and H40 (320x224) Non-Overlapping VRAM Layout

**VDP Ports**:
- `0xC00000` (`0xC00002` mirror): **VDP Data Port** (16-bit or 32-bit writes to VRAM, CRAM, VSRAM).
- `0xC00004` (`0xC00006` mirror): **VDP Control / Status Port** (read 16-bit status; write 16-bit register `0x8000 | (reg << 8) | val` or 32-bit address/DMA command).
- `0xC00008`: **HV Counter** (read-only 16-bit: high byte V-counter, low byte H-counter).
- `0xC00011`: **SN76489 PSG** (8-bit write only).

**Exact 64 KB (`0x0000-0xFFFF`) H40 (320x224) VRAM Layout**:

| VRAM Address Range | Size | Region | VDP Register Setting | Notes |
|---|---:|---|---|---|
| `0x0000-0xBFFF` | 48 KB | Tile Pattern Data (1,536 tiles x 32 B) | N/A | 8x8 4bpp tiles. Tile `0` (`0x0000-0x001F`) is permanently zeroed/blank. |
| `0xC000-0xCFFF` | 4 KB | Plane A Name Table (64 x 32 cells) | Reg 2 (`0x82`) = `0x30` | `0x30 << 10 = 0xC000`. |
| `0xD000-0xDFFF` | 4 KB | Window Name Table (64 x 32 cells) | Reg 3 (`0x83`) = `0x34` | `0x34 << 10 = 0xD000` (4 KB aligned; valid in H40 mode). |
| `0xE000-0xEFFF` | 4 KB | Plane B Name Table (64 x 32 cells) | Reg 4 (`0x84`) = `0x07` | `0x07 << 13 = 0xE000`. |
| `0xF000-0xF3FF` | 1 KB | Sprite Attribute Table (SAT, 80 sprites) | Reg 5 (`0x85`) = `0x78` | `0x78 << 9 = 0xF000` (640 B active + 384 B padding to 1 KB boundary). |
| `0xF400-0xFBFF` | 2 KB | Unallocated / Reserved Gap | N/A | Strictly unallocated to guarantee zero collision with SAT or HScroll. |
| `0xFC00-0xFFFF` | 1 KB | Horizontal Scroll Table (HScroll) | Reg 13 (`0x8D`) = `0x3F` | `0x3F << 10 = 0xFC00` (896 B used for 224 scanlines x 4 B). |

**Baseline H40 VDP Register Configuration**:
- Reg 0 (`0x80`): `0x04` (Palette bits enabled; HInt off by default, `0x14` when HInt enabled)
- Reg 1 (`0x81`): `0x74` (Display on, VInt on, DMA on, V28 = 224 lines NTSC; `0x34` while display blanked during init)
- Reg 2 (`0x82`): `0x30` (Plane A = `0xC000`)
- Reg 3 (`0x83`): `0x34` (Window = `0xD000`)
- Reg 4 (`0x84`): `0x07` (Plane B = `0xE000`)
- Reg 5 (`0x85`): `0x78` (SAT = `0xF000`)
- Reg 7 (`0x87`): `0x00` (Backdrop color: palette 0, index 0)
- Reg 10 (`0x8A`): `0xFF` (HInt scanline counter)
- Reg 11 (`0x8B`): `0x03` (Full VScroll + per-line HScroll; `0x00` for full-screen HScroll)
- Reg 12 (`0x8C`): `0x81` (H40 mode: 40 tiles = 320 px wide, shadow/highlight off, no interlace)
- Reg 13 (`0x8D`): `0x3F` (HScroll table = `0xFC00`)
- Reg 15 (`0x8F`): `0x02` (Auto-increment = 2 bytes per VDP data write)
- Reg 16 (`0x90`): `0x01` (Scroll plane size: 64 cells wide x 32 cells tall = 512 x 256 px)
- Reg 17 (`0x91`): `0x00` (Window H position disabled)
- Reg 18 (`0x92`): `0x00` (Window V position disabled)

**Separate VDP Memories (Outside 64 KB VRAM)**:
- **CRAM (Color RAM)**: 128 bytes (64 words = 4 palettes x 16 colors). Word format is BGR333 in bits 11..9 (Blue), 7..5 (Green), 3..1 (Red): `0000 BBB0 GGG0 RRR0`.
- **VSRAM (Vertical Scroll RAM)**: 80 bytes (40 words = 20 two-tile columns x {Plane A VScroll, Plane B VScroll}).

**VDP DMA Rules**:
- 68k-to-VDP DMA transfers word counts (`lenWords`) from source address `(src >> 1)`.
- Source buffers must never cross a 128 KB (`0x20000`) bank boundary (`CHB` / linker / HAL validation).
- The final 16-bit write to `0xC00004` that triggers a 68k-to-VDP DMA transfer must originate from WRAM (stored in a RAM variable or executed from a small RAM stub) to avoid hardware revision VDP DMA lockups.

### 4.3 Joypad Protocol (3-Button and 6-Button)
Port 1 uses Data `0xA10003` and Control `0xA10009`; Port 2 uses Data `0xA10005` and Control `0xA1000B`.

**Initialization**: Write `0x40` to Control (`0xA10009` / `0xA1000B`), configuring `TH` (bit 6) as output and bits 5..0 as active-low inputs (`0` = pressed, `1` = released).

**Frame Read Sequence** (executed once per frame during VBlank, starting from idle `TH = 1`, separated by at least 2 `reg.Nop()` calls between write and read):
1. Write `0x00` (Edge 1, `TH = 0`), read Data: bits 5..0 = `Start, A, 0, 0, Down, Up`. Verify bits 3..2 are `00` (Sega pad present).
2. Write `0x40` (Edge 2, `TH = 1`), read Data: bits 5..0 = `C, B, Right, Left, Down, Up`.
3. Write `0x00` (Edge 3, `TH = 0`), read Data (ignore).
4. Write `0x40` (Edge 4, `TH = 1`), read Data (ignore).
5. Write `0x00` (Edge 5, `TH = 0`), read Data: if lower nibble `bits 3..0 == 0x0`, a 6-button controller may be present.
6. Write `0x40` (Edge 6, `TH = 1`), read Data: bits 3..0 = `Mode, X, Y, Z` (active-low).
7. Write `0x00` (Edge 7, `TH = 0`), read Data: if lower nibble `bits 3..0 == 0xF`, the 6-button read from Edge 6 is confirmed valid! Otherwise treat controller as 3-button (`Mode, X, Y, Z` forced released).
8. Write `0x40` (Edge 8, `TH = 1`) to return the pad to idle before the next frame.

### 4.4 Audio Hardware (SN76489 PSG and YM2612 FM)
- **SN76489 PSG (`0xC00011`)**: Byte-write port.
  - 3 square-wave tone channels (`ch = 0..2`, 10-bit divider `N`, frequency `f = 3579545 / (32 * N)` NTSC) and 1 noise channel (`ch = 3`, periodic/white + shift rate).
  - Latch/Data byte (`1 cc t dddd`): sets channel `cc` (0..3), type `t` (`0` frequency/noise, `1` attenuation 4-bit where `0xF` = silent).
  - Boot silence sequence writes `0x9F, 0xBF, 0xDF, 0xFF` to `0xC00011`.
- **YM2612 FM (`0xA04000-0xA04003`)**:
  - 6 FM channels (4 operators each), with Channel 6 supporting 8-bit PCM DAC mode (`reg 0x2B` bit 7 = `1`, sample data to `reg 0x2A`).
  - Before any 68000 write to `0xA04000-0xA04003`: request Z80 bus (`reg.Write16(0xA11100, 0x0100)`), release Z80 reset (`reg.Write16(0xA11200, 0x0100)`), poll bit 8 of `0xA11100` until `0`, poll bit 7 of `reg.Read8(0xA04000)` until `0` (YM2612 not busy), write register address then data, and release Z80 bus (`reg.Write16(0xA11100, 0x0000)`).

### 4.5 Battery-Backed SRAM (`0xA130F1` and `0x200001+`)
Standard cartridges map 8-bit static RAM on the lower data bus (`D0..D7`) at odd byte addresses starting at `0x200001` (stride `+2` per stored byte: byte `i` resides at `0x200001 + i*2`).

- **Unlock for Read/Write**: `reg.Write8(0xA130F1, 0x01)` (bit 0 = `1` maps SRAM over `0x200000+`; bit 1 = `0` enables writes).
- **Lock / Restore ROM**: `reg.Write8(0xA130F1, 0x00)` (or `0x03` to keep mapped read-only).
- For cartridges exceeding 2 MB of ROM, code executing above `0x200000` must never read ROM while `0xA130F1` bit 0 is set; the HAL `Save` driver must execute SRAM copy routines from WRAM or below `0x200000`.

## 5. Sega CD Expansion Hardware Specification (Milestone 2)

Sega CD adds a second Motorola 68000 (12.5 MHz Sub-CPU), high-capacity RAM, PCM audio, hardware graphics scaling/rotation, Backup RAM, and optical disc streaming behind the `0xA12000` Gate Array.

### 5.1 Gate Array and Communication Registers (`0xA12000-0xA12033`)
- **Main-CPU view**: `0xA12000-0xA12033`. **Sub-CPU view**: `0xFF8000-0xFF8033`.
- **`0xA12000` (Reset / BusReq / INT2)**: Controls Sub-CPU reset (`SRES`), bus request (`SBRQ`), and `IFL2` (Main-CPU triggers Level 2 interrupt on Sub-CPU as a mailbox doorbell).
- **`0xA12002` (Memory Mode / Word RAM Control)**:
  - `BK1:BK0` (bits 7..6): Selects which 128 KB bank of 512 KB PRG-RAM appears in Main-CPU window (`0x020000-0x03FFFF` in CD boot Mode 2, `0x420000-0x43FFFF` in Cart Mode 1).
  - `MODE` (bit 2): `0` = 2M mode (single 256 KB buffer), `1` = 1M mode (two 128 KB ping-pong banks).
  - `DMNA` (bit 1) and `RET` (bit 0): Atomic ownership handshake between Main-CPU and Sub-CPU for Word RAM.
- **`0xA1200E` / `0xA1200F` (Comm Flags)**: Main-CPU writes `0xA1200E` (8-bit); Sub-CPU writes `0xA1200F` (8-bit); both CPUs read both bytes.
- **`0xA12010-0xA1201F` (`COMCMD0-7`)**: 8 x 16-bit registers written by Main-CPU, read by Sub-CPU.
- **`0xA12020-0xA1202F` (`COMSTAT0-7`)**: 8 x 16-bit registers written by Sub-CPU, read by Main-CPU.

### 5.2 Sub-CPU Memory and Coprocessors
- **512 KB PRG-RAM**: `0x000000-0x07FFFF` on Sub-CPU bus. Holds Sub-CPU `.text`, `.rodata`, `.data`, `.bss`, stack, and Sega CD BIOS work area (`0x000000-0x005FFF`).
- **256 KB Word RAM**:
  - **2M Mode**: Entire 256 KB mapped exclusively to either Main-CPU (`0x200000-0x23FFFF` CD boot / `0x600000-0x63FFFF` Cart Mode 1) or Sub-CPU (`0x080000-0x0BFFFF`). Required for the Rotation/Scaling ASIC.
  - **1M Mode**: Two 128 KB banks simultaneously split between Main-CPU (`0x200000-0x21FFFF` / `0x600000-0x61FFFF`) and Sub-CPU (`0x0C0000-0x0DFFFF`), swapped on `RET` toggle for lock-free double-buffered tile streaming.
- **RF5C164 8-Channel PCM (`0xFF0000-0xFF001F` Sub-CPU)** and **64 KB PCM Wave RAM** (mapped in 4 KB banks at `0xFF2000-0xFF3FFF` Sub-CPU): Provides 8 independent 8-bit sign-magnitude wave channels at ~32.55 kHz with per-channel envelope, pan, and loop pointers.
- **Graphics Rotation/Scaling ASIC (`0xFF8058-0xFF8066` Sub-CPU)**: Hardware affine stamp renderer reading 16x16 or 32x32 stamp maps and trace-vector tables inside 2M Word RAM, outputting packed VDP-order tile columns ready for Main-CPU VDP DMA upon Word RAM handoff.
- **Backup RAM**: Internal 8 KB battery/supercap-backed RAM (plus optional external Backup RAM cartridge) accessed through Sub-CPU Sega CD BIOS (`_BRMINIT`, `_BRMREAD`, `_BRMWRITE`, `_BRMSTAT`).
- **CD-ROM & CD-DA Streaming**: Sub-CPU drives the CDC/CDD controller via Sega CD BIOS calls to stream 2,048-byte ISO-9660 data sectors into Word RAM / PRG-RAM and trigger Red Book CD-DA audio playback/looping mixed natively in hardware.

## 6. Sega 32X Expansion Hardware Specification (Milestone 2)

Sega 32X pairs the base Mega Drive 68000 and VDP with two 23 MHz Hitachi SH-2 32-bit RISC CPUs, 256 KB shared SDRAM, dual 128 KB high-color overlay framebuffers, and stereo PWM audio.

### 6.1 Adapter Control and Communication Registers
Mapped at `0xA15100-0xA153FF` on 68000 and `0x20004000-0x200043FF` (uncached I/O) on both SH-2s:

- **`0xA15100` (`0x20004000`) Adapter Control**:
  - `ADEN` (bit 0): Enables 32X hardware.
  - `RES` (bit 1): Resets Master and Slave SH-2 when `0`; releases when `1`.
  - `FM` (bit 15): Grants 32X VDP and 256-entry Palette CRAM access to SH-2 (`1`) or 68000 (`0`).
- **`0xA15102` Interrupt Control (Main-68K only)**: Triggers CMD interrupt (`INTM`/`INTS`) on Master and/or Slave SH-2 as a doorbell wakeup (SH-2 `0x20004002` is the Boot-ROM-only Standby Change Register and must not be written by applications).
- **`0xA15104` Bank Set**: Maps a 1 MB Cartridge ROM slice into `0x900000-0x9FFFFF` for 68000.
- **`0xA15106-0xA1510E` DREQ DMA FIFO**: Streams data from 68000 / Cart ROM to SH-2 DMAC when `RV` (`0xA15107` bit 0) allows MD ROM access.
- **`0xA15120-0xA1512E` (`0x20004020-0x2000402E`) `COMM0-COMM7`**: Eight 16-bit shared communication registers visible to 68000, Master SH-2, and Slave SH-2 for v2 mailbox doorbells and boot handshakes.

### 6.2 Dual Hitachi SH-2 Memory Map and Cache Architecture
Both Master SH-2 and Slave SH-2 run at 23.01 MHz (NTSC) with a 4 KB 4-way set-associative on-chip cache (16-byte lines, no hardware coherency across CPUs). Physical addresses use bits 31..29 to select cache behavior:

| SH-2 Cached Address | SH-2 Uncached Address | Size | Target |
|---|---|---|---|
| `0x02000000-0x023FFFFF` | `0x22000000-0x223FFFFF` | 4 MB | Cartridge ROM (read-only `.text` / `.rodata` XIP) |
| `0x04000000-0x0401FFFF` | `0x24000000-0x2401FFFF` | 128 KB | Active Draw Framebuffer DRAM (`0x04020000`/`0x24020000` overwrite image) |
| `0x06000000-0x0603FFFF` | `0x26000000-0x2603FFFF` | 256 KB | Shared SDRAM (`.data`, `.bss`, stacks, cross-CPU mailboxes) |
| N/A | `0x20004000-0x200043FF` | 1 KB | 32X System, `COMM0-7`, PWM, and 32X VDP / CRAM registers |
| `0x40000000-0x5FFFFFFF` | N/A | N/A | Associative Cache Purge space (writes invalidate matching cache lines) |
| `0xC0000000-0xC0000FFF` | N/A | 4 KB | On-chip Data Array (when split 2 KB cache + 2 KB per-CPU scratchpad stack) |

### 6.3 32X Overlay Framebuffers and PWM Audio
- **Dual 128 KB Framebuffers (`0xA15180-0xA1518B` / `0x20004100-0x2000410B`)**:
  - Double-buffered: one 128 KB buffer is scanned out by the 32X VDP while the SH-2s render into the second 128 KB buffer, swapped via the Framebuffer Control `FS` bit during VBlank.
  - **Overwrite Image (`+0x20000`)**: Writing `0x00` (in 8-bit) or `0x0000` (in 15-bit) to the overwrite alias skips the write, leaving existing pixels untouched for fast transparent sprite/effect compositing.
  - **Bitmap Modes (`0xA15180` bits 1..0)**:
    - `0`: Blank (MD VDP passes through untouched).
    - `1`: **8-bit Packed Pixel** (1 byte per pixel indexing a 256-entry 15-bit BGR555 32X CRAM palette at `0x20004200`).
    - `2`: **15-bit Direct Color** (2 bytes per pixel: `P BBBBB GGGGG RRRRR`; bit 15 `P` selects priority over/under MD VDP).
    - `3`: **Run-Length Encoded (RLE)** (per-scanline compressed color runs).
- **PWM Audio (`0xA15130-0xA15138` / `0x20004030-0x20004038`)**:
  - Registers: `PWM Control` (`0x4030`), `Cycle` (`0x4032`), `L-ch Pulse Width` (`0x4034`), `R-ch Pulse Width` (`0x4036`), `Mono Pulse Width` (`0x4038`).
  - Driven via SH-2 internal DMAC or timer interrupt feeding 4-deep hardware FIFOs at sample rates up to ~22-44 kHz mixed cleanly with Mega Drive YM2612 FM and SN76489 PSG.
