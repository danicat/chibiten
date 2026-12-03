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
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// BlastEmPerf reports steady-state 68000 VBlank timing measured in BlastEm.
type BlastEmPerf struct {
	Frames     int
	VBlanks    uint32
	SlowFrames int
	SteadyFPS  float64
}

func rspPacket(payload string) string {
	var sum byte
	for i := 0; i < len(payload); i++ {
		sum += payload[i]
	}
	return fmt.Sprintf("$%s#%02x", payload, sum)
}

func readRSPPacket(rd *bufio.Reader, timeout time.Duration) (string, error) {
	type res struct {
		s   string
		err error
	}
	ch := make(chan res, 1)
	go func() {
		for {
			b, err := rd.ReadByte()
			if err != nil {
				ch <- res{"", err}
				return
			}
			if b != '$' {
				continue
			}
			var buf bytes.Buffer
			for {
				c, err := rd.ReadByte()
				if err != nil {
					ch <- res{"", err}
					return
				}
				if c == '#' {
					_, _ = rd.ReadByte()
					_, _ = rd.ReadByte()
					ch <- res{buf.String(), nil}
					return
				}
				buf.WriteByte(c)
			}
		}
	}()
	select {
	case r := <-ch:
		return r.s, r.err
	case <-time.After(timeout):
		return "", fmt.Errorf("RSP timeout after %v", timeout)
	}
}

// CodeBase returns the 68000 ROM load base address of the compiled Go code section
// by reading the entry JSR target from the Mega Drive boot stub.
func (r *BuildResult) CodeBase() (uint32, error) {
	haltSeq := []byte{0x46, 0xFC, 0x27, 0x00, 0x4E, 0x72, 0x27, 0x00} // MOVE #$2700,SR; STOP #$2700
	haltIdx := bytes.Index(r.ROM[0x200:], haltSeq)
	if haltIdx < 6 {
		return 0, fmt.Errorf("could not locate halt sequence in boot stub")
	}
	jsrIdx := 0x200 + haltIdx - 6
	entryAddr := binary.BigEndian.Uint32(r.ROM[jsrIdx+2 : jsrIdx+6])
	return entryAddr - r.EntryOffset, nil
}

// VerifyBlastEm60FPS boots romPath in BlastEm's GDB-RSP debugger, breaks on
// updatePC for warmupFrames + steadyFrames iterations, and verifies the 68000
// frame loop maintains steady 60 FPS against the VBlank counter at 0xFF0000.
func VerifyBlastEm60FPS(romPath string, updatePC uint32, warmupFrames, steadyFrames int) (*BlastEmPerf, error) {
	blastemPath, err := exec.LookPath("blastem")
	if err != nil {
		return nil, fmt.Errorf("blastem not found on PATH: %w", err)
	}
	cmd := exec.Command(blastemPath, "-b", "400", "-D", romPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start blastem: %w", err)
	}
	defer func() {
		_, _ = io.WriteString(stdin, rspPacket("k"))
		_ = stdin.Close()
		_ = cmd.Wait()
	}()

	rd := bufio.NewReader(stdout)
	send := func(pkt string) (string, error) {
		if _, err := io.WriteString(stdin, rspPacket(pkt)); err != nil {
			return "", err
		}
		return readRSPPacket(rd, 8*time.Second)
	}
	readU32 := func(addr uint32) (uint32, error) {
		rep, err := send(fmt.Sprintf("m%x,4", addr))
		if err != nil {
			return 0, err
		}
		b, err := hex.DecodeString(rep)
		if err != nil || len(b) != 4 {
			return 0, fmt.Errorf("readU32(0x%x): got %q", addr, rep)
		}
		return binary.BigEndian.Uint32(b), nil
	}

	if rep, err := send(fmt.Sprintf("Z0,%x,2", updatePC)); err != nil || rep != "OK" {
		return nil, fmt.Errorf("set breakpoint 0x%x: rep=%q err=%v", updatePC, rep, err)
	}

	total := warmupFrames + steadyFrames
	var prevVbl, steadyVbl uint32
	slow := 0
	for f := 0; f < total; f++ {
		if _, err := send("c"); err != nil {
			return nil, fmt.Errorf("continue frame %d: %w (stderr=%s)", f, err, stderr.String())
		}
		vbl, err := readU32(0xFF0000)
		if err != nil {
			return nil, err
		}
		if f >= warmupFrames {
			if f > warmupFrames {
				dv := vbl - prevVbl
				steadyVbl += dv
				if dv > 1 {
					slow++
				}
			}
			prevVbl = vbl
		}
	}
	measuredFrames := steadyFrames - 1
	fps := 0.0
	if steadyVbl > 0 {
		fps = 60.0 * float64(measuredFrames) / float64(steadyVbl)
	}
	return &BlastEmPerf{
		Frames:     measuredFrames,
		VBlanks:    steadyVbl,
		SlowFrames: slow,
		SteadyFPS:  fps,
	}, nil
}

// WriteScaledPNG writes an RGBA frame scaled by integer factor scale (nearest-neighbor).
func WriteScaledPNG(path string, rgba []byte, w, h, scale int) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	img := image.NewRGBA(image.Rect(0, 0, w*scale, h*scale))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			off := (y*w + x) * 4
			c := color.RGBA{R: rgba[off], G: rgba[off+1], B: rgba[off+2], A: 255}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					img.SetRGBA(x*scale+dx, y*scale+dy, c)
				}
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// WriteScaledGIF encodes a sequence of Mega Drive RGBA frames into a crisp
// nearest-neighbor animated GIF using each frame's exact unique RGB333 colors.
func WriteScaledGIF(path string, frames [][]byte, w, h, scale, delayCentis int) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	anim := &gif.GIF{LoopCount: 0}
	sw, sh := w*scale, h*scale
	for _, rgba := range frames {
		// Build an exact palette (Mega Drive has <= 64 CRAM colors per frame).
		pal := make(color.Palette, 0, 64)
		indexByRGB := make(map[uint32]uint8, 64)
		palImg := image.NewPaletted(image.Rect(0, 0, sw, sh), nil)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				off := (y*w + x) * 4
				r, g, b := rgba[off], rgba[off+1], rgba[off+2]
				key := uint32(r)<<16 | uint32(g)<<8 | uint32(b)
				idx, ok := indexByRGB[key]
				if !ok {
					if len(pal) < 256 {
						idx = uint8(len(pal))
						pal = append(pal, color.RGBA{R: r, G: g, B: b, A: 255})
						indexByRGB[key] = idx
					} else {
						idx = uint8(pal.Index(color.RGBA{R: r, G: g, B: b, A: 255}))
					}
				}
				for dy := 0; dy < scale; dy++ {
					rowOff := (y*scale+dy)*palImg.Stride + x*scale
					for dx := 0; dx < scale; dx++ {
						palImg.Pix[rowOff+dx] = idx
					}
				}
			}
		}
		if len(pal) == 0 {
			pal = append(pal, color.RGBA{A: 255})
		}
		palImg.Palette = pal
		anim.Image = append(anim.Image, palImg)
		anim.Delay = append(anim.Delay, delayCentis)
		anim.Disposal = append(anim.Disposal, gif.DisposalNone)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := gif.EncodeAll(f, anim); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
