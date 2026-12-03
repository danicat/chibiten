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

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ParseString parses a .cmml source string (without resolving filesystem imports unless baseDir != "").
func ParseString(filename, src string) (*File, error) {
	return parseWithImports(filename, src, "", map[string]bool{})
}

// ParseFile reads and parses a .cmml file on disk, recursively resolving relative `import` directives.
func ParseFile(path string) (*File, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return nil, fmt.Errorf("cmml: read %s: %w", path, err)
	}
	return parseWithImports(abs, string(raw), filepath.Dir(abs), map[string]bool{abs: true})
}

func parseWithImports(filename, src, baseDir string, seen map[string]bool) (*File, error) {
	toks, err := tokenize(filename, src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	f, err := p.parseFile(filename)
	if err != nil {
		return nil, err
	}
	if len(f.Imports) > 0 && baseDir != "" {
		merged := &File{Path: filename}
		for _, imp := range f.Imports {
			impPath := imp
			if !filepath.IsAbs(impPath) {
				impPath = filepath.Join(baseDir, impPath)
			}
			impAbs, err := filepath.Abs(impPath)
			if err != nil {
				return nil, err
			}
			if seen[impAbs] {
				continue
			}
			seen[impAbs] = true
			raw, err := os.ReadFile(impAbs)
			if err != nil {
				return nil, fmt.Errorf("%s: import %q: %w", filename, imp, err)
			}
			sub, err := parseWithImports(impAbs, string(raw), filepath.Dir(impAbs), seen)
			if err != nil {
				return nil, err
			}
			appendFileDecls(merged, sub)
		}
		appendFileDecls(merged, f)
		merged.Imports = f.Imports
		return merged, nil
	}
	return f, nil
}

func appendFileDecls(dst, src *File) {
	dst.Songs = append(dst.Songs, src.Songs...)
	dst.Insts = append(dst.Insts, src.Insts...)
	dst.Macros = append(dst.Macros, src.Macros...)
	dst.Samples = append(dst.Samples, src.Samples...)
	dst.Patterns = append(dst.Patterns, src.Patterns...)
	dst.Drums = append(dst.Drums, src.Drums...)
	dst.Arranges = append(dst.Arranges, src.Arranges...)
	dst.SFX = append(dst.SFX, src.SFX...)
}

type parser struct {
	toks []token
	i    int
}

func (p *parser) cur() token {
	if p.i >= len(p.toks) {
		return token{kind: tokEOF}
	}
	return p.toks[p.i]
}

func (p *parser) peek(off int) token {
	idx := p.i + off
	if idx < 0 || idx >= len(p.toks) {
		return token{kind: tokEOF}
	}
	return p.toks[idx]
}

func (p *parser) next() token {
	t := p.cur()
	if p.i < len(p.toks) {
		p.i++
	}
	return t
}

func (p *parser) skipNewlines() {
	for p.cur().kind == tokNewline {
		p.next()
	}
}

func (p *parser) expect(k tokenKind, what string) (token, error) {
	t := p.cur()
	if t.kind != k {
		return token{}, fmt.Errorf("%s: expected %s, got %q", t.pos, what, t.lit)
	}
	p.next()
	return t, nil
}

func isTopKeyword(lit string) bool {
	switch lit {
	case "import", "song", "inst", "macro", "sample", "pattern", "drums", "arrange", "sfx":
		return true
	}
	return false
}

func (p *parser) parseFile(filename string) (*File, error) {
	f := &File{Path: filename}
	for {
		p.skipNewlines()
		t := p.cur()
		if t.kind == tokEOF {
			return f, nil
		}
		if t.kind != tokIdent {
			return nil, fmt.Errorf("%s: expected top-level declaration, got %q", t.pos, t.lit)
		}
		switch t.lit {
		case "import":
			p.next()
			strTok, err := p.expect(tokString, "import path string")
			if err != nil {
				return nil, err
			}
			f.Imports = append(f.Imports, strTok.lit)
		case "song":
			s, err := p.parseSong()
			if err != nil {
				return nil, err
			}
			f.Songs = append(f.Songs, s)
		case "inst":
			ins, err := p.parseInst()
			if err != nil {
				return nil, err
			}
			f.Insts = append(f.Insts, ins)
		case "macro":
			m, err := p.parseMacro()
			if err != nil {
				return nil, err
			}
			f.Macros = append(f.Macros, m)
		case "sample":
			sm, err := p.parseSample()
			if err != nil {
				return nil, err
			}
			f.Samples = append(f.Samples, sm)
		case "pattern":
			pat, err := p.parsePattern()
			if err != nil {
				return nil, err
			}
			f.Patterns = append(f.Patterns, pat)
		case "drums":
			dr, err := p.parseDrums()
			if err != nil {
				return nil, err
			}
			f.Drums = append(f.Drums, dr)
		case "arrange":
			arr, err := p.parseArrange()
			if err != nil {
				return nil, err
			}
			f.Arranges = append(f.Arranges, arr)
		case "sfx":
			fx, err := p.parseSfx()
			if err != nil {
				return nil, err
			}
			f.SFX = append(f.SFX, fx)
		default:
			return nil, fmt.Errorf("%s: unknown top-level keyword %q", t.pos, t.lit)
		}
	}
}

func (p *parser) parseSong() (SongDecl, error) {
	start := p.next() // "song"
	nameTok, err := p.expect(tokString, "song name string")
	if err != nil {
		return SongDecl{}, err
	}
	p.skipNewlines()
	if _, err := p.expect(tokLBrace, "'{'"); err != nil {
		return SongDecl{}, err
	}
	s := SongDecl{
		Pos:       start.pos,
		Name:      nameTok.lit,
		Tempo:     120,
		TimeNum:   4,
		TimeDen:   4,
		ClockMode: "60hz",
	}
	for {
		p.skipNewlines()
		if p.cur().kind == tokRBrace {
			p.next()
			return s, nil
		}
		if p.cur().kind == tokEOF {
			return SongDecl{}, fmt.Errorf("%s: unclosed song block", start.pos)
		}
		keyTok, err := p.expect(tokIdent, "song property")
		if err != nil {
			return SongDecl{}, err
		}
		if _, err := p.expect(tokEq, "'='"); err != nil {
			return SongDecl{}, err
		}
		switch keyTok.lit {
		case "tempo", "bpm":
			v, err := p.parseSignedInt()
			if err != nil {
				return SongDecl{}, err
			}
			s.Tempo = v
		case "time":
			n, err := p.parseSignedInt()
			if err != nil {
				return SongDecl{}, err
			}
			if _, err := p.expect(tokSlash, "'/' in time signature"); err != nil {
				return SongDecl{}, err
			}
			d, err := p.parseSignedInt()
			if err != nil {
				return SongDecl{}, err
			}
			s.TimeNum, s.TimeDen = n, d
		case "clock":
			ct := p.cur()
			if ct.kind == tokIdent && ct.lit == "timer_b" {
				p.next()
				if _, err := p.expect(tokLParen, "'('"); err != nil {
					return SongDecl{}, err
				}
				tb, err := p.parseSignedInt()
				if err != nil {
					return SongDecl{}, err
				}
				if _, err := p.expect(tokRParen, "')'"); err != nil {
					return SongDecl{}, err
				}
				s.ClockMode = "timer_b"
				s.TimerB = tb
			} else if ct.kind == tokNumber || ct.kind == tokIdent {
				p.next()
				s.ClockMode = strings.ToLower(ct.lit)
			} else {
				return SongDecl{}, fmt.Errorf("%s: invalid clock value %q", ct.pos, ct.lit)
			}
		case "lfo":
			valTok := p.next()
			raw := strings.ToLower(strings.TrimSuffix(valTok.lit, "hz"))
			if raw == "off" {
				s.HasLFO = false
				s.LFOHz = 0
			} else {
				hz, err := strconv.ParseFloat(raw, 64)
				if err != nil {
					return SongDecl{}, fmt.Errorf("%s: invalid lfo value %q", valTok.pos, valTok.lit)
				}
				s.HasLFO = hz > 0
				s.LFOHz = hz
			}
		default:
			return SongDecl{}, fmt.Errorf("%s: unknown song property %q", keyTok.pos, keyTok.lit)
		}
		if p.cur().kind == tokComma {
			p.next()
		}
	}
}

func (p *parser) parseInst() (InstDecl, error) {
	start := p.next() // "inst"
	kindTok, err := p.expect(tokIdent, "instrument kind ('fm' or 'psg')")
	if err != nil {
		return InstDecl{}, err
	}
	if kindTok.lit != "fm" && kindTok.lit != "psg" {
		return InstDecl{}, fmt.Errorf("%s: instrument kind must be 'fm' or 'psg', got %q", kindTok.pos, kindTok.lit)
	}
	nameTok, err := p.expect(tokIdent, "instrument name")
	if err != nil {
		return InstDecl{}, err
	}
	p.skipNewlines()
	if _, err := p.expect(tokLBrace, "'{'"); err != nil {
		return InstDecl{}, err
	}
	ins := InstDecl{
		Pos:  start.pos,
		Kind: kindTok.lit,
		Name: nameTok.lit,
		Rate: 1,
	}
	for {
		p.skipNewlines()
		if p.cur().kind == tokRBrace {
			p.next()
			return ins, nil
		}
		if p.cur().kind == tokEOF {
			return InstDecl{}, fmt.Errorf("%s: unclosed inst block %q", start.pos, ins.Name)
		}
		keyTok, err := p.expect(tokIdent, "inst field")
		if err != nil {
			return InstDecl{}, err
		}
		if keyTok.lit == "op1" || keyTok.lit == "op2" || keyTok.lit == "op3" || keyTok.lit == "op4" {
			opNum := int(keyTok.lit[2] - '0')
			opDecl, err := p.parseInstOp(keyTok.pos, opNum)
			if err != nil {
				return InstDecl{}, err
			}
			ins.Ops = append(ins.Ops, opDecl)
			continue
		}
		if _, err := p.expect(tokEq, "'='"); err != nil {
			return InstDecl{}, err
		}
		switch keyTok.lit {
		case "preset", "use":
			vTok := p.next()
			if vTok.kind != tokIdent && vTok.kind != tokString {
				return InstDecl{}, fmt.Errorf("%s: expected preset name, got %q", vTok.pos, vTok.lit)
			}
			ins.Preset = vTok.lit
		case "alg":
			v, err := p.parseSignedInt()
			if err != nil {
				return InstDecl{}, err
			}
			ins.Alg = &v
		case "fb":
			v, err := p.parseSignedInt()
			if err != nil {
				return InstDecl{}, err
			}
			ins.FB = &v
		case "ams":
			v, err := p.parseSignedInt()
			if err != nil {
				return InstDecl{}, err
			}
			ins.AMS = &v
		case "pms":
			v, err := p.parseSignedInt()
			if err != nil {
				return InstDecl{}, err
			}
			ins.PMS = &v
		case "pan":
			vTok := p.next()
			ins.Pan = vTok.lit
		case "macro":
			vTok, err := p.expect(tokIdent, "macro name")
			if err != nil {
				return InstDecl{}, err
			}
			ins.MacroName = vTok.lit
		case "env":
			list, err := p.parseIntList()
			if err != nil {
				return InstDecl{}, err
			}
			ins.Env = list
		case "arp":
			list, err := p.parseIntList()
			if err != nil {
				return InstDecl{}, err
			}
			ins.Arp = list
		case "pitch":
			list, err := p.parseIntList()
			if err != nil {
				return InstDecl{}, err
			}
			ins.Pitch = list
		case "noise":
			vTok, err := p.expect(tokIdent, "noise mode")
			if err != nil {
				return InstDecl{}, err
			}
			ins.NoiseMode = vTok.lit
		case "rate":
			r, err := p.parseTicksInt()
			if err != nil {
				return InstDecl{}, err
			}
			ins.Rate = r
		default:
			return InstDecl{}, fmt.Errorf("%s: unknown inst field %q", keyTok.pos, keyTok.lit)
		}
		if p.cur().kind == tokComma {
			p.next()
		}
	}
}

func (p *parser) parseInstOp(pos Pos, opNum int) (InstOpDecl, error) {
	p.skipNewlines()
	if _, err := p.expect(tokLBrace, "'{'"); err != nil {
		return InstOpDecl{}, err
	}
	od := InstOpDecl{Pos: pos, Op: opNum}
	for {
		p.skipNewlines()
		if p.cur().kind == tokRBrace {
			p.next()
			return od, nil
		}
		if p.cur().kind == tokEOF {
			return InstOpDecl{}, fmt.Errorf("%s: unclosed op%d block", pos, opNum)
		}
		kTok, err := p.expect(tokIdent, "FM operator parameter")
		if err != nil {
			return InstOpDecl{}, err
		}
		if _, err := p.expect(tokEq, "'='"); err != nil {
			return InstOpDecl{}, err
		}
		v, err := p.parseSignedInt()
		if err != nil {
			return InstOpDecl{}, err
		}
		switch strings.ToLower(kTok.lit) {
		case "dt":
			od.DT = &v
		case "mul":
			od.MUL = &v
		case "tl":
			od.TL = &v
		case "rs":
			od.RS = &v
		case "ar":
			od.AR = &v
		case "am":
			od.AM = &v
		case "d1r":
			od.D1R = &v
		case "d2r":
			od.D2R = &v
		case "sl", "d1l":
			od.SL = &v
		case "rr":
			od.RR = &v
		case "ssg":
			od.SSG = &v
		default:
			return InstOpDecl{}, fmt.Errorf("%s: unknown FM operator field %q", kTok.pos, kTok.lit)
		}
		if p.cur().kind == tokComma {
			p.next()
		}
	}
}

func (p *parser) parseMacro() (MacroDecl, error) {
	start := p.next() // "macro"
	nameTok, err := p.expect(tokIdent, "macro name")
	if err != nil {
		return MacroDecl{}, err
	}
	p.skipNewlines()
	if _, err := p.expect(tokLBrace, "'{'"); err != nil {
		return MacroDecl{}, err
	}
	m := MacroDecl{Pos: start.pos, Name: nameTok.lit, Rate: 1, LoopPoint: -1}
	for {
		p.skipNewlines()
		if p.cur().kind == tokRBrace {
			p.next()
			return m, nil
		}
		if p.cur().kind == tokEOF {
			return MacroDecl{}, fmt.Errorf("%s: unclosed macro block %q", start.pos, m.Name)
		}
		kTok, err := p.expect(tokIdent, "macro field")
		if err != nil {
			return MacroDecl{}, err
		}
		if _, err := p.expect(tokEq, "'='"); err != nil {
			return MacroDecl{}, err
		}
		switch kTok.lit {
		case "target":
			tTok, err := p.expect(tokIdent, "macro target")
			if err != nil {
				return MacroDecl{}, err
			}
			m.Target = tTok.lit
		case "steps":
			list, err := p.parseIntList()
			if err != nil {
				return MacroDecl{}, err
			}
			m.Steps = list
		case "rate":
			r, err := p.parseTicksInt()
			if err != nil {
				return MacroDecl{}, err
			}
			m.Rate = r
		case "loop":
			v, err := p.parseSignedInt()
			if err != nil {
				return MacroDecl{}, err
			}
			m.LoopPoint = v
		default:
			return MacroDecl{}, fmt.Errorf("%s: unknown macro field %q", kTok.pos, kTok.lit)
		}
		if p.cur().kind == tokComma {
			p.next()
		}
	}
}

func (p *parser) parseSample() (SampleDecl, error) {
	start := p.next() // "sample"
	nameTok, err := p.expect(tokIdent, "sample name")
	if err != nil {
		return SampleDecl{}, err
	}
	pathTok, err := p.expect(tokString, "sample WAV path string")
	if err != nil {
		return SampleDecl{}, err
	}
	sm := SampleDecl{
		Pos:   start.pos,
		Name:  nameTok.lit,
		Path:  pathTok.lit,
		Rate:  11025,
		Codec: "dpcm4",
	}
	if p.cur().kind == tokLBrace {
		p.next()
		for {
			p.skipNewlines()
			if p.cur().kind == tokRBrace {
				p.next()
				break
			}
			if p.cur().kind == tokEOF {
				return SampleDecl{}, fmt.Errorf("%s: unclosed sample block %q", start.pos, sm.Name)
			}
			kTok, err := p.expect(tokIdent, "sample field")
			if err != nil {
				return SampleDecl{}, err
			}
			if _, err := p.expect(tokEq, "'='"); err != nil {
				return SampleDecl{}, err
			}
			switch kTok.lit {
			case "rate":
				r, err := p.parseSignedInt()
				if err != nil {
					return SampleDecl{}, err
				}
				sm.Rate = r
			case "codec":
				cTok, err := p.expect(tokIdent, "codec ('pcm8' or 'dpcm4')")
				if err != nil {
					return SampleDecl{}, err
				}
				sm.Codec = cTok.lit
			case "loop":
				bTok, err := p.expect(tokIdent, "boolean")
				if err != nil {
					return SampleDecl{}, err
				}
				sm.Loop = bTok.lit == "true"
			default:
				return SampleDecl{}, fmt.Errorf("%s: unknown sample field %q", kTok.pos, kTok.lit)
			}
			if p.cur().kind == tokComma {
				p.next()
			}
		}
	}
	return sm, nil
}

func (p *parser) parsePattern() (PatternDecl, error) {
	start := p.next() // "pattern"
	nameTok, err := p.expect(tokIdent, "pattern name")
	if err != nil {
		return PatternDecl{}, err
	}
	useBraces := false
	if p.cur().kind == tokEq {
		p.next()
	} else if p.cur().kind == tokLBrace {
		useBraces = true
		p.next()
	} else {
		return PatternDecl{}, fmt.Errorf("%s: expected '=' or '{' after pattern %q", p.cur().pos, nameTok.lit)
	}

	var items []PatItem
	for {
		p.skipNewlines()
		t := p.cur()
		if t.kind == tokEOF {
			if useBraces {
				return PatternDecl{}, fmt.Errorf("%s: unclosed pattern %q", start.pos, nameTok.lit)
			}
			break
		}
		if useBraces && t.kind == tokRBrace {
			p.next()
			break
		}
		if !useBraces && t.kind == tokIdent && isTopKeyword(t.lit) {
			break
		}
		it, err := p.parsePatItem()
		if err != nil {
			return PatternDecl{}, err
		}
		items = append(items, it)
	}
	return PatternDecl{Pos: start.pos, Name: nameTok.lit, Items: items}, nil
}

func (p *parser) parsePatItem() (PatItem, error) {
	t := p.cur()
	switch t.kind {
	case tokPipe:
		p.next()
		return PatItem{Pos: t.pos, Kind: ItemBar, Repeat: 1}, nil
	case tokAt:
		mod, err := p.parseModifier()
		if err != nil {
			return PatItem{}, err
		}
		return PatItem{Pos: t.pos, Kind: ItemMod, Repeat: 1, Mods: []Modifier{mod}}, nil
	case tokLParen:
		return p.parseGroup()
	case tokLBracket:
		return p.parseChord()
	case tokColon:
		// Cross-bar tie continuation like `F5:8~ | :16`
		p.next()
		dur, err := p.parseDurExpr()
		if err != nil {
			return PatItem{}, err
		}
		it := PatItem{Pos: t.pos, Kind: ItemTieCont, Dur: dur, HasDur: true, Repeat: 1}
		if p.cur().kind == tokTilde {
			p.next()
			it.TrailingT = true
		}
		return p.parseTrailingRepeatAndMods(it)
	case tokNumber:
		// Frequency sweep like `950Hz->110Hz:140ms`
		first := p.next()
		if p.cur().kind == tokArrow {
			p.next()
			second := p.next()
			it := PatItem{Pos: first.pos, Kind: ItemSweep, SweepA: first.lit, SweepB: second.lit, Repeat: 1}
			if p.cur().kind == tokColon {
				p.next()
				dur, err := p.parseDurExpr()
				if err != nil {
					return PatItem{}, err
				}
				it.Dur = dur
				it.HasDur = true
			}
			return p.parseTrailingRepeatAndMods(it)
		}
		return PatItem{}, fmt.Errorf("%s: unexpected bare number %q in pattern", first.pos, first.lit)
	case tokIdent:
		// Rest, Note, Note->Note sweep, or Pattern/Inst Call
		tok := p.next()
		if tok.lit == "R" || tok.lit == "r" || tok.lit == "_" {
			it := PatItem{Pos: tok.pos, Kind: ItemRest, Repeat: 1}
			if p.cur().kind == tokColon {
				p.next()
				dur, err := p.parseDurExpr()
				if err != nil {
					return PatItem{}, err
				}
				it.Dur = dur
				it.HasDur = true
			}
			return p.parseTrailingRepeatAndMods(it)
		}
		if pitch, ok := ParsePitch(tok.lit); ok {
			if p.cur().kind == tokArrow {
				p.next()
				target := p.next()
				it := PatItem{Pos: tok.pos, Kind: ItemSweep, SweepA: tok.lit, SweepB: target.lit, Repeat: 1}
				if p.cur().kind == tokColon {
					p.next()
					dur, err := p.parseDurExpr()
					if err != nil {
						return PatItem{}, err
					}
					it.Dur = dur
					it.HasDur = true
				}
				return p.parseTrailingRepeatAndMods(it)
			}
			it := PatItem{Pos: tok.pos, Kind: ItemNote, Pitch: pitch, Repeat: 1}
			if p.cur().kind == tokColon {
				p.next()
				dur, err := p.parseDurExpr()
				if err != nil {
					return PatItem{}, err
				}
				it.Dur = dur
				it.HasDur = true
			}
			if p.cur().kind == tokTilde {
				p.next()
				it.TrailingT = true
			}
			return p.parseTrailingRepeatAndMods(it)
		}
		// Identifier call (pattern reference, drum name, or inline inst(pitch))
		it := PatItem{Pos: tok.pos, Kind: ItemCall, CallName: tok.lit, Repeat: 1}
		if p.cur().kind == tokLParen {
			p.next()
			var argParts []string
			for p.cur().kind != tokRParen && p.cur().kind != tokEOF {
				argParts = append(argParts, p.next().lit)
			}
			if _, err := p.expect(tokRParen, "')'"); err != nil {
				return PatItem{}, err
			}
			it.CallArg = strings.Join(argParts, "")
		}
		if p.cur().kind == tokColon {
			p.next()
			dur, err := p.parseDurExpr()
			if err != nil {
				return PatItem{}, err
			}
			it.Dur = dur
			it.HasDur = true
		}
		return p.parseTrailingRepeatAndMods(it)
	default:
		return PatItem{}, fmt.Errorf("%s: unexpected token %q in pattern", t.pos, t.lit)
	}
}

func (p *parser) parseGroup() (PatItem, error) {
	open := p.next() // '('
	it := PatItem{Pos: open.pos, Kind: ItemGroup, Repeat: 1}
	for {
		p.skipNewlines()
		if p.cur().kind == tokRParen {
			p.next()
			break
		}
		if p.cur().kind == tokEOF {
			return PatItem{}, fmt.Errorf("%s: unclosed '(' group", open.pos)
		}
		ch, err := p.parsePatItem()
		if err != nil {
			return PatItem{}, err
		}
		it.Children = append(it.Children, ch)
	}
	if p.cur().kind == tokColon {
		p.next()
		dur, err := p.parseDurExpr()
		if err != nil {
			return PatItem{}, err
		}
		it.Dur = dur
		it.HasDur = true
	}
	return p.parseTrailingRepeatAndMods(it)
}

func (p *parser) parseChord() (PatItem, error) {
	open := p.next() // '['
	it := PatItem{Pos: open.pos, Kind: ItemChord, Repeat: 1}
	for {
		if p.cur().kind == tokRBracket {
			p.next()
			break
		}
		if p.cur().kind == tokEOF {
			return PatItem{}, fmt.Errorf("%s: unclosed '[' chord", open.pos)
		}
		nt := p.next()
		pitch, ok := ParsePitch(nt.lit)
		if !ok {
			return PatItem{}, fmt.Errorf("%s: invalid pitch %q inside chord", nt.pos, nt.lit)
		}
		it.Chord = append(it.Chord, pitch)
	}
	if len(it.Chord) == 0 || len(it.Chord) > 4 {
		return PatItem{}, fmt.Errorf("%s: YM2612 Ch3 chord must have 1..4 notes, got %d", open.pos, len(it.Chord))
	}
	if p.cur().kind == tokColon {
		p.next()
		dur, err := p.parseDurExpr()
		if err != nil {
			return PatItem{}, err
		}
		it.Dur = dur
		it.HasDur = true
	}
	if p.cur().kind == tokTilde {
		p.next()
		it.TrailingT = true
	}
	return p.parseTrailingRepeatAndMods(it)
}

func (p *parser) parseDurExpr() (DurationSpec, error) {
	var sb strings.Builder
	first := p.cur()
	if first.kind != tokNumber {
		return DurationSpec{}, fmt.Errorf("%s: expected duration after ':', got %q", first.pos, first.lit)
	}
	sb.WriteString(p.next().lit)
	// Handle explicit fraction like 3/8
	if p.cur().kind == tokSlash {
		sb.WriteByte('/')
		p.next()
		den, err := p.expect(tokNumber, "fraction denominator")
		if err != nil {
			return DurationSpec{}, err
		}
		sb.WriteString(den.lit)
	}
	// Handle chained ties inside duration like 1~1 or 2.~8t, WITHOUT consuming trailing `~ |`.
	for p.cur().kind == tokTilde && p.peek(1).kind == tokNumber {
		p.next() // '~'
		sb.WriteByte('~')
		sb.WriteString(p.next().lit)
		if p.cur().kind == tokSlash {
			sb.WriteByte('/')
			p.next()
			den, err := p.expect(tokNumber, "fraction denominator")
			if err != nil {
				return DurationSpec{}, err
			}
			sb.WriteString(den.lit)
		}
	}
	d, err := ParseDurationExpr(sb.String())
	if err != nil {
		return DurationSpec{}, fmt.Errorf("%s: %w", first.pos, err)
	}
	return d, nil
}

func (p *parser) parseTrailingRepeatAndMods(it PatItem) (PatItem, error) {
	for {
		if p.cur().kind == tokStar {
			p.next()
			n, err := p.parseSignedInt()
			if err != nil || n < 1 {
				return PatItem{}, fmt.Errorf("%s: repeat count after '*' must be >= 1", it.Pos)
			}
			it.Repeat *= n
			continue
		}
		if p.cur().kind == tokAt {
			mod, err := p.parseModifier()
			if err != nil {
				return PatItem{}, err
			}
			it.Mods = append(it.Mods, mod)
			continue
		}
		break
	}
	return it, nil
}

func (p *parser) parseModifier() (Modifier, error) {
	at := p.next() // '@'
	t := p.cur()
	// Transposition shorthand @+12 or @-12
	if t.kind == tokPlus || t.kind == tokMinus {
		sign := p.next().lit
		numTok, err := p.expect(tokNumber, "semitone shift")
		if err != nil {
			return Modifier{}, err
		}
		return Modifier{Pos: at.pos, Name: sign + numTok.lit}, nil
	}
	nameTok, err := p.expect(tokIdent, "modifier name after '@'")
	if err != nil {
		return Modifier{}, err
	}
	mod := Modifier{Pos: at.pos, Name: nameTok.lit}
	if p.cur().kind == tokEq {
		p.next()
		val := ""
		if p.cur().kind == tokMinus || p.cur().kind == tokPlus {
			val += p.next().lit
		}
		vTok := p.next()
		if vTok.kind == tokEOF || vTok.kind == tokNewline {
			return Modifier{}, fmt.Errorf("%s: missing value after @%s=", at.pos, mod.Name)
		}
		val += vTok.lit
		mod.Value = val
	} else if p.cur().kind == tokLParen {
		p.next()
		for p.cur().kind != tokRParen && p.cur().kind != tokEOF {
			arg := ""
			if p.cur().kind == tokMinus || p.cur().kind == tokPlus {
				arg += p.next().lit
			}
			arg += p.next().lit
			mod.Args = append(mod.Args, arg)
			if p.cur().kind == tokComma {
				p.next()
			}
		}
		if _, err := p.expect(tokRParen, "')'"); err != nil {
			return Modifier{}, err
		}
	}
	return mod, nil
}

func (p *parser) parseDrums() (DrumsDecl, error) {
	start := p.next() // "drums"
	nameTok, err := p.expect(tokIdent, "drums pattern name")
	if err != nil {
		return DrumsDecl{}, err
	}
	step := 16
	if p.cur().kind == tokIdent && strings.HasPrefix(p.cur().lit, "l") {
		if v, err := strconv.Atoi(p.cur().lit[1:]); err == nil && v > 0 {
			step = v
			p.next()
		}
	}
	p.skipNewlines()
	if _, err := p.expect(tokLBrace, "'{'"); err != nil {
		return DrumsDecl{}, err
	}
	dr := DrumsDecl{Pos: start.pos, Name: nameTok.lit, Step: step}
	for {
		p.skipNewlines()
		if p.cur().kind == tokRBrace {
			p.next()
			return dr, nil
		}
		if p.cur().kind == tokEOF {
			return DrumsDecl{}, fmt.Errorf("%s: unclosed drums block %q", start.pos, dr.Name)
		}
		laneTok, err := p.expect(tokIdent, "drum lane name")
		if err != nil {
			return DrumsDecl{}, err
		}
		if _, err := p.expect(tokColon, "':' after drum lane name"); err != nil {
			return DrumsDecl{}, err
		}
		lane := DrumLaneDecl{Pos: laneTok.pos, Name: laneTok.lit}
		var curBar []rune
		inBar := false
		for p.cur().kind != tokNewline && p.cur().kind != tokRBrace && p.cur().kind != tokEOF {
			t := p.next()
			switch t.kind {
			case tokPipe:
				if inBar && len(curBar) > 0 {
					lane.Bars = append(lane.Bars, curBar)
					curBar = nil
				}
				inBar = true
			case tokDot:
				curBar = append(curBar, '.')
			case tokIdent, tokNumber:
				for _, ch := range t.lit {
					switch ch {
					case 'x', 'X', 'o', 'O', '.', '_', '1', '2', '3', '4', '5', '6', '7', '8', '9':
						curBar = append(curBar, ch)
					default:
						return DrumsDecl{}, fmt.Errorf("%s: invalid drum grid symbol %q", t.pos, string(ch))
					}
				}
			default:
				return DrumsDecl{}, fmt.Errorf("%s: unexpected token %q in drum lane %q", t.pos, t.lit, lane.Name)
			}
		}
		if len(curBar) > 0 {
			lane.Bars = append(lane.Bars, curBar)
		}
		dr.Lanes = append(dr.Lanes, lane)
	}
}

func (p *parser) parseArrange() (ArrangeDecl, error) {
	start := p.next() // "arrange"
	p.skipNewlines()
	if _, err := p.expect(tokLBrace, "'{'"); err != nil {
		return ArrangeDecl{}, err
	}
	arr := ArrangeDecl{Pos: start.pos}
	for {
		p.skipNewlines()
		if p.cur().kind == tokRBrace {
			p.next()
			return arr, nil
		}
		if p.cur().kind == tokEOF {
			return ArrangeDecl{}, fmt.Errorf("%s: unclosed arrange block", start.pos)
		}
		loopMark := false
		if p.cur().kind == tokAt {
			mod, err := p.parseModifier()
			if err != nil {
				return ArrangeDecl{}, err
			}
			if mod.Name != "loop" {
				return ArrangeDecl{}, fmt.Errorf("%s: unexpected @%s before section (expected @loop)", mod.Pos, mod.Name)
			}
			loopMark = true
			p.skipNewlines()
		}
		secTok, err := p.expect(tokIdent, "'section'")
		if err != nil || secTok.lit != "section" {
			return ArrangeDecl{}, fmt.Errorf("%s: expected 'section', got %q", secTok.pos, secTok.lit)
		}
		nameTok, err := p.expect(tokIdent, "section name")
		if err != nil {
			return ArrangeDecl{}, err
		}
		bars := 0
		if p.cur().kind == tokLParen {
			p.next()
			n, err := p.parseSignedInt()
			if err != nil || n <= 0 {
				return ArrangeDecl{}, fmt.Errorf("%s: section bar count must be > 0", nameTok.pos)
			}
			bars = n
			if p.cur().kind == tokIdent && (p.cur().lit == "bar" || p.cur().lit == "bars") {
				p.next()
			}
			if _, err := p.expect(tokRParen, "')'"); err != nil {
				return ArrangeDecl{}, err
			}
		}
		p.skipNewlines()
		if _, err := p.expect(tokLBrace, "'{'"); err != nil {
			return ArrangeDecl{}, err
		}
		sec := SectionDecl{Pos: secTok.pos, Name: nameTok.lit, Bars: bars, LoopMark: loopMark}
		for {
			p.skipNewlines()
			if p.cur().kind == tokRBrace {
				p.next()
				break
			}
			if p.cur().kind == tokEOF {
				return ArrangeDecl{}, fmt.Errorf("%s: unclosed section %q", secTok.pos, sec.Name)
			}
			chTok, err := p.expect(tokIdent, "channel id (fm1..fm6, psg1..psg3, noise, dac)")
			if err != nil {
				return ArrangeDecl{}, err
			}
			instName := ""
			if p.cur().kind == tokIdent {
				instName = p.next().lit
			}
			if _, err := p.expect(tokColon, "':' after channel binding"); err != nil {
				return ArrangeDecl{}, err
			}
			tb := TrackBind{Pos: chTok.pos, Channel: strings.ToLower(chTok.lit), InstName: instName}
			for p.cur().kind != tokNewline && p.cur().kind != tokRBrace && p.cur().kind != tokEOF {
				if p.cur().kind == tokAt {
					mod, err := p.parseModifier()
					if err != nil {
						return ArrangeDecl{}, err
					}
					tb.TrackMods = append(tb.TrackMods, mod)
					continue
				}
				it, err := p.parsePatItem()
				if err != nil {
					return ArrangeDecl{}, err
				}
				tb.Items = append(tb.Items, it)
			}
			sec.Tracks = append(sec.Tracks, tb)
		}
		arr.Sections = append(arr.Sections, sec)
	}
}

func (p *parser) parseSfx() (SfxDecl, error) {
	start := p.next() // "sfx"
	nameTok, err := p.expect(tokString, "sfx name string")
	if err != nil {
		return SfxDecl{}, err
	}
	p.skipNewlines()
	if _, err := p.expect(tokLBrace, "'{'"); err != nil {
		return SfxDecl{}, err
	}
	fx := SfxDecl{Pos: start.pos, Name: nameTok.lit, Priority: 5}
	for {
		p.skipNewlines()
		if p.cur().kind == tokRBrace {
			p.next()
			return fx, nil
		}
		if p.cur().kind == tokEOF {
			return SfxDecl{}, fmt.Errorf("%s: unclosed sfx block %q", start.pos, fx.Name)
		}
		kTok, err := p.expect(tokIdent, "sfx field or lane ('prio', 'fm', 'psg', 'pcm')")
		if err != nil {
			return SfxDecl{}, err
		}
		if kTok.lit == "prio" || kTok.lit == "priority" {
			if _, err := p.expect(tokEq, "'='"); err != nil {
				return SfxDecl{}, err
			}
			pr, err := p.parseSignedInt()
			if err != nil {
				return SfxDecl{}, err
			}
			fx.Priority = pr
			continue
		}
		if kTok.lit != "fm" && kTok.lit != "psg" && kTok.lit != "pcm" {
			return SfxDecl{}, fmt.Errorf("%s: unknown sfx lane/field %q", kTok.pos, kTok.lit)
		}
		instTok, err := p.expect(tokIdent, "instrument or sample name")
		if err != nil {
			return SfxDecl{}, err
		}
		if _, err := p.expect(tokColon, "':'"); err != nil {
			return SfxDecl{}, err
		}
		lane := SfxLaneDecl{Pos: kTok.pos, Class: kTok.lit, InstName: instTok.lit}
		for p.cur().kind != tokNewline && p.cur().kind != tokRBrace && p.cur().kind != tokEOF {
			if lane.Class == "pcm" && p.cur().kind == tokIdent && p.cur().lit == "rate" && p.peek(1).kind == tokEq {
				p.next()
				p.next()
				r, err := p.parseSignedInt()
				if err != nil {
					return SfxDecl{}, err
				}
				lane.RateHz = r
				continue
			}
			it, err := p.parsePatItem()
			if err != nil {
				return SfxDecl{}, err
			}
			lane.Items = append(lane.Items, it)
		}
		fx.Lanes = append(fx.Lanes, lane)
	}
}

func (p *parser) parseSignedInt() (int, error) {
	sign := 1
	if p.cur().kind == tokMinus {
		sign = -1
		p.next()
	} else if p.cur().kind == tokPlus {
		p.next()
	}
	t, err := p.expect(tokNumber, "integer")
	if err != nil {
		return 0, err
	}
	v, err := strconv.Atoi(t.lit)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid integer %q", t.pos, t.lit)
	}
	return sign * v, nil
}

