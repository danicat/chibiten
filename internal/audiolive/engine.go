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

// Package audiolive provides the realtime multi-track .cmml/.csb playback controller,
// hot-reload file watcher, WAV exporter, and interactive CLI live-coding player.
package audiolive

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"

	"github.com/danicat/chibiten/audio/csb"
	"github.com/danicat/chibiten/internal/cmml"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

const DefaultSampleRate = 44100

// ReloadKind describes how a live file edit was applied.
type ReloadKind int

const (
	ReloadUnchanged ReloadKind = iota
	ReloadPatchImmediate
	ReloadBarQueued
	ReloadErrorKeptPrevious
)

// ReloadEvent reports the outcome of a live ReloadFile call.
type ReloadEvent struct {
	Kind    ReloadKind
	Message string
}

// Snapshot is a thread-safe status snapshot for the CLI HUD or future UI side pane.
type Snapshot struct {
	FilePath    string
	Player      csb.PlayerStatus
	Sections    []string
	SFXNames    []string
	LastStatus  string
	LastError   string
	PeakLevelL  float32
	PeakLevelR  float32
}

type synthBridge struct {
	ym  *ebitenhost.YM2612Synth
	psg *ebitenhost.PSGSynth
}

func (b *synthBridge) YMWrite(part, reg, val uint8) {
	b.ym.WriteReg(part, reg, val)
}

func (b *synthBridge) PSGWrite(val uint8) {
	_ = b.psg.WriteByte(val)
}

// Controller manages a live, hot-reloadable .cmml/.csb session backed by Chibiten's
// real YM2612 and SN76489 synthesizers.
type Controller struct {
	mu         sync.Mutex
	sampleRate int
	filePath   string
	ym         *ebitenhost.YM2612Synth
	psg        *ebitenhost.PSGSynth
	player     *csb.Player
	compiled   *cmml.CompileResult

	ymScratch  []int16
	psgScratch []int16

	loopSecIdx int // -1 = full song, 0..N-1 = specific section
	lastStatus string
	lastError  string
	peakL      float32
	peakR      float32
}

// NewController constructs a live playback controller at sampleRate Hz (default 44100).
func NewController(sampleRate int) *Controller {
	if sampleRate <= 0 {
		sampleRate = DefaultSampleRate
	}
	ym := ebitenhost.NewYM2612Synth(sampleRate)
	psg := ebitenhost.NewPSGSynth(sampleRate)
	pl := csb.NewPlayer(&synthBridge{ym: ym, psg: psg}, sampleRate)
	return &Controller{
		sampleRate: sampleRate,
		ym:         ym,
		psg:        psg,
		player:     pl,
		loopSecIdx: -1,
		lastStatus: "ready",
	}
}

// LoadFile parses, validates, compiles, and begins playing path.
func (c *Controller) LoadFile(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	res, err := cmml.CompileFile(abs)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.filePath = abs
	c.compiled = res
	c.loopSecIdx = -1
	c.lastError = ""
	c.lastStatus = fmt.Sprintf("loaded %s (%d B .csb)", filepath.Base(abs), len(res.Raw))
	c.player.LoadBank(res.Bank, len(res.Raw))
	if len(res.Bank.Songs) > 0 {
		c.player.PlaySong(0)
	}
	return nil
}

// LoadString parses, compiles, and starts playback from an in-memory .cmml string.
func (c *Controller) LoadString(name, src string) error {
	res, err := cmml.CompileString(name, src)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.filePath = name
	c.compiled = res
	c.loopSecIdx = -1
	c.lastError = ""
	c.lastStatus = fmt.Sprintf("loaded %s (%d B .csb)", name, len(res.Raw))
	c.player.LoadBank(res.Bank, len(res.Raw))
	if len(res.Bank.Songs) > 0 {
		c.player.PlaySong(0)
	}
	return nil
}

// ReloadFile re-parses and hot-reloads the current file without interrupting playback.
// Patch-only edits apply immediately; pattern/arrangement edits swap cleanly on the next barline;
// syntax/timing errors keep the last valid bank playing while surfacing the exact diagnostic.
func (c *Controller) ReloadFile() ReloadEvent {
	c.mu.Lock()
	path := c.filePath
	c.mu.Unlock()
	if path == "" {
		return ReloadEvent{Kind: ReloadUnchanged}
	}
	res, err := cmml.CompileFile(path)
	return c.applyReload(res, err)
}

