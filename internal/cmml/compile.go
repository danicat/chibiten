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

package cmml

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/danicat/chibiten/audio/csb"
)

const defaultTicksPerBeat = 24 // divides cleanly by 1,2,3,4,6,8,12,24 (16ths + 8th/16th triplets exact!)

// CompileResult holds the validated, compiled .csb bank plus live-coding metadata and hashes.
type CompileResult struct {
	Bank          *csb.Bank
	Raw           []byte
	PatchHash     [32]byte // changes ONLY when FM/PSG patches or macros change
	StructureHash [32]byte // changes when songs, patterns, arrangement, tempo, or samples change
	SongNames     []string
	SFXNames      []string
	TotalBars     int
	DurationSec   float64
	Warnings      []string
}

// CompileFile parses, validates, and compiles a .cmml file on disk into a .csb bank.
func CompileFile(path string) (*CompileResult, error) {
	f, err := ParseFile(path)
	if err != nil {
		return nil, err
	}
	return Compile(f, filepath.Dir(path))
}

// CompileFiles parses, validates, and compiles one or more .cmml files into a single
// multi-song / shared-patch CSB1 sound bank, preserving deterministic patch IDs across songs.
func CompileFiles(paths []string) (*CompileResult, error) {
	if len(paths) == 0 {
		return nil, fmt.Errorf("cmml: at least one .cmml file is required")
	}
	if len(paths) == 1 {
		return CompileFile(paths[0])
	}
	files := make([]*File, 0, len(paths))
	baseDirs := make([]string, 0, len(paths))
	for _, p := range paths {
		f, err := ParseFile(p)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
		baseDirs = append(baseDirs, filepath.Dir(p))
	}
	return CompileMulti(files, baseDirs)
}

// CompileString parses, validates, and compiles an in-memory .cmml string.
func CompileString(filename, src string) (*CompileResult, error) {
	f, err := ParseString(filename, src)
	if err != nil {
		return nil, err
	}
	return Compile(f, "")
}

// Compile validates an AST and lowers it into a CSB1 binary bank.
func Compile(f *File, baseDir string) (*CompileResult, error) {
	return compileFilesInternal([]*File{f}, []string{baseDir}, false)
}

// CompileMulti validates and lowers multiple parsed .cmml ASTs into a single shared-patch CSB1 bank.
// Identical shared macros, instruments, and samples across files are deduplicated deterministically;
// conflicting definitions with the same name fail fast with an error.
func CompileMulti(files []*File, baseDirs []string) (*CompileResult, error) {
	if len(files) == 0 {
		return nil, fmt.Errorf("cmml: at least one .cmml file is required")
	}
	if len(baseDirs) < len(files) {
		padded := make([]string, len(files))
		copy(padded, baseDirs)
		baseDirs = padded
	}
	return compileFilesInternal(files, baseDirs, len(files) > 1)
}

func compileFilesInternal(files []*File, baseDirs []string, allowSharedDedup bool) (*CompileResult, error) {
	c := &compiler{
		file:             files[0],
		baseDir:          baseDirs[0],
		bank:             &csb.Bank{},
		fmIdx:            map[string]uint8{},
		psgIdx:           map[string]uint8{},
		macroIdx:         map[string]uint8{},
		sampleIdx:        map[string]uint8{},
		patternMap:       map[string]PatternDecl{},
		drumsMap:         map[string]DrumsDecl{},
		allowSharedDedup: allowSharedDedup,
	}
	return c.compileAll(files, baseDirs)
}

type compiler struct {
	file             *File
	baseDir          string
	bank             *csb.Bank
	fmIdx            map[string]uint8
	psgIdx           map[string]uint8
	macroIdx         map[string]uint8
	sampleIdx        map[string]uint8
	patternMap       map[string]PatternDecl
	drumsMap         map[string]DrumsDecl
	warnings         []string
	allowSharedDedup bool
}

func validateSongDecl(sd SongDecl) (Rat, error) {
	if sd.Tempo < csb.MinBPM || sd.Tempo > csb.MaxBPM {
		return Rat{}, fmt.Errorf("%s: tempo %d out of range (%d..%d BPM)", sd.Pos, sd.Tempo, csb.MinBPM, csb.MaxBPM)
	}
	if sd.TimeNum <= 0 || sd.TimeDen <= 0 {
		return Rat{}, fmt.Errorf("%s: invalid time signature %d/%d", sd.Pos, sd.TimeNum, sd.TimeDen)
	}
	return NewRat(int64(sd.TimeNum)*4, int64(sd.TimeDen)), nil
}

func defaultSongDecl() SongDecl {
	return SongDecl{
		Name:      "untitled",
		Tempo:     120,
		TimeNum:   4,
		TimeDen:   4,
		ClockMode: "60hz",
	}
}

func (c *compiler) compileAll(files []*File, baseDirs []string) (*CompileResult, error) {
	// Pass 1: Register all macros, instruments, and samples across all files in
	// deterministic input order so patch/sample IDs are stable across all songs.
	for fi, f := range files {
		c.file = f
		c.baseDir = baseDirs[fi]
		seenMacroInFile := map[string]bool{}
		for _, m := range f.Macros {
			if seenMacroInFile[m.Name] {
				return nil, fmt.Errorf("%s: duplicate macro %q", m.Pos, m.Name)
			}
			seenMacroInFile[m.Name] = true
			if err := c.addMacroDecl(m); err != nil {
				return nil, err
			}
		}
		seenFMInFile := map[string]bool{}
		seenPSGInFile := map[string]bool{}
		for _, ins := range f.Insts {
			if ins.Kind == "fm" {
				if seenFMInFile[ins.Name] {
					return nil, fmt.Errorf("%s: duplicate fm instrument %q", ins.Pos, ins.Name)
				}
				seenFMInFile[ins.Name] = true
			} else {
				if seenPSGInFile[ins.Name] {
					return nil, fmt.Errorf("%s: duplicate psg instrument %q", ins.Pos, ins.Name)
				}
				seenPSGInFile[ins.Name] = true
			}
			if err := c.addInstDecl(ins); err != nil {
				return nil, err
			}
		}
		seenSampleInFile := map[string]bool{}
		for _, sm := range f.Samples {
			if seenSampleInFile[sm.Name] {
				return nil, fmt.Errorf("%s: duplicate sample %q", sm.Pos, sm.Name)
			}
			seenSampleInFile[sm.Name] = true
			if err := c.addSampleDecl(sm); err != nil {
				return nil, err
			}
		}
	}

	// Pass 2: Compile per-file patterns, drums, songs (all arrange blocks), and SFX.
	totalBars := 0
	durSec := 0.0
	var songNames []string
	var sfxNames []string
	seenSongs := map[string]bool{}
	seenSFXIdx := map[string]int{}
	seenSFXPos := map[string]Pos{}

	for fi, f := range files {
		c.file = f
		c.baseDir = baseDirs[fi]
		c.patternMap = map[string]PatternDecl{}
		c.drumsMap = map[string]DrumsDecl{}

		primarySong := defaultSongDecl()
		if len(f.Songs) > 0 {
			primarySong = f.Songs[0]
		}
		primaryBarBeats, err := validateSongDecl(primarySong)
		if err != nil {
			return nil, err
		}

		// Collect all distinct barBeats declared by songs in this file.
		songBarBeatSet := []Rat{primaryBarBeats}
		for si := 1; si < len(f.Songs); si++ {
			bb, err := validateSongDecl(f.Songs[si])
			if err != nil {
				return nil, err
			}
			dup := false
			for _, existing := range songBarBeatSet {
				if existing.Eq(bb) {
					dup = true
					break
				}
			}
			if !dup {
				songBarBeatSet = append(songBarBeatSet, bb)
			}
		}

		// Index and validate every pattern & drum grid barline in this file.
		for _, pat := range f.Patterns {
			if _, dup := c.patternMap[pat.Name]; dup {
				return nil, fmt.Errorf("%s: duplicate pattern %q", pat.Pos, pat.Name)
			}
			var lastErr error
			valid := false
			for _, bb := range songBarBeatSet {
				if _, err := validatePatternBars(pat.Name, pat.Pos, pat.Items, bb); err == nil {
					valid = true
					break
				} else {
					lastErr = err
				}
			}
			if !valid {
				return nil, lastErr
			}
			c.patternMap[pat.Name] = pat
		}
		for _, dr := range f.Drums {
			if _, dup := c.drumsMap[dr.Name]; dup {
				return nil, fmt.Errorf("%s: duplicate drums pattern %q", dr.Pos, dr.Name)
			}
			var lastErr error
			valid := false
			for _, bb := range songBarBeatSet {
				if err := c.validateDrums(dr, bb); err == nil {
					valid = true
					break
				} else {
					lastErr = err
				}
			}
			if !valid {
				return nil, lastErr
			}
			c.drumsMap[dr.Name] = dr
		}

		// Compile all arrange blocks in this file.
		for ai, arr := range f.Arranges {
			sd := primarySong
			if ai < len(f.Songs) {
				sd = f.Songs[ai]
			} else if ai > 0 {
				sd.Name = fmt.Sprintf("%s_%d", primarySong.Name, ai+1)
			}
			bb, err := validateSongDecl(sd)
			if err != nil {
				return nil, err
			}
			if seenSongs[sd.Name] {
				return nil, fmt.Errorf("%s: duplicate song name %q", sd.Pos, sd.Name)
			}
			seenSongs[sd.Name] = true
			song, bars, err := c.compileArrange(sd, bb, arr)
			if err != nil {
				return nil, err
			}
			c.bank.Songs = append(c.bank.Songs, song)
			songNames = append(songNames, song.Name)
			totalBars += bars
			if bars > 0 && sd.Tempo > 0 {
				durSec += float64(bars) * bb.Float64() * 60.0 / float64(sd.Tempo)
			}
		}

		// Compile atomic multi-channel SFX cues in this file.
		tickHz := float64(primarySong.Tempo) * float64(defaultTicksPerBeat) / 60.0
		if len(f.Arranges) == 0 {
			tickHz = 60.0
		}
		seenSFXInFile := map[string]bool{}
		for _, fx := range f.SFX {
			if seenSFXInFile[fx.Name] {
				return nil, fmt.Errorf("%s: duplicate sfx %q", fx.Pos, fx.Name)
			}
			seenSFXInFile[fx.Name] = true
			if existingIdx, dup := seenSFXIdx[fx.Name]; dup {
				if !c.allowSharedDedup {
					return nil, fmt.Errorf("%s: duplicate sfx %q", fx.Pos, fx.Name)
				}
				if fx.Pos != (Pos{}) && seenSFXPos[fx.Name] == fx.Pos {
					continue
				}
				compiled, err := c.compileSfx(fx, tickHz)
				if err != nil {
					return nil, err
				}
				if !sfxEqual(c.bank.SFX[existingIdx], compiled) {
					return nil, fmt.Errorf("%s: conflicting definition for sfx %q across files", fx.Pos, fx.Name)
				}
				continue
			}
			compiled, err := c.compileSfx(fx, tickHz)
			if err != nil {
				return nil, err
			}
			seenSFXIdx[fx.Name] = len(c.bank.SFX)
			seenSFXPos[fx.Name] = fx.Pos
			c.bank.SFX = append(c.bank.SFX, compiled)
			sfxNames = append(sfxNames, compiled.Name)
		}
	}

	if len(c.bank.Songs) == 0 && len(c.bank.SFX) == 0 {
		return nil, fmt.Errorf("%s: file defines neither an arrange block nor any sfx blocks", files[0].Path)
	}

	raw, err := c.bank.Encode()
	if err != nil {
		return nil, err
	}

	patchHash, structHash := computeSplitHashes(c.bank)

	return &CompileResult{
		Bank:          c.bank,
		Raw:           raw,
		PatchHash:     patchHash,
		StructureHash: structHash,
		SongNames:     songNames,
		SFXNames:      sfxNames,
		TotalBars:     totalBars,
		DurationSec:   durSec,
		Warnings:      c.warnings,
	}, nil
}

