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

//go:build !chibiten_md && !chibiten_scd_sub

package asic

import (
	"github.com/danicat/chibiten"
	halmcd "github.com/danicat/chibiten/internal/hal/mcd"
)

var (
	hostStamps   string
	hostStampMap string
	hostTrace    [MaxHeight * 8]byte
	hostImg      [(MaxWidth >> 3) * (MaxHeight >> 3) * 32]byte
	hostImgView  string
)

func (v *Viewport) platformSync() {}

func (v *Viewport) platformLoadScene(stamps, stampMap string) error {
	if !v.customOffsets && !v.mapLarge && v.wordRAMCustom && v.wordRAMBase != 0 && v.totalTiles > Max2MTiles {
		return ErrInvalidConfig
	}
	mapBytes := StampMapByteSize(v.stampSize32, v.mapLarge)
	hostStamps = stamps
	hostStampMap = stampMap[:mapBytes]
	return nil
}

func (v *Viewport) rasterizeDesktop(noWrap bool) {
	imgBytes := int(v.totalTiles) * 32
	clear(hostImg[:imgBytes])
	stampsLen := len(hostStamps)
	mapLen := len(hostStampMap)
	w := int(v.width)
	h := int(v.height)
	rows := int(v.rows)

	mapPx := 256
	mapMask := 0xFF
	mapBits := 8
	if v.mapLarge {
		mapPx = 4096
		mapMask = 0xFFF
		mapBits = 12
	}

	stampShift := 4
	stampMask := 15
	stampBytes := 128
	subTileShift := 1
	if v.stampSize32 {
		stampShift = 5
		stampMask = 31
		stampBytes = 512
		subTileShift = 2
	}
	mapColsShift := mapBits - stampShift

	for y := 0; y < h; y++ {
		tOff := y * 8
		startX := int16(uint16(hostTrace[tOff])<<8 | uint16(hostTrace[tOff+1]))
		startY := int16(uint16(hostTrace[tOff+2])<<8 | uint16(hostTrace[tOff+3]))
		deltaX := int16(uint16(hostTrace[tOff+4])<<8 | uint16(hostTrace[tOff+5]))
		deltaY := int16(uint16(hostTrace[tOff+6])<<8 | uint16(hostTrace[tOff+7]))

		curX := int32(startX) << 8
		curY := int32(startY) << 8
		tileRow := y >> 3
		localY := y & 7

		for x := 0; x < w; x++ {
			uRaw := int(curX >> 11)
			vRaw := int(curY >> 11)
			curX += int32(deltaX)
			curY += int32(deltaY)

			if noWrap && (uRaw < 0 || uRaw >= mapPx || vRaw < 0 || vRaw >= mapPx) {
				continue
			}
			u := uRaw & mapMask
			vCoord := vRaw & mapMask

			mapOff := (((vCoord >> stampShift) << mapColsShift) | (u >> stampShift)) << 1
			if mapOff+1 >= mapLen {
				continue
			}
			stampWord := uint16(hostStampMap[mapOff])<<8 | uint16(hostStampMap[mapOff+1])
			stampID := int(stampWord & 0x07FF)
			if stampID == 0 {
				continue
			}

			sx := u & stampMask
			sy := vCoord & stampMask
			if (stampWord & 0x8000) != 0 {
				sx = stampMask - sx
			}
			switch (stampWord >> 13) & 3 {
			case 1: // 90 deg CW
				sx, sy = sy, stampMask-sx
			case 2: // 180 deg
				sx, sy = stampMask-sx, stampMask-sy
			case 3: // 270 deg CW
				sx, sy = stampMask-sy, sx
			}
			subTile := ((sx >> 3) << subTileShift) | (sy >> 3)
			srcOff := stampID*stampBytes + subTile*32 + (sy&7)*4 + ((sx & 7) >> 1)
			if srcOff >= stampsLen {
				continue
			}
			b := hostStamps[srcOff]
			var px uint8
			if (sx & 1) == 0 {
				px = b >> 4
			} else {
				px = b & 0x0F
			}
			if px == 0 {
				continue
			}

			dstTile := (x>>3)*rows + tileRow
			dstOff := dstTile*32 + localY*4 + ((x & 7) >> 1)
			if (x & 1) == 0 {
				hostImg[dstOff] |= px << 4
			} else {
				hostImg[dstOff] |= px
			}
		}
	}

	hostImgView = string(hostImg[:imgBytes])
	v.framesRendered++
}

// DesktopImageBytes returns the latest column-major rendered image buffer on
// desktop/headless builds (length = TotalTiles() * 32).
func (v *Viewport) DesktopImageBytes() []byte {
	return hostImg[:int(v.totalTiles)*32]
}

func (v *Viewport) stepDesktopDMA(screen *chibiten.Screen) {
	rem := v.totalTiles - v.dmaTileCursor
	chunk := v.tilesPerVBlank
	if chunk == 0 || chunk > rem {
		chunk = rem
	}
	screen.QueueTileDMA32(v.baseTile+v.dmaTileCursor, hostImgView, uint32(v.dmaTileCursor)*32, chunk)
	v.dmaTileCursor += chunk
	if v.dmaTileCursor >= v.totalTiles {
		v.dmaTileCursor = 0
		v.phase = vpPhaseKick
	}
}

func (v *Viewport) platformRenderPerspectiveDirect(p Perspective) error {
	camZ := p.CamZ
	if camZ == 0 {
		camZ = 48
	}
	if err := halmcd.EncodeASICTracePerspective(
		hostTrace[:], 0, v.width, v.height,
		p.CamX, p.CamY, camZ, p.ScrollY,
	); err != nil {
		return err
	}
	v.rasterizeDesktop(false)
	return nil
}

func (v *Viewport) platformRenderAffineDirect(a Affine) error {
	sx := a.ScaleX
	sy := a.ScaleY
	if sx == 0 {
		sx = 0x0100
	}
	if sy == 0 {
		sy = sx
	}
	if err := halmcd.EncodeASICTraceAffineRect(
		hostTrace[:], 0, v.width, v.height,
		a.CenterX, a.CenterY, sx, sy, a.Angle,
	); err != nil {
		return err
	}
	v.rasterizeDesktop(a.NoWrap)
	return nil
}

func (v *Viewport) platformRenderPerspective(screen *chibiten.Screen, p Perspective) {
	if v.phase == vpPhaseDMA {
		v.stepDesktopDMA(screen)
		return
	}
	if err := v.platformRenderPerspectiveDirect(p); err != nil {
		return
	}
	v.phase = vpPhaseDMA
	v.dmaTileCursor = 0
	v.stepDesktopDMA(screen)
}

func (v *Viewport) platformRenderAffine(screen *chibiten.Screen, a Affine) {
	if v.phase == vpPhaseDMA {
		v.stepDesktopDMA(screen)
		return
	}
	if err := v.platformRenderAffineDirect(a); err != nil {
		return
	}
	v.phase = vpPhaseDMA
	v.dmaTileCursor = 0
	v.stepDesktopDMA(screen)
}