// ReloadString performs the same hot-reload logic from an in-memory .cmml string (useful for tests/UIs).
func (c *Controller) ReloadString(name, src string) ReloadEvent {
	res, err := cmml.CompileString(name, src)
	return c.applyReload(res, err)
}

func (c *Controller) applyReload(res *cmml.CompileResult, err error) ReloadEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.lastError = err.Error()
		c.lastStatus = "edit error (keeping last valid bank)"
		return ReloadEvent{Kind: ReloadErrorKeptPrevious, Message: err.Error()}
	}
	prev := c.compiled
	c.lastError = ""
	if prev != nil && res.PatchHash == prev.PatchHash && res.StructureHash == prev.StructureHash {
		return ReloadEvent{Kind: ReloadUnchanged}
	}
	c.compiled = res
	if prev != nil && res.StructureHash == prev.StructureHash && res.PatchHash != prev.PatchHash {
		c.player.HotSwapPatches(res.Bank, len(res.Raw))
		c.lastStatus = fmt.Sprintf("patch hot-swap (instant, %d B)", len(res.Raw))
		return ReloadEvent{Kind: ReloadPatchImmediate, Message: c.lastStatus}
	}
	songIdx := 0
	if len(res.Bank.Songs) == 0 {
		songIdx = -1
	}
	c.player.QueueBankSwap(res.Bank, len(res.Raw), songIdx)
	c.lastStatus = fmt.Sprintf("pattern swap queued for next bar (%d B)", len(res.Raw))
	return ReloadEvent{Kind: ReloadBarQueued, Message: c.lastStatus}
}

// ToggleMute flips mute on channel ch (0..5 FM1..6, 6..8 PSG1..3, 9 Noise/DAC).
func (c *Controller) ToggleMute(ch uint8) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.player.ToggleMute(ch)
}

// ToggleSolo toggles exclusive solo on channel ch (0..9).
func (c *Controller) ToggleSolo(ch uint8) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.player.ToggleSolo(ch)
}

// UnmuteAll restores all muted and soloed channels.
func (c *Controller) UnmuteAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.player.UnmuteAll()
	c.lastStatus = "all channels unmuted"
}

// StepSection jumps to the previous (dir < 0) or next (dir > 0) section on the next bar boundary.
func (c *Controller) StepSection(dir int) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.compiled == nil || len(c.compiled.Bank.Songs) == 0 {
		return ""
	}
	secs := c.compiled.Bank.Songs[0].Sections
	if len(secs) == 0 {
		return ""
	}
	curName := c.player.Status().SectionName
	idx := 0
	for i, s := range secs {
		if s.Name == curName {
			idx = i
			break
		}
	}
	nextIdx := (idx + dir + len(secs)) % len(secs)
	name := secs[nextIdx].Name
	if c.loopSecIdx >= 0 {
		c.loopSecIdx = nextIdx
		c.player.SetSectionLoop(name)
	}
	c.player.QueueSectionJump(name)
	c.lastStatus = fmt.Sprintf("jumping to section %q on next bar", name)
	return name
}

// ToggleCurrentSectionLoop toggles looping the currently playing section vs the full song.
func (c *Controller) ToggleCurrentSectionLoop() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.compiled == nil || len(c.compiled.Bank.Songs) == 0 {
		return ""
	}
	secs := c.compiled.Bank.Songs[0].Sections
	if len(secs) == 0 {
		return ""
	}
	if c.loopSecIdx >= 0 {
		c.loopSecIdx = -1
		c.player.SetSectionLoop("")
		c.lastStatus = "loop: full song"
		return ""
	}
	curName := c.player.Status().SectionName
	idx := 0
	for i, s := range secs {
		if s.Name == curName {
			idx = i
			break
		}
	}
	c.loopSecIdx = idx
	name := secs[idx].Name
	c.player.SetSectionLoop(name)
	c.lastStatus = fmt.Sprintf("looping section %q", name)
	return name
}

