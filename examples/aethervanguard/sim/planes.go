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

package sim

import "github.com/danicat/chibiten/examples/aethervanguard/shared"

// Plane B backdrop visual profiles streamed incrementally via PlaneRowCmd (zero BeginBulkLoad mid-run!).
const (
	bgKindNone         uint8 = 0
	bgKindStation      uint8 = 1 // Stage 1A: Exploding colony station corridor
	bgKindSpace        uint8 = 2 // Stage 1B: Deep cobalt space + ringed planet + nebula
	bgKindAsteroids    uint8 = 3 // Stage 1C: Deep space + distant asteroid-belt silhouettes
	bgKindEarthOrbit   uint8 = 4 // Trans 1->2 & Stage 2A: Curved Earth horizon + oceans + continents + clouds
	bgKindEarthReentry uint8 = 5 // Stage 2B: Blazing diagonal plasma sky & burning debris above sunlit Earth
	bgKindSingularity  uint8 = 6 // Trans 2->3, Stage 3 & Boss: Violet void + 96x96 lensing halo + 64x64 Black Hole
)

// Plane A foreground depth profiles streamed incrementally via PlaneRowCmd while Window Plane owns the HUD.
const (
	fgKindNone         uint8 = 0
	fgKindStation      uint8 = 1
	fgKindAsteroids    uint8 = 2
	fgKindEarthOrbit   uint8 = 3
	fgKindEarthReentry uint8 = 4
	fgKindSingularity  uint8 = 5
)

// --- Sub-68K Palette 0 RGB333 Evaluation (zero Main-68K Fade/Lerp code or LUT!) ---

func clampRGB3(v uint16) uint8 {
	if v > 7 {
		return 7
	}
	return uint8(v)
}

func lerpPalRGB333(dst, from, to *[48]byte, alpha uint8) {
	if alpha < 16 {
		*dst = *from
		return
	}
	if alpha >= 240 {
		*dst = *to
		return
	}
	q := uint16(alpha >> 4) // 1..14
	inv := 16 - q
	for i := 0; i < 48; i++ {
		f := uint16(from[i])
		t := uint16(to[i])
		if f == t {
			dst[i] = byte(f)
		} else {
			v := (f*inv + t*q + 8) >> 4
			if v > 7 {
				v = 7
			}
			dst[i] = byte(v)
		}
	}
}

func applyPal0Flash(out *[48]byte, flash uint8) {
	switch flash {
	case shared.PalFlashWarmPlasma:
		out[0], out[1], out[2] = 4, 2, 1
	case shared.PalFlashHeroHitCrimson:
		out[0], out[1], out[2] = 4, 1, 1
	case shared.PalFlashSingularityBlue:
		out[0], out[1], out[2] = 2, 1, 5
	case shared.PalFlashVioletTelegraph:
		out[0], out[1], out[2] = 1, 0, 3
	}
}

func (s *Sim) evalPal0Bytes() {
	switch s.palMode {
	case shared.PalModeStation:
		s.pal0 = shared.PalStation
		if s.palAlpha > 0 {
			p := uint16(s.palAlpha)
			s.pal0[0] = clampRGB3(uint16(s.pal0[0]) + (p >> 7))
			if p >= 144 {
				for c := 2; c <= 5; c++ {
					s.pal0[c*3+0] = clampRGB3(uint16(s.pal0[c*3+0]) + 1)
				}
			}
			boost := p >> 6
			s.pal0[10*3+0] = clampRGB3(uint16(s.pal0[10*3+0]) + boost)
			s.pal0[11*3+0] = clampRGB3(uint16(s.pal0[11*3+0]) + (boost >> 1))
			s.pal0[11*3+1] = clampRGB3(uint16(s.pal0[11*3+1]) + (boost >> 1))
			s.pal0[12*3+1] = clampRGB3(uint16(s.pal0[12*3+1]) + (boost >> 1))
			s.pal0[12*3+2] = clampRGB3(uint16(s.pal0[12*3+2]) + (boost >> 2))
		}

	case shared.PalModeStationToSpace:
		lerpPalRGB333(&s.pal0, &shared.PalStation, &shared.PalSpace, s.palAlpha)

	case shared.PalModeSpaceBelt:
		s.pal0 = shared.PalSpaceBelt

	case shared.PalModeBeltToEarth:
		lerpPalRGB333(&s.pal0, &shared.PalSpaceBelt, &shared.PalEarthOrbit, s.palAlpha)

	case shared.PalModeSpaceToEarth:
		lerpPalRGB333(&s.pal0, &shared.PalSpace, &shared.PalEarthOrbit, s.palAlpha)

	case shared.PalModeEarthToReentry:
		lerpPalRGB333(&s.pal0, &shared.PalEarthOrbit, &shared.PalReentry, s.palAlpha)

	case shared.PalModeReentryToSingularity:
		var tmp [48]byte
		lerpPalRGB333(&tmp, &shared.PalEarthOrbit, &shared.PalReentry, s.reentryHeat)
		lerpPalRGB333(&s.pal0, &tmp, &shared.PalSingularity, s.palAlpha)

	case shared.PalModeSingularity:
		s.pal0 = shared.PalSingularity
		if s.palAlpha >= 112 {
			wave := uint8((s.frame >> 2) & 3)
			boost := uint16((s.palAlpha - 112) >> 6)
			if s.palAlpha >= 160 {
				boost++
			}
			ringIdx := [4]int{5, 14, 4, 6}
			active := ringIdx[wave]
			s.pal0[active*3+0] = clampRGB3(uint16(s.pal0[active*3+0]) + boost)
			s.pal0[active*3+1] = clampRGB3(uint16(s.pal0[active*3+1]) + boost)
			s.pal0[active*3+2] = clampRGB3(uint16(s.pal0[active*3+2]) + boost)
			if s.palAlpha >= 160 && (s.frame&4) == 0 {
				s.pal0[15*3+0], s.pal0[15*3+1], s.pal0[15*3+2] = 7, 7, 7
			}
		}

	case shared.PalModeDawn:
		s.pal0 = shared.PalDawn
		return

	default:
		s.pal0 = shared.PalSpace
	}

	applyPal0Flash(&s.pal0, s.palFlash)
}

// --- Full-Screen Plane B (4,096 B) + Plane A (4,096 B) Bulk Nametable Builder ---

func setPlaneBufCell(buf []byte, x, y uint8, cell uint16) {
	if x >= 64 || y >= 32 {
		return
	}
	off := (int(y)*64 + int(x)) << 1
	buf[off] = byte(cell >> 8)
	buf[off+1] = byte(cell)
}

func writePlaneBufRow(buf []byte, y uint8, row *[64]uint16) {
	if y >= 32 {
		return
	}
	off := int(y) * 128
	for x := 0; x < 64; x++ {
		c := row[x]
		buf[off] = byte(c >> 8)
		buf[off+1] = byte(c)
		off += 2
	}
}

