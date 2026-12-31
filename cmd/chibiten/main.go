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

package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func writef(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}

func writeln(w io.Writer, args ...any) {
	_, _ = fmt.Fprintln(w, args...)
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 1
	}

	switch args[0] {
	case "init":
		return runInit(args[1:], stdout, stderr)
	case "run":
		return runExec(args[1:], stdout, stderr)
	case "doctor":
		return runDoctor(args[1:], stdout, stderr)
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "build":
		return runBuild(args[1:], stdout, stderr)
	case "bake":
		return runBake(args[1:], stdout, stderr)
	case "audio":
		return runAudio(args[1:], stdout, stderr)
	case "bios":
		return runBIOS(args[1:], stdout, stderr)
	case "verify":
		return runVerifyCmd(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	default:
		writef(stderr, "chibiten: unknown command %q\n\n", args[0])
		printUsage(stderr)
		return 1
	}
}

func printUsage(w io.Writer) {
	writeln(w, "Chibiten pure-Go Sega retro engine compiler")
	writeln(w, "")
	writeln(w, "Usage:")
	writeln(w, "  chibiten init [-dir DIR] [-chibiten-path PATH] <name>")
	writeln(w, "  chibiten run [-target megadrive|segacd|32x|32xcd] [-emu auto|PATH] [-o out.md|out.iso|out.32x] <pkg>")
	writeln(w, "  chibiten doctor [pkg]")
	writeln(w, "  chibiten check [-target megadrive|z80|segacd|32x|32xcd] [-profile] [-top N] [segacd/32x flags] <pkg...>")
	writeln(w, "  chibiten build [-target megadrive|z80|segacd|32x|32xcd] [-o out.md|out.iso|out.32x] [-title TITLE] [-sram] [segacd/32x flags] <pkg...>")
	writeln(w, "  chibiten bake [-o FILE] [-pkg PKG] <manifest.json>")
	writeln(w, "  chibiten bake discpack -o DIR [-vblank-budget BYTES] <authoring-dir-or-manifest.json>")
	writeln(w, "  chibiten audio <live|check|bake|wav|presets> [args...]")
	writeln(w, "  chibiten bios [build] [-o FILE] [-minimal] [-directcolor]")
	writeln(w, "  chibiten verify [-core PATH] [-system-dir DIR] [-frames N] [-shot FRAMES] [-out DIR] [-input SPEC] [-video PATH] [-slowmo PATH] [-video-scale 1..4] [-video-range START-END] [-json] <rom-or-cue>")
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	target := fs.String("target", compiler.TargetMegaDrive, "target console (megadrive, z80, segacd, 32x, 32xcd)")
	profile := fs.Bool("profile", false, "print detailed WRAM/PRG-RAM breakdown and top symbols")
	topN := fs.Int("top", 0, "with -profile, print top N .text functions (with 68000 hotspot metrics) and .rodata symbols")
	cdMode := fs.String("cd-mode", "", "Sega CD architecture mode ('single-cpu' or 'dual-cpu')")
	cdWordRAM := fs.String("cd-word-ram", "", "Dual-CPU Sega CD Word RAM mode ('1m' or '2m')")
	cdMain := fs.String("cd-main", "", "Dual-CPU Sega CD Main-68K Go package (overrides [segacd].main_package)")
	cdSub := fs.String("cd-sub", "", "Dual-CPU Sega CD Sub-68K Go package (overrides [segacd].sub_package)")
	s32xMode := fs.String("32x-mode", "", "Sega 32X execution mode ('single-cpu' or 'multi-cpu')")
	s32xMain := fs.String("32x-main", "", "Multi-CPU Sega 32X Main-68K Go package")
	s32xMaster := fs.String("32x-master", "", "Multi-CPU Sega 32X Master SH-2 Go package")
	s32xSlave := fs.String("32x-slave", "", "Multi-CPU Sega 32X Slave SH-2 Go package")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if *topN < 0 {
		writef(stderr, "chibiten check: -top must be >= 0 (got %d)\n", *topN)
		return 1
	}
	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})
	pkgs := fs.Args()
	has32XMultiPkgs := strings.TrimSpace(*s32xMain) != "" || strings.TrimSpace(*s32xMaster) != "" || strings.TrimSpace(*s32xSlave) != ""
	if len(pkgs) == 0 && !has32XMultiPkgs {
		writeln(stderr, "chibiten check: missing package pattern (usage: chibiten check [-target megadrive|z80|segacd|32x] [-profile] <pkg...>)")
		return 1
	}

	manifestAnchor := "."
	if len(pkgs) > 0 {
		manifestAnchor = pkgs[0]
	}
	manifest, err := loadProjectManifest(manifestAnchor)
	if err != nil {
		writeln(stderr, err)
		return 1
	}

	targetStr := *target
	if !setFlags["target"] && manifest != nil && manifest.Target != "" {
		targetStr = manifest.Target
	}
	normTarget, err := compiler.NormalizeTarget(targetStr)
	if err != nil {
		writeln(stderr, err)
		return 1
	}

	if normTarget == compiler.Target32XCD {
		mainPkg := *s32xMain
		subPkg := *cdSub
		masterPkg := *s32xMaster
		slavePkg := *s32xSlave
		dir := ""
		if manifest != nil {
			dir = manifest.Dir
			if !setFlags["32x-main"] && mainPkg == "" {
				mainPkg = firstNonEmptyStr(manifest.S32X.MainPackage, manifest.SegaCD.MainPackage)
			}
			if !setFlags["cd-sub"] && subPkg == "" {
				subPkg = firstNonEmptyStr(manifest.S32X.SubPackage, manifest.SegaCD.SubPackage)
			}
			if !setFlags["32x-master"] && masterPkg == "" {
				masterPkg = manifest.S32X.MasterPackage
			}
			if !setFlags["32x-slave"] && slavePkg == "" {
				slavePkg = manifest.S32X.SlavePackage
			}
		}
		return runCheck32XCDMulti(dir, mainPkg, subPkg, masterPkg, slavePkg, pkgs, stdout, stderr)
	}

	if normTarget == compiler.Target32X {
		s32xModeStr := *s32xMode
		mainPkg := *s32xMain
		masterPkg := *s32xMaster
		slavePkg := *s32xSlave
		if manifest != nil {
			if !setFlags["32x-mode"] && s32xModeStr == "" {
				s32xModeStr = manifest.S32X.Mode
			}
			if !setFlags["32x-main"] && mainPkg == "" {
				mainPkg = manifest.S32X.MainPackage
			}
			if !setFlags["32x-master"] && masterPkg == "" {
				masterPkg = manifest.S32X.MasterPackage
			}
			if !setFlags["32x-slave"] && slavePkg == "" {
				slavePkg = manifest.S32X.SlavePackage
			}
		}
		normS32XMode, merr := compiler.NormalizeS32XMode(s32xModeStr)
		if merr != nil {
			writeln(stderr, merr)
			return 1
		}
		if normS32XMode == compiler.S32XModeMultiCPU || has32XMultiPkgs || masterPkg != "" || slavePkg != "" {
			return runCheck32XMulti(mainPkg, masterPkg, slavePkg, pkgs, stdout, stderr)
		}
	}

	modeStr := *cdMode
	if !setFlags["cd-mode"] && manifest != nil && manifest.SegaCD.Mode != "" {
		modeStr = manifest.SegaCD.Mode
	}
	if normTarget == compiler.TargetSegaCD && strings.TrimSpace(modeStr) != "" {
		normMode, merr := compiler.NormalizeSegaCDMode(modeStr)
		if merr != nil {
			writeln(stderr, merr)
			return 1
		}
		if normMode == compiler.SegaCDModeDualCPU {
			return runCheckSegaCDDual(manifest, setFlags, *cdWordRAM, *cdMain, *cdSub, *profile, *topN, pkgs, stdout, stderr)
		}
	}

	res, err := compiler.Check(compiler.CheckConfig{Target: normTarget}, pkgs...)
	if res != nil {
		printSpillWarnings(stderr, res)
	}
	if res != nil && res.HasErrors() {
		for _, d := range res.Diagnostics {
			writeln(stderr, d.Error())
		}
		return 1
	}
	if err != nil {
		writeln(stderr, err)
		return 1
	}

	writef(stdout, "OK (%s): %d packages checked, estimated WRAM+stack %d bytes\n",
		strings.Join(pkgs, " "), len(res.Packages), res.EstWRAMBytes)
	if *profile {
		printWRAMProfile(stdout, res)
		if *topN > 0 {
			codeProf, profErr := compiler.ProfileCheck(compiler.CheckConfig{Target: normTarget}, pkgs...)
			if profErr != nil {
				writeln(stderr, profErr)
				return 1
			}
			printCodeProfile(stdout, "68000", codeProf, *topN)
		}
	}
	return 0
}

