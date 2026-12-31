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

package s32x

import "github.com/danicat/chibiten/internal/hal/m32x"

// Hardware 32X SDRAM capacity and alignment invariants.
const (
	SDRAMTotalBytes           uint32 = m32x.SH2SDRAMSize         // 262,144 B (256 KB)
	SDRAMCachedBase           uint32 = m32x.SH2SDRAMCachedBase   // 0x06000000
	SDRAMUncachedBase         uint32 = m32x.SH2SDRAMUncachedBase // 0x26000000
	CacheLineBytes            uint32 = m32x.SH2CacheLineBytes    // 16 B
	AlignSH2Bytes             uint32 = 4                         // 32-bit SH-2 MOV.L alignment
	DefaultStackBytes uint32 = 4096 // 4 KB default per-SH-2 stack
	MinStackBytes     uint32 = 512  // Minimum safe SH-2 stack
)

// Error is a zero-allocation compile-time sentinel error compatible with Strict Hardware Go v1.
type Error string

// Error returns the error message.
func (e Error) Error() string {
	return string(e)
}

// Sentinel errors returned by the Dual-SH-2 runtime and MemoryPlan validator.
const (
	ErrNotSupported        Error = "s32x: operation is not supported on this target/CPU"
	ErrInvalidConfig       Error = "s32x: invalid dual SH-2 configuration"
	ErrSDRAMOverflow       Error = "s32x: 256 KB SDRAM budget exceeded"
	ErrFrameStateTooLarge  Error = "s32x: FrameState exceeds MemoryPlan.FrameStateBytes"
	ErrStackTooSmall       Error = "s32x: SH-2 stack reservation below 512 B minimum"
	ErrMainInitFailed      Error = "s32x: MainApp.Init failed"
	ErrMasterInitFailed    Error = "s32x: MasterApp.Init failed"
	ErrSlaveInitFailed     Error = "s32x: SlaveApp.Init failed"
	ErrMainUpdateFailed    Error = "s32x: MainApp.Update failed"
	ErrMasterRenderFailed  Error = "s32x: MasterApp.Render failed"
	ErrSlaveRenderFailed   Error = "s32x: SlaveApp.Render failed"
	ErrDREQStreamOverflow  Error = "s32x: DREQ payload exceeds MemoryPlan.DMARingBytes"
	ErrOverlayOverflow     Error = "s32x: scene overlay exceeds MemoryPlan.OverlayCodeBytes"
)

// MemoryPlan declares the exact 256 KB SDRAM budget used by a dual SH-2 Sega 32X
// or 32X CD game across resident code, scene overlays, Master/Slave .data, .bss,
// stacks, uncached mailboxes, and DMA rings.
// Any optional subsystem left at 0 costs 0 bytes (Master/Slave stacks default to
// DefaultStackBytes = 4096 B when left at 0).
type MemoryPlan struct {
	ResidentCodeBytes uint32 // Optional SDRAM-resident SH-2 .text/.rodata (0 for cartridge XIP, >0 for 32X CD)
	OverlayCodeBytes  uint32 // Optional SDRAM scene overlay slot streamed via DREQ (32X CD, 16B aligned)

	MasterDataBytes  uint32 // Master SH-2 initialized .data in cached SDRAM (4B aligned)
	MasterBSSBytes   uint32 // Master SH-2 zero-initialized .bss in cached SDRAM (4B aligned)
	MasterStackBytes uint32 // Master SH-2 stack in cached SDRAM (0 = 4096 B default)

	SlaveDataBytes  uint32 // Slave SH-2 initialized .data in cached SDRAM (4B aligned)
	SlaveBSSBytes   uint32 // Slave SH-2 zero-initialized .bss in cached SDRAM (4B aligned)
	SlaveStackBytes uint32 // Slave SH-2 stack in cached SDRAM (0 = 4096 B default)

	FrameStateBytes   uint32 // Uncached 0x26xxxxxx FrameState mailbox (0 = exact sizeof(F), 16B aligned)
	ExtraMailboxBytes uint32 // Additional uncached 0x26xxxxxx mailboxes (16B aligned)
	DMARingBytes      uint32 // Uncached/16B-aligned DMA rings (DREQ staging, PWM double buffers)
}

