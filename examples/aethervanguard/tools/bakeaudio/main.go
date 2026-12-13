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

// Command bakeaudio compiles all 9 Aether Vanguard multi-act .cmml scores into
// 4 CD-streamed CSB1 sound banks in examples/aethervanguard/data/ (each <= 20 KB,
// zero MAIN.BIN music bloat) plus a tiny SFX-only boot fallback bank in
// examples/aethervanguard/shared/audio_consts.go.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/audio/csb"
	"github.com/danicat/chibiten/internal/cmml"
)

const (
	// maxResidentCSBBytes matches the 20 KB CSB bank budget mirrored into both 1M Word RAM banks.
	maxResidentCSBBytes = 20480
	expectedSFXCount    = 6
)

type songSpec struct {
	id      int
	goConst string
	file    string
}

type bankSpec struct {
	filename string
	goConst  string
	songs    []songSpec
}

var cdBanks = []bankSpec{
	{
		filename: "MUS_MENU.CSB",
		goConst:  "MusBankMenu",
		songs: []songSpec{
			{0, "SongMenuIntro", "intro.cmml"},
			{1, "SongMenuTitle", "title.cmml"},
		},
	},
	{
		filename: "MUS_S1.CSB",
		goConst:  "MusBankS1",
		songs: []songSpec{
			{0, "SongS1Escape", "s1_escape.cmml"},
			{1, "SongS1Armada", "s1_armada.cmml"},
		},
	},
	{
		filename: "MUS_S2.CSB",
		goConst:  "MusBankS2",
		songs: []songSpec{
			{0, "SongS2Earth", "s2_earth.cmml"},
			{1, "SongS2Reentry", "s2_reentry.cmml"},
		},
	},
	{
		filename: "MUS_S3.CSB",
		goConst:  "MusBankS3",
		songs: []songSpec{
			{0, "SongS3Void", "s3_void.cmml"},
			{1, "SongS3Boss", "boss.cmml"},
			{2, "SongS3Ending", "ending.cmml"},
		},
	},
}