func runCheckSegaCDDual(manifest *compiler.Manifest, setFlags map[string]bool, cdWordRAM, cdMain, cdSub string, profile bool, topN int, pkgs []string, stdout, stderr io.Writer) int {
	dir := ""
	wordRAM := cdWordRAM
	mainPkg := cdMain
	subPkg := cdSub
	if manifest != nil {
		if manifest.Dir != "" {
			dir = manifest.Dir
		}
		if !setFlags["cd-word-ram"] && wordRAM == "" {
			wordRAM = manifest.SegaCD.WordRAM
		}
		if !setFlags["cd-main"] && mainPkg == "" {
			mainPkg = manifest.SegaCD.MainPackage
		}
		if !setFlags["cd-sub"] && subPkg == "" {
			subPkg = manifest.SegaCD.SubPackage
		}
	}
	if mainPkg == "" && len(pkgs) > 0 {
		mainPkg = pkgs[0]
	}

	res, err := compiler.CheckSegaCDDual(compiler.SegaCDDualCheckConfig{
		Dir:         dir,
		WordRAM:     wordRAM,
		MainPackage: mainPkg,
		SubPackage:  subPkg,
		Profile:     profile,
	})
	hasCheckErr := false
	if res != nil {
		if res.MainCheck != nil {
			printSpillWarnings(stderr, res.MainCheck)
		}
		if res.SubCheck != nil {
			printSpillWarnings(stderr, res.SubCheck)
		}
		if res.MainCheck != nil && res.MainCheck.HasErrors() {
			for _, d := range res.MainCheck.Diagnostics {
				writeln(stderr, d.Error())
			}
			hasCheckErr = true
		}
		if res.SubCheck != nil && res.SubCheck.HasErrors() {
			for _, d := range res.SubCheck.Diagnostics {
				writeln(stderr, d.Error())
			}
			hasCheckErr = true
		}
	}
	if hasCheckErr {
		return 1
	}
	if err != nil {
		if profile && res != nil && (res.MainWRAMProfile != nil || res.SubPRGRAMProfile != nil) {
			printSegaCDDualProfile(stdout, res, topN)
		}
		writeln(stderr, err)
		return 1
	}

	frameInfo := ""
	if res.FrameStateName != "" {
		frameInfo = fmt.Sprintf(", FrameState=%s (%d B)", res.FrameStateName, res.FrameStateBytes)
	}
	writef(stdout, "OK (segacd/dual-cpu, word_ram=%s): main=%s (%d pkgs, WRAM+stack %d B), sub=%s (%d pkgs, PRG-RAM+stack %d B)%s\n",
		res.WordRAM, res.MainPackage, len(res.MainCheck.Packages), res.MainCheck.EstWRAMBytes,
		res.SubPackage, len(res.SubCheck.Packages), res.SubCheck.EstWRAMBytes, frameInfo)
	if profile {
		printSegaCDDualProfile(stdout, res, topN)
	}
	return 0
}

