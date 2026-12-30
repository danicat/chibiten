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

//go:build chibiten_scd_sub

package asic

import (
	halmcd "github.com/danicat/chibiten/internal/hal/mcd"
	"github.com/danicat/chibiten/internal/hal/reg"
)

// subASICTraceBuf stages encoded 8-byte big-endian scanline trace entries in
// Sub-68K PRG-RAM before copying them into 2M Word RAM.
var subASICTraceBuf [MaxHeight * 8]byte

func writeSubTraceToWordRAM2M(traceOff uint32, lines uint16) {
	baseAddr := halmcd.WordRAM2MAddrSub(traceOff)
	n := uint32(lines) * 8
	for i := uint32(0); i < n; i += 2 {
		w := uint16(subASICTraceBuf[i])<<8 | uint16(subASICTraceBuf[i+1])
		reg.Write16(baseAddr+i, w)
	}
}

func (v *Viewport) platformSync() {
	_ = halmcd.SubASICWait()
}

func (v *Viewport) platformLoadScene(stamps, stampMap string) error {
	if halmcd.SubWordRAMMode() != halmcd.WordRAM2M || !halmcd.SubHasWordRAM() {
		return halmcd.ErrWordRAMTimeout
	}
	stampsOff, mapOff, _, _ := v.ResolveWordRAMLayout()
	if !v.customOffsets && !v.mapLarge && stampsOff != 0 && v.totalTiles > Max2MTiles {
		return ErrInvalidConfig
	}

	mapBytes := StampMapByteSize(v.stampSize32, v.mapLarge)
	if !v.stampsFitLayout(uint32(len(stamps))) || mapOff > halmcd.WordRAM2MSize || mapBytes > halmcd.WordRAM2MSize-mapOff {
		return ErrInvalidScene
	}

	halmcd.SubWriteWordRAM2M(stampsOff, stamps)

	mapBaseAddr := halmcd.WordRAM2MAddrSub(mapOff)
	for i := uint32(0); i < mapBytes; i += 2 {
		w := uint16(stampMap[i])<<8 | uint16(stampMap[i+1])
		rel, err := RelocateStampMapWordForMode(w, stampsOff, v.stampSize32)
		if err != nil {
			return err
		}
		reg.Write16(mapBaseAddr+i, rel)
	}
	return nil
}

func (v *Viewport) runSubASICHardware(repeatMap bool) error {
	_, mapOff, traceOff, imgOff := v.ResolveWordRAMLayout()
	writeSubTraceToWordRAM2M(traceOff, v.height)

	params := halmcd.ASICParams{
		StampMapAddr:    mapOff,
		ImageBufferAddr: imgOff,
		TraceTableAddr:  traceOff,
		MapLarge:        v.mapLarge,
		StampSize32:     v.stampSize32,
		RepeatMap:       repeatMap,
		HDotSize:        v.width,
		VDotSize:        v.height,
		VCellSize:       v.rows - 1,
		ImageOffset:     0,
	}
	if err := halmcd.SubASICStart(params); err != nil {
		return err
	}
	if err := halmcd.SubASICWait(); err != nil {
		return err
	}
	v.framesRendered++
	return nil
}

func (v *Viewport) platformRenderAffineDirect(a Affine) error {
	if halmcd.SubWordRAMMode() != halmcd.WordRAM2M || !halmcd.SubHasWordRAM() {
		return halmcd.ErrWordRAMTimeout
	}
	sx := a.ScaleX
	sy := a.ScaleY
	if sx == 0 {
		sx = 0x0100
	}
	if sy == 0 {
		sy = sx
	}
	if err := halmcd.EncodeASICTraceAffineRect(
		subASICTraceBuf[:], 0, v.width, v.height,
		a.CenterX, a.CenterY, sx, sy, a.Angle,
	); err != nil {
		return err
	}
	return v.runSubASICHardware(!a.NoWrap)
}

func (v *Viewport) platformRenderPerspectiveDirect(p Perspective) error {
	if halmcd.SubWordRAMMode() != halmcd.WordRAM2M || !halmcd.SubHasWordRAM() {
		return halmcd.ErrWordRAMTimeout
	}
	camZ := p.CamZ
	if camZ == 0 {
		camZ = 48
	}
	if err := halmcd.EncodeASICTracePerspective(
		subASICTraceBuf[:], 0, v.width, v.height,
		p.CamX, p.CamY, camZ, p.ScrollY,
	); err != nil {
		return err
	}
	return v.runSubASICHardware(true)
}
