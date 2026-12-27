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

//go:build !chibiten_md && !chibiten_z80

package z80_test

import (
	"encoding/binary"
	"io"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/danicat/chibiten/hw/z80"
	"github.com/danicat/chibiten/internal/engine"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

const (
	testMBHead      uint8 = 0x00
	testMBTail      uint8 = 0x01
	testMBStatus    uint8 = 0x03
	testMBQueueBase uint8 = 0x10
	testMBQueueMask uint8 = 0x07
)

// TestDesktopMailboxConcurrentRingBufferBursts verifies that concurrent host PutByte/GetByte
// bursts against worker LoadByte/StoreByte across the 8-entry lock-free .csb ring queue
// (0x1F00..0x1FFF) are 100% FIFO-accurate, deadlock-free, and race-free under -race.
func TestDesktopMailboxConcurrentRingBufferBursts(t *testing.T) {
	t.Run("LockFreeProducerConsumer", func(t *testing.T) {
		z80.Stop()
		// Clear shared ring state without launching a lockstep goroutine so producer and
		// consumer hammer PutByte/GetByte vs LoadByte/StoreByte concurrently across OS threads.
		for i := 0; i < 64; i++ {
			z80.StoreByte(uint8(i), 0)
		}

		const totalCmds = 512
		var consumed [totalCmds][4]uint8
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			got := 0
			for got < totalCmds {
				tail := z80.LoadByte(testMBTail) & testMBQueueMask
				head := z80.LoadByte(testMBHead) & testMBQueueMask
				if tail == head {
					continue
				}
				base := testMBQueueBase + tail*4
				consumed[got] = [4]uint8{
					z80.LoadByte(base + 0),
					z80.LoadByte(base + 1),
					z80.LoadByte(base + 2),
					z80.LoadByte(base + 3),
				}
				got++
				z80.StoreByte(testMBTail, (tail+1)&testMBQueueMask)
				z80.StoreByte(testMBStatus, uint8(got))
			}
		}()

		for i := 0; i < totalCmds; i++ {
			head := z80.GetByte(testMBHead) & testMBQueueMask
			next := (head + 1) & testMBQueueMask
			for (z80.GetByte(testMBTail) & testMBQueueMask) == next {
				// Spin until consumer frees a slot.
			}
			base := testMBQueueBase + head*4
			z80.PutByte(base+0, uint8((i%9)+1))
			z80.PutByte(base+1, uint8(i&0xFF))
			z80.PutByte(base+2, uint8((i>>8)&0xFF))
			z80.PutByte(base+3, uint8((i*7)&0xFF))
			z80.PutByte(testMBHead, next)
		}

		wg.Wait()
		for i := 0; i < totalCmds; i++ {
			want := [4]uint8{
				uint8((i % 9) + 1),
				uint8(i & 0xFF),
				uint8((i >> 8) & 0xFF),
				uint8((i * 7) & 0xFF),
			}
			if consumed[i] != want {
				t.Fatalf("cmd[%d] = %v, want %v", i, consumed[i], want)
			}
		}
	})

	t.Run("LockstepDoorbellBurstAndConcurrentMixer", func(t *testing.T) {
		defer z80.Stop()
		engine.ResetRawAudioState()

		var (
			mu       sync.Mutex
			received [][4]uint8
		)
		var timerTicks atomic.Int64

		worker := func() {
			var toggle uint8
			for z80.Running() {
				for {
					tail := z80.LoadByte(testMBTail) & testMBQueueMask
					head := z80.LoadByte(testMBHead) & testMBQueueMask
					if tail == head {
						break
					}
					base := testMBQueueBase + tail*4
					entry := [4]uint8{
						z80.LoadByte(base + 0),
						z80.LoadByte(base + 1),
						z80.LoadByte(base + 2),
						z80.LoadByte(base + 3),
					}
					z80.StoreByte(testMBTail, (tail+1)&testMBQueueMask)

					mu.Lock()
					received = append(received, entry)
					mu.Unlock()

					switch entry[0] {
					case 1: // Init + mark ready (timers still off initially)
						z80.StoreByte(testMBStatus, 0x01)
					case 2: // Arm high-rate Timer B (~185 Hz) + enable DAC
						z80.YMWrite(0, 0x2B, 0x80)
						z80.YMWrite(0, 0x2A, 0xC0)
						z80.YMWrite(0, 0x26, 238)
						z80.YMWrite(0, 0x27, 0x2A)
						z80.StoreByte(testMBStatus, 0x03)
					case 3: // Trigger PSG write from mailbox command
						z80.PSGWrite(0x90 | (entry[1] & 0x0F))
					}
				}
				if (z80.YMStatus() & 0x02) != 0 {
					z80.YMWrite(0, 0x27, 0x2A)
					toggle ^= 1
					if toggle != 0 {
						z80.YMWrite(0, 0x2A, 0xD0)
					} else {
						z80.YMWrite(0, 0x2A, 0x30)
					}
					timerTicks.Add(1)
				}
			}
		}

		pushCmd := func(cmd, a0, a1, a2 uint8) {
			head := z80.GetByte(testMBHead) & testMBQueueMask
			next := (head + 1) & testMBQueueMask
			base := testMBQueueBase + head*4
			z80.PutByte(base+0, cmd)
			z80.PutByte(base+1, a0)
			z80.PutByte(base+2, a1)
			z80.PutByte(base+3, a2)
			z80.PutByte(testMBHead, next)
		}

		z80.Launch(worker)

		// 1. Burst 12 commands (> 7 ring slots!) BEFORE any frame tick and while timers are off.
		// PutByte(0, nextHead) must wake the worker in lockstep so zero commands drop and status updates immediately.
		pushCmd(1, 0, 0, 0)
		if got := z80.GetByte(testMBStatus); got != 0x01 {
			t.Fatalf("status after immediate CmdInit = 0x%02X, want 0x01", got)
		}
		for i := 0; i < 11; i++ {
			pushCmd(3, uint8(i), uint8(i+1), uint8(i+2))
		}
		mu.Lock()
		initCount := len(received)
		mu.Unlock()
		if initCount != 12 {
			t.Fatalf("pre-tick 12-cmd burst received = %d, want 12", initCount)
		}

		// 2. Arm Timer B and concurrently hammer mailbox bursts + AudioMixer.StepFrame + StreamF32.Read.
		pushCmd(2, 0, 0, 0)
		if got := z80.GetByte(testMBStatus); got != 0x03 {
			t.Fatalf("status after arming timers = 0x%02X, want 0x03", got)
		}

		psg := ebitenhost.NewPSGSynth(44100)
		ym := ebitenhost.NewYM2612Synth(44100)
		mixer := ebitenhost.NewAudioMixer(psg, ym)
		stream := mixer.StreamF32()

		const (
			concurrentBurst = 64
			frames          = 30
		)
		var wg sync.WaitGroup
		wg.Add(2)

		// Host goroutine pushing mailbox command bursts concurrently with audio stepping.
		go func() {
			defer wg.Done()
			for i := 0; i < concurrentBurst; i++ {
				pushCmd(3, uint8(i&0x0F), uint8(i), 0xAA)
			}
		}()

		// Audio playback goroutine draining StreamF32 concurrently with StepFrame.
		stopReader := make(chan struct{})
		go func() {
			defer wg.Done()
			buf := make([]byte, 256*8)
			for {
				select {
				case <-stopReader:
					return
				default:
					if _, err := io.ReadFull(stream, buf); err != nil {
						return
					}
				}
			}
		}()

		for f := 0; f < frames; f++ {
			engine.SyncYM2612Desktop(ym, psg)
			mixer.StepFrame()
		}
		close(stopReader)
		wg.Wait()

		mu.Lock()
		totalRecv := len(received)
		mu.Unlock()
		wantTotal := 12 + 1 + concurrentBurst
		if totalRecv != wantTotal {
			t.Fatalf("total received ring commands = %d, want %d", totalRecv, wantTotal)
		}
		if ticks := timerTicks.Load(); ticks < int64(frames*2) {
			t.Fatalf("expected >= %d Timer B overflows across %d frames, got %d", frames*2, frames, ticks)
		}
	})
}