// BudgetBreakdown reports exact aligned SDRAM usage per subsystem and any overrun.
// This value struct allocates zero heap memory and is available on both Desktop
// and console builds.
type BudgetBreakdown struct {
	ResidentCodeBytes uint32
	OverlayCodeBytes  uint32
	MasterDataBytes   uint32
	MasterBSSBytes    uint32
	MasterStackBytes  uint32
	MasterTotalBytes  uint32
	SlaveDataBytes    uint32
	SlaveBSSBytes     uint32
	SlaveStackBytes   uint32
	SlaveTotalBytes   uint32
	FrameStateBytes   uint32
	ExtraMailboxBytes uint32
	MailboxTotalBytes uint32
	DMARingBytes      uint32
	TotalUsedBytes    uint32
	LimitBytes        uint32
	FreeBytes         uint32
	OverrunBytes      uint32
}

func appendPlanStr(dst []byte, n int, s string) int {
	for i := 0; i < len(s) && n < len(dst); i++ {
		dst[n] = s[i]
		n++
	}
	return n
}

func appendPlanU32(dst []byte, n int, v uint32) int {
	var tmp [10]byte
	pos := len(tmp)
	if v == 0 {
		pos--
		tmp[pos] = '0'
	} else {
		for v > 0 {
			pos--
			tmp[pos] = byte('0' + (v % 10))
			v /= 10
		}
	}
	for i := pos; i < len(tmp) && n < len(dst); i++ {
		dst[n] = tmp[i]
		n++
	}
	return n
}

// FormatInto writes a concise plain-English SDRAM budget breakdown into dst
// without heap allocation and returns the number of bytes written.
func (b BudgetBreakdown) FormatInto(dst []byte) int {
	n := 0
	n = appendPlanStr(dst, n, "SDRAM ")
	n = appendPlanU32(dst, n, b.TotalUsedBytes)
	n = appendPlanStr(dst, n, "/")
	n = appendPlanU32(dst, n, b.LimitBytes)
	n = appendPlanStr(dst, n, " B")
	if b.OverrunBytes > 0 {
		n = appendPlanStr(dst, n, " (+")
		n = appendPlanU32(dst, n, b.OverrunBytes)
		n = appendPlanStr(dst, n, " B over)")
	}
	n = appendPlanStr(dst, n, " [code=")
	n = appendPlanU32(dst, n, b.ResidentCodeBytes)
	if b.OverlayCodeBytes > 0 {
		n = appendPlanStr(dst, n, " overlay=")
		n = appendPlanU32(dst, n, b.OverlayCodeBytes)
	}
	n = appendPlanStr(dst, n, " master(data=")
	n = appendPlanU32(dst, n, b.MasterDataBytes)
	n = appendPlanStr(dst, n, ",bss=")
	n = appendPlanU32(dst, n, b.MasterBSSBytes)
	n = appendPlanStr(dst, n, ",stack=")
	n = appendPlanU32(dst, n, b.MasterStackBytes)
	n = appendPlanStr(dst, n, ") slave(data=")
	n = appendPlanU32(dst, n, b.SlaveDataBytes)
	n = appendPlanStr(dst, n, ",bss=")
	n = appendPlanU32(dst, n, b.SlaveBSSBytes)
	n = appendPlanStr(dst, n, ",stack=")
	n = appendPlanU32(dst, n, b.SlaveStackBytes)
	n = appendPlanStr(dst, n, ") mailboxes=")
	n = appendPlanU32(dst, n, b.MailboxTotalBytes)
	n = appendPlanStr(dst, n, " dma=")
	n = appendPlanU32(dst, n, b.DMARingBytes)
	n = appendPlanStr(dst, n, "]")
	return n
}

