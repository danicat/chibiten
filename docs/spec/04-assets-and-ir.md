# Specification 04: Unified Asset Baking, Typed SSA IR, and Native Codegen

## 1. Milestone 2 `chibiten bake` Unified Asset Manifest

`chibiten bake` compiles source art, maps, and audio into hardware-native binary tables indexed by strongly typed `AssetID` constants. Every target (desktop Ebitengine, Mega Drive ROM, Sega CD ISO, and Sega 32X) consumes the same generated Go manifest (`assets_gen.go`) and identical packed tile/palette/audio payloads.

### 1.1 Supported Inputs and Manifest Schema
A project declares an asset manifest (`assets/manifest.json`) listing logical assets and target budget constraints:

| Input Format | Role | Baked Output |
|---|---|---|
| **PNG** (`.png`) | Tilesets, sprite sheets, anime cutscene panels, 32X overlay art | 4bpp 8x8 deduplicated VDP tiles + BGR333 palettes (or 8-bit/15-bit 32X frames) |
| **JSON** (`.json`) | Sprite frame bounds, hitboxes, animation timelines, cutscene captions | Packed static structs (`.rodata`) |
| **Tiled** (`.tmj` / `.tmx`) | Level maps (Plane A, Plane B, Window, collision grid, entity spawns) | Deduplicated `uint16` VDP `Cell` nametables + collision bitmasks |
| **VGM** (`.vgm` / `.vgz`) | Chiptune BGM and FM/PSG SFX | Stripped stream tables for YM2612 + SN76489 playback |
| **WAV** (`.wav`) | Voice clips, SFX, PCM instruments, CD-DA tracks | 8-bit PCM for YM2612 DAC / Sega CD RF5C164 / 32X PWM, or Red Book CD-DA track table |

### 1.2 Compile-Time Validation and Tile Deduplication
`chibiten bake` fails fast on any asset budget violation before compilation starts:

1. **BGR333 Quantization and Palette Fit**:
   - Converts RGBA pixels to 9-bit BGR333 (`0..7` per channel).
   - Verifies each 8x8 tile uses at most 15 opaque colors from its assigned `PaletteID` (`0..3`), reserving index `0` for transparency. Any tile exceeding palette limits reports the exact image filename, `(x, y)` tile coordinate, and offending colors.
2. **Canonical 8x8 Tile Deduplication**:
   - Slices art and Tiled layers into 8x8 4bpp tiles (32 bytes each).
   - Computes hashes across four orientations per tile: identity, `HFlip`, `VFlip`, and `HFlip | VFlip`.
   - Emits unique tiles only once, automatically encoding flip flags into `chibiten.Cell` (`uint16`) nametable entries, and enforces Tile `0` as blank.
3. **VRAM Budget Verification**:
   - Checks that total active tiles per declared scene group fit inside `<= 1,536` VDP tiles (`48 KB` VRAM `0x0000-0xBFFF`). Overflow fails the build immediately.

### 1.3 Target-Specific Emission from Unified `AssetID`
- **Generated Go Interface (`assets_gen.go`)**: Exports typed `AssetID` constants (`AssetStage1Map`, `AssetHeroineYukoSheet`, `AssetStage1BGM`, etc.) and lookup accessors (`TileSet(id)`, `TileMap(id)`, `Palette(id)`, `AudioStream(id)`).
- **Mega Drive / 32X ROM**: Emits zero-copy `.rodata` Go byte/uint16 slices placed directly in Cartridge ROM (`0x000000+`), incurring zero WRAM copy overhead.
- **Sega CD ISO**: Emits an ISO-9660 file layout plus a static `.rodata` sector index table (`{LBA uint32, ByteSize uint32, TileCount uint16}`) so `CDStorage` streams identical baked chunks into Word RAM / PCM RAM.
- **Desktop Ebitengine**: Embeds or loads the exact same baked `.bin` pack files via `go:embed`, ensuring desktop renders the exact deduplicated tiles and BGR333 palettes as console hardware.

## 2. Chibiten Typed SSA IR