func drawBufChar(buf []byte, x, y uint8, ch byte, pal uint8) {
	if x >= 40 || y >= 28 {
		return
	}
	idx, ok := fontGlyphIndex(ch)
	if !ok {
		setPlaneBufCell(buf, x, y, 0)
		return
	}
	setPlaneBufCell(buf, x, y, shared.PackTileCell(shared.TileFontBase+idx, pal, false, false, true))
}

func drawBufStr(buf []byte, x, y uint8, s string, pal uint8) {
	for i := 0; i < len(s); i++ {
		if int(x)+i >= 40 {
			return
		}
		drawBufChar(buf, x+uint8(i), y, s[i], pal)
	}
}

func drawBufDigit(buf []byte, x, y, d, pal uint8) {
	if d > 9 {
		d = 9
	}
	drawBufChar(buf, x, y, '0'+d, pal)
}

var pow10 = [6]uint32{100000, 10000, 1000, 100, 10, 1}

func drawBufNumber6(buf []byte, x, y uint8, v uint32, pal uint8) {
	if v > 999999 {
		v = 999999
	}
	for i := 0; i < 6; i++ {
		p := pow10[i]
		d := byte('0')
		for v >= p {
			v -= p
			d++
		}
		drawBufChar(buf, x+uint8(i), y, d, pal)
	}
}

func buildBufLetterbox(planeA []byte) {
	cSolid := shared.PackTileCell(shared.TileCutsceneBase, 1, false, false, true)
	cTopEdge := shared.PackTileCell(shared.TileCutsceneBase+2, 1, false, false, true)
	cBotEdge := shared.PackTileCell(shared.TileCutsceneBase+1, 1, false, false, true)
	for x := uint8(0); x < 40; x++ {
		for y := uint8(0); y < 4; y++ {
			setPlaneBufCell(planeA, x, y, cSolid)
		}
		setPlaneBufCell(planeA, x, 4, cTopEdge)
		setPlaneBufCell(planeA, x, 19, cBotEdge)
		for y := uint8(20); y < 28; y++ {
			setPlaneBufCell(planeA, x, y, cSolid)
		}
	}
}

// buildFullPlanes populates s.planeBuf (4,096 B BE Plane B + 4,096 B BE Plane A)
// for one-time menu/cutscene/Stage1-start/Ending/GameOver transitions.
func (s *Sim) buildFullPlanes() {
	for i := 0; i < len(s.planeBuf); i++ {
		s.planeBuf[i] = 0
	}
	planeB := s.planeBuf[:shared.PlaneRebuildPlaneBBytes]
	planeA := s.planeBuf[shared.PlaneRebuildPlaneBBytes:shared.PlaneRebuildTotalBytes]

	s.subSwapKind = bgKindNone
	s.fgSwapEnd = 0
	s.activeFGKind = fgKindNone
	s.earthBound = false

	switch s.state {
	case shared.StateIntro:
		s.buildIntroPlanes(planeB, planeA)
		s.activeBGKind = bgKindNone

	case shared.StateTitle:
		s.fillPlaneBAll(planeB, bgKindSpace)
		for r := uint8(0); r < 3; r++ {
			for c := uint8(0); c < 24; c++ {
				setPlaneBufCell(planeA, 8+c, 2+r,
					shared.PackTileCell(shared.TileLogoBase+uint16(r)*24+uint16(c), 3, false, false, true))
			}
		}
		drawBufStr(planeA, 10, 7, "ORBITAL PLUNGE EDITION", 1)
		s.titleBlinkOn = (s.frame & 32) == 0
		if s.titleBlinkOn {
			drawBufStr(planeA, 14, 14, "PRESS START", 3)
		}
		drawBufStr(planeA, 14, 17, "HIGH SCORES", 1)
		for i := 0; i < shared.MaxHighScores; i++ {
			ry := uint8(19 + i)
			drawBufDigit(planeA, 11, ry, uint8(i+1), 3)
			drawBufChar(planeA, 12, ry, ':', 3)
			for c := 0; c < 3; c++ {
				drawBufChar(planeA, 14+uint8(c), ry, s.highScores[i].Name[c], 1)
			}
			drawBufNumber6(planeA, 19, ry, s.highScores[i].Score, 3)
		}

	case shared.StateAct1:
		kind := bgKindStation
		fg := fgKindStation
		if s.actPhase == 1 {
			kind = bgKindSpace
			fg = fgKindNone
		} else if s.actPhase >= 2 {
			kind = bgKindAsteroids
			fg = fgKindAsteroids
		}
		s.fillPlaneBAll(planeB, kind)
		s.fillPlaneAAll(planeA, fg)

	case shared.StateTrans1To2, shared.StateAct2:
		kind := bgKindSpace
		fg := fgKindNone
		if (s.stageReadyMask & shared.StageReadyAct2) != 0 {
			kind = bgKindEarthOrbit
			if s.state == shared.StateAct2 {
				if s.actPhase == 0 {
					fg = fgKindEarthOrbit
				} else {
					kind = bgKindEarthReentry
					fg = fgKindEarthReentry
				}
			}
		}
		s.fillPlaneBAll(planeB, kind)
		s.fillPlaneAAll(planeA, fg)

	case shared.StateTrans2To3, shared.StateAct3, shared.StateBoss:
		kind := bgKindSpace
		fg := fgKindNone
		if (s.stageReadyMask & shared.StageReadyAct3) != 0 {
			kind = bgKindSingularity
			if s.state != shared.StateTrans2To3 {
				fg = fgKindSingularity
			}
		}
		s.fillPlaneBAll(planeB, kind)
		s.fillPlaneAAll(planeA, fg)

	case shared.StateEnding:
		s.buildEndingPlanes(planeB, planeA)
		s.activeBGKind = bgKindNone

	case shared.StateGameOver:
		s.fillPlaneBAll(planeB, bgKindSpace)
		drawBufStr(planeA, 15, 11, "GAME OVER", 3)
		drawBufStr(planeA, 13, 14, "SCORE:", 1)
		drawBufNumber6(planeA, 20, 14, s.score, 3)
		drawBufStr(planeA, 10, 18, "PRESS START TO RETRY", 1)
	}
}

func (s *Sim) fillPlaneBAll(planeB []byte, kind uint8) {
	var row [64]uint16
	for y := uint8(0); y < 28; y++ {
		s.fillBackdropRow(kind, y, &row)
		writePlaneBufRow(planeB, y, &row)
	}
	s.activeBGKind = kind
}

func (s *Sim) fillPlaneAAll(planeA []byte, kind uint8) {
	var row [64]uint16
	for y := uint8(0); y < 32; y++ {
		fillForegroundRow(kind, y, &row)
		writePlaneBufRow(planeA, y, &row)
	}
	s.activeFGKind = kind
}

