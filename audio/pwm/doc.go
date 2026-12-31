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

// Package pwm provides the Tier-1 portable Sega 32X stereo PWM audio API.
//
// On Sega 32X SH-2 hardware it drives the 32X PWM registers (0x20004030-0x20004038)
// through an SH-2 DMAC Channel 1 double-buffered uncached SDRAM ring feeder with
// zero FIFO underruns or overruns. On Desktop Ebitengine it drives AudioMixer's
// frame-locked, cycle-quantized stereo PWMSynth alongside YM2612 FM and SN76489 PSG.
package pwm
