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
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/internal/mdtest/libretro"
)

type verifyJSONOutput struct {
	*libretro.Report
	GoldenDiffs []libretro.GoldenDiff `json:"golden_diffs,omitempty"`
	VerifyError string                `json:"verify_error,omitempty"`
}

func runVerifyCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	corePath := fs.String("core", "", "path to libretro core shared library (auto-selects picodrive_libretro for .32x and 32xcd discs, and genesis_plus_gx_libretro otherwise)")
	systemDir := fs.String("system-dir", "", "directory containing BIOS files such as bios_CD_{U,E,J}.bin (defaults to RetroArch system dir)")
	frames := fs.Int("frames", libretro.DefaultFrames, "number of emulated frames to run")
	shotSpec := fs.String("shot", "", "comma-separated 1-based frame indices to capture as PNGs (e.g. 60,180,300)")
	outDir := fs.String("out", "", "output directory for PNG screenshots")
	inputSpec := fs.String("input", "", "scripted joypad inputs (e.g. 220:start,260:right+b or 220-230:start)")
	videoPath := fs.String("video", "", "record native 60 FPS video and stereo PCM audio to an H.264/AAC MP4 via ffmpeg")
	slowmoPath := fs.String("slowmo", "", "export a 24 FPS (2.5x slow-motion, zero dropped frames) inspection MP4 via ffmpeg")
	videoScale := fs.Int("video-scale", libretro.DefaultVideoScale, "integer nearest-neighbor scale factor (1..4) for -video and -slowmo")
	videoRangeSpec := fs.String("video-range", "", "optional 1-based inclusive frame window START-END for -video and -slowmo (e.g. 60-300)")
	asJSON := fs.Bool("json", false, "emit verification report as JSON")

	minNonBlack := fs.Int("min-non-black", 0, "fail if non-black frame count is below N")
	minColors := fs.Int("min-colors", 0, "fail if peak unique color count is below N")
	minUniqueFrames := fs.Int("min-unique-frames", 0, "fail if distinct frame hash count is below N (catches frozen screens)")
	minAudioRMS := fs.Float64("min-audio-rms", 0, "fail if normalized audio RMS is below F")
	maxAudioDropouts := fs.Int("max-audio-dropouts", -1, "fail if silent audio dropout frames after audio starts exceed N (-1 disables, 0 enforces zero dropouts)")
	goldenDir := fs.String("golden-dir", "", "directory of reference PNGs compared against -shot frames using RGB333 quantization")
	maxDiffPct := fs.Float64("max-diff-pct", 0, "maximum allowed percentage (0..100) of RGB333-differing pixels against -golden-dir")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}

	pos := fs.Args()
	if len(pos) != 1 {
		writeln(stderr, "chibiten verify: expected single <rom-or-cue-path> (usage: chibiten verify [-core PATH] [-system-dir DIR] [-frames N] [-shot 60,180] [-out DIR] [-input SPEC] [-video PATH] [-slowmo PATH] [-video-scale 1..4] [-video-range START-END] [-min-non-black N] [-min-colors N] [-min-unique-frames N] [-min-audio-rms F] [-max-audio-dropouts N] [-golden-dir DIR] [-max-diff-pct F] [-json] <rom-or-cue-path>)")
		return 1
	}

	if *frames < 1 {
		writeln(stderr, "chibiten verify: -frames must be >= 1")
		return 1
	}
	if *minNonBlack < 0 {
		writeln(stderr, "chibiten verify: -min-non-black must be >= 0")
		return 1
	}
	if *minColors < 0 {
		writeln(stderr, "chibiten verify: -min-colors must be >= 0")
		return 1
	}
	if *minUniqueFrames < 0 {
		writeln(stderr, "chibiten verify: -min-unique-frames must be >= 0")
		return 1
	}
	if *minAudioRMS < 0 {
		writeln(stderr, "chibiten verify: -min-audio-rms must be >= 0")
		return 1
	}
	if *maxAudioDropouts < -1 {
		writeln(stderr, "chibiten verify: -max-audio-dropouts must be >= -1 (-1 disables)")
		return 1
	}
	if *maxDiffPct < 0 || *maxDiffPct > 100 {
		writeln(stderr, "chibiten verify: -max-diff-pct must be in [0, 100]")
		return 1
	}
	if *videoScale < libretro.MinVideoScale || *videoScale > libretro.MaxVideoScale {
		writef(stderr, "chibiten verify: -video-scale must be between %d and %d\n", libretro.MinVideoScale, libretro.MaxVideoScale)
		return 1
	}

	videoRange, err := libretro.ParseFrameRange(*videoRangeSpec)
	if err != nil {
		writef(stderr, "chibiten verify: %v\n", err)
		return 1
	}
	trimmedVideo := strings.TrimSpace(*videoPath)
	trimmedSlowmo := strings.TrimSpace(*slowmoPath)
	if videoRange.IsSet() {
		if trimmedVideo == "" && trimmedSlowmo == "" {
			writeln(stderr, "chibiten verify: -video-range requires -video or -slowmo")
			return 1
		}
		if videoRange.End > *frames {
			writef(stderr, "chibiten verify: -video-range %d-%d exceeds -frames %d\n", videoRange.Start, videoRange.End, *frames)
			return 1
		}
	}

	shots, err := libretro.ParseShotFrames(*shotSpec)
	if err != nil {
		writef(stderr, "chibiten verify: %v\n", err)
		return 1
	}
	trimmedGoldenDir := strings.TrimSpace(*goldenDir)
	if trimmedGoldenDir != "" && len(shots) == 0 {
		writeln(stderr, "chibiten verify: -golden-dir requires -shot to specify captured frames to compare")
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
		VideoPath:   trimmedVideo,
		SlowmoPath:  trimmedSlowmo,
		VideoScale:  *videoScale,
		VideoRange:  videoRange,
	})
	if err != nil {
		writef(stderr, "chibiten verify: %v\n", err)
		return 1
	}

	th := libretro.VerifyThresholds{
		MinNonBlack:        *minNonBlack,
		MinColors:          *minColors,
		MinUniqueFrames:    *minUniqueFrames,
		MinAudioRMS:        *minAudioRMS,
		MaxAudioDropouts:   *maxAudioDropouts,
		CheckAudioDropouts: *maxAudioDropouts >= 0,
		GoldenDir:          trimmedGoldenDir,
		MaxDiffPct:         *maxDiffPct,
	}
	goldenDiffs, checkErr := libretro.CheckThresholds(rep, th)

	if *asJSON {
		out := verifyJSONOutput{
			Report:      rep,
			GoldenDiffs: goldenDiffs,
		}
		if checkErr != nil {
			out.VerifyError = checkErr.Error()
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			writef(stderr, "chibiten verify: encode JSON: %v\n", err)
			return 1
		}
		if checkErr != nil {
			writef(stderr, "chibiten verify: threshold check failed: %v\n", checkErr)
			return 1
		}
		return 0
	}

	if checkErr != nil {
		writef(stdout, "Verify FAILED: %s\n", rep.ContentPath)
	} else {
		writef(stdout, "Verify OK: %s\n", rep.ContentPath)
	}
	writef(stdout, "  Core:        %s\n", rep.CorePath)
	writef(stdout, "  Frames:      %d (elapsed %s, %.1f fps core, unique=%d)\n",
		rep.FramesRun, rep.Elapsed.Round(1000000), rep.FPS, rep.UniqueFrames)
	writef(stdout, "  Video:       %dx%d, non-black=%d/%d, peak unique colors=%d\n",
		rep.Width, rep.Height, rep.NonBlackFrames, rep.FramesRun, rep.UniqueColorsPeak)
	writef(stdout, "  Audio:       RMS=%.5f, peak=%.5f, active=%d, dropouts=%d (%.0f Hz)\n",
		rep.AudioRMS, rep.AudioPeak, rep.AudioActiveFrames, rep.AudioDropoutFrames, rep.SampleRate)
	writef(stdout, "  Continuity:  %s\n", formatContinuitySummary(rep.Continuity))
	if rep.VideoPath != "" {
		writef(stdout, "  Video File:  %s (%dx%d, %d frames)\n", rep.VideoPath, rep.VideoWidth, rep.VideoHeight, rep.VideoFrames)
	}
	if rep.SlowmoPath != "" {
		writef(stdout, "  Slowmo File: %s (%dx%d, %d frames @ %d fps)\n", rep.SlowmoPath, rep.VideoWidth, rep.VideoHeight, rep.VideoFrames, libretro.SlowmoFPS)
	}
	if len(rep.Screenshots) > 0 {
		writef(stdout, "  Screenshots: %s\n", strings.Join(rep.Screenshots, ", "))
	}
	for _, gd := range goldenDiffs {
		writef(stdout, "  Golden:      %s diff=%.3f%% (%d/%d RGB333 pixels, max delta=%d)\n",
			filepath.Base(gd.ScreenshotPath), gd.DiffPct, gd.DiffPixels, gd.TotalPixels, gd.MaxChannelDelta)
	}
	if checkErr != nil {
		writef(stderr, "chibiten verify: threshold check failed: %v\n", checkErr)
		return 1
	}
	return 0
}