func macrosEqual(a, b csb.Macro) bool {
	if a.Target != b.Target || a.Rate != b.Rate || a.LoopPoint != b.LoopPoint || len(a.Steps) != len(b.Steps) {
		return false
	}
	for i := range a.Steps {
		if a.Steps[i] != b.Steps[i] {
			return false
		}
	}
	return true
}

func sfxEqual(a, b csb.SFX) bool {
	if a.Priority != b.Priority || len(a.Lanes) != len(b.Lanes) {
		return false
	}
	for i := range a.Lanes {
		if a.Lanes[i].Class != b.Lanes[i].Class || len(a.Lanes[i].Data) != len(b.Lanes[i].Data) {
			return false
		}
		for j := range a.Lanes[i].Data {
			if a.Lanes[i].Data[j] != b.Lanes[i].Data[j] {
				return false
			}
		}
	}
	return true
}

func samplesEqual(a, b csb.Sample) bool {
	if a.SampleRate != b.SampleRate || a.Codec != b.Codec || a.Loop != b.Loop || len(a.Data) != len(b.Data) {
		return false
	}
	for i := range a.Data {
		if a.Data[i] != b.Data[i] {
			return false
		}
	}
	return true
}

func (c *compiler) addMacroDecl(m MacroDecl) error {
	existingID, dup := c.macroIdx[m.Name]
	if dup && !c.allowSharedDedup {
		return fmt.Errorf("%s: duplicate macro %q", m.Pos, m.Name)
	}
	var target uint8
	switch strings.ToLower(m.Target) {
	case "psg.vol", "vol":
		target = csb.MacroPSGVol
	case "arp":
		target = csb.MacroArp
	case "pitch":
		target = csb.MacroPitch
	case "op1.tl":
		target = csb.MacroOp1TL
	case "op2.tl":
		target = csb.MacroOp2TL
	case "op3.tl":
		target = csb.MacroOp3TL
	case "op4.tl":
		target = csb.MacroOp4TL
	case "mod.tl":
		target = csb.MacroModTL
	case "carrier":
		target = csb.MacroCarrier
	default:
		return fmt.Errorf("%s: unknown macro target %q", m.Pos, m.Target)
	}
	if len(m.Steps) == 0 || len(m.Steps) > 255 {
		return fmt.Errorf("%s: macro %q must have 1..255 steps", m.Pos, m.Name)
	}
	steps := make([]int8, len(m.Steps))
	for i, v := range m.Steps {
		if v < -128 || v > 127 {
			return fmt.Errorf("%s: macro %q step %d value %d out of int8 range", m.Pos, m.Name, i, v)
		}
		steps[i] = int8(v)
	}
	loopPt := uint8(0xFF)
	if m.LoopPoint >= 0 {
		if m.LoopPoint >= len(steps) {
			return fmt.Errorf("%s: macro %q loop %d out of range", m.Pos, m.Name, m.LoopPoint)
		}
		loopPt = uint8(m.LoopPoint)
	}
	rate := m.Rate
	if rate <= 0 {
		rate = 1
	}
	if rate > 255 {
		rate = 255
	}
	compiled := csb.Macro{
		Name:      m.Name,
		Target:    target,
		Rate:      uint8(rate),
		LoopPoint: loopPt,
		Steps:     steps,
	}
	if dup {
		if !macrosEqual(c.bank.Macros[existingID], compiled) {
			return fmt.Errorf("%s: conflicting definition for macro %q across files", m.Pos, m.Name)
		}
		return nil
	}
	id := uint8(len(c.bank.Macros))
	c.bank.Macros = append(c.bank.Macros, compiled)
	c.macroIdx[m.Name] = id
	return nil
}

