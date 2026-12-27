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

package md

import "github.com/danicat/chibiten/internal/hal/reg"

//chibiten:align 256
var xgmBlankPCM = "\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00" +
	"\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"

// Z80 XGM mailbox addresses in 68000 physical memory space (0xA00000..0xA01FFF).
const (
	Z80DrvCommand uint32 = 0xA00100 // XGM Command byte
	Z80DrvStatus  uint32 = 0xA00102 // XGM Status byte
	Z80DrvParams  uint32 = 0xA00104 // XGM Parameter block
	Z80SMPTable   uint32 = 0xA01C00 // 256-entry sample ID table (4 bytes each)
)

// Z80 XGM parameter block offsets relative to Z80DrvParams (0xA00104).
const (
	xgmParamMusicAddr  uint32 = 0x00 // +0x00..+0x03: 24-bit LE music data address
	xgmParamPCMBase    uint32 = 0x04 // +0x04..+0x0B: 4 channels * (priority, id)
	xgmParamLoop       uint32 = 0x0C // +0x0C: loop count
	xgmParamProtect    uint32 = 0x0D // +0x0D: DMA bus protection flag
	xgmParamModifyingF uint32 = 0x0E // +0x0E: Z80 modifying PENDING_FRM flag
	xgmParamPendingFrm uint32 = 0x0F // +0x0F: pending XGM frames to execute
)

// Z80 XGM command and status bit flags.
const (
	XGMCommandPCM0   uint8 = 1 << 0
	XGMCommandPCM1   uint8 = 1 << 1
	XGMCommandPCM2   uint8 = 1 << 2
	XGMCommandPCM3   uint8 = 1 << 3
	XGMCommandPause  uint8 = 1 << 4
	XGMCommandResume uint8 = 1 << 5
	XGMCommandPlay   uint8 = 1 << 6

	XGMStatusPCM0    uint8 = 1 << 0
	XGMStatusPCM1    uint8 = 1 << 1
	XGMStatusPCM2    uint8 = 1 << 2
	XGMStatusPCM3    uint8 = 1 << 3
	XGMStatusPlaying uint8 = 1 << 6
	XGMStatusReady   uint8 = 1 << 7
)

const (
	xgmMusicSampleEntries = 63
	xgmHeaderSampleBytes  = 0x100
	xgmMusicLenFieldBytes = 4
	xgmModifyingRetries   = 256
)

var (
	xgmInited       bool
	xgmStopPCMAddr  uint32
	xgmTempo        uint16
	xgmTempoDef     uint16
	xgmTempoCnt     int16
	xgmBusLockDepth uint8
)

func pauseZ80Bus() {
	Z80BusRequest()
}

func resumeZ80Bus() {
	Z80BusRelease()
}

func waitZ80BusReleased() {
	for i := uint16(0); i < z80BusWaitLimit; i++ {
		if (reg.Read16(Z80BusReq) & 0x0100) != 0 {
			return
		}
	}
	panic("internal/hal/md: XGM Z80 bus release timeout")
}

// XGMLockBus disables interrupts and acquires the Z80 bus for batched XGM mailbox writes,
// nesting safely with XGMUnlockBus.
func XGMLockBus() {
	if xgmBusLockDepth == 0 {
		reg.DisableInterrupts()
		pauseZ80Bus()
	}
	xgmBusLockDepth++
}

// XGMUnlockBus releases the Z80 bus and re-enables interrupts acquired by XGMLockBus.
func XGMUnlockBus() {
	if xgmBusLockDepth == 0 {
		panic("internal/hal/md: XGMUnlockBus without matching lock")
	}
	xgmBusLockDepth--
	if xgmBusLockDepth == 0 {
		resumeZ80Bus()
		reg.EnableInterrupts()
	}
}