func formatFrameSpans(spans []libretro.FrameSpan) string {
	parts := make([]string, len(spans))
	for i, s := range spans {
		if s.StartFrame == s.EndFrame {
			parts[i] = fmt.Sprintf("%d", s.StartFrame)
		} else {
			parts[i] = fmt.Sprintf("%d-%d", s.StartFrame, s.EndFrame)
		}
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func formatContinuitySummary(c libretro.ContinuityReport) string {
	blackPart := fmt.Sprintf("black-spans=%d", len(c.PostBootBlackSpans))
	if len(c.PostBootBlackSpans) > 0 {
		blackPart += " " + formatFrameSpans(c.PostBootBlackSpans)
	}
	blackPart += fmt.Sprintf(" (flashes=%d)", c.BriefBlackFlashes)

	frozenPart := fmt.Sprintf("longest-frozen=%df", c.LongestFrozenStreak)
	if c.LongestFrozenSpan != nil {
		if c.LongestFrozenSpan.StartFrame == c.LongestFrozenSpan.EndFrame {
			frozenPart += fmt.Sprintf(" (%d)", c.LongestFrozenSpan.StartFrame)
		} else {
			frozenPart += fmt.Sprintf(" (%d-%d)", c.LongestFrozenSpan.StartFrame, c.LongestFrozenSpan.EndFrame)
		}
	}

	dropoutPart := fmt.Sprintf("audio-dropout-spans=%d", len(c.AudioDropoutSpans))
	if len(c.AudioDropoutSpans) > 0 {
		dropoutPart += " " + formatFrameSpans(c.AudioDropoutSpans)
	}

	return fmt.Sprintf("%s, %s, %s", blackPart, frozenPart, dropoutPart)
}
