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

package pcm

import halmcd "github.com/danicat/chibiten/internal/hal/mcd"

// Error is a compile-time constant sentinel error (zero WRAM .data).
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrInvalidBank reports corrupt or unsupported "CPCM" bank data.
	ErrInvalidBank Error = "audio/pcm: invalid CPCM bank"
	// ErrBankTooLarge reports a bank exceeding the 64 KB RF5C164 Wave RAM limit.
	ErrBankTooLarge Error = "audio/pcm: bank exceeds 64 KB Wave RAM"
	// ErrLoadFailed reports a disc read or Wave RAM upload error.
	ErrLoadFailed Error = "audio/pcm: failed to load PCM bank"
	// ErrNotSupported reports that RF5C164 PCM is unavailable on this target.
	ErrNotSupported Error = "audio/pcm: RF5C164 PCM not supported on this target"

	// HeaderPageBytes is the 256-byte Wave RAM page 0 occupied by the CPCM directory.
	HeaderPageBytes = 256
	// MaxBankBytes is the largest 256-byte-aligned bank that fits in a uint16 Wave RAM transfer.
	MaxBankBytes = 0xFF00
	// MaxSlots caps the number of SFX/voice slots in one CPCM bank.
	MaxSlots = 16
	// PlayQueueCap is the power-of-2 capacity of Bank's zero-heap async play ring queue.
	PlayQueueCap uint8 = 8
	// FormatVersion is the binary CPCM format version.
	FormatVersion uint8 = 1

	// PanCenter is balanced 12/12 stereo panning.
	PanCenter uint8 = 0xCC
)

type slotEntry struct {
	startPage uint8
	loopAddr  uint16
}

type queuedPlay struct {
	channel   uint8
	vol       uint8
	pan       uint8
	startPage uint8
	freqStep  uint16
	loopAddr  uint16
}

// Bank holds a loaded self-describing CPCM bank and triggers zero-wait stereo
// playback on the Sega CD RF5C164 (or desktop RF5C164Synth).
type Bank struct {
	loaded    bool
	slotCount uint8
	qHead     uint8
	qCount    uint8
	freqStep  uint16
	slots     [MaxSlots]slotEntry
	queue     [PlayQueueCap]queuedPlay
	playCount uint32
}

// PackPan packs 4-bit left (0..15) and right (0..15) stereo levels into an
// RF5C164 PAN register byte (bits 7..4 = right, bits 3..0 = left).
func PackPan(left, right uint8) uint8 {
	return halmcd.PackPCMPan(left, right)
}

// PanForScreenX maps a 320px screen X coordinate (0..320) to smooth stereo
// panning using zero hardware divisions.
func PanForScreenX(screenX int16) uint8 {
	cx := screenX
	if cx < 0 {
		cx = 0
	} else if cx > 320 {
		cx = 320
	}
	right := uint8(3 + (uint16(cx) >> 5))
	left := uint8(17 - right)
	return PackPan(left, right)
}

func (b *Bank) parseHeader(hdr string) error {
	if len(hdr) < 8 || hdr[0] != 'C' || hdr[1] != 'P' || hdr[2] != 'C' || hdr[3] != 'M' || hdr[4] != FormatVersion {
		return ErrInvalidBank
	}
	count := hdr[5]
	if count == 0 || count > MaxSlots || len(hdr) < 8+int(count)*4 {
		return ErrInvalidBank
	}
	b.freqStep = uint16(hdr[6])<<8 | uint16(hdr[7])
	b.slotCount = count
	off := 8
	for i := uint8(0); i < count; i++ {
		b.slots[i].startPage = hdr[off]
		b.slots[i].loopAddr = uint16(hdr[off+2])<<8 | uint16(hdr[off+3])
		off += 4
	}
	b.loaded = true
	return nil
}

// Load reads a self-describing CPCM bank from discFilename and uploads its
// waveforms into RF5C164 Wave RAM.
func (b *Bank) Load(discFilename string) error {
	b.loaded = false
	b.slotCount = 0
	b.qHead = 0
	b.qCount = 0
	return b.platformLoad(discFilename)
}

