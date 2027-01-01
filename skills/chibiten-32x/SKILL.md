---
name: chibiten-32x
description: >
  Program Sega 32X (.32x cartridges) and Sega 32X CD (.iso/.cue discs) games in
  Strict Hardware Go with Chibiten. Covers Dual SH-2 + 68000 (+ Sub-68K on
  32X CD) memory budgets, s32x.MemoryPlan, FrameSurface SuperVDP mixing,
  audio/pwm stereo DMAC streaming, 68K-to-SH2 DREQ FIFO (RV=0), 3-axis build
  tags, real-hardware traps, and PicoDrive/ares/jgenesis verification.
license: Apache-2.0
metadata:
  category: game-dev
  tags: "chibiten, 32x, 32xcd, sh2, supervdp, pwm, megadrive, genesis, segacd, go, retro"
  author: Daniela Petruzalek (daniela@danicat.dev)
  version: "0.3.0"
---

# Chibiten: Programming Sega 32X and 32X CD in Strict Hardware Go

Use this skill when building, optimizing, or debugging Sega 32X (`.32x` ROMs) and Sega 32X CD (`.iso` + `.cue` discs) games with `github.com/danicat/chibiten`.

Chibiten compiles Strict Hardware Go directly to big-endian Hitachi SH-2, MC68000, and Z80 machine code with zero external C toolchains. The same Tier-1 Go codebase runs on Desktop/WASM via Ebitengine's SuperVDP compositor and `AudioMixer`, and compiles to bare-metal 32X cartridges or 4-CPU (+Z80) 32X CD disc images.

---

## 1. CLI workflow and `chibiten.toml`

### Sega 32X cartridge (`-target 32x`)

