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

package cmml

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danicat/chibiten/audio/csb"
)

func TestRationalDurationParsing(t *testing.T) {
	cases := []struct {
		in   string
		want Rat
	}{
		{"1", NewRat(4, 1)},
		{"2", NewRat(2, 1)},
		{"4", NewRat(1, 1)},
		{"8", NewRat(1, 2)},
		{"16", NewRat(1, 4)},
		{"4.", NewRat(3, 2)},
		{"8.", NewRat(3, 4)},
		{"4t", NewRat(2, 3)},
		{"8t", NewRat(1, 3)},
		{"16t", NewRat(1, 6)},
		{"1~1", NewRat(8, 1)},
		{"2.~8t", NewRat(10, 3)},
		{"3/8", NewRat(3, 8)},
	}
	for _, tc := range cases {
		got, err := ParseDurationExpr(tc.in)
		if err != nil {
			t.Fatalf("ParseDurationExpr(%q) failed: %v", tc.in, err)
		}
		if !got.Beats.Eq(tc.want) {
			t.Fatalf("ParseDurationExpr(%q) = %s, want %s", tc.in, got.Beats, tc.want)
		}
	}

	ms, err := ParseDurationExpr("140ms")
	if err != nil || math.Abs(ms.Millis-140.0) > 1e-6 {
		t.Fatalf("expected 140ms, got %+v err=%v", ms, err)
	}
	sec, err := ParseDurationExpr("0.4s")
	if err != nil || math.Abs(sec.Millis-400.0) > 1e-6 {
		t.Fatalf("expected 400ms from 0.4s, got %+v err=%v", sec, err)
	}
}

func TestFullSpecCMMLCompilesAndSplitsHashes(t *testing.T) {
	src := `
song "stage1_rooftop" {
  tempo = 138
  time  = 4/4
  lfo   = 5.5hz
}

inst fm slap_bass {
  preset = ym2612_slap_bass
  fb     = 6
  op1 { tl = 24, d1r = 12 }
}

inst fm acid_lead {
  preset = ym2612_saw_lead
  ams    = 1
  pms    = 2
}

inst fm organ_ch3 {
  preset = ym2612_organ
}

inst psg arp_bell {
  env = [15, 13, 11, 9, 7, 5, 3, 1, 0]
  arp = [0, 7, 12]
}

inst psg hat_closed {
  noise = white_ch2
  env   = [14, 8, 3, 0]
}

macro tl_sweep {
  target = op1.tl
  steps  = [34, 30, 26, 22, 18, 16, 20, 26]
  rate   = 2t
}

pattern bass_a =
  (C2 C2 C3 R C2 G2 Bb2 R):16 (C2:8 G2:16 F2 Eb2 C2:8 R:16) |
  (C2 C2 Eb3 R G2 F2 Eb2 R):16 (Eb2:8 F2:16 G2 Bb2 C3:8 R:16) |

pattern lead_a =
  C5:8 Eb5:16 F5 G5->Bb5:4 G5:2~ | :8 F5:8 Eb5:16 D5 C5:4 R:4. |

pattern lead_triplet =
  G5:8t A5 Bb5 C6:2.~ | :4 @macro(tl_sweep) G5:2. |

pattern stab_ch3 =
  [C4 G4 Bb4 D5]:8@staccato R:8 R:4 [Eb4 G4 Bb4 F5]:8@staccato R:8 R:4 |

drums beat_a l16 {
  kick:  | x . . .  x . . .  x . x .  x . . . |
  snare: | . . . .  x . . .  . . . .  x . . o |
  hat:   | x o x x  x o x x  x o x x  x o x x |
}

arrange {
  section intro (2 bars) {
    fm1 slap_bass: bass_a
    fm6 beat_a:    beat_a*2
  }

  @loop
  section main (4 bars) {
    fm1 slap_bass: bass_a*2
    fm2 acid_lead: lead_a*2 @pan=L @vib(6t,3t,2)
    fm4 acid_lead: lead_a*2 @delay=3t @pan=R @vol=-28
    fm3 organ_ch3: stab_ch3*4 @mf
    fm6 beat_a:    beat_a*4
    psg1 arp_bell: (C5 G4 Bb4 F4):4*4 @mp
  }
}

sfx "slash" {
  prio = 8
  fm  acid_lead:  C5->C3:140ms @curve=exp @ff
  psg hat_closed: C5:80ms @f
}
`
	res, err := CompileString("stage1.cmml", src)
	if err != nil {
		t.Fatalf("CompileString failed: %v", err)
	}
	if len(res.Raw) == 0 || string(res.Raw[:4]) != "CSB1" {
		t.Fatalf("invalid CSB1 header")
	}
	if res.TotalBars != 6 {
		t.Fatalf("TotalBars = %d, want 6", res.TotalBars)
	}
	if len(res.Bank.Songs) != 1 || res.Bank.Songs[0].LoopBar != 2 {
		t.Fatalf("expected LoopBar=2, got %+v", res.Bank.Songs)
	}
	if len(res.Bank.SFX) != 1 || res.Bank.SFX[0].Name != "slash" || len(res.Bank.SFX[0].Lanes) != 2 {
		t.Fatalf("unexpected SFX: %+v", res.Bank.SFX)
	}

	// Verify patch-only edit changes PatchHash while leaving StructureHash identical!
	srcPatchEdit := strings.Replace(src, "tl = 24", "tl = 18", 1)
	res2, err := CompileString("stage1.cmml", srcPatchEdit)
	if err != nil {
		t.Fatalf("CompileString patch edit failed: %v", err)
	}
	if res2.PatchHash == res.PatchHash {
		t.Fatal("expected PatchHash to change on FM tl edit")
	}
	if res2.StructureHash != res.StructureHash {
		t.Fatal("expected StructureHash to stay unchanged on patch-only edit")
	}

	// Verify pattern edit changes StructureHash!
	srcPatEdit := strings.Replace(src, "C5:8 Eb5:16", "D5:8 Eb5:16", 1)
	res3, err := CompileString("stage1.cmml", srcPatEdit)
	if err != nil {
		t.Fatalf("CompileString pattern edit failed: %v", err)
	}
	if res3.StructureHash == res.StructureHash {
		t.Fatal("expected StructureHash to change on melody edit")
	}

	// Verify EmitGoConstants output
	goCode := res.EmitGoConstants("audio")
	if !strings.Contains(goCode, "BGMStage1Rooftop uint8 = 0") || !strings.Contains(goCode, "SFXSlash uint8 = 0") {
		t.Fatalf("unexpected generated Go constants:\n%s", goCode)
	}
}

