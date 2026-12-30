# Modern Mega Drive, Mega CD, and 32X Demoscene Hardware Techniques

## Executive Summary

Modern Sega demoscene productions and homebrew engines (such as TiTAN's *Overdrive 2*, SGDK's *XGM2*, Victor Luchitz's *Doom 32X Resurrection*, and XProger's *OpenLara* for 32X) achieve major performance gains by exploiting underused documented hardware features rather than fragile silicon bugs.

Chibiten already covers many high-payoff techniques: extended VBlank DMA budgeting (`DMAScheduler`), Shadow/Highlight and CRAM-dot-free HBlank palette splits (`x/palette`), 512-color Direct Color CRAM DMA (`x/directcolor`), per-column VScroll and per-line HScroll (`Screen`), `X = 0` hardware sprite masking (`Screen`), dynamic VRAM sprite tile caching (`sprite.Renderer`), YM2612 Channel 3 Special Mode and SSG-EG (`audio/csb` and `.cmml`), Sega CD `1M/1M` and `2M` Word RAM pipelines (`segacd`), CDC hardware DMA to PRG-RAM (`disc`), and Graphics ASIC affine and perspective floor rendering (`asic`).

**Recommendation:** Execute **nine focused follow-up feature cards** covering high-payoff, real-hardware-safe techniques across Chibiten's Tier-1 APIs and Tier-2 `hw/*` packages, and explicitly **reject silicon-dependent quirks** (such as the VDP Debug Register bitwise-AND trick and mid-frame SAT base swaps). Prioritize Mega Drive delayed sprite tile updates, automatic sprite-mask anchor emission, Z80 software PCM mixing, and Sega CD 1M chunky-to-planar rendering first; bake SH-2 scratchpad RAM, SuperVDP Overwrite Image, and Line Table scaling into Chibiten's upcoming Milestone 2 32X target (`ProfileM32X`) from day one.

---

## 1. Existing Chibiten Baseline

Before proposing new work, here is what Chibiten already ships so follow-up cards build on it rather than duplicate it:

- **Mega Drive DMA, Raster & Sprites:** Priority-sorted VBlank DMA scheduling with extended VBlank scanline budgeting (`DMAScheduler`), Shadow/Highlight mode and double-buffered CRAM-dot-free HBlank splits (`x/palette`), 512-color forced-blank CRAM DMA with DRAM refresh-slot compensation (`x/directcolor`), 2-cell VScroll and per-line HScroll (`Screen.SetVScrollColumns`, `SetVScrollColumn`, `SetHScrollLines`, `SetHScrollLine`), `X = 0` hardware sprite mask emission (`Screen.SetSpriteMask`, `Screen.AddSpriteMask`), and a fixed-capacity VRAM sprite tile cache (`sprite.Renderer`).
- **Mega Drive Audio:** Z80 `.csb` sound driver and `.cmml` compiler with YM2612 Channel 3 Special Mode (`doCh3Chord`) and SSG-EG looping envelopes (`FMOpParams.SSG` / `ssg` operator field), plus Z80 SRAM-resident FM/PSG banks (`audio/z80sram`).
- **Mega CD:** Dual-CPU `1M/1M` and `2M` Word RAM orchestration (`segacd`), ISO-9660 streaming and `.PAK` readers with CDC hardware DMA (`DD=5`) to PRG-RAM (`disc`), Graphics ASIC affine and perspective floor rendering (`asic.Viewport.RenderAffineDirect`, `RenderPerspectiveDirect`, `hw/mcd.EncodeASICTracePerspective`), and 8-channel RF5C164 PCM (`audio/pcm`).
- **Direct Hardware Escape Hatches:** `hw/md` (VDP registers, DMA copy/fill/VRAM-to-VRAM, HBlank ISRs, Interlace Mode 2 toggle), `hw/mcd` (Gate Array, Word RAM handoff, Cell Image address mapping, ASIC, PCM), and `hw/z80` (`z80.Launch`).
- **32X Status:** Specified in `docs/spec/` as Milestone 2 (`ProfileM32X`, dual SH-2 `sh2_master`/`sh2_slave`, `OverlayFB`, `PWMAudio`), not yet implemented.

---

## 2. Catalog of Modern Demoscene Hardware Techniques

Each technique below explains how the hardware works, cites source demos or write-ups, and separates real-hardware behavior from emulator quirks.

### 2.1 Mega Drive — VDP & DMA Throughput

#### 1. VDP Auto-Increment Stride Transfers (Register 15)
- **Hardware mechanism:** VDP Register 15 (`$8Fxx`) controls how many bytes the VDP internal address pointer advances after each Data Port write or DMA word. Standard transfers use stride `2` (contiguous words). Setting stride to `4`, `8`, `32`, `64`, or `128` lets a single DMA burst or tight CPU loop write vertical nametable columns, interleaved tile rows, or plane-wide attribute updates without rewriting the VDP control port for every word.
- **Safety & status:** Documented; safe on all Mega Drive silicon revisions and emulators.
- **Payoff:** Cuts 68000 setup overhead by 3x–5x for vertical column scrolling updates and partial plane patches.
- **Sources:** Plutiedev VDP Register Reference (Sik); SGDK VDP DMA documentation.

