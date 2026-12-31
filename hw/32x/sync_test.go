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

package hw32x

import (
	"bytes"
	"errors"
	"testing"

	"github.com/danicat/chibiten/internal/hal/reg"
)

type mockSyncBus struct {
	adapterCtrl uint16
	bankSet     uint16
	intMask     uint16
	comm        [8]uint16

	intm68k  int
	ints68k  int
	intmSH2  int
	intsSH2  int
	cmdClear int

	dreqCtrl   uint16
	dreqLen    uint16
	rvEverSet  bool
	fifo       []uint16
	fifoCap    int
	fullReads  int
	emptyReads int

	sdram      [SH2SDRAMSize]byte
	purgeAddrs []uint32
}

func newMockSyncBus(fifoCap int) *mockSyncBus {
	return &mockSyncBus{fifoCap: fifoCap}
}

func (b *mockSyncBus) sdramOff(addr uint32) (uint32, bool) {
	if addr >= SH2SDRAMCachedBase && addr < SH2SDRAMCachedBase+SH2SDRAMSize {
		return addr - SH2SDRAMCachedBase, true
	}
	if addr >= SH2SDRAMUncachedBase && addr < SH2SDRAMUncachedBase+SH2SDRAMSize {
		return addr - SH2SDRAMUncachedBase, true
	}
	return 0, false
}

func (b *mockSyncBus) Read8(addr uint32) uint8 {
	if off, ok := b.sdramOff(addr); ok {
		return b.sdram[off]
	}
	return 0
}

func (b *mockSyncBus) Write8(addr uint32, v uint8) {
	if off, ok := b.sdramOff(addr); ok {
		b.sdram[off] = v
	}
}

func (b *mockSyncBus) Read16(addr uint32) uint16 {
	switch addr {
	case RegAdapterCtrl:
		return b.adapterCtrl
	case RegBankSet:
		return b.bankSet
	case SH2IntMask:
		return b.intMask
	case RegDREQCtrl:
		v := b.dreqCtrl
		if b.fifoCap > 0 && len(b.fifo) >= b.fifoCap {
			v |= DREQCtrlFull
			b.fullReads++
		}
		return v
	case SH2DREQCtrl:
		v := b.dreqCtrl
		if len(b.fifo) == 0 {
			v |= DREQCtrlEmpty
			b.emptyReads++
		}
		return v
	case RegDREQLen, SH2DREQLen:
		return b.dreqLen
	case SH2DREQFIFO:
		if len(b.fifo) == 0 {
			return 0
		}
		w := b.fifo[0]
		b.fifo = b.fifo[1:]
		return w
	}
	if addr >= RegCOMM0 && addr <= RegCOMM7 {
		return b.comm[(addr-RegCOMM0)/2]
	}
	if addr >= SH2COMM0 && addr <= SH2COMM7 {
		return b.comm[(addr-SH2COMM0)/2]
	}
	if off, ok := b.sdramOff(addr); ok && off+1 < SH2SDRAMSize {
		return (uint16(b.sdram[off]) << 8) | uint16(b.sdram[off+1])
	}
	return 0
}

func (b *mockSyncBus) Write16(addr uint32, v uint16) {
	switch addr {
	case RegAdapterCtrl:
		b.adapterCtrl = v
		return
	case RegBankSet:
		b.bankSet = v
		return
	case RegIntCtrl:
		if (v & IntCtrlINTM) != 0 {
			b.intm68k++
		}
		if (v & IntCtrlINTS) != 0 {
			b.ints68k++
		}
		return
	case SH2IntMask:
		b.intMask = v
		return
	case SH2IntCtrl:
		if (v & IntCtrlINTM) != 0 {
			b.intmSH2++
		}
		if (v & IntCtrlINTS) != 0 {
			b.intsSH2++
		}
		return
	case SH2CMDClear:
		b.cmdClear++
		return
	case RegDREQCtrl:
		if (v & DREQCtrlRV) != 0 {
			b.rvEverSet = true
		}
		if (v & DREQCtrl68S) == 0 {
			b.fifo = nil
		}
		b.dreqCtrl = v
		return
	case RegDREQLen:
		b.dreqLen = v
		return
	case RegDREQFIFO:
		b.fifo = append(b.fifo, v)
		return
	}
	if addr >= RegCOMM0 && addr <= RegCOMM7 {
		b.comm[(addr-RegCOMM0)/2] = v
		return
	}
	if addr >= SH2COMM0 && addr <= SH2COMM7 {
		b.comm[(addr-SH2COMM0)/2] = v
		return
	}
	if off, ok := b.sdramOff(addr); ok && off+1 < SH2SDRAMSize {
		b.sdram[off] = byte(v >> 8)
		b.sdram[off+1] = byte(v)
	}
}

