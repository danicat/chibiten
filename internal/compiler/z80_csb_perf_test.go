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

package compiler_test

import (
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync/atomic"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/audio/csb"
	hwz80 "github.com/danicat/chibiten/hw/z80"
	"github.com/danicat/chibiten/internal/arch/z80"
	"github.com/danicat/chibiten/internal/cmml"
	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/engine"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
	"github.com/danicat/chibiten/internal/ir"
)

const (
	z80CyclesPerNTSCFrame = 59659 // 3.579545 MHz / 60 Hz
	ymBusySiliconCycles   = 192   // ~32 YM2612 FM internal clocks (~90 Z80 T-states)
	csbROMTestBase        = 0x051234
	csbMaxLinkedSize      = 6500
)

func runTimerPair(t *testing.T, sim *z80.Sim) uint64 {
	t.Helper()
	t0 := sim.TStates
	sim.YMStatus = 0x03 // fire both Timer B and Timer A
	for step := 0; step < 120000; step++ {
		if _, err := sim.Step(); err != nil {
			t.Fatalf("z80 trap during timer pair at pc=0x%04X: %v", sim.PC, err)
		}
		if sim.YMStatus == 0 {
			return sim.TStates - t0
		}
	}
	t.Fatalf("z80 did not clear Timer A/B flags (ymStatus=0x%02X)", sim.YMStatus)
	return 0
}

