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

//go:build !chibiten_md && !chibiten_z80

package mdtest

import (
	"os"
	"path/filepath"
	"testing"

	hw32x "github.com/danicat/chibiten/hw/32x"
	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/mdtest/libretro"
)

const splitBandMain68kSrc = `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_m68k

package main

import (
	hw32x "github.com/danicat/chibiten/hw/32x"
	"github.com/danicat/chibiten/hw/md"
)

func waitVBlankEdge() {
	for (md.ReadVDPStatus() & 0x08) != 0 {
	}
	for (md.ReadVDPStatus() & 0x08) == 0 {
	}
}

func main() {
	_ = md.ReadVDPStatus()
	md.VDPRegWrite(0, 0x04)
	md.VDPRegWrite(1, 0x54) // Display enabled, VInt masked
	md.VDPRegWrite(7, 0x00)
	md.VDPRegWrite(12, 0x81) // H40 (320px)
	md.SetCRAMColor(0, 0, 0x0000)

	var seq uint16
	for {
		waitVBlankEdge()
		seq++
		if seq == 0 {
			seq = 1
		}
		// Pass animated color indices over COMM4 (upper) and COMM5 (lower).
		upperIdx := uint16(1 + (seq & 3))
		lowerIdx := uint16(5 + (seq & 3))
		hw32x.WriteCOMM68k(hw32x.COMMPayload0, upperIdx)
		hw32x.WriteCOMM68k(hw32x.COMMPayload1, lowerIdx)
		hw32x.SendMainToMaster(seq)
		_ = hw32x.WaitMainAck(seq, 0)
	}
}
`

const splitBandMasterSH2Src = `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_sh2 && chibiten_cpu_sh2_master

package main

import (
	hw32x "github.com/danicat/chibiten/hw/32x"
	"github.com/danicat/chibiten/s32x"
)

const sharedMailboxAddr = uint32(0x2603F000)

func main() {
	surf, err := s32x.NewFrameSurface(s32x.SurfaceConfig{
		Mode:     s32x.ModePacked8,
		Width:    320,
		Height:   224,
		Priority: true,
	})
	if err != nil {
		return
	}

	// Distinct bright colors for upper (1..4) and lower (5..8) bands so any
	// stale cache line or missed COMM barrier produces a visible color error.
	surf.SetPaletteColor(1, s32x.PackColor(31, 4, 4, false))   // red
	surf.SetPaletteColor(2, s32x.PackColor(31, 20, 4, false))  // orange
	surf.SetPaletteColor(3, s32x.PackColor(31, 31, 4, false))  // yellow
	surf.SetPaletteColor(4, s32x.PackColor(24, 31, 4, false))  // lime
	surf.SetPaletteColor(5, s32x.PackColor(4, 31, 31, false))  // cyan
	surf.SetPaletteColor(6, s32x.PackColor(4, 16, 31, false))  // sky blue
	surf.SetPaletteColor(7, s32x.PackColor(16, 4, 31, false))  // violet
	surf.SetPaletteColor(8, s32x.PackColor(31, 4, 31, false))  // magenta
	surf.FlushPalette()

	mb, err := hw32x.NewSharedMailbox(sharedMailboxAddr, 64)
	if err != nil {
		return
	}

	var lastCmd uint16
	for {
		cmd, err := hw32x.WaitMasterCommand(lastCmd, 0)
		if err != nil {
			continue
		}
		lastCmd = cmd

		upperIdx := uint8(hw32x.ReadCOMMSH2(hw32x.COMMPayload0))
		lowerIdx := uint16(hw32x.ReadCOMMSH2(hw32x.COMMPayload1))

		// Ensure the active draw buffer's Line Table is initialized on both FB0 and FB1.
		surf.ResetLineTable()

		// Publish frame parameters to uncached 0x26xxxxxx mailbox before ringing INTS.
		mb.Write16(0, cmd)
		mb.Write16(2, lowerIdx)

		// Dispatch Slave SH-2 to render the lower half (y = 112..223) in parallel.
		hw32x.DispatchMasterToSlave(cmd)

		// Master SH-2 renders the upper half (y = 0..111) using 16-bit word writes.
		pair := (uint16(upperIdx) << 8) | uint16(upperIdx)
		for y := 0; y < 112; y++ {
			rowOff := s32x.LineTableBytes + uint32(y)*320
			for x := uint32(0); x < 320; x += 2 {
				hw32x.WriteFB16(rowOff+x, pair)
			}
		}

		// Wait for Slave SH-2 completion ack on COMM3 before flipping.
		_ = hw32x.WaitSlaveAck(cmd, 0)
		_ = surf.Flip()
		hw32x.AckMasterToMain(cmd)
	}
}
`

