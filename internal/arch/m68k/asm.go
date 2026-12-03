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

package m68k

import (
	"fmt"
	"strconv"
	"strings"
)

// AssembleText assembles base MC68000 assembly source into em.
// Statements may be separated by newlines or semicolons; // comments are stripped.
// Local labels (lbl:) and forward branch resolution are supported within src.
func AssembleText(em *Emitter, src string) error {
	if em == nil {
		return fmt.Errorf("m68k asm: nil emitter")
	}
	wasPeep := em.peepEnabled
	em.peepEnabled = false
	em.resetPeep()
	defer func() {
		em.resetPeep()
		em.peepEnabled = wasPeep
	}()

	type asmStmt struct {
		line int
		text string
	}
	var stmts []asmStmt
	lines := strings.Split(src, "\n")
	for lineIdx, rawLine := range lines {
		if idx := strings.Index(rawLine, "//"); idx >= 0 {
			rawLine = rawLine[:idx]
		}
		for _, part := range strings.Split(rawLine, ";") {
			trimmed := strings.TrimSpace(part)
			if trimmed != "" {
				stmts = append(stmts, asmStmt{line: lineIdx + 1, text: trimmed})
			}
		}
	}

	labels := make(map[string]Label)
	defined := make(map[string]bool)
	getLabel := func(name string) Label {
		if l, ok := labels[name]; ok {
			return l
		}
		l := em.NewLabel()
		labels[name] = l
		return l
	}

	for _, st := range stmts {
		text := st.text
		for {
			colon := strings.IndexByte(text, ':')
			if colon < 0 {
				break
			}
			prefix := strings.TrimSpace(text[:colon])
			if !isValidAsmLabel(prefix) {
				break
			}
			key := strings.ToLower(prefix)
			if defined[key] {
				return fmt.Errorf("m68k asm line %d: duplicate label %q", st.line, prefix)
			}
			defined[key] = true
			if err := em.Bind(getLabel(key)); err != nil {
				return fmt.Errorf("m68k asm line %d: %w", st.line, err)
			}
			text = strings.TrimSpace(text[colon+1:])
			if text == "" {
				break
			}
		}
		if text == "" {
			continue
		}
		if err := assembleStmt(em, text, getLabel); err != nil {
			return fmt.Errorf("m68k asm line %d (%q): %w", st.line, text, err)
		}
	}

	for name := range labels {
		if !defined[name] {
			return fmt.Errorf("m68k asm: undefined label %q", name)
		}
	}
	return em.Err()
}

func isValidAsmLabel(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' || c == '.'
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isAlpha {
			return false
		}
		if !isAlpha && !isDigit {
			return false
		}
	}
	return true
}

