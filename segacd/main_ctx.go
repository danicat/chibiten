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

//go:build !chibiten_scd_sub

package segacd

import "github.com/danicat/chibiten"

// MainContext exposes the Mega Drive VDP Screen, active Word RAM bank views
// (tile-stage, mirrored .CSB bank, 2M ASIC image buffer), and Sub->Main Z80
// audio cue forwarding to MainApp.
type MainContext struct {
	Screen *chibiten.Screen

	plan             ResolvedPlan
	mode             WordRAMMode
	bank             uint8
	frameSeq         uint32
	wordRAMBase      uint32
	tileStageUsed    uint32
	mirroredCSBLen   uint32
	hasAudioCue      bool
	audioCue         AudioCue
	z80BusPauseCount uint32

	host mainContextHost
}

// Plan returns the resolved hardware-aligned Word RAM MemoryPlan.
func (c *MainContext) Plan() ResolvedPlan { return c.plan }

// Mode returns the currently active hardware Word RAM mode (Mode1M or Mode2M).
func (c *MainContext) Mode() WordRAMMode { return c.mode }

// Bank returns the active Main-68K 1M Word RAM bank index (0 or 1).
func (c *MainContext) Bank() uint8 { return c.bank }

// FrameSeq returns the current monotonic presentation frame index.
func (c *MainContext) FrameSeq() uint32 { return c.frameSeq }

// WordRAMBase returns Main-68K's active Word RAM base address ($200000 on hardware, 0 on host).
func (c *MainContext) WordRAMBase() uint32 { return c.wordRAMBase }

// TileStageUsed returns the byte length of the active bank's staged tile payload.
func (c *MainContext) TileStageUsed() uint32 { return c.tileStageUsed }

// TileStage returns a zero-copy string view of the active Word RAM bank's tile-stage
// bytes ready to pass directly to Screen.QueueTileDMA32 / LoadTilesBulk.
func (c *MainContext) TileStage() string {
	if c.tileStageUsed == 0 || c.plan.TileStageSize == 0 {
		return ""
	}
	return c.platformTileStage()
}

// MirroredCSBLen returns the byte length of the active mirrored .CSB music bank.
func (c *MainContext) MirroredCSBLen() uint32 { return c.mirroredCSBLen }

// MirroredCSB returns a zero-copy string view of the mirrored .CSB music bank
// mapped at the top of Word RAM ($200000 + MirroredCSBOffset) for Z80 playback.
func (c *MainContext) MirroredCSB() string {
	if c.mirroredCSBLen == 0 || c.plan.MirroredCSBSize == 0 {
		return ""
	}
	return c.platformMirroredCSB()
}

// ASICImage returns a zero-copy string view of the 2M Graphics ASIC output buffer
// when Mode() == Mode2M and the MemoryPlan configures an ASIC viewport.
//
// In pipelined Mode2M (Config.Lockstep == false), Draw() runs concurrently with
// Sub-68K while Sub-68K owns 2M Word RAM, so callers must pass the returned
// string to Screen.QueueTileDMA32 (executed during VBlank after Main-68K regains
// 2M Word RAM) rather than reading bytes from the string directly during Draw().
func (c *MainContext) ASICImage() string {
	if c.mode != Mode2M || !c.plan.HasASIC || c.plan.ASICImageSize == 0 {
		return ""
	}
	return c.platformASICImage()
}

// AudioCue returns the Z80 sound cue forwarded by Sub-68K on this frame, if any.
func (c *MainContext) AudioCue() (AudioCue, bool) {
	return c.audioCue, c.hasAudioCue
}

// Z80BusPauseCount returns the cumulative number of transient Z80 BUSREQ pauses
// taken for 2M Word RAM ASIC windows (guaranteed 0 during 1M/1M execution).
func (c *MainContext) Z80BusPauseCount() uint32 {
	return c.z80BusPauseCount
}
