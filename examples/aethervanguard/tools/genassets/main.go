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

// Command genassets deterministically synthesizes the 16-slot self-describing
// CPCM RF5C164 stereo PCM SFX bank for AETHER VANGUARD (16 kHz, <= 65,280 B).
// Each slot is page-sized (pages*256 - 32 samples) with crisp transient attack,
// full dynamic range, DC removal, and cosine zero-crossing tails.
package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/danicat/chibiten/audio/pcm"
)

const (
	pcmSampleRate = 16000
	stopPadBytes  = 32
)

// pageSamples returns the exact sample count that fills pages 256-byte RF5C164
// Wave RAM pages after appending the 32-byte 0xFF loop-stop sentinel pad.
func pageSamples(pages int) int {
	return pages*256 - stopPadBytes
}

func main() {
	baseDir, err := resolveBaseDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "genassets: %v\n", err)
		os.Exit(1)
	}

	dataDir := filepath.Join(baseDir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "genassets: mkdir %s: %v\n", dataDir, err)
		os.Exit(1)
	}

	slots := []struct {
		name    string
		samples []float64
	}{
		{"PULSE_SHOT", synthPulseShot()},
		{"SPREAD_SHOT", synthSpreadShot()},
		{"HOMING_SHOT", synthHomingShot()},
		{"ORBITAL_SHOT", synthOrbitalShot()},
		{"MEGA_SHOT", synthMegaShot()},
		{"CHARGE_LV1", synthChargeLv1()},
		{"CHARGE_ULT", synthChargeUlt()},
		{"SIPHON_LAUNCH", synthSiphonLaunch()},
		{"TOZ_BLOCK", synthTOZBlock()},
		{"ENEMY_SHOT", synthEnemyShot()},
		{"LASER_ZAP", synthLaserZap()},
		{"EXPLOSION_SM", synthExplosionSm()},
		{"EXPLOSION_LG", synthExplosionLg()},
		{"WEAPON_BOMB", synthWeaponBomb()},
		{"THUNDER", synthThunder()},
		{"BOSS_ROAR", synthBossRoar()},
	}
	if len(slots) != pcm.MaxSlots {
		fmt.Fprintf(os.Stderr, "genassets: expected %d slots, got %d\n", pcm.MaxSlots, len(slots))
		os.Exit(1)
	}

	inputs := make([]pcm.SlotInput, len(slots))
	for i, s := range slots {
		inputs[i] = pcm.SlotInput{Samples: floatToInt16(s.samples)}
	}
	pcmBank, err := pcm.BuildBank(pcmSampleRate, inputs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "genassets: BuildBank: %v\n", err)
		os.Exit(1)
	}
	if len(pcmBank) > pcm.MaxBankBytes {
		fmt.Fprintf(os.Stderr, "genassets: bank %d B exceeds max %d B\n", len(pcmBank), pcm.MaxBankBytes)
		os.Exit(1)
	}

	pcmPath := filepath.Join(dataDir, "SFX_PCM.BIN")
	if err := os.WriteFile(pcmPath, pcmBank, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "genassets: write %s: %v\n", pcmPath, err)
		os.Exit(1)
	}

	fmt.Printf("Generated AETHER VANGUARD 16-slot CPCM SFX bank:\n")
	fmt.Printf("  data/SFX_PCM.BIN : %d / %d bytes (CPCM v1 @ %d Hz, %d slots)\n",
		len(pcmBank), pcm.MaxBankBytes, pcmSampleRate, len(slots))
	for i, s := range slots {
		fmt.Printf("    Slot %2d (%-14s): %4d samples (%.3fs)\n",
			i, s.name, len(s.samples), float64(len(s.samples))/pcmSampleRate)
	}
}

func resolveBaseDir() (string, error) {
	for _, c := range []string{filepath.Join("examples", "aethervanguard"), "."} {
		if st, err := os.Stat(filepath.Join(c, "tools", "genassets", "main.go")); err == nil && !st.IsDir() {
			return c, nil
		}
	}
	return "", fmt.Errorf("could not locate examples/aethervanguard from cwd")
}

