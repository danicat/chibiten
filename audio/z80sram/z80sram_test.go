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

//go:build !chibiten_md && !chibiten_z80

package z80sram_test

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/audio/z80sram"
	hwz80 "github.com/danicat/chibiten/hw/z80"
	archz80 "github.com/danicat/chibiten/internal/arch/z80"
	"github.com/danicat/chibiten/internal/ir"
)

func buildTestBank(t *testing.T) []byte {
	t.Helper()
	b := z80sram.NewBankBuilder()
	lead := b.AddPatch(z80sram.PresetLeadGuitar())
	bass := b.AddPatch(z80sram.PresetSlapBass())
	brass := b.AddPatch(z80sram.PresetBrassStab())
	kick := b.AddPatch(z80sram.PresetFMKick())
	snare := b.AddPatch(z80sram.PresetFMSnare())

	b.AddPattern("bass_riff", z80sram.NewTrack().MML("o2 l4 e e g a b a g f#"))
	b.AddPattern("lead_hook", z80sram.NewTrack().MML("o4 l4 e g b > c < b a g f#"))

	// Song 0: 10-ch synth-metal Stage 1 theme (FM1-6 + PSG0-3).
	var tracks [10]*z80sram.TrackBuilder
	tracks[0] = z80sram.NewTrack().Patch(lead).Vol(4).Pan(0xC0).LoopMark().Call("lead_hook").Loop()
	tracks[1] = z80sram.NewTrack().Patch(bass).Vol(6).Pan(0xC0).LoopMark().Call("bass_riff").Loop()
	tracks[2] = z80sram.NewTrack().Patch(brass).Vol(10).Pan(0x80).LoopMark().MML("o3 l8 e r g r a r b r").Loop()
	tracks[3] = z80sram.NewTrack().Patch(brass).Vol(10).Pan(0x40).Detune(3).LoopMark().MML("o3 l8 b r > d r e r f# r").Loop()
	tracks[4] = z80sram.NewTrack().Patch(kick).Vol(2).Sweep(-18).LoopMark().MML("o2 l4 c r c r").Loop()
	tracks[5] = z80sram.NewTrack().Patch(snare).Vol(4).LoopMark().MML("o3 l4 r c r c").Loop()
	tracks[6] = z80sram.NewTrack().Vol(3).PSGEnv(2).LoopMark().MML("o4 l2 e g b e g b").Loop()
	tracks[7] = z80sram.NewTrack().Vol(5).PSGEnv(2).LoopMark().MML("o3 l4 e g b > e").Loop()
	tracks[8] = z80sram.NewTrack().Vol(6).PSGEnv(3).LoopMark().MML("o5 l2 e r b r").Loop()
	tracks[9] = z80sram.NewTrack().Vol(4).PSGEnv(1).LoopMark().Noise(4, 2).Rest(2).Noise(5, 2).Rest(2).Loop()

	b.AddSong(z80sram.SongSpec{
		TimerB:  z80sram.DefaultTimerBReload,
		TickDiv: 1,
		Tracks:  tracks,
	})

	// SFX 0: Laser shot (PSG Tone 2 sweep).
	b.AddSFX(z80sram.SFXSpec{
		Priority: 5,
		PSG:      z80sram.NewTrack().Vol(0).PSGEnv(2).Sweep(12).NoteName("E5", 8).End(),
	})

	// SFX 1: Explosion (FM6 + PSG Noise).
	b.AddSFX(z80sram.SFXSpec{
		Priority: 10,
		FM:       z80sram.NewTrack().Patch(snare).Vol(0).Sweep(-24).NoteName("C2", 10).End(),
		PSG:      z80sram.NewTrack().Vol(0).PSGEnv(2).Noise(6, 12).End(),
		PSGNoise: true,
	})

	raw, err := b.Build()
	if err != nil {
		t.Fatalf("BankBuilder.Build failed: %v", err)
	}
	return raw
}

