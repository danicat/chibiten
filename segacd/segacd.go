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

package segacd

// Button represents a Mega Drive 3-button or 6-button controller bitmask
// delivered from Main-68K to Sub-68K via InputSnapshot. Bit positions match
// input.Button and Mega Drive hardware pad masks identically.
type Button uint16

const (
	BtnUp    Button = 1 << 0
	BtnDown  Button = 1 << 1
	BtnLeft  Button = 1 << 2
	BtnRight Button = 1 << 3
	BtnA     Button = 1 << 4
	BtnB     Button = 1 << 5
	BtnC     Button = 1 << 6
	BtnStart Button = 1 << 7
	BtnX     Button = 1 << 8
	BtnY     Button = 1 << 9
	BtnZ     Button = 1 << 10
	BtnMode  Button = 1 << 11
)

// Error is a zero-allocation compile-time sentinel error compatible with Strict Hardware Go v1.
type Error string

// Error returns the error string.
func (e Error) Error() string {
	return string(e)
}

// Sentinel errors returned by the Dual-CPU Sega CD runtime and MemoryPlan validator.
const (
	ErrNotSupported      Error = "segacd: operation is not supported on this target/CPU"
	ErrInvalidConfig     Error = "segacd: invalid Dual-CPU configuration"
	ErrInvalidMemoryPlan Error = "segacd: invalid Word RAM MemoryPlan"
	ErrBank1MOverflow    Error = "segacd: 1M Word RAM bank layout exceeds 128 KB limit"
	ErrWordRAM2MOverflow Error = "segacd: 2M Word RAM layout exceeds 256 KB limit"
	ErrSubBootFailed     Error = "segacd: Sub-CPU SUB.BIN boot handshake failed"
	ErrSubInitFailed     Error = "segacd: SubApp.Init failed"
	ErrMainInitFailed    Error = "segacd: MainApp.Init failed"
	ErrSubUpdateFailed   Error = "segacd: SubApp.Update failed"
	ErrWordRAMTimeout    Error = "segacd: Word RAM handoff timeout"
	ErrTileStageOverflow Error = "segacd: tile-stage write exceeds MemoryPlan.TileStageBytes"
	ErrCSBOverflow       Error = "segacd: mirrored .CSB bank exceeds MemoryPlan.MirroredCSBBytes"
	ErrNotIn2MMode       Error = "segacd: Graphics ASIC requires 2M Word RAM mode"
)

// InputSnapshot carries the controller button state polled on Main-68K and
// delivered to Sub-68K over the Gate Array COMM mailbox each frame (2 bytes per pad).
type InputSnapshot struct {
	Pad0     Button // Player 1 currently held buttons
	Pad1     Button // Player 2 currently held buttons
	PrevPad0 Button // Player 1 previous frame held buttons
	PrevPad1 Button // Player 2 previous frame held buttons
}

// Pad returns the currently held button mask for player (0 or 1).
func (s InputSnapshot) Pad(player uint8) Button {
	if player == 1 {
		return s.Pad1
	}
	return s.Pad0
}

// Pressed reports whether all bits in b are held for player (0 or 1).
func (s InputSnapshot) Pressed(player uint8, b Button) bool {
	if b == 0 {
		return false
	}
	return (s.Pad(player) & b) == b
}

// JustPressed reports whether all bits in b transitioned from released to pressed this frame.
func (s InputSnapshot) JustPressed(player uint8, b Button) bool {
	if b == 0 {
		return false
	}
	curr := s.Pad0
	prev := s.PrevPad0
	if player == 1 {
		curr = s.Pad1
		prev = s.PrevPad1
	}
	return (curr&b) == b && (prev&b) == 0
}

// JustReleased reports whether all bits in b transitioned from pressed to released this frame.
func (s InputSnapshot) JustReleased(player uint8, b Button) bool {
	if b == 0 {
		return false
	}
	curr := s.Pad0
	prev := s.PrevPad0
	if player == 1 {
		curr = s.Pad1
		prev = s.PrevPad1
	}
	return (curr&b) == 0 && (prev&b) == b
}

// AudioCue carries a compact Z80 sound cue forwarded from Sub-68K to Main-68K
// in the per-frame Gate Array COMSTAT completion packet.
type AudioCue struct {
	Cmd uint16
	Arg uint16
}

// Config configures a Dual-CPU Sega CD game session across desktop, headless,
// Main-68K WRAM, and Sub-68K PRG-RAM targets.
type Config struct {
	Mode        WordRAMMode // Mode1M (default pipelined 1M/1M) or Mode2M (contiguous 256 KB 2M)
	Lockstep    bool        // false = +1 frame pipelined parallelism (default); true = 0-frame latency
	Plan        MemoryPlan  // Deterministic Word RAM budget (unused subsystems cost 0 bytes)
	WindowTitle string      // Optional desktop window title
}

