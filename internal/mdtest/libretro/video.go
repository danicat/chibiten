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

package libretro

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
)

// scaleRGBA writes a crisp nearest-neighbor scaled copy of src (srcW x srcH RGBA)
// into dst (dstW x dstH RGBA) with zero padding. When srcW/srcH differs from the
// stream's base geometry (such as a mid-run Mega Drive H32/H40 switch between
// 256x224 and 320x224), the frame is resampled edge-to-edge into dstW x dstH so
// the rawvideo stream stays locked with zero desync.
func scaleRGBA(dst []byte, dstW, dstH int, src []byte, srcW, srcH int) {
	if dstW == srcW && dstH == srcH {
		copy(dst, src[:dstW*dstH*4])
		return
	}
	xOff := make([]int, dstW)
	for x := 0; x < dstW; x++ {
		xOff[x] = ((x * srcW) / dstW) * 4
	}
	srcStride := srcW * 4
	dstStride := dstW * 4
	for y := 0; y < dstH; y++ {
		srcY := (y * srcH) / dstH
		srcRow := src[srcY*srcStride : (srcY+1)*srcStride]
		dstRow := dst[y*dstStride : (y+1)*dstStride]
		for x := 0; x < dstW; x++ {
			so := xOff[x]
			do := x * 4
			dstRow[do] = srcRow[so]
			dstRow[do+1] = srcRow[so+1]
			dstRow[do+2] = srcRow[so+2]
			dstRow[do+3] = srcRow[so+3]
		}
	}
}

func evenDim(n int) int {
	if n%2 != 0 {
		return n + 1
	}
	return n
}

func encodeS16LE(dst []byte, samples []int16) []byte {
	need := len(samples) * 2
	if cap(dst) < need {
		dst = make([]byte, need)
	} else {
		dst = dst[:need]
	}
	for i, s := range samples {
		binary.LittleEndian.PutUint16(dst[i*2:], uint16(s))
	}
	return dst
}

const asyncPipeQueueDepth = 64

// asyncPipeWriter drains queued byte slices to an OS pipe in a background
// goroutine so feeding video on stdin and audio on fd 3 can never deadlock.
type asyncPipeWriter struct {
	file      *os.File
	chunks    chan []byte
	done      chan struct{}
	closeOnce sync.Once
	closed    bool
	err       error
}

func newAsyncPipeWriter(f *os.File) *asyncPipeWriter {
	w := &asyncPipeWriter{
		file:   f,
		chunks: make(chan []byte, asyncPipeQueueDepth),
		done:   make(chan struct{}),
	}
	go w.loop()
	return w
}

func (w *asyncPipeWriter) loop() {
	defer close(w.done)
	defer func() { _ = w.file.Close() }()

	for chunk := range w.chunks {
		if _, err := w.file.Write(chunk); err != nil {
			w.err = err
			return
		}
	}
}

func (w *asyncPipeWriter) Write(p []byte) error {
	if len(p) == 0 {
		return nil
	}
	if w.closed {
		return io.ErrClosedPipe
	}
	select {
	case <-w.done:
		if w.err != nil {
			return w.err
		}
		return io.ErrClosedPipe
	default:
	}

	cp := make([]byte, len(p))
	copy(cp, p)
	select {
	case <-w.done:
		if w.err != nil {
			return w.err
		}
		return io.ErrClosedPipe
	case w.chunks <- cp:
		return nil
	}
}

func (w *asyncPipeWriter) Close() error {
	w.closeOnce.Do(func() {
		w.closed = true
		close(w.chunks)
	})
	<-w.done
	return w.err
}

type ffmpegStream struct {
	label      string
	cmd        *exec.Cmd
	videoStdin io.WriteCloser
	audioPipe  *asyncPipeWriter
	stderr     bytes.Buffer
	closed     bool
}

func startFFmpegStream(label, outPath string, width, height int, fps float64, withAudio bool, sampleRate int) (*ffmpegStream, error) {
	if fps <= 0 {
		fps = 60.0
	}
	if sampleRate <= 0 {
		sampleRate = 44100
	}

	fpsArg := strconv.FormatFloat(fps, 'f', 6, 64)
	if math.Abs(fps-math.Round(fps)) < 1e-6 {
		fpsArg = strconv.Itoa(int(math.Round(fps)))
	}

	args := []string{
		"-y",
		"-hide_banner",
		"-loglevel", "error",
		"-f", "rawvideo",
		"-pixel_format", "rgba",
		"-video_size", fmt.Sprintf("%dx%d", width, height),
		"-framerate", fpsArg,
		"-i", "pipe:0",
	}

	var audioR, audioW *os.File
	if withAudio {
		var err error
		audioR, audioW, err = os.Pipe()
		if err != nil {
			return nil, fmt.Errorf("libretro: create audio pipe (%s): %w", label, err)
		}
		args = append(args,
			"-f", "s16le",
			"-ar", strconv.Itoa(sampleRate),
			"-ac", "2",
			"-i", "pipe:3",
			"-map", "0:v:0",
			"-map", "1:a:0",
		)
	}

	args = append(args,
		"-c:v", "libx264",
		"-preset", "fast",
		"-crf", "18",
		"-pix_fmt", "yuv420p",
	)

	if withAudio {
		args = append(args, "-c:a", "aac", "-b:a", "192k")
	} else {
		args = append(args, "-an")
	}

	args = append(args, "-movflags", "+faststart", outPath)

	cmd := exec.Command("ffmpeg", args...)
	s := &ffmpegStream{
		label: label,
		cmd:   cmd,
	}
	cmd.Stderr = &s.stderr

	stdin, err := cmd.StdinPipe()
	if err != nil {
		if audioR != nil {
			_ = audioR.Close()
		}
		if audioW != nil {
			_ = audioW.Close()
		}
		return nil, fmt.Errorf("libretro: create video pipe (%s): %w", label, err)
	}
	s.videoStdin = stdin

	if audioR != nil {
		cmd.ExtraFiles = []*os.File{audioR}
	}

	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		if audioR != nil {
			_ = audioR.Close()
		}
		if audioW != nil {
			_ = audioW.Close()
		}
		return nil, fmt.Errorf("libretro: start ffmpeg (%s): %w", label, err)
	}

	if audioR != nil {
		_ = audioR.Close()
		s.audioPipe = newAsyncPipeWriter(audioW)
	}

	return s, nil
}