#### 2. Active-Display Internal VRAM Fill & VRAM Copy
- **Hardware mechanism:** Unlike 68000-to-VRAM DMA (which halts the 68000 bus), VDP **VRAM Fill** and **VRAM Copy** run inside the VDP using unused VRAM access slots during active display while the 68000 continues executing game logic. The 68000 only needs to avoid touching VDP data/control ports until the DMA-busy status bit clears.
- **Safety & status:** Documented; real-hardware safe if port access is gated on the VDP status DMA-busy flag. Touching VDP ports mid-operation corrupts VRAM on real silicon (some older emulators ignore this).
- **Payoff:** Frees VBlank DMA budget by offloading tilemap clears, blank-tile fills, and VRAM-to-VRAM tile animations into active display.
- **Sources:** Kabuto's *SEGA Mega Drive / Genesis Hardware Notes* (Plutiedev); Nemesis's VDP FIFO & DMA test suite (Exodus / SpritesMind).

#### 3. FIFO-Paced Active-Display & HBlank Micro-DMA
- **Hardware mechanism:** In H40 active display, the YM7101 provides 18 external access slots per scanline (~36 bytes/line) backed by a 4-word write FIFO. Bursting past 4 words stalls the 68000 until slots free up; older VA0–VA3 Model 1 boards tolerate slight timing slack, whereas VA4 and Model 3 boards have tighter bus timing that can drop pixels or lock up under unmanaged active-display floods. Polling FIFO-full or pacing 32-bit writes to the HBlank window streams small palette or tile patches safely during active display.
- **Safety & status:** Documented with cycle-sensitive edges; real-hardware safe when paced to FIFO status and HBlank slots.
- **Payoff:** Adds ~1–2 KB/frame of extra streaming bandwidth for scrolltext, HUD counters, or raster data without shrinking the visible viewport.
- **Sources:** BlastEm and Exodus VDP timing post-mortems; SpritesMind FIFO timing threads.

