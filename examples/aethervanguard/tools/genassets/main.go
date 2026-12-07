// Copyright 2026 Daniela Petruzalek
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Command genassets deterministically synthesizes all Sega CD disc assets for
// AETHER VANGUARD (CD-DA Red Book WAV tracks, RF5C164 8-bit sign-magnitude PCM
// SFX bank, 4bpp Graphics ASIC trench/boss stamp art, and Stage 1 metadata).
package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

const (
	cddaSampleRate = 44100
	pcmSampleRate  = 16000
	pcmPageSize    = 256
	pcmLoopPadLen  = 16
)

type pcmSlotSpec struct {
	name      string
	startPage uint8
	startByte uint16
	payload   int
	loopAddr  uint16
	totalSize int
}

func main() {
	baseDir, err := resolveBaseDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "genassets: %v\n", err)
		os.Exit(1)
	}

	tracksDir := filepath.Join(baseDir, "tracks")
	dataDir := filepath.Join(baseDir, "data")
	if err := os.MkdirAll(tracksDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "genassets: mkdir %s: %v\n", tracksDir, err)
		os.Exit(1)
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "genassets: mkdir %s: %v\n", dataDir, err)
		os.Exit(1)
	}

	// 1. Red Book CD-DA WAV tracks (44100 Hz, 16-bit LE stereo PCM).
	track2Path := filepath.Join(tracksDir, "TRACK02.WAV")
	track2Size, err := writeWAV(track2Path, synthTrack02Title())
	if err != nil {
		fmt.Fprintf(os.Stderr, "genassets: %v\n", err)
		os.Exit(1)
	}

	track3Path := filepath.Join(tracksDir, "TRACK03.WAV")
	track3Size, err := writeWAV(track3Path, synthTrack03Stage1())
	if err != nil {
		fmt.Fprintf(os.Stderr, "genassets: %v\n", err)
		os.Exit(1)
	}

	track4Path := filepath.Join(tracksDir, "TRACK04.WAV")
	track4Size, err := writeWAV(track4Path, synthTrack04Boss())
	if err != nil {
		fmt.Fprintf(os.Stderr, "genassets: %v\n", err)
		os.Exit(1)
	}

	// 2. RF5C164 8-bit sign-magnitude PCM SFX bank (16 kHz, 256-byte page aligned).
	pcmBank, slots := buildSFXPcmBank()
	pcmPath := filepath.Join(dataDir, "SFX_PCM.BIN")
	if err := os.WriteFile(pcmPath, pcmBank, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "genassets: write %s: %v\n", pcmPath, err)
		os.Exit(1)
	}

	// 3. 4bpp ASIC stamp data for perspective space trench & Dreadnought Boss core.
	trenchData := buildTrenchStamps()
	trenchPath := filepath.Join(dataDir, "TRENCH.DAT")
	if err := os.WriteFile(trenchPath, trenchData, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "genassets: write %s: %v\n", trenchPath, err)
		os.Exit(1)
	}

	bossData := buildBossStamps()
	bossPath := filepath.Join(dataDir, "BOSS.DAT")
	if err := os.WriteFile(bossPath, bossData, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "genassets: write %s: %v\n", bossPath, err)
		os.Exit(1)
	}

	// 4. Compact ASCII stage briefing & wave table.
	stage1Data := buildStage1Data()
	stage1Path := filepath.Join(dataDir, "STAGE1.DAT")
	if err := os.WriteFile(stage1Path, stage1Data, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "genassets: write %s: %v\n", stage1Path, err)
		os.Exit(1)
	}

	fmt.Printf("Generated AETHER VANGUARD assets in %s:\n", baseDir)
	fmt.Printf("  tracks/TRACK02.WAV : %d bytes (%.2fs @ %d Hz stereo)\n", track2Size, float64((track2Size-44)/4)/cddaSampleRate, cddaSampleRate)
	fmt.Printf("  tracks/TRACK03.WAV : %d bytes (%.2fs @ %d Hz stereo)\n", track3Size, float64((track3Size-44)/4)/cddaSampleRate, cddaSampleRate)
	fmt.Printf("  tracks/TRACK04.WAV : %d bytes (%.2fs @ %d Hz stereo)\n", track4Size, float64((track4Size-44)/4)/cddaSampleRate, cddaSampleRate)
	fmt.Printf("  data/SFX_PCM.BIN   : %d bytes (%d Hz, RF5C164 sign-magnitude)\n", len(pcmBank), pcmSampleRate)
	for i, s := range slots {
		fmt.Printf("    Slot %d (%-10s): ST=0x%02X (addr=0x%04X), payload=%d B, LS=0x%04X, block=%d B\n",
			i, s.name, s.startPage, s.startByte, s.payload, s.loopAddr, s.totalSize)
	}
	fmt.Printf("  data/TRENCH.DAT    : %d bytes (%d 16x16 4bpp stamps)\n", len(trenchData), len(trenchData)/128)
	fmt.Printf("  data/BOSS.DAT      : %d bytes (%d 16x16 4bpp stamps)\n", len(bossData), len(bossData)/128)
	fmt.Printf("  data/STAGE1.DAT    : %d bytes\n", len(stage1Data))
}