// LoadFromBytes parses a self-describing CPCM bank already resident in memory
// (such as a Sub-CPU PRG-RAM disc.Cache view) and uploads its waveforms into
// RF5C164 Wave RAM without touching the CD-ROM drive or Word RAM.
func (b *Bank) LoadFromBytes(data string) error {
	b.loaded = false
	b.slotCount = 0
	b.qHead = 0
	b.qCount = 0
	return b.platformLoadFromBytes(data)
}

// Loaded reports whether a CPCM bank is resident and ready to play.
func (b *Bank) Loaded() bool { return b.loaded }

// SlotCount returns the number of SFX slots in the loaded bank.
func (b *Bank) SlotCount() uint8 { return b.slotCount }

// PlayCount returns the cumulative number of triggers dispatched on this bank.
func (b *Bank) PlayCount() uint32 { return b.playCount }

// Pending returns the number of plays currently waiting in the async ring queue.
func (b *Bank) Pending() uint8 { return b.qCount }

// Step drains any queued PCM plays while the async Sub-CPU mailbox is free.
// Safe and non-blocking to call once per frame in Update().
func (b *Bank) Step() {
	if !b.loaded {
		return
	}
	for b.qCount > 0 {
		q := b.queue[b.qHead]
		if !b.platformPlay(q.channel, q.vol, q.pan, q.freqStep, q.loopAddr, q.startPage) {
			return
		}
		b.qHead = (b.qHead + 1) & (PlayQueueCap - 1)
		b.qCount--
		b.playCount++
	}
}

// Play triggers slot on RF5C164 channel (0..7) with envelope vol (0..255) and
// packed stereo pan using zero-wait async dispatch on Sega CD. If the async
// mailbox is busy, the trigger is queued in an 8-slot zero-heap FIFO ring and
// drained automatically on subsequent Play or Step calls.
func (b *Bank) Play(channel, slot, vol, pan uint8) {
	if !b.loaded || slot >= b.slotCount || channel >= halmcd.PCMChannelCount {
		return
	}
	if b.qCount > 0 {
		b.Step()
	}
	s := b.slots[slot]
	if b.qCount == 0 && b.platformPlay(channel, vol, pan, b.freqStep, s.loopAddr, s.startPage) {
		b.playCount++
		return
	}
	if b.qCount >= PlayQueueCap {
		// Evict oldest queued play so the newest trigger is never lost.
		b.qHead = (b.qHead + 1) & (PlayQueueCap - 1)
		b.qCount--
	}
	tail := (b.qHead + b.qCount) & (PlayQueueCap - 1)
	b.queue[tail] = queuedPlay{
		channel:   channel,
		vol:       vol,
		pan:       pan,
		startPage: s.startPage,
		freqStep:  b.freqStep,
		loopAddr:  s.loopAddr,
	}
	b.qCount++
}

// PlayPanned triggers slot with stereo panning derived from screenX (0..320).
func (b *Bank) PlayPanned(channel, slot, vol uint8, screenX int16) {
	b.Play(channel, slot, vol, PanForScreenX(screenX))
}

// Stop silences all RF5C164 channels whose bits are set in channelMask (bit i = ch i)
// and drops any pending queued plays targeting those channels.
func (b *Bank) Stop(channelMask uint8) {
	if !b.loaded {
		return
	}
	if b.qCount > 0 && channelMask != 0 {
		kept := uint8(0)
		for i := uint8(0); i < b.qCount; i++ {
			src := (b.qHead + i) & (PlayQueueCap - 1)
			item := b.queue[src]
			if (channelMask & (uint8(1) << item.channel)) == 0 {
				dst := (b.qHead + kept) & (PlayQueueCap - 1)
				b.queue[dst] = item
				kept++
			}
		}
		b.qCount = kept
	}
	b.platformStop(channelMask)
}