func (c *compiler) addInstDecl(ins InstDecl) error {
	if ins.Kind == "fm" {
		existingID, dup := c.fmIdx[ins.Name]
		if dup && !c.allowSharedDedup {
			return fmt.Errorf("%s: duplicate fm instrument %q", ins.Pos, ins.Name)
		}
		var alg, fb, ams, pms uint8
		var ops [4]csb.FMOpParams
		if ins.Preset != "" {
			presetName := strings.TrimPrefix(ins.Preset, "presets/")
			spec, ok := csb.LookupFMPreset(presetName)
			if !ok {
				return fmt.Errorf("%s: unknown FM preset %q", ins.Pos, ins.Preset)
			}
			alg, fb, ams, pms, ops = spec.Alg, spec.FB, spec.AMS, spec.PMS, spec.Ops
		} else {
			// Sensible clean sine carrier defaults for unspecified operators.
			for i := range ops {
				ops[i] = csb.FMOpParams{MUL: 1, AR: 31, RR: 7}
			}
		}
		if ins.Alg != nil {
			if err := checkRange(ins.Pos, "alg", *ins.Alg, 0, 7); err != nil {
				return err
			}
			alg = uint8(*ins.Alg)
		}
		if ins.FB != nil {
			if err := checkRange(ins.Pos, "fb", *ins.FB, 0, 7); err != nil {
				return err
			}
			fb = uint8(*ins.FB)
		}
		if ins.AMS != nil {
			if err := checkRange(ins.Pos, "ams", *ins.AMS, 0, 3); err != nil {
				return err
			}
			ams = uint8(*ins.AMS)
		}
		if ins.PMS != nil {
			if err := checkRange(ins.Pos, "pms", *ins.PMS, 0, 7); err != nil {
				return err
			}
			pms = uint8(*ins.PMS)
		}
		for _, od := range ins.Ops {
			op := &ops[od.Op-1]
			if err := applyOpOverrides(od, op); err != nil {
				return err
			}
		}
		panByte := parsePanByte(ins.Pan)
		defMacro := uint8(0xFF)
		if ins.MacroName != "" {
			mid, ok := c.macroIdx[ins.MacroName]
			if !ok {
				return fmt.Errorf("%s: unknown macro %q referenced by inst %q", ins.Pos, ins.MacroName, ins.Name)
			}
			defMacro = mid
		}
		packed := csb.PackFMPatch(ins.Name, alg, fb, panByte, ams, pms, ops, defMacro)
		if dup {
			if c.bank.FMPatches[existingID] != packed {
				return fmt.Errorf("%s: conflicting definition for fm instrument %q across files", ins.Pos, ins.Name)
			}
			return nil
		}
		id := uint8(len(c.bank.FMPatches))
		c.bank.FMPatches = append(c.bank.FMPatches, packed)
		c.fmIdx[ins.Name] = id
		return nil
	}

	// PSG instrument
	existingID, dup := c.psgIdx[ins.Name]
	if dup && !c.allowSharedDedup {
		return fmt.Errorf("%s: duplicate psg instrument %q", ins.Pos, ins.Name)
	}
	pp := csb.PSGPatch{
		Name:       ins.Name,
		VolMacro:   0xFF,
		PitchMacro: 0xFF,
		ArpMacro:   0xFF,
	}
	rate := uint8(1)
	if ins.Rate > 0 && ins.Rate <= 255 {
		rate = uint8(ins.Rate)
	}
	var volMacro, arpMacro, pitchMacro *csb.Macro
	if ins.Preset != "" {
		presetName := strings.TrimPrefix(ins.Preset, "presets/")
		spec, ok := csb.LookupPSGPreset(presetName)
		if !ok {
			return fmt.Errorf("%s: unknown PSG preset %q", ins.Pos, ins.Preset)
		}
		if spec.MacroRate > 0 && ins.Rate <= 1 {
			rate = spec.MacroRate
		}
		if spec.NoiseMode != 0 {
			pp.NoiseMode = spec.NoiseMode
			pp.Flags |= 1
			if spec.LinkCh2 {
				pp.Flags |= 2
			}
		}
		if len(spec.VolEnv) > 0 && len(ins.Env) == 0 {
			m := csb.Macro{Name: ins.Name + "_vol", Target: csb.MacroPSGVol, Rate: rate, LoopPoint: 0xFF, Steps: spec.VolEnv}
			volMacro = &m
		}
		if len(spec.Arp) > 0 && len(ins.Arp) == 0 {
			m := csb.Macro{Name: ins.Name + "_arp", Target: csb.MacroArp, Rate: rate, LoopPoint: 0, Steps: spec.Arp}
			arpMacro = &m
		}
		if len(spec.PitchEnv) > 0 && len(ins.Pitch) == 0 {
			m := csb.Macro{Name: ins.Name + "_pitch", Target: csb.MacroPitch, Rate: rate, LoopPoint: 0xFF, Steps: spec.PitchEnv}
			pitchMacro = &m
		}
	}
	if len(ins.Env) > 0 {
		steps := make([]int8, len(ins.Env))
		for i, v := range ins.Env {
			if err := checkRange(ins.Pos, "env", v, 0, 15); err != nil {
				return err
			}
			steps[i] = int8(v)
		}
		m := csb.Macro{Name: ins.Name + "_vol", Target: csb.MacroPSGVol, Rate: rate, LoopPoint: 0xFF, Steps: steps}
		volMacro = &m
	}
	if len(ins.Arp) > 0 {
		steps := make([]int8, len(ins.Arp))
		for i, v := range ins.Arp {
			if err := checkRange(ins.Pos, "arp", v, -48, 48); err != nil {
				return err
			}
			steps[i] = int8(v)
		}
		m := csb.Macro{Name: ins.Name + "_arp", Target: csb.MacroArp, Rate: rate, LoopPoint: 0, Steps: steps}
		arpMacro = &m
	}
	if len(ins.Pitch) > 0 {
		steps := make([]int8, len(ins.Pitch))
		for i, v := range ins.Pitch {
			if err := checkRange(ins.Pos, "pitch", v, -128, 127); err != nil {
				return err
			}
			steps[i] = int8(v)
		}
		m := csb.Macro{Name: ins.Name + "_pitch", Target: csb.MacroPitch, Rate: rate, LoopPoint: 0xFF, Steps: steps}
		pitchMacro = &m
	}
	if ins.NoiseMode != "" {
		switch strings.ToLower(ins.NoiseMode) {
		case "white":
			pp.NoiseMode = 0xE4
			pp.Flags = 1
		case "white_med":
			pp.NoiseMode = 0xE5
			pp.Flags = 1
		case "white_low":
			pp.NoiseMode = 0xE6
			pp.Flags = 1
		case "white_ch2":
			pp.NoiseMode = 0xE7
			pp.Flags = 3
		case "periodic":
			pp.NoiseMode = 0xE0
			pp.Flags = 1
		case "periodic_ch2":
			pp.NoiseMode = 0xE3
			pp.Flags = 3
		default:
			return fmt.Errorf("%s: unknown PSG noise mode %q", ins.Pos, ins.NoiseMode)
		}
	}
	if dup {
		existing := c.bank.PSGPatches[existingID]
		if existing.NoiseMode != pp.NoiseMode || existing.Flags != pp.Flags ||
			!c.inlineMacroMatches(existing.VolMacro, volMacro) ||
			!c.inlineMacroMatches(existing.ArpMacro, arpMacro) ||
			!c.inlineMacroMatches(existing.PitchMacro, pitchMacro) {
			return fmt.Errorf("%s: conflicting definition for psg instrument %q across files", ins.Pos, ins.Name)
		}
		return nil
	}
	if volMacro != nil {
		pp.VolMacro = c.addInlineMacro(volMacro.Name, volMacro.Target, volMacro.Rate, volMacro.LoopPoint, volMacro.Steps)
	}
	if arpMacro != nil {
		pp.ArpMacro = c.addInlineMacro(arpMacro.Name, arpMacro.Target, arpMacro.Rate, arpMacro.LoopPoint, arpMacro.Steps)
	}
	if pitchMacro != nil {
		pp.PitchMacro = c.addInlineMacro(pitchMacro.Name, pitchMacro.Target, pitchMacro.Rate, pitchMacro.LoopPoint, pitchMacro.Steps)
	}
	id := uint8(len(c.bank.PSGPatches))
	c.bank.PSGPatches = append(c.bank.PSGPatches, pp)
	c.psgIdx[ins.Name] = id
	return nil
}

func (c *compiler) inlineMacroMatches(id uint8, m *csb.Macro) bool {
	if m == nil {
		return id == 0xFF
	}
	if id == 0xFF || int(id) >= len(c.bank.Macros) {
		return false
	}
	return macrosEqual(c.bank.Macros[id], *m)
}

func (c *compiler) addInlineMacro(name string, target, rate, loopPt uint8, steps []int8) uint8 {
	id := uint8(len(c.bank.Macros))
	c.bank.Macros = append(c.bank.Macros, csb.Macro{
		Name:      name,
		Target:    target,
		Rate:      rate,
		LoopPoint: loopPt,
		Steps:     steps,
	})
	return id
}

func (c *compiler) ensureFMPreset(name string) (uint8, bool) {
	if id, ok := c.fmIdx[name]; ok {
		return id, true
	}
	spec, ok := csb.LookupFMPreset(name)
	if !ok {
		return 0, false
	}
	id := uint8(len(c.bank.FMPatches))
	c.bank.FMPatches = append(c.bank.FMPatches, csb.PackFMPatch(spec.Name, spec.Alg, spec.FB, 0xC0, spec.AMS, spec.PMS, spec.Ops, 0xFF))
	c.fmIdx[name] = id
	return id, true
}

func (c *compiler) ensurePSGPreset(name string) (uint8, bool) {
	if id, ok := c.psgIdx[name]; ok {
		return id, true
	}
	spec, ok := csb.LookupPSGPreset(name)
	if !ok {
		return 0, false
	}
	pp := csb.PSGPatch{Name: spec.Name, VolMacro: 0xFF, PitchMacro: 0xFF, ArpMacro: 0xFF}
	rate := spec.MacroRate
	if rate == 0 {
		rate = 1
	}
	if spec.NoiseMode != 0 {
		pp.NoiseMode = spec.NoiseMode
		pp.Flags |= 1
		if spec.LinkCh2 {
			pp.Flags |= 2
		}
	}
	if len(spec.VolEnv) > 0 {
		pp.VolMacro = c.addInlineMacro(spec.Name+"_vol", csb.MacroPSGVol, rate, 0xFF, spec.VolEnv)
	}
	if len(spec.Arp) > 0 {
		pp.ArpMacro = c.addInlineMacro(spec.Name+"_arp", csb.MacroArp, rate, 0, spec.Arp)
	}
	id := uint8(len(c.bank.PSGPatches))
	c.bank.PSGPatches = append(c.bank.PSGPatches, pp)
	c.psgIdx[name] = id
	return id, true
}

func (c *compiler) addSampleDecl(sm SampleDecl) error {
	existingID, dup := c.sampleIdx[sm.Name]
	if dup && !c.allowSharedDedup {
		return fmt.Errorf("%s: duplicate sample %q", sm.Pos, sm.Name)
	}
	wavPath := sm.Path
	if !filepath.IsAbs(wavPath) && c.baseDir != "" {
		wavPath = filepath.Join(c.baseDir, wavPath)
	}
	raw, err := os.ReadFile(wavPath)
	if err != nil {
		return fmt.Errorf("%s: read sample %q (%s): %w", sm.Pos, sm.Name, wavPath, err)
	}
	pcm8, srcRate, err := decodeWAVToMonoU8(raw)
	if err != nil {
		return fmt.Errorf("%s: decode sample %q: %w", sm.Pos, sm.Name, err)
	}
	targetRate := sm.Rate
	if targetRate <= 0 {
		targetRate = srcRate
	}
	if targetRate != srcRate {
		pcm8 = resampleU8(pcm8, srcRate, targetRate)
	}
	var codec uint8
	var payload []byte
	switch strings.ToLower(sm.Codec) {
	case "pcm8":
		codec = csb.CodecPCM8
		payload = pcm8
	case "dpcm4", "":
		codec = csb.CodecDPCM4
		payload = csb.EncodeDPCM4(pcm8)
	default:
		return fmt.Errorf("%s: unknown sample codec %q (want pcm8 or dpcm4)", sm.Pos, sm.Codec)
	}
	sample := csb.Sample{
		Name:       sm.Name,
		SampleRate: uint16(targetRate),
		Codec:      codec,
		Loop:       sm.Loop,
		Data:       payload,
	}
	if dup {
		if !samplesEqual(c.bank.Samples[existingID], sample) {
			return fmt.Errorf("%s: conflicting definition for sample %q across files", sm.Pos, sm.Name)
		}
		return nil
	}
	id := uint8(len(c.bank.Samples))
	c.bank.Samples = append(c.bank.Samples, sample)
	c.sampleIdx[sm.Name] = id
	return nil
}

