# Specification 01: Strict Hardware Go Language Subset

## 1. Purpose and Scope

Chibiten compiles valid Go source code directly into bare-metal machine code for Sega 16-bit and 32-bit consoles (Motorola 68000 in Milestone 1, adding Sub-CPU 68000 and Hitachi SH-2 in Milestone 2) while executing the exact same source packages unmodified on a desktop Go host via Ebitengine.

To run deterministically inside 64 KB of Mega Drive work RAM with zero garbage collection and zero hidden allocations, game and engine code targeting console builds must obey **Strict Hardware Go**. Every rule in this specification is statically enforced by `chibiten check` and by the compiler frontend before IR lowering. Violations fail fast with exact file, line, column, and rule diagnostics.

## 2. Type Model and Memory Representation

### 2.1 Integer and Pointer Widths
Chibiten defines an explicit 32-bit big-endian data model across all console targets (`main68k`, `sub68k`, `sh2_master`, `sh2_slave`):

| Go Type | Size (Bytes) | Alignment on 68000 | Alignment on SH-2 | Notes |
|---|---:|---:|---:|---|
| `bool`, `int8`, `uint8`, `byte` | 1 | 1 (stack slots 2) | 1 (stack slots 4) | 8-bit native ALU ops |
| `int16`, `uint16` | 2 | 2 | 2 | Preferred fast hot-path integers |
| `int32`, `uint32`, `int`, `uint`, `rune` | 4 | 2 | 4 | Standard 32-bit `int` |
| `*T`, `uintptr`, `unsafe.Pointer` | 4 | 2 | 4 | 68000 uses 24-bit external bus |
| `struct`, `[N]T` | sum / N*stride | max field align | max field align | Packed per target ABI |
| `[]T` (slice header) | 12 | 2 | 4 | `{Data *T, Len int32, Cap int32}` |
| `string` (header) | 8 | 2 | 4 | `{Data *byte, Len int32}` |

### 2.2 Hot-Path Guidance (`int16` and `uint16`)
Although `int` and `uint` are 32-bit for compatibility with Go signatures (such as `Layout(outsideWidth, outsideHeight int) (int, int)` and slice indices), the Motorola 68000 has a 16-bit external data bus and lacks hardware 32-bit multiply (`32x32->64`) and 32-bit divide instructions.

- `int16` and `uint16` execute natively via 16-bit register operations (`ADD.W`, `SUB.W`, `MULS.W`, `MULU.W`, `DIVS.W`, `DIVU.W`) with single-word bus transfers.
- `int32`, `uint32`, `int`, and `uint` arithmetic requires 2 bus cycles on 68000 for memory loads/stores, and `*`, `/`, `%` on 32-bit values lower to soft-math runtime helpers (`__mulsi3`, `__divsi3`, `__udivsi3`, `__modsi3`, `__umodsi3`).
- Game state fields such as coordinates, velocities, tile indices, timers, HP counters, and palette indices should use `int16` or `uint16` wherever 16-bit range suffices.
- `int64` and `uint64` are disallowed at runtime in Strict Hardware Go v1 (permitted only as untyped compile-time constants that fold before IR generation).

### 2.3 Zero Runtime Floating-Point and Fixed-Point Folding
Hardware targets have no FPU (`68000` and `SH-2` lack floating-point units).

- Any runtime variable, struct field, parameter, return value, conversion, or non-constant expression of type `float32`, `float64`, `complex64`, or `complex128` is **rejected** by `chibiten check`.
- Fractional math uses integer fixed-point types provided by `engine/fixed`:
  - `fixed.Q16_16` (underlying `int32`, 16 integer bits, 16 fraction bits, unit `1 << 16 = 65536`)
  - `fixed.Q8_8` (underlying `int16`, 8 integer bits, 8 fraction bits, unit `1 << 8 = 256`, fast 68000 hot-path representation)
- `fixed.FromFloat(expr)` and `fixed.FromFloat16(expr)` are compiler-recognized constant-folding intrinsics:
  - On desktop Go, they execute normally as Go helper functions (used in package `const` / `var` initialization or pure compile-time expressions).
  - During `chibiten check` and IR lowering, the compiler evaluates `expr` with `go/constant` arbitrary-precision arithmetic at compile time and replaces the entire call with an integer literal (`int32(round(val * 65536))` or `int16(round(val * 256))`).
  - Passing any non-constant expression (runtime variable, function result, loop counter) to `fixed.FromFloat` or `fixed.FromFloat16` is a hard compile error.

## 3. Memory Model: Zero GC and Zero Dynamic Heap

Strict Hardware Go v1 eliminates the Go runtime heap, garbage collector, and dynamic memory allocator entirely:

1. **No Heap Segment**: There is no `malloc`, no `free`, no GC write barrier, no mark bitmap, and no finalizers.
2. **Three Static Segments Only**:
   - `.rodata`: Immutable tables, baked asset descriptors, string literals, lookup tables, and code. Placed directly in Cartridge ROM (`0x000000-0x3FFFFF` on Mega Drive) at zero WRAM cost.
   - `.data`: Initialized mutable package globals with compile-time constant initializers. Copied from ROM to WRAM once by the CRT0 startup stub before `main()`.
   - `.bss`: Zero-initialized mutable package globals and fixed entity pools. Cleared to zero once by the CRT0 startup stub before `main()`.
3. **Bounded Stack**: Function locals and return frames reside on the CPU call stack (starting at top of WRAM on Mega Drive and growing downward).
4. **No Heap Escape**: `chibiten check` performs conservative escape analysis on every variable and expression. Taking the address `&local` of a local variable is permitted only when the pointer never outlives the declaring stack frame (for example, passing `&state` down to a helper call that does not store the pointer in a global or return it). Returning `&local` or storing `&local` into a global struct/slice is rejected.
5. **No Dynamic Slices or Strings**:
   - Slices `[]T` are valid only as non-owning views created from fixed arrays (`arr[:]`, `arr[a:b]`), sub-slices of existing slices (`s[a:b]`), string/byte constant conversions (`[]byte` backed by `.rodata` when read-only), or baked asset manifests.
   - `append(...)` is rejected because it can trigger dynamic reallocation.
   - `string` concatenation (`a + b`) at runtime is rejected; constant string concatenation (`"A" + "B"`) is folded at compile time.

## 4. Allowed vs Disallowed Go Constructs (v1)

| Construct | v1 Status | Rationale and Rule |
|---|---|---|
| Package functions, methods (value and pointer receivers) | **Allowed** | Lower directly to static machine calls (`JSR`) |
| `struct`, `[N]T`, `type` definitions, `const`, `iota` | **Allowed** | Static compile-time layout |
| Slice views `arr[lo:hi]`, `len(s)`, `cap(s)` | **Allowed** | Fixed backing storage only |
| `if`, `else`, `switch`, `for`, `for range` (int, array, slice) | **Allowed** | Deterministic control flow |
| Package globals (`var x = ...`) | **Allowed** | Initializer must be compile-time constant or static ROM/RAM symbol address |
| Limited `init()` functions | **Allowed (Restricted)** | Must obey all v1 rules; runs deterministically before `main()` |
| `fixed.FromFloat` / `fixed.FromFloat16` | **Allowed (Constant Only)** | Must fold at compile time via `go/constant` |
| Static interfaces (such as `chibiten.Game`) | **Allowed (Devirtualized)** | Closed-world single concrete implementation per interface site |
| Non-capturing function literals / func values | **Allowed** | Compiled as static code pointers with zero closure environment |
| `unsafe.Pointer`, `uintptr` (for HAL `reg` MMIO only) | **Allowed (HAL/Engine)** | Restricted to `internal/hal` and low-level `dma`/`reg` wrappers |
| `panic("msg")` | **Allowed (Fatal Trap)** | Halts execution cleanly (prints to desktop stderr / halts console CPU) |
| `go` statement (goroutines) | **Disallowed in v1** | Unlocked in v2 only for static `//chibiten:cpu` workers |
| `chan`, `<-`, `select` | **Disallowed in v1** | Unlocked in v2 only for static cross-CPU mailboxes |
| `map` type and `delete(...)` | **Disallowed** | Requires runtime hash tables and heap allocation |
| `reflect` package | **Disallowed** | Requires RTTI metadata tables and dynamic interface boxing |
| `any` / `interface{}` boxing, type assertions, type switches | **Disallowed** | Requires runtime type descriptors and heap-allocated box values |
| Dynamic `make(...)` and `new(T)` | **Disallowed in v1** | Heap allocation prohibited (`make(chan T, N)` unlocked statically in v2) |
| `append(...)` and `copy` with unprovable aliasing? | **`append` Disallowed** | `append` risks reallocation; `copy(dst, src)` allowed for bounded static slices |
| Closures capturing outer variables (especially mutable captures) | **Disallowed** | Captured mutable state requires heap-allocated closure environments |
| Runtime `float32`, `float64`, `complex64`, `complex128` | **Disallowed** | Target CPUs have no hardware FPU |
| `int64`, `uint64` runtime variables/operations | **Disallowed in v1** | Avoids 64-bit register pressure and soft-math bloat on 68000 |
| `defer` and `recover` | **Disallowed in v1** | Eliminates frame unwind chains and dynamic defer records |
| Direct or mutual function recursion | **Disallowed in v1** | Guarantees statically bounded call-stack depth inside 64 KB WRAM |
| `import "C"` (cgo) | **Disallowed** | Pure-Go toolchain with zero C/GCC dependencies |

## 5. Static Interface Devirtualization

