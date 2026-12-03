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

package cmml

import "fmt"

// Pos marks an exact source location for fast live-editing diagnostics.
type Pos struct {
	File string
	Line int
	Col  int
}

func (p Pos) String() string {
	if p.File == "" {
		return fmt.Sprintf("%d:%d", p.Line, p.Col)
	}
	return fmt.Sprintf("%s:%d:%d", p.File, p.Line, p.Col)
}

// File is the parsed AST of a .cmml score (including resolved imports).
type File struct {
	Path     string
	Imports  []string
	Songs    []SongDecl
	Insts    []InstDecl
	Macros   []MacroDecl
	Samples  []SampleDecl
	Patterns []PatternDecl
	Drums    []DrumsDecl
	Arranges []ArrangeDecl
	SFX      []SfxDecl
}

// SongDecl holds song-level tempo, clock, time signature, and LFO settings.
type SongDecl struct {
	Pos       Pos
	Name      string
	Tempo     int
	TimeNum   int
	TimeDen   int
	ClockMode string // "60hz" or "timer_b"
	TimerB    int
	LFOHz     float64
	HasLFO    bool
}

// InstOpDecl holds optional per-operator overrides inside an FM inst block.
type InstOpDecl struct {
	Pos Pos
	Op  int // 1..4
	DT  *int
	MUL *int
	TL  *int
	RS  *int
	AR  *int
	AM  *int
	D1R *int
	D2R *int
	SL  *int
	RR  *int
	SSG *int
}

// InstDecl defines a named YM2612 FM or SN76489 PSG instrument.
type InstDecl struct {
	Pos       Pos
	Kind      string // "fm" or "psg"
	Name      string
	Preset    string
	Alg       *int
	FB        *int
	AMS       *int
	PMS       *int
	Pan       string
	MacroName string
	Ops       []InstOpDecl

	// PSG-specific fields
	Env       []int
	Arp       []int
	Pitch     []int
	NoiseMode string // "white", "periodic", "white_ch2", "periodic_ch2"
	Rate      int
}

// MacroDecl defines a reusable modulation / envelope step table.
type MacroDecl struct {
	Pos       Pos
	Name      string
	Target    string // "op1.tl".."op4.tl", "mod.tl", "carrier", "psg.vol", "arp", "pitch"
	Steps     []int
	Rate      int
	LoopPoint int // -1 = no loop
}

// SampleDecl references a PCM/DPCM .wav sample file.
type SampleDecl struct {
	Pos   Pos
	Name  string
	Path  string
	Rate  int
	Codec string // "pcm8" or "dpcm4"
	Loop  bool
}

// Modifier holds an @-prefixed dynamic, articulation, transposition, or param modifier.
type Modifier struct {
	Pos   Pos
	Name  string   // e.g. "mf", "staccato", "+12", "pan", "vol", "delay", "macro", "vib", "curve", "gate"
	Value string   // for @key=val
	Args  []string // for @fn(a,b,c)
}

// PatItemKind classifies an item inside a pattern, group, or SFX lane.
type PatItemKind int

const (
	ItemBar PatItemKind = iota
	ItemNote
	ItemSweep
	ItemChord
	ItemTieCont
	ItemRest
	ItemCall
	ItemGroup
	ItemMod
)

// PatItem is one syntactic unit in a pattern or track stream.
type PatItem struct {
	Pos       Pos
	Kind      PatItemKind
	Pitch     int          // 0..95 for ItemNote
	Chord     []int        // pitches for ItemChord
	SweepA    string       // start pitch or Hz for ItemSweep
	SweepB    string       // end pitch or Hz for ItemSweep
	CallName  string       // identifier for ItemCall (pattern or sample or drum or inst)
	CallArg   string       // optional argument inside call(arg)
	Dur       DurationSpec // explicit duration (zero = inherit sticky duration)
	HasDur    bool
	TrailingT bool       // trailing `~` tie into next event / bar
	Repeat    int        // >= 1
	Mods      []Modifier // @ modifiers attached to this event/group
	Children  []PatItem  // for ItemGroup
}

// PatternDecl defines a named, bar-verified melodic or chord pattern.
type PatternDecl struct {
	Pos   Pos
	Name  string
	Items []PatItem
}

// DrumLaneDecl is one percussion row inside a drums block.
type DrumLaneDecl struct {
	Pos  Pos
	Name string
	Bars [][]rune // each bar is a slice of step symbols ('x', 'o', '.', '1'..'9')
}

// DrumsDecl defines a step-grid percussion pattern.
type DrumsDecl struct {
	Pos   Pos
	Name  string
	Step  int // default 16 (1/16th note per grid cell)
	Lanes []DrumLaneDecl
}

// TrackBind binds a Mega Drive hardware channel to an instrument and pattern sequence.
type TrackBind struct {
	Pos       Pos
	Channel   string // "fm1".."fm6", "psg1".."psg3", "noise", "dac"
	InstName  string
	Items     []PatItem
	TrackMods []Modifier
}

// SectionDecl defines a named multi-track bar-aligned section inside arrange.
type SectionDecl struct {
	Pos      Pos
	Name     string
	Bars     int // optional explicit bar count; 0 = inferred
	LoopMark bool
	Tracks   []TrackBind
}

// ArrangeDecl holds the ordered list of song sections.
type ArrangeDecl struct {
	Pos      Pos
	Sections []SectionDecl
}

// SfxLaneDecl defines one channel lane inside an atomic multi-channel SFX cue.
type SfxLaneDecl struct {
	Pos      Pos
	Class    string // "fm", "psg", "pcm"
	InstName string
	Items    []PatItem
	RateHz   int // optional override for pcm lane (e.g., `pcm kick: rate=14000`)
}

// SfxDecl defines an atomic multi-channel sound effect cue.
type SfxDecl struct {
	Pos      Pos
	Name     string
	Priority int
	Lanes    []SfxLaneDecl
}