func (s *Sim) buildIntroPlanes(planeB, planeA []byte) {
	buildBufLetterbox(planeA)
	for y := uint8(5); y < 19; y++ {
		for x := uint8(0); x < 64; x++ {
			if s.cutBeat == 2 {
				if ((x + y*3) & 3) == 0 {
					setPlaneBufCell(planeB, x, y, bgCell(shared.TileSpaceBGBase+12+uint16((x+y)&3), false, false))
				}
			} else if ((x*7 + y*13) & 15) == 0 {
				setPlaneBufCell(planeB, x, y, bgCell(shared.TileSpaceBGBase+uint16((x+y)&3), false, false))
			}
		}
	}

	switch s.cutBeat {
	case 0:
		for r := uint8(0); r < 4; r++ {
			for c := uint8(0); c < 4; c++ {
				setPlaneBufCell(planeA, 5+c, 10+r,
					shared.PackTileCell(shared.TileCutsceneBase+4+uint16(r)*4+uint16(c), 1, false, false, true))
				setPlaneBufCell(planeA, 31+c, 10+r,
					shared.PackTileCell(shared.TileCutsceneBase+20+uint16(r)*4+uint16(c), 1, false, false, true))
			}
		}
		drawBufStr(planeA, 9, 2, "COLONY COMMAND BRIEFING", 1)
		drawBufStr(planeA, 3, 21, "CMD: STATION REACTOR CRITICAL!", 3)
		drawBufStr(planeA, 3, 23, "ACE: LAUNCHING VANGUARD UNIT 01.", 1)
		drawBufStr(planeA, 11, 26, "PRESS START TO SKIP", 1)

	case 1:
		for rep := uint8(0); rep < 6; rep++ {
			for r := uint8(0); r < 2; r++ {
				for c := uint8(0); c < 6; c++ {
					x := 2 + rep*6 + c
					if x < 40 {
						setPlaneBufCell(planeA, x, 14+r,
							shared.PackTileCell(shared.TileCutsceneBase+36+uint16(r)*6+uint16(c), 1, false, false, true))
					}
				}
			}
		}
		drawBufStr(planeA, 12, 2, "CATAPULT DECK 09", 1)
		drawBufStr(planeA, 3, 21, "THRUSTERS LOCKED. TOZ ONLINE.", 1)
		drawBufStr(planeA, 3, 23, "ALL SYSTEMS GREEN - LAUNCH!", 3)

	case 2:
		drawBufStr(planeA, 10, 2, "EMERGENCY ESCAPE RUN", 3)
		drawBufStr(planeA, 4, 21, "BREACHING STATION PERIMETER", 3)
		drawBufStr(planeA, 4, 23, "HEADING: EARTH ORBITAL RING!", 1)
	}
}

func (s *Sim) buildEndingPlanes(planeB, planeA []byte) {
	buildBufLetterbox(planeA)
	if (s.stageReadyMask & shared.StageReadyAct3) != 0 {
		base := shared.TileVoidBGBase
		for y := uint8(5); y < 19; y++ {
			for x := uint8(0); x < 64; x++ {
				var tile uint16
				switch {
				case y <= 7:
					tile = base + 48
				case y <= 9:
					tile = base + 49
				case y <= 11:
					tile = base + 50
				case y <= 13:
					tile = base + 51
				case y == 14:
					tile = base + 60 + uint16(x&3)
				case y == 15 || y == 16:
					tile = base + 52 + uint16(y-15)*4 + uint16(x&3)
				default:
					tile = base + 51
				}
				setPlaneBufCell(planeB, x, y, bgCell(tile, false, false))
			}
		}
	} else {
		for y := uint8(5); y < 19; y++ {
			for x := uint8(0); x < 64; x++ {
				if y >= 14 {
					setPlaneBufCell(planeB, x, y, bgCell(shared.TileSpaceBGBase+4+uint16((x+y)&3), false, false))
				} else if ((x*5 + y*11) & 15) == 0 {
					setPlaneBufCell(planeB, x, y, bgCell(shared.TileSpaceBGBase+uint16(x&3), false, false))
				}
			}
		}
	}

	drawBufStr(planeA, 10, 2, "MISSION ACCOMPLISHED!", 3)
	drawBufStr(planeA, 3, 21, "SINGULARITY COLLAPSED. EARTH SAFE.", 1)
	drawBufStr(planeA, 3, 23, "FINAL SCORE:", 1)
	drawBufNumber6(planeA, 16, 23, s.score, 3)
	if s.sramSaved {
		drawBufStr(planeA, 24, 23, "BURAM SAVED!", 3)
	}
	drawBufStr(planeA, 10, 26, "PRESS START FOR TITLE", 1)
}

// --- Live Incremental Plane A / Plane B Row Streaming (0..2 MapHLine rows/frame) ---

func (s *Sim) desiredFGKind() uint8 {
	switch s.state {
	case shared.StateAct1:
		switch s.actPhase {
		case 0:
			return fgKindStation
		case 1:
			return fgKindNone
		default:
			return fgKindAsteroids
		}
	case shared.StateTrans1To2:
		return fgKindNone
	case shared.StateAct2:
		if (s.stageReadyMask & shared.StageReadyAct2) == 0 {
			return fgKindNone
		}
		if s.actPhase == 0 {
			return fgKindEarthOrbit
		}
		return fgKindEarthReentry
	case shared.StateTrans2To3:
		if (s.stageReadyMask&shared.StageReadyAct3) != 0 && s.transProgress >= 120 {
			return fgKindSingularity
		}
		return fgKindNone
	case shared.StateAct3, shared.StateBoss:
		if (s.stageReadyMask & shared.StageReadyAct3) != 0 {
			return fgKindSingularity
		}
		return fgKindNone
	default:
		return fgKindNone
	}
}

func (s *Sim) pushLivePlaneRow(out *shared.FramePacket, plane, row, col, count uint8, cells *[64]uint16) {
	if out.PlaneRowCount >= shared.MaxPlaneRowCmds {
		return
	}
	dst := &out.PlaneRows[out.PlaneRowCount]
	dst.Plane = plane
	dst.Row = row
	dst.Col = col
	dst.Count = count
	dst.Cells = *cells
	out.PlaneRowCount++
}

