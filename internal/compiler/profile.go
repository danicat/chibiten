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

package compiler

import (
	"encoding/binary"
	"fmt"
	"math/bits"
	"sort"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/internal/arch/m68k"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/ir"
)

// FuncProfile holds static ROM size and 68000 hotspot metrics for a single
// compiled .text function or runtime helper.
type FuncProfile struct {
	Name       string
	TextBytes  uint32
	InsnCount  uint32
	MulDivOps  uint32 // Hardware MULU, MULS, DIVU, DIVS instructions
	CallOps    uint32 // JSR and BSR instructions
	LoopCount  uint32 // Backward branches and DBcc loop back-edges
	StackBytes uint32 // Prologue stack frame + callee-saved register bytes
}

// RodataSymbolProfile holds the compiled .rodata size for one read-only symbol.
type RodataSymbolProfile struct {
	Name  string
	Bytes uint32
}

// CodeProfile holds symbol-level .text and .rodata profiling results for a
// compiled 68000 unit.
type CodeProfile struct {
	TotalTextBytes   uint32
	TotalRodataBytes uint32
	Functions        []FuncProfile         // Sorted by TextBytes desc, then Name asc
	RodataSymbols    []RodataSymbolProfile // Sorted by Bytes desc, then Name asc
}

// ProfileM68kUnit inspects a compiled 68000 unit (and optional IR program) to
// compute per-function .text size, static 68000 hotspot metrics, and .rodata
// symbol sizes.
func ProfileM68kUnit(cu *m68k.CompiledUnit, prog *ir.Program) *CodeProfile {
	if cu == nil {
		return nil
	}

	var unit *ir.CPUUnit
	if prog != nil && len(prog.Units) > 0 {
		unit = prog.Units[0]
	}

	prof := &CodeProfile{
		TotalTextBytes:   uint32(len(cu.Code)),
		TotalRodataBytes: uint32(len(cu.Rodata)),
	}

	// Collect and sort .text symbols by section offset.
	var codeSyms []m68k.SymbolDef
	var roSyms []m68k.SymbolDef
	for _, sym := range cu.Symbols {
		switch sym.Section {
		case m68k.SecCode:
			codeSyms = append(codeSyms, sym)
		case m68k.SecRodata:
			roSyms = append(roSyms, sym)
		}
	}

	sort.Slice(codeSyms, func(i, j int) bool {
		if codeSyms[i].Offset != codeSyms[j].Offset {
			return codeSyms[i].Offset < codeSyms[j].Offset
		}
		return codeSyms[i].Name < codeSyms[j].Name
	})

	codeLen := uint32(len(cu.Code))
	prof.Functions = make([]FuncProfile, 0, len(codeSyms))
	for i, sym := range codeSyms {
		start := sym.Offset
		if start > codeLen {
			start = codeLen
		}
		end := codeLen
		for j := i + 1; j < len(codeSyms); j++ {
			if codeSyms[j].Offset > start {
				end = codeSyms[j].Offset
				break
			}
		}
		if end > codeLen {
			end = codeLen
		}
		if end < start {
			end = start
		}

		fp := FuncProfile{
			Name:      sym.Name,
			TextBytes: end - start,
		}
		if end > start {
			scanM68kFunc(cu.Code[start:end], &fp)
		}
		prof.Functions = append(prof.Functions, fp)
	}

	sort.Slice(prof.Functions, func(i, j int) bool {
		if prof.Functions[i].TextBytes != prof.Functions[j].TextBytes {
			return prof.Functions[i].TextBytes > prof.Functions[j].TextBytes
		}
		return prof.Functions[i].Name < prof.Functions[j].Name
	})

	// Map exact IR .rodata symbol sizes when available so alignment padding
	// between symbols does not skew individual symbol sizes.
	roSizeByName := make(map[string]uint32)
	if unit != nil {
		for _, g := range unit.Rodata {
			if g == nil {
				continue
			}
			var sz uint32
			if g.Type != nil && g.Type.Size > 0 {
				sz = g.Type.Size
			} else {
				sz = uint32(len(g.InitData))
			}
			roSizeByName[g.Name] = sz
		}
	}

	sort.Slice(roSyms, func(i, j int) bool {
		if roSyms[i].Offset != roSyms[j].Offset {
			return roSyms[i].Offset < roSyms[j].Offset
		}
		return roSyms[i].Name < roSyms[j].Name
	})

	roLen := uint32(len(cu.Rodata))
	prof.RodataSymbols = make([]RodataSymbolProfile, 0, len(roSyms))
	for i, sym := range roSyms {
		sz, ok := roSizeByName[sym.Name]
		if !ok {
			start := sym.Offset
			if start > roLen {
				start = roLen
			}
			end := roLen
			for j := i + 1; j < len(roSyms); j++ {
				if roSyms[j].Offset > start {
					end = roSyms[j].Offset
					break
				}
			}
			if end > roLen {
				end = roLen
			}
			if end > start {
				sz = end - start
			}
		}
		prof.RodataSymbols = append(prof.RodataSymbols, RodataSymbolProfile{
			Name:  sym.Name,
			Bytes: sz,
		})
	}

	sort.Slice(prof.RodataSymbols, func(i, j int) bool {
		if prof.RodataSymbols[i].Bytes != prof.RodataSymbols[j].Bytes {
			return prof.RodataSymbols[i].Bytes > prof.RodataSymbols[j].Bytes
		}
		return prof.RodataSymbols[i].Name < prof.RodataSymbols[j].Name
	})

	return prof
}

