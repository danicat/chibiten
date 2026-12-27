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
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/rom"
)

const biosDirectColorBuildTags = "-tags=chibiten_md,chibiten_console,chibiten_target_md,chibiten_cpu_m68k,cdbios_directcolor"

func runBIOS(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "build" {
		args = args[1:]
	}

	fs := flag.NewFlagSet("bios", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outPath := fs.String("o", "chibiten_cd_bios.bin", "output path for the 128 KB clean-room universal Sega CD BIOS ROM")
	minimal := fs.Bool("minimal", false, "emit minimal headless bootloader without the Chibiten BIOS UI")
	directColor := fs.Bool("directcolor", false, "enable 512-color Direct Color CRAM DMA boot intro (requires real hardware, BlastEm, Exodus, or jgenesis)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}
	if fs.NArg() != 0 {
		writeln(stderr, "chibiten bios: unexpected positional arguments (usage: chibiten bios [build] [-o chibiten_cd_bios.bin] [-minimal] [-directcolor])")
		return 1
	}
	if *minimal && *directColor {
		writeln(stderr, "chibiten bios: -directcolor cannot be combined with -minimal (minimal BIOS omits the Chibiten UI)")
		return 1
	}

	resolved := strings.TrimSpace(*outPath)
	if resolved == "" {
		writeln(stderr, "chibiten bios: output path must not be empty")
		return 1
	}

	var (
		bios []byte
		err  error
		desc = "clean-room universal Sega CD BIOS"
	)
	if !*minimal {
		repoRoot, ok := findChibitenRepoRoot()
		if !ok {
			writeln(stderr, "chibiten bios: could not locate internal/bios/cdbios in the chibiten repository (run from the chibiten repo or pass -minimal for the headless bootloader)")
			return 1
		}
		buildCfg := compiler.BuildConfig{
			Target: compiler.TargetMegaDrive,
			Dir:    repoRoot,
		}
		desc = "clean-room universal Sega CD BIOS with Chibiten UI"
		if *directColor {
			buildCfg.BuildFlags = []string{biosDirectColorBuildTags}
			desc = "clean-room universal Sega CD BIOS with Chibiten UI (512-color Direct Color intro)"
		}
		res, buildErr := compiler.Build(buildCfg, "./internal/bios/cdbios")
		if buildErr != nil {
			writef(stderr, "chibiten bios: compile internal/bios/cdbios UI: %v\n", buildErr)
			return 1
		}
		bios, err = rom.BuildCleanRoomSegaCDBIOSWithUI(res.CompiledUnit)
	} else {
		bios, err = rom.BuildCleanRoomSegaCDBIOS()
	}
	if err != nil {
		writef(stderr, "chibiten bios: %v\n", err)
		return 1
	}
	if dir := filepath.Dir(resolved); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			writef(stderr, "chibiten bios: mkdir %q: %v\n", dir, err)
			return 1
		}
	}
	if err := os.WriteFile(resolved, bios, 0o644); err != nil {
		writef(stderr, "chibiten bios: write %q: %v\n", resolved, err)
		return 1
	}
	writef(stdout, "Wrote %s (%d bytes, %s)\n", resolved, len(bios), desc)
	return 0
}

func findChibitenRepoRoot() (string, bool) {
	dir, err := os.Getwd()
	if err != nil {
		return "", false
	}
	for {
		uiMain := filepath.Join(dir, "internal", "bios", "cdbios", "main.go")
		goMod := filepath.Join(dir, "go.mod")
		if _, err := os.Stat(uiMain); err == nil {
			if _, err := os.Stat(goMod); err == nil {
				return dir, true
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}