func (b *mockSyncBus) Read32(addr uint32) uint32 {
	if off, ok := b.sdramOff(addr); ok && off+3 < SH2SDRAMSize {
		return (uint32(b.sdram[off]) << 24) |
			(uint32(b.sdram[off+1]) << 16) |
			(uint32(b.sdram[off+2]) << 8) |
			uint32(b.sdram[off+3])
	}
	return 0
}

func (b *mockSyncBus) Write32(addr uint32, v uint32) {
	if addr >= SH2CachePurgeBase && addr < 0x60000000 {
		b.purgeAddrs = append(b.purgeAddrs, addr)
		return
	}
	if off, ok := b.sdramOff(addr); ok && off+3 < SH2SDRAMSize {
		b.sdram[off] = byte(v >> 24)
		b.sdram[off+1] = byte(v >> 16)
		b.sdram[off+2] = byte(v >> 8)
		b.sdram[off+3] = byte(v)
	}
}

func (b *mockSyncBus) Nop()               {}
func (b *mockSyncBus) DisableInterrupts() {}
func (b *mockSyncBus) EnableInterrupts()  {}
func (b *mockSyncBus) WaitVBlank()        {}

func TestCOMMHandshakeAndDoorbells(t *testing.T) {
	bus := newMockSyncBus(16)
	reg.SetTestBus(bus)
	defer reg.SetTestBus(nil)

	if err := InitAdapter(AdapterConfig{
		EnableAdapter: true,
		ReleaseSH2:    true,
		GrantVDPToSH2: true,
		ROMBankSlice:  2,
	}); err != nil {
		t.Fatalf("InitAdapter: %v", err)
	}
	if bus.adapterCtrl != (CtrlADEN | CtrlRES | CtrlFM) {
		t.Fatalf("adapterCtrl = 0x%04X, want 0x%04X", bus.adapterCtrl, CtrlADEN|CtrlRES|CtrlFM)
	}
	if bus.rvEverSet {
		t.Fatal("InitAdapter must keep RV=0")
	}

	// Simulate Master ("M_OK") and Slave ("S_OK") boot handshake.
	WriteCOMMSH2(COMMMainToMaster, 0x4D5F)
	WriteCOMMSH2(COMMMasterToMain, 0x4F4B)
	WriteCOMMSH2(COMMMasterToSlave, 0x535F)
	WriteCOMMSH2(COMMSlaveToMaster, 0x4F4B)
	if err := BootSH2(); err != nil {
		t.Fatalf("BootSH2: %v", err)
	}
	for i := COMMIndex(0); i < 4; i++ {
		if got := ReadCOMM68k(i); got != 0 {
			t.Fatalf("COMM%d = 0x%04X after BootSH2, want 0", i, got)
		}
	}

	// Full frame handshake: Main -> Master (COMM0+INTM) -> Slave (COMM2+INTS) -> Master (COMM3) -> Main (COMM1).
	EnableSH2CMDIRQ()
	if (bus.intMask & SH2IntMaskCMD) == 0 {
		t.Fatal("expected SH2IntMaskCMD to be enabled")
	}

	WriteCOMM68k(COMMPayload0, 0x1234)
	SendMainToMaster(0x0042)
	if bus.intm68k != 1 {
		t.Fatalf("expected 1 INTM doorbell from 68K, got %d", bus.intm68k)
	}

	cmd, err := WaitMasterCommand(0, 10)
	if err != nil || cmd != 0x0042 {
		t.Fatalf("WaitMasterCommand = (0x%04X, %v), want (0x0042, nil)", cmd, err)
	}
	if ReadCOMMSH2(COMMPayload0) != 0x1234 {
		t.Fatalf("COMMPayload0 = 0x%04X, want 0x1234", ReadCOMMSH2(COMMPayload0))
	}

	DispatchMasterToSlave(0x0042)
	if bus.intmSH2 != 0 || bus.intsSH2 != 0 {
		t.Fatalf("DispatchMasterToSlave must never write Boot-ROM-only SH-2 0x20004002, got intmSH2=%d intsSH2=%d", bus.intmSH2, bus.intsSH2)
	}
	if ReadCOMMSH2(COMMMasterToSlave) != 0x0042 {
		t.Fatalf("COMM2 = 0x%04X, want 0x0042", ReadCOMMSH2(COMMMasterToSlave))
	}

	job, err := WaitSlaveJob(0, 10)
	if err != nil || job != 0x0042 {
		t.Fatalf("WaitSlaveJob = (0x%04X, %v), want (0x0042, nil)", job, err)
	}
	AckSlaveToMaster(job)
	if err := WaitSlaveAck(0x0042, 10); err != nil {
		t.Fatalf("WaitSlaveAck: %v", err)
	}
	AckMasterToMain(cmd)
	if err := WaitMainAck(0x0042, 10); err != nil {
		t.Fatalf("WaitMainAck: %v", err)
	}

	// Timeout check when no new token arrives.
	if _, err := WaitMasterCommand(0x0042, 4); !errors.Is(err, ErrCOMMTimeout) {
		t.Fatalf("WaitMasterCommand timeout err = %v, want ErrCOMMTimeout", err)
	}
	if err := WaitSlaveAck(0x9999, 4); !errors.Is(err, ErrCOMMTimeout) {
		t.Fatalf("WaitSlaveAck timeout err = %v, want ErrCOMMTimeout", err)
	}
}