// stepLivePlaneRows drives live Plane B backdrop swaps, Plane A foreground depth swaps,
// Black Hole 4-frame updates, ASIC Earth Plane B row restoration, and Title blink!
func (s *Sim) stepLivePlaneRows(out *shared.FramePacket, stagedThisFrame bool) {
	out.PlaneRowCount = 0

	// Never compete with bulk plane rebuilds or 2 KB tile-stage DMA chunks on the same VBlank.
	if stagedThisFrame || s.planeRebuildPending || s.streamStep < 8 {
		return
	}

	// Title screen "PRESS START" blink on Plane A row 14 (cols 14..24).
	if s.state == shared.StateTitle {
		wantBlink := (s.frame & 32) == 0
		if wantBlink != s.titleBlinkOn {
			s.titleBlinkOn = wantBlink
			var cells [64]uint16
			if wantBlink {
				const txt = "PRESS START"
				for i := 0; i < len(txt); i++ {
					if idx, ok := fontGlyphIndex(txt[i]); ok {
						cells[i] = shared.PackTileCell(shared.TileFontBase+idx, 3, false, false, true)
					}
				}
			}
			s.pushLivePlaneRow(out, shared.PlaneIDPlaneA, 14, 14, 11, &cells)
		}
		return
	}

	if s.state < shared.StateAct1 || s.state > shared.StateBoss {
		return
	}

	// 1. Trigger sub-phase Plane B backdrop upgrades & direct-jump safety checks.
	if s.planeSwapKind == shared.PlaneSwapNone {
		switch s.state {
		case shared.StateAct1:
			if s.actPhase == 2 && s.activeBGKind == bgKindSpace && s.subSwapKind == bgKindNone {
				s.subSwapKind = bgKindAsteroids
				s.subSwapRow = 6
				s.subSwapEnd = 24
			}
		case shared.StateAct2:
			if (s.stageReadyMask & shared.StageReadyAct2) != 0 {
				if s.activeBGKind != bgKindEarthOrbit && s.activeBGKind != bgKindEarthReentry {
					s.startPlaneSwap(shared.PlaneSwapEarth)
				} else if s.actPhase == 1 && s.activeBGKind == bgKindEarthOrbit && s.subSwapKind == bgKindNone {
					s.subSwapKind = bgKindEarthReentry
					s.subSwapRow = 2
					s.subSwapEnd = 11
				}
			}
		case shared.StateAct3, shared.StateBoss:
			if (s.stageReadyMask&shared.StageReadyAct3) != 0 && s.activeBGKind != bgKindSingularity {
				s.startPlaneSwap(shared.PlaneSwapSingularity)
			}
		}
	}

	// 2. Primary Plane B sweep (1..2 rows/frame, ZERO BeginBulkLoad!).
	var rowBuf [64]uint16
	if s.planeSwapKind != shared.PlaneSwapNone {
		switch s.planeSwapKind {
		case shared.PlaneSwapSpace:
			for n := 0; n < 2 && s.planeSwapRow < 28; n++ {
				r := s.planeSwapRow
				s.fillBackdropRow(bgKindSpace, r, &rowBuf)
				s.pushLivePlaneRow(out, shared.PlaneIDPlaneB, r, 0, 64, &rowBuf)
				s.planeSwapRow++
			}
			if s.planeSwapRow >= 28 {
				s.planeSwapKind = shared.PlaneSwapNone
				s.activeBGKind = bgKindSpace
				s.subSwapKind = bgKindNone
			}
			return

		case shared.PlaneSwapEarth:
			if (s.stageReadyMask & shared.StageReadyAct2) == 0 {
				return
			}
			if s.state == shared.StateTrans1To2 && s.earthPackLoaded && s.earthActive && s.transProgress < 140 {
				return
			}
			rowsPerFrame := 1
			if s.state != shared.StateTrans1To2 {
				rowsPerFrame = 2
			}
			for n := 0; n < rowsPerFrame && s.planeSwapRow < 28; n++ {
				r := 27 - s.planeSwapRow
				s.fillBackdropRow(bgKindEarthOrbit, r, &rowBuf)
				s.pushLivePlaneRow(out, shared.PlaneIDPlaneB, r, 0, 64, &rowBuf)
				if s.earthBound && r <= s.earthRow+7 {
					s.earthBound = false
				}
				s.planeSwapRow++
			}
			if s.planeSwapRow >= 28 {
				s.planeSwapKind = shared.PlaneSwapNone
				s.activeBGKind = bgKindEarthOrbit
				s.subSwapKind = bgKindNone
			}
			return

		case shared.PlaneSwapSingularity:
			if (s.stageReadyMask & shared.StageReadyAct3) == 0 {
				return
			}
			if s.state == shared.StateTrans2To3 && s.transProgress < 88 {
				return
			}
			if s.state == shared.StateTrans2To3 && (s.frame&1) != 0 {
				return
			}
			rowsPerFrame := 1
			if s.state != shared.StateTrans2To3 {
				rowsPerFrame = 2
			}
			for n := 0; n < rowsPerFrame && s.planeSwapRow < 28; n++ {
				r := s.planeSwapRow
				s.fillBackdropRow(bgKindSingularity, r, &rowBuf)
				s.pushLivePlaneRow(out, shared.PlaneIDPlaneB, r, 0, 64, &rowBuf)
				s.planeSwapRow++
			}
			if s.planeSwapRow >= 28 {
				s.planeSwapKind = shared.PlaneSwapNone
				s.activeBGKind = bgKindSingularity
				s.subSwapKind = bgKindNone
				s.bhTileDirty = false
			}
			return
		}
	}

	// 3. Secondary Plane B sub-swaps (1 row/frame: Stage 1C Belt, Stage 2B Re-Entry, Earth restore).
	if s.subSwapKind != bgKindNone {
		r := s.subSwapRow
		if r < s.subSwapEnd && r < 28 {
			s.fillBackdropRow(s.subSwapKind, r, &rowBuf)
			s.pushLivePlaneRow(out, shared.PlaneIDPlaneB, r, 0, 64, &rowBuf)
			s.subSwapRow++
		}
		if s.subSwapRow >= s.subSwapEnd || s.subSwapRow >= 28 {
			s.activeBGKind = s.subSwapKind
			s.subSwapKind = bgKindNone
		}
		return
	}

	// 4. Plane A foreground depth swaps (up to 2 rows/frame across rows 0..31).
	wantFG := s.desiredFGKind()
	if (s.fgSwapEnd == 0 && s.activeFGKind != wantFG) ||
		(s.fgSwapEnd > 0 && s.fgSwapKind != wantFG) {
		s.fgSwapKind = wantFG
		s.fgSwapRow = 0
		s.fgSwapEnd = 32
	}
	if s.fgSwapEnd > 0 {
		for n := 0; n < 2 && s.fgSwapRow < s.fgSwapEnd; n++ {
			r := s.fgSwapRow
			fillForegroundRow(s.fgSwapKind, r, &rowBuf)
			s.pushLivePlaneRow(out, shared.PlaneIDPlaneA, r, 0, 64, &rowBuf)
			s.fgSwapRow++
		}
		if s.fgSwapRow >= s.fgSwapEnd {
			s.activeFGKind = s.fgSwapKind
			s.fgSwapEnd = 0
		}
	}

	// 5. Trigger atomic 8x8 Black Hole update on Main-68K once Singularity Plane B is swept past row 17.
	if s.bhTileDirty && (s.stageReadyMask&shared.StageReadyAct3) != 0 &&
		(s.state == shared.StateAct3 || s.state == shared.StateBoss) {
		if s.planeSwapKind != shared.PlaneSwapSingularity || s.planeSwapRow >= 17 {
			s.bhTileDirty = false
			s.bhDrawRev++
		}
	}
}

