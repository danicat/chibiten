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

package segacd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/audio/csb"
	"github.com/danicat/chibiten/internal/arch/m68k"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/ir"
	"github.com/danicat/chibiten/internal/rom"
)

func TestMemoryPlanResolve_AlignmentsAndZeroUnusedCost(t *testing.T) {
	// Unused subsystems must cost 0 bytes.
	minimal, err := (MemoryPlan{}).Resolve(127)
	if err != nil {
		t.Fatalf("minimal Resolve(127): %v", err)
	}
	if minimal.FrameStateOffset != 0 || minimal.FrameStateSize != 128 {
		t.Fatalf("FrameState = (%d, %d), want (0, 128)", minimal.FrameStateOffset, minimal.FrameStateSize)
	}
	if minimal.TileStageSize != 0 || minimal.MirroredCSBSize != 0 || minimal.HasASIC {
		t.Fatalf("unused subsystems should cost 0 bytes: %+v", minimal)
	}
	if minimal.Bank1MUsedBytes != 128 || minimal.Bank1MFreeBytes != WordRAM1MBankBytes-128 {
		t.Fatalf("1M totals = (%d used, %d free)", minimal.Bank1MUsedBytes, minimal.Bank1MFreeBytes)
	}

	// Full plan with odd sizes verifies 2B (68K), 8B (CDC DMA), and 512B (ASIC) alignments.
	full, err := (MemoryPlan{
		FrameStateBytes:  301, // -> 302 (2B aligned)
		TileStageBytes:   4097, // -> 4104 (8B aligned), offset -> 304 (8B aligned)
		MirroredCSBBytes: 16001, // -> 16008 (8B aligned), placed at top of 128 KB bank
		ASICStampsBytes:  12000, // -> 12288 (512B aligned), offset -> 4608 (512B aligned)
		ASICViewportW:    160,
		ASICViewportH:    96,
	}).Resolve(300)
	if err != nil {
		t.Fatalf("full Resolve: %v", err)
	}
	if full.FrameStateSize != 302 {
		t.Errorf("FrameStateSize = %d, want 302", full.FrameStateSize)
	}
	if full.TileStageOffset%AlignCDCDMABytes != 0 || full.TileStageSize%AlignCDCDMABytes != 0 {
		t.Errorf("TileStage not 8B aligned: off=%d size=%d", full.TileStageOffset, full.TileStageSize)
	}
	if full.MirroredCSBOffset != WordRAM1MBankBytes-full.MirroredCSBSize {
		t.Errorf("MirroredCSBOffset = %d, want top-aligned %d", full.MirroredCSBOffset, WordRAM1MBankBytes-full.MirroredCSBSize)
	}
	if full.MirroredCSBOffset%AlignCDCDMABytes != 0 {
		t.Errorf("MirroredCSBOffset %d not 8B aligned", full.MirroredCSBOffset)
	}
	if !full.HasASIC {
		t.Fatal("expected HasASIC=true")
	}
	if full.ASICStampsOffset%AlignASICStampBytes != 0 || full.ASICStampsSize%AlignASICStampBytes != 0 {
		t.Errorf("ASICStamps not 512B aligned: off=%d size=%d", full.ASICStampsOffset, full.ASICStampsSize)
	}
	if full.ASICMapOffset%AlignASICStampBytes != 0 || full.ASICMapSize != ASICStampMapBytes {
		t.Errorf("ASICMap invalid: off=%d size=%d", full.ASICMapOffset, full.ASICMapSize)
	}
	if full.ASICTraceOffset%AlignCDCDMABytes != 0 || full.ASICTraceSize != 96*8 {
		t.Errorf("ASICTrace invalid: off=%d size=%d", full.ASICTraceOffset, full.ASICTraceSize)
	}
	wantImg := uint32((160/8)*(96/8)) * 32
	if full.ASICImageOffset%AlignCDCDMABytes != 0 || full.ASICImageSize != wantImg {
		t.Errorf("ASICImage invalid: off=%d size=%d (want %d)", full.ASICImageOffset, full.ASICImageSize, wantImg)
	}
}

func TestMemoryPlanResolve_FailFastDiagnostics(t *testing.T) {
	// 1M bank overflow (> 128 KB).
	_, err := (MemoryPlan{
		FrameStateBytes:  8192,
		TileStageBytes:   65536,
		MirroredCSBBytes: 65536,
	}).Resolve(4096)
	if !errors.Is(err, ErrBank1MOverflow) {
		t.Fatalf("expected ErrBank1MOverflow, got %v", err)
	}
	if !strings.Contains(err.Error(), "+8192 B over") {
		t.Fatalf("expected exact byte overrun diagnostic, got %q", err.Error())
	}

	// Mode2M allows > 128 KB up to 256 KB contiguous.
	p2m, err := (MemoryPlan{
		FrameStateBytes:  8192,
		TileStageBytes:   131072,
		MirroredCSBBytes: 32768,
	}).ResolveForMode(Mode2M, 4096)
	if err != nil {
		t.Fatalf("Mode2M 172 KB layout should pass: %v", err)
	}
	if p2m.Total2MUsedBytes != 8192+131072+32768 {
		t.Fatalf("Total2MUsedBytes = %d", p2m.Total2MUsedBytes)
	}

	// 2M overflow (> 256 KB).
	_, err = (MemoryPlan{
		FrameStateBytes:  4096,
		ASICStampsBytes:  200 * 1024,
		ASICViewportW:    320,
		ASICViewportH:    224,
		MirroredCSBBytes: 32768,
	}).ResolveForMode(Mode2M, 4096)
	if !errors.Is(err, ErrWordRAM2MOverflow) {
		t.Fatalf("expected ErrWordRAM2MOverflow, got %v", err)
	}

	// FrameState larger than MemoryPlan.FrameStateBytes fails fast.
	_, err = (MemoryPlan{FrameStateBytes: 256}).Resolve(512)
	if !errors.Is(err, ErrInvalidMemoryPlan) {
		t.Fatalf("expected ErrInvalidMemoryPlan when frameSize > FrameStateBytes, got %v", err)
	}

	// Invalid ASIC dimensions (not multiple of 8 or missing companion field).
	_, err = (MemoryPlan{ASICStampsBytes: 4096, ASICViewportW: 100, ASICViewportH: 64}).Resolve(64)
	if !errors.Is(err, ErrInvalidMemoryPlan) {
		t.Fatalf("expected ErrInvalidMemoryPlan for non-multiple-of-8 viewport, got %v", err)
	}
	_, err = (MemoryPlan{ASICViewportW: 128, ASICViewportH: 64}).Resolve(64)
	if !errors.Is(err, ErrInvalidMemoryPlan) {
		t.Fatalf("expected ErrInvalidMemoryPlan when ASICStampsBytes == 0, got %v", err)
	}
}

type testFrame struct {
	Tick       uint16
	PlayerX    int16
	JustRight  bool
	RelRight   bool
	ModeMarker uint8
}

