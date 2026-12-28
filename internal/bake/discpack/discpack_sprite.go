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

package discpack

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/internal/bake"
	"github.com/danicat/chibiten/internal/hal/md"
)

// SpriteAuthoringSpec is the JSON authoring schema for one sprite sheet (schema: "chibiten.sprite.v1").
type SpriteAuthoringSpec struct {
	Schema           string                `json:"schema"`
	Name             string                `json:"name"`
	PackName         string                `json:"pack_name,omitempty"`
	Image            string                `json:"image"`
	PaletteSlot      *int                  `json:"palette_slot,omitempty"`
	Palette          string                `json:"palette,omitempty"`
	Colors           []string              `json:"colors,omitempty"`
	Backdrop         string                `json:"backdrop,omitempty"`
	Quantize         string                `json:"quantize,omitempty"`
	AutoPalette      bool                  `json:"auto_palette,omitempty"`
	ChromaKey        string                `json:"chroma_key,omitempty"`
	ChromaKeyTol     int                   `json:"chroma_key_tolerance,omitempty"`
	FrameW           int                   `json:"frame_w"`
	FrameH           int                   `json:"frame_h"`
	Anchor           *SpriteAnchorSpec     `json:"anchor,omitempty"`
	MaxFrameDMABytes int                   `json:"max_frame_dma_bytes,omitempty"`
	Priority         bool                  `json:"priority,omitempty"`
	Frames           []SpriteFrameMetaSpec `json:"frames,omitempty"`
	Clips            []SpriteClipSpec      `json:"clips,omitempty"`
}

// SpriteAnchorSpec defines the integer pixel anchor inside a sprite frame (default bottom-center).
type SpriteAnchorSpec struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// SpriteBoxSpec defines an integer pixel bounding box relative to the sprite anchor.
type SpriteBoxSpec struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// SpriteFrameMetaSpec attaches optional combat boxes and flags to one frame index.
type SpriteFrameMetaSpec struct {
	Index    int            `json:"index"`
	Hurtbox  *SpriteBoxSpec `json:"hurtbox,omitempty"`
	Hitbox   *SpriteBoxSpec `json:"hitbox,omitempty"`
	Smear    bool           `json:"smear,omitempty"`
	Priority *bool          `json:"priority,omitempty"`
}

// SpriteClipSpec defines one named 60 Hz animation clip.
type SpriteClipSpec struct {
	Name  string           `json:"name"`
	Loop  bool             `json:"loop"`
	Steps []SpriteStepSpec `json:"steps"`
}

// SpriteStepSpec defines one frame hold step inside a 60 Hz animation clip.
type SpriteStepSpec struct {
	Frame int  `json:"frame"`
	Ticks int  `json:"ticks"`
	Smear bool `json:"smear,omitempty"`
}