// ResolvedMemoryPlan holds the validated physical SDRAM layout and budget breakdown.
// Even when Resolve returns ErrSDRAMOverflow, Breakdown is populated with the exact
// per-subsystem byte counts so both Desktop and console builds can inspect the overrun.
type ResolvedMemoryPlan struct {
	Breakdown BudgetBreakdown

	// Cached private SDRAM regions (0x06000000+).
	OverlayCodeAddr   uint32
	OverlayCodeSize   uint32
	MasterDataAddr    uint32
	MasterBSSAddr     uint32
	MasterStackBottom uint32
	MasterStackTop    uint32

	SlaveDataAddr    uint32
	SlaveBSSAddr     uint32
	SlaveStackBottom uint32
	SlaveStackTop    uint32

	// Uncached shared SDRAM regions at top of SDRAM (0x26xxxxxx, 16-byte aligned).
	SharedUncachedBase uint32
	SharedTotalSize    uint32
	FrameStateAddr     uint32
	FrameStateSize     uint32
	ExtraMailboxAddr   uint32
	ExtraMailboxSize   uint32
	DMARingAddr        uint32
	DMARingSize        uint32
}

func alignUpU32(n, align uint32) uint32 {
	if align <= 1 || n == 0 {
		return n
	}
	mask := align - 1
	return (n + mask) &^ mask
}

func alignUpU32Checked(n, align uint32) (uint32, bool) {
	if align <= 1 || n == 0 {
		return n, true
	}
	mask := align - 1
	if n > ^uint32(0)-mask {
		return ^uint32(0), false
	}
	return (n + mask) &^ mask, true
}

func addU32Checked(a, b uint32) (uint32, bool) {
	if a > ^uint32(0)-b {
		return ^uint32(0), false
	}
	return a + b, true
}

func addU32Sat(a, b uint32) uint32 {
	if a > ^uint32(0)-b {
		return ^uint32(0)
	}
	return a + b
}

