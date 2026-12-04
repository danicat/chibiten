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

package compiler

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/internal/arch/m68k"
	"github.com/danicat/chibiten/internal/arch/z80"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/ir"
	"github.com/danicat/chibiten/internal/rom"
)

// segaCDMainWRAMBudget is Mega Drive WRAM available to a Sega CD Main-CPU game
// between $FF0080 (after vblank_count, ISRs, and the Word RAM handoff trampoline)
// and $FFFC00 (below the BIOS interrupt jump table).
const segaCDMainWRAMBudget = rom.SegaCDInitialSSP - rom.SegaCDWRAMDataStart

func buildSegaCD(cfg BuildConfig, patterns ...string) (*BuildResult, error) {
	if cfg.SegaCDBIOSPath != "" && cfg.SegaCDSecurityBlockPath != "" {
		return nil, fmt.Errorf("compiler: specify either SegaCDBIOSPath or SegaCDSecurityBlockPath, not both")
	}

	layout, err := NormalizeSegaCDLayout(cfg.SegaCDLayout)
	if err != nil {
		return nil, err
	}

	flags := cfg.BuildFlags
	if len(flags) == 0 {
		flags = []string{"-tags=chibiten_md,chibiten_scd,chibiten_console,chibiten_target_scd,chibiten_cpu_m68k"}
	}
	wramBudget := cfg.WRAMBudget
	if wramBudget == 0 {
		wramBudget = segaCDMainWRAMBudget
	}

	roots, err := loadPackages(cfg.Dir, flags, patterns...)
	if err != nil {
		return nil, err
	}

	checkRes, err := checker.CheckPackages(checker.Config{
		Dir:        cfg.Dir,
		BuildFlags: flags,
		WRAMBudget: wramBudget,
	}, roots)
	if err != nil {
		return nil, fmt.Errorf("compiler: strict hardware go check (segacd) failed:\n%w", err)
	}
	if !hasMainPackage(roots) {
		return nil, fmt.Errorf("compiler: segacd build requires a main package with func main()")
	}

	var runtimePkgs []*packages.Package
	if checkRes.UsesEbitenSubset {
		runtimePkgs, err = loadPackages(cfg.Dir, flags, "github.com/danicat/chibiten/internal/ebitenrt")
		if err != nil {
			return nil, fmt.Errorf("compiler: failed to load ebiten runtime: %w", err)
		}
		for _, rp := range runtimePkgs {
			if len(rp.Errors) > 0 {
				return nil, fmt.Errorf("compiler: ebiten runtime package %s load error: %s", rp.PkgPath, rp.Errors[0].Error())
			}
		}
	}

	prog, err := ir.LowerPackages(ir.LowerConfig{
		Target:        "segacd",
		Dir:           cfg.Dir,
		BuildFlags:    flags,
		RuntimePkgs:   runtimePkgs,
		DirectiveBake: checkRes.DirectiveBake,
	}, roots)
	if err != nil {
		return nil, fmt.Errorf("compiler: segacd IR lowering failed: %w", err)
	}
	if len(prog.Units) < 1 || prog.Units[0] == nil || prog.Units[0].Arch != ir.ArchM68k {
		return nil, fmt.Errorf("compiler: expected primary Sega CD Main 68000 CPUUnit, got %d units", len(prog.Units))
	}
	unit := prog.Units[0]
	if unit.Entry == nil {
		return nil, fmt.Errorf("compiler: missing entry function (expected package main with func main())")
	}

	if err := ir.OptimizeProgram(prog); err != nil {
		return nil, fmt.Errorf("compiler: segacd IR optimization failed: %w", err)
	}

	// Embed any Z80 coprocessor CPUUnits lowered from z80.Launch(...).
	var z80Images []*z80.LinkedImage
	if len(prog.Units) > 1 {
		roByName := make(map[string]*ir.Global, len(unit.Rodata))
		for _, g := range unit.Rodata {
			if g != nil {
				roByName[g.Name] = g
			}
		}
		for _, sub := range prog.Units[1:] {
			if sub == nil || sub.Arch != ir.ArchZ80 {
				return nil, fmt.Errorf("compiler: unsupported coprocessor CPUUnit %v in Sega CD build", sub)
			}
			zcu, err := z80.CompileUnit(sub)
			if err != nil {
				return nil, fmt.Errorf("compiler: embedded Z80 unit %s codegen failed: %w", sub.Name, err)
			}
			zimg, err := z80.Link(zcu)
			if err != nil {
				return nil, fmt.Errorf("compiler: embedded Z80 unit %s link failed: %w", sub.Name, err)
			}
			blobGlob := roByName[sub.EmbeddedBlobSym]
			strGlob := roByName[sub.EmbeddedStrSym]
			if blobGlob == nil && strGlob == nil {
				// Dead branch (e.g. z80.Launch guarded by !target.IsSegaCD) was DCE'd.
				continue
			}
			if blobGlob == nil || strGlob == nil {
				return nil, fmt.Errorf("compiler: missing host .rodata symbols (%s, %s) for embedded Z80 unit %s",
					sub.EmbeddedBlobSym, sub.EmbeddedStrSym, sub.Name)
			}
			blobGlob.InitData = append([]byte(nil), zimg.Binary...)
			blobGlob.Type = ir.ArrayType(ir.U8Type, uint32(len(zimg.Binary)))
			if len(strGlob.InitData) < 8 {
				strGlob.InitData = make([]byte, 8)
			}
			binary.BigEndian.PutUint32(strGlob.InitData[4:8], uint32(len(zimg.Binary)))
			z80Images = append(z80Images, zimg)
		}
		if err := ir.LayoutUnit(unit); err != nil {
			return nil, fmt.Errorf("compiler: re-layout after Z80 embedding failed: %w", err)
		}
	}

	compiled, err := m68k.CompileUnit(unit)
	if err != nil {
		return nil, fmt.Errorf("compiler: Sega CD Main 68000 codegen failed: %w", err)
	}

	var mainBin []byte
	if layout == SegaCDLayoutWRAM {
		mainBin, err = rom.BuildSegaCDMainWRAMBinary(rom.SegaCDMainConfig{
			Unit: compiled,
		})
	} else {
		mainBin, err = rom.BuildSegaCDMainBinary(rom.SegaCDMainConfig{
			Unit: compiled,
		})
	}
	if err != nil {
		return nil, fmt.Errorf("compiler: Sega CD MAIN.BIN link (%s layout) failed: %w", layout, err)
	}

	var spBinary []byte
	if strings.TrimSpace(cfg.SegaCDSubPackage) != "" {
		spBinary, err = buildSegaCDSubProgram(cfg.Dir, cfg.SegaCDSubPackage, cfg.SegaCDSubRaw)
		if err != nil {
			return nil, err
		}
	}

	var secBlock []byte
	if strings.TrimSpace(cfg.SegaCDSecurityBlockPath) != "" {
		secBlock, err = os.ReadFile(cfg.SegaCDSecurityBlockPath)
		if err != nil {
			return nil, fmt.Errorf("compiler: read Sega CD security block %q: %w", cfg.SegaCDSecurityBlockPath, err)
		}
	}

	var extraFiles []rom.ISOFile
	if strings.TrimSpace(cfg.SegaCDDataDir) != "" {
		extraFiles, err = loadSegaCDDataDir(cfg.SegaCDDataDir)
		if err != nil {
			return nil, err
		}
	}

	romMeta := checkRes.ROMMetadata
	title := cfg.Title
	if !cfg.TitleExplicit && title == "" {
		title = romMeta.Title
	}
	overseasTitle := cfg.OverseasTitle
	if overseasTitle == "" {
		overseasTitle = romMeta.OverseasTitle
	}
	copyright := cfg.Copyright
	if copyright == "" {
		copyright = romMeta.Copyright
	}
	serial := cfg.Serial
	if serial == "" {
		serial = romMeta.Serial
	}
	region := cfg.SegaCDRegion
	if region == "" {
		region = cfg.Region
	}
	if region == "" {
		region = romMeta.Region
	}
	if region == "" {
		region = "us"
	}

	isoBytes, err := rom.BuildSegaCDISO(rom.SegaCDConfig{
		Title:         title,
		DomesticTitle: title,
		OverseasTitle: overseasTitle,
		Copyright:     copyright,
		Serial:        serial,
		Region:        region,
		MainProgram:   mainBin,
		SPBinary:      spBinary,
		Files:         extraFiles,
		SecurityBlock: secBlock,
		BIOSPath:      cfg.SegaCDBIOSPath,
	})
	if err != nil {
		return nil, fmt.Errorf("compiler: Sega CD ISO packaging failed: %w", err)
	}

	var firstZ80 *z80.LinkedImage
	if len(z80Images) > 0 {
		firstZ80 = z80Images[0]
	}

	wordRAMUsed := len(mainBin)
	if layout == SegaCDLayoutWRAM {
		wordRAMUsed = 0
	}

	return &BuildResult{
		Target:       TargetSegaCD,
		SegaCDLayout: layout,
		ROM:          isoBytes,
		WordRAMUsed:  wordRAMUsed,
		MainBinSize:  len(mainBin),
		CheckResult:  checkRes,
		Program:      prog,
		CompiledUnit: compiled,
		Z80Image:     firstZ80,
		Z80Images:    z80Images,
	}, nil
}

