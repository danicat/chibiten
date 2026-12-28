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

package pcm

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/internal/compiler"
	halmcd "github.com/danicat/chibiten/internal/hal/mcd"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

func TestBuildLoadAndPlayCPCMBank(t *testing.T) {
	psg := ebitenhost.NewPSGSynth(44100)
	ym := ebitenhost.NewYM2612Synth(44100)
	mixer := ebitenhost.NewAudioMixer(psg, ym)
	ebitenhost.SetActiveAudioMixer(mixer)
	t.Cleanup(func() { ebitenhost.SetActiveAudioMixer(nil) })

	s0 := make([]int16, 128)
	s1 := make([]int16, 256)
	for i := range s0 {
		s0[i] = int16((i % 16) * 1000)
	}
	for i := range s1 {
		s1[i] = int16(((i % 32) - 16) * 800)
	}

	raw, err := BuildBank(16000, []SlotInput{
		{Samples: s0},
		{Samples: s1},
	})
	if err != nil {
		t.Fatalf("BuildBank: %v", err)
	}
	disc.SetFS(fstest.MapFS{
		"SFX_PCM.BIN": &fstest.MapFile{Data: raw},
	})
	defer disc.SetFS(nil)

	var bank Bank
	if err := bank.Load("SFX_PCM.BIN"); err != nil {
		t.Fatalf("bank.Load: %v", err)
	}
	if !bank.Loaded() || bank.SlotCount() != 2 {
		t.Fatalf("bank state = (loaded=%v, slots=%d), want (true, 2)", bank.Loaded(), bank.SlotCount())
	}

	bank.Play(0, 0, 0xE0, PanCenter)
	bank.PlayPanned(1, 1, 0xF0, 280)
	if bank.PlayCount() != 2 {
		t.Fatalf("PlayCount = %d, want 2", bank.PlayCount())
	}
	bank.Stop(0x03)
}

func TestBuildLoad16SlotAnd8SlotCPCMBanks(t *testing.T) {
	psg := ebitenhost.NewPSGSynth(44100)
	ym := ebitenhost.NewYM2612Synth(44100)
	mixer := ebitenhost.NewAudioMixer(psg, ym)
	ebitenhost.SetActiveAudioMixer(mixer)
	t.Cleanup(func() { ebitenhost.SetActiveAudioMixer(nil) })

	for _, slotCount := range []int{8, MaxSlots} {
		slots := make([]SlotInput, slotCount)
		for i := range slots {
			samples := make([]int16, 128+i*16)
			for j := range samples {
				samples[j] = int16(((j + i) % 16) * 900)
			}
			slots[i] = SlotInput{Samples: samples}
		}

		raw, err := BuildBank(16000, slots)
		if err != nil {
			t.Fatalf("BuildBank(%d slots): %v", slotCount, err)
		}
		if len(raw) > MaxBankBytes {
			t.Fatalf("%d-slot bank len=%d exceeds MaxBankBytes=%d", slotCount, len(raw), MaxBankBytes)
		}

		disc.SetFS(fstest.MapFS{
			"SFX_PCM.BIN": &fstest.MapFile{Data: raw},
		})
		var bank Bank
		if err := bank.Load("SFX_PCM.BIN"); err != nil {
			disc.SetFS(nil)
			t.Fatalf("bank.Load(%d slots): %v", slotCount, err)
		}
		disc.SetFS(nil)

		if bank.SlotCount() != uint8(slotCount) {
			t.Fatalf("SlotCount = %d, want %d", bank.SlotCount(), slotCount)
		}
		for i := uint8(0); i < uint8(slotCount); i++ {
			bank.Play(i&7, i, 0xE0, PanCenter)
		}
		if bank.PlayCount() != uint32(slotCount) {
			t.Fatalf("PlayCount = %d, want %d", bank.PlayCount(), slotCount)
		}
		bank.Stop(0xFF)
	}
}

