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

// segaCDSubPRGRAMBudget is Sub-CPU PRG-RAM available to Dual-CPU Sub-68K Go
// programs between SegaCDDualSubBase ($008080) and SegaCDDualSubStackTop
// ($080000, ~480 KB usable for code, data, bss, stack, and dynamic disc.Cache).
const segaCDSubPRGRAMBudget = rom.SegaCDDualSubStackTop - rom.SegaCDDualSubBase

var (
	segaCDSingleMainBuildFlags = []string{"-tags=chibiten_md,chibiten_scd,chibiten_console,chibiten_target_scd,chibiten_cpu_m68k"}
	segaCDDualMainBuildFlags   = []string{"-tags=chibiten_md,chibiten_scd,chibiten_console,chibiten_target_scd,chibiten_cpu_m68k,chibiten_cpu_main68k,chibiten_scd_dual_main"}
	segaCDDualSubBuildFlags    = []string{"-tags=chibiten_scd_sub,chibiten_console,chibiten_target_scd,chibiten_cpu_sub68k,chibiten_scd_dual_sub"}
)

// SegaCDDualCheckConfig configures Strict Hardware Go validation, cross-CPU
// FrameState verification, and optional exact Main-68K WRAM + Sub-68K PRG-RAM
// size profiling for a Dual-CPU Sega CD project.
type SegaCDDualCheckConfig struct {
	Dir         string
	WordRAM     string // "1m" (default) or "2m"
	MainPackage string // Main-68K Go package (e.g. "./view")
	SubPackage  string // Sub-68K Go package (e.g. "./sim")
	Profile     bool   // When true, also compile and link-check both CPUs for exact RAM profiles
}

// SegaCDDualCheckResult holds validation results and optional linked RAM
// profiles for both CPUs in a Dual-CPU Sega CD project.
type SegaCDDualCheckResult struct {
	WordRAM          string
	MainPackage      string
	SubPackage       string
	MainCheck        *checker.Result
	SubCheck         *checker.Result
	MainWRAMProfile  *SegaCDCPUProfile
	SubPRGRAMProfile *SegaCDCPUProfile
	MainCodeProfile  *CodeProfile
	SubCodeProfile   *CodeProfile
	FrameStateName   string
	FrameStateBytes  uint32
}