// buildSegaCDSubProgram compiles a Go package targeting the Sega CD Sub-CPU
// 68000 (PRG RAM $006000..$07FFFF).
//
// When raw == false (default -cd-sub), the compiled Go package extends the
// built-in SP dispatcher at SegaCDSubExtendBase ($007840+), preserving all
// built-in disc/audio/SRAM/PCM/ASIC commands while routing custom IPC commands
// (0x8000+) to main.HandleCommand (or main.main) and idle ticks to main.Tick.
//
// When raw == true (-cd-sub-raw), the compiled Go package replaces the entire
// Sub-CPU SP at $006000 with a bare-metal module header + user call table.
func buildSegaCDSubProgram(dir, subPkg string, raw bool) ([]byte, error) {
	subFlags := []string{"-tags=chibiten_scd_sub,chibiten_console,chibiten_target_scd,chibiten_cpu_sub68k"}
	roots, err := loadPackages(dir, subFlags, subPkg)
	if err != nil {
		return nil, fmt.Errorf("compiler: load Sega CD Sub-CPU package %q: %w", subPkg, err)
	}
	checkRes, err := checker.CheckPackages(checker.Config{
		Dir:        dir,
		BuildFlags: subFlags,
		WRAMBudget: checker.DefaultSegaCDSubPRGRAMBudget,
	}, roots)
	if err != nil {
		return nil, fmt.Errorf("compiler: strict hardware go check (sub68k) failed:\n%w", err)
	}
	if !hasMainPackage(roots) {
		return nil, fmt.Errorf("compiler: Sega CD Sub-CPU package %q must be package main with func main()", subPkg)
	}

	prog, err := ir.LowerPackages(ir.LowerConfig{
		Target:        "sub68k",
		Dir:           dir,
		BuildFlags:    subFlags,
		DirectiveBake: checkRes.DirectiveBake,
	}, roots)
	if err != nil {
		return nil, fmt.Errorf("compiler: sub68k IR lowering failed: %w", err)
	}
	if len(prog.Units) != 1 || prog.Units[0] == nil || prog.Units[0].Arch != ir.ArchSub68k {
		return nil, fmt.Errorf("compiler: expected 1 ArchSub68k CPUUnit, got %d", len(prog.Units))
	}

	subUnit := prog.Units[0]
	var handleCmdSym, tickSym string
	if !raw {
		// Keep optional main.HandleCommand and main.Tick alive through IR DCE/inlining.
		for _, fn := range subUnit.Funcs {
			if fn == nil {
				continue
			}
			switch fn.Name {
			case "main.HandleCommand":
				if len(fn.Params) != 0 || len(fn.Results) != 0 {
					return nil, fmt.Errorf("compiler: Sub-CPU hook %s must have signature func()", fn.Name)
				}
				handleCmdSym = fn.Name
				subUnit.InitFuncs = append(subUnit.InitFuncs, fn)
			case "main.Tick":
				if len(fn.Params) != 0 || len(fn.Results) != 0 {
					return nil, fmt.Errorf("compiler: Sub-CPU hook %s must have signature func()", fn.Name)
				}
				tickSym = fn.Name
				subUnit.InitFuncs = append(subUnit.InitFuncs, fn)
			}
		}
	}

	if err := ir.OptimizeProgram(prog); err != nil {
		return nil, fmt.Errorf("compiler: sub68k IR optimization failed: %w", err)
	}
	cu, err := m68k.CompileUnit(subUnit)
	if err != nil {
		return nil, fmt.Errorf("compiler: sub68k codegen failed: %w", err)
	}

	if !raw {
		return linkSegaCDSubExtended(cu, handleCmdSym, tickSym)
	}

	// Bare-metal (-cd-sub-raw): standard Sega CD SP header + minimal stub jumping to linked main().
	stub, entryPatchOff, bssBaseOff, bssCountOff, err := emitSubCPUHeaderStub(cu.BSSSize > 0)
	if err != nil {
		return nil, err
	}
	codeBase := rom.SegaCDSPBase + uint32(len(stub))
	linked, err := m68k.LinkWithConfig(cu, m68k.LinkConfig{
		CodeBase:        codeBase,
		CodeMaxEnd:      rom.SegaCDPRGRAMSize,
		SingleRegionRAM: true,
	})
	if err != nil {
		return nil, fmt.Errorf("compiler: sub68k link failed: %w", err)
	}

	if linked.BSSSize > 0 {
		binary.BigEndian.PutUint32(stub[bssBaseOff:bssBaseOff+4], linked.WRAMBSSBase)
		binary.BigEndian.PutUint32(stub[bssCountOff:bssCountOff+4], linked.BSSSize/2)
	}
	binary.BigEndian.PutUint32(stub[entryPatchOff:entryPatchOff+4], linked.EntryAddr)

	payloadEnd := linked.ROMDataBase + uint32(len(linked.Data))
	out := make([]byte, payloadEnd-rom.SegaCDSPBase)
	copy(out[0:], stub)
	copy(out[linked.CodeBase-rom.SegaCDSPBase:], linked.Code)
	copy(out[linked.RodataBase-rom.SegaCDSPBase:], linked.Rodata)
	copy(out[linked.ROMDataBase-rom.SegaCDSPBase:], linked.Data)
	return out, nil
}

