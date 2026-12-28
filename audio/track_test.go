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

//go:build !chibiten_md && !chibiten_scd_sub

package audio_test

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/internal/compiler"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

func TestDesktopTrackLifecycleAndValidation(t *testing.T) {
	audio.ResetTracks()
	t.Cleanup(audio.ResetTracks)

	if audio.CurrentTrack() != 0 || audio.IsTrackPlaying() || audio.GetTrackState() != audio.TrackStopped {
		t.Fatalf("unexpected initial track state")
	}

	// Track 0, 1 (data track), and 100 are invalid unless explicitly registered.
	for _, bad := range []uint16{0, 1, 100} {
		if err := audio.PlayTrack(bad, false); !errors.Is(err, audio.ErrInvalidTrack) {
			t.Fatalf("PlayTrack(%d) got %v, want ErrInvalidTrack", bad, err)
		}
	}

	// Play track 2 with looping.
	if err := audio.PlayTrack(2, true); err != nil {
		t.Fatalf("PlayTrack(2, true) error: %v", err)
	}
	if audio.CurrentTrack() != 2 || !audio.IsTrackPlaying() || !audio.IsTrackLooping() {
		t.Fatalf("expected track 2 playing+looping")
	}

	// Pause -> Resume -> Stop.
	if err := audio.PauseTrack(); err != nil {
		t.Fatalf("PauseTrack error: %v", err)
	}
	if audio.IsTrackPlaying() || audio.GetTrackState() != audio.TrackPaused || audio.CurrentTrack() != 2 {
		t.Fatalf("expected track 2 paused")
	}

	if err := audio.ResumeTrack(); err != nil {
		t.Fatalf("ResumeTrack error: %v", err)
	}
	if !audio.IsTrackPlaying() || audio.GetTrackState() != audio.TrackPlaying {
		t.Fatalf("expected track 2 resumed")
	}

	if err := audio.StopTrack(); err != nil {
		t.Fatalf("StopTrack error: %v", err)
	}
	if audio.CurrentTrack() != 0 || audio.IsTrackPlaying() || audio.GetTrackState() != audio.TrackStopped {
		t.Fatalf("expected track stopped")
	}
}

func TestDesktopRegisterTrackFile(t *testing.T) {
	audio.ResetTracks()
	t.Cleanup(audio.ResetTracks)

	audio.RegisterTrackFile(3, "assets/bgm_stage1.wav")
	path, ok := audio.RegisteredTrackFile(3)
	if !ok || path != "assets/bgm_stage1.wav" {
		t.Fatalf("RegisteredTrackFile(3) = (%q, %v)", path, ok)
	}
	if err := audio.PlayTrack(3, false); err != nil {
		t.Fatalf("PlayTrack(3, false) error: %v", err)
	}
	if audio.CurrentTrack() != 3 || audio.IsTrackLooping() {
		t.Fatalf("expected track 3 playing non-looping")
	}

	// Clearing registration removes entry.
	audio.RegisterTrackFile(3, "")
	if _, ok := audio.RegisteredTrackFile(3); ok {
		t.Fatalf("expected track 3 registration cleared")
	}
}

func makeConstantStereoWAV(sampleRate, frames int, val int16) []byte {
	dataBytes := uint32(frames * 4)
	buf := make([]byte, 44+dataBytes)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], 36+dataBytes)
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], 2)
	binary.LittleEndian.PutUint32(buf[24:28], uint32(sampleRate))
	binary.LittleEndian.PutUint32(buf[28:32], uint32(sampleRate*4))
	binary.LittleEndian.PutUint16(buf[32:34], 4)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], dataBytes)
	for i := 0; i < frames; i++ {
		off := 44 + i*4
		binary.LittleEndian.PutUint16(buf[off:off+2], uint16(val))
		binary.LittleEndian.PutUint16(buf[off+2:off+4], uint16(val))
	}
	return buf
}

