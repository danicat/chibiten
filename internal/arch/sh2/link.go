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

package sh2

import (
	"encoding/binary"
	"fmt"

	"github.com/danicat/chibiten/internal/ir"
)

const (
	// DefaultStackBytes is the minimum per-CPU stack reservation when a unit
	// does not specify a larger StackBytes estimate.
	DefaultStackBytes = uint32(4096)

	sdramMask = SDRAMSize - 1 // 0x0003FFFF (256 KB SDRAM offset mask)
)

// LinkConfig configures section base addresses, memory bounds, and layout mode
// for linking a single SH-2 CompiledUnit (XIP from Cart ROM or SDRAM-resident).
type LinkConfig struct {
	CodeBase        uint32            // Base address for .text (4-byte aligned, e.g. 0x02000400 or 0x06000000).
	CodeMaxEnd      uint32            // Exclusive upper bound for code region; 0 skips bound check.
	SDRAMBase       uint32            // Base address for .data/.bss in dual-region mode (4-byte aligned, e.g. 0x06000000).
	SDRAMMaxEnd     uint32            // Exclusive upper bound for SDRAM; 0 skips bound check.
	SingleRegionRAM bool              // When true, .text -> .rodata -> .data -> .bss sit contiguously at CodeBase (32X CD).
	StackBytes      uint32            // Stack size to reserve above .bss (defaults to max(cu.StackBytes, DefaultStackBytes)).
	ExternalSymbols map[string]uint32 // Optional pre-resolved external/shared symbols (e.g. uncached 0x26xxxxxx mailboxes).
}

// LinkedImage holds relocated segment payloads and resolved physical addresses
// for a single SH-2 CPUUnit.
type LinkedImage struct {
	Core            ir.Arch
	Code            []byte
	Rodata          []byte
	Data            []byte
	DataSize        uint32
	BSSSize         uint32
	CodeBase        uint32
	RodataBase      uint32
	ROMDataBase     uint32
	SDRAMDataBase   uint32
	SDRAMBSSBase    uint32
	StackBottom     uint32
	StackTop        uint32
	SDRAMEnd        uint32
	ImageEnd        uint32
	SingleRegionRAM bool
	EntryAddr       uint32
	Symbols         map[string]uint32
}

// DualLinkConfig configures linking Master and Slave SH-2 units together with
// disjoint .data, .bss, stacks, and an uncached shared SDRAM region (0x26000000+).
type DualLinkConfig struct {
	// CodeBase is the 4-byte aligned start address for Master+Slave .text/.rodata
	// (e.g. 0x02000400 for XIP .32x ROM, or 0x06000000 for SingleRegionRAM 32X CD).
	CodeBase uint32
	// CodeMaxEnd is the exclusive upper bound for the code region (defaults to
	// CachedROMBase + CartROMMaxSize in XIP mode, or SDRAMMaxEnd in SingleRegionRAM).
	CodeMaxEnd uint32
	// SDRAMBase is the start of cached SDRAM (defaults to CachedSDRAMBase = 0x06000000).
	SDRAMBase uint32
	// SDRAMMaxEnd is the exclusive upper bound of cached SDRAM (defaults to 0x06040000).
	SDRAMMaxEnd uint32
	// SingleRegionRAM places Master and Slave .text/.rodata inside SDRAM (for 32X CD).
	SingleRegionRAM bool
	// MasterStackBytes / SlaveStackBytes override per-core stack reservations.
	MasterStackBytes uint32
	SlaveStackBytes  uint32
	// SharedSize is the byte size of the uncached shared SDRAM region (0x26000000+),
	// rounded up to 16-byte cache lines. Placed at the top of SDRAM so Master and
	// Slave private .data/.bss/stacks are guaranteed disjoint from it.
	SharedSize uint32
	// SharedSymbols maps symbol names to byte offsets inside the uncached shared
	// SDRAM region (resolved to SharedBase + offset in both Master and Slave!).
	SharedSymbols map[string]uint32
}

// DualLinkedImage holds the linked Master and Slave SH-2 images plus the
// carved uncached shared SDRAM window (0x26000000+).
type DualLinkedImage struct {
	Master        *LinkedImage
	Slave         *LinkedImage
	SharedBase    uint32 // Uncached SDRAM address (0x26xxxxxx, 16-byte aligned)
	SharedSize    uint32 // 16-byte aligned shared region size
	SharedSymbols map[string]uint32
	TotalSDRAM    uint32
}

