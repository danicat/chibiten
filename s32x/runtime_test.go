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

//go:build !chibiten_console

package s32x

import (
	"bytes"
	"errors"
	"testing"
)

type testFrameState struct {
	Tick       uint32
	UpperColor uint8
	LowerColor uint8
	PadMask    uint16
}

type testMainApp struct {
	inited      bool
	drawSaw     []testFrameState
	dreqPayload []byte
	lastSum     uint16
}

func (a *testMainApp) Init(ctx *MainContext) error {
	a.inited = true
	return nil
}

func (a *testMainApp) Update(ctx *MainContext, in InputSnapshot, out *testFrameState) error {
	seq := ctx.FrameSeq()
	out.Tick = seq
	out.UpperColor = uint8(1 + (seq & 7))
	out.LowerColor = uint8(16 + (seq & 7))
	out.PadMask = uint16(in.Pad0)
	ctx.WritePayload(0, uint16(seq*10))
	if len(a.dreqPayload) > 0 {
		sum, err := ctx.StreamDREQ(a.dreqPayload)
		if err != nil {
			return err
		}
		a.lastSum = sum
	}
	return nil
}

func (a *testMainApp) Draw(ctx *MainContext, frame *testFrameState) {
	a.drawSaw = append(a.drawSaw, *frame)
	// Mutate our copy to prove it cannot leak back to LastFrame or other CPUs.
	frame.Tick = 0xDEADBEEF
}

type testMasterApp struct {
	sawFrames   []testFrameState
	sawPayload0 []uint16
	sawDREQ     [][]byte
}

func (a *testMasterApp) Init(ctx *MasterContext) error {
	if surf := ctx.Surface(); surf != nil {
		for i := uint8(1); i < 32; i++ {
			surf.SetPaletteColor(i, PackColor(i, 31-i, (i*3)&31, false))
		}
		surf.FlushPalette()
	}
	return nil
}

func (a *testMasterApp) Render(ctx *MasterContext, frame *testFrameState) error {
	a.sawFrames = append(a.sawFrames, *frame)
	a.sawPayload0 = append(a.sawPayload0, ctx.ReadPayload(0))
	if d := ctx.DREQData(); len(d) > 0 {
		a.sawDREQ = append(a.sawDREQ, d)
	}
	// Render upper half (y = 0..111) if surface is configured.
	ctx.DispatchSlave()
	ctx.DispatchSlave() // idempotent
	if surf := ctx.Surface(); surf != nil {
		for y := 0; y < surf.Height()/2; y++ {
			for x := 0; x < surf.Width(); x++ {
				surf.SetPixel8(x, y, frame.UpperColor)
			}
		}
	}
	// Intentionally corrupt our FrameState copy to verify isolation from Slave & Main.Draw!
	frame.Tick = 0x11111111
	frame.UpperColor = 0xFF
	frame.LowerColor = 0xFF
	return nil
}

type testSlaveApp struct {
	sawFrames []testFrameState
	sawJobs   []uint16
}

func (a *testSlaveApp) Init(ctx *SlaveContext) error { return nil }

func (a *testSlaveApp) Render(ctx *SlaveContext, frame *testFrameState) error {
	a.sawFrames = append(a.sawFrames, *frame)
	a.sawJobs = append(a.sawJobs, ctx.JobToken())
	// Render lower half (y = 112..223) if surface is configured.
	if surf := ctx.Surface(); surf != nil {
		for y := surf.Height() / 2; y < surf.Height(); y++ {
			for x := 0; x < surf.Width(); x++ {
				surf.SetPixel8(x, y, frame.LowerColor)
			}
		}
	}
	// Intentionally corrupt our FrameState copy to verify isolation from Main.Draw & LastFrame!
	frame.Tick = 0x22222222
	frame.LowerColor = 0xEE
	return nil
}

