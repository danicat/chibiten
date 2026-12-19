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
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/audio/csb"
	"github.com/danicat/chibiten/internal/audiolive"
	"github.com/danicat/chibiten/internal/cmml"
)

func runAudio(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printAudioUsage(stderr)
		return 1
	}
	switch args[0] {
	case "live":
		return runAudioLive(args[1:], stdout, stderr)
	case "check":
		return runAudioCheck(args[1:], stdout, stderr)
	case "bake":
		return runAudioBake(args[1:], stdout, stderr)
	case "wav":
		return runAudioWAV(args[1:], stdout, stderr)
	case "presets":
		return runAudioPresets(stdout)
	case "help", "-h", "--help":
		printAudioUsage(stdout)
		return 0
	default:
		writef(stderr, "chibiten audio: unknown subcommand %q\n\n", args[0])
		printAudioUsage(stderr)
		return 1
	}
}

func printAudioUsage(w io.Writer) {
	writeln(w, "Chibiten .cmml audio authoring, live-coding player, and .csb compiler")
	writeln(w, "")
	writeln(w, "Usage:")
	writeln(w, "  chibiten audio live <file.cmml>                             Realtime multi-track player with hot-reload")
	writeln(w, "  chibiten audio check <file.cmml>                            Validate syntax, bar timing, and MD chip limits")
	writeln(w, "  chibiten audio bake [-o out.csb] [-go ids.go] [-pkg PKG] <file.cmml...>")
	writeln(w, "  chibiten audio wav [-o out.wav] [-loops N] [-song NAME] [-sfx NAME] <file.cmml>")
	writeln(w, "  chibiten audio presets                                      List built-in YM2612 FM and SN76489 PSG presets")
}

func runAudioLive(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("audio live", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if fs.NArg() != 1 {
		writeln(stderr, "usage: chibiten audio live <file.cmml>")
		return 1
	}
	if err := audiolive.RunLiveCLI(fs.Arg(0), stdout, stderr); err != nil {
		writeln(stderr, err)
		return 1
	}
	return 0
}

func runAudioCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("audio check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if fs.NArg() < 1 {
		writeln(stderr, "usage: chibiten audio check <file.cmml...>")
		return 1
	}
	for _, path := range fs.Args() {
		res, err := cmml.CompileFile(path)
		if err != nil {
			writeln(stderr, err)
			return 1
		}
		writef(stdout, "OK (%s): %d B .csb | songs=%d (%d bars, %.2fs) | sfx=%d | fm_patches=%d | psg_patches=%d | macros=%d | samples=%d\n",
			path, len(res.Raw), len(res.SongNames), res.TotalBars, res.DurationSec,
			len(res.SFXNames), len(res.Bank.FMPatches), len(res.Bank.PSGPatches),
			len(res.Bank.Macros), len(res.Bank.Samples))
	}
	return 0
}

