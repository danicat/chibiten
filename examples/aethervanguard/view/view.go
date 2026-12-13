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

// Package view implements Aether Vanguard's ultra-thin Main-68K WRAM
// presentation engine on Chibiten's Native Dual-CPU 1M/1M Sega CD runtime.
// It contains zero game simulation, collision math, or disc/PCM logic —
// reading *shared.FramePacket directly from Word RAM ($200000+) to drive the
// Mega Drive VDP and Z80 CSB sound coprocessor at a locked 60 FPS.
package view

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio/csb"
	"github.com/danicat/chibiten/examples/aethervanguard/shared"
	"github.com/danicat/chibiten/segacd"
)

// View implements segacd.MainApp[shared.FramePacket] with minimal WRAM state.
type View struct {
	// Revision caches to skip unchanged work on hot 60 FPS frames.
	prevStageRev   uint16
	prevPalRev     uint16
	prevEarthRev   uint16
	prevBHDrawRev  uint16
	prevCSBBankRev uint16
	prevSongRev    uint16
	prevStopBGMRev uint16
	prevFrame      uint32

	csbStarted    bool
	prevPaused    bool
	prevBossPulse uint8
	hudRows       uint8

	// Approaching Planet Earth 8x8 column-major Plane B binding state.
	earthBound bool
	earthCol   uint8
	earthRow   uint8

	// Per-widget dirty caches for the hardware Window Plane HUD (40x2).
	hudWinReady    bool
	hudForceAll    bool
	hudScore       uint32
	hudWeapon      uint8
	hudMask        uint8
	hudLevels      [5]uint8
	hudChargeTier  uint8
	hudChargeStep  uint8
	hudChargeFlash bool
	hudShield      uint8
	hudBombFlags   uint8
	hudRegenSec    uint8
	hudLives       uint8
	hudSpeed       uint8
	hudStageBadge  uint8
	hudBossVis     bool
	hudBossPips    uint8
	hudAlert       uint8
	hudPanel4Wpn   uint8
	hudPanel4Lv    uint8

	// Diagnostic counters for headless verification (zero hot-path cost).
	hudWritesLast uint16
	hudMapOps     uint8
	palLoadsLast  uint8

	// Reusable scratch buffers (zero heap allocations).
	bands  chibiten.ParallaxBands
	rowBuf [40]uint16
}

// EarthBound reports whether the 8x8 ASIC Planet Earth tile window is currently bound on Plane B.
func (v *View) EarthBound() bool { return v.earthBound }

// HUDWritesLastFrame returns the number of Window HUD tiles staged on the most recent Draw call.
func (v *View) HUDWritesLastFrame() uint16 { return v.hudWritesLast }

// PalLoadsLastFrame returns how many Palette 0 CRAM updates ran on the most recent Draw call (0 or 1).
func (v *View) PalLoadsLastFrame() uint8 { return v.palLoadsLast }

// Init initializes VDP palettes, backdrop, Window Plane, and starts the Z80 CSB sound driver
// directly from Sub-68K's mirrored Word RAM .CSB bank (zero boot bank copy in Main WRAM).
func (v *View) Init(ctx *segacd.MainContext) error {
	*v = View{
		prevBossPulse: 0xFF,
		hudStageBadge: 0xFF,
	}
	scr := ctx.Screen
	for p := uint8(0); p < 4; p++ {
		scr.LoadPaletteRGB333(p, &shared.InitPalettes[p])
	}
	scr.SetBackdrop(0, 0)
	scr.SetHUDWindow(0)
	if bank := ctx.MirroredCSB(); len(bank) > 0 {
		csb.Start(bank)
		v.csbStarted = true
	}
	return nil
}

// Draw renders one 60 FPS hardware frame from *shared.FramePacket residing in Word RAM ($200000+).
func (v *View) Draw(ctx *segacd.MainContext, frame *shared.FramePacket) {
	v.hudWritesLast = 0
	v.hudMapOps = 0
	v.palLoadsLast = 0
	if frame.Frame == 0 {
		// Pipelined 1M/1M Frame 0 reads the zeroed priming bank before the first swap.
		return
	}

	scr := ctx.Screen
	newFrame := frame.Frame != v.prevFrame
	v.prevFrame = frame.Frame

	// 1. Hardware VDP Window Plane HUD height: top 2 rows locked in gameplay, hidden on menus/cutscenes.
	wantHUD := uint8(0)
	if frame.State >= shared.StateAct1 && frame.State <= shared.StateBoss {
		wantHUD = 2
	}
	if wantHUD != v.hudRows {
		v.hudRows = wantHUD
		scr.SetHUDWindow(wantHUD)
	}

	// 2. Tile-stage streaming (boot bulk load, full Plane A/B DMA rebuild, or <= 2 KB live VBlank DMA chunk).
	dmaBusy := v.stepTileStage(ctx, scr, frame)
	bulkFrame := dmaBusy && (frame.StageBulk || frame.StageKind == shared.StageKindPlaneRebuild)

	// 3. Live row-by-row Plane A/B updates from Sub-68K (<= 2 MapHLine ops/frame; never drop live rows!).
	mapOps := uint8(0)
	earthCovered := false
	if !bulkFrame && newFrame {
		mapOps, earthCovered = v.applyPlaneRows(scr, frame)
	}

	// 4. Per-widget dirty-tracked Window Plane HUD (score tick = 6 contiguous tiles instead of 96!).
	if !bulkFrame || frame.StageKind != shared.StageKindPlaneRebuild {
		v.updateHUD(scr, frame)
		mapOps += v.hudMapOps
	}

	// 5. ASIC Planet Earth 64x64 DMA + 8x8 binding and 8x8 Black Hole animation (respecting mapOpQueue cap 16).
	if !dmaBusy {
		if v.stepEarthASIC(ctx, scr, frame, mapOps, earthCovered) {
			dmaBusy = true
		}
	}
	if !dmaBusy && mapOps <= 8 {
		v.stepBlackHolePlane(scr, frame)
	}

	// 6. Cached Palette 0 upload (zero CRAM math when PalRev is unchanged!) + Boss core pulse.
	if frame.PalRev != v.prevPalRev {
		v.prevPalRev = frame.PalRev
		scr.LoadPaletteRGB333(0, &frame.Pal0)
		v.palLoadsLast = 1
	}
	v.updateBossCorePulse(scr, frame)

	// 7. Coherent Plane B parallax bands & dual-axis Plane A scroll precomputed by Sub-68K.
	v.applyParallax(scr, frame)

	// 8. Ultra-fast hardware sprite loop (O(1) ClearSprites + AddSpriteRaw + O(1) dense buildSATLinks).
	scr.ClearSprites()
	n := frame.SpriteCount
	if n > shared.MaxSprites {
		n = shared.MaxSprites
	}
	for i := uint8(0); i < n; i++ {
		sp := &frame.Sprites[i]
		scr.AddSpriteRaw(sp.X, sp.Y, sp.SizeBits, sp.Attr)
	}

	// 9. Z80 .CSB music bank swap, BGM control, pause/resume, and atomic SFX forwarding.
	v.stepCSBAudio(ctx, frame, newFrame)
}