func TestScopedGroupDurationDoesNotMutateOuterSticky(t *testing.T) {
	// Outer sticky is :4 (1 beat). Group is :16 (4 x 1/4 = 1 beat). Next two notes inherit :4 (2 beats) -> 1+1+2 = 4 beats!
	src := `
song "group_test" { tempo = 120, time = 4/4 }
inst fm lead { preset = ym2612_saw_lead }
pattern p = C4:4 (D4 E4 F4 G4):16 A4 B4 |
arrange {
  section main (1 bar) {
    fm1 lead: p
  }
}
`
	if _, err := CompileString("group.cmml", src); err != nil {
		t.Fatalf("expected scoped group duration to preserve outer :4 sticky duration, got error: %v", err)
	}
}

func TestValidationCatchesBarMismatchAndOrphanTie(t *testing.T) {
	badBar := `
song "bad" { tempo = 120, time = 4/4 }
inst fm lead { preset = ym2612_saw_lead }
pattern p = C4:4 D4:4 E4:4 |
arrange { section s (1 bar) { fm1 lead: p } }
`
	if _, err := CompileString("bad.cmml", badBar); err == nil || !strings.Contains(err.Error(), "3 beats (expected 4)") {
		t.Fatalf("expected bar beat mismatch error, got: %v", err)
	}

	orphanTie := `
song "badtie" { tempo = 120, time = 4/4 }
inst fm lead { preset = ym2612_saw_lead }
pattern p = C4:2 D4:2~ |
arrange { section s (1 bar) { fm1 lead: p } }
`
	if _, err := CompileString("badtie.cmml", orphanTie); err == nil || !strings.Contains(err.Error(), "unterminated '~'") {
		t.Fatalf("expected unterminated tie error, got: %v", err)
	}

	badOp := `
song "badop" { tempo = 120, time = 4/4 }
inst fm lead {
  alg = 9
}
`
	if _, err := CompileString("badop.cmml", badOp); err == nil || !strings.Contains(err.Error(), "alg=9") {
		t.Fatalf("expected alg range error, got: %v", err)
	}
}

