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

package bake

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf16"
)

// VGM command constants matching tools/xgmtool/inc/vgmcom.h.
const (
	vgmDataBlock         = 0x67
	vgmEnd               = 0x66
	vgmSeek              = 0xE0
	vgmWriteSN76489      = 0x50
	vgmWriteYM2612Port0  = 0x52
	vgmWriteYM2612Port1  = 0x53
	vgmWaitNTSCFrame     = 0x62
	vgmWaitPALFrame      = 0x63
	vgmStreamControl     = 0x90
	vgmStreamData        = 0x91
	vgmStreamFrequency   = 0x92
	vgmStreamStartLong   = 0x93
	vgmStreamStop        = 0x94
	vgmStreamStart       = 0x95
	vgmLoopStartInternal = 0x30
	vgmLoopEndInternal   = 0x31
)

// XGM / XGC command constants matching tools/xgmtool/inc/xgmcom.h and xgccom.h.
const (
	xgmFrame        = 0x00
	xgmPSG          = 0x10
	xgmYM2612Port0  = 0x20
	xgmYM2612Port1  = 0x30
	xgmYM2612RegKey = 0x40
	xgmPCM          = 0x50
	xgmLoop         = 0x7E
	xgmEnd          = 0x7F

	xgcPSGTone   = 0x10
	xgcPSGEnv    = 0x18
	xgcState     = 0x60
	xgcFrameSkip = 0x7D
	xgcFrameSize = 0x100 // internal marker (distinct from 1-byte opcodes)
)

const (
	vgmSampleEndDelay     = 400
	vgmSampleMinSize      = 100
	vgmSampleMinDynamic   = 16
	vgmSampleAllowedMarge = 64
	vgmSampleMinMeanDelta = 1.0
)

// VGMToXGC compiles a Sega Mega Drive VGM file into an SGDK XGC binary blob,
// matching tools/xgmtool (vgm -> xgm -> xgc) and src/xgm/z80_xgm.s80.
func VGMToXGC(vgmData []byte) ([]byte, error) {
	vgm, err := parseVGM(vgmData)
	if err != nil {
		return nil, err
	}
	vgm.buildSamples()
	vgm.convertWaits()
	vgm.cleanCommands()
	vgm.cleanSamples()
	vgm.fixKeyCommands()

	xgm := vgmToXGM(vgm)
	xgc := xgmToXGC(xgm)
	return serializeXGC(xgc)
}

type vgmCmd struct {
	cmd  byte
	data []byte
	time int
	// streamResolved links converted 0x93 commands directly to their sample bank entry
	// when needed, in addition to offset/len bytes in data.
}

func (c *vgmCmd) isDataBlock() bool        { return c.cmd == vgmDataBlock }
func (c *vgmCmd) isSeek() bool             { return c.cmd == vgmSeek }
func (c *vgmCmd) isEnd() bool              { return c.cmd == vgmEnd }
func (c *vgmCmd) isLoopStart() bool        { return c.cmd == vgmLoopStartInternal }
func (c *vgmCmd) isLoopEnd() bool          { return c.cmd == vgmLoopEndInternal }
func (c *vgmCmd) isPCM() bool              { return c.cmd&0xF0 == 0x80 }
func (c *vgmCmd) isShortWait() bool        { return c.cmd&0xF0 == 0x70 }
func (c *vgmCmd) isWait() bool             { return c.isShortWait() || (c.cmd >= 0x61 && c.cmd <= 0x63) }
func (c *vgmCmd) isPSGWrite() bool         { return c.cmd == vgmWriteSN76489 }
func (c *vgmCmd) isYM2612Port0Write() bool { return c.cmd == vgmWriteYM2612Port0 }
func (c *vgmCmd) isYM2612Port1Write() bool { return c.cmd == vgmWriteYM2612Port1 }
func (c *vgmCmd) isYM2612Write() bool      { return c.isYM2612Port0Write() || c.isYM2612Port1Write() }
func (c *vgmCmd) isYM2612KeyWrite() bool {
	return c.isYM2612Port0Write() && len(c.data) >= 3 && c.data[1] == 0x28
}
func (c *vgmCmd) isStream() bool {
	return c.cmd >= vgmStreamControl && c.cmd <= vgmStreamStart
}
func (c *vgmCmd) waitValue() int {
	if c.isShortWait() {
		return int(c.cmd&0x0F) + 1
	}
	if c.isPCM() {
		return int(c.cmd & 0x0F)
	}
	switch c.cmd {
	case 0x61:
		return int(binary.LittleEndian.Uint16(c.data[1:3]))
	case 0x62:
		return 0x2DF // 735 samples
	case 0x63:
		return 0x372 // 882 samples
	}
	return 0
}

func vgmCmdSize(data []byte, off int) (int, error) {
	if off >= len(data) {
		return 0, errors.New("xgm: unexpected end of VGM command stream")
	}
	c := data[off]
	switch c {
	case 0x4F, 0x50:
		return 2, nil
	case 0x51, 0x52, 0x53, 0x54, 0x55, 0x56, 0x57, 0x58,
		0x59, 0x5A, 0x5B, 0x5C, 0x5D, 0x5E, 0x5F, 0x61:
		return 3, nil
	case 0x62, 0x63, 0x66:
		return 1, nil
	case 0x67:
		if off+7 > len(data) {
			return 0, errors.New("xgm: truncated VGM 0x67 data block")
		}
		return 7 + int(binary.LittleEndian.Uint32(data[off+3:off+7])), nil
	case 0x68:
		if off+12 > len(data) {
			return 0, errors.New("xgm: truncated VGM 0x68 PCM RAM write")
		}
		sz := int(data[off+9]) | (int(data[off+10]) << 8) | (int(data[off+11]) << 16)
		return 12 + sz, nil
	case 0x90, 0x91, 0x95:
		return 5, nil
	case 0x92:
		return 6, nil
	case 0x93:
		return 11, nil
	case 0x94:
		return 2, nil
	}
	switch c >> 4 {
	case 0x3:
		return 2, nil
	case 0x4:
		return 3, nil
	case 0x7, 0x8:
		return 1, nil
	case 0xA, 0xB:
		return 3, nil
	case 0xC, 0xD:
		return 4, nil
	case 0xE, 0xF:
		return 5, nil
	}
	return 1, nil
}

type vgmSample struct {
	id         int
	dataOffset int
	length     int
	rate       int
}

func (s *vgmSample) frameSize() int {
	if s.rate > 0 {
		return s.rate / 60
	}
	return 4000 / 60
}

type vgmSampleBank struct {
	id      int
	data    []byte // raw PCM payload bytes (without the 7-byte 0x67 header)
	samples []*vgmSample
}

func (b *vgmSampleBank) getByOffset(off int) *vgmSample {
	for _, s := range b.samples {
		if absInt(s.dataOffset-off) < s.frameSize() {
			return s
		}
	}
	return nil
}

func (b *vgmSampleBank) getByID(id int) *vgmSample {
	for _, s := range b.samples {
		if s.id == id {
			return s
		}
	}
	return nil
}

func (b *vgmSampleBank) addSample(dataOffset, length, rate int) *vgmSample {
	if s := b.getByOffset(dataOffset); s != nil {
		if s.rate == 0 {
			s.rate = rate
			s.length = length
		} else if s.length < length {
			s.length = length
		}
		return s
	}
	s := &vgmSample{
		id:         len(b.samples),
		dataOffset: dataOffset,
		length:     length,
		rate:       rate,
	}
	b.samples = append(b.samples, s)
	return s
}

func makeStreamFreqCmd(bankID, rate int) *vgmCmd {
	d := []byte{vgmStreamFrequency, byte(bankID), byte(rate), byte(rate >> 8), 0, 0}
	return &vgmCmd{cmd: vgmStreamFrequency, data: d, time: -1}
}