func printSpillWarnings(w io.Writer, res *checker.Result) {
	for _, sw := range res.WRAMProfile.SpillWarnings {
		writef(w, "WARNING: %s:%d:%d: global %s.%s (%d bytes) spilled to .data because its address was taken at %s:%d:%d (consider //chibiten:rodata or read-only access)\n",
			sw.Pos.Filename, sw.Pos.Line, sw.Pos.Column, sw.Pkg, sw.Name, sw.Bytes, sw.AddrPos.Filename, sw.AddrPos.Line, sw.AddrPos.Column)
	}
}

func printSegaCDDualProfile(w io.Writer, res *compiler.SegaCDDualCheckResult, topN int) {
	if mp := res.MainWRAMProfile; mp != nil {
		writef(w, "Main-68K WRAM Profile (MAIN.BIN): .text=%d B, .rodata=%d B, .data=%d B, .bss=%d B, stack~=%d B, total=%d / %d B (headroom=%d B)\n",
			mp.CodeBytes, mp.RodataBytes, mp.DataBytes, mp.BSSBytes, mp.StackBytes, mp.TotalBytes, mp.BudgetBytes, mp.HeadroomBytes)
	}
	if res.MainCheck != nil {
		printWRAMSymbolsAndStack(w, "Main WRAM", res.MainCheck.WRAMProfile)
	}
	if topN > 0 && res.MainCodeProfile != nil {
		printCodeProfile(w, "Main-68K", res.MainCodeProfile, topN)
	}
	if sp := res.SubPRGRAMProfile; sp != nil {
		writef(w, "Sub-68K PRG-RAM Profile (SUB.BIN): .text=%d B, .rodata=%d B, .data=%d B, .bss=%d B, stack~=%d B, total=%d / %d B (cache headroom=%d B @ 0x%06X)\n",
			sp.CodeBytes, sp.RodataBytes, sp.DataBytes, sp.BSSBytes, sp.StackBytes, sp.TotalBytes, sp.BudgetBytes, sp.CacheBytes, sp.CacheBase)
	}
	if res.SubCheck != nil {
		printWRAMSymbolsAndStack(w, "Sub PRG-RAM", res.SubCheck.WRAMProfile)
	}
	if topN > 0 && res.SubCodeProfile != nil {
		printCodeProfile(w, "Sub-68K", res.SubCodeProfile, topN)
	}
	if res.FrameStateName != "" {
		writef(w, "Cross-CPU FrameState: %s (%d B)\n", res.FrameStateName, res.FrameStateBytes)
	}
}