// CycleSectionLoop cycles through full-song loop and each named section in arrange.
func (c *Controller) CycleSectionLoop() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.compiled == nil || len(c.compiled.Bank.Songs) == 0 {
		return ""
	}
	secs := c.compiled.Bank.Songs[0].Sections
	if len(secs) == 0 {
		return ""
	}
	c.loopSecIdx++
	if c.loopSecIdx >= len(secs) {
		c.loopSecIdx = -1
		c.player.SetSectionLoop("")
		c.lastStatus = "loop: full song"
		return ""
	}
	name := secs[c.loopSecIdx].Name
	c.player.SetSectionLoop(name)
	c.player.QueueSectionJump(name)
	c.lastStatus = fmt.Sprintf("loop section: %s (next bar)", name)
	return name
}

// RestartSection jumps back to the start of the active section (or bar 1) on the next barline.
func (c *Controller) RestartSection() {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.player.Status()
	target := st.LoopSection
	if target == "" {
		target = st.SectionName
	}
	if target != "" {
		c.player.QueueSectionJump(target)
		c.lastStatus = fmt.Sprintf("restart %s (next bar)", target)
	}
}

// AdjustBPM shifts live BPM by delta (clamped to csb.MinBPM..csb.MaxBPM, 20..320 BPM).
func (c *Controller) AdjustBPM(delta int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.player.AdjustBPM(delta)
	st := c.player.Status()
	c.lastStatus = fmt.Sprintf("tempo: %d BPM (base %d)", st.BPM, st.BaseBPM)
}

// ResetBPM restores playback BPM to the song's authored base tempo.
func (c *Controller) ResetBPM() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.player.ResetBPM()
	c.lastStatus = fmt.Sprintf("tempo reset: %d BPM", c.player.Status().BPM)
}

// SetStatus records a status message displayed in the live HUD.
func (c *Controller) SetStatus(msg string) {
	c.mu.Lock()
	c.lastStatus = msg
	c.mu.Unlock()
}

// TogglePause pauses or resumes live playback.
func (c *Controller) TogglePause() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.player.TogglePause()
}

// TriggerSFX plays SFX index idx over the currently playing BGM.
func (c *Controller) TriggerSFX(idx int) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.compiled == nil || idx < 0 || idx >= len(c.compiled.SFXNames) {
		return "", false
	}
	ok := c.player.PlaySFX(idx)
	name := c.compiled.SFXNames[idx]
	if ok {
		c.lastStatus = fmt.Sprintf("SFX triggered: %s", name)
	}
	return name, ok
}

// TriggerSFXByName triggers an SFX cue by name.
func (c *Controller) TriggerSFXByName(name string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.compiled == nil {
		return false
	}
	for i, n := range c.compiled.SFXNames {
		if n == name {
			ok := c.player.PlaySFX(i)
			if ok {
				c.lastStatus = fmt.Sprintf("SFX triggered: %s", n)
			}
			return ok
		}
	}
	return false
}

// Compiled returns the latest successfully compiled bank result.
func (c *Controller) Compiled() *cmml.CompileResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.compiled
}

// Snapshot returns a thread-safe live telemetry snapshot.
func (c *Controller) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	snap := Snapshot{
		FilePath:   c.filePath,
		Player:     c.player.Status(),
		LastStatus: c.lastStatus,
		LastError:  c.lastError,
		PeakLevelL: c.peakL,
		PeakLevelR: c.peakR,
	}
	if c.compiled != nil {
		snap.SFXNames = append([]string(nil), c.compiled.SFXNames...)
		if len(c.compiled.Bank.Songs) > 0 {
			for _, sec := range c.compiled.Bank.Songs[0].Sections {
				snap.Sections = append(snap.Sections, sec.Name)
			}
		}
	}
	c.peakL *= 0.75
	c.peakR *= 0.75
	return snap
}