func compileCSBForPerf(t *testing.T) (*z80.LinkedImage, *z80.CompiledUnit, []byte) {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))

	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedDeps |
			packages.NeedImports | packages.NeedModule,
		Dir:        repoRoot,
		BuildFlags: []string{"-tags=chibiten_md,chibiten_z80"},
	}
	pkgs, err := packages.Load(cfg, "./audio/csb/cmd/csbz80")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pkgs {
		if len(p.Errors) > 0 {
			t.Fatalf("load %s: %v", p.PkgPath, p.Errors[0])
		}
	}
	prog, err := ir.LowerPackages(ir.LowerConfig{Target: "z80", Dir: repoRoot}, pkgs)
	if err != nil {
		t.Fatal(err)
	}
	if err := ir.OptimizeProgram(prog); err != nil {
		t.Fatal(err)
	}
	cu, err := z80.CompileUnit(prog.Units[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, hasMul16 := cu.Symbols["__z80_mul16"]; hasMul16 {
		t.Fatalf("audio/csb unexpectedly emitted __z80_mul16; all strides/math must decompose without mul16")
	}
	img, err := z80.Link(cu)
	if err != nil {
		logTopZ80CodeSymbols(t, cu)
		t.Fatalf("z80.Link(audio/csb) failed: %v", err)
	}
	t.Logf("audio/csb Z80 linked image: %d / %d B (code=%d rodata=%d data=%d bss=%d stack=%d headroom=%d B)",
		len(img.Binary), z80.InitialSP, len(cu.Code), len(cu.Rodata), len(cu.Data), cu.BSSSize, cu.StackBytes,
		int(z80.InitialSP)-len(img.Binary)-int(cu.StackBytes))

	cmmlPath := filepath.Join(repoRoot, "examples", "music", "stage1_rooftop.cmml")
	compiled, err := cmml.CompileFile(cmmlPath)
	if err != nil {
		t.Fatalf("cmml.CompileFile(%s): %v", cmmlPath, err)
	}
	return img, cu, compiled.Raw
}

func logTopZ80CodeSymbols(t *testing.T, cu *z80.CompiledUnit) {
	t.Helper()
	type symOff struct {
		name string
		off  uint32
	}
	var syms []symOff
	for name, def := range cu.Symbols {
		if def.Section == z80.SecCode && len(name) > 0 && name[0] != '.' {
			syms = append(syms, symOff{name, uint32(def.Offset)})
		}
	}
	sort.Slice(syms, func(i, j int) bool { return syms[i].off < syms[j].off })
	type fnSize struct {
		name string
		size uint32
	}
	var sizes []fnSize
	for i, s := range syms {
		end := uint32(len(cu.Code))
		if i+1 < len(syms) {
			end = syms[i+1].off
		}
		sizes = append(sizes, fnSize{s.name, end - s.off})
	}
	sort.Slice(sizes, func(i, j int) bool { return sizes[i].size > sizes[j].size })
	for i := 0; i < len(sizes) && i < 20; i++ {
		t.Logf("  func: %-45s %4d B", sizes[i].name, sizes[i].size)
	}
}

func newCSBPerfSim(img *z80.LinkedImage, soundBank []byte, enableTimers bool) *z80.Sim {
	rom68k := make([]byte, csbROMTestBase+len(soundBank))
	copy(rom68k[csbROMTestBase:], soundBank)
	sim := z80.NewSim(img.Binary, rom68k)
	sim.EnableYMTimers = enableTimers
	sim.YMBusyYMCycles = ymBusySiliconCycles
	sim.RAM[0x1F00+int(csb.MBBaseLo)] = byte(csbROMTestBase & 0xFF)
	sim.RAM[0x1F00+int(csb.MBBaseMid)] = byte((csbROMTestBase >> 8) & 0xFF)
	sim.RAM[0x1F00+int(csb.MBBaseHi)] = byte((csbROMTestBase >> 16) & 0xFF)
	return sim
}

func pushCSBCmd(sim *z80.Sim, cmd, arg0, arg1, arg2 byte) {
	head := sim.RAM[0x1F00+int(csb.MBHead)] & 7
	slot := 0x1F00 + int(csb.MBQueueBase) + int(head<<2)
	sim.RAM[slot+0] = cmd
	sim.RAM[slot+1] = arg0
	sim.RAM[slot+2] = arg1
	sim.RAM[slot+3] = arg2
	sim.RAM[0x1F00+int(csb.MBHead)] = (head + 1) & 7
}

func drainCSBQueue(t *testing.T, sim *z80.Sim) {
	t.Helper()
	want := sim.RAM[0x1F00+int(csb.MBHead)] & 7
	for i := 0; i < 400000; i++ {
		if _, err := sim.Step(); err != nil {
			t.Fatalf("z80 trap draining ring queue at pc=0x%04X: %v", sim.PC, err)
		}
		if (sim.RAM[0x1F00+int(csb.MBTail)] & 7) == want {
			// Run a few more instructions so execCommand finishes publishing MBStatus.
			for j := 0; j < 2000; j++ {
				if _, err := sim.Step(); err != nil {
					t.Fatalf("z80 trap post-drain at pc=0x%04X: %v", sim.PC, err)
				}
			}
			return
		}
	}
	t.Fatalf("z80 timeout draining ring queue (head=%d tail=%d)", want, sim.RAM[0x1F00+int(csb.MBTail)]&7)
}

func sendCSBCmd(t *testing.T, sim *z80.Sim, cmd, arg0 byte) {
	t.Helper()
	pushCSBCmd(sim, cmd, arg0, 0, 0)
	drainCSBQueue(t, sim)
}

func TestZ80CSBPerfBudgetAndTimerCadence(t *testing.T) {
	img, cu, soundBank := compileCSBForPerf(t)

	if len(img.Binary) > csbMaxLinkedSize {
		logTopZ80CodeSymbols(t, cu)
		t.Fatalf("audio/csb linked Z80 image %d B > budget %d B", len(img.Binary), csbMaxLinkedSize)
	}

	const (
		maxAvgPairTStates = 20000
		minCadenceRatio   = 0.97
		perfSampleTicks   = 240
		cadenceFrames     = 180
	)

	// 1. Exact per-pair (tickTimerB + tickTimerA) T-state budget measurement on stage1_rooftop.cmml.
	sim := newCSBPerfSim(img, soundBank, false)
	sendCSBCmd(t, sim, csb.CmdInit, 0)
	if (sim.RAM[0x1F00+int(csb.MBStatus)] & csb.StatusReady) == 0 {
		t.Fatalf("expected StatusReady after CmdInit, got status=0x%02X", sim.RAM[0x1F00+int(csb.MBStatus)])
	}
	sendCSBCmd(t, sim, csb.CmdPlayBGM, 0)
	if (sim.RAM[0x1F00+int(csb.MBStatus)] & csb.StatusBGMPlaying) == 0 {
		t.Fatalf("expected StatusBGMPlaying after CmdPlayBGM, got status=0x%02X", sim.RAM[0x1F00+int(csb.MBStatus)])
	}

	samples := make([]uint64, perfSampleTicks)
	var total, maxT uint64
	for i := 0; i < perfSampleTicks; i++ {
		dt := runTimerPair(t, sim)
		samples[i] = dt
		total += dt
		if dt > maxT {
			maxT = dt
		}
	}
	avgT := total / uint64(perfSampleTicks)
	sorted := append([]uint64(nil), samples...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	p95T := sorted[(perfSampleTicks*95)/100]
	medT := sorted[perfSampleTicks/2]

	t.Logf("stage1_rooftop pair T-states (%d ticks): avg=%d (%.1f%% frame) median=%d p95=%d max=%d",
		perfSampleTicks, avgT, 100*float64(avgT)/z80CyclesPerNTSCFrame, medT, p95T, maxT)
	if avgT > maxAvgPairTStates {
		t.Errorf("avg (tickTimerB+tickTimerA) = %d T-states > budget %d T-states", avgT, maxAvgPairTStates)
	}

	// 2. Real-time hardware YM2612 Timer A/B cadence over 3.0 NTSC seconds.
	rtSim := newCSBPerfSim(img, soundBank, true)
	sendCSBCmd(t, rtSim, csb.CmdInit, 0)
	sendCSBCmd(t, rtSim, csb.CmdPlayBGM, 0)

	rtSim.TimerAOverflows = 0
	rtSim.TimerBOverflows = 0
	rtSim.TimerAClears = 0
	rtSim.TimerBClears = 0
	startT := rtSim.TStates
	targetT := startT + uint64(cadenceFrames)*z80CyclesPerNTSCFrame
	for rtSim.TStates < targetT {
		if _, err := rtSim.Step(); err != nil {
			t.Fatalf("real-time z80 trap at pc=0x%04X: %v", rtSim.PC, err)
		}
	}
	if rtSim.TimerAOverflows < 140 || rtSim.TimerBOverflows < 120 {
		t.Fatalf("too few timer overflows: TimerA=%d TimerB=%d", rtSim.TimerAOverflows, rtSim.TimerBOverflows)
	}
	cadenceA := float64(rtSim.TimerAClears) / float64(rtSim.TimerAOverflows)
	cadenceB := float64(rtSim.TimerBClears) / float64(rtSim.TimerBOverflows)
	t.Logf("stage1_rooftop real-time cadence (%d frames): TimerA=%d/%d (%.1f%%) TimerB=%d/%d (%.1f%%)",
		cadenceFrames,
		rtSim.TimerAClears, rtSim.TimerAOverflows, cadenceA*100,
		rtSim.TimerBClears, rtSim.TimerBOverflows, cadenceB*100)

	if cadenceA < minCadenceRatio {
		t.Errorf("Timer A cadence %.2f%% < %.0f%%", cadenceA*100, minCadenceRatio*100)
	}
	if cadenceB < minCadenceRatio {
		t.Errorf("Timer B cadence %.2f%% < %.0f%%", cadenceB*100, minCadenceRatio*100)
	}
}

func TestZ80CSBRingQueueCh3RecoveryAndStopPreservesSFX(t *testing.T) {
	img, _, rooftopBank := compileCSBForPerf(t)

	// 1. 6-command lock-free ring queue burst without waiting between writes.
	sim := newCSBPerfSim(img, rooftopBank, false)
	pushCSBCmd(sim, csb.CmdInit, 0, 0, 0)
	pushCSBCmd(sim, csb.CmdPlayBGM, 0, 0, 0)
	pushCSBCmd(sim, csb.CmdSetBGMVolume, 12, 0, 0)
	pushCSBCmd(sim, csb.CmdPauseBGM, 0, 0, 0)
	pushCSBCmd(sim, csb.CmdResumeBGM, 0, 0, 0)
	pushCSBCmd(sim, csb.CmdPlaySFX, 0, 0, 0) // slash SFX (FM + PSG)
	if gotHead := sim.RAM[0x1F00+int(csb.MBHead)] & 7; gotHead != 6 {
		t.Fatalf("expected MBHead=6 after 6-cmd burst, got %d", gotHead)
	}
	drainCSBQueue(t, sim)

	st := sim.RAM[0x1F00+int(csb.MBStatus)]
	if (st & (csb.StatusReady | csb.StatusBGMPlaying)) != (csb.StatusReady | csb.StatusBGMPlaying) {
		t.Fatalf("after 6-cmd burst expected Ready|BGMPlaying, got 0x%02X", st)
	}
	if (st & csb.StatusPaused) != 0 {
		t.Fatalf("after Pause+Resume burst expected unpaused, got status 0x%02X", st)
	}

	// 2. Build a targeted bank with FM Ch3 BGM + OpCh3SweepSFX + OpPSGSweepSFX to verify:
	//    (a) FM Ch3 Special Mode clears after FM SFX and FM Ch3 BGM recovers cleanly.
	//    (b) CmdStopBGM preserves both active FM Ch3 SFX and active PSG Ch2+Noise SFX.
	spec, _ := csb.LookupFMPreset("ym2612_organ")
	metalSpec, _ := csb.LookupFMPreset("ym2612_metal")
	bank := &csb.Bank{
		FMPatches: []csb.FMPatch{
			csb.PackFMPatch("organ", spec.Alg, spec.FB, 0xC0, 0, 0, spec.Ops, 0xFF),
			csb.PackFMPatch("metal", metalSpec.Alg, metalSpec.FB, 0xC0, 0, 0, metalSpec.Ops, 0xFF),
		},
		Songs: []csb.Song{
			{
				Name:         "ch3_test",
				ClockMode:    csb.ClockTimerB,
				TimerB:       200,
				TickDiv:      1,
				BPM:          140,
				TicksPerBeat: 24,
				BeatsPerBar:  4,
				Tracks: [csb.ChannelCount][]byte{
					0: {csb.OpSetPatch, 0, csb.OpSetVol, 118, csb.OpDurMin + 3, 36, 43, csb.OpLoop, 0xFB, 0xFF},
					2: {csb.OpSetPatch, 0, csb.OpSetVol, 118, csb.OpDurMin + 3, 48, 55, csb.OpLoop, 0xFB, 0xFF},
				},
			},
		},
		SFX: []csb.SFX{
			{
				Name:     "ch3_sweep",
				Priority: 20,
				Lanes: []csb.SFXLane{
					{
						Class: csb.LaneClassFMCh3,
						Data: []byte{
							csb.OpSetPatch, 1, csb.OpSetPan, 0xC0,
							csb.OpCh3SweepSFX, 20,
							0x40, 0x10, 0x80, 0x10, 0xC0, 0x10, 0x00, 0x11,
							0xF0, 0xF0, 0xF0, 0xF0,
							csb.OpEnd,
						},
					},
				},
			},
			{
				Name:     "psg_sweep",
				Priority: 20,
				Lanes: []csb.SFXLane{
					{
						Class: csb.LaneClassPSGNoise,
						Data: []byte{
							csb.OpPSGSweepSFX, 18, 0x07,
							0x50, 0x01, 0x04, 0x00,
							0x20, 0x20, 0x04, 0x04,
							csb.OpEnd,
						},
					},
				},
			},
		},
	}
	rawBank, err := bank.Encode()
	if err != nil {
		t.Fatalf("bank.Encode: %v", err)
	}

	sfxSim := newCSBPerfSim(img, rawBank, false)
	sendCSBCmd(t, sfxSim, csb.CmdInit, 0)
	sendCSBCmd(t, sfxSim, csb.CmdPlayBGM, 0)
	for i := 0; i < 10; i++ {
		runTimerPair(t, sfxSim)
	}

	beforeSFX := len(sfxSim.YMWrites)
	sendCSBCmd(t, sfxSim, csb.CmdPlaySFX, 0) // FM Ch3 sweep SFX
	sawCh3On := false
	for _, w := range sfxSim.YMWrites[beforeSFX:] {
		if w.Part == 0 && w.Reg == 0x27 && (w.Val&0x40) != 0 {
			sawCh3On = true
		}
	}
	if !sawCh3On {
		t.Fatal("expected OpCh3SweepSFX to enable YM2612 Ch3 Special Mode (0x27 bit 6)")
	}

	ch3ClearedAt := -1
	for tick := 0; tick < 60; tick++ {
		wStart := len(sfxSim.YMWrites)
		runTimerPair(t, sfxSim)
		for _, w := range sfxSim.YMWrites[wStart:] {
			if w.Part == 0 && w.Reg == 0x27 && (w.Val&0x40) == 0 {
				ch3ClearedAt = tick
				break
			}
		}
		if ch3ClearedAt >= 0 {
			break
		}
	}
	if ch3ClearedAt < 0 {
		t.Fatal("FM Ch3 Special Mode never cleared after OpCh3SweepSFX completed")
	}

	afterRec := len(sfxSim.YMWrites)
	for tick := 0; tick < 30; tick++ {
		runTimerPair(t, sfxSim)
	}
	ch3KeyOns := 0
	for _, w := range sfxSim.YMWrites[afterRec:] {
		if w.Part == 0 && w.Reg == 0x28 && (w.Val&0x07) == 2 && (w.Val&0xF0) != 0 {
			ch3KeyOns++
		}
	}
	if ch3KeyOns == 0 {
		t.Fatalf("FM Ch3 BGM never recovered after SFX ended (cleared at tick %d)", ch3ClearedAt)
	}

	// Verify CmdStopBGM preserves active FM Ch3 SFX AND active PSG Ch2+Noise SFX.
	sendCSBCmd(t, sfxSim, csb.CmdPlaySFX, 0)
	sendCSBCmd(t, sfxSim, csb.CmdPlaySFX, 1)
	runTimerPair(t, sfxSim)

	ymBeforeStop := len(sfxSim.YMWrites)
	psgBeforeStop := len(sfxSim.PSGWrites)
	sendCSBCmd(t, sfxSim, csb.CmdStopBGM, 0)
	for _, w := range sfxSim.YMWrites[ymBeforeStop:] {
		if w.Part == 0 && w.Reg == 0x28 && w.Val == 0x02 {
			t.Fatal("CmdStopBGM keyed off active FM Ch3 SFX")
		}
		if w.Part == 0 && w.Reg == 0x27 && (w.Val&0x40) == 0 {
			t.Fatalf("CmdStopBGM cleared Ch3 Special Mode (0x27=0x%02X) while FM SFX was active", w.Val)
		}
	}
	for _, p := range sfxSim.PSGWrites[psgBeforeStop:] {
		if p == 0xDF || p == 0xFF {
			t.Fatalf("CmdStopBGM silenced active PSG Ch2/Ch3 SFX (0x%02X)", p)
		}
	}

	ymAfterStop := len(sfxSim.YMWrites)
	psgAfterStop := len(sfxSim.PSGWrites)
	for tick := 0; tick < 30; tick++ {
		runTimerPair(t, sfxSim)
	}
	fmSFXWrites, bgmKeyOnsAfterStop, psgSFXAudible := 0, 0, 0
	for _, w := range sfxSim.YMWrites[ymAfterStop:] {
		if w.Part == 0 && (w.Reg == 0xAD || w.Reg == 0xAE || w.Reg == 0xAC || w.Reg == 0xA6) {
			fmSFXWrites++
		}
		if w.Part == 0 && w.Reg == 0x28 && (w.Val&0xF0) != 0 && (w.Val&0x07) != 2 {
			bgmKeyOnsAfterStop++
		}
	}
	for _, p := range sfxSim.PSGWrites[psgAfterStop:] {
		if ((p&0xF0) == 0xD0 || (p&0xF0) == 0xF0) && (p&0x0F) < 0x0F {
			psgSFXAudible++
		}
	}
	if fmSFXWrites < 4 || psgSFXAudible < 2 || bgmKeyOnsAfterStop != 0 {
		t.Fatalf("StopBGM SFX preservation mismatch: fmSFXWrites=%d psgSFXAudible=%d bgmKeyOnsAfterStop=%d",
			fmSFXWrites, psgSFXAudible, bgmKeyOnsAfterStop)
	}
}

func TestZ80CSBDesktopParityAndMultiCPUBuild(t *testing.T) {
	img, _, soundBank := compileCSBForPerf(t)

	// 1. Verify Desktop-vs-Z80 parity <= 5% over 120 NTSC frames on stage1_rooftop.
	const parityFrames = 120
	zSim := newCSBPerfSim(img, soundBank, true)
	sendCSBCmd(t, zSim, csb.CmdInit, 0)
	sendCSBCmd(t, zSim, csb.CmdPlayBGM, 0)
	zStartYMWrites := len(zSim.YMWrites)
	zSim.TimerBClears = 0
	endT := zSim.TStates + uint64(parityFrames)*z80CyclesPerNTSCFrame
	for zSim.TStates < endT {
		if _, err := zSim.Step(); err != nil {
			t.Fatalf("z80 trap: %v", err)
		}
	}
	zKeyOns := 0
	for _, w := range zSim.YMWrites[zStartYMWrites:] {
		if w.Part == 0 && w.Reg == 0x28 && (w.Val&0xF0) != 0 {
			zKeyOns++
		}
	}
	zTimerB := int(zSim.TimerBClears)

	engine.ResetRawAudioState()
	ym := ebitenhost.NewYM2612Synth(44100)
	psg := ebitenhost.NewPSGSynth(44100)

	var dKeyOns, dTimerB atomic.Int64
	var observing atomic.Bool
	hwz80.SetDesktopWriteObserver(func(part, reg, val uint8) {
		if !observing.Load() {
			return
		}
		if part == 0 && reg == 0x28 && (val&0xF0) != 0 {
			dKeyOns.Add(1)
		}
		if part == 0 && reg == 0x27 && (val&0x20) != 0 {
			dTimerB.Add(1)
		}
	}, nil)
	defer hwz80.SetDesktopWriteObserver(nil, nil)

	csb.Start(string(soundBank))
	defer csb.Stop()
	csb.PlayBGM(0)
	engine.SyncYM2612Desktop(ym, psg)

	csb.PlayBGM(0)
	observing.Store(true)
	for f := 0; f < parityFrames; f++ {
		engine.SyncYM2612Desktop(ym, psg)
	}
	observing.Store(false)
	csb.Stop()

	gotKeyOns := int(dKeyOns.Load())
	gotTimerB := int(dTimerB.Load())
	if zKeyOns == 0 || zTimerB == 0 {
		t.Fatalf("Z80 produced zero events (keyOns=%d timerB=%d)", zKeyOns, zTimerB)
	}
	keyDiff := math.Abs(float64(gotKeyOns-zKeyOns)) / float64(zKeyOns)
	tbDiff := math.Abs(float64(gotTimerB-zTimerB)) / float64(zTimerB)
	t.Logf("stage1_rooftop parity (%d frames): KeyOns desktop=%d z80=%d (diff=%.2f%%), TimerB desktop=%d z80=%d (diff=%.2f%%)",
		parityFrames, gotKeyOns, zKeyOns, keyDiff*100, gotTimerB, zTimerB, tbDiff*100)
	if keyDiff > 0.05 {
		t.Errorf("YM2612 Key-On parity diff %.2f%% > 5%% (desktop=%d z80=%d)", keyDiff*100, gotKeyOns, zKeyOns)
	}
	if tbDiff > 0.05 {
		t.Errorf("Timer B parity diff %.2f%% > 5%% (desktop=%d z80=%d)", tbDiff*100, gotTimerB, zTimerB)
	}

	// 2. Verify full multi-CPU Mega Drive ROM build with z80.Launch(csb.MainLoop) via csb.Start.
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))
	tmpDir := t.TempDir()
	goMod := "module csbmulticpu\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + repoRoot + "\n"
	if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import "github.com/danicat/chibiten/audio/csb"

const bank = "CSB1\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"

func main() {
	csb.Start(bank)
	csb.PlayBGM(0)
	csb.FadeBGM(2)
	csb.SetBGMVolume(10)
	csb.PlaySFX(0)
	_ = csb.PlayingBGM()
	csb.StopBGM()
	csb.Stop()
}
`
	if err := os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    tmpDir,
		Title:  "CSB Z80 TEST",
	}, ".")
	if err != nil {
		t.Fatalf("multi-CPU Mega Drive build with csb.Start failed: %v", err)
	}
	if len(res.Z80Images) != 1 {
		t.Fatalf("expected 1 embedded Z80 image, got %d", len(res.Z80Images))
	}
	if len(res.Z80Images[0].Binary) > csbMaxLinkedSize {
		t.Fatalf("embedded CSB Z80 image %d B > budget %d B", len(res.Z80Images[0].Binary), csbMaxLinkedSize)
	}
	t.Logf("multi-CPU Mega Drive build OK: ROM=%d B, embedded CSB Z80=%d B",
		len(res.ROM), len(res.Z80Images[0].Binary))
}
