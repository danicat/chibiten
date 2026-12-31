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

package m32x

import (
	"github.com/danicat/chibiten/internal/hal/dma"
	"github.com/danicat/chibiten/internal/hal/reg"
)

// COMMIndex identifies one of the eight 16-bit 32X communication registers (COMM0..COMM7).
//
// Standard Chibiten COMM partitioning (Specification 06 Section 2.5):
//   - COMM0: Main-68K -> Master SH-2 command/frame sequence + pad bitmask trigger
//   - COMM1: Master SH-2 -> Main-68K ack / status ("M_OK" at boot)
//   - COMM2: Master SH-2 -> Slave SH-2 job dispatch / frame barrier
//   - COMM3: Slave SH-2 -> Master SH-2 completion ack ("S_OK" at boot)
//   - COMM4..COMM7: Inline payload arguments or DREQ length/checksum handshakes
type COMMIndex uint8

const (
	COMMMainToMaster  COMMIndex = 0 // COMM0: Main-68K -> Master SH-2
	COMMMasterToMain  COMMIndex = 1 // COMM1: Master SH-2 -> Main-68K
	COMMMasterToSlave COMMIndex = 2 // COMM2: Master SH-2 -> Slave SH-2
	COMMSlaveToMaster COMMIndex = 3 // COMM3: Slave SH-2 -> Master SH-2
	COMMPayload0      COMMIndex = 4 // COMM4: inline payload / DREQ handshake
	COMMPayload1      COMMIndex = 5 // COMM5: inline payload / DREQ handshake
	COMMPayload2      COMMIndex = 6 // COMM6: inline payload / DREQ handshake
	COMMPayload3      COMMIndex = 7 // COMM7: inline payload / DREQ handshake
)

// MainCOMMAddr returns the 68000-side address of COMM0..COMM7 (0xA15120 + idx*2).
func MainCOMMAddr(idx COMMIndex) uint32 {
	return RegCOMM0 + uint32(idx&7)*2
}

// SH2COMMAddr returns the SH-2 uncached address of COMM0..COMM7 (0x20004020 + idx*2).
func SH2COMMAddr(idx COMMIndex) uint32 {
	return SH2COMM0 + uint32(idx&7)*2
}

// ReadCOMM68k reads a 16-bit COMM register from the Main-68K bus (0xA15120+).
func ReadCOMM68k(idx COMMIndex) uint16 {
	return reg.Read16(MainCOMMAddr(idx))
}

// WriteCOMM68k writes a 16-bit COMM register from the Main-68K bus (0xA15120+).
func WriteCOMM68k(idx COMMIndex, val uint16) {
	reg.Write16(MainCOMMAddr(idx), val)
}

// ReadCOMMSH2 reads a 16-bit COMM register from the SH-2 uncached I/O bus (0x20004020+).
func ReadCOMMSH2(idx COMMIndex) uint16 {
	return reg.Read16(SH2COMMAddr(idx))
}

// WriteCOMMSH2 writes a 16-bit COMM register from the SH-2 uncached I/O bus (0x20004020+).
func WriteCOMMSH2(idx COMMIndex, val uint16) {
	reg.Write16(SH2COMMAddr(idx), val)
}

// InitAdapter programs the 68000-side 32X adapter control (0xA15100) and ROM
// bank register (0xA15104), keeping RV=0 on DREQ control.
func InitAdapter(cfg AdapterConfig) error {
	var v uint16
	if cfg.EnableAdapter {
		v |= CtrlADEN
	}
	if cfg.ReleaseSH2 {
		v |= CtrlRES
	}
	if cfg.GrantVDPToSH2 {
		v |= CtrlFM
	}
	reg.Write16(RegAdapterCtrl, v)
	reg.Write16(RegBankSet, uint16(cfg.ROMBankSlice&3))
	// Ensure RV=0 and DREQ is idle.
	reg.Write16(RegDREQCtrl, 0)
	return nil
}