func (p *parser) parseTicksInt() (int, error) {
	t := p.next()
	raw := strings.TrimSuffix(t.lit, "t")
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("%s: expected positive tick count, got %q", t.pos, t.lit)
	}
	return v, nil
}

func (p *parser) parseIntList() ([]int, error) {
	if _, err := p.expect(tokLBracket, "'['"); err != nil {
		return nil, err
	}
	var out []int
	for {
		p.skipNewlines()
		if p.cur().kind == tokRBracket {
			p.next()
			return out, nil
		}
		v, err := p.parseSignedInt()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
		if p.cur().kind == tokComma {
			p.next()
		}
	}
}

// ParsePitch parses scientific pitch notation C0..B7 (case-insensitive, with #/s or b accidentals).
// C0 = 0, C4 = 48, A4 = 57, B7 = 95.
func ParsePitch(lit string) (int, bool) {
	if len(lit) < 2 || len(lit) > 3 {
		return 0, false
	}
	var base int
	switch lit[0] {
	case 'C', 'c':
		base = 0
	case 'D', 'd':
		base = 2
	case 'E', 'e':
		base = 4
	case 'F', 'f':
		base = 5
	case 'G', 'g':
		base = 7
	case 'A', 'a':
		base = 9
	case 'B', 'b':
		base = 11
	default:
		return 0, false
	}
	idx := 1
	if idx < len(lit) && (lit[idx] == '#' || lit[idx] == 's') {
		base++
		idx++
	} else if idx < len(lit) && lit[idx] == 'b' {
		base--
		idx++
	}
	if idx != len(lit)-1 || lit[idx] < '0' || lit[idx] > '7' {
		return 0, false
	}
	oct := int(lit[idx] - '0')
	note := oct*12 + base
	if note < 0 || note > 95 {
		return 0, false
	}
	return note, true
}