// TestDesktopSubFrameTimerInterleavingHighTempo proves that at > 90 Hz Timer B (~185 Hz, > 3
// overflows per 60 Hz NTSC frame), multiple Timer B overflows in a single frame are separated by
// real synthesized audio samples at their exact hardware timestamps instead of being batched at
// sample offset 0.
func TestDesktopSubFrameTimerInterleavingHighTempo(t *testing.T) {
	defer z80.Stop()
	engine.ResetRawAudioState()

	// Timer B = 238 -> periodB = 2304 * (256 - 238) = 41,472 YM2612 clock cycles (~184.95 Hz).
	// At 44,100 Hz (735 samples / 127,841 cycles), each Timer B period is ~238.44 output samples,
	// yielding ~3.08 overflows per 60 Hz frame.
	const (
		timerBVal    = 238
		periodCycles = uint32(2304) * uint32(256-timerBVal)
		expectedStep = float64(periodCycles) * 735.0 / 127841.0 // ~238.44 samples
	)

	// 1. Direct AdvanceDesktopTimersCycles sub-frame equivalence check.
	var directCount int
	var splitCount int
	runTimerCounter := func(stepFn func(cb func())) int {
		z80.Launch(func() {
			for z80.Running() {
				if z80.PendingCmd() == 1 {
					z80.YMWrite(0, 0x26, timerBVal)
					z80.YMWrite(0, 0x27, 0x2A)
					z80.AckCmd(1)
				}
				if (z80.YMStatus() & 0x02) != 0 {
					z80.YMWrite(0, 0x27, 0x2A)
				}
			}
		})
		z80.Send(1, 0)
		count := 0
		stepFn(func() { count++ })
		z80.Stop()
		return count
	}
	directCount = runTimerCounter(func(cb func()) {
		for f := 0; f < 10; f++ {
			z80.AdvanceDesktopTimers(cb)
		}
	})
	splitCount = runTimerCounter(func(cb func()) {
		slices := []uint32{11132, 11132, 11132, 11132, 11132, 11132, 11132, 11132, 11132, 11132, 11132, 5389}
		for f := 0; f < 10; f++ {
			for _, c := range slices {
				z80.AdvanceDesktopTimersCycles(c, cb)
			}
		}
	})
	if directCount != splitCount || directCount < 30 {
		t.Fatalf("10-frame ~185 Hz Timer B count mismatch: direct=%d split=%d (want >=30 and equal)", directCount, splitCount)
	}

	// 2. End-to-end audio waveform proof via both RenderPCM16 and StepFrame+StreamF32:
	// Worker flips YM2612 Ch6 DAC polarity between high (0xF0) and low (0x10) on every Timer B overflow.
	runWaveformCheck := func(t *testing.T, useStream bool) {
		t.Helper()
		engine.ResetRawAudioState()

		var overflowCount atomic.Int64
		z80.Launch(func() {
			high := true
			for z80.Running() {
				if z80.PendingCmd() == 1 {
					z80.YMWrite(1, 0xB6, 0xC0) // Enable Ch6 L+R pan (required on real YM2612 hardware)
					z80.YMWrite(0, 0x2B, 0x80) // Enable Ch6 DAC
					z80.YMWrite(0, 0x2A, 0xF0) // Start positive
					z80.YMWrite(0, 0x26, timerBVal)
					z80.YMWrite(0, 0x27, 0x2A) // Load + Enable + Reset Timer B
					z80.AckCmd(1)
				}
				if (z80.YMStatus() & 0x02) != 0 {
					z80.YMWrite(0, 0x27, 0x2A)
					high = !high
					if high {
						z80.YMWrite(0, 0x2A, 0xF0)
					} else {
						z80.YMWrite(0, 0x2A, 0x10)
					}
					overflowCount.Add(1)
				}
			}
		})
		defer z80.Stop()

		psg := ebitenhost.NewPSGSynth(44100)
		ym := ebitenhost.NewYM2612Synth(44100)
		mixer := ebitenhost.NewAudioMixer(psg, ym)
		stream := mixer.StreamF32()

		z80.Send(1, 0)

		const numFrames = 6
		const spf = 735
		left := make([]float64, numFrames*spf)
		pcm := make([]int16, spf*2)
		f32Buf := make([]byte, spf*8)

		for f := 0; f < numFrames; f++ {
			engine.SyncYM2612Desktop(ym, psg)
			if useStream {
				mixer.StepFrame()
				if _, err := io.ReadFull(stream, f32Buf); err != nil {
					t.Fatalf("StreamF32 ReadFull frame %d: %v", f, err)
				}
				for i := 0; i < spf; i++ {
					left[f*spf+i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(f32Buf[i*8 : i*8+4])))
				}
			} else {
				mixer.RenderPCM16(pcm)
				for i := 0; i < spf; i++ {
					left[f*spf+i] = float64(pcm[i*2]) / 32768.0
				}
			}
		}

		// Detect zero-crossing sign flips (with hysteresis to ignore any tiny filter startup ripple).
		var crossings []int
		const thresh = 0.02
		sign := 0
		for i, v := range left {
			if sign == 0 {
				if v > thresh {
					sign = 1
				} else if v < -thresh {
					sign = -1
				}
				continue
			}
			if sign > 0 && v < -thresh {
				crossings = append(crossings, i)
				sign = -1
			} else if sign < 0 && v > thresh {
				crossings = append(crossings, i)
				sign = 1
			}
		}

		// Expect ~18 Timer B overflows across 6 frames -> >= 15 clearly separated sign crossings,
		// including >= 2 distinct crossings strictly inside frame 0 (0 < idx < 735)!
		inFrame0 := 0
		for _, idx := range crossings {
			if idx > 50 && idx < spf-10 {
				inFrame0++
			}
		}
		if inFrame0 < 2 {
			t.Fatalf("expected >= 2 mid-frame Timer B transitions inside frame 0 (not batched at offset 0), got %d (crossings=%v, overflows=%d)",
				inFrame0, crossings, overflowCount.Load())
		}
		if len(crossings) < 15 {
			t.Fatalf("expected >= 15 separated Timer B transitions across %d frames, got %d (%v)",
				numFrames, len(crossings), crossings)
		}

		// Verify every consecutive transition spacing matches expected ~238.44 samples closely.
		for i := 1; i < len(crossings); i++ {
			gap := float64(crossings[i] - crossings[i-1])
			if math.Abs(gap-expectedStep) > 6.0 {
				t.Fatalf("crossing[%d]->[%d] gap = %.1f samples, want %.2f +/- 6.0 (crossings=%v)",
					i-1, i, gap, expectedStep, crossings)
			}
		}
	}

	t.Run("RenderPCM16", func(t *testing.T) { runWaveformCheck(t, false) })
	t.Run("StepFrameStreamF32", func(t *testing.T) { runWaveformCheck(t, true) })
}