func printCodeProfile(w io.Writer, label string, prof *compiler.CodeProfile, topN int) {
	if prof == nil || topN <= 0 {
		return
	}
	if len(prof.Functions) > 0 {
		limit := topN
		if limit > len(prof.Functions) {
			limit = len(prof.Functions)
		}
		writef(w, "Top %d %s .text functions (total %d B across %d symbols):\n",
			limit, label, prof.TotalTextBytes, len(prof.Functions))
		writef(w, "  %3s  %7s  %6s  %6s  %7s  %5s  %5s  %5s  %s\n",
			"#", "Bytes", "Share", "Insns", "Mul/Div", "Calls", "Loops", "Stack", "Function")
		for i := 0; i < limit; i++ {
			fn := prof.Functions[i]
			share := 0.0
			if prof.TotalTextBytes > 0 {
				share = 100.0 * float64(fn.TextBytes) / float64(prof.TotalTextBytes)
			}
			writef(w, "  %2d.  %7d  %5.1f%%  %6d  %7d  %5d  %5d  %5d  %s\n",
				i+1, fn.TextBytes, share, fn.InsnCount, fn.MulDivOps, fn.CallOps, fn.LoopCount, fn.StackBytes, fn.Name)
		}
	}
	if len(prof.RodataSymbols) > 0 {
		limit := topN
		if limit > len(prof.RodataSymbols) {
			limit = len(prof.RodataSymbols)
		}
		writef(w, "Top %d %s .rodata symbols (total %d B across %d symbols):\n",
			limit, label, prof.TotalRodataBytes, len(prof.RodataSymbols))
		writef(w, "  %3s  %7s  %6s  %s\n", "#", "Bytes", "Share", "Symbol")
		for i := 0; i < limit; i++ {
			ro := prof.RodataSymbols[i]
			share := 0.0
			if prof.TotalRodataBytes > 0 {
				share = 100.0 * float64(ro.Bytes) / float64(prof.TotalRodataBytes)
			}
			writef(w, "  %2d.  %7d  %5.1f%%  %s\n", i+1, ro.Bytes, share, ro.Name)
		}
	}
}

func printWRAMProfile(w io.Writer, res *checker.Result) {
	p := res.WRAMProfile
	budget := p.BudgetBytes
	if budget == 0 {
		budget = checker.DefaultMDWRAMBudget
	}
	headroom := int64(budget) - int64(res.EstWRAMBytes)
	writef(w, "WRAM Profile: .data=%d B, .bss=%d B (overlay saved=%d B), stack~=%d B, total=%d / %d B (headroom=%d B)\n",
		p.StaticDataBytes, p.StaticBSSBytes, p.OverlaySavedBytes, p.EstStackBytes, res.EstWRAMBytes, budget, headroom)

	hp := res.HWProfile
	if hp.VRAM.HasExactBake {
		writef(w, "VRAM Profile: %d / %d tiles (%d / %d B), planes=[A:%v B:%v W:%v]\n",
			hp.VRAM.ActiveTiles, hp.VRAM.MaxTiles, hp.VRAM.BytesUsed, hp.VRAM.BudgetBytes,
			hp.VRAM.PlaneAUsed, hp.VRAM.PlaneBUsed, hp.VRAM.WindowUsed)
	} else {
		writef(w, "VRAM Profile: manual/dynamic (budget=%d tiles, %d B)\n",
			hp.VRAM.MaxTiles, hp.VRAM.BudgetBytes)
	}
	if hp.CRAM.HasExactBake {
		writef(w, "CRAM Profile: %d / %d palettes, colors=%d / %d (pal0=%d pal1=%d pal2=%d pal3=%d)\n",
			hp.CRAM.PalettesUsed, hp.CRAM.MaxPalettes, hp.CRAM.TotalColors, hp.CRAM.MaxColors,
			hp.CRAM.ColorsPerPal[0], hp.CRAM.ColorsPerPal[1], hp.CRAM.ColorsPerPal[2], hp.CRAM.ColorsPerPal[3])
	} else {
		writef(w, "CRAM Profile: manual/dynamic (budget=%d palettes, %d colors)\n",
			hp.CRAM.MaxPalettes, hp.CRAM.MaxColors)
	}
	limitMB := hp.ROM.StandardMaxBytes / (1024 * 1024)
	ssf2Status := "disabled"
	if hp.ROM.SSF2Enabled {
		limitMB = hp.ROM.SSF2MaxBytes / (1024 * 1024)
		ssf2Status = fmt.Sprintf("enabled (%d banks)", hp.ROM.SSF2Banks)
	}
	writef(w, "ROM Profile: assets=%d B (raw=%d B), rodata~=%d B, limit=%d MB (SSF2=%s)\n",
		hp.ROM.AssetROMBytes, hp.ROM.RawInputBytes, hp.ROM.EstRodataBytes, limitMB, ssf2Status)

	printWRAMSymbolsAndStack(w, "WRAM", p)
}

