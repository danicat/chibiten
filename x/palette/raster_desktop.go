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

package palette

import (
	"github.com/danicat/chibiten"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

func applyRasterPlatform(_ *chibiten.Screen, tbl *RasterTable) error {
	if tbl.Count == 0 {
		ebitenhost.ClearRasterScanlineHook()
		return nil
	}

	// Build an immutable snapshot and O(1) scanline lookup table captured by the
	// desktop scanline hook closure for zero lock contention during RenderFrame.
	var snap RasterTable
	snap.Count = tbl.Count
	var lineToSplit [screenHeight]uint8
	for i := uint8(0); i < tbl.Count; i++ {
		src := &tbl.Splits[i]
		dst := &snap.Splits[i]
		dst.Line = src.Line
		dst.StartIndex = src.StartIndex
		dst.Count = src.Count
		for c := uint8(0); c < src.Count; c++ {
			dst.Colors[c] = src.Colors[c] & cramMask
		}
		lineToSplit[dst.Line] = i + 1
	}

	ebitenhost.SetRasterScanlineHook(func(visLine uint8, vdp *ebitenhost.VDPRenderer) {
		if int(visLine) >= screenHeight {
			return
		}
		idxPlusOne := lineToSplit[visLine]
		if idxPlusOne == 0 {
			return
		}
		sp := &snap.Splits[idxPlusOne-1]
		for c := uint8(0); c < sp.Count; c++ {
			vdp.SetCRAMIndexRaw(sp.StartIndex+c, sp.Colors[c])
		}
	})
	return nil
}

func clearRasterPlatform(_ *chibiten.Screen) {
	ebitenhost.ClearRasterScanlineHook()
}
