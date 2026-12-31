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

package compiler_test

import (
	"encoding/binary"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/mdtest/libretro"
	"github.com/danicat/chibiten/internal/rom"
)

func TestBuild32XSingleCPU(t *testing.T) {
	dir := writeTestModule(t, repoRoot(t), map[string]string{
		"main.go": `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_m68k

package main

import "github.com/danicat/chibiten/target"

var ok uint32

func main() {
	if target.Is32X && target.Has32X && target.HasSuperVDP && target.HasPWM {
		ok = 1
	}
	for {
	}
}
`,
	})

	res, err := compiler.Build(compiler.BuildConfig{
		Target:   compiler.Target32X,
		S32XMode: compiler.S32XModeSingleCPU,
		Dir:      dir,
		Title:    "SINGLE CPU 32X",
	}, ".")
	if err != nil {
		t.Fatalf("Build(-target 32x single-cpu): %v", err)
	}
	if res.Target != compiler.Target32X || res.S32XMode != compiler.S32XModeSingleCPU {
		t.Fatalf("unexpected result target=%q mode=%q", res.Target, res.S32XMode)
	}
	if got := string(res.ROM[0x0100:0x0110]); got != "SEGA 32X        " {
		t.Fatalf("header console name = %q, want SEGA 32X", got)
	}
	if got := binary.BigEndian.Uint16(res.ROM[0x018E:0x0190]); got != rom.ComputeChecksum(res.ROM) {
		t.Fatalf("ROM checksum mismatch")
	}

	// Passing S32XMainPackage with no positional patterns and default mode
	// must also succeed (aligned with CLI -target 32x -32x-main <pkg>).
	resMainFlag, err := compiler.Build(compiler.BuildConfig{
		Target:          compiler.Target32X,
		S32XMainPackage: ".",
		Dir:             dir,
		Title:           "SINGLE CPU 32X FLAG",
	})
	if err != nil {
		t.Fatalf("Build(-target 32x -32x-main . without -32x-mode): %v", err)
	}
	if resMainFlag.Target != compiler.Target32X || resMainFlag.S32XMode != compiler.S32XModeSingleCPU {
		t.Fatalf("unexpected result target=%q mode=%q", resMainFlag.Target, resMainFlag.S32XMode)
	}
}

func TestBuild32XMultiCPUAndHeadlessVerify(t *testing.T) {
	dir := writeTestModule(t, repoRoot(t), map[string]string{
		"internal/hal/reg/reg.go": `package reg

func Read16(addr uint32) uint16         { return 0 }
func Write16(addr uint32, val uint16)   {}
func Write32(addr uint32, val uint32)   {}
`,
		"main68k/main.go": `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_m68k

package main

import "github.com/danicat/chibiten/target"

var booted uint32

func main() {
	if target.Is32X && target.HasSuperVDP {
		booted = 1
	}
	for {
	}
}
`,
		"master/main.go": `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_sh2 && chibiten_cpu_sh2_master

package main

import (
	"compilertest/internal/hal/reg"
	"github.com/danicat/chibiten/target"
)

func fillSolid(bgr555 uint16) {
	// Set 32X VDP Mode = Direct Color (2) + PRI=1 (0x80) -> 0x0082.
	reg.Write16(0x20004100, 0x0082)

	pair := (uint32(bgr555) << 16) | uint32(bgr555)

	// Fill both framebuffers so either active buffer displays the solid color.
	for buf := 0; buf < 2; buf++ {
		var lineOff uint16 = 0x0100
		for y := uint32(0); y < 200; y++ {
			reg.Write16(0x24000000+y*2, lineOff)
			lineOff += 320
		}
		for i := uint32(0); i < 320*200/2; i++ {
			reg.Write32(0x24000200+i*4, pair)
		}
		fs := reg.Read16(0x2000410A) ^ 1
		reg.Write16(0x2000410A, fs)
		want := fs & 1
		for (reg.Read16(0x2000410A) & 1) != want {
		}
	}
}

func main() {
	if target.Is32X && target.Has32X && target.HasSuperVDP && target.HasPWM {
		// Solid BGR555 pure red (R=31, G=0, B=0 -> 0x001F).
		fillSolid(0x001F)
	}
	for {
	}
}
`,
		"slave/main.go": `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_sh2 && chibiten_cpu_sh2_slave

package main

import "github.com/danicat/chibiten/target"

var slaveReady uint32

func main() {
	if target.Is32X {
		slaveReady = 1
	}
	for {
	}
}
`,
	})

	chkRes, err := compiler.Check32XMulti(compiler.S32XMultiCheckConfig{
		Dir:           dir,
		MainPackage:   "./main68k",
		MasterPackage: "./master",
		SlavePackage:  "./slave",
	})
	if err != nil {
		t.Fatalf("Check32XMulti: %v", err)
	}
	if chkRes.MainCheck == nil || chkRes.MasterCheck == nil || chkRes.SlaveCheck == nil {
		t.Fatalf("expected all three check results to be populated")
	}

	outPath := filepath.Join(t.TempDir(), "solid_red.32x")
	res, err := compiler.BuildToFile(compiler.BuildConfig{
		Target:            compiler.Target32X,
		S32XMode:          compiler.S32XModeMultiCPU,
		Dir:               dir,
		Title:             "CHIBITEN 32X RED",
		S32XMainPackage:   "./main68k",
		S32XMasterPackage: "./master",
		S32XSlavePackage:  "./slave",
	}, outPath)
	if err != nil {
		t.Fatalf("BuildToFile(-target 32x multi-cpu): %v", err)
	}
	if res.SH2MasterUnit == nil || res.SH2SlaveUnit == nil || res.SH2Linked == nil {
		t.Fatalf("expected Master/Slave SH-2 compiled units and dual-linked image")
	}

	if !libretro.Supported() || libretro.Default32XCorePath() == "" {
		t.Skip("picodrive_libretro not available for headless 32X verification")
	}

	rep, err := libretro.Run(libretro.Config{
		ContentPath:   outPath,
		Frames:        30,
		CaptureFrames: []int{30},
	})
	if err != nil {
		t.Fatalf("libretro.Run(.32x): %v", err)
	}
	if rep.NonBlackFrames == 0 {
		t.Fatalf("expected non-black frames from compiled Go Master SH-2 fill, got 0/%d", rep.FramesRun)
	}
	img := rep.CapturedFrames[30]
	if img == nil {
		t.Fatalf("missing captured frame 30")
	}
	cx, cy := img.Bounds().Dx()/2, img.Bounds().Dy()/2
	px := img.RGBAAt(cx, cy)
	// BGR555 0x001F -> pure red (R >= 240, G <= 16, B <= 16).
	if px.R < 240 || px.G > 16 || px.B > 16 {
		t.Fatalf("center pixel (%d,%d) = RGBA(%d,%d,%d,%d), want solid red (~255,0,0)",
			cx, cy, px.R, px.G, px.B, px.A)
	}
}