func makeStreamStartLongCmd(bankID int, s *vgmSample, length int) *vgmCmd {
	adjLen := length
	if adjLen > s.length {
		adjLen = s.length
	}
	d := []byte{
		vgmStreamStartLong,
		byte(bankID),
		byte(s.dataOffset), byte(s.dataOffset >> 8), byte(s.dataOffset >> 16), 0,
		0x01,
		byte(adjLen), byte(adjLen >> 8), byte(adjLen >> 16), 0,
	}
	return &vgmCmd{cmd: vgmStreamStartLong, data: d, time: -1}
}

func makeStreamStopCmd(bankID int) *vgmCmd {
	return &vgmCmd{cmd: vgmStreamStop, data: []byte{vgmStreamStop, byte(bankID)}, time: -1}
}

type vgmDoc struct {
	version         int
	offsetStart     int
	offsetEnd       int
	lenInSample     int
	loopStart       int
	loopLenInSample int
	rate            int
	gd3             *gd3Tag
	sampleBanks     []*vgmSampleBank
	cmds            []*vgmCmd
}

type gd3Tag struct {
	trackEN string
	gameEN  string
	authorEN string
	date    string
	conv    string
	notes   string
}

func parseGD3(data []byte) (*gd3Tag, error) {
	if len(data) < 12 || !strings.EqualFold(string(data[:4]), "Gd3 ") {
		return nil, errors.New("xgm: invalid GD3 header")
	}
	pos := 12
	readWide := func() string {
		var u []uint16
		for pos+1 < len(data) {
			ch := binary.LittleEndian.Uint16(data[pos:])
			pos += 2
			if ch == 0 {
				break
			}
			u = append(u, ch)
		}
		return string(utf16.Decode(u))
	}
	trackEN := readWide()
	_ = readWide() // trackJP
	gameEN := readWide()
	_ = readWide() // gameJP
	_ = readWide() // sysEN
	_ = readWide() // sysJP
	authorEN := readWide()
	_ = readWide() // authorJP
	date := readWide()
	conv := readWide()
	notes := readWide()

	const sig = "Optimized with XGMTool"
	if !strings.HasSuffix(conv, sig) {
		conv += " - " + sig
	}
	return &gd3Tag{
		trackEN:  trackEN,
		gameEN:   gameEN,
		authorEN: authorEN,
		date:     date,
		conv:     conv,
		notes:    notes,
	}, nil
}

func parseVGM(data []byte) (*vgmDoc, error) {
	if len(data) < 0x40 || !strings.EqualFold(string(data[:4]), "VGM ") {
		return nil, errors.New("xgm: input is not a valid VGM file")
	}
	ver := int(data[0x08])
	offsetStart := 0x40
	if ver >= 0x50 {
		rel := int(binary.LittleEndian.Uint32(data[0x34:0x38]))
		if rel != 0 {
			offsetStart = 0x34 + rel
		}
	}
	offsetEnd := 0x04 + int(binary.LittleEndian.Uint32(data[0x04:0x08]))
	if offsetEnd > len(data) {
		offsetEnd = len(data)
	}
	if offsetStart < 0x40 || offsetStart >= offsetEnd {
		return nil, fmt.Errorf("xgm: invalid VGM data bounds [%d..%d)", offsetStart, offsetEnd)
	}

	loopStart := int(binary.LittleEndian.Uint32(data[0x1C:0x20]))
	if loopStart != 0 {
		loopStart += 0x1C
	}
	rate := 60
	if binary.LittleEndian.Uint32(data[0x24:0x28]) == 50 {
		rate = 50
	}

	var gd3 *gd3Tag
	if gd3Rel := int(binary.LittleEndian.Uint32(data[0x14:0x18])); gd3Rel != 0 {
		gd3Off := 0x14 + gd3Rel
		if gd3Off < len(data) {
			var err error
			gd3, err = parseGD3(data[gd3Off:])
			if err != nil {
				return nil, err
			}
		}
	}

	doc := &vgmDoc{
		version:         ver,
		offsetStart:     offsetStart,
		offsetEnd:       offsetEnd,
		lenInSample:     int(binary.LittleEndian.Uint32(data[0x18:0x1C])),
		loopStart:       loopStart,
		loopLenInSample: int(binary.LittleEndian.Uint32(data[0x20:0x24])),
		rate:            rate,
		gd3:             gd3,
	}

	t := 0
	loopTimeSt := -1
	off := offsetStart
	for off < offsetEnd {
		if loopTimeSt == -1 && doc.loopStart != 0 && off >= doc.loopStart {
			doc.cmds = append(doc.cmds, &vgmCmd{cmd: vgmLoopStartInternal, time: t})
			loopTimeSt = t
		}
		sz, err := vgmCmdSize(data, off)
		if err != nil {
			return nil, err
		}
		if off+sz > len(data) {
			return nil, errors.New("xgm: truncated VGM command")
		}
		c := &vgmCmd{cmd: data[off], data: data[off : off+sz], time: t}
		t += c.waitValue()
		off += sz
		if !c.isEnd() {
			doc.cmds = append(doc.cmds, c)
		}
		if loopTimeSt >= 0 && doc.loopLenInSample != 0 && (t-loopTimeSt) > doc.loopLenInSample {
			doc.cmds = append(doc.cmds, &vgmCmd{cmd: vgmLoopEndInternal, time: t})
			loopTimeSt = -2
		}
		if c.isEnd() {
			break
		}
	}

	if loopTimeSt >= 0 && doc.loopLenInSample != 0 {
		delta := doc.loopLenInSample - (t - loopTimeSt)
		if delta > 44100/100 {
			comWait := byte(vgmWaitNTSCFrame)
			if doc.rate == 50 {
				comWait = vgmWaitPALFrame
			}
			doc.cmds = append(doc.cmds, &vgmCmd{cmd: comWait, data: []byte{comWait}, time: t})
			if doc.rate == 60 {
				t += 44100 / 60
			} else {
				t += 44100 / 50
			}
		}
		doc.cmds = append(doc.cmds, &vgmCmd{cmd: vgmLoopEndInternal, time: t})
	}
	doc.cmds = append(doc.cmds, &vgmCmd{cmd: vgmEnd, data: []byte{vgmEnd}, time: t})
	return doc, nil
}

func (v *vgmDoc) getBank(id int) *vgmSampleBank {
	for _, b := range v.sampleBanks {
		if b.id == id {
			return b
		}
	}
	return nil
}