// BootSH2 completes the Main-68K side of the Master ("M_OK") and Slave ("S_OK")
// boot handshake, permanently grants 32X VDP ownership (FM=1), and clears COMM0..3.
func BootSH2() error {
	for ReadCOMM68k(COMMMainToMaster) != HandshakeMasterHi || ReadCOMM68k(COMMMasterToMain) != HandshakeOKLo {
	}
	for ReadCOMM68k(COMMMasterToSlave) != HandshakeSlaveHi || ReadCOMM68k(COMMSlaveToMaster) != HandshakeOKLo {
	}
	reg.Write16(RegAdapterCtrl, CtrlFM|CtrlRES|CtrlADEN)
	WriteCOMM68k(COMMMainToMaster, 0)
	WriteCOMM68k(COMMMasterToMain, 0)
	WriteCOMM68k(COMMMasterToSlave, 0)
	WriteCOMM68k(COMMSlaveToMaster, 0)
	return nil
}

// RingMasterDoorbell68k asserts INTM (0xA15102 bit 0) from Main-68K to wake
// Master SH-2 with a CMD interrupt.
func RingMasterDoorbell68k() {
	reg.Write16(RegIntCtrl, IntCtrlINTM)
}

// RingSlaveDoorbell68k asserts INTS (0xA15102 bit 1) from Main-68K to wake
// Slave SH-2 with a CMD interrupt.
func RingSlaveDoorbell68k() {
	reg.Write16(RegIntCtrl, IntCtrlINTS)
}

// EnableSH2CMDIRQ enables CMD doorbell interrupts (CEN, bit 1) on the executing
// SH-2 while preserving FM=1 and existing mask bits.
func EnableSH2CMDIRQ() {
	cur := reg.Read16(SH2IntMask)
	reg.Write16(SH2IntMask, cur|SH2IntMaskCMD)
}

// ClearSH2CMDIRQ clears the pending CMD doorbell interrupt on the executing SH-2.
func ClearSH2CMDIRQ() {
	reg.Write16(SH2CMDClear, 0)
}

// ClearSH2VBlankIRQ clears the pending VBlank interrupt on the executing SH-2.
func ClearSH2VBlankIRQ() {
	reg.Write16(SH2VIntClear, 0)
}

// SendMainToMaster writes a command/frame word to COMM0 and rings Master SH-2's INTM doorbell.
func SendMainToMaster(cmd uint16) {
	WriteCOMM68k(COMMMainToMaster, cmd)
	RingMasterDoorbell68k()
}

// AckMasterToMain writes a completion/status word to COMM1 from Master SH-2.
func AckMasterToMain(ack uint16) {
	WriteCOMMSH2(COMMMasterToMain, ack)
}

// DispatchMasterToSlave writes a job/frame token to COMM2 so Slave SH-2 wakes
// from WaitSlaveJob. On Sega 32X hardware, SH-2 0x20004002 is the Boot-ROM-only
// Standby Change Register (application writes prohibited); only Main-68K
// 0xA15102 asserts INTM/INTS doorbells.
func DispatchMasterToSlave(job uint16) {
	WriteCOMMSH2(COMMMasterToSlave, job)
}

// AckSlaveToMaster writes a completion token to COMM3 from Slave SH-2.
func AckSlaveToMaster(ack uint16) {
	WriteCOMMSH2(COMMSlaveToMaster, ack)
}

// WaitMainAck polls COMM1 from Main-68K until it equals want (or maxSpins expires if > 0).
func WaitMainAck(want uint16, maxSpins uint32) error {
	var spins uint32
	for ReadCOMM68k(COMMMasterToMain) != want {
		if maxSpins > 0 {
			spins++
			if spins >= maxSpins {
				return ErrCOMMTimeout
			}
		}
	}
	return nil
}

// WaitMasterCommand polls COMM0 from Master SH-2 until it differs from lastSeen
// (or maxSpins expires if > 0) and returns the new command word.
func WaitMasterCommand(lastSeen uint16, maxSpins uint32) (uint16, error) {
	var spins uint32
	for {
		cur := ReadCOMMSH2(COMMMainToMaster)
		if cur != lastSeen {
			ClearSH2CMDIRQ()
			return cur, nil
		}
		if maxSpins > 0 {
			spins++
			if spins >= maxSpins {
				return lastSeen, ErrCOMMTimeout
			}
		}
	}
}

