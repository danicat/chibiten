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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten/audio/csb"
)

func TestBakeAudioDryRunAndOutput(t *testing.T) {
	audioDir := filepath.Join("..", "..", "audio")
	outFile := filepath.Join(t.TempDir(), "soundbank.go")

	if err := run(audioDir, outFile, true, false); err != nil {
		t.Fatalf("bakeaudio dry-run failed: %v", err)
	}
	if _, err := os.Stat(outFile); !os.IsNotExist(err) {
		t.Fatalf("dry-run should not write %s", outFile)
	}

	if err := run(audioDir, outFile, false, false); err != nil {
		t.Fatalf("bakeaudio write failed: %v", err)
	}
	got, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("read generated soundbank: %v", err)
	}
	text := string(got)
	if !strings.Contains(text, "// Code generated from examples/chibitenshi/audio/*.cmml; DO NOT EDIT.") {
		t.Errorf("missing standard Code generated header")
	}
	if !strings.Contains(text, "const chibitenshiSoundBank =") {
		t.Errorf("missing chibitenshiSoundBank constant")
	}
}

func TestVerifyParityDetectsPatchDrift(t *testing.T) {
	ref := &csb.Bank{
		FMPatches: []csb.FMPatch{{Name: "Lead", FBAlg: 0x34}},
	}
	cur := &csb.Bank{
		FMPatches: []csb.FMPatch{{Name: "Lead", FBAlg: 0x35}},
	}
	if err := verifyParity("a.cmml", ref, "b.cmml", cur); err == nil {
		t.Fatalf("expected verifyParity to fail on FM patch FBAlg drift")
	}
}
