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
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestScaleRGBANearestNeighbor(t *testing.T) {
	// 2x2 source with distinct pixels.
	src := []byte{
		255, 0, 0, 255, 0, 255, 0, 255,
		0, 0, 255, 255, 255, 255, 0, 255,
	}

	// 1x identity copy.
	dst1 := make([]byte, 2*2*4)
	scaleRGBA(dst1, 2, 2, src, 2, 2)
	for i := range src {
		if dst1[i] != src[i] {
			t.Fatalf("1x copy mismatch at byte %d: got %d, want %d", i, dst1[i], src[i])
		}
	}

	// 2x exact integer nearest-neighbor scaling (4x4, zero padding).
	dst2 := make([]byte, 4*4*4)
	scaleRGBA(dst2, 4, 4, src, 2, 2)
	checkPixel := func(buf []byte, w, x, y int, r, g, b uint8) {
		t.Helper()
		off := (y*w + x) * 4
		if buf[off] != r || buf[off+1] != g || buf[off+2] != b || buf[off+3] != 255 {
			t.Fatalf("pixel (%d,%d) = (%d,%d,%d,%d), want (%d,%d,%d,255)",
				x, y, buf[off], buf[off+1], buf[off+2], buf[off+3], r, g, b)
		}
	}
	checkPixel(dst2, 4, 0, 0, 255, 0, 0)
	checkPixel(dst2, 4, 1, 1, 255, 0, 0)
	checkPixel(dst2, 4, 2, 0, 0, 255, 0)
	checkPixel(dst2, 4, 3, 1, 0, 255, 0)
	checkPixel(dst2, 4, 0, 2, 0, 0, 255)
	checkPixel(dst2, 4, 3, 3, 255, 255, 0)

	// Mid-run H32 (256x224) resampled edge-to-edge into H40 2x canvas (640x448).
	h32 := make([]byte, 256*224*4)
	for y := 0; y < 224; y++ {
		for x := 0; x < 256; x++ {
			off := (y*256 + x) * 4
			if x < 128 {
				h32[off], h32[off+1], h32[off+2], h32[off+3] = 10, 20, 30, 255
			} else {
				h32[off], h32[off+1], h32[off+2], h32[off+3] = 40, 50, 60, 255
			}
		}
	}
	canvas := make([]byte, 640*448*4)
	scaleRGBA(canvas, 640, 448, h32, 256, 224)
	// Edge pixels must be filled with zero padding (no black border).
	checkPixel(canvas, 640, 0, 0, 10, 20, 30)
	checkPixel(canvas, 640, 319, 223, 10, 20, 30)
	checkPixel(canvas, 640, 320, 224, 40, 50, 60)
	checkPixel(canvas, 640, 639, 447, 40, 50, 60)
}

type ffprobeResult struct {
	Streams []struct {
		CodecType  string `json:"codec_type"`
		CodecName  string `json:"codec_name"`
		PixFmt     string `json:"pix_fmt"`
		Width      int    `json:"width"`
		Height     int    `json:"height"`
		RFrameRate string `json:"r_frame_rate"`
		NBFrames   string `json:"nb_frames"`
		Channels   int    `json:"channels"`
		SampleRate string `json:"sample_rate"`
	} `json:"streams"`
}

func probeMP4(t *testing.T, path string) ffprobeResult {
	t.Helper()
	out, err := exec.Command("ffprobe",
		"-v", "error",
		"-show_streams",
		"-of", "json",
		path,
	).CombinedOutput()
	if err != nil {
		t.Fatalf("ffprobe %q failed: %v\n%s", path, err, string(out))
	}
	var res ffprobeResult
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("unmarshal ffprobe JSON: %v\n%s", err, string(out))
	}
	return res
}