func linkSegaCDSubExtended(cu *m68k.CompiledUnit, handleCmdSym, tickSym string) ([]byte, error) {
	linked, err := m68k.LinkWithConfig(cu, m68k.LinkConfig{
		CodeBase:        rom.SegaCDSubExtendBase,
		CodeMaxEnd:      rom.SegaCDPRGRAMSize,
		SingleRegionRAM: true,
	})
	if err != nil {
		return nil, fmt.Errorf("compiler: sub68k extended link failed: %w", err)
	}

	hooks := rom.SegaCDSPHooks{
		BSSBase: linked.WRAMBSSBase,
		BSSSize: linked.BSSSize,
	}
	if handleCmdSym != "" {
		sym, ok := cu.Symbols[handleCmdSym]
		if !ok {
			return nil, fmt.Errorf("compiler: Sub-CPU hook symbol %q missing after codegen", handleCmdSym)
		}
		hooks.CmdAddr = linked.CodeBase + sym.Offset
	}
	if tickSym != "" {
		sym, ok := cu.Symbols[tickSym]
		if !ok {
			return nil, fmt.Errorf("compiler: Sub-CPU hook symbol %q missing after codegen", tickSym)
		}
		hooks.TickAddr = linked.CodeBase + sym.Offset
	}
	if hooks.CmdAddr != 0 || hooks.TickAddr != 0 {
		// User defined HandleCommand and/or Tick: run main() once during SP_INIT.
		hooks.InitAddr = linked.EntryAddr
	} else {
		// User only defined main(): invoke main() for unrecognized / 0x8000+ IPC commands.
		hooks.CmdAddr = linked.EntryAddr
	}

	baseSP, err := rom.BuildDefaultSegaCDSPWithHooks(hooks)
	if err != nil {
		return nil, fmt.Errorf("compiler: build extendable SP dispatcher: %w", err)
	}
	if rom.SegaCDSPBase+uint32(len(baseSP)) > rom.SegaCDSubExtendBase {
		return nil, fmt.Errorf("compiler: built-in SP size (%d B) overlaps extended Sub-CPU base 0x%X", len(baseSP), rom.SegaCDSubExtendBase)
	}

	payloadEnd := linked.ROMDataBase + uint32(len(linked.Data))
	out := make([]byte, payloadEnd-rom.SegaCDSPBase)
	copy(out[0:], baseSP)
	copy(out[linked.CodeBase-rom.SegaCDSPBase:], linked.Code)
	copy(out[linked.RodataBase-rom.SegaCDSPBase:], linked.Rodata)
	copy(out[linked.ROMDataBase-rom.SegaCDSPBase:], linked.Data)
	return out, nil
}