func assembleStmt(em *Emitter, stmt string, getLabel func(string) Label) error {
	opTok, rest := splitFirstWord(stmt)
	opUpper := strings.ToUpper(opTok)

	mnemonic := opUpper
	sz := SizeW
	hasSize := false
	isShort := false
	if dot := strings.IndexByte(opUpper, '.'); dot >= 0 {
		mnemonic = opUpper[:dot]
		sfx := opUpper[dot+1:]
		hasSize = true
		switch sfx {
		case "B":
			sz = SizeB
		case "W":
			sz = SizeW
		case "L":
			sz = SizeL
		case "S":
			isShort = true
		default:
			return fmt.Errorf("invalid size suffix .%s", sfx)
		}
	}

	ops, err := splitOperands(rest)
	if err != nil {
		return err
	}

	switch mnemonic {
	case "NOP":
		if len(ops) != 0 {
			return fmt.Errorf("NOP takes 0 operands")
		}
		return em.Nop()
	case "RTS":
		if len(ops) != 0 {
			return fmt.Errorf("RTS takes 0 operands")
		}
		return em.Rts()
	case "RTE":
		if len(ops) != 0 {
			return fmt.Errorf("RTE takes 0 operands")
		}
		return em.Rte()
	case "STOP":
		if len(ops) != 1 {
			return fmt.Errorf("STOP takes 1 operand")
		}
		imm, err := parseImmOperand(ops[0])
		if err != nil {
			return err
		}
		return em.Stop(uint16(imm))

	case "MOVE":
		if len(ops) != 2 {
			return fmt.Errorf("MOVE takes 2 operands")
		}
		if isShort {
			return fmt.Errorf("invalid size .S on MOVE")
		}
		if strings.EqualFold(ops[1], "SR") {
			src, err := parseEA(ops[0])
			if err != nil {
				return err
			}
			return em.MoveToSR(src)
		}
		if strings.EqualFold(ops[0], "SR") {
			dst, err := parseEA(ops[1])
			if err != nil {
				return err
			}
			return em.MoveFromSR(dst)
		}
		if strings.EqualFold(ops[1], "CCR") {
			src, err := parseEA(ops[0])
			if err != nil {
				return err
			}
			return em.MoveToCCR(src)
		}
		src, err := parseEA(ops[0])
		if err != nil {
			return err
		}
		dst, err := parseEA(ops[1])
		if err != nil {
			return err
		}
		if dst.Kind == EAAddrReg {
			return em.MoveA(sz, src, AReg(dst.Reg))
		}
		return em.Move(sz, src, dst)

	case "MOVEA":
		if len(ops) != 2 {
			return fmt.Errorf("MOVEA takes 2 operands")
		}
		src, err := parseEA(ops[0])
		if err != nil {
			return err
		}
		dst, ok := parseAReg(ops[1])
		if !ok {
			return fmt.Errorf("MOVEA destination must be An, got %q", ops[1])
		}
		return em.MoveA(sz, src, dst)

	case "MOVEQ":
		if len(ops) != 2 {
			return fmt.Errorf("MOVEQ takes 2 operands")
		}
		if hasSize && sz != SizeL {
			return fmt.Errorf("MOVEQ only supports .L")
		}
		imm, err := parseImmOperand(ops[0])
		if err != nil {
			return err
		}
		if imm < -128 || imm > 255 {
			return fmt.Errorf("MOVEQ immediate %d out of 8-bit range", imm)
		}
		dst, ok := parseDReg(ops[1])
		if !ok {
			return fmt.Errorf("MOVEQ destination must be Dn, got %q", ops[1])
		}
		return em.MoveQ(int8(imm), dst)

	case "ADD", "SUB":
		if len(ops) != 2 {
			return fmt.Errorf("%s takes 2 operands", mnemonic)
		}
		src, err := parseEA(ops[0])
		if err != nil {
			return err
		}
		dst, err := parseEA(ops[1])
		if err != nil {
			return err
		}
		if dst.Kind == EAAddrReg {
			if mnemonic == "ADD" {
				return em.AddA(sz, src, AReg(dst.Reg))
			}
			return em.SubA(sz, src, AReg(dst.Reg))
		}
		if src.Kind == EAImm && dst.Kind != EADataReg {
			if mnemonic == "ADD" {
				return em.AddI(sz, src.Addr, dst)
			}
			return em.SubI(sz, src.Addr, dst)
		}
		if mnemonic == "ADD" {
			return em.Add(sz, src, dst)
		}
		return em.Sub(sz, src, dst)

	case "ADDA", "SUBA":
		if len(ops) != 2 {
			return fmt.Errorf("%s takes 2 operands", mnemonic)
		}
		src, err := parseEA(ops[0])
		if err != nil {
			return err
		}
		dst, ok := parseAReg(ops[1])
		if !ok {
			return fmt.Errorf("%s destination must be An, got %q", mnemonic, ops[1])
		}
		if mnemonic == "ADDA" {
			return em.AddA(sz, src, dst)
		}
		return em.SubA(sz, src, dst)

	case "ADDQ", "SUBQ":
		if len(ops) != 2 {
			return fmt.Errorf("%s takes 2 operands", mnemonic)
		}
		imm, err := parseImmOperand(ops[0])
		if err != nil {
			return err
		}
		if imm < 1 || imm > 8 {
			return fmt.Errorf("%s immediate %d out of range 1..8", mnemonic, imm)
		}
		dst, err := parseEA(ops[1])
		if err != nil {
			return err
		}
		if mnemonic == "ADDQ" {
			return em.AddQ(sz, uint8(imm), dst)
		}
		return em.SubQ(sz, uint8(imm), dst)

	case "ADDI", "SUBI":
		if len(ops) != 2 {
			return fmt.Errorf("%s takes 2 operands", mnemonic)
		}
		imm, err := parseImmOperand(ops[0])
		if err != nil {
			return err
		}
		dst, err := parseEA(ops[1])
		if err != nil {
			return err
		}
		if mnemonic == "ADDI" {
			return em.AddI(sz, uint32(imm), dst)
		}
		return em.SubI(sz, uint32(imm), dst)

	case "AND", "OR":
		if len(ops) != 2 {
			return fmt.Errorf("%s takes 2 operands", mnemonic)
		}
		src, err := parseEA(ops[0])
		if err != nil {
			return err
		}
		dst, err := parseEA(ops[1])
		if err != nil {
			return err
		}
		if src.Kind == EAImm && dst.Kind != EADataReg {
			if mnemonic == "AND" {
				return em.AndI(sz, src.Addr, dst)
			}
			return em.OrI(sz, src.Addr, dst)
		}
		if mnemonic == "AND" {
			return em.And(sz, src, dst)
		}
		return em.Or(sz, src, dst)

	case "ANDI", "ORI":
		if len(ops) != 2 {
			return fmt.Errorf("%s takes 2 operands", mnemonic)
		}
		imm, err := parseImmOperand(ops[0])
		if err != nil {
			return err
		}
		if strings.EqualFold(ops[1], "SR") {
			if mnemonic == "ANDI" {
				return em.AndISR(uint16(imm))
			}
			return em.OrISR(uint16(imm))
		}
		if strings.EqualFold(ops[1], "CCR") {
			if mnemonic == "ANDI" {
				return em.AndICCR(uint8(imm))
			}
			return em.OrICCR(uint8(imm))
		}
		dst, err := parseEA(ops[1])
		if err != nil {
			return err
		}
		if mnemonic == "ANDI" {
			return em.AndI(sz, uint32(imm), dst)
		}
		return em.OrI(sz, uint32(imm), dst)

	case "EOR":
		if len(ops) != 2 {
			return fmt.Errorf("EOR takes 2 operands")
		}
		if strings.HasPrefix(strings.TrimSpace(ops[0]), "#") {
			imm, err := parseImmOperand(ops[0])
			if err != nil {
				return err
			}
			dst, err := parseEA(ops[1])
			if err != nil {
				return err
			}
			return em.EorI(sz, uint32(imm), dst)
		}
		src, ok := parseDReg(ops[0])
		if !ok {
			return fmt.Errorf("EOR source must be Dn or #imm, got %q", ops[0])
		}
		dst, err := parseEA(ops[1])
		if err != nil {
			return err
		}
		return em.Eor(sz, src, dst)

	case "EORI":
		if len(ops) != 2 {
			return fmt.Errorf("EORI takes 2 operands")
		}
		imm, err := parseImmOperand(ops[0])
		if err != nil {
			return err
		}
		dst, err := parseEA(ops[1])
		if err != nil {
			return err
		}
		return em.EorI(sz, uint32(imm), dst)

	case "CLR", "TST", "NEG", "NOT":
		if len(ops) != 1 {
			return fmt.Errorf("%s takes 1 operand", mnemonic)
		}
		dst, err := parseEA(ops[0])
		if err != nil {
			return err
		}
		switch mnemonic {
		case "CLR":
			return em.Clr(sz, dst)
		case "TST":
			return em.Tst(sz, dst)
		case "NEG":
			return em.Neg(sz, dst)
		default:
			return em.Not(sz, dst)
		}

	case "CMP":
		if len(ops) != 2 {
			return fmt.Errorf("CMP takes 2 operands")
		}
		src, err := parseEA(ops[0])
		if err != nil {
			return err
		}
		dst, err := parseEA(ops[1])
		if err != nil {
			return err
		}
		if dst.Kind == EAAddrReg {
			return em.CmpA(sz, src, AReg(dst.Reg))
		}
		if src.Kind == EAImm && dst.Kind != EADataReg {
			return em.CmpI(sz, src.Addr, dst)
		}
		if dst.Kind != EADataReg {
			return fmt.Errorf("CMP destination must be Dn or An (or use CMPI), got %q", ops[1])
		}
		return em.Cmp(sz, src, DReg(dst.Reg))

	case "CMPA":
		if len(ops) != 2 {
			return fmt.Errorf("CMPA takes 2 operands")
		}
		src, err := parseEA(ops[0])
		if err != nil {
			return err
		}
		dst, ok := parseAReg(ops[1])
		if !ok {
			return fmt.Errorf("CMPA destination must be An, got %q", ops[1])
		}
		return em.CmpA(sz, src, dst)

	case "CMPI":
		if len(ops) != 2 {
			return fmt.Errorf("CMPI takes 2 operands")
		}
		imm, err := parseImmOperand(ops[0])
		if err != nil {
			return err
		}
		dst, err := parseEA(ops[1])
		if err != nil {
			return err
		}
		return em.CmpI(sz, uint32(imm), dst)

	case "SWAP":
		if len(ops) != 1 {
			return fmt.Errorf("SWAP takes 1 operand")
		}
		dn, ok := parseDReg(ops[0])
		if !ok {
			return fmt.Errorf("SWAP operand must be Dn, got %q", ops[0])
		}
		return em.Swap(dn)

	case "EXT":
		if len(ops) != 1 {
			return fmt.Errorf("EXT takes 1 operand")
		}
		dn, ok := parseDReg(ops[0])
		if !ok {
			return fmt.Errorf("EXT operand must be Dn, got %q", ops[0])
		}
		if sz == SizeL {
			return em.ExtL(dn)
		}
		if sz == SizeW {
			return em.ExtW(dn)
		}
		return fmt.Errorf("EXT requires .W or .L")

	case "LSL", "LSR", "ASL", "ASR":
		if len(ops) == 1 {
			if hasSize && sz != SizeW {
				return fmt.Errorf("memory %s only supports .W", mnemonic)
			}
			dst, err := parseEA(ops[0])
			if err != nil {
				return err
			}
			switch mnemonic {
			case "LSL":
				return em.LslMem(dst)
			case "LSR":
				return em.LsrMem(dst)
			case "ASL":
				return em.AslMem(dst)
			default:
				return em.AsrMem(dst)
			}
		}
		if len(ops) != 2 {
			return fmt.Errorf("%s takes 1 or 2 operands", mnemonic)
		}
		dst, ok := parseDReg(ops[1])
		if !ok {
			return fmt.Errorf("%s destination must be Dn, got %q", mnemonic, ops[1])
		}
		if strings.HasPrefix(strings.TrimSpace(ops[0]), "#") {
			cnt, err := parseImmOperand(ops[0])
			if err != nil {
				return err
			}
			if cnt < 1 || cnt > 8 {
				return fmt.Errorf("%s immediate count %d out of range 1..8", mnemonic, cnt)
			}
			switch mnemonic {
			case "LSL":
				return em.LslImm(sz, uint8(cnt), dst)
			case "LSR":
				return em.LsrImm(sz, uint8(cnt), dst)
			case "ASL":
				return em.AslImm(sz, uint8(cnt), dst)
			default:
				return em.AsrImm(sz, uint8(cnt), dst)
			}
		}
		cntReg, ok := parseDReg(ops[0])
		if !ok {
			return fmt.Errorf("%s count must be #imm or Dn, got %q", mnemonic, ops[0])
		}
		switch mnemonic {
		case "LSL":
			return em.LslReg(sz, cntReg, dst)
		case "LSR":
			return em.LsrReg(sz, cntReg, dst)
		case "ASL":
			return em.AslReg(sz, cntReg, dst)
		default:
			return em.AsrReg(sz, cntReg, dst)
		}

	case "LEA":
		if len(ops) != 2 {
			return fmt.Errorf("LEA takes 2 operands")
		}
		if hasSize && sz != SizeL {
			return fmt.Errorf("LEA only supports .L")
		}
		src, err := parseEA(ops[0])
		if err != nil {
			return err
		}
		dst, ok := parseAReg(ops[1])
		if !ok {
			return fmt.Errorf("LEA destination must be An, got %q", ops[1])
		}
		return em.Lea(src, dst)

	case "PEA":
		if len(ops) != 1 {
			return fmt.Errorf("PEA takes 1 operand")
		}
		src, err := parseEA(ops[0])
		if err != nil {
			return err
		}
		return em.Pea(src)

	case "JMP", "JSR":
		if len(ops) != 1 {
			return fmt.Errorf("%s takes 1 operand", mnemonic)
		}
		target, err := parseEA(ops[0])
		if err != nil {
			return err
		}
		if mnemonic == "JMP" {
			return em.Jmp(target)
		}
		return em.Jsr(target)

	case "BRA", "BSR":
		if len(ops) != 1 {
			return fmt.Errorf("%s takes 1 label operand", mnemonic)
		}
		if hasSize && !isShort && sz != SizeW {
			return fmt.Errorf("%s only supports .S or .W", mnemonic)
		}
		if !isValidAsmLabel(ops[0]) {
			return fmt.Errorf("invalid branch label %q", ops[0])
		}
		lbl := getLabel(strings.ToLower(ops[0]))
		if mnemonic == "BRA" {
			if isShort {
				return em.BraS(lbl)
			}
			return em.BraW(lbl)
		}
		if isShort {
			return em.BsrS(lbl)
		}
		return em.BsrW(lbl)

	case "BEQ", "BNE", "BLT", "BLE", "BGT", "BGE", "BCC", "BHS", "BCS", "BLO", "BPL", "BMI", "BHI", "BLS", "BVC", "BVS":
		if len(ops) != 1 {
			return fmt.Errorf("%s takes 1 label operand", mnemonic)
		}
		if hasSize && !isShort && sz != SizeW {
			return fmt.Errorf("%s only supports .S or .W", mnemonic)
		}
		if !isValidAsmLabel(ops[0]) {
			return fmt.Errorf("invalid branch label %q", ops[0])
		}
		cond, ok := parseBranchCond(mnemonic)
		if !ok {
			return fmt.Errorf("unknown branch condition %s", mnemonic)
		}
		lbl := getLabel(strings.ToLower(ops[0]))
		if isShort {
			return em.BccS(cond, lbl)
		}
		return em.BccW(cond, lbl)

	case "DBRA", "DBF", "DBEQ", "DBNE", "DBLT", "DBLE", "DBGT", "DBGE", "DBCC", "DBCS", "DBPL", "DBMI", "DBHI", "DBLS", "DBVC", "DBVS", "DBT":
		if len(ops) != 2 {
			return fmt.Errorf("%s takes 2 operands (Dn, label)", mnemonic)
		}
		dn, ok := parseDReg(ops[0])
		if !ok {
			return fmt.Errorf("%s first operand must be Dn, got %q", mnemonic, ops[0])
		}
		if !isValidAsmLabel(ops[1]) {
			return fmt.Errorf("invalid branch label %q", ops[1])
		}
		cond, ok := parseDBccCond(mnemonic)
		if !ok {
			return fmt.Errorf("unknown DBcc condition %s", mnemonic)
		}
		return em.DBcc(cond, dn, getLabel(strings.ToLower(ops[1])))

	case "BTST", "BCHG", "BCLR", "BSET":
		if len(ops) != 2 {
			return fmt.Errorf("%s takes 2 operands", mnemonic)
		}
		dst, err := parseEA(ops[1])
		if err != nil {
			return err
		}
		if strings.HasPrefix(strings.TrimSpace(ops[0]), "#") {
			bit, err := parseImmOperand(ops[0])
			if err != nil {
				return err
			}
			if bit < 0 || bit > 31 {
				return fmt.Errorf("%s bit index %d out of range 0..31", mnemonic, bit)
			}
			switch mnemonic {
			case "BTST":
				return em.BtstImm(uint8(bit), dst)
			case "BCHG":
				return em.BchgImm(uint8(bit), dst)
			case "BCLR":
				return em.BclrImm(uint8(bit), dst)
			default:
				return em.BsetImm(uint8(bit), dst)
			}
		}
		bitReg, ok := parseDReg(ops[0])
		if !ok {
			return fmt.Errorf("%s bit operand must be #imm or Dn, got %q", mnemonic, ops[0])
		}
		switch mnemonic {
		case "BTST":
			return em.BtstReg(bitReg, dst)
		case "BCHG":
			return em.BchgReg(bitReg, dst)
		case "BCLR":
			return em.BclrReg(bitReg, dst)
		default:
			return em.BsetReg(bitReg, dst)
		}

	case "MULU", "MULS", "DIVU", "DIVS":
		if len(ops) != 2 {
			return fmt.Errorf("%s takes 2 operands", mnemonic)
		}
		src, err := parseEA(ops[0])
		if err != nil {
			return err
		}
		dst, ok := parseDReg(ops[1])
		if !ok {
			return fmt.Errorf("%s destination must be Dn, got %q", mnemonic, ops[1])
		}
		switch mnemonic {
		case "MULU":
			return em.MulU(src, dst)
		case "MULS":
			return em.MulS(src, dst)
		case "DIVU":
			return em.DivU(src, dst)
		default:
			return em.DivS(src, dst)
		}

	default:
		return fmt.Errorf("unsupported mnemonic %q", mnemonic)
	}
}