func main() {
	baseDir := resolveBaseDir()
	audioDir := filepath.Join(baseDir, "audio")
	dataDir := filepath.Join(baseDir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "bakeaudio: mkdir %s: %v\n", dataDir, err)
		os.Exit(1)
	}

	var bootTemplate *csb.Bank
	fmt.Println("Baked Aether Vanguard CD-streamed CSB1 sound banks:")
	for _, b := range cdBanks {
		paths := make([]string, len(b.songs))
		for i, s := range b.songs {
			paths[i] = filepath.Join(audioDir, s.file)
		}

		res, err := cmml.CompileFiles(paths)
		if err != nil {
			fmt.Fprintf(os.Stderr, "bakeaudio: %s CompileFiles: %v\n", b.filename, err)
			os.Exit(1)
		}
		if len(res.Warnings) > 0 {
			fmt.Fprintf(os.Stderr, "bakeaudio: %s compiler warnings: %v\n", b.filename, res.Warnings)
			os.Exit(1)
		}
		if len(res.Raw) > maxResidentCSBBytes {
			fmt.Fprintf(os.Stderr, "bakeaudio: %s size %d B exceeds 20 KB resident limit (%d B)\n",
				b.filename, len(res.Raw), maxResidentCSBBytes)
			os.Exit(1)
		}
		decoded, err := csb.Decode(res.Raw)
		if err != nil {
			fmt.Fprintf(os.Stderr, "bakeaudio: %s Decode verify: %v\n", b.filename, err)
			os.Exit(1)
		}
		if len(decoded.Songs) != len(b.songs) {
			fmt.Fprintf(os.Stderr, "bakeaudio: %s got %d songs, want %d\n",
				b.filename, len(decoded.Songs), len(b.songs))
			os.Exit(1)
		}
		if len(decoded.SFX) != expectedSFXCount {
			fmt.Fprintf(os.Stderr, "bakeaudio: %s got %d SFX, want %d\n",
				b.filename, len(decoded.SFX), expectedSFXCount)
			os.Exit(1)
		}

		outFile := filepath.Join(dataDir, b.filename)
		if err := os.WriteFile(outFile, res.Raw, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "bakeaudio: write %s: %v\n", outFile, err)
			os.Exit(1)
		}
		if bootTemplate == nil {
			bootTemplate = decoded
		}

		fmt.Printf("  data/%-12s : %5d / %d B | songs=%d | sfx=%d | fm=%d | psg=%d\n",
			b.filename, len(res.Raw), maxResidentCSBBytes,
			len(decoded.Songs), len(decoded.SFX), len(decoded.FMPatches), len(decoded.PSGPatches))
		for _, s := range b.songs {
			single, serr := cmml.CompileFile(filepath.Join(audioDir, s.file))
			if serr != nil {
				fmt.Fprintf(os.Stderr, "bakeaudio: verify %s: %v\n", s.file, serr)
				os.Exit(1)
			}
			fmt.Printf("    Song %d (%-14s / %-14s): %2d bars, %5.2fs\n",
				s.id, s.goConst, s.file, single.TotalBars, single.DurationSec)
		}
	}

	// Build a tiny SFX-only boot fallback bank (0 songs, all shared patches + atomic SFX)
	// so csb.Start can boot cleanly before MUS_MENU.CSB swaps in via csb.SwapBank.
	bootBank := &csb.Bank{
		Flags:      bootTemplate.Flags,
		FMPatches:  bootTemplate.FMPatches,
		PSGPatches: bootTemplate.PSGPatches,
		Macros:     bootTemplate.Macros,
		SFX:        bootTemplate.SFX,
	}
	bootRaw, err := bootBank.Encode()
	if err != nil {
		fmt.Fprintf(os.Stderr, "bakeaudio: encode boot bank: %v\n", err)
		os.Exit(1)
	}
	if _, err := csb.Decode(bootRaw); err != nil {
		fmt.Fprintf(os.Stderr, "bakeaudio: verify boot bank: %v\n", err)
		os.Exit(1)
	}

	outGo := filepath.Join(baseDir, "shared", "audio_consts.go")
	if err := os.WriteFile(outGo, []byte(emitSoundBankGo(bootRaw)), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "bakeaudio: write %s: %v\n", outGo, err)
		os.Exit(1)
	}
	fmt.Printf("  shared/audio_consts.go : %5d B embedded SFX-only boot bank (zero music in MAIN.BIN!)\n", len(bootRaw))
}

func resolveBaseDir() string {
	for _, c := range []string{filepath.Join("examples", "aethervanguard"), "."} {
		if _, err := os.Stat(filepath.Join(c, "audio", "instruments.cmml")); err == nil {
			return c
		}
	}
	fmt.Fprintln(os.Stderr, "bakeaudio: cannot locate examples/aethervanguard/audio")
	os.Exit(1)
	return ""
}