func floatToInt16(src []float64) []int16 {
	dst := make([]int16, len(src))
	for i, v := range src {
		if v > 1.0 {
			v = 1.0
		} else if v < -1.0 {
			v = -1.0
		}
		dst[i] = int16(math.Round(v * 32200.0))
	}
	return dst
}

// finalizeSample removes DC bias, applies a crisp 1ms attack ramp and smooth
// cosine zero-crossing tail fade, and normalizes peak amplitude to targetPeak.
func finalizeSample(buf []float64, fadeInSamples, fadeOutSamples int, targetPeak float64) []float64 {
	n := len(buf)
	if n == 0 {
		return buf
	}
	var sum float64
	for _, v := range buf {
		sum += v
	}
	dc := sum / float64(n)
	for i := range buf {
		buf[i] -= dc
	}
	if fadeInSamples > n/4 {
		fadeInSamples = n / 4
	}
	for i := 0; i < fadeInSamples; i++ {
		w := 0.5 * (1.0 - math.Cos(math.Pi*float64(i)/float64(fadeInSamples)))
		buf[i] *= w
	}
	if fadeOutSamples > n/3 {
		fadeOutSamples = n / 3
	}
	start := n - fadeOutSamples
	for i := 0; i < fadeOutSamples; i++ {
		w := 0.5 * (1.0 + math.Cos(math.Pi*float64(i+1)/float64(fadeOutSamples)))
		buf[start+i] *= w
	}
	buf[n-1] = 0.0

	var peak float64
	for _, v := range buf {
		if a := math.Abs(v); a > peak {
			peak = a
		}
	}
	if peak > 1e-9 {
		scale := targetPeak / peak
		for i := range buf {
			buf[i] *= scale
		}
	}
	return buf
}

type xorshift32 struct{ state uint32 }

func (x *xorshift32) nextFloat() float64 {
	s := x.state
	s ^= s << 13
	s ^= s >> 17
	s ^= s << 5
	x.state = s
	return (float64(s)/float64(math.MaxUint32))*2.0 - 1.0
}

func oscSaw(p float64) float64 { return 2.0*(p-math.Floor(p)) - 1.0 }

func oscPulse(p, duty float64) float64 {
	if p-math.Floor(p) < duty {
		return 1.0
	}
	return -1.0
}

func fmTone(p, ratio, idx float64) float64 {
	return math.Sin(2.0*math.Pi*p + math.Sin(2.0*math.Pi*p*ratio)*idx)
}

// Slot 0: PULSE_SHOT — tight twin plasma zap (8 pages = 2,016 samples = 0.126s).
func synthPulseShot() []float64 {
	n := pageSamples(8)
	out := make([]float64, n)
	rng := xorshift32{state: 0x1A5E4001}
	p1, p2 := 0.0, 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		f1 := 320.0 + 2500.0*math.Exp(-34.0*t)
		p1 += f1 / pcmSampleRate
		env1 := math.Exp(-20.0 * t)
		// Second twin bolt offset by 22ms for unmistakable twin-cannon bite.
		bolt2 := 0.0
		if t >= 0.022 {
			t2 := t - 0.022
			f2 := 380.0 + 2200.0*math.Exp(-36.0*t2)
			p2 += f2 / pcmSampleRate
			bolt2 = (0.6*oscPulse(p2, 0.25) + 0.4*fmTone(p2, 2.0, 1.1*math.Exp(-24.0*t2))) * math.Exp(-24.0*t2) * 0.72
		}
		snap := rng.nextFloat() * math.Exp(-200.0*t) * 0.40
		bolt1 := (0.55*oscPulse(p1, 0.25) + 0.45*fmTone(p1, 2.0, 1.2*math.Exp(-22.0*t))) * env1
		out[i] = math.Tanh((bolt1 + bolt2 + snap) * 1.45)
	}
	return finalizeSample(out, 10, 128, 0.94)
}

