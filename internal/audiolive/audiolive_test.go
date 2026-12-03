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

package audiolive

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testSongCMML = `
song "live_test" {
  tempo = 132
  time  = 4/4
  lfo   = 5.5hz
}

inst fm bass {
  preset = ym2612_slap_bass
  op1 { tl = 24 }
}

inst fm lead {
  preset = ym2612_saw_lead
}

inst psg arp {
  preset = psg_arp
  arp    = [0, 7, 12]
}

pattern p_bass = (C2 C2 C3 C2):8*2 |
pattern p_lead = C5:4 Eb5:4 G5:4 Bb5:4 |

arrange {
  section intro (1 bar) {
    fm1 bass: p_bass
  }
  @loop
  section main (1 bar) {
    fm1 bass: p_bass
    fm2 lead: p_lead @pan=L
    psg1 arp: (C5 G4 Bb4 F4):4
  }
}

sfx "slash" {
  prio = 8
  fm lead: C5->C3:120ms @curve=exp @ff
}
`

func TestControllerRendersRealYM2612AndPSGAudioAndHotReloads(t *testing.T) {
	ctrl := NewController(DefaultSampleRate)
	if err := ctrl.LoadString("live.cmml", testSongCMML); err != nil {
		t.Fatalf("LoadString: %v", err)
	}

	// Render 0.5 seconds of stereo audio and verify non-silent real synthesis.
	buf := make([]int16, DefaultSampleRate) // 0.5s stereo
	ctrl.RenderPCM16(buf)
	var peak int
	for _, s := range buf {
		if a := absI16(s); a > peak {
			peak = a
		}
	}
	if peak < 200 {
		t.Fatalf("expected audible YM2612+PSG output, got peak=%d", peak)
	}

	// 1. Patch-only edit must trigger immediate hot-swap!
	patchEdit := strings.Replace(testSongCMML, "tl = 24", "tl = 14", 1)
	ev := ctrl.ReloadString("live.cmml", patchEdit)
	if ev.Kind != ReloadPatchImmediate {
		t.Fatalf("expected ReloadPatchImmediate, got kind=%v msg=%q", ev.Kind, ev.Message)
	}

	// 2. Pattern edit must queue a bar-quantized swap (never hard-cut mid-bar)!
	patEdit := strings.Replace(patchEdit, "C5:4 Eb5:4", "D5:4 F5:4", 1)
	ev = ctrl.ReloadString("live.cmml", patEdit)
	if ev.Kind != ReloadBarQueued {
		t.Fatalf("expected ReloadBarQueued, got kind=%v msg=%q", ev.Kind, ev.Message)
	}
	if !ctrl.Snapshot().Player.PendingSwap {
		t.Fatal("expected PendingSwap=true before next barline")
	}
	// Render 2.5 seconds (> 1 full bar at 132 BPM = 1.82s) so bar swap lands cleanly.
	barBuf := make([]int16, DefaultSampleRate*5)
	ctrl.RenderPCM16(barBuf)
	if ctrl.Snapshot().Player.PendingSwap {
		t.Fatal("expected PendingSwap to clear after crossing barline")
	}

	// 3. Syntax/bar-timing error while editing must keep playing the last valid bank!
	brokenEdit := strings.Replace(patEdit, "D5:4 F5:4 G5:4 Bb5:4 |", "D5:4 F5:4 |", 1)
	ev = ctrl.ReloadString("live.cmml", brokenEdit)
	if ev.Kind != ReloadErrorKeptPrevious {
		t.Fatalf("expected ReloadErrorKeptPrevious, got kind=%v", ev.Kind)
	}
	snap := ctrl.Snapshot()
	if !snap.Player.Playing || snap.LastError == "" {
		t.Fatalf("expected playback to continue with LastError set, snap=%+v", snap)
	}

	// 4. Trigger SFX over live BGM and test section loop / mute / solo controls.
	if name, ok := ctrl.TriggerSFX(0); !ok || name != "slash" {
		t.Fatalf("TriggerSFX(0) = (%q, %v), want (slash, true)", name, ok)
	}
	ctrl.ToggleMute(0)
	ctrl.ToggleSolo(1)
	ctrl.CycleSectionLoop()
	ctrl.AdjustBPM(+10)
	ctrl.RenderPCM16(buf)
}

