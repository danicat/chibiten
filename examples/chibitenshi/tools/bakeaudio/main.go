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

// Command bakeaudio compiles all 12 Chibi Tenshi .cmml scores into a single
// merged multi-song CSB1 Z80 sound bank and emits examples/chibitenshi/soundbank.go.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/audio/csb"
	"github.com/danicat/chibiten/internal/cmml"
)

const (
	expectedSongCount = 12
	expectedSFXCount  = 25
	romTargetBytes    = 36 * 1024 // 36,864 B informational target
	romCeilingBytes   = 128 * 1024 // 131,072 B ROM ceiling (CSB1 uses 32-bit Song/SFX offsets; 64 KB limit is per-song/directory only)
	bytesPerLine      = 32
)

type songSpec struct {
	csbID   int
	goConst string
	file    string
	label   string
}

// masterSongTable matches docs/chibitenshi/AUDIO_CONTRACT.md Section 2 verbatim.
var masterSongTable = []songSpec{
	{0, "songTitle", "title_tenshis_cloud.cmml", "Title"},
	{1, "songStage1", "stage_sky_dash.cmml", "Stage 1"},
	{2, "songStageClear", "victory_reunion.cmml", "Stage Clear"},
	{3, "songCutscene", "story_sanctuary.cmml", "Cutscene"},
	{4, "songStage2", "stage2_windmills.cmml", "Stage 2"},
	{5, "songStage3", "stage3_harbor.cmml", "Stage 3"},
	{6, "songStage4", "stage4_caverns.cmml", "Stage 4"},
	{7, "songStage5", "stage5_clocktower.cmml", "Stage 5"},
	{8, "songBoss", "boss_battle.cmml", "Boss"},
	{9, "songFinalBoss", "final_boss_nemu.cmml", "Final Boss"},
	{10, "songGameOver", "game_over.cmml", "Game Over"},
	{11, "songEnding", "ending_five_chimes.cmml", "Ending"},
}

func main() {
	audioDir := flag.String("audio-dir", "examples/chibitenshi/audio", "directory containing .cmml song files")
	outFile := flag.String("out", "examples/chibitenshi/soundbank.go", "output Go file for ROM-resident sound bank")
	dryRun := flag.Bool("dry-run", false, "validate and print summary without writing output file")
	onlyExisting := flag.Bool("only-existing", false, "compile only the .cmml files currently present on disk (skip 12-song/25-SFX count enforcement)")
	flag.Parse()

	if err := run(*audioDir, *outFile, *dryRun, *onlyExisting); err != nil {
		fmt.Fprintf(os.Stderr, "bakeaudio: %v\n", err)
		os.Exit(1)
	}
}

