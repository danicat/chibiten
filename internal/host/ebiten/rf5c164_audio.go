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

package ebiten

import (
	"fmt"
	"sync"
)

// Ricoh RF5C164 Sega CD 8-channel PCM synthesizer hardware constants.
const (
	RF5C164WaveRAMSize  = 65536 // 64 KB Wave RAM
	RF5C164BankSize     = 4096  // 4 KB per Wave RAM bank
	RF5C164BankCount    = 16    // 16 x 4 KB banks
	RF5C164Channels     = 8     // 8 hardware PCM channels
	RF5C164LoopSentinel = 0xFF  // Hardware loop/end marker byte in Wave RAM

	rf5c164ClockHz    = 12500000.0             // 12.5 MHz Sega CD Sub-CPU clock
	rf5c164NativeRate = rf5c164ClockHz / 384.0 // 32,552.083 Hz native PCM clock
	rf5c164AddrMask   = (1 << 27) - 1          // 16-bit integer address + 11-bit fractional phase
	rf5c164MasterGain = 0.25                   // Mix scaling alongside YM2612/PSG/CD-DA
)

// RF5C164ChannelConfig describes the register configuration for one RF5C164 PCM channel.
type RF5C164ChannelConfig struct {
	ENV uint8  // Envelope volume (0..255)
	PAN uint8  // Stereo pan: low nibble (bits 3..0) = Left 0..15, high nibble (bits 7..4) = Right 0..15
	FD  uint16 // 5.11 fixed-point frequency step per native 32,552 Hz tick (0x0800 = 1.0)
	LS  uint16 // 16-bit loop start byte address in 64 KB Wave RAM
	ST  uint8  // High byte of 256-byte aligned start address in Wave RAM (ST << 8)
}

type rf5c164ChRuntime struct {
	env     uint8
	pan     uint8
	fd      uint16
	ls      uint16
	st      uint8
	addr    uint32 // 16.11 fixed-point cursor into 64 KB Wave RAM
	enabled bool
}

// DecodeRF5C164Sample decodes one Ricoh RF5C164 sign-magnitude 8-bit PCM byte.
// Bit 7 = sign (1 = positive, 0 = negative), bits 6..0 = magnitude (0..127).
// The 0xFF loop/end sentinel decodes to 0 if passed directly.
func DecodeRF5C164Sample(b byte) int8 {
	if b == RF5C164LoopSentinel {
		return 0
	}
	mag := int8(b & 0x7F)
	if (b & 0x80) != 0 {
		return mag
	}
	return -mag
}

// RF5C164Synth emulates the Sega CD Ricoh RF5C164 8-channel 8-bit sign-magnitude PCM chip
// with 64 KB Wave RAM, hardware 0xFF loop/end sentinels, per-channel ENV/PAN/FD/LS/ST,
// and native 32,552 Hz clocking resampled to the mixer output rate.
type RF5C164Synth struct {
	mu            sync.Mutex
	sampleRate    float64
	stepRatio     float64
	stepFrac      float64
	waveRAM       [RF5C164WaveRAMSize]byte
	ch            [RF5C164Channels]rf5c164ChRuntime
	chipEnabled   bool
	modChannel    bool
	selectedCh    uint8
	selectedBank  uint8
	chDisableMask uint8 // Active-low bitmask (reg 0x08): 0 = on, 1 = off
	curL, curR    float64
	prevL, prevR  float64
}

// NewRF5C164Synth constructs a silenced Ricoh RF5C164 PCM synthesizer targeting sampleRate Hz.
func NewRF5C164Synth(sampleRate int) *RF5C164Synth {
	if sampleRate <= 0 {
		sampleRate = psgDefaultSR
	}
	s := &RF5C164Synth{
		sampleRate:    float64(sampleRate),
		stepRatio:     rf5c164NativeRate / float64(sampleRate),
		chDisableMask: 0xFF,
	}
	return s
}

