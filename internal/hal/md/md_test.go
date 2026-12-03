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

//go:build !chibiten_md

package md

import (
	"github.com/danicat/chibiten/internal/hal/reg"
	"testing"
	"unsafe"
)

type vdpWrite struct {
	addr uint32
	size uint8
	val  uint32
}

type dmaRecord struct {
	cd        uint8
	srcAddr   uint32
	dstAddr   uint16
	wordCount uint16
	fillMode  bool
	lowWord   uint16
}

type ymWriteRecord struct {
	part uint8
	reg  uint8
	val  uint8
}

type mdTestBus struct {
	vram       [VRAMSize]byte
	cram       [CRAMBytes]byte
	vsram      [VSRAMBytes]byte
	romMem     map[uint32]uint8
	regs       [32]uint8
	vdpStatus  uint16
	ctrlAddr   uint16
	ctrlCD     uint8
	ctrlLatch  bool
	ctrlHi     uint16
	writes     []vdpWrite
	dmaOps     []dmaRecord
	dmaBusyCnt int
	psgWrites  []uint8
	sramCtrl   uint8
	sramMem    [MaxSRAMBytes]byte
	padCtrl    [2]uint8
	padTH      [2]uint8
	padEdgeIdx [2]int
	padEdges   [2][]uint8

	z80BusReq   uint16
	z80Reset    uint16
	z80BusBusy  int
	ymAddrLatch [2]uint8
	ymRegs      [2][256]uint8
	ymWrites    []ymWriteRecord
	ymBusyCnt   int

	nops      int
	vblanks   int
	hvCounter uint16
}

func newMDTestBus() *mdTestBus {
	return &mdTestBus{
		vdpStatus: VDPStatusFIFOEmpty,
		romMem:    make(map[uint32]uint8),
	}
}

func (b *mdTestBus) Read8(addr uint32) uint8 {
	if addr == YM2612Addr0 {
		if b.ymBusyCnt > 0 {
			b.ymBusyCnt--
			return YM2612BusyBit
		}
		if b.ymBusyCnt < 0 {
			return YM2612BusyBit
		}
		return 0
	}
	if addr == Pad1Data || addr == Pad2Data {
		p := 0
		if addr == Pad2Data {
			p = 1
		}
		idx := b.padEdgeIdx[p]
		if idx < len(b.padEdges[p]) {
			b.padEdgeIdx[p] = idx + 1
			return b.padEdges[p][idx]
		}
		return 0x7F
	}
	if addr >= SRAMBase && addr < SRAMBase+MaxSRAMBytes*2 && (addr&1) == 1 {
		if (b.sramCtrl & 0x01) == 0 {
			return 0xFF
		}
		off := (addr - SRAMBase) / 2
		return b.sramMem[off]
	}
	return 0
}

func (b *mdTestBus) Write8(addr uint32, v uint8) {
	b.writes = append(b.writes, vdpWrite{addr: addr, size: 8, val: uint32(v)})
	switch addr {
	case YM2612Addr0:
		b.ymAddrLatch[0] = v
	case YM2612Data0:
		b.ymRegs[0][b.ymAddrLatch[0]] = v
		b.ymWrites = append(b.ymWrites, ymWriteRecord{part: 0, reg: b.ymAddrLatch[0], val: v})
	case YM2612Addr1:
		b.ymAddrLatch[1] = v
	case YM2612Data1:
		b.ymRegs[1][b.ymAddrLatch[1]] = v
		b.ymWrites = append(b.ymWrites, ymWriteRecord{part: 1, reg: b.ymAddrLatch[1], val: v})
	case PSGPort:
		b.psgWrites = append(b.psgWrites, v)
	case SRAMReg:
		b.sramCtrl = v
	case Pad1Ctrl:
		b.padCtrl[0] = v
	case Pad2Ctrl:
		b.padCtrl[1] = v
	case Pad1Data:
		b.padTH[0] = v
	case Pad2Data:
		b.padTH[1] = v
	default:
		if addr >= SRAMBase && addr < SRAMBase+MaxSRAMBytes*2 && (addr&1) == 1 {
			if (b.sramCtrl & 0x03) == 0x01 {
				off := (addr - SRAMBase) / 2
				b.sramMem[off] = v
			}
		}
	}
}

func (b *mdTestBus) Read16(addr uint32) uint16 {
	if addr == VDPControl {
		b.ctrlLatch = false
		if b.dmaBusyCnt > 0 {
			b.dmaBusyCnt--
			return b.vdpStatus | VDPStatusDMABusy
		}
		if b.dmaBusyCnt < 0 {
			return b.vdpStatus | VDPStatusDMABusy
		}
		return b.vdpStatus
	}
	if addr == VDPHVCounter {
		return b.hvCounter
	}
	if addr == Z80BusReq {
		if b.z80BusBusy > 0 {
			b.z80BusBusy--
			return 0x0100
		}
		if (b.z80BusReq & 0x0100) != 0 && (b.z80Reset & 0x0100) != 0 {
			return 0x0000
		}
		return 0x0100
	}
	return 0
}

func (b *mdTestBus) execDMACopy(cd uint8, targetAddr uint16, lowWord uint16) {
	if cd == CDDMACopy && (b.regs[23]&0xC0) == 0xC0 {
		byteLen := uint16(b.regs[19]) | (uint16(b.regs[20]) << 8)
		srcVRAM := uint16(b.regs[21]) | (uint16(b.regs[22]) << 8)
		b.dmaOps = append(b.dmaOps, dmaRecord{
			cd:        cd,
			srcAddr:   uint32(srcVRAM),
			dstAddr:   targetAddr,
			wordCount: byteLen,
			fillMode:  false,
			lowWord:   lowWord,
		})
		inc := uint16(b.regs[15])
		curSrc := srcVRAM
		curDst := targetAddr
		for i := uint16(0); i < byteLen; i++ {
			b.vram[uint32(curDst)] = b.vram[uint32(curSrc)]
			curSrc++
			curDst += inc
		}
		return
	}
	wordLen := uint16(b.regs[19]) | (uint16(b.regs[20]) << 8)
	srcWord := uint32(b.regs[21]) | (uint32(b.regs[22]) << 8) | (uint32(b.regs[23]&0x7F) << 16)
	srcAddr := srcWord << 1
	b.dmaOps = append(b.dmaOps, dmaRecord{
		cd:        cd,
		srcAddr:   srcAddr,
		dstAddr:   targetAddr,
		wordCount: wordLen,
		fillMode:  false,
		lowWord:   lowWord,
	})
	inc := uint16(b.regs[15])
	if inc == 0 {
		inc = 2
	}
	for i := uint32(0); i < uint32(wordLen); i++ {
		hi := b.romMem[srcAddr+i*2]
		lo := b.romMem[srcAddr+i*2+1]
		switch cd {
		case CDDMAVRAM:
			a := uint32(targetAddr) & 0xFFFE
			b.vram[a] = hi
			b.vram[a+1] = lo
		case CDDMACRAM:
			a := uint32(targetAddr) & 0x7E
			b.cram[a] = hi
			b.cram[a+1] = lo
		case CDDMAVSRAM:
			a := uint32(targetAddr) % VSRAMBytes
			b.vsram[a] = hi
			b.vsram[a+1] = lo
		}
		targetAddr += inc
	}
}