func emitSoundBankGo(bootRaw []byte) string {
	var sb strings.Builder
	sb.WriteString("// Copyright 2026 Daniela Petruzalek\n")
	sb.WriteString("//\n")
	sb.WriteString("// Licensed under the Apache License, Version 2.0 (the \"License\");\n")
	sb.WriteString("// you may not use this file except in compliance with the License.\n")
	sb.WriteString("// You may obtain a copy of the License at\n")
	sb.WriteString("//\n")
	sb.WriteString("//     http://www.apache.org/licenses/LICENSE-2.0\n")
	sb.WriteString("//\n")
	sb.WriteString("// Unless required by applicable law or agreed to in writing, software\n")
	sb.WriteString("// distributed under the License is distributed on an \"AS IS\" BASIS,\n")
	sb.WriteString("// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.\n")
	sb.WriteString("// See the License for the specific language governing permissions and\n")
	sb.WriteString("// limitations under the License.\n\n")
	sb.WriteString("// Code generated by examples/aethervanguard/tools/bakeaudio; DO NOT EDIT.\n\n")
	sb.WriteString("package shared\n\n")
	sb.WriteString("const (\n")
	sb.WriteString("\t// CD-cached multi-act CSB1 music banks (each <= 20 KB, mirrored into both 1M Word RAM banks).\n")
	for _, b := range cdBanks {
		fmt.Fprintf(&sb, "\t%-11s = %q\n", b.goConst, b.filename)
	}
	sb.WriteString("\n\t// Per-bank song IDs.\n")
	for _, b := range cdBanks {
		for _, s := range b.songs {
			fmt.Fprintf(&sb, "\t%-13s uint8 = %d\n", s.goConst, s.id)
		}
	}
	sb.WriteString("\n\t// Atomic zero-latency YM2612/PSG SFX IDs (identical in every MUS_*.CSB and BootSFXBank).\n")
	sb.WriteString("\tCSBSFXHit        uint8 = 0\n")
	sb.WriteString("\tCSBSFXPickup     uint8 = 1\n")
	sb.WriteString("\tCSBSFXMenu       uint8 = 2\n")
	sb.WriteString("\tCSBSFXChargeTick uint8 = 3\n")
	sb.WriteString("\tCSBSFXDisabled   uint8 = 4\n")
	sb.WriteString("\tCSBSFXSiphon     uint8 = 5\n")
	sb.WriteString("\n\t// 16-slot RF5C164 stereo PCM SFX bank (data/SFX_PCM.BIN, 16 kHz CPCM v1).\n")
	sb.WriteString("\tPCMSFXBankFile           = \"SFX_PCM.BIN\"\n")
	sb.WriteString("\tPCMSFXPulseShot    uint8 = 0\n")
	sb.WriteString("\tPCMSFXSpreadShot   uint8 = 1\n")
	sb.WriteString("\tPCMSFXHomingShot   uint8 = 2\n")
	sb.WriteString("\tPCMSFXOrbitalShot  uint8 = 3\n")
	sb.WriteString("\tPCMSFXMegaShot     uint8 = 4\n")
	sb.WriteString("\tPCMSFXChargeLv1    uint8 = 5\n")
	sb.WriteString("\tPCMSFXChargeUlt    uint8 = 6\n")
	sb.WriteString("\tPCMSFXSiphonLaunch uint8 = 7\n")
	sb.WriteString("\tPCMSFXTOZBlock     uint8 = 8\n")
	sb.WriteString("\tPCMSFXEnemyShot    uint8 = 9\n")
	sb.WriteString("\tPCMSFXLaserZap     uint8 = 10\n")
	sb.WriteString("\tPCMSFXExplosionSm  uint8 = 11\n")
	sb.WriteString("\tPCMSFXExplosionLg  uint8 = 12\n")
	sb.WriteString("\tPCMSFXWeaponBomb   uint8 = 13\n")
	sb.WriteString("\tPCMSFXThunder      uint8 = 14\n")
	sb.WriteString("\tPCMSFXBossRoar     uint8 = 15\n")
	sb.WriteString("\tPCMSFXSlotCount    uint8 = 16\n")
	sb.WriteString(")\n\n")
	sb.WriteString("// BootSFXBank is the tiny SFX-only CSB1 boot bank (0 songs; all 9 full tracks\n")
	sb.WriteString("// are loaded into Sub-68K PRG-RAM disc.Cache and mirrored into both 1M Word RAM banks).\n")
	sb.WriteString("const BootSFXBank = \"\" +\n")
	const perLine = 28
	for i := 0; i < len(bootRaw); i += perLine {
		end := i + perLine
		if end > len(bootRaw) {
			end = len(bootRaw)
		}
		sb.WriteString("\t\"")
		for j := i; j < end; j++ {
			fmt.Fprintf(&sb, "\\x%02x", bootRaw[j])
		}
		if end < len(bootRaw) {
			sb.WriteString("\" +\n")
		} else {
			sb.WriteString("\"\n")
		}
	}
	return sb.String()
}