type testSubApp struct {
	initCSB       string
	swapCSBAtTick uint16
	swapCSBData   string
	enter2MAtTick uint16
	exit2MAtTick  uint16
	stageTiles    bool
	cueAtTick     uint16

	tick    uint16
	playerX int16
	inited  bool
}

func (s *testSubApp) Init(ctx *SubContext) error {
	s.inited = true
	if s.initCSB != "" {
		if err := ctx.WriteMirroredCSBString(s.initCSB); err != nil {
			return err
		}
	}
	return nil
}

func (s *testSubApp) Update(ctx *SubContext, in InputSnapshot, out *testFrame) error {
	s.tick++
	if in.Pressed(0, BtnRight) {
		s.playerX += 2
	}
	if in.Pressed(0, BtnLeft) {
		s.playerX -= 2
	}
	*out = testFrame{
		Tick:       s.tick,
		PlayerX:    s.playerX,
		JustRight:  in.JustPressed(0, BtnRight),
		RelRight:   in.JustReleased(0, BtnRight),
		ModeMarker: uint8(ctx.Mode()),
	}
	if s.stageTiles {
		payload := []byte{byte(s.tick), 0xAA, 0x55, 0xFF}
		if err := ctx.WriteTileStage(0, payload); err != nil {
			return err
		}
	}
	if s.swapCSBAtTick != 0 && s.tick == s.swapCSBAtTick {
		if err := ctx.WriteMirroredCSBString(s.swapCSBData); err != nil {
			return err
		}
	}
	if s.cueAtTick != 0 && s.tick == s.cueAtTick {
		ctx.QueueAudioCue(0x0007, s.tick)
	}
	if s.enter2MAtTick != 0 && s.tick == s.enter2MAtTick {
		if err := ctx.RequestMode2M(); err != nil {
			return err
		}
	}
	if s.exit2MAtTick != 0 && s.tick == s.exit2MAtTick {
		ctx.RequestMode1M()
	}
	return nil
}

type testMainApp struct {
	inited      bool
	initCSBSeen string
	drawn       []testFrame
	tilesSeen   []string
	csbSeen     []string
	modesSeen   []WordRAMMode
	cuesSeen    []AudioCue
}

func (m *testMainApp) Init(ctx *MainContext) error {
	m.inited = true
	m.initCSBSeen = ctx.MirroredCSB()
	return nil
}

func (m *testMainApp) Draw(ctx *MainContext, frame *testFrame) {
	m.drawn = append(m.drawn, *frame)
	m.tilesSeen = append(m.tilesSeen, ctx.TileStage())
	m.csbSeen = append(m.csbSeen, ctx.MirroredCSB())
	m.modesSeen = append(m.modesSeen, ctx.Mode())
	if cue, ok := ctx.AudioCue(); ok {
		m.cuesSeen = append(m.cuesSeen, cue)
	}
}

func TestHeadlessRunner_Pipelined1MLatencyAndMirroredCSB(t *testing.T) {
	sub := &testSubApp{
		initCSB:       "CSB_BGM_STAGE1",
		swapCSBAtTick: 2,
		swapCSBData:   "CSB_BGM_BOSS!!",
		stageTiles:    true,
		cueAtTick:     2,
	}
	main := &testMainApp{}
	runner, err := NewHeadlessRunner[testFrame](sub, main, Config{
		Mode:     Mode1M,
		Lockstep: false, // Default +1 frame pipelined 1M/1M
		Plan: MemoryPlan{
			TileStageBytes:   256,
			MirroredCSBBytes: 64,
		},
	})
	if err != nil {
		t.Fatalf("NewHeadlessRunner: %v", err)
	}

	// Frame 0: Press Right. Pipelined +1 latency means Draw sees initial zeroed frame (Tick=0).
	if err := runner.Step(BtnRight, 0); err != nil {
		t.Fatalf("Step 0: %v", err)
	}
	// Frame 1: Keep Right held. Draw sees Frame 0 (Tick=1, PlayerX=2, JustRight=true).
	if err := runner.Step(BtnRight, 0); err != nil {
		t.Fatalf("Step 1: %v", err)
	}
	// Frame 2: Release Right. Draw sees Frame 1 (Tick=2, PlayerX=4, JustRight=false, new CSB + cue).
	if err := runner.Step(0, 0); err != nil {
		t.Fatalf("Step 2: %v", err)
	}
	// Frame 3: Idle. Draw sees Frame 2 (Tick=3, PlayerX=4, RelRight=true, mirrored CSB in 2nd bank too!).
	if err := runner.Step(0, 0); err != nil {
		t.Fatalf("Step 3: %v", err)
	}

	if !sub.inited || !main.inited {
		t.Fatalf("Init not called: sub=%v main=%v", sub.inited, main.inited)
	}
	if main.initCSBSeen != "CSB_BGM_STAGE1" {
		t.Fatalf("Init MirroredCSB = %q, want CSB_BGM_STAGE1", main.initCSBSeen)
	}

	// Verify exact +1 frame latency sequence.
	wantTicks := []uint16{0, 1, 2, 3}
	wantX := []int16{0, 2, 4, 4}
	for i := range wantTicks {
		if main.drawn[i].Tick != wantTicks[i] || main.drawn[i].PlayerX != wantX[i] {
			t.Errorf("frame %d: got {Tick:%d X:%d}, want {Tick:%d X:%d}",
				i, main.drawn[i].Tick, main.drawn[i].PlayerX, wantTicks[i], wantX[i])
		}
	}
	if !main.drawn[1].JustRight || main.drawn[2].JustRight || !main.drawn[3].RelRight {
		t.Errorf("InputSnapshot edge detection mismatch: drawn=%+v", main.drawn)
	}

	// Verify per-bank tile staging arrived with exact +1 frame pipeline pairing.
	if main.tilesSeen[0] != "" || len(main.tilesSeen[1]) != 4 || main.tilesSeen[1][0] != 1 || main.tilesSeen[2][0] != 2 {
		t.Errorf("unexpected TileStage pipeline sequence: %q", main.tilesSeen)
	}

	// Verify mirrored .CSB remained valid across every 1M flip with ZERO Z80 BUSREQ pauses!
	if main.csbSeen[0] != "CSB_BGM_STAGE1" || main.csbSeen[1] != "CSB_BGM_STAGE1" ||
		main.csbSeen[2] != "CSB_BGM_BOSS!!" || main.csbSeen[3] != "CSB_BGM_BOSS!!" {
		t.Errorf("MirroredCSB sequence mismatch: %q", main.csbSeen)
	}
	if pauses := runner.MainContext().Z80BusPauseCount(); pauses != 0 {
		t.Fatalf("1M/1M mode incurred %d Z80 BUSREQ pauses, want 0", pauses)
	}

	// Verify AudioCue forwarded cleanly from Sub tick 2 -> Main frame 2.
	if len(main.cuesSeen) != 1 || main.cuesSeen[0] != (AudioCue{Cmd: 0x0007, Arg: 2}) {
		t.Errorf("AudioCue mismatch: got %+v", main.cuesSeen)
	}
}

