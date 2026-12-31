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

import "github.com/danicat/chibiten/internal/hal/m32x"

// COMM, doorbell, interrupt-clear, and DREQ hardware register constants.
const (
	SH2IntMask   = m32x.SH2IntMask
	SH2DREQCtrl  = m32x.SH2DREQCtrl
	SH2DREQSrcH  = m32x.SH2DREQSrcH
	SH2DREQSrcL  = m32x.SH2DREQSrcL
	SH2DREQLen   = m32x.SH2DREQLen
	SH2DREQFIFO  = m32x.SH2DREQFIFO
	SH2VRESClear = m32x.SH2VRESClear
	SH2VIntClear = m32x.SH2VIntClear
	SH2HIntClear = m32x.SH2HIntClear
	SH2CMDClear  = m32x.SH2CMDClear
	SH2PWMClear  = m32x.SH2PWMClear
	SH2COMM1     = m32x.SH2COMM1
	SH2COMM2     = m32x.SH2COMM2
	SH2COMM3     = m32x.SH2COMM3
	SH2COMM4     = m32x.SH2COMM4
	SH2COMM5     = m32x.SH2COMM5
	SH2COMM6     = m32x.SH2COMM6
	SH2COMM7     = m32x.SH2COMM7

	IntCtrlINTM = m32x.IntCtrlINTM
	IntCtrlINTS = m32x.IntCtrlINTS

	SH2IntMaskPWM    = m32x.SH2IntMaskPWM
	SH2IntMaskCMD    = m32x.SH2IntMaskCMD
	SH2IntMaskHBlank = m32x.SH2IntMaskHBlank
	SH2IntMaskVBlank = m32x.SH2IntMaskVBlank

	DREQCtrlRV    = m32x.DREQCtrlRV
	DREQCtrlDMA   = m32x.DREQCtrlDMA
	DREQCtrl68S   = m32x.DREQCtrl68S
	DREQCtrlFull  = m32x.DREQCtrlFull
	DREQCtrlEmpty = m32x.DREQCtrlEmpty
	DREQFIFOWords = m32x.DREQFIFOWords
)

// COMMIndex identifies one of COMM0..COMM7.
type COMMIndex = m32x.COMMIndex

const (
	COMMMainToMaster  = m32x.COMMMainToMaster
	COMMMasterToMain  = m32x.COMMMasterToMain
	COMMMasterToSlave = m32x.COMMMasterToSlave
	COMMSlaveToMaster = m32x.COMMSlaveToMaster
	COMMPayload0      = m32x.COMMPayload0
	COMMPayload1      = m32x.COMMPayload1
	COMMPayload2      = m32x.COMMPayload2
	COMMPayload3      = m32x.COMMPayload3
)

// SharedMailbox describes a validated 16-byte-aligned uncached SDRAM mailbox (0x26xxxxxx).
type SharedMailbox = m32x.SharedMailbox

// AdapterConfig describes 32X adapter initialization settings.
type AdapterConfig = m32x.AdapterConfig

// Sync, mailbox, and DREQ sentinel errors.
var (
	ErrInvalidMailboxAddr = m32x.ErrInvalidMailboxAddr
	ErrMailboxUnaligned   = m32x.ErrMailboxUnaligned
	ErrMailboxOutOfBounds = m32x.ErrMailboxOutOfBounds
	ErrDREQInvalidLength  = m32x.ErrDREQInvalidLength
	ErrDREQTimeout        = m32x.ErrDREQTimeout
	ErrCOMMTimeout        = m32x.ErrCOMMTimeout
)