func (b *mdTestBus) Write16(addr uint32, v uint16) {
	b.writes = append(b.writes, vdpWrite{addr: addr, size: 16, val: uint32(v)})
	if addr == Z80BusReq {
		b.z80BusReq = v
		return
	}
	if addr == Z80Reset {
		b.z80Reset = v
		return
	}
	if addr == VDPControl {
		if !b.ctrlLatch && (v&0xC000) == 0x8000 {
			regNum := (v >> 8) & 0x1F
			b.regs[regNum] = uint8(v)
			return
		}
		if !b.ctrlLatch {
			b.ctrlHi = v
			b.ctrlLatch = true
			return
		}
		b.ctrlLatch = false
		hi := b.ctrlHi
		lo := v
		cd := uint8(((hi >> 14) & 0x03) | ((lo >> 2) & 0x3C))
		targetAddr := (hi & 0x3FFF) | ((lo & 0x03) << 14)
		b.ctrlCD = cd
		b.ctrlAddr = targetAddr
		if (lo&0x0080) != 0 && (b.regs[23]&0xC0) != 0x80 {
			b.execDMACopy(cd, targetAddr, lo)
		}
		return
	}
	if addr == VDPData {
		if (b.ctrlCD&0x20) != 0 && (b.regs[23]&0xC0) == 0x80 {
			fillLen := uint16(b.regs[19]) | (uint16(b.regs[20]) << 8)
			b.dmaOps = append(b.dmaOps, dmaRecord{
				cd:        b.ctrlCD,
				dstAddr:   b.ctrlAddr,
				wordCount: fillLen,
				fillMode:  true,
			})
			a := uint32(b.ctrlAddr) & 0xFFFE
			b.vram[a] = uint8(v >> 8)
			b.vram[a+1] = uint8(v)
			fillByte := uint8(v >> 8)
			inc := uint16(b.regs[15])
			cur := b.ctrlAddr
			for i := uint16(0); i < fillLen; i++ {
				cur += inc
				b.vram[uint32(cur^1)] = fillByte
			}
			b.ctrlCD = 0
			return
		}
		inc := uint16(b.regs[15])
		if inc == 0 {
			inc = 2
		}
		switch b.ctrlCD {
		case CDVRAMWrite:
			a := uint32(b.ctrlAddr) & 0xFFFE
			b.vram[a] = uint8(v >> 8)
			b.vram[a+1] = uint8(v)
		case CDCRAMWrite:
			a := uint32(b.ctrlAddr) & 0x7E
			b.cram[a] = uint8(v >> 8)
			b.cram[a+1] = uint8(v)
		case CDVSRAMWrite:
			a := uint32(b.ctrlAddr) % VSRAMBytes
			b.vsram[a] = uint8(v >> 8)
			b.vsram[a+1] = uint8(v)
		}
		b.ctrlAddr += inc
	}
}

func (b *mdTestBus) Read32(addr uint32) uint32 {
	return 0
}

func (b *mdTestBus) Write32(addr uint32, v uint32) {
	b.writes = append(b.writes, vdpWrite{addr: addr, size: 32, val: v})
	if addr == VDPControl {
		hi := uint16(v >> 16)
		lo := uint16(v)
		if !b.ctrlLatch && (hi&0xC000) == 0x8000 {
			b.Write16(VDPControl, hi)
			b.Write16(VDPControl, lo)
			return
		}
		b.ctrlLatch = false
		cd := uint8(((hi >> 14) & 0x03) | ((lo >> 2) & 0x3C))
		targetAddr := (hi & 0x3FFF) | ((lo & 0x03) << 14)
		b.ctrlCD = cd
		b.ctrlAddr = targetAddr
		return
	}
	if addr == VDPData {
		b.Write16(VDPData, uint16(v>>16))
		b.Write16(VDPData, uint16(v))
	}
}

func (b *mdTestBus) Nop() {
	b.nops++
}

func (b *mdTestBus) DisableInterrupts() {}
func (b *mdTestBus) EnableInterrupts()  {}
func (b *mdTestBus) WaitVBlank()        { b.vblanks++ }

func TestVRAMNonOverlappingLayoutConstants(t *testing.T) {
	if VRAMTilesBase != 0x0000 || VRAMTilesEnd != 0xBFFF || MaxTiles != 1536 {
		t.Fatalf("invalid tiles VRAM layout")
	}
	if VRAMPlaneABase != 0xC000 || VDPReg2PlaneA != 0x30 || (uint16(VDPReg2PlaneA)<<10) != VRAMPlaneABase {
		t.Fatalf("Plane A layout mismatch")
	}
	if VRAMWindowBase != 0xD000 || VDPReg3Window != 0x34 || (uint16(VDPReg3Window)<<10) != VRAMWindowBase {
		t.Fatalf("Window layout mismatch")
	}
	if VRAMPlaneBBase != 0xE000 || VDPReg4PlaneB != 0x07 || (uint16(VDPReg4PlaneB)<<13) != VRAMPlaneBBase {
		t.Fatalf("Plane B layout mismatch")
	}
	if VRAMSATBase != 0xF000 || VDPReg5SAT != 0x78 || (uint16(VDPReg5SAT)<<9) != VRAMSATBase {
		t.Fatalf("SAT layout mismatch")
	}
	if VRAMHScrollBase != 0xFC00 || VDPReg13HScroll != 0x3F || (uint16(VDPReg13HScroll)<<10) != VRAMHScrollBase {
		t.Fatalf("HScroll layout mismatch")
	}
	// Verify zero overlap across all regions.
	if uint32(VRAMTilesEnd)+1 != uint32(VRAMPlaneABase) {
		t.Fatalf("Tiles and Plane A not contiguous/non-overlapping")
	}
	if VRAMPlaneABase+VRAMPlaneASize != VRAMWindowBase {
		t.Fatalf("Plane A and Window overlap")
	}
	if VRAMWindowBase+VRAMWindowSize != VRAMPlaneBBase {
		t.Fatalf("Window and Plane B overlap")
	}
	if VRAMPlaneBBase+VRAMPlaneBSize != VRAMSATBase {
		t.Fatalf("Plane B and SAT overlap")
	}
	if VRAMSATBase+VRAMSATSize > VRAMHScrollBase {
		t.Fatalf("SAT and HScroll overlap")
	}
}

func TestVDPInitCommandsAndUploads(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	if cmd := VRAMWriteCmd(0xC000); cmd != 0x40000003 {
		t.Fatalf("VRAMWriteCmd(0xC000) got 0x%08x, want 0x40000003", cmd)
	}
	if cmd := CRAMWriteCmd(0x0002); cmd != 0xC0020000 {
		t.Fatalf("CRAMWriteCmd(0x0002) got 0x%08x, want 0xC0020000", cmd)
	}
	if cmd := VSRAMWriteCmd(0x0000); cmd != 0x40000010 {
		t.Fatalf("VSRAMWriteCmd(0x0000) got 0x%08x, want 0x40000010", cmd)
	}

	InitVDP()
	if bus.regs[0] != 0x04 || bus.regs[1] != 0x74 || bus.regs[2] != 0x30 ||
		bus.regs[3] != 0x34 || bus.regs[4] != 0x07 || bus.regs[5] != 0x78 ||
		bus.regs[12] != 0x81 || bus.regs[13] != 0x3F || bus.regs[15] != 0x02 ||
		bus.regs[16] != 0x01 {
		t.Fatalf("unexpected VDP init regs: %#v", bus.regs[:19])
	}

	SetCRAMColor(1, 3, PackBGR333(7, 4, 2))
	wantCRAM := (uint16(2) << 9) | (uint16(4) << 5) | (uint16(7) << 1)
	cramOff := (1*16 + 3) * 2
	gotCRAM := (uint16(bus.cram[cramOff]) << 8) | uint16(bus.cram[cramOff+1])
	if gotCRAM != wantCRAM {
		t.Fatalf("CRAM color got 0x%04x, want 0x%04x", gotCRAM, wantCRAM)
	}

	var tile [32]byte
	tile[0] = 0x12
	tile[31] = 0xFE
	UploadTile(1, &tile)
	if bus.vram[32] != 0x12 || bus.vram[63] != 0xFE {
		t.Fatalf("tile 1 upload mismatch: [32]=0x%02x [63]=0x%02x", bus.vram[32], bus.vram[63])
	}

	cell := PackCell(1, 2, true, false, true)
	SetPlaneCell(VRAMPlaneABase, 5, 3, cell)
	planeOff := VRAMPlaneABase + (3*64+5)*2
	gotCell := (uint16(bus.vram[planeOff]) << 8) | uint16(bus.vram[planeOff+1])
	if gotCell != cell {
		t.Fatalf("Plane A cell got 0x%04x, want 0x%04x", gotCell, cell)
	}

	SetHScrollFull(-16, 8)
	if got := int16((uint16(bus.vram[VRAMHScrollBase]) << 8) | uint16(bus.vram[VRAMHScrollBase+1])); got != -16 {
		t.Fatalf("Plane A HScroll got %d, want -16", got)
	}
	if got := int16((uint16(bus.vram[VRAMHScrollBase+2]) << 8) | uint16(bus.vram[VRAMHScrollBase+3])); got != 8 {
		t.Fatalf("Plane B HScroll got %d, want 8", got)
	}

	SetVScrollFull(12, -4)
	if got := int16((uint16(bus.vsram[0]) << 8) | uint16(bus.vsram[1])); got != 12 {
		t.Fatalf("Plane A VScroll got %d, want 12", got)
	}
	if got := int16((uint16(bus.vsram[2]) << 8) | uint16(bus.vsram[3])); got != -4 {
		t.Fatalf("Plane B VScroll got %d, want -4", got)
	}

	SetWindow(true, 10, false, 3)
	if bus.regs[17] != 0x8A || bus.regs[18] != 0x03 {
		t.Fatalf("Window regs got R17=0x%02x R18=0x%02x, want 0x8A 0x03", bus.regs[17], bus.regs[18])
	}

	var sat [MaxSprites]SATEntry
	sat[0] = SATEntry{Y: 228, SizeLink: 0x0500, Attr: cell, X: 200}
	UploadSAT(&sat, 1)
	if bus.vram[VRAMSATBase] != 0 || bus.vram[VRAMSATBase+1] != 228 {
		t.Fatalf("SAT upload mismatch")
	}

	WaitVBlank()
	if bus.vblanks != 1 {
		t.Fatalf("WaitVBlank did not call bus")
	}

	// Tile 0 upload must fail fast.
	func() {
		defer func() {
			if recover() == nil {
				t.Fatalf("UploadTile(0) did not panic")
			}
		}()
		UploadTile(0, &tile)
	}()
}

