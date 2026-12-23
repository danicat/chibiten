---
name: chibiten-hw
description: >
  Opt-in Tier-2 Sega Mega Drive hardware escape hatches using
  github.com/danicat/chibiten/hw/md (VDP, DMA, HBlank, YM2612/DAC, PSG, Z80 bus,
  SRAM, SSF2) and github.com/danicat/chibiten/hw/z80 (custom Z80 drivers).
license: Apache-2.0
metadata:
  category: game-dev
  tags: "chibiten, megadrive, genesis, hw, vdp, dma, hblank, ym2612, psg, z80, sram, ssf2"
  author: Daniela Petruzalek (daniela@danicat.dev)
  version: "0.2.3"
---

# Chibiten Tier-2 Hardware Escape Hatch

Use this skill **only** when a game explicitly requires direct Sega Mega Drive / Genesis hardware access beyond Tier-1 portable APIs.

## Tier-2 Packages

- **`github.com/danicat/chibiten/hw/md`**:
  - Direct VDP register writes, status/HV counters, VRAM/CRAM/VSRAM DMA, SAT uploads, scroll tables, highlight/shadow, and raw HBlank callbacks.
  - Direct YM2612 FM/DAC and SN76489 PSG register pokes from the 68000.
  - Z80 bus request/release, reset, RAM read/write, and raw driver upload.
  - Raw joypad ports, I/O version register, SRAM bank lock/unlock, SSF2 ROM bank switching, and `PhysAddr`.
- **`github.com/danicat/chibiten/hw/z80`**:
  - Write custom Z80 audio coprocessor drivers directly in Strict Hardware Go (`//go:build chibiten_md && chibiten_z80`).
  - Launch a compiled Z80 image from 68000 code via `z80.Launch(driver.MainLoop)`.
  - Worker-side primitives: `YMWrite`, `PSGWrite`, `SetDataBank`, `ReadData8`, and mailbox RAM handshakes.

## Guardrails

- Never import `hw/md` or `hw/z80` from portable Tier-1 engine packages; `TestTier1BoundaryGuardrail` enforces this boundary.
- Keep Z80 driver binaries under the 8 KB Z80 RAM stack boundary (`z80.InitialSP`).
- Prefer Tier-1 `chibiten.Screen` and `chibiten/audio` for normal gameplay code; drop to `hw/md` only when direct register or bus control is needed.
- For Sega CD hardware (`github.com/danicat/chibiten/hw/mcd`, Sub-CPU Gate Array/ISR rules, RF5C164 PCM, and Graphics ASIC), see the `chibiten-cd` skill.