All Strict Hardware Go code lowers from `go/packages` and `go/types` into Chibiten's target-independent typed SSA IR before architecture-specific code generation.

### 2.1 Program and Multi-CPU Seam
Even though Milestone 1 compiles only a single `main68k` unit, the top-level IR structurally models multi-CPU execution from day one:

```go
type CoreID uint8

const (
    CoreMain68K CoreID = iota
    CoreSub68K
    CoreSH2Master
    CoreSH2Slave
    CoreZ80 // Reserved future audio target
)

type Program struct {
    Target    TargetProfile
    Units     []*CPUUnit
    Mailboxes []*Mailbox
}

type CPUUnit struct {
    Core       CoreID
    Entry      *Func
    InitFuncs  []*Func
    Funcs      []*Func
    Rodata     []*Global // Read-only constants, strings, baked tables
    Data       []*Global // Initialized RW globals (copied ROM -> RAM at boot)
    BSS        []*Global // Zero-initialized RW globals (cleared at boot)
    StackBytes uint32
}

type Mailbox struct {
    ID           uint16
    Name         string
    ElemType     Type
    ElemSize     uint32
    Capacity     uint32
    Producer     CoreID
    Consumer     CoreID
    SharedAddr   uint32 // Word RAM or uncached 32X SDRAM address
    DoorbellReg  uint32 // 0xA1200E+ (MCD) or 0xA15120+ COMM0-7 (32X)
    DoorbellIRQ  uint8  // Optional wakeup interrupt vector
}
```

### 2.2 Explicit Segment Separation (`.rodata`, `.data`, `.bss`)
Every package global is classified strictly during IR lowering:
- **`.rodata`**: Immutable `const` tables, baked assets, string byte payloads, and read-only globals proven never written (or tagged immutable). On Mega Drive and 32X, `.rodata` stays in Cartridge ROM at zero WRAM cost.
- **`.data`**: Mutable globals with non-zero initializers. Stored in ROM load image and copied to RAM by CRT0 before `init()` / `main()`.
- **`.bss`**: Zero-initialized mutable globals and entity arrays. Zeroed in RAM by CRT0 without consuming ROM image bytes.

### 2.3 Typed SSA Value and Instruction Set
- **IR Types**: `Tvoid`, `Tbool`, `Ti8`, `Tu8`, `Ti16`, `Tu16`, `Ti32`, `Tu32`, `Tptr(elem)`, `Tstruct(fields)`, `Tarray(len, elem)`. Note that `fixed.FromFloat` calls are already folded to `Ti32`/`Ti16` constants and `chibiten.Game` interfaces are already devirtualized prior to SSA emission.
- **Blocks and Phi/Block Parameters**: Control-flow graph of basic blocks (`Entry`, `If`/`Br`, `Switch`, `Ret`, `Trap`) with explicit SSA value definitions and block parameters/phi nodes.
- **Memory & Arithmetic Ops**:
  - `Add`, `Sub`, `Mul`, `Div`, `Mod`, `And`, `Or`, `Xor`, `Shl`, `Shr`, `Sar`, `Cmp` (explicitly parameterized by width `8/16/32` and signedness).
  - `Load`, `Store`, `AddrGlobal`, `AddrLocal`, `StructField`, `ArrayIndex` (with optional static bounds trap).
- **HAL and Multi-CPU Intrinsics**:
  - `MMIORead8/16/32(addr)`, `MMIOWrite8/16/32(addr, val)` (pinned with side-effect memory tokens preventing elimination, merging, widening, or reordering).
  - `CpuNop`, `CpuDisableIRQ`, `CpuEnableIRQ`, `CpuWaitVBlank`.
  - `CacheClean(addr, size)`, `CacheInvalidate(addr, size)`.
  - `MailboxSend(mb, val)`, `MailboxRecv(mb)`, `MailboxTryRecv(mb) -> (val, ok)` (lowered in v2 to SPSC ring-buffer head/tail updates + comm-register doorbells).

## 3. Pure-Go Motorola 68000 ABI and Codegen (`main68k`, `sub68k`)