// Slot 1: SPREAD_SHOT — punchy multi-pellet shotgun burst (10 pages = 2,528 samples = 0.158s).
func synthSpreadShot() []float64 {
	n := pageSamples(10)
	out := make([]float64, n)
	rng := xorshift32{state: 0x59EAD002}
	lp, hp, subP, pA := 0.0, 0.0, 0.0, 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		noise := rng.nextFloat()
		lp += (0.14 + 0.55*math.Exp(-18.0*t)) * (noise - lp)
		hp += 0.30 * (noise - hp)
		crisp := (noise - hp) * math.Exp(-26.0*t)
		// Staggered 3-pellet burst envelope peaks at 0ms, 18ms, 36ms.
		pellet := math.Exp(-70.0*t) + 0.75*math.Exp(-75.0*math.Abs(t-0.018)) + 0.55*math.Exp(-75.0*math.Abs(t-0.036))
		subP += (58.0 + 185.0*math.Exp(-26.0*t)) / pcmSampleRate
		pA += (420.0 + 1350.0*math.Exp(-28.0*t)) / pcmSampleRate
		sub := math.Sin(2.0*math.Pi*subP) * math.Exp(-18.0*t)
		bite := fmTone(pA, 1.5, 1.8*math.Exp(-20.0*t)) * math.Exp(-22.0*t) * 0.45
		out[i] = math.Tanh((lp*pellet*1.15 + crisp*0.85 + sub*0.90 + bite) * 1.45)
	}
	return finalizeSample(out, 8, 160, 0.95)
}

// Slot 2: HOMING_SHOT — whooshing micro-missile launch (13 pages = 3,296 samples = 0.206s).
func synthHomingShot() []float64 {
	n := pageSamples(13)
	out := make([]float64, n)
	rng := xorshift32{state: 0x40A1A603}
	bpLo, bpHi, chirpP, popP := 0.0, 0.0, 0.0, 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		noise := rng.nextFloat()
		// Rising-then-sweeping rocket exhaust filter.
		cutHi := 0.12 + 0.48*math.Sin(math.Pi*math.Min(1.0, t/0.16))
		bpLo += 0.06 * (noise - bpLo)
		bpHi += cutHi * (noise - bpHi)
		whoosh := (bpHi - bpLo) * math.Sin(math.Pi*math.Min(1.0, t/0.206)) * math.Exp(-5.5*t)
		// Pneumatic tube ignition pop.
		popP += (95.0 + 380.0*math.Exp(-45.0*t)) / pcmSampleRate
		pop := math.Sin(2.0*math.Pi*popP) * math.Exp(-38.0*t)
		// High seeker lock-on whistle chirp.
		chirpP += (900.0 + 1500.0*(t/0.206)) / pcmSampleRate
		chirp := math.Sin(2.0*math.Pi*chirpP) * math.Exp(-14.0*t) * 0.42
		out[i] = math.Tanh((whoosh*1.85 + pop*0.95 + chirp) * 1.45)
	}
	return finalizeSample(out, 10, 192, 0.94)
}

// Slot 3: ORBITAL_SHOT — resonant energy ring hum-pulse (11 pages = 2,784 samples = 0.174s).
func synthOrbitalShot() []float64 {
	n := pageSamples(11)
	out := make([]float64, n)
	p1, p2, lfoP := 0.0, 0.0, 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		f := 440.0 + 480.0*math.Exp(-16.0*t) + 55.0*math.Sin(2.0*math.Pi*42.0*t)
		p1 += f / pcmSampleRate
		p2 += (f * 1.503) / pcmSampleRate
		lfoP += 36.0 / pcmSampleRate
		ring := 0.65 + 0.35*math.Sin(2.0*math.Pi*lfoP)
		tone := fmTone(p1, 2.5, 1.6*math.Exp(-9.0*t)+0.4) + 0.55*fmTone(p2, 2.0, 0.9)
		env := math.Exp(-11.5 * t)
		out[i] = math.Tanh(tone * ring * env * 1.15)
	}
	return finalizeSample(out, 12, 160, 0.93)
}