func TestZ80SRAMCompileSizeAndHardwareSim(t *testing.T) {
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
	pkgs, err := packages.Load(cfg, "./audio/z80sram/cmd/z80sramdrv")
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
		t.Fatalf("ir.LowerPackages: %v", err)
	}
	if err := ir.OptimizeProgram(prog); err != nil {
		t.Fatalf("ir.OptimizeProgram: %v", err)
	}
	cu, err := archz80.CompileUnit(prog.Units[0])
	if err != nil {
		t.Fatalf("z80.CompileUnit: %v", err)
	}
	if _, hasMul16 := cu.Symbols["__z80_mul16"]; hasMul16 {
		t.Fatalf("audio/z80sram unexpectedly emitted __z80_mul16; all indexing/math must avoid mul16")
	}
	img, err := archz80.Link(cu)
	if err != nil {
		t.Fatalf("z80.Link: %v", err)
	}

	freeForSongs := int(z80sram.MaxBankSize)
	t.Logf("audio/z80sram Z80 linked image: %d B (code=%d rodata=%d data=%d bss=%d stack=%d bssEnd=0x%04X BankBase=0x%04X freeSongSRAM=%d B)",
		len(img.Binary), len(cu.Code), len(cu.Rodata), len(cu.Data), cu.BSSSize, cu.StackBytes,
		img.BSSEnd, z80sram.BankBase, freeForSongs)

	if img.BSSEnd > z80sram.BankBase {
		type symOff struct {
			name string
			off  uint32
		}
		var syms []symOff
		for name, def := range cu.Symbols {
			if def.Section == archz80.SecCode && !strings.HasPrefix(name, ".L_") {
				syms = append(syms, symOff{name, uint32(def.Offset)})
			}
		}
		for i := 0; i < len(syms); i++ {
			for j := i + 1; j < len(syms); j++ {
				if syms[j].off < syms[i].off {
					syms[i], syms[j] = syms[j], syms[i]
				}
			}
		}
		for i, s := range syms {
			end := uint32(len(cu.Code))
			if i+1 < len(syms) {
				end = syms[i+1].off
			}
			t.Logf("  code %-40s %4d B", s.name, end-s.off)
		}
		t.Fatalf("Z80 driver bssEnd 0x%04X overlaps BankBase 0x%04X (need to shrink driver or raise BankBase)", img.BSSEnd, z80sram.BankBase)
	}
	if freeForSongs < 4608 {
		t.Fatalf("free song SRAM %d B < 4608 B (4.5 KB minimum)", freeForSongs)
	}

	// Load compiled Z80 binary + compiled song bank directly into Z80 private SRAM and simulate!
	bank := buildTestBank(t)
	t.Logf("10-ch test bank size: %d / %d B", len(bank), z80sram.MaxBankSize)

	sim := archz80.NewSim(img.Binary, nil)
	copy(sim.RAM[z80sram.BankBase:], bank)

	// Helper to push a mailbox command into Z80 RAM ($1F00..$1F1F).
	pushCmd := func(cmd, arg uint8) {
		head := sim.RAM[0x1F00+uint16(z80sram.MBHead)] & 7
		slot := 0x1F00 + uint16(z80sram.MBQueueBase) + uint16(head<<1)
		sim.RAM[slot+0] = cmd
		sim.RAM[slot+1] = arg
		sim.RAM[0x1F00+uint16(z80sram.MBHead)] = (head + 1) & 7
	}

	// Run boot silence + CmdInit + CmdPlaySong(0).
	pushCmd(z80sram.CmdInit, 0)
	pushCmd(z80sram.CmdPlaySong, 0)
	for i := 0; i < 40000; i++ {
		if _, err := sim.Step(); err != nil {
			t.Fatalf("Z80 sim trap during init/play at PC=0x%04X: %v", sim.PC, err)
		}
		if sim.RAM[0x1F00+uint16(z80sram.MBTail)] == sim.RAM[0x1F00+uint16(z80sram.MBHead)] &&
			(sim.RAM[0x1F00+uint16(z80sram.MBStatus)]&z80sram.StatusSongPlaying) != 0 {
			break
		}
	}
	st := sim.RAM[0x1F00+uint16(z80sram.MBStatus)]
	if (st & (z80sram.StatusReady | z80sram.StatusSongPlaying)) != (z80sram.StatusReady | z80sram.StatusSongPlaying) {
		t.Fatalf("MBStatus after PlaySong = 0x%02X, want Ready|SongPlaying", st)
	}

	// Advance 12 Timer B ticks and trigger SFX 1 mid-song.
	for tick := 0; tick < 12; tick++ {
		if tick == 4 {
			pushCmd(z80sram.CmdPlaySFX, 1)
		}
		sim.YMStatus = 0x02 // Timer B overflow
		cleared := false
		for step := 0; step < 60000; step++ {
			if _, err := sim.Step(); err != nil {
				t.Fatalf("Z80 sim trap on tick %d at PC=0x%04X: %v", tick, sim.PC, err)
			}
			if (sim.YMStatus & 0x02) == 0 {
				cleared = true
				break
			}
		}
		if !cleared {
			t.Fatalf("Z80 did not clear Timer B flag on tick %d", tick)
		}
	}

	// Verify ZERO 68K bank window usage!
	if sim.BankReg != 0 {
		t.Fatalf("Z80 driver touched 68K bank register ($6000): BankReg=%d", sim.BankReg)
	}

	// Verify YM2612 FM key-ons and PSG writes actually fired.
	fmKeyOns := 0
	for _, w := range sim.YMWrites {
		if w.Part == 0 && w.Reg == 0x28 && (w.Val&0xF0) == 0xF0 {
			fmKeyOns++
		}
	}
	if fmKeyOns < 6 {
		t.Fatalf("expected >= 6 FM key-on writes from 6-ch FM song, got %d (total YM writes=%d)", fmKeyOns, len(sim.YMWrites))
	}
	if len(sim.PSGWrites) < 10 {
		t.Fatalf("expected >= 10 PSG writes from 4-ch PSG song+SFX, got %d", len(sim.PSGWrites))
	}
	t.Logf("Z80 hardware sim verified: %d YM2612 writes (%d FM key-ons), %d PSG writes, 0 68K bank accesses",
		len(sim.YMWrites), fmKeyOns, len(sim.PSGWrites))
}