Chibiten translates the `CPUUnit` SSA IR directly into native MC68000 machine code bytes in pure Go (no `m68k-elf-gcc`, no LLVM, no external assembler).

### 3.1 Strict MC68000 Instruction Set Constraint
- Target ISA is strictly base **Motorola 68000** (`68000` user + supervisor startup mode).
- **Zero 68020+ instructions**: The encoder explicitly omits and forbids `BRA.L`, `BSR.L`, `Bcc.L` (68020 32-bit displacements), `MULS.L`, `MULU.L`, `DIVS.L`, `DIVU.L`, `CAS`, `CAS2`, `EXTB.L`, `BF*` bitfields, and scaled-index addressing.

### 3.2 Data Alignment and Calling Convention (ABI)
- **Alignment**: Multi-byte memory accesses (`16-bit` word, `32-bit` longword, pointers) on base 68000 require **even (2-byte) alignment**; odd-word/longword accesses raise an Address Error exception. Struct fields of size >= 2 align to 2 bytes; stack pushes always maintain even alignment (`byte` values occupy a 2-byte stack slot).
- **Register Partition**:
  - `A7` (`SP`): Hardware Stack Pointer (grows downward from `0x00000000` / `0xFFFFFF` wrap on MD).
  - `A6` (`FP`): Frame Pointer established via `LINK A6, #-frameSize` on prologue and torn down via `UNLK A6` on epilogue.
  - **Caller-Saved (Volatile)**: `D0`, `D1`, `A0`, `A1`. Scalar return values return in `D0` (`8/16/32-bit`); pointers return in `A0` (and `D0` mirrored when passed as `uintptr`); multi-word structs return via hidden caller-allocated `A0`/`(SP)` pointer.
  - **Callee-Saved (Non-Volatile)**: `D2-D7`, `A2-A5`. Functions save only the subset of callee-saved registers they allocate, using `MOVEM.L <regmask>, -(A7)` in prologue and `MOVEM.L (A7)+, <regmask>` before `UNLK A6` / `RTS`.
