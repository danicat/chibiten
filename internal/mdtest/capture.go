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
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type rspResult struct {
	s   string
	err error
}

// ErrBlastEmNotFound is returned when the blastem executable is not on PATH.
var ErrBlastEmNotFound = errors.New("blastem not found on PATH")

// BlastEmPerf reports steady-state 68000 VBlank timing measured in BlastEm.
type BlastEmPerf struct {
	Frames     int
	VBlanks    uint32
	SlowFrames int
	SteadyFPS  float64
}

// BlastEmSession manages a headless BlastEm GDB-RSP debugging session with
// timeout protection, isolated SRAM storage, stderr capture, and forced kill fallback.
type BlastEmSession struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	packets chan rspResult
	stderr  lockedBuffer
	tempDir string
	timeout time.Duration
	closed  bool
}

// StartBlastEm launches romPath under BlastEm's headless GDB-RSP debugger (-b maxFrames -D).
// It isolates XDG_DATA_HOME in a temporary directory so host BlastEm SRAM is never touched.
func StartBlastEm(ctx context.Context, romPath string, maxFrames int) (*BlastEmSession, error) {
	blastemPath, err := exec.LookPath("blastem")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBlastEmNotFound, err)
	}
	tmpDir, err := os.MkdirTemp("", "chibiten-blastem-*")
	if err != nil {
		return nil, fmt.Errorf("create blastem temp dir: %w", err)
	}
	cmd := exec.CommandContext(ctx, blastemPath, "-b", strconv.Itoa(maxFrames), "-D", romPath)
	cmd.Env = append(os.Environ(), "SDL_VIDEODRIVER=dummy", "XDG_DATA_HOME="+tmpDir)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, err
	}
	sess := &BlastEmSession{
		cmd:     cmd,
		stdin:   stdin,
		packets: make(chan rspResult, 8),
		tempDir: tmpDir,
		timeout: 8 * time.Second,
	}
	cmd.Stderr = &sess.stderr
	if err := cmd.Start(); err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, fmt.Errorf("start blastem: %w", err)
	}
	go readRSPLoop(bufio.NewReader(stdout), sess.packets)
	return sess, nil
}

// Stderr returns captured BlastEm stderr output for diagnostics.
func (s *BlastEmSession) Stderr() string {
	return s.stderr.String()
}

// Close gracefully terminates BlastEm via RSP kill, falling back to Process.Kill on timeout.
func (s *BlastEmSession) Close() error {
	if s == nil || s.closed {
		return nil
	}
	s.closed = true
	_, _ = io.WriteString(s.stdin, rspPacket("k"))
	_ = s.stdin.Close()

	done := make(chan error, 1)
	go func() { done <- s.cmd.Wait() }()
	var waitErr error
	select {
	case waitErr = <-done:
	case <-time.After(2 * time.Second):
		if s.cmd.Process != nil {
			_ = s.cmd.Process.Kill()
		}
		waitErr = <-done
	}
	_ = os.RemoveAll(s.tempDir)
	return waitErr
}

// Send transmits an RSP packet and waits up to s.timeout for the reply payload.
func (s *BlastEmSession) Send(pkt string) (string, error) {
	if _, err := io.WriteString(s.stdin, rspPacket(pkt)); err != nil {
		return "", fmt.Errorf("send RSP %q: %w (stderr=%s)", pkt, err, s.stderr.String())
	}
	timer := time.NewTimer(s.timeout)
	defer timer.Stop()
	select {
	case r, ok := <-s.packets:
		if !ok {
			return "", fmt.Errorf("read RSP %q: %w (stderr=%s)", pkt, io.EOF, s.stderr.String())
		}
		if r.err != nil {
			return "", fmt.Errorf("read RSP %q: %w (stderr=%s)", pkt, r.err, s.stderr.String())
		}
		return r.s, nil
	case <-timer.C:
		return "", fmt.Errorf("read RSP %q: RSP timeout after %v (stderr=%s)", pkt, s.timeout, s.stderr.String())
	}
}

// SetBreakpoint installs a 2-byte software breakpoint at pc and asserts "OK".
func (s *BlastEmSession) SetBreakpoint(pc uint32) error {
	rep, err := s.Send(fmt.Sprintf("Z0,%x,2", pc))
	if err != nil {
		return err
	}
	if rep != "OK" {
		return fmt.Errorf("set breakpoint 0x%x: expected OK, got %q", pc, rep)
	}
	return nil
}

// Continue resumes 68000 execution until the next breakpoint or stop packet.
func (s *BlastEmSession) Continue() (string, error) {
	return s.Send("c")
}

