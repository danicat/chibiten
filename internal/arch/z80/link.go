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

package z80

import (
	"encoding/binary"
	"fmt"
)

// Mega Drive Z80 RAM layout constants (0x0000..0x1FFF = 8,192 bytes).
const (
	RAMSize     = uint16(0x2000) // 8 KB total Z80 RAM
	CodeBase    = uint16(0x0040) // Immediately after reset (0x0000) and IM 1 IRQ (0x0038) vectors
	MailboxBase = uint16(0x1F00) // 256-byte shared 68K <-> Z80 mailbox (0x1F00..0x1FFF)
	MailboxSize = uint16(0x0100)
	InitialSP   = MailboxBase // Stack grows down from 0x1F00 below the mailbox
	MinStack    = uint16(0x0080)
)

// CompiledUnit holds Z80 machine code, static data sections, symbols, and
// relocations produced from a single ArchZ80 ir.CPUUnit.
type CompiledUnit struct {
	Code        []byte
	Rodata      []byte
	Data        []byte
	BSSSize     uint32
	EntrySymbol string
	IRQSymbol   string
	StackBytes  uint32
	Symbols     map[string]SymbolDef
	Relocs      []Reloc
	// RSTTargets optionally populates Z80 RST vectors 0x08, 0x10, 0x18, 0x20, 0x28, 0x30.
	// Special names "__z80_leave" and "__z80_leave_bc" emit inline 5-6 byte epilogues;
	// any other non-empty symbol emits a 3-byte JP target inside its 8-byte RST slot.
	RSTTargets [6]string
	// NoPageCross maps global symbol names that use 8-bit page-local array indexing
	// (RelocLo8/RelocHi8) to their byte span; Link verifies each stays inside a single 256-byte page.
	NoPageCross map[string]uint32
}

// LinkedImage holds the final flat Z80 RAM binary (starting at 0x0000) ready for
// upload to Mega Drive Z80 RAM via md.Z80LoadDriver, plus section metrics.
type LinkedImage struct {
	Binary     []byte
	CodeBase   uint16
	RodataBase uint16
	DataBase   uint16
	BSSBase    uint16
	BSSEnd     uint16
	EntryAddr  uint16
	IRQAddr    uint16
	Symbols    map[string]uint16
}