// CheckSegaCDDual validates both the Main-68K and Sub-68K packages of a
// Dual-CPU Sega CD project under their respective hardware build tags and RAM
// budgets. When cfg.Profile is true, it also lowers and compiles both units to
// report exact Main WRAM and Sub PRG-RAM footprints (including remaining
// Sub PRG-RAM asset cache headroom).
func CheckSegaCDDual(cfg SegaCDDualCheckConfig) (*SegaCDDualCheckResult, error) {
	wordRAM, err := NormalizeSegaCDWordRAM(cfg.WordRAM)
	if err != nil {
		return nil, err
	}
	mainPkg := strings.TrimSpace(cfg.MainPackage)
	subPkg := strings.TrimSpace(cfg.SubPackage)
	if mainPkg == "" {
		return nil, fmt.Errorf("compiler: Sega CD dual-cpu check requires main_package (set [segacd].main_package in chibiten.toml or pass -cd-main)")
	}
	if subPkg == "" {
		return nil, fmt.Errorf("compiler: Sega CD dual-cpu check requires sub_package (set [segacd].sub_package in chibiten.toml or pass -cd-sub)")
	}

	res := &SegaCDDualCheckResult{
		WordRAM:     wordRAM,
		MainPackage: mainPkg,
		SubPackage:  subPkg,
	}

	mainRoots, err := loadPackages(cfg.Dir, segaCDDualMainBuildFlags, mainPkg)
	if err != nil {
		return res, fmt.Errorf("compiler: load Sega CD Main-68K package %q: %w", mainPkg, err)
	}
	mainCheck, mainErr := checker.CheckPackages(checker.Config{
		Dir:        cfg.Dir,
		BuildFlags: segaCDDualMainBuildFlags,
		WRAMBudget: segaCDMainWRAMBudget,
	}, mainRoots)
	res.MainCheck = mainCheck

	subRoots, err := loadPackages(cfg.Dir, segaCDDualSubBuildFlags, subPkg)
	if err != nil {
		return res, fmt.Errorf("compiler: load Sega CD Sub-68K package %q: %w", subPkg, err)
	}
	subCheck, subErr := checker.CheckPackages(checker.Config{
		Dir:        cfg.Dir,
		BuildFlags: segaCDDualSubBuildFlags,
		WRAMBudget: segaCDSubPRGRAMBudget,
	}, subRoots)
	res.SubCheck = subCheck

	if mainErr != nil {
		return res, fmt.Errorf("compiler: strict hardware go check (segacd dual-cpu main68k %q) failed:\n%w", mainPkg, mainErr)
	}
	if subErr != nil {
		return res, fmt.Errorf("compiler: strict hardware go check (segacd dual-cpu sub68k %q) failed:\n%w", subPkg, subErr)
	}
	if !hasMainPackage(mainRoots) {
		return res, fmt.Errorf("compiler: Sega CD dual-cpu main_package %q must be package main with func main()", mainPkg)
	}
	if !hasMainPackage(subRoots) {
		return res, fmt.Errorf("compiler: Sega CD dual-cpu sub_package %q must be package main with func main()", subPkg)
	}

	frameName, frameBytes, err := checkSegaCDDualFrameState(mainCheck.Packages, subCheck.Packages)
	if err != nil {
		return res, err
	}
	res.FrameStateName = frameName
	res.FrameStateBytes = frameBytes

	if !cfg.Profile {
		return res, nil
	}

	mainCompiled, err := compileSegaCDMainUnit(cfg.Dir, segaCDDualMainBuildFlags, mainRoots, mainCheck, true)
	if err != nil {
		return res, err
	}
	mainProf, err := computeMainWRAMProfile(mainCompiled.compiled, segaCDMainWRAMBudget)
	if err != nil {
		return res, err
	}
	res.MainWRAMProfile = mainProf
	res.MainCodeProfile = ProfileM68kUnit(mainCompiled.compiled, mainCompiled.prog)

	subCompiled, err := compileSegaCDDualSubUnit(cfg.Dir, segaCDDualSubBuildFlags, subRoots, subCheck)
	if err != nil {
		return res, err
	}
	res.SubCodeProfile = ProfileM68kUnit(subCompiled.compiled, subCompiled.prog)
	_, subStats, subLinkErr := rom.BuildSegaCDSubBinary(rom.SegaCDSubConfig{
		Unit: subCompiled.compiled,
	})
	if subLinkErr != nil {
		if prof, perr := computeSubPRGRAMProfile(subCompiled.compiled, rom.SegaCDDualSubBase, rom.SegaCDDualSubStackTop, rom.SegaCDDualSubMinStack); perr == nil {
			res.SubPRGRAMProfile = prof
		}
		return res, fmt.Errorf("compiler: Sega CD Sub-68K PRG-RAM link failed: %w", subLinkErr)
	}
	subProf := subPRGRAMProfileFromStats(subStats)
	res.SubPRGRAMProfile = subProf

	if mainProf.HeadroomBytes < 0 {
		return res, fmt.Errorf("compiler: Sega CD Main-68K WRAM footprint (%d B) exceeds %d B budget by %d B",
			mainProf.TotalBytes, mainProf.BudgetBytes, -mainProf.HeadroomBytes)
	}
	if subProf.HeadroomBytes < 0 {
		return res, fmt.Errorf("compiler: Sega CD Sub-68K PRG-RAM footprint (%d B) exceeds %d B budget by %d B",
			subProf.TotalBytes, subProf.BudgetBytes, -subProf.HeadroomBytes)
	}
	return res, nil
}