func printWRAMSymbolsAndStack(w io.Writer, label string, p checker.WRAMProfile) {
	syms := make([]checker.WRAMSymbol, len(p.Symbols))
	copy(syms, p.Symbols)
	sort.Slice(syms, func(i, j int) bool {
		if syms[i].Bytes != syms[j].Bytes {
			return syms[i].Bytes > syms[j].Bytes
		}
		if syms[i].Pkg != syms[j].Pkg {
			return syms[i].Pkg < syms[j].Pkg
		}
		return syms[i].Name < syms[j].Name
	})
	limit := len(syms)
	if limit > 15 {
		limit = 15
	}
	if limit > 0 {
		writef(w, "Top %d %s symbols:\n", limit, label)
		for i := 0; i < limit; i++ {
			s := syms[i]
			var tags []string
			if s.OverlayGroup != "" {
				tags = append(tags, fmt.Sprintf("overlay=%s:%s", s.OverlayGroup, s.OverlaySlot))
			}
			if s.SpilledFromRodata {
				tags = append(tags, "spilled-from-rodata")
			}
			tagStr := ""
			if len(tags) > 0 {
				tagStr = " [" + strings.Join(tags, ", ") + "]"
			}
			writef(w, "  %2d. %6d B  %-7s  %s.%s%s (%s:%d)\n",
				i+1, s.Bytes, s.Segment, s.Pkg, s.Name, tagStr, s.Pos.Filename, s.Pos.Line)
		}
	}
	if len(p.TopStackFrames) > 0 {
		writef(w, "Top %d %s stack frames:\n", len(p.TopStackFrames), label)
		for i, sf := range p.TopStackFrames {
			if sf.Pos.Filename != "" {
				writef(w, "  %2d. %5d B self (%5d B total)  %s.%s (%s:%d)\n",
					i+1, sf.SelfBytes, sf.TotalBytes, sf.Pkg, sf.Name, sf.Pos.Filename, sf.Pos.Line)
			} else {
				writef(w, "  %2d. %5d B self (%5d B total)  %s.%s\n",
					i+1, sf.SelfBytes, sf.TotalBytes, sf.Pkg, sf.Name)
			}
		}
	}
	if len(p.MaxStackPath) > 0 {
		writef(w, "Worst-case %s stack path (%d B): %s\n", label, p.EstStackBytes, strings.Join(p.MaxStackPath, " -> "))
	}
}

func runCheck32XMulti(s32xMain, s32xMaster, s32xSlave string, pkgs []string, stdout, stderr io.Writer) int {
	mainPkg := strings.TrimSpace(s32xMain)
	if mainPkg == "" && len(pkgs) > 0 {
		mainPkg = pkgs[0]
	}
	res, err := compiler.Check32XMulti(compiler.S32XMultiCheckConfig{
		MainPackage:   mainPkg,
		MasterPackage: strings.TrimSpace(s32xMaster),
		SlavePackage:  strings.TrimSpace(s32xSlave),
	})
	hasCheckErr := false
	if res != nil {
		for _, chk := range []*checker.Result{res.MainCheck, res.MasterCheck, res.SlaveCheck} {
			if chk == nil {
				continue
			}
			printSpillWarnings(stderr, chk)
			if chk.HasErrors() {
				for _, d := range chk.Diagnostics {
					writeln(stderr, d.Error())
				}
				hasCheckErr = true
			}
		}
	}
	if hasCheckErr {
		return 1
	}
	if err != nil {
		writeln(stderr, err)
		return 1
	}
	var parts []string
	if res.MainCheck != nil {
		parts = append(parts, fmt.Sprintf("main=%s (%d pkgs, WRAM+stack %d B)", res.MainPackage, len(res.MainCheck.Packages), res.MainCheck.EstWRAMBytes))
	}
	if res.MasterCheck != nil {
		parts = append(parts, fmt.Sprintf("master=%s (%d pkgs, SDRAM+stack %d B)", res.MasterPackage, len(res.MasterCheck.Packages), res.MasterCheck.EstWRAMBytes))
	}
	if res.SlaveCheck != nil {
		parts = append(parts, fmt.Sprintf("slave=%s (%d pkgs, SDRAM+stack %d B)", res.SlavePackage, len(res.SlaveCheck.Packages), res.SlaveCheck.EstWRAMBytes))
	}
	writef(stdout, "OK (32x/multi-cpu): %s\n", strings.Join(parts, ", "))
	return 0
}

func runCheck32XCDMulti(dir, s32xMain, cdSub, s32xMaster, s32xSlave string, pkgs []string, stdout, stderr io.Writer) int {
	mainPkg := strings.TrimSpace(s32xMain)
	if mainPkg == "" && len(pkgs) > 0 {
		mainPkg = pkgs[0]
	}
	res, err := compiler.Check32XCDMulti(compiler.S32XCDCheckConfig{
		Dir:           dir,
		MainPackage:   mainPkg,
		SubPackage:    strings.TrimSpace(cdSub),
		MasterPackage: strings.TrimSpace(s32xMaster),
		SlavePackage:  strings.TrimSpace(s32xSlave),
	})
	hasCheckErr := false
	if res != nil {
		for _, chk := range []*checker.Result{res.MainCheck, res.SubCheck, res.MasterCheck, res.SlaveCheck} {
			if chk == nil {
				continue
			}
			printSpillWarnings(stderr, chk)
			if chk.HasErrors() {
				for _, d := range chk.Diagnostics {
					writeln(stderr, d.Error())
				}
				hasCheckErr = true
			}
		}
	}
	if hasCheckErr {
		return 1
	}
	if err != nil {
		writeln(stderr, err)
		return 1
	}
	var parts []string
	if res.MainCheck != nil {
		parts = append(parts, fmt.Sprintf("main=%s (%d pkgs, WRAM+stack %d B)", res.MainPackage, len(res.MainCheck.Packages), res.MainCheck.EstWRAMBytes))
	}
	if res.SubCheck != nil {
		parts = append(parts, fmt.Sprintf("sub=%s (%d pkgs, PRG-RAM+stack %d B)", res.SubPackage, len(res.SubCheck.Packages), res.SubCheck.EstWRAMBytes))
	}
	if res.MasterCheck != nil {
		parts = append(parts, fmt.Sprintf("master=%s (%d pkgs, SDRAM+stack %d B)", res.MasterPackage, len(res.MasterCheck.Packages), res.MasterCheck.EstWRAMBytes))
	}
	if res.SlaveCheck != nil {
		parts = append(parts, fmt.Sprintf("slave=%s (%d pkgs, SDRAM+stack %d B)", res.SlavePackage, len(res.SlaveCheck.Packages), res.SlaveCheck.EstWRAMBytes))
	}
	writef(stdout, "OK (32xcd): %s\n", strings.Join(parts, ", "))
	return 0
}