func TestPad3And6ButtonPolling(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	InitPads()
	if bus.padCtrl[0] != 0x40 || bus.padCtrl[1] != 0x40 {
		t.Fatalf("InitPads did not set 0x40")
	}

	// 6-button pad pressing Up, A, C, Start, X, Mode.
	bus.padEdges[0] = []uint8{
		0x02, // Edge 1 (TH=0): Start(bit5=0), A(bit4=0), 00, Down(1), Up(0) -> 0x02
		0x1E, // Edge 2 (TH=1): C(bit5=0), B(1), R(1), L(1), D(1), U(0) -> 0x1E
		0x00, // Edge 3
		0x3F, // Edge 4
		0x00, // Edge 5: lower nibble 0x0 -> 6-button candidate
		0x33, // Edge 6: Mode(bit3=0), X(bit2=0), Y(1), Z(1) -> 0x33
		0x0F, // Edge 7: lower nibble 0xF -> 6-button confirmed
	}
	mask, six, conn := ReadPad(0)
	if !conn || !six {
		t.Fatalf("expected connected 6-button pad, got conn=%v six=%v", conn, six)
	}
	want := PadUp | PadA | PadC | PadStart | PadX | PadMode
	if mask != want {
		t.Fatalf("6-button mask got 0x%04x, want 0x%04x", mask, want)
	}

	// 3-button pad pressing Right and B (edge 5/7 do not return 0x0/0xF).
	bus.padEdgeIdx[1] = 0
	bus.padEdges[1] = []uint8{
		0x33, // Edge 1: bits 3..2 == 00, Start=1, A=1, Down=1, Up=1
		0x27, // Edge 2: C=1, B=0, Right=0, Left=1, Down=1, Up=1 -> 0b100111 = 0x27
		0x33,
		0x3F,
		0x33, // Edge 5 != 0x0
		0x00, // Edge 6 ignored since not 6-button
		0x33, // Edge 7 != 0xF
	}
	mask2, six2, conn2 := ReadPad(1)
	if !conn2 || six2 {
		t.Fatalf("expected connected 3-button pad, got conn=%v six=%v", conn2, six2)
	}
	if mask2 != (PadRight | PadB) {
		t.Fatalf("3-button mask got 0x%04x, want 0x%04x", mask2, PadRight|PadB)
	}
}

func TestPSGAndSRAM(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	SilencePSG()
	SetPSGTone(1, 0x1AB, 0x04)
	SetPSGNoise(0x05, 0x02)

	wantPSG := []uint8{
		0x9F, 0xBF, 0xDF, 0xFF, // Silence
		0xAB, 0x1A, 0xB4, // Ch1 tone 0x1AB atten 4
		0xE5, 0xF2, // Noise mode 5 atten 2
	}
	if len(bus.psgWrites) != len(wantPSG) {
		t.Fatalf("PSG write count got %d, want %d", len(bus.psgWrites), len(wantPSG))
	}
	for i, w := range wantPSG {
		if bus.psgWrites[i] != w {
			t.Fatalf("PSG[%d] got 0x%02x, want 0x%02x", i, bus.psgWrites[i], w)
		}
	}

	payload := []byte("CHIB")
	WriteSRAM(4, payload)
	if bus.sramCtrl != 0x00 {
		t.Fatalf("SRAM was not locked after WriteSRAM")
	}
	var out [4]byte
	ReadSRAM(4, out[:])
	if bus.sramCtrl != 0x00 {
		t.Fatalf("SRAM was not locked after ReadSRAM")
	}
	if string(out[:]) != "CHIB" {
		t.Fatalf("SRAM readback got %q, want CHIB", string(out[:]))
	}
}

func TestSRAMSizeOddStrideAndBounds(t *testing.T) {
	if SRAMSize != 0x8000 || SRAMSize > MaxSRAMBytes {
		t.Fatalf("unexpected SRAMSize=0x%X (MaxSRAMBytes=0x%X)", SRAMSize, MaxSRAMBytes)
	}

	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	tailOff := SRAMSize - 4
	want := []byte{0x56, 0x41, 0x4C, 0x33}
	WriteSRAM(tailOff, want)
	if bus.sramCtrl != 0x00 {
		t.Fatalf("SRAM ctrl not locked after WriteSRAM: 0x%02X", bus.sramCtrl)
	}
	for i, b := range want {
		if bus.sramMem[tailOff+uint32(i)] != b {
			t.Fatalf("bus.sramMem[%d] = 0x%02X, want 0x%02X", tailOff+uint32(i), bus.sramMem[tailOff+uint32(i)], b)
		}
	}
	// Verify odd-byte 68000 bus stride (0x200001 + offset*2).
	lastWrite := bus.writes[len(bus.writes)-2]
	if lastWrite.addr != SRAMBase+(tailOff+3)*2 {
		t.Fatalf("last SRAM byte write addr = 0x%X, want 0x%X", lastWrite.addr, SRAMBase+(tailOff+3)*2)
	}

	var got [4]byte
	ReadSRAM(tailOff, got[:])
	if string(got[:]) != string(want) {
		t.Fatalf("ReadSRAM tail got %x, want %x", got, want)
	}

	// Zero-length transfers at capacity end are valid no-ops.
	ReadSRAM(MaxSRAMBytes, nil)
	WriteSRAM(MaxSRAMBytes, nil)

	// Out-of-bounds SRAM transfers must fail fast.
	for _, fn := range []func(){
		func() { ReadSRAM(MaxSRAMBytes, got[:1]) },
		func() { WriteSRAM(MaxSRAMBytes-1, want[:2]) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on out-of-bounds SRAM transfer")
				}
			}()
			fn()
		}()
	}
}

func TestVDPCellRowHScroll(t *testing.T) {
	if ScreenCellRows != 28 || VDPReg11CellH != 0x02 {
		t.Fatalf("unexpected cell-row constants: rows=%d reg11=0x%02X", ScreenCellRows, VDPReg11CellH)
	}
	if uint16(ScreenCellRows)*32 > VRAMHScrollSize {
		t.Fatalf("28 cell rows exceed 1 KB HScroll table")
	}

	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	InitVDP()
	if bus.regs[11] != VDPReg11FullScroll {
		t.Fatalf("InitVDP Reg 11 = 0x%02X, want 0x00", bus.regs[11])
	}

	SetHScrollMode(VDPReg11CellH)
	if bus.regs[11] != VDPReg11CellH {
		t.Fatalf("Reg 11 = 0x%02X, want 0x02", bus.regs[11])
	}

	var table [ScreenCellRows][2]int16
	for r := 0; r < ScreenCellRows; r++ {
		table[r][0] = int16(r*3 - 10)
		table[r][1] = int16(-r * 5)
	}
	WriteHScrollCells(&table)

	for r := 0; r < ScreenCellRows; r++ {
		off := int(VRAMHScrollBase) + r*32
		gotA := int16((uint16(bus.vram[off]) << 8) | uint16(bus.vram[off+1]))
		gotB := int16((uint16(bus.vram[off+2]) << 8) | uint16(bus.vram[off+3]))
		if gotA != table[r][0] || gotB != table[r][1] {
			t.Fatalf("row %d HScroll got (%d,%d), want (%d,%d)", r, gotA, gotB, table[r][0], table[r][1])
		}
		// Intermediate line slots inside the 32-byte stride remain untouched.
		if bus.vram[off+4] != 0 || bus.vram[off+5] != 0 {
			t.Fatalf("row %d wrote unexpected intermediate scanline entry", r)
		}
	}

	SetHScrollCell(27, 42, -99)
	off27 := int(VRAMHScrollBase) + 27*32
	if gotA := int16((uint16(bus.vram[off27]) << 8) | uint16(bus.vram[off27+1])); gotA != 42 {
		t.Fatalf("row 27 Plane A got %d, want 42", gotA)
	}
	if gotB := int16((uint16(bus.vram[off27+2]) << 8) | uint16(bus.vram[off27+3])); gotB != -99 {
		t.Fatalf("row 27 Plane B got %d, want -99", gotB)
	}

	SetHScrollMode(VDPReg11FullScroll)
	if bus.regs[11] != VDPReg11FullScroll {
		t.Fatalf("Reg 11 did not revert to 0x00: 0x%02X", bus.regs[11])
	}

	for _, bad := range []func(){
		func() { SetHScrollMode(0x01) },
		func() { SetHScrollMode(0x08) },
		func() { SetHScrollCell(28, 0, 0) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid cell HScroll call")
				}
			}()
			bad()
		}()
	}
}

