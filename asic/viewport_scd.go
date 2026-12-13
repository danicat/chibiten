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

//go:build chibiten_md && chibiten_scd

package asic

import (
	"github.com/danicat/chibiten"
	halmcd "github.com/danicat/chibiten/internal/hal/mcd"
	"github.com/danicat/chibiten/internal/hal/reg"
)

// is2MLayout detects whether Main-CPU code/.rodata executes from 2M Word RAM
// ($200000..$23FFFF, layout="2m") rather than Main WRAM ($FF0080..$FFFBFF, layout="wram").
func is2MLayout() bool {
	return reg.StringDataAddr("2M") < 0x00FF0000
}

func (v *Viewport) activeLayout() (base, mapOff, imgOff uint32, sync2M bool) {
	if v.wordRAMCustom {
		if v.wordRAMBase == 0 {
			return 0, halmcd.ASICStampMapRelOff, halmcd.ASICLegacyImgRelOff, is2MLayout()
		}
		return v.wordRAMBase, v.wordRAMBase + halmcd.ASICStampMapRelOff, v.wordRAMBase + halmcd.ASICImgRelOff, true
	}
	if is2MLayout() {
		base = halmcd.ASIC2MWordRAMBase
		return base, base + halmcd.ASICStampMapRelOff, base + halmcd.ASICImgRelOff, true
	}
	return 0, halmcd.ASICStampMapRelOff, halmcd.ASICLegacyImgRelOff, false
}

func copyStringToWordRAM(dstOffset uint32, src string) {
	base := halmcd.WordRAM2MAddrMain(dstOffset)
	n := len(src)
	for i := 0; i+1 < n; i += 2 {
		w := uint16(src[i])<<8 | uint16(src[i+1])
		reg.Write16(base+uint32(i), w)
	}
	if (n & 1) != 0 {
		reg.Write8(base+uint32(n-1), src[n-1])
	}
}

func copyStampMapRelocated(dstOffset, wordRAMBase uint32, stampMap string, stampSize32 bool) error {
	baseAddr := halmcd.WordRAM2MAddrMain(dstOffset)
	n := uint32(len(stampMap))
	for i := uint32(0); i+1 < n; i += 2 {
		w := uint16(stampMap[i])<<8 | uint16(stampMap[i+1])
		rel, err := RelocateStampMapWordForMode(w, wordRAMBase, stampSize32)
		if err != nil {
			return err
		}
		reg.Write16(baseAddr+i, rel)
	}
	return nil
}

func (v *Viewport) platformSync() {
	if err := halmcd.WaitWordRAMMain(); err != nil {
		return
	}
	if v.phase == vpPhaseWait {
		v.phase = vpPhaseDMA
		v.dmaTileCursor = 0
	}
}

func (v *Viewport) platformLoadScene(stamps, stampMap string) error {
	base, mapOff, _, _ := v.activeLayout()
	if base != 0 && v.totalTiles > Max2MTiles {
		return ErrInvalidConfig
	}
	mapBytes := StampMapByteSize(v.stampSize32, v.mapLarge)
	if base > halmcd.WordRAM2MSize || uint32(len(stamps)) > halmcd.WordRAM2MSize-base ||
		mapOff > halmcd.WordRAM2MSize || mapBytes > halmcd.WordRAM2MSize-mapOff {
		return ErrInvalidScene
	}
	if err := halmcd.WaitWordRAMMain(); err != nil {
		return err
	}
	copyStringToWordRAM(base, stamps)
	return copyStampMapRelocated(mapOff, base, stampMap[:mapBytes], v.stampSize32)
}

func (v *Viewport) stepDMAChunkAt(screen *chibiten.Screen, imgOff uint32) bool {
	if v.phase == vpPhaseWait {
		if !halmcd.IsWordRAMMainReady() {
			return false
		}
		v.phase = vpPhaseDMA
		v.dmaTileCursor = 0
	}
	if v.phase != vpPhaseDMA || !halmcd.IsWordRAMMainReady() {
		return false
	}

	rem := v.totalTiles - v.dmaTileCursor
	chunk := v.tilesPerVBlank
	if chunk == 0 || chunk > rem {
		chunk = rem
	}
	imgBytes := uint32(v.totalTiles) * 32
	img := reg.MakeString(halmcd.WordRAM2MAddrMain(imgOff), imgBytes)
	screen.QueueTileDMA32(v.baseTile+v.dmaTileCursor, img, uint32(v.dmaTileCursor)*32, chunk)
	v.dmaTileCursor += chunk
	if v.dmaTileCursor >= v.totalTiles {
		v.dmaTileCursor = 0
		// Advance to vpPhaseKick for the NEXT frame so this frame's queued VBlank DMA
		// finishes reading Word RAM BEFORE Main-CPU sets DMNA=1!
		v.phase = vpPhaseKick
	}
	return true
}

func (v *Viewport) platformRenderPerspective(screen *chibiten.Screen, p Perspective) {
	base, _, imgOff, sync2M := v.activeLayout()
	camZ := p.CamZ
	if camZ == 0 {
		camZ = 48
	}
	if !sync2M {
		if v.stepDMAChunkAt(screen, imgOff) || v.phase != vpPhaseKick || !halmcd.IsWordRAMMainReady() {
			return
		}
		if err := halmcd.RunASICPerspectiveAsync(p.CamX, p.CamY, camZ, p.ScrollY, v.width, v.height); err == nil {
			v.phase = vpPhaseWait
			v.framesRendered++
		}
		return
	}

	if v.phase == vpPhaseDMA {
		_ = v.stepDMAChunkAt(screen, imgOff)
		return
	}
	if err := halmcd.RunASICPerspective2M(base, p.CamX, p.CamY, camZ, p.ScrollY, v.width, v.height); err != nil {
		return
	}
	v.framesRendered++
	v.phase = vpPhaseDMA
	v.dmaTileCursor = 0
	_ = v.stepDMAChunkAt(screen, imgOff)
}

func (v *Viewport) platformRenderAffine(screen *chibiten.Screen, a Affine) {
	base, _, imgOff, sync2M := v.activeLayout()
	sx := a.ScaleX
	sy := a.ScaleY
	if sx == 0 {
		sx = 0x0100
	}
	if sy == 0 {
		sy = sx
	}
	if !sync2M && !a.NoWrap {
		if v.stepDMAChunkAt(screen, imgOff) || v.phase != vpPhaseKick || !halmcd.IsWordRAMMainReady() {
			return
		}
		if err := halmcd.RunASICAffineAsync(a.CenterX, a.CenterY, sx, sy, a.Angle, v.width, v.height); err == nil {
			v.phase = vpPhaseWait
			v.framesRendered++
		}
		return
	}

	if v.phase == vpPhaseDMA {
		_ = v.stepDMAChunkAt(screen, imgOff)
		return
	}
	if err := halmcd.RunASICAffine2M(base, a.CenterX, a.CenterY, sx, sy, a.Angle, v.width, v.height, !a.NoWrap); err != nil {
		return
	}
	v.framesRendered++
	v.phase = vpPhaseDMA
	v.dmaTileCursor = 0
	_ = v.stepDMAChunkAt(screen, imgOff)
}