func resolveBaseDir() (string, error) {
	candidates := []string{
		filepath.Join("examples", "aethervanguard"),
		".",
	}
	for _, c := range candidates {
		if st, err := os.Stat(filepath.Join(c, "tools", "genassets", "main.go")); err == nil && !st.IsDir() {
			return c, nil
		}
	}
	return "", fmt.Errorf("could not locate examples/aethervanguard from current working directory")
}

// ============================================================================
// RIFF/WAVE Writer (44100 Hz, 16-bit LE Stereo PCM)
// ============================================================================

func writeWAV(path string, stereo []int16) (int, error) {
	dataSize := uint32(len(stereo) * 2)
	buf := make([]byte, 44+dataSize)

	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], 36+dataSize)
	copy(buf[8:12], "WAVE")

	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)               // PCM fmt chunk size
	binary.LittleEndian.PutUint16(buf[20:22], 1)                // AudioFormat = PCM
	binary.LittleEndian.PutUint16(buf[22:24], 2)                // NumChannels = 2 (stereo)
	binary.LittleEndian.PutUint32(buf[24:28], cddaSampleRate)   // SampleRate = 44100
	binary.LittleEndian.PutUint32(buf[28:32], cddaSampleRate*4) // ByteRate = 176400
	binary.LittleEndian.PutUint16(buf[32:34], 4)                // BlockAlign = 4
	binary.LittleEndian.PutUint16(buf[34:36], 16)               // BitsPerSample = 16

	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], dataSize)

	for i, s := range stereo {
		binary.LittleEndian.PutUint16(buf[44+i*2:46+i*2], uint16(s))
	}
	if err := os.WriteFile(path, buf, 0o644); err != nil {
		return 0, fmt.Errorf("write %s: %w", path, err)
	}
	return len(buf), nil
}

// ============================================================================
// Deterministic Synth Primitives
// ============================================================================

type xorshift32 struct {
	state uint32
}

func (x *xorshift32) nextFloat() float64 {
	s := x.state
	s ^= s << 13
	s ^= s >> 17
	s ^= s << 5
	x.state = s
	return (float64(s)/float64(math.MaxUint32))*2.0 - 1.0
}

func midiFreq(note int) float64 {
	return 440.0 * math.Pow(2.0, float64(note-69)/12.0)
}

func oscSaw(phase float64) float64 {
	p := phase - math.Floor(phase)
	return 2.0*p - 1.0
}

func oscPulse(phase, duty float64) float64 {
	p := phase - math.Floor(phase)
	if p < duty {
		return 1.0
	}
	return -1.0
}

func oscTri(phase float64) float64 {
	p := phase - math.Floor(phase)
	if p < 0.5 {
		return 4.0*p - 1.0
	}
	return 3.0 - 4.0*p
}

func fmBrass(phase, modRatio, modIdx float64) float64 {
	mod := math.Sin(2.0*math.Pi*phase*modRatio) * modIdx
	return math.Sin(2.0*math.Pi*phase + mod)
}

func kickSample(t float64) float64 {
	if t < 0 || t > 0.22 {
		return 0
	}
	// Punchy pitch-drop sine + subtle click transient.
	pitchPhase := 2.0 * math.Pi * (48.0*t + (140.0/26.0)*(1.0-math.Exp(-26.0*t)))
	env := math.Exp(-14.0 * t)
	click := math.Exp(-180.0*t) * 0.45
	return (math.Sin(pitchPhase) + click) * env
}

func snareSample(t, noise float64) float64 {
	if t < 0 || t > 0.18 {
		return 0
	}
	body := math.Sin(2.0*math.Pi*195.0*t) * math.Exp(-28.0*t) * 0.45
	snap := noise * math.Exp(-18.0*t) * 0.85
	return body + snap
}

func hihatSample(t, noise float64, open bool) float64 {
	decay := 75.0
	dur := 0.06
	if open {
		decay = 16.0
		dur = 0.20
	}
	if t < 0 || t > dur {
		return 0
	}
	return noise * math.Exp(-decay*t)
}

func mixToStereoInt16(left, right []float64, gain float64) []int16 {
	n := len(left)
	// Apply short 2ms fade-in/out at loop boundaries to prevent DC click.
	fade := cddaSampleRate / 500
	if fade > n/4 {
		fade = n / 4
	}
	out := make([]int16, n*2)
	for i := 0; i < n; i++ {
		w := 1.0
		if i < fade {
			w = float64(i) / float64(fade)
		} else if i >= n-fade {
			w = float64(n-1-i) / float64(fade)
		}
		l := math.Tanh(left[i]*gain) * w
		r := math.Tanh(right[i]*gain) * w
		out[i*2] = int16(math.Round(l * 30500.0))
		out[i*2+1] = int16(math.Round(r * 30500.0))
	}
	return out
}

// ============================================================================
// TRACK02.WAV: ~8s Looping Title/Briefing Synth-Rock Fanfare (120 BPM, 4 bars)
// ============================================================================