Chibiten preserves idiomatic Go interfaces such as `chibiten.Game`:

```go
type Game interface {
    Update() error
    Draw(screen *Screen)
    Layout(outsideWidth, outsideHeight int) (int, int)
}
```

On target hardware, Chibiten performs **closed-world whole-program devirtualization**:

1. Starting from `main.main` and active platform entrypoints, `chibiten check` traces every concrete type assigned to each interface type (`Game`, `SaveRAM`, `CDAudio`, etc.).
2. For each interface value or call site:
   - If exactly **one** concrete type implements and flows to that interface in the compiled program, all method calls (`g.Update()`, `g.Draw(screen)`, `g.Layout(w, h)`) devirtualize at IR lowering time into direct static calls on that concrete receiver (`(*MyGame).Update`, etc.). Zero interface fat pointers (`{itab, data}`), zero vtables, and zero RTTI descriptors are emitted.
   - If **zero** concrete types implement a requested optional capability interface (for example, `CDAudio` on `ProfileMD`), profile capability queries (`chibiten.AsCDAudio(ctx)`) evaluate to `(nil, false)` at compile time and dead branches are eliminated.
   - If **two or more** incompatible concrete types flow to the same interface variable at runtime, `chibiten check` fails with a compile error explaining which types conflict.
3. For `error` returns (such as `Update() error`):
   - `error` is supported only as a **static sentinel/nil check** in v1 (`return nil` or returning a single predeclared package-level `var Err... = errors.NewStatic(...)` value without formatting allocations). Constructing dynamic error structs or `fmt.Errorf` is rejected. In optimized IR, `error` lowers to a compact status pointer (`0` for `nil`, static `.rodata` descriptor address otherwise).

## 6. `chibiten check` Rules and Diagnostics

`chibiten check` is the normative gatekeeper run before compilation (`chibiten build`) and available standalone for fast developer feedback:

```text
chibiten check [-target=md|mcd|m32x] [-strict] <package-patterns...>
```

### 6.1 Validation Passes
1. **Package Load & Type Check**: Loads packages using `golang.org/x/tools/go/packages` under the target build tags (`chibiten`, `megadrive` / `megacd` / `mega32x`, `!desktop`) and verifies zero standard Go type errors.
2. **Forbidden Import & Construct Pass (`CHB001-CHB019`)**:
   - `CHB001`: Disallowed package import (`reflect`, `fmt`, `os`, `sync`, `time`, `C`, etc.; only `chibiten`, `tinytamago`, `fixed`, and pure-subset user/game packages are permitted).
   - `CHB002`: Disallowed concurrency construct in v1 (`go`, `chan`, `<-`, `select`).
   - `CHB003`: Disallowed container (`map`, `append`, dynamic `make`, `new`).
   - `CHB004`: Disallowed runtime float/complex or 64-bit integer type/operation.
   - `CHB005`: Disallowed closure with captured variables (mutable or stack-escaping capture).
   - `CHB006`: Disallowed `defer` or `recover`.
   - `CHB007`: Disallowed runtime string concatenation or heap-allocating conversion.
3. **Constant-Fold Pass (`CHB020-CHB029`)**:
   - `CHB020`: Non-constant argument passed to `fixed.FromFloat` or `fixed.FromFloat16`.
   - `CHB021`: Package global initializer depends on runtime side effects or disallowed allocation.
4. **Escape & Stack Bound Pass (`CHB030-CHB039`)**:
   - `CHB030`: Address of local variable escapes stack frame (`&x` stored to global or returned).
   - `CHB031`: Direct or mutual recursion detected in static call graph.
   - `CHB032`: Estimated worst-case static WRAM footprint (`.data` + `.bss` + worst-case call stack) exceeds target hardware budget (64 KB on Mega Drive).
5. **Devirtualization & Profile Pass (`CHB040-CHB049`)**:
   - `CHB040`: Ambiguous multi-implementation interface or `any`/`interface{}` usage.
   - `CHB041`: Unchecked use of expansion capability (`OverlayFB`, `ASIC`, `CDAudio`) in a build targeting `ProfileMD` without profile guard.

### 6.2 Output Behavior
- Prints diagnostics to `stderr` in standard Go format: `path/file.go:line:col: [CHBxxx] message`.
- Fails fast with non-zero exit code `1` whenever any error diagnostic fires. Zero silent downgrades or fallback code generation.

## 7. v2 Multi-CPU Roadmap Specification

To scale cleanly from single-CPU Mega Drive (Milestone 1) to dual-CPU Sega CD and tri-CPU Sega 32X (Milestone 2) while keeping desktop execution identical via standard Go, Strict Hardware Go v2 adds statically partitioned multi-CPU concurrency.