const splitBandSlaveSH2Src = `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_sh2 && chibiten_cpu_sh2_slave

package main

import (
	hw32x "github.com/danicat/chibiten/hw/32x"
	"github.com/danicat/chibiten/s32x"
)

const sharedMailboxAddr = uint32(0x2603F000)

func main() {
	mb, err := hw32x.NewSharedMailbox(sharedMailboxAddr, 64)
	if err != nil {
		return
	}

	var lastJob uint16
	for {
		job, err := hw32x.WaitSlaveJob(lastJob, 0)
		if err != nil {
			continue
		}
		lastJob = job

		// Read lower-band color from uncached 0x26xxxxxx mailbox and exercise
		// associative cache invalidation on cached SDRAM mirror.
		hw32x.InvalidateCache(0x0603F000, 16)
		lowerIdx := uint8(mb.Read16(2))
		pair := (uint16(lowerIdx) << 8) | uint16(lowerIdx)

		// Slave SH-2 renders the lower half (y = 112..223) using 16-bit word writes.
		for y := 112; y < 224; y++ {
			rowOff := s32x.LineTableBytes + uint32(y)*320
			for x := uint32(0); x < 320; x += 2 {
				hw32x.WriteFB16(rowOff+x, pair)
			}
		}

		hw32x.AckSlaveToMaster(job)
	}
}
`

