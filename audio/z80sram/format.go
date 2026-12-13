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

//go:build !chibiten_md && !chibiten_z80

package z80sram

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// FMOp holds one YM2612 FM operator's register parameters.
type FMOp struct {
	DT    uint8 // Detune (0..7)
	MUL   uint8 // Frequency multiplier (0..15)
	TL    uint8 // Total level / attenuation (0..127)
	RS    uint8 // Rate scaling (0..3)
	AR    uint8 // Attack rate (0..31)
	AM    uint8 // Amplitude modulation enable (0..1)
	D1R   uint8 // First decay rate (0..31)
	D2R   uint8 // Secondary decay / sustain rate (0..31)
	D1L   uint8 // Sustain level (0..15)
	RR    uint8 // Release rate (0..15)
	SSGEG uint8 // SSG-EG mode (0..15)
}

// FMPatch holds a complete 4-operator YM2612 voice in musical Op1..Op4 order.
// Pan defaults to 0xC0 (stereo L+R) when left zero.
type FMPatch struct {
	Alg uint8   // Algorithm (0..7)
	FB  uint8   // Op1 feedback (0..7)
	Pan uint8   // Reg 0xB4 (0xC0=L+R, 0x80=L, 0x40=R)
	Ops [4]FMOp // Musical order: Op1, Op2, Op3, Op4
}

// Encode packs p into its 32-byte Z80-SRAM binary layout (YM2612 register order: Op1, Op3, Op2, Op4).
func (p FMPatch) Encode() [FMPatchSize]byte {
	var out [FMPatchSize]byte
	// YM2612 register slots +0, +4, +8, +12 correspond to musical Op1, Op3, Op2, Op4.
	regOrder := [4]int{0, 2, 1, 3}
	for slot, opIdx := range regOrder {
		op := p.Ops[opIdx]
		out[0+slot] = ((op.DT & 7) << 4) | (op.MUL & 0x0F)
		out[4+slot] = op.TL & 0x7F
		out[8+slot] = ((op.RS & 3) << 6) | (op.AR & 0x1F)
		out[12+slot] = ((op.AM & 1) << 7) | (op.D1R & 0x1F)
		out[16+slot] = op.D2R & 0x1F
		out[20+slot] = ((op.D1L & 0x0F) << 4) | (op.RR & 0x0F)
		out[24+slot] = op.SSGEG & 0x0F
	}
	out[28] = ((p.FB & 7) << 3) | (p.Alg & 7)
	pan := p.Pan
	if pan == 0 {
		pan = 0xC0
	}
	out[29] = pan
	return out
}

// PresetLeadGuitar returns a crunchy, singing Mega Drive synth-metal lead patch (Thunder Force IV / Gaiares style).
func PresetLeadGuitar() FMPatch {
	return FMPatch{
		Alg: 4, FB: 6, Pan: 0xC0,
		Ops: [4]FMOp{
			{DT: 3, MUL: 1, TL: 26, RS: 1, AR: 31, D1R: 6, D2R: 2, D1L: 2, RR: 6},
			{DT: 0, MUL: 1, TL: 6, RS: 1, AR: 31, D1R: 4, D2R: 1, D1L: 2, RR: 7},
			{DT: 7, MUL: 2, TL: 22, RS: 1, AR: 31, D1R: 8, D2R: 2, D1L: 3, RR: 6},
			{DT: 1, MUL: 1, TL: 4, RS: 1, AR: 31, D1R: 4, D2R: 1, D1L: 2, RR: 7},
		},
	}
}

// PresetSlapBass returns a punchy, metallic Mega Drive FM slap bass patch.
func PresetSlapBass() FMPatch {
	return FMPatch{
		Alg: 2, FB: 5, Pan: 0xC0,
		Ops: [4]FMOp{
			{DT: 0, MUL: 1, TL: 28, RS: 2, AR: 31, D1R: 12, D2R: 4, D1L: 4, RR: 8},
			{DT: 3, MUL: 2, TL: 20, RS: 2, AR: 31, D1R: 14, D2R: 6, D1L: 5, RR: 8},
			{DT: 0, MUL: 1, TL: 24, RS: 1, AR: 31, D1R: 10, D2R: 3, D1L: 3, RR: 8},
			{DT: 0, MUL: 1, TL: 4, RS: 1, AR: 31, D1R: 8, D2R: 3, D1L: 3, RR: 9},
		},
	}
}