func synthTrack02Title() []int16 {
	const (
		bpm        = 120.0
		bars       = 4
		stepsPerBr = 16
	)
	stepDur := 60.0 / bpm / 4.0 // 16th note = 0.125s
	totalSteps := bars * stepsPerBr
	totalSamples := int(math.Round(float64(totalSteps) * stepDur * cddaSampleRate))

	left := make([]float64, totalSamples)
	right := make([]float64, totalSamples)
	rng := xorshift32{state: 0xA37E2002}

	// Chord progression: Dm -> Bb -> C -> A7 (heroic space-opera fanfare)
	chords := [4][3]int{
		{62, 65, 69}, // Dm  (D4, F4, A4)
		{58, 62, 65}, // Bb  (Bb3, D4, F4)
		{60, 64, 67}, // C   (C4, E4, G4)
		{57, 61, 64}, // A   (A3, C#4, E4)
	}
	bassRoots := [4]int{38, 34, 36, 33} // D2, Bb1, C2, A1

	// 64-step heroic fanfare lead (0 = rest).
	lead := [64]int{
		// Bar 1 (Dm)
		74, 74, 0, 74, 77, 77, 81, 81, 79, 79, 77, 77, 74, 74, 0, 0,
		// Bar 2 (Bb)
		70, 70, 0, 70, 74, 74, 77, 77, 79, 79, 77, 77, 74, 74, 0, 0,
		// Bar 3 (C)
		72, 72, 0, 72, 76, 76, 79, 79, 84, 84, 83, 83, 79, 79, 76, 76,
		// Bar 4 (A7 turnaround)
		81, 81, 81, 0, 79, 79, 76, 76, 73, 73, 76, 76, 81, 81, 0, 0,
	}

	var leadPhase, bassPhase, arpPhase, padPhase0, padPhase1, padPhase2 float64
	prevLead := 0
	leadNoteT := 0.0

	for i := 0; i < totalSamples; i++ {
		t := float64(i) / cddaSampleRate
		stepF := t / stepDur
		step := int(stepF)
		if step >= totalSteps {
			step = totalSteps - 1
		}
		stepT := t - float64(step)*stepDur
		bar := step / stepsPerBr
		stepInBar := step % stepsPerBr

		// 1. Punchy octave synth bass (8th-note groove).
		bNote := bassRoots[bar]
		if stepInBar%2 == 1 {
			bNote += 12
		}
		bFreq := midiFreq(bNote)
		bassPhase += bFreq / cddaSampleRate
		bEnv := math.Exp(-10.0 * stepT)
		bass := (0.65*oscSaw(bassPhase) + 0.35*oscPulse(bassPhase*0.5, 0.5)) * (0.35 + 0.65*bEnv) * 0.30

		// 2. Shimmering 16th-note arpeggio (panned alternating stereo).
		ch := chords[bar]
		arpNote := ch[step%3] + 12*(step/3%2)
		arpPhase += midiFreq(arpNote) / cddaSampleRate
		arpEnv := math.Exp(-18.0 * stepT)
		arp := (0.6*oscPulse(arpPhase, 0.25) + 0.4*oscTri(arpPhase)) * arpEnv * 0.17
		arpPan := 0.5 + 0.35*math.Sin(float64(step)*0.9)

		// 3. Warm detuned chord pad.
		padPhase0 += midiFreq(ch[0]) / cddaSampleRate
		padPhase1 += midiFreq(ch[1]) * 1.003 / cddaSampleRate
		padPhase2 += midiFreq(ch[2]) * 0.997 / cddaSampleRate
		pad := (oscTri(padPhase0) + oscTri(padPhase1) + oscTri(padPhase2)) * 0.065

		// 4. Heroic FM brass fanfare lead.
		lNote := lead[step]
		leadSig := 0.0
		if lNote != 0 {
			if lNote != prevLead {
				leadNoteT = 0
			}
			vib := 1.0 + 0.004*math.Sin(2.0*math.Pi*5.5*leadNoteT)
			leadPhase += midiFreq(lNote) * vib / cddaSampleRate
			lEnv := math.Min(1.0, leadNoteT*60.0) * math.Exp(-2.2*leadNoteT)
			leadSig = fmBrass(leadPhase, 2.0, 1.8*math.Exp(-4.0*leadNoteT)+0.4) * lEnv * 0.28
			leadNoteT += 1.0 / cddaSampleRate
		}
		prevLead = lNote

		// 5. Drums: Kick on 0, 6, 8, 14; Snare on 4, 12; Hi-hat on 8ths.
		noise := rng.nextFloat()
		drum := 0.0
		kickStep := stepInBar
		if kickStep == 0 || kickStep == 6 || kickStep == 8 || kickStep == 14 {
			drum += kickSample(stepT) * 0.48
		}
		if stepInBar == 4 || stepInBar == 12 {
			drum += snareSample(stepT, noise) * 0.36
		}
		hat := 0.0
		if stepInBar%2 == 0 {
			hat = hihatSample(stepT, noise, stepInBar == 14) * 0.14
		}

		left[i] = bass + pad + drum + leadSig*0.58 + arp*(1.0-arpPan) + hat*0.75
		right[i] = bass + pad + drum + leadSig*0.42 + arp*arpPan + hat*0.25
	}

	return mixToStereoInt16(left, right, 1.15)
}

// ============================================================================
// TRACK03.WAV: ~13.7s Looping Stage 1 Driving Shmup Synth-Rock (140 BPM, 8 bars)
// ============================================================================