// ReadBytes reads n bytes from 68000 address addr with strict hex-length validation.
func (s *BlastEmSession) ReadBytes(addr uint32, n int) ([]byte, error) {
	rep, err := s.Send(fmt.Sprintf("m%x,%x", addr, n))
	if err != nil {
		return nil, err
	}
	b, err := hex.DecodeString(rep)
	if err != nil || len(b) != n {
		return nil, fmt.Errorf("readBytes(0x%x, %d): got %q (err=%v)", addr, n, rep, err)
	}
	return b, nil
}

// ReadU32 reads a big-endian uint32 from addr.
func (s *BlastEmSession) ReadU32(addr uint32) (uint32, error) {
	b, err := s.ReadBytes(addr, 4)
	if err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(b), nil
}

// ReadU16 reads a big-endian uint16 from addr.
func (s *BlastEmSession) ReadU16(addr uint32) (uint16, error) {
	b, err := s.ReadBytes(addr, 2)
	if err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint16(b), nil
}

// ReadU8 reads a single byte from addr.
func (s *BlastEmSession) ReadU8(addr uint32) (uint8, error) {
	b, err := s.ReadBytes(addr, 1)
	if err != nil {
		return 0, err
	}
	return b[0], nil
}

// WriteMem writes raw bytes to addr and verifies BlastEm replies "OK".
func (s *BlastEmSession) WriteMem(addr uint32, data []byte) error {
	rep, err := s.Send(fmt.Sprintf("M%x,%x:%s", addr, len(data), hex.EncodeToString(data)))
	if err != nil {
		return err
	}
	if rep != "OK" {
		return fmt.Errorf("writeMem(0x%x, %d B): expected OK, got %q", addr, len(data), rep)
	}
	return nil
}

// WriteU8 writes one byte to addr.
func (s *BlastEmSession) WriteU8(addr uint32, v uint8) error {
	return s.WriteMem(addr, []byte{v})
}

// WriteU16 writes a big-endian uint16 to addr.
func (s *BlastEmSession) WriteU16(addr uint32, v uint16) error {
	var buf [2]byte
	binary.BigEndian.PutUint16(buf[:], v)
	return s.WriteMem(addr, buf[:])
}

// WriteU32 writes a big-endian uint32 to addr.
func (s *BlastEmSession) WriteU32(addr uint32, v uint32) error {
	var buf [4]byte
	binary.BigEndian.PutUint32(buf[:], v)
	return s.WriteMem(addr, buf[:])
}

func rspPacket(payload string) string {
	var sum byte
	for i := 0; i < len(payload); i++ {
		sum += payload[i]
	}
	return fmt.Sprintf("$%s#%02x", payload, sum)
}

func readRSPLoop(rd *bufio.Reader, out chan<- rspResult) {
	defer close(out)
	for {
		b, err := rd.ReadByte()
		if err != nil {
			out <- rspResult{"", err}
			return
		}
		if b != '$' {
			continue
		}
		var buf bytes.Buffer
		var sum byte
		for {
			c, err := rd.ReadByte()
			if err != nil {
				out <- rspResult{"", err}
				return
			}
			if c == '#' {
				h1, err := rd.ReadByte()
				if err != nil {
					out <- rspResult{"", err}
					return
				}
				h2, err := rd.ReadByte()
				if err != nil {
					out <- rspResult{"", err}
					return
				}
				var got [1]byte
				if _, err := hex.Decode(got[:], []byte{h1, h2}); err != nil {
					out <- rspResult{"", fmt.Errorf("invalid RSP checksum %q%q: %w", h1, h2, err)}
					return
				}
				if got[0] != sum {
					out <- rspResult{"", fmt.Errorf("RSP checksum mismatch: got %02x, want %02x", got[0], sum)}
					return
				}
				out <- rspResult{buf.String(), nil}
				break
			}
			sum += c
			buf.WriteByte(c)
		}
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
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	sess, err := StartBlastEm(ctx, romPath, 400)
	if err != nil {
		return nil, err
	}
	defer func() { _ = sess.Close() }()

	if err := sess.SetBreakpoint(updatePC); err != nil {
		return nil, err
	}

	total := warmupFrames + steadyFrames
	var prevVbl, steadyVbl uint32
	slow := 0
	for f := range total {
		if _, err := sess.Continue(); err != nil {
			return nil, fmt.Errorf("continue frame %d: %w", f, err)
		}
		vbl, err := sess.ReadU32(0xFF0000)
		if err != nil {
			return nil, err
		}
		if f >= warmupFrames {
			if f > warmupFrames {
				dv := vbl - prevVbl
				if dv == 0 {
					return nil, fmt.Errorf("VBlank counter stalled at frame %d (vbl=%d)", f, vbl)
				}
				steadyVbl += dv
				if dv > 1 {
					slow++
				}
			}
			prevVbl = vbl
		}
	}
	measuredFrames := steadyFrames - 1
	if steadyVbl == 0 {
		return nil, fmt.Errorf("VBlank counter did not advance across %d measured frames", measuredFrames)
	}
	fps := 60.0 * float64(measuredFrames) / float64(steadyVbl)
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
