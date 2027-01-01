---
name: chibiten-sound
description: >
  Compose authentic 16-bit Sega Mega Drive YM2612 4-op FM and SN76489 PSG
  music and SFX for Chibiten games using .cmml and the Z80 audio/csb multi-CPU
  sound bank. Covers 10-channel arranging, FM3 4-note polyphonic chords, stereo
  delay echoes, live TL filter macros, music theory, multi-song CSB merging,
  and atomic priority-stealing SFX.
license: Apache-2.0
metadata:
  category: game-dev
  tags: "chibiten, audio, music, cmml, csb, z80, ym2612, psg, sn76489, fm-synthesis, pcm, pwm, sfx"
  author: Daniela Petruzalek (daniela@danicat.dev)
  version: "0.3.0"
---

# Chibiten Sound: Authentic 16-Bit Mega Drive Composition with `.cmml` and `audio/csb`

Use this skill when composing BGM, authoring `.cmml` scores, baking `.csb` Z80 sound banks, or designing YM2612 FM + SN76489 PSG SFX for `github.com/danicat/chibiten`.

> [!IMPORTANT]
> **Always default to `.cmml` + `github.com/danicat/chibiten/audio/csb` (Z80 multi-CPU driver)** for game soundtracks.
> Do **not** hand-roll a 4-voice monophonic Go step sequencer over raw `audio.FMNoteOn`: monophonic harmony, missing stereo delay, missing PSG ADSR/arp macros, and hand-guessed FM patches produce a thin 8-bit NES feel and waste 68000 cycles.

---

## 1. CLI workflow and discovery

Check built-in presets and validate every score before baking:

```bash
# List all built-in tuned YM2612 FM (15) and SN76489 PSG (8) presets
chibiten audio presets

# Validate syntax, exact 64-bit rational barlines, and Mega Drive chip limits
chibiten audio check audio/stage1.cmml

# Jam and live-reload edits in real time on desktop
chibiten audio live audio/stage1.cmml

# Bake a single-song .csb sound bank (and optional Go ID constants)
chibiten audio bake -o audio/stage1.csb audio/stage1.cmml

# Render a preview .wav
chibiten audio wav -o preview.wav -loops 1 audio/stage1.cmml
```

---

## 2. Full 10-channel Mega Drive architecture

Use all 6 YM2612 FM channels + SN76489 PSG channels in `.cmml` so arrangements sound unmistakably 16-bit Mega Drive:

| Channel | Recommended Role | Signature Mega Drive Technique |
| :--- | :--- | :--- |
| **`fm1`** | Bass Engine (`ym2612_slap_bass` / `ym2612_bass`) | Anchored in `C1`..`C2` with funky 16th-note octave pops and fifths. |
| **`fm2`** | Hero Lead (`ym2612_brass`, `ym2612_bell`, `ym2612_saw_lead`) | Panned left (`@pan=L`), hardware pitch vibrato (`@vib(5t,3t,2)`), and live modulator TL filter sweeps (`@macro(bright_swell)`). |
| **`fm3`** | **4-Note Polyphonic Chords** (`ym2612_organ` / `ym2612_epiano`) | Uses **YM2612 Ch3 Special Mode** (`[D4 F#4 A4 D5]:8@staccato`) for lush polyphonic stabs and pads. Never leave harmony monophonic! |
| **`fm4`** | **Koshiro Stereo Delay Echo** or Lush Strings | Mirror `fm2` with `@delay=3t @pan=R @vol=-24` for instant arcade stereo depth, or switch to `ym2612_strings` / twin-harmony `ym2612_saw_lead` in bridges and choruses. |
| **`fm5`** | Counter-Melody (`ym2612_epiano`, `ym2612_flute`, `ym2612_bell`) | Panned right (`@pan=R`), answering `fm2` in call-and-response gaps and harmonizing in 3rds/6ths during choruses. |
| **`fm6`** | YM2612 FM Drum Kit (`drums ... l16`) | Punchy `kick`, metallic `snare`, resonant `tom` fills, and `hat` (`x` accent, `o` ghost hit). |
| **`psg1`** | Sparkling PSG Arpeggios (`psg_arp` / `psg_bell`) | Volume envelope (`env = [13, 10, 8, 6, 4, 2, 1, 0]`) + chord arp macro (`arp = [0, 7, 12]`). |
| **`psg2`** | Secondary PSG Chimes / Counter-Arp | Adds high-register shimmer on chorus peaks or fanfares. |
| **`noise`** | Crisp White-Noise Hi-Hats (`psg_hat`) | 909-style closed/open hat shimmer layered cleanly over `fm6`. |

---

## 3. Scene playback baselines and 16-bit study archetypes

Match playback mode, tempo, duration, and macro-form to each scene:

| Scene / Event | Playback Mode | Typical Duration | Typical BPM | Musical Structure |
| :--- | :--- | :--- | :--- | :--- |
| **Stage / Gameplay** | Looped (`@loop`) | `27s` to `150s+` | `100` to `160 BPM` | Multi-section arc (`A -> A' -> Bridge -> Soaring Chorus`) to prevent loop fatigue. |
| **Boss Battle** | Looped (`@loop`) | `45s` to `120s` | `135` to `180+ BPM` | Driving syncopation, harmonic minor or Phrygian tension, aggressive FM leads, octave `:16` bass. |
| **Title / Menu / Sanctuary** | Looped (`@loop`) | `30s` to `90s` | `90` to `125 BPM` | Memorable motif with airy celesta/bell/Rhodes/flute palette and lighter percussion. |
| **Game Over** | One-off (no `@loop`) | `4s` to `15s` | `60` to `90 BPM` | Non-looping minor cadence or quiet resolution keeping retry friction low. |
| **Stage Clear / Victory** | One-off (no `@loop`) | `3s` to `15s` | `120` to `160 BPM` | Ascending brass + bell fanfare over 4-note Ch3 chords with a clean final release. |

Draw from these five classic Mega Drive arranging archetypes instead of repeating one template:

1. **Urban Club Groove (`~100 BPM`)**: 3-voice FM synth-brass, DX E-piano, Ch3 organ stabs, stereo delay echo, slap bass, crisp noise hats.
2. **Sci-Fi Shmup (`~148 BPM`)**: Bright FM lead + `@delay=3t` echo, vibraphone/E-piano, brass stabs, `:16` PSG arps, driving slap/electric bass, asymmetric drum-break bars.
3. **East-Asian Action (`~134 BPM`)**: Plucked ostinato, galloping FM toms, breathy `ym2612_flute` lead, breakdown bridge.
4. **Neoclassical Action (`~150 BPM`)**: Twin harmonizing FM leads in 3rds/6ths (`fm2` + `fm4`), E-piano, `:16` octave bass, ceremonial fanfare intro.
5. **Bright Platformer / Angelic Adventure (`115` to `145 BPM`)**: Distinct Title palette (`ym2612_bell` + `ym2612_strings` + `ym2612_flute` + `ym2612_bass`) vs. Stage palette (`ym2612_brass` + `ym2612_slap_bass` + `ym2612_epiano` + bright saw chorus lift).

---

## 4. Phrasing, rhythm, and harmonic voice-leading

1. **Cross-bar continuity vs. crisp stabs**:
   - Tie sustained legato notes across barlines with `~` (`G5:2~ | :8`) instead of retriggering Beat 1.
   - Articulate funky chord stabs with `@staccato` and explicit `R:8` / `R:16` release gaps (`[D4 F#4 A4 D5]:8@staccato R:8`).