func (v *vgmDoc) buildSamples() {
	for _, c := range v.cmds {
		if !c.isDataBlock() {
			continue
		}
		bankID := int(c.data[2])
		payload := c.data[7:]
		bank := v.getBank(bankID)
		if bank == nil {
			bank = &vgmSampleBank{
				id:      bankID,
				data:    append([]byte(nil), payload...),
				samples: []*vgmSample{{id: 0, dataOffset: 0, length: len(payload), rate: 0}},
			}
			v.sampleBanks = append(v.sampleBanks, bank)
		} else {
			oldLen := len(bank.data)
			bank.data = append(bank.data, payload...)
			// Match xgmtool's SampleBank_addBlock: insertAfterLList(bank->samples, ...)
			// inserts immediately after samples[0] (reversing blocks 1..N).
			newSmp := &vgmSample{
				id: len(bank.samples), dataOffset: oldLen, length: len(payload), rate: 0,
			}
			bank.samples = append(bank.samples, nil)
			copy(bank.samples[2:], bank.samples[1:])
			bank.samples[1] = newSmp
		}
	}

	// Remove unused seek commands (backwards pass).
	samplePlayed := false
	keep := make([]bool, len(v.cmds))
	for i := len(v.cmds) - 1; i >= 0; i-- {
		c := v.cmds[i]
		keep[i] = true
		if c.isSeek() {
			if !samplePlayed {
				keep[i] = false
			}
			samplePlayed = false
		} else if c.isPCM() {
			samplePlayed = true
		}
	}
	v.filterCmds(keep)

	// Extract samples from 0xE0 seek + 0x8n PCM runs, inserting stream commands.
	if len(v.sampleBanks) > 0 {
		bank := v.sampleBanks[len(v.sampleBanks)-1]
		var out []*vgmCmd
		i := 0
		for i < len(v.cmds) {
			if !v.cmds[i].isSeek() {
				out = append(out, v.cmds[i])
				i++
				continue
			}
			out = append(out, v.cmds[i]) // keep seek for now; removed below
			sampleAddr := int(binary.LittleEndian.Uint32(v.cmds[i].data[1:5]))
			length := 0
			wait := -1
			deltaMean := 0.0
			endPlayWait := 0
			sampleData := 128
			sampleMin := 128
			sampleMax := 128
			sampleMeanDelta := 0.0
			startIdx := -1
			endIdx := -1

			flushRun := func() {
				if length > 0 && endPlayWait > 0 && startIdx != endIdx &&
					length >= vgmSampleMinSize &&
					(sampleMax-sampleMin) >= vgmSampleMinDynamic &&
					(sampleMeanDelta/float64(length)) >= vgmSampleMinMeanDelta {
					rate := int(math.Round(float64(44100*length) / float64(endPlayWait)))
					s := bank.addSample(sampleAddr, length, rate)
					// Insert stream rate/start before startIdx and stop after endIdx in out.
					freqCmd := makeStreamFreqCmd(bank.id, s.rate)
					startCmd := makeStreamStartLongCmd(bank.id, s, length)
					stopCmd := makeStreamStopCmd(bank.id)
					out = insertAt(out, startIdx, freqCmd, startCmd)
					endIdx += 2
					out = insertAt(out, endIdx+1, stopCmd)
				}
			}

			j := i + 1
			for j < len(v.cmds) {
				c := v.cmds[j]
				if c.isDataBlock() || c.isEnd() {
					break
				}
				if c.isSeek() {
					seekAddr := int(binary.LittleEndian.Uint32(c.data[1:5]))
					curAddr := sampleAddr + length
					if curAddr+vgmSampleAllowedMarge < seekAddr || curAddr-vgmSampleAllowedMarge > seekAddr {
						break
					}
				}
				if wait != -1 {
					delta := wait - endPlayWait
					if delta < 20 {
						if deltaMean == 0 {
							deltaMean = float64(delta)
						} else {
							deltaMean = float64(delta)*0.1 + deltaMean*0.9
						}
					}
					if delta > vgmSampleEndDelay {
						flushRun()
						sampleAddr += length
						length = 0
						wait = -1
						deltaMean = 0
						endPlayWait = 0
						sampleData = 128
						sampleMin = 128
						sampleMax = 128
						sampleMeanDelta = 0
						startIdx = -1
						endIdx = -1
					}
				}
				out = append(out, c)
				if c.isPCM() {
					if wait == -1 {
						wait = 0
						startIdx = len(out) - 1
					}
					if deltaMean != 0 {
						mean := int(math.Round(deltaMean))
						delta := wait - endPlayWait
						if delta < mean-2 {
							wait += mean - delta
						} else if delta > mean+2 {
							wait -= delta - mean
						}
					}
					endPlayWait = wait
					endIdx = len(out) - 1
					if sampleAddr+length < len(bank.data) {
						d := int(bank.data[sampleAddr+length])
						sampleMeanDelta += math.Abs(float64(d - sampleData))
						if d < sampleMin {
							sampleMin = d
						}
						if d > sampleMax {
							sampleMax = d
						}
						sampleData = d
					}
					wait += c.waitValue()
					length++
				} else if wait != -1 {
					wait += c.waitValue()
				}
				j++
			}
			flushRun()
			i = j
		}
		v.cmds = out
	}

	// Adjust sample infos from stream commands.
	var sampleIDBanks [256]int
	var sampleIDFreqs [256]int
	for i := range sampleIDBanks {
		sampleIDBanks[i] = -1
	}
	for idx, c := range v.cmds {
		switch c.cmd {
		case vgmStreamData:
			sampleIDBanks[c.data[1]] = int(c.data[2])
		case vgmStreamFrequency:
			sampleIDFreqs[c.data[1]] = int(binary.LittleEndian.Uint32(c.data[2:6]))
		case vgmStreamStart:
			bank := v.getBank(sampleIDBanks[c.data[1]])
			if bank != nil {
				if s := bank.getByID(int(c.data[2])); s != nil {
					if f := sampleIDFreqs[c.data[1]]; f != 0 {
						s.rate = f
					}
					v.cmds[idx] = makeStreamStartLongCmd(bank.id, s, s.length)
				}
			}
		case vgmStreamStartLong:
			bank := v.getBank(sampleIDBanks[c.data[1]])
			if bank != nil {
				addr := int(binary.LittleEndian.Uint32(c.data[2:6]))
				slen := int(binary.LittleEndian.Uint32(c.data[7:11]))
				bank.addSample(addr, slen, sampleIDFreqs[c.data[1]])
			}
		}
	}

	// Remove seek and replace 0x8n PCM commands with short waits.
	t := 0
	var cleaned []*vgmCmd
	for _, c := range v.cmds {
		w := c.waitValue()
		if c.isSeek() {
			t += w
			continue
		}
		if c.isPCM() {
			if w > 0 {
				wb := byte(0x70 + w - 1)
				cleaned = append(cleaned, &vgmCmd{cmd: wb, data: []byte{wb}, time: t})
			}
			t += w
			continue
		}
		if c.isDataBlock() || c.cmd == vgmStreamControl || c.cmd == vgmStreamData {
			t += w
			continue
		}
		cleaned = append(cleaned, c)
		t += w
	}

	// Rebuild data blocks and declarations at the beginning.
	var prefix []*vgmCmd
	for _, b := range v.sampleBanks {
		db := make([]byte, 7+len(b.data))
		db[0] = vgmDataBlock
		db[1] = 0x66
		db[2] = byte(b.id)
		binary.LittleEndian.PutUint32(db[3:7], uint32(len(b.data)))
		copy(db[7:], b.data)
		prefix = append(prefix,
			&vgmCmd{cmd: vgmDataBlock, data: db, time: -1},
			&vgmCmd{cmd: vgmStreamControl, data: []byte{vgmStreamControl, byte(b.id), 0x02, 0x00, 0x2A}, time: -1},
			&vgmCmd{cmd: vgmStreamData, data: []byte{vgmStreamData, byte(b.id), byte(b.id), 0x01, 0x00}, time: -1},
		)
	}
	v.cmds = append(prefix, cleaned...)
}

func insertAt(s []*vgmCmd, idx int, items ...*vgmCmd) []*vgmCmd {
	res := make([]*vgmCmd, 0, len(s)+len(items))
	res = append(res, s[:idx]...)
	res = append(res, items...)
	res = append(res, s[idx:]...)
	return res
}

func (v *vgmDoc) filterCmds(keep []bool) {
	out := v.cmds[:0]
	for i, c := range v.cmds {
		if keep[i] {
			out = append(out, c)
		}
	}
	v.cmds = out
}

func (v *vgmDoc) convertWaits() {
	limit := 44100.0 / float64(v.rate)
	minLimit := limit - (limit * 15 / 100)
	comWait := byte(vgmWaitNTSCFrame)
	if v.rate == 50 {
		comWait = vgmWaitPALFrame
	}
	sampleCnt := 0.0
	t := 0
	var out []*vgmCmd
	for _, c := range v.cmds {
		w := c.waitValue()
		tt := t
		if !c.isWait() {
			out = append(out, c)
		} else {
			sampleCnt += float64(w)
		}
		for sampleCnt > minLimit {
			out = append(out, &vgmCmd{cmd: comWait, data: []byte{comWait}, time: tt})
			sampleCnt -= limit
			tt += int(limit)
		}
		t += w
	}
	v.cmds = out
}

// ym2612State mirrors tools/xgmtool/src/ym2612.c.
type ym2612State struct {
	regs [2][256]int
	init [2][256]bool
}