func TestDesktopTrackFadeAndSingleLaserPolicy(t *testing.T) {
	t.Setenv("CHIBITEN_UNRESTRICTED", "")
	ebitenhost.ResetUnrestrictedDesktop()
	t.Cleanup(ebitenhost.ResetUnrestrictedDesktop)
	audio.ResetTracks()
	t.Cleanup(audio.ResetTracks)

	psg := ebitenhost.NewPSGSynth(44100)
	ym := ebitenhost.NewYM2612Synth(44100)
	mixer := ebitenhost.NewAudioMixer(psg, ym)
	ebitenhost.SetActiveAudioMixer(mixer)
	t.Cleanup(func() { ebitenhost.SetActiveAudioMixer(nil) })

	audio.RegisterTrackWAV(4, makeConstantStereoWAV(44100, 1024, 16000))
	if err := audio.PlayTrack(4, true); err != nil {
		t.Fatalf("PlayTrack(4, true): %v", err)
	}
	if !mixer.CDDA().IsPlaying() {
		t.Fatalf("expected active AudioMixer CDDAPlayer to be playing")
	}

	// FadeTrack updates mixer volume immediately when rate == 0.
	if err := audio.FadeTrack(0x0200, 0); err != nil {
		t.Fatalf("FadeTrack(0x0200, 0): %v", err)
	}
	if got := mixer.CDDA().Volume(); got != 0.5 {
		t.Fatalf("CDDA volume = %f, want 0.5", got)
	}

	// Pause/Resume propagates to AudioMixer CDDAPlayer.
	if err := audio.PauseTrack(); err != nil {
		t.Fatalf("PauseTrack: %v", err)
	}
	if !mixer.CDDA().IsPaused() {
		t.Fatalf("expected mixer CDDAPlayer paused")
	}
	if err := audio.ResumeTrack(); err != nil {
		t.Fatalf("ResumeTrack: %v", err)
	}
	if !mixer.CDDA().IsPlaying() {
		t.Fatalf("expected mixer CDDAPlayer resumed")
	}

	// Default honest single-laser policy: NotifyDiscAccess stops active CD-DA track.
	audio.NotifyDiscAccess()
	if audio.GetTrackState() != audio.TrackStopped || audio.CurrentTrack() != 0 || mixer.CDDA().IsPlaying() {
		t.Fatalf("expected NotifyDiscAccess to stop CD-DA playback by default")
	}

	// CHIBITEN_UNRESTRICTED=1 bypasses single-laser CD-DA stop.
	t.Setenv("CHIBITEN_UNRESTRICTED", "1")
	ebitenhost.ResetUnrestrictedDesktop()
	if err := audio.PlayTrack(4, true); err != nil {
		t.Fatalf("PlayTrack(4, true) unrestricted: %v", err)
	}
	audio.NotifyDiscAccess()
	if !audio.IsTrackPlaying() || audio.CurrentTrack() != 4 || !mixer.CDDA().IsPlaying() {
		t.Fatalf("expected CHIBITEN_UNRESTRICTED=1 to bypass single-laser CD-DA stop")
	}
}

func TestDesktopTrackEdgeCasesAndFadeClamp(t *testing.T) {
	audio.ResetTracks()
	t.Cleanup(audio.ResetTracks)

	psg := ebitenhost.NewPSGSynth(44100)
	ym := ebitenhost.NewYM2612Synth(44100)
	mixer := ebitenhost.NewAudioMixer(psg, ym)
	ebitenhost.SetActiveAudioMixer(mixer)
	t.Cleanup(func() { ebitenhost.SetActiveAudioMixer(nil) })

	// Pause and Resume when stopped must be clean no-ops.
	if err := audio.PauseTrack(); err != nil || audio.GetTrackState() != audio.TrackStopped {
		t.Fatalf("PauseTrack while stopped: err=%v state=%d", err, audio.GetTrackState())
	}
	if err := audio.ResumeTrack(); err != nil || audio.GetTrackState() != audio.TrackStopped {
		t.Fatalf("ResumeTrack while stopped: err=%v state=%d", err, audio.GetTrackState())
	}

	audio.RegisterTrackWAV(5, makeConstantStereoWAV(44100, 1024, 12000))
	if err := audio.PlayTrack(5, false); err != nil {
		t.Fatalf("PlayTrack(5, false): %v", err)
	}
	// Fade level above 0x0400 clamps cleanly to 0x0400 (1.0).
	if err := audio.FadeTrack(0xFFFF, 0); err != nil {
		t.Fatalf("FadeTrack(0xFFFF, 0): %v", err)
	}
	if got := mixer.CDDA().Volume(); got != 1.0 {
		t.Fatalf("clamped CDDA volume = %f, want 1.0", got)
	}
	if err := audio.FadeTrack(0, 0); err != nil {
		t.Fatalf("FadeTrack(0, 0): %v", err)
	}
	if got := mixer.CDDA().Volume(); got != 0.0 {
		t.Fatalf("muted CDDA volume = %f, want 0.0", got)
	}
	if err := audio.StopTrack(); err != nil {
		t.Fatalf("StopTrack: %v", err)
	}
}

