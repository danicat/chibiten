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
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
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

// AudioActivePeakThreshold is the minimum 16-bit PCM sample peak amplitude
// (~-60 dBFS) for an emulated video frame's audio window to count as active
// audio rather than silence.
const AudioActivePeakThreshold = 32

// AudioStartConsecutiveFrames is the number of consecutive active audio frames
// required before latching audio-started state for dropout detection, avoiding
// false positives from 1-3 frame YM2612/BIOS power-on clicks during boot.
const AudioStartConsecutiveFrames = 4

// DefaultVideoScale is the default integer nearest-neighbor scale factor for
// MP4 video recording.
const DefaultVideoScale = 2

// MinVideoScale and MaxVideoScale bound the supported integer nearest-neighbor
// scale factors for MP4 video recording.
const (
	MinVideoScale = 1
	MaxVideoScale = 4
)

// SlowmoFPS is the fixed playback framerate used for 2.5x slow-motion
// inspection MP4 exports (60 Hz hardware frames at 24 FPS, zero dropped frames).
const SlowmoFPS = 24

// BriefBlackFlashMaxFrames is the maximum length (in 60 Hz frames) of a
// post-boot black-screen span classified as a brief black flash (~50 ms).
const BriefBlackFlashMaxFrames = 3

// FrameRange represents an optional 1-based inclusive frame window [Start, End].
// Both fields are zero when unset (meaning the full run 1..Frames).
type FrameRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// IsSet reports whether a frame range was explicitly configured.
func (r FrameRange) IsSet() bool {
	return r.Start > 0 || r.End > 0
}

// Contains reports whether 1-based frame falls within the range (or always true
// when the range is unset).
func (r FrameRange) Contains(frame int) bool {
	if !r.IsSet() {
		return true
	}
	return frame >= r.Start && frame <= r.End
}

// FrameSpan represents an inclusive 1-based frame range [StartFrame, EndFrame]
// and its length in frames.
type FrameSpan struct {
	StartFrame int `json:"start_frame"`
	EndFrame   int `json:"end_frame"`
	Length     int `json:"length"`
}

// FrameTelemetry captures per-frame video and audio observations used to compute
// deterministic 60 Hz continuity telemetry.
type FrameTelemetry struct {
	Frame       int
	HasVideo    bool
	NonBlack    bool
	Hash        uint32
	AudioActive bool
}

// ContinuityReport holds deterministic 60 Hz video and audio continuity
// telemetry derived from every emulated frame in a verification run.
type ContinuityReport struct {
	FirstNonBlackFrame  int         `json:"first_non_black_frame,omitempty"`
	PostBootBlackSpans  []FrameSpan `json:"post_boot_black_spans,omitempty"`
	BriefBlackFlashes   int         `json:"brief_black_flashes"`
	LongestFrozenStreak int         `json:"longest_frozen_streak"`
	LongestFrozenSpan   *FrameSpan  `json:"longest_frozen_span,omitempty"`
	AudioDropoutSpans   []FrameSpan `json:"audio_dropout_spans,omitempty"`
}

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

	// CaptureFrames lists 1-based frame numbers to capture in memory as
	// *image.RGBA inside Report.CapturedFrames (no disk I/O required).
	CaptureFrames []int

	// OutDir is the directory where PNG screenshots are written. Defaults to
	// "." when ShotFrames is non-empty and OutDir is empty.
	OutDir string

	// Inputs defines scripted button presses during the run.
	Inputs []InputEvent

	// CoreOptions supplies optional libretro core variable overrides.
	CoreOptions map[string]string

	// VideoPath, when non-empty, records native 60 FPS video and synchronized
	// stereo PCM audio into an H.264 (yuv420p) + AAC MP4 via ffmpeg.
	VideoPath string

	// SlowmoPath, when non-empty, exports a 24 FPS (2.5x slow-motion, zero
	// dropped frames) H.264 (yuv420p) inspection MP4 via ffmpeg.
	SlowmoPath string

	// VideoScale is the integer nearest-neighbor scale factor (1..4) applied to
	// VideoPath and SlowmoPath recordings. Defaults to DefaultVideoScale when 0.
	VideoScale int

	// VideoRange restricts VideoPath and SlowmoPath recording to an inclusive
	// 1-based frame window [Start, End]. When unset, all frames 1..Frames are
	// recorded.
	VideoRange FrameRange
}