func peekSpritePackName(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("bake discpack: read sprite %q: %w", path, err)
	}
	var probe struct {
		Name     string `json:"name"`
		PackName string `json:"pack_name"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return "", fmt.Errorf("bake discpack: parse sprite %q: %w", path, err)
	}
	if strings.TrimSpace(probe.PackName) != "" {
		return probe.PackName, nil
	}
	base := probe.Name
	if strings.TrimSpace(base) == "" {
		base = strings.TrimSuffix(filepath.Base(path), ".sprite.json")
		base = strings.TrimSuffix(base, filepath.Ext(base))
	}
	return strings.ToUpper(base) + ".CPK", nil
}

type spritePartPool struct {
	tiles [][md.TileBytes]byte
	index map[string]storedSpriteBlock
}

type storedSpriteBlock struct {
	tileOff uint16
	pw      int
	ph      int
	tiles   [][md.TileBytes]byte
}

func newSpritePartPool() *spritePartPool {
	return &spritePartPool{
		index: make(map[string]storedSpriteBlock),
	}
}

// resetIndex clears the deduplication lookup table so the next sprite sheet
// gets a 100% self-contained [TileOff, TileOff+TileCount) slice in TILES.
func (p *spritePartPool) resetIndex() {
	clear(p.index)
}

func (p *spritePartPool) add(block [][md.TileBytes]byte, pw, ph int) (tileOff uint16, hFlip, vFlip bool, err error) {
	key := canonicalPartKey(block, pw, ph)
	if existing, ok := p.index[key]; ok {
		for _, orient := range [4][2]bool{{false, false}, {true, false}, {false, true}, {true, true}} {
			cand := flipPartBlock(existing.tiles, existing.pw, existing.ph, orient[0], orient[1])
			if equalTileBlocks(cand, block) {
				return existing.tileOff, orient[0], orient[1], nil
			}
		}
	}
	if len(p.tiles)+len(block) > 0xFFFF {
		return 0, false, false, fmt.Errorf("bake discpack: sprite pack exceeds 65535 tile index limit")
	}
	off := uint16(len(p.tiles))
	copied := make([][md.TileBytes]byte, len(block))
	copy(copied, block)
	p.tiles = append(p.tiles, copied...)
	p.index[key] = storedSpriteBlock{
		tileOff: off,
		pw:      pw,
		ph:      ph,
		tiles:   copied,
	}
	return off, false, false, nil
}

func (p *spritePartPool) packedBytes() []byte {
	out := make([]byte, 0, len(p.tiles)*int(md.TileBytes))
	for i := range p.tiles {
		out = append(out, p.tiles[i][:]...)
	}
	return out
}

func flipPartBlock(src [][md.TileBytes]byte, pw, ph int, hFlip, vFlip bool) [][md.TileBytes]byte {
	if !hFlip && !vFlip {
		return src
	}
	dst := make([][md.TileBytes]byte, pw*ph)
	for col := 0; col < pw; col++ {
		srcCol := col
		if hFlip {
			srcCol = pw - 1 - col
		}
		for row := 0; row < ph; row++ {
			srcRow := row
			if vFlip {
				srcRow = ph - 1 - row
			}
			dst[col*ph+row] = bake.FlipTile(src[srcCol*ph+srcRow], hFlip, vFlip)
		}
	}
	return dst
}

func canonicalPartKey(block [][md.TileBytes]byte, pw, ph int) string {
	var best string
	for i, orient := range [4][2]bool{{false, false}, {true, false}, {false, true}, {true, true}} {
		cand := flipPartBlock(block, pw, ph, orient[0], orient[1])
		buf := make([]byte, 2+len(cand)*int(md.TileBytes))
		buf[0] = byte(pw)
		buf[1] = byte(ph)
		for t := range cand {
			copy(buf[2+t*int(md.TileBytes):], cand[t][:])
		}
		s := string(buf)
		if i == 0 || s < best {
			best = s
		}
	}
	return best
}

func equalTileBlocks(a, b [][md.TileBytes]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func bakeSpriteDiscPack(
	bundle SpritePackBundleSpec,
	claimOutput func(filename, source string) (string, error),
	vblankBudget int,
) (BakedSpritePack, error) {
	if len(bundle.Sprites) == 0 {
		return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite pack %q lists zero sprite sheets", bundle.PackName)
	}
	if len(bundle.Sprites) > 256 {
		return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite pack %q lists %d sprite sheets (max 256)", bundle.PackName, len(bundle.Sprites))
	}
	if strings.TrimSpace(bundle.PackName) == "" {
		return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite pack missing required pack_name (ISO-9660 8.3 uppercase, e.g. HERO.CPK)")
	}
	outPath, err := claimOutput(bundle.PackName, bundle.Sprites[0])
	if err != nil {
		return BakedSpritePack{}, err
	}

	pool := newSpritePartPool()
	var (
		sheetRecords  []byte
		palettesBuf   []byte
		framesBuf     []byte
		partsBuf      []byte
		clipsBuf      []byte
		stepsBuf      []byte
		totalFrames   int
		totalParts    int
		totalClips    int
		totalSteps    int
		peakPackDMA   int
		seenSheetName = make(map[string]string, len(bundle.Sprites))
	)

	for sheetIdx, spPath := range bundle.Sprites {
		pool.resetIndex()
		raw, err := os.ReadFile(spPath)
		if err != nil {
			return BakedSpritePack{}, fmt.Errorf("bake discpack: read sprite %q: %w", spPath, err)
		}
		var spec SpriteAuthoringSpec
		if err := json.Unmarshal(raw, &spec); err != nil {
			return BakedSpritePack{}, fmt.Errorf("bake discpack: parse sprite %q: %w", spPath, err)
		}
		if spec.Schema != SchemaSpriteV1 {
			return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite %q has schema %q, want %q", spPath, spec.Schema, SchemaSpriteV1)
		}
		sheetName := strings.ToUpper(strings.TrimSpace(spec.Name))
		if sheetName == "" || len(sheetName) > disc.PackMaxNameLen {
			return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite %q name %q must be 1..%d ASCII characters", spPath, spec.Name, disc.PackMaxNameLen)
		}
		if prev, dup := seenSheetName[sheetName]; dup {
			return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite pack %q has duplicate sheet name %q (%q and %q)", bundle.PackName, sheetName, prev, spPath)
		}
		seenSheetName[sheetName] = spPath

		palSlot := uint8(2)
		if spec.PaletteSlot != nil {
			if *spec.PaletteSlot < 0 || *spec.PaletteSlot >= md.CRAMPalettes {
				return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite %q palette_slot %d out of range 0..3", spPath, *spec.PaletteSlot)
			}
			palSlot = uint8(*spec.PaletteSlot)
		}
		if spec.FrameW <= 0 || spec.FrameH <= 0 || spec.FrameW%8 != 0 || spec.FrameH%8 != 0 || spec.FrameW > 255 || spec.FrameH > 255 {
			return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite %q frame dimensions %dx%d must be positive multiples of 8 (<= 248)", spPath, spec.FrameW, spec.FrameH)
		}

		dir := filepath.Dir(spPath)
		if strings.TrimSpace(spec.Image) == "" {
			return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite %q missing required image PNG path", spPath)
		}
		imgPath := resolveRelPath(dir, spec.Image)

		// Load or build palette for this sheet (strict RGB333 <= 16 colors).
		hasExtPal := strings.TrimSpace(spec.Palette) != ""
		hasInlinePal := len(spec.Colors) > 0 || strings.TrimSpace(spec.Backdrop) != ""
		if hasExtPal && hasInlinePal {
			return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite %q cannot specify both palette (%q) and inline colors/backdrop", spPath, spec.Palette)
		}
		var pal *bake.BakedPalette
		switch {
		case hasExtPal:
			slots, perr := loadDiscPaletteSet(resolveRelPath(dir, spec.Palette))
			if perr != nil {
				return BakedSpritePack{}, perr
			}
			pal = slots[palSlot]
		case hasInlinePal:
			pal, err = buildSingleDiscPalette(discPaletteSpec{
				Name:     sheetName,
				Backdrop: spec.Backdrop,
				Colors:   spec.Colors,
			}, palSlot, "", spPath)
			if err != nil {
				return BakedSpritePack{}, err
			}
		default:
			pal = bake.NewBakedPalette(sheetName, palSlot, false)
		}

		rawTiles, imgTilesX, imgTilesY, err := bake.EncodePNGToTiles(
			imgPath, pal, spec.Quantize, spec.AutoPalette, spec.ChromaKey, spec.ChromaKeyTol,
		)
		if err != nil {
			return BakedSpritePack{}, err
		}

		fwTiles := spec.FrameW / 8
		fhTiles := spec.FrameH / 8
		if imgTilesX%fwTiles != 0 || imgTilesY%fhTiles != 0 {
			return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite %q PNG %q (%dx%d px) is not divisible by frame_w=%d, frame_h=%d",
				spPath, imgPath, imgTilesX*8, imgTilesY*8, spec.FrameW, spec.FrameH)
		}
		framesX := imgTilesX / fwTiles
		framesY := imgTilesY / fhTiles
		sheetFrameCount := framesX * framesY
		if sheetFrameCount == 0 {
			return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite %q PNG %q contains 0 frames", spPath, imgPath)
		}

		anchorX := spec.FrameW / 2
		anchorY := spec.FrameH
		if spec.Anchor != nil {
			anchorX = spec.Anchor.X
			anchorY = spec.Anchor.Y
		}
		anchorX16, err := checkInt16(fmt.Sprintf("sprite %q anchor.x", spPath), anchorX)
		if err != nil {
			return BakedSpritePack{}, err
		}
		anchorY16, err := checkInt16(fmt.Sprintf("sprite %q anchor.y", spPath), anchorY)
		if err != nil {
			return BakedSpritePack{}, err
		}

		frameMetaByIdx := make(map[int]SpriteFrameMetaSpec, len(spec.Frames))
		for _, fm := range spec.Frames {
			if fm.Index < 0 || fm.Index >= sheetFrameCount {
				return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite %q frames[] index %d out of range 0..%d", spPath, fm.Index, sheetFrameCount-1)
			}
			if _, dup := frameMetaByIdx[fm.Index]; dup {
				return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite %q duplicate frames[] metadata for index %d", spPath, fm.Index)
			}
			frameMetaByIdx[fm.Index] = fm
		}

		sheetFrameOff := totalFrames
		sheetTileOff := len(pool.tiles)
		sheetPeakDMA := 0

		for fIdx := 0; fIdx < sheetFrameCount; fIdx++ {
			fx := fIdx % framesX
			fy := fIdx / framesX
			fm := frameMetaByIdx[fIdx]
			prio := spec.Priority
			if fm.Priority != nil {
				prio = *fm.Priority
			}

			framePartOff := totalParts
			framePartCount := 0
			frameTilesTotal := 0

			// Partition the frame into Mega Drive hardware sprite cells (up to 4x4 tiles each).
			for stripY := 0; stripY < fhTiles; stripY += 4 {
				sh := min(4, fhTiles-stripY)
				for stripX := 0; stripX < fwTiles; stripX += 4 {
					sw := min(4, fwTiles-stripX)

					// Trim empty transparent outer rows/cols inside this <=4x4 hardware sprite block.
					minX, minY := sw, sh
					maxX, maxY := -1, -1
					for ry := 0; ry < sh; ry++ {
						for rx := 0; rx < sw; rx++ {
							tx := fx*fwTiles + stripX + rx
							ty := fy*fhTiles + stripY + ry
							if !bake.IsBlankTile(rawTiles[ty*imgTilesX+tx]) {
								if rx < minX {
									minX = rx
								}
								if rx > maxX {
									maxX = rx
								}
								if ry < minY {
									minY = ry
								}
								if ry > maxY {
									maxY = ry
								}
							}
						}
					}
					if maxX < minX || maxY < minY {
						continue
					}

					pw := maxX - minX + 1
					ph := maxY - minY + 1
					block := make([][md.TileBytes]byte, pw*ph)
					for col := 0; col < pw; col++ {
						for row := 0; row < ph; row++ {
							tx := fx*fwTiles + stripX + minX + col
							ty := fy*fhTiles + stripY + minY + row
							block[col*ph+row] = rawTiles[ty*imgTilesX+tx]
						}
					}
					tileOff, hFlip, vFlip, perr := pool.add(block, pw, ph)
					if perr != nil {
						return BakedSpritePack{}, perr
					}

					dx := (stripX+minX)*8 - anchorX
					dy := (stripY+minY)*8 - anchorY
					var partFlags uint8
					if hFlip {
						partFlags |= disc.SpritePartFlagHFlip
					}
					if vFlip {
						partFlags |= disc.SpritePartFlagVFlip
					}
					if prio {
						partFlags |= disc.SpritePartFlagPrio
					}
					sizeNibble := uint8(((pw - 1) << 2) | (ph - 1))

					dx16, err := checkInt16(fmt.Sprintf("sprite %q frame %d part dx", spPath, fIdx), dx)
					if err != nil {
						return BakedSpritePack{}, err
					}
					dy16, err := checkInt16(fmt.Sprintf("sprite %q frame %d part dy", spPath, fIdx), dy)
					if err != nil {
						return BakedSpritePack{}, err
					}
					var pr [disc.SpritePartRecordSize]byte
					binary.BigEndian.PutUint16(pr[0:2], tileOff)
					pr[2] = sizeNibble
					pr[3] = partFlags
					binary.BigEndian.PutUint16(pr[4:6], uint16(dx16))
					binary.BigEndian.PutUint16(pr[6:8], uint16(dy16))
					partsBuf = append(partsBuf, pr[:]...)

					totalParts++
					framePartCount++
					frameTilesTotal += pw * ph
				}
			}

			if framePartCount > int(md.MaxSprites) {
				return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite %q frame %d requires %d hardware sprite parts (exceeds Mega Drive 80-sprite SAT limit)",
					spPath, fIdx, framePartCount)
			}

			frameDMABytes := frameTilesTotal * int(md.TileBytes)
			frameLabel := fmt.Sprintf("sprite %q (%s) frame %d (%d tiles)", sheetName, bundle.PackName, fIdx, frameTilesTotal)
			if err := CheckVBlankDMABudget(frameLabel, frameDMABytes, vblankBudget); err != nil {
				return BakedSpritePack{}, err
			}
			if spec.MaxFrameDMABytes > 0 && frameDMABytes > spec.MaxFrameDMABytes {
				return BakedSpritePack{}, fmt.Errorf("bake discpack: %s requires %d B DMA, exceeding sheet max_frame_dma_bytes %d B",
					frameLabel, frameDMABytes, spec.MaxFrameDMABytes)
			}
			if frameDMABytes > sheetPeakDMA {
				sheetPeakDMA = frameDMABytes
			}
			if frameDMABytes > peakPackDMA {
				peakPackDMA = frameDMABytes
			}

			framePartOff16, err := checkUint16("sprite frame part_off", framePartOff)
			if err != nil {
				return BakedSpritePack{}, err
			}
			frameDMA16, err := checkUint16("sprite frame dma_bytes", frameDMABytes)
			if err != nil {
				return BakedSpritePack{}, err
			}
			var fr [disc.SpriteFrameRecordSize]byte
			binary.BigEndian.PutUint16(fr[0:2], framePartOff16)
			fr[2] = uint8(framePartCount)
			if fm.Smear {
				fr[3] |= disc.SpriteFrameFlagSmear
			}
			fr[4] = uint8(spec.FrameW)
			fr[5] = uint8(spec.FrameH)
			binary.BigEndian.PutUint16(fr[6:8], frameDMA16)
			if fm.Hurtbox != nil {
				hx, err := checkInt16(fmt.Sprintf("sprite %q frame %d hurtbox.x", spPath, fIdx), fm.Hurtbox.X)
				if err != nil {
					return BakedSpritePack{}, err
				}
				hy, err := checkInt16(fmt.Sprintf("sprite %q frame %d hurtbox.y", spPath, fIdx), fm.Hurtbox.Y)
				if err != nil {
					return BakedSpritePack{}, err
				}
				hw, err := checkInt16(fmt.Sprintf("sprite %q frame %d hurtbox.w", spPath, fIdx), fm.Hurtbox.W)
				if err != nil {
					return BakedSpritePack{}, err
				}
				hh, err := checkInt16(fmt.Sprintf("sprite %q frame %d hurtbox.h", spPath, fIdx), fm.Hurtbox.H)
				if err != nil {
					return BakedSpritePack{}, err
				}
				binary.BigEndian.PutUint16(fr[8:10], uint16(hx))
				binary.BigEndian.PutUint16(fr[10:12], uint16(hy))
				binary.BigEndian.PutUint16(fr[12:14], uint16(hw))
				binary.BigEndian.PutUint16(fr[14:16], uint16(hh))
			}
			if fm.Hitbox != nil {
				hx, err := checkInt16(fmt.Sprintf("sprite %q frame %d hitbox.x", spPath, fIdx), fm.Hitbox.X)
				if err != nil {
					return BakedSpritePack{}, err
				}
				hy, err := checkInt16(fmt.Sprintf("sprite %q frame %d hitbox.y", spPath, fIdx), fm.Hitbox.Y)
				if err != nil {
					return BakedSpritePack{}, err
				}
				hw, err := checkInt16(fmt.Sprintf("sprite %q frame %d hitbox.w", spPath, fIdx), fm.Hitbox.W)
				if err != nil {
					return BakedSpritePack{}, err
				}
				hh, err := checkInt16(fmt.Sprintf("sprite %q frame %d hitbox.h", spPath, fIdx), fm.Hitbox.H)
				if err != nil {
					return BakedSpritePack{}, err
				}
				binary.BigEndian.PutUint16(fr[16:18], uint16(hx))
				binary.BigEndian.PutUint16(fr[18:20], uint16(hy))
				binary.BigEndian.PutUint16(fr[20:22], uint16(hw))
				binary.BigEndian.PutUint16(fr[22:24], uint16(hh))
			}
			framesBuf = append(framesBuf, fr[:]...)
			totalFrames++
		}

		// Encode named 60 Hz animation clips for this sheet.
		sheetClipOff := totalClips
		for cIdx, clip := range spec.Clips {
			clipName := strings.ToUpper(strings.TrimSpace(clip.Name))
			if clipName == "" || len(clipName) > disc.PackMaxNameLen {
				return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite %q clip[%d] name %q must be 1..%d ASCII characters",
					spPath, cIdx, clip.Name, disc.PackMaxNameLen)
			}
			if len(clip.Steps) == 0 || len(clip.Steps) > 255 {
				return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite %q clip %q step count %d must be 1..255",
					spPath, clipName, len(clip.Steps))
			}
			stepOff := totalSteps
			for sIdx, step := range clip.Steps {
				if step.Frame < 0 || step.Frame >= sheetFrameCount {
					return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite %q clip %q step[%d] frame %d out of range 0..%d",
						spPath, clipName, sIdx, step.Frame, sheetFrameCount-1)
				}
				ticks := step.Ticks
				if ticks <= 0 || ticks > 255 {
					return BakedSpritePack{}, fmt.Errorf("bake discpack: sprite %q clip %q step[%d] ticks %d must be 1..255 (at 60 Hz)",
						spPath, clipName, sIdx, ticks)
				}
				var sr [disc.SpriteStepRecordSize]byte
				binary.BigEndian.PutUint16(sr[0:2], uint16(step.Frame))
				sr[2] = uint8(ticks)
				if step.Smear {
					sr[3] |= disc.SpriteStepFlagSmear
				}
				stepsBuf = append(stepsBuf, sr[:]...)
				totalSteps++
			}
			stepOff16, err := checkUint16("sprite clip step_off", stepOff)
			if err != nil {
				return BakedSpritePack{}, err
			}
			var cr [disc.SpriteClipRecordSize]byte
			writeFixedASCII8(cr[0:8], clipName)
			binary.BigEndian.PutUint16(cr[8:10], stepOff16)
			cr[10] = uint8(len(clip.Steps))
			if clip.Loop {
				cr[11] |= disc.SpriteClipFlagLoop
			}
			clipsBuf = append(clipsBuf, cr[:]...)
			totalClips++
		}

		sheetTileCount := len(pool.tiles) - sheetTileOff
		sheetFrameOff16, err := checkUint16("sprite sheet frame_off", sheetFrameOff)
		if err != nil {
			return BakedSpritePack{}, err
		}
		sheetFrameCnt16, err := checkUint16("sprite sheet frame_count", sheetFrameCount)
		if err != nil {
			return BakedSpritePack{}, err
		}
		sheetClipOff16, err := checkUint16("sprite sheet clip_off", sheetClipOff)
		if err != nil {
			return BakedSpritePack{}, err
		}
		sheetClipCnt16, err := checkUint16("sprite sheet clip_count", len(spec.Clips))
		if err != nil {
			return BakedSpritePack{}, err
		}
		sheetTileOff16, err := checkUint16("sprite sheet tile_off", sheetTileOff)
		if err != nil {
			return BakedSpritePack{}, err
		}
		sheetTileCnt16, err := checkUint16("sprite sheet tile_count", sheetTileCount)
		if err != nil {
			return BakedSpritePack{}, err
		}
		sheetPeakDMA16, err := checkUint16("sprite sheet max_frame_dma_bytes", sheetPeakDMA)
		if err != nil {
			return BakedSpritePack{}, err
		}
		var rec [disc.SpriteSheetRecordSize]byte
		writeFixedASCII8(rec[0:8], sheetName)
		rec[8] = palSlot
		rec[9] = uint8(sheetIdx)
		rec[10] = uint8(spec.FrameW)
		rec[11] = uint8(spec.FrameH)
		binary.BigEndian.PutUint16(rec[12:14], uint16(anchorX16))
		binary.BigEndian.PutUint16(rec[14:16], uint16(anchorY16))
		binary.BigEndian.PutUint16(rec[16:18], sheetFrameOff16)
		binary.BigEndian.PutUint16(rec[18:20], sheetFrameCnt16)
		binary.BigEndian.PutUint16(rec[20:22], sheetClipOff16)
		binary.BigEndian.PutUint16(rec[22:24], sheetClipCnt16)
		binary.BigEndian.PutUint16(rec[24:26], sheetTileOff16)
		binary.BigEndian.PutUint16(rec[26:28], sheetTileCnt16)
		binary.BigEndian.PutUint16(rec[28:30], sheetPeakDMA16)
		sheetRecords = append(sheetRecords, rec[:]...)

		palettesBuf = append(palettesBuf, encodeSinglePaletteBE(pal)...)
	}

	totalTiles16, err := checkUint16("sprite pack total_tiles", len(pool.tiles))
	if err != nil {
		return BakedSpritePack{}, err
	}
	totalFrames16, err := checkUint16("sprite pack total_frames", totalFrames)
	if err != nil {
		return BakedSpritePack{}, err
	}
	totalClips16, err := checkUint16("sprite pack total_clips", totalClips)
	if err != nil {
		return BakedSpritePack{}, err
	}
	peakPackDMA16, err := checkUint16("sprite pack peak_frame_dma_bytes", peakPackDMA)
	if err != nil {
		return BakedSpritePack{}, err
	}

	hdrBuf := make([]byte, disc.SpriteHeaderSize+len(sheetRecords))
	copy(hdrBuf[0:4], disc.SpritePackMagic)
	binary.BigEndian.PutUint16(hdrBuf[4:6], disc.SpritePackVersion)
	binary.BigEndian.PutUint16(hdrBuf[6:8], uint16(len(bundle.Sprites)))
	binary.BigEndian.PutUint16(hdrBuf[8:10], totalTiles16)
	binary.BigEndian.PutUint16(hdrBuf[10:12], totalFrames16)
	binary.BigEndian.PutUint16(hdrBuf[12:14], totalClips16)
	binary.BigEndian.PutUint16(hdrBuf[14:16], peakPackDMA16)
	copy(hdrBuf[disc.SpriteHeaderSize:], sheetRecords)

	packBytes, err := disc.BuildPack([]disc.PackInput{
		{Name: disc.SpriteEntryHeader, Data: hdrBuf},
		{Name: disc.SpriteEntryPalettes, Data: palettesBuf},
		{Name: disc.SpriteEntryTiles, Data: pool.packedBytes()},
		{Name: disc.SpriteEntryFrames, Data: framesBuf},
		{Name: disc.SpriteEntryParts, Data: partsBuf},
		{Name: disc.SpriteEntryClips, Data: clipsBuf},
		{Name: disc.SpriteEntrySteps, Data: stepsBuf},
	})
	if err != nil {
		return BakedSpritePack{}, fmt.Errorf("bake discpack: build sprite CPAK %q: %w", bundle.PackName, err)
	}
	if err := os.WriteFile(outPath, packBytes, 0o644); err != nil {
		return BakedSpritePack{}, fmt.Errorf("bake discpack: write %q: %w", outPath, err)
	}

	return BakedSpritePack{
		PackName:          bundle.PackName,
		OutputPath:        outPath,
		Bytes:             len(packBytes),
		SheetCount:        len(bundle.Sprites),
		TotalTiles:        len(pool.tiles),
		TotalFrames:       totalFrames,
		TotalClips:        totalClips,
		PeakFrameDMABytes: peakPackDMA,
	}, nil
}