func parseBranchCond(m string) (Cond, bool) {
	switch m {
	case "BHI":
		return CondHI, true
	case "BLS":
		return CondLS, true
	case "BCC", "BHS":
		return CondCC, true
	case "BCS", "BLO":
		return CondCS, true
	case "BNE":
		return CondNE, true
	case "BEQ":
		return CondEQ, true
	case "BVC":
		return CondVC, true
	case "BVS":
		return CondVS, true
	case "BPL":
		return CondPL, true
	case "BMI":
		return CondMI, true
	case "BGE":
		return CondGE, true
	case "BLT":
		return CondLT, true
	case "BGT":
		return CondGT, true
	case "BLE":
		return CondLE, true
	default:
		return 0, false
	}
}

func parseDBccCond(m string) (Cond, bool) {
	switch m {
	case "DBRA", "DBF":
		return CondF, true
	case "DBT":
		return CondT, true
	default:
		return parseBranchCond("B" + m[2:])
	}
}

func splitFirstWord(s string) (string, string) {
	s = strings.TrimSpace(s)
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' {
			return s[:i], strings.TrimSpace(s[i+1:])
		}
	}
	return s, ""
}

func splitOperands(rest string) ([]string, error) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return nil, nil
	}
	var out []string
	depth := 0
	start := 0
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("unbalanced parentheses in %q", rest)
			}
		case ',':
			if depth == 0 {
				op := strings.TrimSpace(rest[start:i])
				if op == "" {
					return nil, fmt.Errorf("empty operand in %q", rest)
				}
				out = append(out, op)
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("unbalanced parentheses in %q", rest)
	}
	tail := strings.TrimSpace(rest[start:])
	if tail == "" {
		return nil, fmt.Errorf("trailing comma in %q", rest)
	}
	out = append(out, tail)
	return out, nil
}

