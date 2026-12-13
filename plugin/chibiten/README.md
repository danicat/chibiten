# Chibiten Antigravity Plugin

Official Antigravity plugin for building 2D retro games with [Chibiten](https://github.com/danicat/chibiten) in Strict Hardware Go for desktop (Ebitengine), bare-metal Sega Mega Drive / Genesis ROMs, and bootable Sega CD / Mega-CD `.iso` + `.cue` disc images.

## Included Customizations

- **Rule** (`rules/AGENTS.md`): Always-on Strict Hardware Go, `.cmml` + `audio/csb` audio default, Sega CD Dual-CPU budgets, and Tier-1 API guardrails.
- **Skill `chibiten`**: Core programming guide covering CLI workflows (`init`, `bake`, `check -profile -top N`, `run`, `build`, `verify`, `audio`, `doctor`), discovery-first rules, 64 KB WRAM/VRAM budgets, 68K compiler constraints, Tier-1 APIs, dynamic `QueueTileDMA` streaming, and headless Genesis Plus GX / BlastEm 60 FPS verification.
- **Skill `chibiten-cd`**: Sega CD (Mega-CD) programming guide covering Native Dual-CPU `segacd` (`SubApp`/`MainApp`, default `Mode1M` + opt-in `Mode2M`, `MirroredCSBBytes`), `chibiten.toml`, `disc` zero-WRAM streaming, `asic.Viewport`, `audio/pcm` RF5C164 banks, `audio/z80sram`, `target` capability flags, `hw/mcd`, `x/palette`, `x/directcolor`, and real-hardware rules.
- **Skill `chibiten-art`**: Recommended 16-bit Sega Mega Drive art and sprite pipeline covering the 10 golden art rules, reference-driven generation, Character Sheets vs. per-action Sprite Sheets, unused chroma-key colors, uniform frame scaling, eye-preserving downsampling, RGB333 palettes, parallax backdrops, animated water, `chibiten bake` / ZX0 / UFTC compression, and common failure-mode guardrails.
- **Skill `chibiten-sound`**: Authentic 16-bit Mega Drive sound engineering and music composition using `.cmml` + `audio/csb` Z80 multi-CPU sound banks: full 10-channel FM+PSG arranging, FM3 4-note polyphonic chords, Koshiro-style stereo delay echoes, live TL filter sweeps, 5 classic 16-bit archetypes, harmonic voice-leading, multi-song `.csb` merging, and atomic priority-stealing SFX.
- **Skill `chibiten-hw`**: Tier-2 opt-in hardware escape hatches (`github.com/danicat/chibiten/hw/md`, `github.com/danicat/chibiten/hw/mcd`, and `github.com/danicat/chibiten/hw/z80`).