func TestUncachedSharedMailboxValidationAndIO(t *testing.T) {
	bus := newMockSyncBus(16)
	reg.SetTestBus(bus)
	defer reg.SetTestBus(nil)

	// Reject cached SDRAM (0x06xxxxxx), non-SDRAM, unaligned, and out-of-bounds.
	if _, err := NewSharedMailbox(0x06000000, 64); !errors.Is(err, ErrInvalidMailboxAddr) {
		t.Fatalf("cached SDRAM err = %v, want ErrInvalidMailboxAddr", err)
	}
	if _, err := NewSharedMailbox(0x26000004, 64); !errors.Is(err, ErrMailboxUnaligned) {
		t.Fatalf("unaligned err = %v, want ErrMailboxUnaligned", err)
	}
	if _, err := NewSharedMailbox(0x2603FFE0, 64); !errors.Is(err, ErrMailboxOutOfBounds) {
		t.Fatalf("out-of-bounds err = %v, want ErrMailboxOutOfBounds", err)
	}

	mb, err := NewSharedMailbox(0x2603F000, 64)
	if err != nil {
		t.Fatalf("NewSharedMailbox valid: %v", err)
	}
	mb.Write32(0, 0xCAFEBABE)
	mb.Write16(4, 0x1337)
	payload := []byte("CHIBITEN-32X")
	mb.WriteBytes(8, payload)

	if got := mb.Read32(0); got != 0xCAFEBABE {
		t.Fatalf("Read32(0) = 0x%08X, want 0xCAFEBABE", got)
	}
	if got := mb.Read16(4); got != 0x1337 {
		t.Fatalf("Read16(4) = 0x%04X, want 0x1337", got)
	}
	out := make([]byte, len(payload))
	mb.ReadBytes(8, out)
	if !bytes.Equal(out, payload) {
		t.Fatalf("ReadBytes = %q, want %q", out, payload)
	}
}