// ProfileCheck lowers and compiles the target 68000 package(s) without ROM/ISO
// packaging to produce symbol-level .text/.rodata hotspot metrics for
// `chibiten check -profile -top N` on Mega Drive and single-CPU Sega CD.
func ProfileCheck(cfg CheckConfig, patterns ...string) (*CodeProfile, error) {
	if len(patterns) == 0 {
		return nil, fmt.Errorf("compiler: at least one package pattern is required")
	}
	target, err := NormalizeTarget(cfg.Target)
	if err != nil {
		return nil, err
	}
	if target != TargetMegaDrive && target != TargetSegaCD {
		return nil, fmt.Errorf("compiler: 68000 code profiling is not supported for target %q", target)
	}

	flags := cfg.BuildFlags
	wramBudget := cfg.WRAMBudget
	irTarget := "md"
	if target == TargetSegaCD {
		if len(flags) == 0 {
			flags = segaCDSingleMainBuildFlags
		}
		if wramBudget == 0 {
			wramBudget = segaCDMainWRAMBudget
		}
		irTarget = "segacd"
	} else {
		flags = defaultBuildFlags(flags)
	}

	roots, err := loadPackages(cfg.Dir, flags, patterns...)
	if err != nil {
		return nil, err
	}
	checkRes, err := checker.CheckPackages(checker.Config{
		Dir:        cfg.Dir,
		BuildFlags: flags,
		WRAMBudget: wramBudget,
	}, roots)
	if err != nil {
		return nil, err
	}
	if !hasMainPackage(roots) {
		return nil, fmt.Errorf("compiler: -top code profiling requires a main package with func main()")
	}

	var runtimePkgs []*packages.Package
	if checkRes.UsesEbitenSubset {
		runtimePkgs, err = loadPackages(cfg.Dir, flags, "github.com/danicat/chibiten/internal/ebitenrt")
		if err != nil {
			return nil, fmt.Errorf("compiler: failed to load ebiten runtime: %w", err)
		}
		for _, rp := range runtimePkgs {
			if len(rp.Errors) > 0 {
				return nil, fmt.Errorf("compiler: ebiten runtime package %s load error: %s", rp.PkgPath, rp.Errors[0].Error())
			}
		}
	}

	prog, err := ir.LowerPackages(ir.LowerConfig{
		Target:        irTarget,
		Dir:           cfg.Dir,
		BuildFlags:    flags,
		RuntimePkgs:   runtimePkgs,
		DirectiveBake: checkRes.DirectiveBake,
	}, roots)
	if err != nil {
		return nil, fmt.Errorf("compiler: IR lowering failed: %w", err)
	}
	if len(prog.Units) < 1 || prog.Units[0] == nil || prog.Units[0].Arch != ir.ArchM68k {
		return nil, fmt.Errorf("compiler: expected primary 68000 CPUUnit, got %d units", len(prog.Units))
	}
	unit := prog.Units[0]
	if unit.Entry == nil {
		return nil, fmt.Errorf("compiler: missing entry function (expected package main with func main())")
	}
	if err := ir.OptimizeProgram(prog); err != nil {
		return nil, fmt.Errorf("compiler: IR optimization failed: %w", err)
	}
	if _, err := embedSegaCDZ80Units(prog, unit); err != nil {
		return nil, err
	}
	compiled, err := m68k.CompileUnit(unit)
	if err != nil {
		return nil, fmt.Errorf("compiler: 68000 codegen failed: %w", err)
	}
	return ProfileM68kUnit(compiled, prog), nil
}