func applyOpOverrides(od InstOpDecl, op *csb.FMOpParams) error {
	if od.DT != nil {
		if err := checkRange(od.Pos, "dt", *od.DT, 0, 7); err != nil {
			return err
		}
		op.DT = uint8(*od.DT)
	}
	if od.MUL != nil {
		if err := checkRange(od.Pos, "mul", *od.MUL, 0, 15); err != nil {
			return err
		}
		op.MUL = uint8(*od.MUL)
	}
	if od.TL != nil {
		if err := checkRange(od.Pos, "tl", *od.TL, 0, 127); err != nil {
			return err
		}
		op.TL = uint8(*od.TL)
	}
	if od.RS != nil {
		if err := checkRange(od.Pos, "rs", *od.RS, 0, 3); err != nil {
			return err
		}
		op.RS = uint8(*od.RS)
	}
	if od.AR != nil {
		if err := checkRange(od.Pos, "ar", *od.AR, 0, 31); err != nil {
			return err
		}
		op.AR = uint8(*od.AR)
	}
	if od.AM != nil {
		if err := checkRange(od.Pos, "am", *od.AM, 0, 1); err != nil {
			return err
		}
		op.AM = uint8(*od.AM)
	}
	if od.D1R != nil {
		if err := checkRange(od.Pos, "d1r", *od.D1R, 0, 31); err != nil {
			return err
		}
		op.D1R = uint8(*od.D1R)
	}
	if od.D2R != nil {
		if err := checkRange(od.Pos, "d2r", *od.D2R, 0, 31); err != nil {
			return err
		}
		op.D2R = uint8(*od.D2R)
	}
	if od.SL != nil {
		if err := checkRange(od.Pos, "sl", *od.SL, 0, 15); err != nil {
			return err
		}
		op.SL = uint8(*od.SL)
	}
	if od.RR != nil {
		if err := checkRange(od.Pos, "rr", *od.RR, 0, 15); err != nil {
			return err
		}
		op.RR = uint8(*od.RR)
	}
	if od.SSG != nil {
		if err := checkRange(od.Pos, "ssg", *od.SSG, 0, 15); err != nil {
			return err
		}
		op.SSG = uint8(*od.SSG)
	}
	return nil
}

func checkRange(pos Pos, field string, v, lo, hi int) error {
	if v < lo || v > hi {
		return fmt.Errorf("%s: %s=%d out of Mega Drive range (%d..%d)", pos, field, v, lo, hi)
	}
	return nil
}

func parsePanByte(s string) uint8 {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "L", "LEFT":
		return 0x80
	case "R", "RIGHT":
		return 0x40
	default:
		return 0xC0
	}
}

// validatePatternBars checks exact 64-bit rational beat sums at every `|` barline and validates cross-bar ties.
func validatePatternBars(name string, pos Pos, items []PatItem, barBeats Rat) (Rat, error) {
	sticky := NewRat(1, 1) // default quarter note until overridden
	curBar := Rat{Num: 0, Den: 1}
	total := Rat{Num: 0, Den: 1}
	barIdx := 1
	openTie := false

	var walk func(list []PatItem, scopedSticky *Rat) error
	walk = func(list []PatItem, scopedSticky *Rat) error {
		for _, it := range list {
			rep := it.Repeat
			if rep < 1 {
				rep = 1
			}
			for r := 0; r < rep; r++ {
				switch it.Kind {
				case ItemBar:
					if !curBar.Eq(barBeats) {
						return fmt.Errorf("%s: pattern %q bar %d has %s beats (expected %s)",
							it.Pos, name, barIdx, curBar.String(), barBeats.String())
					}
					curBar = Rat{Num: 0, Den: 1}
					barIdx++
				case ItemGroup:
					grpSticky := *scopedSticky
					if it.HasDur && !it.Dur.Beats.IsZero() {
						grpSticky = it.Dur.Beats
					}
					// Scoped group duration MUST NOT mutate outer *scopedSticky!
					if err := walk(it.Children, &grpSticky); err != nil {
						return err
					}
				case ItemTieCont:
					if !openTie {
						return fmt.Errorf("%s: pattern %q has ':dur' tie continuation without preceding '~'", it.Pos, name)
					}
					dur := it.Dur.Beats
					curBar = curBar.Add(dur)
					total = total.Add(dur)
					openTie = it.TrailingT
				case ItemNote, ItemChord, ItemSweep, ItemRest, ItemCall:
					if openTie && it.Kind != ItemNote && it.Kind != ItemChord {
						return fmt.Errorf("%s: pattern %q has trailing '~' before non-note item", it.Pos, name)
					}
					dur := *scopedSticky
					if it.HasDur && !it.Dur.Beats.IsZero() {
						dur = it.Dur.Beats
						*scopedSticky = dur
					}
					curBar = curBar.Add(dur)
					total = total.Add(dur)
					openTie = it.TrailingT
				}
			}
		}
		return nil
	}

	if err := walk(items, &sticky); err != nil {
		return Rat{}, err
	}
	if openTie {
		return Rat{}, fmt.Errorf("%s: pattern %q ends with an unterminated '~' tie", pos, name)
	}
	if !curBar.IsZero() && !curBar.Eq(barBeats) {
		return Rat{}, fmt.Errorf("%s: pattern %q trailing bar %d has %s beats (expected %s)",
			pos, name, barIdx, curBar.String(), barBeats.String())
	}
	return total, nil
}

func (c *compiler) validateDrums(dr DrumsDecl, barBeats Rat) error {
	if len(dr.Lanes) == 0 {
		return fmt.Errorf("%s: drums %q has no lanes", dr.Pos, dr.Name)
	}
	stepBeats := NewRat(4, int64(dr.Step))
	expectedBars := len(dr.Lanes[0].Bars)
	if expectedBars == 0 {
		return fmt.Errorf("%s: drums %q has no bars", dr.Pos, dr.Name)
	}
	for _, lane := range dr.Lanes {
		if len(lane.Bars) != expectedBars {
			return fmt.Errorf("%s: drums %q lane %q has %d bars (expected %d)",
				lane.Pos, dr.Name, lane.Name, len(lane.Bars), expectedBars)
		}
		for bi, bar := range lane.Bars {
			got := stepBeats.Mul(NewRat(int64(len(bar)), 1))
			if !got.Eq(barBeats) {
				return fmt.Errorf("%s: drums %q lane %q bar %d has %d steps = %s beats (expected %s)",
					lane.Pos, dr.Name, lane.Name, bi+1, len(bar), got.String(), barBeats.String())
			}
		}
	}
	return nil
}

func channelNameToIndex(name string) (int, error) {
	switch strings.ToLower(name) {
	case "fm1":
		return 0, nil
	case "fm2":
		return 1, nil
	case "fm3":
		return 2, nil
	case "fm4":
		return 3, nil
	case "fm5":
		return 4, nil
	case "fm6", "dac":
		return 5, nil
	case "psg1":
		return 6, nil
	case "psg2":
		return 7, nil
	case "psg3":
		return 8, nil
	case "noise":
		return 9, nil
	default:
		return -1, fmt.Errorf("unknown Mega Drive channel %q (want fm1..fm6, psg1..psg3, noise, dac)", name)
	}
}

