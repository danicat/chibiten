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

//go:build chibiten_md || chibiten_scd_sub

package segacd

func planInvalidModeErr(mode WordRAMMode) error {
	_ = mode
	return ErrInvalidMemoryPlan
}

func planFrameExceedsPlanErr(frameSize, planBytes uint32) error {
	_, _ = frameSize, planBytes
	return ErrInvalidMemoryPlan
}

func planInvalidCSBErr(csbBytes uint32) error {
	_ = csbBytes
	return ErrInvalidMemoryPlan
}

func plan1MOverflowErr(used, frame, tile, csb uint32) error {
	_, _, _, _ = used, frame, tile, csb
	return ErrBank1MOverflow
}

func plan2MOverflowErr(used, frame, tile, asic, csb uint32) error {
	_, _, _, _, _ = used, frame, tile, asic, csb
	return ErrWordRAM2MOverflow
}

func planInvalidASICErr(reason string) error {
	_ = reason
	return ErrInvalidMemoryPlan
}

func planInvalidASICDimsErr(w, h uint16) error {
	_, _ = w, h
	return ErrInvalidMemoryPlan
}
