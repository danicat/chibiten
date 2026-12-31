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

package pwm

import "github.com/danicat/chibiten/internal/hal/m32x"

// Error is a compile-time constant sentinel error (zero WRAM/SDRAM .data).
type Error string

// Error returns the error message.
func (e Error) Error() string { return string(e) }

const (
	// ErrNotSupported reports that 32X PWM audio is unavailable on this CPU/target.
	ErrNotSupported Error = "audio/pwm: 32X PWM audio is not supported on this target"
	// ErrInvalidRate reports an unsupported PWM sample rate.
	ErrInvalidRate Error = "audio/pwm: sample rate out of supported range (4000..48000 Hz)"
	// ErrNotInitialized reports a Submit/Service call before Init.
	ErrNotInitialized Error = "audio/pwm: call Init before submitting samples"
	// ErrInvalidBank reports corrupt or unsupported "CPWM" bank data.
	ErrInvalidBank Error = "audio/pwm: invalid CPWM audio bank"

	// DefaultSampleRate is the standard Sega 32X stereo PWM playback rate (22,050 Hz).
	DefaultSampleRate uint32 = 22050
	// LowSampleRate is the compact 11,025 Hz stereo PWM playback rate.
	LowSampleRate uint32 = 11025
	// MaxHalfFrames caps each double-buffer half in stereo sample pairs (512 pairs = 2 KB per half).
	MaxHalfFrames uint16 = 512

	// BankHeaderBytes is the fixed 12-byte header of a baked "CPWM" audio bank.
	BankHeaderBytes = 12
	// BankClipEntryBytes is the 12-byte directory entry per clip in a "CPWM" bank.
	BankClipEntryBytes = 12
	// BankVersion is the binary "CPWM" format version.
	BankVersion uint8 = 1
)

// BankInfo describes the parsed header of a baked "CPWM" 11/22 kHz PWM audio bank.
type BankInfo struct {
	Channels   uint8
	Cycle      uint16
	SampleRate uint16
	ClipCount  uint16
}

// ClipInfo describes one clip inside a baked "CPWM" PWM audio bank.
type ClipInfo struct {
	DataOffset  uint32 // Byte offset from start of bank to big-endian int16 stereo/mono samples
	SamplePairs uint32 // Number of sample frames (pairs for stereo, samples for mono)
	LoopStart   uint32 // Loop start frame index (0xFFFFFFFF = one-shot)
}

var (
	curVolume uint8 = 255
	curRate   uint32
	curCycle  uint16
	inited    bool
)

// Init initializes stereo 32X PWM audio at sampleRate Hz (e.g. 11025 or 22050 Hz).
func Init(sampleRate uint32) error {
	if sampleRate < 4000 || sampleRate > 48000 {
		return ErrInvalidRate
	}
	cycle := m32x.PWMCycleForRate(sampleRate)
	if err := platformInit(sampleRate, cycle); err != nil {
		return err
	}
	curCycle = cycle
	curRate = m32x.PWMSampleRateForCycle(cycle)
	inited = true
	return nil
}

// Submit queues interleaved stereo [L0, R0, L1, R1, ...] 16-bit PCM samples
// into the active PWM ring buffer using the current master Volume.
// Returns the number of stereo sample pairs accepted.
func Submit(samples []int16) int {
	if !inited || len(samples) < 2 {
		return 0
	}
	return platformSubmit(samples, curVolume)
}

// Volume sets the master PWM output volume (0 = silent, 255 = full scale).
func Volume(vol uint8) {
	curVolume = vol
	platformSetVolume(vol)
}

// CurrentVolume returns the current master PWM output volume (0..255).
func CurrentVolume() uint8 { return curVolume }

// SampleRate returns the effective hardware-quantized PWM sample rate in Hz.
func SampleRate() uint32 { return curRate }

// Cycle returns the programmed 12-bit hardware PWM cycle counter value.
func Cycle() uint16 { return curCycle }

// Queued returns the number of stereo sample pairs currently buffered for playback.
func Queued() int {
	if !inited {
		return 0
	}
	return platformQueued()
}

// Service advances the SH-2 DMAC double-buffer swap when a half-buffer finishes
// transferring. Safe to call once per frame or from an ISR; no-op on Desktop.
func Service() bool {
	if !inited {
		return false
	}
	return platformService()
}

// Stop halts PWM playback and silences the output channel.
func Stop() {
	inited = false
	platformStop()
}

// ParseBankInfo parses the 12-byte header of a baked "CPWM" PWM audio bank.
func ParseBankInfo(data []byte) (BankInfo, error) {
	if len(data) < BankHeaderBytes ||
		data[0] != 'C' || data[1] != 'P' || data[2] != 'W' || data[3] != 'M' ||
		data[4] != BankVersion {
		return BankInfo{}, ErrInvalidBank
	}
	ch := data[5]
	if ch != 1 && ch != 2 {
		return BankInfo{}, ErrInvalidBank
	}
	cycle := uint16(data[6])<<8 | uint16(data[7])
	sr := uint16(data[8])<<8 | uint16(data[9])
	clips := uint16(data[10])<<8 | uint16(data[11])
	if clips == 0 || len(data) < BankHeaderBytes+int(clips)*BankClipEntryBytes {
		return BankInfo{}, ErrInvalidBank
	}
	return BankInfo{
		Channels:   ch,
		Cycle:      cycle,
		SampleRate: sr,
		ClipCount:  clips,
	}, nil
}

// ParseBankClip returns metadata for clipIdx (0..ClipCount-1) in a "CPWM" bank.
func ParseBankClip(data []byte, clipIdx int) (ClipInfo, error) {
	info, err := ParseBankInfo(data)
	if err != nil {
		return ClipInfo{}, err
	}
	if clipIdx < 0 || clipIdx >= int(info.ClipCount) {
		return ClipInfo{}, ErrInvalidBank
	}
	off := BankHeaderBytes + clipIdx*BankClipEntryBytes
	dataOff := uint32(data[off])<<24 | uint32(data[off+1])<<16 | uint32(data[off+2])<<8 | uint32(data[off+3])
	pairs := uint32(data[off+4])<<24 | uint32(data[off+5])<<16 | uint32(data[off+6])<<8 | uint32(data[off+7])
	loopStart := uint32(data[off+8])<<24 | uint32(data[off+9])<<16 | uint32(data[off+10])<<8 | uint32(data[off+11])
	byteLen := pairs * uint32(info.Channels) * 2
	if dataOff > uint32(len(data)) || byteLen > uint32(len(data))-dataOff {
		return ClipInfo{}, ErrInvalidBank
	}
	return ClipInfo{
		DataOffset:  dataOff,
		SamplePairs: pairs,
		LoopStart:   loopStart,
	}, nil
}