// Link links a single SH-2 CompiledUnit according to cfg.
func Link(cu *CompiledUnit, cfg LinkConfig) (*LinkedImage, error) {
	if cu == nil {
		return nil, fmt.Errorf("sh2: cannot link nil CompiledUnit")
	}
	if cfg.CodeBase%4 != 0 {
		return nil, fmt.Errorf("sh2: unaligned CodeBase 0x%X (must be 4-byte aligned)", cfg.CodeBase)
	}
	if !cfg.SingleRegionRAM && cfg.SDRAMBase%4 != 0 {
		return nil, fmt.Errorf("sh2: unaligned SDRAMBase 0x%X (must be 4-byte aligned)", cfg.SDRAMBase)
	}

	code := alignPad4(cu.Code)
	rodata := alignPad4(cu.Rodata)
	data := alignPad4(cu.Data)
	dataSize := uint32(len(data))
	bssSize := alignUp32(cu.BSSLen, 4)

	rodataAlign := cu.RodataAlign
	if rodataAlign < 4 {
		rodataAlign = 4
	}
	if rodataAlign&(rodataAlign-1) != 0 {
		return nil, fmt.Errorf("sh2: non-power-of-two RodataAlign %d", rodataAlign)
	}

	stackSize := cfg.StackBytes
	if stackSize == 0 {
		stackSize = cu.StackBytes
	}
	if stackSize < DefaultStackBytes {
		stackSize = DefaultStackBytes
	}
	stackSize = alignUp32(stackSize, 4)

	codeBase := cfg.CodeBase
	rodataBase64 := alignUp64(uint64(codeBase)+uint64(len(code)), uint64(rodataAlign))
	dataLoadBase64 := alignUp64(rodataBase64+uint64(len(rodata)), 4)

	var (
		romDataBase   uint32
		sdramDataBase uint32
		sdramBSSBase  uint32
		stackBottom   uint32
		stackTop      uint32
		sdramEnd64    uint64
		imageEnd64    uint64
	)

	if cfg.SingleRegionRAM {
		sdramDataBase64 := dataLoadBase64
		sdramBSSBase64 := sdramDataBase64 + uint64(dataSize)
		stackBottom64 := alignUp64(sdramBSSBase64+uint64(bssSize), 4)
		stackTop64 := stackBottom64 + uint64(stackSize)
		limit := cfg.CodeMaxEnd
		if limit == 0 {
			limit = cfg.SDRAMMaxEnd
		}
		if limit != 0 && (uint64(codeBase) >= uint64(limit) || stackTop64 > uint64(limit)) {
			return nil, fmt.Errorf("sh2: single-region RAM end 0x%X exceeds limit 0x%X", stackTop64, limit)
		}
		romDataBase = uint32(sdramDataBase64)
		sdramDataBase = uint32(sdramDataBase64)
		sdramBSSBase = uint32(sdramBSSBase64)
		stackBottom = uint32(stackBottom64)
		stackTop = uint32(stackTop64)
		sdramEnd64 = stackTop64
		imageEnd64 = sdramBSSBase64
	} else {
		romEnd64 := dataLoadBase64 + uint64(dataSize)
		if cfg.CodeMaxEnd != 0 && (uint64(codeBase) >= uint64(cfg.CodeMaxEnd) || romEnd64 > uint64(cfg.CodeMaxEnd)) {
			return nil, fmt.Errorf("sh2: code image end 0x%X exceeds region limit 0x%X", romEnd64, cfg.CodeMaxEnd)
		}
		sdramDataBase64 := uint64(cfg.SDRAMBase)
		sdramBSSBase64 := sdramDataBase64 + uint64(dataSize)
		stackBottom64 := alignUp64(sdramBSSBase64+uint64(bssSize), 4)
		stackTop64 := stackBottom64 + uint64(stackSize)
		if cfg.SDRAMMaxEnd != 0 && (sdramDataBase64 >= uint64(cfg.SDRAMMaxEnd) || stackTop64 > uint64(cfg.SDRAMMaxEnd)) {
			return nil, fmt.Errorf("sh2: SDRAM end 0x%X exceeds SDRAM limit 0x%X", stackTop64, cfg.SDRAMMaxEnd)
		}
		romDataBase = uint32(dataLoadBase64)
		sdramDataBase = uint32(sdramDataBase64)
		sdramBSSBase = uint32(sdramBSSBase64)
		stackBottom = uint32(stackBottom64)
		stackTop = uint32(stackTop64)
		sdramEnd64 = stackTop64
		imageEnd64 = romEnd64
	}

	rodataBase := uint32(rodataBase64)

	secBase := func(s Section) (uint32, error) {
		switch s {
		case SecCode:
			return codeBase, nil
		case SecRodata:
			return rodataBase, nil
		case SecData:
			return sdramDataBase, nil
		case SecBSS:
			return sdramBSSBase, nil
		default:
			return 0, fmt.Errorf("sh2: invalid section %d", s)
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
			return nil, fmt.Errorf("sh2: relocation cannot live in %s", s)
		}
	}

	resolvedSyms := make(map[string]uint32, len(cu.Symbols)+len(cfg.ExternalSymbols))
	for name, addr := range cfg.ExternalSymbols {
		resolvedSyms[name] = addr
	}
	for name, def := range cu.Symbols {
		base, err := secBase(def.Section)
		if err != nil {
			return nil, err
		}
		resolvedSyms[name] = base + def.Offset
	}

	entryAddr := codeBase + cu.EntryOffset
	if cu.EntrySymbol != "" {
		addr, ok := resolvedSyms[cu.EntrySymbol]
		if !ok {
			return nil, fmt.Errorf("sh2: entry symbol %q not defined", cu.EntrySymbol)
		}
		entryAddr = addr
	}

	for _, r := range cu.Relocs {
		if r.Kind != RelocAbs32 {
			return nil, fmt.Errorf("sh2: unsupported relocation kind %d", r.Kind)
		}
		targetAddr, ok := resolvedSyms[r.Target]
		if !ok {
			return nil, fmt.Errorf("sh2: undefined relocation target %q", r.Target)
		}
		buf, err := secBuf(r.Section)
		if err != nil {
			return nil, err
		}
		if uint64(r.Offset)+4 > uint64(len(buf)) {
			return nil, fmt.Errorf("sh2: relocation offset %d out of bounds for %s (len %d)", r.Offset, r.Section, len(buf))
		}
		if r.Offset%4 != 0 {
			return nil, fmt.Errorf("sh2: unaligned 32-bit relocation offset %d in %s", r.Offset, r.Section)
		}
		resolved := int64(targetAddr) + int64(r.Addend)
		if resolved < 0 || resolved > 0xFFFFFFFF {
			return nil, fmt.Errorf("sh2: resolved address %d for %q out of 32-bit range", resolved, r.Target)
		}
		binary.BigEndian.PutUint32(buf[r.Offset:r.Offset+4], uint32(resolved))
	}

	return &LinkedImage{
		Core:            cu.Core,
		Code:            code,
		Rodata:          rodata,
		Data:            data,
		DataSize:        dataSize,
		BSSSize:         bssSize,
		CodeBase:        codeBase,
		RodataBase:      rodataBase,
		ROMDataBase:     romDataBase,
		SDRAMDataBase:   sdramDataBase,
		SDRAMBSSBase:    sdramBSSBase,
		StackBottom:     stackBottom,
		StackTop:        stackTop,
		SDRAMEnd:        uint32(sdramEnd64),
		ImageEnd:        uint32(imageEnd64),
		SingleRegionRAM: cfg.SingleRegionRAM,
		EntryAddr:       entryAddr,
		Symbols:         resolvedSyms,
	}, nil
}