// Reset silences all channels, disables the chip, and zeroes the 64 KB Wave RAM.
func (s *RF5C164Synth) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.waveRAM = [RF5C164WaveRAMSize]byte{}
	s.ch = [RF5C164Channels]rf5c164ChRuntime{}
	s.chipEnabled = false
	s.modChannel = false
	s.selectedCh = 0
	s.selectedBank = 0
	s.chDisableMask = 0xFF
	s.stepFrac = 0
	s.curL, s.curR = 0, 0
	s.prevL, s.prevR = 0, 0
}

// Silence disables all 8 channels without wiping Wave RAM.
func (s *RF5C164Synth) Silence() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.chDisableMask = 0xFF
	for c := 0; c < RF5C164Channels; c++ {
		s.ch[c].enabled = false
	}
	s.curL, s.curR = 0, 0
	s.prevL, s.prevR = 0, 0
}

// SetEnabled enables or disables the RF5C164 master sound output (Control register bit 7).
func (s *RF5C164Synth) SetEnabled(enabled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.chipEnabled = enabled
}

// WriteWaveRAM copies data into the 64 KB Wave RAM starting at addr.
// Returns an error if addr+len(data) exceeds the 64 KB Wave RAM limit.
func (s *RF5C164Synth) WriteWaveRAM(addr uint16, data []byte) error {
	if int(addr)+len(data) > RF5C164WaveRAMSize {
		return fmt.Errorf("rf5c164: Wave RAM write [%d..%d) exceeds 64 KB limit", addr, int(addr)+len(data))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	copy(s.waveRAM[addr:], data)
	return nil
}

// WriteWaveRAMBank copies data into one 4 KB Wave RAM bank (0..15) at offset (0..4095).
// Returns an error if bank >= 16 or offset+len(data) > 4096.
func (s *RF5C164Synth) WriteWaveRAMBank(bank uint8, offset uint16, data []byte) error {
	if bank >= RF5C164BankCount {
		return fmt.Errorf("rf5c164: Wave RAM bank %d out of range 0..15", bank)
	}
	if int(offset)+len(data) > RF5C164BankSize {
		return fmt.Errorf("rf5c164: Wave RAM bank write [%d..%d) exceeds 4 KB bank size", offset, int(offset)+len(data))
	}
	base := int(bank)*RF5C164BankSize + int(offset)
	s.mu.Lock()
	defer s.mu.Unlock()
	copy(s.waveRAM[base:], data)
	return nil
}

// WriteBankByte writes one byte into the currently selected 4 KB Wave RAM bank (hardware window $FF2000..$FF3FFF).
func (s *RF5C164Synth) WriteBankByte(offset uint16, val byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	addr := int(s.selectedBank)*RF5C164BankSize + int(offset&0x0FFF)
	s.waveRAM[addr] = val
}

// ReadWaveRAM returns the byte stored at addr in the 64 KB Wave RAM.
func (s *RF5C164Synth) ReadWaveRAM(addr uint16) byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.waveRAM[addr]
}