func TestHeadlessRunner_LockstepZeroFrameLatency(t *testing.T) {
	sub := &testSubApp{initCSB: "CSB_LOCK"}
	main := &testMainApp{}
	runner, err := NewHeadlessRunner[testFrame](sub, main, Config{
		Mode:     Mode1M,
		Lockstep: true,
		Plan:     MemoryPlan{MirroredCSBBytes: 32},
	})
	if err != nil {
		t.Fatalf("NewHeadlessRunner: %v", err)
	}

	if err := runner.Step(BtnRight, 0); err != nil {
		t.Fatalf("Step 0: %v", err)
	}
	if err := runner.Step(BtnLeft, 0); err != nil {
		t.Fatalf("Step 1: %v", err)
	}

	// 0-frame latency: Frame 0 immediately sees Tick=1, X=2; Frame 1 immediately sees Tick=2, X=0.
	if main.drawn[0].Tick != 1 || main.drawn[0].PlayerX != 2 || !main.drawn[0].JustRight {
		t.Fatalf("Lockstep frame 0 = %+v, want Tick=1 X=2 JustRight=true", main.drawn[0])
	}
	if main.drawn[1].Tick != 2 || main.drawn[1].PlayerX != 0 || !main.drawn[1].RelRight {
		t.Fatalf("Lockstep frame 1 = %+v, want Tick=2 X=0 RelRight=true", main.drawn[1])
	}
	if runner.MainContext().Z80BusPauseCount() != 0 {
		t.Fatalf("Lockstep 1M/1M incurred Z80 pauses: %d", runner.MainContext().Z80BusPauseCount())
	}
}

func TestHeadlessRunner_Dynamic1MTo2MTo1MAndMode2M(t *testing.T) {
	sub := &testSubApp{
		initCSB:       "CSB_DYNAMIC",
		enter2MAtTick: 2, // Switch to 2M ASIC on frame 2
		exit2MAtTick:  4, // Return to 1M/1M on frame 4
	}
	main := &testMainApp{}
	runner, err := NewHeadlessRunner[testFrame](sub, main, Config{
		Mode: Mode1M,
		Plan: MemoryPlan{
			MirroredCSBBytes: 64,
			ASICStampsBytes:  4096,
			ASICViewportW:    128,
			ASICViewportH:    64,
		},
	})
	if err != nil {
		t.Fatalf("NewHeadlessRunner: %v", err)
	}

	for f := 0; f < 6; f++ {
		if err := runner.Step(0, 0); err != nil {
			t.Fatalf("Step %d: %v", f, err)
		}
	}

	// Frames 0,1 = Mode1M; Frames 2,3 = Mode2M (ASIC); Frames 4,5 = Mode1M again!
	wantModes := []WordRAMMode{Mode1M, Mode1M, Mode2M, Mode2M, Mode1M, Mode1M}
	for i, want := range wantModes {
		if main.modesSeen[i] != want {
			t.Errorf("frame %d mode = %v, want %v (all=%v)", i, main.modesSeen[i], want, main.modesSeen)
		}
	}
	// Verify monotonic non-stale FrameState ticks across 1M -> 2M -> 1M:
	//   f0 (1M pipe): 0 (init)  | f1 (1M pipe): 1
	//   f2 (2M ASIC): 3         | f3 (2M ASIC): 4 (requests 1M)
	//   f4 (2M->1M lockstep): 5 | f5 (1M re-prime): 5 (no stale bank!)
	wantTicks := []uint16{0, 1, 3, 4, 5, 5}
	for i, want := range wantTicks {
		if main.drawn[i].Tick != want {
			t.Errorf("frame %d tick = %d, want %d (all=%+v)", i, main.drawn[i].Tick, want, main.drawn)
		}
	}
	// Z80 BUSREQ pauses happen ONLY during the 2M frames (frames 2 & 3) + 2M->1M re-mirror (frame 4),
	// never during steady-state 1M/1M frames (frames 0, 1, 5)!
	pausesAfter5 := runner.MainContext().Z80BusPauseCount()
	if pausesAfter5 != 3 {
		t.Errorf("Z80BusPauseCount = %d, want 3 (2 ASIC frames + 1 re-mirror)", pausesAfter5)
	}
	if err := runner.Step(0, 0); err != nil {
		t.Fatalf("Step 6: %v", err)
	}
	if main.drawn[6].Tick != 6 {
		t.Fatalf("frame 6 (steady 1M after re-prime) tick = %d, want 6", main.drawn[6].Tick)
	}
	if runner.MainContext().Z80BusPauseCount() != pausesAfter5 {
		t.Fatalf("steady-state 1M frame after returning from 2M should incur 0 new Z80 pauses")
	}
	// Mirrored .CSB must survive 1M -> 2M -> 1M intact across both 1M banks!
	for i, got := range main.csbSeen {
		if got != "CSB_DYNAMIC" {
			t.Errorf("frame %d MirroredCSB = %q, want CSB_DYNAMIC", i, got)
		}
	}

	// Pure Mode2M WITHOUT MirroredCSBBytes must incur ZERO Z80 pauses.
	subNoCSB := &testSubApp{}
	mainNoCSB := &testMainApp{}
	r2m, err := NewHeadlessRunner[testFrame](subNoCSB, mainNoCSB, Config{
		Mode: Mode2M,
		Plan: MemoryPlan{
			ASICStampsBytes: 4096,
			ASICViewportW:   128,
			ASICViewportH:   64,
		},
	})
	if err != nil {
		t.Fatalf("Mode2M NewHeadlessRunner: %v", err)
	}
	if err := r2m.Step(0, 0); err != nil {
		t.Fatalf("Mode2M Step: %v", err)
	}
	if r2m.MainContext().Z80BusPauseCount() != 0 {
		t.Fatalf("Mode2M without MirroredCSBBytes should have 0 Z80 pauses, got %d", r2m.MainContext().Z80BusPauseCount())
	}
	if len(r2m.MainContext().ASICImage()) != (128/8)*(64/8)*32 {
		t.Fatalf("Mode2M ASICImage len = %d, want %d", len(r2m.MainContext().ASICImage()), (128/8)*(64/8)*32)
	}
}

type asicBridgeSubApp struct {
	step       int
	onUpdateFn func(step int, ctx *SubContext)
}

func (s *asicBridgeSubApp) Init(*SubContext) error { return nil }

func (s *asicBridgeSubApp) Update(ctx *SubContext, _ InputSnapshot, out *testFrame) error {
	s.step++
	out.Tick = uint16(s.step)
	if s.onUpdateFn != nil {
		s.onUpdateFn(s.step, ctx)
	}
	return nil
}

type asicBridgeMainApp struct {
	images []string
}

func (m *asicBridgeMainApp) Init(*MainContext) error { return nil }