// LinkDual links Master and Slave SH-2 CompiledUnits into disjoint code,
// .data, .bss, and stack regions, plus an uncached shared SDRAM window
// (0x26000000+, 16-byte cache-line aligned) verified to be physically disjoint
// from both cores' private SDRAM.
func LinkDual(master, slave *CompiledUnit, cfg DualLinkConfig) (*DualLinkedImage, error) {
	if master == nil {
		return nil, fmt.Errorf("sh2: cannot link nil Master CompiledUnit")
	}
	if slave == nil {
		return nil, fmt.Errorf("sh2: cannot link nil Slave CompiledUnit")
	}
	if master.Core != ir.ArchSH2Master {
		return nil, fmt.Errorf("sh2: expected Master unit (%s), got %s", ir.ArchSH2Master, master.Core)
	}
	if slave.Core != ir.ArchSH2Slave {
		return nil, fmt.Errorf("sh2: expected Slave unit (%s), got %s", ir.ArchSH2Slave, slave.Core)
	}

	sdramBase := cfg.SDRAMBase
	if sdramBase == 0 {
		sdramBase = CachedSDRAMBase
	}
	sdramMaxEnd := cfg.SDRAMMaxEnd
	if sdramMaxEnd == 0 {
		sdramMaxEnd = CachedSDRAMBase + SDRAMSize
	}
	if sdramBase < CachedSDRAMBase || sdramMaxEnd > CachedSDRAMBase+SDRAMSize || sdramBase >= sdramMaxEnd {
		return nil, fmt.Errorf("sh2: invalid SDRAM range [0x%X, 0x%X)", sdramBase, sdramMaxEnd)
	}

	codeBase := cfg.CodeBase
	if codeBase == 0 {
		if cfg.SingleRegionRAM {
			codeBase = sdramBase
		} else {
			codeBase = CachedROMBase + 0x400
		}
	}
	codeMaxEnd := cfg.CodeMaxEnd
	if codeMaxEnd == 0 {
		if cfg.SingleRegionRAM {
			codeMaxEnd = sdramMaxEnd
		} else {
			codeMaxEnd = CachedROMBase + CartROMMaxSize
		}
	}

	// Carve the uncached shared SDRAM region at the top of SDRAM (16-byte aligned).
	sharedSize := alignUp32(cfg.SharedSize, CacheLineBytes)
	if sharedSize > sdramMaxEnd-sdramBase {
		return nil, fmt.Errorf("sh2: shared SDRAM size %d exceeds available SDRAM %d", sharedSize, sdramMaxEnd-sdramBase)
	}
	privateSDRAMLimit := (sdramMaxEnd - sharedSize) &^ (CacheLineBytes - 1)
	sharedCachedBase := privateSDRAMLimit
	sharedUncachedBase := UncachedSDRAMBase | (sharedCachedBase & sdramMask)
	actualSharedSize := sdramMaxEnd - sharedCachedBase

	sharedSyms := make(map[string]uint32, len(cfg.SharedSymbols))
	for name, off := range cfg.SharedSymbols {
		if off >= actualSharedSize {
			return nil, fmt.Errorf("sh2: shared symbol %q offset %d exceeds shared SDRAM size %d", name, off, actualSharedSize)
		}
		sharedSyms[name] = sharedUncachedBase + off
	}

	// Link Master first.
	masterCfg := LinkConfig{
		CodeBase:        codeBase,
		CodeMaxEnd:      codeMaxEnd,
		SDRAMBase:       sdramBase,
		SDRAMMaxEnd:     privateSDRAMLimit,
		SingleRegionRAM: cfg.SingleRegionRAM,
		StackBytes:      cfg.MasterStackBytes,
		ExternalSymbols: sharedSyms,
	}
	if cfg.SingleRegionRAM {
		masterCfg.CodeMaxEnd = privateSDRAMLimit
	}
	masterImg, err := Link(master, masterCfg)
	if err != nil {
		return nil, formatDualSDRAMLinkErr("master", master, slave, cfg, actualSharedSize, sdramMaxEnd-sdramBase, err)
	}

	// Link Slave immediately after Master in both code and SDRAM (disjoint!).
	var slaveCodeBase uint32
	if cfg.SingleRegionRAM {
		slaveCodeBase = alignUp32(masterImg.SDRAMEnd, 4)
	} else {
		slaveCodeBase = alignUp32(masterImg.ImageEnd, 4)
	}
	slaveSDRAMBase := alignUp32(masterImg.SDRAMEnd, 4)

	slaveCfg := LinkConfig{
		CodeBase:        slaveCodeBase,
		CodeMaxEnd:      codeMaxEnd,
		SDRAMBase:       slaveSDRAMBase,
		SDRAMMaxEnd:     privateSDRAMLimit,
		SingleRegionRAM: cfg.SingleRegionRAM,
		StackBytes:      cfg.SlaveStackBytes,
		ExternalSymbols: sharedSyms,
	}
	if cfg.SingleRegionRAM {
		slaveCfg.CodeMaxEnd = privateSDRAMLimit
	}
	slaveImg, err := Link(slave, slaveCfg)
	if err != nil {
		return nil, formatDualSDRAMLinkErr("slave", master, slave, cfg, actualSharedSize, sdramMaxEnd-sdramBase, err)
	}

	// Explicit disjointness verification in physical SDRAM address space.
	if err := verifySDRAMDisjoint(masterImg, slaveImg, sharedUncachedBase, actualSharedSize); err != nil {
		return nil, err
	}

	totalSDRAM := (slaveImg.SDRAMEnd - sdramBase) + actualSharedSize
	return &DualLinkedImage{
		Master:        masterImg,
		Slave:         slaveImg,
		SharedBase:    sharedUncachedBase,
		SharedSize:    actualSharedSize,
		SharedSymbols: sharedSyms,
		TotalSDRAM:    totalSDRAM,
	}, nil
}