func runBuild(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(stderr)
	target := fs.String("target", compiler.TargetMegaDrive, "target console (megadrive, z80, segacd, 32x, 32xcd)")
	outPath := fs.String("o", "", "output ROM/ISO file path")
	title := fs.String("title", "", "ROM/disc header title")
	sram := fs.Bool("sram", false, "enable battery-backed cartridge SRAM in header")
	region := fs.String("region", "", "target region (for segacd: us, eu, jp)")
	cdBIOS := fs.String("cd-bios", "", "path to user-supplied 128 KB Sega CD BIOS for local security block extraction")
	cdSecurity := fs.String("cd-security", "", "path to raw Sega CD region security block (<= 0x600 bytes)")
	cdDir := fs.String("cd-dir", "", "directory of extra files to include in Sega CD ISO-9660 root")
	cdAudio := fs.String("cd-audio", "", "comma-separated Red Book CD-DA audio tracks (.wav/.bin) for Track 02..99")
	cdSub := fs.String("cd-sub", "", "Sub-CPU Go package (dual-cpu sim package, or single-cpu SP extension)")
	cdSubRaw := fs.Bool("cd-sub-raw", false, "compile -cd-sub as a bare-metal $006000 Sub-CPU SP replacing the built-in dispatcher")
	cdLayout := fs.String("cd-layout", "", "Sega CD single-CPU Main layout: '2m' (256 KB Word RAM) or 'wram' (<=63 KB WRAM-resident)")
	cdMode := fs.String("cd-mode", "", "Sega CD architecture mode: 'single-cpu' (default) or 'dual-cpu'")
	cdWordRAM := fs.String("cd-word-ram", "", "Dual-CPU Sega CD Word RAM mode: '1m' (default) or '2m'")
	cdMain := fs.String("cd-main", "", "Dual-CPU Sega CD Main-68K Go package (overrides [segacd].main_package)")
	s32xMode := fs.String("32x-mode", "", "Sega 32X execution mode: 'single-cpu' (default) or 'multi-cpu'")
	s32xMain := fs.String("32x-main", "", "Multi-CPU Sega 32X Main-68K Go package")
	s32xMaster := fs.String("32x-master", "", "Multi-CPU Sega 32X Master SH-2 Go package")
	s32xSlave := fs.String("32x-slave", "", "Multi-CPU Sega 32X Slave SH-2 Go package")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})
	titleExplicit := setFlags["title"]
	sramExplicit := setFlags["sram"]
	pkgs := fs.Args()
	has32XMultiPkgs := strings.TrimSpace(*s32xMain) != "" || strings.TrimSpace(*s32xMaster) != "" || strings.TrimSpace(*s32xSlave) != ""
	if len(pkgs) == 0 && !has32XMultiPkgs {
		writeln(stderr, "chibiten build: missing package pattern (usage: chibiten build -target=megadrive|z80|segacd|32x [-o out.md|out.iso|out.32x] <pkg>)")
		return 1
	}

	manifestAnchor := "."
	if len(pkgs) > 0 {
		manifestAnchor = pkgs[0]
	}
	manifest, err := loadProjectManifest(manifestAnchor)
	if err != nil {
		writeln(stderr, err)
		return 1
	}

	targetStr := *target
	if !setFlags["target"] && manifest != nil && manifest.Target != "" {
		targetStr = manifest.Target
	}
	normTarget, err := compiler.NormalizeTarget(targetStr)
	if err != nil {
		writeln(stderr, err)
		return 1
	}

	resolvedOut := strings.TrimSpace(*outPath)
	if resolvedOut == "" {
		outAnchor := manifestAnchor
		if len(pkgs) == 0 {
			outAnchor = firstNonEmptyStr(*s32xMain, *s32xMaster, *s32xSlave, ".")
		}
		resolvedOut = defaultOutputPathForTarget(outAnchor, normTarget)
	}

	cfg := compiler.BuildConfig{
		Target:                  normTarget,
		Title:                   *title,
		TitleExplicit:           titleExplicit,
		Region:                  *region,
		EnableSRAM:              *sram,
		SRAMExplicit:            sramExplicit,
		SegaCDRegion:            *region,
		SegaCDBIOSPath:          *cdBIOS,
		SegaCDSecurityBlockPath: *cdSecurity,
		SegaCDDataDir:           *cdDir,
		SegaCDAudioTracks:       splitCSVFlag(*cdAudio),
		SegaCDMode:              *cdMode,
		SegaCDWordRAM:           *cdWordRAM,
		SegaCDMainPackage:       *cdMain,
		SegaCDSubPackage:        *cdSub,
		SegaCDSubRaw:            *cdSubRaw,
		SegaCDLayout:            *cdLayout,
		S32XMode:                *s32xMode,
		S32XMainPackage:         *s32xMain,
		S32XMasterPackage:       *s32xMaster,
		S32XSlavePackage:        *s32xSlave,
	}
	applyManifestToBuildConfig(&cfg, manifest, setFlags)

	res, err := compiler.BuildToFile(cfg, resolvedOut, pkgs...)
	if err != nil {
		writeln(stderr, err)
		return 1
	}

	if res.Target == compiler.Target32XCD {
		writef(stdout, "Built %s (%s/%s): %d bytes, cue=%s (main=%d B, sub=%d B, sh2=%d B, sdram=%d/%d B)\n",
			resolvedOut, res.Target, res.S32XMode, len(res.ROM), res.CUEPath,
			res.MainBinSize, res.SubBinSize, res.SH2BinSize, res.SH2SDRAMBytes, 256*1024)
		return 0
	}

	if res.Target == compiler.Target32X {
		var mainCode int
		if res.CompiledUnit != nil {
			mainCode = len(res.CompiledUnit.Code)
		}
		var masterCode, slaveCode int
		var totalSDRAM uint32
		if res.SH2Linked != nil {
			masterCode = len(res.SH2Linked.Master.Code)
			slaveCode = len(res.SH2Linked.Slave.Code)
			totalSDRAM = res.SH2Linked.TotalSDRAM
		}
		writef(stdout, "Built %s (%s/%s): %d bytes (m68k_code=%d sh2_master=%d sh2_slave=%d sdram=%d B)\n",
			resolvedOut, res.Target, res.S32XMode, len(res.ROM), mainCode, masterCode, slaveCode, totalSDRAM)
		return 0
	}

	if res.Target == compiler.TargetZ80 && res.Z80Image != nil {
		zi := res.Z80Image
		writef(stdout, "Built %s (%s): %d bytes (code=%d rodata=%d data=%d bss=%d entry=0x%04X)\n",
			resolvedOut, res.Target, len(res.ROM),
			zi.RodataBase-zi.CodeBase, zi.DataBase-zi.RodataBase,
			zi.BSSBase-zi.DataBase, zi.BSSEnd-zi.BSSBase, zi.EntryAddr)
		return 0
	}
	cu := res.CompiledUnit
	if res.Target == compiler.TargetSegaCD {
		if res.SegaCDMode == compiler.SegaCDModeDualCPU && res.MainWRAMProfile != nil && res.SubPRGRAMProfile != nil {
			mp := res.MainWRAMProfile
			sp := res.SubPRGRAMProfile
			writef(stdout, "Built %s (%s/dual-cpu/%s): %d bytes, cue=%s (main WRAM=%d/%d B [code=%d rodata=%d data=%d bss=%d stack~=%d headroom=%d B], sub PRG-RAM=%d/%d B [code=%d rodata=%d data=%d bss=%d stack~=%d cache_headroom=%d B])\n",
				resolvedOut, res.Target, res.SegaCDWordRAM, len(res.ROM), res.CUEPath,
				mp.TotalBytes, mp.BudgetBytes, mp.CodeBytes, mp.RodataBytes, mp.DataBytes, mp.BSSBytes, mp.StackBytes, mp.HeadroomBytes,
				sp.TotalBytes, sp.BudgetBytes, sp.CodeBytes, sp.RodataBytes, sp.DataBytes, sp.BSSBytes, sp.StackBytes, sp.CacheBytes)
			return 0
		}
		writef(stdout, "Built %s (%s/%s): %d bytes, cue=%s (main=%d B, wordram=%d/%d B, code=%d rodata=%d data=%d bss=%d stack~=%d)\n",
			resolvedOut, res.Target, res.SegaCDLayout, len(res.ROM), res.CUEPath, res.MainBinSize,
			res.WordRAMUsed, checker.DefaultSegaCDWordRAM2MBudget,
			len(cu.Code), len(cu.Rodata), len(cu.Data), cu.BSSSize, cu.StackBytes)
		return 0
	}
	if len(res.Z80Images) > 0 {
		var zBytes int
		for _, zi := range res.Z80Images {
			zBytes += len(zi.Binary)
		}
		writef(stdout, "Built %s (%s): %d bytes (code=%d rodata=%d data=%d bss=%d stack~=%d z80=%d/%dB)\n",
			resolvedOut, res.Target, len(res.ROM), len(cu.Code), len(cu.Rodata), len(cu.Data), cu.BSSSize, cu.StackBytes, len(res.Z80Images), zBytes)
		return 0
	}
	writef(stdout, "Built %s (%s): %d bytes (code=%d rodata=%d data=%d bss=%d stack~=%d)\n",
		resolvedOut, res.Target, len(res.ROM), len(cu.Code), len(cu.Rodata), len(cu.Data), cu.BSSSize, cu.StackBytes)
	return 0
}