func TestWriteHScrollCellsAutoInc32(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	var table [ScreenCellRows][2]int16
	for r := 0; r < ScreenCellRows; r++ {
		table[r][0] = int16(r + 10)
		table[r][1] = int16(-r - 1)
	}

	bus.writes = nil
	WriteHScrollCells(&table)

	if bus.regs[15] != VDPReg15AutoInc2 {
		t.Fatalf("Reg 15 not restored to 2 after WriteHScrollCells: got %d", bus.regs[15])
	}

	vramCmdCount := 0
	sawInc32 := false
	for _, w := range bus.writes {
		if w.addr == VDPControl && w.size == 32 {
			vramCmdCount++
		}
		if w.addr == VDPControl && w.size == 16 && w.val == 0x8F20 {
			sawInc32 = true
		}
	}
	if !sawInc32 {
		t.Fatalf("WriteHScrollCells did not set VDPRegWrite(15, 32)")
	}
	if vramCmdCount != 2 {
		t.Fatalf("WriteHScrollCells issued %d 32-bit VDPControl cmds, want 2", vramCmdCount)
	}
}

func TestVDPDMA128KBSplitVRAMAndCRAM(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	// Populate source data spanning 128 KB boundary at 0x020000: [0x01FFF0, 0x020030) (32 words = 64 bytes).
	src := uint32(0x01FFF0)
	words := uint16(32)
	for i := uint32(0); i < uint32(words)*2; i++ {
		bus.romMem[src+i] = uint8(0x10 + i)
	}

	// Set non-default Reg 15 to verify DMA restores Reg 15 = 2.
	VDPRegWrite(15, 32)
	DMACopyVRAM(src, 0x1000, words)

	if bus.regs[15] != 2 {
		t.Fatalf("Reg 15 not restored to 2 after DMACopyVRAM: got %d", bus.regs[15])
	}
	if len(bus.dmaOps) != 2 {
		t.Fatalf("expected 2 split DMA transfers across 0x020000 boundary, got %d", len(bus.dmaOps))
	}
	if bus.dmaOps[0].srcAddr != 0x01FFF0 || bus.dmaOps[0].wordCount != 8 || bus.dmaOps[0].dstAddr != 0x1000 {
		t.Fatalf("chunk 0 mismatch: %+v", bus.dmaOps[0])
	}
	if bus.dmaOps[1].srcAddr != 0x020000 || bus.dmaOps[1].wordCount != 24 || bus.dmaOps[1].dstAddr != 0x1010 {
		t.Fatalf("chunk 1 mismatch: %+v", bus.dmaOps[1])
	}
	for i, op := range bus.dmaOps {
		if (op.lowWord & 0x0080) == 0 {
			t.Fatalf("chunk %d trigger word 0x%04X missing DMA bit 7 (0x0080)", i, op.lowWord)
		}
		startBank := op.srcAddr &^ 0x1FFFF
		endBank := (op.srcAddr + uint32(op.wordCount)*2 - 1) &^ 0x1FFFF
		if startBank != endBank {
			t.Fatalf("chunk %d crosses 128 KB boundary: 0x%X..0x%X", i, op.srcAddr, op.srcAddr+uint32(op.wordCount)*2-1)
		}
	}
	for i := uint32(0); i < uint32(words)*2; i++ {
		if bus.vram[0x1000+i] != uint8(0x10+i) {
			t.Fatalf("VRAM[0x%X] = 0x%02X, want 0x%02X", 0x1000+i, bus.vram[0x1000+i], uint8(0x10+i))
		}
	}

	// Exact end at 0x020000 must stay a single DMA without extra split.
	bus.dmaOps = nil
	DMACopyVRAM(0x01FFE0, 0x2000, 16)
	if len(bus.dmaOps) != 1 || bus.dmaOps[0].wordCount != 16 {
		t.Fatalf("expected 1 DMA op ending at 0x020000, got %+v", bus.dmaOps)
	}

	// CRAM DMA crossing 128 KB boundary (4 colors at 0x01FFFC..0x020004).
	bus.dmaOps = nil
	cramSrc := uint32(0x01FFFC)
	for i := uint32(0); i < 8; i++ {
		bus.romMem[cramSrc+i] = uint8(0x22 + i)
	}
	DMACopyCRAM(cramSrc, 16, 4)
	if len(bus.dmaOps) != 2 {
		t.Fatalf("expected 2 split CRAM DMA ops, got %d", len(bus.dmaOps))
	}
	if bus.dmaOps[0].cd != CDDMACRAM || bus.dmaOps[0].dstAddr != 32 || bus.dmaOps[0].wordCount != 2 {
		t.Fatalf("CRAM chunk 0 mismatch: %+v", bus.dmaOps[0])
	}
	if bus.dmaOps[1].cd != CDDMACRAM || bus.dmaOps[1].dstAddr != 36 || bus.dmaOps[1].wordCount != 2 {
		t.Fatalf("CRAM chunk 1 mismatch: %+v", bus.dmaOps[1])
	}
	for i := uint32(0); i < 8; i++ {
		if bus.cram[32+i] != uint8(0x22+i) {
			t.Fatalf("CRAM[%d] = 0x%02X, want 0x%02X", 32+i, bus.cram[32+i], uint8(0x22+i))
		}
	}

	// Unaligned and out-of-bounds DMA calls must fail fast.
	for _, bad := range []func(){
		func() { DMACopyVRAM(0x010001, 0x1000, 4) },
		func() { DMACopyVRAM(0x010000, 0x1001, 4) },
		func() { DMACopyVRAM(0x010000, 0xFFF0, 16) },
		func() { DMACopyCRAM(0x010001, 0, 4) },
		func() { DMACopyCRAM(0x010000, 62, 4) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid DMA args")
				}
			}()
			bad()
		}()
	}
}

func TestVDPDMAFillAndBusyPoll(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	bus.dmaBusyCnt = 4
	DMAFillVRAM(0x4000, 0xA5, 128)
	if bus.dmaBusyCnt != 0 {
		t.Fatalf("DMAFillVRAM did not poll VDP busy bit until clear: remain=%d", bus.dmaBusyCnt)
	}
	if bus.regs[15] != 2 {
		t.Fatalf("Reg 15 not restored to 2 after DMAFillVRAM: got %d", bus.regs[15])
	}
	for i := uint32(0); i < 128; i++ {
		if bus.vram[0x4000+i] != 0xA5 {
			t.Fatalf("VRAM[0x%X] = 0x%02X, want 0xA5", 0x4000+i, bus.vram[0x4000+i])
		}
	}
	if bus.vram[0x4080] != 0 {
		t.Fatalf("DMAFillVRAM overflowed past byteCount: VRAM[0x4080]=0x%02X", bus.vram[0x4080])
	}

	// Stuck DMA busy bit must fail fast within bounded polls.
	bus.dmaBusyCnt = -1
	func() {
		defer func() {
			if recover() == nil {
				t.Fatalf("expected panic when DMA busy bit remains stuck")
			}
		}()
		DMAFillVRAM(0x4000, 0x55, 16)
	}()
}