// PresetBrassStab returns a bright FM synth-brass chord/stab patch.
func PresetBrassStab() FMPatch {
	return FMPatch{
		Alg: 5, FB: 5, Pan: 0xC0,
		Ops: [4]FMOp{
			{DT: 0, MUL: 1, TL: 24, RS: 1, AR: 26, D1R: 6, D2R: 1, D1L: 2, RR: 7},
			{DT: 3, MUL: 1, TL: 10, RS: 1, AR: 28, D1R: 5, D2R: 1, D1L: 2, RR: 7},
			{DT: 7, MUL: 1, TL: 10, RS: 1, AR: 28, D1R: 5, D2R: 1, D1L: 2, RR: 7},
			{DT: 0, MUL: 2, TL: 14, RS: 1, AR: 28, D1R: 6, D2R: 2, D1L: 3, RR: 7},
		},
	}
}

// PresetFMKick returns a tight, percussive FM kick drum patch.
func PresetFMKick() FMPatch {
	return FMPatch{
		Alg: 0, FB: 6, Pan: 0xC0,
		Ops: [4]FMOp{
			{DT: 0, MUL: 1, TL: 22, RS: 2, AR: 31, D1R: 18, D2R: 12, D1L: 8, RR: 10},
			{DT: 0, MUL: 2, TL: 26, RS: 2, AR: 31, D1R: 20, D2R: 14, D1L: 10, RR: 10},
			{DT: 0, MUL: 1, TL: 18, RS: 2, AR: 31, D1R: 16, D2R: 10, D1L: 6, RR: 10},
			{DT: 0, MUL: 1, TL: 0, RS: 2, AR: 31, D1R: 14, D2R: 12, D1L: 8, RR: 12},
		},
	}
}

// PresetFMSnare returns a snappy, high-feedback FM metallic snare patch.
func PresetFMSnare() FMPatch {
	return FMPatch{
		Alg: 4, FB: 7, Pan: 0xC0,
		Ops: [4]FMOp{
			{DT: 3, MUL: 7, TL: 12, RS: 2, AR: 31, D1R: 16, D2R: 12, D1L: 8, RR: 10},
			{DT: 7, MUL: 3, TL: 4, RS: 2, AR: 31, D1R: 14, D2R: 12, D1L: 8, RR: 11},
			{DT: 5, MUL: 11, TL: 10, RS: 2, AR: 31, D1R: 18, D2R: 14, D1L: 10, RR: 10},
			{DT: 1, MUL: 5, TL: 6, RS: 2, AR: 31, D1R: 16, D2R: 12, D1L: 8, RR: 11},
		},
	}
}

// ParseNote converts a note name like "C4", "F#3", or "Bb5" into a Z80-SRAM note index (0..95).
func ParseNote(name string) (uint8, error) {
	s := strings.TrimSpace(name)
	if len(s) < 2 || len(s) > 3 {
		return 0, fmt.Errorf("z80sram: invalid note %q", name)
	}
	var semi int
	switch s[0] {
	case 'C', 'c':
		semi = 0
	case 'D', 'd':
		semi = 2
	case 'E', 'e':
		semi = 4
	case 'F', 'f':
		semi = 5
	case 'G', 'g':
		semi = 7
	case 'A', 'a':
		semi = 9
	case 'B', 'b':
		semi = 11
	default:
		return 0, fmt.Errorf("z80sram: invalid note pitch %q", name)
	}
	idx := 1
	if len(s) == 3 {
		switch s[1] {
		case '#', '+':
			semi++
		case 'b', '-':
			semi--
		default:
			return 0, fmt.Errorf("z80sram: invalid accidental in %q", name)
		}
		idx = 2
	}
	if s[idx] < '0' || s[idx] > '7' {
		return 0, fmt.Errorf("z80sram: invalid octave in %q (must be 0..7)", name)
	}
	oct := int(s[idx] - '0')
	val := oct*12 + semi
	if val < 0 || val > 95 {
		return 0, fmt.Errorf("z80sram: note %q out of range 0..95", name)
	}
	return uint8(val), nil
}

type callReloc struct {
	off     int
	pattern string
}

// TrackBuilder assembles compact Z80-SRAM bytecode for one FM/PSG track or reusable pattern.
type TrackBuilder struct {
	code     []byte
	sticky   uint8
	loopMark int // -1 if unset
	hasLoop  bool
	hasEnd   bool
	relocs   []callReloc
	err      error
}