func TestDesktopTrackPlayFailureResetsStateAndWrapsError(t *testing.T) {
	audio.ResetTracks()
	t.Cleanup(audio.ResetTracks)

	psg := ebitenhost.NewPSGSynth(44100)
	ym := ebitenhost.NewYM2612Synth(44100)
	mixer := ebitenhost.NewAudioMixer(psg, ym)
	ebitenhost.SetActiveAudioMixer(mixer)
	t.Cleanup(func() { ebitenhost.SetActiveAudioMixer(nil) })

	// Start a valid looping track first.
	audio.RegisterTrackWAV(4, makeConstantStereoWAV(44100, 1024, 12000))
	if err := audio.PlayTrack(4, true); err != nil {
		t.Fatalf("PlayTrack(4, true): %v", err)
	}

	// Playing an invalid WAV stops the old player, resets state, and wraps ErrTrackFailed.
	audio.RegisterTrackWAV(5, []byte("NOT_A_VALID_WAV"))
	err := audio.PlayTrack(5, false)
	if !errors.Is(err, audio.ErrTrackFailed) {
		t.Fatalf("PlayTrack(5) err = %v, want errors.Is(ErrTrackFailed)", err)
	}
	if err.Error() == audio.ErrTrackFailed.Error() {
		t.Fatalf("expected PlayTrack(5) error to wrap underlying decode cause, got bare %q", err.Error())
	}
	if audio.CurrentTrack() != 0 || audio.IsTrackLooping() || audio.GetTrackState() != audio.TrackStopped {
		t.Fatalf("expected stopped state after failed PlayTrack, got cur=%d loop=%v state=%d",
			audio.CurrentTrack(), audio.IsTrackLooping(), audio.GetTrackState())
	}

	// Playing a missing registered file also resets state and wraps ErrTrackFailed.
	if err := audio.PlayTrack(4, true); err != nil {
		t.Fatalf("PlayTrack(4, true) restart: %v", err)
	}
	audio.RegisterTrackFile(6, filepath.Join(t.TempDir(), "does_not_exist.wav"))
	err = audio.PlayTrack(6, true)
	if !errors.Is(err, audio.ErrTrackFailed) {
		t.Fatalf("PlayTrack(6) err = %v, want errors.Is(ErrTrackFailed)", err)
	}
	if err.Error() == audio.ErrTrackFailed.Error() {
		t.Fatalf("expected PlayTrack(6) error to wrap underlying I/O cause, got bare %q", err.Error())
	}
	if audio.CurrentTrack() != 0 || audio.IsTrackLooping() || audio.GetTrackState() != audio.TrackStopped {
		t.Fatalf("expected stopped state after missing-file PlayTrack, got cur=%d loop=%v state=%d",
			audio.CurrentTrack(), audio.IsTrackLooping(), audio.GetTrackState())
	}
}