func TestYM2612DriverAndZ80Bus(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	bus.ymBusyCnt = 3
	bus.z80BusBusy = 2

	patch := FMPatch{
		ALG: 4,
		FB:  5,
		PAN: YM2612PanBoth,
		Ops: [4]FMOperator{
			{DT: 1, MUL: 2, TL: 24, RS: 1, AR: 31, AM: 0, D1R: 10, D2R: 3, D1L: 4, RR: 7, SSG: 0},
			{DT: 0, MUL: 1, TL: 8, RS: 0, AR: 28, AM: 1, D1R: 8, D2R: 2, D1L: 2, RR: 6, SSG: 0},
			{DT: 3, MUL: 4, TL: 30, RS: 2, AR: 25, AM: 0, D1R: 12, D2R: 4, D1L: 5, RR: 8, SSG: 2},
			{DT: 2, MUL: 1, TL: 4, RS: 1, AR: 30, AM: 0, D1R: 6, D2R: 1, D1L: 1, RR: 5, SSG: 0},
		},
	}

	// Test Part 2 channel (ch 4 -> part 1, chOff 1, chHw 5).
	YM2612LoadPatch(4, &patch)
	if bus.z80BusReq != 0x0000 {
		t.Fatalf("Z80 bus not released after YM2612LoadPatch: 0x%04X", bus.z80BusReq)
	}
	if bus.ymRegs[1][0xB1] != ((5<<3)|4) || bus.ymRegs[1][0xB5] != YM2612PanBoth {
		t.Fatalf("unexpected Part 2 FB/ALG or PAN: B1=0x%02X B5=0x%02X", bus.ymRegs[1][0xB1], bus.ymRegs[1][0xB5])
	}
	// Verify logical Op1..Op4 slot mapping (+0, +8, +4, +12) on chOff=1.
	if bus.ymRegs[1][0x41] != 24 || bus.ymRegs[1][0x49] != 8 || bus.ymRegs[1][0x45] != 30 || bus.ymRegs[1][0x4D] != 4 {
		t.Fatalf("unexpected Op1..Op4 TL mapping: 41=%d 49=%d 45=%d 4D=%d",
			bus.ymRegs[1][0x41], bus.ymRegs[1][0x49], bus.ymRegs[1][0x45], bus.ymRegs[1][0x4D])
	}
	if bus.ymRegs[1][0x31] != ((1<<4)|2) || bus.ymRegs[1][0x69] != ((1<<7)|8) || bus.ymRegs[1][0x95] != 2 {
		t.Fatalf("unexpected operator registers on Part 2")
	}

	// Verify 0xA4 is written before 0xA0 on YM2612SetFreq.
	bus.ymWrites = nil
	YM2612SetFreq(4, 4, 0x43B)
	if len(bus.ymWrites) != 2 || bus.ymWrites[0].part != 1 || bus.ymWrites[0].reg != 0xA5 || bus.ymWrites[1].reg != 0xA1 {
		t.Fatalf("YM2612SetFreq order/part mismatch: %+v", bus.ymWrites)
	}
	if bus.ymWrites[0].val != ((4<<3)|0x04) || bus.ymWrites[1].val != 0x3B {
		t.Fatalf("YM2612SetFreq values mismatch: %+v", bus.ymWrites)
	}

	YM2612KeyOn(4)
	if bus.ymRegs[0][0x28] != 0xF5 {
		t.Fatalf("YM2612KeyOn(4) reg 0x28 = 0x%02X, want 0xF5", bus.ymRegs[0][0x28])
	}
	YM2612KeyOff(4)
	if bus.ymRegs[0][0x28] != 0x05 {
		t.Fatalf("YM2612KeyOff(4) reg 0x28 = 0x%02X, want 0x05", bus.ymRegs[0][0x28])
	}

	// Part 1 channel 1 key-on/off + silence all.
	YM2612LoadPatch(1, &patch)
	YM2612KeyOn(1)
	if bus.ymRegs[0][0x28] != 0xF1 {
		t.Fatalf("YM2612KeyOn(1) reg 0x28 = 0x%02X, want 0xF1", bus.ymRegs[0][0x28])
	}
	YM2612SilenceAll()
	if bus.ymRegs[0][0x41] != 0x7F || bus.ymRegs[1][0x4D] != 0x7F || bus.ymRegs[0][0xB4] != 0x00 {
		t.Fatalf("YM2612SilenceAll did not mute all operators/pan")
	}

	// Stuck YM2612 busy bit must fail fast within bounded polls.
	bus.ymBusyCnt = -1
	func() {
		defer func() {
			if recover() == nil {
				t.Fatalf("expected panic when YM2612Wait times out")
			}
		}()
		YM2612Wait()
	}()
	bus.ymBusyCnt = 0

	// Invalid channel/op/patch must fail fast.
	for _, bad := range []func(){
		func() { YM2612LoadPatch(6, &patch) },
		func() { YM2612LoadPatch(0, nil) },
		func() { YM2612SetOpTL(0, 4, 0) },
		func() { YM2612KeyOn(6) },
		func() { YM2612UnlockBus() },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid YM2612 argument")
				}
			}()
			bad()
		}()
	}

	// YM2612LockBus acquires Z80 bus once across batched writes and releases on final UnlockBus.
	bus.writes = nil
	YM2612LockBus()
	YM2612LockBus()
	YM2612LoadPatch(0, &patch)
	YM2612SetFreq(0, 4, 0x29A)
	YM2612KeyOn(0)
	if bus.z80BusReq != 0x0100 {
		t.Fatalf("Z80 bus released early while lock held: 0x%04X", bus.z80BusReq)
	}
	YM2612UnlockBus()
	if bus.z80BusReq != 0x0100 {
		t.Fatalf("Z80 bus released early on nested unlock: 0x%04X", bus.z80BusReq)
	}
	YM2612UnlockBus()
	if bus.z80BusReq != 0x0000 {
		t.Fatalf("Z80 bus not released on final unlock: 0x%04X", bus.z80BusReq)
	}
	busReqWrites := 0
	for _, w := range bus.writes {
		if w.addr == Z80BusReq {
			busReqWrites++
		}
	}
	if busReqWrites != 2 {
		t.Fatalf("expected exactly 2 Z80BusReq writes (acquire + release) under lock, got %d", busReqWrites)
	}
}

var testDMABytesBuf [64]byte