func parseDReg(s string) (DReg, bool) {
	u := strings.ToUpper(strings.TrimSpace(s))
	if len(u) == 2 && u[0] == 'D' && u[1] >= '0' && u[1] <= '7' {
		return DReg(u[1] - '0'), true
	}
	return 0, false
}

func parseAReg(s string) (AReg, bool) {
	u := strings.ToUpper(strings.TrimSpace(s))
	if u == "SP" {
		return SP, true
	}
	if len(u) == 2 && u[0] == 'A' && u[1] >= '0' && u[1] <= '7' {
		return AReg(u[1] - '0'), true
	}
	return 0, false
}

func parseImmOperand(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") {
		return 0, fmt.Errorf("expected immediate #..., got %q", s)
	}
	return parseAsmNumber(strings.TrimSpace(s[1:]))
}

func parseAsmNumber(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty number")
	}
	neg := false
	switch s[0] {
	case '-':
		neg = true
		s = strings.TrimSpace(s[1:])
	case '+':
		s = strings.TrimSpace(s[1:])
	}
	var val uint64
	var err error
	switch {
	case strings.HasPrefix(s, "$"):
		val, err = strconv.ParseUint(s[1:], 16, 64)
	case strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X"):
		val, err = strconv.ParseUint(s[2:], 16, 64)
	case strings.HasPrefix(s, "%"):
		val, err = strconv.ParseUint(s[1:], 2, 64)
	default:
		val, err = strconv.ParseUint(s, 10, 64)
	}
	if err != nil {
		return 0, fmt.Errorf("invalid number %q: %w", s, err)
	}
	if neg {
		return -int64(val), nil
	}
	return int64(val), nil
}

