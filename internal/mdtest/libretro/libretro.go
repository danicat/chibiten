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

package libretro

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DefaultFrames is the default number of emulated frames executed by Run.
const DefaultFrames = 180

// DefaultInputHoldFrames is the number of frames a single-frame input event
// (such as "220:start") holds its buttons down so the game reliably registers
// the press.
const DefaultInputHoldFrames = 6

// Button represents a Mega Drive / Sega CD joypad button mapped to the
// canonical libretro RetroPad button IDs used by Genesis Plus GX, BlastEm,
// and PicoDrive.
type Button uint16

// Mega Drive 6-button controller bitmask flags.
const (
	ButtonUp Button = 1 << iota
	ButtonDown
	ButtonLeft
	ButtonRight
	ButtonA
	ButtonB
	ButtonC
	ButtonX
	ButtonY
	ButtonZ
	ButtonStart
	ButtonMode
)

// InputEvent holds one or more joypad buttons across an inclusive 1-based
// frame range [StartFrame, EndFrame].
type InputEvent struct {
	StartFrame int
	EndFrame   int
	Buttons    Button
}

// Config configures a headless libretro verification run.
type Config struct {
	// CorePath is the path to the libretro shared library (.dylib or .so).
	// When empty, DefaultCorePath() is used.
	CorePath string

	// SystemDir is the directory containing BIOS files (e.g. bios_CD_U.bin).
	// When empty, DefaultSystemDir() is used.
	SystemDir string

	// SaveDir is the directory for battery/SRAM/BRAM saves. When empty, a
	// temporary directory is created for the run and cleaned up automatically.
	SaveDir string

	// ContentPath is the path to the Mega Drive ROM or Sega CD CUE/ISO image.
	ContentPath string

	// Frames is the number of emulated frames to execute (1-based: 1..Frames).
	// Defaults to DefaultFrames when <= 0.
	Frames int

	// ShotFrames lists 1-based frame numbers at which to save PNG screenshots
	// into OutDir.
	ShotFrames []int

	// OutDir is the directory where PNG screenshots are written. Defaults to
	// "." when ShotFrames is non-empty and OutDir is empty.
	OutDir string

	// Inputs defines scripted button presses during the run.
	Inputs []InputEvent

	// CoreOptions supplies optional libretro core variable overrides.
	CoreOptions map[string]string
}

// Report summarizes a completed headless libretro verification run.
type Report struct {
	CorePath         string        `json:"core_path"`
	ContentPath      string        `json:"content_path"`
	FramesRun        int           `json:"frames_run"`
	Width            int           `json:"width"`
	Height           int           `json:"height"`
	FPS              float64       `json:"fps"`
	SampleRate       float64       `json:"sample_rate"`
	NonBlackFrames   int           `json:"non_black_frames"`
	UniqueColorsPeak int           `json:"unique_colors_peak"`
	AudioRMS         float64       `json:"audio_rms"`
	Elapsed          time.Duration `json:"-"`
	ElapsedMS        int64         `json:"elapsed_ms"`
	Screenshots      []string      `json:"screenshots,omitempty"`
}

// DefaultCorePath auto-discovers an installed Genesis Plus GX libretro core.
// Returns an empty string if no core is found.
func DefaultCorePath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		if home != "" {
			candidates = append(candidates,
				filepath.Join(home, "Library", "Application Support", "RetroArch", "cores", "genesis_plus_gx_libretro.dylib"),
			)
		}
	case "linux":
		if home != "" {
			candidates = append(candidates,
				filepath.Join(home, ".config", "retroarch", "cores", "genesis_plus_gx_libretro.so"),
			)
		}
		candidates = append(candidates,
			"/usr/lib/libretro/genesis_plus_gx_libretro.so",
			"/usr/lib/x86_64-linux-gnu/libretro/genesis_plus_gx_libretro.so",
			"/usr/lib/aarch64-linux-gnu/libretro/genesis_plus_gx_libretro.so",
		)
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

