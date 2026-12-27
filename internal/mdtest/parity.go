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

//go:build !chibiten_md && !chibiten_z80

package mdtest

import (
	"errors"
	"fmt"
	"image"
	"testing"

	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/internal/mdtest/libretro"
)

// DiffOptions configures canonical Mega Drive RGB333 frame comparison in
// CompareImagesRGB333.
type DiffOptions struct {
	// MaxChannelDeltaRGB333 sets the per-channel 3-bit tolerance (0..7) for a
	// pixel to count as matching. Zero (default) requires an exact 9-bit RGB333
	// match on all three channels.
	MaxChannelDeltaRGB333 int

	// IgnoreRects specifies optional rectangles excluded from pixel comparison
	// (e.g. dynamic debug overlays or scanline borders).
	IgnoreRects []image.Rectangle

	// CropToOverlap allows comparing the overlapping min(w1,w2) x min(h1,h2)
	// top-left region when desktop and emulator frames differ in dimensions.
	// When false (default), differing dimensions fail as a DimensionMismatch.
	CropToOverlap bool
}

// FrameDiffReport holds canonical Mega Drive RGB333 visual comparison metrics
// between a Desktop Ebitengine VDP frame and a hardware/emulator frame.
type FrameDiffReport struct {
	Width                 int
	Height                int
	DesktopWidth          int
	DesktopHeight         int
	EmuWidth              int
	EmuHeight             int
	DimensionMismatch     bool
	TotalPixels           int
	MatchingPixels        int
	MatchPct              float64
	DiffPixels            int
	MaxChannelDeltaRGB333 int
	DesktopUniqueColors   int
	EmuUniqueColors       int
	DiffBounds            image.Rectangle
}

// ParityThresholds defines strict pass/fail assertions checked against a
// FrameDiffReport by CheckParityReport.
type ParityThresholds struct {
	// MinMatchPct requires report.MatchPct >= MinMatchPct when > 0.
	MinMatchPct float64

	// MaxDiffPixels requires report.DiffPixels <= MaxDiffPixels when
	// CheckMaxDiffPixels is true or MaxDiffPixels > 0.
	MaxDiffPixels      int
	CheckMaxDiffPixels bool

	// MaxChannelDeltaRGB333 requires report.MaxChannelDeltaRGB333 <= value when
	// CheckMaxChannelDelta is true or MaxChannelDeltaRGB333 > 0.
	MaxChannelDeltaRGB333 int
	CheckMaxChannelDelta  bool

	// MinDesktopColors requires report.DesktopUniqueColors >= MinDesktopColors when > 0.
	MinDesktopColors int

	// MinEmuColors requires report.EmuUniqueColors >= MinEmuColors when > 0.
	MinEmuColors int

	// MaxColorCountDelta requires |DesktopUniqueColors - EmuUniqueColors| <= value
	// when CheckColorCountDelta is true or MaxColorCountDelta > 0.
	MaxColorCountDelta   int
	CheckColorCountDelta bool
}

// RGBAImageFromBytes copies a tightly packed w x h RGBA byte buffer (such as
// HeadlessHost.VDP.FrameRGBA[:]) into an independent *image.RGBA.
func RGBAImageFromBytes(rgba []byte, w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	need := w * h * 4
	if need > 0 && len(rgba) >= need {
		copy(img.Pix, rgba[:need])
	}
	return img
}