func synthTrack03Stage1() []int16 {
	const (
		bpm        = 140.0
		bars       = 8
		stepsPerBr = 16
	)
	stepDur := 60.0 / bpm / 4.0 // 16th note at 140 BPM
	totalSteps := bars * stepsPerBr
	totalSamples := int(math.Round(float64(totalSteps) * stepDur * cddaSampleRate))

	left := make([]float64, totalSamples)
	right := make([]float64, totalSamples)
	rng := xorshift32{state: 0xA37E3003}

	// 8-bar Gaiares/Thunder Force IV-style E-minor driving progression:
	// Em -> C -> D -> Bm -> Em -> C -> D -> B7
	bassRoots := [8]int{40, 36, 38, 35, 40, 36, 38, 35}
	chords := [8][3]int{
		{64, 67, 71}, // Em
		{60, 64, 67}, // C
		{62, 66, 69}, // D
		{59, 62, 66}, // Bm
		{64, 67, 71}, // Em
		{60, 64, 67}, // C
		{62, 66, 69}, // D
		{59, 63, 66}, // B
	}

	// 128-step high-energy synth-rock lead melody.
	lead := [128]int{
		// Bar 1 (Em)
		76, 0, 79, 76, 83, 83, 81, 79, 76, 76, 74, 76, 79, 0, 76, 0,
		// Bar 2 (C)
		72, 0, 76, 72, 79, 79, 76, 74, 72, 72, 71, 72, 76, 0, 74, 0,
		// Bar 3 (D)
		74, 0, 78, 74, 81, 81, 79, 78, 74, 74, 76, 78, 81, 81, 79, 78,
		// Bar 4 (Bm)
		71, 71, 74, 74, 78, 78, 76, 74, 71, 0, 74, 76, 78, 0, 0, 0,
		// Bar 5 (Em - octave lift)
		88, 0, 86, 83, 86, 86, 83, 81, 79, 79, 81, 83, 86, 0, 83, 0,
		// Bar 6 (C)
		84, 0, 83, 79, 84, 84, 83, 79, 76, 76, 79, 83, 84, 0, 83, 0,
		// Bar 7 (D)
		86, 0, 84, 81, 86, 86, 84, 81, 78, 78, 81, 84, 86, 86, 88, 86,
		// Bar 8 (B7 climax)
		83, 83, 81, 79, 78, 78, 75, 78, 83, 83, 81, 78, 75, 75, 78, 81,
	}

	var leadPhase, harmPhase, bassPhase, arpPhase float64
	prevLead := 0
	leadNoteT := 0.0

	for i := 0; i < totalSamples; i++ {
		t := float64(i) / cddaSampleRate
		step := int(t / stepDur)
		if step >= totalSteps {
			step = totalSteps - 1
		}
		stepT := t - float64(step)*stepDur
		bar := step / stepsPerBr
		stepInBar := step % stepsPerBr

		// 1. Driving 16th-note galloping synth-rock bassline.
		bNote := bassRoots[bar]
		switch stepInBar % 4 {
		case 1:
			bNote += 12
		case 3:
			bNote += 7
		}
		bassPhase += midiFreq(bNote) / cddaSampleRate
		bEnv := math.Exp(-14.0 * stepT)
		bass := (0.7*oscSaw(bassPhase) + 0.3*oscPulse(bassPhase, 0.35)) * (0.25 + 0.75*bEnv) * 0.32

		// 2. Fast 16th-note rhythmic chord arp.
		ch := chords[bar]
		arpNote := ch[(stepInBar)%3]
		if stepInBar%4 == 2 {
			arpNote += 12
		}
		arpPhase += midiFreq(arpNote) / cddaSampleRate
		arp := oscPulse(arpPhase, 0.25) * math.Exp(-20.0*stepT) * 0.14

		// 3. Dual-osc FM/saw lead with harmony shadow.
		lNote := lead[step]
		leadSig := 0.0
		harmSig := 0.0
		if lNote != 0 {
			if lNote != prevLead {
				leadNoteT = 0
			}
			vib := 1.0 + 0.005*math.Sin(2.0*math.Pi*6.5*leadNoteT)
			leadPhase += midiFreq(lNote) * vib / cddaSampleRate
			harmPhase += midiFreq(lNote-5) * vib / cddaSampleRate
			env := math.Min(1.0, leadNoteT*80.0) * math.Exp(-3.0*leadNoteT)
			leadSig = (0.65*fmBrass(leadPhase, 3.0, 1.5*math.Exp(-5.0*leadNoteT)+0.35) + 0.35*oscSaw(leadPhase)) * env * 0.29
			harmSig = oscPulse(harmPhase, 0.5) * env * 0.09
			leadNoteT += 1.0 / cddaSampleRate
		}
		prevLead = lNote

		// 4. Driving shmup drums.
		noise := rng.nextFloat()
		drum := 0.0
		if stepInBar == 0 || stepInBar == 3 || stepInBar == 6 || stepInBar == 8 || stepInBar == 10 || stepInBar == 14 {
			drum += kickSample(stepT) * 0.46
		}
		if stepInBar == 4 || stepInBar == 12 || (bar == 7 && (stepInBar == 14 || stepInBar == 15)) {
			drum += snareSample(stepT, noise) * 0.38
		}
		hat := hihatSample(stepT, noise, stepInBar == 14) * 0.13

		left[i] = bass + drum + leadSig*0.62 + harmSig*0.30 + arp*0.35 + hat*0.70
		right[i] = bass + drum + leadSig*0.38 + harmSig*0.70 + arp*0.65 + hat*0.30
	}

	return mixToStereoInt16(left, right, 1.20)
}

// ============================================================================
// TRACK04.WAV: ~10.67s Looping Dreadnought Boss Synth-Metal (180 BPM, 8 bars)
// ============================================================================