Choose `multi-cpu` (recommended for split-band Dual SH-2 rendering) or `single-cpu` (Main-68K gameplay with Chibiten's built-in SH-2 service binary):

```bash
# Check Strict Hardware Go rules and multi-CPU budgets
chibiten check -target 32x -32x-mode=multi-cpu \
  -32x-main ./main68k \
  -32x-master ./master \
  -32x-slave ./slave

# Build a bootable .32x ROM (MARS header + checksum)
chibiten build -target 32x -32x-mode=multi-cpu \
  -32x-main ./main68k \
  -32x-master ./master \
  -32x-slave ./slave \
  -o build/mygame.32x

# Run natively on desktop (Ebitengine SuperVDP) or launch in an emulator
chibiten run .
chibiten run -target 32x .

# Verify headlessly in PicoDrive (libretro) with PNG shots, audio RMS, and MP4/slow-mo export
chibiten verify -frames 300 -shot 60,180,300 -out build/shots \
  -video build/showcase.mp4 -slowmo build/slowmo.mp4 build/mygame.32x
```

### Sega 32X CD disc (`-target 32xcd`)

A 32X CD build links four main CPUs (`Main-68K`, `Sub-68K`, `Master SH-2`, `Slave SH-2`) plus Z80 audio, and packs `SH2.BIN` into the ISO-9660 root directory so `IP`/`SP` stream SH-2 code into SDRAM at boot over the DREQ FIFO:

```bash
# Check and build a 4-CPU (+Z80) 32X CD .iso + .cue via chibiten.toml
chibiten check -target 32xcd ./examples/s32xcd_showcase
chibiten build -target 32xcd -o build/mygame.iso ./examples/s32xcd_showcase

# Verify headlessly in PicoDrive (auto-selected for .32x and 32xcd)
chibiten verify -frames 300 -shot 60,180,300 -out build/shots \
  -video build/showcase.mp4 build/mygame.cue
```

### Project manifest (`chibiten.toml`)

Place a `chibiten.toml` at the project root so `check`, `build`, and `run` pick up the `[s32x]` (and `[segacd]` for `32xcd`) packages automatically:

```toml
title = "MY 32X CD GAME"
target = "32xcd"            # "32x" for cartridge, "32xcd" for disc
region = "us"               # "us", "eu", or "jp"

[segacd]                    # Required for target = "32xcd"
data_dir = "discdata"
sub_package = "./sub68k"
word_ram = "1m"

[s32x]
mode = "multi-cpu"          # "multi-cpu" or "single-cpu"
main_package = "./main68k"
master_package = "./master"
slave_package = "./slave"
```

Explicit CLI flags (`-32x-mode`, `-32x-main`, `-32x-master`, `-32x-slave`, `-cd-sub`) override `chibiten.toml`.

---

## 2. Hardware budgets and 3-axis build tags

The Sega 32X pairs the Mega Drive Main 68000 (`7.67 MHz`) and Z80 (`3.58 MHz`) with two `23.01 MHz` Hitachi SH-2 processors, `256 KB` shared SDRAM, two `128 KB` 32X VDP framebuffers, a 256-color BGR555 CRAM, and 12-bit stereo PWM audio. On **32X CD**, the cartridge slot is empty, so SH-2 code and data share the `256 KB` SDRAM alongside the Sega CD's `512 KB` Sub-68K PRG-RAM and `256 KB` Word RAM.

| Resource | Hardware Limit | Notes |
| :--- | :--- | :--- |
| **Main 68K WRAM** | `64 KB` | Owns Mega Drive VDP, joypads, and Z80 `.csb` cues. |
| **SH-2 Shared SDRAM** | `256 KB` (`0x06000000` cached / `0x26000000` uncached) | Validated deterministically by `s32x.MemoryPlan`. On `32xcd`, also holds SH-2 `.text`/`.rodata` (`ResidentCodeBytes` + `OverlayCodeBytes`). |
| **32X VDP Framebuffers** | `2 x 128 KB` DRAM (`FB0`/`FB1`) | Swapped atomically on VBlank via `Flip()`. Includes 512-byte Line Table (`0x24000000-0x240001FF` uncached). |
| **32X CRAM** | `256` entries x 15-bit BGR555 | Bit 15 is the `Through` mixing flag (`T BBBBB GGGGG RRRRR`). |
| **Stereo PWM Audio** | 12-bit pulse width, 4-deep L/R FIFO | Driven by SH-2 DMAC Ch1 from double-buffered SDRAM (`11,025 Hz` or `22,050 Hz`). |
| **32X CD Extra RAM** | `512 KB` Sub PRG-RAM + `256 KB` Word RAM | Sub-68K streams ISO-9660 data into Word RAM; Main-68K forwards payloads to SH-2 via DREQ FIFO (`RV=0`). |

### 3-axis build tags and `target` flags

| Axis | Tags | Meaning |
| :--- | :--- | :--- |
| **Environment** | `chibiten_console` | Set on all bare-metal console builds (`!chibiten_console` for Desktop/WASM). |
| **Target** | `chibiten_target_32x`, `chibiten_target_32xcd` | Active platform. A `32xcd` build sets `chibiten_target_scd`, `chibiten_target_32x`, and `chibiten_target_32xcd` together. |
| **CPU core** | `chibiten_cpu_sh2`, `chibiten_cpu_sh2_master`, `chibiten_cpu_sh2_slave` | Active SH-2 core alongside `chibiten_cpu_m68k`, `chibiten_cpu_sub68k`, and `chibiten_cpu_z80`. |

Use `github.com/danicat/chibiten/target` for compile-time capability checks (`target.Has32X`, `target.HasSuperVDP`, `target.HasPWM`, `target.Is32X`, `target.Is32XCD`). Unused branches and their `.rodata` assets are stripped with zero runtime cost on console builds.

---

## 3. Tier-1 APIs and SuperVDP mixing

### Dual SH-2 runtime (`github.com/danicat/chibiten/s32x`)

Split each CPU's responsibilities into typed apps sharing a flat, value-only `FrameState` struct `F`:

- **Main-68K (`s32x.RunMain[F]`)**: Polls joypads (`InputSnapshot`), updates gameplay state, writes `COMM4..7` payloads (`ctx.WritePayload`), streams bulk bytes over the DREQ FIFO (`ctx.StreamDREQ`, keeping `RV=0`), and renders the Mega Drive VDP planes/HUD.
- **Master SH-2 (`s32x.RunMaster[F]`)**: Reads DREQ data (`ctx.DREQData`, `ctx.DREQChecksum`), prepares the 32X `FrameSurface` (Auto-Fill clear, mode/palette setup), calls `ctx.DispatchSlave()` to wake Slave SH-2 over `COMM2`, renders the upper scanline band, and flips the framebuffer on VBlank.
- **Slave SH-2 (`s32x.RunSlave[F]`)**: Runs parallel lower-band rendering (or audio/geometry work) when dispatched via `COMM2` and acknowledges completion on `COMM3`.
- **SDRAM budget validation (`s32x.MemoryPlan`)**: Declare `ResidentCodeBytes`, `OverlayCodeBytes`, Master/Slave `.data`/`.bss`/stacks, `FrameStateBytes`, `ExtraMailboxBytes`, and `DMARingBytes`. `plan.Resolve(frameSize)` enforces the exact 256 KB SDRAM cap and 16-byte cache-line alignment on both Desktop and hardware.

### `s32x.FrameSurface` and SuperVDP compositing

SH-2 owns the 32X VDP (`FM=1`) permanently after boot. Configure `s32x.SurfaceConfig` with one of three bitmap modes:

| Mode | Pixel Format | Safe Resolution in 128 KB | Best Use Case |
| :--- | :--- | :--- | :--- |
| **`ModePacked8`** | 8-bit index into 256-entry BGR555 CRAM | `320x224` (`71,680 B` + `512 B` line table) | 2D layers, sprites, textured 3D, parallax |
| **`ModeDirect15`** | 15-bit BGR555 (`T BBBBB GGGGG RRRRR`) | **`<= 320x200`** (`128,000 B` + `512 B` line table) or `256x224` | High-color art, lighting, cutscenes (`320x224` overflows 128 KB and is rejected unless `-unrestricted`) |
| **`ModeRLE`** | Per-scanline `(count-1, colorIdx)` runs | `320x224` (variable per line) | Flat-shaded polygons, vector art, compressed frames |

- **SuperVDP `PRI` and `Through` mixing**:
  - `Priority: false` (`PRI=0`): Mega Drive planes sit in front; 32X pixels show behind transparent Genesis pixels or poke through where the 32X pixel/CRAM entry sets bit 15 (`s32x.ThroughBit`).
  - `Priority: true` (`PRI=1`): 32X framebuffer sits in front; Mega Drive planes (such as a crisp Plane A / Window HUD) poke through where `Through = 1`.
- **Opaque vs. transparent blits**: Use `surf.BlitOpaque` (16-bit word writes to the normal framebuffer window) for solid fills and `surf.BlitTransparent` (writes through the Overwrite Image window at `+0x20000`, skipping zero pixels) for sprites.
- **VBlank-safe presentation**: Buffer palette updates in SDRAM and flush strictly inside VBlank via `surf.Flip()` so active-display CRAM writes never cause scanline snow.

### Stereo PWM audio (`github.com/danicat/chibiten/audio/pwm`)

- Call `pwm.Init(pwm.DefaultSampleRate)` (`22050 Hz`) or `pwm.Init(pwm.LowSampleRate)` (`11025 Hz`), queue interleaved stereo `int16` pairs with `pwm.Submit(samples)`, adjust level with `pwm.Volume(vol)`, and call `pwm.Service()` per frame (or from an ISR) on SH-2.
- On SH-2 hardware, `audio/pwm` drives `0x20004030-0x20004038` through an **SH-2 DMAC Channel 1** double-buffered uncached SDRAM ring feeder with zero FIFO underruns.
- On Desktop, `audio/pwm` feeds Ebitengine's frame-locked, cycle-quantized `AudioMixer` alongside YM2612 FM, SN76489 PSG, RF5C164 PCM, and CD-DA.
- Bake 11/22 kHz audio clips into `CPWM` v1 banks via `chibiten bake` and inspect them at runtime with `pwm.ParseBankInfo` and `pwm.ParseBankClip`.

### 68K-to-SH2 DREQ FIFO streaming (`RV=0`)

- Keep `RV=0` during gameplay and stream per-frame payloads or 32X CD stage overlays from Main-68K to SH-2 with `ctx.StreamDREQ(data)` (bounded by `MemoryPlan.DMARingBytes`).
- On `32xcd`, Sub-68K reads ISO-9660 files into Word RAM (`1M/1M` or `2M`), Main-68K forwards chunks through the DREQ FIFO, and Master SH-2 receives them into SDRAM via `ctx.DREQData()`.

---

## 4. Real-hardware traps and emulator caveats

1. **Uncached `0x26xxxxxx` mailboxes**: Place all cross-CPU structs (`FrameState`, job flags, DMA rings) in uncached SDRAM (`0x26000000+`), aligned to 16-byte cache lines. Writing shared flags through cached `0x06xxxxxx` causes stale reads on the other SH-2.
2. **SH-2 4 KB cache coherency (`hw32x.InvalidateCache`)**: The Master and Slave SH-2 each have a private 4 KB write-through cache with zero hardware snooping. Whenever an SH-2 reads bulk data through cached space (`0x06xxxxxx`) after a DREQ/DMA write or a write by the other SH-2, call `hw32x.InvalidateCache(addr, size)` from `github.com/danicat/chibiten/hw/32x` to issue associative cache purge writes (`0x40000000`).
3. **Never write SH-2 `0x20004002`**: On real 32X silicon, `0x20004002` is the Boot-ROM-only Standby Change Register and application writes are prohibited. Master-to-Slave dispatch uses `COMM2` (`0x20004024`) via `ctx.DispatchSlave()` without touching `0x20004002`.
4. **`RV=1` ROM window exclusivity**: Setting `RV=1` (`0xA15107`) for 68K cartridge-ROM VDP DMA freezes both SH-2s' cartridge ROM fetches. Keep `RV=0` during gameplay and source Mega Drive VDP DMAs from Main WRAM (or Word RAM on `32xcd`).
5. **32X CD missing-hardware fallback (`"SEGA 32X REQUIRED"`)**: Booting a `32xcd` disc on a Sega CD without a 32X attached lacks the `"MARS"` signature at `0xA130EC`. Chibiten's `IP` boot stub detects this automatically and displays a clean Mega Drive VDP `"SEGA 32X REQUIRED"` screen instead of hanging.
6. **Emulator accuracy caveats (`picodrive_libretro` vs. `jgenesis` / `ares`)**:
   - **`picodrive_libretro`** is auto-selected by `chibiten verify` for fast headless CI (video frames, audio RMS, MP4/slow-mo capture), but PicoDrive relaxes some SH-2 cache and timing edge cases.
   - Run final real-hardware timing and SH-2 cache-coherency verification in **`jgenesis`** or **`ares`** (or on real Sega 32X hardware) before shipping.

---

## 5. Reference showcases

- [`examples/s32x_showcase`](https://github.com/danicat/chibiten/tree/main/examples/s32x_showcase): 4-act Dual SH-2 cartridge showcase covering `ModePacked8`, `ModeDirect15` (`320x200`), `ModeRLE`, split-band Master/Slave rendering (`ctx.DispatchSlave`), `s32x.MemoryPlan`, DREQ streaming, and stereo `audio/pwm` mixed with YM2612/PSG.
- [`examples/s32xcd_showcase`](https://github.com/danicat/chibiten/tree/main/examples/s32xcd_showcase): Playable 4-CPU (+Z80) Starbreaker 32X CD showcase demonstrating `chibiten.toml` `[segacd]` + `[s32x]`, ISO-9660 `STAGE1.BIN` streaming (`Sub-68K -> Word RAM -> Main-68K -> DREQ -> SH-2`), `SH2.BIN` SDRAM boot, and stereo PWM + FM/PSG audio.