// XGMInit uploads the Z80 XGM driver blob (at driverAddr, driverLen bytes) into Z80 RAM,
// registers the 256-byte silent sample at stopPCMAddr in slot 0 (or the built-in 256-byte
// aligned zero ROM sample when stopPCMAddr == 0), resets the Z80, and configures the
// NTSC (60 Hz) or PAL (50 Hz) VBlank tempo divider.
func XGMInit(driverAddr uint32, driverLen uint16, stopPCMAddr uint32) {
	if driverAddr == 0 || driverLen == 0 || uint32(driverLen) > Z80RAMSize {
		panic("internal/hal/md: invalid XGM driver address or length")
	}
	if stopPCMAddr == 0 {
		stopPCMAddr = reg.StringDataAddr(xgmBlankPCM)
	} else {
		if (stopPCMAddr & 0xFF) != 0 {
			panic("internal/hal/md: XGM stopPCM sample must be 256-byte aligned and all zero bytes")
		}
		for i := uint32(0); i < 256; i++ {
			if reg.Read8(stopPCMAddr+i) != 0 {
				panic("internal/hal/md: XGM stopPCM sample must be 256-byte aligned and all zero bytes")
			}
		}
	}

	xgmInited = false
	xgmBusLockDepth = 0
	xgmStopPCMAddr = stopPCMAddr

	reg.Write16(Z80Reset, 0x0000)
	reg.Write16(Z80BusReq, 0x0100)
	reg.Write16(Z80Reset, 0x0100)
	for i := uint16(0); i < z80BusWaitLimit; i++ {
		if (reg.Read16(Z80BusReq) & 0x0100) == 0 {
			break
		}
	}

	for i := uint16(0); i < driverLen; i++ {
		reg.Write8(Z80RAMBase+uint32(i), reg.Read8(driverAddr+uint32(i)))
	}

	blankAddr := stopPCMAddr >> 8
	reg.Write8(Z80SMPTable+0, uint8(blankAddr&0xFF))
	reg.Write8(Z80SMPTable+1, uint8((blankAddr>>8)&0xFF))
	reg.Write8(Z80SMPTable+2, 1)
	reg.Write8(Z80SMPTable+3, 0)

	reg.Write16(Z80Reset, 0x0000)
	for i := 0; i < 21; i++ {
		reg.Nop()
	}
	reg.Write16(Z80Reset, 0x0100)
	reg.Write16(Z80BusReq, 0x0000)

	xgmTempo = 60
	xgmTempoDef = 60
	if (reg.Read16(VDPControl) & VDPStatusPAL) != 0 {
		xgmTempoDef = 50
	}
	xgmTempoCnt = 0
	xgmInited = true
}

// XGMSetTempo configures the XGM music playback tempo in Hz (default 60).
func XGMSetTempo(hz uint16) {
	xgmTempo = hz
}

// XGMTempo returns the current XGM music playback tempo in Hz.
func XGMTempo() uint16 {
	return xgmTempo
}

// XGMVIntProcess advances the XGM frame tempo counter and increments the Z80 PENDING_FRM
// mailbox on VBlank, retrying safely if the Z80 is currently modifying PENDING_FRM.
func XGMVIntProcess() {
	if !xgmInited || xgmTempo == 0 {
		return
	}

	var num uint8
	prevCnt := xgmTempoCnt
	cnt := prevCnt
	if cnt <= 0 {
		for {
			num++
			cnt += int16(xgmTempoDef)
			if cnt > 0 {
				break
			}
		}
	}
	nextCnt := cnt - int16(xgmTempo)

	busHeldByOuter := z80BusPinDepth > 0 || ymBusLockDepth > 0 || xgmBusLockDepth > 0
	acquired := false
	for try := 0; try < xgmModifyingRetries; try++ {
		pauseZ80Bus()
		if reg.Read8(Z80DrvParams+xgmParamModifyingF) == 0 {
			acquired = true
			break
		}
		// Never release Z80 BUSREQ out from under an outer Z80BusPin / YM2612LockBus / XGMLockBus
		// holder (e.g. during a Sega CD 2M Word RAM handoff); defer the tick cleanly instead.
		if busHeldByOuter {
			xgmTempoCnt = prevCnt - int16(xgmTempo)
			return
		}
		reg.Write16(Z80BusReq, 0x0000)
		for w := 0; w < 8; w++ {
			reg.Nop()
		}
		waitZ80BusReleased()
	}
	if !acquired {
		panic("internal/hal/md: Z80 XGM MODIFYING_F contention timeout")
	}

	xgmTempoCnt = nextCnt
	pending := reg.Read8(Z80DrvParams + xgmParamPendingFrm)
	reg.Write8(Z80DrvParams+xgmParamPendingFrm, pending+num)
	resumeZ80Bus()
}

