# Chibiten Agent Rules

When working on a Go project that imports `github.com/danicat/chibiten`:

1. **Always verify with `chibiten check`**: Run `chibiten check -profile ./...` (or `go run github.com/danicat/chibiten/cmd/chibiten check -profile .`) after code changes before claiming Mega Drive compatibility.
2. **Enforce Strict Hardware Go idioms**:
   - Use fixed-size `[N]T` arrays in package-level globals or bounded structs instead of heap `make`, `append`, or `map`.
   - Use `github.com/danicat/chibiten/fixed` (`Q16_16` / `Q8_8`) or integer subpixels instead of floating-point math in gameplay loops.
   - Store read-only lookup tables and baked binary data as `string` constants or `//chibiten:rodata` variables so they stay in ROM rather than 64 KB WRAM.
   - Do not spawn goroutines or capture closures inside `Update`, `Draw`, or `Step`.
3. **Default to Tier-1 portable APIs**: Use `github.com/danicat/chibiten` and its flat gameplay packages (`audio`, `audio/csb`, `compress`, `fixed`, `input`, `physics`, `scene`, `sprite`, `sram`, `tilemap`, `actor`, `ui`). Only import Tier-2 packages (`github.com/danicat/chibiten/hw/md`, `github.com/danicat/chibiten/hw/z80`) when the user explicitly asks for direct Mega Drive hardware or custom Z80 coprocessor access.
4. **Use data-driven ROM scenarios (`tilemap.Map` / `ChunkMap` + `tilemap.Scroller`)**: Never allocate large `[W*H]` level arrays in WRAM or build stages procedurally bit-by-bit in `resetRun()`. Bake level nametables and 4-bit collision attributes into ROM `const` strings (`tilemap.Map` or `tilemap.ChunkMap`), drive scrolling and parallax with `tilemap.Scroller` + `ParallaxConfig`, and resolve physics directly against ROM maps (`MoveAndCollide` / `ResolveChunkMapBody`).
5. **Use `.cmml` + `audio/csb` for game soundtracks**: Author music and SFX in `.cmml` and bake into `.csb` (`chibiten audio bake` + `csb.Start` / `csb.PlayBGM` / `csb.PlaySFX`) so audio runs on the Z80 coprocessor with full 10-channel FM/PSG polyphony. Do not hand-roll a monophonic 68K step sequencer over raw `audio.FMNoteOn` for full game soundtracks.
6. **Stay within console budgets**: Respect the Mega Drive hardware limits (64 KB WRAM, 64 KB VRAM / 2048 8x8 tiles, 4x16 RGB333 palettes, 80 hardware sprites, 7.2 KB NTSC VBlank DMA budget).