func (m *asicBridgeMainApp) Draw(ctx *MainContext, _ *testFrame) {
	m.images = append(m.images, ctx.ASICImage())
}

func TestHeadlessRunner_WriteASICImageBridge(t *testing.T) {
	const wantSize = (64 / 8) * (64 / 8) * 32 // 2,048 bytes (64x64 viewport)

	// 1. Pure Mode2M: exact copy, oversized clamp, short string zero-pad, and empty no-op.
	fullBuf := make([]byte, wantSize)
	for i := range fullBuf {
		fullBuf[i] = byte((i*7 + 1) & 0xFF)
	}
	overBuf := make([]byte, wantSize+128)
	for i := range overBuf {
		overBuf[i] = byte((i*13 + 3) & 0xFF)
	}
	shortStr := strings.Repeat("\xA5\x5A", 32) // 64 bytes

	sub2M := &asicBridgeSubApp{
		onUpdateFn: func(step int, ctx *SubContext) {
			switch step {
			case 1:
				ctx.WriteASICImage(fullBuf)
			case 2:
				ctx.WriteASICImage(overBuf)
			case 3:
				ctx.WriteASICImageString(shortStr)
			case 4:
				ctx.WriteASICImage(nil)
			}
		},
	}
	main2M := &asicBridgeMainApp{}
	r2m, err := NewHeadlessRunner[testFrame](sub2M, main2M, Config{
		Mode: Mode2M,
		Plan: MemoryPlan{
			ASICStampsBytes: 4096,
			ASICViewportW:   64,
			ASICViewportH:   64,
		},
	})
	if err != nil {
		t.Fatalf("NewHeadlessRunner(Mode2M): %v", err)
	}
	for i := 0; i < 4; i++ {
		if err := r2m.Step(0, 0); err != nil {
			t.Fatalf("Mode2M Step %d: %v", i, err)
		}
	}

	if got := main2M.images[0]; len(got) != wantSize || got != string(fullBuf) {
		t.Fatalf("frame 0 ASICImage mismatch: len=%d (want %d)", len(got), wantSize)
	}
	if got := main2M.images[1]; len(got) != wantSize || got != string(overBuf[:wantSize]) {
		t.Fatalf("frame 1 oversized ASICImage was not clamped cleanly: len=%d (want %d)", len(got), wantSize)
	}
	// Verify oversized write did not clobber Word RAM past ASICImageOffset + ASICImageSize.
	endOff := r2m.Plan().ASICImageOffset + r2m.Plan().ASICImageSize
	for i := endOff; i < endOff+128 && i < uint32(len(r2m.eng.wordRAM2M)); i++ {
		if r2m.eng.wordRAM2M[i] != 0 {
			t.Fatalf("oversized WriteASICImage clobbered wordRAM2M[%d] = 0x%02X", i, r2m.eng.wordRAM2M[i])
		}
	}
	wantShort := shortStr + strings.Repeat("\x00", wantSize-len(shortStr))
	if got := main2M.images[2]; got != wantShort {
		t.Fatalf("frame 2 short WriteASICImageString did not zero-pad trailing bytes")
	}
	if got := main2M.images[3]; got != wantShort {
		t.Fatalf("frame 3 empty WriteASICImage(nil) unexpectedly altered buffer")
	}

	// 2. Dynamic 1M -> 2M -> 1M: ASICImage is empty in Mode1M and live in Mode2M.
	subDyn := &asicBridgeSubApp{
		onUpdateFn: func(step int, ctx *SubContext) {
			switch step {
			case 1:
				_ = ctx.RequestMode2M()
			case 2:
				ctx.WriteASICImage(fullBuf)
				ctx.RequestMode1M()
			}
		},
	}
	mainDyn := &asicBridgeMainApp{}
	rDyn, err := NewHeadlessRunner[testFrame](subDyn, mainDyn, Config{
		Mode: Mode1M,
		Plan: MemoryPlan{
			ASICStampsBytes: 4096,
			ASICViewportW:   64,
			ASICViewportH:   64,
		},
	})
	if err != nil {
		t.Fatalf("NewHeadlessRunner(Dynamic): %v", err)
	}
	for i := 0; i < 3; i++ {
		if err := rDyn.Step(0, 0); err != nil {
			t.Fatalf("Dynamic Step %d: %v", i, err)
		}
	}
	if mainDyn.images[0] != "" {
		t.Fatalf("dynamic frame 0 (Mode1M) ASICImage len=%d, want 0", len(mainDyn.images[0]))
	}
	if mainDyn.images[1] != string(fullBuf) {
		t.Fatalf("dynamic frame 1 (Mode2M) ASICImage did not match WriteASICImage payload")
	}
	if mainDyn.images[2] != "" {
		t.Fatalf("dynamic frame 2 (Mode1M) ASICImage len=%d, want 0", len(mainDyn.images[2]))
	}

	// 3. No-ASIC MemoryPlan: WriteASICImage is a safe no-op and ASICImage stays empty.
	subNoASIC := &asicBridgeSubApp{
		onUpdateFn: func(_ int, ctx *SubContext) {
			ctx.WriteASICImage(fullBuf)
		},
	}
	mainNoASIC := &asicBridgeMainApp{}
	rNoASIC, err := NewHeadlessRunner[testFrame](subNoASIC, mainNoASIC, Config{Mode: Mode2M})
	if err != nil {
		t.Fatalf("NewHeadlessRunner(NoASIC): %v", err)
	}
	if err := rNoASIC.Step(0, 0); err != nil {
		t.Fatalf("NoASIC Step: %v", err)
	}
	if mainNoASIC.images[0] != "" {
		t.Fatalf("NoASIC ASICImage len=%d, want 0", len(mainNoASIC.images[0]))
	}
}

type badNonFlatFrame struct {
	Label string
}

type noopSubBad struct{}

func (noopSubBad) Init(*SubContext) error                                   { return nil }
func (noopSubBad) Update(*SubContext, InputSnapshot, *badNonFlatFrame) error { return nil }

type noopMainBad struct{}

func (noopMainBad) Init(*MainContext) error               { return nil }
func (noopMainBad) Draw(*MainContext, *badNonFlatFrame) {}

func TestNewHeadlessRunner_RejectsNonFlatFrameState(t *testing.T) {
	if _, err := NewHeadlessRunner[badNonFlatFrame](noopSubBad{}, noopMainBad{}, Config{}); err == nil {
		t.Fatal("expected NewHeadlessRunner to reject FrameState containing string")
	}
}