// Report summarizes a completed headless libretro verification run.
type Report struct {
	CorePath           string              `json:"core_path"`
	ContentPath        string              `json:"content_path"`
	FramesRun          int                 `json:"frames_run"`
	Width              int                 `json:"width"`
	Height             int                 `json:"height"`
	FPS                float64             `json:"fps"`
	SampleRate         float64             `json:"sample_rate"`
	NonBlackFrames     int                 `json:"non_black_frames"`
	UniqueColorsPeak   int                 `json:"unique_colors_peak"`
	UniqueFrames       int                 `json:"unique_frames"`
	FrameHashes        map[int]uint32      `json:"frame_hashes,omitempty"`
	AudioRMS           float64             `json:"audio_rms"`
	AudioPeak          float64             `json:"audio_peak"`
	AudioActiveFrames  int                 `json:"audio_active_frames"`
	AudioDropoutFrames int                 `json:"audio_dropout_frames"`
	Continuity         ContinuityReport    `json:"continuity"`
	FrameAudioPeaks    []int               `json:"-"`
	Elapsed            time.Duration       `json:"-"`
	ElapsedMS          int64               `json:"elapsed_ms"`
	Screenshots        []string            `json:"screenshots,omitempty"`
	VideoPath          string              `json:"video_path,omitempty"`
	SlowmoPath         string              `json:"slowmo_path,omitempty"`
	VideoFrames        int                 `json:"video_frames,omitempty"`
	VideoWidth         int                 `json:"video_width,omitempty"`
	VideoHeight        int                 `json:"video_height,omitempty"`
	CapturedFrames     map[int]*image.RGBA `json:"-"`
}

// VerifyThresholds configures strict fail-fast assertions checked against a
// completed Report via CheckThresholds.
type VerifyThresholds struct {
	// MinNonBlack requires Report.NonBlackFrames >= MinNonBlack when > 0.
	MinNonBlack int
	// MinColors requires Report.UniqueColorsPeak >= MinColors when > 0.
	MinColors int
	// MinUniqueFrames requires Report.UniqueFrames >= MinUniqueFrames when > 0.
	MinUniqueFrames int
	// MinAudioRMS requires Report.AudioRMS >= MinAudioRMS when > 0.
	MinAudioRMS float64
	// MaxAudioDropouts requires Report.AudioDropoutFrames <= MaxAudioDropouts
	// when CheckAudioDropouts is true or MaxAudioDropouts > 0.
	MaxAudioDropouts int
	// CheckAudioDropouts explicitly enables the MaxAudioDropouts assertion so
	// MaxAudioDropouts == 0 can enforce zero audio dropouts.
	CheckAudioDropouts bool
	// GoldenDir compares each captured PNG in Report.Screenshots against the
	// matching basename PNG in GoldenDir using canonical Mega Drive RGB333
	// quantization.
	GoldenDir string
	// MaxDiffPct is the maximum allowed percentage of RGB333-differing pixels
	// (0..100) for each GoldenDir screenshot comparison.
	MaxDiffPct float64
}

