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

package dma

import "github.com/danicat/chibiten/internal/hal/reg"

// StaticError is a zero-allocation compile-time error string compatible with Strict Hardware Go v1.
type StaticError string

// Error returns the error message.
func (e StaticError) Error() string {
	return string(e)
}

const (
	ErrOutOfSpace   StaticError = "internal/hal/dma: region out of space"
	ErrBankBoundary StaticError = "internal/hal/dma: transfer crosses 128 KB Mega Drive DMA bank boundary"
	ErrInvalidSize  StaticError = "internal/hal/dma: invalid zero size"
	ErrInvalidAlign StaticError = "internal/hal/dma: invalid alignment"
	ErrUnaligned    StaticError = "internal/hal/dma: unaligned DMA address"
)

// TargetKind identifies the hardware destination bus for a DMA region or transfer.
type TargetKind uint8

const (
	TargetMDVRAM TargetKind = iota
	TargetMDCRAM
	TargetMDVSRAM
	TargetMCDWordRAM
	TargetM32XSDRAM
)

const (
	// Mega Drive VDP DMA limits and staging buffer sizes.
	MDVRAMSize          uint32 = 0x10000
	MDBankSize          uint32 = 0x20000
	MDBankMask          uint32 = 0x1FFFF
	SATStagingBytes     uint32 = 640
	HScrollStagingBytes uint32 = 896
	CRAMStagingBytes    uint32 = 128
	VSRAMStagingBytes   uint32 = 80

	// Sega CD Word RAM pool sizes.
	MCDWordRAM2MSize     uint32 = 0x40000
	MCDWordRAM1MBankSize uint32 = 0x20000

	// Sega 32X SDRAM cached and uncached pools and SH-2 cache geometry.
	M32XSDRAMCachedBase   uint32 = 0x06000000
	M32XSDRAMUncachedBase uint32 = 0x26000000
	M32XSDRAMSize         uint32 = 0x40000
	M32XCachePurgeBase    uint32 = 0x40000000
	SH2CacheLineSize      uint32 = 16
)

// Region describes a statically backed, zero-allocation DMA buffer pool.
type Region struct {
	Base     uint32
	Size     uint32
	Used     uint32
	Align    uint32
	Target   TargetKind
	Uncached bool
}

// NewRegion creates a static DMA Region descriptor and fails fast on invalid size or alignment.
func NewRegion(base, size, align uint32, target TargetKind, uncached bool) Region {
	if size == 0 {
		panic("internal/hal/dma: region size must be non-zero")
	}
	if align == 0 || (align&(align-1)) != 0 {
		panic("internal/hal/dma: region alignment must be a power of two")
	}
	return Region{
		Base:     base,
		Size:     size,
		Align:    align,
		Target:   target,
		Uncached: uncached,
	}
}

// Alloc linearly carves an aligned buffer of size bytes from the static region with zero heap allocation.
func (r *Region) Alloc(size uint32) (uint32, error) {
	if size == 0 {
		return 0, ErrInvalidSize
	}
	if r.Align == 0 || (r.Align&(r.Align-1)) != 0 {
		return 0, ErrInvalidAlign
	}

	mask := r.Align - 1
	offset := (r.Used + mask) &^ mask
	if offset > r.Size || size > r.Size-offset {
		return 0, ErrOutOfSpace
	}

	addr := r.Base + offset
	if isMDBusTarget(r.Target) {
		startBank := addr &^ MDBankMask
		endBank := (addr + size - 1) &^ MDBankMask
		if startBank != endBank {
			return 0, ErrBankBoundary
		}
	}

	r.Used = offset + size
	return addr, nil
}

// Reset reclaims all linearly allocated space in the region.
func (r *Region) Reset() {
	r.Used = 0
}

// Remaining returns the remaining unallocated byte capacity of the region.
func (r *Region) Remaining() uint32 {
	if r.Used >= r.Size {
		return 0
	}
	return r.Size - r.Used
}

// Contains reports whether [addr, addr+size) lies completely within this region.
func (r *Region) Contains(addr, size uint32) bool {
	if size == 0 || addr < r.Base {
		return false
	}
	rel := addr - r.Base
	return rel <= r.Size && size <= r.Size-rel
}

func isMDBusTarget(t TargetKind) bool {
	return t == TargetMDVRAM || t == TargetMDCRAM || t == TargetMDVSRAM
}

// Transfer describes a single hardware DMA transfer request.
type Transfer struct {
	SrcAddr   uint32
	DstAddr   uint32
	WordCount uint16
	Stride    uint16
	Target    TargetKind
}

