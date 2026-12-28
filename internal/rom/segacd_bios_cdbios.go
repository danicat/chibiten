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

package rom

import "github.com/danicat/chibiten/internal/arch/m68k"

// emitCDBIOS emits the _CDBIOS ($005F22) dispatch table and MSC/ROM/DRV/CDB/FDR/CDC/SCD handlers.
func (b *subBIOSBuilder) emitCDBIOS() {
	e := b.e

	// --- _CDBIOS Dispatch (jumped to from $005F22, D0.W = function code) ---
	_ = e.Bind(b.lblCDBIOSDispatch)
	lblCBStop := e.NewLabel()
	lblCBPauseOn := e.NewLabel()
	lblCBPauseOff := e.NewLabel()
	lblCBScanFF := e.NewLabel()
	lblCBScanFR := e.NewLabel()
	lblCBScanOff := e.NewLabel()
	lblCBROMPauseOn := e.NewLabel()
	lblCBROMPauseOff := e.NewLabel()
	lblCBDRVOpen := e.NewLabel()
	lblCBDRVInit := e.NewLabel()
	lblCBPlay := e.NewLabel()
	lblCBPlay1 := e.NewLabel()
	lblCBPlayR := e.NewLabel()
	lblCBPlayT := e.NewLabel()
	lblCBSeek := e.NewLabel()
	lblCBSeek1 := e.NewLabel()
	lblCBSeekT := e.NewLabel()
	lblCBROMRead := e.NewLabel()
	lblCBROMSeek := e.NewLabel()
	lblCBROMReadN := e.NewLabel()
	lblCBROMReadE := e.NewLabel()
	lblCBCDBChk := e.NewLabel()
	lblCBCDBStat := e.NewLabel()
	lblCBCDBTOCWrite := e.NewLabel()
	lblCBCDBTOCRead := e.NewLabel()
	lblCBCDBPause := e.NewLabel()
	lblCBFDRSet := e.NewLabel()
	lblCBFDRChg := e.NewLabel()
	lblCBCDCStart := e.NewLabel()
	lblCBCDCStop := e.NewLabel()
	lblCBCDCStat := e.NewLabel()
	lblCBCDCRead := e.NewLabel()
	lblCBCDCTrn := e.NewLabel()
	lblCBCDCAck := e.NewLabel()
	lblCBSCDStub := e.NewLabel()
	lblCBLEDSet := e.NewLabel()
	lblCBOK := e.NewLabel()
	lblCBNotReady := e.NewLabel()

	for _, entry := range []struct {
		code uint32
		lbl  m68k.Label
	}{
		{cdBIOSMSCStop, lblCBStop},
		{cdBIOSMSCPauseOn, lblCBPauseOn},
		{cdBIOSMSCPauseOff, lblCBPauseOff},
		{cdBIOSMSCScanFF, lblCBScanFF},
		{cdBIOSMSCScanFR, lblCBScanFR},
		{cdBIOSMSCScanOff, lblCBScanOff},
		{cdBIOSROMPauseOn, lblCBROMPauseOn},
		{cdBIOSROMPauseOff, lblCBROMPauseOff},
		{cdBIOSDRVOpen, lblCBDRVOpen},
		{cdBIOSDRVInit, lblCBDRVInit},
		{cdBIOSMSCPlay, lblCBPlay},
		{cdBIOSMSCPlay1, lblCBPlay1},
		{cdBIOSMSCPlayR, lblCBPlayR},
		{cdBIOSMSCPlayT, lblCBPlayT},
		{cdBIOSMSCSeek, lblCBSeek},
		{cdBIOSMSCSeekT, lblCBSeekT},
		{cdBIOSROMRead, lblCBROMRead},
		{cdBIOSROMSeek, lblCBROMSeek},
		{cdBIOSMSCSeek1, lblCBSeek1},
		{cdBIOSROMReadN, lblCBROMReadN},
		{cdBIOSROMReadE, lblCBROMReadE},
		{cdBIOSCDBChk, lblCBCDBChk},
		{cdBIOSCDBStat, lblCBCDBStat},
		{cdBIOSCDBTOCWrite, lblCBCDBTOCWrite},
		{cdBIOSCDBTOCRead, lblCBCDBTOCRead},
		{cdBIOSCDBPause, lblCBCDBPause},
		{scdBIOSFDRSet, lblCBFDRSet},
		{scdBIOSFDRChg, lblCBFDRChg},
		{cdBIOSCDCStart, lblCBCDCStart},
		{cdBIOSCDCStartP, lblCBCDCStart},
		{cdBIOSCDCStop, lblCBCDCStop},
		{cdBIOSCDCStat, lblCBCDCStat},
		{cdBIOSCDCRead, lblCBCDCRead},
		{cdBIOSCDCTrn, lblCBCDCTrn},
		{cdBIOSCDCAck, lblCBCDCAck},
		{cdBIOSSCDInit, lblCBSCDStub},
		{cdBIOSSCDStart, lblCBSCDStub},
		{cdBIOSSCDStop, lblCBSCDStub},
		{cdBIOSSCDStat, lblCBSCDStub},
		{cdBIOSSCDRead, lblCBSCDStub},
		{cdBIOSSCDPQ, lblCBSCDStub},
		{cdBIOSSCDPQL, lblCBSCDStub},
		{cdBIOSLEDSet, lblCBLEDSet},
	} {
		_ = e.CmpI(m68k.SizeW, entry.code, m68k.Dn(m68k.D0))
		_ = e.BccW(m68k.CondEQ, entry.lbl)
	}
	_ = e.BraW(lblCBOK)

	// MSCSTOP ($0002): queue CDD STOP ($01).
	_ = e.Bind(lblCBStop)
	emitQueueSimpleCDDCmd(e, 0x01, true)
	_ = e.BraW(lblCBOK)

	// MSCPAUSEON ($0003): queue CDD PAUSE ($06).
	_ = e.Bind(lblCBPauseOn)
	_ = e.Move(m68k.SizeB, m68k.Imm(5), m68k.AbsL(scdBIOSSubCDDState))
	emitQueueSimpleCDDCmd(e, 0x06, false)
	_ = e.BraW(lblCBOK)

	// MSCPAUSEOFF ($0004): atomically reset AudioActive, restore CDDState=3, and queue CDD RESUME ($07).
	_ = e.Bind(lblCBPauseOff)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubAudioActive))
	_ = e.Move(m68k.SizeB, m68k.Imm(3), m68k.AbsL(scdBIOSSubCDDState))
	_ = e.Move(m68k.SizeB, m68k.Imm(0x07), m68k.AbsL(scdBIOSSubCDDCmd+0))
	for i := 1; i <= 8; i++ {
		_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDCmd+uint32(i)))
	}
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubCDDPending))
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	_ = e.BraW(lblCBOK)

	// MSCSCANFF ($0005): queue CDD FAST FORWARD ($08).
	_ = e.Bind(lblCBScanFF)
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubScanMode))
	emitQueueSimpleCDDCmd(e, 0x08, false)
	_ = e.BraW(lblCBOK)

	// MSCSCANFR ($0006): queue CDD FAST REVERSE ($09).
	_ = e.Bind(lblCBScanFR)
	_ = e.Move(m68k.SizeB, m68k.Imm(2), m68k.AbsL(scdBIOSSubScanMode))
	emitQueueSimpleCDDCmd(e, 0x09, false)
	_ = e.BraW(lblCBOK)

	// MSCSCANOFF ($0007): return to normal play via CDD RESUME ($07).
	_ = e.Bind(lblCBScanOff)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubScanMode))
	emitQueueSimpleCDDCmd(e, 0x07, false)
	_ = e.BraW(lblCBOK)

	// ROMPAUSEON ($0008): pause data read and queue CDD PAUSE ($06).
	_ = e.Bind(lblCBROMPauseOn)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCReading))
	_ = e.Move(m68k.SizeB, m68k.Imm(5), m68k.AbsL(scdBIOSSubCDDState))
	emitQueueSimpleCDDCmd(e, 0x06, false)
	_ = e.BraW(lblCBOK)

	// ROMPAUSEOFF ($0009): resume data read and queue CDD RESUME ($07).
	_ = e.Bind(lblCBROMPauseOff)
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubCDCReading))
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubCDDState))
	emitQueueSimpleCDDCmd(e, 0x07, false)
	_ = e.BraW(lblCBOK)

	// DRVOPEN ($000F): queue CDD TRAY OPEN ($0C) and clear disc/TOC/FIFO state.
	_ = e.Bind(lblCBDRVOpen)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubTOCValid))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubTOCScanNext))
	emitResetCDCFIFO(e)
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	emitQueueSimpleCDDCmd(e, 0x0C, true)
	_ = e.BraW(lblCBOK)

	// DRVINIT ($0010): ensure HOCK=1, clear reading/CDD/TOC state, populate/query TOC.
	_ = e.Bind(lblCBDRVInit)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.Move(m68k.SizeB, m68k.Imm(0x04), m68k.AbsL(scdBIOSSubCDDCtrl))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDState))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubTOCValid))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubTOCScanNext))
	emitResetCDCFIFO(e)
	emitClearAudioTrackState(e)
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	_ = e.BsrW(b.lblInitDefaultTOC)
	_ = e.BraW(lblCBOK)

	// MSCPLAY ($0011) / MSCPLAY1 ($0012) / MSCPLAYR ($0013) / MSCSEEK ($0015) / MSCSEEK1 ($0019):
	// (A0).W = 1-based track number. Validate bounds before mutating state, then queue
	// CDD REQUEST(5, track_bcd) so CDD ISR plays or seeks it.
	lblCBTrackCommon := e.NewLabel()
	lblCBTrackTOCOK := e.NewLabel()
	lblCBTrackInvalid := e.NewLabel()
	_ = e.Bind(lblCBPlayR)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskD1, m68k.PreDec(m68k.SP))
	_ = e.Move(m68k.SizeW, m68k.Imm((scdAudioModeSingleLoop<<8)|2), m68k.Dn(m68k.D1))
	_ = e.BraS(lblCBTrackCommon)

	_ = e.Bind(lblCBPlay1)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskD1, m68k.PreDec(m68k.SP))
	_ = e.Move(m68k.SizeW, m68k.Imm((scdAudioModeSingleStop<<8)|2), m68k.Dn(m68k.D1))
	_ = e.BraS(lblCBTrackCommon)

	_ = e.Bind(lblCBPlay)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskD1, m68k.PreDec(m68k.SP))
	_ = e.Move(m68k.SizeW, m68k.Imm(2), m68k.Dn(m68k.D1))
	_ = e.BraS(lblCBTrackCommon)

	_ = e.Bind(lblCBSeek)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskD1, m68k.PreDec(m68k.SP))
	_ = e.Move(m68k.SizeW, m68k.Imm(4), m68k.Dn(m68k.D1))
	_ = e.BraS(lblCBTrackCommon)

	_ = e.Bind(lblCBSeek1)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskD1, m68k.PreDec(m68k.SP))
	_ = e.Move(m68k.SizeW, m68k.Imm((scdAudioModeSingleStop<<8)|4), m68k.Dn(m68k.D1))

	_ = e.Bind(lblCBTrackCommon)
	_ = e.Move(m68k.SizeW, m68k.Ind(m68k.A0), m68k.Dn(m68k.D0))
	_ = e.CmpI(m68k.SizeW, 1, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondLO, lblCBTrackInvalid)
	_ = e.CmpI(m68k.SizeW, 99, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondHI, lblCBTrackInvalid)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubTOCValid))
	_ = e.BccS(m68k.CondEQ, lblCBTrackTOCOK)
	_ = e.Cmp(m68k.SizeB, m68k.AbsL(scdBIOSSubTOCLast), m68k.D0)
	_ = e.BccS(m68k.CondHI, lblCBTrackInvalid)
	_ = e.Bind(lblCBTrackTOCOK)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubCDDState))
	_ = e.LsrImm(m68k.SizeW, 8, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubCDDAudioLp))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubScanMode))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubAudioActive))
	_ = e.Clr(m68k.SizeL, m68k.AbsL(scdBIOSSubAudioEnd))
	emitResetCDCFIFO(e)
	_ = e.BsrW(b.lblQueueTrackReq)
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD0|m68k.MaskD1)
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	_ = e.BraW(lblCBOK)

	_ = e.Bind(lblCBTrackInvalid)
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD0|m68k.MaskD1)
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	_ = e.BraW(lblCBNotReady)

	// MSCPLAYT ($0014): play audio starting from BCD MSF at (A0).L.
	_ = e.Bind(lblCBPlayT)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.PreDec(m68k.SP))
	emitResetCDCFIFO(e)
	emitClearAudioTrackState(e)
	_ = e.Move(m68k.SizeB, m68k.Imm(3), m68k.AbsL(scdBIOSSubCDDState))
	_ = e.Move(m68k.SizeL, m68k.Ind(m68k.A0), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubAudioStart))
	_ = e.BsrW(b.lblQueuePlayMSF)
	_ = e.Move(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.Dn(m68k.D0))
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	_ = e.BraW(lblCBOK)

	// MSCSEEKT ($0016): seek to BCD MSF at (A0).L.
	_ = e.Bind(lblCBSeekT)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.PreDec(m68k.SP))
	emitResetCDCFIFO(e)
	emitClearAudioTrackState(e)
	_ = e.Move(m68k.SizeB, m68k.Imm(5), m68k.AbsL(scdBIOSSubCDDState))
	_ = e.Move(m68k.SizeL, m68k.Ind(m68k.A0), m68k.Dn(m68k.D0))
	_ = e.BsrW(b.lblQueueSeekMSF)
	_ = e.Move(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.Dn(m68k.D0))
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	_ = e.BraW(lblCBOK)

	// ROMSEEK ($0018): seek to data LBA at (A0).L.
	_ = e.Bind(lblCBROMSeek)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.PreDec(m68k.SP))
	_ = e.Move(m68k.SizeL, m68k.Ind(m68k.A0), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubCDCTargLBA))
	_ = e.BsrW(b.lblLbaToBCD)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubCDCTargMSF))
	emitResetCDCFIFO(e)
	emitClearAudioTrackState(e)
	_ = e.Move(m68k.SizeB, m68k.Imm(5), m68k.AbsL(scdBIOSSubCDDState))
	_ = e.BsrW(b.lblQueueSeekMSF)
	_ = e.Move(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.Dn(m68k.D0))
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	_ = e.BraW(lblCBOK)

	// ROMREAD ($0017), ROMREADN ($0020), ROMREADE ($0021):
	// ROMREAD: A0 -> [LBA.L]. ROMREADN: A0 -> [LBA.L, count.L]. ROMREADE: A0 -> [startLBA.L, endLBA.L].
	lblCBROMReadCommon := e.NewLabel()
	_ = e.Bind(lblCBROMRead)
	_ = e.Move(m68k.SizeL, m68k.Imm(0xFFFFFFFF), m68k.Dn(m68k.D1))
	_ = e.BraS(lblCBROMReadCommon)
	_ = e.Bind(lblCBROMReadN)
	_ = e.Move(m68k.SizeL, m68k.Disp(4, m68k.A0), m68k.Dn(m68k.D1))
	_ = e.BraS(lblCBROMReadCommon)
	_ = e.Bind(lblCBROMReadE)
	lblROMReadEOK := e.NewLabel()
	_ = e.Move(m68k.SizeL, m68k.Disp(4, m68k.A0), m68k.Dn(m68k.D1)) // endLBA
	_ = e.Sub(m68k.SizeL, m68k.Disp(0, m68k.A0), m68k.Dn(m68k.D1))  // end - start
	_ = e.BccS(m68k.CondCC, lblROMReadEOK)
	_ = e.MoveQ(0, m68k.D1)
	_ = e.Bind(lblROMReadEOK)
	_ = e.AddQ(m68k.SizeL, 1, m68k.Dn(m68k.D1)) // count = end - start + 1
	_ = e.Bind(lblCBROMReadCommon)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	emitCDCRegWrite(e, 1, 0x20)  // IFCTRL: DECIEN=1 (re-enable after CDCSTOP)
	emitCDCRegWrite(e, 10, 0x84) // CTRL0: DECEN=1, WRRQ=1 (re-enable decoder)
	_ = e.Move(m68k.SizeL, m68k.Disp(0, m68k.A0), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubCDCTargLBA))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubCDCRemSec))
	_ = e.BsrW(b.lblLbaToBCD)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubCDCTargMSF))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCSecReady))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCFIFOHead))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCFIFOTail))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCFIFOCnt))
	emitClearAudioTrackState(e)
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubCDCReading))
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubCDDState))
	_ = e.BsrW(b.lblQueuePlayMSF)
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	_ = e.BraW(lblCBOK)

	// CDBCHK ($0080): Carry=0 if BIOS ready, Carry=1 if CDD command pending.
	_ = e.Bind(lblCBCDBChk)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDPending))
	_ = e.BccW(m68k.CondNE, lblCBNotReady)
	_ = e.BraW(lblCBOK)

	// CDBSTAT ($0081): populate 32-byte status struct (Mega-CD BIOS Manual p. 20-21)
	// and return pointer in A0:
	//   +0..1:  bios_status.w [drv(15..12)|msc(11..8)|0(7..4)|rom(3..0)]
	//   +2..3:  led.w
	//   +4..23: cdd_status[20] (BP0=status, BP1=report, BP3=track, BP12=first, BP13=last, BP15=flag)
	//   +24..27: volume.l (master<<16 | vol)
	//   +28..31: header.l (min:sec:frame:mode)
	_ = e.Bind(lblCBCDBStat)
	lblStatData := e.NewLabel()
	lblStatSeek := e.NewLabel()
	lblStatAudio := e.NewLabel()
	lblStatPaused := e.NewLabel()
	lblStatWrite := e.NewLabel()
	lblStatFlagAudio := e.NewLabel()
	lblStatFlagDone := e.NewLabel()
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.PreDec(m68k.SP))
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubCDBStatBuf), m68k.A0)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDState), m68k.Dn(m68k.D0))
	_ = e.CmpI(m68k.SizeB, 1, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblStatData)
	_ = e.CmpI(m68k.SizeB, 2, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblStatSeek)
	_ = e.CmpI(m68k.SizeB, 3, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblStatAudio)
	_ = e.CmpI(m68k.SizeB, 4, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblStatSeek)
	_ = e.CmpI(m68k.SizeB, 6, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblStatSeek)
	_ = e.CmpI(m68k.SizeB, 7, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblStatSeek)
	_ = e.CmpI(m68k.SizeB, 5, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblStatPaused)
	_ = e.Clr(m68k.SizeW, m68k.Disp(0, m68k.A0)) // $0000: stopped / read complete
	_ = e.BraS(lblStatWrite)
	_ = e.Bind(lblStatData)
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0101), m68k.Disp(0, m68k.A0)) // $0101: playing data + reading data
	_ = e.BraS(lblStatWrite)
	_ = e.Bind(lblStatSeek)
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0800), m68k.Disp(0, m68k.A0)) // $0800: seeking
	_ = e.BraS(lblStatWrite)
	_ = e.Bind(lblStatAudio)
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0100), m68k.Disp(0, m68k.A0)) // $0100: playing music
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubScanMode))
	_ = e.BccS(m68k.CondEQ, lblStatWrite)
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0300), m68k.Disp(0, m68k.A0)) // $0300: scanning music
	_ = e.BraS(lblStatWrite)
	_ = e.Bind(lblStatPaused)
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0500), m68k.Disp(0, m68k.A0)) // $0500: paused
	_ = e.Bind(lblStatWrite)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSSubLEDMode), m68k.Disp(2, m68k.A0))
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+0), m68k.Disp(4, m68k.A0)) // BP0: status
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDStatus+1), m68k.Disp(5, m68k.A0)) // BP1: report
	_ = e.Clr(m68k.SizeB, m68k.Disp(6, m68k.A0))                                    // BP2: control
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDReqTrack), m68k.Disp(7, m68k.A0)) // BP3: song# (hex)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubAbsTime), m68k.Disp(8, m68k.A0))     // BP4..7: abs time
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubRelTime), m68k.Disp(12, m68k.A0))    // BP8..11: rel time
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubTOCFirst), m68k.Disp(16, m68k.A0))   // BP12: first track
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubTOCLast), m68k.Disp(17, m68k.A0))    // BP13: last track
	_ = e.Clr(m68k.SizeB, m68k.Disp(18, m68k.A0))                                   // BP14: drive version
	_ = e.CmpI(m68k.SizeB, 1, m68k.AbsL(scdBIOSSubCDDState))
	_ = e.BccS(m68k.CondNE, lblStatFlagAudio)
	_ = e.Move(m68k.SizeB, m68k.Imm(0x04), m68k.Disp(19, m68k.A0)) // BP15: data flag (bit 2)
	_ = e.BraS(lblStatFlagDone)
	_ = e.Bind(lblStatFlagAudio)
	_ = e.Clr(m68k.SizeB, m68k.Disp(19, m68k.A0)) // BP15: music flag
	_ = e.Bind(lblStatFlagDone)
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubLeadOut), m68k.Disp(20, m68k.A0))    // BP16..19: lead-out time
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0400), m68k.Disp(24, m68k.A0))                // volume master
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSSubFaderVol), m68k.Disp(26, m68k.A0))   // volume current
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubCDCLastHdr), m68k.Disp(28, m68k.A0)) // header.l
	_ = e.Move(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.Dn(m68k.D0))
	_ = e.BraW(lblCBOK)

	// CDBTOCWRITE ($0082): record user TOC work buffer pointer in A0.
	_ = e.Bind(lblCBCDBTOCWrite)
	_ = e.Move(m68k.SizeL, m68k.An(m68k.A0), m68k.AbsL(scdBIOSSubTOCWorkPtr))
	_ = e.BraW(lblCBOK)

	// CDBTOCREAD ($0083) (Mega-CD BIOS Manual p. 21):
	// IN:  D1.W = 1-based track# (hex, 1..99)
	// OUT: D0.L = (M_bcd<<24)|(S_bcd<<16)|(F_bcd<<8)|TNO (low byte = 0 if error)
	//      D1.B = track type ($00 = CD-DA track, $FF = CD-ROM track)
	_ = e.Bind(lblCBCDBTOCRead)
	lblTOCReadErr := e.NewLabel()
	_ = e.Move(m68k.SizeL, m68k.An(m68k.A0), m68k.PreDec(m68k.SP))
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.Dn(m68k.D0))
	_ = e.CmpI(m68k.SizeW, 1, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondLO, lblTOCReadErr)
	_ = e.CmpI(m68k.SizeW, 99, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondHI, lblTOCReadErr)
	_ = e.Cmp(m68k.SizeB, m68k.AbsL(scdBIOSSubTOCLast), m68k.D0)
	_ = e.BccS(m68k.CondHI, lblTOCReadErr)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.Dn(m68k.D1)) // D1.B = TNO (saved)
	_ = e.LslImm(m68k.SizeL, 2, m68k.D0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubTOCTable), m68k.A0)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D0), m68k.A0)
	_ = e.Move(m68k.SizeL, m68k.Ind(m68k.A0), m68k.Dn(m68k.D0)) // MM:SS:FF:flag
	_ = e.AndI(m68k.SizeL, 0xFFFFFF00, m68k.Dn(m68k.D0))
	_ = e.Or(m68k.SizeB, m68k.Dn(m68k.D1), m68k.Dn(m68k.D0))        // low byte = TNO
	_ = e.Move(m68k.SizeB, m68k.Disp(3, m68k.A0), m68k.Dn(m68k.D1)) // D1.B = $FF (ROM) / $00 (CD-DA)
	_ = e.MoveA(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.A0)
	_ = e.BraW(lblCBOK)
	_ = e.Bind(lblTOCReadErr)
	_ = e.MoveQ(0, m68k.D0)
	_ = e.MoveQ(0, m68k.D1)
	_ = e.MoveA(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.A0)
	_ = e.BraW(lblCBNotReady)

	// CDBPAUSE ($0084): D1.W = pause-to-standby delay timer.
	_ = e.Bind(lblCBCDBPause)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubPauseDelay))
	_ = e.BraW(lblCBOK)

	// FDRSET ($0085): D1.W = volume ($0000..$0400) -> immediate snap (stepRate = 0).
	// FDRCHG ($0086): D1.L = (targetVol<<16)|stepRate -> snap if rate==0||>=$0400, else ramp at 75 Hz.
	lblFDRCommon := e.NewLabel()
	lblFDRClamped := e.NewLabel()
	lblFDRSnap := e.NewLabel()
	lblFDRDone := e.NewLabel()
	_ = e.Bind(lblCBFDRSet)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskD1, m68k.PreDec(m68k.SP))
	_ = e.MoveQ(0, m68k.D0)
	_ = e.BraS(lblFDRCommon)

	_ = e.Bind(lblCBFDRChg)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskD1, m68k.PreDec(m68k.SP))
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.Dn(m68k.D0)) // D0.W = stepRate
	_ = e.Swap(m68k.D1)                                        // D1.W = targetVol

	_ = e.Bind(lblFDRCommon)
	_ = e.AndI(m68k.SizeW, 0x07FF, m68k.Dn(m68k.D1))
	_ = e.CmpI(m68k.SizeW, 0x0400, m68k.Dn(m68k.D1))
	_ = e.BccS(m68k.CondLS, lblFDRClamped)
	_ = e.Move(m68k.SizeW, m68k.Imm(0x0400), m68k.Dn(m68k.D1))
	_ = e.Bind(lblFDRClamped)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubFaderTarg))
	_ = e.Tst(m68k.SizeW, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblFDRSnap)
	_ = e.CmpI(m68k.SizeW, 0x0400, m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondHS, lblFDRSnap)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubFaderStep))
	_ = e.BraS(lblFDRDone)
	_ = e.Bind(lblFDRSnap)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubFaderVol))
	_ = e.Clr(m68k.SizeW, m68k.AbsL(scdBIOSSubFaderStep))
	_ = e.LslImm(m68k.SizeW, 4, m68k.D1)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubFader))
	_ = e.Bind(lblFDRDone)
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD0|m68k.MaskD1)
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	_ = e.BraW(lblCBOK)

	// CDCSTART ($0087) / CDCSTARTP ($0088): enable LC89510 decoder and mark reading.
	_ = e.Bind(lblCBCDCStart)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	emitCDCRegWrite(e, 1, 0x20)  // IFCTRL: DECIEN=1
	emitCDCRegWrite(e, 10, 0x84) // CTRL0: DECEN=1, WRRQ=1
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubCDCReading))
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	_ = e.BraW(lblCBOK)

	// CDCSTOP ($0089): stop LC89510 decoder and clear reading/FIFO state.
	_ = e.Bind(lblCBCDCStop)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	emitCDCRegWrite(e, 10, 0x00) // CTRL0: DECEN=0
	emitResetCDCFIFO(e)
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	_ = e.BraW(lblCBOK)

	// SCDINIT..SCDPQL ($008E..$0094): clean ready/no-op stubs.
	_ = e.Bind(lblCBSCDStub)
	_ = e.MoveQ(0, m68k.D0)
	_ = e.BraW(lblCBOK)

	// LEDSET ($0095): store LED mode in D1.W.
	_ = e.Bind(lblCBLEDSet)
	_ = e.Move(m68k.SizeW, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubLEDMode))
	_ = e.BraW(lblCBOK)

	// CDCSTAT ($008A): Carry=0 if at least 1 sector buffered in FIFO, Carry=1 otherwise.
	_ = e.Bind(lblCBCDCStat)
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCFIFOCnt))
	_ = e.BccW(m68k.CondEQ, lblCBNotReady)
	_ = e.BraW(lblCBOK)

	// CDCREAD ($008B): Carry=0 + D0.L=header if sector ready in FIFO, Carry=1 otherwise.
	// Peeks FIFO[head], latches CDCLastHdr/CDCLastPT, and when CDCMode ($FF8004) is
	// configured for Main-CPU read (DD=2) or hardware DMA (DD=4 PCM, 5 PRG-RAM, 7 Word RAM),
	// starts the LC89510 transfer immediately with interrupts masked (DTACK left for CDCACK).
	_ = e.Bind(lblCBCDCRead)
	lblCDCReadStartXfer := e.NewLabel()
	lblCDCReadNoDMA := e.NewLabel()
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCFIFOCnt))
	_ = e.BccW(m68k.CondEQ, lblCBNotReady)
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD1|m68k.MaskA0, m68k.PreDec(m68k.SP))
	// Peek FIFO[head] -> latch CDCLastHdr and CDCLastPT.
	_ = e.MoveQ(0, m68k.D0)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCFIFOHead), m68k.Dn(m68k.D0))
	_ = e.LslImm(m68k.SizeW, 3, m68k.D0)
	_ = e.MoveA(m68k.SizeL, m68k.Imm(scdBIOSSubCDCFIFOBuf), m68k.A0)
	_ = e.AddA(m68k.SizeL, m68k.Dn(m68k.D0), m68k.A0)
	_ = e.Move(m68k.SizeL, m68k.Disp(0, m68k.A0), m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubCDCLastHdr))
	_ = e.Move(m68k.SizeW, m68k.Disp(4, m68k.A0), m68k.AbsL(scdBIOSSubCDCLastPT))
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCMode), m68k.Dn(m68k.D1))
	_ = e.AndI(m68k.SizeB, 0x07, m68k.Dn(m68k.D1))
	_ = e.CmpI(m68k.SizeB, 2, m68k.Dn(m68k.D1))
	_ = e.BccS(m68k.CondEQ, lblCDCReadStartXfer)
	_ = e.CmpI(m68k.SizeB, 4, m68k.Dn(m68k.D1))
	_ = e.BccS(m68k.CondLO, lblCDCReadNoDMA)
	_ = e.Bind(lblCDCReadStartXfer)
	// Start 2048-byte CDC transfer from (cdcLastPT + 4) & 0x3FFF.
	_ = e.MoveQ(0, m68k.D1)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSSubCDCLastPT), m68k.Dn(m68k.D1))
	_ = e.AddQ(m68k.SizeW, 4, m68k.Dn(m68k.D1))
	_ = e.AndI(m68k.SizeW, 0x3FFF, m68k.Dn(m68k.D1))
	_ = e.Move(m68k.SizeB, m68k.Imm(2), m68k.AbsL(scdBIOSSubCDCRS0)) // DBCL (reg 2)
	_ = e.Move(m68k.SizeB, m68k.Imm(0xFF), m68k.AbsL(scdBIOSSubCDCRS1))
	_ = e.Move(m68k.SizeB, m68k.Imm(0x07), m68k.AbsL(scdBIOSSubCDCRS1))   // DBCH (reg 3)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubCDCRS1)) // DACL (reg 4)
	_ = e.LsrImm(m68k.SizeW, 8, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubCDCRS1)) // DACH (reg 5)
	emitCDCRegWrite(e, 1, 0x22)                                           // IFCTRL: DECIEN | DOUTEN
	emitCDCRegWrite(e, 6, 0x00)                                           // DTTRG: start transfer
	_ = e.Bind(lblCDCReadNoDMA)
	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD1|m68k.MaskA0)
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	_ = e.BraW(lblCBOK)

	// CDCTRN ($008C): transfer 2048 bytes to (A0)+ and 4-byte header to (A1)+.
	_ = e.Bind(lblCBCDCTrn)
	lblWaitDSR := e.NewLabel()
	lblTrnLoop := e.NewLabel()
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.MoveMToMem(m68k.SizeL, m68k.MaskD0|m68k.MaskD1, m68k.PreDec(m68k.SP))

	// Write 4-byte header to (A1)+.
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubCDCLastHdr), m68k.PostInc(m68k.A1))

	// Compute CDC RAM start offset = (cdcLastPT + 4) & 0x3FFF (skip 4-byte Mode 1 header).
	_ = e.MoveQ(0, m68k.D1)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSSubCDCLastPT), m68k.Dn(m68k.D1))
	_ = e.AddQ(m68k.SizeW, 4, m68k.Dn(m68k.D1))
	_ = e.AndI(m68k.SizeW, 0x3FFF, m68k.Dn(m68k.D1))

	// Configure CDC for Sub-CPU host read (DD=3), 2048 bytes (DBC=$07FF), DAC=D1.
	_ = e.Move(m68k.SizeB, m68k.Imm(0x03), m68k.AbsL(scdBIOSSubCDCMode))
	_ = e.Move(m68k.SizeB, m68k.Imm(2), m68k.AbsL(scdBIOSSubCDCRS0)) // DBCL (reg 2)
	_ = e.Move(m68k.SizeB, m68k.Imm(0xFF), m68k.AbsL(scdBIOSSubCDCRS1))
	_ = e.Move(m68k.SizeB, m68k.Imm(0x07), m68k.AbsL(scdBIOSSubCDCRS1))   // DBCH (reg 3)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubCDCRS1)) // DACL (reg 4)
	_ = e.LsrImm(m68k.SizeW, 8, m68k.D1)
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D1), m68k.AbsL(scdBIOSSubCDCRS1)) // DACH (reg 5)
	emitCDCRegWrite(e, 1, 0x22)                                           // IFCTRL: DECIEN | DOUTEN
	emitCDCRegWrite(e, 6, 0x00)                                           // DTTRG: start transfer

	// Wait for DSR (bit 6 of $FF8004) == 1, then read 1024 words from $FF8008.
	_ = e.Bind(lblWaitDSR)
	_ = e.BtstImm(6, m68k.AbsL(scdBIOSSubCDCMode))
	_ = e.BccS(m68k.CondEQ, lblWaitDSR)

	_ = e.Move(m68k.SizeW, m68k.Imm(1023), m68k.Dn(m68k.D0))
	_ = e.Bind(lblTrnLoop)
	_ = e.Move(m68k.SizeW, m68k.AbsL(scdBIOSSubCDCHost), m68k.PostInc(m68k.A0))
	_ = e.DBcc(m68k.CondRA, m68k.D0, lblTrnLoop)

	// Acknowledge transfer end (DTACK) and clear DOUTEN.
	emitCDCRegWrite(e, 7, 0x00) // DTACK
	emitCDCRegWrite(e, 1, 0x20) // IFCTRL: DECIEN only

	_ = e.MoveMFromMem(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.MaskD0|m68k.MaskD1)
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))
	_ = e.BraW(lblCBOK)

	// CDCACK ($008D): acknowledge any CDC DMA transfer, pop FIFO entry, decrement RemSec.
	_ = e.Bind(lblCBCDCAck)
	lblAckNoPop := e.NewLabel()
	lblAckDone := e.NewLabel()
	_ = e.MoveFromSR(m68k.PreDec(m68k.SP))
	_ = e.OrISR(0x0700)
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.PreDec(m68k.SP))
	emitCDCRegWrite(e, 7, 0x00) // DTACK (clears EDT/DTEI after DMA or host transfer)
	emitCDCRegWrite(e, 1, 0x20) // IFCTRL: DECIEN only
	// Pop one entry from the 4-sector FIFO if non-empty.
	_ = e.Tst(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCFIFOCnt))
	_ = e.BccS(m68k.CondEQ, lblAckNoPop)
	_ = e.Move(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCFIFOHead), m68k.Dn(m68k.D0))
	_ = e.AddQ(m68k.SizeB, 1, m68k.Dn(m68k.D0))
	_ = e.AndI(m68k.SizeB, 3, m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeB, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubCDCFIFOHead))
	_ = e.SubQ(m68k.SizeB, 1, m68k.AbsL(scdBIOSSubCDCFIFOCnt))
	_ = e.BccS(m68k.CondNE, lblAckNoPop)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCSecReady))
	_ = e.Bind(lblAckNoPop)
	// Decrement remaining sector count; if it reaches 0, stop reading and pause CDD.
	_ = e.Move(m68k.SizeL, m68k.AbsL(scdBIOSSubCDCRemSec), m68k.Dn(m68k.D0))
	_ = e.BccS(m68k.CondEQ, lblAckDone)
	_ = e.SubQ(m68k.SizeL, 1, m68k.Dn(m68k.D0))
	_ = e.Move(m68k.SizeL, m68k.Dn(m68k.D0), m68k.AbsL(scdBIOSSubCDCRemSec))
	_ = e.BccS(m68k.CondNE, lblAckDone)
	// Finished all requested sectors: stop reading and queue CDD PAUSE ($06).
	emitResetCDCFIFO(e)
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDState))
	_ = e.Move(m68k.SizeB, m68k.Imm(0x06), m68k.AbsL(scdBIOSSubCDDCmd+0))
	for i := 1; i <= 8; i++ {
		_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDDCmd+uint32(i)))
	}
	_ = e.Move(m68k.SizeB, m68k.Imm(1), m68k.AbsL(scdBIOSSubCDDPending))

	_ = e.Bind(lblAckDone)
	_ = e.Move(m68k.SizeL, m68k.PostInc(m68k.SP), m68k.Dn(m68k.D0))
	_ = e.MoveToSR(m68k.PostInc(m68k.SP))

	_ = e.Bind(lblCBOK)
	_ = e.AndICCR(0xFE) // Clear Carry (success)
	_ = e.Rts()

	_ = e.Bind(lblCBNotReady)
	_ = e.OrICCR(0x01) // Set Carry (not ready)
	_ = e.Rts()
}

// emitResetCDCFIFO clears CDC reading state and resets the 4-entry sector FIFO
// (Head, Tail, Count, and SecReady) atomically. Callers must hold SR >= $0700.
func emitResetCDCFIFO(e *m68k.Emitter) {
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCReading))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCSecReady))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCFIFOHead))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCFIFOTail))
	_ = e.Clr(m68k.SizeB, m68k.AbsL(scdBIOSSubCDCFIFOCnt))
}