// WaitSlaveJob polls COMM2 from Slave SH-2 until it differs from lastSeen
// (or maxSpins expires if > 0) and returns the new job token.
func WaitSlaveJob(lastSeen uint16, maxSpins uint32) (uint16, error) {
	var spins uint32
	for {
		cur := ReadCOMMSH2(COMMMasterToSlave)
		if cur != lastSeen {
			ClearSH2CMDIRQ()
			return cur, nil
		}
		if maxSpins > 0 {
			spins++
			if spins >= maxSpins {
				return lastSeen, ErrCOMMTimeout
			}
		}
	}
}

// WaitSlaveAck polls COMM3 from Master SH-2 until it equals want (or maxSpins expires if > 0).
func WaitSlaveAck(want uint16, maxSpins uint32) error {
	var spins uint32
	for ReadCOMMSH2(COMMSlaveToMaster) != want {
		if maxSpins > 0 {
			spins++
			if spins >= maxSpins {
				return ErrCOMMTimeout
			}
		}
	}
	return nil
}

// IsUncachedSDRAM reports whether addr lies in the uncached 32X SDRAM mirror (0x26000000..0x2603FFFF).
func IsUncachedSDRAM(addr uint32) bool {
	return addr >= SH2SDRAMUncachedBase && addr < SH2SDRAMUncachedBase+SH2SDRAMSize
}

// IsCachedSDRAM reports whether addr lies in the cached 32X SDRAM window (0x06000000..0x0603FFFF).
func IsCachedSDRAM(addr uint32) bool {
	return addr >= SH2SDRAMCachedBase && addr < SH2SDRAMCachedBase+SH2SDRAMSize
}

// ToUncachedSDRAM converts a cached SDRAM address (0x06xxxxxx) to its uncached mirror (0x26xxxxxx).
func ToUncachedSDRAM(addr uint32) uint32 {
	return dma.UncachedSDRAMAddr(addr)
}

// AlignCacheLine rounds n up to the next 16-byte SH-2 cache line boundary.
func AlignCacheLine(n uint32) uint32 {
	if n == 0 {
		return 0
	}
	mask := SH2CacheLineBytes - 1
	return (n + mask) &^ mask
}

// ValidateUncachedMailbox verifies that [addr, addr+size) resides in uncached
// SDRAM (0x26xxxxxx), is 16-byte cache-line aligned, and fits inside 256 KB SDRAM.
func ValidateUncachedMailbox(addr, size uint32) error {
	if !IsUncachedSDRAM(addr) {
		return ErrInvalidMailboxAddr
	}
	if (addr & (SH2CacheLineBytes - 1)) != 0 {
		return ErrMailboxUnaligned
	}
	if size == 0 {
		return nil
	}
	rel := addr - SH2SDRAMUncachedBase
	if size > SH2SDRAMSize-rel {
		return ErrMailboxOutOfBounds
	}
	return nil
}

// SharedMailbox describes a validated, 16-byte-aligned uncached SDRAM region
// (0x26xxxxxx) safe for lock-free cross-SH-2 sharing without cache staleness.
type SharedMailbox struct {
	Base uint32
	Size uint32
}

// NewSharedMailbox validates addr and size and returns a SharedMailbox descriptor.
func NewSharedMailbox(addr, size uint32) (SharedMailbox, error) {
	if err := ValidateUncachedMailbox(addr, size); err != nil {
		return SharedMailbox{}, err
	}
	return SharedMailbox{Base: addr, Size: size}, nil
}

// Read16 reads a 16-bit word at byte offset off inside the uncached mailbox.
func (m SharedMailbox) Read16(off uint32) uint16 {
	if off+2 > m.Size {
		return 0
	}
	return reg.Read16(m.Base + off)
}

// Write16 writes a 16-bit word at byte offset off inside the uncached mailbox.
func (m SharedMailbox) Write16(off uint32, val uint16) {
	if off+2 > m.Size {
		return
	}
	reg.Write16(m.Base+off, val)
}

// Read32 reads a 32-bit longword at byte offset off inside the uncached mailbox.
func (m SharedMailbox) Read32(off uint32) uint32 {
	if off+4 > m.Size {
		return 0
	}
	return reg.Read32(m.Base + off)
}