func TestBankAsyncRingQueueDrainWrapAndStop(t *testing.T) {
	psg := ebitenhost.NewPSGSynth(44100)
	ym := ebitenhost.NewYM2612Synth(44100)
	mixer := ebitenhost.NewAudioMixer(psg, ym)
	ebitenhost.SetActiveAudioMixer(mixer)
	t.Cleanup(func() {
		testPlayPCM = nil
		ebitenhost.SetActiveAudioMixer(nil)
		disc.SetFS(nil)
	})

	slots := make([]SlotInput, 10)
	for i := range slots {
		samples := make([]int16, 128)
		for j := range samples {
			samples[j] = int16((j + i) * 64)
		}
		slots[i] = SlotInput{Samples: samples}
	}
	raw, err := BuildBank(16000, slots)
	if err != nil {
		t.Fatalf("BuildBank: %v", err)
	}
	disc.SetFS(fstest.MapFS{"SFX_PCM.BIN": &fstest.MapFile{Data: raw}})

	var bank Bank
	if err := bank.Load("SFX_PCM.BIN"); err != nil {
		t.Fatalf("bank.Load: %v", err)
	}

	busy := false
	var dispatched []halmcd.PCMChannel
	testPlayPCM = func(ch halmcd.PCMChannel) error {
		if busy {
			return halmcd.ErrIPCBusy
		}
		dispatched = append(dispatched, ch)
		return halmcd.PlayPCMAsync(ch)
	}

	// 1. First SFX dispatches immediately, then mailbox turns busy so 2nd & 3rd queue without dropping.
	bank.Play(0, 0, 0xE0, PanCenter)
	busy = true
	bank.Play(1, 1, 0xD0, PackPan(15, 3))
	bank.Play(2, 2, 0xC0, PackPan(3, 15))
	if bank.PlayCount() != 1 || bank.Pending() != 2 {
		t.Fatalf("after busy burst: playCount=%d pending=%d, want (1, 2)", bank.PlayCount(), bank.Pending())
	}

	// Step while still busy must preserve queue.
	bank.Step()
	if bank.Pending() != 2 || len(dispatched) != 1 {
		t.Fatalf("Step while busy altered state: pending=%d dispatched=%d", bank.Pending(), len(dispatched))
	}

	// Free mailbox: Step drains queued plays in exact FIFO order.
	busy = false
	bank.Step()
	if bank.Pending() != 0 || bank.PlayCount() != 3 || len(dispatched) != 3 {
		t.Fatalf("after Step drain: pending=%d playCount=%d dispatched=%d", bank.Pending(), bank.PlayCount(), len(dispatched))
	}
	if dispatched[1].Channel != 1 || dispatched[1].Env != 0xD0 || dispatched[2].Channel != 2 || dispatched[2].Env != 0xC0 {
		t.Fatalf("unexpected FIFO drain order: %+v", dispatched)
	}

	// 2. Ring wraparound past PlayQueueCap (8): enqueue 10 plays while busy -> oldest 2 evicted, newest 8 kept.
	dispatched = dispatched[:0]
	busy = true
	for i := uint8(0); i < 10; i++ {
		bank.Play(i&7, i, 0xA0+i, PanCenter)
	}
	if bank.Pending() != PlayQueueCap {
		t.Fatalf("Pending after 10 queued plays = %d, want %d", bank.Pending(), PlayQueueCap)
	}

	// Stop channels 2 and 3 (env 0xA2 and 0xA3) before draining; verify remaining 6 drain in FIFO order.
	bank.Stop((1 << 2) | (1 << 3))
	if bank.Pending() != 6 {
		t.Fatalf("Pending after Stop(ch 2|3) = %d, want 6", bank.Pending())
	}
	busy = false
	// Auto-flush on Play should drain the 6 pending items BEFORE dispatching the new play.
	bank.Play(7, 9, 0xFE, PanCenter)
	if bank.Pending() != 0 || len(dispatched) != 7 {
		t.Fatalf("after auto-flush Play: pending=%d dispatched=%d, want (0, 7)", bank.Pending(), len(dispatched))
	}
	wantEnvs := []uint8{0xA4, 0xA5, 0xA6, 0xA7, 0xA8, 0xA9, 0xFE}
	for i, want := range wantEnvs {
		if dispatched[i].Env != want {
			t.Fatalf("dispatched[%d].Env = 0x%02X, want 0x%02X", i, dispatched[i].Env, want)
		}
	}
}

