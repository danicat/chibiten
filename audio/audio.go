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

//go:build !chibiten_scd_sub

package audio

import (
	"github.com/danicat/chibiten/internal/engine"
	"github.com/danicat/chibiten/internal/hal/md"
)

// YM2612 FM voice types and hardware constants.
type (
	FMPatch    = md.FMPatch
	FMOperator = md.FMOperator
)

const (
	YM2612Channels  = md.YM2612Channels
	YM2612Operators = md.YM2612Operators

	PanMute  uint8 = md.YM2612PanMute
	PanLeft  uint8 = md.YM2612PanLeft
	PanRight uint8 = md.YM2612PanRight
	PanBoth  uint8 = md.YM2612PanBoth
)

// SetPSGTone sets SN76489 tone channel ch (0..2) divider period (0..1023) and volume (0=silent, 15=loudest).
func SetPSGTone(ch uint8, period uint16, vol uint8) {
	engine.SetPSGTone(ch, period, vol)
}

// SetPSGNoise sets the SN76489 noise channel mode (bits 2..0) and volume (0=silent, 15=loudest).
func SetPSGNoise(mode uint8, vol uint8) {
	engine.SetPSGNoise(mode, vol)
}

// SilencePSG silences all four SN76489 PSG channels without disturbing YM2612 FM channels.
func SilencePSG() {
	engine.SilencePSG()
}

// SetFMPatch stages a 4-operator YM2612 FM voice patch onto channel ch (0..5).
func SetFMPatch(ch uint8, patch FMPatch) {
	engine.SetFMPatch(ch, patch)
}

// SetFMFreq stages frequency parameters (block 0..7, fnum 0..2047) on FM channel ch (0..5).
func SetFMFreq(ch uint8, block uint8, fnum uint16) {
	engine.SetFMFreq(ch, block, fnum)
}

// SetFMPan stages stereo pan / LFO sensitivity register 0xB4 for FM channel ch (0..5).
func SetFMPan(ch uint8, pan uint8) {
	engine.SetFMPan(ch, pan)
}

// FMNoteOn keys off (retrigger), sets frequency, scales carrier TLs by vel (0..127),
// and keys on all 4 operators for FM channel ch (0..5).
func FMNoteOn(ch uint8, block uint8, fnum uint16, vel uint8) {
	engine.FMNoteOn(ch, block, fnum, vel)
}

// FMNoteOff triggers key-off on FM channel ch (0..5).
func FMNoteOff(ch uint8) {
	engine.FMNoteOff(ch)
}

// SetFMLFO enables or disables the global YM2612 hardware LFO and sets its frequency (0..7).
func SetFMLFO(enable bool, freq uint8) {
	engine.SetFMLFO(enable, freq)
}

// SetFMCh3Special enables or disables YM2612 Channel 3 Special Mode (per-operator frequencies).
func SetFMCh3Special(enabled bool) {
	engine.SetFMCh3Special(enabled)
}

// SetFMCh3OpFreq stages 3-bit octave block (0..7) and 11-bit fnum (0..2047)
// for operator op (0..3) in Channel 3 Special Mode.
func SetFMCh3OpFreq(op, block uint8, fnum uint16) {
	engine.SetFMCh3OpFreq(op, block, fnum)
}

// FMKeyMask stages per-operator key-on bits (Op1..Op4 = bits 0..3 of opMask) for FM channel ch (0..5).
func FMKeyMask(ch, opMask uint8) {
	engine.FMKeyMask(ch, opMask)
}

// SilenceFM silences all 6 YM2612 FM channels without disturbing SN76489 PSG channels.
func SilenceFM() {
	engine.SilenceFM()
}

// SilenceAll silences all active SN76489 PSG channels and YM2612 FM channels.
func SilenceAll() {
	engine.SilenceAudio()
}