// --- Precomputed Coherent Parallax Bands & DualScroll (saves ~3 KB on Main-68K!) ---

func pushBand(out *shared.FramePacket, startRow, endRow uint8, scroll int16) {
	if out.ParallaxCount >= shared.MaxParallaxBands || endRow <= startRow {
		return
	}
	out.Parallax[out.ParallaxCount] = shared.ParallaxBandDesc{
		StartRow: startRow,
		EndRow:   endRow,
		Scroll:   scroll,
	}
	out.ParallaxCount++
}

func (s *Sim) buildParallax(out *shared.FramePacket) {
	out.ParallaxCount = 0

	var shakeX, shakeY int16
	if s.shakeTimer > 0 {
		if (s.frame & 1) == 0 {
			shakeX = 2
			shakeY = -1
		} else {
			shakeX = -2
			shakeY = 1
		}
	}

	switch s.state {
	case shared.StateIntro, shared.StateEnding:
		out.PlaneAX, out.PlaneAY, out.PlaneBY = 0, 0, 0
		pushBand(out, 0, 5, 0)
		if s.state == shared.StateEnding {
			pushBand(out, 5, 14, s.scrollFar)
			pushBand(out, 14, 15, s.scrollFar>>1)
			pushBand(out, 15, 19, s.scrollMid)
		} else {
			pushBand(out, 5, 19, s.scrollMid)
		}
		pushBand(out, 19, 28, 0)

	case shared.StateTitle:
		out.PlaneAX, out.PlaneAY, out.PlaneBY = 0, 0, 0
		pushBand(out, 0, 10, s.scrollFar)
		pushBand(out, 10, 22, s.scrollMid)
		pushBand(out, 22, 28, s.scrollFar*3)

	case shared.StateAct1:
		planeAX := int16(0)
		if s.actPhase == 0 || s.actPhase >= 2 {
			planeAX = s.scrollFGX + shakeX
		}
		out.PlaneAX, out.PlaneAY, out.PlaneBY = planeAX, shakeY, shakeY

		if s.actPhase == 0 && s.activeBGKind == bgKindStation {
			pushBand(out, 0, 2, 0)
			pushBand(out, 2, 6, s.scrollNear+shakeX)
			pushBand(out, 6, 10, s.scrollMid+shakeX)
			pushBand(out, 10, 18, s.scrollFar+shakeX)
			pushBand(out, 18, 23, s.scrollMid+shakeX)
			pushBand(out, 23, 28, s.scrollNear+shakeX)
		} else if s.earthBound {
			eStart := s.earthRow
			eEnd := eStart + 8
			if eStart > 8 {
				pushBand(out, 0, 8, s.scrollFar+shakeX)
				pushBand(out, 8, eStart, s.scrollMid+shakeX)
			} else {
				pushBand(out, 0, eStart, s.scrollFar+shakeX)
			}
			pushBand(out, eStart, eEnd, shakeX)
			if eEnd < 25 {
				pushBand(out, eEnd, 25, s.scrollMid+shakeX)
			}
			pushBand(out, 25, 28, s.scrollNear+shakeX)
		} else {
			pushBand(out, 0, 8, s.scrollFar+shakeX)
			pushBand(out, 8, 17, s.scrollMid+shakeX)
			pushBand(out, 17, 25, s.scrollNear+shakeX)
			pushBand(out, 25, 28, (s.scrollNear+s.scrollMid)+shakeX)
		}

	case shared.StateTrans1To2:
		out.PlaneAX, out.PlaneAY, out.PlaneBY = 0, shakeY, shakeY
		if s.earthBound {
			eStart := s.earthRow
			eEnd := eStart + 8
			if eStart > 8 {
				pushBand(out, 0, 8, s.scrollFar+shakeX)
				pushBand(out, 8, eStart, s.scrollMid+shakeX)
			} else {
				pushBand(out, 0, eStart, s.scrollFar+shakeX)
			}
			pushBand(out, eStart, eEnd, shakeX)
			if eEnd < 24 {
				pushBand(out, eEnd, 24, s.scrollNear+shakeX)
			}
			pushBand(out, 24, 28, s.scrollNear+(s.scrollFar>>1)+shakeX)
		} else {
			pushBand(out, 0, 11, s.scrollFar+shakeX)
			pushBand(out, 11, 13, shakeX)
			pushBand(out, 13, 18, s.scrollMid+shakeX)
			pushBand(out, 18, 20, s.scrollMid+(s.scrollFar>>1)+shakeX)
			pushBand(out, 20, 24, s.scrollNear+shakeX)
			pushBand(out, 24, 28, s.scrollNear+(s.scrollFar>>1)+shakeX)
		}

	case shared.StateAct2:
		fgX := s.scrollFGX
		fgY := s.scrollFGY
		if (fgX < 0 && fgY < 0) || (fgX > 0 && fgY > 0) {
			fgY = -fgY
		}
		out.PlaneAX, out.PlaneAY, out.PlaneBY = fgX+shakeX, fgY+shakeY, shakeY

		if s.actPhase == 0 || s.reentryHeat < 16 {
			pushBand(out, 0, 11, s.scrollFar+shakeX)
			pushBand(out, 11, 13, shakeX)
			pushBand(out, 13, 18, s.scrollMid+shakeX)
			pushBand(out, 18, 20, s.scrollMid+(s.scrollFar>>1)+shakeX)
			pushBand(out, 20, 24, s.scrollNear+shakeX)
			pushBand(out, 24, 26, s.scrollNear+(s.scrollFar>>1)+shakeX)
			pushBand(out, 26, 28, s.scrollNear+s.scrollFar+shakeX)
		} else {
			wobSky := int16(sin16[uint8(s.scrollDiagY>>3)&15] >> 3)
			wobHoriz := int16(sin16[uint8(s.scrollDiagY>>4)&15] >> 3)
			pushBand(out, 0, 5, s.scrollNear+wobSky+shakeX)
			pushBand(out, 5, 7, s.scrollNear+(s.scrollMid>>1)+shakeX)
			pushBand(out, 7, 11, s.scrollNear+s.scrollMid-wobSky+shakeX)
			pushBand(out, 11, 13, wobHoriz+shakeX)
			pushBand(out, 13, 18, s.scrollMid+shakeX)
			pushBand(out, 18, 20, s.scrollMid+(s.scrollFar>>1)+wobHoriz+shakeX)
			pushBand(out, 20, 24, s.scrollNear+shakeX)
			pushBand(out, 24, 28, s.scrollNear+(s.scrollMid>>1)+shakeX)
		}

	case shared.StateTrans2To3:
		fgX := int16(0)
		if s.activeFGKind == fgKindSingularity {
			fgX = s.scrollFGX + shakeX
		}
		out.PlaneAX, out.PlaneAY, out.PlaneBY = fgX, shakeY, shakeY
		sway := int16(sin16[(s.frame>>3)&15] >> 2)
		pushBand(out, 0, 7, s.scrollMid+shakeX)
		pushBand(out, 7, 19, sway+shakeX)
		pushBand(out, 19, 28, s.scrollNear+shakeX)

	case shared.StateAct3, shared.StateBoss:
		out.PlaneAX, out.PlaneAY, out.PlaneBY = s.scrollFGX+shakeX, shakeY, shakeY
		shift := uint32(3)
		if s.gravityPulse >= 160 {
			shift = 2
		}
		sway := int16(sin16[(s.frame>>shift)&15] >> 2)
		pushBand(out, 0, 7, s.scrollMid+shakeX)
		pushBand(out, 7, 19, sway+shakeX)
		pushBand(out, 19, 28, s.scrollNear+shakeX)

	default:
		out.PlaneAX, out.PlaneAY, out.PlaneBY = 0, 0, 0
		pushBand(out, 0, 28, s.scrollFar)
	}
}