func defaultOutputPathForTarget(pkgPattern, target string) string {
	clean := strings.TrimSuffix(pkgPattern, "/...")
	clean = strings.TrimRight(clean, "/\\")
	base := filepath.Base(clean)
	if base == "" || base == "." || base == string(filepath.Separator) {
		if wd, err := os.Getwd(); err == nil {
			base = filepath.Base(wd)
		} else {
			base = "out"
		}
	}
	switch target {
	case compiler.TargetSegaCD, compiler.Target32XCD:
		return base + ".iso"
	case compiler.Target32X:
		return base + ".32x"
	case compiler.TargetZ80:
		return base + ".z80"
	default:
		return base + ".md"
	}
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func splitCSVFlag(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func loadProjectManifest(pkgPattern string) (*compiler.Manifest, error) {
	clean := strings.TrimSuffix(pkgPattern, "/...")
	if st, err := os.Stat(clean); err == nil && st.IsDir() {
		if m, err := compiler.LoadManifest(clean); err != nil || m != nil {
			return m, err
		}
	}
	return compiler.LoadManifest(".")
}

func applyManifestToBuildConfig(cfg *compiler.BuildConfig, m *compiler.Manifest, setFlags map[string]bool) {
	if m == nil {
		return
	}
	if !setFlags["title"] && cfg.Title == "" && m.Title != "" {
		cfg.Title = m.Title
	}
	if !setFlags["region"] && cfg.Region == "" && m.Region != "" {
		cfg.Region = m.Region
		cfg.SegaCDRegion = m.Region
	}
	if !setFlags["cd-mode"] && cfg.SegaCDMode == "" && m.SegaCD.Mode != "" {
		cfg.SegaCDMode = m.SegaCD.Mode
	}
	if !setFlags["cd-word-ram"] && cfg.SegaCDWordRAM == "" && m.SegaCD.WordRAM != "" {
		cfg.SegaCDWordRAM = m.SegaCD.WordRAM
	}
	if !setFlags["cd-layout"] && cfg.SegaCDLayout == "" && m.SegaCD.Layout != "" {
		cfg.SegaCDLayout = m.SegaCD.Layout
	}
	if !setFlags["cd-main"] && cfg.SegaCDMainPackage == "" && m.SegaCD.MainPackage != "" {
		cfg.SegaCDMainPackage = m.SegaCD.MainPackage
	}
	if !setFlags["cd-dir"] && cfg.SegaCDDataDir == "" && m.SegaCD.DataDir != "" {
		cfg.SegaCDDataDir = m.SegaCD.DataDir
	}
	if !setFlags["cd-audio"] && len(cfg.SegaCDAudioTracks) == 0 && len(m.SegaCD.AudioTracks) > 0 {
		cfg.SegaCDAudioTracks = append([]string(nil), m.SegaCD.AudioTracks...)
	}
	if !setFlags["cd-sub"] && cfg.SegaCDSubPackage == "" && m.SegaCD.SubPackage != "" {
		cfg.SegaCDSubPackage = m.SegaCD.SubPackage
	}
	if !setFlags["cd-sub-raw"] && !cfg.SegaCDSubRaw && m.SegaCD.SubRaw {
		cfg.SegaCDSubRaw = true
	}
	if !setFlags["cd-bios"] && cfg.SegaCDBIOSPath == "" && m.SegaCD.BIOS != "" {
		cfg.SegaCDBIOSPath = m.SegaCD.BIOS
	}
	if !setFlags["cd-security"] && cfg.SegaCDSecurityBlockPath == "" && m.SegaCD.SecurityBlock != "" {
		cfg.SegaCDSecurityBlockPath = m.SegaCD.SecurityBlock
	}
	if !setFlags["32x-mode"] && cfg.S32XMode == "" && m.S32X.Mode != "" {
		cfg.S32XMode = m.S32X.Mode
	}
	if !setFlags["32x-main"] && cfg.S32XMainPackage == "" && m.S32X.MainPackage != "" {
		cfg.S32XMainPackage = m.S32X.MainPackage
	}
	if !setFlags["32x-master"] && cfg.S32XMasterPackage == "" && m.S32X.MasterPackage != "" {
		cfg.S32XMasterPackage = m.S32X.MasterPackage
	}
	if !setFlags["32x-slave"] && cfg.S32XSlavePackage == "" && m.S32X.SlavePackage != "" {
		cfg.S32XSlavePackage = m.S32X.SlavePackage
	}
	if !setFlags["cd-sub"] && cfg.SegaCDSubPackage == "" && m.S32X.SubPackage != "" {
		cfg.SegaCDSubPackage = m.S32X.SubPackage
	}
	if cfg.Target == compiler.Target32X || cfg.Target == compiler.Target32XCD {
		if cfg.Dir == "" && m.Dir != "" {
			cfg.Dir = m.Dir
		}
	}
	if mode, err := compiler.NormalizeSegaCDMode(cfg.SegaCDMode); err == nil && mode == compiler.SegaCDModeDualCPU {
		if cfg.Dir == "" && m.Dir != "" {
			cfg.Dir = m.Dir
		}
	}
}