// RenderPCM16 renders exact sample-accurate stereo 16-bit PCM frames into dst (len must be even).
func (c *Controller) RenderPCM16(dst []int16) {
	frames := len(dst) / 2
	if frames <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	// Process in small 16-sample quantum blocks (0.36 ms) when PCM is active, or 64-sample blocks
	// (1.45 ms) otherwise, stepping Player per sample for sample-accurate DAC and tick timing.
	const blockMax = 32
	if len(c.ymScratch) < blockMax*2 {
		c.ymScratch = make([]int16, blockMax*2)
		c.psgScratch = make([]int16, blockMax*2)
	}

	pos := 0
	for pos < frames {
		// Step single samples while DAC is active for exact 11-14 kHz sample placement;
		// otherwise step up to 32 samples per synth render call.
		step := 1
		if !c.player.Status().DACActive {
			step = blockMax
			if pos+step > frames {
				step = frames - pos
			}
			// Limit step so at most 1 musical tick occurs per block.
			hz := c.player.TickHz()
			if hz > 0 {
				samplesPerTick := int(float64(c.sampleRate) / hz)
				if samplesPerTick > 0 && samplesPerTick < step {
					step = samplesPerTick
				}
			}
		}
		for s := 0; s < step; s++ {
			c.player.StepSample()
		}
		ymBuf := c.ymScratch[:step*2]
		psgBuf := c.psgScratch[:step*2]
		c.ym.RenderPCM16(ymBuf)
		c.psg.RenderPCM16(psgBuf)

		for i := 0; i < step; i++ {
			l := float64(ymBuf[i*2]) + float64(psgBuf[i*2])
			r := float64(ymBuf[i*2+1]) + float64(psgBuf[i*2+1])
			sl := softClipI16(l)
			sr := softClipI16(r)
			dst[(pos+i)*2] = sl
			dst[(pos+i)*2+1] = sr
			al := float32(math.Abs(float64(sl))) / 32768.0
			ar := float32(math.Abs(float64(sr))) / 32768.0
			if al > c.peakL {
				c.peakL = al
			}
			if ar > c.peakR {
				c.peakR = ar
			}
		}
		pos += step
	}
}

func softClipI16(x float64) int16 {
	norm := x / 32768.0
	const knee = 0.85
	a := math.Abs(norm)
	if a > knee {
		excess := (a - knee) / (1.0 - knee)
		shaped := knee + (1.0-knee)*math.Tanh(excess)
		if norm < 0 {
			norm = -shaped
		} else {
			norm = shaped
		}
	}
	v := math.Round(norm * 32767.0)
	if v > 32767 {
		return 32767
	}
	if v < -32768 {
		return -32768
	}
	return int16(v)
}

// StreamS16LE returns an io.Reader yielding 44.1 kHz stereo little-endian 16-bit PCM for oto/v3.
func (c *Controller) StreamS16LE() *PCMStream {
	return &PCMStream{ctrl: c}
}

// PCMStream implements io.Reader over Controller for realtime audio output.
type PCMStream struct {
	ctrl *Controller
	buf  []int16
}

func (s *PCMStream) Read(p []byte) (int, error) {
	// Ensure exact 4-byte stereo frame alignment.
	aligned := len(p) &^ 3
	if aligned == 0 {
		return 0, nil
	}
	samples := aligned / 2
	if len(s.buf) < samples {
		s.buf = make([]int16, samples)
	}
	dst := s.buf[:samples]
	s.ctrl.RenderPCM16(dst)
	for i, v := range dst {
		binary.LittleEndian.PutUint16(p[i*2:i*2+2], uint16(v))
	}
	return aligned, nil
}

// BakeCurrent writes the compiled .csb binary (and optional Go constants) to disk.
func (c *Controller) BakeCurrent(outCSB, outGo, goPkg string) error {
	res := c.Compiled()
	if res == nil {
		return fmt.Errorf("audiolive: no compiled bank loaded")
	}
	if err := os.MkdirAll(filepath.Dir(outCSB), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(outCSB, res.Raw, 0o644); err != nil {
		return err
	}
	if outGo != "" {
		if err := os.MkdirAll(filepath.Dir(outGo), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(outGo, []byte(res.EmitGoConstants(goPkg)), 0o644); err != nil {
			return err
		}
	}
	c.mu.Lock()
	c.lastStatus = fmt.Sprintf("baked %s (%d B)", filepath.Base(outCSB), len(res.Raw))
	c.mu.Unlock()
	return nil
}