func synthTrack04Boss() []int16 {
	const (
		bpm        = 180.0
		bars       = 8
		stepsPerBr = 16
	)
	stepDur := 60.0 / bpm / 4.0 // 16th note at 180 BPM
	totalSteps := bars * stepsPerBr
	totalSamples := int(math.Round(float64(totalSteps) * stepDur * cddaSampleRate))

	left := make([]float64, totalSamples)
	right := make([]float64, totalSamples)
	rng := xorshift32{state: 0xA37E4004}

	// Urgent E Phrygian / harmonic minor metal riff per bar.
	riffNotes := [16]int{
		40, 40, 41, 40, 43, 40, 41, 40,
		40, 40, 46, 45, 43, 41, 40, 39,
	}
	barShift := [8]int{0, 0, 1, 0, 3, 1, 5, 4}

	// Intense boss lead (staccato minor-key alarm + shred phrases).
	lead := [128]int{
		// Bars 1-2: ominous Phrygian motif
		76, 0, 77, 0, 76, 0, 79, 0, 77, 76, 74, 72, 71, 0, 0, 0,
		76, 0, 77, 0, 82, 0, 81, 0, 79, 77, 76, 75, 76, 0, 0, 0,
		// Bars 3-4: climbing tension
		77, 77, 80, 77, 81, 81, 80, 77, 76, 76, 79, 76, 83, 83, 82, 79,
		88, 0, 87, 0, 83, 0, 82, 0, 79, 76, 75, 71, 76, 0, 0, 0,
		// Bars 5-6: high-speed shred arpeggios
		79, 82, 86, 82, 79, 82, 86, 88, 86, 82, 79, 77, 76, 79, 83, 86,
		77, 81, 84, 81, 77, 81, 84, 86, 84, 81, 77, 76, 74, 77, 81, 84,
		// Bars 7-8: boss siren climax
		88, 88, 0, 86, 84, 84, 0, 83, 81, 81, 0, 79, 77, 77, 0, 76,
		75, 75, 78, 78, 81, 81, 83, 83, 87, 87, 88, 88, 87, 83, 81, 78,
	}

	var leadPhase, bassPhase, gtrPhaseL, gtrPhaseR float64
	prevLead := 0
	leadNoteT := 0.0

	for i := 0; i < totalSamples; i++ {
		t := float64(i) / cddaSampleRate
		step := int(t / stepDur)
		if step >= totalSteps {
			step = totalSteps - 1
		}
		stepT := t - float64(step)*stepDur
		bar := step / stepsPerBr
		stepInBar := step % stepsPerBr

		// 1. Chugging distorted FM metal guitar + sub bass.
		rNote := riffNotes[stepInBar] + barShift[bar]
		bFreq := midiFreq(rNote)
		bassPhase += bFreq / cddaSampleRate
		gtrPhaseL += (bFreq * 2.0 * 1.004) / cddaSampleRate
		gtrPhaseR += (bFreq * 2.0 * 0.996) / cddaSampleRate

		chugEnv := math.Exp(-16.0 * stepT)
		bass := oscSaw(bassPhase) * (0.3 + 0.7*chugEnv) * 0.30
		gtrL := math.Tanh(3.2*fmBrass(gtrPhaseL, 1.5, 2.2)) * chugEnv * 0.24
		gtrR := math.Tanh(3.2*fmBrass(gtrPhaseR, 1.5, 2.2)) * chugEnv * 0.24

		// 2. Cutting metallic synth-metal lead.
		lNote := lead[step]
		leadSig := 0.0
		if lNote != 0 {
			if lNote != prevLead {
				leadNoteT = 0
			}
			vib := 1.0 + 0.006*math.Sin(2.0*math.Pi*7.5*leadNoteT)
			leadPhase += midiFreq(lNote) * vib / cddaSampleRate
			env := math.Min(1.0, leadNoteT*90.0) * math.Exp(-3.5*leadNoteT)
			leadSig = (0.7*fmBrass(leadPhase, 4.0, 2.4*math.Exp(-6.0*leadNoteT)+0.5) + 0.3*oscPulse(leadPhase, 0.2)) * env * 0.28
			leadNoteT += 1.0 / cddaSampleRate
		}
		prevLead = lNote

		// 3. Double-kick metal drums (16th-note kicks on driving subdivisions).
		noise := rng.nextFloat()
		drum := 0.0
		if stepInBar%2 == 0 || stepInBar == 7 || stepInBar == 15 {
			drum += kickSample(stepT) * 0.44
		}
		if stepInBar == 4 || stepInBar == 12 || (bar == 7 && stepInBar >= 12) {
			drum += snareSample(stepT, noise) * 0.40
		}
		hat := hihatSample(stepT, noise, stepInBar%4 == 2) * 0.12

		left[i] = bass + drum + gtrL + leadSig*0.56 + hat*0.65
		right[i] = bass + drum + gtrR + leadSig*0.44 + hat*0.35
	}

	return mixToStereoInt16(left, right, 1.25)
}

// ============================================================================
// SFX_PCM.BIN: RF5C164 8-bit Sign-Magnitude PCM Bank (16 kHz, 256-byte aligned)
// ============================================================================

