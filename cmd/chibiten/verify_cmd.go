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
	"encoding/json"
	"errors"
	"flag"
	"io"
	"strings"

	"github.com/danicat/chibiten/internal/mdtest/libretro"
)

func runVerifyCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	corePath := fs.String("core", "", "path to libretro core shared library (defaults to auto-discovered genesis_plus_gx_libretro)")
	systemDir := fs.String("system-dir", "", "directory containing BIOS files such as bios_CD_{U,E,J}.bin (defaults to RetroArch system dir)")
	frames := fs.Int("frames", libretro.DefaultFrames, "number of emulated frames to run")
	shotSpec := fs.String("shot", "", "comma-separated 1-based frame indices to capture as PNGs (e.g. 60,180,300)")
	outDir := fs.String("out", "", "output directory for PNG screenshots")
	inputSpec := fs.String("input", "", "scripted joypad inputs (e.g. 220:start,260:right+b or 220-230:start)")
	asJSON := fs.Bool("json", false, "emit verification report as JSON")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}

	pos := fs.Args()
	if len(pos) != 1 {
		writeln(stderr, "chibiten verify: expected single <rom-or-cue-path> (usage: chibiten verify [-core PATH] [-system-dir DIR] [-frames N] [-shot 60,180] [-out DIR] [-input SPEC] [-json] <rom-or-cue-path>)")
		return 1
	}

	if *frames < 1 {
		writeln(stderr, "chibiten verify: -frames must be >= 1")
		return 1
	}

	shots, err := libretro.ParseShotFrames(*shotSpec)
	if err != nil {
		writef(stderr, "chibiten verify: %v\n", err)
		return 1
	}

	inputs, err := libretro.ParseInputSpec(*inputSpec)
	if err != nil {
		writef(stderr, "chibiten verify: %v\n", err)
		return 1
	}

	rep, err := libretro.Run(libretro.Config{
		CorePath:    strings.TrimSpace(*corePath),
		SystemDir:   strings.TrimSpace(*systemDir),
		ContentPath: pos[0],
		Frames:      *frames,
		ShotFrames:  shots,
		OutDir:      strings.TrimSpace(*outDir),
		Inputs:      inputs,
	})
	if err != nil {
		writef(stderr, "chibiten verify: %v\n", err)
		return 1
	}

	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			writef(stderr, "chibiten verify: encode JSON: %v\n", err)
			return 1
		}
		return 0
	}

	writef(stdout, "Verify OK: %s\n", rep.ContentPath)
	writef(stdout, "  Core:        %s\n", rep.CorePath)
	writef(stdout, "  Frames:      %d (elapsed %s, %.1f fps core)\n", rep.FramesRun, rep.Elapsed.Round(1000000), rep.FPS)
	writef(stdout, "  Video:       %dx%d, non-black=%d/%d, peak unique colors=%d\n",
		rep.Width, rep.Height, rep.NonBlackFrames, rep.FramesRun, rep.UniqueColorsPeak)
	writef(stdout, "  Audio RMS:   %.5f (%.0f Hz)\n", rep.AudioRMS, rep.SampleRate)
	if len(rep.Screenshots) > 0 {
		writef(stdout, "  Screenshots: %s\n", strings.Join(rep.Screenshots, ", "))
	}
	return 0
}