func TestBankLoadLarge16SlotAndBounds(t *testing.T) {
	psg := ebitenhost.NewPSGSynth(44100)
	ym := ebitenhost.NewYM2612Synth(44100)
	mixer := ebitenhost.NewAudioMixer(psg, ym)
	ebitenhost.SetActiveAudioMixer(mixer)
	t.Cleanup(func() {
		ebitenhost.SetActiveAudioMixer(nil)
		disc.SetFS(nil)
	})

	buildSized16SlotBank := func(t *testing.T, targetBytes int) []byte {
		t.Helper()
		const stopPadBytes = 32
		totalWavePages := (targetBytes - HeaderPageBytes) / 256
		basePages := totalWavePages / MaxSlots
		extraSlots := totalWavePages % MaxSlots

		slots := make([]SlotInput, MaxSlots)
		for i := range slots {
			pages := basePages
			if i < extraSlots {
				pages++
			}
			samples := make([]int16, pages*256-stopPadBytes)
			for j := range samples {
				samples[j] = int16(((j+i)%16 - 8) * 1200)
			}
			slots[i] = SlotInput{Samples: samples}
		}
		raw, err := BuildBank(16000, slots)
		if err != nil {
			t.Fatalf("BuildBank(%d B): %v", targetBytes, err)
		}
		if len(raw) != targetBytes {
			t.Fatalf("BuildBank length = %d, want %d", len(raw), targetBytes)
		}
		return raw
	}

	// Regression: 65,024 B (Aether Vanguard SFX_PCM.BIN) and 65,280 B (MaxBankBytes)
	// both exceed disc.DefaultStageArenaCapacity (32 KB) and round to 65,536 B on sector allocation.
	for _, wantSize := range []int{65024, MaxBankBytes} {
		raw := buildSized16SlotBank(t, wantSize)
		disc.SetFS(fstest.MapFS{
			"SFX_PCM.BIN": &fstest.MapFile{Data: raw},
		})

		var bank Bank
		if err := bank.Load("SFX_PCM.BIN"); err != nil {
			t.Fatalf("bank.Load(%d B): %v", wantSize, err)
		}
		if !bank.Loaded() || bank.SlotCount() != MaxSlots {
			t.Fatalf("bank(%d B) state = (loaded=%v, slots=%d), want (true, %d)", wantSize, bank.Loaded(), bank.SlotCount(), MaxSlots)
		}
		for slot := uint8(0); slot < MaxSlots; slot++ {
			bank.Play(slot&7, slot, 0xE0, PanCenter)
		}
		bank.Step()
		if bank.Pending() != 0 || bank.PlayCount() != MaxSlots {
			t.Fatalf("bank(%d B) play state = (pending=%d, count=%d), want (0, %d)", wantSize, bank.Pending(), bank.PlayCount(), MaxSlots)
		}
		bank.Stop(0xFF)
	}

	// Oversized banks (> MaxBankBytes, both within and beyond 65,536 B) must return ErrBankTooLarge.
	for _, overSize := range []int{MaxBankBytes + 1, 65536 + 256} {
		oversized := make([]byte, overSize)
		copy(oversized[:4], "CPCM")
		oversized[4] = FormatVersion
		oversized[5] = 1
		disc.SetFS(fstest.MapFS{
			"BIG_PCM.BIN": &fstest.MapFile{Data: oversized},
		})

		var bank Bank
		if err := bank.Load("BIG_PCM.BIN"); !errors.Is(err, ErrBankTooLarge) {
			t.Fatalf("bank.Load(%d B) = %v, want %v", overSize, err, ErrBankTooLarge)
		}
		if bank.Loaded() {
			t.Fatalf("bank.Load(%d B) left Loaded() == true", overSize)
		}
	}

	// Missing file must return ErrLoadFailed, and short/truncated file must return ErrInvalidBank.
	disc.SetFS(fstest.MapFS{
		"SHORT.BIN": &fstest.MapFile{Data: []byte("CPCM")},
	})
	var bank Bank
	if err := bank.Load("MISSING.BIN"); !errors.Is(err, ErrLoadFailed) {
		t.Fatalf("bank.Load(MISSING.BIN) = %v, want %v", err, ErrLoadFailed)
	}
	if bank.Loaded() {
		t.Fatalf("bank.Load(MISSING.BIN) left Loaded() == true")
	}
	if err := bank.Load("SHORT.BIN"); !errors.Is(err, ErrInvalidBank) {
		t.Fatalf("bank.Load(SHORT.BIN) = %v, want %v", err, ErrInvalidBank)
	}
	if bank.Loaded() {
		t.Fatalf("bank.Load(SHORT.BIN) left Loaded() == true")
	}
}