// GoldenDiff reports canonical Mega Drive RGB333 comparison metrics between a
// captured screenshot PNG and its golden reference PNG.
type GoldenDiff struct {
	ScreenshotPath  string  `json:"screenshot_path"`
	GoldenPath      string  `json:"golden_path"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	TotalPixels     int     `json:"total_pixels"`
	DiffPixels      int     `json:"diff_pixels"`
	DiffPct         float64 `json:"diff_pct"`
	MaxChannelDelta int     `json:"max_channel_delta_rgb333"`
}

// DefaultCorePath auto-discovers an installed Genesis Plus GX libretro core.
// Returns an empty string if no core is found.
func DefaultCorePath() string {
	return findCoreInDefaultPaths("genesis_plus_gx_libretro")
}

// Default32XCorePath auto-discovers an installed PicoDrive libretro core for
// Sega 32X and 32X CD headless verification (Genesis Plus GX does not emulate
// Sega 32X). Returns an empty string if no core is found.
func Default32XCorePath() string {
	return findCoreInDefaultPaths("picodrive_libretro")
}

// Is32XContent reports whether contentPath refers to a Sega 32X cartridge ROM
// (.32x) or a Sega 32X CD disc image (.iso or .cue whose Track 01 ISO header at
// LBA 0 $0100 starts with "SEGA 32X").
func Is32XContent(contentPath string) bool {
	trimmed := strings.TrimSpace(contentPath)
	ext := strings.ToLower(filepath.Ext(trimmed))
	if ext == ".32x" {
		return true
	}
	isoPath := ""
	switch ext {
	case ".iso":
		isoPath = trimmed
	case ".cue":
		isoPath = firstISOFromCUE(trimmed)
	default:
		return false
	}
	if isoPath == "" {
		return false
	}
	f, err := os.Open(isoPath)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	var hdr [0x110]byte
	if _, err := f.ReadAt(hdr[:], 0); err != nil {
		return false
	}
	return string(hdr[0x0100:0x0108]) == "SEGA 32X"
}

func firstISOFromCUE(cuePath string) string {
	data, err := os.ReadFile(cuePath)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(strings.ToUpper(line), "FILE ") {
			continue
		}
		rest := strings.TrimSpace(line[5:])
		var name string
		if strings.HasPrefix(rest, "\"") {
			if end := strings.IndexByte(rest[1:], '"'); end >= 0 {
				name = rest[1 : 1+end]
			}
		} else if fields := strings.Fields(rest); len(fields) > 0 {
			name = fields[0]
		}
		if name == "" {
			continue
		}
		if !filepath.IsAbs(name) {
			name = filepath.Join(filepath.Dir(cuePath), name)
		}
		return name
	}
	return ""
}

func findCoreInDefaultPaths(coreBaseName string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		if home != "" {
			candidates = append(candidates,
				filepath.Join(home, "Library", "Application Support", "RetroArch", "cores", coreBaseName+".dylib"),
			)
		}
	case "linux":
		if home != "" {
			candidates = append(candidates,
				filepath.Join(home, ".config", "retroarch", "cores", coreBaseName+".so"),
			)
		}
		candidates = append(candidates,
			"/usr/lib/libretro/"+coreBaseName+".so",
			"/usr/lib/x86_64-linux-gnu/libretro/"+coreBaseName+".so",
			"/usr/lib/aarch64-linux-gnu/libretro/"+coreBaseName+".so",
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

// ParseFrameRange parses an optional 1-based inclusive frame range "START-END"
// (for example "60-300" or "120-120"). Empty input returns a zero FrameRange.
func ParseFrameRange(spec string) (FrameRange, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return FrameRange{}, nil
	}
	parts := strings.Split(spec, "-")
	if len(parts) != 2 {
		return FrameRange{}, fmt.Errorf("invalid video range %q: expected START-END (e.g. 60-300)", spec)
	}
	start, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	end, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || start < 1 || end < start {
		return FrameRange{}, fmt.Errorf("invalid video range %q: expected START-END with 1 <= START <= END", spec)
	}
	return FrameRange{Start: start, End: end}, nil
}

// ComputeContinuity calculates deterministic 60 Hz continuity telemetry from
// per-frame video and audio observations.
func ComputeContinuity(frames []FrameTelemetry) ContinuityReport {
	var rep ContinuityReport
	if len(frames) == 0 {
		return rep
	}

	// 1. Post-boot black-screen spans and brief black-flash count.
	seenNonBlack := false
	inBlackSpan := false
	blackStart := 0
	blackEnd := 0

	// 2. Longest frozen/duplicate-frame streak.
	havePrevHash := false
	var prevHash uint32
	streakStart := 0
	streakEnd := 0
	streakLen := 0

	// 3. Audio dropout spans (using the same 4-frame audio-start latch as Run).
	audioStarted := false
	audioActiveStreak := 0
	inDropout := false
	dropoutStart := 0
	dropoutEnd := 0

	flushBlack := func() {
		if !inBlackSpan {
			return
		}
		length := blackEnd - blackStart + 1
		rep.PostBootBlackSpans = append(rep.PostBootBlackSpans, FrameSpan{
			StartFrame: blackStart,
			EndFrame:   blackEnd,
			Length:     length,
		})
		if length <= BriefBlackFlashMaxFrames {
			rep.BriefBlackFlashes++
		}
		inBlackSpan = false
	}

	flushDropout := func() {
		if !inDropout {
			return
		}
		rep.AudioDropoutSpans = append(rep.AudioDropoutSpans, FrameSpan{
			StartFrame: dropoutStart,
			EndFrame:   dropoutEnd,
			Length:     dropoutEnd - dropoutStart + 1,
		})
		inDropout = false
	}

	commitStreak := func() {
		if streakLen > rep.LongestFrozenStreak {
			rep.LongestFrozenStreak = streakLen
			span := FrameSpan{
				StartFrame: streakStart,
				EndFrame:   streakEnd,
				Length:     streakLen,
			}
			rep.LongestFrozenSpan = &span
		}
	}

	for _, f := range frames {
		if f.HasVideo {
			if f.NonBlack {
				if !seenNonBlack {
					seenNonBlack = true
					rep.FirstNonBlackFrame = f.Frame
				}
				flushBlack()
			} else if seenNonBlack {
				if inBlackSpan && f.Frame != blackEnd+1 {
					flushBlack()
				}
				if !inBlackSpan {
					inBlackSpan = true
					blackStart = f.Frame
				}
				blackEnd = f.Frame
			}

			if havePrevHash && f.Hash == prevHash && f.Frame == streakEnd+1 {
				streakEnd = f.Frame
				streakLen++
			} else {
				commitStreak()
				havePrevHash = true
				prevHash = f.Hash
				streakStart = f.Frame
				streakEnd = f.Frame
				streakLen = 1
			}
		} else {
			flushBlack()
			commitStreak()
			havePrevHash = false
			streakLen = 0
		}

		if f.AudioActive {
			audioActiveStreak++
			if audioActiveStreak >= AudioStartConsecutiveFrames {
				audioStarted = true
			}
			flushDropout()
		} else {
			audioActiveStreak = 0
			if audioStarted {
				if inDropout && f.Frame != dropoutEnd+1 {
					flushDropout()
				}
				if !inDropout {
					inDropout = true
					dropoutStart = f.Frame
				}
				dropoutEnd = f.Frame
			}
		}
	}

	flushBlack()
	commitStreak()
	flushDropout()

	return rep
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
		if Is32XContent(cfg.ContentPath) {
			cfg.CorePath = Default32XCorePath()
			if cfg.CorePath == "" {
				return nil, fmt.Errorf("libretro: 32X content %q requires picodrive_libretro (Genesis Plus GX does not emulate Sega 32X), which was not found in default RetroArch paths (install PicoDrive core in RetroArch or pass -core <path>)", cfg.ContentPath)
			}
		} else {
			cfg.CorePath = DefaultCorePath()
			if cfg.CorePath == "" {
				return nil, fmt.Errorf("libretro: no core specified and genesis_plus_gx_libretro was not found in default RetroArch paths (pass -core <path>)")
			}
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

	if cfg.VideoScale == 0 {
		cfg.VideoScale = DefaultVideoScale
	}
	if cfg.VideoScale < MinVideoScale || cfg.VideoScale > MaxVideoScale {
		return nil, fmt.Errorf("libretro: video scale %d is out of range [%d, %d]", cfg.VideoScale, MinVideoScale, MaxVideoScale)
	}

	cfg.VideoPath = strings.TrimSpace(cfg.VideoPath)
	cfg.SlowmoPath = strings.TrimSpace(cfg.SlowmoPath)
	wantVideo := cfg.VideoPath != "" || cfg.SlowmoPath != ""

	if cfg.VideoRange.IsSet() {
		if cfg.VideoRange.Start < 1 || cfg.VideoRange.End < cfg.VideoRange.Start {
			return nil, fmt.Errorf("libretro: invalid video range %d-%d: expected 1 <= start <= end", cfg.VideoRange.Start, cfg.VideoRange.End)
		}
		if cfg.VideoRange.End > cfg.Frames {
			return nil, fmt.Errorf("libretro: video range %d-%d is out of range [1, %d]", cfg.VideoRange.Start, cfg.VideoRange.End, cfg.Frames)
		}
	}

	shotSet := make(map[int]struct{}, len(cfg.ShotFrames))
	for _, f := range cfg.ShotFrames {
		if f < 1 || f > cfg.Frames {
			return nil, fmt.Errorf("libretro: shot frame %d is out of range [1, %d]", f, cfg.Frames)
		}
		shotSet[f] = struct{}{}
	}

	captureSet := make(map[int]struct{}, len(cfg.CaptureFrames))
	for _, f := range cfg.CaptureFrames {
		if f < 1 || f > cfg.Frames {
			return nil, fmt.Errorf("libretro: capture frame %d is out of range [1, %d]", f, cfg.Frames)
		}
		captureSet[f] = struct{}{}
	}

	if wantVideo {
		if cfg.VideoPath != "" {
			absVideo, err := validateOutputFilePath("video", cfg.VideoPath)
			if err != nil {
				return nil, err
			}
			cfg.VideoPath = absVideo
		}
		if cfg.SlowmoPath != "" {
			absSlowmo, err := validateOutputFilePath("slowmo", cfg.SlowmoPath)
			if err != nil {
				return nil, err
			}
			cfg.SlowmoPath = absSlowmo
		}
		if cfg.VideoPath != "" && cfg.SlowmoPath != "" && cfg.VideoPath == cfg.SlowmoPath {
			return nil, fmt.Errorf("libretro: -video and -slowmo paths must be distinct (%q)", cfg.VideoPath)
		}
		if _, err := exec.LookPath("ffmpeg"); err != nil {
			return nil, fmt.Errorf("libretro: ffmpeg is required for video recording but was not found in PATH: %w (install ffmpeg and ensure it is on PATH)", err)
		}
		if cfg.VideoPath != "" {
			if err := os.MkdirAll(filepath.Dir(cfg.VideoPath), 0o755); err != nil {
				return nil, fmt.Errorf("libretro: create video output dir %q: %w", filepath.Dir(cfg.VideoPath), err)
			}
		}
		if cfg.SlowmoPath != "" {
			if err := os.MkdirAll(filepath.Dir(cfg.SlowmoPath), 0o755); err != nil {
				return nil, fmt.Errorf("libretro: create slowmo output dir %q: %w", filepath.Dir(cfg.SlowmoPath), err)
			}
		}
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

	return runCore(cfg, shotSet, captureSet)
}

// QuantizeRGB333 quantizes an 8-bit RGB triplet to canonical Mega Drive 9-bit
// RGB333 channels (0..7 per channel). Both Chibiten's linear VDP levels
// [0, 36, 73, 109, 146, 182, 219, 255] and the hardware YM7101 non-linear DAC
// curve [0, 52, 87, 116, 144, 172, 206, 255] map identically onto 0..7.
func QuantizeRGB333(r, g, b uint8) (r3, g3, b3 uint8) {
	return uint8((uint16(r)*7 + 127) / 255),
		uint8((uint16(g)*7 + 127) / 255),
		uint8((uint16(b)*7 + 127) / 255)
}

// ComparePNGsRGB333 decodes shotPath and goldenPath and compares every pixel
// after canonical Mega Drive RGB333 quantization.
func ComparePNGsRGB333(shotPath, goldenPath string) (GoldenDiff, error) {
	shotImg, err := loadPNG(shotPath)
	if err != nil {
		return GoldenDiff{}, fmt.Errorf("load screenshot %q: %w", shotPath, err)
	}
	goldenImg, err := loadPNG(goldenPath)
	if err != nil {
		return GoldenDiff{}, fmt.Errorf("load golden %q: %w", goldenPath, err)
	}

	sb := shotImg.Bounds()
	gb := goldenImg.Bounds()
	if sb.Dx() != gb.Dx() || sb.Dy() != gb.Dy() {
		return GoldenDiff{
			ScreenshotPath: shotPath,
			GoldenPath:     goldenPath,
			Width:          sb.Dx(),
			Height:         sb.Dy(),
		}, fmt.Errorf("dimension mismatch between screenshot %q (%dx%d) and golden %q (%dx%d)",
			shotPath, sb.Dx(), sb.Dy(), goldenPath, gb.Dx(), gb.Dy())
	}

	w, h := sb.Dx(), sb.Dy()
	total := w * h
	diffPixels := 0
	maxDelta := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sr, sg, sb8 := rgb8At(shotImg, sb.Min.X+x, sb.Min.Y+y)
			gr, gg, gb8 := rgb8At(goldenImg, gb.Min.X+x, gb.Min.Y+y)
			sr3, sg3, sb3 := QuantizeRGB333(sr, sg, sb8)
			gr3, gg3, gb3 := QuantizeRGB333(gr, gg, gb8)
			dr := absDiffU8(sr3, gr3)
			dg := absDiffU8(sg3, gg3)
			db := absDiffU8(sb3, gb3)
			if dr != 0 || dg != 0 || db != 0 {
				diffPixels++
				if dr > maxDelta {
					maxDelta = dr
				}
				if dg > maxDelta {
					maxDelta = dg
				}
				if db > maxDelta {
					maxDelta = db
				}
			}
		}
	}

	var diffPct float64
	if total > 0 {
		diffPct = 100.0 * float64(diffPixels) / float64(total)
	}
	return GoldenDiff{
		ScreenshotPath:  shotPath,
		GoldenPath:      goldenPath,
		Width:           w,
		Height:          h,
		TotalPixels:     total,
		DiffPixels:      diffPixels,
		DiffPct:         diffPct,
		MaxChannelDelta: maxDelta,
	}, nil
}

// CheckThresholds evaluates strict pass/fail assertions against rep, returning
// all GoldenDiff results and an aggregated error if any assertion fails.
func CheckThresholds(rep *Report, th VerifyThresholds) ([]GoldenDiff, error) {
	if rep == nil {
		return nil, errors.New("libretro: report is nil")
	}

	var errs []error
	if th.MinNonBlack > 0 && rep.NonBlackFrames < th.MinNonBlack {
		errs = append(errs, fmt.Errorf("non-black frames %d < required min %d", rep.NonBlackFrames, th.MinNonBlack))
	}
	if th.MinColors > 0 && rep.UniqueColorsPeak < th.MinColors {
		errs = append(errs, fmt.Errorf("peak unique colors %d < required min %d", rep.UniqueColorsPeak, th.MinColors))
	}
	if th.MinUniqueFrames > 0 && rep.UniqueFrames < th.MinUniqueFrames {
		errs = append(errs, fmt.Errorf("unique frames %d < required min %d (screen may be frozen)", rep.UniqueFrames, th.MinUniqueFrames))
	}
	if th.MinAudioRMS > 0 && rep.AudioRMS < th.MinAudioRMS {
		errs = append(errs, fmt.Errorf("audio RMS %.5f < required min %.5f", rep.AudioRMS, th.MinAudioRMS))
	}
	if (th.CheckAudioDropouts || th.MaxAudioDropouts > 0) && rep.AudioDropoutFrames > th.MaxAudioDropouts {
		errs = append(errs, fmt.Errorf("audio dropout frames %d > allowed max %d", rep.AudioDropoutFrames, th.MaxAudioDropouts))
	}

	var diffs []GoldenDiff
	goldenDir := strings.TrimSpace(th.GoldenDir)
	if goldenDir != "" {
		if len(rep.Screenshots) == 0 {
			errs = append(errs, errors.New("golden-dir comparison requires at least one captured screenshot (-shot)"))
		} else {
			for _, shotPath := range rep.Screenshots {
				goldenPath := filepath.Join(goldenDir, filepath.Base(shotPath))
				diff, err := ComparePNGsRGB333(shotPath, goldenPath)
				if err != nil {
					errs = append(errs, err)
					continue
				}
				diffs = append(diffs, diff)
				if diff.DiffPct > th.MaxDiffPct {
					errs = append(errs, fmt.Errorf("golden mismatch for %s: %.3f%% RGB333 pixels differ (%d/%d, max channel delta=%d) > allowed %.3f%%",
						filepath.Base(shotPath), diff.DiffPct, diff.DiffPixels, diff.TotalPixels, diff.MaxChannelDelta, th.MaxDiffPct))
				}
			}
		}
	}

	if len(errs) > 0 {
		return diffs, errors.Join(errs...)
	}
	return diffs, nil
}

func loadPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	return img, nil
}

func rgb8At(img image.Image, x, y int) (uint8, uint8, uint8) {
	switch src := img.(type) {
	case *image.RGBA:
		off := src.PixOffset(x, y)
		return src.Pix[off], src.Pix[off+1], src.Pix[off+2]
	case *image.NRGBA:
		off := src.PixOffset(x, y)
		return src.Pix[off], src.Pix[off+1], src.Pix[off+2]
	default:
		r, g, b, _ := img.At(x, y).RGBA()
		return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)
	}
}

func absDiffU8(a, b uint8) int {
	if a >= b {
		return int(a - b)
	}
	return int(b - a)
}

func validateOutputFilePath(label, path string) (string, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("libretro: resolve %s path %q: %w", label, path, err)
	}
	if info, err := os.Stat(absPath); err == nil && info.IsDir() {
		return "", fmt.Errorf("libretro: %s path %q is a directory", label, absPath)
	}
	return absPath, nil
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