// DefaultSystemDir auto-discovers the RetroArch system directory (where
// bios_CD_{U,E,J}.bin live). Returns an empty string if not found.
func DefaultSystemDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		candidates = append(candidates,
			filepath.Join(home, "Library", "Application Support", "RetroArch", "system"),
		)
	case "linux":
		candidates = append(candidates,
			filepath.Join(home, ".config", "retroarch", "system"),
		)
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			return p
		}
	}
	return ""
}

// ParseShotFrames parses a comma-separated list of 1-based frame indices
// (e.g. "60,180,300") into a sorted, deduplicated slice.
func ParseShotFrames(spec string) ([]int, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, nil
	}
	parts := strings.Split(spec, ",")
	seen := make(map[int]struct{}, len(parts))
	out := make([]int, 0, len(parts))
	for _, raw := range parts {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		n, err := strconv.Atoi(tok)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("invalid shot frame %q: expected positive integer", tok)
		}
		if _, dup := seen[n]; !dup {
			seen[n] = struct{}{}
			out = append(out, n)
		}
	}
	sort.Ints(out)
	return out, nil
}

// ParseInputSpec parses a comma-separated scripted input specification such as
// "220:start,260:right+b" or "220-235:start,260-300:right+b".
func ParseInputSpec(spec string) ([]InputEvent, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, nil
	}
	entries := strings.Split(spec, ",")
	out := make([]InputEvent, 0, len(entries))
	for _, raw := range entries {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		colonIdx := strings.IndexByte(entry, ':')
		if colonIdx <= 0 || colonIdx == len(entry)-1 {
			return nil, fmt.Errorf("invalid input spec %q: expected frame:buttons or start-end:buttons", entry)
		}
		framePart := strings.TrimSpace(entry[:colonIdx])
		btnPart := strings.TrimSpace(entry[colonIdx+1:])

		var startFrame, endFrame int
		if dashIdx := strings.IndexByte(framePart, '-'); dashIdx >= 0 {
			s, err1 := strconv.Atoi(strings.TrimSpace(framePart[:dashIdx]))
			e, err2 := strconv.Atoi(strings.TrimSpace(framePart[dashIdx+1:]))
			if err1 != nil || err2 != nil || s < 1 || e < s {
				return nil, fmt.Errorf("invalid input frame range %q: expected start-end with 1 <= start <= end", framePart)
			}
			startFrame, endFrame = s, e
		} else {
			s, err := strconv.Atoi(framePart)
			if err != nil || s < 1 {
				return nil, fmt.Errorf("invalid input frame %q: expected positive integer", framePart)
			}
			startFrame = s
			endFrame = s + DefaultInputHoldFrames - 1
		}

		mask, err := parseButtons(btnPart)
		if err != nil {
			return nil, fmt.Errorf("input %q: %w", entry, err)
		}
		out = append(out, InputEvent{
			StartFrame: startFrame,
			EndFrame:   endFrame,
			Buttons:    mask,
		})
	}
	return out, nil
}

func parseButtons(spec string) (Button, error) {
	parts := strings.Split(spec, "+")
	var mask Button
	for _, raw := range parts {
		name := strings.ToLower(strings.TrimSpace(raw))
		if name == "" {
			return 0, fmt.Errorf("empty button name in %q", spec)
		}
		switch name {
		case "up":
			mask |= ButtonUp
		case "down":
			mask |= ButtonDown
		case "left":
			mask |= ButtonLeft
		case "right":
			mask |= ButtonRight
		case "a":
			mask |= ButtonA
		case "b":
			mask |= ButtonB
		case "c":
			mask |= ButtonC
		case "x":
			mask |= ButtonX
		case "y":
			mask |= ButtonY
		case "z":
			mask |= ButtonZ
		case "start":
			mask |= ButtonStart
		case "mode":
			mask |= ButtonMode
		default:
			return 0, fmt.Errorf("unknown button %q (valid: up, down, left, right, a, b, c, x, y, z, start, mode)", name)
		}
	}
	return mask, nil
}

func buttonsAtFrame(events []InputEvent, frame int) Button {
	var mask Button
	for _, ev := range events {
		if frame >= ev.StartFrame && frame <= ev.EndFrame {
			mask |= ev.Buttons
		}
	}
	return mask
}

