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
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/internal/compiler"
)

func runExec(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	emu := fs.String("emu", "", "build Mega Drive ROM and launch emulator ('auto' or path to blastem/ares/retroarch)")
	outPath := fs.String("o", "", "output ROM path when -emu is set")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	pkgs := fs.Args()
	if len(pkgs) != 1 {
		writeln(stderr, "chibiten run: expected single package pattern (usage: chibiten run [-emu auto|PATH] [-o out.md] <pkg>)")
		return 1
	}

	emuChoice := strings.TrimSpace(*emu)
	if emuChoice == "" {
		cmd := exec.Command("go", "run", pkgs[0])
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		cmd.Stdin = os.Stdin
		if err := cmd.Run(); err != nil {
			writef(stderr, "chibiten run: %v\n", err)
			return 1
		}
		return 0
	}

	emuBin := emuChoice
	if emuBin == "auto" {
		detected := detectEmulator()
		if detected == "" {
			writeln(stderr, "chibiten run: no Mega Drive emulator found (install blastem, ares, or mednafen, or pass -emu /path/to/emu)")
			return 1
		}
		emuBin = detected
	}

	resolvedOut := strings.TrimSpace(*outPath)
	if resolvedOut == "" {
		resolvedOut = filepath.Join(os.TempDir(), defaultOutputPath(pkgs[0]))
	}
	res, err := compiler.BuildToFile(compiler.BuildConfig{Target: compiler.TargetMegaDrive}, resolvedOut, pkgs[0])
	if err != nil {
		writeln(stderr, err)
		return 1
	}
	cu := res.CompiledUnit
	writef(stdout, "Built %s (%d bytes; code=%d rodata=%d data=%d bss=%d stack~=%d)\n",
		resolvedOut, len(res.ROM), len(cu.Code), len(cu.Rodata), len(cu.Data), cu.BSSSize, cu.StackBytes)
	writef(stdout, "Launching %s %s\n", emuBin, resolvedOut)

	cmd := exec.Command(emuBin, resolvedOut)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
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
