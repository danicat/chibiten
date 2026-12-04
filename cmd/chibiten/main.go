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

	"github.com/danicat/chibiten/internal/bake"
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
	writeln(w, "  chibiten run [-target megadrive|segacd] [-emu auto|PATH] [-o out.md|out.iso] <pkg>")
	writeln(w, "  chibiten doctor [pkg]")
	writeln(w, "  chibiten check [-target megadrive|z80|segacd] [-profile] <pkg...>")
	writeln(w, "  chibiten build [-target megadrive|z80|segacd] [-o out.md|out.iso] [-title TITLE] [-sram] [segacd flags] <pkg...>")
	writeln(w, "  chibiten bake [-o assets_gen.go] [-pkg PKG] <manifest.json>")
	writeln(w, "  chibiten audio <live|check|bake|wav|presets> [args...]")
	writeln(w, "  chibiten bios [-o chibiten_cd_bios.bin] [-minimal]")
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	target := fs.String("target", compiler.TargetMegaDrive, "target console (megadrive, z80, segacd)")
	profile := fs.Bool("profile", false, "print detailed WRAM breakdown and top symbols")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	pkgs := fs.Args()
	if len(pkgs) == 0 {
		writeln(stderr, "chibiten check: missing package pattern (usage: chibiten check [-target megadrive|z80|segacd] [-profile] <pkg...>)")
		return 1
	}

	res, err := compiler.Check(compiler.CheckConfig{Target: *target}, pkgs...)
	if res != nil {
		for _, w := range res.WRAMProfile.SpillWarnings {
			writef(stderr, "WARNING: %s:%d:%d: global %s.%s (%d bytes) spilled to .data because its address was taken at %s:%d:%d (consider //chibiten:rodata or read-only access)\n",
				w.Pos.Filename, w.Pos.Line, w.Pos.Column, w.Pkg, w.Name, w.Bytes, w.AddrPos.Filename, w.AddrPos.Line, w.AddrPos.Column)
		}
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
	}
	return 0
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
		writef(w, "Top %d WRAM symbols:\n", limit)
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
		writef(w, "Top %d stack frames:\n", len(p.TopStackFrames))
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
		writef(w, "Worst-case stack path (%d B): %s\n", p.EstStackBytes, strings.Join(p.MaxStackPath, " -> "))
	}
}

func runBuild(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(stderr)
	target := fs.String("target", compiler.TargetMegaDrive, "target console (megadrive, z80, segacd; planned: 32x)")
	outPath := fs.String("o", "", "output ROM/ISO file path")
	title := fs.String("title", "", "ROM/disc header title")
	sram := fs.Bool("sram", false, "enable battery-backed cartridge SRAM in header")
	region := fs.String("region", "", "target region (for segacd: us, eu, jp)")
	cdBIOS := fs.String("cd-bios", "", "path to user-supplied 128 KB Sega CD BIOS for local security block extraction")
	cdSecurity := fs.String("cd-security", "", "path to raw Sega CD region security block (<= 0x600 bytes)")
	cdDir := fs.String("cd-dir", "", "directory of extra files to include in Sega CD ISO-9660 root")
	cdAudio := fs.String("cd-audio", "", "comma-separated Red Book CD-DA audio tracks (.wav/.bin) for Track 02..99")
	cdSub := fs.String("cd-sub", "", "optional Go package extending built-in Sega CD Sub-CPU SP (use -cd-sub-raw for bare-metal $006000 takeover)")
	cdSubRaw := fs.Bool("cd-sub-raw", false, "compile -cd-sub as a bare-metal $006000 Sub-CPU SP replacing the built-in dispatcher")
	cdLayout := fs.String("cd-layout", "", "Sega CD Main-CPU layout: '2m' (256 KB Word RAM) or 'wram' (<=63 KB WRAM-resident for 1M/1M double buffering)")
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
	if len(pkgs) == 0 {
		writeln(stderr, "chibiten build: missing package pattern (usage: chibiten build -target=megadrive|z80|segacd [-o out.md|out.iso] <pkg>)")
		return 1
	}

	manifest, err := loadProjectManifest(pkgs[0])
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
		resolvedOut = defaultOutputPathForTarget(pkgs[0], normTarget)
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
		SegaCDSubPackage:        *cdSub,
		SegaCDSubRaw:            *cdSubRaw,
		SegaCDLayout:            *cdLayout,
	}
	applyManifestToBuildConfig(&cfg, manifest, setFlags)

	res, err := compiler.BuildToFile(cfg, resolvedOut, pkgs...)
	if err != nil {
		writeln(stderr, err)
		return 1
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

func runBake(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("bake", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outGo := fs.String("o", "", "output generated Go file path (default assets_gen.go)")
	pkgName := fs.String("pkg", "", "target Go package name override")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	rest := fs.Args()
	if len(rest) != 1 {
		writeln(stderr, "chibiten bake: expected single <manifest.json> path (usage: chibiten bake [-o assets_gen.go] [-pkg PKG] <manifest.json>)")
		return 1
	}

	res, err := bake.BakeFile(rest[0], bake.Options{
		PackageName: *pkgName,
		OutputGo:    *outGo,
	})
	if err != nil {
		writeln(stderr, err)
		return 1
	}

	palSummary := "none"
	if len(res.Summary.PaletteSummaries) > 0 {
		palSummary = strings.Join(res.Summary.PaletteSummaries, ", ")
	}
	writef(stdout, "Baked %s: tiles=%d unique (%d active incl. blank Tile 0), palettes=[%s], scenes=%d, maps=%d, audio=%d\n",
		res.OutputGoPath, res.Summary.UniqueTiles, res.Summary.ActiveTiles, palSummary,
		res.Summary.SceneCount, res.Summary.TilemapCount, res.Summary.AudioCount)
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
	case compiler.TargetSegaCD:
		return base + ".iso"
	case compiler.TargetZ80:
		return base + ".z80"
	default:
		return base + ".md"
	}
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
	if !setFlags["cd-layout"] && cfg.SegaCDLayout == "" && m.SegaCD.Layout != "" {
		cfg.SegaCDLayout = m.SegaCD.Layout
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
}