func TestDesktopParityPlaybackAndLoadBank(t *testing.T) {
	bank := buildTestBank(t)
	var ymCount atomic.Int64
	var psgCount atomic.Int64
	var keyOnCount atomic.Int64

	hwz80.SetDesktopWriteObserver(
		func(part, reg, val uint8) {
			ymCount.Add(1)
			if part == 0 && reg == 0x28 && (val&0xF0) == 0xF0 {
				keyOnCount.Add(1)
			}
		},
		func(val uint8) {
			psgCount.Add(1)
		},
	)
	t.Cleanup(func() {
		z80sram.Stop()
		hwz80.SetDesktopWriteObserver(nil, nil)
	})

	z80sram.Start(string(bank))
	z80sram.PlaySong(0)
	if !z80sram.PlayingSong() {
		t.Fatal("PlayingSong() = false after PlaySong(0)")
	}

	// Drive 10 NTSC frames of desktop YM2612 Timer B ticks.
	for f := 0; f < 10; f++ {
		if f == 3 {
			z80sram.PlaySFX(0)
		}
		hwz80.AdvanceDesktopTimers(func() {
			// Wake desktop worker on each Timer B tick by nudging mailbox status read/tick.
			// hw/z80 desktop worker runs automatically via stepDesktopFrame/Pulse when triggered.
		})
	}
	// Pulse desktop worker via PutByte doorbell-less or StopSong/LoadBank checks.
	z80sram.PlaySFX(1)
	z80sram.StopSong()
	if z80sram.PlayingSong() {
		t.Fatal("PlayingSong() = true after StopSong()")
	}

	// Swap bank via LoadBank and restart song.
	z80sram.LoadBank(string(bank))
	z80sram.PlaySong(0)
	if !z80sram.PlayingSong() {
		t.Fatal("PlayingSong() = false after LoadBank + PlaySong(0)")
	}
	if ymCount.Load() == 0 || psgCount.Load() == 0 {
		t.Fatalf("expected desktop YM/PSG writes, got ym=%d psg=%d", ymCount.Load(), psgCount.Load())
	}
	t.Logf("Desktop parity verified: ymWrites=%d keyOns=%d psgWrites=%d", ymCount.Load(), keyOnCount.Load(), psgCount.Load())
}