// ByteLen returns the total transfer length in bytes (two bytes per word).
func (t Transfer) ByteLen() uint32 {
	return uint32(t.WordCount) * 2
}

// Validate checks hardware alignment and bank-crossing constraints before initiating DMA.
func (t Transfer) Validate() error {
	if t.WordCount == 0 {
		return ErrInvalidSize
	}
	if isMDBusTarget(t.Target) {
		if t.SrcAddr&1 != 0 {
			return ErrUnaligned
		}
		endAddr := t.SrcAddr + t.ByteLen() - 1
		if (t.SrcAddr &^ MDBankMask) != (endAddr &^ MDBankMask) {
			return ErrBankBoundary
		}
	}
	if t.Target == TargetM32XSDRAM && (t.SrcAddr&3 != 0 || t.DstAddr&3 != 0) {
		return ErrUnaligned
	}
	return nil
}

// CacheOps defines cache coherency hooks around DMA and cross-CPU handoffs.
type CacheOps interface {
	Clean(addr uint32, size uint32)
	Invalidate(addr uint32, size uint32)
}

// M68kCacheOps implements CacheOps for the cacheless Motorola 68000 (Mega Drive and Sega CD).
type M68kCacheOps struct{}

// Clean acts as an explicit write-ordering boundary before DMA or Gate Array handoffs.
func (M68kCacheOps) Clean(addr uint32, size uint32) {}

// Invalidate acts as an explicit read-ordering boundary after DMA or Gate Array handoffs.
func (M68kCacheOps) Invalidate(addr uint32, size uint32) {}

// SH2CacheOps implements CacheOps for the Sega 32X Hitachi SH-2 4 KB cache (16-byte lines).
type SH2CacheOps struct {
	EmitPurgeMMIO bool
}

// Clean ensures CPU writes are visible to DMA/other CPUs (SH-2 cache is write-through).
func (SH2CacheOps) Clean(addr uint32, size uint32) {
	if size == 0 {
		return
	}
}

// Invalidate purges SH-2 associative cache lines covering [addr, addr+size) when cached.
func (s SH2CacheOps) Invalidate(addr uint32, size uint32) {
	if size == 0 {
		return
	}
	// Uncached 0x20000000..0x3FFFFFFF aliases bypass the SH-2 cache entirely.
	if addr >= 0x20000000 && addr < 0x40000000 {
		return
	}
	if !s.EmitPurgeMMIO {
		return
	}
	start := addr &^ (SH2CacheLineSize - 1)
	end := (addr + size - 1) &^ (SH2CacheLineSize - 1)
	for cur := start; cur <= end; cur += SH2CacheLineSize {
		reg.Write32(M32XCachePurgeBase|(cur&0x1FFFFFF0), 0)
		if cur > ^uint32(0)-SH2CacheLineSize {
			break
		}
	}
}

// UncachedSDRAMAddr converts a cached 32X SDRAM address (0x06000000+) to its uncached mirror (0x26000000+).
func UncachedSDRAMAddr(addr uint32) uint32 {
	if addr >= M32XSDRAMCachedBase && addr < M32XSDRAMCachedBase+M32XSDRAMSize {
		return M32XSDRAMUncachedBase | (addr - M32XSDRAMCachedBase)
	}
	return addr
}

// CachedSDRAMAddr converts an uncached 32X SDRAM address (0x26000000+) to its cached mirror (0x06000000+).
func CachedSDRAMAddr(addr uint32) uint32 {
	if addr >= M32XSDRAMUncachedBase && addr < M32XSDRAMUncachedBase+M32XSDRAMSize {
		return M32XSDRAMCachedBase | (addr - M32XSDRAMUncachedBase)
	}
	return addr
}

// Invalidate purges SH-2 associative cache lines covering [addr, addr+size).
// On SH-2 console builds, the IR lowerer compiles this directly to
// ir.OpCacheInvalidate (0x40000000 | (addr & 0x1FFFFFF0) purge writes).
// On host builds it invokes SH2CacheOps with MMIO purge enabled so test buses
// can observe exact 16-byte cache-line invalidations.
func Invalidate(addr, size uint32) {
	SH2CacheOps{EmitPurgeMMIO: true}.Invalidate(addr, size)
}

// Clean acts as a compiler write barrier for SH-2 write-through cached space.
// On SH-2 console builds, the IR lowerer compiles this directly to ir.OpCacheClean.
func Clean(addr, size uint32) {
	SH2CacheOps{EmitPurgeMMIO: true}.Clean(addr, size)
}