// Run boots ContentPath inside the configured libretro core, executes
// cfg.Frames emulated frames headlessly, writes requested PNG screenshots, and
// returns a structured verification Report.
func Run(cfg Config) (*Report, error) {
	if strings.TrimSpace(cfg.ContentPath) == "" {
		return nil, fmt.Errorf("libretro: content path is required")
	}
	absContent, err := filepath.Abs(cfg.ContentPath)
	if err != nil {
		return nil, fmt.Errorf("libretro: resolve content path %q: %w", cfg.ContentPath, err)
	}
	if info, err := os.Stat(absContent); err != nil {
		return nil, fmt.Errorf("libretro: content %q not found: %w", absContent, err)
	} else if info.IsDir() {
		return nil, fmt.Errorf("libretro: content path %q is a directory", absContent)
	}
	cfg.ContentPath = absContent

	if strings.TrimSpace(cfg.CorePath) == "" {
		cfg.CorePath = DefaultCorePath()
		if cfg.CorePath == "" {
			return nil, fmt.Errorf("libretro: no core specified and genesis_plus_gx_libretro was not found in default RetroArch paths (pass -core <path>)")
		}
	}
	absCore, err := filepath.Abs(cfg.CorePath)
	if err != nil {
		return nil, fmt.Errorf("libretro: resolve core path %q: %w", cfg.CorePath, err)
	}
	if _, err := os.Stat(absCore); err != nil {
		return nil, fmt.Errorf("libretro: core %q not found: %w", absCore, err)
	}
	cfg.CorePath = absCore

	if strings.TrimSpace(cfg.SystemDir) == "" {
		cfg.SystemDir = DefaultSystemDir()
	} else {
		absSys, err := filepath.Abs(cfg.SystemDir)
		if err != nil {
			return nil, fmt.Errorf("libretro: resolve system dir %q: %w", cfg.SystemDir, err)
		}
		info, err := os.Stat(absSys)
		if err != nil {
			return nil, fmt.Errorf("libretro: system dir %q not found: %w (pass an existing directory via -system-dir)", absSys, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("libretro: system dir %q is not a directory (pass a directory containing BIOS files via -system-dir)", absSys)
		}
		cfg.SystemDir = absSys
	}

	if cfg.Frames <= 0 {
		cfg.Frames = DefaultFrames
	}

	shotSet := make(map[int]struct{}, len(cfg.ShotFrames))
	for _, f := range cfg.ShotFrames {
		if f < 1 || f > cfg.Frames {
			return nil, fmt.Errorf("libretro: shot frame %d is out of range [1, %d]", f, cfg.Frames)
		}
		shotSet[f] = struct{}{}
	}

	if len(shotSet) > 0 {
		if strings.TrimSpace(cfg.OutDir) == "" {
			cfg.OutDir = "."
		}
		absOut, err := filepath.Abs(cfg.OutDir)
		if err != nil {
			return nil, fmt.Errorf("libretro: resolve output dir %q: %w", cfg.OutDir, err)
		}
		if err := os.MkdirAll(absOut, 0o755); err != nil {
			return nil, fmt.Errorf("libretro: create output dir %q: %w", absOut, err)
		}
		cfg.OutDir = absOut
	}

	var tempSaveDir string
	if strings.TrimSpace(cfg.SaveDir) == "" {
		tempSaveDir, err = os.MkdirTemp("", "chibiten-libretro-save-*")
		if err != nil {
			return nil, fmt.Errorf("libretro: create temp save dir: %w", err)
		}
		defer func() { _ = os.RemoveAll(tempSaveDir) }()
		cfg.SaveDir = tempSaveDir
	}

	return runCore(cfg, shotSet)
}

func savePNG(path string, img *image.RGBA) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create screenshot %q: %w", path, err)
	}
	encErr := png.Encode(f, img)
	closeErr := f.Close()
	if encErr != nil {
		return fmt.Errorf("encode screenshot %q: %w", path, encErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close screenshot %q: %w", path, closeErr)
	}
	return nil
}