func (v *View) stepTileStage(ctx *segacd.MainContext, scr *chibiten.Screen, frame *shared.FramePacket) bool {
	if frame.StageRev == v.prevStageRev {
		return false
	}
	v.prevStageRev = frame.StageRev
	data := ctx.TileStage()

	if frame.StageKind == shared.StageKindPlaneRebuild {
		scr.BeginBulkLoad()
		if len(data) >= shared.PlaneRebuildTotalBytes {
			scr.LoadPlaneDMA(chibiten.PlaneB, data[:shared.PlaneRebuildPlaneBBytes])
			scr.LoadPlaneDMA(chibiten.PlaneA, data[shared.PlaneRebuildPlaneBBytes:shared.PlaneRebuildTotalBytes])
		}
		scr.SetDualScroll(0, 0, 0, 0)
		v.earthBound = false
		v.hudWinReady = false
		v.hudForceAll = true
		v.prevBHDrawRev = frame.BHDrawRev
		if frame.State >= shared.StateAct1 && frame.State <= shared.StateBoss {
			v.initHUDWindowFrame(scr)
			v.updateHUD(scr, frame)
		} else {
			v.clearHUDWindow(scr)
		}
		scr.EndBulkLoad()
		return true
	}

	if frame.StageVRAMTile == 0 || frame.StageTileCount == 0 {
		return false
	}
	need := uint32(frame.StageTileCount) << 5
	if uint32(len(data)) < need {
		return false
	}
	if frame.StageBulk {
		scr.BeginBulkLoad()
		scr.LoadTilesBulk(frame.StageVRAMTile, data[:need])
		scr.EndBulkLoad()
		return true
	}
	scr.QueueTileDMA32(frame.StageVRAMTile, data, 0, frame.StageTileCount)
	return true
}

func (v *View) stepCSBAudio(ctx *segacd.MainContext, frame *shared.FramePacket, newFrame bool) {
	if frame.StopBGMRev != v.prevStopBGMRev {
		v.prevStopBGMRev = frame.StopBGMRev
		if v.csbStarted {
			csb.StopBGM()
		}
	}
	if frame.CSBBankRev != v.prevCSBBankRev {
		if bank := ctx.MirroredCSB(); len(bank) > 0 {
			if !v.csbStarted {
				csb.Start(bank)
				v.csbStarted = true
			} else {
				csb.SwapBank(bank)
			}
			v.prevCSBBankRev = frame.CSBBankRev
		}
	}
	if !v.csbStarted {
		return
	}
	if frame.SongRev != v.prevSongRev && frame.CSBBankRev == v.prevCSBBankRev {
		v.prevSongRev = frame.SongRev
		if !frame.StopBGM {
			csb.PlayBGM(frame.SongID)
		}
	}
	if frame.Paused != v.prevPaused {
		v.prevPaused = frame.Paused
		if frame.Paused {
			csb.PauseBGM()
		} else {
			csb.ResumeBGM()
		}
	}
	if newFrame {
		n := frame.SFXCount
		if n > shared.MaxSFXCues {
			n = shared.MaxSFXCues
		}
		for i := uint8(0); i < n; i++ {
			csb.PlaySFX(frame.SFXCues[i])
		}
	}
}

func (v *View) updateBossCorePulse(scr *chibiten.Screen, frame *shared.FramePacket) {
	if frame.State == shared.StateBoss && frame.BossActive {
		shift := uint32(2)
		if frame.BossPhase >= 2 {
			shift = 0
		} else if frame.BossPhase == 1 {
			shift = 1
		}
		if (frame.Frame & ((1 << shift) - 1)) == 0 {
			ph := uint8((frame.Frame >> shift) & 7)
			if ph >= 4 {
				ph = 7 - ph
			}
			if ph != v.prevBossPulse {
				v.prevBossPulse = ph
				scr.SetPaletteColor(2, 10, 7, 4+ph, ph)
				scr.SetPaletteColor(2, 11, 7, 7, 3+ph)
			}
		}
	} else if v.prevBossPulse != 0xFF {
		v.prevBossPulse = 0xFF
		scr.SetPaletteColor(2, 10, 7, 5, 0)
		scr.SetPaletteColor(2, 11, 7, 7, 3)
	}
}