#### 4. 128 KB VRAM Mode Byte-Wide Streaming
- **Hardware mechanism:** Setting VDP Register 1 bit 7 enables an undocumented 128 KB VRAM addressing mode (intended for Sega's TeraDrive/dev hardware). On standard 64 KB Mega Drive consoles, this remaps VRAM address lines so DMA writes target alternating bytes/bitplanes, used in *Overdrive 2* for specialized chunky pattern streams.
- **Safety & status:** Undocumented; hardware-dependent (requires exact address swizzling, breaks on some clone ASICs and scanline emulators).
- **Payoff:** Niche bandwidth trick for full-screen demoscene bitmaps; poor payoff-to-complexity ratio for general games.
- **Sources:** TiTAN *Overdrive 2* post-mortem & Kabuto's hardware notes (Plutiedev).

---

### 2.2 Mega Drive — HBlank, CRAM & Raster Tricks

#### 5. Per-Column (2-Cell) VScroll + Per-Line HScroll Pseudo-Rotation
- **Hardware mechanism:** Enabling 2-cell vertical scroll mode (VDP Register 11 bit 2) gives Plane A and Plane B 20 independent 16-pixel-wide vertical scroll columns in H40 mode via VSRAM. Pairing per-column VScroll with per-scanline HScroll shears a tilemap along both axes, producing real-time 2D plane rotation, curved roads, undulating water, and pseudo-Mode-7 perspective on a stock Mega Drive with zero VRAM tile re-uploads.
- **Real-hardware quirk (Leftmost Column Bug):** When HScroll is not a multiple of 16 pixels, the partially visible leftmost column fetches an undocumented VSRAM latch value on real YM7101 silicon (often missed by older emulators). Masking the leftmost 8 pixels via Register 0 bit 5 or covering the edge with a HUD/sprite column makes the effect 100% hardware-safe.
- **Safety & status:** Documented mode with one well-understood hardware quirk; real-hardware safe when the left column is masked.
- **Payoff:** High visual impact (rotation, perspective, wavy bosses) at negligible CPU and DMA cost.
- **Sources:** Kabuto's VDP Hardware Notes; Nemesis's VDP test ROMs (Exodus); TiTAN *Overdrive 2*.

#### 6. Interlace Mode 2 (320×448 High-Resolution UI & Text)
- **Hardware mechanism:** Setting VDP Register 12 bits 2–1 to `11` doubles vertical resolution by alternating even and odd CRT fields with 8×16-pixel (64-byte) tiles. `hw/md.SetDisplayMode` already exposes the register bit, but Tier-1 `Screen`, `ui`, and `chibiten bake` do not yet support 8×16 tile baking or field-aware rendering.
- **Safety & status:** Documented; real-hardware safe on all models (produces crisp high-res text on CRTs and deinterlaced scalers; requires careful contrast to limit interlace flicker).
- **Payoff:** Doubles vertical text/HUD density for RPG menus, title screens, and split-screen multiplayer.
- **Sources:** Official Mega Drive VDP Manual; Plutiedev VDP Display Modes guide.

#### 7. VDP Debug Register (`$C0001C`) Bitwise-AND Layer Mixing
- **Hardware mechanism:** Clearing Debug Register bit 6 while forcing a layer via bits 8–7 forces the VDP to output two layers simultaneously, causing a hardware bitwise-AND of their color indices for real-time masking and blending effects (signature technique in TiTAN's *Overdrive 2*).
- **Real-hardware hazard:** The debug register samples residual bus data early, corrupts internal linebuffers, and behaves inconsistently across VDP chip revisions. Hitachi 315-5313 chips in particular suffer random CRAM/VRAM corruption and unintended OR-ing. *Overdrive 2* had to run active VRAM-repair routines after poking it.
- **Safety & status:** Undocumented; **unsafe across real hardware revisions**.
- **Payoff:** High demoscene novelty, unacceptable stability risk for a portable game engine.
- **Sources:** Kabuto's *Overdrive 2* hardware notes & Plutiedev *The Mighty Debug Register*.

#### 8. Mid-Frame V28/V30 Border Opening
- **Hardware mechanism:** Toggling VDP Register 1 bit 3 (V30 240-line mode) mid-frame and flipping back to V28 before line 224 tricks the VDP into skipping vertical border triggers, yielding ~243 active scanlines without standard PAL V30 timing.
- **Real-hardware hazard:** Causes vertical picture roll on many NTSC CRTs and capture scalers; timing varies between NTSC and PAL crystals.
- **Safety & status:** Undocumented; **CRT- and region-unsafe**.
- **Payoff:** ~19 extra visible scanlines at extreme compatibility cost.
- **Sources:** Kabuto's *Overdrive 2* hardware notes (Plutiedev).

---

### 2.3 Mega Drive — Sprite & Tile Streaming

#### 9. Hardware Sprite Masking (`X = 0` Scanline Terminator)
- **Hardware mechanism:** When the VDP evaluates sprites for a scanline, encountering a sprite with `X = 0` (provided at least one sprite with `X != 0` already appeared on that scanline in the SAT link order) immediately stops further sprite rendering on that scanline. Developers place invisible `X = 0` mask sprites at a chosen priority depth to clip lower-priority sprites behind foreground scenery, doorways, or UI panels at zero CPU or VRAM cost.
- **Real-hardware nuance:** Requires at least one preceding non-zero-X sprite on the same scanline (often a dummy offscreen sprite at `X = 1`), otherwise the VDP ignores the `X = 0` terminator. Verified on real hardware via Nemesis's Sprite Masking Test ROM.
- **Safety & status:** Documented/quirk; 100% real-hardware safe when the preceding-sprite rule is enforced.
- **Payoff:** Enables clean 2D sprite portals, occlusion masks, and HUD clipping without burning Plane A/Window priority bits.
- **Sources:** Nemesis's *VDP Sprite Masking Test ROM* (Exodus); Kabuto's VDP Sprite Rendering Notes (Plutiedev).

#### 10. Dynamic Sprite Tile Streaming with Delayed Frame Updates
- **Hardware mechanism:** Instead of preloading every animation frame of every enemy into the 64 KB VRAM ceiling, a VRAM tile allocator assigns sprite tile slots dynamically as animation frames change. Transfers queue into the VBlank DMA scheduler; if a frame's DMA budget is full, the sprite engine holds the previous animation frame's VRAM tiles until the new tiles finish uploading (`SPR_setDelayedFrameUpdate` pattern in SGDK).
- **Safety & status:** Documented; 100% real-hardware safe and deterministic.
- **Payoff:** Multiplies effective animation variety 4x–10x within 64 KB VRAM with zero sprite flicker or torn tiles.
- **Sources:** SGDK Sprite Engine & `DMA_QUEUE` architecture (Stéphane Dallongeville).

#### 11. HBlank Sprite Multiplexing (Breaking 80 Sprites per Frame)
- **Hardware mechanism:** Rewriting SAT entries in VRAM via HBlank DMA or tight HBlank writes lets games reuse sprite slots across vertical screen bands, displaying well over 80 logical sprites per frame (within the 20-sprites-per-scanline limit).
- **Real-hardware vs. emulator trap:** The YM7101 maintains an **internal SAT cache** storing Y position, size, and link fields, updated only when the 68000/DMA writes to the active SAT VRAM address. Changing VDP Register 5 (SAT base address) mid-frame to point at a second pre-built SAT works in naive emulators, **but fails on real hardware** because the VDP keeps reading stale Y/size/link data from its internal cache. Real-hardware multiplexing must rewrite the active SAT through the VDP data port during HBlank.
- **Safety & status:** Real-hardware safe only via active SAT writes during HBlank; Reg-5 mid-frame base swapping is an **emulator-only quirk**.
- **Payoff:** Enables bullet-hell curtains and split-screen sprite budgets beyond 80 sprites/frame.
- **Sources:** Kabuto's VDP SAT Cache Notes (Plutiedev); BlastEm VDP accuracy logs.

---

### 2.4 Mega Drive — YM2612, PSG & Z80 Audio

#### 12. Z80 Multi-Channel Software PCM Mixing (`XGM2` / `Mega PCM` Pattern)
- **Hardware mechanism:** The 3.58 MHz Z80 runs a dedicated mixer out of its 8 KB SRAM, streaming 8-bit PCM samples from bank-switched cartridge ROM (via the Z80 32 KB bank register) and software-mixing 2–3 simultaneous PCM channels into YM2612 Channel 6 DAC at 13–16 kHz alongside 5 FM + 4 PSG channels (12 effective channels). Modern drivers like SGDK's **XGM2** and **MDSDRV** synchronize Z80 ROM reads away from 68000 VBlank DMA windows to prevent bus-contention pitch jitter.
- **Safety & status:** Documented hardware; real-hardware safe when Z80 ROM reads are paused or buffered during 68000 VBlank DMA (or kept in Z80 SRAM).
- **Payoff:** Transforms standalone Mega Drive audio by allowing simultaneous drums, voice clips, and SFX without cutting off music channels.
- **Sources:** SGDK *XGM2* driver (Stéphane Dallongeville); *MDSDRV* (Ian Karlsson); *Mega PCM* write-ups (SpritesMind).

#### 13. YM2612 Channel 3 Special Mode (4 Independent Operator Frequencies)
- **Hardware mechanism:** Setting YM2612 Register `$27` bits 7–6 to `01` decouples the four operators of FM Channel 3 so each operator uses its own independent frequency register instead of harmonic multiples of one base pitch.
- **Safety & status:** Documented; safe on all YM2612 and YM3438 revisions and all emulators.
- **Payoff:** Turns one FM channel into a 4-voice polyphonic chord synth or rich inharmonic percussion/SFX generator at zero CPU cost.
- **Sources:** YM2612 Hardware Manual; Furnace / DefleMask / MDSDRV FM programming guides.

#### 14. YM2612 SSG-EG Repeating Hardware Envelopes
- **Hardware mechanism:** Registers `$90–$9E` expose the OPN family's repeating envelope generator (omitted from Sega's original Genesis manual but present in every YM2612 and YM3438 die). Each operator can loop attack/decay/invert envelope shapes in hardware.
- **Safety & status:** Undocumented by Sega, verified on decapped YM2612/YM3438 silicon via **Nuked-OPN2**; real-hardware safe across all Mega Drive models.
- **Payoff:** Unlocks distinctive metallic textures, rhythmic synth gating, and pseudo-arpeggios without Z80 tick overhead.
- **Sources:** *Nuked-OPN2* silicon reverse-engineering (nukeykt); jsgroth YM2612 write-up; Furnace tracker documentation.

#### 15. YM2612 CSM Mode & SN76489 PSG Volume-Modulation PCM
- **Hardware mechanism:** CSM mode (Register `$27` bits 7–6 = `10`) auto-triggers Channel 3 Key-On on Timer A overflow for formant/vocal synthesis. PSG PCM rapidly slams 4-bit volume attenuation registers on a high-frequency square wave to act as a crude 4-bit DAC.
- **Safety & status:** CSM is documented but inconsistently emulated across older cores; PSG PCM is real-hardware safe but consumes nearly 100% of Z80 cycles for harsh 4-bit output.
- **Payoff:** Niche demoscene tricks; superseded by Z80 YM2612 DAC mixing on Mega Drive and RF5C164 PCM on Sega CD.
- **Sources:** Plutiedev / SpritesMind audio threads; Mega Drive FM synthesis references.

---

### 2.5 Mega CD / Sega CD — ASIC, Word RAM, CDC & PCM

#### 16. 1M/1M Word RAM Hardware Cell-Image Chunky-to-Planar Rendering
- **Hardware mechanism:** In `1M/1M` mode, the 12.5 MHz Sub-68K renders linear 4bpp chunky pixels directly into its 128 KB Word RAM bank (`$0C0000`). On bank swap, the Main-68K DMAs that bank to VDP VRAM through the Gate Array's **Cell Image** mirror (`$220000`), which transposes linear scanlines into 8×8 VDP tile order in hardware at zero CPU cost. While Main-68K DMAs bank 0, Sub-68K renders the next frame into bank 1.
- **Safety & status:** Documented; 100% real-hardware safe (note: Main-68K VDP DMA from Word RAM requires the +2 byte latch compensation that Chibiten's `x/directcolor` already implements).
- **Payoff:** Unlocks 30–60 FPS software 3D polygons, raycasters, voxel landscapes, and procedural demos on Sega CD with zero software chunky-to-planar conversion.
- **Sources:** Sega CD Hardware Manual; jsgroth Sega CD architecture notes; *Bad Apple* and Sega CD 3D homebrew write-ups.

#### 17. Graphics ASIC Custom Per-Line Trace-Vector Warps
- **Hardware mechanism:** The Sega CD Graphics ASIC reads a per-scanline **Trace Vector Table** in 2M Word RAM where each row specifies starting coordinates (`X, Y` in 13.3 fixed-point) and per-pixel step deltas (`ΔX, ΔY` in signed 5.11 fixed-point). Rather than limiting the ASIC to flat affine rotation/scaling, demos populate custom per-line trace tables to render perspective floors, curved racing roads, cylindrical tunnels, and heat-haze warps in hardware.
- **Safety & status:** Documented; 100% real-hardware safe.
- **Payoff:** Extends `chibiten/asic` beyond its existing affine and perspective floor modes to curved roads, cylindrical tunnels, and boss distortions at 60 FPS while freeing the Sub-68K for gameplay math.
- **Sources:** Sega CD Hardware Manual; jsgroth Sega CD ASIC breakdown; *SoulStar* / *Sonic CD* / Sega CD demoscene post-mortems.

#### 18. CDC Hardware DMA Direct to Word RAM & RF5C164 PCM RAM
- **Hardware mechanism:** The **Sanyo LC89510** CD-ROM decoder (CDC) has **16 KB** of external buffer RAM and supports hardware DMA directly from that buffer into PRG-RAM (`DD=5`), Word RAM (`DD=7`, 2M or 1M), or RF5C164 PCM Wave RAM (`DD=4`) via Gate Array `$FF8004` without the Sub-68K copying bytes in software. Chibiten's `disc` package already uses `DD=5` for PRG-RAM caching; wiring up `DD=7` and `DD=4` removes the remaining Sub-68K copy loops for video and streamed audio.
- **Safety & status:** Documented; 100% real-hardware safe when DMA completion (`EDT`) and destination alignment rules are observed.
- **Payoff:** Cuts Sub-68K streaming overhead by >50% for FMV, *Bad Apple*-style full-screen animation, and continuous streamed PCM audio/voice acting.
- **Sources:** Sega CD Hardware Manual; Sega CD FMV & CDC streaming homebrew notes.

#### 19. RF5C164 Double-Buffered Wave RAM Ring Streaming
- **Hardware mechanism:** The RF5C164 has 64 KB of Wave RAM and 8 independent 8-bit PCM channels up to 32 kHz. Partitioning Wave RAM into double-buffered ring slots updated from Sub-68K PRG-RAM (or CDC DMA) lets games stream long voice tracks or Amiga-style 8-channel MOD/tracker modules without fitting every sample in 64 KB at once.
- **Safety & status:** Documented; real-hardware safe (requires respecting the `0xFF` loop-terminator byte and brief register write delays on real Ricoh silicon).
- **Payoff:** Full 8-channel hardware-mixed tracker music plus long dialogue streams without sacrificing CD-DA track seeks.
- **Sources:** Sega CD PCM hardware reference; modern Sega CD tracker/homebrew drivers.

---

### 2.6 Sega 32X — Dual SH-2, SuperVDP & PWM (Milestone 2 Design Input)

#### 20. SH-2 2-Way Cache + 2 KB Zero-Wait Scratchpad RAM (`CCR` `TW` Bit)
- **Hardware mechanism:** Each 23 MHz Hitachi SH-2 (SH7604) has a 4 KB unified 4-way set-associative cache. Setting bit 3 (`TW = 1`) in the Cache Control Register (`CCR` at `0xFFFFFE92`) switches the cache to 2-way mode, converting Ways 0–1 into **2 KB of zero-wait-state on-chip RAM** mapped at `0xC0000000` while keeping Ways 2–3 as a 2 KB cache. Because both SH-2s contend for the single 256 KB SDRAM bus, placing inner rasterizer loops, stacks, and lookup tables in each CPU's 2 KB scratchpad eliminates bus stalls completely.
- **Safety & status:** Documented Hitachi SH7604 hardware feature; 100% real-hardware safe (requires temporarily disabling cache during the `CCR` switch).
- **Payoff:** 1.5x–2.5x inner-loop speedup in dual-CPU 3D renderers and audio mixers.
- **Sources:** Hitachi SH7604 Hardware Manual; Sega Saturn SBL `CSH_2WAY` documentation; *Doom 32X Resurrection* & *OpenLara* 32X optimization notes.

#### 21. SuperVDP Hardware Overwrite Image (`0x24020000`) Zero-Branch Transparency
- **Hardware mechanism:** The 32X SuperVDP maps each 128 KB framebuffer twice: normal write (`0x24000000`) and **Overwrite Image** (`0x24020000`). In 8-bit Packed Pixel mode, any byte equal to `0x00` written to the Overwrite Image alias is silently dropped by hardware, leaving the background pixel untouched.
- **Safety & status:** Documented MARS hardware feature; 100% real-hardware safe.
- **Payoff:** Eliminates per-pixel transparency branches and read-modify-write penalties for software sprites, particle systems, and 2D overlays, effectively doubling software sprite throughput.
- **Sources:** Sega 32X (MARS) Hardware Manual; *Doom 32X Resurrection* renderer notes.

#### 22. SuperVDP Line Table Zero-Copy Scaling, Scrolling & Split-Screen
- **Hardware mechanism:** The first 256 words of each 128 KB 32X framebuffer form a **Line Table** specifying the exact word offset where the SuperVDP begins reading pixels for each scanline. Updating 224 pointers (448 bytes) per frame enables zero-copy vertical scrolling, vertical pixel doubling (e.g., 256×144 or 160×112 stretched to full height), wavy raster warps, and split-screen viewports without copying pixel data.
- **Safety & status:** Documented MARS hardware feature; 100% real-hardware safe.
- **Payoff:** Cuts software 3D fill-rate requirements by 2x–4x while keeping full-screen output and zero-copy parallax/scroll effects.
- **Sources:** Sega 32X (MARS) Hardware Manual; *Doom 32X Resurrection* (Victor Luchitz); *OpenLara* 32X (XProger).

#### 23. SuperVDP Run-Length (RLE) Mode for Flat-Shaded 3D & Vector Art
- **Hardware mechanism:** SuperVDP display mode `11` (RLE) interprets each 16-bit framebuffer word as an 8-bit run length + 8-bit palette index. Writing a 100-pixel horizontal polygon span takes a single 16-bit write instead of 100 byte writes.
- **Safety & status:** Documented MARS hardware feature; real-hardware safe.
- **Payoff:** 4x–10x framebuffer bandwidth reduction for flat-shaded 3D games, vector demos, and cel-shaded cutscenes.
- **Sources:** Sega 32X (MARS) Hardware Manual.

#### 24. Dual SH-2 Symmetric Span Splitting + Cache-Through Mailboxes (`0x26000000`)
- **Hardware mechanism:** Splitting screen columns or scanline bands dynamically between Master and Slave SH-2 keeps both 23 MHz CPUs saturated during 3D rendering. Shared job queues and sync flags live in the uncached SDRAM alias (`0x26000000`) aligned to 16-byte cache lines, paired with associative cache purges (`0x40000000`) when handing off cached buffers.
- **Safety & status:** Documented; real-hardware safe (forgetting cache-through aliases is the #1 real-hardware bug on 32X because naive emulators skip SH-2 cache emulation).
- **Payoff:** Near-2x rendering throughput over single-SH-2 commercial 32X engines.
- **Sources:** *Doom 32X Resurrection* & *Doom 32X Fusion* (Victor Luchitz); *OpenLara* 32X (XProger).

#### 25. DMAC-Fed Stereo PWM Audio & Hybrid MD VDP + 32X Layer Compositing
- **Hardware mechanism:** Two complementary 32X techniques: (a) driving the 32X stereo PWM FIFO via SH-2 DMAC Channel 1 DREQ instead of CPU polling prevents audio crackle and frees the Slave SH-2 for graphics; (b) keeping static 60 FPS tilemap parallax backgrounds and HUDs on the stock Mega Drive VDP while rendering only 3D objects/scaled sprites on the 32X SuperVDP (using transparency index `0` or the 15-bit Through bit) halves 32X framebuffer overdraw.
- **Safety & status:** Documented; 100% real-hardware safe.
- **Payoff:** Clean stereo digital audio at low CPU cost, plus combined 4-layer tile/sprite + high-color 3D visuals.
- **Sources:** Sega 32X (MARS) Hardware Manual; *Doom 32X Resurrection* notes.

---

## 3. Classification Matrix

| # | Technique | Target | Status | Real-HW Safe? | Payoff | Complexity | Chibiten Fit |
| :- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| 1 | VDP Auto-Increment Stride Transfers | MD | Documented | Yes | Medium | Low | Tier-1 (`DMAScheduler` / `tilemap`) + Tier-2 (`hw/md`) |
| 2 | Active-Display VRAM Fill & Copy | MD | Documented | Yes (poll busy) | Medium | Low | Tier-1 (`DMAScheduler`) + Tier-2 (`hw/md`) |
| 3 | FIFO-Paced HBlank Micro-DMA | MD | Documented | Yes (paced) | Medium | Medium | Tier-2 (`hw/md`) |
| 4 | 128 KB VRAM Mode Byte Streaming | MD | Undocumented | **No (varies)** | Low | High | Reject |
| 5 | 2-Cell VScroll + HScroll Rotation | MD | Documented* | Yes (mask left) | **High** | Low-Med | Tier-1 (`tilemap` helper + auto Reg 0 mask; base scroll shipped) |
| 6 | Interlace Mode 2 (320×448 UI) | MD | Documented | Yes | Medium | Medium | Tier-1 (`ui` / `bake`) |
| 7 | Debug Reg (`$C0001C`) Bitwise-AND | MD | Undocumented | **No (Hitachi bug)** | Medium | Very High | Reject (document hazard) |
| 8 | Mid-Frame V28/V30 Border Opening | MD | Undocumented | **No (CRT roll)** | Low | High | Reject |
| 9 | Hardware Sprite Masking (`X = 0`) | MD | Documented* | Yes (with anchor) | **High** | Low | Tier-1 (`Screen` auto-anchor; `AddSpriteMask` shipped) |
| 10 | Dynamic Sprite Tile Streaming | MD | Documented | Yes | **Very High** | Medium | Tier-1 (`sprite.Renderer` delayed updates via `DMAScheduler`) |
| 11 | HBlank Sprite Multiplexing (>80) | MD | Documented* | Active writes only† | High | High | Tier-2 (`hw/md`) |
| 12 | Z80 Multi-Channel PCM Mixing | MD | Documented | Yes (DMA-safe) | **Very High** | Medium-High | Tier-1 (`audio/csb` Z80 driver) |
| 13 | YM2612 Ch3 Special Mode (4-Freq) | MD | Documented | Yes | Medium-High | Low | Already shipped (`audio/csb`, `.cmml`) |
| 14 | YM2612 SSG-EG Looping Envelopes | MD | Undocumented‡ | Yes (all dice) | Medium | Low | Already shipped (`audio/csb`, `.cmml`) |
| 15 | YM2612 CSM / PSG Volume PCM | MD | Specialty/Abuse | Varies / Heavy | Low | Medium | Tier-2 (`hw/md`) only |
| 16 | 1M/1M Cell-Image Chunky Canvas | MCD | Documented | Yes (+2B fix) | **Very High** | Low-Med | Tier-1 (`segacd` / `x/canvas`) |
| 17 | ASIC Custom Per-Line Trace Tables | MCD | Documented | Yes | **High** | Low-Med | Tier-1 (`asic` custom callbacks; affine/perspective shipped) |
| 18 | CDC Hardware DMA to Word/PCM RAM | MCD | Documented | Yes | **High** | Medium | Tier-1 (`disc` / `audio/pcm`) + Tier-2 (`hw/mcd`; `DD=5` shipped) |
| 19 | RF5C164 Ring-Buffered Streaming | MCD | Documented | Yes | High | Medium | Tier-1 (`audio/pcm`) |
| 20 | SH-2 2-Way Cache + 2 KB Scratchpad | 32X | Documented | Yes | **Very High** | Low-Med | Milestone 2 compiler + `hw/m32x` |
| 21 | SuperVDP Overwrite Image (`0x24020000`) | 32X | Documented | Yes | **Very High** | Low | Milestone 2 Tier-1 (`OverlayFB`) + `hw/m32x` |
| 22 | SuperVDP Line Table Scaling/Scroll | 32X | Documented | Yes | **Very High** | Low | Milestone 2 Tier-1 (`OverlayFB`) + `hw/m32x` |
| 23 | SuperVDP RLE Display Mode | 32X | Documented | Yes | High | Medium | Milestone 2 Tier-1 (`OverlayFB`) |
| 24 | Dual SH-2 Span Split + Uncached Sync | 32X | Documented | Yes (cache-safe) | **Very High** | Medium | Milestone 2 runtime (`ProfileM32X`) |
| 25 | DMAC Stereo PWM + MD/32X Compositing | 32X | Documented | Yes | **High** | Medium | Milestone 2 Tier-1 (`PWMAudio` + `Screen`) |

*Notes: `*` Documented mode with a known hardware edge case that Chibiten must enforce automatically. `†` Mid-frame Reg 5 SAT base swaps fail on real silicon due to the internal SAT cache. `‡` Omitted from Sega's manual, verified present on all YM2612/YM3438 silicon.*

---

## 4. Prioritized Shortlist of Follow-Up Chibiten Feature Cards

Ordered by **payoff vs. complexity** and alignment with Chibiten's current Mega Drive / Sega CD codebase and upcoming Milestone 2 32X roadmap.

### Wave 1 — Immediate Mega Drive & Sega CD Wins (High Payoff, Low-to-Medium Complexity)

#### Card 1: Delayed Sprite Frame Updates via `DMAScheduler` (`sprite` + `DMAScheduler`)
- **Tier:** Tier-1 (`chibiten/sprite`, `chibiten`)
- **Goal:** Extend `sprite.Renderer` (which already provides a fixed-capacity VRAM tile cache) with delayed frame updates (SGDK `SPR_setDelayedFrameUpdate` pattern) wired to `DMAScheduler`. When a metasprite changes animation frame and the VBlank DMA budget is full, defer the tile upload and keep rendering the previous frame's cached VRAM tiles until the new tiles land.
- **Why now:** Eliminates sprite flicker and torn tiles under heavy DMA load with full Desktop/Headless parity, building directly on the existing `sprite.Renderer` cache.

#### Card 2: Automatic Anchor Sprite for Hardware Sprite Masking (`Screen`)
- **Tier:** Tier-1 (`chibiten`)
- **Goal:** Harden the existing `Screen.SetSpriteMask` and `Screen.AddSpriteMask` APIs so they automatically emit the required preceding non-zero-X anchor sprite (e.g., an offscreen sprite at `X = 1`) whenever a mask scanline has no prior non-zero-X sprite in SAT link order, and mirror the exact rule in the Desktop Ebitengine renderer.
- **Why now:** Prevents silent mask failures on real YM7101 silicon while keeping the call-site API effortless.

#### Card 3: Tier-1 Sega CD 1M/1M Chunky-to-Planar Canvas (`segacd` / `x/canvas`)
- **Tier:** Tier-1 or `chibiten/x` (`chibiten/segacd`, `chibiten/x/canvas`)
- **Goal:** Build a portable 4bpp linear framebuffer API backed by `1M/1M` Word RAM on Sega CD: Sub-68K draws linear pixels (lines, spans, flat triangles, plasma) into `$0C0000`, swaps banks, and Main-68K DMAs directly from the Gate Array Cell Image mirror (`$220000` with +2 B latch compensation) to VRAM.
- **Why now:** Chibiten already has `Mode1M` and `WordRAM1MCellImageAddr`; wrapping them in a clean canvas unlocks 60 FPS 3D/software-rendered Sega CD games with Desktop parity.

#### Card 4: Tier-1 Sega CD ASIC Custom Per-Line Trace Callbacks (`asic`)
- **Tier:** Tier-1 (`chibiten/asic`)
- **Goal:** Extend `asic.Viewport` (which already ships `RenderAffineDirect` and `RenderPerspectiveDirect`) with an arbitrary per-scanline trace-vector callback/table API for curved racing roads, cylindrical tunnels, and wavy heat-haze warps, with identical Desktop software rendering.
- **Why now:** Unlocks non-planar ASIC effects for minimal code because the 2M Word RAM ASIC pipeline and affine/perspective encoders already exist.

### Wave 2 — Audio & Throughput Upgrades (High Payoff, Medium Complexity)

#### Card 5: Tier-1 Z80 Multi-Channel Software PCM Mixing (`audio/csb`)
- **Tier:** Tier-1 (`chibiten/audio/csb`)
- **Goal:** Upgrade the Z80 `.csb` sound driver (which already supports YM2612 Ch3 Special Mode and SSG-EG) to add DMA-safe 2-channel software PCM mixing on YM2612 Channel 6 DAC (inspired by XGM2/MDSDRV), pausing or buffering ROM fetches across 68000 VBlank DMA windows to avoid pitch jitter.
- **Why now:** Lets standalone Mega Drive games play simultaneous drums, voice clips, and SFX without cutting off music channels or requiring Sega CD hardware.

#### Card 6: Tier-1 Mega Drive Stride DMA & Active-Display VRAM Fill/Copy (`DMAScheduler`, `hw/md`)
- **Tier:** Tier-1 (`chibiten`) + Tier-2 (`hw/md`)
- **Goal:** Add VDP Register 15 stride-aware column DMA jobs and busy-polled active-display VRAM Fill/Copy jobs to `DMAScheduler`, letting games clear tilemaps and patch vertical nametable columns without spending VBlank DMA budget.
- **Why now:** Frees scarce NTSC VBlank DMA bytes on Mega Drive with a small, self-contained scheduler extension.

#### Card 7: Tier-1 Sega CD CDC Direct DMA (`DD=7`/`DD=4`) & RF5C164 Ring Streaming (`disc`, `audio/pcm`, `hw/mcd`)
- **Tier:** Tier-1 (`chibiten/disc`, `chibiten/audio/pcm`) + Tier-2 (`hw/mcd`)
- **Goal:** Build on `disc`'s existing `DD=5` (PRG-RAM) CDC DMA path to add Sanyo LC89510 hardware DMA directly into Word RAM (`DD=7`) and PCM Wave RAM (`DD=4`), plus double-buffered Wave RAM ring streaming in `audio/pcm`.
- **Why now:** Cuts Sub-68K streaming overhead by >50% for FMV and enables long streamed voice tracks and 8-channel tracker music without fitting all samples into 64 KB at once.

#### Card 8: Tier-1 2-Cell VScroll Rotation-Shear Helper & Auto Left-Column Masking (`tilemap`, `Screen`)
- **Tier:** Tier-1 (`chibiten/tilemap`, `chibiten`)
- **Goal:** Build a portable rotation-shear math helper on top of the existing `Screen.SetVScrollColumns` and `Screen.SetHScrollLines` APIs, and automatically enable VDP Register 0 bit 5 left-column masking whenever non-aligned HScroll is combined with 2-cell VScroll (preventing the real-hardware leftmost-column VSRAM bug while matching Desktop output).
- **Why now:** Turns existing per-column/per-line scroll primitives into hardware-safe plane rotation and wavy perspective effects with zero extra VRAM.

### Wave 3 — Milestone 2 Sega 32X Foundations (Bake In From Day One)

#### Card 9: 32X Compiler & `hw/m32x` Performance Primitives (Scratchpad RAM, Overwrite Image, Line Tables, DMAC PWM)
- **Tier:** Tier-1 (`OverlayFB`, `PWMAudio` per `docs/spec/03-chibiten-engine.md`) + Tier-2 (`hw/m32x`) + SH-2 compiler backend
- **Goal:** When implementing Milestone 2 (`ProfileM32X`), bake four proven 32X demoscene techniques into the foundation:
  1. Per-CPU **2 KB SH-2 scratchpad RAM** (`CCR` `TW = 1` at `0xC0000000`) for inner loops and stacks, plus compiler-enforced uncached (`0x26000000`) shared mailbox sync.
  2. **Overwrite Image (`0x24020000`)** transparent blitting as the default path for 8-bit Packed Pixel software sprites.
  3. **Line Table** APIs on `OverlayFB` for zero-copy vertical scaling, scrolling, and variable-resolution 3D viewports, plus **RLE mode** support for flat-shaded 3D.
  4. **DMAC-fed stereo PWM** on Slave SH-2 and seamless **Mega Drive VDP + 32X SuperVDP layer compositing**.
- **Why now:** Designing these into `ProfileM32X` from the start avoids retrofitting cache-coherency and bus-contention fixes later.

---

## 5. Reference Sources

- **Kabuto (TiTAN)**, *SEGA Mega Drive / Genesis Hardware Notes* (mirrored on [Plutiedev](https://plutiedev.com/) — VDP debug register, SAT cache, 128 KB VRAM mode, V28/V30 border tricks, *Overdrive 2* post-mortem).
- **Sik**, *Plutiedev Mega Drive Development Documentation* ([plutiedev.com](https://plutiedev.com/) — VDP registers, DMA modes, HBlank, 128 KB mode, sprite rendering).
- **Nemesis**, *Exodus VDP FIFO, DMA & Sprite Masking Test Suites* ([exodusemulator.com](https://www.exodusemulator.com/) and [SpritesMind](https://gendev.spritesmind.net/)).
- **Stéphane Dallongeville**, *SGDK* (`DMA_QUEUE`, `SPR_setDelayedFrameUpdate`, and *XGM2* Z80 audio driver — [github.com/Stephane-D/SGDK](https://github.com/Stephane-D/SGDK)).
- **Ian Karlsson**, *MDSDRV* Mega Drive Sound Driver ([github.com/superctr/mdsdrv](https://github.com/superctr/mdsdrv)).
- **nukeykt**, *Nuked-OPN2* YM2612/YM3438 die-shot accurate emulator (SSG-EG & DAC ladder verification).
- **jsgroth**, *jgenesis* Mega Drive / Sega CD / 32X technical write-ups ([jsgroth.dev](https://jsgroth.dev/) — Direct Color DMA, YM2612 ladder effect, Sega CD ASIC & Word RAM).
- **Victor Luchitz**, *Doom 32X Resurrection* & *Doom 32X Fusion* ([github.com/viciious/d32xr](https://github.com/viciious/d32xr) — dual SH-2 threaded rendering, variable-resolution Line Tables, PWM audio, SDRAM management).
- **XProger**, *OpenLara* Sega 32X port (dual SH-2 3D rendering, cache locality, Line Table scaling).
- **Sega Official Hardware Manuals** (Mega Drive VDP, Mega-CD Gate Array/ASIC/CDC/RF5C164, Sega 32X MARS SuperVDP & Hitachi SH7604 CCR 2-way cache RAM).