func (s *ffmpegStream) WriteFrame(rgba, pcmS16LE []byte) error {
	if s.audioPipe != nil && len(pcmS16LE) > 0 {
		if err := s.audioPipe.Write(pcmS16LE); err != nil {
			return fmt.Errorf("libretro: write audio (%s): %w", s.label, err)
		}
	}
	if _, err := s.videoStdin.Write(rgba); err != nil {
		return fmt.Errorf("libretro: write video (%s): %w", s.label, err)
	}
	return nil
}

func (s *ffmpegStream) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true

	var errs []error
	if err := s.videoStdin.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		errs = append(errs, err)
	}
	if s.audioPipe != nil {
		if err := s.audioPipe.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if err := s.cmd.Wait(); err != nil {
		msg := strings.TrimSpace(s.stderr.String())
		if msg != "" {
			errs = append(errs, fmt.Errorf("ffmpeg (%s) failed: %w: %s", s.label, err, msg))
		} else {
			errs = append(errs, fmt.Errorf("ffmpeg (%s) failed: %w", s.label, err))
		}
	}
	return errors.Join(errs...)
}

type videoRecorder struct {
	videoPath  string
	slowmoPath string
	scale      int
	fps        float64
	sampleRate int

	started       bool
	outW          int
	outH          int
	framesWritten int

	videoStream  *ffmpegStream
	slowmoStream *ffmpegStream

	scaledBuf  []byte
	pcmBuf     []byte
	silenceBuf []byte
}

func newVideoRecorder(videoPath, slowmoPath string, scale int, fps, sampleRate float64) *videoRecorder {
	if fps <= 0 {
		fps = 60.0
	}
	sr := int(math.Round(sampleRate))
	if sr <= 0 {
		sr = 44100
	}
	return &videoRecorder{
		videoPath:  videoPath,
		slowmoPath: slowmoPath,
		scale:      scale,
		fps:        fps,
		sampleRate: sr,
	}
}

func (r *videoRecorder) ensureStarted(srcW, srcH int) error {
	if r.started {
		return nil
	}
	r.outW = evenDim(srcW * r.scale)
	r.outH = evenDim(srcH * r.scale)
	r.scaledBuf = make([]byte, r.outW*r.outH*4)

	silentStereoFrames := int(math.Round(float64(r.sampleRate) / r.fps))
	if silentStereoFrames < 1 {
		silentStereoFrames = 1
	}
	r.silenceBuf = make([]byte, silentStereoFrames*4)

	if r.videoPath != "" {
		s, err := startFFmpegStream("video", r.videoPath, r.outW, r.outH, r.fps, true, r.sampleRate)
		if err != nil {
			return err
		}
		r.videoStream = s
	}
	if r.slowmoPath != "" {
		s, err := startFFmpegStream("slowmo", r.slowmoPath, r.outW, r.outH, SlowmoFPS, false, 0)
		if err != nil {
			if r.videoStream != nil {
				_ = r.videoStream.Close()
				r.videoStream = nil
			}
			return err
		}
		r.slowmoStream = s
	}

	r.started = true
	return nil
}

func (r *videoRecorder) WriteFrame(srcRGBA []byte, srcW, srcH int, pcmSamples []int16) error {
	if srcW <= 0 || srcH <= 0 || len(srcRGBA) < srcW*srcH*4 {
		return nil
	}
	if err := r.ensureStarted(srcW, srcH); err != nil {
		return err
	}

	scaleRGBA(r.scaledBuf, r.outW, r.outH, srcRGBA, srcW, srcH)

	if r.videoStream != nil {
		var audioBytes []byte
		if len(pcmSamples) > 0 {
			r.pcmBuf = encodeS16LE(r.pcmBuf, pcmSamples)
			audioBytes = r.pcmBuf
		} else {
			audioBytes = r.silenceBuf
		}
		if err := r.videoStream.WriteFrame(r.scaledBuf, audioBytes); err != nil {
			return err
		}
	}

	if r.slowmoStream != nil {
		if err := r.slowmoStream.WriteFrame(r.scaledBuf, nil); err != nil {
			return err
		}
	}

	r.framesWritten++
	return nil
}

func (r *videoRecorder) closeStreams() error {
	var errs []error
	if r.videoStream != nil {
		if err := r.videoStream.Close(); err != nil {
			errs = append(errs, err)
		}
		r.videoStream = nil
	}
	if r.slowmoStream != nil {
		if err := r.slowmoStream.Close(); err != nil {
			errs = append(errs, err)
		}
		r.slowmoStream = nil
	}
	return errors.Join(errs...)
}

func (r *videoRecorder) Close() error {
	if err := r.closeStreams(); err != nil {
		return err
	}
	if r.framesWritten == 0 {
		return errors.New("libretro: no video frames were recorded in the requested range")
	}
	return nil
}