// encodeRF5C164Sample converts a normalized float in [-1, 1] to RF5C164
// 8-bit sign-magnitude format:
//   - bit 7 = 1 for positive (>= 0), 0 for negative
//   - bits 6..0 = magnitude 0..127
//   - 0xFF is clamped to 0xFE so payload never triggers the hardware loop sentinel
func encodeRF5C164Sample(v float64) byte {
	if v > 1.0 {
		v = 1.0
	} else if v < -1.0 {
		v = -1.0
	}
	s := int(math.Round(v * 127.0))
	if s >= 0 {
		if s > 126 {
			s = 126 // 0x80 | 126 = 0xFE (never 0xFF)
		}
		return byte(0x80 | s)
	}
	mag := -s
	if mag > 127 {
		mag = 127
	}
	return byte(mag)
}

func appendPCMSlot(bank *[]byte, name string, samples []float64) pcmSlotSpec {
	// Ensure 256-byte page alignment.
	if rem := len(*bank) % pcmPageSize; rem != 0 {
		for i := 0; i < pcmPageSize-rem; i++ {
			*bank = append(*bank, 0xFF)
		}
	}
	startOffset := len(*bank)
	for _, s := range samples {
		*bank = append(*bank, encodeRF5C164Sample(s))
	}
	// Silent loop pad (16 bytes of 0x00) followed by 0xFF sentinel to next 256-byte page.
	loopOffset := len(*bank)
	for i := 0; i < pcmLoopPadLen; i++ {
		*bank = append(*bank, 0x00)
	}
	// Always write at least 16 sentinel bytes, then pad to the next 256-byte boundary.
	for i := 0; i < 16; i++ {
		*bank = append(*bank, 0xFF)
	}
	if rem := len(*bank) % pcmPageSize; rem != 0 {
		for i := 0; i < pcmPageSize-rem; i++ {
			*bank = append(*bank, 0xFF)
		}
	}

	return pcmSlotSpec{
		name:      name,
		startPage: uint8(startOffset >> 8),
		startByte: uint16(startOffset),
		payload:   len(samples),
		loopAddr:  uint16(loopOffset),
		totalSize: len(*bank) - startOffset,
	}
}

func buildSFXPcmBank() ([]byte, []pcmSlotSpec) {
	var bank []byte
	slots := make([]pcmSlotSpec, 0, 4)

	slots = append(slots, appendPCMSlot(&bank, "LASER", synthSFXLaser()))
	slots = append(slots, appendPCMSlot(&bank, "SIPHON", synthSFXSiphon()))
	slots = append(slots, appendPCMSlot(&bank, "EXPLOSION", synthSFXExplosion()))
	slots = append(slots, appendPCMSlot(&bank, "WARNING", synthSFXWarning()))

	return bank, slots
}

// Slot 0: Punchy sci-fi laser fire (~0.18s @ 16 kHz).
func synthSFXLaser() []float64 {
	n := int(0.18 * pcmSampleRate)
	out := make([]float64, n)
	phase := 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		// Rapid exponential downward frequency sweep from 2400 Hz -> 280 Hz.
		freq := 280.0 + 2120.0*math.Exp(-24.0*t)
		phase += freq / pcmSampleRate
		env := math.Min(1.0, t*400.0) * math.Exp(-14.0*t)
		sig := 0.65*oscPulse(phase, 0.3) + 0.35*math.Sin(2.0*math.Pi*phase*2.0)
		out[i] = math.Tanh(sig*1.4) * env * 0.92
	}
	return out
}

// Slot 1: Siphon Lock-On / Weapon Steal futuristic rising harmonic chime (~0.35s @ 16 kHz).
func synthSFXSiphon() []float64 {
	n := int(0.35 * pcmSampleRate)
	out := make([]float64, n)
	notes := [5]float64{523.25, 659.25, 783.99, 1046.50, 1567.98} // C5, E5, G5, C6, G6
	stepLen := n / len(notes)
	phaseA, phaseB := 0.0, 0.0
	for i := 0; i < n; i++ {
		idx := i / stepLen
		if idx >= len(notes) {
			idx = len(notes) - 1
		}
		localT := float64(i%stepLen) / pcmSampleRate
		t := float64(i) / pcmSampleRate
		freq := notes[idx] * (1.0 + 0.015*math.Sin(2.0*math.Pi*22.0*t))
		phaseA += freq / pcmSampleRate
		phaseB += (freq * 1.5) / pcmSampleRate
		stepEnv := math.Min(1.0, localT*300.0) * math.Exp(-8.0*localT)
		tailEnv := 1.0
		if t > 0.28 {
			tailEnv = math.Max(0.0, 1.0-(t-0.28)/0.07)
		}
		sig := 0.65*math.Sin(2.0*math.Pi*phaseA) + 0.35*oscTri(phaseB)
		out[i] = sig * stepEnv * tailEnv * 0.90
	}
	return out
}

// Slot 2: Enemy / Boss Explosion (filtered noise burst + sub boom, ~0.55s @ 16 kHz).
func synthSFXExplosion() []float64 {
	n := int(0.55 * pcmSampleRate)
	out := make([]float64, n)
	rng := xorshift32{state: 0xE8910510}
	lp := 0.0
	subPhase := 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		// Low-pass filter cutoff sweeps down as explosion cools.
		alpha := 0.06 + 0.50*math.Exp(-7.0*t)
		lp += alpha * (rng.nextFloat() - lp)

		// Sub-bass boom sweep 130 Hz -> 35 Hz.
		subFreq := 35.0 + 95.0*math.Exp(-10.0*t)
		subPhase += subFreq / pcmSampleRate
		sub := math.Sin(2.0*math.Pi*subPhase) * math.Exp(-5.5*t)

		env := math.Min(1.0, t*250.0) * math.Exp(-4.2*t)
		out[i] = math.Tanh((lp*1.45+sub*0.85)*1.5) * env * 0.95
	}
	return out
}

