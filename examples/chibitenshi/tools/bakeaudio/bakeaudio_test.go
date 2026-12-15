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
	"regexp"
	"strings"
	"testing"

	"github.com/danicat/chibiten/audio/csb"
	"github.com/danicat/chibiten/internal/cmml"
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

func TestGlowUpAudioContract(t *testing.T) {
	audioDir := filepath.Join("..", "..", "audio")

	t.Run("GameplayAndBossDurations60To90s", func(t *testing.T) {
		tracks := []string{
			"stage_sky_dash.cmml",
			"stage2_windmills.cmml",
			"stage3_harbor.cmml",
			"stage4_caverns.cmml",
			"stage5_clocktower.cmml",
			"boss_battle.cmml",
			"final_boss_nemu.cmml",
		}
		for _, file := range tracks {
			p := filepath.Join(audioDir, file)
			res, err := cmml.CompileFile(p)
			if err != nil {
				t.Errorf("%s: compile failed: %v", file, err)
				continue
			}
			if res.DurationSec < 60.0 || res.DurationSec > 90.0 {
				t.Errorf("%s: duration %.2fs out of [60.0s, 90.0s] (%d bars @ %d BPM)",
					file, res.DurationSec, res.TotalBars, res.Bank.Songs[0].BPM)
			}
		}
	})

	t.Run("ZeroFFOrFFFInArrangeBlocks", func(t *testing.T) {
		reFF := regexp.MustCompile(`@fff?\b`)
		for _, spec := range masterSongTable {
			p := filepath.Join(audioDir, spec.file)
			raw, err := os.ReadFile(p)
			if err != nil {
				t.Errorf("%s: read failed: %v", spec.file, err)
				continue
			}
			arrangeIdx := strings.Index(string(raw), "arrange")
			if arrangeIdx < 0 {
				t.Errorf("%s: missing arrange block", spec.file)
				continue
			}
			arrangeBody := string(raw)[arrangeIdx:]
			for lineNo, line := range strings.Split(arrangeBody, "\n") {
				code := line
				if cIdx := strings.Index(code, "//"); cIdx >= 0 {
					code = code[:cIdx]
				}
				if match := reFF.FindString(code); match != "" {
					t.Errorf("%s: forbidden %s directive inside arrange block (arrange+%d): %s",
						spec.file, match, lineNo, strings.TrimSpace(line))
				}
			}
		}
	})

	t.Run("Stage2DistinctPalette", func(t *testing.T) {
		p := filepath.Join(audioDir, "stage2_windmills.cmml")
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read stage2_windmills.cmml: %v", err)
		}
		forbidden := []string{"slap_bass", "hero_brass", "joy_saw"}
		for lineNo, line := range strings.Split(string(raw), "\n") {
			code := line
			if cIdx := strings.Index(code, "//"); cIdx >= 0 {
				code = code[:cIdx]
			}
			for _, inst := range forbidden {
				re := regexp.MustCompile(`\b` + inst + `\b`)
				if re.MatchString(code) {
					t.Errorf("stage2_windmills.cmml:%d uses forbidden Stage 1 instrument %q: %s",
						lineNo+1, inst, strings.TrimSpace(line))
				}
			}
		}
	})
}
