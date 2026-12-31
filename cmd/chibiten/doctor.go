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
	"fmt"
	"io"
	"os/exec"
	"runtime"
	"strings"

	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/mdtest/libretro"
)

func runDoctor(args []string, stdout, stderr io.Writer) int {
	writeln(stdout, "Chibiten Doctor")
	writef(stdout, "  Go toolchain : %s (%s/%s)\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)

	if emu := detectEmulator(); emu != "" {
		writef(stdout, "  Emulator     : %s\n", emu)
		writef(stdout, "  Sega CD      : ready (pure-Go ISO-9660/CUE builder; emulator %s detected)\n", emu)
	} else {
		writeln(stdout, "  Emulator     : not found (install blastem or ares for Mega Drive / Sega CD testing)")
		writeln(stdout, "  Sega CD      : ready (pure-Go ISO-9660/CUE builder; install blastem or ares for emulator boot)")
	}

	writef(stdout, "  Sega 32X     : %s\n", format32XStatus(detect32XEmulator()))

	writef(stdout, "  Verify core  : %s\n", formatVerifyCoreStatus(
		libretro.Supported(),
		libretro.DefaultCorePath(),
		libretro.DefaultSystemDir(),
		runtime.GOOS,
		runtime.GOARCH,
	))
	writef(stdout, "  Verify 32X   : %s\n", formatVerify32XCoreStatus(
		libretro.Supported(),
		libretro.Default32XCorePath(),
		runtime.GOOS,
		runtime.GOARCH,
	))

	for _, tool := range []string{"golangci-lint", "godoctor"} {
		if p, err := exec.LookPath(tool); err == nil {
			writef(stdout, "  %-12s : %s\n", tool, p)
		} else {
			writef(stdout, "  %-12s : not installed (optional)\n", tool)
		}
	}

	if len(args) > 0 {
		res, err := compiler.Check(compiler.CheckConfig{}, args...)
		if err != nil {
			writef(stderr, "  Package check (%s): FAILED\n%v\n", strings.Join(args, " "), err)
			return 1
		}
		p := res.WRAMProfile
		writef(stdout, "  Package check (%s): OK (.data=%d B, .bss=%d B, stack~=%d B, spills=%d)\n",
			strings.Join(args, " "), p.StaticDataBytes, p.StaticBSSBytes, p.EstStackBytes, len(p.SpillWarnings))
	}
	return 0
}

func formatVerifyCoreStatus(supported bool, corePath, systemDir, goos, goarch string) string {
	if !supported {
		return fmt.Sprintf("unavailable (chibiten verify requires cgo on macOS/Linux; current %s/%s — rebuild with CGO_ENABLED=1 on darwin/linux)", goos, goarch)
	}
	if corePath == "" {
		return "not found (chibiten verify requires Genesis Plus GX libretro core; install RetroArch core or pass -core <path> and -system-dir <dir>)"
	}
	if systemDir == "" {
		return fmt.Sprintf("ready for Mega Drive (%s; system dir not found — pass -system-dir <dir> with bios_CD_{U,E,J}.bin for Sega CD)", corePath)
	}
	return fmt.Sprintf("ready (%s; system dir %s)", corePath, systemDir)
}

func format32XStatus(emuBin, corePath string) string {
	if emuBin == "" {
		return "emulator not found (pure-Go .32x ROM builder ready; install ares or RetroArch + picodrive_libretro to launch .32x ROMs)"
	}
	if corePath != "" {
		return fmt.Sprintf("ready (pure-Go .32x ROM builder; emulator %s with core %s)", emuBin, corePath)
	}
	return fmt.Sprintf("ready (pure-Go .32x ROM builder; emulator %s detected)", emuBin)
}

func formatVerify32XCoreStatus(supported bool, corePath, goos, goarch string) string {
	if !supported {
		return fmt.Sprintf("unavailable (chibiten verify requires cgo on macOS/Linux; current %s/%s — rebuild with CGO_ENABLED=1 on darwin/linux)", goos, goarch)
	}
	if corePath == "" {
		return "not found (32X verification requires picodrive_libretro — Genesis Plus GX does not emulate 32X; install PicoDrive core in RetroArch or pass -core <path>)"
	}
	return fmt.Sprintf("ready (%s)", corePath)
}