// CompareImagesRGB333 compares desktop and emu frames after quantizing every
// pixel to canonical Mega Drive 9-bit RGB333 (0..7 per channel). Quantization
// absorbs minor emulator DAC curve differences (linear vs YM7101 non-linear)
// while catching real VDP, palette, scroll, sprite, and HBlank mismatches.
func CompareImagesRGB333(desktop, emu image.Image, opts DiffOptions) FrameDiffReport {
	if desktop == nil || emu == nil {
		return FrameDiffReport{DimensionMismatch: true}
	}

	db := desktop.Bounds()
	eb := emu.Bounds()
	dw, dh := db.Dx(), db.Dy()
	ew, eh := eb.Dx(), eb.Dy()

	rep := FrameDiffReport{
		DesktopWidth:  dw,
		DesktopHeight: dh,
		EmuWidth:      ew,
		EmuHeight:     eh,
	}

	w, h := dw, dh
	if dw != ew || dh != eh {
		if !opts.CropToOverlap {
			rep.Width = dw
			rep.Height = dh
			rep.DimensionMismatch = true
			rep.TotalPixels = dw * dh
			rep.DiffPixels = dw * dh
			rep.DiffBounds = image.Rect(0, 0, dw, dh)
			return rep
		}
		if ew < w {
			w = ew
		}
		if eh < h {
			h = eh
		}
	}
	rep.Width = w
	rep.Height = h

	tol := opts.MaxChannelDeltaRGB333
	if tol < 0 {
		tol = 0
	}

	var desktopColors [512]bool
	var emuColors [512]bool
	minX, minY := w, h
	maxX, maxY := -1, -1

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if pointIgnored(x, y, opts.IgnoreRects) {
				continue
			}
			rep.TotalPixels++

			dr8, dg8, db8 := imageRGB8At(desktop, db.Min.X+x, db.Min.Y+y)
			er8, eg8, eb8 := imageRGB8At(emu, eb.Min.X+x, eb.Min.Y+y)

			dr3, dg3, db3 := libretro.QuantizeRGB333(dr8, dg8, db8)
			er3, eg3, eb3 := libretro.QuantizeRGB333(er8, eg8, eb8)

			dKey := (uint16(dr3) << 6) | (uint16(dg3) << 3) | uint16(db3)
			eKey := (uint16(er3) << 6) | (uint16(eg3) << 3) | uint16(eb3)
			if !desktopColors[dKey] {
				desktopColors[dKey] = true
				rep.DesktopUniqueColors++
			}
			if !emuColors[eKey] {
				emuColors[eKey] = true
				rep.EmuUniqueColors++
			}

			deltaR := absDiffU8(dr3, er3)
			deltaG := absDiffU8(dg3, eg3)
			deltaB := absDiffU8(db3, eb3)
			pxMax := deltaR
			if deltaG > pxMax {
				pxMax = deltaG
			}
			if deltaB > pxMax {
				pxMax = deltaB
			}
			if pxMax > rep.MaxChannelDeltaRGB333 {
				rep.MaxChannelDeltaRGB333 = pxMax
			}

			if pxMax <= tol {
				rep.MatchingPixels++
			} else {
				rep.DiffPixels++
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x+1 > maxX {
					maxX = x + 1
				}
				if y+1 > maxY {
					maxY = y + 1
				}
			}
		}
	}

	if rep.TotalPixels > 0 {
		rep.MatchPct = 100.0 * float64(rep.MatchingPixels) / float64(rep.TotalPixels)
	}
	if rep.DiffPixels > 0 {
		rep.DiffBounds = image.Rect(minX, minY, maxX, maxY)
	}
	return rep
}