// Slot 4: MEGA_SHOT — heavy roaring rail/beam cannon (15 pages = 3,808 samples = 0.238s).
func synthMegaShot() []float64 {
	n := pageSamples(15)
	out := make([]float64, n)
	rng := xorshift32{state: 0xAE6A8EA4}
	lp, pSub, pSaw, pFM := 0.0, 0.0, 0.0, 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		noise := rng.nextFloat()
		lp += (0.10 + 0.50*math.Exp(-12.0*t)) * (noise - lp)
		pSub += (48.0 + 165.0*math.Exp(-16.0*t)) / pcmSampleRate
		pSaw += (145.0 + 520.0*math.Exp(-14.0*t)) / pcmSampleRate
		pFM += (290.0 + 1500.0*math.Exp(-18.0*t)) / pcmSampleRate
		sub := math.Sin(2.0*math.Pi*pSub) * math.Exp(-8.0*t)
		roar := oscSaw(pSaw) * (0.7 + 0.3*math.Sin(2.0*math.Pi*70.0*t)) * math.Exp(-9.5*t)
		rail := fmTone(pFM, 3.0, 2.2*math.Exp(-10.0*t)+0.5) * math.Exp(-11.0*t)
		crack := (noise - lp) * math.Exp(-34.0*t) * 0.70
		out[i] = math.Tanh((sub*1.05 + roar*0.75 + rail*0.70 + lp*0.65 + crack) * 1.50)
	}
	return finalizeSample(out, 8, 192, 0.96)
}

// Slot 5: CHARGE_LV1 — crisp piercing plasma lance (13 pages = 3,296 samples = 0.206s).
func synthChargeLv1() []float64 {
	n := pageSamples(13)
	out := make([]float64, n)
	rng := xorshift32{state: 0xC4A10005}
	p1, p2 := 0.0, 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		p1 += (280.0 + 3100.0*math.Exp(-20.0*t)) / pcmSampleRate
		p2 += (110.0 + 260.0*math.Exp(-18.0*t)) / pcmSampleRate
		lance := fmTone(p1, 2.5, 2.4*math.Exp(-11.0*t)+0.4) * math.Exp(-9.5*t)
		sub := math.Sin(2.0*math.Pi*p2) * math.Exp(-11.0*t)
		zip := rng.nextFloat() * math.Exp(-55.0*t) * 0.55
		out[i] = math.Tanh((lance*0.95 + sub*0.75 + zip) * 1.50)
	}
	return finalizeSample(out, 8, 160, 0.95)
}

// Slot 6: CHARGE_ULT — massive Level 2/3 ultimate super-blast (22 pages = 5,600 samples = 0.350s).
func synthChargeUlt() []float64 {
	n := pageSamples(22)
	out := make([]float64, n)
	rng := xorshift32{state: 0xC4A01706}
	lp, pSub, pBeam1, pBeam2 := 0.0, 0.0, 0.0, 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		noise := rng.nextFloat()
		lp += (0.06 + 0.58*math.Exp(-7.5*t)) * (noise - lp)
		pSub += (36.0 + 180.0*math.Exp(-11.0*t)) / pcmSampleRate
		pBeam1 += (165.0 + 2900.0*math.Exp(-12.0*t)) / pcmSampleRate
		pBeam2 += (247.0 + 2100.0*math.Exp(-10.0*t) + 60.0*math.Sin(2.0*math.Pi*38.0*t)) / pcmSampleRate
		sub := math.Sin(2.0*math.Pi*pSub) * math.Exp(-5.2*t)
		beam := (fmTone(pBeam1, 3.0, 2.8*math.Exp(-7.0*t)+0.6) + 0.65*fmTone(pBeam2, 2.0, 1.8)) * math.Exp(-6.2*t)
		crack := (noise - lp) * math.Exp(-26.0*t) * 0.75
		out[i] = math.Tanh((sub*1.10 + beam*0.75 + lp*0.95 + crack) * 1.60)
	}
	return finalizeSample(out, 10, 224, 0.96)
}

