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
	"image"
	"image/color"
	_ "image/png"
	"os"
	"path/filepath"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

type rectBox struct {
	x0, y0, x1, y1 int
}

func (r rectBox) contains(x, y int) bool {
	return x >= r.x0 && x <= r.x1 && y >= r.y0 && y <= r.y1
}

type portraitSpec struct {
	name          string
	slug          string
	code          string
	pal           [16][3]uint8
	palName       string
	whiteIdx      uint8
	eyeIndices    []uint8
	mouthIndices  []uint8
	accentIndices []uint8
	eyeBox        rectBox
	mouthBox      rectBox
	accentBox     rectBox
	talkLockBox   rectBox
}

type portraitDef struct {
	name    string
	slug    string
	code    string
	pal     [16][3]uint8
	palName string
	frames  [2]*bakeart.Canvas
}

var allPortraitSpecs = []portraitSpec{
	{
		name:          "Paprika",
		slug:          "paprika",
		code:          "PAPRIKA",
		pal:           bakeart.Pal1Paprika,
		palName:       "Pal 1 (Pal1Paprika)",
		whiteIdx:      12,
		eyeIndices:    []uint8{8, 9},
		mouthIndices:  []uint8{7},
		accentIndices: []uint8{14, 15},
		eyeBox:        rectBox{16, 29, 40, 41},
		mouthBox:      rectBox{23, 41, 34, 49},
		accentBox:     rectBox{12, 1, 37, 11},
		talkLockBox:   rectBox{21, 40, 36, 50},
	},
	{
		name:         "Shoyu",
		slug:         "shoyu",
		code:         "SHOYU",
		pal:          bakeart.Pal2Universal,
		palName:      "Pal 2 (Pal2Universal)",
		whiteIdx:     4,
		eyeIndices:   []uint8{6, 7},
		mouthIndices: []uint8{9, 10, 11},
		eyeBox:       rectBox{14, 24, 42, 37},
		mouthBox:     rectBox{22, 38, 38, 48},
		talkLockBox:  rectBox{21, 37, 39, 49},
	},
	{
		name:         "Sophie",
		slug:         "sophie",
		code:         "SOPHIE",
		pal:          bakeart.Pal2Universal,
		palName:      "Pal 2 (Pal2Universal)",
		whiteIdx:     4,
		eyeIndices:   []uint8{12, 13},
		mouthIndices: []uint8{9, 10, 11},
		eyeBox:       rectBox{14, 24, 42, 38},
		mouthBox:     rectBox{24, 38, 38, 47},
		talkLockBox:  rectBox{22, 37, 39, 48},
	},
	{
		name:         "King Grumblepuff",
		slug:         "grumblepuff",
		code:         "GRUMBLE",
		pal:          bakeart.Pal2Universal,
		palName:      "Pal 2 (Pal2Universal)",
		whiteIdx:     4,
		eyeIndices:   []uint8{6, 7},
		mouthIndices: []uint8{9, 10, 11},
		eyeBox:       rectBox{15, 29, 41, 41},
		mouthBox:     rectBox{22, 44, 37, 57},
		talkLockBox:  rectBox{20, 42, 39, 59},
	},
	{
		name:          "Captain Ticktock",
		slug:          "ticktock",
		code:          "TICKTOCK",
		pal:           bakeart.Pal2Universal,
		palName:       "Pal 2 (Pal2Universal)",
		whiteIdx:      4,
		eyeIndices:    []uint8{6, 7},
		mouthIndices:  []uint8{9, 10, 11},
		accentIndices: []uint8{6, 7},
		eyeBox:        rectBox{18, 29, 41, 42},
		mouthBox:      rectBox{26, 36, 38, 48},
		accentBox:     rectBox{17, 29, 31, 42},
		talkLockBox:   rectBox{25, 35, 39, 50},
	},
	{
		name:         "Count Nemu",
		slug:         "nemu",
		code:         "NEMU",
		pal:          bakeart.Pal2Universal,
		palName:      "Pal 2 (Pal2Universal)",
		whiteIdx:     4,
		eyeIndices:   []uint8{6, 7},
		mouthIndices: []uint8{9, 10, 11},
		eyeBox:       rectBox{19, 26, 42, 39},
		mouthBox:     rectBox{29, 32, 38, 43},
		talkLockBox:  rectBox{27, 31, 39, 45},
	},
	{
		name:         "Queen Honeybell",
		slug:         "honeybell",
		code:         "HONEYBELL",
		pal:          bakeart.Pal2Universal,
		palName:      "Pal 2 (Pal2Universal)",
		whiteIdx:     4,
		eyeIndices:   []uint8{6, 7, 8},
		mouthIndices: []uint8{9, 10, 11},
		eyeBox:       rectBox{14, 30, 41, 44},
		mouthBox:     rectBox{22, 43, 35, 53},
		talkLockBox:  rectBox{20, 42, 37, 54},
	},
}

func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("getwd: %w", err)
	}
	for {
		probe := filepath.Join(dir, "examples", "chibitenshi", "assets", "portraits", "paprika_neutral.png")
		if _, err := os.Stat(probe); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("could not locate examples/chibitenshi/assets/portraits from %s", dir)
		}
		dir = parent
	}
}

