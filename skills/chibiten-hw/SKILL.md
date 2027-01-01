---
name: chibiten-hw
description: >
  Opt-in Tier-2 Sega hardware escape hatches using
  github.com/danicat/chibiten/hw/md (VDP, DMA, HBlank, YM2612/DAC, PSG, Z80 bus,
  SRAM, SSF2), github.com/danicat/chibiten/hw/32x (SuperVDP, CRAM, Auto-Fill,
  COMM0-7, DREQ FIFO, SH-2 cache purge, PWM DMAC), and
  github.com/danicat/chibiten/hw/z80 (custom Z80 drivers).
license: Apache-2.0
metadata:
  category: game-dev
  tags: "chibiten, megadrive, genesis, 32x, sh2, hw, vdp, dma, hblank, ym2612, psg, pwm, z80, sram, ssf2"
  author: Daniela Petruzalek (daniela@danicat.dev)
  version: "0.3.0"
---

# Chibiten Tier-2 Hardware Escape Hatch

Use this skill **only** when a game explicitly requires direct Sega Mega Drive, Sega CD, or Sega 32X hardware access beyond Tier-1 portable APIs.

## Tier-2 Packages

- **`github.com/danicat/chibiten/hw/md`**:
  - Direct VDP register writes, status/HV counters, VRAM/CRAM/VSRAM DMA, SAT uploads, scroll tables, highlight/shadow, and raw HBlank callbacks.
  - Direct YM2612 FM/DAC and SN76489 PSG register pokes from the 68000.
  - Z80 bus request/release, reset, RAM read/write, and raw driver upload.
  - Raw joypad ports, I/O version register, SRAM bank lock/unlock, SSF2 ROM bank switching, and `PhysAddr`.
- **`github.com/danicat/chibiten/hw/32x`** (`package hw32x`):
  - Direct 32X SuperVDP mode/status/flip control (`SetVDPMode`, `FlipFramebuffer`, `SetOverlayMode`), 256-entry BGR555 CRAM (`SetCRAMEntry`, `WriteCRAM`), hardware Auto-Fill (`AutoFill`), Line Table entries (`SetLineTableEntry`, `SetLinearLineTable`), and raw Framebuffer / Overwrite Image reads and writes (`WriteFB8/16/32`, `WriteOverwrite8/16/32`).
  - Dual SH-2 and 68K synchronization: `COMM0-7` access (`ReadCOMM68k`/`WriteCOMM68k`, `ReadCOMMSH2`/`WriteCOMMSH2`), doorbell IRQs (`RingMasterDoorbell68k`, `RingSlaveDoorbell68k`, `DispatchMasterToSlave`), uncached `0x26xxxxxx` mailbox validation (`NewSharedMailbox`, `ToUncachedSDRAM`), SH-2 cache purge (`InvalidateCache`, `CleanCache`), and 68K-to-SH2 DREQ FIFO streaming (`DREQStream68kBytes`, `DREQRecvSH2Words`).
  - Direct 12-bit stereo PWM control (`ConfigurePWM`, `WritePWMStereo`, `SubmitPWM`, `PWMDMACFeeder`, `EnableSH2PWMIRQ`).
- **`github.com/danicat/chibiten/hw/z80`**:
  - Write custom Z80 audio coprocessor drivers directly in Strict Hardware Go (`//go:build chibiten_md && chibiten_z80`).
  - Launch a compiled Z80 image from 68000 code via `z80.Launch(driver.MainLoop)`.
  - Worker-side primitives: `YMWrite`, `PSGWrite`, `SetDataBank`, `ReadData8`, and mailbox RAM handshakes.

## Guardrails

- Never import `hw/md`, `hw/mcd`, `hw/32x`, or `hw/z80` from portable Tier-1 engine packages; `TestTier1BoundaryGuardrail` enforces this boundary.
- Keep Z80 driver binaries under the 8 KB Z80 RAM stack boundary (`z80.InitialSP`).
- On Sega 32X, never write SH-2 `0x20004002` (Boot-ROM-only Standby Change Register) and keep `RV=0` during gameplay so 68K ROM DMAs never stall SH-2 instruction fetches.
- Prefer Tier-1 `chibiten.Screen`, `chibiten/s32x`, `chibiten/audio`, and `chibiten/audio/pwm` for normal gameplay code; drop to Tier-2 `hw/*` only when direct register or bus control is needed.
- For Sega CD hardware (`github.com/danicat/chibiten/hw/mcd`, Sub-CPU Gate Array/ISR rules, RF5C164 PCM, and Graphics ASIC), see the `chibiten-cd` skill. For Sega 32X and 32X CD architecture, see the `chibiten-32x` skill.