// Slot 7: SIPHON_LAUNCH — futuristic TOZ tether launch/absorb chime (14 pages = 3,552 samples = 0.222s).
func synthSiphonLaunch() []float64 {
	n := pageSamples(14)
	out := make([]float64, n)
	// Ascending heroic triad arpeggio (D5, F#5, A5, D6) + magnetic whoosh latch.
	notes := [4]float64{587.33, 739.99, 880.00, 1174.66}
	step := n / 4
	pA, pB, pWhoosh := 0.0, 0.0, 0.0
	for i := 0; i < n; i++ {
		idx := i / step
		if idx > 3 {
			idx = 3
		}
		lt := float64(i%step) / pcmSampleRate
		t := float64(i) / pcmSampleRate
		f := notes[idx]
		pA += f / pcmSampleRate
		pB += (f * 2.0) / pcmSampleRate
		pWhoosh += (260.0 + 1350.0*(t/0.222)) / pcmSampleRate
		noteEnv := math.Min(1.0, lt*450.0) * math.Exp(-10.0*lt)
		chime := (0.65*math.Sin(2.0*math.Pi*pA) + 0.45*fmTone(pB, 1.5, 1.0*math.Exp(-8.0*lt))) * noteEnv
		tether := fmTone(pWhoosh, 2.0, 0.9) * math.Exp(-11.0*t) * 0.40
		out[i] = math.Tanh((chime + tether) * 1.35)
	}
	return finalizeSample(out, 10, 192, 0.93)
}

// Slot 8: TOZ_BLOCK — crisp metallic energy shield deflection clang (9 pages = 2,272 samples = 0.142s).
func synthTOZBlock() []float64 {
	n := pageSamples(9)
	out := make([]float64, n)
	rng := xorshift32{state: 0x702B10C8}
	pMetal, pZip := 0.0, 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		// Inharmonic metallic bell clang + fast upward plasma ricochet.
		pMetal += (980.0 + 420.0*math.Exp(-55.0*t)) / pcmSampleRate
		pZip += (700.0 + 2600.0*(1.0-math.Exp(-24.0*t))) / pcmSampleRate
		clang := (fmTone(pMetal, 1.414, 3.2*math.Exp(-18.0*t)+0.5) + 0.5*fmTone(pMetal*1.732, 2.76, 1.4*math.Exp(-16.0*t))) * math.Exp(-16.0*t)
		ricochet := math.Sin(2.0*math.Pi*pZip) * math.Exp(-22.0*t) * 0.55
		spark := rng.nextFloat() * math.Exp(-140.0*t) * 0.45
		out[i] = math.Tanh((clang*0.85 + ricochet + spark) * 1.45)
	}
	return finalizeSample(out, 6, 128, 0.94)
}

// Slot 9: ENEMY_SHOT — distinct alien plasma pew (7 pages = 1,760 samples = 0.110s).
func synthEnemyShot() []float64 {
	n := pageSamples(7)
	out := make([]float64, n)
	p1, pMod := 0.0, 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		// Alien nasal warble chirp (clearly lower & rounder than player weapons).
		f := 420.0 + 1180.0*math.Exp(-26.0*t) + 110.0*math.Sin(2.0*math.Pi*95.0*t)
		p1 += f / pcmSampleRate
		pMod += (f * 1.5) / pcmSampleRate
		sig := (0.60*oscPulse(p1, 0.42) + 0.45*fmTone(p1, 1.5, 1.4)) * (0.72 + 0.28*math.Sin(2.0*math.Pi*pMod*0.18))
		env := math.Exp(-22.0 * t)
		out[i] = math.Tanh(sig * env * 1.35)
	}
	return finalizeSample(out, 8, 128, 0.90)
}