func TestSub68KCompileTrackDriver(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(wd)
	modDir := t.TempDir()
	goMod := "module subtrackcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + repoRoot + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := "//go:build chibiten_md && chibiten_scd\n\npackage main\n\nfunc main() {}\n"
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(modDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	subSrc := `//go:build chibiten_scd_sub

package main

import "github.com/danicat/chibiten/audio"

func main() {
	_ = audio.PlayTrack(2, true)
	_ = audio.PauseTrack()
	_ = audio.ResumeTrack()
	_ = audio.FadeTrack(0x0200, 16)
	_ = audio.CurrentTrack()
	_ = audio.IsTrackPlaying()
	_ = audio.IsTrackLooping()
	audio.NotifyDiscAccess()
	_ = audio.StopTrack()
}
`
	if err := os.WriteFile(filepath.Join(subDir, "main.go"), []byte(subSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.Build(compiler.BuildConfig{
		Target:           compiler.TargetSegaCD,
		Dir:              modDir,
		Title:            "SUB TRACK CHECK",
		SegaCDSubPackage: "./sub",
	}, "."); err != nil {
		t.Fatalf("Sub-68K compile audio track driver failed:\n%v", err)
	}
}

func TestDesktopOneShotTrackReconcilesToStoppedWhenFinished(t *testing.T) {
	audio.ResetTracks()
	defer audio.ResetTracks()

	mixer := ebitenhost.NewAudioMixer(nil, nil)
	ebitenhost.SetActiveAudioMixer(mixer)
	defer ebitenhost.SetActiveAudioMixer(nil)

	// Build a minimal 16-bit stereo 44.1 kHz WAV containing 4 frames (16 bytes of PCM).
	wav := make([]byte, 44+16)
	copy(wav[0:4], "RIFF")
	binary.LittleEndian.PutUint32(wav[4:8], uint32(len(wav)-8))
	copy(wav[8:12], "WAVE")
	copy(wav[12:16], "fmt ")
	binary.LittleEndian.PutUint32(wav[16:20], 16)
	binary.LittleEndian.PutUint16(wav[20:22], 1)     // PCM
	binary.LittleEndian.PutUint16(wav[22:24], 2)     // stereo
	binary.LittleEndian.PutUint32(wav[24:28], 44100) // sample rate
	binary.LittleEndian.PutUint32(wav[28:32], 44100*4)
	binary.LittleEndian.PutUint16(wav[32:34], 4)
	binary.LittleEndian.PutUint16(wav[34:36], 16)
	copy(wav[36:40], "data")
	binary.LittleEndian.PutUint32(wav[40:44], 16)

	audio.RegisterTrackWAV(2, wav)
	if err := audio.PlayTrack(2, false); err != nil {
		t.Fatalf("PlayTrack(2, false): %v", err)
	}
	if !audio.IsTrackPlaying() || audio.GetTrackState() != audio.TrackPlaying || audio.CurrentTrack() != 2 {
		t.Fatalf("expected active track 2 playing, got state=%v cur=%d", audio.GetTrackState(), audio.CurrentTrack())
	}

	// Drain the 4-frame one-shot WAV through CDDAPlayer.
	var pcmBuf [32]int16
	mixer.CDDA().RenderPCM16(pcmBuf[:])

	if audio.IsTrackPlaying() || audio.GetTrackState() != audio.TrackStopped || audio.CurrentTrack() != 0 {
		t.Fatalf("expected one-shot track to reconcile to TrackStopped/0 after WAV ends, got state=%v cur=%d",
			audio.GetTrackState(), audio.CurrentTrack())
	}

	// Pausing a finished one-shot track before querying state must reconcile to stopped
	// so a subsequent ResumeTrack cannot falsely report it as playing.
	if err := audio.PlayTrack(2, false); err != nil {
		t.Fatalf("PlayTrack(2, false) replay: %v", err)
	}
	mixer.CDDA().RenderPCM16(pcmBuf[:])
	if err := audio.PauseTrack(); err != nil {
		t.Fatalf("PauseTrack after finish: %v", err)
	}
	if audio.GetTrackState() != audio.TrackStopped || audio.CurrentTrack() != 0 {
		t.Fatalf("PauseTrack on finished one-shot got state=%v cur=%d, want TrackStopped/0",
			audio.GetTrackState(), audio.CurrentTrack())
	}
	if err := audio.ResumeTrack(); err != nil {
		t.Fatalf("ResumeTrack after finished pause: %v", err)
	}
	if audio.IsTrackPlaying() || audio.GetTrackState() != audio.TrackStopped || audio.CurrentTrack() != 0 {
		t.Fatalf("ResumeTrack after finished pause got state=%v cur=%d, want TrackStopped/0",
			audio.GetTrackState(), audio.CurrentTrack())
	}
}
