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

package mcd

import halmcd "github.com/danicat/chibiten/internal/hal/mcd"

// RF5C164 8-channel PCM sound chip constants.
const (
	SubPCMRegBase       = halmcd.SubPCMRegBase
	SubPCMRegEnd        = halmcd.SubPCMRegEnd
	SubPCMWaveRAMBase   = halmcd.SubPCMWaveRAMBase
	SubPCMWaveRAMWindow = halmcd.SubPCMWaveRAMWindow
	PCMWaveRAMBankBytes = halmcd.PCMWaveRAMBankBytes
	PCMWaveRAMBankCount = halmcd.PCMWaveRAMBankCount
	PCMWaveRAMTotalSize = halmcd.PCMWaveRAMTotalSize
	PCMChannelCount     = halmcd.PCMChannelCount
	PCMSampleRateHz     = halmcd.PCMSampleRateHz
)

// PCMChannel describes one RF5C164 8-channel PCM voice configuration.
type PCMChannel = halmcd.PCMChannel

// CalcPCMFreqStep computes the RF5C164 16-bit frequency step (FD) for sampleRateHz.
func CalcPCMFreqStep(sampleRateHz uint32) uint16 { return halmcd.CalcPCMFreqStep(sampleRateHz) }

// PackPCMPan encodes left (0..15) and right (0..15) RF5C164 stereo pan nibbles.
func PackPCMPan(left, right uint8) uint8 { return halmcd.PackPCMPan(left, right) }

// EncodePCM16ToRF5C164 converts signed 16-bit PCM samples into Sega CD RF5C164
// 8-bit sign-magnitude format, clamping 0xFF to 0xFE so sample data never
// triggers the hardware loop/end sentinel. Returns the number of bytes written.
func EncodePCM16ToRF5C164(src []int16, dst []byte) int {
	return halmcd.EncodePCM16ToRF5C164(src, dst)
}

// AppendRF5C164StopPad writes RF5C164 0xFF end/loop sentinel bytes (at least 1
// when len(dst) > 0, up to padLen) into dst and returns the number of bytes written.
func AppendRF5C164StopPad(dst []byte, padLen int) int {
	return halmcd.AppendRF5C164StopPad(dst, padLen)
}

// UploadPCM uploads sample bytes into RF5C164 PCM Wave RAM via Word RAM + Sub-CPU IPC.
func UploadPCM(pcmDestAddr uint16, wordRAMOffset uint32, src []byte) error {
	return halmcd.UploadPCM(pcmDestAddr, wordRAMOffset, src)
}

// PlayPCM configures and triggers one RF5C164 PCM channel (0..7) via Sub-CPU IPC.
func PlayPCM(ch PCMChannel) error { return halmcd.PlayPCM(ch) }

// PlayPCMAsync triggers one RF5C164 PCM channel (0..7) via the zero-wait async doorbell mailbox.
func PlayPCMAsync(ch PCMChannel) error { return halmcd.PlayPCMAsync(ch) }

// StopPCM stops RF5C164 PCM channels matching channelMask (bit i = 1 stops ch i).
func StopPCM(channelMask uint8) error { return halmcd.StopPCM(channelMask) }

// LoadPCMFromDisc streams length bytes directly from ISO-9660 LBA on disc
// through Sub-CPU PRG RAM into RF5C164 Wave RAM without touching Main Word RAM.
func LoadPCMFromDisc(lba uint32, pcmDestAddr, length uint16) error {
	return halmcd.LoadPCMFromDisc(lba, pcmDestAddr, length)
}

// SubPCMInit enables the RF5C164 chip and silences all 8 channels (Sub-CPU only).
func SubPCMInit() error { return halmcd.SubPCMInit() }

// SubPCMWriteWaveRAM writes directly into RF5C164 Wave RAM banks (Sub-CPU only).
func SubPCMWriteWaveRAM(addr uint16, data []byte) error { return halmcd.SubPCMWriteWaveRAM(addr, data) }

// SubPCMConfigureChannel programs one RF5C164 channel directly (Sub-CPU only).
func SubPCMConfigureChannel(ch PCMChannel) error { return halmcd.SubPCMConfigureChannel(ch) }

// SubPCMSetChannelMask sets the active-low RF5C164 channel enable mask (Sub-CPU only).
func SubPCMSetChannelMask(activeLowMask uint8) error {
	return halmcd.SubPCMSetChannelMask(activeLowMask)
}
