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
	"encoding/binary"
	"fmt"
)

// Section identifies which binary segment owns a symbol or relocation.
type Section uint8

const (
	SecCode Section = iota
	SecRodata
	SecData
	SecBSS
)

func (s Section) String() string {
	switch s {
	case SecCode:
		return ".text"
	case SecRodata:
		return ".rodata"
	case SecData:
		return ".data"
	case SecBSS:
		return ".bss"
	default:
		return fmt.Sprintf("section(%d)", s)
	}
}

// SymbolDef records the section and section-relative byte offset of a symbol.
type SymbolDef struct {
	Name    string
	Section Section
	Offset  uint32
}

// RelocKind identifies the encoding of a relocation slot.
type RelocKind uint8

const (
	// RelocAbs32 patches a 32-bit big-endian absolute address slot.
	RelocAbs32 RelocKind = iota
)

// Reloc records an unresolved symbol reference inside a compiled section.
type Reloc struct {
	Section Section
	Offset  uint32
	Target  string
	Addend  int32
	Kind    RelocKind
}

// CompiledUnit holds machine code, static data sections, symbols, and
// relocations produced from a single ArchM68k ir.CPUUnit.
type CompiledUnit struct {
	Code         []byte
	Rodata       []byte
	RodataAlign  uint32
	Data         []byte
	BSSSize      uint32
	EntrySymbol  string
	EntryOffset  uint32
	HBlankSymbol string
	StackBytes   uint32
	Symbols      map[string]SymbolDef
	Relocs       []Reloc
}

// LinkConfig configures section base addresses, memory bounds, and layout mode
// for linking a CompiledUnit onto Mega Drive or Sega CD (Main-CPU or Sub-CPU).
type LinkConfig struct {
	CodeBase        uint32 // Base address for .text (must be even).
	CodeMaxEnd      uint32 // Exclusive upper bound for the code region (or full single-region RAM); 0 skips bound check.
	WRAMBase        uint32 // Base address for mutable .data/.bss in dual-region mode (must be even; ignored when SingleRegionRAM is true).
	WRAMMaxEnd      uint32 // Exclusive upper bound for WRAM in dual-region mode; 0 skips bound check.
	SingleRegionRAM bool   // When true, .text -> .rodata -> .data (in-place) -> .bss sit contiguously starting at CodeBase.
}

// LinkedImage holds relocated segment payloads and resolved physical addresses.
type LinkedImage struct {
	Code            []byte
	Rodata          []byte
	Data            []byte
	DataSize        uint32
	BSSSize         uint32
	CodeBase        uint32
	RodataBase      uint32
	ROMDataBase     uint32
	WRAMDataBase    uint32
	WRAMBSSBase     uint32
	ImageEnd        uint32
	SingleRegionRAM bool
	EntryAddr       uint32
	HBlankAddr      uint32
}

const (
	mdROMMaxEnd = uint32(0x00400000)
	mdWRAMStart = uint32(0x00FF0000)
	mdWRAMEnd   = uint32(0x01000000)
)

func evenPad(b []byte) []byte {
	out := make([]byte, len(b), (len(b)+1)&^1)
	copy(out, b)
	if len(out)%2 != 0 {
		out = append(out, 0)
	}
	return out
}

func evenSize32(n uint32) uint32 {
	return (n + 1) &^ 1
}

func alignUp64(n, align uint64) uint64 {
	if align <= 1 {
		return n
	}
	rem := n % align
	if rem == 0 {
		return n
	}
	return n + (align - rem)
}

// Link places sections at codeBase (ROM) and wramBase (WRAM) and applies all relocations.
// Existing Mega Drive bounds (4 MB cartridge ROM and 64 KB WRAM) are enforced when
// codeBase < 0x00400000 or wramBase >= 0x00FF0000.
func Link(cu *CompiledUnit, codeBase, wramBase uint32) (*LinkedImage, error) {
	cfg := LinkConfig{
		CodeBase: codeBase,
		WRAMBase: wramBase,
	}
	if codeBase < mdROMMaxEnd {
		cfg.CodeMaxEnd = mdROMMaxEnd
	}
	if wramBase >= mdWRAMStart {
		cfg.WRAMMaxEnd = mdWRAMEnd
	}
	return LinkWithConfig(cu, cfg)
}