type physSpan struct {
	name  string
	start uint32
	end   uint32
}

func verifySDRAMDisjoint(master, slave *LinkedImage, sharedUncachedBase, sharedSize uint32) error {
	toPhys := func(addr uint32) uint32 { return addr & sdramMask }
	var spans []physSpan
	addSpan := func(name string, base, size uint32) {
		if size == 0 {
			return
		}
		s := toPhys(base)
		spans = append(spans, physSpan{name: name, start: s, end: s + size})
	}
	if master.SingleRegionRAM {
		addSpan("master.text", master.CodeBase, uint32(len(master.Code)))
		addSpan("master.rodata", master.RodataBase, uint32(len(master.Rodata)))
	}
	addSpan("master.data", master.SDRAMDataBase, master.DataSize)
	addSpan("master.bss", master.SDRAMBSSBase, master.BSSSize)
	addSpan("master.stack", master.StackBottom, master.StackTop-master.StackBottom)
	if slave.SingleRegionRAM {
		addSpan("slave.text", slave.CodeBase, uint32(len(slave.Code)))
		addSpan("slave.rodata", slave.RodataBase, uint32(len(slave.Rodata)))
	}
	addSpan("slave.data", slave.SDRAMDataBase, slave.DataSize)
	addSpan("slave.bss", slave.SDRAMBSSBase, slave.BSSSize)
	addSpan("slave.stack", slave.StackBottom, slave.StackTop-slave.StackBottom)
	addSpan("shared.sdram", sharedUncachedBase, sharedSize)

	for i := 0; i < len(spans); i++ {
		for j := i + 1; j < len(spans); j++ {
			a, b := spans[i], spans[j]
			if a.start < b.end && b.start < a.end {
				return fmt.Errorf("sh2: SDRAM overlap between %s [0x%X, 0x%X) and %s [0x%X, 0x%X)",
					a.name, a.start, a.end, b.name, b.start, b.end)
			}
		}
	}
	return nil
}