// --- Plane A Foreground Depth Row Generators (Pal 0, High VDP Priority) ---

func fgCell(tile uint16, hFlip, vFlip bool) uint16 {
	return shared.PackTileCell(tile, 0, hFlip, vFlip, true)
}

func fillForegroundRow(kind uint8, y uint8, buf *[64]uint16) {
	for x := uint8(0); x < 64; x++ {
		buf[x] = 0
	}
	switch kind {
	case fgKindStation:
		fillStationFGRow(y, buf)
	case fgKindAsteroids:
		fillAsteroidFGRow(y, buf)
	case fgKindEarthOrbit:
		fillEarthFGRow(y, buf, false)
	case fgKindEarthReentry:
		fillEarthFGRow(y, buf, true)
	case fgKindSingularity:
		fillSingularityFGRow(y, buf)
	}
}

func fillStationFGRow(y uint8, buf *[64]uint16) {
	if y < 2 || y >= 28 {
		return
	}
	base := shared.TileStage1FGBase
	for x := uint8(0); x < 64; x++ {
		sub := x & 31
		var tile uint16
		var hf, vf bool
		switch {
		case y == 2:
			tile = base + uint16(x&1)
		case y == 27:
			tile = base + 2 + uint16(x&1)
		case sub == 14:
			tile = base + 4
		case sub == 15:
			tile = base + 5
		case y == 3:
			switch sub {
			case 13:
				tile = base + 6
				hf = true
			case 16:
				tile = base + 6
			case 4, 23:
				tile = base + 8
			case 8, 27:
				tile = base + 11
			case 11, 12, 17, 18:
				tile = base + 13
			}
		case y == 4 && (sub == 4 || sub == 23):
			tile = base + 9
		case y == 5 && (sub == 4 || sub == 23):
			tile = base + 10
		case y == 26:
			switch sub {
			case 13:
				tile = base + 6
				hf = true
				vf = true
			case 16:
				tile = base + 6
				vf = true
			case 9, 25:
				tile = base + 12
			}
		}
		buf[x] = fgCell(tile, hf, vf)
	}
}

func fillAsteroidFGRow(y uint8, buf *[64]uint16) {
	if y < 2 || y >= 28 {
		return
	}
	base := shared.TileStage1FGBase
	for x := uint8(0); x < 64; x++ {
		var tile uint16
		var hf, vf bool
		switch {
		case (y == 3 || y == 4) && ((x >= 8 && x <= 9) || (x >= 40 && x <= 41)):
			tile = base + 16 + uint16(y-3)*2 + uint16(x&1)
		case (y == 5 || y == 6) && ((x >= 26 && x <= 27) || (x >= 56 && x <= 57)):
			tile = base + 20 + uint16(y-5)*2 + uint16(x&1)
		case (y == 22 || y == 23) && ((x >= 16 && x <= 17) || (x >= 48 && x <= 49)):
			tile = base + 20 + uint16(y-22)*2 + uint16(x&1)
		case (y == 25 || y == 26) && ((x >= 4 && x <= 5) || (x >= 34 && x <= 35)):
			tile = base + 16 + uint16(y-25)*2 + uint16(x&1)
		default:
			if ((x*13 + y*29) & 31) == 0 {
				tile = base + 24 + uint16((x+y)&3)
				hf = ((x + y) & 4) != 0
				vf = ((x*3 + y) & 8) != 0
			}
		}
		buf[x] = fgCell(tile, hf, vf)
	}
}

func fillEarthFGRow(y uint8, buf *[64]uint16, reentry bool) {
	base := shared.TileAct2FGBase
	for x := uint8(0); x < 64; x++ {
		diag32 := (x - y) & 31
		var tile uint16

		if reentry {
			if (diag32 & 15) < 2 {
				tile = base + uint16(y&1)*2 + uint16(x&1)
			} else if diag32 >= 6 && diag32 <= 7 && ((x+y)&15) < 6 {
				tile = base + 4 + uint16(y&1)*2 + uint16(x&1)
			}
		} else {
			if diag32 < 2 && ((x+y)&15) < 8 {
				tile = base + 4 + uint16(y&1)*2 + uint16(x&1)
			}
		}

		ly := y & 15
		lx := x & 31
		if ly >= 2 && ly <= 3 && lx >= 12 && lx <= 15 {
			tile = base + 8 + uint16(ly-2)*4 + uint16(lx-12)
		} else if reentry && ly >= 10 && ly <= 11 && lx >= 26 && lx <= 29 {
			tile = base + 8 + uint16(ly-10)*4 + uint16(lx-26)
		}

		if reentry {
			if ly >= 6 && ly <= 7 && lx >= 4 && lx <= 5 {
				tile = base + 16 + uint16(ly-6)*2 + uint16(lx-4)
			} else if ly >= 13 && ly <= 14 && lx >= 20 && lx <= 21 {
				tile = base + 20 + uint16(ly-13)*2 + uint16(lx-20)
			}
		}

		buf[x] = fgCell(tile, false, false)
	}
}