func TestDualCPUCompileMainWRAMAndSubPRGRAMEndToEnd(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	repoRoot := filepath.Dir(wd)

	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/dualdemo\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + repoRoot + "\n",
		"shared/frame.go": `package shared

type FrameState struct {
	Tick    uint16
	PlayerX int16
	PlayerY int16
	Buttons uint16
	Score   uint32
}
`,
		"view/main.go": `//go:build chibiten_md && chibiten_scd

package main

import (
	"example.com/dualdemo/shared"
	"github.com/danicat/chibiten/segacd"
)

type viewApp struct {
	lastTick uint16
}

func (v *viewApp) Init(ctx *segacd.MainContext) error {
	ctx.Screen.SetBackdrop(0, 0)
	return nil
}

func (v *viewApp) Draw(ctx *segacd.MainContext, f *shared.FrameState) {
	v.lastTick = f.Tick
	ctx.Screen.SetScroll(0, f.PlayerX, f.PlayerY)
	_ = ctx.TileStage()
	_ = ctx.MirroredCSB()
	_, _ = ctx.AudioCue()
}

var app viewApp

func main() {
	_ = segacd.RunMain(&app, segacd.Config{
		Mode: segacd.Mode1M,
		Plan: segacd.MemoryPlan{
			TileStageBytes:   4096,
			MirroredCSBBytes: 8192,
		},
	})
}
`,
		"sim/main.go": `//go:build chibiten_scd_sub

package main

import (
	"example.com/dualdemo/shared"
	"github.com/danicat/chibiten/segacd"
)

type simApp struct {
	tick    uint16
	playerX int16
	playerY int16
}

func (s *simApp) Init(ctx *segacd.SubContext) error {
	_, _ = ctx.PRGCacheRange()
	return ctx.WriteMirroredCSBString("CSB_BANK_HEADER")
}

func (s *simApp) Update(ctx *segacd.SubContext, in segacd.InputSnapshot, out *shared.FrameState) error {
	s.tick++
	if in.Pressed(0, segacd.BtnRight) {
		s.playerX += 2
	}
	if in.Pressed(0, segacd.BtnDown) {
		s.playerY++
	}
	_ = ctx.WriteTileStageString(0, "TILES001")
	ctx.WriteASICImage(nil)
	ctx.WriteASICImageString("")
	if s.tick == 10 {
		_ = ctx.RequestMode2M()
		ctx.QueueAudioCue(1, s.tick)
	}
	if s.tick == 12 {
		ctx.RequestMode1M()
	}
	out.Tick = s.tick
	out.PlayerX = s.playerX
	out.PlayerY = s.playerY
	out.Buttons = uint16(in.Pad0)
	out.Score = uint32(s.tick) * 10
	return nil
}

var app simApp

func main() {
	_ = segacd.RunSub(&app, segacd.Config{
		Mode: segacd.Mode1M,
		Plan: segacd.MemoryPlan{
			TileStageBytes:   4096,
			MirroredCSBBytes: 8192,
		},
	})
}
`,
	}
	for rel, content := range files {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}

	load := func(flags []string, pattern string) []*packages.Package {
		t.Helper()
		pkgs, err := packages.Load(&packages.Config{
			Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
				packages.NeedTypes | packages.NeedTypesInfo | packages.NeedDeps |
				packages.NeedImports | packages.NeedModule,
			Dir:        dir,
			BuildFlags: flags,
		}, pattern)
		if err != nil {
			t.Fatalf("packages.Load(%s): %v", pattern, err)
		}
		for _, p := range pkgs {
			if len(p.Errors) > 0 {
				t.Fatalf("package %s error: %v", p.PkgPath, p.Errors[0])
			}
		}
		return pkgs
	}

	mainFlags := []string{"-tags=chibiten_md,chibiten_scd,chibiten_console,chibiten_target_scd,chibiten_cpu_m68k,chibiten_cpu_main68k,chibiten_scd_dual_main"}
	subFlags := []string{"-tags=chibiten_scd_sub,chibiten_console,chibiten_target_scd,chibiten_cpu_sub68k,chibiten_scd_dual_sub"}

	mainPkgs := load(mainFlags, "./view")
	subPkgs := load(subFlags, "./sim")

	// 1. Validate FrameState discovery and layout identically across Main-68K & Sub-68K.
	mainFT, _, err := checker.FindSegaCDFrameStateType(mainPkgs)
	if err != nil || mainFT == nil {
		t.Fatalf("FindSegaCDFrameStateType(view) = (%v, %v)", mainFT, err)
	}
	subFT, _, err := checker.FindSegaCDFrameStateType(subPkgs)
	if err != nil || subFT == nil {
		t.Fatalf("FindSegaCDFrameStateType(sim) = (%v, %v)", subFT, err)
	}
	mainLayout, err := checker.CheckFrameStateType(mainFT, 0)
	if err != nil {
		t.Fatalf("CheckFrameStateType(main): %v", err)
	}
	subLayout, err := checker.CheckFrameStateType(subFT, 0)
	if err != nil {
		t.Fatalf("CheckFrameStateType(sub): %v", err)
	}
	if mainLayout.Size != subLayout.Size || mainLayout.Size != 12 {
		t.Fatalf("FrameState size mismatch: main=%d sub=%d want=12", mainLayout.Size, subLayout.Size)
	}

	// 2. Strict Hardware Go check + IR lower + 68000 codegen + WRAM link for Main-68K (./view).
	mainChk, err := checker.CheckPackages(checker.Config{
		Dir:        dir,
		BuildFlags: mainFlags,
		WRAMBudget: rom.SegaCDInitialSSP - rom.SegaCDWRAMDataStart,
	}, mainPkgs)
	if err != nil {
		t.Fatalf("checker.CheckPackages(view) failed:\n%v", err)
	}
	mainProg, err := ir.LowerPackages(ir.LowerConfig{
		Target:        "segacd",
		Dir:           dir,
		BuildFlags:    mainFlags,
		DirectiveBake: mainChk.DirectiveBake,
	}, mainPkgs)
	if err != nil {
		t.Fatalf("ir.LowerPackages(view): %v", err)
	}
	mainProg.Units[0].OptimizeForSize = true
	if err := ir.OptimizeProgram(mainProg); err != nil {
		t.Fatalf("ir.OptimizeProgram(view): %v", err)
	}
	mainCU, err := m68k.CompileUnit(mainProg.Units[0])
	if err != nil {
		t.Fatalf("m68k.CompileUnit(view): %v", err)
	}
	mainBin, err := rom.BuildSegaCDMainWRAMBinary(rom.SegaCDMainConfig{Unit: mainCU})
	if err != nil {
		t.Fatalf("rom.BuildSegaCDMainWRAMBinary(view): %v", err)
	}
	t.Logf("Dual-CPU minimal MAIN.BIN (WRAM): %d B (budget 62848 B)", len(mainBin))

	// 3. Strict Hardware Go check + IR lower + 68000 codegen + PRG-RAM link for Sub-68K (./sim).
	subChk, err := checker.CheckPackages(checker.Config{
		Dir:        dir,
		BuildFlags: subFlags,
		WRAMBudget: checker.DefaultSegaCDSubPRGRAMBudget,
	}, subPkgs)
	if err != nil {
		t.Fatalf("checker.CheckPackages(sim) failed:\n%v", err)
	}
	subProg, err := ir.LowerPackages(ir.LowerConfig{
		Target:        "sub68k",
		Dir:           dir,
		BuildFlags:    subFlags,
		DirectiveBake: subChk.DirectiveBake,
	}, subPkgs)
	if err != nil {
		t.Fatalf("ir.LowerPackages(sim): %v", err)
	}
	if err := ir.OptimizeProgram(subProg); err != nil {
		t.Fatalf("ir.OptimizeProgram(sim): %v", err)
	}
	subCU, err := m68k.CompileUnit(subProg.Units[0])
	if err != nil {
		t.Fatalf("m68k.CompileUnit(sim): %v", err)
	}
	subBin, subStats, err := rom.BuildSegaCDSubBinary(rom.SegaCDSubConfig{Unit: subCU})
	if err != nil {
		t.Fatalf("rom.BuildSegaCDSubBinary(sim): %v", err)
	}
	t.Logf("Dual-CPU minimal SUB.BIN (PRG-RAM): %d B, Total=%d B, CacheBase=0x%X, CacheCap=%d B",
		len(subBin), subStats.TotalBytes, subStats.CacheBase, subStats.CacheCapacity)

	// 4. Package bootable Dual-CPU ISO with MAIN.BIN + SUB.BIN + Dual-CPU Boot SP.
	iso, err := rom.BuildSegaCDISO(rom.SegaCDConfig{
		Title:       "DUAL DEMO",
		MainProgram: mainBin,
		SubBin:      subBin,
	})
	if err != nil {
		t.Fatalf("rom.BuildSegaCDISO: %v", err)
	}
	if !bytes.Contains(iso, []byte("MAIN.BIN;1")) || !bytes.Contains(iso, []byte("SUB.BIN;1")) {
		t.Fatal("Dual-CPU ISO missing MAIN.BIN or SUB.BIN")
	}
}

