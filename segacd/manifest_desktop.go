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
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/disc"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
	"github.com/danicat/chibiten/internal/manifest"
	"github.com/danicat/chibiten/target"
)

func applyManifestMetadata(m *manifest.Manifest) error {
	if err := target.SetDesktopTarget("scd"); err != nil {
		return err
	}
	if m.Title != "" {
		ebitenhost.SetWindowTitle(m.Title)
	}
	return nil
}

// ConfigureManifestFS loads chibiten.toml from fsys (such as an embed.FS on
// desktop or WebAssembly) and configures target, disc.SetFS (from [segacd].data_dir),
// Red Book tracks (from [segacd].audio_tracks), and window title.
// Existing caller-configured disc filesystems or tracks are preserved.
func ConfigureManifestFS(fsys fs.FS) error {
	m, err := manifest.LoadFS(fsys, manifest.FileName)
	if err != nil {
		return fmt.Errorf("segacd: load manifest from fs: %w", err)
	}
	if err := applyManifestMetadata(m); err != nil {
		return err
	}
	if !disc.HasDesktopFS() && m.SegaCD.DataDir != "" {
		sub, err := fs.Sub(fsys, m.SegaCD.DataDir)
		if err != nil {
			return fmt.Errorf("segacd: mount data_dir %q from fs: %w", m.SegaCD.DataDir, err)
		}
		disc.SetFS(sub)
	}
	for i, trackPath := range m.SegaCD.AudioTracks {
		trackNum := uint16(2 + i)
		if trackNum > 99 {
			return fmt.Errorf("segacd: audio_tracks index %d exceeds Red Book limit (track %d > 99)", i, trackNum)
		}
		if audio.HasRegisteredTrack(trackNum) {
			continue
		}
		fi, err := fs.Stat(fsys, trackPath)
		if err != nil {
			return fmt.Errorf("segacd: audio track %d (%q): %w", trackNum, trackPath, err)
		}
		if fi.IsDir() {
			return fmt.Errorf("segacd: audio track %d (%q) is a directory", trackNum, trackPath)
		}
		audio.RegisterTrackFS(trackNum, fsys, trackPath)
	}
	return nil
}

// ConfigureManifestDir explicitly loads chibiten.toml from dir on desktop or
// WebAssembly hosts with a virtual filesystem bridge, configuring target="scd",
// [segacd].data_dir (when no disc FS is set), Red Book [segacd].audio_tracks,
// and the window title. Fails fast if chibiten.toml or any referenced asset is missing.
func ConfigureManifestDir(dir string) error {
	m, err := manifest.Load(dir)
	if err != nil {
		return fmt.Errorf("segacd: load %s: %w", manifest.FileName, err)
	}
	if m == nil {
		return fmt.Errorf("segacd: %s not found in %q", manifest.FileName, dir)
	}
	return applyOSManifest(m)
}

func applyOSManifest(m *manifest.Manifest) error {
	if err := applyManifestMetadata(m); err != nil {
		return err
	}
	if !disc.HasDesktopFS() && m.SegaCD.DataDir != "" {
		fi, err := os.Stat(m.SegaCD.DataDir)
		if err != nil {
			return fmt.Errorf("segacd: data_dir %q: %w", m.SegaCD.DataDir, err)
		}
		if !fi.IsDir() {
			return fmt.Errorf("segacd: data_dir %q is not a directory", m.SegaCD.DataDir)
		}
		disc.SetRootDir(m.SegaCD.DataDir)
	}
	for i, trackPath := range m.SegaCD.AudioTracks {
		trackNum := uint16(2 + i)
		if trackNum > 99 {
			return fmt.Errorf("segacd: audio_tracks index %d exceeds Red Book limit (track %d > 99)", i, trackNum)
		}
		if audio.HasRegisteredTrack(trackNum) {
			continue
		}
		fi, err := os.Stat(trackPath)
		if err != nil {
			return fmt.Errorf("segacd: audio track %d (%q): %w", trackNum, trackPath, err)
		}
		if fi.IsDir() {
			return fmt.Errorf("segacd: audio track %d (%q) is a directory", trackNum, trackPath)
		}
		audio.RegisterTrackFile(trackNum, trackPath)
	}
	return nil
}

// discoverDesktopManifest loads chibiten.toml from dir, or from a unique direct
// child directory when launched from a parent workspace (such as Game Studio
// Playtest running pkg ./game from the repository root).
func discoverDesktopManifest(dir string) (*manifest.Manifest, error) {
	m, err := manifest.Load(dir)
	if err != nil || m != nil {
		return m, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, syscall.ENOSYS) || errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var candidateDirs []string
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		child := filepath.Join(dir, entry.Name())
		if fi, statErr := os.Stat(filepath.Join(child, manifest.FileName)); statErr == nil && !fi.IsDir() {
			candidateDirs = append(candidateDirs, child)
		}
	}
	// Only auto-select a child manifest when unambiguous (exactly one child directory).
	if len(candidateDirs) != 1 {
		return nil, nil
	}
	return manifest.Load(candidateDirs[0])
}

// configureDesktopFromManifest loads chibiten.toml from dir (default ".") or a
// unique direct child project directory when present on desktop or WebAssembly
// hosts with a virtual filesystem bridge (such as Game Studio Playtest) so
// go run, chibiten run, and Playtest match Mega CD builds for target, data_dir,
// Red Book audio_tracks, and window title.
func configureDesktopFromManifest(dir string) error {
	if err := target.SetDesktopTarget("scd"); err != nil {
		return err
	}
	m, err := discoverDesktopManifest(dir)
	if err != nil {
		// Standalone browser WebAssembly without an fs bridge returns ENOSYS.
		if errors.Is(err, syscall.ENOSYS) {
			return nil
		}
		return fmt.Errorf("segacd: load %s: %w", manifest.FileName, err)
	}
	if m == nil {
		return nil
	}
	return applyOSManifest(m)
}