func newYM2612State() *ym2612State {
	s := &ym2612State{}
	for p := 0; p < 2; p++ {
		for r := 0; r < 256; r++ {
			s.regs[p][r] = -1
		}
	}
	return s
}

func (s *ym2612State) clone() *ym2612State {
	c := *s
	return &c
}

func ymCanIgnore(port, reg int) bool {
	switch reg {
	case 0x22, 0x24, 0x25, 0x26, 0x27, 0x28, 0x2B:
		return port == 1
	}
	if reg >= 0x30 && reg < 0xB8 {
		return (reg & 3) == 3
	}
	return true
}

func (s *ym2612State) get(port, reg int) int {
	if ymCanIgnore(port, reg) {
		return 0
	}
	return s.regs[port][reg]
}

func (s *ym2612State) set(port, reg, val int) {
	if ymCanIgnore(port, reg) {
		return
	}
	newVal := val
	if port == 0 {
		if reg == 0x28 {
			s.regs[0][val&7] = newVal & 0xF0
			return
		}
		if reg == 0x27 {
			newVal &= 0xC0
		}
	}
	s.regs[port][reg] = newVal
	s.init[port][reg] = true
}

func (s *ym2612State) isDiff(other *ym2612State, port, reg int) bool {
	if !s.init[port][reg] && !other.init[port][reg] {
		return false
	}
	same := (s.init[port][reg] || ymCanIgnore(port, reg)) && (s.get(port, reg) == other.get(port, reg))
	return !same
}

var ymDuals = [7][2]int{
	{0x24, 0x25}, {0xA4, 0xA0}, {0xA5, 0xA1}, {0xA6, 0xA2}, {0xAC, 0xA8}, {0xAD, 0xA9}, {0xAE, 0xAA},
}

func isYMDualReg(reg int) bool {
	for _, d := range ymDuals {
		if d[0] == reg || d[1] == reg {
			return true
		}
	}
	return false
}

func ymDelta(oldS, newS *ym2612State) []*vgmCmd {
	var res []*vgmCmd
	makeYM := func(port, reg, val int) *vgmCmd {
		cmd := byte(vgmWriteYM2612Port0)
		if port != 0 {
			cmd = vgmWriteYM2612Port1
		}
		return &vgmCmd{cmd: cmd, data: []byte{cmd, byte(reg), byte(val)}}
	}
	for _, d := range ymDuals {
		r0, r1 := d[0], d[1]
		if oldS.isDiff(newS, 0, r0) || oldS.isDiff(newS, 0, r1) {
			res = append(res, makeYM(0, r0, newS.get(0, r0)), makeYM(0, r1, newS.get(0, r1)))
		}
		if r0 > 0x30 && (oldS.isDiff(newS, 1, r0) || oldS.isDiff(newS, 1, r1)) {
			res = append(res, makeYM(1, r0, newS.get(1, r0)), makeYM(1, r1, newS.get(1, r1)))
		}
	}
	for port := 0; port < 2; port++ {
		for reg := 0; reg < 256; reg++ {
			if ymCanIgnore(port, reg) || (port == 0 && reg == 0x28) || isYMDualReg(reg) {
				continue
			}
			if oldS.isDiff(newS, port, reg) {
				res = append(res, makeYM(port, reg, newS.get(port, reg)))
			}
		}
	}
	return res
}

// psgState mirrors tools/xgmtool/src/psg.c.
type psgState struct {
	index int
	typ   int
	regs  [4][2]int
	init  [4][2]bool
}

func newPSGState() *psgState {
	p := &psgState{index: -1, typ: -1}
	for i := 0; i < 4; i++ {
		p.regs[i][0] = -1
		p.regs[i][1] = -1
	}
	return p
}

func (p *psgState) clone() *psgState {
	c := *p
	return &c
}

func (p *psgState) write(val int) {
	if val&0x80 != 0 {
		v := val & 0x7F
		p.index = (v >> 5) & 0x03
		p.typ = (v >> 4) & 0x01
		if p.typ == 0 && p.index == 3 {
			p.regs[p.index][p.typ] = (p.regs[p.index][p.typ] &^ 0x7) | (v & 0x7)
		} else {
			p.regs[p.index][p.typ] = (p.regs[p.index][p.typ] &^ 0xF) | (v & 0xF)
		}
		p.init[p.index][p.typ] = true
		return
	}
	if p.index < 0 || p.typ < 0 {
		return
	}
	v := val & 0x7F
	if p.typ == 0 && p.index == 3 {
		p.regs[p.index][p.typ] = (p.regs[p.index][p.typ] &^ 0x7) | (v & 0x7)
	} else if p.typ == 1 {
		p.regs[p.index][p.typ] = (p.regs[p.index][p.typ] &^ 0xF) | (v & 0xF)
	} else {
		p.regs[p.index][p.typ] = (p.regs[p.index][p.typ] &^ 0x3F0) | ((v & 0x3F) << 4)
	}
	p.init[p.index][p.typ] = true
}

func (p *psgState) get(ind, typ int) int {
	if typ == 0 {
		if ind == 3 {
			return p.regs[ind][typ] & 0x7
		}
		return p.regs[ind][typ] & 0x3FF
	}
	return p.regs[ind][typ] & 0xF
}

func (p *psgState) isSame(o *psgState, ind, typ int) bool {
	if !p.init[ind][typ] && !o.init[ind][typ] {
		return true
	}
	return p.init[ind][typ] && (p.get(ind, typ) == o.get(ind, typ))
}

func (p *psgState) isLowDiffOnly(o *psgState, ind, typ int) bool {
	lowSame := (!p.init[ind][typ] && !o.init[ind][typ]) || (p.init[ind][typ] && ((p.get(ind, typ) & 0xF) == (o.get(ind, typ) & 0xF)))
	highSame := (!p.init[ind][typ] && !o.init[ind][typ]) || (p.init[ind][typ] && ((p.get(ind, typ) & 0x3F0) == (o.get(ind, typ) & 0x3F0)))
	return !lowSame && highSame
}

func psgDelta(oldP, newP *psgState) []*vgmCmd {
	var res []*vgmCmd
	makePSG := func(b byte) *vgmCmd {
		return &vgmCmd{cmd: vgmWriteSN76489, data: []byte{vgmWriteSN76489, b}}
	}
	for ind := 0; ind < 4; ind++ {
		for typ := 0; typ < 2; typ++ {
			val := newP.get(ind, typ)
			if typ == 0 && oldP.isLowDiffOnly(newP, ind, typ) {
				res = append(res, makePSG(byte(0x80|(ind<<5)|(typ<<4)|(val&0xF))))
			} else if !oldP.isSame(newP, ind, typ) {
				res = append(res, makePSG(byte(0x80|(ind<<5)|(typ<<4)|(val&0xF))))
				if typ == 0 && ind != 3 {
					res = append(res, makePSG(byte((val>>4)&0x3F)))
				}
			}
		}
	}
	return res
}