// Slot 3: "WARNING!" red-alert klaxon / sci-fi siren (~0.65s @ 16 kHz).
func synthSFXWarning() []float64 {
	n := int(0.65 * pcmSampleRate)
	out := make([]float64, n)
	phase1, phase2 := 0.0, 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		// Two urgent rising/falling klaxon pulses (0..0.30s and 0.33..0.63s).
		pulseT := t
		active := t < 0.30
		if t >= 0.33 && t < 0.63 {
			pulseT = t - 0.33
			active = true
		}
		if !active {
			out[i] = 0
			continue
		}
		// Sweep up 440 -> 960 Hz then dip slightly.
		frac := pulseT / 0.30
		freq := 440.0 + 520.0*math.Sin(math.Pi*frac)
		phase1 += freq / pcmSampleRate
		phase2 += (freq * 1.498) / pcmSampleRate // tritone/fifth urgency
		env := math.Min(1.0, pulseT*120.0) * math.Min(1.0, (0.30-pulseT)*60.0)
		sig := 0.60*oscSaw(phase1) + 0.40*oscPulse(phase2, 0.35)
		out[i] = math.Tanh(sig*1.3) * env * 0.88
	}
	return out
}

// ============================================================================
// 4bpp Sega CD Graphics ASIC Stamp Art (16x16 stamps = 128 bytes each)
// ============================================================================

// encodeStamp16x16 packs a 16x16 pixel grid (values 0..15) into 128 bytes in
// Sega CD Graphics ASIC column-major 8x8 tile order: TL, BL, TR, BR.
func encodeStamp16x16(px [16][16]uint8) [128]byte {
	var out [128]byte
	tiles := [4][2]int{
		{0, 0}, // Top-Left
		{0, 8}, // Bottom-Left
		{8, 0}, // Top-Right
		{8, 8}, // Bottom-Right
	}
	off := 0
	for _, tl := range tiles {
		tx, ty := tl[0], tl[1]
		for y := 0; y < 8; y++ {
			for x := 0; x < 8; x += 2 {
				hi := px[ty+y][tx+x] & 0x0F
				lo := px[ty+y][tx+x+1] & 0x0F
				out[off] = (hi << 4) | lo
				off++
			}
		}
	}
	return out
}

// buildTrenchStamps generates 32 16x16 4bpp stamps (4,096 bytes) for the
// Silpheed-style perspective space trench grid and armored hull floor.
func buildTrenchStamps() []byte {
	const numStamps = 32
	buf := make([]byte, 0, numStamps*128)

	for s := 0; s < numStamps; s++ {
		var px [16][16]uint8
		switch {
		case s == 0:
			// Stamp 0: transparent void.
		case s <= 7:
			// Neon cyan/blue perspective trench grid variants.
			for y := 0; y < 16; y++ {
				for x := 0; x < 16; x++ {
					px[y][x] = 1 // deep navy hull base
					onH := y == 0 || y == 15 || (s%2 == 0 && y == 8)
					onV := x == 0 || x == 15 || (s%3 == 0 && x == 8)
					if onH || onV {
						px[y][x] = 8 // bright cyan neon grid
					} else if y == 1 || y == 14 || x == 1 || x == 14 {
						px[y][x] = 6 // cyan glow halo
					} else if s >= 4 && (x == y || x+y == 15) {
						px[y][x] = 7 // diagonal truss
					}
					if onH && onV {
						px[y][x] = 15 // white-hot intersection node
					}
				}
			}
		case s <= 15:
			// Armored metallic trench panels with bevels, vents, and hazard stripes.
			for y := 0; y < 16; y++ {
				for x := 0; x < 16; x++ {
					px[y][x] = 2 // dark gunmetal
					if x == 0 || y == 0 {
						px[y][x] = 4 // lit bevel
					} else if x == 15 || y == 15 {
						px[y][x] = 1 // shadow bevel
					} else if s >= 12 && ((x+y)/3)%2 == 0 && (y >= 11 || y <= 4) {
						px[y][x] = 11 // amber caution stripe
					} else if (x == 3 || x == 12) && (y == 3 || y == 12) {
						px[y][x] = 5 // rivet highlight
					} else if s%2 == 1 && y >= 6 && y <= 9 && x >= 3 && x <= 12 {
						if y%2 == 0 {
							px[y][x] = 1 // recessed vent slit
						} else {
							px[y][x] = 3
						}
					}
				}
			}
		default:
			// Reactor energy conduits & glowing trench floor tiles.
			phase := s - 16
			for y := 0; y < 16; y++ {
				for x := 0; x < 16; x++ {
					px[y][x] = 1
					dx := x - 8
					dy := y - 8
					dist2 := dx*dx + dy*dy
					if x == 0 || x == 15 {
						px[y][x] = 7
					} else if y == 7 || y == 8 {
						px[y][x] = uint8(9 + (phase % 3))
					} else if dist2 <= 12 {
						px[y][x] = 14
					} else if dist2 <= 24 {
						px[y][x] = 10
					} else if (x+y+phase)%7 == 0 {
						px[y][x] = 3
					}
				}
			}
		}
		enc := encodeStamp16x16(px)
		buf = append(buf, enc[:]...)
	}
	return buf
}

