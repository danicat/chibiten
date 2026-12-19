<p align="center">
  <img src="docs/assets/chibiten_logo.png" alt="Chibiten" width="680">
</p>

# Chibiten

**Chibiten** is a pure-Go 2D retro game engine and bare-metal compiler toolchain for Sega Mega Drive / Genesis (`.md` ROMs) and Sega CD / Mega-CD (`.iso` + `.cue` disc images). Write your game once in **Strict Hardware Go** (or the Ebitengine compatibility subset), iterate natively on desktop via [Ebitengine](https://ebitengine.org/), and compile directly to MC68000, Dual-68000, and Z80 machine code with zero C toolchains or external disc tools.

- **Mega Drive / Genesis:** Single-binary `.md` ROMs (`7.67 MHz` MC68000 + `3.58 MHz` Z80 `.csb` FM/PSG audio).
- **Sega CD / Mega-CD:** Native Dual-CPU `1M/1M` and `2M` Word RAM engine (`segacd`), ISO-9660 streaming (`disc`), hardware Graphics ASIC scaling/rotation (`asic`), 8-channel stereo RF5C164 PCM (`audio/pcm`), Backup RAM (`sram`), and a clean-room Universal Sega CD BIOS (`examples/cdbios`).
- **Experimental hardware extensions (`chibiten/x`):** Opt-in Shadow/Highlight + CRAM-dot-free HBlank raster palette splits (`x/palette`) and 512-color Direct Color CRAM DMA (`x/directcolor`).
- **Agent-ready verification:** Sub-second 68000 symbol profiling (`chibiten check -profile`) and headless libretro Genesis Plus GX verification with scripted inputs, audio RMS, and PNG captures (`chibiten verify`).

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

# Build a Dual-CPU Sega CD .iso + .cue disc image from the repository examples
chibiten check -target segacd -profile -top 10 ./examples/aethervanguard
chibiten build -target segacd -o build/aethervanguard.iso ./examples/aethervanguard
```

---

## Showcase

### Sega CD (Dual-CPU 1M/1M, Graphics ASIC & Clean-Room BIOS)

| Aether Vanguard (Dual-CPU 1M/1M Shmup, 60 FPS) | Chibiten Universal Sega CD BIOS ("Awakening in Orbit") |
| :---: | :---: |
| ![Aether Vanguard gameplay](docs/assets/aethervanguard_gameplay.gif) | ![Chibiten Universal Sega CD BIOS intro](docs/assets/cdbios_intro.gif) |

| Aether Vanguard: Title Screen | Aether Vanguard: Stage 1A Station Escape | Chibiten CD BIOS: Home Menu (`x/palette` Aurora) |
| :---: | :---: | :---: |
| ![Aether Vanguard title](docs/assets/aethervanguard_title.png) | ![Aether Vanguard Stage 1A](docs/assets/aethervanguard_screenshot.png) | ![Chibiten CD BIOS home](docs/assets/cdbios_home.png) |

### Sega Mega Drive / Genesis (Cartridge ROMs, 60 FPS)

| Chibi Tenshi (Paprika, Shoyu & Sophie, 60 FPS) | Starblade (Horizontal Shmup, 60 FPS) | Relic Run (Action-Platformer, 60 FPS) |
| :---: | :---: | :---: |
| ![Chibi Tenshi gameplay](docs/assets/chibitenshi_gameplay.gif) | ![Starblade gameplay](docs/assets/starblade_gameplay.gif) | ![Relic Run gameplay](docs/assets/relicrun_gameplay.gif) |

| Chibi Tenshi: Title (`x/palette` Sky Gradient) | Chibi Tenshi: Cat-Girl Form | Chibi Tenshi: Pure Cat Form |
| :---: | :---: | :---: |
| ![Chibi Tenshi title](docs/assets/chibitenshi_title.png) | ![Chibi Tenshi gameplay](docs/assets/chibitenshi_screenshot.png) | ![Chibi Tenshi cat form](docs/assets/chibitenshi_cat_form.png) |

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
| [`chibiten-art`](skills/chibiten-art/SKILL.md) | 16-bit sprite sheets, RGB333 palettes, chroma-keying, uniform scaling, parallax backdrops, and VBlank DMA baking. |
| [`chibiten-sound`](skills/chibiten-sound/SKILL.md) | 10-channel YM2612 FM + SN76489 PSG composition in `.cmml`, Z80 `.csb` banks, RF5C164 PCM, and `audio/z80sram`. |
| [`chibiten-hw`](skills/chibiten-hw/SKILL.md) | Opt-in Tier-2 direct hardware escape hatches (`hw/md`, `hw/mcd`, `hw/z80`). |

### Recommended agent inner loop

```bash
# 1. Check Strict Hardware Go rules, RAM budgets, and top 68000 hotspots
chibiten check -profile -top 10 .

# 2. Build Mega Drive .md or Sega CD .iso + .cue
chibiten build -o build/game.md .
chibiten build -target segacd -o build/game.iso .

# 3. Verify headlessly in Genesis Plus GX (~150 ms for 300 frames (5 s of 60 FPS gameplay), PNG captures + audio RMS)
chibiten verify -frames 300 -input "120-130:start" -shot 60,180,300 -out build/shots build/game.md
```

---

## Command-line reference

| Command | Purpose | Key flags |
| :--- | :--- | :--- |
| `chibiten init <name>` | Scaffold a new Strict Hardware Go project | `-dir <dir>`, `-chibiten-path <path>` |
| `chibiten check [pkg]` | Enforce Strict Hardware Go and console RAM/VRAM budgets | `-target segacd`, `-profile`, `-top N`, `-cd-mode dual-cpu` |
| `chibiten run [pkg]` | Run natively on desktop (Ebitengine) or launch in emulator | `-target segacd`, `-emu auto\|<path>`, `-unrestricted`, `-cd-bios universal` |
| `chibiten build [pkg]` | Compile bare-metal `.md` ROM or Sega CD `.iso` + `.cue` | `-o <file>`, `-target segacd`, `-region us\|eu\|jp`, `-cd-mode`, `-cd-word-ram 1m\|2m`, `-cd-main`, `-cd-sub`, `-cd-dir`, `-cd-audio`, `-cd-bios` |
| `chibiten bios [build]` | Build the 128 KB clean-room Universal Sega CD BIOS | `-o <file>`, `-minimal`, `-directcolor` |
| `chibiten verify <rom\|cue>` | Run headless Genesis Plus GX verification with video + audio RMS (requires cgo on macOS/Linux) | `-frames N`, `-input "<frames:btns>"`, `-shot <frames>`, `-out <dir>`, `-system-dir <dir>`, `-json` |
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
          ├──► go run .                            ──► Desktop / WebAssembly (Ebitengine VDP + YM2612/PSG/PCM synth)
          ├──► chibiten build -o game.md .         ──► Bare-metal Mega Drive .md ROM (MC68000 + Z80)
          └──► chibiten build -target segacd .     ──► Bootable Sega CD .iso + .cue (Dual MC68000 + Z80)
```

### Public packages

Chibiten splits its public API into portable **Tier-1** packages (which run identically on desktop Ebitengine and bare-metal Sega hardware) and opt-in **Tier-2** direct hardware escape hatches (for raw 68000, Sega CD Gate Array, and Z80 register access).

#### Core portable APIs (Tier-1)
- [`chibiten`](https://pkg.go.dev/github.com/danicat/chibiten): `Screen`, `Game`, `FrameGame`, `HeadlessHost`, palettes, planes, sprites, Window HUD, and VBlank DMA scheduling.
- [`chibiten/target`](https://pkg.go.dev/github.com/danicat/chibiten/target): compile-time capability flags (`HasCDDA`, `HasDisc`, `HasPCM`, `HasASIC`, `HasBackupRAM`, `IsSegaCD`, `Unrestricted`).
- [`chibiten/input`](https://pkg.go.dev/github.com/danicat/chibiten/input): 3-button and 6-button controller polling, edge triggers, and action bindings.
- [`chibiten/audio`](https://pkg.go.dev/github.com/danicat/chibiten/audio), [`chibiten/audio/csb`](https://pkg.go.dev/github.com/danicat/chibiten/audio/csb), [`chibiten/audio/pcm`](https://pkg.go.dev/github.com/danicat/chibiten/audio/pcm), and [`chibiten/audio/z80sram`](https://pkg.go.dev/github.com/danicat/chibiten/audio/z80sram): portable FM/PSG/CD-DA controls, Z80 `.csb` sound banks, 8-channel stereo RF5C164 PCM (`CPCM` v1), and zero-Word-RAM Z80 SRAM-resident FM/PSG banks (`Z8SR`, up to 4.5 KB).
- [`chibiten/fixed`](https://pkg.go.dev/github.com/danicat/chibiten/fixed): Q16.16 and Q8.8 fixed-point math and integer trigonometry.
- [`chibiten/sram`](https://pkg.go.dev/github.com/danicat/chibiten/sram): checksummed battery-backed save slots (cartridge SRAM on Mega Drive, `_BURAM` on Sega CD).
- [`chibiten/compress`](https://pkg.go.dev/github.com/danicat/chibiten/compress): zero-heap ZX0 and UFTC ROM decompression intrinsics.

#### Sega CD portable APIs (Tier-1)
- [`chibiten/segacd`](https://pkg.go.dev/github.com/danicat/chibiten/segacd): Native Dual-CPU Sega CD runtime (`SubApp`/`MainApp`, default pipelined `Mode1M` + pipelined `Mode2M`, dynamic `1M <-> 2M` switching, `MemoryPlan` with `MirroredCSBBytes`) and Desktop/Headless parity runner.
- [`chibiten/disc`](https://pkg.go.dev/github.com/danicat/chibiten/disc): zero-WRAM ISO-9660 streaming (`disc.Arena`), `disc.OpenPack` (`.PAK`), Sub-68K PRG-RAM `disc.Cache`, and asynchronous `disc.Prefetcher`.
- [`chibiten/asic`](https://pkg.go.dev/github.com/danicat/chibiten/asic): portable `asic.Viewport` for Sega CD Graphics ASIC stamp-map rotation, scaling, and Mode-7 perspective with Desktop software parity.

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
- [`chibiten/hw/z80`](https://pkg.go.dev/github.com/danicat/chibiten/hw/z80): Z80 audio coprocessor worker and host primitives (`z80.Launch` multi-CPU compiler intrinsic).

### Examples and recipes

| Example | Platform | Description | Features exercised |
| :--- | :--- | :--- | :--- |
| [`examples/aethervanguard`](examples/aethervanguard) | Sega CD | Native Dual-CPU `1M/1M` space shooter | `segacd` (`SubApp`/`MainApp`, dynamic `1M <-> 2M` ASIC Earth), `disc.Cache`, 16-slot `audio/pcm` SFX, multi-act Z80 `.csb` music, Window HUD, `_BURAM` |
| [`examples/cdbios`](examples/cdbios) | Sega CD BIOS | Clean-room Universal Sega CD BIOS UI | `x/palette` HBlank aurora + Shadow/Highlight, opt-in `-directcolor` 512-color intro (`x/directcolor`), CD Player, `_BURAM` Memory Manager, `<= 64 KB` Main ROM |
| [`examples/cddemo`](examples/cddemo) | Sega CD | Single-CPU Tier-1 Sega CD showcase | `disc` ISO-9660 file loading, Red Book CD-DA (`audio.PlayTrack`), `sram` Backup RAM, parallax starfield |
| [`examples/chibitenshi`](examples/chibitenshi) | Mega Drive | Cozy 5-biome sky-cloud platformer starring Paprika, Shoyu & Sophie | ROM-backed `tilemap.Map` + `Scroller`, `x/palette` HBlank sky gradients, dual-form physics, 10-channel Z80 `.csb` soundtrack, `scene.Director`, `sram` |
| [`examples/starblade`](examples/starblade) | Mega Drive | Horizontal arcade shoot-'em-up | 3-layer parallax scrolling, `actor` pools, `sprite`, `fixed` math, Z80 `.csb` soundtrack + SFX, `sram` |
| [`examples/relicrun`](examples/relicrun) | Mega Drive | Side-scrolling action-platformer | ROM-backed `tilemap.Map` + `Scroller`, `physics` slopes & one-way platforms, Z80 `.csb` audio, `ui` HUD, `scene` fades |
| [`examples/ebiten_starter`](examples/ebiten_starter) | Mega Drive | Standard Ebitengine compatibility starter | Compiles `github.com/hajimehoshi/ebiten/v2` code directly to a Mega Drive ROM |
| [`examples/recipes/`](examples/recipes) | Mega Drive | Focused feature recipes | `parallax`, `sprite_hud`, `sram_save`, `audio_sfx` |

### Architecture and specifications

- [01-language-subset.md](docs/spec/01-language-subset.md): Strict Hardware Go rules, constant folding, interface devirtualization, and `chibiten check`.
- [02-tinytamago-hal.md](docs/spec/02-tinytamago-hal.md): Bare-metal hardware abstraction, Mega Drive memory map, VDP VRAM layout, joypads, audio, and SRAM.
- [03-chibiten-engine.md](docs/spec/03-chibiten-engine.md): `Screen`, `FrameGame`, `Input`, `Audio`, `SaveRAM`, and desktop simulator fidelity rules.
- [04-assets-and-ir.md](docs/spec/04-assets-and-ir.md): `chibiten bake` asset pipeline, typed SSA IR, and MC68000 / Z80 code generation.
- [05-sega-cd.md](docs/spec/05-sega-cd.md): Sega CD (Mega-CD) target, Native Dual-CPU `segacd` runtime, Word RAM modes, ISO-9660 + CUE builder, Gate Array COMM IPC, and `chibiten verify`.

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