func (v *vgmDoc) cleanCommands() {
	ymOld := newYM2612State()
	psgOld := newPSGState()
	var newCmds []*vgmCmd

	start := 0
	for start < len(v.cmds) {
		end := start
		var last *vgmCmd
		for end < len(v.cmds) {
			last = v.cmds[end]
			end++
			if last.isWait() || last.isEnd() {
				break
			}
		}

		psgSt := psgOld.clone()
		ymSt := ymOld.clone()
		var opt []*vgmCmd
		var keyCmds []*vgmCmd
		var ymCmds []*vgmCmd
		var lastCmds []*vgmCmd
		hasKey := false

		for i := start; i < end; i++ {
			c := v.cmds[i]
			switch {
			case c.isDataBlock() || c.isStream() || c.isLoopStart() || c.isLoopEnd():
				opt = append(opt, c)
				if c.isLoopStart() {
					ymOld = newYM2612State()
					psgOld = newPSGState()
				}
			case c.isPSGWrite():
				psgSt.write(int(c.data[1]))
			case c.isYM2612Write():
				if c.isYM2612KeyWrite() {
					keyCmds = append(keyCmds, c)
					hasKey = true
				} else if hasKey {
					ymCmds = append(ymCmds, ymDelta(ymOld, ymSt)...)
					ymCmds = append(ymCmds, keyCmds...)
					keyCmds = nil
					ymOld = ymSt
					ymSt = ymOld.clone()
					hasKey = false
				}
				port := 0
				if c.isYM2612Port1Write() {
					port = 1
				}
				ymSt.set(port, int(c.data[1]), int(c.data[2]))
			case c.isWait() || c.isSeek():
				lastCmds = append(lastCmds, c)
			}
		}

		// Keep at most 1 stream start long and 1 stream frequency per frame (backwards pass).
		hasStart := false
		hasRate := false
		keepOpt := make([]bool, len(opt))
		for i := len(opt) - 1; i >= 0; i-- {
			keepOpt[i] = true
			if opt[i].cmd == vgmStreamStartLong {
				if hasStart {
					keepOpt[i] = false
				}
				hasStart = true
			} else if opt[i].cmd == vgmStreamFrequency {
				if hasRate {
					keepOpt[i] = false
				}
				hasRate = true
			}
		}
		for i, c := range opt {
			if keepOpt[i] {
				newCmds = append(newCmds, c)
			}
		}
		newCmds = append(newCmds, ymCmds...)
		newCmds = append(newCmds, ymDelta(ymOld, ymSt)...)
		newCmds = append(newCmds, keyCmds...)
		newCmds = append(newCmds, psgDelta(psgOld, psgSt)...)
		newCmds = append(newCmds, lastCmds...)

		ymOld = ymSt
		psgOld = psgSt
		start = end
		if last != nil && last.isEnd() {
			break
		}
	}

	newCmds = append(newCmds, &vgmCmd{cmd: vgmEnd, data: []byte{vgmEnd}, time: -1})
	v.cmds = newCmds
}

func (v *vgmDoc) cleanSamples() {
	for _, b := range v.sampleBanks {
		kept := b.samples[:0]
		for _, s := range b.samples {
			minLen := s.length - 50
			if minLen < 0 {
				minLen = 0
			}
			maxLen := s.length + 50
			used := false
			curBank := -1
			for _, c := range v.cmds {
				if c.cmd == vgmStreamData {
					curBank = int(c.data[2])
				}
				if b.id == curBank {
					if c.cmd == vgmStreamStart && int(c.data[2]) == s.id {
						used = true
						break
					}
					if c.cmd == vgmStreamStartLong {
						addr := int(binary.LittleEndian.Uint32(c.data[2:6]))
						slen := int(binary.LittleEndian.Uint32(c.data[7:11]))
						if addr == s.dataOffset && slen >= minLen && slen <= maxLen {
							used = true
							break
						}
					}
				}
			}
			if used {
				kept = append(kept, s)
			}
		}
		b.samples = kept
	}
}

func (v *vgmDoc) fixKeyCommands() {
	maxDelta := (44100 / v.rate) / 4
	var keyOnTime [6]int
	for i := range keyOnTime {
		keyOnTime[i] = -1
	}
	var delayed []*vgmCmd
	var out []*vgmCmd

	for _, c := range v.cmds {
		if c.isWait() {
			out = append(out, c)
			if len(delayed) > 0 {
				out = append(out, delayed...)
				delayed = nil
			}
			for i := range keyOnTime {
				keyOnTime[i] = -1
			}
			continue
		}
		if c.isYM2612KeyWrite() {
			reg := int(c.data[2] & 0x07)
			if reg != 3 && reg != 7 {
				ch := reg
				if ch >= 4 {
					ch--
				}
				if (c.data[2] & 0xF0) == 0 {
					if keyOnTime[ch] != -1 && c.time != -1 && (c.time-keyOnTime[ch]) > maxDelta {
						// Delay key off to next frame unless already delayed for this channel.
						already := false
						for _, d := range delayed {
							dreg := int(d.data[2] & 0x07)
							dch := dreg
							if dch >= 4 {
								dch--
							}
							if dch == ch {
								already = true
								break
							}
						}
						if !already {
							delayed = append(delayed, c)
						}
						continue
					}
				} else {
					keyOnTime[ch] = c.time
				}
			}
		}
		out = append(out, c)
	}
	v.cmds = out
}

// resamplePCM matches tools/xgmtool/src/util.c resample() byte-for-byte:
// unsigned 8-bit PCM -> signed 8-bit PCM at outputRate, aligned to 256 bytes with ramp-down.
func resamplePCM(bankData []byte, offset, length, inputRate, outputRate, align int) []byte {
	step := float64(inputRate) / float64(outputRate)
	value := 0.0
	lastSample := 0.0
	sample := 0.0
	off := 0
	var out []byte

	readU8 := func(idx int) byte {
		if idx >= 0 && idx < len(bankData) {
			return bankData[idx]
		}
		return 0x80
	}

	for dOff := 0.0; dOff < float64(length); dOff += step {
		sample = 0
		if step >= 1 {
			if value < 0 {
				sample += lastSample * -value
			}
			value += step
			for value > 0 {
				s := readU8(offset + off)
				off++
				lastSample = float64(int(s) - 0x80)
				if value >= 1 {
					sample += lastSample
				} else {
					sample += lastSample * value
				}
				value--
			}
			sample /= step
		} else {
			sample = float64(int(readU8(offset+int(dOff))) - 0x80)
		}
		out = append(out, byte(int8(math.Round(sample))))
	}

	if align > 1 {
		mask := align - 1
		rem := align - (len(out) & mask)
		if rem != align {
			reduce := sample / float64(rem)
			for i := 0; i < rem; i++ {
				sample -= reduce
				out = append(out, byte(int8(math.Round(sample))))
			}
		}
	}
	return out
}

type xgmSample struct {
	index      int
	originAddr int
	data       []byte
}

type xgmCmd struct {
	cmd    int
	data   []byte
	offset int
}

type xgmDoc struct {
	pal     bool
	samples []*xgmSample
	cmds    []*xgmCmd
	gd3     *gd3Tag
	xd3     *xd3Tag
}

type xd3Tag struct {
	trackName    string
	gameName     string
	authorName   string
	date         string
	convAuthor   string
	notes        string
	duration     int
	loopDuration int
}

func (x *xgmDoc) sampleByIndex(idx int) *xgmSample {
	for _, s := range x.samples {
		if s.index == idx {
			return s
		}
	}
	return nil
}

func (x *xgmDoc) sampleByAddress(addr int) *xgmSample {
	for _, s := range x.samples {
		if s.originAddr == addr {
			return s
		}
	}
	return nil
}