func TestSampleWAVLoadingAndDPCM4Baking(t *testing.T) {
	dir := t.TempDir()
	wavPath := filepath.Join(dir, "kick.wav")
	if err := writeTestWAV16Mono(wavPath, 22050, 512); err != nil {
		t.Fatalf("write test WAV: %v", err)
	}
	cmmlPath := filepath.Join(dir, "song.cmml")
	src := `
song "pcm_test" { tempo = 120, time = 4/4 }
sample kick "kick.wav" { rate = 11025, codec = dpcm4 }
drums beat l16 {
  kick: | x . . . x . . . x . . . x . . . |
}
arrange {
  section s (1 bar) {
    fm6 beat: beat
  }
}
sfx "kick_fx" {
  prio = 7
  pcm kick: rate=14000
}
`
	if err := os.WriteFile(cmmlPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write cmml: %v", err)
	}
	res, err := CompileFile(cmmlPath)
	if err != nil {
		t.Fatalf("CompileFile failed: %v", err)
	}
	if len(res.Bank.Samples) != 1 || res.Bank.Samples[0].Codec != csb.CodecDPCM4 || res.Bank.Samples[0].SampleRate != 11025 {
		t.Fatalf("unexpected sample metadata: %+v", res.Bank.Samples)
	}
	// 512 samples @ 22050 -> 256 samples @ 11025 -> 128 bytes DPCM4!
	if len(res.Bank.Samples[0].Data) != 128 {
		t.Fatalf("expected 128 bytes DPCM4, got %d", len(res.Bank.Samples[0].Data))
	}
}

func writeTestWAV16Mono(path string, rate, samples int) error {
	dataSize := samples * 2
	buf := make([]byte, 44+dataSize)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataSize))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(buf[22:24], 1) // mono
	binary.LittleEndian.PutUint32(buf[24:28], uint32(rate))
	binary.LittleEndian.PutUint32(buf[28:32], uint32(rate*2))
	binary.LittleEndian.PutUint16(buf[32:34], 2)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataSize))
	for i := 0; i < samples; i++ {
		s := int16(24000.0 * math.Sin(2.0*math.Pi*float64(i)/16.0))
		binary.LittleEndian.PutUint16(buf[44+i*2:], uint16(s))
	}
	return os.WriteFile(path, buf, 0o644)
}