// NewTrack creates a new TrackBuilder with default sticky duration 6 ticks.
func NewTrack() *TrackBuilder {
	return &TrackBuilder{
		sticky:   6,
		loopMark: -1,
	}
}

func (tb *TrackBuilder) setErr(err error) *TrackBuilder {
	if tb.err == nil {
		tb.err = err
	}
	return tb
}

// Dur sets the sticky duration (1..255 ticks), emitting nothing if already set.
func (tb *TrackBuilder) Dur(ticks uint8) *TrackBuilder {
	if ticks == 0 {
		return tb.setErr(fmt.Errorf("z80sram: duration must be 1..255"))
	}
	if ticks == tb.sticky {
		return tb
	}
	tb.sticky = ticks
	if ticks <= 32 {
		tb.code = append(tb.code, OpDurShortBase+(ticks-1))
	} else {
		tb.code = append(tb.code, OpDurLong, ticks)
	}
	return tb
}

// Patch emits OpPatch to load FM patch patchID.
func (tb *TrackBuilder) Patch(patchID uint8) *TrackBuilder {
	tb.code = append(tb.code, OpPatch, patchID)
	return tb
}

// Vol emits OpVol (FM: 0=max..127=silent; PSG: 0=max..15=silent).
func (tb *TrackBuilder) Vol(atten uint8) *TrackBuilder {
	tb.code = append(tb.code, OpVol, atten)
	return tb
}

// Pan emits OpPan for YM2612 register 0xB4 (0xC0=L+R, 0x80=L, 0x40=R).
func (tb *TrackBuilder) Pan(regB4 uint8) *TrackBuilder {
	tb.code = append(tb.code, OpPan, regB4)
	return tb
}

// Detune emits OpDetune for fine pitch offset.
func (tb *TrackBuilder) Detune(delta int8) *TrackBuilder {
	tb.code = append(tb.code, OpDetune, byte(delta))
	return tb
}

// PSGEnv emits OpPSGEnv for PSG auto-decay (0=off, 1..15 ticks per attenuation step).
func (tb *TrackBuilder) PSGEnv(decay uint8) *TrackBuilder {
	tb.code = append(tb.code, OpPSGEnv, decay)
	return tb
}

// Sweep emits OpSweep for per-tick pitch sweep (int8 delta).
func (tb *TrackBuilder) Sweep(delta int8) *TrackBuilder {
	tb.code = append(tb.code, OpSweep, byte(delta))
	return tb
}

// Note emits a note-on event (0..95), optionally updating the sticky duration first.
func (tb *TrackBuilder) Note(note uint8, ticks ...uint8) *TrackBuilder {
	if note > 95 {
		return tb.setErr(fmt.Errorf("z80sram: note %d out of range 0..95", note))
	}
	if len(ticks) > 0 {
		tb.Dur(ticks[0])
	}
	tb.code = append(tb.code, note)
	return tb
}

// NoteName parses a note name ("C4", "F#3", "Bb5") and emits a note-on event.
func (tb *TrackBuilder) NoteName(name string, ticks ...uint8) *TrackBuilder {
	n, err := ParseNote(name)
	if err != nil {
		return tb.setErr(err)
	}
	return tb.Note(n, ticks...)
}

// Noise emits a PSG noise mode trigger (mode 0..7), optionally updating sticky duration.
func (tb *TrackBuilder) Noise(mode uint8, ticks ...uint8) *TrackBuilder {
	if len(ticks) > 0 {
		tb.Dur(ticks[0])
	}
	tb.code = append(tb.code, mode&0x07)
	return tb
}

// Rest emits OpRest (key off), optionally updating sticky duration.
func (tb *TrackBuilder) Rest(ticks ...uint8) *TrackBuilder {
	if len(ticks) > 0 {
		tb.Dur(ticks[0])
	}
	tb.code = append(tb.code, OpRest)
	return tb
}

// Tie emits OpTie (sustain current note), optionally updating sticky duration.
func (tb *TrackBuilder) Tie(ticks ...uint8) *TrackBuilder {
	if len(ticks) > 0 {
		tb.Dur(ticks[0])
	}
	tb.code = append(tb.code, OpTie)
	return tb
}

