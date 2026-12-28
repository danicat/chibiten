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
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/rom"
)

func runExec(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	target := fs.String("target", compiler.TargetMegaDrive, "target console (megadrive, segacd)")
	emu := fs.String("emu", "", "build console image and launch emulator ('auto' or path to blastem/ares/retroarch)")
	outPath := fs.String("o", "", "output ROM/ISO path when launching in emulator")
	region := fs.String("region", "", "Sega CD region (us, eu, jp)")
	cdBIOS := fs.String("cd-bios", "", "path to 128 KB Sega CD BIOS, or 'universal' for Chibiten's clean-room test BIOS")
	cdSecurity := fs.String("cd-security", "", "path to raw Sega CD region security block")
	cdDir := fs.String("cd-dir", "", "directory of extra files to include in Sega CD ISO-9660 root")
	cdAudio := fs.String("cd-audio", "", "comma-separated CD-DA audio tracks (.wav/.bin)")
	cdSub := fs.String("cd-sub", "", "Sub-CPU Go package (dual-cpu sim package, or single-cpu SP extension)")
	cdSubRaw := fs.Bool("cd-sub-raw", false, "compile -cd-sub as bare-metal $006000 Sub-CPU SP")
	cdLayout := fs.String("cd-layout", "", "Sega CD single-CPU Main layout ('2m' or 'wram')")
	cdMode := fs.String("cd-mode", "", "Sega CD architecture mode ('single-cpu' or 'dual-cpu')")
	cdWordRAM := fs.String("cd-word-ram", "", "Dual-CPU Sega CD Word RAM mode ('1m' or '2m')")
	cdMain := fs.String("cd-main", "", "Dual-CPU Sega CD Main-68K Go package (overrides [segacd].main_package)")
	unrestricted := fs.Bool("unrestricted", false, "disable desktop hardware limit parity (sets CHIBITEN_UNRESTRICTED=1)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}
	setFlags := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) {
		setFlags[f.Name] = true
	})
	pkgs := fs.Args()
	if len(pkgs) != 1 {
		writeln(stderr, "chibiten run: expected single package pattern (usage: chibiten run [-target megadrive|segacd] [-emu auto|PATH] [-o out.md|out.iso] <pkg>)")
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
	if normTarget != compiler.TargetMegaDrive && normTarget != compiler.TargetSegaCD {
		writef(stderr, "chibiten run: unsupported target %q (supported: megadrive, segacd)\n", normTarget)
		return 1
	}

	emuChoice := strings.TrimSpace(*emu)
	hasConsoleFlags := setFlags["o"] || setFlags["region"] || setFlags["cd-bios"] ||
		setFlags["cd-security"] || setFlags["cd-dir"] || setFlags["cd-audio"] ||
		setFlags["cd-mode"] || setFlags["cd-word-ram"] || setFlags["cd-main"] ||
		setFlags["cd-sub"] || setFlags["cd-sub-raw"] || setFlags["cd-layout"] ||
		(manifest != nil && strings.TrimSpace(manifest.SegaCD.BIOS) != "")
	if emuChoice == "" && !hasConsoleFlags {
		cmd := exec.Command("go", "run", pkgs[0])
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		cmd.Stdin = os.Stdin
		if *unrestricted {
			cmd.Env = append(os.Environ(), "CHIBITEN_UNRESTRICTED=1")
		}
		if err := cmd.Run(); err != nil {
			writef(stderr, "chibiten run: %v\n", err)
			return 1
		}
		return 0
	}
	if emuChoice == "" {
		emuChoice = "auto"
	}

	emuBin := emuChoice
	if emuBin == "auto" {
		detected := detectEmulator()
		if detected == "" {
			writeln(stderr, "chibiten run: no Mega Drive / Sega CD emulator found (install blastem, ares, or mednafen, or pass -emu /path/to/emu)")
			return 1
		}
		emuBin = detected
	}

	resolvedOut := strings.TrimSpace(*outPath)
	if resolvedOut == "" {
		tmpOutDir, err := os.MkdirTemp("", "chibiten-run-*")
		if err != nil {
			writef(stderr, "chibiten run: create temp output dir: %v\n", err)
			return 1
		}
		defer func() { _ = os.RemoveAll(tmpOutDir) }()
		resolvedOut = filepath.Join(tmpOutDir, defaultOutputPathForTarget(pkgs[0], normTarget))
	}

	cfg := compiler.BuildConfig{
		Target:                  normTarget,
		Region:                  *region,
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
	}
	applyManifestToBuildConfig(&cfg, manifest, setFlags)

	useUniversalBIOS := strings.EqualFold(strings.TrimSpace(cfg.SegaCDBIOSPath), "universal")
	if useUniversalBIOS {
		cfg.SegaCDBIOSPath = ""
	}
	res, err := compiler.BuildToFile(cfg, resolvedOut, pkgs[0])
	if err != nil {
		writeln(stderr, err)
		return 1
	}
	cu := res.CompiledUnit
	launchPath := resolvedOut
	if res.Target == compiler.TargetSegaCD {
		launchPath = res.CUEPath
		if res.SegaCDMode == compiler.SegaCDModeDualCPU && res.MainWRAMProfile != nil && res.SubPRGRAMProfile != nil {
			mp := res.MainWRAMProfile
			sp := res.SubPRGRAMProfile
			writef(stdout, "Built %s (%s/dual-cpu/%s, %d bytes, cue=%s; main WRAM=%d/%d B, sub PRG-RAM=%d/%d B, cache_headroom=%d B)\n",
				resolvedOut, res.Target, res.SegaCDWordRAM, len(res.ROM), res.CUEPath,
				mp.TotalBytes, mp.BudgetBytes, sp.TotalBytes, sp.BudgetBytes, sp.CacheBytes)
		} else {
			writef(stdout, "Built %s (%d bytes, cue=%s; main=%d B, code=%d rodata=%d data=%d bss=%d stack~=%d)\n",
				resolvedOut, len(res.ROM), res.CUEPath, res.MainBinSize, len(cu.Code), len(cu.Rodata), len(cu.Data), cu.BSSSize, cu.StackBytes)
		}
	} else {
		writef(stdout, "Built %s (%d bytes; code=%d rodata=%d data=%d bss=%d stack~=%d)\n",
			resolvedOut, len(res.ROM), len(cu.Code), len(cu.Rodata), len(cu.Data), cu.BSSSize, cu.StackBytes)
	}
	writef(stdout, "Launching %s %s\n", emuBin, launchPath)

	cmd := exec.Command(emuBin, launchPath)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if useUniversalBIOS && res.Target == compiler.TargetSegaCD {
		emuName := strings.ToLower(filepath.Base(emuBin))
		if !strings.Contains(emuName, "blastem") {
			writef(stderr, "chibiten run: -cd-bios universal auto-configuration only supports BlastEm (got %q); generate a BIOS with 'chibiten bios' and configure %q directly\n", emuBin, emuName)
			return 1
		}
		tmpHome, err := os.MkdirTemp("", "chibiten-cd-bios-*")
		if err != nil {
			writef(stderr, "chibiten run: create temp BIOS dir: %v\n", err)
			return 1
		}
		defer func() { _ = os.RemoveAll(tmpHome) }()
		biosBytes, err := rom.BuildCleanRoomSegaCDBIOS()
		if err != nil {
			writef(stderr, "chibiten run: build universal BIOS: %v\n", err)
			return 1
		}
		biosPath := filepath.Join(tmpHome, "chibiten_cd_bios.bin")
		if err := os.WriteFile(biosPath, biosBytes, 0o644); err != nil {
			writef(stderr, "chibiten run: write universal BIOS: %v\n", err)
			return 1
		}
		cfgDir := filepath.Join(tmpHome, ".config", "blastem")
		if err := os.MkdirAll(cfgDir, 0o755); err != nil {
			writef(stderr, "chibiten run: mkdir blastem config: %v\n", err)
			return 1
		}
		cfg := fmt.Sprintf("system {\n\tscd_bios_us %q\n\tscd_bios_jp %q\n\tscd_bios_eu %q\n}\n", biosPath, biosPath, biosPath)
		if err := os.WriteFile(filepath.Join(cfgDir, "blastem.cfg"), []byte(cfg), 0o644); err != nil {
			writef(stderr, "chibiten run: write blastem.cfg: %v\n", err)
			return 1
		}
		cmd.Env = append(os.Environ(),
			"HOME="+tmpHome,
			"XDG_CONFIG_HOME="+filepath.Join(tmpHome, ".config"),
		)
	}
	if err := cmd.Run(); err != nil {
		writef(stderr, "chibiten run: emulator exited with error: %v\n", err)
		return 1
	}
	return 0
}

func detectEmulator() string {
	candidates := []string{
		"blastem",
		"ares",
		"mednafen",
		"retroarch",
		"/Applications/blastem/blastem",
		"/Applications/ares.app/Contents/MacOS/ares",
	}
	for _, c := range candidates {
		if strings.HasPrefix(c, "/") {
			if st, err := os.Stat(c); err == nil && !st.IsDir() {
				return c
			}
			continue
		}
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return ""
}
