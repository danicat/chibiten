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

//go:build !chibiten_md

package engine_test

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/danicat/chibiten/internal/engine"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

func TestSyncYM2612DesktopSubFrameVsHeadlessRouting(t *testing.T) {
	engine.ResetRawAudioState()

	var (
		frameTicks atomic.Int64
		subCycles  atomic.Uint64
		subCalls   atomic.Int64
	)

	// Restore clean hooks after test? Note: hw/z80 isn't imported by package engine_test,
	// so clearing hooks to nil restores the package's initial state cleanly.
	defer engine.RegisterDesktopCoprocTick(nil)

	engine.RegisterDesktopCoprocTick(func() {
		frameTicks.Add(1)
	})
	engine.RegisterDesktopCoprocSubFrame(
		func(maxCycles uint32) uint32 {
			const period = uint32(40000)
			if maxCycles < period {
				return maxCycles
			}
			return period
		},
		func(cycles uint32) {
			subCalls.Add(1)
			subCycles.Add(uint64(cycles))
			engine.DesktopWriteYM2612Reg(0, 0x2A, 0xC0)
			engine.DesktopWritePSGRaw(0x90)
		},
	)

	// 1. Headless (no AudioMixer attached to ym): SyncYM2612Desktop runs the 60 Hz frame tick synchronously.
	ymHeadless := ebitenhost.NewYM2612Synth(44100)
	psgHeadless := ebitenhost.NewPSGSynth(44100)
	engine.SyncYM2612Desktop(ymHeadless, psgHeadless)
	if frameTicks.Load() != 1 || subCalls.Load() != 0 {
		t.Fatalf("headless sync: frameTicks=%d subCalls=%d, want 1 and 0", frameTicks.Load(), subCalls.Load())
	}

	// 2. Attached AudioMixer: SyncYM2612Desktop arms the mixer instead of running frameTick;
	// StepFrame executes sub-frame slices totaling exactly 127,841 YM2612 clock cycles.
	ymMixed := ebitenhost.NewYM2612Synth(44100)
	psgMixed := ebitenhost.NewPSGSynth(44100)
	mixer := ebitenhost.NewAudioMixer(psgMixed, ymMixed)

	engine.SyncYM2612Desktop(ymMixed, psgMixed)
	if frameTicks.Load() != 1 || subCalls.Load() != 0 {
		t.Fatalf("after arming before StepFrame: frameTicks=%d subCalls=%d, want 1 and 0", frameTicks.Load(), subCalls.Load())
	}

	mixer.StepFrame()
	if got := subCycles.Load(); got != 127841 {
		t.Fatalf("sub-frame cycles executed = %d, want 127841", got)
	}
	if subCalls.Load() != 4 {
		t.Fatalf("sub-frame slice calls = %d, want 4 (40000+40000+40000+7841)", subCalls.Load())
	}
	if ymMixed.WriteCount() < 4 || psgMixed.WriteCount() < 4 {
		t.Fatalf("expected raw YM/PSG writes flushed per slice: ymWrites=%d psgWrites=%d",
			ymMixed.WriteCount(), psgMixed.WriteCount())
	}

	// 3. Concurrent DesktopWriteYM2612Reg/DesktopWritePSGRaw against SyncYM2612Desktop + StepFrame under -race.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 128; i++ {
			engine.DesktopWriteYM2612Reg(0, 0x2A, uint8(0x80+(i&0x3F)))
			engine.DesktopWritePSGRaw(0x90 | uint8(i&0x0F))
		}
	}()
	for f := 0; f < 4; f++ {
		engine.SyncYM2612Desktop(ymMixed, psgMixed)
		mixer.StepFrame()
	}
	wg.Wait()
}
