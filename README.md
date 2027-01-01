<p align="center">
  <img src="docs/assets/chibiten_logo.png" alt="Chibiten" width="680">
</p>

# Chibiten

**Chibiten** is a pure-Go 2D retro game engine and bare-metal compiler toolchain for Sega Mega Drive / Genesis (`.md` ROMs), Sega CD / Mega-CD (`.iso` + `.cue` disc images), Sega 32X (`.32x` ROMs), and Sega 32X CD (4-CPU `.iso` + `.cue` disc images). Write your game once in **Strict Hardware Go** (or the Ebitengine compatibility subset), iterate natively on desktop via [Ebitengine](https://ebitengine.org/), and compile directly to MC68000, Dual-68000, Dual Hitachi SH-2, and Z80 machine code with zero C toolchains or external disc tools.

- **Mega Drive / Genesis:** Single-binary `.md` ROMs (`7.67 MHz` MC68000 + `3.58 MHz` Z80 `.csb` FM/PSG audio).
- **Sega CD / Mega-CD:** Native Dual-CPU `1M/1M` and `2M` Word RAM engine (`segacd`), ISO-9660 streaming (`disc`), hardware Graphics ASIC scaling/rotation (`asic`), 8-channel stereo RF5C164 PCM (`audio/pcm`), Backup RAM (`sram`), and a clean-room Universal Sega CD BIOS (`internal/bios/cdbios`).
- **Sega 32X & 32X CD:** Pure-Go Hitachi SH-2 backend (`23.01 MHz` Master + Slave SH-2), `s32x` Dual SH-2 runtime with 256 KB SDRAM `MemoryPlan`, `FrameSurface` SuperVDP compositing (`ModePacked8`, `ModeDirect15`, `ModeRLE`), 12-bit stereo PWM audio (`audio/pwm`), 68K-to-SH2 DREQ FIFO streaming, and 4-CPU (+Z80) `32xcd` disc packaging.
- **Experimental hardware extensions (`chibiten/x`):** Opt-in Shadow/Highlight + CRAM-dot-free HBlank raster palette splits (`x/palette`) and 512-color Direct Color CRAM DMA (`x/directcolor`).
- **Agent-ready verification:** Sub-second 68000 symbol profiling (`chibiten check -profile`) and headless libretro verification (`chibiten verify` via Genesis Plus GX for Mega Drive/Sega CD and PicoDrive for 32X/32X CD) with scripted inputs, audio RMS, PNG captures, and 60 FPS MP4/slow-mo video export (`-video`, `-slowmo`).

---

## Quickstart

Requires Go 1.26 or later:

```bash
# Install the CLI and check local toolchains, emulators, and libretro cores
go install github.com/danicat/chibiten/cmd/chibiten@latest
chibiten doctor

# Scaffold a Mega Drive project, run it natively on desktop, and build a .md ROM
chibiten init mygame && cd mygame
chibiten run .
chibiten build -o mygame.md .

# Build a Sega CD .iso + .cue disc image and clean-room Universal Sega CD BIOS
chibiten check -target segacd -profile -top 10 .
chibiten build -target segacd -o build/mygame.iso .
chibiten bios build -o build/chibiten_cd_bios.bin

# Build the Sega 32X (.32x) and 4-CPU Sega 32X CD (.iso + .cue) showcases
chibiten build -target 32x -32x-mode=multi-cpu \
  -32x-main ./examples/s32x_showcase/main68k \
  -32x-master ./examples/s32x_showcase/master \
  -32x-slave ./examples/s32x_showcase/slave \
  -o build/s32x_showcase.32x
chibiten build -target 32xcd -o build/s32xcd_showcase.iso ./examples/s32xcd_showcase
```

---

## Showcase

### Clean-Room Universal Sega CD BIOS ("Awakening in Orbit")

| Boot Intro (`x/palette` Aurora + Direct Color Option) | Home Menu & CD Player (`internal/bios/cdbios`) |
| :---: | :---: |
| ![Chibiten Universal Sega CD BIOS intro](docs/assets/cdbios_intro.gif) | ![Chibiten CD BIOS home](docs/assets/cdbios_home.png) |

### Sega 32X & 32X CD Showcases

- [`examples/s32x_showcase`](examples/s32x_showcase): 4-act Dual SH-2 cartridge showcase (`ModePacked8`, `ModeDirect15` at `320x200`, `ModeRLE`, split-band Master/Slave rendering, `s32x.MemoryPlan`, DREQ streaming, and stereo `audio/pwm` mixed with YM2612/PSG).
- [`examples/s32xcd_showcase`](examples/s32xcd_showcase): Playable 4-CPU (+Z80) Starbreaker 32X CD showcase (`chibiten.toml`, ISO-9660 `STAGE1.BIN` streaming over `Sub-68K -> Word RAM -> Main-68K -> DREQ -> SH-2`, `SH2.BIN` SDRAM boot, and stereo PWM + FM/PSG).

---

## Configure your coding agent

Chibiten ships as a repo-root agent plugin (`plugin.json`, `rules/`, `skills/`) containing always-on rules and domain skills so a coding agent enforces Strict Hardware Go, 64 KB WRAM / 512 KB PRG-RAM budgets, `.cmml`/`.csb` Z80 audio, and headless hardware verification automatically.

### Install the plugin

- **Google Antigravity (CLI):** Install directly from GitHub to activate `rules/AGENTS.md` and all bundled skills:

```bash
agy plugin install https://github.com/danicat/chibiten
```

  For local development from a clone of this repository, symlink the repository root into `~/.gemini/config/plugins/chibiten`:

```bash
ln -s /path/to/chibiten ~/.gemini/config/plugins/chibiten
```

- **Other coding agents (Claude Code, Cursor, Codex, Gemini CLI):** Copy [`rules/AGENTS.md`](rules/AGENTS.md) into your workspace instructions and point your agent at [`skills/`](skills/).

| Skill | What it teaches your agent |
| :--- | :--- |
| [`chibiten`](skills/chibiten/SKILL.md) | Strict Hardware Go rules, WRAM/VRAM/DMA budgets, portable Tier-1 packages, and `chibiten check` / `verify` loops. |
| [`chibiten-cd`](skills/chibiten-cd/SKILL.md) | Dual-CPU `1M/1M` vs `2M` Word RAM, `segacd`, `disc`, `asic`, `audio/pcm`, `audio/z80sram`, `x/palette`, `x/directcolor`, and real-hardware Sega CD traps. |
| [`chibiten-32x`](skills/chibiten-32x/SKILL.md) | Dual SH-2 `s32x` runtime, 256 KB SDRAM `MemoryPlan`, SuperVDP `FrameSurface` mixing, `audio/pwm`, DREQ FIFO (`RV=0`), 4-CPU `32xcd` builds, and real-hardware 32X traps. |
| [`chibiten-art`](skills/chibiten-art/SKILL.md) | 16-bit sprite sheets, RGB333 palettes, chroma-keying, uniform scaling, parallax backdrops, and VBlank DMA baking. |
| [`chibiten-sound`](skills/chibiten-sound/SKILL.md) | 10-channel YM2612 FM + SN76489 PSG composition in `.cmml`, Z80 `.csb` banks, RF5C164 PCM, `audio/z80sram`, and 32X stereo `audio/pwm`. |
| [`chibiten-hw`](skills/chibiten-hw/SKILL.md) | Opt-in Tier-2 direct hardware escape hatches (`hw/md`, `hw/mcd`, `hw/32x`, `hw/z80`). |

### Recommended agent inner loop

```bash
# 1. Check Strict Hardware Go rules, RAM budgets, and top 68000 hotspots
chibiten check -profile -top 10 .

# 2. Build Mega Drive .md, Sega CD .iso + .cue, Sega 32X .32x, or 32X CD .iso + .cue
chibiten build -o build/game.md .
chibiten build -target segacd -o build/game.iso .
chibiten build -target 32xcd -o build/game_32xcd.iso .

# 3. Verify headlessly (Genesis Plus GX for MD/CD, PicoDrive for 32X/32X CD) with PNGs, audio RMS, and MP4/slow-mo export
chibiten verify -frames 300 -input "120-130:start" -shot 60,180,300 -out build/shots \
  -video build/showcase.mp4 -slowmo build/slowmo.mp4 build/game.md
```

---

## Command-line reference

| Command | Purpose | Key flags |
| :--- | :--- | :--- |
| `chibiten init <name>` | Scaffold a new Strict Hardware Go project | `-dir <dir>`, `-chibiten-path <path>` |
| `chibiten check [pkg]` | Enforce Strict Hardware Go and console RAM/VRAM/SDRAM budgets | `-target segacd\|32x\|32xcd`, `-profile`, `-top N`, `-cd-mode`, `-32x-mode`, `-32x-main/-master/-slave` |
| `chibiten run [pkg]` | Run natively on desktop (Ebitengine) or launch in emulator | `-target segacd\|32x\|32xcd`, `-emu auto\|<path>`, `-unrestricted`, `-cd-bios universal` |
| `chibiten build [pkg]` | Compile bare-metal `.md`, `.32x`, Sega CD, or 32X CD `.iso` + `.cue` | `-o <file>`, `-target segacd\|32x\|32xcd`, `-region us\|eu\|jp`, `-cd-mode`, `-cd-word-ram 1m\|2m`, `-cd-main/-sub/-dir/-audio`, `-32x-mode`, `-32x-main/-master/-slave` |
| `chibiten bios [build]` | Build the 128 KB clean-room Universal Sega CD BIOS | `-o <file>`, `-minimal`, `-directcolor` |
| `chibiten verify <rom\|cue>` | Run headless Genesis Plus GX (MD/CD) or PicoDrive (32X/32X CD) verification with video + audio RMS (requires cgo on macOS/Linux) | `-frames N`, `-input "<frames:btns>"`, `-shot <frames>`, `-out <dir>`, `-video <mp4>`, `-slowmo <mp4>`, `-system-dir <dir>`, `-json` |
| `chibiten bake <manifest.json>` | Bake PNG/tilemap manifests into ROM-ready Go sources | `-o <file>`, `-pkg <name>` |
| `chibiten audio <subcmd>` | Author, check, live-play, and bake `.cmml` -> `.csb` sound banks | `presets`, `check`, `live`, `bake -o <out.csb>` |
| `chibiten doctor` | Inspect Go toolchain, emulators, and libretro core paths | (none) |

### Clean-room Sega CD BIOS

```bash
# Build the 128 KB Universal Sega CD BIOS (320x224 x/palette intro, or -directcolor for 512-color intro)
chibiten bios build -o build/chibiten_cd_bios.bin
chibiten bios build -directcolor -o build/chibiten_cd_bios_dc.bin
```

---

## Technical details

```text
  Go game source (Strict Hardware Go or Ebitengine subset)
          │
          ├──► go run .                            ──► Desktop / WebAssembly (Ebitengine SuperVDP + YM2612/PSG/PCM/PWM synth)
          ├──► chibiten build -o game.md .         ──► Bare-metal Mega Drive .md ROM (MC68000 + Z80)
          ├──► chibiten build -target segacd .     ──► Bootable Sega CD .iso + .cue (Dual MC68000 + Z80)
          ├──► chibiten build -target 32x .        ──► Bare-metal Sega 32X .32x ROM (Dual SH-2 + MC68000 + Z80)
          └──► chibiten build -target 32xcd .      ──► Bootable Sega 32X CD .iso + .cue (4-CPU + Z80)
```

### Public packages

Chibiten splits its public API into portable **Tier-1** packages (which run identically on desktop Ebitengine and bare-metal Sega hardware) and opt-in **Tier-2** direct hardware escape hatches (for raw 68000, Sega CD Gate Array, and Z80 register access).

#### Core portable APIs (Tier-1)
- [`chibiten`](https://pkg.go.dev/github.com/danicat/chibiten): `Screen`, `Game`, `FrameGame`, `HeadlessHost`, palettes, planes, sprites, Window HUD, and VBlank DMA scheduling.
- [`chibiten/target`](https://pkg.go.dev/github.com/danicat/chibiten/target): compile-time capability flags (`HasCDDA`, `HasDisc`, `HasPCM`, `HasASIC`, `HasBackupRAM`, `Has32X`, `HasSuperVDP`, `HasPWM`, `IsSegaCD`, `Is32X`, `Is32XCD`, `Unrestricted`).
- [`chibiten/input`](https://pkg.go.dev/github.com/danicat/chibiten/input): 3-button and 6-button controller polling, edge triggers, and action bindings.
- [`chibiten/audio`](https://pkg.go.dev/github.com/danicat/chibiten/audio), [`chibiten/audio/csb`](https://pkg.go.dev/github.com/danicat/chibiten/audio/csb), [`chibiten/audio/pcm`](https://pkg.go.dev/github.com/danicat/chibiten/audio/pcm), [`chibiten/audio/pwm`](https://pkg.go.dev/github.com/danicat/chibiten/audio/pwm), and [`chibiten/audio/z80sram`](https://pkg.go.dev/github.com/danicat/chibiten/audio/z80sram): portable FM/PSG/CD-DA controls, Z80 `.csb` sound banks, 8-channel stereo RF5C164 PCM (`CPCM` v1), 12-bit stereo 32X PWM (`CPWM` v1 + SH-2 DMAC feeder), and zero-Word-RAM Z80 SRAM-resident FM/PSG banks (`Z8SR`, up to 4.5 KB).
- [`chibiten/fixed`](https://pkg.go.dev/github.com/danicat/chibiten/fixed): Q16.16 and Q8.8 fixed-point math and integer trigonometry.
- [`chibiten/sram`](https://pkg.go.dev/github.com/danicat/chibiten/sram): checksummed battery-backed save slots (cartridge SRAM on Mega Drive, `_BURAM` on Sega CD).
- [`chibiten/compress`](https://pkg.go.dev/github.com/danicat/chibiten/compress): zero-heap ZX0 and UFTC ROM decompression intrinsics.

#### Sega CD portable APIs (Tier-1)
- [`chibiten/segacd`](https://pkg.go.dev/github.com/danicat/chibiten/segacd): Native Dual-CPU Sega CD runtime (`SubApp`/`MainApp`, default pipelined `Mode1M` + pipelined `Mode2M`, dynamic `1M <-> 2M` switching, `MemoryPlan` with `MirroredCSBBytes`) and Desktop/Headless parity runner.
- [`chibiten/disc`](https://pkg.go.dev/github.com/danicat/chibiten/disc): zero-WRAM ISO-9660 streaming (`disc.Arena`), `disc.OpenPack` (`.PAK`), Sub-68K PRG-RAM `disc.Cache`, and asynchronous `disc.Prefetcher`.
- [`chibiten/asic`](https://pkg.go.dev/github.com/danicat/chibiten/asic): portable `asic.Viewport` for Sega CD Graphics ASIC stamp-map rotation, scaling, and Mode-7 perspective with Desktop software parity.

#### Sega 32X & 32X CD portable APIs (Tier-1)
- [`chibiten/s32x`](https://pkg.go.dev/github.com/danicat/chibiten/s32x): Dual SH-2 + Main-68K runtime (`RunMain`/`RunMaster`/`RunSlave`, `DispatchSlave`), deterministic 256 KB SDRAM `MemoryPlan`, `FrameSurface` (`ModePacked8`, `ModeDirect15` `<= 320x200`, `ModeRLE`, `PRI`/`Through` SuperVDP compositing, VBlank `Flip`), and 68K-to-SH2 DREQ FIFO streaming (`RV=0`) with lockstep Desktop parity.
- [`chibiten/audio/pwm`](https://pkg.go.dev/github.com/danicat/chibiten/audio/pwm): 12-bit stereo 32X PWM audio (`11025`/`22050 Hz`), SH-2 DMAC Ch1 double-buffered SDRAM feeder, `CPWM` v1 baked banks, and frame-locked Desktop `AudioMixer` parity.

#### Gameplay libraries (Tier-1)
- [`chibiten/actor`](https://pkg.go.dev/github.com/danicat/chibiten/actor): fixed-capacity entity pools and spawners.
- [`chibiten/physics`](https://pkg.go.dev/github.com/danicat/chibiten/physics): AABB, tile-attribute, one-way platform, conveyor, and slope collision.
- [`chibiten/scene`](https://pkg.go.dev/github.com/danicat/chibiten/scene): scene state machines, mode directors, and fade/wipe transitions.
- [`chibiten/sprite`](https://pkg.go.dev/github.com/danicat/chibiten/sprite): metasprites, animation clips, and dynamic sprite-sheet rendering.
- [`chibiten/tilemap`](https://pkg.go.dev/github.com/danicat/chibiten/tilemap): scrolling planes, parallax bands, and chunked 32x24 maps.
- [`chibiten/ui`](https://pkg.go.dev/github.com/danicat/chibiten/ui): bitmap fonts, HUD bars, 9-slice boxes, and dialog text boxes.

#### Experimental opt-in extensions (`chibiten/x`)
Zero cost when unused: importing standard `chibiten` or `segacd` pulls zero `x/` code or WRAM.
- [`chibiten/x/palette`](https://pkg.go.dev/github.com/danicat/chibiten/x/palette): Shadow/Highlight mode (~183 effective shades) and double-buffered CRAM-dot-free HBlank raster palette splits (`RasterTable`) for multi-band biome skies and gradients past 61 colors.
- [`chibiten/x/directcolor`](https://pkg.go.dev/github.com/danicat/chibiten/x/directcolor): 512-color forced-blank CRAM DMA rendering (`160x224` or split bands) with Sega CD `1M/1M` Word RAM surfaces, Word RAM +2 B DMA latch compensation, and Desktop preview parity (requires real hardware, BlastEm, or jgenesis; scanline-only emulators such as Genesis Plus GX collapse mid-line CRAM writes).

#### Direct hardware escape hatches (Tier-2 opt-in)
- [`chibiten/hw/md`](https://pkg.go.dev/github.com/danicat/chibiten/hw/md): direct 68000 Mega Drive hardware access (VDP registers/status/HV counter, VRAM/CRAM/VSRAM DMA, HBlank ISRs, YM2612/DAC/PSG, Z80 bus/RAM, joypads, SRAM lock, SSF2 bank switching).
- [`chibiten/hw/mcd`](https://pkg.go.dev/github.com/danicat/chibiten/hw/mcd): direct Sega CD Gate Array, Word RAM handoff (`DMNA`/`RET`), COMM IPC (`SendIPCCommand`/`SendIPCWithWordRAM`), RF5C164 PCM, and Graphics ASIC registers.
- [`chibiten/hw/32x`](https://pkg.go.dev/github.com/danicat/chibiten/hw/32x): direct Sega 32X SuperVDP, BGR555 CRAM, Auto-Fill, Line Table, Framebuffer/Overwrite Image, `COMM0-7` doorbells, DREQ FIFO, SH-2 cache purge, and PWM DMAC registers.
- [`chibiten/hw/z80`](https://pkg.go.dev/github.com/danicat/chibiten/hw/z80): Z80 audio coprocessor worker and host primitives (`z80.Launch` multi-CPU compiler intrinsic).

### Clean-room Universal Sega CD BIOS

- [`internal/bios/cdbios`](internal/bios/cdbios): Clean-room Universal Sega CD BIOS UI built in Strict Hardware Go (`x/palette` HBlank aurora + Shadow/Highlight, opt-in `-directcolor` 512-color intro via `x/directcolor`, CD Player, `_BURAM` Memory Manager, `<= 64 KB` Main ROM).

### Architecture and specifications

- [01-language-subset.md](docs/spec/01-language-subset.md): Strict Hardware Go rules, constant folding, interface devirtualization, and `chibiten check`.
- [02-tinytamago-hal.md](docs/spec/02-tinytamago-hal.md): Bare-metal hardware abstraction, Mega Drive memory map, VDP VRAM layout, joypads, audio, and SRAM.
- [03-chibiten-engine.md](docs/spec/03-chibiten-engine.md): `Screen`, `FrameGame`, `Input`, `Audio`, `SaveRAM`, and desktop simulator fidelity rules.
- [04-assets-and-ir.md](docs/spec/04-assets-and-ir.md): `chibiten bake` asset pipeline, typed SSA IR, and MC68000 / Z80 code generation.
- [05-sega-cd.md](docs/spec/05-sega-cd.md): Sega CD (Mega-CD) target, Native Dual-CPU `segacd` runtime, Word RAM modes, ISO-9660 + CUE builder, Gate Array COMM IPC, and `chibiten verify`.
- [06-sega-32x.md](docs/spec/06-sega-32x.md): Sega 32X and 32X CD target architecture, pure-Go Hitachi SH-2 backend, Dual SH-2 synchronization, SuperVDP framebuffer modes, stereo PWM, and PicoDrive verification.

---

## License

Apache License 2.0. See [LICENSE](LICENSE).

## Disclaimer

This is not an officially supported Google product. This project is not eligible for the Google Open Source Software Vulnerability Rewards Program.

---

<p align="center">
  <a href="https://github.com/danicat/catwalk">← Catwalk</a>
  &nbsp;&nbsp;|&nbsp;&nbsp;
  <a href="https://danicat.dev">=^.^= Cat-Verse Plugins</a>
  &nbsp;&nbsp;|&nbsp;&nbsp;
  <a href="https://github.com/danicat/dreams">Dreams →</a>
</p>