func vgmToXGM(v *vgmDoc) *xgmDoc {
	xgm := &xgmDoc{
		pal: v.rate == 50,
		gd3: v.gd3,
	}

	idx := 1
	for _, b := range v.sampleBanks {
		for _, s := range b.samples {
			if idx >= 64 {
				break
			}
			if s.rate == 0 {
				continue
			}
			var pcm []byte
			if s.length > 1 && s.dataOffset < len(b.data) {
				pcm = resamplePCM(b.data, s.dataOffset, s.length-1, s.rate, 14000, 256)
			} else {
				pcm = make([]byte, 256)
			}
			xgm.samples = append(xgm.samples, &xgmSample{
				index:      idx,
				originAddr: s.dataOffset,
				data:       pcm,
			})
			idx++
		}
	}

	loopOffset := -1
	curSize := 0
	ci := 0
	for ci < len(v.cmds) {
		var frameCmds []*vgmCmd
		loopEnd := false
		for ci < len(v.cmds) {
			c := v.cmds[ci]
			ci++
			if c.isDataBlock() {
				continue
			}
			if c.isLoopStart() {
				if loopOffset == -1 {
					loopOffset = curSize
				}
				continue
			}
			if c.isLoopEnd() {
				loopEnd = true
				continue
			}
			if c.isWait() || c.isEnd() {
				break
			}
			frameCmds = append(frameCmds, c)
		}

		var ymKey, ymP0, ymP1, psg, samples []*vgmCmd
		var outFrame []*xgmCmd
		hasKey := false

		flushYM := func() {
			if len(ymP0) > 0 {
				outFrame = append(outFrame, makeXGMGroupedYM(xgmYM2612Port0, ymP0)...)
				ymP0 = nil
			}
			if len(ymP1) > 0 {
				outFrame = append(outFrame, makeXGMGroupedYM(xgmYM2612Port1, ymP1)...)
				ymP1 = nil
			}
			if len(ymKey) > 0 {
				outFrame = append(outFrame, makeXGMGroupedBytes(xgmYM2612RegKey, 16, ymKey, func(c *vgmCmd) byte { return c.data[2] })...)
				ymKey = nil
			}
		}

		for _, c := range frameCmds {
			switch {
			case c.isStream():
				samples = append(samples, c)
			case c.isPSGWrite():
				psg = append(psg, c)
			case c.isYM2612KeyWrite():
				ymKey = append(ymKey, c)
				hasKey = true
			case c.isYM2612Write():
				if hasKey {
					flushYM()
					hasKey = false
				}
				if c.isYM2612Port0Write() {
					ymP0 = append(ymP0, c)
				} else {
					ymP1 = append(ymP1, c)
				}
			}
		}
		flushYM()

		if len(psg) > 0 {
			outFrame = append(outFrame, makeXGMGroupedBytes(xgmPSG, 16, psg, func(c *vgmCmd) byte { return c.data[1] })...)
		}
		for _, c := range samples {
			if pc := makeXGMPCM(xgm, c); pc != nil {
				outFrame = append(outFrame, pc)
			}
		}
		if loopEnd && loopOffset != -1 {
			outFrame = append(outFrame, makeXGMLoopCmd(loopOffset))
			loopOffset = -1
		}
		if ci >= len(v.cmds) {
			if loopOffset != -1 {
				outFrame = append(outFrame, makeXGMLoopCmd(loopOffset))
				loopOffset = -1
			}
			outFrame = append(outFrame, &xgmCmd{cmd: xgmEnd, data: []byte{xgmEnd}})
		} else {
			outFrame = append(outFrame, &xgmCmd{cmd: xgmFrame, data: []byte{xgmFrame}})
		}

		for _, fc := range outFrame {
			fc.offset = curSize
			curSize += len(fc.data)
			xgm.cmds = append(xgm.cmds, fc)
		}
	}
	return xgm
}

func makeXGMGroupedYM(prefix byte, cmds []*vgmCmd) []*xgmCmd {
	var res []*xgmCmd
	for len(cmds) > 0 {
		n := len(cmds)
		if n > 16 {
			n = 16
		}
		d := make([]byte, 1+n*2)
		d[0] = prefix | byte(n-1)
		for i := 0; i < n; i++ {
			d[1+i*2] = cmds[i].data[1]
			d[2+i*2] = cmds[i].data[2]
		}
		res = append(res, &xgmCmd{cmd: int(d[0]), data: d})
		cmds = cmds[n:]
	}
	return res
}

func makeXGMGroupedBytes(prefix byte, maxPerCmd int, cmds []*vgmCmd, val func(*vgmCmd) byte) []*xgmCmd {
	var res []*xgmCmd
	for len(cmds) > 0 {
		n := len(cmds)
		if n > maxPerCmd {
			n = maxPerCmd
		}
		d := make([]byte, 1+n)
		d[0] = prefix | byte(n-1)
		for i := 0; i < n; i++ {
			d[1+i] = val(cmds[i])
		}
		res = append(res, &xgmCmd{cmd: int(d[0]), data: d})
		cmds = cmds[n:]
	}
	return res
}

func makeXGMPCM(xgm *xgmDoc, c *vgmCmd) *xgmCmd {
	var s *xgmSample
	var prio byte
	switch c.cmd {
	case vgmStreamStartLong:
		addr := int(binary.LittleEndian.Uint32(c.data[2:6]))
		prio = 3 - (c.data[1] & 3)
		s = xgm.sampleByAddress(addr)
	case vgmStreamStart:
		prio = 3 - (c.data[1] & 3)
		s = xgm.sampleByIndex(int(c.data[2]) + 1)
		if s == nil {
			s = xgm.sampleByIndex(int(prio) + 1)
		}
	case vgmStreamStop:
		return &xgmCmd{cmd: xgmPCM, data: []byte{xgmPCM, 0}}
	default:
		return nil
	}
	d0 := xgmPCM | (3 - prio) | (prio << 2)
	var d1 byte
	if s != nil {
		d1 = byte(s.index)
	}
	return &xgmCmd{cmd: int(d0), data: []byte{d0, d1}}
}

func makeXGMLoopCmd(offset int) *xgmCmd {
	return &xgmCmd{
		cmd:  xgmLoop,
		data: []byte{xgmLoop, byte(offset), byte(offset >> 8), byte(offset >> 16)},
	}
}

func removeYM2B(c *xgmCmd) (*xgmCmd, bool) {
	if c.cmd&0xF0 != xgmYM2612Port0 {
		return c, true
	}
	cnt := int(c.data[0]&0x0F) + 1
	out := make([]byte, 1, len(c.data))
	out[0] = c.data[0]
	for i := 0; i < cnt; i++ {
		r, v := c.data[1+i*2], c.data[2+i*2]
		if r != 0x2B {
			out = append(out, r, v)
		}
	}
	newCnt := (len(out) - 1) / 2
	if newCnt == cnt {
		return c, true
	}
	if newCnt == 0 {
		return nil, false
	}
	out[0] = (c.data[0] & 0xF0) | byte(newCnt-1)
	return &xgmCmd{cmd: int(out[0]), data: out}, true
}

func convertXGCPSGAndKey(c *xgmCmd) []*xgmCmd {
	switch c.cmd & 0xF0 {
	case xgmPSG:
		var envBytes, toneBytes []byte
		cnt := int(c.data[0]&0x0F) + 1
		for i := 0; i < cnt; i++ {
			b := c.data[1+i]
			if b&0x91 == 0x91 {
				envBytes = append(envBytes, b)
			} else {
				toneBytes = append(toneBytes, b)
			}
		}
		var res []*xgmCmd
		for len(envBytes) > 0 {
			n := len(envBytes)
			if n > 4 {
				n = 4
			}
			d := append([]byte{byte(xgcPSGEnv | (n - 1))}, envBytes[:n]...)
			res = append(res, &xgmCmd{cmd: int(d[0]), data: d})
			envBytes = envBytes[n:]
		}
		for len(toneBytes) > 0 {
			n := len(toneBytes)
			if n > 8 {
				n = 8
			}
			d := append([]byte{byte(xgcPSGTone | (n - 1))}, toneBytes[:n]...)
			res = append(res, &xgmCmd{cmd: int(d[0]), data: d})
			toneBytes = toneBytes[n:]
		}
		return res
	case xgmYM2612RegKey:
		var res []*xgmCmd
		vals := c.data[1:]
		for len(vals) > 0 {
			n := len(vals)
			if n > 6 {
				n = 6
			}
			d := append([]byte{byte(xgmYM2612RegKey | (n - 1))}, vals[:n]...)
			res = append(res, &xgmCmd{cmd: int(d[0]), data: d})
			vals = vals[n:]
		}
		return res
	default:
		return []*xgmCmd{c}
	}
}