// Resolve validates p against the Sega 32X 256 KB SDRAM budget (262,144 B),
// enforcing 4-byte SH-2 alignment for private sections and 16-byte cache-line
// alignment in uncached SDRAM (0x26xxxxxx) for shared mailboxes and DMA rings.
func (p MemoryPlan) Resolve(frameSize uint32) (ResolvedMemoryPlan, error) {
	var out ResolvedMemoryPlan
	out.Breakdown.LimitBytes = SDRAMTotalBytes

	if p.FrameStateBytes > 0 && frameSize > p.FrameStateBytes {
		return out, planFrameExceedsErr(frameSize, p.FrameStateBytes)
	}

	mStack := p.MasterStackBytes
	if mStack == 0 {
		mStack = DefaultStackBytes
	} else if mStack < MinStackBytes {
		return out, planStackTooSmallErr("Master", mStack)
	}

	sStack := p.SlaveStackBytes
	if sStack == 0 {
		sStack = DefaultStackBytes
	} else if sStack < MinStackBytes {
		return out, planStackTooSmallErr("Slave", sStack)
	}

	effFrame := frameSize
	if p.FrameStateBytes > effFrame {
		effFrame = p.FrameStateBytes
	}

	resCode, ok0 := alignUpU32Checked(p.ResidentCodeBytes, AlignSH2Bytes)
	ovCode, okOv := alignUpU32Checked(p.OverlayCodeBytes, CacheLineBytes)
	mData, ok1 := alignUpU32Checked(p.MasterDataBytes, AlignSH2Bytes)
	mBSS, ok2 := alignUpU32Checked(p.MasterBSSBytes, AlignSH2Bytes)
	mStackAl, ok3 := alignUpU32Checked(mStack, AlignSH2Bytes)
	sData, ok4 := alignUpU32Checked(p.SlaveDataBytes, AlignSH2Bytes)
	sBSS, ok5 := alignUpU32Checked(p.SlaveBSSBytes, AlignSH2Bytes)
	sStackAl, ok6 := alignUpU32Checked(sStack, AlignSH2Bytes)
	frameAl, ok7 := alignUpU32Checked(effFrame, CacheLineBytes)
	extraAl, ok8 := alignUpU32Checked(p.ExtraMailboxBytes, CacheLineBytes)
	dmaAl, ok9 := alignUpU32Checked(p.DMARingBytes, CacheLineBytes)

	// Align resident code end up to 16B cache line when an overlay slot is reserved
	// so DREQ overlay cache invalidations never straddle resident code lines.
	codeBaseOff := resCode
	if ovCode > 0 {
		if aligned, ok := alignUpU32Checked(resCode, CacheLineBytes); ok {
			codeBaseOff = aligned
		} else {
			okOv = false
		}
	}
	codeTotal := addU32Sat(codeBaseOff, ovCode)
	mTotal := addU32Sat(addU32Sat(mData, mBSS), mStackAl)
	sTotal := addU32Sat(addU32Sat(sData, sBSS), sStackAl)
	mbTotal := addU32Sat(frameAl, extraAl)
	sharedTotal := addU32Sat(mbTotal, dmaAl)
	privateTotal := addU32Sat(addU32Sat(codeTotal, mTotal), sTotal)
	// Align private boundary up to 16-byte cache line when shared regions exist
	// so private cached data and uncached shared mailboxes never share a cache line.
	privateAligned := privateTotal
	if sharedTotal > 0 {
		if pa, ok := alignUpU32Checked(privateTotal, CacheLineBytes); ok {
			privateAligned = pa
		} else {
			privateAligned = ^uint32(0)
		}
	}
	totalUsed, okTotal := addU32Checked(privateAligned, sharedTotal)

	bd := BudgetBreakdown{
		ResidentCodeBytes: resCode,
		OverlayCodeBytes:  ovCode,
		MasterDataBytes:   mData,
		MasterBSSBytes:    mBSS,
		MasterStackBytes:  mStackAl,
		MasterTotalBytes:  mTotal,
		SlaveDataBytes:    sData,
		SlaveBSSBytes:     sBSS,
		SlaveStackBytes:   sStackAl,
		SlaveTotalBytes:   sTotal,
		FrameStateBytes:   frameAl,
		ExtraMailboxBytes: extraAl,
		MailboxTotalBytes: mbTotal,
		DMARingBytes:      dmaAl,
		TotalUsedBytes:    totalUsed,
		LimitBytes:        SDRAMTotalBytes,
	}

	allOK := ok0 && okOv && ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7 && ok8 && ok9 && okTotal
	if !allOK || totalUsed > SDRAMTotalBytes {
		if totalUsed > SDRAMTotalBytes {
			bd.OverrunBytes = totalUsed - SDRAMTotalBytes
		} else {
			bd.OverrunBytes = ^uint32(0) - SDRAMTotalBytes
		}
		out.Breakdown = bd
		return out, planSDRAMOverflowErr(bd)
	}

	bd.FreeBytes = SDRAMTotalBytes - totalUsed
	out.Breakdown = bd

	// Place private cached regions at the base of SDRAM (0x06000000+).
	cursor := SDRAMCachedBase + codeBaseOff
	if ovCode > 0 {
		out.OverlayCodeAddr = cursor
		out.OverlayCodeSize = ovCode
		cursor += ovCode
	}
	out.MasterDataAddr = cursor
	cursor += mData
	out.MasterBSSAddr = cursor
	cursor += mBSS
	out.MasterStackBottom = cursor
	cursor += mStackAl
	out.MasterStackTop = cursor

	out.SlaveDataAddr = cursor
	cursor += sData
	out.SlaveBSSAddr = cursor
	cursor += sBSS
	out.SlaveStackBottom = cursor
	cursor += sStackAl
	out.SlaveStackTop = cursor

	// Carve uncached shared regions at the top of SDRAM (0x26xxxxxx, 16-byte aligned).
	if sharedTotal > 0 {
		sharedOff := (SDRAMTotalBytes - sharedTotal) &^ (CacheLineBytes - 1)
		sharedBase := SDRAMUncachedBase + sharedOff
		out.SharedUncachedBase = sharedBase
		out.SharedTotalSize = SDRAMTotalBytes - sharedOff

		sc := sharedBase
		if frameAl > 0 {
			out.FrameStateAddr = sc
			out.FrameStateSize = frameAl
			sc += frameAl
		}
		if extraAl > 0 {
			out.ExtraMailboxAddr = sc
			out.ExtraMailboxSize = extraAl
			sc += extraAl
		}
		if dmaAl > 0 {
			out.DMARingAddr = sc
			out.DMARingSize = dmaAl
		}
	}

	return out, nil
}