// Link lays out a CompiledUnit into Mega Drive's 8 KB Z80 RAM (0x0000..0x1EFF,
// reserving 0x1F00..0x1FFF for the shared 68K<->Z80 mailbox), emits the reset
// and IM 1 interrupt vectors, applies all relocations, and validates RAM + stack budget.
func Link(cu *CompiledUnit) (*LinkedImage, error) {
	if cu == nil {
		return nil, fmt.Errorf("z80: cannot link nil CompiledUnit")
	}
	if cu.EntrySymbol == "" {
		return nil, fmt.Errorf("z80: missing entry symbol")
	}

	codeBase := uint32(CodeBase)
	rodataBase := codeBase + uint32(len(cu.Code))
	dataBase := rodataBase + uint32(len(cu.Rodata))
	bssBase := dataBase + uint32(len(cu.Data))
	bssEnd := bssBase + cu.BSSSize

	stackNeed := cu.StackBytes
	if stackNeed < uint32(MinStack) {
		stackNeed = uint32(MinStack)
	}
	if bssEnd+stackNeed > uint32(InitialSP) {
		return nil, fmt.Errorf("z80: Z80 RAM overflow: code=%d rodata=%d data=%d bss=%d stack=%d total=%d > limit=%d",
			len(cu.Code), len(cu.Rodata), len(cu.Data), cu.BSSSize, stackNeed, bssEnd+stackNeed, InitialSP)
	}

	secBase := func(s Section) (uint32, error) {
		switch s {
		case SecCode:
			return codeBase, nil
		case SecRodata:
			return rodataBase, nil
		case SecData:
			return dataBase, nil
		case SecBSS:
			return bssBase, nil
		default:
			return 0, fmt.Errorf("z80: invalid section %d", s)
		}
	}

	resolvedSyms := make(map[string]uint16, len(cu.Symbols))
	for name, def := range cu.Symbols {
		base, err := secBase(def.Section)
		if err != nil {
			return nil, err
		}
		addr := base + uint32(def.Offset)
		if addr > 0xFFFF {
			return nil, fmt.Errorf("z80: symbol %q address 0x%X out of 16-bit range", name, addr)
		}
		resolvedSyms[name] = uint16(addr)
	}

	for sym, span := range cu.NoPageCross {
		addr, ok := resolvedSyms[sym]
		if !ok {
			return nil, fmt.Errorf("z80: no-page-cross symbol %q not defined", sym)
		}
		if span == 0 || (uint32(addr)&0xFF)+span > 256 {
			return nil, fmt.Errorf("z80: no-page-cross symbol %q at 0x%04X (span %d) crosses 256-byte page boundary", sym, addr, span)
		}
	}

	entryAddr, ok := resolvedSyms[cu.EntrySymbol]
	if !ok {
		return nil, fmt.Errorf("z80: entry symbol %q not defined", cu.EntrySymbol)
	}
	var irqAddr uint16
	if cu.IRQSymbol != "" {
		addr, ok := resolvedSyms[cu.IRQSymbol]
		if !ok {
			return nil, fmt.Errorf("z80: IRQ symbol %q not defined", cu.IRQSymbol)
		}
		irqAddr = addr
	}

	// Build flat image covering 0x0000..bssEnd (zero-initializing BSS so Z80LoadDriver
	// leaves BSS guaranteed zeroed without needing a runtime zero loop).
	img := make([]byte, bssEnd)

	// 0x0000..0x0007: Reset vector -> DI; LD SP, InitialSP; IM 1; JR 0x003B
	// 0x003B..0x003D: JP entryAddr (leaves all six RST slots 0x08..0x30 completely free!).
	img[0x00] = 0xF3 // DI
	img[0x01] = 0x31 // LD SP, nn
	binary.LittleEndian.PutUint16(img[0x02:0x04], InitialSP)
	img[0x04] = 0xED // IM 1
	img[0x05] = 0x56
	img[0x06] = 0x18 // JR +0x33 -> 0x003B
	img[0x07] = 0x33

	// Populate optional RST 08h..30h vector slots (each 8 bytes: 0x08, 0x10, 0x18, 0x20, 0x28, 0x30).
	// When __z80_ym_write0/1 is promoted to an RST slot, inline its 6-byte body directly into
	// the vector slot and point its symbol there (saves 5 B in .text + 10 T per call!).
	for slot, target := range cu.RSTTargets {
		if target == "" {
			continue
		}
		vecAddr := (slot + 1) * 8
		switch target {
		case "__z80_enter":
			// POP IY; PUSH IX; LD IX,0; ADD IX,SP; JP (IY) (12 bytes inline at 0x08..0x13, consuming slot 0x10).
			if slot != 0 || cu.RSTTargets[1] != "" {
				return nil, fmt.Errorf("z80: inline __z80_enter requires RST 08h with RST 10h unused (slots=%q)", cu.RSTTargets)
			}
			copy(img[vecAddr:], []byte{0xFD, 0xE1, 0xDD, 0xE5, 0xDD, 0x21, 0x00, 0x00, 0xDD, 0x39, 0xFD, 0xE9})
		case "__z80_leave":
			// LD SP, IX; POP IX; RET (5 bytes inline inside 8-byte RST slot)
			copy(img[vecAddr:], []byte{0xDD, 0xF9, 0xDD, 0xE1, 0xC9})
		case "__z80_leave_bc":
			// LD SP, IX; POP IX; POP BC; RET (6 bytes inline inside 8-byte RST slot)
			copy(img[vecAddr:], []byte{0xDD, 0xF9, 0xDD, 0xE1, 0xC1, 0xC9})
		case "__z80_ym_write0", "__z80_ym_write1":
			tailAddr, ok := resolvedSyms["__z80_ym_write_t"]
			if !ok {
				return nil, fmt.Errorf("z80: RST 0x%02X target %q requires __z80_ym_write_t", vecAddr, target)
			}
			port := uint16(0x4000)
			if target == "__z80_ym_write1" {
				port = 0x4002
			}
			// LD HL, 0x4000/0x4002; JP __z80_ym_write_t (6 bytes inline inside 8-byte RST slot)
			img[vecAddr] = 0x21
			binary.LittleEndian.PutUint16(img[vecAddr+1:vecAddr+3], port)
			img[vecAddr+3] = 0xC3
			binary.LittleEndian.PutUint16(img[vecAddr+4:vecAddr+6], tailAddr)
			resolvedSyms[target] = uint16(vecAddr)
		default:
			tAddr, ok := resolvedSyms[target]
			if !ok {
				return nil, fmt.Errorf("z80: RST 0x%02X target %q not defined", vecAddr, target)
			}
			img[vecAddr] = 0xC3 // JP tAddr
			binary.LittleEndian.PutUint16(img[vecAddr+1:vecAddr+3], tAddr)
		}
	}

	// 0x0038: IM 1 interrupt vector (Mega Drive VBlank IRQ).
	if irqAddr != 0 {
		img[0x38] = 0xC3 // JP irqAddr
		binary.LittleEndian.PutUint16(img[0x39:0x3B], irqAddr)
	} else {
		img[0x38] = 0xFB // EI
		img[0x39] = 0xED // RETI
		img[0x3A] = 0x4D
	}
	// 0x003B: Reset trampoline target -> JP entryAddr
	img[0x3B] = 0xC3
	binary.LittleEndian.PutUint16(img[0x3C:0x3E], entryAddr)

	copy(img[codeBase:], cu.Code)
	copy(img[rodataBase:], cu.Rodata)
	copy(img[dataBase:], cu.Data)

	// Apply all relocations directly inside the flat Z80 RAM image.
	for _, r := range cu.Relocs {
		base, err := secBase(r.Section)
		if err != nil {
			return nil, err
		}
		targetAddr, ok := resolvedSyms[r.Target]
		if !ok {
			return nil, fmt.Errorf("z80: undefined relocation target %q", r.Target)
		}
		resolved := int32(targetAddr) + r.Addend
		if resolved < 0 || resolved > 0xFFFF {
			return nil, fmt.Errorf("z80: resolved address 0x%X for %q out of 16-bit range", resolved, r.Target)
		}
		patchPos := base + r.Offset
		switch r.Kind {
		case RelocAbs16:
			if patchPos+2 > uint32(len(img)) {
				return nil, fmt.Errorf("z80: reloc16 offset 0x%X out of bounds (len 0x%X)", patchPos, len(img))
			}
			binary.LittleEndian.PutUint16(img[patchPos:patchPos+2], uint16(resolved))
		case RelocAbs32LE:
			if patchPos+4 > uint32(len(img)) {
				return nil, fmt.Errorf("z80: reloc32 offset 0x%X out of bounds (len 0x%X)", patchPos, len(img))
			}
			binary.LittleEndian.PutUint32(img[patchPos:patchPos+4], uint32(resolved))
		case RelocLo8:
			if patchPos+1 > uint32(len(img)) {
				return nil, fmt.Errorf("z80: relocLo8 offset 0x%X out of bounds (len 0x%X)", patchPos, len(img))
			}
			img[patchPos] = byte(resolved & 0xFF)
		case RelocHi8:
			if patchPos+1 > uint32(len(img)) {
				return nil, fmt.Errorf("z80: relocHi8 offset 0x%X out of bounds (len 0x%X)", patchPos, len(img))
			}
			img[patchPos] = byte((resolved >> 8) & 0xFF)
		default:
			return nil, fmt.Errorf("z80: unsupported relocation kind %d", r.Kind)
		}
	}

	return &LinkedImage{
		Binary:     img,
		CodeBase:   uint16(codeBase),
		RodataBase: uint16(rodataBase),
		DataBase:   uint16(dataBase),
		BSSBase:    uint16(bssBase),
		BSSEnd:     uint16(bssEnd),
		EntryAddr:  entryAddr,
		IRQAddr:    irqAddr,
		Symbols:    resolvedSyms,
	}, nil
}