func xgcStateChanges(cur, old *ym2612State) []*xgmCmd {
	var pairs []byte
	addr := byte(0x44)
	for port := 0; port < 2; port++ {
		reg := 0x80
		for reg < 0x90 {
			if old.isDiff(cur, port, reg) {
				pairs = append(pairs, addr, byte(cur.get(port, reg)))
			}
			addr++
			if reg&3 == 2 {
				reg += 2
			} else {
				reg++
			}
		}
	}
	if old.isDiff(cur, 0, 0x2B) {
		pairs = append(pairs, 0x44+0x1C, byte(cur.get(0, 0x2B)))
	}
	var res []*xgmCmd
	for len(pairs) > 0 {
		n := len(pairs) / 2
		if n > 16 {
			n = 16
		}
		d := append([]byte{byte(xgcState | (n - 1))}, pairs[:n*2]...)
		res = append(res, &xgmCmd{cmd: int(d[0]), data: d})
		pairs = pairs[n*2:]
	}
	return res
}

func xgmToXGC(xgm *xgmDoc) *xgmDoc {
	xgc := &xgmDoc{
		pal:     xgm.pal,
		samples: xgm.samples,
		gd3:     xgm.gd3,
	}

	var loopPointed *xgmCmd
	for _, c := range xgm.cmds {
		if c.cmd == xgmLoop {
			off := int(c.data[1]) | (int(c.data[2]) << 8) | (int(c.data[3]) << 16)
			for _, target := range xgm.cmds {
				if target.offset == off {
					loopPointed = target
					break
				}
			}
			break
		}
	}

	// 3 dummy frames at start for PCM buffer pre-shift.
	xgcCmds := []*xgmCmd{
		{cmd: xgcFrameSize, data: []byte{0}},
		{cmd: xgcFrameSize, data: []byte{0}},
		{cmd: xgcFrameSize, data: []byte{0}},
	}

	ymState := newYM2612State()
	loopOffset := -1
	loopEnd := false
	ci := 0
	curXGCSize := 3

	for ci < len(xgm.cmds) {
		var frameCmds []*xgmCmd
		for ci < len(xgm.cmds) {
			c := xgm.cmds[ci]
			ci++
			if c == loopPointed && loopOffset == -1 {
				loopOffset = curXGCSize
			}
			if c.cmd == xgmEnd {
				continue
			}
			if c.cmd == xgmLoop {
				loopEnd = true
				continue
			}
			if c.cmd == xgmFrame {
				break
			}
			frameCmds = append(frameCmds, c)
		}

		ymOld := ymState
		ymState = ymOld.clone()

		sizeCmd := &xgmCmd{cmd: xgcFrameSize, data: []byte{0}}
		frameOut := []*xgmCmd{sizeCmd}

		var ymOther, ymKey, ymCombined, psgCmds, otherCmds []*xgmCmd
		hasKey := false

		flushYM := func() {
			for _, c := range ymOther {
				ymCombined = append(ymCombined, convertXGCPSGAndKey(c)...)
			}
			for _, c := range ymKey {
				ymCombined = append(ymCombined, convertXGCPSGAndKey(c)...)
			}
			ymOther = nil
			ymKey = nil
		}

		for _, c := range frameCmds {
			switch {
			case c.cmd&0xF0 == xgmPSG:
				psgCmds = append(psgCmds, c)
			case c.cmd&0xF0 == xgmYM2612RegKey:
				ymKey = append(ymKey, c)
				hasKey = true
			case c.cmd&0xF0 == xgmYM2612Port0 || c.cmd&0xF0 == xgmYM2612Port1:
				if hasKey {
					flushYM()
					hasKey = false
				}
				port := 0
				if c.cmd&0xF0 == xgmYM2612Port1 {
					port = 1
				}
				cnt := int(c.data[0]&0x0F) + 1
				for j := 0; j < cnt; j++ {
					ymState.set(port, int(c.data[j*2+1]), int(c.data[j*2+2]))
				}
				if cleaned, ok := removeYM2B(c); ok {
					ymOther = append(ymOther, cleaned)
				}
			default:
				otherCmds = append(otherCmds, c)
			}
		}
		flushYM()

		// Keep at most 1 PCM command per channel scanning backwards.
		var seenPCM [4]bool
		keepOther := make([]bool, len(otherCmds))
		for i := len(otherCmds) - 1; i >= 0; i-- {
			keepOther[i] = true
			if otherCmds[i].cmd&0xF0 == xgmPCM {
				ch := int(otherCmds[i].data[0] & 3)
				if seenPCM[ch] {
					keepOther[i] = false
				}
				seenPCM[ch] = true
			}
		}

		for _, c := range psgCmds {
			frameOut = append(frameOut, convertXGCPSGAndKey(c)...)
		}
		frameOut = append(frameOut, ymCombined...)
		for i, c := range otherCmds {
			if keepOther[i] {
				frameOut = append(frameOut, convertXGCPSGAndKey(c)...)
			}
		}
		frameOut = append(frameOut, xgcStateChanges(ymState, ymOld)...)

		if loopEnd && loopOffset != -1 {
			frameOut = append(frameOut,
				&xgmCmd{cmd: xgcFrameSkip, data: []byte{xgcFrameSkip}},
				makeXGMLoopCmd(loopOffset),
			)
			loopOffset = -1
		}
		if ci >= len(xgm.cmds) {
			if loopOffset != -1 {
				frameOut = append(frameOut,
					&xgmCmd{cmd: xgcFrameSkip, data: []byte{xgcFrameSkip}},
					makeXGMLoopCmd(loopOffset),
				)
				loopOffset = -1
			} else {
				frameOut = append(frameOut, &xgmCmd{cmd: xgmEnd, data: []byte{xgmEnd}})
			}
		}

		// Split frames >= 250 bytes using xgcFrameSkip.
		var splitFrame []*xgmCmd
		curSize := 0
		curSizeCmd := sizeCmd
		for _, fc := range frameOut {
			if fc != curSizeCmd && curSize+len(fc.data) >= 250 {
				splitFrame = append(splitFrame, &xgmCmd{cmd: xgcFrameSkip, data: []byte{xgcFrameSkip}})
				curSizeCmd.data[0] = byte(curSize + 1)
				curSizeCmd = &xgmCmd{cmd: xgcFrameSize, data: []byte{0}}
				splitFrame = append(splitFrame, curSizeCmd)
				curSize = 1
			}
			splitFrame = append(splitFrame, fc)
			curSize += len(fc.data)
		}
		curSizeCmd.data[0] = byte(curSize)

		for _, fc := range splitFrame {
			curXGCSize += len(fc.data)
			xgcCmds = append(xgcCmds, fc)
		}
	}

	xgc.cmds = xgcCmds
	recomputeXGCFrameSizesAndOffsets(xgc)

	shift := 3
	if xgc.pal {
		shift = 2
	}
	shiftXGCSamples(xgc, shift)

	if xgc.gd3 != nil {
		dur := computeXGCFrames(xgc.cmds)
		loopDur := 0
		if lp := findXGCLoopTargetIdx(xgc); lp >= 0 {
			loopDur = computeXGCFrames(xgc.cmds[lp:])
		}
		xgc.xd3 = &xd3Tag{
			trackName:    xgc.gd3.trackEN,
			gameName:     xgc.gd3.gameEN,
			authorName:   xgc.gd3.authorEN,
			date:         xgc.gd3.date,
			convAuthor:   xgc.gd3.conv,
			notes:        xgc.gd3.notes,
			duration:     dur,
			loopDuration: loopDur,
		}
	}
	return xgc
}

func recomputeXGCFrameSizesAndOffsets(xgc *xgmDoc) {
	off := 0
	var sizeCmd *xgmCmd
	frameSize := 0
	for _, c := range xgc.cmds {
		c.offset = off
		off += len(c.data)
		if c.cmd == xgcFrameSize {
			if sizeCmd != nil {
				sizeCmd.data[0] = byte(frameSize)
			}
			sizeCmd = c
			frameSize = 1
		} else {
			frameSize += len(c.data)
		}
	}
	if sizeCmd != nil {
		sizeCmd.data[0] = byte(frameSize)
	}
}