func TestBankLoadFromBytesAndBounds(t *testing.T) {
	psg := ebitenhost.NewPSGSynth(44100)
	ym := ebitenhost.NewYM2612Synth(44100)
	mixer := ebitenhost.NewAudioMixer(psg, ym)
	ebitenhost.SetActiveAudioMixer(mixer)
	t.Cleanup(func() { ebitenhost.SetActiveAudioMixer(nil) })

	slots := make([]SlotInput, 4)
	for i := range slots {
		samples := make([]int16, 128+i*32)
		for j := range samples {
			samples[j] = int16(((j + i) % 16) * 700)
		}
		slots[i] = SlotInput{Samples: samples}
	}
	raw, err := BuildBank(16000, slots)
	if err != nil {
		t.Fatalf("BuildBank: %v", err)
	}

	var bank Bank
	if err := bank.LoadFromBytes(string(raw)); err != nil {
		t.Fatalf("LoadFromBytes: %v", err)
	}
	if !bank.Loaded() || bank.SlotCount() != 4 {
		t.Fatalf("bank state = (loaded=%v, slots=%d), want (true, 4)", bank.Loaded(), bank.SlotCount())
	}

	// Direct play dispatches immediately with zero queued triggers and no-op Step().
	for i := uint8(0); i < 4; i++ {
		bank.Play(i, i, 0xE0, PanForScreenX(int16(i)*80))
	}
	bank.Step()
	if bank.Pending() != 0 || bank.PlayCount() != 4 {
		t.Fatalf("after LoadFromBytes plays: pending=%d count=%d, want (0, 4)", bank.Pending(), bank.PlayCount())
	}
	bank.Stop(0x0F)

	// Truncated, corrupt magic, and oversized inputs must fail fast and clear Loaded().
	if err := bank.LoadFromBytes("CPCM"); !errors.Is(err, ErrInvalidBank) || bank.Loaded() {
		t.Fatalf("LoadFromBytes(short) = (%v, loaded=%v), want (ErrInvalidBank, false)", err, bank.Loaded())
	}
	badMagic := make([]byte, HeaderPageBytes)
	copy(badMagic[:4], "NOPE")
	if err := bank.LoadFromBytes(string(badMagic)); !errors.Is(err, ErrInvalidBank) || bank.Loaded() {
		t.Fatalf("LoadFromBytes(bad magic) = (%v, loaded=%v), want (ErrInvalidBank, false)", err, bank.Loaded())
	}
	oversized := make([]byte, MaxBankBytes+1)
	copy(oversized[:4], "CPCM")
	oversized[4] = FormatVersion
	oversized[5] = 1
	if err := bank.LoadFromBytes(string(oversized)); !errors.Is(err, ErrBankTooLarge) || bank.Loaded() {
		t.Fatalf("LoadFromBytes(oversized) = (%v, loaded=%v), want (ErrBankTooLarge, false)", err, bank.Loaded())
	}
}

