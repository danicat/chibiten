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

package bake

import (
	"bytes"
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func setupSecurityWorkspace(t *testing.T) (baseDir, outsideDir string, writeManifest func(Manifest) string) {
	t.Helper()
	root := t.TempDir()
	baseDir, outsideDir = filepath.Join(root, "project"), filepath.Join(root, "outside")
	for _, d := range []string{baseDir, outsideDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTestPNG(t, filepath.Join(baseDir, "tile.png"), 8, 8, func(int, int) color.NRGBA {
		return color.NRGBA{R: 224, G: 64, B: 64, A: 255}
	})
	return baseDir, outsideDir, func(m Manifest) string {
		t.Helper()
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(baseDir, "manifest.json")
		if err := os.WriteFile(p, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
}

func TestBakeFileManifestOutputConfinement(t *testing.T) {
	baseDir, outsideDir, writeManifest := setupSecurityWorkspace(t)
	victim := filepath.Join(outsideDir, "victim.go")
	if err := os.WriteFile(victim, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	symlinksOK := true
	for _, spec := range []struct {
		link, target string
	}{
		{"abs_link", outsideDir},
		{"rel_link", "../outside"},
		{"victim_link.go", victim},
	} {
		if err := os.Symlink(spec.target, filepath.Join(baseDir, spec.link)); err != nil {
			if runtime.GOOS == "windows" {
				t.Logf("skipping symlink escape vectors on windows: symlink %s: %v", spec.link, err)
				symlinksOK = false
				break
			}
			t.Fatalf("symlink %s: %v", spec.link, err)
		}
	}

	tiles := []ImageSpec{{Name: "t", Path: "tile.png"}}
	vectors := []string{
		".", "../outside/escaped.go", "sub/../../outside/escaped.go",
		filepath.Join(outsideDir, "escaped.go"), "assets\x00gen.go",
	}
	if symlinksOK {
		vectors = append(vectors, "abs_link/escaped.go", "rel_link/newdir/escaped.go", "victim_link.go")
	}
	for _, p := range vectors {
		if _, err := BakeFile(writeManifest(Manifest{Package: "assets", OutputGo: p, Tilesets: tiles}), Options{}); err == nil {
			t.Fatalf("BakeFile accepted escaping output_go %q", p)
		}
		mp := writeManifest(Manifest{Package: "assets", OutputGo: "should_not_exist.go", MCDIndexOut: p, Tilesets: tiles})
		if _, err := BakeFile(mp, Options{}); err == nil {
			t.Fatalf("BakeFile accepted escaping mcd_index_out %q", p)
		}
		if _, err := os.Stat(filepath.Join(baseDir, "should_not_exist.go")); err == nil {
			t.Fatalf("BakeFile wrote output_go despite invalid mcd_index_out %q", p)
		}
	}
	if _, err := os.Stat(filepath.Join(outsideDir, "escaped.go")); err == nil {
		t.Fatal("escaped.go written outside baseDir")
	}
	if got, err := os.ReadFile(victim); err != nil || string(got) != "original" {
		t.Fatalf("outside victim modified: %q, err=%v", got, err)
	}
}

func TestBakeFileCLIOverrideAndAtomicOverwrite(t *testing.T) {
	_, outsideDir, writeManifest := setupSecurityWorkspace(t)
	tiles := []ImageSpec{{Name: "t", Path: "tile.png"}}
	mp := writeManifest(Manifest{
		Package: "assets_long_pkg", OutputGo: "../outside/ignored.go", MCDIndexOut: "../outside/ignored.json", Tilesets: tiles,
	})
	absOut := filepath.Join(outsideDir, "cli", "assets_gen.go")
	res, err := BakeFile(mp, Options{OutputGo: absOut, MCDIndexOut: "../outside/cli/mcd_index.json"})
	if err != nil {
		t.Fatalf("CLI override failed: %v", err)
	}
	if got, err := os.ReadFile(absOut); err != nil || !bytes.Equal(got, res.GoSource) {
		t.Fatalf("CLI output_go mismatch: err=%v", err)
	}
	if got, err := os.ReadFile(res.MCDIndexOutPath); err != nil || !bytes.Equal(got, res.MCDIndexJSON) {
		t.Fatalf("CLI mcd_index_out mismatch: err=%v", err)
	}

	mp = writeManifest(Manifest{Package: "assets_long_pkg", OutputGo: "gen/assets_gen.go", Tilesets: tiles})
	if _, err := BakeFile(mp, Options{}); err != nil {
		t.Fatalf("initial BakeFile failed: %v", err)
	}
	res2, err := BakeFile(mp, Options{PackageName: "pkg"})
	if err != nil {
		t.Fatalf("overwrite BakeFile failed: %v", err)
	}
	if got, err := os.ReadFile(res2.OutputGoPath); err != nil || !bytes.Equal(got, res2.GoSource) {
		t.Fatalf("overwritten content mismatch: err=%v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(res2.OutputGoPath))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".chibiten-bake-") || strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("leftover temp file %q", e.Name())
		}
	}
}