func TestDREQStreamingKeepsRVZeroAndInvalidatesCachedSDRAM(t *testing.T) {
	bus := newMockSyncBus(64)
	reg.SetTestBus(bus)
	defer reg.SetTestBus(nil)

	// Invalid zero-length transfers fail fast.
	if _, err := DREQStream68kWords(nil, 10); !errors.Is(err, ErrDREQInvalidLength) {
		t.Fatalf("empty DREQStream68kWords err = %v, want ErrDREQInvalidLength", err)
	}
	if _, err := DREQStream68kBytes(nil, 10); !errors.Is(err, ErrDREQInvalidLength) {
		t.Fatalf("empty DREQStream68kBytes err = %v, want ErrDREQInvalidLength", err)
	}

	// Stream bytes from Main-68K into DREQ FIFO and receive into cached SDRAM on SH-2.
	src := []byte{0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF, 0x01, 0x02}
	txSum, err := DREQStream68kBytes(src, 10)
	if err != nil {
		t.Fatalf("DREQStream68kBytes: %v", err)
	}
	if bus.rvEverSet {
		t.Fatal("DREQStream68kBytes must NEVER set RV=1 during gameplay")
	}

	// Receive into cached SDRAM 0x06001000 -> must trigger associative cache purge (0x40000000+).
	rxSum, err := DREQRecvSH2Words(0x06001000, uint16(len(src)/2), 10)
	if err != nil {
		t.Fatalf("DREQRecvSH2Words: %v", err)
	}
	if txSum != rxSum {
		t.Fatalf("DREQ checksum mismatch: tx=0x%04X rx=0x%04X", txSum, rxSum)
	}
	got := bus.sdram[0x1000 : 0x1000+len(src)]
	if !bytes.Equal(got, src) {
		t.Fatalf("SDRAM bytes = % X, want % X", got, src)
	}
	if len(bus.purgeAddrs) != 1 || bus.purgeAddrs[0] != 0x46001000 {
		t.Fatalf("expected 1 associative cache purge at 0x46001000, got %#x", bus.purgeAddrs)
	}

	// Receiving into uncached SDRAM 0x26002000 requires no cache purge.
	bus.purgeAddrs = nil
	words := []uint16{0x0102, 0x0304, 0x0506, 0x0708}
	txW, err := DREQStream68kWords(words, 10)
	if err != nil {
		t.Fatalf("DREQStream68kWords: %v", err)
	}
	rxW, err := DREQRecvSH2Words(0x26002000, uint16(len(words)), 10)
	if err != nil || rxW != txW {
		t.Fatalf("uncached DREQRecvSH2Words = (0x%04X, %v), want (0x%04X, nil)", rxW, err, txW)
	}
	if len(bus.purgeAddrs) != 0 {
		t.Fatalf("unexpected cache purge for uncached destination: %#x", bus.purgeAddrs)
	}
	if bus.rvEverSet {
		t.Fatal("RV must remain 0 throughout all DREQ operations")
	}

	// Timeout when FIFO stays full on 68K side (1st word fills capacity 1, 2nd stalls).
	fullBus := newMockSyncBus(1)
	reg.SetTestBus(fullBus)
	if _, err := DREQStream68kWords([]uint16{0x1234, 0x5678}, 3); !errors.Is(err, ErrDREQTimeout) {
		t.Fatalf("full FIFO err = %v, want ErrDREQTimeout", err)
	}
	if fullBus.rvEverSet {
		t.Fatal("RV must stay 0 even on timeout")
	}
	if (fullBus.dreqCtrl & DREQCtrl68S) != 0 {
		t.Fatal("68S must be cleared on timeout")
	}
	if len(fullBus.fifo) != 0 {
		t.Fatalf("expected FIFO to be flushed on 68S=0 timeout abort, got %d words", len(fullBus.fifo))
	}

	// Timeout when FIFO stays empty on SH-2 side.
	emptyBus := newMockSyncBus(16)
	reg.SetTestBus(emptyBus)
	if _, err := DREQRecvSH2Words(0x26002000, 4, 5); !errors.Is(err, ErrDREQTimeout) {
		t.Fatalf("empty FIFO err = %v, want ErrDREQTimeout", err)
	}
	if emptyBus.emptyReads != 5 {
		t.Fatalf("empty FIFO polls = %d, want 5", emptyBus.emptyReads)
	}
}