// Write32 writes a 32-bit longword at byte offset off inside the uncached mailbox.
func (m SharedMailbox) Write32(off uint32, val uint32) {
	if off+4 > m.Size {
		return
	}
	reg.Write32(m.Base+off, val)
}

// WriteBytes copies src into the uncached mailbox starting at byte offset off.
func (m SharedMailbox) WriteBytes(off uint32, src []byte) int {
	if off >= m.Size || len(src) == 0 {
		return 0
	}
	n := uint32(len(src))
	if n > m.Size-off {
		n = m.Size - off
	}
	var i uint32
	for i+1 < n && ((off+i)&1) == 0 {
		w := (uint16(src[i]) << 8) | uint16(src[i+1])
		reg.Write16(m.Base+off+i, w)
		i += 2
	}
	for ; i < n; i++ {
		reg.Write8(m.Base+off+i, src[i])
	}
	return int(n)
}

// ReadBytes copies bytes out of the uncached mailbox starting at byte offset off.
func (m SharedMailbox) ReadBytes(off uint32, dst []byte) int {
	if off >= m.Size || len(dst) == 0 {
		return 0
	}
	n := uint32(len(dst))
	if n > m.Size-off {
		n = m.Size - off
	}
	var i uint32
	for i+1 < n && ((off+i)&1) == 0 {
		w := reg.Read16(m.Base + off + i)
		dst[i] = byte(w >> 8)
		dst[i+1] = byte(w)
		i += 2
	}
	for ; i < n; i++ {
		dst[i] = reg.Read8(m.Base + off + i)
	}
	return int(n)
}

// InvalidateCache purges SH-2 associative cache lines covering [addr, addr+size)
// so subsequent cached reads see freshly DMA'd or cross-CPU data.
func InvalidateCache(addr, size uint32) {
	dma.Invalidate(addr, size)
}

// CleanCache acts as a write-ordering barrier for SH-2 write-through cached space.
func CleanCache(addr, size uint32) {
	dma.Clean(addr, size)
}

// DREQIsFull68k reports whether the 68K-to-SH2 DREQ FIFO is full (0xA15106 bit 7).
func DREQIsFull68k() bool {
	return (reg.Read16(RegDREQCtrl) & DREQCtrlFull) != 0
}

// DREQIsActiveSH2 reports whether 68S (0x20004006 bit 2) is active on SH-2.
func DREQIsActiveSH2() bool {
	return (reg.Read16(SH2DREQCtrl) & DREQCtrl68S) != 0
}

// DREQIsEmptySH2 reports whether the SH-2 DREQ FIFO is empty (0x20004006 bit 14).
func DREQIsEmptySH2() bool {
	return (reg.Read16(SH2DREQCtrl) & DREQCtrlEmpty) != 0
}

// DREQStop68k clears 68S while guaranteeing RV remains 0.
func DREQStop68k() {
	reg.Write16(RegDREQCtrl, 0)
}

func dreqBegin68k(wordCount uint16) {
	// Program DREQ length and assert 68S with RV explicitly cleared (RV=0).
	reg.Write16(RegDREQCtrl, 0)
	reg.Write16(RegDREQLen, wordCount)
	reg.Write16(RegDREQCtrl, DREQCtrl68S&^DREQCtrlRV)
}

func dreqPushWord68k(w uint16, maxSpins uint32) error {
	var spins uint32
	for DREQIsFull68k() {
		if maxSpins > 0 {
			spins++
			if spins >= maxSpins {
				DREQStop68k()
				return ErrDREQTimeout
			}
		}
	}
	reg.Write16(RegDREQFIFO, w)
	return nil
}

// DREQStream68kWords streams 16-bit words from Main-68K to SH-2 over the hardware
// DREQ FIFO (0xA15106..0xA15112), strictly keeping RV=0 so neither SH-2 stalls.
// On hardware, 32X DREQ transfers are padded to 4-word bursts when needed.
// Returns a 16-bit additive word checksum of the streamed words.
func DREQStream68kWords(words []uint16, maxSpins uint32) (uint16, error) {
	n := len(words)
	if n == 0 || n > 0xFFFF {
		return 0, ErrDREQInvalidLength
	}
	dreqBegin68k(uint16(n))

	var checksum uint16
	for i := 0; i < n; i++ {
		w := words[i]
		if err := dreqPushWord68k(w, maxSpins); err != nil {
			return checksum, err
		}
		checksum += w
	}
	return checksum, nil
}

