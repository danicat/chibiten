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

package s32x

// Button represents a Mega Drive 3-button or 6-button controller bitmask
// polled on Main-68K. Bit positions match input.Button identically.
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

// InputSnapshot carries controller button state polled on Main-68K each frame.
type InputSnapshot struct {
	Pad0     Button
	Pad1     Button
	PrevPad0 Button
	PrevPad1 Button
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
	curr, prev := s.Pad0, s.PrevPad0
	if player == 1 {
		curr, prev = s.Pad1, s.PrevPad1
	}
	return (curr&b) == b && (prev&b) == 0
}

// JustReleased reports whether all bits in b transitioned from pressed to released this frame.
func (s InputSnapshot) JustReleased(player uint8, b Button) bool {
	if b == 0 {
		return false
	}
	curr, prev := s.Pad0, s.PrevPad0
	if player == 1 {
		curr, prev = s.Pad1, s.PrevPad1
	}
	return (curr&b) == 0 && (prev&b) == b
}

// Config configures a multi-CPU Sega 32X session across Desktop, headless,
// Main-68K, Master SH-2, and Slave SH-2 targets.
type Config struct {
	Plan        MemoryPlan    // Deterministic 256 KB SDRAM budget
	Surface     SurfaceConfig // Optional 32X VDP FrameSurface config (ModeBlank = manual)
	WindowTitle string        // Optional Desktop window title
}

// MainApp is implemented by the 7.67 MHz Main-68K gameplay/I/O and Mega Drive
// VDP presentation package. F must be a flat cross-CPU value struct.
type MainApp[F any] interface {
	Init(ctx *MainContext) error
	Update(ctx *MainContext, in InputSnapshot, out *F) error
	Draw(ctx *MainContext, frame *F)
}

// MasterApp is implemented by the 23.01 MHz Master SH-2 package owning 32X VDP
// coordination, upper-band rendering, and Slave SH-2 job dispatch.
type MasterApp[F any] interface {
	Init(ctx *MasterContext) error
	Render(ctx *MasterContext, frame *F) error
}

// SlaveApp is implemented by the 23.01 MHz Slave SH-2 package executing parallel
// work (such as lower-band framebuffer rendering) synchronized via COMM2/COMM3.
type SlaveApp[F any] interface {
	Init(ctx *SlaveContext) error
	Render(ctx *SlaveContext, frame *F) error
}

// MainContext provides Main-68K access to the resolved SDRAM MemoryPlan,
// COMM4..7 inline payload registers, and 68K-to-SH2 DREQ FIFO streaming (RV=0).
type MainContext struct {
	plan     ResolvedMemoryPlan
	frameSeq uint32
	host     mainContextHost
}

// Plan returns the validated 256 KB SDRAM ResolvedMemoryPlan.
func (c *MainContext) Plan() ResolvedMemoryPlan { return c.plan }

// FrameSeq returns the current monotonic frame sequence number.
func (c *MainContext) FrameSeq() uint32 { return c.frameSeq }

// WritePayload writes a 16-bit inline argument to COMM4..COMM7 (slot 0..3).
func (c *MainContext) WritePayload(slot uint8, val uint16) {
	c.platformWritePayload(slot&3, val)
}

// ReadPayload reads a 16-bit inline argument from COMM4..COMM7 (slot 0..3).
func (c *MainContext) ReadPayload(slot uint8) uint16 {
	return c.platformReadPayload(slot & 3)
}

// StreamDREQ streams data from Main-68K to SH-2 over the DREQ FIFO while
// keeping RV=0. Fails fast with ErrDREQStreamOverflow if len(data) exceeds
// MemoryPlan.DMARingBytes. Returns the 16-bit additive word checksum.
func (c *MainContext) StreamDREQ(data []byte) (uint16, error) {
	if len(data) == 0 {
		return 0, nil
	}
	if c.plan.DMARingSize == 0 || uint32(len(data)) > c.plan.DMARingSize {
		return 0, ErrDREQStreamOverflow
	}
	return c.platformStreamDREQ(data)
}

