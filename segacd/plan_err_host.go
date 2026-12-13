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

import "fmt"

func planInvalidModeErr(mode WordRAMMode) error {
	return fmt.Errorf("%w: unsupported WordRAMMode %d (want Mode1M=0 or Mode2M=1)", ErrInvalidMemoryPlan, mode)
}

func planFrameExceedsPlanErr(frameSize, planBytes uint32) error {
	return fmt.Errorf("%w: FrameState size %d B exceeds MemoryPlan.FrameStateBytes %d B (+%d B over)",
		ErrInvalidMemoryPlan, frameSize, planBytes, frameSize-planBytes)
}

func planInvalidCSBErr(csbBytes uint32) error {
	return fmt.Errorf("%w: invalid MirroredCSBBytes %d", ErrInvalidMemoryPlan, csbBytes)
}

func plan1MOverflowErr(used, frame, tile, csb uint32) error {
	over := uint32(0)
	if used > WordRAM1MBankBytes {
		over = used - WordRAM1MBankBytes
	}
	return fmt.Errorf("%w: 1M Word RAM bank requires %d B (FrameState=%d B + TileStage=%d B + MirroredCSB=%d B), exceeding %d B limit (+%d B over)",
		ErrBank1MOverflow, used, frame, tile, csb, WordRAM1MBankBytes, over)
}

func plan2MOverflowErr(used, frame, tile, asic, csb uint32) error {
	over := uint32(0)
	if used > WordRAM2MTotalBytes {
		over = used - WordRAM2MTotalBytes
	}
	return fmt.Errorf("%w: 2M Word RAM layout requires %d B (FrameState=%d B + TileStage=%d B + ASIC=%d B + MirroredCSB=%d B), exceeding %d B limit (+%d B over)",
		ErrWordRAM2MOverflow, used, frame, tile, asic, csb, WordRAM2MTotalBytes, over)
}

func planInvalidASICErr(reason string) error {
	return fmt.Errorf("%w: %s", ErrInvalidMemoryPlan, reason)
}

func planInvalidASICDimsErr(w, h uint16) error {
	return fmt.Errorf("%w: ASIC viewport %dx%d must be non-zero multiples of 8 up to %dx%d",
		ErrInvalidMemoryPlan, w, h, ASICMaxViewportW, ASICMaxViewportH)
}