func run(audioDir, outFile string, dryRun, onlyExisting bool) error {
	specs := make([]songSpec, 0, len(masterSongTable))
	paths := make([]string, 0, len(masterSongTable))
	for _, s := range masterSongTable {
		p := filepath.Join(audioDir, s.file)
		if _, err := os.Stat(p); err != nil {
			if onlyExisting && errors.Is(err, os.ErrNotExist) {
				continue
			}
			return fmt.Errorf("missing song %d (%s): %w", s.csbID, p, err)
		}
		specs = append(specs, s)
		paths = append(paths, p)
	}
	if len(specs) == 0 {
		return fmt.Errorf("no .cmml song files found in %s", audioDir)
	}
	if !onlyExisting && len(specs) != expectedSongCount {
		return fmt.Errorf("got %d songs, want %d", len(specs), expectedSongCount)
	}

	// Step 1: Compile every song individually and assert 100% patch/macro/SFX parity.
	results := make([]*cmml.CompileResult, len(paths))
	for i, p := range paths {
		res, err := cmml.CompileFile(p)
		if err != nil {
			return fmt.Errorf("compile song %d (%s): %w", specs[i].csbID, specs[i].file, err)
		}
		if len(res.Bank.Songs) != 1 {
			return fmt.Errorf("song %d (%s) produced %d songs, want 1", specs[i].csbID, specs[i].file, len(res.Bank.Songs))
		}
		results[i] = res
	}

	base := results[0].Bank
	if !onlyExisting && len(base.SFX) != expectedSFXCount {
		return fmt.Errorf("got %d SFX in %s, want %d", len(base.SFX), specs[0].file, expectedSFXCount)
	}

	for i := 1; i < len(results); i++ {
		if err := verifyParity(specs[0].file, base, specs[i].file, results[i].Bank); err != nil {
			return err
		}
	}

	// Step 2: Merge Songs into one csb.Bank and cross-check against cmml.CompileFiles.
	merged := &csb.Bank{
		Flags:      base.Flags,
		FMPatches:  base.FMPatches,
		PSGPatches: base.PSGPatches,
		Macros:     base.Macros,
		Samples:    base.Samples,
		SFX:        base.SFX,
		Songs:      make([]csb.Song, 0, len(results)),
	}
	for _, r := range results {
		merged.Songs = append(merged.Songs, r.Bank.Songs[0])
	}

	encoded, err := merged.Encode()
	if err != nil {
		return fmt.Errorf("encode merged CSB bank: %w", err)
	}

	multiRes, err := cmml.CompileFiles(paths)
	if err != nil {
		return fmt.Errorf("cross-check cmml.CompileFiles: %w", err)
	}
	if !bytes.Equal(encoded, multiRes.Raw) {
		return fmt.Errorf("merged CSB (%d B) differs from cmml.CompileFiles (%d B)", len(encoded), len(multiRes.Raw))
	}

	// Step 3: Round-trip decode verification.
	decoded, err := csb.Decode(encoded)
	if err != nil {
		return fmt.Errorf("round-trip csb.Decode failed: %w", err)
	}
	if len(decoded.Songs) != len(specs) || len(decoded.SFX) != len(base.SFX) {
		return fmt.Errorf("round-trip count mismatch: songs=%d/%d sfx=%d/%d",
			len(decoded.Songs), len(specs), len(decoded.SFX), len(base.SFX))
	}

	// Step 4: Print detailed summary.
	fmt.Printf("Chibi Tenshi CSB1 Sound Bank Summary\n")
	fmt.Printf("  Songs:       %d\n", len(merged.Songs))
	fmt.Printf("  SFX:         %d\n", len(merged.SFX))
	fmt.Printf("  FM Patches:  %d\n", len(merged.FMPatches))
	fmt.Printf("  PSG Patches: %d\n", len(merged.PSGPatches))
	fmt.Printf("  Macros:      %d\n", len(merged.Macros))
	fmt.Printf("  Samples:     %d\n", len(merged.Samples))
	fmt.Printf("  Per-Song Sizes:\n")
	for i, s := range merged.Songs {
		trackBytes := 30 // 30-byte song header
		for ch := 0; ch < csb.ChannelCount; ch++ {
			trackBytes += len(s.Tracks[ch])
		}
		fmt.Printf("    [%2d] %-14s %-28s %3d BPM | %2d bars | %5.2fs | %5d B\n",
			specs[i].csbID, specs[i].goConst, specs[i].file,
			s.BPM, results[i].TotalBars, results[i].DurationSec, trackBytes)
	}
	targetPct := float64(len(encoded)) * 100.0 / float64(romTargetBytes)
	ceilingPct := float64(len(encoded)) * 100.0 / float64(romCeilingBytes)
	fmt.Printf("  Total ROM Size: %d B (%.1f%% of 36 KB target / %.1f%% of 128 KB ceiling)\n",
		len(encoded), targetPct, ceilingPct)
	if len(encoded) > romCeilingBytes {
		return fmt.Errorf("encoded sound bank %d B exceeds 128 KB (%d B) ROM ceiling", len(encoded), romCeilingBytes)
	}

	if dryRun {
		fmt.Printf("  [dry-run] Skipped writing %s\n", outFile)
		return nil
	}

	src := formatSoundBankGo(encoded, specs, len(merged.SFX))
	if err := os.WriteFile(outFile, []byte(src), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", outFile, err)
	}
	fmt.Printf("  Wrote %s (%d B Go source, %d B CSB payload)\n", outFile, len(src), len(encoded))
	return nil
}