// SubApp is implemented by the 12.5 MHz Sub-68K simulation package (./sim).
// F must be a flat cross-CPU value struct validated by checker.CheckFrameStateType.
type SubApp[F any] interface {
	Init(ctx *SubContext) error
	Update(ctx *SubContext, in InputSnapshot, out *F) error
}

// MainApp is implemented by the 7.67 MHz Main-68K WRAM presentation package (./view).
// F must be the same flat cross-CPU value struct written by SubApp[F].
type MainApp[F any] interface {
	Init(ctx *MainContext) error
	Draw(ctx *MainContext, frame *F)
}

// SubContext exposes Sub-68K PRG-RAM cache bounds, active Word RAM bank access,
// tile-stage and mirrored .CSB writers, Z80 audio cue forwarding, and dynamic
// 1M <-> 2M Graphics ASIC mode switching to SubApp.
type SubContext struct {
	plan           ResolvedPlan
	mode           WordRAMMode
	bank           uint8
	frameSeq       uint32
	wordRAMBase    uint32
	prgCacheBase   uint32
	prgCacheCap    uint32
	inInit         bool
	tileStageUsed  uint32
	mirroredCSBLen uint32

	csbDirty          bool
	csbPendingSrcAddr uint32
	csbPendingLen     uint32

	wantModeChange bool
	requestedMode  WordRAMMode

	hasAudioCue bool
	audioCue    AudioCue

	host subContextHost
}

// Plan returns the resolved hardware-aligned Word RAM MemoryPlan.
func (c *SubContext) Plan() ResolvedPlan { return c.plan }

// Mode returns the currently active hardware Word RAM mode (Mode1M or Mode2M).
func (c *SubContext) Mode() WordRAMMode { return c.mode }

// Bank returns the active 1M Word RAM bank index (0 or 1).
func (c *SubContext) Bank() uint8 { return c.bank }

// FrameSeq returns the current monotonic simulation frame index.
func (c *SubContext) FrameSeq() uint32 { return c.frameSeq }

// WordRAMBase returns Sub-68K's active Word RAM base address ($0C0000 in 1M, $080000 in 2M, 0 on host).
func (c *SubContext) WordRAMBase() uint32 { return c.wordRAMBase }

// PRGCacheRange returns the free Sub-CPU PRG-RAM window (baseAddr, capacity)
// available for disc.Cache above SUB.BIN's static image.
func (c *SubContext) PRGCacheRange() (baseAddr, capacity uint32) {
	return c.prgCacheBase, c.prgCacheCap
}

// ResetTileStage resets the active frame's tile-stage byte counter to 0.
func (c *SubContext) ResetTileStage() {
	c.tileStageUsed = 0
}

// TileStageUsed returns the number of tile-stage bytes written on the current frame.
func (c *SubContext) TileStageUsed() uint32 { return c.tileStageUsed }

// MirroredCSBLen returns the active mirrored .CSB bank byte length (0 if unused).
func (c *SubContext) MirroredCSBLen() uint32 { return c.mirroredCSBLen }

// WriteTileStage writes tile bytes into the active Word RAM bank's tile-stage
// region at offset, failing fast if offset+len(data) exceeds MemoryPlan.TileStageBytes.
func (c *SubContext) WriteTileStage(offset uint32, data []byte) error {
	n := uint32(len(data))
	if n == 0 {
		return nil
	}
	if c.plan.TileStageSize == 0 || offset > c.plan.TileStageSize || n > c.plan.TileStageSize-offset {
		return ErrTileStageOverflow
	}
	if err := c.platformWriteTileStage(offset, data); err != nil {
		return err
	}
	if end := offset + n; end > c.tileStageUsed {
		c.tileStageUsed = end
	}
	return nil
}

// WriteTileStageString writes tile bytes from a string (such as a PRG-RAM disc.Cache entry)
// into the active Word RAM bank's tile-stage region with zero heap copy.
func (c *SubContext) WriteTileStageString(offset uint32, data string) error {
	n := uint32(len(data))
	if n == 0 {
		return nil
	}
	if c.plan.TileStageSize == 0 || offset > c.plan.TileStageSize || n > c.plan.TileStageSize-offset {
		return ErrTileStageOverflow
	}
	if err := c.platformWriteTileStageString(offset, data); err != nil {
		return err
	}
	if end := offset + n; end > c.tileStageUsed {
		c.tileStageUsed = end
	}
	return nil
}