func TestDualCPUCompileRejectsNonFlatFrameState(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	repoRoot := filepath.Dir(wd)

	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/baddemo\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + repoRoot + "\n",
		"shared/frame.go": `package shared

type BadFrame struct {
	Tick uint16
	Name string
}
`,
		"sim/main.go": `//go:build chibiten_scd_sub

package main

import (
	"example.com/baddemo/shared"
	"github.com/danicat/chibiten/segacd"
)

type badSim struct{}

func (b *badSim) Init(*segacd.SubContext) error { return nil }
func (b *badSim) Update(*segacd.SubContext, segacd.InputSnapshot, *shared.BadFrame) error {
	return nil
}

var app badSim

func main() {
	_ = segacd.RunSub(&app, segacd.Config{})
}
`,
	}
	for rel, content := range files {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", full, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}

	subFlags := []string{"-tags=chibiten_scd_sub,chibiten_console,chibiten_target_scd,chibiten_cpu_sub68k,chibiten_scd_dual_sub"}
	subPkgs, err := packages.Load(&packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedDeps |
			packages.NeedImports | packages.NeedModule,
		Dir:        dir,
		BuildFlags: subFlags,
	}, "./sim")
	if err != nil {
		t.Fatalf("packages.Load: %v", err)
	}
	_, err = checker.CheckPackages(checker.Config{
		Dir:        dir,
		BuildFlags: subFlags,
		WRAMBudget: checker.DefaultSegaCDSubPRGRAMBudget,
	}, subPkgs)
	if err == nil {
		t.Fatal("expected checker.CheckPackages to reject non-flat FrameState with CHB040")
	}
	if !strings.Contains(err.Error(), "CHB040") {
		t.Fatalf("expected CHB040 diagnostic, got:\n%v", err)
	}
}

func TestMemoryPlanMirroredCSB2MOffsetAlignment(t *testing.T) {
	// Regression P1-S10: MirroredCSB2MOffset must equal MirroredCSBOffset whenever
	// CanSwitch1M is true — whether starting in Mode1M or Mode2M, and both when ASIC
	// fits below MirroredCSBOffset and when ASIC must relocate to $20000..$3FFFF.
	for _, stampsBytes := range []uint32{65536, 98304} {
		plan := MemoryPlan{
			TileStageBytes:   8192,
			MirroredCSBBytes: 32768,
			ASICStampsBytes:  stampsBytes,
			ASICViewportW:    256,
			ASICViewportH:    160,
		}
		for _, startMode := range []WordRAMMode{Mode1M, Mode2M} {
			res, err := plan.ResolveForMode(startMode, 256)
			if err != nil {
				t.Fatalf("ResolveForMode(stamps=%d, mode=%v): %v", stampsBytes, startMode, err)
			}
			if !res.CanSwitch1M {
				t.Fatalf("stamps=%d mode=%v: expected CanSwitch1M == true", stampsBytes, startMode)
			}
			if res.MirroredCSB2MOffset != res.MirroredCSBOffset {
				t.Fatalf("stamps=%d mode=%v: MirroredCSB2MOffset=0x%X != MirroredCSBOffset=0x%X",
					stampsBytes, startMode, res.MirroredCSB2MOffset, res.MirroredCSBOffset)
			}
			if res.ASICStampsOffset%AlignASICStampBytes != 0 {
				t.Fatalf("stamps=%d mode=%v: ASICStampsOffset 0x%X not 512B-aligned", stampsBytes, startMode, res.ASICStampsOffset)
			}
			asicEnd := res.ASICImageOffset + res.ASICImageSize
			csbEnd := res.MirroredCSB2MOffset + res.MirroredCSBSize
			disjoint := asicEnd <= res.MirroredCSB2MOffset || res.ASICStampsOffset >= csbEnd
			if !disjoint {
				t.Fatalf("stamps=%d mode=%v: ASIC [0x%X..0x%X) overlaps MirroredCSB [0x%X..0x%X)",
					stampsBytes, startMode, res.ASICStampsOffset, asicEnd, res.MirroredCSB2MOffset, csbEnd)
			}
			if stampsBytes == 98304 && res.ASICStampsOffset != WordRAM1MBankBytes {
				t.Fatalf("stamps=%d mode=%v: expected ASIC relocated to 0x%X, got 0x%X",
					stampsBytes, startMode, WordRAM1MBankBytes, res.ASICStampsOffset)
			}
		}
	}
}