// CheckParityReportErr validates report against thresholds and returns a
// detailed aggregated error if any parity assertion fails.
func CheckParityReportErr(report FrameDiffReport, thresholds ParityThresholds) error {
	var errs []error
	if report.DimensionMismatch {
		errs = append(errs, fmt.Errorf("frame dimension mismatch: desktop=%dx%d vs emu=%dx%d",
			report.DesktopWidth, report.DesktopHeight, report.EmuWidth, report.EmuHeight))
	}
	if thresholds.MinMatchPct > 0 && report.MatchPct < thresholds.MinMatchPct {
		errs = append(errs, fmt.Errorf("RGB333 match %.3f%% (%d/%d px) < required min %.3f%% (diff=%d px, bounds=%v, maxChannelDelta=%d)",
			report.MatchPct, report.MatchingPixels, report.TotalPixels, thresholds.MinMatchPct,
			report.DiffPixels, report.DiffBounds, report.MaxChannelDeltaRGB333))
	}
	if (thresholds.CheckMaxDiffPixels || thresholds.MaxDiffPixels > 0) && report.DiffPixels > thresholds.MaxDiffPixels {
		errs = append(errs, fmt.Errorf("diff pixels %d > allowed max %d (bounds=%v)",
			report.DiffPixels, thresholds.MaxDiffPixels, report.DiffBounds))
	}
	if (thresholds.CheckMaxChannelDelta || thresholds.MaxChannelDeltaRGB333 > 0) && report.MaxChannelDeltaRGB333 > thresholds.MaxChannelDeltaRGB333 {
		errs = append(errs, fmt.Errorf("max RGB333 channel delta %d > allowed max %d",
			report.MaxChannelDeltaRGB333, thresholds.MaxChannelDeltaRGB333))
	}
	if thresholds.MinDesktopColors > 0 && report.DesktopUniqueColors < thresholds.MinDesktopColors {
		errs = append(errs, fmt.Errorf("desktop unique RGB333 colors %d < required min %d",
			report.DesktopUniqueColors, thresholds.MinDesktopColors))
	}
	if thresholds.MinEmuColors > 0 && report.EmuUniqueColors < thresholds.MinEmuColors {
		errs = append(errs, fmt.Errorf("emulator unique RGB333 colors %d < required min %d",
			report.EmuUniqueColors, thresholds.MinEmuColors))
	}
	if thresholds.CheckColorCountDelta || thresholds.MaxColorCountDelta > 0 {
		delta := report.DesktopUniqueColors - report.EmuUniqueColors
		if delta < 0 {
			delta = -delta
		}
		if delta > thresholds.MaxColorCountDelta {
			errs = append(errs, fmt.Errorf("unique RGB333 color count delta %d (desktop=%d vs emu=%d) > allowed max %d",
				delta, report.DesktopUniqueColors, report.EmuUniqueColors, thresholds.MaxColorCountDelta))
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
}

// CheckParityReport asserts that report satisfies thresholds and calls t.Fatalf
// with complete visual diagnostic details on any mismatch.
func CheckParityReport(t *testing.T, report FrameDiffReport, thresholds ParityThresholds) {
	t.Helper()
	if err := CheckParityReportErr(report, thresholds); err != nil {
		t.Fatalf("mdtest.CheckParityReport failed: %v\n  summary: %dx%d match=%.3f%% (%d/%d px) diff=%d bounds=%v maxDeltaRGB333=%d colors=(desktop=%d, emu=%d)",
			err, report.Width, report.Height, report.MatchPct, report.MatchingPixels, report.TotalPixels,
			report.DiffPixels, report.DiffBounds, report.MaxChannelDeltaRGB333,
			report.DesktopUniqueColors, report.EmuUniqueColors)
	}
}

// ConvertInputEventsToButtons evaluates a libretro InputEvent script at 1-based
// frame index and returns the equivalent Chibiten input.Button bitmask so tests
// can drive HeadlessHost and Genesis Plus GX with identical scripted inputs.
func ConvertInputEventsToButtons(events []libretro.InputEvent, frame int) input.Button {
	var mask libretro.Button
	for _, ev := range events {
		if frame >= ev.StartFrame && frame <= ev.EndFrame {
			mask |= ev.Buttons
		}
	}
	var out input.Button
	if mask&libretro.ButtonUp != 0 {
		out |= input.BtnUp
	}
	if mask&libretro.ButtonDown != 0 {
		out |= input.BtnDown
	}
	if mask&libretro.ButtonLeft != 0 {
		out |= input.BtnLeft
	}
	if mask&libretro.ButtonRight != 0 {
		out |= input.BtnRight
	}
	if mask&libretro.ButtonA != 0 {
		out |= input.BtnA
	}
	if mask&libretro.ButtonB != 0 {
		out |= input.BtnB
	}
	if mask&libretro.ButtonC != 0 {
		out |= input.BtnC
	}
	if mask&libretro.ButtonX != 0 {
		out |= input.BtnX
	}
	if mask&libretro.ButtonY != 0 {
		out |= input.BtnY
	}
	if mask&libretro.ButtonZ != 0 {
		out |= input.BtnZ
	}
	if mask&libretro.ButtonStart != 0 {
		out |= input.BtnStart
	}
	if mask&libretro.ButtonMode != 0 {
		out |= input.BtnMode
	}
	return out
}

func pointIgnored(x, y int, rects []image.Rectangle) bool {
	pt := image.Pt(x, y)
	for _, r := range rects {
		if pt.In(r) {
			return true
		}
	}
	return false
}

func imageRGB8At(img image.Image, x, y int) (uint8, uint8, uint8) {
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
