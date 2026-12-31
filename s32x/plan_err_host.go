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

import "fmt"

func planFrameExceedsErr(frameSize, planBytes uint32) error {
	return fmt.Errorf("%w: FrameState size %d B exceeds MemoryPlan.FrameStateBytes %d B (+%d B over)",
		ErrFrameStateTooLarge, frameSize, planBytes, frameSize-planBytes)
}

func planStackTooSmallErr(core string, stackBytes uint32) error {
	return fmt.Errorf("%w: %s SH-2 stack %d B is below minimum %d B",
		ErrStackTooSmall, core, stackBytes, MinStackBytes)
}

func planSDRAMOverflowErr(b BudgetBreakdown) error {
	var buf [256]byte
	n := b.FormatInto(buf[:])
	return fmt.Errorf("%w: %s", ErrSDRAMOverflow, string(buf[:n]))
}