func TestBankBuilderFailFastErrors(t *testing.T) {
	// Unresolved pattern call.
	b := z80sram.NewBankBuilder()
	var tracks [10]*z80sram.TrackBuilder
	tracks[0] = z80sram.NewTrack().Call("missing_pat").End()
	b.AddSong(z80sram.SongSpec{Tracks: tracks})
	if _, err := b.Build(); err == nil || !strings.Contains(err.Error(), "unresolved pattern") {
		t.Fatalf("expected unresolved pattern error, got %v", err)
	}

	// Nested pattern call (1-level stack limit).
	b2 := z80sram.NewBankBuilder()
	b2.AddPattern("a", z80sram.NewTrack().Call("b"))
	if _, err := b2.Build(); err == nil || !strings.Contains(err.Error(), "nested Call") {
		t.Fatalf("expected nested Call error, got %v", err)
	}

	// Oversized bank fails fast.
	b3 := z80sram.NewBankBuilder()
	big := z80sram.NewTrack()
	for i := 0; i < int(z80sram.MaxBankSize)+64; i++ {
		big.Note(48)
	}
	var bigTracks [10]*z80sram.TrackBuilder
	bigTracks[0] = big
	b3.AddSong(z80sram.SongSpec{Tracks: bigTracks})
	if _, err := b3.Build(); err == nil || !strings.Contains(err.Error(), "exceeds Z80 SRAM budget") {
		t.Fatalf("expected budget overflow error, got %v", err)
	}

	// Invalid bank header panics fail-fast in Start.
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected Start with bad bank to panic")
			}
		}()
		z80sram.Start("BAD!")
	}()
}

func TestTrackBuilderResetsStickyOnLoopMarkAndCall(t *testing.T) {
	b := z80sram.NewBankBuilder()
	b.AddPattern("pat8", z80sram.NewTrack().Note(55, 8))

	var tracks [10]*z80sram.TrackBuilder
	// Track 0: sets Dur(4), marks loop, emits Note(50, 4) then Note(52, 8) and loops.
	// The loop target must explicitly emit Dur(4) so looping back from Dur(8) restores 4 ticks.
	tracks[0] = z80sram.NewTrack().Dur(4).Note(48).LoopMark().Note(50, 4).Note(52, 8).Loop()
	// Track 1: sets Dur(4), calls pat8 (which mutates sticky to 8), then emits Note(50, 4).
	// The bytecode after OpCall must explicitly re-emit Dur(4).
	tracks[1] = z80sram.NewTrack().Dur(4).Note(48).Call("pat8").Note(50, 4).End()
	// Track 2: MML immediately after LoopMark without explicit l<ticks> uses default 6 ticks cleanly.
	tracks[2] = z80sram.NewTrack().LoopMark().MML("o4 c d e").Loop()

	b.AddSong(z80sram.SongSpec{Tracks: tracks})
	raw, err := b.Build()
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}

	songDirOff := binary.LittleEndian.Uint16(raw[10:12])
	songHdrOff := binary.LittleEndian.Uint16(raw[songDirOff : songDirOff+2])
	tr0Off := binary.LittleEndian.Uint16(raw[songHdrOff+2 : songHdrOff+4])
	tr1Off := binary.LittleEndian.Uint16(raw[songHdrOff+4 : songHdrOff+6])

	// Track 0 layout: [OpDur(4), Note(48), <LoopMark>: OpDur(4), Note(50), OpDur(8), Note(52), OpJump, lo, hi]
	wantDur4 := z80sram.OpDurShortBase + (4 - 1)
	if got := raw[tr0Off+2]; got != wantDur4 {
		t.Fatalf("Track 0 byte at LoopMark = 0x%02X, want OpDur(4) (0x%02X)", got, wantDur4)
	}

	// Track 1 layout: [OpDur(4), Note(48), OpCall, lo, hi, OpDur(4), Note(50), OpEndTrack]
	if raw[tr1Off+2] != z80sram.OpCall {
		t.Fatalf("Track 1 byte 2 = 0x%02X, want OpCall (0x%02X)", raw[tr1Off+2], z80sram.OpCall)
	}
	if got := raw[tr1Off+5]; got != wantDur4 {
		t.Fatalf("Track 1 byte after Call = 0x%02X, want OpDur(4) (0x%02X)", got, wantDur4)
	}
}