func (c *compiler) compileArrange(songDecl SongDecl, barBeats Rat, arr ArrangeDecl) (csb.Song, int, error) {
	if len(arr.Sections) == 0 {
		return csb.Song{}, 0, fmt.Errorf("%s: arrange block has no sections", arr.Pos)
	}
	tpb := defaultTicksPerBeat
	bpb := int(math.Round(barBeats.Float64()))
	if bpb <= 0 {
		bpb = 4
	}
	ticksPerBar := uint32(tpb * bpb)

	tbVal, tickDiv := csb.BPMToTimerB(songDecl.Tempo, tpb)
	if songDecl.ClockMode == "timer_b" && songDecl.TimerB > 0 {
		tbVal = uint8(songDecl.TimerB)
		tickDiv = 1
	}
	song := csb.Song{
		Name:         songDecl.Name,
		ClockMode:    csb.Clock60Hz,
		TimerB:       tbVal,
		TickDiv:      tickDiv,
		BPM:          uint16(songDecl.Tempo),
		TicksPerBeat: uint8(tpb),
		BeatsPerBar:  uint8(bpb),
		LFO:          encodeLFOHz(songDecl.HasLFO, songDecl.LFOHz),
		LoopBar:      -1,
	}
	if songDecl.ClockMode == "timer_b" {
		song.ClockMode = csb.ClockTimerB
	}

	var streams [csb.ChannelCount][]byte
	var loopOffsets [csb.ChannelCount]int
	for i := range loopOffsets {
		loopOffsets[i] = -1
	}

	curBar := 0
	for _, sec := range arr.Sections {
		secBars := sec.Bars
		if secBars == 0 {
			// Infer section bar count from first track's first pattern or drum block.
			secBars = c.inferSectionBars(sec, barBeats)
			if secBars <= 0 {
				secBars = 1
			}
		}
		if sec.LoopMark {
			song.LoopBar = curBar
			for ch := 0; ch < csb.ChannelCount; ch++ {
				loopOffsets[ch] = len(streams[ch])
			}
		}
		secTicks := uint32(secBars) * ticksPerBar
		song.Sections = append(song.Sections, csb.SongSection{
			Name:       sec.Name,
			StartBar:   curBar,
			BarCount:   secBars,
			StartTick:  uint32(curBar) * ticksPerBar,
			TickCount:  secTicks,
			IsLoopMark: sec.LoopMark,
		})

		seenCh := [csb.ChannelCount]bool{}
		for _, tb := range sec.Tracks {
			chIdx, err := channelNameToIndex(tb.Channel)
			if err != nil {
				return csb.Song{}, 0, fmt.Errorf("%s: %w", tb.Pos, err)
			}
			if seenCh[chIdx] {
				return csb.Song{}, 0, fmt.Errorf("%s: duplicate binding for channel %q in section %q", tb.Pos, tb.Channel, sec.Name)
			}
			seenCh[chIdx] = true

			var seg []byte
			if err := c.emitTrackBind(&seg, chIdx, tb, barBeats, secTicks, float64(songDecl.Tempo)*float64(tpb)/60.0); err != nil {
				return csb.Song{}, 0, err
			}
			streams[chIdx] = append(streams[chIdx], seg...)
		}

		// Pad any active channel omitted from this section with rests so all channels stay bar-aligned.
		for ch := 0; ch < csb.ChannelCount; ch++ {
			if !seenCh[ch] && (len(streams[ch]) > 0 || c.channelUsedInAnySection(arr, ch)) {
				emitRestTicks(&streams[ch], int(secTicks))
			}
		}
		curBar += secBars
	}

	// Terminate or loop all active tracks.
	for ch := 0; ch < csb.ChannelCount; ch++ {
		if len(streams[ch]) == 0 {
			continue
		}
		if song.LoopBar >= 0 && loopOffsets[ch] >= 0 {
			rel := loopOffsets[ch] - (len(streams[ch]) + 3)
			streams[ch] = append(streams[ch], csb.OpLoop, byte(int16(rel)), byte(int16(rel)>>8))
		} else {
			streams[ch] = append(streams[ch], csb.OpEnd)
		}
		song.Tracks[ch] = streams[ch]
		song.ChannelMask |= 1 << ch
	}

	return song, curBar, nil
}

func (c *compiler) channelUsedInAnySection(arr ArrangeDecl, chIdx int) bool {
	for _, sec := range arr.Sections {
		for _, tb := range sec.Tracks {
			if idx, err := channelNameToIndex(tb.Channel); err == nil && idx == chIdx {
				return true
			}
		}
	}
	return false
}

func (c *compiler) inferSectionBars(sec SectionDecl, barBeats Rat) int {
	for _, tb := range sec.Tracks {
		for _, it := range tb.Items {
			if it.Kind == ItemCall {
				if dr, ok := c.drumsMap[it.CallName]; ok && len(dr.Lanes) > 0 {
					return len(dr.Lanes[0].Bars) * maxInt(it.Repeat, 1)
				}
				if pat, ok := c.patternMap[it.CallName]; ok {
					tot, err := validatePatternBars(pat.Name, pat.Pos, pat.Items, barBeats)
					if err == nil && !barBeats.IsZero() {
						bars := int(math.Round(tot.Float64() / barBeats.Float64()))
						return bars * maxInt(it.Repeat, 1)
					}
				}
			}
		}
	}
	return 1
}

type emitState struct {
	stickyBeats Rat
	stickyTicks uint8
	curVol      int
	transpose   int
	tickPos     float64 // exact cumulative fractional ticks for zero drift
	emittedTick int
	maxTicks    int // > 0 caps emitted ticks so @delay echo stays bar-locked
	openTie     bool
}

func (c *compiler) emitTrackBind(out *[]byte, chIdx int, tb TrackBind, barBeats Rat, targetTicks uint32, tickHz float64) error {
	// Bind instrument (skip if name is a drums block).
	if tb.InstName != "" {
		if _, isDrums := c.drumsMap[tb.InstName]; !isDrums {
			if chIdx < csb.FMChanCount {
				pid, ok := c.ensureFMPreset(tb.InstName)
				if !ok {
					return fmt.Errorf("%s: unknown FM instrument %q", tb.Pos, tb.InstName)
				}
				*out = append(*out, csb.OpSetPatch, pid)
			} else {
				pid, ok := c.ensurePSGPreset(tb.InstName)
				if !ok {
					return fmt.Errorf("%s: unknown PSG instrument %q", tb.Pos, tb.InstName)
				}
				*out = append(*out, csb.OpSetPatch, pid)
			}
		}
	}

	st := &emitState{
		stickyBeats: NewRat(1, 1),
		curVol:      112,
		maxTicks:    int(targetTicks),
	}

	// Apply track-level modifiers (e.g., @delay=3t @pan=R @vol=-28 @vib(6t,3t,2)).
	for _, m := range tb.TrackMods {
		if err := c.emitModifier(out, st, m); err != nil {
			return err
		}
	}

	for _, it := range tb.Items {
		if err := c.emitPatItem(out, chIdx, st, it, barBeats, tickHz); err != nil {
			return err
		}
	}

	// Pad exact section ticks so all channels stay bar-aligned across loops.
	if st.emittedTick < int(targetTicks) {
		emitRestTicks(out, int(targetTicks)-st.emittedTick)
	}
	return nil
}