func fillSingularityFGRow(y uint8, buf *[64]uint16) {
	if y < 2 || y >= 28 {
		return
	}
	base := shared.TileAct3FGBase
	for x := uint8(0); x < 64; x++ {
		var tile uint16
		switch {
		case (y == 3 || y == 4) && ((x >= 10 && x <= 11) || (x >= 42 && x <= 43)):
			tile = base + 4 + uint16(y-3)*2 + uint16(x&1)
		case (y == 24 || y == 25) && ((x >= 20 && x <= 21) || (x >= 52 && x <= 53)):
			tile = base + 8 + uint16(y-24)*2 + uint16(x&1)
		case (y == 6 || y == 7) && ((x >= 28 && x <= 31) || (x >= 60 && x <= 63)):
			tile = base + uint16(y&1)*2 + uint16(x&1)
		case (y == 21 || y == 22) && ((x >= 4 && x <= 7) || (x >= 36 && x <= 39)):
			tile = base + uint16(y&1)*2 + uint16(x&1)
		default:
			if ((x*11 + y*23) & 31) == 0 {
				tile = base + 12 + uint16((x+y)&3)
			}
		}
		buf[x] = fgCell(tile, false, false)
	}
}

// --- Unified Row-by-Row Plane B Backdrop Generators (Pal 0, Low VDP Priority) ---

func bgCell(tile uint16, hFlip, vFlip bool) uint16 {
	return shared.PackTileCell(tile, 0, hFlip, vFlip, false)
}

func (s *Sim) fillBackdropRow(kind uint8, y uint8, buf *[64]uint16) {
	for x := uint8(0); x < 64; x++ {
		buf[x] = 0
	}
	switch kind {
	case bgKindStation:
		fillStationRow(y, buf)
	case bgKindSpace:
		fillSpaceRow(y, buf, false)
	case bgKindAsteroids:
		fillSpaceRow(y, buf, true)
	case bgKindEarthOrbit:
		fillEarthRow(y, buf, false)
	case bgKindEarthReentry:
		fillEarthRow(y, buf, true)
	case bgKindSingularity:
		s.fillSingularityRow(y, buf)
	}
}

func fillStationRow(y uint8, buf *[64]uint16) {
	base := shared.TileStationBGBase
	for x := uint8(0); x < 64; x++ {
		var tile uint16
		var hf, vf bool
		switch {
		case y < 2:
			tile = 0
		case y == 2:
			if (x & 3) == 1 {
				tile = base + 29
			} else {
				tile = base + 28
			}
		case y == 3:
			if (x & 7) == 4 {
				tile = base + 17
			} else {
				tile = base + 8 + uint16(x&1)
			}
		case y == 4:
			if (x & 7) == 0 {
				tile = base + 7
			} else {
				tile = base + 4
			}
		case y == 5:
			switch x & 7 {
			case 0:
				tile = base + 5
			case 3:
				tile = base + 16
			case 5:
				tile = base + 12
			case 6:
				tile = base + 3
			default:
				tile = base + uint16(x&3)
			}
		case y == 6 || y == 7:
			sub := x & 15
			if sub >= 2 && sub <= 5 {
				tile = base + 20 + uint16(y-6)*4 + uint16(sub-2)
			} else {
				switch sub {
				case 0, 8:
					tile = base + 5
				case 1, 6, 9, 14:
					tile = base + 6
				case 10, 11:
					if y == 6 {
						tile = base + 18
					} else {
						tile = base + 15
					}
				case 12:
					tile = base + 16
				case 13:
					tile = base + 19
				default:
					tile = base + uint16((x+y)&3)
				}
			}
		case y == 8:
			switch x & 7 {
			case 0:
				tile = base + 11
			case 4:
				tile = base + 17
			default:
				tile = base + 13
			}
		case y == 9:
			if (x & 7) == 0 {
				tile = base + 7
			} else if (x & 3) == 2 {
				tile = base + 6
			} else {
				tile = base + 4
			}
		case y >= 10 && y <= 17:
			sub := x & 15
			if sub == 0 {
				if y == 13 || y == 14 {
					tile = base + 14
				} else {
					tile = base + 5
				}
			} else if sub == 8 && (y == 10 || y == 17) {
				tile = base + 6
			} else if sub == 1 && (y == 11 || y == 16) {
				tile = base + 19
			} else if ((x*11 + y*17) & 15) == 0 {
				tile = shared.TileSpaceBGBase + uint16((x+y)&3)
			}
		case y == 18:
			if (x & 7) == 0 {
				tile = base + 7
			} else if (x & 3) == 1 {
				tile = base + 6
			} else {
				tile = base + 4
			}
		case y == 19:
			switch x & 7 {
			case 0:
				tile = base + 11
			case 3:
				tile = base + 17
			default:
				tile = base + 13
			}
		case y == 20 || y == 21:
			sub := (x + 8) & 15
			if sub >= 2 && sub <= 5 {
				tile = base + 20 + uint16(y-20)*4 + uint16(sub-2)
			} else {
				switch sub {
				case 0, 8:
					tile = base + 5
				case 1, 6, 9, 14:
					tile = base + 6
				case 11:
					tile = base + 16
				case 12:
					tile = base + 12
				default:
					tile = base + uint16((x+y)&3)
				}
			}
		case y == 22:
			if (x & 7) == 0 {
				tile = base + 5
			} else if (x & 7) == 4 {
				tile = base + 12
			} else {
				tile = base + uint16((x+1)&3)
			}
		case y == 23:
			if (x & 7) == 0 {
				tile = base + 7
			} else {
				tile = base + 4
			}
		case y == 24:
			if (x & 7) == 2 {
				tile = base + 17
			} else {
				tile = base + 8 + uint16(x&1)
			}
		default:
			if y == 25 {
				if (x & 3) == 0 {
					tile = base + 31
				} else {
					tile = base + 30
				}
			} else {
				if (x & 3) == 2 {
					tile = base + 15
				} else {
					tile = base + uint16((x+y)&3)
				}
			}
		}
		buf[x] = bgCell(tile, hf, vf)
	}
}

func fillSpaceRow(y uint8, buf *[64]uint16, asteroidBelt bool) {
	base := shared.TileSpaceBGBase
	for x := uint8(0); x < 64; x++ {
		var tile uint16
		var hf, vf bool
		switch {
		case (y == 4 || y == 5) && ((x >= 26 && x <= 29) || (x >= 58 && x <= 61)):
			c := (x - 26) & 3
			if x >= 58 {
				c = x - 58
			}
			tile = base + 24 + uint16(y-4)*4 + uint16(c)
		case y == 10 || y == 11:
			tile = base + 4 + uint16(y-10)*4 + uint16(x&3)
		case asteroidBelt && ((y >= 6 && y <= 9) || (y >= 15 && y <= 23)):
			h := (x*7 + y*13) & 15
			if h < 4 {
				tile = base + 16 + uint16(h)
				hf = ((x + y) & 2) != 0
				vf = ((x*3 + y) & 4) != 0
			} else if ((x*11 + y*17) & 15) == 0 {
				tile = base + uint16((x+y)&3)
			}
		case y == 26 || y == 27:
			if y == 26 && (x&3) < 3 {
				tile = base + 20 + uint16(x&3)
			} else if y == 27 {
				tile = base + 20 + uint16((x+1)&3)
			}
		default:
			if ((x*11 + y*17) & 15) == 0 {
				tile = base + uint16((x+y)&3)
			}
		}
		buf[x] = bgCell(tile, hf, vf)
	}
}