// scanM68kFunc decodes base MC68000 instructions in code and populates static
// hotspot metrics on fp.
func scanM68kFunc(code []byte, fp *FuncProfile) {
	const (
		szB = 1
		szW = 2
		szL = 4
	)

	eaExt := func(off, sz int, mode, reg uint8) int {
		switch mode {
		case 0, 1, 2, 3, 4:
			return 0
		case 5, 6:
			return 2
		case 7:
			switch reg {
			case 0, 2, 3:
				return 2
			case 1:
				return 4
			case 4:
				if sz == szL {
					return 4
				}
				return 2
			}
		}
		return 0
	}

	inPrologue := true
	off := 0
	for off+2 <= len(code) {
		op := binary.BigEndian.Uint16(code[off : off+2])
		off += 2
		fp.InsnCount++

		mode := uint8((op >> 3) & 7)
		reg := uint8(op & 7)

		switch op >> 12 {
		case 0x0:
			inPrologue = false
			switch {
			case op == 0x003C || op == 0x007C || op == 0x023C || op == 0x027C || op == 0x0A3C || op == 0x0A7C:
				off += 2
			case (op & 0xF138) == 0x0108:
				off += 2 // MOVEP
			case (op & 0xF100) == 0x0100:
				off += eaExt(off, szB, mode, reg)
			case (op & 0xFF00) == 0x0800:
				off += 2
				off += eaExt(off, szB, mode, reg)
			default:
				szBits := (op >> 6) & 3
				sz := szB
				immLen := 2
				switch szBits {
				case 1:
					sz = szW
				case 2:
					sz = szL
					immLen = 4
				}
				off += immLen
				off += eaExt(off, sz, mode, reg)
			}

		case 0x1, 0x2, 0x3:
			sz := szB
			switch op >> 12 {
			case 0x2:
				sz = szL
			case 0x3:
				sz = szW
			}
			dstMode := uint8((op >> 6) & 7)
			dstReg := uint8((op >> 9) & 7)
			// Single-register callee save in prologue: MOVE.L Dn/An, -(A7)
			if inPrologue && sz == szL && dstMode == 4 && dstReg == 7 && (mode == 0 || mode == 1) {
				fp.StackBytes += 4
			} else {
				inPrologue = false
			}
			off += eaExt(off, sz, mode, reg)
			off += eaExt(off, sz, dstMode, dstReg)

		case 0x4:
			switch {
			case op == 0x4E71 || op == 0x4E73 || op == 0x4E75 || op == 0x4E70 || op == 0x4E76 || op == 0x4E77 || op == 0x4AFC:
				inPrologue = false
			case op == 0x4E72:
				inPrologue = false
				off += 2 // STOP #imm16
			case (op&0xFFF0) == 0x4E40 || (op&0xFFF8) == 0x4E58 || (op&0xFFF0) == 0x4E60:
				inPrologue = false // TRAP, UNLK, MOVE USP
			case (op & 0xFFF8) == 0x4E50:
				// LINK.W An, #disp16
				if off+2 <= len(code) {
					disp := int16(binary.BigEndian.Uint16(code[off : off+2]))
					if inPrologue && disp <= 0 {
						fp.StackBytes += 4 + uint32(-int32(disp))
					}
					off += 2
				}
			case (op & 0xFFC0) == 0x4E80:
				// JSR <ea>
				inPrologue = false
				fp.CallOps++
				off += eaExt(off, szL, mode, reg)
			case (op & 0xFFC0) == 0x4EC0:
				// JMP <ea>
				inPrologue = false
				off += eaExt(off, szL, mode, reg)
			case (op&0xFFF8) == 0x4840 || (op&0xFFF8) == 0x4880 || (op&0xFFF8) == 0x48C0:
				inPrologue = false // SWAP, EXT.W, EXT.L
			case (op&0xFB80) == 0x4880 && mode >= 2:
				// MOVEM
				sz := szW
				if (op & 0x0040) != 0 {
					sz = szL
				}
				if off+2 <= len(code) {
					mask := binary.BigEndian.Uint16(code[off : off+2])
					// MOVEM.L <regs>, -(A7) in prologue
					if inPrologue && op == 0x48E7 {
						fp.StackBytes += uint32(bits.OnesCount16(mask)) * 4
					} else {
						inPrologue = false
					}
					off += 2
				}
				off += eaExt(off, sz, mode, reg)
			case (op&0xFFC0) == 0x4840 && mode >= 2:
				inPrologue = false // PEA
				off += eaExt(off, szL, mode, reg)
			case (op & 0xF9C0) == 0x40C0:
				inPrologue = false // MOVE SR/CCR
				off += eaExt(off, szW, mode, reg)
			case (op & 0xF1C0) == 0x41C0:
				// LEA <ea>, An
				if inPrologue && op == 0x4FEF && off+2 <= len(code) {
					// LEA -disp16(A7), A7
					disp := int16(binary.BigEndian.Uint16(code[off : off+2]))
					if disp < 0 {
						fp.StackBytes += uint32(-int32(disp))
					} else {
						inPrologue = false
					}
				} else {
					inPrologue = false
				}
				off += eaExt(off, szL, mode, reg)
			case (op & 0xFF00) == 0x4A00:
				inPrologue = false // TST
				sz := [4]int{szB, szW, szL, szW}[(op>>6)&3]
				off += eaExt(off, sz, mode, reg)
			case (op&0xF100) == 0x4000 && ((op>>6)&3) < 3:
				inPrologue = false // NEGX, CLR, NEG, NOT
				sz := [4]int{szB, szW, szL, szW}[(op>>6)&3]
				off += eaExt(off, sz, mode, reg)
			default:
				inPrologue = false
			}

		case 0x5:
			if (op & 0x00C0) == 0x00C0 {
				inPrologue = false
				if mode == 1 {
					// DBcc Dn, disp16
					if off+2 <= len(code) {
						disp := int16(binary.BigEndian.Uint16(code[off : off+2]))
						if disp < 0 {
							fp.LoopCount++
						}
						off += 2
					}
				} else {
					off += eaExt(off, szB, mode, reg)
				}
			} else {
				sz := [4]int{szB, szW, szL, szW}[(op>>6)&3]
				// SUBQ.W/L #imm, A7 in omitFrame prologue
				if inPrologue && (op&0x0100) != 0 && mode == 1 && reg == 7 {
					q := uint32((op >> 9) & 7)
					if q == 0 {
						q = 8
					}
					fp.StackBytes += q
				} else {
					inPrologue = false
				}
				off += eaExt(off, sz, mode, reg)
			}

		case 0x6:
			inPrologue = false
			cond := (op >> 8) & 0xF
			disp8 := op & 0xFF
			var disp int16
			if disp8 == 0x00 {
				if off+2 <= len(code) {
					disp = int16(binary.BigEndian.Uint16(code[off : off+2]))
					off += 2
				}
			} else {
				disp = int16(int8(disp8))
			}
			if cond == 0x1 {
				fp.CallOps++ // BSR.S / BSR.W
			} else if disp < 0 {
				fp.LoopCount++ // Backward BRA / Bcc loop edge
			}

		case 0x7:
			inPrologue = false // MOVEQ

		case 0x8, 0xC:
			inPrologue = false
			opmode := (op >> 6) & 7
			if opmode == 3 || opmode == 7 {
				fp.MulDivOps++ // DIVU.W / DIVS.W / MULU.W / MULS.W
				off += eaExt(off, szW, mode, reg)
			} else if (op&0x01F0) == 0x0100 && opmode == 4 && mode <= 1 {
				// SBCD / ABCD
			} else if (op>>12) == 0xC && (opmode == 5 || opmode == 6) && mode <= 1 {
				// EXG
			} else {
				sz := [4]int{szB, szW, szL, szW}[opmode&3]
				off += eaExt(off, sz, mode, reg)
			}

		case 0x9, 0xD:
			opmode := (op >> 6) & 7
			if opmode == 3 || opmode == 7 {
				sz := szW
				if opmode == 7 {
					sz = szL
				}
				// SUBA.W/L #imm, A7 or ADDA.W/L #-imm, A7 in omitFrame prologue
				if inPrologue && ((op>>9)&7) == 7 && mode == 7 && reg == 4 {
					if (op >> 12) == 0x9 {
						if sz == szW && off+2 <= len(code) {
							imm := int16(binary.BigEndian.Uint16(code[off : off+2]))
							if imm > 0 {
								fp.StackBytes += uint32(imm)
							}
						} else if sz == szL && off+4 <= len(code) {
							imm := int32(binary.BigEndian.Uint32(code[off : off+4]))
							if imm > 0 {
								fp.StackBytes += uint32(imm)
							}
						}
					} else {
						if sz == szW && off+2 <= len(code) {
							imm := int16(binary.BigEndian.Uint16(code[off : off+2]))
							if imm < 0 {
								fp.StackBytes += uint32(-int32(imm))
							}
						} else if sz == szL && off+4 <= len(code) {
							imm := int32(binary.BigEndian.Uint32(code[off : off+4]))
							if imm < 0 {
								fp.StackBytes += uint32(-imm)
							}
						}
					}
				} else {
					inPrologue = false
				}
				off += eaExt(off, sz, mode, reg)
			} else if (op&0x0130) == 0x0100 && opmode >= 4 && mode <= 1 {
				inPrologue = false // ADDX / SUBX
			} else {
				inPrologue = false
				sz := [4]int{szB, szW, szL, szW}[opmode&3]
				off += eaExt(off, sz, mode, reg)
			}

		case 0xB:
			inPrologue = false
			opmode := (op >> 6) & 7
			if opmode == 3 || opmode == 7 {
				sz := szW
				if opmode == 7 {
					sz = szL
				}
				off += eaExt(off, sz, mode, reg)
			} else if opmode >= 4 && mode == 1 {
				// CMPM
			} else {
				sz := [4]int{szB, szW, szL, szW}[opmode&3]
				off += eaExt(off, sz, mode, reg)
			}

		case 0xE:
			inPrologue = false
			if (op & 0x00C0) == 0x00C0 {
				off += eaExt(off, szW, mode, reg)
			}

		default:
			inPrologue = false
		}
	}
}