// checkSegaCDDualFrameState validates the shared FrameState struct across both
// Main-68K and Sub-68K packages using checker.CheckFrameStateType and confirms
// bit-for-bit identical 68000 field layouts on both CPUs.
func checkSegaCDDualFrameState(mainPkgs, subPkgs []*packages.Package) (string, uint32, error) {
	mainType, mainPos, err := checker.FindSegaCDFrameStateType(mainPkgs)
	if err != nil {
		return "", 0, fmt.Errorf("compiler: Sega CD Main-68K FrameState discovery failed: %w", err)
	}
	subType, subPos, err := checker.FindSegaCDFrameStateType(subPkgs)
	if err != nil {
		return "", 0, fmt.Errorf("compiler: Sega CD Sub-68K FrameState discovery failed: %w", err)
	}
	if mainType == nil && subType == nil {
		return "", 0, nil
	}
	if mainType != nil && subType == nil {
		return "", 0, fmt.Errorf("compiler: Sega CD dual-cpu mismatch: Main-68K uses FrameState %s (%s), but Sub-68K has no segacd.RunSub[F] call", mainType.String(), mainPos)
	}
	if mainType == nil && subType != nil {
		return "", 0, fmt.Errorf("compiler: Sega CD dual-cpu mismatch: Sub-68K uses FrameState %s (%s), but Main-68K has no segacd.RunMain[F] call", subType.String(), subPos)
	}

	mainLayout, err := checker.CheckFrameStateType(mainType, 0)
	if err != nil {
		return "", 0, fmt.Errorf("compiler: invalid Sega CD Main-68K FrameState (%s): %w", mainPos, err)
	}
	subLayout, err := checker.CheckFrameStateType(subType, 0)
	if err != nil {
		return "", 0, fmt.Errorf("compiler: invalid Sega CD Sub-68K FrameState (%s): %w", subPos, err)
	}
	if err := compareFrameLayouts(mainLayout, mainPos.String(), subLayout, subPos.String()); err != nil {
		return "", 0, err
	}
	return mainLayout.TypeName, mainLayout.Size, nil
}

func compareFrameLayouts(mainL checker.FrameLayout, mainPos string, subL checker.FrameLayout, subPos string) error {
	if mainL.TypeName != subL.TypeName {
		return fmt.Errorf("compiler: Sega CD FrameState type mismatch between Main-68K (%s at %s) and Sub-68K (%s at %s)",
			mainL.TypeName, mainPos, subL.TypeName, subPos)
	}
	if mainL.Size != subL.Size || mainL.Align != subL.Align || len(mainL.Fields) != len(subL.Fields) {
		return fmt.Errorf("compiler: Sega CD FrameState %s 68000 layout mismatch between Main-68K (%d B, align %d, %d fields at %s) and Sub-68K (%d B, align %d, %d fields at %s)",
			mainL.TypeName, mainL.Size, mainL.Align, len(mainL.Fields), mainPos, subL.Size, subL.Align, len(subL.Fields), subPos)
	}
	for i := range mainL.Fields {
		mf := mainL.Fields[i]
		sf := subL.Fields[i]
		if mf != sf {
			return fmt.Errorf("compiler: Sega CD FrameState %s field #%d layout mismatch between Main-68K (%+v at %s) and Sub-68K (%+v at %s)",
				mainL.TypeName, i, mf, mainPos, sf, subPos)
		}
	}
	return nil
}

type compiledMainResult struct {
	prog      *ir.Program
	compiled  *m68k.CompiledUnit
	z80Images []*z80.LinkedImage
}

type compiledSubResult struct {
	prog     *ir.Program
	compiled *m68k.CompiledUnit
}