// Call emits OpCall to a named reusable pattern added to BankBuilder.
func (tb *TrackBuilder) Call(pattern string) *TrackBuilder {
	tb.code = append(tb.code, OpCall, 0, 0)
	tb.relocs = append(tb.relocs, callReloc{
		off:     len(tb.code) - 2,
		pattern: pattern,
	})
	tb.sticky = 0
	return tb
}

// LoopMark marks the current track position as the target of Loop().
func (tb *TrackBuilder) LoopMark() *TrackBuilder {
	tb.loopMark = len(tb.code)
	tb.sticky = 0
	return tb
}

// Loop closes the track with an OpJump back to LoopMark (or offset 0 if unset).
func (tb *TrackBuilder) Loop() *TrackBuilder {
	if tb.loopMark < 0 {
		tb.loopMark = 0
	}
	tb.hasLoop = true
	tb.hasEnd = true
	return tb
}

// End closes the track with OpEndTrack.
func (tb *TrackBuilder) End() *TrackBuilder {
	tb.code = append(tb.code, OpEndTrack)
	tb.hasEnd = true
	return tb
}

// MML appends notes/rests/ties from a compact whitespace-separated MML string.
// Supported tokens:
//   - o0..o7: set octave (default 4)
//   - > / <: octave up / down
//   - l<ticks>: set default ticks per event (1..255)
//   - [cdefgab][#|+|b|-][ticks]: note (e.g. "e6", "f#12", "bb6", "c")
//   - r[ticks]: rest
//   - ^[ticks]: tie / sustain
func (tb *TrackBuilder) MML(score string) *TrackBuilder {
	oct := 4
	defaultTicks := tb.sticky
	if defaultTicks == 0 {
		defaultTicks = 6
	}
	for _, tok := range strings.Fields(score) {
		switch tok {
		case ">":
			if oct < 7 {
				oct++
			}
			continue
		case "<":
			if oct > 0 {
				oct--
			}
			continue
		}
		lower := strings.ToLower(tok)
		if lower[0] == 'o' && len(lower) == 2 && lower[1] >= '0' && lower[1] <= '7' {
			oct = int(lower[1] - '0')
			continue
		}
		if lower[0] == 'l' && len(lower) >= 2 {
			t, err := parseSmallUint8(lower[1:])
			if err != nil || t == 0 {
				return tb.setErr(fmt.Errorf("z80sram: invalid MML length %q", tok))
			}
			defaultTicks = t
			continue
		}
		if lower[0] == 'r' || lower[0] == '^' {
			t := defaultTicks
			if len(lower) > 1 {
				v, err := parseSmallUint8(lower[1:])
				if err != nil || v == 0 {
					return tb.setErr(fmt.Errorf("z80sram: invalid MML duration in %q", tok))
				}
				t = v
			}
			if lower[0] == 'r' {
				tb.Rest(t)
			} else {
				tb.Tie(t)
			}
			continue
		}
		var semi int
		switch lower[0] {
		case 'c':
			semi = 0
		case 'd':
			semi = 2
		case 'e':
			semi = 4
		case 'f':
			semi = 5
		case 'g':
			semi = 7
		case 'a':
			semi = 9
		case 'b':
			semi = 11
		default:
			return tb.setErr(fmt.Errorf("z80sram: unknown MML token %q", tok))
		}
		pos := 1
		if pos < len(lower) && (lower[pos] == '#' || lower[pos] == '+' || lower[pos] == 'b' || lower[pos] == '-') {
			if lower[pos] == '#' || lower[pos] == '+' {
				semi++
			} else {
				semi--
			}
			pos++
		}
		t := defaultTicks
		if pos < len(lower) {
			v, err := parseSmallUint8(lower[pos:])
			if err != nil || v == 0 {
				return tb.setErr(fmt.Errorf("z80sram: invalid MML note duration in %q", tok))
			}
			t = v
		}
		note := oct*12 + semi
		if note < 0 || note > 95 {
			return tb.setErr(fmt.Errorf("z80sram: MML note %q out of range", tok))
		}
		tb.Note(uint8(note), t)
	}
	return tb
}

func parseSmallUint8(s string) (uint8, error) {
	var v int
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, fmt.Errorf("not a number")
		}
		v = v*10 + int(s[i]-'0')
		if v > 255 {
			return 0, fmt.Errorf("overflow")
		}
	}
	return uint8(v), nil
}