func parseIndexSpec(s string) (isA bool, reg uint8, idxSz IndexSize, ok bool) {
	s = strings.ToUpper(strings.TrimSpace(s))
	idxSz = IndexW
	if dot := strings.IndexByte(s, '.'); dot >= 0 {
		switch s[dot+1:] {
		case "W":
			idxSz = IndexW
		case "L":
			idxSz = IndexL
		default:
			return false, 0, 0, false
		}
		s = s[:dot]
	}
	if d, isD := parseDReg(s); isD {
		return false, uint8(d), idxSz, true
	}
	if a, isAR := parseAReg(s); isAR {
		return true, uint8(a), idxSz, true
	}
	return false, 0, 0, false
}

func parseIndexedEA(disp int64, baseStr, idxStr string) (EA, error) {
	if disp < -128 || disp > 127 {
		return EA{}, fmt.Errorf("index displacement %d out of int8 range -128..127", disp)
	}
	base, ok := parseAReg(baseStr)
	if !ok {
		return EA{}, fmt.Errorf("invalid base address register %q", baseStr)
	}
	isA, xreg, idxSz, ok := parseIndexSpec(idxStr)
	if !ok {
		return EA{}, fmt.Errorf("invalid index register %q", idxStr)
	}
	if isA {
		return IdxA(int8(disp), base, AReg(xreg), idxSz), nil
	}
	return IdxD(int8(disp), base, DReg(xreg), idxSz), nil
}