// buildBossStamps generates 32 16x16 4bpp stamps (4,096 bytes) for the
// rotating/scaling Dreadnought Boss core (4x4 composite core in stamps 1..16
// plus wing/turret/shield modules in stamps 17..31).
func buildBossStamps() []byte {
	const numStamps = 32
	buf := make([]byte, 0, numStamps*128)

	// Render a cohesive 64x64 pixel Dreadnought Boss Core canvas.
	var core [64][64]uint8
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			dx := float64(x) - 31.5
			dy := float64(y) - 31.5
			r := math.Hypot(dx, dy)
			ang := math.Atan2(dy, dx)
			oct := math.Max(math.Abs(dx), math.Abs(dy))*0.85 + (math.Abs(dx)+math.Abs(dy))*0.35

			switch {
			case r < 7.5:
				// Blazing white-crimson central reactor eye.
				if r < 3.5 {
					core[y][x] = 15
				} else {
					core[y][x] = 14
				}
			case r < 13.0:
				// Pulsing magenta/crimson energy containment ring.
				if math.Sin(ang*8.0) > 0 {
					core[y][x] = 13
				} else {
					core[y][x] = 12
				}
			case r < 22.0:
				// Heavy armored inner bulkhead with 8 radial energy spokes.
				spoke := math.Abs(math.Sin(ang * 4.0))
				if spoke < 0.18 {
					core[y][x] = 9 // glowing cyan conduit spoke
				} else if (x+y)%2 == 0 && r > 17.0 {
					core[y][x] = 4 // specular hull highlight
				} else {
					core[y][x] = 3 // armored mid-tone
				}
			case oct < 29.0:
				// Outer octagonal Dreadnought hull plating & gun ports.
				if oct > 26.5 {
					core[y][x] = 5 // bright armor rim
				} else if (math.Abs(dx) < 3.0 || math.Abs(dy) < 3.0) && r > 22.0 {
					core[y][x] = 11 // amber cannon port
				} else {
					core[y][x] = 2 // dark outer armor
				}
			default:
				core[y][x] = 0 // transparent
			}
		}
	}

	// Stamp 0: blank.
	var blank [16][16]uint8
	encBlank := encodeStamp16x16(blank)
	buf = append(buf, encBlank[:]...)

	// Stamps 1..16: 4x4 grid slicing the 64x64 Dreadnought Boss Core (row-major).
	for sy := 0; sy < 4; sy++ {
		for sx := 0; sx < 4; sx++ {
			var px [16][16]uint8
			for y := 0; y < 16; y++ {
				for x := 0; x < 16; x++ {
					px[y][x] = core[sy*16+y][sx*16+x]
				}
			}
			enc := encodeStamp16x16(px)
			buf = append(buf, enc[:]...)
		}
	}

	// Stamps 17..31: Armored wing pylons, dual turrets, and energy shield cells.
	for s := 17; s < numStamps; s++ {
		var px [16][16]uint8
		idx := s - 17
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				if idx < 8 {
					// Armored wing / turret pods.
					if x >= 2 && x <= 13 && y >= 2 && y <= 13 {
						px[y][x] = 3
						if x == 2 || y == 2 {
							px[y][x] = 5
						} else if x == 13 || y == 13 {
							px[y][x] = 1
						} else if (x == 7 || x == 8) && y >= 4 && y <= 11 {
							px[y][x] = 11
						}
					}
				} else {
					// Hexagonal glowing energy shield tiles.
					d := math.Hypot(float64(x)-7.5, float64(y)-7.5)
					if d > 5.0 && d < 7.2 {
						px[y][x] = 9
					} else if d <= 5.0 && (x+y+idx)%3 == 0 {
						px[y][x] = 7
					}
				}
			}
		}
		enc := encodeStamp16x16(px)
		buf = append(buf, enc[:]...)
	}

	return buf
}

// ============================================================================
// STAGE1.DAT: Compact ASCII Stage Briefing & Wave Metadata
// ============================================================================

func buildStage1Data() []byte {
	const stage1 = "" +
		"TITLE=AETHER VANGUARD\n" +
		"STAGE=01\n" +
		"SECTOR=ORBITAL TRENCH 09\n" +
		"BRIEF1=DREADNOUGHT FLEET INBOUND\n" +
		"BRIEF2=SIPHON WEAPONS WITH B\n" +
		"BRIEF3=DESTROY THE CORE\n" +
		"BGM_TITLE=2\n" +
		"BGM_STAGE=3\n" +
		"BGM_BOSS=4\n" +
		"WAVE=1,INTERCEPTOR,4,120,PULSE\n" +
		"WAVE=2,TURRET,3,300,SPREAD\n" +
		"WAVE=3,DRONE,4,520,HOMING\n" +
		"WAVE=4,CARRIER,2,760,ORBITAL\n" +
		"WAVE=5,INTERCEPTOR,5,980,SPREAD\n" +
		"WAVE=6,BOSS,1,1260,CORE\n"
	return []byte(stage1)
}