func emitSubCPUHeaderStub(hasBSS bool) (stub []byte, entryPatchOff, bssBaseOff, bssCountOff int, err error) {
	e := m68k.NewEmitter()

	// Standard 32-byte Sega CD SP module header at $006000..$00601F.
	_ = e.EmitBytes([]byte("MAIN       \x00"))
	_ = e.EmitWord(0x0100)
	_ = e.EmitWord(0x0000)
	_ = e.EmitLong(0x00000000)
	_ = e.EmitLong(0x00000000)
	_ = e.EmitLong(0x00000020)
	_ = e.EmitLong(0x00000000)

	tableOff := e.PC()
	_ = e.EmitWord(0) // SP_INIT
	_ = e.EmitWord(0) // SP_MAIN
	_ = e.EmitWord(0) // SP_INT2
	_ = e.EmitWord(0) // SP_USER
	_ = e.EmitWord(0) // Terminator

	lblInit := e.NewLabel()
	lblMain := e.NewLabel()
	lblInt2 := e.NewLabel()
	lblUser := e.NewLabel()

	// SP_INIT: clear SubFlag and return.
	_ = e.Bind(lblInit)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(0x00FF800F))
	_ = e.Rts()

	// SP_INT2 & SP_USER: no-op returns.
	_ = e.Bind(lblInt2)
	_ = e.Rts()
	_ = e.Bind(lblUser)
	_ = e.Rts()

	// SP_MAIN: zero .bss (if any), call Go main.main, then RTS.
	_ = e.Bind(lblMain)
	if hasBSS {
		bssLoop := e.NewLabel()
		bssBaseOff = e.PC() + 2
		_ = e.MoveA(m68k.SizeL, m68k.Imm(0), m68k.A1)
		bssCountOff = e.PC() + 2
		_ = e.Move(m68k.SizeL, m68k.Imm(0), m68k.Dn(m68k.D0))
		_ = e.Bind(bssLoop)
		_ = e.Clr(m68k.SizeW, m68k.PostInc(m68k.A1))
		_ = e.SubQ(m68k.SizeL, 1, m68k.Dn(m68k.D0))
		_ = e.BccS(m68k.CondNE, bssLoop)
	}
	entryPatchOff = e.PC() + 2
	_ = e.Jsr(m68k.AbsL(0))
	_ = e.Rts()

	code, err := e.Bytes()
	if err != nil {
		return nil, 0, 0, 0, fmt.Errorf("compiler: sub68k SP header encode error: %w", err)
	}
	for i, lbl := range []m68k.Label{lblInit, lblMain, lblInt2, lblUser} {
		off, lerr := e.LabelOffset(lbl)
		if lerr != nil {
			return nil, 0, 0, 0, fmt.Errorf("compiler: sub68k SP label %d unresolved: %w", i, lerr)
		}
		binary.BigEndian.PutUint16(code[tableOff+i*2:tableOff+i*2+2], uint16(off-tableOff))
	}
	return code, entryPatchOff, bssBaseOff, bssCountOff, nil
}