// MasterContext provides Master SH-2 access to the resolved SDRAM MemoryPlan,
// the 32X FrameSurface, COMM4..7 inline payloads, and DREQ-streamed bytes.
type MasterContext struct {
	plan     ResolvedMemoryPlan
	frameSeq uint32
	surf     *FrameSurface
	host     masterContextHost
}

// Plan returns the validated 256 KB SDRAM ResolvedMemoryPlan.
func (c *MasterContext) Plan() ResolvedMemoryPlan { return c.plan }

// FrameSeq returns the current monotonic frame sequence number.
func (c *MasterContext) FrameSeq() uint32 { return c.frameSeq }

// Surface returns the 32X VDP FrameSurface (nil if Config.Surface.Mode == ModeBlank).
func (c *MasterContext) Surface() *FrameSurface { return c.surf }

// ReadPayload reads a 16-bit inline argument from COMM4..COMM7 (slot 0..3).
func (c *MasterContext) ReadPayload(slot uint8) uint16 {
	return c.platformReadPayload(slot & 3)
}

// WritePayload writes a 16-bit inline argument to COMM4..COMM7 (slot 0..3).
func (c *MasterContext) WritePayload(slot uint8, val uint16) {
	c.platformWritePayload(slot&3, val)
}

// DREQData returns the payload streamed from Main-68K over the DREQ FIFO on this frame.
func (c *MasterContext) DREQData() []byte {
	return c.platformDREQData()
}

// DREQChecksum returns the 16-bit additive word checksum of the current frame's DREQ payload.
func (c *MasterContext) DREQChecksum() uint16 {
	return c.platformDREQChecksum()
}

// DispatchSlave wakes Slave SH-2 via COMM2 to begin its parallel Render pass.
// Call DispatchSlave after any framebuffer Auto-Fill clear or VDP mode setup
// so Master and Slave render split bands in parallel without racing on the
// framebuffer. Calling DispatchSlave more than once per frame is a no-op; if
// MasterApp.Render does not call it, RunMaster dispatches Slave automatically
// after Render returns.
func (c *MasterContext) DispatchSlave() {
	c.platformDispatchSlave()
}

// SlaveContext provides Slave SH-2 access to the resolved SDRAM MemoryPlan,
// the 32X FrameSurface, the COMM2 job token, and COMM4..7 payloads.
type SlaveContext struct {
	plan     ResolvedMemoryPlan
	frameSeq uint32
	surf     *FrameSurface
	jobToken uint16
	host     slaveContextHost
}

// Plan returns the validated 256 KB SDRAM ResolvedMemoryPlan.
func (c *SlaveContext) Plan() ResolvedMemoryPlan { return c.plan }

// FrameSeq returns the current monotonic frame sequence number.
func (c *SlaveContext) FrameSeq() uint32 { return c.frameSeq }

// Surface returns the 32X VDP FrameSurface (nil if Config.Surface.Mode == ModeBlank).
func (c *SlaveContext) Surface() *FrameSurface { return c.surf }

// JobToken returns the 16-bit job token dispatched by Master SH-2 on COMM2.
func (c *SlaveContext) JobToken() uint16 { return c.jobToken }

// ReadPayload reads a 16-bit inline argument from COMM4..COMM7 (slot 0..3).
func (c *SlaveContext) ReadPayload(slot uint8) uint16 {
	return c.platformReadPayload(slot & 3)
}

// nextCOMMToken advances a 16-bit non-zero COMM synchronization token,
// wrapping 0xFFFF directly to 1 so consecutive frames never repeat a token
// (0 is reserved for the initial idle COMM register state).
func nextCOMMToken(prev uint16) uint16 {
	next := prev + 1
	if next == 0 {
		return 1
	}
	return next
}
