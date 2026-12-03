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

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten/internal/compiler"
)

func TestInitGeneratesBuildableMegaDriveProject(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))
	projDir := filepath.Join(t.TempDir(), "starship")

	var out, errBuf bytes.Buffer
	code := run([]string{"init", "-dir", projDir, "-chibiten-path", repoRoot, "starship"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("chibiten init failed (code=%d): stderr=%s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "Initialized Chibiten project") {
		t.Fatalf("unexpected init stdout: %s", out.String())
	}

	// Verify the scaffolded project passes Strict Hardware Go check and builds a Mega Drive ROM.
	res, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    projDir,
	}, ".")
	if err != nil {
		t.Fatalf("scaffolded project failed compiler.Build:\n%v", err)
	}
	if len(res.ROM) < 65536 {
		t.Fatalf("unexpected short ROM length %d", len(res.ROM))
	}
}

func TestDoctorCommand(t *testing.T) {
	var out, errBuf bytes.Buffer
	code := run([]string{"doctor"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("chibiten doctor failed (code=%d): stderr=%s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "Go toolchain") {
		t.Fatalf("expected Go toolchain line in doctor output, got:\n%s", out.String())
	}
}