// TestDesktopNonDoorbellPutByteDirtyWakeup verifies that host writes to non-zero shared memory
// offsets mark the desktop mailbox dirty and wake the Z80 worker on the next audio tick even when
// YM2612 timers are completely disabled (ctrl27 == 0).
func TestDesktopNonDoorbellPutByteDirtyWakeup(t *testing.T) {
	defer z80.Stop()
	engine.ResetRawAudioState()

	var woke atomic.Int64
	z80.Launch(func() {
		for z80.Running() {
			if v := z80.LoadByte(0x40); v != 0 {
				z80.StoreByte(0x41, v^0x55)
				z80.StoreByte(0x40, 0)
				woke.Add(1)
			}
		}
	})

	// Timers are off (ctrl27 == 0); write only a non-zero offset (does not ring doorbell off=0).
	z80.PutByte(0x40, 0xAA)
	if z80.DesktopNextEventCycles(127841) != 0 {
		t.Fatal("expected DesktopNextEventCycles == 0 when non-doorbell shared memory is dirty")
	}

	psg := ebitenhost.NewPSGSynth(44100)
	ym := ebitenhost.NewYM2612Synth(44100)
	mixer := ebitenhost.NewAudioMixer(psg, ym)

	engine.SyncYM2612Desktop(ym, psg)
	mixer.StepFrame()

	if woke.Load() != 1 {
		t.Fatalf("worker wakeups = %d, want 1", woke.Load())
	}
	if got := z80.GetByte(0x41); got != (0xAA ^ 0x55) {
		t.Fatalf("shared[0x41] = 0x%02X, want 0x%02X", got, uint8(0xAA^0x55))
	}

	// Ensure Stop terminates promptly with no lingering wakeup deadlock.
	done := make(chan struct{})
	go func() {
		z80.Stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("z80.Stop timed out")
	}
}