func verifyParity(refFile string, ref *csb.Bank, curFile string, cur *csb.Bank) error {
	if len(ref.FMPatches) != len(cur.FMPatches) {
		return fmt.Errorf("FM patch count drift in %s: got %d, want %d (from %s)",
			curFile, len(cur.FMPatches), len(ref.FMPatches), refFile)
	}
	for i := range ref.FMPatches {
		a, b := ref.FMPatches[i], cur.FMPatches[i]
		if a.Regs != b.Regs || a.FBAlg != b.FBAlg || a.PanAMSPMS != b.PanAMSPMS ||
			a.CarrierMask != b.CarrierMask || a.DefaultMacro != b.DefaultMacro {
			return fmt.Errorf("FM patch[%d] (%q vs %q) byte mismatch in %s vs %s",
				i, b.Name, a.Name, curFile, refFile)
		}
	}

	if len(ref.PSGPatches) != len(cur.PSGPatches) {
		return fmt.Errorf("PSG patch count drift in %s: got %d, want %d (from %s)",
			curFile, len(cur.PSGPatches), len(ref.PSGPatches), refFile)
	}
	for i := range ref.PSGPatches {
		a, b := ref.PSGPatches[i], cur.PSGPatches[i]
		if a.VolMacro != b.VolMacro || a.PitchMacro != b.PitchMacro || a.ArpMacro != b.ArpMacro ||
			a.NoiseMode != b.NoiseMode || a.Flags != b.Flags || a.Reserved != b.Reserved {
			return fmt.Errorf("PSG patch[%d] (%q vs %q) byte mismatch in %s vs %s",
				i, b.Name, a.Name, curFile, refFile)
		}
	}

	if len(ref.Macros) != len(cur.Macros) {
		return fmt.Errorf("macro count drift in %s: got %d, want %d (from %s)",
			curFile, len(cur.Macros), len(ref.Macros), refFile)
	}
	for i := range ref.Macros {
		a, b := ref.Macros[i], cur.Macros[i]
		if a.Target != b.Target || a.Rate != b.Rate || a.LoopPoint != b.LoopPoint || len(a.Steps) != len(b.Steps) {
			return fmt.Errorf("macro[%d] (%q vs %q) mismatch in %s vs %s",
				i, b.Name, a.Name, curFile, refFile)
		}
		for s := range a.Steps {
			if a.Steps[s] != b.Steps[s] {
				return fmt.Errorf("macro[%d] (%q) step[%d] mismatch (%d vs %d) in %s vs %s",
					i, b.Name, s, b.Steps[s], a.Steps[s], curFile, refFile)
			}
		}
	}

	if len(ref.Samples) != len(cur.Samples) {
		return fmt.Errorf("sample count drift in %s: got %d, want %d (from %s)",
			curFile, len(cur.Samples), len(ref.Samples), refFile)
	}

	if len(ref.SFX) != len(cur.SFX) {
		return fmt.Errorf("SFX count drift in %s: got %d, want %d (from %s)",
			curFile, len(cur.SFX), len(ref.SFX), refFile)
	}
	for i := range ref.SFX {
		a, b := ref.SFX[i], cur.SFX[i]
		if a.Name != b.Name || a.Priority != b.Priority || len(a.Lanes) != len(b.Lanes) {
			return fmt.Errorf("SFX[%d] (%q vs %q) metadata mismatch in %s vs %s",
				i, b.Name, a.Name, curFile, refFile)
		}
		for li := range a.Lanes {
			if a.Lanes[li].Class != b.Lanes[li].Class {
				return fmt.Errorf("SFX[%d] (%q) lane[%d] class mismatch (%d vs %d) in %s vs %s",
					i, b.Name, li, b.Lanes[li].Class, a.Lanes[li].Class, curFile, refFile)
			}
			// Verify identical patch binding opcode at start of each lane (tick durations
			// scale with song BPM in single-file compiles, so check patch IDs directly).
			if len(a.Lanes[li].Data) >= 2 && len(b.Lanes[li].Data) >= 2 &&
				a.Lanes[li].Data[0] == csb.OpSetPatch && b.Lanes[li].Data[0] == csb.OpSetPatch &&
				a.Lanes[li].Data[1] != b.Lanes[li].Data[1] {
				return fmt.Errorf("SFX[%d] (%q) lane[%d] patch ID drift (%d vs %d) in %s vs %s",
					i, b.Name, li, b.Lanes[li].Data[1], a.Lanes[li].Data[1], curFile, refFile)
			}
		}
	}
	return nil
}

func formatSoundBankGo(data []byte, specs []songSpec, sfxCount int) string {
	var sb strings.Builder
	sb.WriteString(`// Copyright 2026 Daniela Petruzalek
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

// Code generated from examples/chibitenshi/audio/*.cmml; DO NOT EDIT.

package main

`)
	fmt.Fprintf(&sb, "// chibitenshiSoundBank is the baked multi-song CSB (Chibiten Sound Bank) binary\n")
	fmt.Fprintf(&sb, "// driven by the Z80 audio coprocessor (Songs: 0..%d; SFX: 0..%d; %d bytes).\n",
		len(specs)-1, sfxCount-1, len(data))
	sb.WriteString("const chibitenshiSoundBank = \"\" +\n")
	for off := 0; off < len(data); off += bytesPerLine {
		end := off + bytesPerLine
		if end > len(data) {
			end = len(data)
		}
		sb.WriteString("\t\"")
		for _, b := range data[off:end] {
			fmt.Fprintf(&sb, "\\x%02x", b)
		}
		if end < len(data) {
			sb.WriteString("\" +\n")
		} else {
			sb.WriteString("\"\n")
		}
	}
	return sb.String()
}