// TestBuild32XPWMAudioOnlyAndVerify compiles a pure-Go 32X multi-CPU ROM whose
// Slave SH-2 drives stereo 22.05 kHz PWM audio via Tier-1 audio/pwm (with zero
// YM2612 FM or SN76489 PSG output) and verifies active PWM RMS with zero dropout
// frames headlessly in PicoDrive.
func TestBuild32XPWMAudioOnlyAndVerify(t *testing.T) {
	dir := writeTestModule(t, repoRoot(t), map[string]string{
		"main68k/main.go": `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_m68k

package main

func main() {
	for {
	}
}
`,
		"master/main.go": `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_sh2 && chibiten_cpu_sh2_master

package main

func main() {
	for {
	}
}
`,
		"slave/main.go": `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_sh2 && chibiten_cpu_sh2_slave

package main

import "github.com/danicat/chibiten/audio/pwm"

var buf [368 * 2]int16

func main() {
	if err := pwm.Init(22050); err != nil {
		for {
		}
	}
	pwm.Volume(220)
	for i := 0; i < 368; i++ {
		if (i & 16) != 0 {
			buf[i*2] = 20000
			buf[i*2+1] = -20000
		} else {
			buf[i*2] = -20000
			buf[i*2+1] = 20000
		}
	}
	for {
		if pwm.Queued() < 1024 {
			pwm.Submit(buf[:])
		} else {
			pwm.Service()
		}
	}
}
`,
	})

	outPath := filepath.Join(t.TempDir(), "pwm_only.32x")
	res, err := compiler.BuildToFile(compiler.BuildConfig{
		Target:            compiler.Target32X,
		S32XMode:          compiler.S32XModeMultiCPU,
		Dir:               dir,
		Title:             "CHIBITEN 32X PWM",
		S32XMainPackage:   "./main68k",
		S32XMasterPackage: "./master",
		S32XSlavePackage:  "./slave",
	}, outPath)
	if err != nil {
		t.Fatalf("BuildToFile(pwm_only): %v", err)
	}
	for name, addr := range res.SH2Linked.Slave.Symbols {
		if len(name) >= 12 && name[len(name)-12:] == "handlePWMIRQ" {
			t.Logf("found slave PWM ISR symbol: %s @ 0x%08X", name, addr)
		}
	}

	if !libretro.Supported() || libretro.Default32XCorePath() == "" {
		t.Skip("picodrive_libretro not available")
	}
	rep, err := libretro.Run(libretro.Config{
		ContentPath: outPath,
		Frames:      60,
	})
	if err != nil {
		t.Fatalf("libretro.Run(pwm_only.32x): %v", err)
	}
	t.Logf("PicoDrive compiled Go audio/pwm only: RMS=%.5f peak=%.5f active=%d/%d dropouts=%d",
		rep.AudioRMS, rep.AudioPeak, rep.AudioActiveFrames, rep.FramesRun, rep.AudioDropoutFrames)
	if rep.AudioRMS < 0.08 {
		t.Fatalf("expected active stereo PWM-only RMS >= 0.08, got %.5f", rep.AudioRMS)
	}
	if rep.AudioDropoutFrames != 0 {
		t.Fatalf("expected 0 PWM-only audio dropout frames, got %d", rep.AudioDropoutFrames)
	}
}