// Slot 10: LASER_ZAP — high-energy orbital satellite / rail striker beam (17 pages = 4,320 samples = 0.270s).
func synthLaserZap() []float64 {
	n := pageSamples(17)
	out := make([]float64, n)
	rng := xorshift32{state: 0x1A5E420A}
	hp, pBeam, pSub := 0.0, 0.0, 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		noise := rng.nextFloat()
		hp += 0.32 * (noise - hp)
		sizzle := (noise - hp) * math.Exp(-14.0*t) * 0.55
		// Sustained razor-sharp beam sweep with electric vibrato.
		f := 620.0 + 1750.0*math.Exp(-11.0*t) + 140.0*math.Sin(2.0*math.Pi*55.0*t)
		pBeam += f / pcmSampleRate
		pSub += (155.0 + 240.0*math.Exp(-16.0*t)) / pcmSampleRate
		beam := (fmTone(pBeam, 2.0, 2.5*math.Exp(-5.0*t)+0.8) + 0.5*oscSaw(pBeam*0.5)) * math.Exp(-6.5*t)
		sub := math.Sin(2.0*math.Pi*pSub) * math.Exp(-8.5*t) * 0.65
		out[i] = math.Tanh((beam*0.90 + sub + sizzle) * 1.50)
	}
	return finalizeSample(out, 8, 192, 0.95)
}

// Slot 11: EXPLOSION_SM — tight fiery enemy/asteroid shatter (17 pages = 4,320 samples = 0.270s).
func synthExplosionSm() []float64 {
	n := pageSamples(17)
	out := make([]float64, n)
	rng := xorshift32{state: 0xE8910511}
	lp, mid, subP := 0.0, 0.0, 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		noise := rng.nextFloat()
		lp += (0.07 + 0.58*math.Exp(-10.0*t)) * (noise - lp)
		mid += 0.25 * (noise - mid)
		shatter := (noise - mid) * math.Exp(-20.0*t) * 0.70
		subP += (42.0 + 135.0*math.Exp(-17.0*t)) / pcmSampleRate
		sub := math.Sin(2.0*math.Pi*subP) * math.Exp(-8.5*t)
		env := math.Exp(-6.8 * t)
		out[i] = math.Tanh((lp*1.55 + sub*0.95 + shatter) * env * 1.55)
	}
	return finalizeSample(out, 8, 192, 0.95)
}

// Slot 12: EXPLOSION_LG — deep booming station / boss / wreckage blast (25 pages = 6,368 samples = 0.398s).
func synthExplosionLg() []float64 {
	n := pageSamples(25)
	out := make([]float64, n)
	rng := xorshift32{state: 0xE8910512}
	lp, mid, subP, subP2 := 0.0, 0.0, 0.0, 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		noise := rng.nextFloat()
		lp += (0.04 + 0.56*math.Exp(-5.5*t)) * (noise - lp)
		mid += 0.20 * (noise - mid)
		// Secondary blast wave at 95ms for massive multi-stage detonation feel.
		secWave := 1.0 + 0.45*math.Exp(-35.0*math.Abs(t-0.095))
		crackle := (noise - mid) * math.Exp(-14.0*t) * secWave * 0.58
		subP += (30.0 + 115.0*math.Exp(-10.0*t)) / pcmSampleRate
		subP2 += (52.0 + 90.0*math.Exp(-8.0*t)) / pcmSampleRate
		sub := (math.Sin(2.0*math.Pi*subP) + 0.5*math.Sin(2.0*math.Pi*subP2)) * math.Exp(-4.6*t)
		env := math.Exp(-3.8*t) * secWave
		out[i] = math.Tanh((lp*1.65 + sub*1.05 + crackle) * env * 1.60)
	}
	return finalizeSample(out, 10, 256, 0.96)
}

