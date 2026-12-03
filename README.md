<p align="center">
  <img src="docs/assets/chibiten_logo.png" alt="Chibiten" width="680">
</p>

# Chibiten

**Chibiten** is a pure-Go 2D retro game engine and bare-metal compiler toolchain. Write a game once in **Strict Hardware Go** (or the Ebitengine compatibility subset), test and debug it natively on desktop via [Ebitengine](https://ebitengine.org/), and compile the exact same Go code into a standalone Sega Mega Drive / Genesis `.md` ROM (MC68000 + Z80) with zero C toolchain dependencies.

```text
  Go game source (Strict Hardware Go or Ebitengine subset)
          │
          ├──► go run .                    ──► Desktop / WebAssembly (Ebitengine VDP + YM2612/PSG synth)
          └──► chibiten check && build     ──► Bare-metal .md ROM (MC68000 + Z80 + baked assets)
```

## Install

Requires Go 1.26 or later:

```bash
go install github.com/danicat/chibiten/cmd/chibiten@latest
```

## 5-Minute Quick Start

```bash
# 1. Scaffold a new Strict Hardware Go project
chibiten init mygame
cd mygame

# 2. Verify Strict Hardware Go rules and WRAM/VRAM budgets
chibiten check -profile .

# 3. Run natively on desktop
chibiten run .

# 4. Compile a bare-metal Sega Mega Drive ROM
chibiten build -o mygame.md .
```

## Public Packages

Chibiten splits its public API into three clear layers:

### Core (Tier-1 Portable)
- [`chibiten`](https://pkg.go.dev/github.com/danicat/chibiten): `Screen`, `Game`, `FrameGame`, `HeadlessHost`, palettes, planes, sprites, and DMA scheduling.
- [`chibiten/input`](https://pkg.go.dev/github.com/danicat/chibiten/input): 3-button and 6-button controller polling, edge triggers, and action bindings.
- [`chibiten/audio`](https://pkg.go.dev/github.com/danicat/chibiten/audio) & [`chibiten/audio/csb`](https://pkg.go.dev/github.com/danicat/chibiten/audio/csb): portable FM/PSG voice controls and the Chibiten Sound Bank (`.csb`) Z80 driver.
- [`chibiten/fixed`](https://pkg.go.dev/github.com/danicat/chibiten/fixed): Q16.16 and Q8.8 fixed-point math and integer trigonometry.
- [`chibiten/sram`](https://pkg.go.dev/github.com/danicat/chibiten/sram): checksummed battery-backed save slots.
- [`chibiten/compress`](https://pkg.go.dev/github.com/danicat/chibiten/compress): zero-heap ZX0 and UFTC ROM decompression intrinsics.

### Gameplay Libraries (Tier-1 Portable)
- [`chibiten/actor`](https://pkg.go.dev/github.com/danicat/chibiten/actor): fixed-capacity entity pools and spawners.
- [`chibiten/physics`](https://pkg.go.dev/github.com/danicat/chibiten/physics): AABB, tile-attribute, one-way platform, conveyor, and slope collision.
- [`chibiten/scene`](https://pkg.go.dev/github.com/danicat/chibiten/scene): scene state machines, mode directors, and fade/wipe transitions.
- [`chibiten/sprite`](https://pkg.go.dev/github.com/danicat/chibiten/sprite): metasprites, animation clips, and dynamic sprite-sheet rendering.
- [`chibiten/tilemap`](https://pkg.go.dev/github.com/danicat/chibiten/tilemap): scrolling planes and chunked 32x24 maps.
- [`chibiten/ui`](https://pkg.go.dev/github.com/danicat/chibiten/ui): bitmap fonts, HUD bars, 9-slice boxes, and dialog text boxes.

### Hardware Escape Hatch (Tier-2 Opt-In)
- [`chibiten/hw/md`](https://pkg.go.dev/github.com/danicat/chibiten/hw/md): direct 68000 Mega Drive hardware access (VDP registers/status/HV counter, VRAM/CRAM/VSRAM DMA, HBlank ISRs, raw YM2612/DAC/PSG pokes, Z80 bus/RAM, joypads, SRAM lock, and SSF2 bank switching).
- [`chibiten/hw/z80`](https://pkg.go.dev/github.com/danicat/chibiten/hw/z80): Z80 audio coprocessor worker and host primitives (`z80.Launch` multi-CPU compiler intrinsic).

## Showcase Demos & Recipes

| Chibi Tenshi (Paprika, Shoyu & Sophie, 60 FPS) | Starblade (Horizontal Shmup, 60 FPS) | Relic Run (Action-Platformer, 60 FPS) |
| :---: | :---: | :---: |
| ![Chibi Tenshi gameplay](docs/assets/chibitenshi_gameplay.gif) | ![Starblade gameplay](docs/assets/starblade_gameplay.gif) | ![Relic Run gameplay](docs/assets/relicrun_gameplay.gif) |

| Chibi Tenshi: Title Screen | Chibi Tenshi: Cat-Girl Form | Chibi Tenshi: Pure Cat Form |
| :---: | :---: | :---: |
| ![Chibi Tenshi title](docs/assets/chibitenshi_title.png) | ![Chibi Tenshi gameplay](docs/assets/chibitenshi_screenshot.png) | ![Chibi Tenshi cat form](docs/assets/chibitenshi_cat_form.png) |

| Example | Description | Features Exercised |
| :--- | :--- | :--- |
| [`examples/chibitenshi`](examples/chibitenshi) | Cozy 6-zone sky-cloud platformer starring Paprika, Shoyu & Sophie | ROM-backed `tilemap.Map` + `Scroller`, 6-band parallax, 32x32 metasprites, dual-form physics, 10-channel Z80 `.cmml`/`.csb` soundtrack, `scene.Director`, `sram` |
| [`examples/starblade`](examples/starblade) | Original horizontal arcade shoot-'em-up | 3-layer parallax scrolling, `actor` pools, `sprite`, `fixed` math, Z80 `.cmml`/`.csb` soundtrack + SFX, `sram` high scores |
| [`examples/relicrun`](examples/relicrun) | Original side-scrolling action-platformer | ROM-backed `tilemap.Map` + `Scroller`, `physics` slopes & one-way platforms, Z80 `.cmml`/`.csb` soundtrack + SFX, `ui` HUD, `sprite` animations, `scene` fades |
| [`examples/ebiten_starter`](examples/ebiten_starter) | Standard Ebitengine compatibility starter | Compiles `github.com/hajimehoshi/ebiten/v2` code directly to a Mega Drive ROM |
| [`examples/recipes/parallax`](examples/recipes/parallax) | Multi-layer parallax recipe | HBlank / per-row scroll splits |
| [`examples/recipes/sprite_hud`](examples/recipes/sprite_hud) | Sprite & Window HUD recipe | Metasprites + Window-plane HUD |
| [`examples/recipes/sram_save`](examples/recipes/sram_save) | Persistent save recipe | Checksummed `sram` read/write |
| [`examples/recipes/audio_sfx`](examples/recipes/audio_sfx) | Audio & SFX recipe | `audio` FM/PSG BGM and SFX playback |

## Architecture & Specifications

- [01-language-subset.md](docs/spec/01-language-subset.md): Strict Hardware Go rules, constant folding, interface devirtualization, and `chibiten check`.
- [02-tinytamago-hal.md](docs/spec/02-tinytamago-hal.md): Bare-metal hardware abstraction, Mega Drive memory map, VDP VRAM layout, joypads, audio, and SRAM.
- [03-chibiten-engine.md](docs/spec/03-chibiten-engine.md): `Screen`, `FrameGame`, `Input`, `Audio`, `SaveRAM`, and desktop simulator fidelity rules.
- [04-assets-and-ir.md](docs/spec/04-assets-and-ir.md): `chibiten bake` asset pipeline, typed SSA IR, and MC68000 / Z80 code generation.

## License

Apache License 2.0. See [LICENSE](LICENSE).

## Disclaimer

This is not an officially supported Google product. This project is not eligible for the Google Open Source Software Vulnerability Rewards Program.