func TestExtendedVDPLayoutMapScrollHighlightFadeAndBytesDMA(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)

	InitVDP()
	defer ResetVRAMLayout()

	// Default budget remains 1536 before SetVRAMLayout.
	if ActiveMaxTiles() != MaxTiles {
		t.Fatalf("ActiveMaxTiles() = %d, want %d", ActiveMaxTiles(), MaxTiles)
	}

	const (
		testPlaneWBase  uint16 = 0xB000
		testPlaneABase  uint16 = 0xC000
		testPlaneBBase  uint16 = 0xE000
		testSATBase     uint16 = 0xF800
		testHScrollBase uint16 = 0xFC00
	)

	// Configure custom H40 VRAM layout.
	SetVRAMLayout(testPlaneABase, testPlaneBBase, testPlaneWBase, testSATBase, testHScrollBase)
	if ActiveMaxTiles() != MaxVRAMTiles {
		t.Fatalf("ActiveMaxTiles() = %d, want %d", ActiveMaxTiles(), MaxVRAMTiles)
	}
	if bus.regs[2] != 0x30 || bus.regs[3] != 0x2C || bus.regs[4] != 0x07 || bus.regs[5] != 0x7C || bus.regs[13] != 0x3F {
		t.Fatalf("unexpected custom VDP layout regs: R2=0x%02X R3=0x%02X R4=0x%02X R5=0x%02X R13=0x%02X",
			bus.regs[2], bus.regs[3], bus.regs[4], bus.regs[5], bus.regs[13])
	}

	// Tile indices 1536..2047 work when configured.
	var tile [32]byte
	tile[0] = 0xAB
	UploadTile(1700, &tile)
	if bus.vram[1700*32] != 0xAB {
		t.Fatalf("UploadTile(1700) did not write to VRAM")
	}
	cell := PackCell(2047, 3, true, false, true)
	if (cell & 0x07FF) != 2047 {
		t.Fatalf("PackCell(2047) = 0x%04X", cell)
	}

	// VDPMapHLine, VDPMapVLine (auto-inc 128), and VDPMapFillRect on custom Window (0xB000).
	hTiles := []uint16{0x0101, 0x0102, 0x0103}
	VDPMapHLine(testPlaneWBase, hTiles, 2, 1, 3)
	for i := uint16(0); i < 3; i++ {
		off := int(testPlaneWBase) + ((1*64 + 2 + int(i)) * 2)
		got := (uint16(bus.vram[off]) << 8) | uint16(bus.vram[off+1])
		if got != hTiles[i] {
			t.Fatalf("VDPMapHLine[%d] = 0x%04X, want 0x%04X", i, got, hTiles[i])
		}
	}

	bus.writes = nil
	vTiles := []uint16{0x0201, 0x0202, 0x0203, 0x0204}
	VDPMapVLine(testPlaneABase, vTiles, 5, 2, 4)
	sawInc128 := false
	for _, w := range bus.writes {
		if w.addr == VDPControl && w.size == 16 && w.val == 0x8F80 {
			sawInc128 = true
			break
		}
	}
	if !sawInc128 {
		t.Fatalf("VDPMapVLine did not set VDP Reg 15 = 128")
	}
	if bus.regs[15] != VDPReg15AutoInc2 {
		t.Fatalf("VDPMapVLine did not restore Reg 15 = 2, got %d", bus.regs[15])
	}
	for i := uint16(0); i < 4; i++ {
		off := int(testPlaneABase) + (((2 + int(i)) * 64 + 5) * 2)
		got := (uint16(bus.vram[off]) << 8) | uint16(bus.vram[off+1])
		if got != vTiles[i] {
			t.Fatalf("VDPMapVLine[%d] = 0x%04X, want 0x%04X", i, got, vTiles[i])
		}
	}

	VDPMapFillRect(testPlaneBBase, 0x0010, 1, 1, 3, 2, 1)
	for yy := 0; yy < 2; yy++ {
		for xx := 0; xx < 3; xx++ {
			off := int(testPlaneBBase) + (((1+yy)*64 + 1 + xx) * 2)
			got := (uint16(bus.vram[off]) << 8) | uint16(bus.vram[off+1])
			want := uint16(0x0010 + yy*3 + xx)
			if got != want {
				t.Fatalf("VDPMapFillRect(%d,%d) = 0x%04X, want 0x%04X", xx, yy, got, want)
			}
		}
	}

	// Scroll modes (224-line HScroll + 2-tile VScroll) and Highlight/Shadow.
	VDPSetScrollMode(HScrollLine, VScroll2Tile)
	if bus.regs[11] != 0x07 {
		t.Fatalf("Reg 11 = 0x%02X, want 0x07", bus.regs[11])
	}
	var lineHS [ScreenHeight][2]int16
	lineHS[0] = [2]int16{-4, 8}
	lineHS[223] = [2]int16{12, -16}
	WriteHScrollTable(&lineHS)
	if got := int16((uint16(bus.vram[testHScrollBase+223*4]) << 8) | uint16(bus.vram[testHScrollBase+223*4+1])); got != 12 {
		t.Fatalf("line 223 HScroll A = %d, want 12", got)
	}

	var colVS [VScrollColumns][2]int16
	colVS[19] = [2]int16{7, -9}
	WriteVScrollColumns(&colVS)
	if got := int16((uint16(bus.vsram[19*4+2]) << 8) | uint16(bus.vsram[19*4+3])); got != -9 {
		t.Fatalf("col 19 VScroll B = %d, want -9", got)
	}

	VDPSetHighlightShadow(true)
	if bus.regs[12] != 0x89 {
		t.Fatalf("Reg 12 with Highlight/Shadow = 0x%02X, want 0x89", bus.regs[12])
	}
	VDPSetHighlightShadow(false)
	if bus.regs[12] != 0x81 {
		t.Fatalf("Reg 12 without Highlight/Shadow = 0x%02X, want 0x81", bus.regs[12])
	}

	// BGR333 fade helpers.
	if got := VDPFadeInterpolate(PackBGR333(0, 0, 0), PackBGR333(7, 7, 7), 8, 16); got != PackBGR333(3, 3, 3) {
		t.Fatalf("VDPFadeInterpolate midpoint = 0x%04X, want 0x%04X", got, PackBGR333(3, 3, 3))
	}
	var srcPal, dstPal [CRAMColors]uint16
	srcPal[0] = PackBGR333(0, 0, 0)
	dstPal[0] = PackBGR333(7, 3, 1)
	var fade VDPFadeState
	fade.Start(&srcPal, &dstPal, 1)
	for step := 0; step < 7; step++ {
		if st := fade.Step(); st != FadeInProgress {
			t.Fatalf("fade step %d status = %d, want FadeInProgress", step, st)
		}
		fade.FlushCRAM()
	}
	if fade.Current[0] != dstPal[0] {
		t.Fatalf("fade final color = 0x%04X, want 0x%04X", fade.Current[0], dstPal[0])
	}
	if st := fade.Step(); st != FadeLastFrame {
		t.Fatalf("expected FadeLastFrame, got %d", st)
	}
	fade.FlushCRAM()
	if fade.Status != FadeNone {
		t.Fatalf("expected FadeNone after final flush, got %d", fade.Status)
	}

	// DMACopyTilesFromBytes works on odd-offset slice (direct VDPData) and even-offset slice (DMA).
	oddOff := 0
	if (uintptr(unsafe.Pointer(&testDMABytesBuf[0])) & 1) == 0 {
		oddOff = 1
	}
	evenOff := oddOff ^ 1
	for i := 0; i < 32; i++ {
		testDMABytesBuf[oddOff+i] = byte(i + 1)
	}
	DMACopyTilesFromBytes(1800, testDMABytesBuf[oddOff:oddOff+32], 1)
	if bus.vram[1800*32] != 1 || bus.vram[1800*32+31] != 32 {
		t.Fatalf("odd-aligned DMACopyTilesFromBytes failed")
	}

	bus.dmaOps = nil
	evenSrc := uint32(uintptr(unsafe.Pointer(&testDMABytesBuf[evenOff])))
	maskedSrc := evenSrc & 0x00FFFFFF
	for i := uint32(0); i < 32; i++ {
		testDMABytesBuf[evenOff+int(i)] = byte(0x40 + i)
		bus.romMem[maskedSrc+i] = byte(0x40 + i)
	}
	DMACopyTilesFromBytes(1801, testDMABytesBuf[evenOff:evenOff+32], 1)
	if len(bus.dmaOps) < 1 || bus.dmaOps[0].dstAddr != 1801*32 {
		t.Fatalf("even-aligned DMACopyTilesFromBytes DMA mismatch: %+v", bus.dmaOps)
	}
	if bus.vram[1801*32] != 0x40 || bus.vram[1801*32+31] != 0x5F {
		t.Fatalf("even-aligned DMACopyTilesFromBytes VRAM mismatch: got [0]=0x%02X [31]=0x%02X (evenSrc=0x%08X dmaOp0=%+v)",
			bus.vram[1801*32], bus.vram[1801*32+31], evenSrc, bus.dmaOps[0])
	}

	// Overlapping or misaligned VRAM layout must fail fast.
	for _, bad := range []func(){
		func() { SetVRAMLayout(0xC000, 0xC000, 0xB000, 0xF800, 0xFC00) },
		func() { SetVRAMLayout(0xD000, 0xE000, 0xB000, 0xF800, 0xFC00) },
		func() { SetVRAMLayout(0xC000, 0xE000, 0xB800, 0xF800, 0xFC00) },
		func() { SetVRAMLayout(0xC000, 0xE000, 0xB000, 0xFC00, 0xFC00) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid VRAM layout")
				}
			}()
			bad()
		}()
	}
}