func formatDualSDRAMLinkErr(which string, master, slave *CompiledUnit, cfg DualLinkConfig, sharedSize, sdramLimit uint32, cause error) error {
	mStack := cfg.MasterStackBytes
	if mStack == 0 {
		mStack = master.StackBytes
	}
	if mStack < DefaultStackBytes {
		mStack = DefaultStackBytes
	}
	mStack = alignUp32(mStack, 4)

	sStack := cfg.SlaveStackBytes
	if sStack == 0 {
		sStack = slave.StackBytes
	}
	if sStack < DefaultStackBytes {
		sStack = DefaultStackBytes
	}
	sStack = alignUp32(sStack, 4)

	mData := alignUp32(uint32(len(master.Data)), 4)
	mBSS := alignUp32(master.BSSLen, 4)
	sData := alignUp32(uint32(len(slave.Data)), 4)
	sBSS := alignUp32(slave.BSSLen, 4)

	var codeBytes uint32
	if cfg.SingleRegionRAM {
		codeBytes = alignUp32(uint32(len(master.Code)), 4) + alignUp32(uint32(len(master.Rodata)), 4) +
			alignUp32(uint32(len(slave.Code)), 4) + alignUp32(uint32(len(slave.Rodata)), 4)
	}
	total := uint64(codeBytes) + uint64(mData) + uint64(mBSS) + uint64(mStack) +
		uint64(sData) + uint64(sBSS) + uint64(sStack) + uint64(sharedSize)
	if total > uint64(sdramLimit) {
		return fmt.Errorf("sh2: link %s: SDRAM budget overflow: %d/%d B (+%d B over) [code=%d master(data=%d,bss=%d,stack=%d) slave(data=%d,bss=%d,stack=%d) shared=%d]: %w",
			which, total, sdramLimit, total-uint64(sdramLimit),
			codeBytes, mData, mBSS, mStack, sData, sBSS, sStack, sharedSize, cause)
	}
	return fmt.Errorf("sh2: link %s: %w", which, cause)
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