// SetChannel configures ENV, PAN, FD, LS, and ST for channel ch (0..7).
func (s *RF5C164Synth) SetChannel(ch uint8, cfg RF5C164ChannelConfig) {
	if ch >= RF5C164Channels {
		panic("rf5c164: channel must be 0..7")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := &s.ch[ch]
	c.env = cfg.ENV
	c.pan = cfg.PAN
	c.fd = cfg.FD
	c.ls = cfg.LS
	c.st = cfg.ST
}

// KeyOn enables channel ch (0..7) and reloads its Wave RAM playback cursor to ST << 8.
func (s *RF5C164Synth) KeyOn(ch uint8) {
	if ch >= RF5C164Channels {
		panic("rf5c164: channel must be 0..7")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.chDisableMask &^= 1 << ch
	s.ch[ch].enabled = true
	s.ch[ch].addr = uint32(s.ch[ch].st) << 19
}

// KeyOff disables channel ch (0..7).
func (s *RF5C164Synth) KeyOff(ch uint8) {
	if ch >= RF5C164Channels {
		panic("rf5c164: channel must be 0..7")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.chDisableMask |= 1 << ch
	s.ch[ch].enabled = false
}

// ChannelAddr returns the current integer byte address (0..65535) of channel ch in Wave RAM.
func (s *RF5C164Synth) ChannelAddr(ch uint8) uint16 {
	if ch >= RF5C164Channels {
		panic("rf5c164: channel must be 0..7")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return uint16((s.ch[ch].addr >> 11) & 0xFFFF)
}

// WriteReg writes one Ricoh RF5C164 hardware register (0x00..0x08).
func (s *RF5C164Synth) WriteReg(reg uint8, val uint8) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := &s.ch[s.selectedCh]
	switch reg {
	case 0x00: // ENV
		c.env = val
	case 0x01: // PAN
		c.pan = val
	case 0x02: // FDL
		c.fd = (c.fd & 0xFF00) | uint16(val)
	case 0x03: // FDH
		c.fd = (c.fd & 0x00FF) | (uint16(val) << 8)
	case 0x04: // LSL
		c.ls = (c.ls & 0xFF00) | uint16(val)
	case 0x05: // LSH
		c.ls = (c.ls & 0x00FF) | (uint16(val) << 8)
	case 0x06: // ST
		c.st = val
	case 0x07: // Control (bit 7 = ON, bit 6 = MOD, bits 3..0 = bank/channel)
		s.chipEnabled = (val & 0x80) != 0
		s.modChannel = (val & 0x40) != 0
		if s.modChannel {
			s.selectedCh = val & 0x07
		} else {
			s.selectedBank = val & 0x0F
		}
	case 0x08: // Channel ON/OFF (active-low: 0 = enabled, 1 = disabled)
		prevMask := s.chDisableMask
		s.chDisableMask = val
		for i := uint8(0); i < RF5C164Channels; i++ {
			bit := uint8(1) << i
			wasDisabled := (prevMask & bit) != 0
			nowEnabled := (val & bit) == 0
			s.ch[i].enabled = nowEnabled
			if wasDisabled && nowEnabled {
				s.ch[i].addr = uint32(s.ch[i].st) << 19
			}
		}
	}
}

func (s *RF5C164Synth) stepNativeSampleLocked() (float64, float64) {
	if !s.chipEnabled {
		return 0, 0
	}
	var outL, outR float64
	for i := 0; i < RF5C164Channels; i++ {
		c := &s.ch[i]
		if !c.enabled {
			continue
		}
		byteIdx := (c.addr >> 11) & 0xFFFF
		raw := s.waveRAM[byteIdx]
		if raw == RF5C164LoopSentinel {
			// Hardware 0xFF loop/end sentinel jumps to LS.
			c.addr = uint32(c.ls) << 11
			raw = s.waveRAM[c.ls]
			if raw == RF5C164LoopSentinel {
				// Sentinel at loop start acts as one-shot end-of-sample silence.
				continue
			}
		}
		sample := float64(DecodeRF5C164Sample(raw)) / 127.0
		env := float64(c.env) / 255.0
		panL := float64(c.pan&0x0F) / 15.0
		panR := float64((c.pan>>4)&0x0F) / 15.0
		outL += sample * env * panL
		outR += sample * env * panR

		c.addr = (c.addr + uint32(c.fd)) & rf5c164AddrMask
	}
	return outL * rf5c164MasterGain, outR * rf5c164MasterGain
}

func (s *RF5C164Synth) stepStereoF32Locked() (float32, float32) {
	s.stepFrac += s.stepRatio
	for s.stepFrac >= 1.0 {
		s.stepFrac -= 1.0
		s.prevL, s.prevR = s.curL, s.curR
		s.curL, s.curR = s.stepNativeSampleLocked()
	}
	rawL := s.prevL + (s.curL-s.prevL)*s.stepFrac
	rawR := s.prevR + (s.curR-s.prevR)*s.stepFrac
	return float32(rawL), float32(rawR)
}

// RenderPCM16 synthesizes interleaved stereo 16-bit PCM samples from the RF5C164 alone.
func (s *RF5C164Synth) RenderPCM16(dst []int16) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := 0; i+1 < len(dst); i += 2 {
		l, r := s.stepStereoF32Locked()
		dst[i] = f32ToInt16(l)
		dst[i+1] = f32ToInt16(r)
	}
}