func TestVDPDMAHelpersAndVRAMCopy(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)
	InitVDP()
	defer ResetVRAMLayout()

	// 1. DMACopyVSRAM
	vsSrc := uint32(0x010000)
	for i := uint32(0); i < 8; i++ {
		bus.romMem[vsSrc+i] = uint8(0x30 + i)
	}
	DMACopyVSRAM(vsSrc, 2, 4)
	if len(bus.dmaOps) != 1 || bus.dmaOps[0].cd != CDDMAVSRAM || bus.dmaOps[0].dstAddr != 4 || bus.dmaOps[0].wordCount != 4 {
		t.Fatalf("DMACopyVSRAM op mismatch: %+v", bus.dmaOps)
	}
	for i := uint32(0); i < 8; i++ {
		if bus.vsram[4+i] != uint8(0x30+i) {
			t.Fatalf("VSRAM[%d] = 0x%02X, want 0x%02X", 4+i, bus.vsram[4+i], uint8(0x30+i))
		}
	}

	// 2. DMACopySAT (count > 0 and count == 0)
	var sat [MaxSprites]SATEntry
	sat[0] = SATEntry{Y: 0x0080, SizeLink: 0x0501, Attr: 0x2001, X: 0x00A0}
	sat[1] = SATEntry{Y: 0x0090, SizeLink: 0x0000, Attr: 0x4002, X: 0x00B0}
	satSrc := uint32(uintptr(unsafe.Pointer(&sat[0]))) & 0x00FFFFFF
	for i := 0; i < 2; i++ {
		off := satSrc + uint32(i)*8
		bus.romMem[off+0] = uint8(sat[i].Y >> 8)
		bus.romMem[off+1] = uint8(sat[i].Y)
		bus.romMem[off+2] = uint8(sat[i].SizeLink >> 8)
		bus.romMem[off+3] = uint8(sat[i].SizeLink)
		bus.romMem[off+4] = uint8(sat[i].Attr >> 8)
		bus.romMem[off+5] = uint8(sat[i].Attr)
		bus.romMem[off+6] = uint8(sat[i].X >> 8)
		bus.romMem[off+7] = uint8(sat[i].X)
	}
	bus.dmaOps = nil
	DMACopySAT(&sat, 2)
	if len(bus.dmaOps) < 1 || bus.dmaOps[0].cd != CDDMAVRAM || bus.dmaOps[0].dstAddr != ActiveSATBase() {
		t.Fatalf("DMACopySAT op mismatch: %+v", bus.dmaOps)
	}
	if bus.vram[VRAMSATBase+1] != 0x80 || bus.vram[VRAMSATBase+15] != 0xB0 {
		t.Fatalf("DMACopySAT VRAM mismatch: [1]=0x%02X [15]=0x%02X", bus.vram[VRAMSATBase+1], bus.vram[VRAMSATBase+15])
	}
	DMACopySAT(nil, 0)
	for i := uint32(0); i < 8; i++ {
		if bus.vram[uint32(VRAMSATBase)+i] != 0 {
			t.Fatalf("DMACopySAT(0) did not zero slot 0 byte %d", i)
		}
	}

	// 3. DMACopyCRAMTable & DMACopyCRAMPalette
	var pal [ColorsPerPalette]uint16
	pal[0] = PackBGR333(1, 2, 3)
	pal[15] = PackBGR333(7, 6, 5)
	palSrc := uint32(uintptr(unsafe.Pointer(&pal[0]))) & 0x00FFFFFF
	for i := 0; i < ColorsPerPalette; i++ {
		bus.romMem[palSrc+uint32(i)*2] = uint8(pal[i] >> 8)
		bus.romMem[palSrc+uint32(i)*2+1] = uint8(pal[i])
	}
	DMACopyCRAMPalette(2, &pal)
	if got := (uint16(bus.cram[2*32]) << 8) | uint16(bus.cram[2*32+1]); got != pal[0] {
		t.Fatalf("DMACopyCRAMPalette pal2[0] = 0x%04X, want 0x%04X", got, pal[0])
	}
	if got := (uint16(bus.cram[2*32+30]) << 8) | uint16(bus.cram[2*32+31]); got != pal[15] {
		t.Fatalf("DMACopyCRAMPalette pal2[15] = 0x%04X, want 0x%04X", got, pal[15])
	}
	DMACopyCRAMTable(0, &pal[15], 1)
	if got := (uint16(bus.cram[0]) << 8) | uint16(bus.cram[1]); got != pal[15] {
		t.Fatalf("DMACopyCRAMTable idx 0 = 0x%04X, want 0x%04X", got, pal[15])
	}

	// 4. DMACopyHScrollTable & DMACopyVScrollColumns
	var hs [ScreenHeight][2]int16
	hs[0] = [2]int16{-12, 24}
	hs[223] = [2]int16{100, -50}
	hsSrc := uint32(uintptr(unsafe.Pointer(&hs[0]))) & 0x00FFFFFF
	for y := 0; y < ScreenHeight; y++ {
		off := hsSrc + uint32(y)*4
		bus.romMem[off+0] = uint8(uint16(hs[y][0]) >> 8)
		bus.romMem[off+1] = uint8(uint16(hs[y][0]))
		bus.romMem[off+2] = uint8(uint16(hs[y][1]) >> 8)
		bus.romMem[off+3] = uint8(uint16(hs[y][1]))
	}
	DMACopyHScrollTable(&hs)
	if got := int16((uint16(bus.vram[VRAMHScrollBase+223*4]) << 8) | uint16(bus.vram[VRAMHScrollBase+223*4+1])); got != 100 {
		t.Fatalf("DMACopyHScrollTable[223][0] = %d, want 100", got)
	}

	var vs [VScrollColumns][2]int16
	vs[19] = [2]int16{-33, 44}
	vsColsSrc := uint32(uintptr(unsafe.Pointer(&vs[0]))) & 0x00FFFFFF
	for c := 0; c < VScrollColumns; c++ {
		off := vsColsSrc + uint32(c)*4
		bus.romMem[off+0] = uint8(uint16(vs[c][0]) >> 8)
		bus.romMem[off+1] = uint8(uint16(vs[c][0]))
		bus.romMem[off+2] = uint8(uint16(vs[c][1]) >> 8)
		bus.romMem[off+3] = uint8(uint16(vs[c][1]))
	}
	DMACopyVScrollColumns(&vs)
	if got := int16((uint16(bus.vsram[19*4+2]) << 8) | uint16(bus.vsram[19*4+3])); got != 44 {
		t.Fatalf("DMACopyVScrollColumns[19][1] = %d, want 44", got)
	}

	// 5. Hardware VRAM-to-VRAM Copy DMA
	for i := uint16(0); i < 64; i++ {
		bus.vram[0x1000+i] = uint8(0x80 + i)
	}
	bus.dmaBusyCnt = 3
	bus.dmaOps = nil
	DMACopyVRAMToVRAM(0x1000, 0x2000, 64)
	if bus.dmaBusyCnt != 0 {
		t.Fatalf("DMACopyVRAMToVRAM did not poll DMA busy bit")
	}
	if bus.regs[15] != VDPReg15AutoInc2 {
		t.Fatalf("DMACopyVRAMToVRAM did not restore Reg 15 = 2: got %d", bus.regs[15])
	}
	if len(bus.dmaOps) != 1 || bus.dmaOps[0].cd != CDDMACopy {
		t.Fatalf("DMACopyVRAMToVRAM record mismatch: %+v", bus.dmaOps)
	}
	for i := uint16(0); i < 64; i++ {
		if bus.vram[0x2000+i] != uint8(0x80+i) {
			t.Fatalf("VRAM[0x%X] = 0x%02X, want 0x%02X", 0x2000+i, bus.vram[0x2000+i], uint8(0x80+i))
		}
	}
	DMACopyVRAMToVRAM(0xFF00, 0xFF00, 0) // zero-length no-op

	// Invalid arguments must panic.
	SetDisplayMode(true, false)
	for _, bad := range []func(){
		func() { DMACopyVSRAM(0x010001, 0, 2) },
		func() { DMACopyVSRAM(0x010000, 39, 2) },
		func() { DMACopySAT(&sat, 65) }, // H32 max sprites is 64
		func() { DMACopyCRAMPalette(4, &pal) },
		func() { DMACopyVRAMToVRAM(0xFFF0, 0x1000, 32) },
		func() { DMACopyVRAMToVRAM(0x1000, 0xFFF0, 32) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid DMA helper args")
				}
			}()
			bad()
		}()
	}
}