func InitAdapter(cfg AdapterConfig) error                  { return m32x.InitAdapter(cfg) }
func BootSH2() error                                       { return m32x.BootSH2() }
func MainCOMMAddr(idx COMMIndex) uint32                    { return m32x.MainCOMMAddr(idx) }
func SH2COMMAddr(idx COMMIndex) uint32                     { return m32x.SH2COMMAddr(idx) }
func ReadCOMM68k(idx COMMIndex) uint16                     { return m32x.ReadCOMM68k(idx) }
func WriteCOMM68k(idx COMMIndex, val uint16)               { m32x.WriteCOMM68k(idx, val) }
func ReadCOMMSH2(idx COMMIndex) uint16                     { return m32x.ReadCOMMSH2(idx) }
func WriteCOMMSH2(idx COMMIndex, val uint16)               { m32x.WriteCOMMSH2(idx, val) }
func RingMasterDoorbell68k()                               { m32x.RingMasterDoorbell68k() }
func RingSlaveDoorbell68k()                                { m32x.RingSlaveDoorbell68k() }
func RingMasterDoorbellSH2()                               { m32x.RingMasterDoorbellSH2() }
func RingSlaveDoorbellSH2()                                { m32x.RingSlaveDoorbellSH2() }
func EnableSH2CMDIRQ()                                     { m32x.EnableSH2CMDIRQ() }
func ClearSH2CMDIRQ()                                      { m32x.ClearSH2CMDIRQ() }
func ClearSH2VBlankIRQ()                                   { m32x.ClearSH2VBlankIRQ() }
func SendMainToMaster(cmd uint16)                          { m32x.SendMainToMaster(cmd) }
func AckMasterToMain(ack uint16)                           { m32x.AckMasterToMain(ack) }
func DispatchMasterToSlave(job uint16)                     { m32x.DispatchMasterToSlave(job) }
func AckSlaveToMaster(ack uint16)                          { m32x.AckSlaveToMaster(ack) }
func WaitMainAck(want uint16, maxSpins uint32) error       { return m32x.WaitMainAck(want, maxSpins) }
func WaitMasterCommand(last uint16, spins uint32) (uint16, error) {
	return m32x.WaitMasterCommand(last, spins)
}
func WaitSlaveJob(last uint16, spins uint32) (uint16, error) {
	return m32x.WaitSlaveJob(last, spins)
}
func WaitSlaveAck(want uint16, maxSpins uint32) error { return m32x.WaitSlaveAck(want, maxSpins) }

func IsUncachedSDRAM(addr uint32) bool                     { return m32x.IsUncachedSDRAM(addr) }
func IsCachedSDRAM(addr uint32) bool                       { return m32x.IsCachedSDRAM(addr) }
func ToUncachedSDRAM(addr uint32) uint32                   { return m32x.ToUncachedSDRAM(addr) }
func AlignCacheLine(n uint32) uint32                       { return m32x.AlignCacheLine(n) }
func ValidateUncachedMailbox(addr, size uint32) error      { return m32x.ValidateUncachedMailbox(addr, size) }
func NewSharedMailbox(addr, size uint32) (SharedMailbox, error) {
	return m32x.NewSharedMailbox(addr, size)
}
func InvalidateCache(addr, size uint32)                    { m32x.InvalidateCache(addr, size) }
func CleanCache(addr, size uint32)                         { m32x.CleanCache(addr, size) }

func DREQIsFull68k() bool                                  { return m32x.DREQIsFull68k() }
func DREQIsActiveSH2() bool                                { return m32x.DREQIsActiveSH2() }
func DREQIsEmptySH2() bool                                 { return m32x.DREQIsEmptySH2() }
func DREQStop68k()                                         { m32x.DREQStop68k() }
func DREQStream68kWords(words []uint16, maxSpins uint32) (uint16, error) {
	return m32x.DREQStream68kWords(words, maxSpins)
}
func DREQStream68kBytes(src []byte, maxSpins uint32) (uint16, error) {
	return m32x.DREQStream68kBytes(src, maxSpins)
}
func DREQRecvSH2Words(dstAddr uint32, wordCount uint16, maxSpins uint32) (uint16, error) {
	return m32x.DREQRecvSH2Words(dstAddr, wordCount, maxSpins)
}
func DREQDrainSH2Words(dstAddr uint32, wordCount uint16) (uint16, error) {
	return m32x.DREQDrainSH2Words(dstAddr, wordCount)
}