// SongSpec defines one 10-channel FM+PSG BGM track for Z80 SRAM.
type SongSpec struct {
	TimerB  uint8 // YM2612 Timer B reload (0 = DefaultTimerBReload ~60 Hz)
	TickDiv uint8 // Tick divider (0 or 1 = full Timer B rate)
	Tracks  [SlotBGMCount]*TrackBuilder
}

// SFXSpec defines one arcade SFX cue (FM6 and/or PSG Tone 2 / Noise).
type SFXSpec struct {
	Priority uint8 // 1..255 (0 defaults to 1)
	FM       *TrackBuilder
	PSG      *TrackBuilder
	PSGNoise bool // true = PSG Noise ch 3; false = PSG Tone ch 2
}

type namedPattern struct {
	name string
	tb   *TrackBuilder
}

// BankBuilder compiles FM patches, reusable patterns, BGM songs, and SFX cues
// into a single Z8SR binary image sized to fit inside Z80 private SRAM (<= MaxBankSize).
type BankBuilder struct {
	patches  []FMPatch
	patterns []namedPattern
	songs    []SongSpec
	sfxs     []SFXSpec
}

// NewBankBuilder creates a new Z8SR sound bank builder.
func NewBankBuilder() *BankBuilder {
	return &BankBuilder{}
}

// AddPatch registers an FM patch and returns its patch ID (0..63).
func (b *BankBuilder) AddPatch(p FMPatch) uint8 {
	id := uint8(len(b.patches))
	b.patches = append(b.patches, p)
	return id
}

// AddPattern registers a named reusable pattern subroutine callable via TrackBuilder.Call.
func (b *BankBuilder) AddPattern(name string, tb *TrackBuilder) {
	b.patterns = append(b.patterns, namedPattern{name: name, tb: tb})
}

// AddSong registers a 10-channel BGM song and returns its song ID (0..31).
func (b *BankBuilder) AddSong(spec SongSpec) uint8 {
	id := uint8(len(b.songs))
	b.songs = append(b.songs, spec)
	return id
}

// AddSFX registers an SFX cue and returns its SFX ID (0..31).
func (b *BankBuilder) AddSFX(spec SFXSpec) uint8 {
	id := uint8(len(b.sfxs))
	b.sfxs = append(b.sfxs, spec)
	return id
}