func TestVDPPlaneSizesH32Interlace2StatusAndHV(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)
	InitVDP()
	defer ResetVRAMLayout()

	// Defaults match H40 64x32.
	if ActivePlaneSizeReg() != VDPReg16Plane64x32 || ActivePlaneWidthCells() != 64 || ActivePlaneHeightCells() != 32 {
		t.Fatalf("unexpected default plane size: reg=0x%02X %dx%d", ActivePlaneSizeReg(), ActivePlaneWidthCells(), ActivePlaneHeightCells())
	}
	if ActivePlaneBytes() != 4096 || ActiveScreenWidth() != 320 || ActiveScreenHeight() != 224 || ActiveMaxSprites() != 80 || ActiveVDPReg12() != 0x81 {
		t.Fatalf("unexpected default display mode values")
	}

	// H32 + Interlace2 + Highlight/Shadow Reg 12 composition.
	SetDisplayMode(true, true)
	if ActiveScreenWidth() != 256 || ActiveScreenHeight() != 448 || ActiveMaxSprites() != 64 || bus.regs[12] != 0x06 {
		t.Fatalf("H32+Interlace2 mismatch: w=%d h=%d sprites=%d R12=0x%02X",
			ActiveScreenWidth(), ActiveScreenHeight(), ActiveMaxSprites(), bus.regs[12])
	}
	VDPSetHighlightShadow(true)
	if bus.regs[12] != 0x0E {
		t.Fatalf("Reg 12 with H32+Interlace2+H/S = 0x%02X, want 0x0E", bus.regs[12])
	}
	SetDisplayMode(false, false)
	if bus.regs[12] != 0x89 {
		t.Fatalf("Reg 12 with H40+H/S = 0x%02X, want 0x89", bus.regs[12])
	}
	VDPSetHighlightShadow(false)

	// H32 alignment rules (Window 2 KB, SAT 512 B) vs H40 rules.
	ValidateVRAMLayoutForSize(0xC000, 0xE000, 0xB800, 0xF200, 0xFC00, VDPReg16Plane64x32, true)
	for _, bad := range []func(){
		func() { ValidateVRAMLayoutForSize(0xC000, 0xE000, 0xB800, 0xF200, 0xFC00, VDPReg16Plane64x32, false) },
		func() { ValidateVRAMLayoutForSize(0xC000, 0xE000, 0xD000, 0xF000, 0xFC00, VDPReg16Plane64x64, false) }, // overlaps Window
		func() { SetPlaneSize(0x13) }, // 128x64 prohibited
		func() { SetPlaneSize(0x20) }, // unknown
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid plane size / layout")
				}
			}()
			bad()
		}()
	}

	// 32x64 on default layout works and adjusts VDPMapVLine auto-inc to 64.
	SetPlaneSize(VDPReg16Plane32x64)
	if ActivePlaneWidthCells() != 32 || ActivePlaneHeightCells() != 64 || ActivePlaneBytes() != 4096 || bus.regs[16] != VDPReg16Plane32x64 {
		t.Fatalf("32x64 plane size mismatch")
	}
	bus.writes = nil
	VDPMapVLine(VRAMPlaneABase, []uint16{0x0111, 0x0222}, 3, 40, 2)
	if bus.regs[15] != VDPReg15AutoInc2 {
		t.Fatalf("Reg 15 not restored after 32x64 VDPMapVLine")
	}
	off0 := int(VRAMPlaneABase) + (40*32+3)*2
	off1 := int(VRAMPlaneABase) + (41*32+3)*2
	if (uint16(bus.vram[off0])<<8)|uint16(bus.vram[off0+1]) != 0x0111 ||
		(uint16(bus.vram[off1])<<8)|uint16(bus.vram[off1+1]) != 0x0222 {
		t.Fatalf("32x64 VDPMapVLine VRAM write mismatch")
	}

	// 128x32 with non-overlapping custom layout: per-cell writes for VDPMapVLine, stride 128 for HLine/FillRect/SetPlaneCell.
	SetVRAMLayout(0x8000, 0xA000, 0xC000, 0xD000, 0xD400)
	SetPlaneSize(VDPReg16Plane128x32)
	if ActivePlaneWidthCells() != 128 || ActivePlaneHeightCells() != 32 || ActivePlaneBytes() != 8192 {
		t.Fatalf("128x32 plane size mismatch")
	}
	SetPlaneCell(0x8000, 120, 10, 0x0333)
	off128 := 0x8000 + (10*128+120)*2
	if (uint16(bus.vram[off128])<<8)|uint16(bus.vram[off128+1]) != 0x0333 {
		t.Fatalf("128x32 SetPlaneCell mismatch")
	}
	VDPMapHLine(0x8000, []uint16{0x0401, 0x0402}, 100, 5, 2)
	VDPMapVLine(0x8000, []uint16{0x0501, 0x0502}, 110, 6, 2)
	VDPMapFillRect(0x8000, 0x0600, 10, 2, 2, 2, 1)
	if got := (uint16(bus.vram[0x8000+(5*128+101)*2]) << 8) | uint16(bus.vram[0x8000+(5*128+101)*2+1]); got != 0x0402 {
		t.Fatalf("128x32 VDPMapHLine mismatch: 0x%04X", got)
	}
	if got := (uint16(bus.vram[0x8000+(7*128+110)*2]) << 8) | uint16(bus.vram[0x8000+(7*128+110)*2+1]); got != 0x0502 {
		t.Fatalf("128x32 VDPMapVLine mismatch: 0x%04X", got)
	}
	if got := (uint16(bus.vram[0x8000+(3*128+11)*2]) << 8) | uint16(bus.vram[0x8000+(3*128+11)*2+1]); got != 0x0603 {
		t.Fatalf("128x32 VDPMapFillRect mismatch: 0x%04X", got)
	}

	// VDP Status Flags & HV Counter.
	bus.vdpStatus = VDPStatusFIFOEmpty | VDPStatusVBlank | VDPStatusSpriteCollision | VDPStatusSpriteOverflow
	if ReadVDPStatus() != bus.vdpStatus || !VDPFIFOEmpty() || VDPFIFOFull() || !VDPInVBlank() || VDPInHBlank() || !VDPSpriteCollision() || !VDPSpriteOverflow() {
		t.Fatalf("VDP status helper mismatch")
	}
	bus.vdpStatus = VDPStatusFIFOFull | VDPStatusHBlank
	if !VDPFIFOFull() || VDPFIFOEmpty() || !VDPInHBlank() || VDPInVBlank() {
		t.Fatalf("VDP status helper 2 mismatch")
	}
	bus.hvCounter = 0xABCD
	if ReadHVCounter() != 0xABCD || ReadVCounter() != 0xAB || ReadHCounter() != 0xCD {
		t.Fatalf("HV counter mismatch: 0x%04X V=0x%02X H=0x%02X", ReadHVCounter(), ReadVCounter(), ReadHCounter())
	}
}

func TestExtendedVBlankAndSSF2Mapper(t *testing.T) {
	bus := newMDTestBus()
	prev := reg.SetTestBus(bus)
	defer reg.SetTestBus(prev)
	defer func() {
		SetExtendedVBlank(0)
		ClearHBlankSplits()
		SetHBlankCallback(0, nil)
		hintLine = 0
		hintNextCbLine = 0
		hintExtVBlankFired = false
	}()

	// Extended VBlank lines validation and ISR execution at ScreenHeight - lines.
	func() {
		defer func() {
			if recover() == nil {
				t.Fatalf("expected panic for SetExtendedVBlank(65)")
			}
		}()
		SetExtendedVBlank(65)
	}()

	SetDisplayEnabled(true)
	SetExtendedVBlank(16)
	if ExtendedVBlankLines() != 16 {
		t.Fatalf("ExtendedVBlankLines() = %d, want 16", ExtendedVBlankLines())
	}
	ArmHBlankFrame()
	if bus.regs[0] != VDPReg0HIntEnable || bus.regs[10] != uint8(ScreenHeight-16-1) {
		t.Fatalf("ArmHBlankFrame with ExtVBlank: R0=0x%02X R10=%d", bus.regs[0], bus.regs[10])
	}
	HBlankISR()
	if bus.regs[1] != VDPReg1Blank {
		t.Fatalf("HBlankISR did not blank display: R1=0x%02X, want 0x%02X", bus.regs[1], VDPReg1Blank)
	}
	if bus.regs[0] != VDPReg0Default {
		t.Fatalf("HBlankISR did not disable HInt after ext VBlank: R0=0x%02X", bus.regs[0])
	}

	// Explicit HBlankSplitDisplayOff in SetHBlankSplits.
	SetDisplayEnabled(true)
	SetExtendedVBlank(0)
	SetHBlankSplits([]HBlankSplit{{Line: 120, Kind: HBlankSplitDisplayOff}}, nil)
	ArmHBlankFrame()
	if bus.regs[10] != 119 {
		t.Fatalf("ArmHBlankFrame split DisplayOff R10=%d, want 119", bus.regs[10])
	}
	HBlankISR()
	if bus.regs[1] != VDPReg1Blank {
		t.Fatalf("HBlankSplitDisplayOff did not blank display: R1=0x%02X", bus.regs[1])
	}

	// SSF2 bank switching mapper.
	if SSF2RegBase != 0xA130F1 || SSF2BankSize != 0x80000 || SSF2MaxBanks != 64 {
		t.Fatalf("unexpected SSF2 constants")
	}
	if SSF2SlotAddr(1) != 0x080000 || SSF2SlotAddr(7) != 0x380000 {
		t.Fatalf("unexpected SSF2SlotAddr")
	}
	bus.writes = nil
	SetSSF2Bank(3, 12)
	if len(bus.writes) != 1 || bus.writes[0].addr != 0xA130F7 || bus.writes[0].size != 8 || bus.writes[0].val != 12 {
		t.Fatalf("SetSSF2Bank(3, 12) write mismatch: %+v", bus.writes)
	}
	bus.writes = nil
	ResetSSF2Banks()
	if len(bus.writes) != 7 {
		t.Fatalf("ResetSSF2Banks wrote %d regs, want 7", len(bus.writes))
	}
	for i := uint8(1); i <= 7; i++ {
		w := bus.writes[i-1]
		if w.addr != SSF2RegBase+uint32(i)*2 || w.val != uint32(i) {
			t.Fatalf("ResetSSF2Banks slot %d write = %+v", i, w)
		}
	}
	for _, bad := range []func(){
		func() { SetSSF2Bank(0, 1) },
		func() { SetSSF2Bank(8, 1) },
		func() { SetSSF2Bank(1, 64) },
		func() { _ = SSF2SlotAddr(0) },
		func() { _ = SSF2SlotAddr(8) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid SSF2 arg")
				}
			}()
			bad()
		}()
	}
}