func TestHeadlessRunner_Mode2MLockstepFrameZeroAndClearCSB(t *testing.T) {
	// Regression P1-S6 / P1-S10: Mode 2M must draw Frame 0 cleanly (never dropped),
	// preserve TileStage >= 64 KB without uint16 wrap, and clear MirroredCSB across both banks.
	sub := &testSubApp{
		initCSB:    "CSB_INIT_DATA",
		stageTiles: true,
	}
	main := &testMainApp{}
	runner, err := NewHeadlessRunner[testFrame](sub, main, Config{
		Mode:     Mode2M,
		Lockstep: false,
		Plan: MemoryPlan{
			TileStageBytes:   70000, // > 64 KB (tests uint32 TileStageUsed, no uint16 wrap)
			MirroredCSBBytes: 64,
		},
	})
	if err != nil {
		t.Fatalf("NewHeadlessRunner(Mode2M): %v", err)
	}
	if err := runner.Step(BtnRight, 0); err != nil {
		t.Fatalf("Step 0: %v", err)
	}
	if len(main.drawn) != 1 || main.drawn[0].Tick != 1 {
		t.Fatalf("Mode2M Frame 0 dropped or desynced: drawn=%+v", main.drawn)
	}
	if len(main.tilesSeen) != 1 || len(main.tilesSeen[0]) != 4 || main.tilesSeen[0][0] != 1 {
		t.Fatalf("Mode2M Frame 0 TileStage mismatch: %q", main.tilesSeen)
	}

	// Clearing MirroredCSB with nil/empty must clear both banks cleanly.
	if err := runner.eng.subCtx.WriteMirroredCSB(nil); err != nil {
		t.Fatalf("WriteMirroredCSB(nil): %v", err)
	}
	if err := runner.Step(0, 0); err != nil {
		t.Fatalf("Step 1: %v", err)
	}
	if main.csbSeen[1] != "" {
		t.Fatalf("MirroredCSB after WriteMirroredCSB(nil) = %q, want empty", main.csbSeen[1])
	}
}

type csbSwapSubApp struct {
	bankA   string
	bankB   string
	tick    uint16
	swapped bool
}

func (s *csbSwapSubApp) Init(ctx *SubContext) error {
	return ctx.WriteMirroredCSBString(s.bankA)
}

func (s *csbSwapSubApp) Update(ctx *SubContext, _ InputSnapshot, out *testFrame) error {
	s.tick++
	out.Tick = s.tick
	if s.tick == 2 {
		ctx.QueueAudioCue(1, 0)
	}
	if s.tick == 5 && !s.swapped {
		s.swapped = true
		if err := ctx.WriteMirroredCSBString(s.bankB); err != nil {
			return err
		}
		ctx.QueueAudioCue(2, 1)
	}
	return nil
}

type csbSwapMainApp struct {
	started     bool
	swapped     bool
	playingPost bool
}

func (m *csbSwapMainApp) Init(_ *MainContext) error { return nil }

func (m *csbSwapMainApp) Draw(ctx *MainContext, _ *testFrame) {
	cue, ok := ctx.AudioCue()
	if !ok {
		return
	}
	switch cue.Cmd {
	case 1:
		if !m.started {
			m.started = true
			csb.Start(ctx.MirroredCSB())
			csb.PlayBGM(0)
		}
	case 2:
		csb.SwapBank(ctx.MirroredCSB())
		csb.PlayBGM(uint8(cue.Arg))
		m.swapped = true
		m.playingPost = csb.PlayingBGM()
	}
}

func TestHeadlessRunner_DualCPUSoundBankSwapInDraw(t *testing.T) {
	brassSpec, _ := csb.LookupFMPreset("ym2612_brass")
	bassSpec, _ := csb.LookupFMPreset("ym2612_slap_bass")
	patchA := csb.PackFMPatch("lead", brassSpec.Alg, brassSpec.FB, 0xC0, 0, 0, brassSpec.Ops, 0xFF)
	patchB := csb.PackFMPatch("bass", bassSpec.Alg, bassSpec.FB, 0xC0, 0, 0, bassSpec.Ops, 0xFF)

	rawA, err := (&csb.Bank{
		Flags:     csb.FlagOPN8MHz,
		FMPatches: []csb.FMPatch{patchA},
		Songs: []csb.Song{{
			Name:         "act1",
			ClockMode:    csb.ClockTimerB,
			TimerB:       200,
			TickDiv:      1,
			BPM:          120,
			TicksPerBeat: 12,
			Tracks: [csb.ChannelCount][]byte{
				0: {csb.OpSetPatch, 0, csb.OpSetVol, 110, csb.OpDurMin + 3, 48, 52, csb.OpLoop, 0xFB, 0xFF},
			},
		}},
	}).Encode()
	if err != nil {
		t.Fatalf("encode bankA: %v", err)
	}
	rawB, err := (&csb.Bank{
		Flags:     csb.FlagOPN8MHz,
		FMPatches: []csb.FMPatch{patchB},
		Songs: []csb.Song{
			{
				Name:         "act2_a",
				ClockMode:    csb.ClockTimerB,
				TimerB:       200,
				TickDiv:      1,
				BPM:          126,
				TicksPerBeat: 12,
				Tracks: [csb.ChannelCount][]byte{
					0: {csb.OpSetPatch, 0, csb.OpSetVol, 110, csb.OpDurMin + 3, 53, 57, csb.OpLoop, 0xFB, 0xFF},
				},
			},
			{
				Name:         "act2_b",
				ClockMode:    csb.ClockTimerB,
				TimerB:       195,
				TickDiv:      1,
				BPM:          146,
				TicksPerBeat: 12,
				Tracks: [csb.ChannelCount][]byte{
					1: {csb.OpSetPatch, 0, csb.OpSetVol, 115, csb.OpDurMin + 2, 60, 63, csb.OpLoop, 0xFB, 0xFF},
				},
			},
		},
	}).Encode()
	if err != nil {
		t.Fatalf("encode bankB: %v", err)
	}

	for _, lockstep := range []bool{false, true} {
		name := "Pipelined1M1M"
		if lockstep {
			name = "Lockstep1M1M"
		}
		t.Run(name, func(t *testing.T) {
			t.Cleanup(csb.Stop)
			sub := &csbSwapSubApp{bankA: string(rawA), bankB: string(rawB)}
			main := &csbSwapMainApp{}
			runner, err := NewHeadlessRunner[testFrame](sub, main, Config{
				Mode:     Mode1M,
				Lockstep: lockstep,
				Plan: MemoryPlan{
					MirroredCSBBytes: 4096,
				},
			})
			if err != nil {
				t.Fatalf("NewHeadlessRunner: %v", err)
			}
			runner.SetAudioSynthesis(false)
			runner.SetVideoRender(false)

			for f := 0; f < 10; f++ {
				if err := runner.Step(0, 0); err != nil {
					t.Fatalf("Step %d: %v", f, err)
				}
			}
			if !main.started || !main.swapped {
				t.Fatalf("expected Draw to start and swap CSB bank (started=%v swapped=%v)", main.started, main.swapped)
			}
			if !main.playingPost {
				t.Fatalf("expected Bank B song 1 to be playing immediately after csb.SwapBank in Draw")
			}
			csb.StopAllSync()
			if csb.PlayingBGM() {
				t.Fatalf("expected csb.StopAllSync to silence active BGM")
			}
		})
	}
}

type csbSwap2MReturnSubApp struct {
	bankA       string
	bankB       string
	tick        uint16
	entered2M   bool
	requested1M bool
	swapped     bool
}

func (s *csbSwap2MReturnSubApp) Init(ctx *SubContext) error {
	return ctx.WriteMirroredCSBString(s.bankA)
}

