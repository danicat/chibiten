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
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten/internal/compiler"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
	"github.com/danicat/chibiten/internal/mdtest/libretro"
	"github.com/danicat/chibiten/s32x"
)

func repoRootForS32X(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func writeParityTestModule(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	goMod := fmt.Sprintf("module s32xparity\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => %s\n", root)
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}
	for rel, content := range files {
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	return dir
}

// pngRoundTrip encodes img as a PNG file on disk and decodes it back, ensuring
// both Desktop and PicoDrive frames are verified as actual PNG artifacts.
func pngRoundTrip(t *testing.T, dir, name string, img image.Image) image.Image {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode PNG %s: %v", name, err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write PNG %s: %v", p, err)
	}
	dec, err := png.Decode(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("decode PNG %s: %v", name, err)
	}
	return dec
}

// setupDesktopGenesisPlanes sets up the exact same Genesis Plane A + Plane B +
// Backdrop scene rendered by the Main-68K unit in the .32x ROM.
func setupDesktopGenesisPlanes(vdp *ebitenhost.VDPRenderer) {
	// CRAM pal 0:
	//   idx 0 (backdrop): dark blue BGR333 0x0600 (B=3, G=0, R=0)
	//   idx 1 (Plane B):  yellow    BGR333 0x00EE (B=0, G=7, R=7)
	//   idx 2 (Plane A):  cyan      BGR333 0x0EE0 (B=7, G=7, R=0)
	vdp.CRAM[0][0] = 0x0600
	vdp.CRAM[0][1] = 0x00EE
	vdp.CRAM[0][2] = 0x0EE0
	vdp.BackdropPal = 0
	vdp.BackdropIdx = 0

	var tile1, tile2 [ebitenhost.TileBytes]byte
	for i := range tile1 {
		tile1[i] = 0x11
		tile2[i] = 0x22
	}
	vdp.LoadTile(1, tile1)
	vdp.LoadTile(2, tile2)

	// Plane B: left half x=0..19, y=0..27 (pixels 0..159, 0..223).
	for y := uint8(0); y < 28; y++ {
		for x := uint8(0); x < 20; x++ {
			vdp.SetPlaneCell(ebitenhost.VRAMPlaneBBase, x, y, 1)
		}
	}
	// Plane A: horizontal band x=4..35, y=4..11 (pixels 32..287, 32..95).
	for y := uint8(4); y < 12; y++ {
		for x := uint8(4); x < 36; x++ {
			vdp.SetPlaneCell(ebitenhost.VRAMPlaneABase, x, y, 2)
		}
	}
}

const parityMain68kSrc = `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_m68k

package main

import "github.com/danicat/chibiten/hw/md"

var tile1 [32]byte
var tile2 [32]byte

func main() {
	// Configure H40 Genesis VDP with VInt masked (Reg 1 = 0x14 during setup, 0x54 active).
	_ = md.ReadVDPStatus()
	md.VDPRegWrite(0, 0x04)
	md.VDPRegWrite(1, 0x14)
	md.VDPRegWrite(2, 0x30) // Plane A = 0xC000
	md.VDPRegWrite(3, 0x34) // Window  = 0xD000
	md.VDPRegWrite(4, 0x07) // Plane B = 0xE000
	md.VDPRegWrite(5, 0x78) // SAT     = 0xF000
	md.VDPRegWrite(7, 0x00) // Backdrop = pal 0 idx 0
	md.VDPRegWrite(11, 0x00)
	md.VDPRegWrite(12, 0x81) // H40 (320px)
	md.VDPRegWrite(13, 0x3F) // HScroll = 0xFC00
	md.VDPRegWrite(15, 0x02) // Auto-inc = 2
	md.VDPRegWrite(16, 0x01) // 64x32 cells
	md.VDPRegWrite(17, 0x00)
	md.VDPRegWrite(18, 0x00)

	md.SetCRAMColor(0, 0, 0x0600) // dark blue backdrop
	md.SetCRAMColor(0, 1, 0x00EE) // yellow Plane B
	md.SetCRAMColor(0, 2, 0x0EE0) // cyan Plane A

	for i := 0; i < 32; i++ {
		tile1[i] = 0x11
		tile2[i] = 0x22
	}
	md.UploadTile(1, &tile1)
	md.UploadTile(2, &tile2)

	// Plane B (0xE000): left half x=0..19, y=0..27.
	for y := uint8(0); y < 28; y++ {
		for x := uint8(0); x < 20; x++ {
			md.SetPlaneCell(0xE000, x, y, 1)
		}
	}
	// Plane A (0xC000): horizontal band x=4..35, y=4..11.
	for y := uint8(4); y < 12; y++ {
		for x := uint8(4); x < 36; x++ {
			md.SetPlaneCell(0xC000, x, y, 2)
		}
	}

	// Enable Genesis display (Reg 1 = 0x54: display ON, MD mode, VInt masked).
	md.VDPRegWrite(1, 0x54)
	for {
	}
}
`