func (c *compiler) emitPatItem(out *[]byte, chIdx int, st *emitState, it PatItem, barBeats Rat, tickHz float64) error {
	rep := maxInt(it.Repeat, 1)
	if it.Kind == ItemGroup {
		savedSticky := st.stickyBeats
		savedVol := st.curVol
		savedTrans := st.transpose
		if it.HasDur && !it.Dur.Beats.IsZero() {
			st.stickyBeats = it.Dur.Beats
		}
		for _, m := range it.Mods {
			if err := c.emitModifier(out, st, m); err != nil {
				return err
			}
		}
		for r := 0; r < rep; r++ {
			for _, child := range it.Children {
				if err := c.emitPatItem(out, chIdx, st, child, barBeats, tickHz); err != nil {
					return err
				}
			}
		}
		st.stickyBeats = savedSticky
		if st.curVol != savedVol {
			st.curVol = savedVol
			*out = append(*out, csb.OpSetVol, uint8(clampInt(st.curVol, 0, 127)))
		}
		st.transpose = savedTrans
		return nil
	}

	if it.Kind == ItemCall {
		if dr, ok := c.drumsMap[it.CallName]; ok {
			for _, m := range it.Mods {
				if err := c.emitModifier(out, st, m); err != nil {
					return err
				}
			}
			for r := 0; r < rep; r++ {
				if err := c.emitDrums(out, chIdx, st, dr); err != nil {
					return err
				}
			}
			return nil
		}
		pat, ok := c.patternMap[it.CallName]
		if !ok {
			return fmt.Errorf("%s: unknown pattern or drums %q", it.Pos, it.CallName)
		}
		savedSticky := st.stickyBeats
		savedVol := st.curVol
		savedTrans := st.transpose
		for _, m := range it.Mods {
			if err := c.emitModifier(out, st, m); err != nil {
				return err
			}
		}
		for r := 0; r < rep; r++ {
			for _, pit := range pat.Items {
				if err := c.emitPatItem(out, chIdx, st, pit, barBeats, tickHz); err != nil {
					return err
				}
			}
		}
		st.stickyBeats = savedSticky
		if st.curVol != savedVol {
			st.curVol = savedVol
			*out = append(*out, csb.OpSetVol, uint8(clampInt(st.curVol, 0, 127)))
		}
		st.transpose = savedTrans
		return nil
	}

	for r := 0; r < rep; r++ {
		if st.maxTicks > 0 && st.emittedTick >= st.maxTicks {
			return nil
		}
		switch it.Kind {
		case ItemBar:
			continue
		case ItemMod:
			for _, m := range it.Mods {
				if err := c.emitModifier(out, st, m); err != nil {
					return err
				}
			}
			continue

		case ItemRest:
			durTicks := st.consumeDuration(it, tickHz)
			if durTicks <= 0 {
				continue
			}
			st.openTie = false
			emitRestTicks(out, durTicks)

		case ItemTieCont:
			durTicks := st.consumeDuration(it, tickHz)
			if durTicks <= 0 {
				continue
			}
			emitTieTicks(out, durTicks)
			st.openTie = it.TrailingT

		case ItemNote:
			savedVol := st.curVol
			savedTrans := st.transpose
			gateSet := false
			for _, m := range it.Mods {
				if isGateMod(m.Name) {
					gateSet = true
				}
				if err := c.emitModifier(out, st, m); err != nil {
					return err
				}
			}
			durTicks := st.consumeDuration(it, tickHz)
			if durTicks <= 0 {
				continue
			}
			note := clampInt(it.Pitch+st.transpose, 0, 95)
			if st.openTie {
				emitTieTicks(out, durTicks)
				st.openTie = it.TrailingT
			} else {
				emitStickyDur(out, st, durTicks)
				if it.TrailingT {
					*out = append(*out, csb.OpNoteTie, uint8(note))
					st.openTie = true
				} else {
					*out = append(*out, uint8(note))
				}
			}
			if gateSet {
				*out = append(*out, csb.OpGate, 100)
			}
			if st.curVol != savedVol {
				st.curVol = savedVol
				*out = append(*out, csb.OpSetVol, uint8(clampInt(st.curVol, 0, 127)))
			}
			st.transpose = savedTrans

		case ItemChord:
			savedVol := st.curVol
			gateSet := false
			for _, m := range it.Mods {
				if isGateMod(m.Name) {
					gateSet = true
				}
				if err := c.emitModifier(out, st, m); err != nil {
					return err
				}
			}
			durTicks := st.consumeDuration(it, tickHz)
			if durTicks <= 0 {
				continue
			}
			emitStickyDur(out, st, durTicks)
			var notes [4]uint8
			for i := 0; i < 4; i++ {
				if i < len(it.Chord) {
					notes[i] = uint8(clampInt(it.Chord[i]+st.transpose, 0, 95))
				} else {
					notes[i] = 0xFF
				}
			}
			*out = append(*out, csb.OpCh3Chord, notes[0], notes[1], notes[2], notes[3])
			if gateSet {
				*out = append(*out, csb.OpGate, 100)
			}
			if st.curVol != savedVol {
				st.curVol = savedVol
				*out = append(*out, csb.OpSetVol, uint8(clampInt(st.curVol, 0, 127)))
			}

		case ItemSweep:
			curve := csb.CurveExp
			for _, m := range it.Mods {
				if m.Name == "curve" {
					curve = parseCurve(m.Value)
					continue
				}
				if err := c.emitModifier(out, st, m); err != nil {
					return err
				}
			}
			durTicks := st.consumeDuration(it, tickHz)
			if durTicks <= 0 {
				continue
			}
			if durTicks > 255 {
				durTicks = 255
			}
			isPSG := chIdx >= csb.FMChanCount
			pA, okA := ParsePitch(it.SweepA)
			pB, okB := ParsePitch(it.SweepB)
			var startHz, endHz float64
			if okA && okB {
				startHz = csb.NoteToFreqHz(clampInt(pA+st.transpose, 0, 95))
				endHz = csb.NoteToFreqHz(clampInt(pB+st.transpose, 0, 95))
			} else {
				hzA, errA := parseHzOrPitch(it.SweepA)
				hzB, errB := parseHzOrPitch(it.SweepB)
				if errA != nil || errB != nil {
					return fmt.Errorf("%s: invalid sweep endpoints %q -> %q", it.Pos, it.SweepA, it.SweepB)
				}
				startHz = float64(clampInt(int(math.Round(hzA)), 20, 20000))
				endHz = float64(clampInt(int(math.Round(hzB)), 20, 20000))
			}
			emitCurvedSweep(out, isPSG, startHz, endHz, durTicks, curve)
		}
	}
	return nil
}

// emitCurvedSweep compiles @curve=lin/exp/hyper sweeps into hardware-authentic
// OpSweepHz linear register segments so the Z80 executes only reg += step with
// zero FPU math while preserving curved pitch envelopes on real Mega Drive hardware.
func emitCurvedSweep(out *[]byte, isPSG bool, startHz, endHz float64, durTicks int, curve uint8) {
	segs := 1
	if curve != csb.CurveLinear && durTicks >= 4 {
		segs = 4
		if durTicks < 8 {
			segs = 2
		}
	}
	evalCurve := func(t float64) float64 {
		switch curve {
		case csb.CurveExp:
			if startHz > 0 && endHz > 0 {
				return startHz * math.Pow(endHz/startHz, t)
			}
		case csb.CurveHyper:
			k := 1.0 - (1.0-t)*(1.0-t)*(1.0-t)
			return startHz + (endHz-startHz)*k
		}
		return startHz + (endHz-startHz)*t
	}
	baseDur := durTicks / segs
	remDur := durTicks % segs
	tickAcc := 0
	for s := 0; s < segs; s++ {
		segDur := baseDur
		if s < remDur {
			segDur++
		}
		t0 := float64(tickAcc) / float64(durTicks)
		tickAcc += segDur
		t1 := float64(tickAcc) / float64(durTicks)
		hz0 := evalCurve(t0)
		hz1 := evalCurve(t1)
		startReg, step := csb.EncodeSweepReg(isPSG, hz0, hz1, uint8(segDur))
		stepU16 := uint16(step)
		flags := curve
		if s > 0 {
			flags |= csb.SweepContFlag
		}
		*out = append(*out, csb.OpSweepHz,
			byte(startReg), byte(startReg>>8),
			byte(stepU16), byte(stepU16>>8),
			uint8(segDur), flags)
	}
}

func (c *compiler) emitDrums(out *[]byte, chIdx int, st *emitState, dr DrumsDecl) error {
	stepBeats := NewRat(4, int64(dr.Step))
	numBars := len(dr.Lanes[0].Bars)
	// Map lane priority: earlier lanes win on simultaneous hits on a single channel.
	for bi := 0; bi < numBars; bi++ {
		stepsInBar := len(dr.Lanes[0].Bars[bi])
		for si := 0; si < stepsInBar; si++ {
			stepTicks := st.consumeBeats(stepBeats)
			if stepTicks <= 0 {
				continue
			}
			hitLane := ""
			var hitSym rune
			for _, lane := range dr.Lanes {
				sym := lane.Bars[bi][si]
				if sym != '.' && sym != '_' {
					hitLane = lane.Name
					hitSym = sym
					break
				}
			}
			if hitLane == "" {
				emitRestTicks(out, stepTicks)
				continue
			}
			vol := 118
			if hitSym == 'o' || hitSym == 'O' {
				vol = 84
			} else if hitSym >= '1' && hitSym <= '9' {
				vol = 40 + int(hitSym-'1')*10
			}
			// Route to PCM sample if declared, else FM or PSG drum preset!
			if sid, ok := c.sampleIdx[hitLane]; ok {
				emitStickyDur(out, st, stepTicks)
				*out = append(*out, csb.OpPlayPCM, sid, 0)
				continue
			}
			if chIdx < csb.FMChanCount {
				pid, note := c.resolveFMDrum(hitLane)
				*out = append(*out, csb.OpSetPatch, pid, csb.OpSetVol, uint8(vol))
				emitStickyDur(out, st, stepTicks)
				*out = append(*out, note)
			} else {
				pid := c.resolvePSGDrum(hitLane)
				*out = append(*out, csb.OpSetPatch, pid, csb.OpSetVol, uint8(vol))
				emitStickyDur(out, st, stepTicks)
				*out = append(*out, 48)
			}
		}
	}
	return nil
}

func (c *compiler) resolveFMDrum(name string) (uint8, uint8) {
	if pid, ok := c.fmIdx[name]; ok {
		return pid, 36
	}
	switch strings.ToLower(name) {
	case "kick", "bd":
		pid, _ := c.ensureFMPreset("ym2612_kick")
		return pid, 24 // C2 punchy kick
	case "snare", "sd":
		pid, _ := c.ensureFMPreset("ym2612_snare")
		return pid, 40 // E3 crisp snare
	case "tom", "tom_hi":
		pid, _ := c.ensureFMPreset("ym2612_tom")
		return pid, 43
	case "tom_mid":
		pid, _ := c.ensureFMPreset("ym2612_tom")
		return pid, 38
	case "tom_low":
		pid, _ := c.ensureFMPreset("ym2612_tom")
		return pid, 33
	default:
		pid, _ := c.ensureFMPreset("ym2612_hat")
		return pid, 60
	}
}

func (c *compiler) resolvePSGDrum(name string) uint8 {
	if pid, ok := c.psgIdx[name]; ok {
		return pid
	}
	switch strings.ToLower(name) {
	case "snare", "sd":
		pid, _ := c.ensurePSGPreset("psg_snare")
		return pid
	case "open_hat", "oh":
		pid, _ := c.ensurePSGPreset("psg_open_hat")
		return pid
	default:
		pid, _ := c.ensurePSGPreset("psg_hat")
		return pid
	}
}

