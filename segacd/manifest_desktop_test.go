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

package segacd

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/target"
)

func minimalRedBookWAVBytes() []byte {
	const numFrames = 64
	dataBytes := numFrames * 4
	buf := make([]byte, 44+dataBytes)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataBytes))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], 2)
	binary.LittleEndian.PutUint32(buf[24:28], 44100)
	binary.LittleEndian.PutUint32(buf[28:32], 44100*4)
	binary.LittleEndian.PutUint16(buf[32:34], 4)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataBytes))
	return buf
}

func TestConfigureManifestFS(t *testing.T) {
	t.Cleanup(func() {
		disc.SetFS(nil)
		audio.ResetTracks()
		target.SetDesktopTarget("md")
	})
	disc.SetFS(nil)
	audio.ResetTracks()

	fsys := fstest.MapFS{
		"chibiten.toml": &fstest.MapFile{Data: []byte(`
title = "EMBEDDED SCD"
target = "segacd"

[segacd]
mode = "dual-cpu"
data_dir = "data"
audio_tracks = ["bgm/t02.wav"]
`)},
		"data/STAGE01.PAK": &fstest.MapFile{Data: []byte("PACKDATA")},
		"bgm/t02.wav":      &fstest.MapFile{Data: minimalRedBookWAVBytes()},
	}

	if err := ConfigureManifestFS(fsys); err != nil {
		t.Fatalf("ConfigureManifestFS failed: %v", err)
	}
	if !disc.HasDesktopFS() {
		t.Fatal("expected disc desktop FS to be configured")
	}
	var dst [16]byte
	n, err := disc.ReadFile("STAGE01.PAK", dst[:])
	if err != nil || string(dst[:n]) != "PACKDATA" {
		t.Fatalf("disc.ReadFile = (%q, %v), want %q", string(dst[:n]), err, "PACKDATA")
	}
	if !audio.HasRegisteredTrack(2) {
		t.Fatal("expected Track 2 to be registered from embed FS")
	}
	if err := audio.PlayTrack(2, true); err != nil {
		t.Fatalf("audio.PlayTrack(2) failed: %v", err)
	}
}

func TestConfigureDesktopFromManifest(t *testing.T) {
	t.Cleanup(func() {
		disc.SetFS(nil)
		audio.ResetTracks()
		target.SetDesktopTarget("md")
	})
	disc.SetFS(nil)
	audio.ResetTracks()

	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	audioDir := filepath.Join(dir, "audio")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(audioDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "HERO.CPK"), []byte("HERO"), 0o644); err != nil {
		t.Fatal(err)
	}
	wavPath := filepath.Join(audioDir, "stage1.wav")
	if err := os.WriteFile(wavPath, minimalRedBookWAVBytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	toml := "title = \"DESKTOP PARITY\"\ntarget = \"segacd\"\n[segacd]\ndata_dir = \"data\"\naudio_tracks = [\"audio/stage1.wav\"]\n"
	if err := os.WriteFile(filepath.Join(dir, "chibiten.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := configureDesktopFromManifest(dir); err != nil {
		t.Fatalf("configureDesktopFromManifest failed: %v", err)
	}
	var dst [16]byte
	n, err := disc.ReadFile("HERO.CPK", dst[:])
	if err != nil || string(dst[:n]) != "HERO" {
		t.Fatalf("disc.ReadFile = (%q, %v), want HERO", string(dst[:n]), err)
	}
	gotPath, ok := audio.RegisteredTrackFile(2)
	if !ok || gotPath != wavPath {
		t.Fatalf("RegisteredTrackFile(2) = (%q, %v), want (%q, true)", gotPath, ok, wavPath)
	}
}

func TestConfigureDesktopFromManifestSubdirParentRelativeTracks(t *testing.T) {
	t.Cleanup(func() {
		disc.SetFS(nil)
		audio.ResetTracks()
		target.SetDesktopTarget("md")
	})
	disc.SetFS(nil)
	audio.ResetTracks()

	repoRoot := t.TempDir()
	gameDir := filepath.Join(repoRoot, "game")
	dataDir := filepath.Join(gameDir, "data")
	audioDir := filepath.Join(repoRoot, "extracted", "cdda")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(audioDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "STAGE01.CPK"), []byte("STG"), 0o644); err != nil {
		t.Fatal(err)
	}
	wavPath := filepath.Join(audioDir, "bgm.wav")
	if err := os.WriteFile(wavPath, minimalRedBookWAVBytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	toml := "title = \"SUBDIR PLAYTEST\"\ntarget = \"segacd\"\n[segacd]\ndata_dir = \"data\"\naudio_tracks = [\"../extracted/cdda/bgm.wav\"]\n"
	if err := os.WriteFile(filepath.Join(gameDir, "chibiten.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := configureDesktopFromManifest(repoRoot); err != nil {
		t.Fatalf("configureDesktopFromManifest(repoRoot) failed: %v", err)
	}
	gotPath, ok := audio.RegisteredTrackFile(2)
	if !ok || gotPath != wavPath {
		t.Fatalf("RegisteredTrackFile(2) = (%q, %v), want (%q, true)", gotPath, ok, wavPath)
	}

	// Explicit ConfigureManifestDir must fail fast if chibiten.toml is missing in dir.
	if err := ConfigureManifestDir(repoRoot); err == nil {
		t.Fatal("expected ConfigureManifestDir(repoRoot) to fail when chibiten.toml is absent")
	}

	// Auto-discovery must refuse ambiguous multiple child manifests.
	otherDir := filepath.Join(repoRoot, "demo_b")
	if err := os.MkdirAll(otherDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(otherDir, "chibiten.toml"), []byte("title = \"B\"\ntarget = \"segacd\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := discoverDesktopManifest(repoRoot)
	if err != nil || m != nil {
		t.Fatalf("expected ambiguous child manifests to return (nil, nil), got (%+v, %v)", m, err)
	}

	// RegisterTrackFile must override any earlier RegisterTrackWAV without shadowing.
	audio.ResetTracks()
	audio.RegisterTrackWAV(2, minimalRedBookWAVBytes())
	audio.RegisterTrackFile(2, wavPath)
	gotPath, ok = audio.RegisteredTrackFile(2)
	if !ok || gotPath != wavPath {
		t.Fatalf("expected RegisterTrackFile override to replace WAV source, got (%q, %v)", gotPath, ok)
	}
}