func TestRenderWAVProducesAlignedAudibleFile(t *testing.T) {
	dir := t.TempDir()
	cmmlPath := filepath.Join(dir, "song.cmml")
	wavPath := filepath.Join(dir, "song.wav")
	sfxWav := filepath.Join(dir, "slash.wav")
	if err := os.WriteFile(cmmlPath, []byte(testSongCMML), 0o644); err != nil {
		t.Fatalf("write cmml: %v", err)
	}

	rep, err := RenderFileToWAV(cmmlPath, wavPath, 1, "")
	if err != nil {
		t.Fatalf("RenderFileToWAV song: %v", err)
	}
	if !rep.NonSilent || rep.Frames < DefaultSampleRate {
		t.Fatalf("unexpected song WAV report: %+v", rep)
	}
	fi, err := os.Stat(wavPath)
	if err != nil {
		t.Fatalf("stat wav: %v", err)
	}
	if (fi.Size()-44)&3 != 0 {
		t.Fatalf("WAV PCM payload not 4-byte aligned: %d", fi.Size()-44)
	}

	sfxRep, err := RenderFileToWAV(cmmlPath, sfxWav, 1, "slash")
	if err != nil {
		t.Fatalf("RenderFileToWAV sfx: %v", err)
	}
	if !sfxRep.NonSilent {
		t.Fatalf("expected audible SFX WAV, got %+v", sfxRep)
	}
}

func TestArrowKeyANSIAndBPMClamping(t *testing.T) {
	// Arrow keys send ESC [ A/B/C/D and MUST NOT leak '[' or 'A'/'B'/'C'/'D' as normal shortcuts!
	raw := []byte("\x1b[A\x1b[B\x1b[C\x1b[D\x1bOA+")
	evs := parseKeyEvents(raw)
	want := []keyKind{keyUp, keyDown, keyRight, keyLeft, keyUp, keyChar}
	if len(evs) != len(want) {
		t.Fatalf("parseKeyEvents len=%d (%+v), want %d", len(evs), evs, len(want))
	}
	for i, w := range want {
		if evs[i].kind != w {
			t.Fatalf("event %d kind=%v, want %v", i, evs[i].kind, w)
		}
	}

	ctrl := NewController(DefaultSampleRate)
	if err := ctrl.LoadString("live.cmml", testSongCMML); err != nil {
		t.Fatalf("LoadString: %v", err)
	}

	// Repeated Down arrow MUST clamp cleanly at 20 BPM (never negative!).
	for i := 0; i < 60; i++ {
		handleKeyEvent(keyEvent{kind: keyDown}, ctrl, "live.cmml", os.Stderr)
	}
	if bpm := ctrl.Snapshot().Player.BPM; bpm != 20 {
		t.Fatalf("expected BPM clamped at floor 20, got %d", bpm)
	}

	// Up arrow increases BPM cleanly and clamps at 320 BPM.
	handleKeyEvent(keyEvent{kind: keyUp}, ctrl, "live.cmml", os.Stderr)
	if bpm := ctrl.Snapshot().Player.BPM; bpm != 25 {
		t.Fatalf("expected Up arrow to raise BPM 20->25, got %d", bpm)
	}
	for i := 0; i < 80; i++ {
		handleKeyEvent(keyEvent{kind: keyUp}, ctrl, "live.cmml", os.Stderr)
	}
	if bpm := ctrl.Snapshot().Player.BPM; bpm != 320 {
		t.Fatalf("expected BPM clamped at ceiling 320, got %d", bpm)
	}

	// '=' resets BPM back to song base (132).
	handleKeyEvent(keyEvent{kind: keyChar, ch: '='}, ctrl, "live.cmml", os.Stderr)
	if bpm := ctrl.Snapshot().Player.BPM; bpm != 132 {
		t.Fatalf("expected '=' to reset BPM to 132, got %d", bpm)
	}

	// Left/Right step sections cleanly without triggering SFX or mute.
	handleKeyEvent(keyEvent{kind: keyRight}, ctrl, "live.cmml", os.Stderr)
	if snap := ctrl.Snapshot(); !snap.Player.PendingSwap {
		t.Fatalf("expected Right arrow to queue section jump, snap=%+v", snap)
	}

	// 'u' unmutes and unsolos all channels.
	ctrl.ToggleMute(0)
	ctrl.ToggleSolo(1)
	handleKeyEvent(keyEvent{kind: keyChar, ch: 'u'}, ctrl, "live.cmml", os.Stderr)
	if st := ctrl.Snapshot().Player; st.MutedMask != 0 || st.SoloMask != 0 {
		t.Fatalf("expected 'u' to clear mute/solo, got muted=%x solo=%x", st.MutedMask, st.SoloMask)
	}
}