func parseEA(s string) (EA, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return EA{}, fmt.Errorf("empty operand")
	}
	if d, ok := parseDReg(s); ok {
		return Dn(d), nil
	}
	if a, ok := parseAReg(s); ok {
		return An(a), nil
	}
	if strings.HasPrefix(s, "#") {
		n, err := parseImmOperand(s)
		if err != nil {
			return EA{}, err
		}
		return Imm(uint32(n)), nil
	}
	if strings.HasPrefix(s, "-(") && strings.HasSuffix(s, ")") {
		inner := s[2 : len(s)-1]
		if a, ok := parseAReg(inner); ok {
			return PreDec(a), nil
		}
		return EA{}, fmt.Errorf("invalid predecrement operand %q", s)
	}
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")+") {
		inner := s[1 : len(s)-2]
		if a, ok := parseAReg(inner); ok {
			return PostInc(a), nil
		}
		return EA{}, fmt.Errorf("invalid postincrement operand %q", s)
	}
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		inner := strings.TrimSpace(s[1 : len(s)-1])
		if a, ok := parseAReg(inner); ok {
			return Ind(a), nil
		}
		parts, err := splitOperands(inner)
		if err != nil {
			return EA{}, err
		}
		switch len(parts) {
		case 2:
			if _, ok := parseAReg(parts[0]); ok {
				return parseIndexedEA(0, parts[0], parts[1])
			}
			disp, err := parseAsmNumber(parts[0])
			if err != nil {
				return EA{}, fmt.Errorf("invalid displacement in %q: %w", s, err)
			}
			base, ok := parseAReg(parts[1])
			if !ok {
				return EA{}, fmt.Errorf("invalid base register in %q", s)
			}
			if disp < -32768 || disp > 32767 {
				return EA{}, fmt.Errorf("16-bit displacement %d out of range", disp)
			}
			return Disp(int16(disp), base), nil
		case 3:
			disp, err := parseAsmNumber(parts[0])
			if err != nil {
				return EA{}, fmt.Errorf("invalid index displacement in %q: %w", s, err)
			}
			return parseIndexedEA(disp, parts[1], parts[2])
		default:
			return EA{}, fmt.Errorf("invalid indirect operand %q", s)
		}
	}
	if lp := strings.IndexByte(s, '('); lp > 0 && strings.HasSuffix(s, ")") {
		dispStr := strings.TrimSpace(s[:lp])
		inner := strings.TrimSpace(s[lp+1 : len(s)-1])
		disp, err := parseAsmNumber(dispStr)
		if err != nil {
			return EA{}, fmt.Errorf("invalid displacement in %q: %w", s, err)
		}
		parts, err := splitOperands(inner)
		if err != nil {
			return EA{}, err
		}
		switch len(parts) {
		case 1:
			base, ok := parseAReg(parts[0])
			if !ok {
				return EA{}, fmt.Errorf("invalid base register in %q", s)
			}
			if disp < -32768 || disp > 32767 {
				return EA{}, fmt.Errorf("16-bit displacement %d out of range", disp)
			}
			return Disp(int16(disp), base), nil
		case 2:
			return parseIndexedEA(disp, parts[0], parts[1])
		default:
			return EA{}, fmt.Errorf("invalid displaced operand %q", s)
		}
	}

	// Absolute address: $C00004, $C00004.L, $1234.W
	addrStr := s
	isWordAbs := false
	upper := strings.ToUpper(s)
	if strings.HasSuffix(upper, ".W") {
		isWordAbs = true
		addrStr = s[:len(s)-2]
	} else if strings.HasSuffix(upper, ".L") {
		addrStr = s[:len(s)-2]
	}
	addr, err := parseAsmNumber(addrStr)
	if err != nil {
		return EA{}, fmt.Errorf("invalid operand %q: %w", s, err)
	}
	if isWordAbs {
		if addr < -32768 || addr > 65535 {
			return EA{}, fmt.Errorf("16-bit absolute address %d out of range", addr)
		}
		return AbsW(int16(addr)), nil
	}
	return AbsL(uint32(addr)), nil
}