const paritySlaveSH2Src = `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_sh2 && chibiten_cpu_sh2_slave

package main

func main() {
	for {
	}
}
`

// compareImagesBGR555 compares Desktop and PicoDrive PNG images pixel-by-pixel
// in 5-bit per-channel space (0..31), absorbing minor Genesis DAC / RGB565
// rounding differences while catching any compositing, mode, PRI, or Through bug.
func compareImagesBGR555(t *testing.T, label string, desktop, emu image.Image, maxDelta5 int) {
	t.Helper()
	db := desktop.Bounds()
	eb := emu.Bounds()
	if db.Dx() != eb.Dx() || db.Dy() != eb.Dy() {
		t.Fatalf("%s: dimension mismatch desktop=%dx%d vs emu=%dx%d", label, db.Dx(), db.Dy(), eb.Dx(), eb.Dy())
	}
	w, h := db.Dx(), db.Dy()
	total := w * h
	diff := 0
	maxSeen := 0
	var firstDiff string
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dr, dg, db8 := imageRGB8At(desktop, db.Min.X+x, db.Min.Y+y)
			er, eg, eb8 := imageRGB8At(emu, eb.Min.X+x, eb.Min.Y+y)
			dR := absDiffU8(dr>>3, er>>3)
			dG := absDiffU8(dg>>3, eg>>3)
			dB := absDiffU8(db8>>3, eb8>>3)
			mx := dR
			if dG > mx {
				mx = dG
			}
			if dB > mx {
				mx = dB
			}
			if mx > maxSeen {
				maxSeen = mx
			}
			if mx > maxDelta5 {
				diff++
				if firstDiff == "" {
					firstDiff = fmt.Sprintf("first diff at (%d,%d): desktop=RGB(%d,%d,%d) emu=RGB(%d,%d,%d) delta5=(%d,%d,%d)",
						x, y, dr, dg, db8, er, eg, eb8, dR, dG, dB)
				}
			}
		}
	}
	matchPct := 100.0 * float64(total-diff) / float64(total)
	if diff > 0 {
		sample := func(x, y int) string {
			dr, dg, db8 := imageRGB8At(desktop, db.Min.X+x, db.Min.Y+y)
			er, eg, eb8 := imageRGB8At(emu, eb.Min.X+x, eb.Min.Y+y)
			return fmt.Sprintf("(%d,%d) desk=(%d,%d,%d) emu=(%d,%d,%d)", x, y, dr, dg, db8, er, eg, eb8)
		}
		t.Fatalf("%s: pixel parity failed: match=%.3f%% (%d/%d), diff=%d, maxDelta5=%d; %s\n  samples: %s | %s | %s | %s",
			label, matchPct, total-diff, total, diff, maxSeen, firstDiff,
			sample(10, 10), sample(100, 100), sample(200, 100), sample(300, 10))
	}
}