// DREQStream68kBytes streams big-endian 16-bit word pairs from src over the
// 68K-to-SH2 DREQ FIFO (odd trailing byte zero-padded), keeping RV=0.
func DREQStream68kBytes(src []byte, maxSpins uint32) (uint16, error) {
	if len(src) == 0 {
		return 0, ErrDREQInvalidLength
	}
	wordCount := (len(src) + 1) / 2
	if wordCount > 0xFFFF {
		return 0, ErrDREQInvalidLength
	}
	dreqBegin68k(uint16(wordCount))

	var checksum uint16
	for i := 0; i < len(src); i += 2 {
		hi := uint16(src[i]) << 8
		var lo uint16
		if i+1 < len(src) {
			lo = uint16(src[i+1])
		}
		w := hi | lo
		if err := dreqPushWord68k(w, maxSpins); err != nil {
			return checksum, err
		}
		checksum += w
	}
	return checksum, nil
}

// DREQRecvSH2Words receives wordCount 16-bit words from the SH-2 DREQ FIFO
// (0x20004012) into dstAddr (SDRAM), polling the SH-2 FIFO empty flag
// (0x20004006 bit 14) with maxSpins timeout before each word. If dstAddr is in
// cached SDRAM (0x06xxxxxx), InvalidateCache is invoked after reception so
// cached reads observe fresh data. Returns the 16-bit additive word checksum.
func DREQRecvSH2Words(dstAddr uint32, wordCount uint16, maxSpins uint32) (uint16, error) {
	if wordCount == 0 {
		return 0, ErrDREQInvalidLength
	}
	var checksum uint16
	cur := dstAddr
	for i := uint16(0); i < wordCount; i++ {
		var spins uint32
		for DREQIsEmptySH2() {
			if maxSpins > 0 {
				spins++
				if spins >= maxSpins {
					return checksum, ErrDREQTimeout
				}
			}
		}
		w := reg.Read16(SH2DREQFIFO)
		reg.Write16(cur, w)
		checksum += w
		cur += 2
	}
	if IsCachedSDRAM(dstAddr) {
		InvalidateCache(dstAddr, uint32(wordCount)*2)
	}
	return checksum, nil
}

// DREQDrainSH2Words drains wordCount 16-bit words already pushed to the SH-2
// DREQ FIFO (0x20004012) into dstAddr without polling SH2DREQCtrl bit 14
// (EMPTY). Use only after a COMM handshake guarantees Main-68K already filled
// the burst (for emulators such as PicoDrive that leave bit 14 set in CPU-write
// FIFO mode). Invalidates cached SDRAM when dstAddr is in 0x06xxxxxx.
func DREQDrainSH2Words(dstAddr uint32, wordCount uint16) (uint16, error) {
	if wordCount == 0 {
		return 0, ErrDREQInvalidLength
	}
	var checksum uint16
	cur := dstAddr
	for i := uint16(0); i < wordCount; i++ {
		w := reg.Read16(SH2DREQFIFO)
		reg.Write16(cur, w)
		checksum += w
		cur += 2
	}
	if IsCachedSDRAM(dstAddr) {
		InvalidateCache(dstAddr, uint32(wordCount)*2)
	}
	return checksum, nil
}

// DREQRecvSH2Burst drains count (1..4) words from the SH-2 DREQ FIFO into dst,
// polling SH2DREQCtrl EMPTY (bit 14) up to maxSpins before falling back to
// direct FIFO reads when a COMM handshake guarantees Main-68K already filled
// the burst (for emulators such as PicoDrive that leave EMPTY set in CPU-write
// FIFO mode).
func DREQRecvSH2Burst(dst *[4]uint16, count uint16, maxSpins uint32) {
	pollEmpty := true
	for i := uint16(0); i < count && i < 4; i++ {
		if pollEmpty {
			var spins uint32
			for DREQIsEmptySH2() {
				if maxSpins > 0 {
					spins++
					if spins >= maxSpins {
						pollEmpty = false
						break
					}
				}
			}
		}
		dst[i] = reg.Read16(SH2DREQFIFO)
	}
}
