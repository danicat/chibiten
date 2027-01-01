# Changelog

All notable changes to Chibiten are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- **Pure-Go Hitachi SH-2 backend (`internal/arch/sh2`)**: Compiles Strict Hardware Go directly to big-endian SH7604 machine code with register allocation, branch delay-slot scheduling, PC-relative literal pool placement, and dual-unit linking.
- **Sega 32X target (`-target 32x`)**: Bootable `.32x` cartridge ROM builder (`internal/rom/s32x.go`, MARS `0x0003C0` header + checksum), 68K + Dual SH-2 boot handshake (`M_OK`/`S_OK`), `single-cpu` and `multi-cpu` (`-32x-main`/`-32x-master`/`-32x-slave`) modes, and `[s32x]` support in `chibiten.toml`.
- **Sega 32X CD target (`-target 32xcd`)**: 4-CPU (+Z80) compilation (`Main-68K`, `Sub-68K`, `Master SH-2`, `Slave SH-2`), `SH2.BIN` ISO-9660 packaging, DREQ FIFO SDRAM boot loader from Word RAM, and a built-in `"SEGA 32X REQUIRED"` Mega Drive VDP fallback screen when `"MARS"` is absent.
- **Tier-1 `s32x` package**: Multi-CPU runtime (`RunMain`, `RunMaster`, `RunSlave`, `DispatchSlave`), deterministic 256 KB SDRAM `MemoryPlan` validator, 128 KB double-buffered `FrameSurface` (`ModePacked8`, `ModeDirect15` capped at `<= 320x200`, `ModeRLE`, `PRI`/`Through` SuperVDP compositing, VBlank `Flip`, `BlitOpaque`/`BlitTransparent`), and 68K-to-SH2 DREQ FIFO streaming (`RV=0`) with lockstep Desktop Ebitengine SuperVDP parity.
- **Tier-1 `audio/pwm` package**: 12-bit stereo 32X PWM audio (`11025`/`22050 Hz`), SH-2 DMAC Channel 1 double-buffered SDRAM feeder, `CPWM` v1 baked audio banks via `chibiten bake`, and frame-locked Desktop `AudioMixer` parity.
- **Tier-2 `hw/32x` package**: Direct escape hatch for 32X SuperVDP, BGR555 CRAM, Auto-Fill, Line Table, Framebuffer/Overwrite Image, `COMM0-7` doorbells, DREQ FIFO, SH-2 cache purge (`InvalidateCache`/`CleanCache`), and PWM DMAC registers.
- **3-axis build tags & `target` flags**: Added `chibiten_target_32x`, `chibiten_target_32xcd`, `chibiten_cpu_sh2`, `chibiten_cpu_sh2_master`, `chibiten_cpu_sh2_slave`, and `target.Has32X`, `HasSuperVDP`, `HasPWM`, `Is32X`, `Is32XCD`.
- **PicoDrive verification & showcases**: Auto-selected `picodrive_libretro` in `chibiten verify` for `.32x` and `32xcd`, plus `examples/s32x_showcase` (4-act Dual SH-2 cartridge demo) and `examples/s32xcd_showcase` (playable 4-CPU Starbreaker 32X CD demo).
- **Documentation & Agent Skill**: Added `skills/chibiten-32x/SKILL.md`, refreshed `plugin.json`, `rules/AGENTS.md`, `README.md`, and companion skills, and added CI showcase build gates for `s32x_showcase` and `s32xcd_showcase`.

### Removed
- Removed the legacy `docs/gdd/mugen-tenshi-paprikat/` folder (now maintained in its own repository).

## [0.3.0] - 2026-12-31

### Added
- **60 FPS verification recording (`chibiten verify`)**: Added `-video` MP4 recording, `-slowmo` export, `-video-scale`, `-video-range`, and continuity telemetry.
- **Mega CD disc-pack baker (`chibiten bake discpack`)**: Added disc-pack authoring mode and zero-copy `CPAK` readers.
- **Sega 32X architecture specification**: Published `docs/spec/06-sega-32x.md` and demoscene research notes in `docs/research/`.
- **Desktop & WebAssembly Sega CD parity**: Added manifest, CD-DA, and `_BURAM` SRAM parity for Desktop/WASM runs.

### Fixed
- Hardened the clean-room Universal Sega CD BIOS (`internal/bios/cdbios`) intro state machine and raster timing.
- Resolved Mega Drive and Sega CD P0/P1 hardware-parity bugs and remediated security audit findings across runtime and tooling.
- Improved Sub-68K tilemap/physics support and stripped unused CSB buffers.

## [0.2.0] - 2026-12-19

### Added
- **Sega CD / Mega-CD target (`-target segacd`)**: Added pure-Go Mode 1 ISO-9660 + CUE disc builder, Native Dual-CPU `segacd` runtime (`Mode1M` / `Mode2M`, `MirroredCSBBytes`), `disc.Arena` streaming, `asic.Viewport`, 8-channel RF5C164 `audio/pcm`, and `audio/z80sram`.
- **Clean-room Universal Sega CD BIOS (`chibiten bios`)**: Built the 128 KB Universal Sega CD BIOS in Strict Hardware Go (`internal/bios/cdbios`).
- **Experimental video extensions (`chibiten/x`)**: Added opt-in `x/palette` (Shadow/Highlight + HBlank raster splits) and `x/directcolor` (512-color CRAM DMA).
- **Headless libretro verification (`chibiten verify`)**: Added Genesis Plus GX headless verification with scripted inputs, PNG screenshots, and audio RMS checks.
- **Agent plugin & release pipeline**: Added `plugin.json`, `rules/AGENTS.md`, bundled `skills/` (`chibiten`, `chibiten-cd`, `chibiten-art`, `chibiten-sound`, `chibiten-hw`), and 6-target pure-Go release builds (`v0.2.1`–`v0.2.3` refined packaging and test suites).

## [0.1.0] - 2026-12-03

### Added
- **Initial Mega Drive / Genesis engine & compiler**: Pure-Go MC68000 and Z80 backends compiling Strict Hardware Go to bare-metal `.md` ROMs with zero C toolchains.
- **Desktop Ebitengine parity**: Faithful Mega Drive VDP, YM2612 FM, and SN76489 PSG simulator (`chibiten run`, `chibiten.HeadlessHost`).
- **Tier-1 gameplay & audio packages**: `chibiten`, `actor`, `audio`, `audio/csb` (`.cmml` -> `.csb` Z80 driver), `compress` (ZX0/UFTC), `fixed`, `input`, `physics`, `scene`, `sprite`, `sram`, `tilemap`, `ui`, plus Tier-2 `hw/md` and `hw/z80`.
- **CLI toolchain**: `chibiten init`, `check`, `run`, `build`, `bake`, `audio`, and `doctor` (`v0.1.1`–`v0.1.2` added shared `.rodata` analysis, SRAM fixes, and hardware parity improvements).