func loadPNGNRGBA(path string) (img *image.NRGBA, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer func() {
		if cerr := f.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("close %s: %w", path, cerr)
		}
	}()

	src, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.Set(x, y, color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)))
		}
	}
	return dst, nil
}

func containsIdx(list []uint8, idx uint8) bool {
	for _, v := range list {
		if v == idx {
			return true
		}
	}
	return false
}

// downsamplePortraitEyePreserving quantizes a high-res 3:4 anime bust PNG to 48x64 (indices 1..15)
// using weighted palette-space voting so cel-shaded anime ink outlines, vivid eye irises,
// white eye catchlights, and open talking mouths remain crisp without muddy box-filter halos.
func downsamplePortraitEyePreserving(src *image.NRGBA, spec portraitSpec) *bakeart.Canvas {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	c := bakeart.NewCanvas(portraitW, portraitH)

	for dy := 0; dy < portraitH; dy++ {
		sy0 := (dy * sh) / portraitH
		sy1 := ((dy + 1) * sh) / portraitH
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		for dx := 0; dx < portraitW; dx++ {
			sx0 := (dx * sw) / portraitW
			sx1 := ((dx + 1) * sw) / portraitW
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}

			var votes [16]float64
			inEye := spec.eyeBox.contains(dx, dy)
			inMouth := spec.mouthBox.contains(dx, dy)
			inAccent := len(spec.accentIndices) > 0 && spec.accentBox.contains(dx, dy)

			// Center-weighted sampling inside the bucket so thin features near pixel center stay crisp.
			cx := float64(sx0+sx1-1) * 0.5
			cy := float64(sy0+sy1-1) * 0.5
			halfW := float64(sx1-sx0) * 0.5
			halfH := float64(sy1-sy0) * 0.5
			if halfW < 1 {
				halfW = 1
			}
			if halfH < 1 {
				halfH = 1
			}

			for sy := sy0; sy < sy1; sy++ {
				wy := 1.0 - 0.35*(absFloat(float64(sy)-cy)/halfH)
				for sx := sx0; sx < sx1; sx++ {
					wx := 1.0 - 0.35*(absFloat(float64(sx)-cx)/halfW)
					w := wx * wy

					col := src.NRGBAAt(sx, sy)
					idx := bakeart.NearestPalIndex(col, spec.pal, 1)

					// Preserve crisp ink outlines slightly, but never let ink crush eyes.
					if idx == 1 && !inEye {
						w *= 1.15
					}
					if inEye {
						if containsIdx(spec.eyeIndices, idx) {
							w *= 2.1
						} else if idx == spec.whiteIdx {
							w *= 1.85
						}
					}
					if inMouth && containsIdx(spec.mouthIndices, idx) {
						w *= 1.8
					}
					if inAccent && containsIdx(spec.accentIndices, idx) {
						w *= 2.4
					}
					votes[idx] += w
				}
			}

			bestIdx := uint8(1)
			bestVote := -1.0
			for i := 1; i < 16; i++ {
				if votes[i] > bestVote {
					bestVote = votes[i]
					bestIdx = uint8(i)
				}
			}
			c.Set(dx, dy, bestIdx)
		}
	}
	return c
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// lockTalkFrameToNeutral copies every pixel outside talkBox from f0 into f1 so talking
// animation strictly animates the mouth/jaw with zero background, eye, or hair flicker.
func lockTalkFrameToNeutral(f0, f1 *bakeart.Canvas, talkBox rectBox) {
	for y := 0; y < f0.H; y++ {
		for x := 0; x < f0.W; x++ {
			if !talkBox.contains(x, y) {
				f1.Set(x, y, f0.Get(x, y))
			}
		}
	}
}

// buildAllPortraits loads all 7 high-res 2-frame anime bust portraits from
// examples/chibitenshi/assets/portraits/ and quantizes them to 48x64 4bpp canvases.
func buildAllPortraits() ([]portraitDef, string, error) {
	root, err := findRepoRoot()
	if err != nil {
		return nil, "", err
	}
	portraitsDir := filepath.Join(root, "examples", "chibitenshi", "assets", "portraits")
	out := make([]portraitDef, 0, len(allPortraitSpecs))

	for _, spec := range allPortraitSpecs {
		neutralPath := filepath.Join(portraitsDir, spec.slug+"_neutral.png")
		talkPath := filepath.Join(portraitsDir, spec.slug+"_talk.png")

		neutralImg, err := loadPNGNRGBA(neutralPath)
		if err != nil {
			return nil, "", err
		}
		talkImg, err := loadPNGNRGBA(talkPath)
		if err != nil {
			return nil, "", err
		}

		f0 := downsamplePortraitEyePreserving(neutralImg, spec)
		f1 := downsamplePortraitEyePreserving(talkImg, spec)
		lockTalkFrameToNeutral(f0, f1, spec.talkLockBox)
		polishPortraitEyes(spec.slug, f0, false)
		polishPortraitEyes(spec.slug, f1, true)

		out = append(out, portraitDef{
			name:    spec.name,
			slug:    spec.slug,
			code:    spec.code,
			pal:     spec.pal,
			palName: spec.palName,
			frames:  [2]*bakeart.Canvas{f0, f1},
		})
	}
	return out, root, nil
}