### 7.1 `//chibiten:cpu <core>` Directives
A `//chibiten:cpu <core>` comment directive immediately preceding a package-level `func` (or placed as a file-level directive before `package`) assigns that function and its reachable call tree to a specific hardware CPU core:

- `main68k`: Main Mega Drive Motorola 68000 (7.67 MHz). Default core when no directive is present.
- `sub68k`: Sega CD Sub-CPU Motorola 68000 (12.5 MHz).
- `sh2_master`: Sega 32X Master Hitachi SH-2 (23 MHz).
- `sh2_slave`: Sega 32X Slave Hitachi SH-2 (23 MHz).
- `z80`: Reserved future target for Mega Drive Z80 audio coprocessor (`3.58 MHz`).

**Partitioning Rules (`CHB050-CHB059`)**:
- `chibiten check` computes the call graph per `CPUUnit`. A function assigned to core `A` cannot directly call a function assigned to core `B` (`CHB050`).
- Mutable package globals are private to the `CPUUnit` that references them; if two different cores access the same mutable non-channel global variable directly, `chibiten check` rejects it (`CHB051`: shared mutable state must flow through a `Mailbox` channel or explicit `internal/hal/dma` buffer).
- `.rodata` constants and baked asset tables may be read by any `CPUUnit` whose target memory map permits access.

### 7.2 Static `go` Worker Spawns
In v2, `go workerFn(args...)` is unlocked **strictly** under these rules:

- Must appear inside `main()` (or top-level startup setup before the frame loop begins), never inside loops, conditionals that vary per frame, or recursive helpers.
- `workerFn` must carry a non-`main68k` `//chibiten:cpu <core>` directive (at most one active entry worker per hardware core).
- Arguments passed to `go workerFn(...)` may only be compile-time constants or statically created `chan T` mailboxes.

**Execution Semantics**:
- **Desktop Ebitengine Host**: Runs directly as a standard Go goroutine (`go workerFn(...)`), requiring zero custom interpreter or hardware emulator for gameplay/coprocessor logic!
- **Console Target Compiler**: Emits each `workerFn` as the reset/startup entry function of its dedicated `CPUUnit` binary image (`sub68k` PRG-RAM image on Sega CD, `sh2_master` / `sh2_slave` SDRAM/ROM images on Sega 32X). The `go` statement in `main68k` lowers to the hardware boot/unhalt sequence for that coprocessor.

### 7.3 Cross-CPU `make(chan T, N)` Mailboxes
In v2, `make(chan T, N)` is unlocked **strictly** as a static cross-CPU communication primitive:

- Capacity `N` must be a compile-time constant integer (`N >= 1`, power of two recommended for mask indexing). Unbuffered channels (`N == 0`) are disallowed because hardware coprocessors exchange asynchronous frames/commands without a blocking Go runtime scheduler.
- Element type `T` must be a plain value type (fixed-size struct or scalar containing zero pointers, zero slices, zero strings, zero interfaces) so messages serialize cleanly across address spaces and endian/alignment boundaries.
- Exactly one `CPUUnit` may perform sends (`ch <- msg`, single producer) and exactly one distinct `CPUUnit` may perform receives (`<-ch`, single consumer). Multi-producer or multi-consumer channels are rejected (`CHB055`), guaranteeing lock-free correctness without atomic CAS instructions.
- `select` on multiple channels remains non-blocking polling or single-channel non-blocking `select { case v := <-ch: ... default: ... }` (lowered to a ring-buffer empty check without dynamic case tables).

**Hardware Lowering**:
Each static `make(chan T, N)` lowers in the SSA IR to a `Mailbox` record backed by:
1. **Lock-Free Shared-RAM SPSC Ring Buffer**:
   - On Sega CD: Located in shared Word RAM (2M swap region or 1M bank) or Dual-Port Gate Array staging buffer, storing `{head uint16, tail uint16, slots [N]T}`. Producer updates only `tail` after writing `slots[tail]`; consumer updates only `head` after reading `slots[head]`.
   - On Sega 32X: Located in **uncached SDRAM** (`0x26000000` mirror) with `CacheLine`-aligned slots (`16 bytes` on SH-2) or explicit `dma.Clean` / `dma.Invalidate` calls around payload copies, preventing SH-2 4 KB cache incoherency.
2. **Hardware Comm-Register Doorbells**:
   - Sends write a sequence/flag bit to the hardware communication registers (`0xA1200E-0xA1202F` on Sega CD, `0xA15120-0xA1512E` `COMM0-7` on Sega 32X) and optionally trigger hardware doorbell interrupts (`IFL2` on Sega CD Sub-CPU, CMD interrupt `0xA15102` on 32X SH-2) to wake a sleeping coprocessor from tight polling or `STOP`/sleep loops.
3. **Desktop Parity**:
   - On desktop, the exact same `make(chan T, N)`, `<-`, and non-blocking `select` execute unmodified via Go's native channel implementation.