func TestS32XDualSH2SplitBandRendererHeadlessPicoDrive(t *testing.T) {
	root := repoRootForS32X(t)
	dir := writeParityTestModule(t, root, map[string]string{
		"main68k/main.go": splitBandMain68kSrc,
		"master/main.go":  splitBandMasterSH2Src,
		"slave/main.go":   splitBandSlaveSH2Src,
	})

	if _, err := compiler.Check32XMulti(compiler.S32XMultiCheckConfig{
		Dir:           dir,
		MainPackage:   "./main68k",
		MasterPackage: "./master",
		SlavePackage:  "./slave",
	}); err != nil {
		t.Fatalf("Check32XMulti: %v", err)
	}

	res, err := compiler.Build(compiler.BuildConfig{
		Target:            compiler.Target32X,
		S32XMode:          compiler.S32XModeMultiCPU,
		S32XMainPackage:   "./main68k",
		S32XMasterPackage: "./master",
		S32XSlavePackage:  "./slave",
		Dir:               dir,
		Title:             "DUAL SH2 SPLIT BAND",
	})
	if err != nil {
		t.Fatalf("compiler.Build(32x split-band): %v", err)
	}

	if !libretro.Supported() || libretro.Default32XCorePath() == "" {
		t.Skip("picodrive_libretro not available")
	}

	romPath := filepath.Join(t.TempDir(), "split_band.32x")
	if err := os.WriteFile(romPath, res.ROM, 0o644); err != nil {
		t.Fatalf("write ROM: %v", err)
	}
	const frames = 90
	const captureFrame = 80
	rep, err := libretro.Run(libretro.Config{
		ContentPath:   romPath,
		Frames:        frames,
		CaptureFrames: []int{20, 40, 60, captureFrame},
	})
	if err != nil {
		t.Fatalf("libretro.Run: %v", err)
	}
	for _, cf := range []int{20, 40, 60, captureFrame} {
		if im := rep.CapturedFrames[cf]; im != nil {
			ur, ug, ub, _ := im.At(160, 40).RGBA()
			lr, lg, lb, _ := im.At(160, 180).RGBA()
			t.Logf("frame %d: upper=(%d,%d,%d) lower=(%d,%d,%d)", cf, ur>>8, ug>>8, ub>>8, lr>>8, lg>>8, lb>>8)
		}
	}
	t.Logf("report: frames=%d nonBlack=%d unique=%d peakColors=%d", rep.FramesRun, rep.NonBlackFrames, rep.UniqueFrames, rep.UniqueColorsPeak)
	if rep.NonBlackFrames < frames-15 {
		t.Fatalf("expected animated non-black frames, got %d/%d", rep.NonBlackFrames, rep.FramesRun)
	}
	if rep.UniqueFrames < 4 {
		t.Fatalf("expected animated dual SH-2 frames (>=4 unique), got %d", rep.UniqueFrames)
	}

	img := rep.CapturedFrames[captureFrame]
	if img == nil {
		t.Fatalf("missing captured frame %d from PicoDrive", captureFrame)
	}

	b := img.Bounds()
	if b.Dx() < 320 || b.Dy() < 224 {
		t.Fatalf("unexpected screenshot size %dx%d", b.Dx(), b.Dy())
	}

	// Sample reference colors from Master's upper band and Slave's lower band.
	upperRef := img.At(160, 40)
	lowerRef := img.At(160, 180)
	ur, ug, ub, _ := upperRef.RGBA()
	lr, lg, lb, _ := lowerRef.RGBA()
	if ur == 0 && ug == 0 && ub == 0 {
		t.Fatal("upper band (Master SH-2) is black")
	}
	if lr == 0 && lg == 0 && lb == 0 {
		t.Fatal("lower band (Slave SH-2) is black")
	}
	if ur == lr && ug == lg && ub == lb {
		t.Fatalf("upper and lower bands have identical color (%d,%d,%d); Slave SH-2 did not render distinct lower band", ur>>8, ug>>8, ub>>8)
	}

	// Verify uniform color across every pixel of Master's band (y=0..111) and
	// Slave's band (y=112..223) including the exact y=111/112 split seam.
	var upperMismatches, lowerMismatches int
	for y := 0; y < 112; y++ {
		for x := 0; x < 320; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r != ur || g != ug || bl != ub {
				upperMismatches++
			}
		}
	}
	for y := 112; y < 224; y++ {
		for x := 0; x < 320; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r != lr || g != lg || bl != lb {
				lowerMismatches++
			}
		}
	}
	if upperMismatches != 0 || lowerMismatches != 0 {
		t.Fatalf("cache-coherency or split-band seam artifacts detected: upperMismatches=%d lowerMismatches=%d",
			upperMismatches, lowerMismatches)
	}

	// Verify the pair of upper/lower colors matches the exact same frame sequence
	// (proving Slave did not read a stale cached mailbox from an earlier frame!).
	upperPalette := [4][3]uint8{
		{255, 33, 33},   // idx 1: (31, 4, 4)
		{255, 165, 33},  // idx 2: (31, 20, 4)
		{255, 255, 33},  // idx 3: (31, 31, 4)
		{198, 255, 33},  // idx 4: (24, 31, 4)
	}
	lowerPalette := [4][3]uint8{
		{33, 255, 255},  // idx 5: (4, 31, 31)
		{33, 132, 255},  // idx 6: (4, 16, 31)
		{132, 33, 255},  // idx 7: (16, 4, 31)
		{255, 33, 255},  // idx 8: (31, 4, 31)
	}
	matchBand := func(pal [4][3]uint8, r, g, b uint8) int {
		for i, c := range pal {
			dr := int(c[0]) - int(r)
			dg := int(c[1]) - int(g)
			db := int(c[2]) - int(b)
			if dr < 0 {
				dr = -dr
			}
			if dg < 0 {
				dg = -dg
			}
			if db < 0 {
				db = -db
			}
			if dr <= 12 && dg <= 12 && db <= 12 {
				return i
			}
		}
		return -1
	}
	uSlot := matchBand(upperPalette, uint8(ur>>8), uint8(ug>>8), uint8(ub>>8))
	lSlot := matchBand(lowerPalette, uint8(lr>>8), uint8(lg>>8), uint8(lb>>8))
	if uSlot < 0 || lSlot < 0 {
		t.Fatalf("unexpected band colors: upper=(%d,%d,%d) lower=(%d,%d,%d)",
			ur>>8, ug>>8, ub>>8, lr>>8, lg>>8, lb>>8)
	}
	if uSlot != lSlot {
		t.Fatalf("Master/Slave frame skew (cache incoherency): upper slot=%d vs lower slot=%d", uSlot, lSlot)
	}
	_ = hw32x.SH2COMM0 // keep import check clear
}