func fillEarthRow(y uint8, buf *[64]uint16, reentrySky bool) {
	base := shared.TileAct2BGBase

	if y <= 10 {
		for x := uint8(0); x < 64; x++ {
			var tile uint16
			if reentrySky {
				switch {
				case y < 2:
					if ((x*7 + y*11) & 15) == 0 {
						tile = base + uint16((x+y)&3)
					}
				case (y == 3 || y == 4) && ((x >= 10 && x <= 11) || (x >= 30 && x <= 31) || (x >= 50 && x <= 51)):
					patch := uint16(0)
					localX := uint16(0)
					if x >= 50 {
						patch = 2
						localX = uint16(x - 50)
					} else if x >= 30 {
						patch = 1
						localX = uint16(x - 30)
					} else {
						localX = uint16(x - 10)
					}
					tile = base + 116 + patch*4 + uint16(y-3)*2 + localX
				case y <= 4:
					if ((x - y) & 3) == 0 {
						tile = base + 12 + uint16((x+y)&3)
					} else if ((x*9 + y*5) & 15) == 0 {
						tile = base + uint16(x&3)
					}
				case y == 5 || y == 6:
					tile = base + 16 + uint16(y-5)*4 + uint16(x&3)
				default:
					if ((x - y) & 7) < 3 {
						tile = base + 8 + uint16(y&1)*2 + uint16(x&1)
					} else if y == 10 && ((x + y) & 1) == 0 {
						tile = base + 4
					}
				}
			} else {
				if ((x*11 + y*17) & 15) == 0 {
					tile = base + uint16((x+y)&3)
				}
			}
			buf[x] = bgCell(tile, false, false)
		}
		return
	}

	if y == 11 || y == 12 {
		rowOff := uint16(24)
		if y == 12 {
			rowOff = 44
		}
		for x := uint8(0); x < 64; x++ {
			switch {
			case x < 20:
				buf[x] = bgCell(base+rowOff+uint16(x), false, false)
			case x < 40:
				buf[x] = bgCell(base+rowOff+uint16(39-x), true, false)
			default:
				buf[x] = bgCell(base+rowOff, false, false)
			}
		}
		return
	}

	for x := uint8(0); x < 64; x++ {
		buf[x] = bgCell(base+64+uint16((x+y)&3), false, false)
	}

	switch {
	case y >= 14 && y <= 17:
		r := y - 14
		stampEarthBlock(buf, base+68, 8, r, 4, false)
		stampEarthBlock(buf, base+68, 8, r, 26, true)
		stampEarthBlock(buf, base+68, 8, r, 48, false)
		if y == 15 || y == 16 {
			cr := y - 15
			stampEarthBlock(buf, base+100, 8, cr, 14, false)
			stampEarthBlock(buf, base+100, 8, cr, 36, true)
			stampEarthBlock(buf, base+100, 8, cr, 56, false)
		}

	case y == 18 || y == 19:
		cr := y - 18
		stampEarthBlock(buf, base+100, 8, cr, 2, false)
		stampEarthBlock(buf, base+100, 8, cr, 22, true)
		stampEarthBlock(buf, base+100, 8, cr, 42, false)

	case y >= 20 && y <= 23:
		r := y - 20
		stampEarthBlock(buf, base+68, 8, r, 12, true)
		stampEarthBlock(buf, base+68, 8, r, 34, false)
		stampEarthBlock(buf, base+68, 8, r, 54, true)
		if y == 21 || y == 22 {
			cr := y - 21
			stampEarthBlock(buf, base+100, 8, cr, 0, false)
			stampEarthBlock(buf, base+100, 8, cr, 22, false)
			stampEarthBlock(buf, base+100, 8, cr, 44, true)
		}

	case y == 24 || y == 25:
		cr := y - 24
		stampEarthBlock(buf, base+100, 8, cr, 8, true)
		stampEarthBlock(buf, base+100, 8, cr, 30, false)
		stampEarthBlock(buf, base+100, 8, cr, 50, true)

	case y == 26 || y == 27:
		r := y - 26
		stampEarthBlock(buf, base+68, 8, r, 2, false)
		stampEarthBlock(buf, base+68, 8, r, 24, true)
		stampEarthBlock(buf, base+68, 8, r, 46, false)
	}
}

func stampEarthBlock(buf *[64]uint16, blockBase uint16, w uint8, rowInBlock uint8, startCol uint8, hFlip bool) {
	rowStart := blockBase + uint16(rowInBlock)*uint16(w)
	for c := uint8(0); c < w; c++ {
		dstCol := (startCol + c) & 63
		srcCol := c
		if hFlip {
			srcCol = w - 1 - c
		}
		buf[dstCol] = bgCell(rowStart+uint16(srcCol), hFlip, false)
	}
}

func (s *Sim) fillSingularityRow(y uint8, buf *[64]uint16) {
	base := shared.TileVoidBGBase
	bhBase := shared.TileBHBase + uint16(s.bhAnimFrame)*64

	for x := uint8(0); x < 64; x++ {
		if y >= 7 && y <= 18 && x >= 24 && x <= 35 {
			r := y - 7
			c := x - 24
			if r >= 2 && r <= 9 && c >= 2 && c <= 9 {
				buf[x] = bgCell(bhBase+uint16(r-2)*8+uint16(c-2), false, false)
			} else {
				qc := c
				hf := false
				if c >= 6 {
					qc = 11 - c
					hf = true
				}
				qr := r
				vf := false
				if r >= 6 {
					qr = 11 - r
					vf = true
				}
				var tile uint16
				if qr < 2 {
					tile = base + 24 + uint16(qr)*6 + uint16(qc)
				} else {
					tile = base + 36 + uint16(qr-2)*2 + uint16(qc)
				}
				buf[x] = bgCell(tile, hf, vf)
			}
			continue
		}

		if (y == 12 || y == 13) && ((x >= 16 && x <= 23) || (x >= 36 && x <= 41)) {
			buf[x] = bgCell(base+44+uint16((x+y)&3), false, y == 13)
			continue
		}

		var tile uint16
		switch {
		case y == 3 || y == 4:
			tile = base + 8 + uint16(y-3)*4 + uint16(x&3)
		case y == 21 || y == 22:
			tile = base + 8 + uint16(y-21)*4 + uint16((x+2)&3)
		case ((x*9 + y*13) & 7) == 0:
			tile = base + uint16((x+y)&7)
		case ((x*5 + y*7) & 15) == 0:
			tile = base + 16 + uint16(x&7)
		}
		buf[x] = bgCell(tile, false, false)
	}
}