func runAudioBake(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("audio bake", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outCSB := fs.String("o", "", "output .csb sound bank path (default: <input>.csb)")
	outGo := fs.String("go", "", "optional Go constants file to emit")
	pkgName := fs.String("pkg", "main", "package name for generated Go constants")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if fs.NArg() < 1 {
		writeln(stderr, "usage: chibiten audio bake [-o out.csb] [-go ids.go] [-pkg PKG] <file.cmml...>")
		return 1
	}
	inPaths := fs.Args()
	res, err := cmml.CompileFiles(inPaths)
	if err != nil {
		writeln(stderr, err)
		return 1
	}
	csbPath := *outCSB
	if csbPath == "" {
		csbPath = strings.TrimSuffix(inPaths[0], filepath.Ext(inPaths[0])) + ".csb"
	}
	if err := os.MkdirAll(filepath.Dir(csbPath), 0o755); err != nil {
		writeln(stderr, err)
		return 1
	}
	if err := os.WriteFile(csbPath, res.Raw, 0o644); err != nil {
		writeln(stderr, err)
		return 1
	}
	writef(stdout, "Baked %s (%d bytes, %d songs, %d sfx)\n", csbPath, len(res.Raw), len(res.SongNames), len(res.SFXNames))

	if *outGo != "" {
		if err := os.MkdirAll(filepath.Dir(*outGo), 0o755); err != nil {
			writeln(stderr, err)
			return 1
		}
		if err := os.WriteFile(*outGo, []byte(res.EmitGoConstants(*pkgName)), 0o644); err != nil {
			writeln(stderr, err)
			return 1
		}
		writef(stdout, "Wrote Go constants to %s (package %s)\n", *outGo, *pkgName)
	}
	return 0
}

func runAudioWAV(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("audio wav", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outWAV := fs.String("o", "", "output .wav file path (default: <input>.wav)")
	loops := fs.Int("loops", 1, "number of song passes to render")
	songName := fs.String("song", "", "render a specific named song (default: first song)")
	sfxName := fs.String("sfx", "", "render a specific named SFX cue instead of the song")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	if fs.NArg() != 1 {
		writeln(stderr, "usage: chibiten audio wav [-o out.wav] [-loops N] [-song NAME] [-sfx NAME] <file.cmml>")
		return 1
	}
	inPath := fs.Arg(0)
	wavPath := *outWAV
	if wavPath == "" {
		base := strings.TrimSuffix(inPath, filepath.Ext(inPath))
		suffixFlag, suffix := "-sfx", *sfxName
		if suffix == "" {
			suffixFlag, suffix = "-song", *songName
		}
		if suffix != "" {
			if strings.ContainsAny(suffix, "/\\\x00") {
				writef(stderr, "chibiten audio wav: unsafe %s name %q for default output filename (contains path separator or NUL); pass -o <path> explicitly\n", suffixFlag, suffix)
				return 1
			}
			wavPath = base + "_" + suffix + ".wav"
		} else {
			wavPath = base + ".wav"
		}
	}
	var rep audiolive.WAVReport
	var err error
	if *songName != "" && *sfxName == "" {
		res, cerr := cmml.CompileFile(inPath)
		if cerr != nil {
			writeln(stderr, cerr)
			return 1
		}
		foundIdx := -1
		for i, n := range res.SongNames {
			if n == *songName {
				foundIdx = i
				break
			}
		}
		if foundIdx < 0 {
			writef(stderr, "chibiten audio wav: song %q not found (available: %v)\n", *songName, res.SongNames)
			return 1
		}
		selBank := *res.Bank
		selBank.Songs = []csb.Song{res.Bank.Songs[foundIdx]}
		selRes := *res
		selRes.Bank = &selBank
		selRes.SongNames = []string{res.SongNames[foundIdx]}
		song := selBank.Songs[0]
		bars := 0
		for _, sec := range song.Sections {
			if end := sec.StartBar + sec.BarCount; end > bars {
				bars = end
			}
		}
		if bars > 0 && song.BPM > 0 && song.BeatsPerBar > 0 {
			selRes.TotalBars = bars
			selRes.DurationSec = float64(bars) * float64(song.BeatsPerBar) * 60.0 / float64(song.BPM)
		}
		rep, err = audiolive.RenderCompiledToWAV(&selRes, wavPath, *loops, "")
	} else {
		rep, err = audiolive.RenderFileToWAV(inPath, wavPath, *loops, *sfxName)
	}
	if err != nil {
		writeln(stderr, err)
		return 1
	}
	writef(stdout, "Rendered %s (%.2fs, %d frames, peak=%.1f dBFS, rms=%.1f dBFS, bank=%d B)\n",
		rep.OutPath, rep.DurationSec, rep.Frames, rep.PeakDBFS, rep.RMSDBFS, rep.BankBytes)
	return 0
}

func runAudioPresets(stdout io.Writer) int {
	writeln(stdout, "YM2612 FM Presets:")
	for _, p := range csb.ListFMPresets() {
		writef(stdout, "  %-20s alg=%d fb=%d  %s\n", p.Name, p.Alg, p.FB, p.Desc)
	}
	writeln(stdout, "")
	writeln(stdout, "SN76489 PSG Presets:")
	for _, p := range csb.ListPSGPresets() {
		writef(stdout, "  %-20s %s\n", p.Name, p.Desc)
	}
	return 0
}