// XGMMusicPlay loads the 63-entry XGC sample table into Z80 RAM and triggers music playback
// from the compiled XGC stream at xgcAddr.
func XGMMusicPlay(xgcAddr uint32) {
	if !xgmInited {
		panic("internal/hal/md: XGMMusicPlay called before XGMInit")
	}
	if xgcAddr == 0 {
		panic("internal/hal/md: XGC address must not be zero")
	}

	XGMLockBus()

	xgcBasePage := uint16(xgcAddr >> 8)
	stopPage := uint16(xgmStopPCMAddr >> 8)

	for i := uint32(0); i < xgmMusicSampleEntries; i++ {
		src := xgcAddr + i*4
		dst := Z80SMPTable + 4 + i*4

		lo := reg.Read8(src + 0)
		hi := reg.Read8(src + 1)
		smpOff := uint16(lo) | (uint16(hi) << 8)

		var addrPage uint16
		if smpOff == 0xFFFF {
			addrPage = stopPage
		} else {
			addrPage = xgcBasePage + smpOff + 1
		}

		reg.Write8(dst+0, uint8(addrPage&0xFF))
		reg.Write8(dst+1, uint8((addrPage>>8)&0xFF))
		reg.Write8(dst+2, reg.Read8(src+2))
		reg.Write8(dst+3, reg.Read8(src+3))
	}

	blkLo := reg.Read8(xgcAddr + 0xFC)
	blkHi := reg.Read8(xgcAddr + 0xFD)
	smpBlockBytes := (uint32(blkLo) | (uint32(blkHi) << 8)) << 8
	musicAddr := xgcAddr + xgmHeaderSampleBytes + xgmMusicLenFieldBytes + smpBlockBytes

	reg.Write8(Z80DrvParams+xgmParamMusicAddr+0, uint8(musicAddr&0xFF))
	reg.Write8(Z80DrvParams+xgmParamMusicAddr+1, uint8((musicAddr>>8)&0xFF))
	reg.Write8(Z80DrvParams+xgmParamMusicAddr+2, uint8((musicAddr>>16)&0xFF))
	reg.Write8(Z80DrvParams+xgmParamMusicAddr+3, uint8((musicAddr>>24)&0xFF))

	cmd := reg.Read8(Z80DrvCommand)
	reg.Write8(Z80DrvCommand, cmd|XGMCommandPlay)
	reg.Write8(Z80DrvParams+xgmParamPendingFrm, 0)

	XGMUnlockBus()
}

// XGMMusicPause pauses the currently playing XGM music stream.
func XGMMusicPause() {
	if !xgmInited {
		panic("internal/hal/md: XGMMusicPause called before XGMInit")
	}
	XGMLockBus()
	cmd := reg.Read8(Z80DrvCommand)
	reg.Write8(Z80DrvCommand, cmd|XGMCommandPause)
	XGMUnlockBus()
}

// XGMMusicResume resumes a paused XGM music stream.
func XGMMusicResume() {
	if !xgmInited {
		panic("internal/hal/md: XGMMusicResume called before XGMInit")
	}
	XGMLockBus()
	cmd := reg.Read8(Z80DrvCommand)
	reg.Write8(Z80DrvCommand, cmd|XGMCommandResume)
	XGMUnlockBus()
}

// XGMPCMSet registers a 14 kHz signed 8-bit PCM sample at sample table slot id (1..255).
// Both pcmAddr and pcmLen are shifted right by 8 bits (256-byte units).
func XGMPCMSet(id uint8, pcmAddr uint32, pcmLen uint32) {
	if !xgmInited {
		panic("internal/hal/md: XGMPCMSet called before XGMInit")
	}
	if id == 0 {
		panic("internal/hal/md: XGM PCM sample ID 0 is reserved for silence")
	}
	if pcmAddr == 0 || pcmLen < 256 {
		panic("internal/hal/md: invalid XGM PCM sample address or length")
	}

	XGMLockBus()
	dst := Z80SMPTable + uint32(id)*4
	addrPage := pcmAddr >> 8
	lenPages := pcmLen >> 8
	reg.Write8(dst+0, uint8(addrPage&0xFF))
	reg.Write8(dst+1, uint8((addrPage>>8)&0xFF))
	reg.Write8(dst+2, uint8(lenPages&0xFF))
	reg.Write8(dst+3, uint8((lenPages>>8)&0xFF))
	XGMUnlockBus()
}

// XGMPCMPlay triggers playback of PCM sample id on channel ch (0..3) with priority (0..15).
func XGMPCMPlay(id, priority, ch uint8) {
	if !xgmInited {
		panic("internal/hal/md: XGMPCMPlay called before XGMInit")
	}
	if ch > 3 {
		panic("internal/hal/md: XGM PCM channel must be 0..3")
	}

	XGMLockBus()
	param := Z80DrvParams + xgmParamPCMBase + uint32(ch)*2
	reg.Write8(param+0, priority&0x0F)
	reg.Write8(param+1, id)
	cmd := reg.Read8(Z80DrvCommand)
	reg.Write8(Z80DrvCommand, cmd|(uint8(1)<<ch))
	XGMUnlockBus()
}

// XGMStatus reads the Z80 XGM driver status byte (0xA00102).
func XGMStatus() uint8 {
	if !xgmInited {
		return 0
	}
	XGMLockBus()
	st := reg.Read8(Z80DrvStatus)
	XGMUnlockBus()
	return st
}