func TestMultiSongAndMultiFileCompileDeterministicPatchIDs(t *testing.T) {
	// 1. Multi-song within a single .cmml file.
	multiSingle := `
inst fm lead { preset = "presets/ym2612_saw_lead" }
inst fm bass { preset = "presets/ym2612_slap_bass" }

pattern p1 { c4:4 d4 e4 f4 }
pattern p2 { g4:4 f4 e4 d4 }

song "stage_one" { tempo = 128, time = 4/4 }
arrange {
  section a (1 bar) {
    fm1 lead: p1
  }
}

song "boss_theme" { tempo = 156, time = 4/4 }
arrange {
  section b (1 bar) {
    fm1 bass: p2
  }
}
`
	res, err := CompileString("multi.cmml", multiSingle)
	if err != nil {
		t.Fatalf("multi-song CompileString failed: %v", err)
	}
	if len(res.Bank.Songs) != 2 || res.SongNames[0] != "stage_one" || res.SongNames[1] != "boss_theme" {
		t.Fatalf("unexpected songs: %v", res.SongNames)
	}
	if res.Bank.Songs[0].BPM != 128 || res.Bank.Songs[1].BPM != 156 {
		t.Fatalf("unexpected BPMs: %d, %d", res.Bank.Songs[0].BPM, res.Bank.Songs[1].BPM)
	}
	goSrc := res.EmitGoConstants("main")
	if !strings.Contains(goSrc, "BGMStageOne uint8 = 0") || !strings.Contains(goSrc, "BGMBossTheme uint8 = 1") {
		t.Fatalf("EmitGoConstants missing multi-song IDs:\n%s", goSrc)
	}

	// 2. Multi-file compilation with shared instruments, overlapping local pattern names, and deterministic patch IDs.
	dir := t.TempDir()
	sharedInst := `
inst fm lead { preset = "presets/ym2612_saw_lead" }
inst psg arp { env = [15, 10, 5, 0], arp = [0, 4, 7] }
`
	f1 := filepath.Join(dir, "song1.cmml")
	f2 := filepath.Join(dir, "song2.cmml")
	f3 := filepath.Join(dir, "sfx.cmml")
	if err := os.WriteFile(filepath.Join(dir, "inst.cmml"), []byte(sharedInst), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f1, []byte(`
import "inst.cmml"
song "title" { tempo = 120, time = 4/4 }
pattern main_mel { c4:4 e4 g4 c5 }
arrange {
  section s (1 bar) {
    fm1 lead: main_mel
    psg1 arp: main_mel
  }
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte(`
import "inst.cmml"
song "ending" { tempo = 100, time = 4/4 }
pattern main_mel { g4:4 e4 d4 c4 }
arrange {
  section s (1 bar) {
    fm1 lead: main_mel
  }
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f3, []byte(`
import "inst.cmml"
sfx "jump" {
  prio = 5
  psg arp: c5:16 g5:16
}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	mres, err := CompileFiles([]string{f1, f2, f3})
	if err != nil {
		t.Fatalf("CompileFiles failed: %v", err)
	}
	if len(mres.Bank.Songs) != 2 || len(mres.Bank.SFX) != 1 {
		t.Fatalf("expected 2 songs + 1 sfx, got %d songs + %d sfx", len(mres.Bank.Songs), len(mres.Bank.SFX))
	}
	if len(mres.Bank.FMPatches) != 1 || len(mres.Bank.PSGPatches) != 1 {
		t.Fatalf("expected deduplicated shared patches (1 FM, 1 PSG), got %d FM, %d PSG",
			len(mres.Bank.FMPatches), len(mres.Bank.PSGPatches))
	}

	// Re-compiling must produce identical Raw bytes and hashes (deterministic patch IDs).
	mres2, err := CompileFiles([]string{f1, f2, f3})
	if err != nil {
		t.Fatalf("second CompileFiles failed: %v", err)
	}
	if string(mres.Raw) != string(mres2.Raw) || mres.PatchHash != mres2.PatchHash {
		t.Fatalf("CompileFiles output is not deterministic")
	}

	// 3. Conflicting instrument definition across files must fail fast.
	fBad := filepath.Join(dir, "conflict.cmml")
	if err := os.WriteFile(fBad, []byte(`
inst fm lead { preset = "presets/ym2612_slap_bass" }
song "bad" { tempo = 120, time = 4/4 }
pattern p { c4:4 d4 e4 f4 }
arrange { section s (1 bar) { fm1 lead: p } }
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := CompileFiles([]string{f1, fBad}); err == nil || !strings.Contains(err.Error(), "conflicting definition") {
		t.Fatalf("expected conflicting definition error, got: %v", err)
	}
}

func TestValidateSongDeclBoundaries(t *testing.T) {
	buildSrc := func(tempo, num, den int) string {
		return fmt.Sprintf(`
song "bounds" { tempo = %d, time = %d/%d }
inst fm lead { preset = ym2612_saw_lead }
pattern p = C4:4 D4:4 E4:4 F4:4 |
arrange {
  section s (1 bar) {
    fm1 lead: p
  }
}
`, tempo, num, den)
	}

	cases := []struct {
		name    string
		tempo   int
		num     int
		den     int
		wantErr bool
	}{
		{name: "min_bpm_exact", tempo: csb.MinBPM, num: 4, den: 4, wantErr: false},
		{name: "below_min_bpm", tempo: csb.MinBPM - 1, num: 4, den: 4, wantErr: true},
		{name: "max_bpm_exact", tempo: csb.MaxBPM, num: 4, den: 4, wantErr: false},
		{name: "above_max_bpm", tempo: csb.MaxBPM + 1, num: 4, den: 4, wantErr: true},
		{name: "zero_time_numerator", tempo: 120, num: 0, den: 4, wantErr: true},
		{name: "zero_time_denominator", tempo: 120, num: 4, den: 0, wantErr: true},
		{name: "negative_time_numerator", tempo: 120, num: -1, den: 4, wantErr: true},
		{name: "negative_time_denominator", tempo: 120, num: 4, den: -1, wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := CompileString(tc.name+".cmml", buildSrc(tc.tempo, tc.num, tc.den))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for tempo=%d time=%d/%d, got nil", tc.tempo, tc.num, tc.den)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for tempo=%d time=%d/%d: %v", tc.tempo, tc.num, tc.den, err)
			}
			if len(res.Bank.Songs) != 1 || int(res.Bank.Songs[0].BPM) != tc.tempo {
				t.Fatalf("compiled BPM = %d, want %d", res.Bank.Songs[0].BPM, tc.tempo)
			}
		})
	}
}

func TestDuplicateDeclarationsRejected(t *testing.T) {
	dir := t.TempDir()
	wavPath := filepath.Join(dir, "kick.wav")
	if err := writeTestWAV16Mono(wavPath, 22050, 256); err != nil {
		t.Fatalf("write test WAV: %v", err)
	}

	companion, err := ParseString("other.cmml", `
song "other" { tempo = 120, time = 4/4 }
inst fm bass { preset = ym2612_slap_bass }
pattern p = C3:4 D3:4 E3:4 F3:4 |
arrange { section s (1 bar) { fm1 bass: p } }
`)
	if err != nil {
		t.Fatalf("ParseString companion failed: %v", err)
	}

	singleAndMultiCases := []struct {
		name string
		src  string
	}{
		{
			name: "duplicate_macro",
			src: `
song "dup_macro" { tempo = 120, time = 4/4 }
macro sweep { target = op1.tl, steps = [24, 18], rate = 2t }
macro sweep { target = op1.tl, steps = [24, 18], rate = 2t }
inst fm lead { preset = ym2612_saw_lead }
pattern p = C4:4 D4:4 E4:4 F4:4 |
arrange { section s (1 bar) { fm1 lead: p } }
`,
		},
		{
			name: "duplicate_fm_inst",
			src: `
song "dup_fm" { tempo = 120, time = 4/4 }
inst fm lead { preset = ym2612_saw_lead }
inst fm lead { preset = ym2612_saw_lead }
pattern p = C4:4 D4:4 E4:4 F4:4 |
arrange { section s (1 bar) { fm1 lead: p } }
`,
		},
		{
			name: "duplicate_psg_inst",
			src: `
song "dup_psg" { tempo = 120, time = 4/4 }
inst psg arp { env = [15, 8, 0] }
inst psg arp { env = [15, 8, 0] }
pattern p = C4:4 D4:4 E4:4 F4:4 |
arrange { section s (1 bar) { psg1 arp: p } }
`,
		},
		{
			name: "duplicate_sample",
			src: `
song "dup_sample" { tempo = 120, time = 4/4 }
sample kick "kick.wav" { rate = 11025, codec = dpcm4 }
sample kick "kick.wav" { rate = 11025, codec = dpcm4 }
drums beat l16 {
  kick: | x . . . x . . . x . . . x . . . |
}
arrange { section s (1 bar) { fm6 beat: beat } }
`,
		},
	}

	for _, tc := range singleAndMultiCases {
		t.Run(tc.name, func(t *testing.T) {
			f, err := ParseString(tc.name+".cmml", tc.src)
			if err != nil {
				t.Fatalf("ParseString(%s) failed: %v", tc.name, err)
			}
			if _, err := Compile(f, dir); err == nil {
				t.Fatalf("single-file Compile(%s) unexpectedly succeeded", tc.name)
			}
			if _, err := CompileMulti([]*File{f, companion}, []string{dir, dir}); err == nil {
				t.Fatalf("multi-file CompileMulti(%s) unexpectedly succeeded", tc.name)
			}
		})
	}

	t.Run("duplicate_song_name_across_arranges", func(t *testing.T) {
		src := `
inst fm lead { preset = ym2612_saw_lead }
pattern p = C4:4 D4:4 E4:4 F4:4 |
song "theme" { tempo = 120, time = 4/4 }
arrange { section a (1 bar) { fm1 lead: p } }
song "theme" { tempo = 140, time = 4/4 }
arrange { section b (1 bar) { fm1 lead: p } }
`
		if _, err := CompileString("dup_song.cmml", src); err == nil {
			t.Fatal("expected duplicate song name across arrange blocks to fail")
		}
	})
}

func TestMultiFileAndMultiArrangePaths(t *testing.T) {
	t.Run("empty_inputs_return_error", func(t *testing.T) {
		if _, err := CompileFiles(nil); err == nil {
			t.Fatal("CompileFiles(nil) expected error, got nil")
		}
		if _, err := CompileFiles([]string{}); err == nil {
			t.Fatal("CompileFiles([]) expected error, got nil")
		}
		if _, err := CompileMulti(nil, nil); err == nil {
			t.Fatal("CompileMulti(nil, nil) expected error, got nil")
		}
		if _, err := CompileMulti([]*File{}, nil); err == nil {
			t.Fatal("CompileMulti([], nil) expected error, got nil")
		}
	})

	t.Run("compile_multi_pads_shorter_baseDirs", func(t *testing.T) {
		dir := t.TempDir()
		if err := writeTestWAV16Mono(filepath.Join(dir, "kick.wav"), 22050, 256); err != nil {
			t.Fatalf("write test WAV: %v", err)
		}

		f1NoSample, err := ParseString("s1.cmml", `
song "stage1" { tempo = 120, time = 4/4 }
inst fm lead { preset = ym2612_saw_lead }
pattern p = C4:4 D4:4 E4:4 F4:4 |
arrange { section a (1 bar) { fm1 lead: p } }
`)
		if err != nil {
			t.Fatalf("ParseString s1 failed: %v", err)
		}
		f1WithSample, err := ParseString("s1_pcm.cmml", `
song "stage1_pcm" { tempo = 120, time = 4/4 }
sample kick "kick.wav" { rate = 11025, codec = dpcm4 }
drums beat l16 {
  kick: | x . . . x . . . x . . . x . . . |
}
arrange { section a (1 bar) { fm6 beat: beat } }
`)
		if err != nil {
			t.Fatalf("ParseString s1_pcm failed: %v", err)
		}
		f2, err := ParseString("s2.cmml", `
song "stage2" { tempo = 120, time = 4/4 }
inst fm bass { preset = ym2612_slap_bass }
pattern p = C3:4 D3:4 E3:4 F3:4 |
arrange { section b (1 bar) { fm1 bass: p } }
`)
		if err != nil {
			t.Fatalf("ParseString s2 failed: %v", err)
		}

		resNil, err := CompileMulti([]*File{f1NoSample, f2}, nil)
		if err != nil {
			t.Fatalf("CompileMulti with nil baseDirs failed: %v", err)
		}
		if len(resNil.Bank.Songs) != 2 || resNil.SongNames[0] != "stage1" || resNil.SongNames[1] != "stage2" {
			t.Fatalf("unexpected songs from nil baseDirs: %v", resNil.SongNames)
		}

		resPartial, err := CompileMulti([]*File{f1WithSample, f2}, []string{dir})
		if err != nil {
			t.Fatalf("CompileMulti with 1 baseDir for 2 files failed: %v", err)
		}
		if len(resPartial.Bank.Songs) != 2 || len(resPartial.Bank.Samples) != 1 {
			t.Fatalf("expected 2 songs and 1 sample, got %d songs and %d samples",
				len(resPartial.Bank.Songs), len(resPartial.Bank.Samples))
		}
	})

	t.Run("one_song_header_two_arranges_suffixes_and_sums_duration", func(t *testing.T) {
		const tempo = 120
		src := fmt.Sprintf(`
song "overworld" { tempo = %d, time = 4/4 }
inst fm lead { preset = ym2612_saw_lead }
pattern p = C4:4 D4:4 E4:4 F4:4 |
arrange {
  section intro (1 bar) {
    fm1 lead: p
  }
}
arrange {
  section loop (2 bars) {
    fm1 lead: p*2
  }
}
`, tempo)
		res, err := CompileString("two_arranges.cmml", src)
		if err != nil {
			t.Fatalf("CompileString failed: %v", err)
		}
		if len(res.Bank.Songs) != 2 {
			t.Fatalf("len(Bank.Songs) = %d, want 2", len(res.Bank.Songs))
		}
		if len(res.SongNames) != 2 || res.SongNames[0] != "overworld" || res.SongNames[1] != "overworld_2" {
			t.Fatalf("SongNames = %v, want [overworld overworld_2]", res.SongNames)
		}
		if res.Bank.Songs[0].Name != "overworld" || res.Bank.Songs[1].Name != "overworld_2" {
			t.Fatalf("Bank song names = [%q, %q], want [overworld overworld_2]",
				res.Bank.Songs[0].Name, res.Bank.Songs[1].Name)
		}
		if res.TotalBars != 3 {
			t.Fatalf("TotalBars = %d, want 3", res.TotalBars)
		}
		wantDur := float64(res.TotalBars) * 4.0 * 60.0 / float64(tempo)
		if res.DurationSec <= 0 || math.Abs(res.DurationSec-wantDur) > 1e-6 {
			t.Fatalf("DurationSec = %v, want %v", res.DurationSec, wantDur)
		}
	})

	t.Run("no_song_header_uses_default_name_without_suffix", func(t *testing.T) {
		src := `
inst fm lead { preset = ym2612_saw_lead }
pattern p = C4:4 D4:4 E4:4 F4:4 |
arrange {
  section s (1 bar) {
    fm1 lead: p
  }
}
`
		res, err := CompileString("default_song.cmml", src)
		if err != nil {
			t.Fatalf("CompileString failed: %v", err)
		}
		if len(res.SongNames) != 1 || res.SongNames[0] != "untitled" {
			t.Fatalf("SongNames = %v, want [untitled]", res.SongNames)
		}
		wantDur := 1.0 * 4.0 * 60.0 / 120.0
		if math.Abs(res.DurationSec-wantDur) > 1e-6 {
			t.Fatalf("DurationSec = %v, want %v", res.DurationSec, wantDur)
		}
	})

	t.Run("sfx_compiles_at_fixed_60hz_independent_of_song_bpm", func(t *testing.T) {
		mkSrc := func(tempo int) string {
			return fmt.Sprintf(`
song "s" { tempo = %d, time = 4/4 }
inst fm lead { preset = ym2612_saw_lead }
inst psg hit_tone { env = [15, 8, 0] }
pattern p = C4:4 D4:4 E4:4 F4:4 |
arrange {
  section main (1 bar) {
    fm1 lead: p
  }
}
sfx "hit" {
  prio = 5
  psg hit_tone: C5:100ms R:50ms
}
`, tempo)
		}
		res120, err := CompileString("t120.cmml", mkSrc(120))
		if err != nil {
			t.Fatalf("CompileString(120): %v", err)
		}
		res200, err := CompileString("t200.cmml", mkSrc(200))
		if err != nil {
			t.Fatalf("CompileString(200): %v", err)
		}
		if len(res120.Bank.SFX) != 1 || len(res200.Bank.SFX) != 1 {
			t.Fatalf("expected 1 SFX in each bank")
		}
		b120 := res120.Bank.SFX[0].Lanes[0].Data
		b200 := res200.Bank.SFX[0].Lanes[0].Data
		if string(b120) != string(b200) {
			t.Fatalf("SFX bytecode differed across song tempos (120 BPM=%X vs 200 BPM=%X); must use fixed 60 Hz Timer A clock", b120, b200)
		}
	})
}

func TestLexerRejectsNonASCIIWithoutInfiniteLoop(t *testing.T) {
	inputs := []string{
		"\xc3",
		"café",
		"à = 1",
		"\xff\xfe",
	}
	for _, src := range inputs {
		if _, err := ParseString("non_ascii.cmml", src); err == nil {
			t.Fatalf("ParseString(%q) unexpectedly succeeded; want lexer error", src)
		}
	}
}