// WriteMirroredCSB writes a Z80 .CSB music bank to the mirrored top region of
// Word RAM so Z80 reads identical bytes across every 1M VBlank flip with zero BUSREQ.
// Fails fast if len(data) exceeds MemoryPlan.MirroredCSBBytes.
func (c *SubContext) WriteMirroredCSB(data []byte) error {
	n := uint32(len(data))
	if n == 0 {
		c.mirroredCSBLen = 0
		c.csbPendingSrcAddr = 0
		c.csbPendingLen = 0
		if c.plan.MirroredCSBSize > 0 {
			_ = c.platformWriteMirroredCSB(nil)
		} else {
			c.csbDirty = false
		}
		return nil
	}
	if c.plan.MirroredCSBSize == 0 || n > c.plan.MirroredCSBSize {
		return ErrCSBOverflow
	}
	if err := c.platformWriteMirroredCSB(data); err != nil {
		return err
	}
	c.mirroredCSBLen = n
	return nil
}

// WriteMirroredCSBString writes a Z80 .CSB music bank from a persistent string
// (such as a Sub PRG-RAM disc.Cache entry) into the mirrored Word RAM region.
func (c *SubContext) WriteMirroredCSBString(data string) error {
	n := uint32(len(data))
	if n == 0 {
		c.mirroredCSBLen = 0
		c.csbPendingSrcAddr = 0
		c.csbPendingLen = 0
		if c.plan.MirroredCSBSize > 0 {
			_ = c.platformWriteMirroredCSBString("")
		} else {
			c.csbDirty = false
		}
		return nil
	}
	if c.plan.MirroredCSBSize == 0 || n > c.plan.MirroredCSBSize {
		return ErrCSBOverflow
	}
	if err := c.platformWriteMirroredCSBString(data); err != nil {
		return err
	}
	c.mirroredCSBLen = n
	return nil
}

// RequestMode2M requests a dynamic 1M -> 2M Word RAM transition on the next frame
// so Sub-68K can run a Graphics ASIC scene in contiguous 256 KB 2M Word RAM.
func (c *SubContext) RequestMode2M() error {
	if c.mode == Mode2M {
		c.wantModeChange = false
		return nil
	}
	c.wantModeChange = true
	c.requestedMode = Mode2M
	return nil
}

// RequestMode1M requests returning from 2M Word RAM back to pipelined 1M/1M mode
// on the next frame (re-mirroring any active .CSB bank into both 1M banks automatically).
// It is ignored if the resolved MemoryPlan does not fit in a 128 KB 1M bank (Plan().CanSwitch1M == false).
func (c *SubContext) RequestMode1M() {
	if c.mode == Mode1M || !c.plan.CanSwitch1M {
		c.wantModeChange = false
		return
	}
	c.wantModeChange = true
	c.requestedMode = Mode1M
}

// QueueAudioCue forwards a compact Z80 sound cue to MainContext.AudioCue() on this frame.
func (c *SubContext) QueueAudioCue(cmd, arg uint16) {
	c.hasAudioCue = true
	c.audioCue = AudioCue{Cmd: cmd, Arg: arg}
}

// ASICStampsOffset returns the 512-byte aligned 2M Word RAM offset for ASIC stamps.
func (c *SubContext) ASICStampsOffset() uint32 { return c.plan.ASICStampsOffset }

// ASICMapOffset returns the 512-byte aligned 2M Word RAM offset for the ASIC stamp map.
func (c *SubContext) ASICMapOffset() uint32 { return c.plan.ASICMapOffset }

// ASICTraceOffset returns the 8-byte aligned 2M Word RAM offset for the ASIC trace table.
func (c *SubContext) ASICTraceOffset() uint32 { return c.plan.ASICTraceOffset }

// ASICImageOffset returns the 8-byte aligned 2M Word RAM offset for the ASIC image output buffer.
func (c *SubContext) ASICImageOffset() uint32 { return c.plan.ASICImageOffset }

// WriteASICImage copies software-rasterized Graphics ASIC tile bytes (such as
// asic.Viewport.DesktopImageBytes on desktop/headless builds) into the simulated
// 2M Word RAM ASIC image buffer so MainContext.ASICImage returns the live rendered
// tiles on Desktop and in HeadlessRunner. Writes are clamped to MemoryPlan's
// resolved ASICImageSize and any trailing buffer bytes are zeroed.
//
// On Sega CD Sub-68K hardware (chibiten_scd_sub), this is a clean no-op because
// asic.Viewport.RenderAffineDirect and RenderPerspectiveDirect already write
// directly into hardware 2M Word RAM at $080000 + ASICImageOffset().
func (c *SubContext) WriteASICImage(data []byte) {
	c.platformWriteASICImage(data)
}

// WriteASICImageString is the string counterpart to WriteASICImage on
// Desktop/Headless builds. On Sega CD Sub-68K hardware it is a clean no-op.
func (c *SubContext) WriteASICImageString(data string) {
	c.platformWriteASICImageString(data)
}