// LinkWithConfig links cu according to cfg's base addresses, bounds, and
// dual-region vs. single-region RAM layout mode.
func LinkWithConfig(cu *CompiledUnit, cfg LinkConfig) (*LinkedImage, error) {
	if cu == nil {
		return nil, fmt.Errorf("m68k: cannot link nil CompiledUnit")
	}
	if cfg.CodeBase%2 != 0 {
		return nil, fmt.Errorf("m68k: unaligned codeBase 0x%X", cfg.CodeBase)
	}
	if !cfg.SingleRegionRAM && cfg.WRAMBase%2 != 0 {
		return nil, fmt.Errorf("m68k: unaligned wramBase 0x%X", cfg.WRAMBase)
	}

	code := evenPad(cu.Code)
	rodata := evenPad(cu.Rodata)
	data := evenPad(cu.Data)
	dataSize := uint32(len(data))
	bssSize := evenSize32(cu.BSSSize)

	rodataAlign := cu.RodataAlign
	if rodataAlign < 2 {
		rodataAlign = 2
	}
	if rodataAlign&(rodataAlign-1) != 0 {
		return nil, fmt.Errorf("m68k: non-power-of-two RodataAlign %d", rodataAlign)
	}

	codeBase := cfg.CodeBase
	rodataBase64 := alignUp64(uint64(codeBase)+uint64(len(code)), uint64(rodataAlign))
	dataLoadBase64 := rodataBase64 + uint64(len(rodata))

	var (
		romDataBase  uint32
		wramDataBase uint32
		wramBSSBase  uint32
		imageEnd64   uint64
	)

	if cfg.SingleRegionRAM {
		wramDataBase64 := dataLoadBase64
		wramBSSBase64 := wramDataBase64 + uint64(dataSize)
		regionEnd64 := wramBSSBase64 + uint64(bssSize)
		if cfg.CodeMaxEnd != 0 {
			if uint64(codeBase) >= uint64(cfg.CodeMaxEnd) || regionEnd64 > uint64(cfg.CodeMaxEnd) {
				return nil, fmt.Errorf("m68k: single-region RAM image end 0x%X exceeds region limit 0x%X", regionEnd64, cfg.CodeMaxEnd)
			}
		} else if regionEnd64 >= 0x100000000 {
			return nil, fmt.Errorf("m68k: single-region RAM image end 0x%X overflows 32-bit address space", regionEnd64)
		}
		romDataBase = uint32(wramDataBase64)
		wramDataBase = uint32(wramDataBase64)
		wramBSSBase = uint32(wramBSSBase64)
		imageEnd64 = regionEnd64
	} else {
		romEnd64 := dataLoadBase64 + uint64(dataSize)
		if cfg.CodeMaxEnd != 0 {
			if uint64(codeBase) >= uint64(cfg.CodeMaxEnd) || romEnd64 > uint64(cfg.CodeMaxEnd) {
				return nil, fmt.Errorf("m68k: code image end 0x%X exceeds region limit 0x%X", romEnd64, cfg.CodeMaxEnd)
			}
		} else if romEnd64 >= 0x100000000 {
			return nil, fmt.Errorf("m68k: code image end 0x%X overflows 32-bit address space", romEnd64)
		}

		wramDataBase64 := uint64(cfg.WRAMBase)
		wramBSSBase64 := wramDataBase64 + uint64(dataSize)
		wramEnd64 := wramBSSBase64 + uint64(bssSize)
		if cfg.WRAMMaxEnd != 0 {
			if wramDataBase64 >= uint64(cfg.WRAMMaxEnd) || wramEnd64 > uint64(cfg.WRAMMaxEnd) {
				return nil, fmt.Errorf("m68k: static WRAM end 0x%X exceeds WRAM limit 0x%X", wramEnd64, cfg.WRAMMaxEnd)
			}
		} else if wramEnd64 > 0x100000000 {
			return nil, fmt.Errorf("m68k: static WRAM end 0x%X overflows 32-bit address space", wramEnd64)
		}
		romDataBase = uint32(dataLoadBase64)
		wramDataBase = uint32(wramDataBase64)
		wramBSSBase = uint32(wramBSSBase64)
		imageEnd64 = romEnd64
	}
	rodataBase := uint32(rodataBase64)

	entryAddr := codeBase + cu.EntryOffset
	if cu.EntrySymbol != "" {
		sym, ok := cu.Symbols[cu.EntrySymbol]
		if !ok {
			return nil, fmt.Errorf("m68k: entry symbol %q not defined", cu.EntrySymbol)
		}
		if sym.Section != SecCode {
			return nil, fmt.Errorf("m68k: entry symbol %q is in %s, expected .text", cu.EntrySymbol, sym.Section)
		}
		entryAddr = codeBase + sym.Offset
	}

	var hblankAddr uint32
	if cu.HBlankSymbol != "" {
		sym, ok := cu.Symbols[cu.HBlankSymbol]
		if !ok {
			return nil, fmt.Errorf("m68k: HBlank symbol %q not defined", cu.HBlankSymbol)
		}
		if sym.Section != SecCode {
			return nil, fmt.Errorf("m68k: HBlank symbol %q is in %s, expected .text", cu.HBlankSymbol, sym.Section)
		}
		hblankAddr = codeBase + sym.Offset
	}

	secBase := func(s Section) (uint32, error) {
		switch s {
		case SecCode:
			return codeBase, nil
		case SecRodata:
			return rodataBase, nil
		case SecData:
			return wramDataBase, nil
		case SecBSS:
			return wramBSSBase, nil
		default:
			return 0, fmt.Errorf("m68k: invalid section %d", s)
		}
	}

	secBuf := func(s Section) ([]byte, error) {
		switch s {
		case SecCode:
			return code, nil
		case SecRodata:
			return rodata, nil
		case SecData:
			return data, nil
		default:
			return nil, fmt.Errorf("m68k: relocation cannot live in %s", s)
		}
	}

	for _, r := range cu.Relocs {
		if r.Kind != RelocAbs32 {
			return nil, fmt.Errorf("m68k: unsupported relocation kind %d", r.Kind)
		}
		sym, ok := cu.Symbols[r.Target]
		if !ok {
			return nil, fmt.Errorf("m68k: undefined relocation target %q", r.Target)
		}
		tBase, err := secBase(sym.Section)
		if err != nil {
			return nil, err
		}
		buf, err := secBuf(r.Section)
		if err != nil {
			return nil, err
		}
		if uint64(r.Offset)+4 > uint64(len(buf)) {
			return nil, fmt.Errorf("m68k: relocation offset %d out of bounds for %s (len %d)", r.Offset, r.Section, len(buf))
		}
		if r.Offset%2 != 0 {
			return nil, fmt.Errorf("m68k: odd relocation offset %d in %s", r.Offset, r.Section)
		}
		resolved := int64(tBase) + int64(sym.Offset) + int64(r.Addend)
		if resolved < 0 || resolved > 0xFFFFFFFF {
			return nil, fmt.Errorf("m68k: resolved address %d for %q out of 32-bit range", resolved, r.Target)
		}
		binary.BigEndian.PutUint32(buf[r.Offset:r.Offset+4], uint32(resolved))
	}

	return &LinkedImage{
		Code:            code,
		Rodata:          rodata,
		Data:            data,
		DataSize:        dataSize,
		BSSSize:         bssSize,
		CodeBase:        codeBase,
		RodataBase:      rodataBase,
		ROMDataBase:     romDataBase,
		WRAMDataBase:    wramDataBase,
		WRAMBSSBase:     wramBSSBase,
		ImageEnd:        uint32(imageEnd64),
		SingleRegionRAM: cfg.SingleRegionRAM,
		EntryAddr:       entryAddr,
		HBlankAddr:      hblankAddr,
	}, nil
}