func (c *compiler) compileSfx(fx SfxDecl, tickHz float64) (csb.SFX, error) {
	if len(fx.Lanes) == 0 {
		return csb.SFX{}, fmt.Errorf("%s: sfx %q has no lanes", fx.Pos, fx.Name)
	}
	out := csb.SFX{
		Name:     fx.Name,
		Priority: uint8(clampInt(fx.Priority, 0, 255)),
	}
	for _, lane := range fx.Lanes {
		var buf []byte
		var class uint8
		var chIdx int
		switch lane.Class {
		case "fm":
			class = csb.LaneClassFM
			chIdx = 4
			pid, ok := c.ensureFMPreset(lane.InstName)
			if !ok {
				return csb.SFX{}, fmt.Errorf("%s: sfx %q unknown FM instrument %q", lane.Pos, fx.Name, lane.InstName)
			}
			buf = append(buf, csb.OpSetPatch, pid)
		case "psg":
			class = csb.LaneClassPSG
			chIdx = 8
			pid, ok := c.ensurePSGPreset(lane.InstName)
			if !ok {
				return csb.SFX{}, fmt.Errorf("%s: sfx %q unknown PSG instrument %q", lane.Pos, fx.Name, lane.InstName)
			}
			buf = append(buf, csb.OpSetPatch, pid)
		case "pcm":
			class = csb.LaneClassPCM
			chIdx = 5
			sid, ok := c.sampleIdx[lane.InstName]
			if !ok {
				return csb.SFX{}, fmt.Errorf("%s: sfx %q unknown sample %q", lane.Pos, fx.Name, lane.InstName)
			}
			rateDiv := uint8(0)
			if lane.RateHz > 0 {
				rateDiv = uint8(clampInt(lane.RateHz/100, 1, 255))
			}
			// Estimate sample duration in ticks so SFX slot holds FM6 until sample finishes.
			sm := c.bank.Samples[sid]
			sr := float64(sm.SampleRate)
			if lane.RateHz > 0 {
				sr = float64(lane.RateHz)
			}
			nSamples := len(sm.Data)
			if sm.Codec == csb.CodecDPCM4 {
				nSamples *= 2
			}
			durTicks := int(math.Ceil(float64(nSamples) / sr * tickHz))
			if durTicks < 1 {
				durTicks = 1
			}
			if durTicks > 255 {
				durTicks = 255
			}
			buf = append(buf, csb.OpDurExt, uint8(durTicks), csb.OpPlayPCM, sid, rateDiv, csb.OpEnd)
			out.Lanes = append(out.Lanes, csb.SFXLane{Class: class, Data: buf})
			continue
		}

		st := &emitState{
			stickyBeats: NewRat(1, 4),
			curVol:      120,
		}
		for _, it := range lane.Items {
			if err := c.emitPatItem(&buf, chIdx, st, it, NewRat(4, 1), tickHz); err != nil {
				return csb.SFX{}, err
			}
		}
		buf = append(buf, csb.OpEnd)
		out.Lanes = append(out.Lanes, csb.SFXLane{Class: class, Data: buf})
	}
	return out, nil
}

func (st *emitState) consumeDuration(it PatItem, tickHz float64) int {
	if it.HasDur && it.Dur.Millis > 0 {
		ticks := int(math.Round(it.Dur.Millis * tickHz / 1000.0))
		if ticks < 1 {
			ticks = 1
		}
		if st.maxTicks > 0 && st.emittedTick+ticks > st.maxTicks {
			ticks = st.maxTicks - st.emittedTick
			if ticks <= 0 {
				return 0
			}
		}
		st.emittedTick += ticks
		st.tickPos += float64(ticks)
		return ticks
	}
	beats := st.stickyBeats
	if it.HasDur && !it.Dur.Beats.IsZero() {
		beats = it.Dur.Beats
		st.stickyBeats = beats
	}
	return st.consumeBeats(beats)
}

func (st *emitState) consumeBeats(beats Rat) int {
	// Cumulative fractional rounding guarantees ZERO beat drift across arbitrary tuplets!
	st.tickPos += beats.Float64() * float64(defaultTicksPerBeat)
	nextTick := int(math.Round(st.tickPos))
	if st.maxTicks > 0 && nextTick > st.maxTicks {
		nextTick = st.maxTicks
	}
	delta := nextTick - st.emittedTick
	if delta <= 0 {
		return 0
	}
	st.emittedTick += delta
	return delta
}

func emitStickyDur(out *[]byte, st *emitState, ticks int) {
	if ticks > 255 {
		ticks = 255
	}
	if uint8(ticks) == st.stickyTicks {
		return
	}
	st.stickyTicks = uint8(ticks)
	if ticks >= 1 && ticks <= 16 {
		*out = append(*out, csb.OpDurMin+uint8(ticks-1))
	} else {
		*out = append(*out, csb.OpDurExt, uint8(ticks))
	}
}

func emitRestTicks(out *[]byte, ticks int) {
	for ticks > 0 {
		if ticks <= 32 {
			*out = append(*out, csb.OpRestMin+uint8(ticks-1))
			return
		}
		chunk := ticks
		if chunk > 255 {
			chunk = 255
		}
		*out = append(*out, csb.OpRestExt, uint8(chunk))
		ticks -= chunk
	}
}

func emitTieTicks(out *[]byte, ticks int) {
	for ticks > 0 {
		chunk := ticks
		if chunk > 255 {
			chunk = 255
		}
		*out = append(*out, csb.OpTieExt, uint8(chunk))
		ticks -= chunk
	}
}

func (c *compiler) emitModifier(out *[]byte, st *emitState, m Modifier) error {
	name := strings.ToLower(m.Name)
	// Transposition @+12 / @-12
	if strings.HasPrefix(name, "+") || strings.HasPrefix(name, "-") {
		v, err := strconv.Atoi(name)
		if err != nil {
			return fmt.Errorf("%s: invalid transposition %q", m.Pos, m.Name)
		}
		st.transpose += v
		return nil
	}
	switch name {
	case "ppp":
		st.curVol = 42
		*out = append(*out, csb.OpSetVol, uint8(st.curVol))
	case "pp":
		st.curVol = 58
		*out = append(*out, csb.OpSetVol, uint8(st.curVol))
	case "p":
		st.curVol = 72
		*out = append(*out, csb.OpSetVol, uint8(st.curVol))
	case "mp":
		st.curVol = 86
		*out = append(*out, csb.OpSetVol, uint8(st.curVol))
	case "mf":
		st.curVol = 100
		*out = append(*out, csb.OpSetVol, uint8(st.curVol))
	case "f":
		st.curVol = 112
		*out = append(*out, csb.OpSetVol, uint8(st.curVol))
	case "ff":
		st.curVol = 122
		*out = append(*out, csb.OpSetVol, uint8(st.curVol))
	case "fff":
		st.curVol = 127
		*out = append(*out, csb.OpSetVol, uint8(st.curVol))
	case "staccato":
		*out = append(*out, csb.OpGate, 45)
	case "spiccato":
		*out = append(*out, csb.OpGate, 30)
	case "portato":
		*out = append(*out, csb.OpGate, 72)
	case "legato", "tenuto":
		*out = append(*out, csb.OpGate, 100)
	case "marcato":
		st.curVol = clampInt(st.curVol+10, 0, 127)
		*out = append(*out, csb.OpSetVol, uint8(st.curVol), csb.OpGate, 75)
	case "pan":
		*out = append(*out, csb.OpSetPan, parsePanByte(m.Value))
	case "vol":
		if strings.HasPrefix(m.Value, "+") || strings.HasPrefix(m.Value, "-") {
			d, err := strconv.Atoi(m.Value)
			if err != nil {
				return fmt.Errorf("%s: invalid @vol=%s", m.Pos, m.Value)
			}
			st.curVol = clampInt(st.curVol+d, 0, 127)
		} else {
			v, err := strconv.Atoi(m.Value)
			if err != nil {
				return fmt.Errorf("%s: invalid @vol=%s", m.Pos, m.Value)
			}
			st.curVol = clampInt(v, 0, 127)
		}
		*out = append(*out, csb.OpSetVol, uint8(st.curVol))
	case "delay":
		dt, err := parseModTicks(m)
		if err != nil {
			return err
		}
		if dt > 0 {
			if st.maxTicks > 0 && st.emittedTick+dt > st.maxTicks {
				dt = st.maxTicks - st.emittedTick
			}
			if dt > 0 {
				emitRestTicks(out, dt)
				st.emittedTick += dt
				st.tickPos += float64(dt)
			}
		}
	case "gate":
		v, err := strconv.Atoi(m.Value)
		if err != nil {
			return fmt.Errorf("%s: invalid @gate=%s", m.Pos, m.Value)
		}
		*out = append(*out, csb.OpGate, uint8(clampInt(v, 1, 100)))
	case "detune":
		v, err := strconv.Atoi(m.Value)
		if err != nil {
			return fmt.Errorf("%s: invalid @detune=%s", m.Pos, m.Value)
		}
		*out = append(*out, csb.OpDetune, byte(int8(clampInt(v, -128, 127))))
	case "macro":
		if len(m.Args) != 1 {
			return fmt.Errorf("%s: @macro requires 1 macro name argument", m.Pos)
		}
		if m.Args[0] == "off" || m.Args[0] == "none" {
			*out = append(*out, csb.OpMacro, 0xFF)
			return nil
		}
		mid, ok := c.macroIdx[m.Args[0]]
		if !ok {
			return fmt.Errorf("%s: unknown macro %q", m.Pos, m.Args[0])
		}
		*out = append(*out, csb.OpMacro, mid)
	case "vib":
		if len(m.Args) != 3 {
			return fmt.Errorf("%s: @vib requires 3 arguments (delay, rate, depth)", m.Pos)
		}
		del, err1 := strconv.Atoi(strings.TrimSuffix(m.Args[0], "t"))
		rat, err2 := strconv.Atoi(strings.TrimSuffix(m.Args[1], "t"))
		dep, err3 := strconv.Atoi(m.Args[2])
		if err1 != nil || err2 != nil || err3 != nil {
			return fmt.Errorf("%s: invalid @vib arguments %v", m.Pos, m.Args)
		}
		*out = append(*out, csb.OpVibrato, uint8(clampInt(del, 0, 255)), uint8(clampInt(rat, 1, 255)), byte(int8(clampInt(dep, -127, 127))))
	case "curve", "crescendo", "diminuendo", "fade_in", "fade_out":
		// Handled by sweep/envelope callers or reserved.
	default:
		return fmt.Errorf("%s: unknown modifier @%s", m.Pos, m.Name)
	}
	return nil
}