- **Arguments**: Passed on the stack (2 bytes for `bool`/`i8`/`u8`/`i16`/`u16`, 4 bytes for `i32`/`u32`/`ptr`, value-copied for small structs), popped cleanly after call or indexed via positive offsets from `A6` (`8(A6)` onward).
- **Calls and Branches**:
  - Function calls emit `JSR abs.l` (absolute 32-bit address resolved by Chibiten's pure-Go linker, valid across the full 4 MB ROM; `BSR.W` emitted as a peephole optimization only when the signed 16-bit PC offset fits `[-32768, +32766]`).
  - Intra-function conditional/unconditional branches use `Bcc.W` / `BRA.W` (`+-32 KB` per function).

### 3.3 Arithmetic, Soft Math, and MMIO Lowering
- **16-bit Hot Paths (`int16` / `uint16`)**:
  - `+`, `-`, `&`, `|`, `^`, shifts lower to single `ADD.W`, `SUB.W`, `AND.W`, `OR.W`, `EOR.W`, `LSL.W`/`ASR.W` instructions.
  - `*`, `/`, `%` on `int16`/`uint16` lower directly to native `MULS.W`, `MULU.W`, `DIVS.W`, `DIVU.W`.
- **32-bit Soft Math (`int32` / `uint32`)**:
  - `+`, `-`, shifts, bitwise ops lower to native 32-bit `ADD.L`, `SUB.L`, etc.
  - `32-bit` multiply, divide, and modulo lower to pure-Go-emitted 68000 runtime library routines (`__mulsi3`, `__divsi3`, `__udivsi3`, `__modsi3`, `__umodsi3`) implemented via 16-bit partial `MULU.W` products and binary shift-subtract division.
- **MMIO Lowering**:
  - `MMIORead8/16/32` and `MMIOWrite8/16/32` emit exact `MOVE.B`, `MOVE.W`, `MOVE.L` instructions targeting the MMIO register address (`An` indirect or `abs.l`), keeping fixed access width and exact program order.
  - `CpuDisableIRQ` emits `MOVE.W SR, D0` + `MOVE.W #$2700, SR`; `CpuEnableIRQ` emits `MOVE.W D0, SR`.
  - `CpuWaitVBlank` clears a WRAM `vblankFlag`, executes `STOP #$2000` (with VBlank interrupt enabled at Level 6) in a loop until `vblankFlag != 0`.

### 3.4 Mega Drive Boot ROM Layout, TMSS, Hardware Init, and Checksum Patching
Chibiten's pure-Go ROM packager constructs a complete bootable `.md` / `.bin` image:

1. **68000 Exception Vector Table (`0x000000-0x0000FF`)**:
   - `0x000000`: Initial SSP (`0x00000000`, so first push wraps cleanly to `0xFFFFFF`/`0xFFFFFC` top of WRAM).
   - `0x000004`: Initial PC (`_start`).
   - `0x000008-0x000064`: Bus Error, Address Error, Illegal Instruction, Zero Divide, etc., pointing to fatal halt/diagnostic trap handlers.
   - `0x000068`: Level 2 External Interrupt (`EXT_INT`, optional pad/modem/Sega CD).
   - `0x000070`: Level 4 Horizontal Blank Interrupt (`H_INT`, `RTE` by default or user scanline handler).
   - `0x000078`: Level 6 Vertical Blank Interrupt (`V_INT`, sets `vblankFlag` and triggers scheduled VBlank flag / audio tick, then `RTE`).
2. **Standard SEGA Cartridge Header (`0x000100-0x0001FF`)**:
   - `0x000100`: Console string `"SEGA MEGA DRIVE "` (16 bytes).
   - `0x000110-0x00017F`: Copyright, Domestic Title, Overseas Title, Serial Number.
   - `0x00018E`: 16-bit ROM Checksum (patched after linking).
   - `0x000190`: I/O support (`"J6              "` for 3/6-button joypads).
   - `0x0001A0-0x0001A7`: ROM Start (`0x00000000`) and ROM End (patched to `romLen - 1`).
   - `0x0001A8-0x0001AF`: WRAM Start (`0x00FF0000`) and End (`0x00FFFFFF`).
   - `0x0001B0-0x0001BB`: Optional SRAM descriptor (`"RA"`, flags `0xF820` odd-byte battery SRAM, start `0x00200001`, end `0x0020FFFF`).
   - `0x0001F0`: Region support (`"JUE             "`).
3. **CRT0 Hardware Boot Stub (`_start` at `0x000200`)**:
   - **TMSS Unlock**: Read `0xA10001`; if `(ver & 0x0F) != 0`, write `0x53454741` (`"SEGA"`) to `0xA14000`.
   - **SN76489 PSG Silence**: Write bytes `0x9F`, `0xBF`, `0xDF`, `0xFF` to `0xC00011`.
   - **Z80 Halt**: Write `0x0100` to `0xA11100` (`BUSREQ`), write `0x0000` to `0xA11200` (`RESET` assert), optionally clear Z80 RAM `0xA00000-0xA01FFF` / load safe idle loop (`0xF3, 0x18, 0xFE` `DI; JR $`), release `RESET` (`0x0100` to `0xA11200`) or keep bus held safely.
   - **VDP Baseline Init**: Write baseline H40 registers (`Reg 0..23`), zero VRAM/CRAM/VSRAM via VDP fills.
   - **RAM Initialization**: Copy `.data` section from ROM to WRAM; zero `.bss` section in WRAM.
   - **Enter Go Code**: Enable interrupts (`MOVE.W #$2000, SR`), execute package `init()` calls, call `main.main`, and halt cleanly if `main.main` returns.
4. **Checksum Patching**:
   - Pad ROM size up to even word boundary (minimum 512 bytes / valid cart size), compute the unsigned 16-bit sum of all big-endian 16-bit words from `0x000200` through `romEnd`, and write the resulting 16-bit checksum to `0x00018E` (and `romEnd` to `0x0001A4`).

## 4. Hitachi SH-2 Expansion Codegen (`sh2_master`, `sh2_slave`, Milestone 2)

For Sega 32X (`ProfileM32X`), Chibiten compiles `CoreSH2Master` and `CoreSH2Slave` `CPUUnit` graphs directly into big-endian Hitachi SH-2 machine code.

### 4.1 Fixed-Width 16-Bit Encoding and Calling Convention
- Every SH-2 instruction is exactly 2 bytes (16-bit big-endian), naturally 2-byte aligned.
- **Register Partition**:
  - `R15` (`SP`): Stack pointer (4-byte aligned, grows downward in SDRAM `0x06000000+` or data array scratchpad `0xC0000000+`).
  - `R14` (`FP`): Optional frame pointer.
  - `R0`: Scratch / accumulator / `MOV @(disp,GBR)` base / return value.
  - `R1-R3`: Scratch / caller-saved.
  - `R4-R7`: First four 32-bit arguments (caller-saved), remaining args on stack.
  - `R8-R13`: Callee-saved registers (`MOV.L Rn, @-R15` on prologue).
  - `PR`: Return link register (`STS.L PR, @-R15` in non-leaf functions, restored before `RTS`).
  - `MACL` / `MACH`: 32x32->64 multiply-accumulate results (`MUL.L`, `DMULS.L`, `MAC.L`). SH-2 has hardware 32-bit multiply, while 32-bit division uses either the SH-2 hardware division unit (`DIV0S`/`DIV1` 32-step inline or helper, or `0xFFFFFF00` MMIO 32-bit divider on `SH7604` guarded per CPU!). Using a pure `DIV1`-based soft helper per core avoids shared MMIO divider contention.

### 4.2 Branch Delay Slots
SH-2 unconditional branches and calls (`BRA`, `BSR`, `JMP`, `JSR`, `RTS`, plus `BT/S`, `BF/S`, `BRAF`, `BSRF`) execute **one 16-bit instruction in the delay slot immediately after the branch**:
- The SH-2 emitter schedules an independent non-branch instruction from before the jump into the delay slot when safe, or inserts `NOP` (`0x0009`).
- Forbidden delay-slot instructions (branches, traps, `PC`-relative loads whose displacement assumptions break, or `SR` writes before `RTE`) are statically blocked by the emitter.

### 4.3 PC-Relative Literal Pools
- Because 16-bit instructions cannot embed 32-bit constants directly, loading 32-bit constants, global addresses, and function pointers emits `MOV.L @(disp8, PC), Rn` (with `disp8 * 4` reaching up to `+1,020` bytes ahead, aligned to 4-byte boundary).
- The SH-2 codegen pass tracks literal pool distance per basic block and emits 4-byte aligned literal pools right after unconditional `BRA`/`RTS` instructions (or inserts a short `BRA` skip over an inline pool if a function exceeds ~900 bytes without an unconditional jump).

### 4.4 Cached vs Uncached SDRAM and Master/Slave Bridge
- **Cached Execution**: `.text`, `.rodata` (`0x02000000+`), and CPU-private `.data`/`.bss`/stack (`0x06000000+`) run in cache-enabled space for maximum 23 MHz throughput.
- **Uncached Shared Regions**: `Mailbox` ring buffers (`0x26000000+`), `COMM0-7` (`0x20004020-0x2000402E`), and 32X adapter/VDP registers (`0x20004000+`) are addressed strictly via uncached `0x2xxxxxxx` pointers, paired with `dma.Invalidate` (`0x40000000` purge) for bulk framebuffer or geometry buffers.
- **Master / Slave SH-2 Boot and 68000 Bridge**:
  - The `.32x` ROM packager appends the MARS 32X boot header (`0x0003C0`: module name, Master SH-2 start offset/entry/VBR, Slave SH-2 start offset/entry/VBR).
  - At startup, 68000 clears `RES`, sets `ADEN = 1` in `0xA15100`, releases `RES = 1`, and waits on `COMM0`/`COMM1` until Master SH-2 (`"M_OK"`) and Slave SH-2 (`"S_OK"`) finish initializing SDRAM `.data`/`.bss`, caches (`CCR = 0x01` cache enable + purge), and stack pointers before entering the cooperative frame loop.