// Slot 13: WEAPON_BOMB — colossal weapon/drone sacrifice EMP shockwave (27 pages = 6,880 samples = 0.430s).
func synthWeaponBomb() []float64 {
	n := pageSamples(27)
	out := make([]float64, n)
	rng := xorshift32{state: 0xB0AB5013}
	lp, hp, subP, empP, highP := 0.0, 0.0, 0.0, 0.0, 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		noise := rng.nextFloat()
		lp += (0.04 + 0.62*math.Exp(-4.8*t)) * (noise - lp)
		hp += 0.34 * (noise - hp)
		subP += (28.0 + 175.0*math.Exp(-8.5*t)) / pcmSampleRate
		empP += (55.0 + 1800.0*math.Exp(-8.0*t)) / pcmSampleRate
		highP += (320.0 + 2200.0*math.Exp(-12.0*t)) / pcmSampleRate
		sub := math.Sin(2.0*math.Pi*subP) * math.Exp(-3.6*t)
		emp := (oscSaw(empP)*0.55 + fmTone(highP, 2.5, 2.2*math.Exp(-6.0*t))) * math.Exp(-6.2*t)
		spark := (noise - hp) * math.Exp(-16.0*t) * 0.50
		env := math.Exp(-3.2 * t)
		out[i] = math.Tanh((lp*1.55 + sub*1.15 + emp*0.75 + spark) * env * 1.65)
	}
	return finalizeSample(out, 10, 256, 0.96)
}

// Slot 14: THUNDER — crackling stereo Singularity lightning clap (22 pages = 5,600 samples = 0.350s).
func synthThunder() []float64 {
	n := pageSamples(22)
	out := make([]float64, n)
	rng := xorshift32{state: 0x740AD314}
	lp, hp := 0.0, 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		noise := rng.nextFloat()
		// Jagged double-bolt electric whip crack in first 85ms.
		hp += 0.36 * (noise - hp)
		bolt := math.Exp(-28.0*t) + 0.65*math.Exp(-42.0*math.Abs(t-0.045))
		crack := (noise - hp) * bolt * (1.0 + 0.55*math.Sin(2.0*math.Pi*72.0*t))
		// Deep rolling thunderclap body.
		lp += (0.045 + 0.16*math.Exp(-5.0*t)) * (noise - lp)
		rumble := lp * (1.0 + 0.40*math.Sin(2.0*math.Pi*16.0*t)) * math.Exp(-4.0*t)
		out[i] = math.Tanh((crack*1.50 + rumble*1.90) * 1.55)
	}
	return finalizeSample(out, 6, 224, 0.96)
}

// Slot 15: BOSS_ROAR — menacing metallic Dreadnought warning siren/roar (23 pages = 5,856 samples = 0.366s).
func synthBossRoar() []float64 {
	n := pageSamples(23)
	out := make([]float64, n)
	rng := xorshift32{state: 0xB055F015}
	lp, p1, p2, pSiren := 0.0, 0.0, 0.0, 0.0
	for i := 0; i < n; i++ {
		t := float64(i) / pcmSampleRate
		freq := 54.0 + 118.0*math.Exp(-4.2*t) + 16.0*math.Sin(2.0*math.Pi*22.0*t)
		p1 += freq / pcmSampleRate
		p2 += (freq * 1.414) / pcmSampleRate // dissonant tritone metallic harmonic
		sirenFreq := 310.0 + 190.0*math.Sin(2.0*math.Pi*7.5*t)
		pSiren += sirenFreq / pcmSampleRate
		lp += 0.14 * (rng.nextFloat() - lp)
		growl := fmTone(p1, 2.5, 3.2*math.Exp(-2.4*t)+0.9)
		metal := oscSaw(p2) * math.Sin(2.0*math.Pi*p1*3.0)
		siren := fmTone(pSiren, 1.5, 1.4) * 0.42
		env := math.Exp(-3.4 * t)
		out[i] = math.Tanh((growl*0.90 + metal*0.55 + siren + lp*0.65) * env * 1.60)
	}
	return finalizeSample(out, 16, 224, 0.96)
}