func findXGCLoopTargetIdx(xgc *xgmDoc) int {
	for _, c := range xgc.cmds {
		if c.cmd == xgmLoop {
			off := int(c.data[1]) | (int(c.data[2]) << 8) | (int(c.data[3]) << 16)
			for i, t := range xgc.cmds {
				if t.offset == off {
					return i
				}
			}
			return -1
		}
	}
	return -1
}

// shiftXGCSamples mirrors tools/xgmtool/src/xgc.c XGC_shiftSamples.
func shiftXGCSamples(xgc *xgmDoc, sft int) {
	if sft == 0 {
		return
	}
	var loopCmd, loopTarget *xgmCmd
	for _, c := range xgc.cmds {
		if c.cmd == xgmLoop {
			loopCmd = c
			off := int(c.data[1]) | (int(c.data[2]) << 8) | (int(c.data[3]) << 16)
			for _, t := range xgc.cmds {
				if t.offset == off {
					loopTarget = t
					break
				}
			}
			break
		}
	}

	sampleQueues := make([][]*xgmCmd, sft)
	loopSampleQueues := make([][]*xgmCmd, sft)
	loopFrameIdx := sft
	frameRead := 0
	frameWrite := 0

	var rev []*xgmCmd
	for i := len(xgc.cmds) - 1; i >= 0; i-- {
		c := xgc.cmds[i]
		if c == loopTarget {
			loopFrameIdx = 0
		}
		if c.cmd&0xF0 == xgmPCM {
			sampleQueues[frameRead] = append(sampleQueues[frameRead], c)
			continue
		}
		if c.cmd == xgcFrameSize {
			rev = append(rev, c)
			frameRead = (frameRead + 1) % sft
			frameWrite = (frameWrite + 1) % sft
			// Append flushed samples before c in forward order (i.e. after c in rev),
			// matching xgc.c's insertBeforeLList(com, sampleCommand).
			for len(sampleQueues[frameWrite]) > 0 {
				q := sampleQueues[frameWrite]
				sc := q[len(q)-1]
				sampleQueues[frameWrite] = q[:len(q)-1]
				rev = append(rev, sc)
				if loopFrameIdx < sft {
					dup := &xgmCmd{cmd: sc.cmd, data: append([]byte(nil), sc.data...)}
					loopSampleQueues[loopFrameIdx] = append(loopSampleQueues[loopFrameIdx], dup)
				}
			}
			loopFrameIdx++
			continue
		}
		rev = append(rev, c)
	}

	// Reverse rev back to forward order.
	for l, r := 0, len(rev)-1; l < r; l, r = l+1, r-1 {
		rev[l], rev[r] = rev[r], rev[l]
	}
	// Remaining samples go right after the first frameSize command (rev[0]).
	if len(rev) > 0 {
		var headSamples []*xgmCmd
		for i := 0; i < sft; i++ {
			for len(sampleQueues[i]) > 0 {
				q := sampleQueues[i]
				sc := q[len(q)-1]
				sampleQueues[i] = q[:len(q)-1]
				headSamples = append(headSamples, sc)
			}
		}
		if len(headSamples) > 0 {
			rev = insertXGCAt(rev, 1, headSamples...)
		}
	}

	// Restore loop-window samples into the last sft frames before end/loop command.
	if len(rev) >= 2 {
		lfi := 0
		for i := len(rev) - 2; i >= 0 && lfi < sft; i-- {
			if rev[i].cmd == xgcFrameSize {
				var toInsert []*xgmCmd
				for len(loopSampleQueues[lfi]) > 0 {
					q := loopSampleQueues[lfi]
					sc := q[len(q)-1]
					loopSampleQueues[lfi] = q[:len(q)-1]
					toInsert = append(toInsert, sc)
				}
				if len(toInsert) > 0 {
					rev = insertXGCAt(rev, i+1, toInsert...)
				}
				lfi++
			}
		}
	}

	xgc.cmds = rev
	recomputeXGCFrameSizesAndOffsets(xgc)

	if loopCmd != nil && loopTarget != nil {
		off := loopTarget.offset
		loopCmd.data[1] = byte(off)
		loopCmd.data[2] = byte(off >> 8)
		loopCmd.data[3] = byte(off >> 16)
	}
}

func insertXGCAt(s []*xgmCmd, idx int, items ...*xgmCmd) []*xgmCmd {
	res := make([]*xgmCmd, 0, len(s)+len(items))
	res = append(res, s[:idx]...)
	res = append(res, items...)
	res = append(res, s[idx:]...)
	return res
}

func computeXGCFrames(cmds []*xgmCmd) int {
	n := 0
	for _, c := range cmds {
		if c.cmd == xgcFrameSize {
			n++
		} else if c.cmd == xgcFrameSkip {
			n--
		}
	}
	return n
}

func serializeXGC(xgc *xgmDoc) ([]byte, error) {
	var buf bytes.Buffer

	// 0x0000..0x00FB: 63 sample entries (offset>>8 LE16, len>>8 LE16).
	offset := 0
	for i := 0; i < 0x3F; i++ {
		if i < len(xgc.samples) {
			s := xgc.samples[i]
			l := len(s.data)
			buf.WriteByte(byte(offset >> 8))
			buf.WriteByte(byte(offset >> 16))
			buf.WriteByte(byte(l >> 8))
			buf.WriteByte(byte(l >> 16))
			offset += l
		} else {
			buf.Write([]byte{0xFF, 0xFF, 0x01, 0x00})
		}
	}

	// 0x00FC..0x00FD: sample block size >> 8.
	buf.WriteByte(byte(offset >> 8))
	buf.WriteByte(byte(offset >> 16))
	// 0x00FE: version (0x00).
	buf.WriteByte(0x00)
	// 0x00FF: misc flags.
	var flags byte
	if xgc.pal {
		flags |= 1
	}
	if xgc.xd3 != nil {
		flags |= 2
	}
	buf.WriteByte(flags)

	// 0x0100..: sample data.
	for _, s := range xgc.samples {
		buf.Write(s.data)
	}

	// Music data length (uint32 LE).
	musicLen := 0
	for _, c := range xgc.cmds {
		musicLen += len(c.data)
	}
	var lenBytes [4]byte
	binary.LittleEndian.PutUint32(lenBytes[:], uint32(musicLen))
	buf.Write(lenBytes[:])

	// Music commands: frameSize written verbatim; all others have cmd byte shifted left by 1.
	for _, c := range xgc.cmds {
		if c.cmd == xgcFrameSize {
			buf.Write(c.data)
		} else {
			buf.WriteByte(c.data[0] << 1)
			if len(c.data) > 1 {
				buf.Write(c.data[1:])
			}
		}
	}

	// Optional XD3 tag block.
	if xgc.xd3 != nil {
		rawSize := len(xgc.xd3.trackName) + len(xgc.xd3.gameName) +
			len(xgc.xd3.authorName) + len(xgc.xd3.date) +
			len(xgc.xd3.convAuthor) + len(xgc.xd3.notes) + 6 + 8
		alignedSize := (rawSize + 1) &^ 1
		var hdr [4]byte
		binary.LittleEndian.PutUint32(hdr[:], uint32(alignedSize))
		buf.Write(hdr[:])
		for _, s := range []string{
			xgc.xd3.trackName, xgc.xd3.gameName, xgc.xd3.authorName,
			xgc.xd3.date, xgc.xd3.convAuthor, xgc.xd3.notes,
		} {
			buf.WriteString(s)
			buf.WriteByte(0)
		}
		var durs [8]byte
		binary.LittleEndian.PutUint32(durs[0:4], uint32(xgc.xd3.duration))
		binary.LittleEndian.PutUint32(durs[4:8], uint32(xgc.xd3.loopDuration))
		buf.Write(durs[:])
		if rawSize != alignedSize {
			buf.WriteByte(0)
		}
	}

	return buf.Bytes(), nil
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