func TestHeadlessRunnerFrameStateIsolationCOMMAndDREQ(t *testing.T) {
	mainApp := &testMainApp{dreqPayload: []byte{0xDE, 0xAD, 0xBE, 0xEF, 0xCA, 0xFE}}
	masterApp := &testMasterApp{}
	slaveApp := &testSlaveApp{}

	runner, err := NewHeadlessRunner(Config{
		Plan: MemoryPlan{
			MasterStackBytes: 4096,
			SlaveStackBytes:  4096,
			DMARingBytes:     256,
		},
		Surface: SurfaceConfig{
			Mode:     ModePacked8,
			Width:    320,
			Height:   224,
			Priority: true,
		},
	}, mainApp, masterApp, slaveApp)
	if err != nil {
		t.Fatalf("NewHeadlessRunner: %v", err)
	}
	defer runner.Close()

	for i := 1; i <= 3; i++ {
		if err := runner.Step(BtnA|BtnRight, 0); err != nil {
			t.Fatalf("Step(%d): %v", i, err)
		}
		// Verify FrameState value-copy isolation across Master, Slave, Main.Draw, and LastFrame.
		wantTick := uint32(i)
		wantUpper := uint8(1 + (wantTick & 7))
		wantLower := uint8(16 + (wantTick & 7))

		if got := masterApp.sawFrames[i-1]; got.Tick != wantTick || got.UpperColor != wantUpper || got.LowerColor != wantLower {
			t.Fatalf("frame %d Master saw %+v, want tick=%d upper=%d lower=%d", i, got, wantTick, wantUpper, wantLower)
		}
		if got := slaveApp.sawFrames[i-1]; got.Tick != wantTick || got.UpperColor != wantUpper || got.LowerColor != wantLower {
			t.Fatalf("frame %d Slave saw %+v (Master mutation leaked!), want tick=%d upper=%d lower=%d", i, got, wantTick, wantUpper, wantLower)
		}
		if got := mainApp.drawSaw[i-1]; got.Tick != wantTick || got.UpperColor != wantUpper || got.LowerColor != wantLower {
			t.Fatalf("frame %d Main.Draw saw %+v (SH-2 mutation leaked!), want tick=%d", i, got, wantTick)
		}
		if got := runner.LastFrame(); got.Tick != wantTick {
			t.Fatalf("frame %d LastFrame.Tick = %d, want %d", i, got.Tick, wantTick)
		}
		if masterApp.sawPayload0[i-1] != uint16(i*10) {
			t.Fatalf("frame %d COMM4 payload = %d, want %d", i, masterApp.sawPayload0[i-1], i*10)
		}
		if !bytes.Equal(masterApp.sawDREQ[i-1], mainApp.dreqPayload) {
			t.Fatalf("frame %d DREQ payload = % X, want % X", i, masterApp.sawDREQ[i-1], mainApp.dreqPayload)
		}
	}

	comm := runner.COMMSnapshot()
	if comm[0] != 3 || comm[1] != 3 || comm[2] != 3 || comm[3] != 3 {
		t.Fatalf("COMM0..3 = %v, want [3 3 3 3]", comm[:4])
	}
	intm, ints := runner.DoorbellCounts()
	if intm != 3 || ints != 3 {
		t.Fatalf("doorbells (INTM=%d, INTS=%d), want (3, 3)", intm, ints)
	}
	if runner.DREQTransferCount() != 3 {
		t.Fatalf("DREQTransferCount = %d, want 3", runner.DREQTransferCount())
	}

	// Verify split-band framebuffer pixels (upper half from Master, lower half from Slave).
	surf := runner.Surface()
	if got := surf.sv.ReadFB8(LineTableBytes + 10*320 + 50); got != uint8(1+(3&7)) {
		t.Fatalf("upper band pixel = %d, want %d", got, 1+(3&7))
	}
	if got := surf.sv.ReadFB8(LineTableBytes + 150*320 + 50); got != uint8(16+(3&7)) {
		t.Fatalf("lower band pixel = %d, want %d", got, 16+(3&7))
	}
}

