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

// Package mdtest provides public Mega Drive testing, compilation, and desktop audio/Z80
// verification helpers for external Chibiten game repositories.
package mdtest

import (
	"fmt"

	"github.com/danicat/chibiten/internal/arch/m68k"
	"github.com/danicat/chibiten/internal/arch/z80"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/engine"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
	"github.com/danicat/chibiten/internal/ir"
	"github.com/danicat/chibiten/internal/rom"
)

// Standard Mega Drive VDP desktop simulator geometry and VRAM base addresses.
const (
	ScreenWidth     = ebitenhost.ScreenWidth
	ScreenHeight    = ebitenhost.ScreenHeight
	VRAMPlaneABase  = ebitenhost.VRAMPlaneABase
	VRAMPlaneBBase  = ebitenhost.VRAMPlaneBBase
	VRAMSATBase     = ebitenhost.VRAMSATBase
	MDWRAMDataStart = rom.MDWRAMDataStart
	MDROMAlign      = rom.MDROMAlign
	Z80InitialSP    = z80.InitialSP
)

// BuildResult holds the output of compiling a Chibiten package for Mega Drive.
type BuildResult struct {
	ROM           []byte
	EntryOffset   uint32
	CodeBytes     int
	RodataBytes   int
	DataBytes     int
	BSSBytes      int
	Z80ImageSizes []int
	wramSyms      map[string]uint32
	codeSyms      map[string]uint32
	fieldOffsets  map[string]uint32
}

// WRAMSymbol returns the 68000 WRAM address of a compiled global symbol.
func (r *BuildResult) WRAMSymbol(name string) (uint32, bool) {
	if r == nil || r.wramSyms == nil {
		return 0, false
	}
	addr, ok := r.wramSyms[name]
	return addr, ok
}

// CodeSymbol returns the code-section byte offset of a compiled function symbol.
func (r *BuildResult) CodeSymbol(name string) (uint32, bool) {
	if r == nil || r.codeSyms == nil {
		return 0, false
	}
	off, ok := r.codeSyms[name]
	return off, ok
}

// GlobalFieldOffset returns the byte offset of fieldName inside IR global globalName.
func (r *BuildResult) GlobalFieldOffset(globalName, fieldName string) (uint32, bool) {
	if r == nil || r.fieldOffsets == nil {
		return 0, false
	}
	off, ok := r.fieldOffsets[globalName+"."+fieldName]
	return off, ok
}

// Check runs the Chibiten Mega Drive subset checker on pattern in dir and returns estimated total WRAM bytes.
func Check(dir, pattern string) (int, error) {
	res, err := checker.LoadAndCheck(checker.Config{Dir: dir}, pattern)
	if err != nil {
		return 0, err
	}
	if len(res.Diagnostics) > 0 {
		return 0, fmt.Errorf("checker diagnostics (%d): %v", len(res.Diagnostics), res.Diagnostics[0])
	}
	return int(res.WRAMProfile.EstTotalBytes), nil
}

// BuildMegaDrive compiles pattern in dir into a Mega Drive ROM image.
func BuildMegaDrive(dir, pattern string) (*BuildResult, error) {
	res, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    dir,
	}, pattern)
	if err != nil {
		return nil, err
	}
	out := &BuildResult{
		ROM:          res.ROM,
		wramSyms:     make(map[string]uint32),
		codeSyms:     make(map[string]uint32),
		fieldOffsets: make(map[string]uint32),
	}
	for _, img := range res.Z80Images {
		out.Z80ImageSizes = append(out.Z80ImageSizes, len(img.Binary))
	}
	if res.CompiledUnit != nil {
		out.EntryOffset = res.CompiledUnit.EntryOffset
		out.CodeBytes = len(res.CompiledUnit.Code)
		out.RodataBytes = len(res.CompiledUnit.Rodata)
		out.DataBytes = len(res.CompiledUnit.Data)
		out.BSSBytes = int(res.CompiledUnit.BSSSize)
		dataLen := uint32(len(res.CompiledUnit.Data))
		if dataLen%2 != 0 {
			dataLen++
		}
		for name, sym := range res.CompiledUnit.Symbols {
			switch sym.Section {
			case m68k.SecCode:
				out.codeSyms[name] = sym.Offset
			case m68k.SecData:
				out.wramSyms[name] = rom.MDWRAMDataStart + sym.Offset
			case m68k.SecBSS:
				out.wramSyms[name] = rom.MDWRAMDataStart + dataLen + sym.Offset
			}
		}
	}
	if res.Program != nil {
		var indexFields func(prefix string, base uint32, t *ir.Type)
		indexFields = func(prefix string, base uint32, t *ir.Type) {
			if t == nil {
				return
			}
			for _, f := range t.Fields {
				if f.Name == "" || f.Name == "_" {
					continue
				}
				full := prefix + "." + f.Name
				off := base + f.Offset
				out.fieldOffsets[full] = off
				if f.Type != nil && len(f.Type.Fields) > 0 {
					indexFields(full, off, f.Type)
				}
			}
		}
		for _, u := range res.Program.Units {
			for _, gl := range u.Globals {
				indexFields(gl.Name, 0, gl.Type)
			}
		}
	}
	return out, nil
}

// BuildZ80 compiles a Z80 coprocessor package and returns its linked binary.
func BuildZ80(dir, pattern string) ([]byte, error) {
	res, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetZ80,
		Dir:    dir,
	}, pattern)
	if err != nil {
		return nil, err
	}
	if res.Z80Image == nil || len(res.Z80Image.Binary) == 0 {
		return nil, fmt.Errorf("compiler.Build(z80) returned empty Z80 image")
	}
	return res.Z80Image.Binary, nil
}

// ComputeROMChecksum computes the standard Mega Drive ROM header checksum.
func ComputeROMChecksum(romBytes []byte) uint16 {
	return rom.ComputeChecksum(romBytes)
}

// AudioRig wraps the desktop PSG, YM2612, XGMPlayer, and AudioMixer for offline audio tests.
type AudioRig struct {
	PSG   *ebitenhost.PSGSynth
	YM    *ebitenhost.YM2612Synth
	Mixer *ebitenhost.AudioMixer
	XGM   *ebitenhost.XGMPlayer
}

// ResetAudioState resets the global desktop raw audio register queues.
func ResetAudioState() {
	engine.ResetRawAudioState()
}

// NewAudioRig creates a fresh desktop PSG + YM2612 + AudioMixer + XGMPlayer harness.
func NewAudioRig(sampleRate int) *AudioRig {
	psg := ebitenhost.NewPSGSynth(sampleRate)
	ym := ebitenhost.NewYM2612Synth(sampleRate)
	mixer := ebitenhost.NewAudioMixer(psg, ym)
	xgm := ebitenhost.NewXGMPlayer(psg, ym)
	return &AudioRig{
		PSG:   psg,
		YM:    ym,
		Mixer: mixer,
		XGM:   xgm,
	}
}

// SyncYM2612Desktop flushes staged FM/PSG and Z80 coprocessor audio into the rig.
func (a *AudioRig) SyncYM2612Desktop() {
	engine.SyncYM2612Desktop(a.YM, a.PSG)
}

// Z80Sim embeds Chibiten's cycle-accurate Z80 simulator for audio driver parity tests.
type Z80Sim struct {
	*z80.Sim
}

// NewZ80Sim creates a Z80 simulator loaded with z80Bin and 68K banked ROM rom68k.
func NewZ80Sim(z80Bin, rom68k []byte) *Z80Sim {
	return &Z80Sim{Sim: z80.NewSim(z80Bin, rom68k)}
}