func TestS32XSuperVDPPixelParityAllModes(t *testing.T) {
	if !libretro.Supported() {
		t.Skip("libretro requires cgo on darwin/linux")
	}
	if libretro.Default32XCorePath() == "" {
		t.Skip("picodrive_libretro core not installed")
	}

	root := repoRootForS32X(t)
	ebitenhost.ResetUnrestrictedDesktop()
	ebitenhost.ResetDesktopHooks()
	t.Cleanup(func() {
		ebitenhost.ResetUnrestrictedDesktop()
		ebitenhost.ResetDesktopHooks()
	})

	cases := []struct {
		name         string
		masterSH2Src string
		renderDesk   func(t *testing.T, vdp *ebitenhost.VDPRenderer)
	}{
		{
			name: "Packed8_PRI1_Through_WithGenesisPlanes",
			masterSH2Src: `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_sh2 && chibiten_cpu_sh2_master

package main

import hw32x "github.com/danicat/chibiten/hw/32x"

func main() {
	hw32x.SetVDPMode(hw32x.BitmapPacked8, true)
	hw32x.WaitVBlank()
	hw32x.SetCRAMEntry(0, 0x8000)
	hw32x.SetCRAMEntry(1, 0x001F)
	hw32x.SetCRAMEntry(2, 0x03E0)

	for buf := 0; buf < 2; buf++ {
		hw32x.SetLinearLineTable(224, 0x0100, 160)
		hw32x.AutoFill(0x0100, 160*224, 0x0000)
		for y := uint32(64); y < 160; y++ {
			row := uint32(0x0200) + y*320
			for x := uint32(80); x < 160; x += 2 {
				hw32x.WriteFB16(row+x, 0x0101)
			}
			for x := uint32(160); x < 240; x += 2 {
				hw32x.WriteFB16(row+x, 0x0202)
			}
		}
		_ = hw32x.FlipFramebuffer()
	}
	for {
	}
}
`,
			renderDesk: func(t *testing.T, vdp *ebitenhost.VDPRenderer) {
				surf, err := s32x.NewFrameSurface(s32x.SurfaceConfig{
					Mode:     s32x.ModePacked8,
					Width:    320,
					Height:   224,
					Priority: true,
				})
				if err != nil {
					t.Fatalf("NewFrameSurface(Packed8): %v", err)
				}
				defer surf.Detach()
				surf.SetPaletteColor(0, s32x.PackColor(0, 0, 0, true))
				surf.SetPaletteColor(1, s32x.PackColor(31, 0, 0, false))
				surf.SetPaletteColor(2, s32x.PackColor(0, 31, 0, false))
				surf.Clear(0x0000)
				for y := 64; y < 160; y++ {
					for x := 80; x < 160; x++ {
						surf.SetPixel8(x, y, 1)
					}
					for x := 160; x < 240; x++ {
						surf.SetPixel8(x, y, 2)
					}
				}
				if err := surf.Flip(); err != nil {
					t.Fatalf("Flip(Packed8): %v", err)
				}
				vdp.RenderFrame()
			},
		},
		{
			name: "Direct15_320x200_PRI1_Through_WithGenesisPlanes",
			masterSH2Src: `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_sh2 && chibiten_cpu_sh2_master

package main

import hw32x "github.com/danicat/chibiten/hw/32x"

func main() {
	hw32x.SetVDPMode(hw32x.BitmapDirect15, true)
	magenta := hw32x.PackBGR555(31, 0, 31, false)
	white := hw32x.PackBGR555(31, 31, 31, false)

	for buf := 0; buf < 2; buf++ {
		hw32x.SetLinearLineTable(200, 0x0100, 320)
		for y := uint8(200); y < 224; y++ {
			hw32x.SetLineTableEntry(y, 0x0100)
		}
		hw32x.AutoFill(0x0100, 320*200, hw32x.BGR555ThroughBit)
		for y := uint32(48); y < 144; y++ {
			row := uint32(0x0200) + y*640
			for x := uint32(64); x < 176; x++ {
				hw32x.WriteFB16(row+x*2, magenta)
			}
		}
		for y := uint32(72); y < 120; y++ {
			row := uint32(0x0200) + y*640
			for x := uint32(96); x < 144; x++ {
				hw32x.WriteFB16(row+x*2, white)
			}
		}
		_ = hw32x.FlipFramebuffer()
	}
	for {
	}
}
`,
			renderDesk: func(t *testing.T, vdp *ebitenhost.VDPRenderer) {
				surf, err := s32x.NewFrameSurface(s32x.SurfaceConfig{
					Mode:     s32x.ModeDirect15,
					Width:    320,
					Height:   200,
					Priority: true,
				})
				if err != nil {
					t.Fatalf("NewFrameSurface(Direct15): %v", err)
				}
				defer surf.Detach()
				magenta := s32x.PackColor(31, 0, 31, false)
				white := s32x.PackColor(31, 31, 31, false)
				surf.Clear(s32x.ThroughBit)
				for y := 200; y < 224; y++ {
					surf.SetLineOffset(y, s32x.LineTableWords)
				}
				for y := 48; y < 144; y++ {
					for x := 64; x < 176; x++ {
						surf.SetPixel15(x, y, magenta)
					}
				}
				for y := 72; y < 120; y++ {
					for x := 96; x < 144; x++ {
						surf.SetPixel15(x, y, white)
					}
				}
				if err := surf.Flip(); err != nil {
					t.Fatalf("Flip(Direct15): %v", err)
				}
				vdp.RenderFrame()
			},
		},
		{
			name: "RLE_PRI0_Through_WithGenesisPlanes",
			masterSH2Src: `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_sh2 && chibiten_cpu_sh2_master

package main

import hw32x "github.com/danicat/chibiten/hw/32x"

func main() {
	hw32x.SetVDPMode(hw32x.BitmapRLE, false)
	hw32x.WaitVBlank()
	hw32x.SetCRAMEntry(0, hw32x.PackBGR555(0, 0, 31, false)) // Blue, Through=0 (behind Genesis planes, over backdrop)
	hw32x.SetCRAMEntry(1, hw32x.PackBGR555(31, 15, 0, true)) // Orange, Through=1 (in front of Genesis planes!)

	for buf := 0; buf < 2; buf++ {
		// bgRun at word 0x0100 (byte 0x0200): 256 px idx 0, 64 px idx 0.
		hw32x.WriteFB16(0x0200, (255<<8)|0)
		hw32x.WriteFB16(0x0202, (63<<8)|0)
		// bandRun at word 0x0104 (byte 0x0208): 100 px idx 0, 120 px idx 1, 100 px idx 0.
		hw32x.WriteFB16(0x0208, (99<<8)|0)
		hw32x.WriteFB16(0x020A, (119<<8)|1)
		hw32x.WriteFB16(0x020C, (99<<8)|0)

		for y := uint8(0); y < 224; y++ {
			if y >= 80 && y < 144 {
				hw32x.SetLineTableEntry(y, 0x0104)
			} else {
				hw32x.SetLineTableEntry(y, 0x0100)
			}
		}
		_ = hw32x.FlipFramebuffer()
	}
	for {
	}
}
`,
			renderDesk: func(t *testing.T, vdp *ebitenhost.VDPRenderer) {
				surf, err := s32x.NewFrameSurface(s32x.SurfaceConfig{
					Mode:     s32x.ModeRLE,
					Width:    320,
					Height:   224,
					Priority: false,
				})
				if err != nil {
					t.Fatalf("NewFrameSurface(RLE): %v", err)
				}
				defer surf.Detach()
				surf.SetPaletteColor(0, s32x.PackColor(0, 0, 31, false))
				surf.SetPaletteColor(1, s32x.PackColor(31, 15, 0, true))
				bgRun := []byte{255, 0, 63, 0}
				bandRun := []byte{99, 0, 119, 1, 99, 0}
				surf.WriteRLEScanline(0, 0x0100, bgRun)
				surf.WriteRLEScanline(80, 0x0104, bandRun)
				for y := 0; y < 224; y++ {
					if y >= 80 && y < 144 {
						surf.SetLineOffset(y, 0x0104)
					} else {
						surf.SetLineOffset(y, 0x0100)
					}
				}
				if err := surf.Flip(); err != nil {
					t.Fatalf("Flip(RLE): %v", err)
				}
				vdp.RenderFrame()
			},
		},
		{
			name: "FrameSurface_SH2_Packed8_Blit_WithGenesisPlanes",
			masterSH2Src: `//go:build chibiten_console && chibiten_target_32x && chibiten_cpu_sh2 && chibiten_cpu_sh2_master

package main

import "github.com/danicat/chibiten/s32x"

var opaquePatch [16]byte
var transPatch [16]byte

func main() {
	surf, err := s32x.NewFrameSurface(s32x.SurfaceConfig{
		Mode:     s32x.ModePacked8,
		Width:    320,
		Height:   224,
		Priority: true,
	})
	if err != nil {
		for {
		}
	}
	surf.SetPaletteColor(0, s32x.PackColor(0, 0, 0, true))
	surf.SetPaletteColor(1, s32x.PackColor(31, 0, 0, false))
	surf.SetPaletteColor(2, s32x.PackColor(0, 31, 0, false))
	surf.SetPaletteColor(3, s32x.PackColor(0, 0, 31, false))

	for i := 0; i < 16; i++ {
		if (i & 1) == 0 {
			opaquePatch[i] = 0
			transPatch[i] = 0
		} else {
			opaquePatch[i] = 2
			transPatch[i] = 3
		}
	}

	for buf := 0; buf < 2; buf++ {
		surf.Clear(0x0000)
		for y := 64; y < 128; y++ {
			for x := 80; x < 160; x++ {
				surf.SetPixel8(x, y, 1)
			}
		}
		surf.BlitOpaque(90, 70, 4, 4, opaquePatch[:])
		surf.BlitTransparent(110, 70, 4, 4, transPatch[:])
		_ = surf.Flip()
	}
	for {
	}
}
`,
			renderDesk: func(t *testing.T, vdp *ebitenhost.VDPRenderer) {
				surf, err := s32x.NewFrameSurface(s32x.SurfaceConfig{
					Mode:     s32x.ModePacked8,
					Width:    320,
					Height:   224,
					Priority: true,
				})
				if err != nil {
					t.Fatalf("NewFrameSurface(Packed8 SH2): %v", err)
				}
				defer surf.Detach()
				surf.SetPaletteColor(0, s32x.PackColor(0, 0, 0, true))
				surf.SetPaletteColor(1, s32x.PackColor(31, 0, 0, false))
				surf.SetPaletteColor(2, s32x.PackColor(0, 31, 0, false))
				surf.SetPaletteColor(3, s32x.PackColor(0, 0, 31, false))

				var opaquePatch [16]byte
				var transPatch [16]byte
				for i := 0; i < 16; i++ {
					if (i & 1) == 0 {
						opaquePatch[i] = 0
						transPatch[i] = 0
					} else {
						opaquePatch[i] = 2
						transPatch[i] = 3
					}
				}

				surf.Clear(0x0000)
				for y := 64; y < 128; y++ {
					for x := 80; x < 160; x++ {
						surf.SetPixel8(x, y, 1)
					}
				}
				surf.BlitOpaque(90, 70, 4, 4, opaquePatch[:])
				surf.BlitTransparent(110, 70, 4, 4, transPatch[:])
				if err := surf.Flip(); err != nil {
					t.Fatalf("Flip(Packed8 SH2): %v", err)
				}
				vdp.RenderFrame()
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ebitenhost.ResetDesktopHooks()
			modDir := writeParityTestModule(t, root, map[string]string{
				"main68k/main.go": parityMain68kSrc,
				"master/main.go":  tc.masterSH2Src,
				"slave/main.go":   paritySlaveSH2Src,
			})

			res, err := compiler.Build(compiler.BuildConfig{
				Target:            compiler.Target32X,
				S32XMode:          compiler.S32XModeMultiCPU,
				S32XMainPackage:   "./main68k",
				S32XMasterPackage: "./master",
				S32XSlavePackage:  "./slave",
				Dir:               modDir,
				Title:             "32X PARITY TEST",
			})
			if err != nil {
				t.Fatalf("compiler.Build(%s): %v", tc.name, err)
			}
			outDir := t.TempDir()
			romPath := filepath.Join(outDir, tc.name+".32x")
			if err := os.WriteFile(romPath, res.ROM, 0o644); err != nil {
				t.Fatalf("write ROM: %v", err)
			}

			rep, err := libretro.Run(libretro.Config{
				ContentPath:   romPath,
				Frames:        45,
				CaptureFrames: []int{45},
			})
			if err != nil {
				t.Fatalf("libretro.Run(%s): %v", tc.name, err)
			}
			emuImg := rep.CapturedFrames[45]
			if emuImg == nil {
				t.Fatalf("missing PicoDrive captured frame 45")
			}

			vdp := ebitenhost.NewVDPRenderer()
			setupDesktopGenesisPlanes(vdp)
			tc.renderDesk(t, vdp)
			deskImg := RGBAImageFromBytes(vdp.FrameRGBA[:], ebitenhost.ScreenWidth, ebitenhost.ScreenHeight)

			deskPNG := pngRoundTrip(t, outDir, tc.name+"_desktop.png", deskImg)
			emuPNG := pngRoundTrip(t, outDir, tc.name+"_picodrive.png", emuImg)

			// Tolerance of 2 in 5-bit space absorbs Genesis BGR333 DAC (0xE=238 vs 255)
			// while catching any compositing, mode, PRI, Through, or geometry mismatch.
			compareImagesBGR555(t, tc.name, deskPNG, emuPNG, 2)
		})
	}
}