func compileSegaCDMainUnit(dir string, flags []string, roots []*packages.Package, checkRes *checker.Result, optimizeForSize bool) (*compiledMainResult, error) {
	var runtimePkgs []*packages.Package
	if checkRes.UsesEbitenSubset {
		var err error
		runtimePkgs, err = loadPackages(dir, flags, "github.com/danicat/chibiten/internal/ebitenrt")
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
		Dir:           dir,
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

	if optimizeForSize {
		unit.OptimizeForSize = true
	}
	if err := ir.OptimizeProgram(prog); err != nil {
		return nil, fmt.Errorf("compiler: segacd IR optimization failed: %w", err)
	}

	z80Images, err := embedSegaCDZ80Units(prog, unit)
	if err != nil {
		return nil, err
	}

	compiled, err := m68k.CompileUnit(unit)
	if err != nil {
		return nil, fmt.Errorf("compiler: Sega CD Main 68000 codegen failed: %w", err)
	}
	return &compiledMainResult{
		prog:      prog,
		compiled:  compiled,
		z80Images: z80Images,
	}, nil
}

func compileSegaCDDualSubUnit(dir string, flags []string, roots []*packages.Package, checkRes *checker.Result) (*compiledSubResult, error) {
	prog, err := ir.LowerPackages(ir.LowerConfig{
		Target:        "sub68k",
		Dir:           dir,
		BuildFlags:    flags,
		DirectiveBake: checkRes.DirectiveBake,
	}, roots)
	if err != nil {
		return nil, fmt.Errorf("compiler: sub68k IR lowering failed: %w", err)
	}
	if len(prog.Units) != 1 || prog.Units[0] == nil || prog.Units[0].Arch != ir.ArchSub68k {
		return nil, fmt.Errorf("compiler: expected 1 ArchSub68k CPUUnit, got %d", len(prog.Units))
	}
	if prog.Units[0].Entry == nil {
		return nil, fmt.Errorf("compiler: missing Sub-CPU entry function (expected package main with func main())")
	}
	if err := ir.OptimizeProgram(prog); err != nil {
		return nil, fmt.Errorf("compiler: sub68k IR optimization failed: %w", err)
	}
	cu, err := m68k.CompileUnit(prog.Units[0])
	if err != nil {
		return nil, fmt.Errorf("compiler: sub68k codegen failed: %w", err)
	}
	return &compiledSubResult{
		prog:     prog,
		compiled: cu,
	}, nil
}

func embedSegaCDZ80Units(prog *ir.Program, unit *ir.CPUUnit) ([]*z80.LinkedImage, error) {
	if len(prog.Units) <= 1 {
		return nil, nil
	}
	roByName := make(map[string]*ir.Global, len(unit.Rodata))
	for _, g := range unit.Rodata {
		if g != nil {
			roByName[g.Name] = g
		}
	}
	var z80Images []*z80.LinkedImage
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
	return z80Images, nil
}

func computeMainWRAMProfile(cu *m68k.CompiledUnit, budget uint32) (*SegaCDCPUProfile, error) {
	var hblankReserve uint32
	if cu.HBlankSymbol != "" {
		hblankReserve = 16
	}
	linked, err := m68k.LinkWithConfig(cu, m68k.LinkConfig{
		CodeBase:        rom.SegaCDWRAMDataStart + hblankReserve,
		SingleRegionRAM: true,
	})
	if err != nil {
		return nil, fmt.Errorf("compiler: profile Main-68K WRAM layout: %w", err)
	}
	imageBytes := linked.ImageEnd - rom.SegaCDWRAMDataStart
	total := imageBytes + cu.StackBytes
	return &SegaCDCPUProfile{
		CodeBytes:     uint32(len(linked.Code)),
		RodataBytes:   uint32(len(linked.Rodata)),
		DataBytes:     linked.DataSize,
		BSSBytes:      linked.BSSSize,
		StackBytes:    cu.StackBytes,
		TotalBytes:    total,
		BudgetBytes:   budget,
		HeadroomBytes: int64(budget) - int64(total),
		ImageBase:     rom.SegaCDWRAMDataStart,
		ImageEnd:      linked.ImageEnd,
	}, nil
}

func subPRGRAMProfileFromStats(stats rom.SegaCDSubStats) *SegaCDCPUProfile {
	budget := segaCDSubPRGRAMBudget
	imageEnd := rom.SegaCDDualSubBase + (stats.TotalBytes - stats.StackBytes)
	return &SegaCDCPUProfile{
		CodeBytes:     stats.CodeBytes,
		RodataBytes:   stats.RodataBytes,
		DataBytes:     stats.DataBytes,
		BSSBytes:      stats.BSSBytes,
		StackBytes:    stats.StackBytes,
		TotalBytes:    stats.TotalBytes,
		BudgetBytes:   budget,
		HeadroomBytes: int64(budget) - int64(stats.TotalBytes),
		ImageBase:     rom.SegaCDDualSubBase,
		ImageEnd:      imageEnd,
		CacheBase:     stats.CacheBase,
		CacheBytes:    stats.CacheCapacity,
	}
}

func computeSubPRGRAMProfile(cu *m68k.CompiledUnit, codeBase, stackTop, minStack uint32) (*SegaCDCPUProfile, error) {
	linked, err := m68k.LinkWithConfig(cu, m68k.LinkConfig{
		CodeBase:        codeBase,
		SingleRegionRAM: true,
	})
	if err != nil {
		return nil, fmt.Errorf("compiler: profile Sub-68K PRG-RAM layout: %w", err)
	}
	budget := stackTop - codeBase
	stackReserve := cu.StackBytes
	if stackReserve < minStack {
		stackReserve = minStack
	}
	imageBytes := linked.ImageEnd - codeBase
	total := imageBytes + stackReserve
	headroom := int64(budget) - int64(total)
	cacheBase := (linked.ImageEnd + 7) &^ 7
	cacheEnd := stackTop - stackReserve
	var cacheBytes uint32
	if cacheEnd > cacheBase {
		cacheBytes = cacheEnd - cacheBase
	}
	return &SegaCDCPUProfile{
		CodeBytes:     uint32(len(linked.Code)),
		RodataBytes:   uint32(len(linked.Rodata)),
		DataBytes:     linked.DataSize,
		BSSBytes:      linked.BSSSize,
		StackBytes:    stackReserve,
		TotalBytes:    total,
		BudgetBytes:   budget,
		HeadroomBytes: headroom,
		ImageBase:     codeBase,
		ImageEnd:      linked.ImageEnd,
		CacheBase:     cacheBase,
		CacheBytes:    cacheBytes,
	}, nil
}

func buildSegaCD(cfg BuildConfig, patterns ...string) (*BuildResult, error) {
	if cfg.SegaCDBIOSPath != "" && cfg.SegaCDSecurityBlockPath != "" {
		return nil, fmt.Errorf("compiler: specify either SegaCDBIOSPath or SegaCDSecurityBlockPath, not both")
	}

	mode, err := NormalizeSegaCDMode(cfg.SegaCDMode)
	if err != nil {
		return nil, err
	}
	if mode == SegaCDModeDualCPU {
		return buildSegaCDDualCPU(cfg, patterns...)
	}
	if strings.TrimSpace(cfg.SegaCDMainPackage) != "" {
		return nil, fmt.Errorf("compiler: SegaCDMainPackage (%q) requires SegaCDMode = %q", cfg.SegaCDMainPackage, SegaCDModeDualCPU)
	}

	layout, err := NormalizeSegaCDLayout(cfg.SegaCDLayout)
	if err != nil {
		return nil, err
	}

	flags := cfg.BuildFlags
	if len(flags) == 0 {
		flags = segaCDSingleMainBuildFlags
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

	mainRes, err := compileSegaCDMainUnit(cfg.Dir, flags, roots, checkRes, layout == SegaCDLayoutWRAM)
	if err != nil {
		return nil, err
	}
	prog := mainRes.prog
	compiled := mainRes.compiled
	z80Images := mainRes.z80Images

	var mainBin []byte
	var mainWRAMProf *SegaCDCPUProfile
	if layout == SegaCDLayoutWRAM {
		mainWRAMProf, err = computeMainWRAMProfile(compiled, wramBudget)
		if err != nil {
			return nil, err
		}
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

	title, overseasTitle, copyright, serial, region := resolveSegaCDMetadata(cfg, checkRes.ROMMetadata)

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
		Target:          TargetSegaCD,
		SegaCDMode:      SegaCDModeSingle,
		SegaCDLayout:    layout,
		ROM:             isoBytes,
		WordRAMUsed:     wordRAMUsed,
		MainBinSize:     len(mainBin),
		MainWRAMProfile: mainWRAMProf,
		CodeProfile:     ProfileM68kUnit(compiled, prog),
		CheckResult:     checkRes,
		Program:         prog,
		CompiledUnit:    compiled,
		Z80Image:        firstZ80,
		Z80Images:       z80Images,
	}, nil
}

func buildSegaCDDualCPU(cfg BuildConfig, patterns ...string) (*BuildResult, error) {
	if cfg.SegaCDSubRaw {
		return nil, fmt.Errorf("compiler: SegaCDSubRaw is not supported in %q mode", SegaCDModeDualCPU)
	}
	wordRAM, err := NormalizeSegaCDWordRAM(cfg.SegaCDWordRAM)
	if err != nil {
		return nil, err
	}

	mainPkg := strings.TrimSpace(cfg.SegaCDMainPackage)
	if mainPkg == "" && len(patterns) > 0 {
		mainPkg = strings.TrimSpace(patterns[0])
	}
	subPkg := strings.TrimSpace(cfg.SegaCDSubPackage)
	if mainPkg == "" {
		return nil, fmt.Errorf("compiler: Sega CD dual-cpu build requires main_package (set [segacd].main_package in chibiten.toml or pass -cd-main)")
	}
	if subPkg == "" {
		return nil, fmt.Errorf("compiler: Sega CD dual-cpu build requires sub_package (set [segacd].sub_package in chibiten.toml or pass -cd-sub)")
	}

	mainFlags := cfg.BuildFlags
	if len(mainFlags) == 0 {
		mainFlags = segaCDDualMainBuildFlags
	}
	wramBudget := cfg.WRAMBudget
	if wramBudget == 0 {
		wramBudget = segaCDMainWRAMBudget
	}

	mainRoots, err := loadPackages(cfg.Dir, mainFlags, mainPkg)
	if err != nil {
		return nil, fmt.Errorf("compiler: load Sega CD Main-68K package %q: %w", mainPkg, err)
	}
	mainCheck, err := checker.CheckPackages(checker.Config{
		Dir:        cfg.Dir,
		BuildFlags: mainFlags,
		WRAMBudget: wramBudget,
	}, mainRoots)
	if err != nil {
		return nil, fmt.Errorf("compiler: strict hardware go check (segacd dual-cpu main68k %q) failed:\n%w", mainPkg, err)
	}
	if !hasMainPackage(mainRoots) {
		return nil, fmt.Errorf("compiler: Sega CD dual-cpu main_package %q must be package main with func main()", mainPkg)
	}

	subRoots, err := loadPackages(cfg.Dir, segaCDDualSubBuildFlags, subPkg)
	if err != nil {
		return nil, fmt.Errorf("compiler: load Sega CD Sub-68K package %q: %w", subPkg, err)
	}
	subCheck, err := checker.CheckPackages(checker.Config{
		Dir:        cfg.Dir,
		BuildFlags: segaCDDualSubBuildFlags,
		WRAMBudget: segaCDSubPRGRAMBudget,
	}, subRoots)
	if err != nil {
		return nil, fmt.Errorf("compiler: strict hardware go check (segacd dual-cpu sub68k %q) failed:\n%w", subPkg, err)
	}
	if !hasMainPackage(subRoots) {
		return nil, fmt.Errorf("compiler: Sega CD dual-cpu sub_package %q must be package main with func main()", subPkg)
	}

	frameName, frameBytes, err := checkSegaCDDualFrameState(mainCheck.Packages, subCheck.Packages)
	if err != nil {
		return nil, err
	}

	mainRes, err := compileSegaCDMainUnit(cfg.Dir, mainFlags, mainRoots, mainCheck, true)
	if err != nil {
		return nil, err
	}
	mainWRAMProf, err := computeMainWRAMProfile(mainRes.compiled, wramBudget)
	if err != nil {
		return nil, err
	}
	mainBin, err := rom.BuildSegaCDMainWRAMBinary(rom.SegaCDMainConfig{
		Unit: mainRes.compiled,
	})
	if err != nil {
		return nil, fmt.Errorf("compiler: Sega CD dual-cpu MAIN.BIN WRAM link failed: %w", err)
	}

	subRes, err := compileSegaCDDualSubUnit(cfg.Dir, segaCDDualSubBuildFlags, subRoots, subCheck)
	if err != nil {
		return nil, err
	}
	subBin, subStats, err := rom.BuildSegaCDSubBinary(rom.SegaCDSubConfig{
		Unit: subRes.compiled,
	})
	if err != nil {
		return nil, fmt.Errorf("compiler: Sega CD dual-cpu SUB.BIN PRG-RAM link failed: %w", err)
	}
	subPRGProf := subPRGRAMProfileFromStats(subStats)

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

	title, overseasTitle, copyright, serial, region := resolveSegaCDMetadata(cfg, mainCheck.ROMMetadata)
	isoBytes, err := rom.BuildSegaCDISO(rom.SegaCDConfig{
		Title:         title,
		DomesticTitle: title,
		OverseasTitle: overseasTitle,
		Copyright:     copyright,
		Serial:        serial,
		Region:        region,
		MainProgram:   mainBin,
		SubBin:        subBin,
		Files:         extraFiles,
		SecurityBlock: secBlock,
		BIOSPath:      cfg.SegaCDBIOSPath,
	})
	if err != nil {
		return nil, fmt.Errorf("compiler: Sega CD dual-cpu ISO packaging failed: %w", err)
	}

	var firstZ80 *z80.LinkedImage
	if len(mainRes.z80Images) > 0 {
		firstZ80 = mainRes.z80Images[0]
	}

	return &BuildResult{
		Target:           TargetSegaCD,
		SegaCDMode:       SegaCDModeDualCPU,
		SegaCDWordRAM:    wordRAM,
		SegaCDLayout:     SegaCDLayoutWRAM,
		ROM:              isoBytes,
		WordRAMUsed:      0,
		MainBinSize:      len(mainBin),
		SubBinSize:       len(subBin),
		MainWRAMProfile:  mainWRAMProf,
		SubPRGRAMProfile: subPRGProf,
		CodeProfile:      ProfileM68kUnit(mainRes.compiled, mainRes.prog),
		SubCodeProfile:   ProfileM68kUnit(subRes.compiled, subRes.prog),
		FrameStateName:   frameName,
		FrameStateBytes:  frameBytes,
		CheckResult:      mainCheck,
		SubCheckResult:   subCheck,
		Program:          mainRes.prog,
		SubProgram:       subRes.prog,
		CompiledUnit:     mainRes.compiled,
		SubCompiledUnit:  subRes.compiled,
		Z80Image:         firstZ80,
		Z80Images:        mainRes.z80Images,
	}, nil
}

func resolveSegaCDMetadata(cfg BuildConfig, romMeta checker.ROMMetadata) (title, overseasTitle, copyright, serial, region string) {
	title = cfg.Title
	if !cfg.TitleExplicit && title == "" {
		title = romMeta.Title
	}
	overseasTitle = cfg.OverseasTitle
	if overseasTitle == "" {
		overseasTitle = romMeta.OverseasTitle
	}
	copyright = cfg.Copyright
	if copyright == "" {
		copyright = romMeta.Copyright
	}
	serial = cfg.Serial
	if serial == "" {
		serial = romMeta.Serial
	}
	region = cfg.SegaCDRegion
	if region == "" {
		region = cfg.Region
	}
	if region == "" {
		region = romMeta.Region
	}
	if region == "" {
		region = "us"
	}
	return title, overseasTitle, copyright, serial, region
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