2. **Rhythmic contrast**:
   - Rotate bass patterns by section (bouncy root-fifth in Verse A, octave pops in A', sustained lift in Bridge, driving octave-slap in Chorus).
   - Drop or soften drums in intros and bridges (`o` ghost hits), then build back into the chorus with Beat 4 snare/tom fills.
3. **Harmonic voice-leading guardrails**:
   - **Allowed vertical intervals**: Unisons, octaves, 3rds, 4ths, 5ths, 6ths, major 2nds/9ths, tritones, minor 7ths, and major 7ths (plus short passing notes under `0.25s`).
   - **Avoid harsh clashes**: Never sustain a close minor 2nd (`diff == 1`) or flat 9th (`(upper - lower) % 12 == 1`, e.g., `B2` under `C5`), and never sound `G` natural and `G#`/`Ab` simultaneously.
   - **Key-match gameplay SFX**: Tune pickup, star, transform, and UI SFX to the tonic triad of the active scene's key so gameplay sounds harmonize with the music.

---

## 5. Multi-song `.csb` baking and Z80 runtime integration

### Multi-song `.cmml` pitfall and exact fix

`chibiten audio bake` compiles **one song per `.cmml` file**, and auto-generated drum FM patches (`ym2612_kick`, `ym2612_snare`, `ym2612_tom`, `ym2612_hat`) are normally allocated in order of first hit per song. If you merge multiple `.csb` banks without fixing patch order, song 1 will play the wrong drum patches!

**Exact recipe for a clean multi-song `.csb` bank**:
1. Create one shared `instruments.cmml` file defining all FM patches, **explicitly including the 4 drum FM patches**:
   ```text
   inst fm ym2612_kick  { preset = ym2612_kick }
   inst fm ym2612_snare { preset = ym2612_snare }
   inst fm ym2612_tom   { preset = ym2612_tom }
   inst fm ym2612_hat   { preset = ym2612_hat }
   ```
   Also define all PSG patches, macros, and atomic `sfx "..."` blocks in `instruments.cmml`.
2. In every song file (`title.cmml`, `stage.cmml`, `victory.cmml`), `import "instruments.cmml"` and use the same PSG noise/patch set (e.g., include `noise psg_hats` in each song).
3. Bake each `.cmml` file with `chibiten audio bake`, decode with `csb.Decode`, assert `FMPatches` / `PSGPatches` / `Macros` match identically, append `bank.Songs`, and serialize with `merged.Encode()` into a ROM-resident `const soundBank = "..."` string.

### Wiring `audio/csb` in Strict Hardware Go

```go
package main

import "github.com/danicat/chibiten/audio/csb"

const (
	songTitle   = 0
	songStage   = 1
	songVictory = 2

	sfxJump = 0
	sfxStar = 1
)

func initAudio() {
	csb.Start(mySoundBank) // launches Z80 audio driver on MD, YM2612 Timer B on desktop
}

func playSong(id uint8) { csb.PlayBGM(id) }
func playSFX(id uint8)  { csb.PlaySFX(id) }
func pauseAudio(p bool) {
	if p {
		csb.PauseBGM()
	} else {
		csb.ResumeBGM()
	}
}
```

- Calling `csb.Start(bank)` automatically compiles and embeds the Z80 audio driver in `chibiten build` and runs with <5% register-write parity between desktop Ebitengine and real Mega Drive Z80 hardware.

---

## 6. Atomic multi-channel SFX in `.cmml`

Author gameplay SFX directly in `instruments.cmml` with `prio` so high-priority cues temporarily borrow channels without breaking BGM:

```text
sfx "jump" {
  prio = 6
  psg psg_swoosh: 210Hz->660Hz:140ms @curve=exp @ff
}

sfx "transform" {
  prio = 9
  fm  angel_bell:  D5:70ms F#5:70ms A5:70ms D6:160ms @ff
  psg psg_sparkle: F#5:70ms A5:70ms D6:70ms F#6:150ms @f
}
```

---

## 7. Low-level `chibiten/audio` fallback (prototypes only)

Only use direct `audio.SetFMPatch` / `audio.FMNoteOn` / `audio.SetPSGTone` for minimal single-sound prototypes or procedural experiments. For full games, always use `.cmml` + `audio/csb`.

## 8. Sega CD audio (CD-DA, RF5C164 PCM, and Z80 SRAM banks)

On Sega CD targets, you can pair `.csb` (YM2612 + PSG on Z80, mirrored across both `1M/1M` banks via `MemoryPlan.MirroredCSBBytes`) with:
- **8-channel stereo RF5C164 PCM (`github.com/danicat/chibiten/audio/pcm`)**: Tier-1 16-slot `CPCM` v1 banks loaded directly on Sub-68K with zero COMM IPC overhead.
- **Zero-Word-RAM Z80 SRAM driver (`github.com/danicat/chibiten/audio/z80sram`)**: Packs both the Z80 driver and a compact FM/PSG bank (`<= 4.5 KB`) entirely inside Z80's private 8 KB SRAM, playing with zero Word RAM usage and zero `Z80BusRequest` pauses during heavy `2M` Graphics ASIC or `x/directcolor` scenes.
- **Red Book CD-DA (`audio.PlayTrack`)**: Staged from 44.1 kHz 16-bit LE stereo `.wav` files via `-cd-audio` (or `audio_tracks` in `chibiten.toml`).

See the `chibiten-cd` skill for single-laser playback rules, RF5C164 sign-magnitude/sentinel quirks, and Z80 `BUSREQ` safety.

## 9. Sega 32X and 32X CD stereo PWM audio (`audio/pwm`)

On Sega 32X and 32X CD targets, pair `.csb` (YM2612 + PSG) with **12-bit stereo PWM** via `github.com/danicat/chibiten/audio/pwm`:

- **Runtime API**: Call `pwm.Init(pwm.DefaultSampleRate)` (`22050 Hz`) or `pwm.Init(pwm.LowSampleRate)` (`11025 Hz`), queue interleaved stereo `int16` sample pairs with `pwm.Submit(samples)`, control level with `pwm.Volume(vol)`, and call `pwm.Service()` once per frame (or from an ISR) on SH-2.
- **Hardware & Desktop parity**: On SH-2 hardware, `audio/pwm` drives `0x20004030-0x20004038` via an SH-2 DMAC Channel 1 double-buffered uncached SDRAM ring feeder (`MaxHalfFrames = 512` pairs per half) with zero FIFO underruns. On Desktop, it feeds Ebitengine's frame-locked, cycle-quantized `AudioMixer` alongside YM2612 FM, SN76489 PSG, RF5C164 PCM, and CD-DA.
- **Baked `CPWM` v1 banks**: Encode 11/22 kHz stereo or mono clips with `chibiten bake` and inspect clip offsets/loops at runtime via `pwm.ParseBankInfo` and `pwm.ParseBankClip`.

See the `chibiten-32x` skill for 256 KB SDRAM ring sizing (`MemoryPlan.DMARingBytes`) and 32X CD audio mixing.