func loadSegaCDDataDir(dir string) ([]rom.ISOFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("compiler: read Sega CD data dir %q: %w", dir, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)

	files := make([]rom.ISOFile, 0, len(names))
	for _, name := range names {
		full := filepath.Join(dir, name)
		data, err := os.ReadFile(full)
		if err != nil {
			return nil, fmt.Errorf("compiler: read Sega CD data file %q: %w", full, err)
		}
		files = append(files, rom.ISOFile{
			Name: name,
			Data: data,
		})
	}
	return files, nil
}

func cuePathForISO(isoPath string) string {
	ext := filepath.Ext(isoPath)
	if strings.EqualFold(ext, ".iso") {
		return strings.TrimSuffix(isoPath, ext) + ".cue"
	}
	return isoPath + ".cue"
}

const cddaFrameBytes = 2352

// stageSegaCDAudioTracks converts existing .wav audio tracks to 2352-byte aligned
// raw 16-bit LE stereo PCM .bin files next to the output ISO and returns relative
// filenames for GenerateCUE (required by strict CUE parsers such as ares).
func stageSegaCDAudioTracks(outDir string, tracks []string) ([]string, error) {
	if len(tracks) == 0 {
		return nil, nil
	}
	if outDir == "" {
		outDir = "."
	}
	staged := make([]string, 0, len(tracks))
	seenOut := make(map[string]string, len(tracks))
	for _, rawPath := range tracks {
		trimmed := strings.TrimSpace(rawPath)
		if trimmed == "" {
			continue
		}
		info, err := os.Stat(trimmed)
		if err != nil {
			return nil, fmt.Errorf("compiler: stat Sega CD audio track %q: %w", trimmed, err)
		}
		if info.IsDir() {
			return nil, fmt.Errorf("compiler: Sega CD audio track %q is a directory", trimmed)
		}
		data, err := os.ReadFile(trimmed)
		if err != nil {
			return nil, fmt.Errorf("compiler: read Sega CD audio track %q: %w", trimmed, err)
		}
		base := filepath.Base(trimmed)
		ext := filepath.Ext(base)
		outName := base
		payload := data
		if strings.EqualFold(ext, ".wav") {
			pcm, werr := extractWAVPCMData(data)
			if werr != nil {
				return nil, fmt.Errorf("compiler: decode WAV audio track %q: %w", trimmed, werr)
			}
			// Pad to a 2352-byte CD-DA sector boundary.
			if rem := len(pcm) % cddaFrameBytes; rem != 0 {
				padded := make([]byte, len(pcm)+(cddaFrameBytes-rem))
				copy(padded, pcm)
				pcm = padded
			}
			payload = pcm
			outName = strings.TrimSuffix(base, ext) + ".bin"
		}
		if prev, dup := seenOut[outName]; dup {
			return nil, fmt.Errorf("compiler: duplicate Sega CD audio track output %q (from %q and %q)", outName, prev, trimmed)
		}
		seenOut[outName] = trimmed
		dstPath := filepath.Join(outDir, outName)
		sameFile := false
		if dstInfo, derr := os.Stat(dstPath); derr == nil && os.SameFile(info, dstInfo) {
			sameFile = true
		}
		if !sameFile {
			if err := os.WriteFile(dstPath, payload, 0o644); err != nil {
				return nil, fmt.Errorf("compiler: write Sega CD audio track %q: %w", dstPath, err)
			}
		}
		staged = append(staged, outName)
	}
	return staged, nil
}