func TestBankReloadSilencesActiveVoices(t *testing.T) {
	psg := ebitenhost.NewPSGSynth(44100)
	ym := ebitenhost.NewYM2612Synth(44100)
	mixer := ebitenhost.NewAudioMixer(psg, ym)
	ebitenhost.SetActiveAudioMixer(mixer)
	t.Cleanup(func() {
		ebitenhost.SetActiveAudioMixer(nil)
		disc.SetFS(nil)
	})

	makeToneBank := func(t *testing.T, amp int16) []byte {
		t.Helper()
		samples := make([]int16, 4096)
		for i := range samples {
			if (i & 8) == 0 {
				samples[i] = amp
			} else {
				samples[i] = -amp
			}
		}
		raw, err := BuildBank(16000, []SlotInput{{Samples: samples}})
		if err != nil {
			t.Fatalf("BuildBank: %v", err)
		}
		return raw
	}

	peakAbs := func(pcm []int16) int32 {
		var peak int32
		for _, s := range pcm {
			v := int32(s)
			if v < 0 {
				v = -v
			}
			if v > peak {
				peak = v
			}
		}
		return peak
	}

	rawA := makeToneBank(t, 28000)
	rawB := makeToneBank(t, 22000)
	disc.SetFS(fstest.MapFS{
		"BANK_A.BIN": &fstest.MapFile{Data: rawA},
		"BANK_B.BIN": &fstest.MapFile{Data: rawB},
	})

	var bank Bank
	buf := make([]int16, 1470) // ~1 NTSC frame of interleaved stereo 44.1 kHz

	// 1. Disc reload (Load): active voices from Bank A must silence cleanly when Bank B loads.
	if err := bank.Load("BANK_A.BIN"); err != nil {
		t.Fatalf("bank.Load(BANK_A.BIN): %v", err)
	}
	bank.Play(0, 0, 0xFF, PanCenter)
	bank.Play(3, 0, 0xFF, PanCenter)
	mixer.RenderPCM16(buf)
	if peak := peakAbs(buf); peak < 500 {
		t.Fatalf("expected active Bank A audio before reload, got peak=%d", peak)
	}

	if err := bank.Load("BANK_B.BIN"); err != nil {
		t.Fatalf("bank.Load(BANK_B.BIN): %v", err)
	}
	mixer.RenderPCM16(buf)
	if peak := peakAbs(buf); peak != 0 {
		t.Fatalf("stale PCM leaked after Load(BANK_B.BIN): peak=%d, want 0", peak)
	}

	// Playing from Bank B after reload must produce fresh audio immediately.
	bank.Play(1, 0, 0xFF, PanCenter)
	mixer.RenderPCM16(buf)
	if peak := peakAbs(buf); peak < 500 {
		t.Fatalf("expected active Bank B audio after reload, got peak=%d", peak)
	}

	// 2. Memory reload (LoadFromBytes): active voice from Bank B must silence cleanly when Bank A reloads.
	if err := bank.LoadFromBytes(string(rawA)); err != nil {
		t.Fatalf("bank.LoadFromBytes(rawA): %v", err)
	}
	mixer.RenderPCM16(buf)
	if peak := peakAbs(buf); peak != 0 {
		t.Fatalf("stale PCM leaked after LoadFromBytes(rawA): peak=%d, want 0", peak)
	}
}

func TestSub68KCompilePCMDriver(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(wd))
	modDir := t.TempDir()
	goMod := "module subpcmcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + repoRoot + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := "//go:build chibiten_md && chibiten_scd\n\npackage main\n\nfunc main() {}\n"
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(modDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	subSrc := `//go:build chibiten_scd_sub

package main

import "github.com/danicat/chibiten/audio/pcm"

var bank pcm.Bank

func main() {
	_ = bank.Load("SFX.PCM")
	_ = bank.LoadFromBytes("CPCM")
	bank.Play(0, 0, 0xE0, pcm.PanCenter)
	bank.PlayPanned(1, 0, 0xD0, 160)
	bank.Step()
	bank.Stop(0x03)
}
`
	if err := os.WriteFile(filepath.Join(subDir, "main.go"), []byte(subSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.Build(compiler.BuildConfig{
		Target:           compiler.TargetSegaCD,
		Dir:              modDir,
		Title:            "SUB PCM CHECK",
		SegaCDSubPackage: "./sub",
	}, "."); err != nil {
		t.Fatalf("Sub-68K compile audio/pcm failed:\n%v", err)
	}
}