func isGateMod(name string) bool {
	switch strings.ToLower(name) {
	case "staccato", "spiccato", "portato", "marcato", "gate":
		return true
	}
	return false
}

func parseModTicks(m Modifier) (int, error) {
	raw := strings.TrimSuffix(m.Value, "t")
	v, err := strconv.Atoi(raw)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("%s: invalid @delay=%q", m.Pos, m.Value)
	}
	return v, nil
}

func parseCurve(v string) uint8 {
	switch strings.ToLower(v) {
	case "lin", "linear":
		return csb.CurveLinear
	case "hyper", "hyperbolic":
		return csb.CurveHyper
	default:
		return csb.CurveExp
	}
}

func parseHzOrPitch(s string) (float64, error) {
	if p, ok := ParsePitch(s); ok {
		return csb.NoteToFreqHz(p), nil
	}
	lo := strings.ToLower(s)
	if strings.HasSuffix(lo, "hz") {
		return strconv.ParseFloat(strings.TrimSuffix(lo, "hz"), 64)
	}
	return strconv.ParseFloat(s, 64)
}

func encodeLFOHz(enabled bool, hz float64) uint8 {
	if !enabled || hz <= 0 {
		return 0
	}
	// YM2612 LFO table: 3.98, 5.56, 6.02, 6.37, 6.88, 9.63, 48.1, 72.2 Hz.
	rates := [8]float64{3.98, 5.56, 6.02, 6.37, 6.88, 9.63, 48.1, 72.2}
	best := 0
	bestDist := math.Abs(hz - rates[0])
	for i := 1; i < 8; i++ {
		if d := math.Abs(hz - rates[i]); d < bestDist {
			bestDist = d
			best = i
		}
	}
	return 0x08 | uint8(best)
}

func computeSplitHashes(b *csb.Bank) (patchHash, structHash [32]byte) {
	ph := sha256.New()
	for _, p := range b.FMPatches {
		_, _ = ph.Write(p.Regs[:])
		_, _ = ph.Write([]byte{p.FBAlg, p.PanAMSPMS, p.CarrierMask, p.DefaultMacro})
	}
	for _, p := range b.PSGPatches {
		_, _ = ph.Write([]byte{p.VolMacro, p.PitchMacro, p.ArpMacro, p.NoiseMode, p.Flags})
	}
	for _, m := range b.Macros {
		_, _ = ph.Write([]byte{m.Target, m.Rate, m.LoopPoint, uint8(len(m.Steps))})
		for _, s := range m.Steps {
			_, _ = ph.Write([]byte{byte(s)})
		}
	}
	copy(patchHash[:], ph.Sum(nil))

	sh := sha256.New()
	for _, s := range b.Songs {
		var hdr [8]byte
		hdr[0], hdr[1] = s.ClockMode, s.TimerB
		binary.LittleEndian.PutUint16(hdr[2:4], s.BPM)
		hdr[4], hdr[5], hdr[6] = s.TicksPerBeat, s.BeatsPerBar, s.LFO
		_, _ = sh.Write(hdr[:])
		for ch := 0; ch < csb.ChannelCount; ch++ {
			_, _ = sh.Write([]byte{byte(ch)})
			_, _ = sh.Write(s.Tracks[ch])
		}
	}
	for _, fx := range b.SFX {
		_, _ = sh.Write([]byte{fx.Priority, uint8(len(fx.Lanes))})
		for _, l := range fx.Lanes {
			_, _ = sh.Write([]byte{l.Class})
			_, _ = sh.Write(l.Data)
		}
	}
	for _, sm := range b.Samples {
		_, _ = sh.Write([]byte{sm.Codec, byte(sm.SampleRate), byte(sm.SampleRate >> 8)})
		_, _ = sh.Write(sm.Data)
	}
	copy(structHash[:], sh.Sum(nil))
	return patchHash, structHash
}

// EmitGoConstants generates typed Go ID constants for compiled songs and SFX cues.
func (r *CompileResult) EmitGoConstants(pkgName string) string {
	if pkgName == "" {
		pkgName = "main"
	}
	var sb strings.Builder
	sb.WriteString("// Code generated by chibiten audio bake; DO NOT EDIT.\n\n")
	sb.WriteString("package " + pkgName + "\n\n")
	if len(r.SongNames) > 0 {
		sb.WriteString("const (\n")
		for i, name := range r.SongNames {
			fmt.Fprintf(&sb, "\tBGM%s uint8 = %d\n", toPascalIdent(name), i)
		}
		sb.WriteString(")\n\n")
	}
	if len(r.SFXNames) > 0 {
		sb.WriteString("const (\n")
		for i, name := range r.SFXNames {
			fmt.Fprintf(&sb, "\tSFX%s uint8 = %d\n", toPascalIdent(name), i)
		}
		sb.WriteString(")\n")
	}
	return sb.String()
}

func toPascalIdent(s string) string {
	var sb strings.Builder
	capNext := true
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if capNext {
				sb.WriteRune(unicode.ToUpper(r))
				capNext = false
			} else {
				sb.WriteRune(r)
			}
		} else {
			capNext = true
		}
	}
	if sb.Len() == 0 {
		return "Track"
	}
	return sb.String()
}

func decodeWAVToMonoU8(raw []byte) ([]byte, int, error) {
	if len(raw) < 44 || string(raw[0:4]) != "RIFF" || string(raw[8:12]) != "WAVE" {
		return nil, 0, fmt.Errorf("not a valid RIFF/WAVE file")
	}
	var channels, bitsPerSample uint16
	var sampleRate uint32
	var pcmData []byte
	for off := 12; off+8 <= len(raw); {
		id := string(raw[off : off+4])
		size := int(binary.LittleEndian.Uint32(raw[off+4 : off+8]))
		off += 8
		if off+size > len(raw) {
			size = len(raw) - off
		}
		switch id {
		case "fmt ":
			if size >= 16 {
				audioFmt := binary.LittleEndian.Uint16(raw[off : off+2])
				if audioFmt != 1 {
					return nil, 0, fmt.Errorf("unsupported WAV format %d (want uncompressed PCM=1)", audioFmt)
				}
				channels = binary.LittleEndian.Uint16(raw[off+2 : off+4])
				sampleRate = binary.LittleEndian.Uint32(raw[off+4 : off+8])
				bitsPerSample = binary.LittleEndian.Uint16(raw[off+14 : off+16])
			}
		case "data":
			pcmData = raw[off : off+size]
		}
		off += size
		if size&1 != 0 {
			off++
		}
	}
	if len(pcmData) == 0 || channels == 0 || sampleRate == 0 {
		return nil, 0, fmt.Errorf("WAV missing fmt or data chunk")
	}
	ch := int(channels)
	switch bitsPerSample {
	case 8:
		frames := len(pcmData) / ch
		out := make([]byte, frames)
		for i := 0; i < frames; i++ {
			sum := 0
			for c := 0; c < ch; c++ {
				sum += int(pcmData[i*ch+c])
			}
			out[i] = uint8(sum / ch)
		}
		return out, int(sampleRate), nil
	case 16:
		frameBytes := ch * 2
		frames := len(pcmData) / frameBytes
		out := make([]byte, frames)
		for i := 0; i < frames; i++ {
			sum := 0
			for c := 0; c < ch; c++ {
				s := int(int16(binary.LittleEndian.Uint16(pcmData[i*frameBytes+c*2:])))
				sum += s
			}
			avg := sum / ch
			u8 := clampInt((avg>>8)+128, 0, 255)
			out[i] = uint8(u8)
		}
		return out, int(sampleRate), nil
	default:
		return nil, 0, fmt.Errorf("unsupported WAV bit depth %d (want 8 or 16)", bitsPerSample)
	}
}

func resampleU8(src []byte, srcRate, dstRate int) []byte {
	if len(src) == 0 || srcRate <= 0 || dstRate <= 0 || srcRate == dstRate {
		return src
	}
	outLen := int(math.Round(float64(len(src)) * float64(dstRate) / float64(srcRate)))
	if outLen < 1 {
		outLen = 1
	}
	out := make([]byte, outLen)
	ratio := float64(srcRate) / float64(dstRate)
	for i := 0; i < outLen; i++ {
		pos := float64(i) * ratio
		idx := int(pos)
		frac := pos - float64(idx)
		if idx >= len(src)-1 {
			out[i] = src[len(src)-1]
		} else {
			v := float64(src[idx])*(1.0-frac) + float64(src[idx+1])*frac
			out[i] = uint8(clampInt(int(math.Round(v)), 0, 255))
		}
	}
	return out
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