func extractWAVPCMData(wav []byte) ([]byte, error) {
	if len(wav) < 44 || string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return nil, fmt.Errorf("not a RIFF/WAVE file")
	}
	var (
		hasFmt  bool
		pcmData []byte
	)
	pos := 12
	for pos+8 <= len(wav) {
		chunkID := string(wav[pos : pos+4])
		chunkSize := int(binary.LittleEndian.Uint32(wav[pos+4 : pos+8]))
		dataStart := pos + 8
		if chunkSize < 0 || chunkSize > len(wav)-dataStart {
			return nil, fmt.Errorf("truncated RIFF %q chunk (%d B exceeds %d B remaining)", chunkID, chunkSize, len(wav)-dataStart)
		}
		chunk := wav[dataStart : dataStart+chunkSize]
		switch chunkID {
		case "fmt ":
			if len(chunk) < 16 {
				return nil, fmt.Errorf("invalid RIFF fmt chunk (%d B < 16)", len(chunk))
			}
			audioFmt := binary.LittleEndian.Uint16(chunk[0:2])
			channels := binary.LittleEndian.Uint16(chunk[2:4])
			sampleRate := binary.LittleEndian.Uint32(chunk[4:8])
			bitsPerSample := binary.LittleEndian.Uint16(chunk[14:16])
			if audioFmt != 1 || channels != 2 || sampleRate != 44100 || bitsPerSample != 16 {
				return nil, fmt.Errorf("WAV must be 44100 Hz 16-bit stereo PCM (got fmt=%d ch=%d rate=%d bits=%d)", audioFmt, channels, sampleRate, bitsPerSample)
			}
			hasFmt = true
		case "data":
			pcmData = chunk
		}
		pos = dataStart + chunkSize
		if chunkSize&1 != 0 {
			pos++
		}
	}
	if !hasFmt {
		return nil, fmt.Errorf("missing RIFF fmt chunk")
	}
	if pcmData == nil {
		return nil, fmt.Errorf("missing RIFF data chunk")
	}
	return pcmData, nil
}