func TestS32XDREQHeadlessPicoDrive(t *testing.T) {
	if !libretro.Supported() || libretro.Default32XCorePath() == "" {
		t.Skip("picodrive_libretro not available")
	}
	root := repoRootForS32X(t)
	dir := writeParityTestModule(t, root, map[string]string{
		"main68k/main.go": `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_m68k

package main

import (
	hw32x "github.com/danicat/chibiten/hw/32x"
	"github.com/danicat/chibiten/hw/md"
)

var pkt [4]uint16

func main() {
	_ = md.ReadVDPStatus()
	md.VDPRegWrite(1, 0x54)
	md.VDPRegWrite(12, 0x81)

	pkt[0] = 0x1111
	pkt[1] = 0x2222
	pkt[2] = 0x3333
	pkt[3] = 0x4444
	sum, err := hw32x.DREQStream68kWords(pkt[:], 4096)
	var errFlag uint16
	if err != nil {
		errFlag = 1
	}
	hw32x.WriteCOMM68k(hw32x.COMMPayload0, sum)
	hw32x.WriteCOMM68k(hw32x.COMMPayload1, errFlag)
	hw32x.SendMainToMaster(1)
	_ = hw32x.WaitMainAck(1, 0)
	for {
	}
}
`,
		"master/main.go": `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_sh2 && chibiten_cpu_sh2_master

package main

import (
	hw32x "github.com/danicat/chibiten/hw/32x"
	"github.com/danicat/chibiten/s32x"
)

func main() {
	surf, err := s32x.NewFrameSurface(s32x.SurfaceConfig{
		Mode:     s32x.ModeDirect15,
		Width:    320,
		Height:   200,
		Priority: true,
	})
	if err != nil {
		return
	}
	cmd, _ := hw32x.WaitMasterCommand(0, 0)
	wantSum := hw32x.ReadCOMMSH2(hw32x.COMMPayload0)
	err68k := hw32x.ReadCOMMSH2(hw32x.COMMPayload1)
	gotSum, recvErr := hw32x.DREQRecvSH2Words(0x2603F000, 4, 64)
	if recvErr == hw32x.ErrDREQTimeout {
		gotSum, recvErr = hw32x.DREQDrainSH2Words(0x2603F000, 4)
	}
	var col uint16
	if err68k != 0 {
		col = s32x.PackColor(31, 0, 31, false)
	} else if recvErr != nil {
		col = s32x.PackColor(31, 0, 0, false)
	} else if gotSum != wantSum {
		col = s32x.PackColor(31, 31, 0, false)
	} else {
		col = s32x.PackColor(0, 31, 0, false)
	}
	surf.Clear(col)
	_ = surf.Flip()
	hw32x.AckMasterToMain(cmd)
	for {
	}
}
`,
		"slave/main.go": `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_sh2 && chibiten_cpu_sh2_slave

package main

func main() {
	for {
	}
}
`,
	})
	res, err := compiler.Build(compiler.BuildConfig{
		Target:            compiler.Target32X,
		S32XMode:          compiler.S32XModeMultiCPU,
		S32XMainPackage:   "./main68k",
		S32XMasterPackage: "./master",
		S32XSlavePackage:  "./slave",
		Dir:               dir,
		Title:             "DREQ TEST",
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	romPath := filepath.Join(t.TempDir(), "dreq.32x")
	if err := os.WriteFile(romPath, res.ROM, 0o644); err != nil {
		t.Fatalf("write ROM: %v", err)
	}
	rep, err := libretro.Run(libretro.Config{
		ContentPath:   romPath,
		Frames:        30,
		CaptureFrames: []int{25},
	})
	if err != nil {
		t.Fatalf("libretro.Run: %v", err)
	}
	px := rep.CapturedFrames[25].RGBAAt(160, 100)
	if px.G < 200 || px.R > 40 {
		t.Fatalf("expected green (DREQ OK), got RGBA(%d,%d,%d)", px.R, px.G, px.B)
	}
}