func (s *csbSwap2MReturnSubApp) Update(ctx *SubContext, _ InputSnapshot, out *testFrame) error {
	s.tick++
	out.Tick = s.tick
	out.ModeMarker = uint8(ctx.Mode())
	if s.tick == 2 {
		ctx.QueueAudioCue(1, 0)
	}
	if s.tick == 4 && !s.entered2M {
		s.entered2M = true
		if err := ctx.RequestMode2M(); err != nil {
			return err
		}
	}
	if ctx.Mode() == Mode2M && !s.requested1M {
		s.requested1M = true
		ctx.RequestMode1M()
	} else if s.requested1M && ctx.Mode() == Mode1M && !s.swapped {
		// 2M -> 1M return frame: update MirroredCSB and swap BGM in Draw.
		s.swapped = true
		if err := ctx.WriteMirroredCSBString(s.bankB); err != nil {
			return err
		}
		ctx.QueueAudioCue(2, 1)
	}
	return nil
}

type csbSwap2MReturnMainApp struct {
	started          bool
	swapped          bool
	swappedAtFrame   int
	drawnTicks       []uint16
	csbAfterSwap     []string
	playingAfterSwap []bool
}

func (m *csbSwap2MReturnMainApp) Init(_ *MainContext) error { return nil }

func (m *csbSwap2MReturnMainApp) Draw(ctx *MainContext, f *testFrame) {
	m.drawnTicks = append(m.drawnTicks, f.Tick)
	if cue, ok := ctx.AudioCue(); ok {
		switch cue.Cmd {
		case 1:
			if !m.started {
				m.started = true
				csb.Start(ctx.MirroredCSB())
				csb.PlayBGM(0)
			}
		case 2:
			csb.SwapBank(ctx.MirroredCSB())
			csb.PlayBGM(uint8(cue.Arg))
			m.swapped = true
			m.swappedAtFrame = len(m.drawnTicks) - 1
		}
	}
	if m.swapped {
		m.csbAfterSwap = append(m.csbAfterSwap, ctx.MirroredCSB())
		m.playingAfterSwap = append(m.playingAfterSwap, csb.PlayingBGM())
	}
}

func TestHeadlessRunner_DualCPUSoundBankSwapOn2MTo1MReturn(t *testing.T) {
	brassSpec, _ := csb.LookupFMPreset("ym2612_brass")
	bassSpec, _ := csb.LookupFMPreset("ym2612_slap_bass")
	patchA := csb.PackFMPatch("lead", brassSpec.Alg, brassSpec.FB, 0xC0, 0, 0, brassSpec.Ops, 0xFF)
	patchB := csb.PackFMPatch("bass", bassSpec.Alg, bassSpec.FB, 0xC0, 0, 0, bassSpec.Ops, 0xFF)

	rawA, err := (&csb.Bank{
		Flags:     csb.FlagOPN8MHz,
		FMPatches: []csb.FMPatch{patchA},
		Songs: []csb.Song{{
			Name:         "act1",
			ClockMode:    csb.ClockTimerB,
			TimerB:       200,
			TickDiv:      1,
			BPM:          120,
			TicksPerBeat: 12,
			Tracks: [csb.ChannelCount][]byte{
				0: {csb.OpSetPatch, 0, csb.OpSetVol, 110, csb.OpDurMin + 3, 48, 52, csb.OpLoop, 0xFB, 0xFF},
			},
		}},
	}).Encode()
	if err != nil {
		t.Fatalf("encode bankA: %v", err)
	}
	rawB, err := (&csb.Bank{
		Flags:     csb.FlagOPN8MHz,
		FMPatches: []csb.FMPatch{patchB},
		Songs: []csb.Song{
			{
				Name:         "act2_a",
				ClockMode:    csb.ClockTimerB,
				TimerB:       200,
				TickDiv:      1,
				BPM:          126,
				TicksPerBeat: 12,
				Tracks: [csb.ChannelCount][]byte{
					0: {csb.OpSetPatch, 0, csb.OpSetVol, 110, csb.OpDurMin + 3, 53, 57, csb.OpLoop, 0xFB, 0xFF},
				},
			},
			{
				Name:         "act2_b",
				ClockMode:    csb.ClockTimerB,
				TimerB:       195,
				TickDiv:      1,
				BPM:          146,
				TicksPerBeat: 12,
				Tracks: [csb.ChannelCount][]byte{
					1: {csb.OpSetPatch, 0, csb.OpSetVol, 115, csb.OpDurMin + 2, 60, 63, csb.OpLoop, 0xFB, 0xFF},
				},
			},
		},
	}).Encode()
	if err != nil {
		t.Fatalf("encode bankB: %v", err)
	}

	for _, lockstep := range []bool{false, true} {
		name := "Pipelined1M1M"
		if lockstep {
			name = "Lockstep1M1M"
		}
		t.Run(name, func(t *testing.T) {
			t.Cleanup(csb.Stop)
			sub := &csbSwap2MReturnSubApp{bankA: string(rawA), bankB: string(rawB)}
			main := &csbSwap2MReturnMainApp{}
			runner, err := NewHeadlessRunner[testFrame](sub, main, Config{
				Mode:     Mode1M,
				Lockstep: lockstep,
				Plan: MemoryPlan{
					MirroredCSBBytes: 4096,
				},
			})
			if err != nil {
				t.Fatalf("NewHeadlessRunner: %v", err)
			}
			runner.SetAudioSynthesis(false)
			runner.SetVideoRender(false)

			for f := 0; f < 14; f++ {
				if err := runner.Step(0, 0); err != nil {
					t.Fatalf("Step %d: %v", f, err)
				}
			}
			if !main.started || !main.swapped {
				t.Fatalf("expected Draw to start and swap CSB on 2M->1M return (started=%v swapped=%v)", main.started, main.swapped)
			}
			if len(main.csbAfterSwap) < 5 {
				t.Fatalf("expected at least 5 frames after 2M->1M swap, got %d", len(main.csbAfterSwap))
			}
			for i, got := range main.csbAfterSwap {
				if got != string(rawB) {
					t.Fatalf("post-swap frame +%d MirroredCSB mismatch (len=%d, want %d)", i, len(got), len(rawB))
				}
			}
			for i, playing := range main.playingAfterSwap {
				if !playing {
					t.Fatalf("post-swap frame +%d silenced BGM unexpectedly (playingAfterSwap=%v)", i, main.playingAfterSwap)
				}
			}
			for i := 1; i < len(main.drawnTicks); i++ {
				if main.drawnTicks[i] < main.drawnTicks[i-1] {
					t.Fatalf("stale FrameState tick at frame %d: %v", i, main.drawnTicks)
				}
				if lockstep && main.drawnTicks[i] != main.drawnTicks[i-1]+1 {
					t.Fatalf("Lockstep tick not strictly +1 at frame %d: %v", i, main.drawnTicks)
				}
			}
		})
	}
}