func TestHeadlessRunnerRejectsNonFlatFrameStateAndOverrun(t *testing.T) {
	type badFrame struct {
		Ptr *int
	}
	if _, _, err := sh2SizeOfReflect(nil); err == nil {
		t.Fatal("expected error for nil FrameState type")
	}

	mainApp := &testMainApp{}
	masterApp := &testMasterApp{}
	slaveApp := &testSlaveApp{}

	// MemoryPlan SDRAM overrun must fail immediately at NewHeadlessRunner.
	_, err := NewHeadlessRunner(Config{
		Plan: MemoryPlan{
			MasterBSSBytes: 200 * 1024,
			SlaveBSSBytes:  100 * 1024,
		},
	}, mainApp, masterApp, slaveApp)
	if !errors.Is(err, ErrSDRAMOverflow) {
		t.Fatalf("expected ErrSDRAMOverflow, got %v", err)
	}

	// DREQ payload exceeding DMARingBytes must fail with ErrDREQStreamOverflow.
	overMain := &testMainApp{dreqPayload: make([]byte, 64)}
	runner, err := NewHeadlessRunner(Config{
		Plan: MemoryPlan{DMARingBytes: 16},
	}, overMain, masterApp, slaveApp)
	if err != nil {
		t.Fatalf("NewHeadlessRunner: %v", err)
	}
	defer runner.Close()
	if err := runner.Step(0, 0); !errors.Is(err, ErrMainUpdateFailed) {
		t.Fatalf("expected ErrMainUpdateFailed wrapping ErrDREQStreamOverflow, got %v", err)
	}

	// Ensure badFrame is rejected by sh2SizeOfReflect.
	var bf badFrame
	_ = bf
	_, err = NewHeadlessRunner[badFrame](Config{}, nil, nil, nil)
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig, got %v", err)
	}
}

func TestCOMMTokenWraparoundNeverRepeats(t *testing.T) {
	// Verify nextCOMMToken never emits 0 or repeats consecutive values across
	// more than a full 16-bit cycle.
	var tok uint16
	for i := 0; i < 70000; i++ {
		next := nextCOMMToken(tok)
		if next == 0 {
			t.Fatalf("iteration %d: nextCOMMToken(%d) returned 0", i, tok)
		}
		if next == tok {
			t.Fatalf("iteration %d: consecutive COMM token repeated: %d", i, next)
		}
		tok = next
	}

	// Verify HeadlessRunner advances COMM tokens cleanly across the 65535 -> 65536 -> 65537
	// boundary without repeating token 1.
	mainApp := &testMainApp{}
	masterApp := &testMasterApp{}
	slaveApp := &testSlaveApp{}

	runner, err := NewHeadlessRunner(Config{
		Plan: MemoryPlan{
			MasterStackBytes: 4096,
			SlaveStackBytes:  4096,
		},
	}, mainApp, masterApp, slaveApp)
	if err != nil {
		t.Fatalf("NewHeadlessRunner: %v", err)
	}
	defer runner.Close()

	runner.frameSeq = 65534
	runner.commToken = 65534

	wantTokens := []uint16{65535, 1, 2, 3}
	var prev uint16
	for i, want := range wantTokens {
		if err := runner.Step(0, 0); err != nil {
			t.Fatalf("Step %d (frame %d): %v", i, runner.FrameSeq(), err)
		}
		comm := runner.COMMSnapshot()
		for slot := 0; slot < 4; slot++ {
			if comm[slot] != want {
				t.Fatalf("frame %d COMM%d = %d, want %d", runner.FrameSeq(), slot, comm[slot], want)
			}
		}
		if slaveApp.sawJobs[i] != want {
			t.Fatalf("frame %d Slave jobToken = %d, want %d", runner.FrameSeq(), slaveApp.sawJobs[i], want)
		}
		if comm[0] == 0 || comm[0] == prev {
			t.Fatalf("frame %d invalid/repeated COMM token %d (prev %d)", runner.FrameSeq(), comm[0], prev)
		}
		prev = comm[0]
	}
}