func TestVideoRecorderMidRunResolutionSwitch(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}

	dir := t.TempDir()
	videoPath := filepath.Join(dir, "h40_h32_switch.mp4")
	slowmoPath := filepath.Join(dir, "h40_h32_switch_slowmo.mp4")

	rec := newVideoRecorder(videoPath, slowmoPath, 2, 60.0, 44100.0)

	makeFrame := func(w, h int, r, g, b byte) []byte {
		buf := make([]byte, w*h*4)
		for i := 0; i < len(buf); i += 4 {
			buf[i] = r
			buf[i+1] = g
			buf[i+2] = b
			buf[i+3] = 255
		}
		return buf
	}

	// 735 stereo frames = 1470 int16 samples per 60 Hz frame at 44100 Hz.
	pcm := make([]int16, 735*2)
	for i := 0; i < 735; i++ {
		s := int16(8000 * math.Sin(2*math.Pi*440*float64(i)/44100))
		pcm[i*2] = s
		pcm[i*2+1] = s
	}

	// 20 frames H40 (320x224) -> 20 frames H32 (256x224) -> 20 frames H40 (320x224).
	h40A := makeFrame(320, 224, 36, 109, 219)
	h32 := makeFrame(256, 224, 219, 109, 36)
	h40B := makeFrame(320, 224, 73, 219, 73)

	for i := 0; i < 60; i++ {
		var err error
		switch {
		case i < 20:
			err = rec.WriteFrame(h40A, 320, 224, pcm)
		case i < 40:
			err = rec.WriteFrame(h32, 256, 224, pcm)
		default:
			err = rec.WriteFrame(h40B, 320, 224, pcm)
		}
		if err != nil {
			t.Fatalf("WriteFrame(%d) failed: %v", i, err)
		}
	}
	if err := rec.Close(); err != nil {
		t.Fatalf("recorder.Close() failed: %v", err)
	}

	vProbe := probeMP4(t, videoPath)
	if len(vProbe.Streams) != 2 {
		t.Fatalf("video MP4 streams = %d, want 2 (video + audio)", len(vProbe.Streams))
	}
	vs, as := vProbe.Streams[0], vProbe.Streams[1]
	if vs.CodecType != "video" || vs.CodecName != "h264" || vs.PixFmt != "yuv420p" || vs.Width != 640 || vs.Height != 448 || vs.NBFrames != "60" {
		t.Fatalf("unexpected 60 FPS video stream: %+v", vs)
	}
	if as.CodecType != "audio" || as.CodecName != "aac" || as.Channels != 2 || as.SampleRate != "44100" {
		t.Fatalf("unexpected 60 FPS audio stream: %+v", as)
	}

	sProbe := probeMP4(t, slowmoPath)
	if len(sProbe.Streams) != 1 {
		t.Fatalf("slowmo MP4 streams = %d, want 1 (video only)", len(sProbe.Streams))
	}
	ss := sProbe.Streams[0]
	if ss.CodecType != "video" || ss.CodecName != "h264" || ss.PixFmt != "yuv420p" || ss.Width != 640 || ss.Height != 448 || ss.NBFrames != "60" || ss.RFrameRate != "24/1" {
		t.Fatalf("unexpected 24 FPS slowmo stream: %+v", ss)
	}
}

func TestAsyncPipeWriter(t *testing.T) {
	t.Run("streams chunks in order and rejects writes after close", func(t *testing.T) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("os.Pipe: %v", err)
		}
		defer func() { _ = r.Close() }()

		aw := newAsyncPipeWriter(w)
		want := []byte("hello-audio-stream-123456")
		if err := aw.Write(want[:6]); err != nil {
			t.Fatalf("Write 1: %v", err)
		}
		if err := aw.Write(want[6:]); err != nil {
			t.Fatalf("Write 2: %v", err)
		}
		if err := aw.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if err := aw.Write([]byte("after")); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatalf("Write after Close = %v, want io.ErrClosedPipe", err)
		}
		got, err := io.ReadAll(r)
		if err != nil {
			t.Fatalf("ReadAll: %v", err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("read %q, want %q", got, want)
		}
	})

	t.Run("propagates broken pipe error", func(t *testing.T) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("os.Pipe: %v", err)
		}
		_ = r.Close()

		aw := newAsyncPipeWriter(w)
		var writeErr error
		payload := bytes.Repeat([]byte{0x5a}, 1024)
		for i := 0; i < asyncPipeQueueDepth+16; i++ {
			if err := aw.Write(payload); err != nil {
				writeErr = err
				break
			}
		}
		closeErr := aw.Close()
		if writeErr == nil && closeErr == nil {
			t.Fatal("expected broken pipe error from Write or Close, got nil")
		}
	})
}

func TestVideoRecorderSurfacesFFmpegStderrOnEarlyExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell stub test requires POSIX /bin/sh")
	}
	dir := t.TempDir()
	fakeFFmpeg := filepath.Join(dir, "ffmpeg")
	script := "#!/bin/sh\necho 'simulated encoder failure' >&2\nexit 1\n"
	if err := os.WriteFile(fakeFFmpeg, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake ffmpeg: %v", err)
	}
	t.Setenv("PATH", dir)

	rec := newVideoRecorder(filepath.Join(dir, "out.mp4"), "", 1, 60.0, 44100.0)
	frame := make([]byte, 320*224*4)
	pcm := make([]int16, 735*2)

	var combinedErr error
	for i := 0; i < 120; i++ {
		if err := rec.WriteFrame(frame, 320, 224, pcm); err != nil {
			combinedErr = errors.Join(err, rec.closeStreams())
			break
		}
	}
	if combinedErr == nil {
		combinedErr = rec.Close()
	}
	if combinedErr == nil {
		t.Fatal("expected error from failing ffmpeg, got nil")
	}
	msg := combinedErr.Error()
	if !strings.Contains(msg, "simulated encoder failure") {
		t.Fatalf("error %q did not surface ffmpeg stderr", msg)
	}
	if strings.Contains(msg, "write video video") {
		t.Fatalf("error %q contains duplicated 'write video video' stutter", msg)
	}
}