// Build encodes and links the complete Z8SR bank, failing fast if any track has
// errors, unresolved pattern calls, or if the binary exceeds MaxBankSize.
func (b *BankBuilder) Build() ([]byte, error) {
	if len(b.patches) > int(MaxPatches) {
		return nil, fmt.Errorf("z80sram: too many FM patches (%d > %d)", len(b.patches), MaxPatches)
	}
	if len(b.songs) > int(MaxSongs) {
		return nil, fmt.Errorf("z80sram: too many songs (%d > %d)", len(b.songs), MaxSongs)
	}
	if len(b.sfxs) > int(MaxSFX) {
		return nil, fmt.Errorf("z80sram: too many SFX cues (%d > %d)", len(b.sfxs), MaxSFX)
	}

	out := make([]byte, BankHeaderSize)

	// 1. FM patch table (32 bytes per patch).
	patchTblOff := uint16(len(out))
	for _, p := range b.patches {
		enc := p.Encode()
		out = append(out, enc[:]...)
	}

	// 2. Song directory (songCount x uint16 LE offsets) + song headers.
	songDirOff := uint16(len(out))
	out = append(out, make([]byte, len(b.songs)*2)...)
	songHdrOffs := make([]uint16, len(b.songs))
	for i, s := range b.songs {
		songHdrOffs[i] = uint16(len(out))
		binary.LittleEndian.PutUint16(out[int(songDirOff)+i*2:], songHdrOffs[i])
		hdr := make([]byte, SongHeaderSize)
		hdr[0] = s.TimerB
		if hdr[0] == 0 {
			hdr[0] = DefaultTimerBReload
		}
		hdr[1] = s.TickDiv
		if hdr[1] == 0 {
			hdr[1] = 1
		}
		out = append(out, hdr...)
	}

	// 3. SFX directory (sfxCount x uint16 LE offsets) + SFX headers.
	sfxDirOff := uint16(len(out))
	out = append(out, make([]byte, len(b.sfxs)*2)...)
	sfxHdrOffs := make([]uint16, len(b.sfxs))
	for i, x := range b.sfxs {
		sfxHdrOffs[i] = uint16(len(out))
		binary.LittleEndian.PutUint16(out[int(sfxDirOff)+i*2:], sfxHdrOffs[i])
		hdr := make([]byte, SFXHeaderSize)
		prio := x.Priority
		if prio == 0 {
			prio = 1
		}
		hdr[0] = prio
		var flags uint8
		if x.FM != nil {
			flags |= SFXFlagFM
		}
		if x.PSG != nil {
			flags |= SFXFlagPSG
			if x.PSGNoise {
				flags |= SFXFlagPSGNoise
			}
		}
		hdr[1] = flags
		out = append(out, hdr...)
	}

	// 4. Reusable patterns (each terminated with OpRet).
	patOffs := make(map[string]uint16, len(b.patterns))
	for _, pat := range b.patterns {
		if pat.tb == nil {
			return nil, fmt.Errorf("z80sram: pattern %q is nil", pat.name)
		}
		if pat.tb.err != nil {
			return nil, fmt.Errorf("z80sram: pattern %q: %w", pat.name, pat.tb.err)
		}
		if len(pat.tb.relocs) > 0 {
			return nil, fmt.Errorf("z80sram: pattern %q cannot contain nested Call (1-level stack)", pat.name)
		}
		if _, dup := patOffs[pat.name]; dup {
			return nil, fmt.Errorf("z80sram: duplicate pattern %q", pat.name)
		}
		patOffs[pat.name] = uint16(len(out))
		out = append(out, pat.tb.code...)
		out = append(out, OpRet)
	}

	emitTrack := func(tb *TrackBuilder) (uint16, error) {
		if tb.err != nil {
			return 0, tb.err
		}
		start := uint16(len(out))
		out = append(out, tb.code...)
		for _, r := range tb.relocs {
			target, ok := patOffs[r.pattern]
			if !ok {
				return 0, fmt.Errorf("z80sram: unresolved pattern call %q", r.pattern)
			}
			binary.LittleEndian.PutUint16(out[int(start)+r.off:], target)
		}
		if tb.hasLoop {
			loopTarget := start + uint16(tb.loopMark)
			out = append(out, OpJump, byte(loopTarget), byte(loopTarget>>8))
		} else if !tb.hasEnd {
			out = append(out, OpEndTrack)
		}
		return start, nil
	}

	// 5. Song tracks.
	for i, s := range b.songs {
		for ch := 0; ch < int(SlotBGMCount); ch++ {
			tb := s.Tracks[ch]
			if tb == nil {
				continue
			}
			off, err := emitTrack(tb)
			if err != nil {
				return nil, fmt.Errorf("z80sram: song %d ch %d: %w", i, ch, err)
			}
			binary.LittleEndian.PutUint16(out[int(songHdrOffs[i])+2+ch*2:], off)
		}
	}

	// 6. SFX tracks.
	for i, x := range b.sfxs {
		if x.FM != nil {
			off, err := emitTrack(x.FM)
			if err != nil {
				return nil, fmt.Errorf("z80sram: sfx %d FM: %w", i, err)
			}
			binary.LittleEndian.PutUint16(out[int(sfxHdrOffs[i])+2:], off)
		}
		if x.PSG != nil {
			off, err := emitTrack(x.PSG)
			if err != nil {
				return nil, fmt.Errorf("z80sram: sfx %d PSG: %w", i, err)
			}
			binary.LittleEndian.PutUint16(out[int(sfxHdrOffs[i])+4:], off)
		}
	}

	if len(out) > int(MaxBankSize) {
		return nil, fmt.Errorf("z80sram: compiled bank size %d B exceeds Z80 SRAM budget %d B", len(out), MaxBankSize)
	}

	// Populate 16-byte Z8SR header.
	out[0] = BankMagic0
	out[1] = BankMagic1
	out[2] = BankMagic2
	out[3] = BankMagic3
	out[4] = BankVersion
	out[5] = uint8(len(b.patches))
	out[6] = uint8(len(b.songs))
	out[7] = uint8(len(b.sfxs))
	binary.LittleEndian.PutUint16(out[8:10], patchTblOff)
	binary.LittleEndian.PutUint16(out[10:12], songDirOff)
	binary.LittleEndian.PutUint16(out[12:14], sfxDirOff)
	binary.LittleEndian.PutUint16(out[14:16], uint16(len(out)))

	return out, nil
}
