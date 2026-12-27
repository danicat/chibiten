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

package chibiten

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/internal/engine"
	"github.com/danicat/chibiten/internal/hal/md"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
)

var (
	_ ebitenhost.XGMDriver        = (*desktopDriver)(nil)
	_ ebitenhost.VDPAttachDriver  = (*desktopDriver)(nil)
	_ ebitenhost.DebugStatsDriver = (*desktopDriver)(nil)
)

type desktopBufferedTile struct {
	idx  uint16
	data [32]byte
}

type desktopBufferedCell struct {
	vramAddr uint16
	cell     uint16
}

type desktopBufferedDMA struct {
	dstTile   uint16
	srcStr    string
	srcBytes  []byte
	byteOff   uint32
	tileCount uint16
	isBytes   bool
}

type desktopBufferedMapOp struct {
	kind        uint8
	planeBase   uint16
	attr        uint16
	x           uint16
	y           uint16
	w           uint16
	h           uint16
	inc         uint16
	tiles       []uint16
	cellBarrier int
}

var (
	desktopVDP                *ebitenhost.VDPRenderer
	desktopOverflowTiles      []desktopBufferedTile
	desktopOverflowCells      []desktopBufferedCell
	desktopOverflowTileBulks  []pendingTileBulk
	desktopOverflowPlaneBulks []pendingPlaneBulk
	desktopOverflowDMAs       []desktopBufferedDMA
	desktopOverflowMapOps     []desktopBufferedMapOp
	desktopOverflowVRAMCopies []pendingVRAMCopy
	desktopOverflowVRAMFills  []pendingVRAMFill
	desktopIOVersion          uint8 = 0xA0
)

func attachDesktopVDP(vdp *ebitenhost.VDPRenderer) {
	desktopVDP = vdp
	desktopOverflowTiles = desktopOverflowTiles[:0]
	desktopOverflowCells = desktopOverflowCells[:0]
	desktopOverflowTileBulks = desktopOverflowTileBulks[:0]
	desktopOverflowPlaneBulks = desktopOverflowPlaneBulks[:0]
	desktopOverflowDMAs = desktopOverflowDMAs[:0]
	desktopOverflowMapOps = desktopOverflowMapOps[:0]
	desktopOverflowVRAMCopies = desktopOverflowVRAMCopies[:0]
	desktopOverflowVRAMFills = desktopOverflowVRAMFills[:0]
}

func inVBlankPlatform() bool {
	if desktopVDP == nil {
		return false
	}
	return (desktopVDP.StatusFlags() & md.VDPStatusVBlank) != 0
}

func scanlinePlatform() uint16 {
	if desktopVDP == nil {
		return 0
	}
	return desktopVDP.HVCounter() >> 8
}

func spriteCollisionPlatform() bool {
	if desktopVDP == nil {
		return false
	}
	return (desktopVDP.StatusFlags() & md.VDPStatusSpriteCollision) != 0
}

func spriteOverflowPlatform() bool {
	if desktopVDP == nil {
		return false
	}
	return (desktopVDP.StatusFlags() & md.VDPStatusSpriteOverflow) != 0
}

func ioVersionPlatform() uint8 {
	return desktopIOVersion
}

// SetDesktopRegion configures the simulated Mega Drive console region ($A10001) on desktop/test hosts.
func SetDesktopRegion(r Region) {
	switch r {
	case RegionJapan:
		desktopIOVersion = 0x20
	case RegionEurope:
		desktopIOVersion = 0xE0
	default:
		desktopIOVersion = 0xA0
	}
}

// UnrestrictedDesktop reports whether the opt-in commercial Steam/desktop hardware-limit
// bypass (CHIBITEN_UNRESTRICTED=1 or SetUnrestrictedDesktop(true)) is active.
// Defaults to false so desktop/WASM runs enforce Mega Drive / Sega CD limits.
func UnrestrictedDesktop() bool {
	return ebitenhost.UnrestrictedDesktop()
}

// SetUnrestrictedDesktop explicitly enables or disables the desktop hardware-limit bypass
// (7.2 KB VBlank DMA cap and single-laser CD-DA stop). Default is false.
func SetUnrestrictedDesktop(enabled bool) {
	ebitenhost.SetUnrestrictedDesktop(enabled)
}

// ResetUnrestrictedDesktop clears any explicit SetUnrestrictedDesktop override and
// restores CHIBITEN_UNRESTRICTED environment-variable detection.
func ResetUnrestrictedDesktop() {
	ebitenhost.ResetUnrestrictedDesktop()
}

func flushVRAMFillOverflow(s *Screen) {
	for i := uint8(0); i < vramFillQueueLen; i++ {
		desktopOverflowVRAMFills = append(desktopOverflowVRAMFills, vramFillQueue[i])
	}
	vramFillQueueLen = 0
}

func flushVRAMCopyOverflow(s *Screen) {
	for i := uint8(0); i < vramCopyQueueLen; i++ {
		desktopOverflowVRAMCopies = append(desktopOverflowVRAMCopies, vramCopyQueue[i])
	}
	vramCopyQueueLen = 0
}

type desktopDriver struct {
	game      Game
	frameGame FrameGame
	screen    Screen
	psg       *ebitenhost.PSGSynth
}

func (d *desktopDriver) AttachVDP(vdp *ebitenhost.VDPRenderer) {
	desktopVDP = vdp
}

func (d *desktopDriver) SyncInput(p0, p1 uint16, p0Six, p0Conn, p1Six, p1Conn bool) {
	engine.UpdatePadFrame(0, p0, p0Six, p0Conn)
	engine.UpdatePadFrame(1, p1, p1Six, p1Conn)
}

func (d *desktopDriver) Update() error {
	if d.frameGame != nil {
		d.screen.beginFrame()
		if err := d.frameGame.Step(&d.screen); err != nil {
			return err
		}
		if !d.screen.committed || d.screen.hasDirty() {
			flushScreen(&d.screen)
			d.screen.committed = true
		}
		return nil
	}
	return d.game.Update()
}

func (d *desktopDriver) Draw(vdp *ebitenhost.VDPRenderer) {
	desktopVDP = vdp
	if d.frameGame != nil {
		return
	}
	d.screen.beginFrame()
	d.game.Draw(&d.screen)
	if !d.screen.committed || d.screen.hasDirty() {
		flushScreen(&d.screen)
		d.screen.committed = true
	}
}

func (d *desktopDriver) Layout(outsideWidth, outsideHeight int) (int, int) {
	if d.frameGame != nil {
		return d.frameGame.Layout(outsideWidth, outsideHeight)
	}
	return d.game.Layout(outsideWidth, outsideHeight)
}

func (d *desktopDriver) SyncAudio(psg *ebitenhost.PSGSynth) {
	d.psg = psg
	engine.SyncAudioDesktop(psg)
}

func (d *desktopDriver) SyncYM2612(ym *ebitenhost.YM2612Synth) {
	engine.SyncYM2612Desktop(ym, d.psg)
}

func (d *desktopDriver) SyncXGM(xgm *ebitenhost.XGMPlayer) {
	engine.SyncXGMDesktop(xgm)
}

func (d *desktopDriver) DebugStats() ebitenhost.DebugStats {
	budget := d.screen.dmaBudgetBytes
	if budget == 0 && !ebitenhost.UnrestrictedDesktop() {
		hwCap := uint32(DefaultNTSCVBlankDMABytes) + uint32(d.screen.extVBlankLines)*uint32(ExtVBlankBytesPerLine)
		if hwCap > 0xFFFF {
			hwCap = 0xFFFF
		}
		budget = uint16(hwCap)
	}
	return ebitenhost.DebugStats{
		LastFrameDMABytes: d.screen.LastFrameDMABytes(),
		PendingDMABytes:   d.screen.PendingDMABytes(),
		DMABudget:         budget,
	}
}

// Run launches the game on the desktop Ebitengine VDP host simulator.
func Run(g Game) error {
	return runDesktopWithSRAM(g, engine.ResetDefaultDesktopSRAM())
}

// RunWithSRAMFile launches the game on the desktop Ebitengine host simulator with
// battery SRAM loaded from and committed atomically to sramPath.
func RunWithSRAMFile(g Game, sramPath string) error {
	if g == nil {
		panic("chibiten: Game must not be nil")
	}
	if strings.TrimSpace(sramPath) == "" {
		return fmt.Errorf("chibiten: SRAM file path must not be empty")
	}
	state := engine.NewDesktopSRAMState(sramPath)
	if err := state.LoadFromFile(); err != nil {
		return err
	}
	err := runDesktopWithSRAM(g, state)
	if state.Dirty() {
		if flushErr := state.FlushToFile(); flushErr != nil && err == nil {
			return flushErr
		}
	}
	return err
}

// RunFrame launches a single-pass FrameGame on the desktop Ebitengine VDP host simulator.
func RunFrame(g FrameGame) error {
	return runDesktopFrameWithSRAM(g, engine.ResetDefaultDesktopSRAM())
}

// RunFrameWithSRAMFile launches a single-pass FrameGame on the desktop Ebitengine host simulator
// with battery SRAM loaded from and committed atomically to sramPath.
func RunFrameWithSRAMFile(g FrameGame, sramPath string) error {
	if g == nil {
		panic("chibiten: FrameGame must not be nil")
	}
	if strings.TrimSpace(sramPath) == "" {
		return fmt.Errorf("chibiten: SRAM file path must not be empty")
	}
	state := engine.NewDesktopSRAMState(sramPath)
	if err := state.LoadFromFile(); err != nil {
		return err
	}
	err := runDesktopFrameWithSRAM(g, state)
	if state.Dirty() {
		if flushErr := state.FlushToFile(); flushErr != nil && err == nil {
			return flushErr
		}
	}
	return err
}

func runDesktopWithSRAM(g Game, sram *engine.DesktopSRAMState) error {
	if g == nil {
		panic("chibiten: Game must not be nil")
	}
	return runDesktopDriverWithSRAM(&desktopDriver{game: g}, sram)
}

func runDesktopFrameWithSRAM(g FrameGame, sram *engine.DesktopSRAMState) error {
	if g == nil {
		panic("chibiten: FrameGame must not be nil")
	}
	return runDesktopDriverWithSRAM(&desktopDriver{frameGame: g}, sram)
}

func runDesktopDriverWithSRAM(d *desktopDriver, sram *engine.DesktopSRAMState) error {
	engine.ResetPadsState()
	engine.ResetAudioState()
	engine.ResetRawAudioState()
	engine.ResetXGMDesktop()
	attachDesktopVDP(nil)
	engine.SetActiveDesktopSRAM(sram)
	d.screen.resetAll()
	return ebitenhost.Run(d)
}

// HeadlessHost runs a Chibiten Game frame-by-frame against VDPRenderer, PSGSynth,
// YM2612Synth, and XGMPlayer without opening an Ebitengine OS window (available on !chibiten_md builds for tests).
type HeadlessHost struct {
	driver        *desktopDriver
	sram          *engine.DesktopSRAMState
	skipAudioStep bool
	skipVideoStep bool
	VDP           *ebitenhost.VDPRenderer
	PSG           *ebitenhost.PSGSynth
	YM            *ebitenhost.YM2612Synth
	XGM           *ebitenhost.XGMPlayer
	Audio         *ebitenhost.AudioMixer
}

// SetAudioSynthesis toggles per-frame 44.1 kHz software FM/PSG/PCM synthesis during Step.
// Audio synthesis defaults to true; disabling it speeds up gameplay and VDP tests that do
// not inspect synthesized PCM output (StepWithAudio always synthesizes).
func (h *HeadlessHost) SetAudioSynthesis(enabled bool) {
	h.skipAudioStep = !enabled
}

// SetVideoRender toggles per-frame 320x224 RGBA software rasterization (VDP.RenderFrame)
// during Step. Video rendering defaults to true; disabling it keeps all VDP VRAM/CRAM/SAT
// and VBlank spill accounting live while skipping pixel rasterization until the caller
// invokes h.VDP.RenderFrame() on frames whose FrameRGBA pixels are inspected.
func (h *HeadlessHost) SetVideoRender(enabled bool) {
	h.skipVideoStep = !enabled
}

// NewHeadlessHost initializes a headless desktop simulator host for g with clean zeroed SRAM.
func NewHeadlessHost(g Game) *HeadlessHost {
	return newHeadlessHostWithSRAM(g, engine.NewDesktopSRAMState(""))
}

// NewHeadlessHostWithSRAMFile initializes a headless desktop simulator host backed by sramPath.
func NewHeadlessHostWithSRAMFile(g Game, sramPath string) (*HeadlessHost, error) {
	if g == nil {
		panic("chibiten: Game must not be nil")
	}
	if strings.TrimSpace(sramPath) == "" {
		return nil, fmt.Errorf("chibiten: SRAM file path must not be empty")
	}
	state := engine.NewDesktopSRAMState(sramPath)
	if err := state.LoadFromFile(); err != nil {
		return nil, err
	}
	return newHeadlessHostWithSRAM(g, state), nil
}

func newHeadlessHostWithSRAM(g Game, sram *engine.DesktopSRAMState) *HeadlessHost {
	if g == nil {
		panic("chibiten: Game must not be nil")
	}
	return newHeadlessHostDriverWithSRAM(&desktopDriver{game: g}, sram, func() {
		_, _ = g.Layout(ebitenhost.ScreenWidth, ebitenhost.ScreenHeight)
	})
}

// NewHeadlessHostFrame initializes a headless desktop simulator host for a single-pass FrameGame.
func NewHeadlessHostFrame(g FrameGame) *HeadlessHost {
	return newHeadlessHostFrameWithSRAM(g, engine.NewDesktopSRAMState(""))
}

// NewHeadlessHostFrameWithSRAMFile initializes a headless FrameGame host backed by sramPath.
func NewHeadlessHostFrameWithSRAMFile(g FrameGame, sramPath string) (*HeadlessHost, error) {
	if g == nil {
		panic("chibiten: FrameGame must not be nil")
	}
	if strings.TrimSpace(sramPath) == "" {
		return nil, fmt.Errorf("chibiten: SRAM file path must not be empty")
	}
	state := engine.NewDesktopSRAMState(sramPath)
	if err := state.LoadFromFile(); err != nil {
		return nil, err
	}
	return newHeadlessHostFrameWithSRAM(g, state), nil
}

func newHeadlessHostFrameWithSRAM(g FrameGame, sram *engine.DesktopSRAMState) *HeadlessHost {
	if g == nil {
		panic("chibiten: FrameGame must not be nil")
	}
	return newHeadlessHostDriverWithSRAM(&desktopDriver{frameGame: g}, sram, func() {
		_, _ = g.Layout(ebitenhost.ScreenWidth, ebitenhost.ScreenHeight)
	})
}

func newHeadlessHostDriverWithSRAM(drv *desktopDriver, sram *engine.DesktopSRAMState, layoutFn func()) *HeadlessHost {
	engine.ResetPadsState()
	engine.ResetAudioState()
	engine.ResetRawAudioState()
	engine.ResetXGMDesktop()
	engine.SetActiveDesktopSRAM(sram)
	vdp := ebitenhost.NewVDPRenderer()
	psg := ebitenhost.NewPSGSynth(44100)
	ym := ebitenhost.NewYM2612Synth(44100)
	xgm := ebitenhost.NewXGMPlayer(psg, ym)
	mixer := ebitenhost.NewAudioMixer(psg, ym)
	mixer.SetXGM(xgm)
	ebitenhost.SetActiveAudioMixer(mixer)
	attachDesktopVDP(vdp)
	drv.screen.resetAll()
	layoutFn()
	return &HeadlessHost{
		driver: drv,
		sram:   sram,
		VDP:    vdp,
		PSG:    psg,
		YM:     ym,
		XGM:    xgm,
		Audio:  mixer,
	}
}

// Step advances the game by one simulated 60 Hz frame with player 1 and 2 button masks.
func (h *HeadlessHost) Step(p0, p1 input.Button) error {
	engine.SetActiveDesktopSRAM(h.sram)
	ebitenhost.SetActiveAudioMixer(h.Audio)
	desktopVDP = h.VDP
	h.driver.SyncInput(uint16(p0), uint16(p1), true, true, false, false)
	if err := h.driver.Update(); err != nil {
		return err
	}
	h.driver.SyncAudio(h.PSG)
	h.driver.SyncYM2612(h.YM)
	h.driver.SyncXGM(h.XGM)
	if !h.skipAudioStep {
		h.Audio.StepFrame()
	}
	h.driver.Draw(h.VDP)
	if !h.skipVideoStep {
		h.VDP.RenderFrame()
	}
	return nil
}

// StepWithAudio advances one 60 Hz simulation frame and fills pcm16 with that exact frame's
// interleaved stereo 44100 Hz PCM samples (h.Audio.SamplesPerFrame()*2 int16 values) with zero ring drift.
func (h *HeadlessHost) StepWithAudio(p0, p1 input.Button, pcm16 []int16) error {
	engine.SetActiveDesktopSRAM(h.sram)
	ebitenhost.SetActiveAudioMixer(h.Audio)
	desktopVDP = h.VDP
	h.driver.SyncInput(uint16(p0), uint16(p1), true, true, false, false)
	if err := h.driver.Update(); err != nil {
		return err
	}
	h.driver.SyncAudio(h.PSG)
	h.driver.SyncYM2612(h.YM)
	h.driver.SyncXGM(h.XGM)
	h.Audio.RenderPCM16(pcm16)
	h.driver.Draw(h.VDP)
	if !h.skipVideoStep {
		h.VDP.RenderFrame()
	}
	return nil
}

func (h *HeadlessHost) renderAudioSamplesErr(numFrames int) ([]int16, error) {
	if numFrames <= 0 {
		return nil, fmt.Errorf("chibiten: numFrames must be > 0, got %d", numFrames)
	}
	engine.SetActiveDesktopSRAM(h.sram)
	ebitenhost.SetActiveAudioMixer(h.Audio)
	frameLen := h.Audio.SamplesPerFrame() * 2
	out := make([]int16, numFrames*frameLen)
	for f := 0; f < numFrames; f++ {
		h.driver.SyncInput(0, 0, true, true, false, false)
		if err := h.driver.Update(); err != nil {
			return nil, err
		}
		h.driver.SyncAudio(h.PSG)
		h.driver.SyncYM2612(h.YM)
		h.driver.SyncXGM(h.XGM)
		h.Audio.RenderPCM16(out[f*frameLen : (f+1)*frameLen])
	}
	return out, nil
}

// RenderAudioSamples advances numFrames 60 Hz simulation frames and returns interleaved
// stereo 16-bit 44100 Hz PCM samples (L, R pairs) mixing YM2612 FM, SN76489 PSG, and XGM PCM.
func (h *HeadlessHost) RenderAudioSamples(numFrames int) []int16 {
	samples, err := h.renderAudioSamplesErr(numFrames)
	if err != nil {
		panic(err)
	}
	return samples
}

// WriteWAV renders numFrames of stereo 44100 Hz 16-bit PCM audio and writes a standard RIFF WAV file to path.
func (h *HeadlessHost) WriteWAV(path string, numFrames int) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("chibiten: WAV path must not be empty")
	}
	samples, err := h.renderAudioSamplesErr(numFrames)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("chibiten: create WAV directory %q: %w", dir, err)
		}
	}

	dataBytes := uint32(len(samples) * 2)
	buf := make([]byte, 44+len(samples)*2)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], 36+dataBytes)
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], 2)
	binary.LittleEndian.PutUint32(buf[24:28], 44100)
	binary.LittleEndian.PutUint32(buf[28:32], 44100*4)
	binary.LittleEndian.PutUint16(buf[32:34], 4)
	binary.LittleEndian.PutUint16(buf[34:36], 16)
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], dataBytes)
	for i, s := range samples {
		binary.LittleEndian.PutUint16(buf[44+i*2:46+i*2], uint16(s))
	}

	if err := os.WriteFile(path, buf, 0o644); err != nil {
		return fmt.Errorf("chibiten: write WAV %q: %w", path, err)
	}
	return nil
}

// SRAMBytes returns a copy of this host's battery SRAM image for reset/reload tests.
func (h *HeadlessHost) SRAMBytes() []byte {
	return h.sram.Snapshot()
}

// LoadSRAMBytes replaces this host's battery SRAM image with data (panicking if len(data) > md.SRAMSize).
func (h *HeadlessHost) LoadSRAMBytes(data []byte) {
	h.sram.LoadBytes(data)
	engine.SetActiveDesktopSRAM(h.sram)
}

func flushTileOverflow(s *Screen) {
	for i := uint16(0); i < tileQueueLen; i++ {
		desktopOverflowTiles = append(desktopOverflowTiles, desktopBufferedTile{
			idx:  tileQueue[i].idx,
			data: tileQueue[i].data,
		})
	}
	tileQueueLen = 0
}

func flushCellOverflow(s *Screen) {
	if s.mapOpQueueLen > 0 {
		flushMapOpOverflow(s)
	}
	for i := uint16(0); i < s.cellQueueLen; i++ {
		desktopOverflowCells = append(desktopOverflowCells, desktopBufferedCell{
			vramAddr: s.cellQueue[i].vramAddr,
			cell:     s.cellQueue[i].cell,
		})
	}
	s.cellQueueLen = 0
}

func flushTileBulkOverflow(s *Screen) {
	for i := uint8(0); i < s.tileBulkQueueLen; i++ {
		desktopOverflowTileBulks = append(desktopOverflowTileBulks, s.tileBulkQueue[i])
		s.tileBulkQueue[i].tileBytes = ""
	}
	s.tileBulkQueueLen = 0
}

func flushPlaneBulkOverflow(s *Screen) {
	for i := uint8(0); i < s.planeBulkQueueLen; i++ {
		desktopOverflowPlaneBulks = append(desktopOverflowPlaneBulks, s.planeBulkQueue[i])
		s.planeBulkQueue[i].planeBytes = ""
	}
	s.planeBulkQueueLen = 0
}

func flushDMAOverflow(s *Screen) {
	for i := uint8(0); i < s.dmaQueueLen; i++ {
		e := s.dmaQueue[i]
		desktopOverflowDMAs = append(desktopOverflowDMAs, desktopBufferedDMA{
			dstTile:   e.dstTile,
			srcStr:    e.srcStr,
			byteOff:   e.byteOff,
			tileCount: e.tileCount,
			isBytes:   false,
		})
		s.dmaQueue[i].srcStr = ""
	}
	s.dmaQueueLen = 0
}

func flushDMABytesOverflow(s *Screen) {
	for i := uint8(0); i < dmaBytesQueueLen; i++ {
		e := dmaBytesQueue[i]
		var cp []byte
		if len(e.srcBytes) > 0 {
			cp = make([]byte, len(e.srcBytes))
			copy(cp, e.srcBytes)
		}
		desktopOverflowDMAs = append(desktopOverflowDMAs, desktopBufferedDMA{
			dstTile:   e.dstTile,
			srcBytes:  cp,
			tileCount: e.tileCount,
			isBytes:   true,
		})
		dmaBytesQueue[i].srcBytes = nil
	}
	dmaBytesQueueLen = 0
}

func pendingOverflowDMABytesPlatform() uint32 {
	var total uint32
	for _, e := range desktopOverflowDMAs {
		total += uint32(e.tileCount) * uint32(md.TileBytes)
	}
	return total
}

func estimateVBlankOverheadPlatform(s *Screen) uint32 {
	return estimateDesktopVBlankOverhead(s)
}

func flushDMAImmediate(s *Screen) {
	vdp := desktopVDP
	if vdp != nil {
		if s.vramLayoutDirty || s.planeSizeDirty || s.displayModeDirty {
			flushDesktopLayout(vdp, s)
		}
		for _, e := range desktopOverflowDMAs {
			flushOneDMADesktop(vdp, e.dstTile, e.srcStr, e.srcBytes, e.byteOff, e.tileCount, e.isBytes)
			s.lastFrameDMABytes += uint32(e.tileCount) * uint32(md.TileBytes)
		}
		for i := uint8(0); i < s.dmaQueueLen; i++ {
			e := s.dmaQueue[i]
			flushOneDMADesktop(vdp, e.dstTile, e.srcStr, nil, e.byteOff, e.tileCount, false)
			s.lastFrameDMABytes += uint32(e.tileCount) * uint32(md.TileBytes)
		}
		if dmaBytesUsed {
			for i := uint8(0); i < dmaBytesQueueLen; i++ {
				e := dmaBytesQueue[i]
				flushOneDMADesktop(vdp, e.dstTile, "", e.srcBytes, 0, e.tileCount, true)
				s.lastFrameDMABytes += uint32(e.tileCount) * uint32(md.TileBytes)
			}
		}
	}
	desktopOverflowDMAs = desktopOverflowDMAs[:0]
	for i := uint8(0); i < s.dmaQueueLen; i++ {
		s.dmaQueue[i].srcStr = ""
	}
	s.dmaQueueLen = 0
	if dmaBytesUsed {
		for i := uint8(0); i < dmaBytesQueueLen; i++ {
			dmaBytesQueue[i].srcBytes = nil
		}
		dmaBytesQueueLen = 0
	}
}

func flushOneDMADesktop(vdp *ebitenhost.VDPRenderer, dstTile uint16, srcStr string, srcBytes []byte, byteOff uint32, tileCount uint16, isBytes bool) {
	if isBytes {
		vdp.LoadRawTiles(dstTile, srcBytes, tileCount)
		return
	}
	end := int(byteOff) + int(tileCount)*int(md.TileBytes)
	vdp.LoadTilesBulk(dstTile, srcStr[byteOff:end])
}

func flushMapOpOverflow(s *Screen) {
	baseCellIdx := len(desktopOverflowCells)
	for i := uint8(0); i < s.mapOpQueueLen; i++ {
		op := s.mapOpQueue[i]
		var tiles []uint16
		if op.count > 0 {
			tiles = make([]uint16, op.count)
			copy(tiles, s.mapTileData[op.dataOff:op.dataOff+op.count])
		}
		desktopOverflowMapOps = append(desktopOverflowMapOps, desktopBufferedMapOp{
			kind:        op.kind,
			planeBase:   op.planeBase,
			attr:        op.attr,
			x:           uint16(op.x),
			y:           uint16(op.y),
			w:           uint16(op.w),
			h:           uint16(op.h),
			inc:         op.inc,
			tiles:       tiles,
			cellBarrier: baseCellIdx + int(op.cellBarrier),
		})
	}
	s.mapOpQueueLen = 0
	s.mapTileLen = 0
}

func flushDesktopCellsRange(vdp *ebitenhost.VDPRenderer, s *Screen, ovfCells, from, to int) {
	for i := from; i < to; i++ {
		if i < ovfCells {
			c := desktopOverflowCells[i]
			vdp.WritePlaneCellAddr(c.vramAddr, c.cell)
		} else {
			c := s.cellQueue[i-ovfCells]
			vdp.WritePlaneCellAddr(c.vramAddr, c.cell)
		}
	}
}

func flushDesktopLayout(vdp *ebitenhost.VDPRenderer, s *Screen) {
	if s.vramLayoutDirty && (s.displayModeDirty || s.planeSizeDirty) {
		vdp.SetVRAMConfig(
			s.activePlaneA(),
			s.activePlaneB(),
			s.activePlaneW(),
			s.activeSAT(),
			s.activeHScroll(),
			int(s.activePlaneWidth()),
			int(s.activePlaneHeight()),
			s.h32Mode,
			s.interlace2,
		)
	} else {
		if s.displayModeDirty && s.h32Mode {
			vdp.SetDisplayMode(s.h32Mode, s.interlace2)
		}
		if s.planeSizeDirty && s.activePlaneBytes() <= uint32(vdp.PlaneWidth*vdp.PlaneHeight*2) {
			vdp.SetPlaneSize(int(s.activePlaneWidth()), int(s.activePlaneHeight()))
		}
		if s.vramLayoutDirty {
			vdp.SetVRAMLayout(s.activePlaneA(), s.activePlaneB(), s.activePlaneW(), s.activeSAT(), s.activeHScroll())
		}
		if s.displayModeDirty {
			vdp.SetDisplayMode(s.h32Mode, s.interlace2)
		}
		if s.planeSizeDirty {
			vdp.SetPlaneSize(int(s.activePlaneWidth()), int(s.activePlaneHeight()))
		}
	}
	s.vramLayoutDirty = false
	s.planeSizeDirty = false
	s.displayModeDirty = false
}

func flushDesktopMapAndCells(vdp *ebitenhost.VDPRenderer, s *Screen) {
	ovfCells := len(desktopOverflowCells)
	totalCells := ovfCells + int(s.cellQueueLen)
	cellCursor := 0
	for _, op := range desktopOverflowMapOps {
		barrier := op.cellBarrier
		if barrier > totalCells {
			barrier = totalCells
		}
		if barrier > cellCursor {
			flushDesktopCellsRange(vdp, s, ovfCells, cellCursor, barrier)
			cellCursor = barrier
		}
		switch op.kind {
		case mapOpFillRect:
			vdp.VDPMapFillRect(op.planeBase, op.attr, op.x, op.y, op.w, op.h, op.inc)
		case mapOpHLine:
			vdp.VDPMapHLine(op.planeBase, op.tiles, op.x, op.y, uint16(len(op.tiles)))
		case mapOpVLine:
			vdp.VDPMapVLine(op.planeBase, op.tiles, op.x, op.y, uint16(len(op.tiles)))
		}
	}
	for i := uint8(0); i < s.mapOpQueueLen; i++ {
		op := s.mapOpQueue[i]
		barrier := ovfCells + int(op.cellBarrier)
		if barrier > totalCells {
			barrier = totalCells
		}
		if barrier > cellCursor {
			flushDesktopCellsRange(vdp, s, ovfCells, cellCursor, barrier)
			cellCursor = barrier
		}
		switch op.kind {
		case mapOpFillRect:
			vdp.VDPMapFillRect(op.planeBase, op.attr, uint16(op.x), uint16(op.y), uint16(op.w), uint16(op.h), op.inc)
		case mapOpHLine:
			vdp.VDPMapHLine(op.planeBase, s.mapTileData[op.dataOff:op.dataOff+op.count], uint16(op.x), uint16(op.y), op.count)
		case mapOpVLine:
			vdp.VDPMapVLine(op.planeBase, s.mapTileData[op.dataOff:op.dataOff+op.count], uint16(op.x), uint16(op.y), op.count)
		}
	}
	if cellCursor < totalCells {
		flushDesktopCellsRange(vdp, s, ovfCells, cellCursor, totalCells)
	}
	desktopOverflowMapOps = desktopOverflowMapOps[:0]
	s.mapOpQueueLen = 0
	s.mapTileLen = 0
	desktopOverflowCells = desktopOverflowCells[:0]
	s.cellQueueLen = 0
}

func loadPlaneBytesDMAPlatform(s *Screen, planeBase uint16, planeBytes []byte) {
	vdp := desktopVDP
	if vdp == nil {
		if s.planeBulkQueueLen >= uint8(len(s.planeBulkQueue)) {
			flushPlaneBulkOverflow(s)
		}
		s.planeBulkQueue[s.planeBulkQueueLen] = pendingPlaneBulk{
			planeBase:  planeBase,
			planeBytes: string(planeBytes),
		}
		s.planeBulkQueueLen++
		return
	}
	flushDesktopLayout(vdp, s)
	for _, op := range desktopOverflowVRAMFills {
		vdp.FillVRAM(op.dstVRAM, op.fillByte, op.byteCount)
	}
	for i := uint8(0); i < vramFillQueueLen; i++ {
		op := vramFillQueue[i]
		vdp.FillVRAM(op.dstVRAM, op.fillByte, op.byteCount)
	}
	desktopOverflowVRAMFills = desktopOverflowVRAMFills[:0]
	vramFillQueueLen = 0

	for _, op := range desktopOverflowVRAMCopies {
		vdp.CopyVRAMToVRAM(op.srcVRAM, op.dstVRAM, op.byteCount)
	}
	for i := uint8(0); i < vramCopyQueueLen; i++ {
		op := vramCopyQueue[i]
		vdp.CopyVRAMToVRAM(op.srcVRAM, op.dstVRAM, op.byteCount)
	}
	desktopOverflowVRAMCopies = desktopOverflowVRAMCopies[:0]
	vramCopyQueueLen = 0

	for _, b := range desktopOverflowPlaneBulks {
		vdp.LoadPlaneBulk(b.planeBase, b.planeBytes)
	}
	for i := uint8(0); i < s.planeBulkQueueLen; i++ {
		b := s.planeBulkQueue[i]
		vdp.LoadPlaneBulk(b.planeBase, b.planeBytes)
		s.planeBulkQueue[i].planeBytes = ""
	}
	desktopOverflowPlaneBulks = desktopOverflowPlaneBulks[:0]
	s.planeBulkQueueLen = 0

	flushDesktopMapAndCells(vdp, s)
	vdp.LoadPlaneBulk(planeBase, string(planeBytes))
}

func estimateDesktopVBlankOverhead(s *Screen) uint32 {
	var total uint32
	if s.cramDirtyMask[0] == 0xFFFF && s.cramDirtyMask[1] == 0xFFFF && s.cramDirtyMask[2] == 0xFFFF && s.cramDirtyMask[3] == 0xFFFF {
		total += uint32(md.CRAMBytes)
	} else {
		for pal := uint8(0); pal < md.CRAMPalettes; pal++ {
			mask := s.cramDirtyMask[pal]
			if mask == 0 {
				continue
			}
			if mask == 0xFFFF {
				total += uint32(md.ColorsPerPalette) * 2
			} else {
				for idx := uint8(0); idx < md.ColorsPerPalette; idx++ {
					if (mask & (uint16(1) << idx)) != 0 {
						total += 2
					}
				}
			}
		}
	}
	if s.satDirty {
		if s.satMaxPlusOne == 0 {
			total += 8
		} else {
			total += uint32(s.satMaxPlusOne) * 8
		}
	}
	if s.scrollDirty {
		hMode, vMode := s.effectiveScrollModes()
		switch hMode {
		case HScrollLine:
			total += uint32(md.ScreenHeight) * 4
		case HScrollCell:
			total += uint32(md.ScreenCellRows) * 4
		default:
			total += 4
		}
		if vMode == VScroll2Tile {
			total += uint32(md.VScrollColumns) * 4
		} else {
			total += 4
		}
	}
	for _, op := range desktopOverflowVRAMFills {
		total += uint32(op.byteCount)
	}
	for i := uint8(0); i < vramFillQueueLen; i++ {
		total += uint32(vramFillQueue[i].byteCount)
	}
	for _, b := range desktopOverflowTileBulks {
		total += uint32(len(b.tileBytes))
	}
	for i := uint8(0); i < s.tileBulkQueueLen; i++ {
		total += uint32(len(s.tileBulkQueue[i].tileBytes))
	}
	total += uint32(len(desktopOverflowTiles)+int(tileQueueLen)) * uint32(md.TileBytes)
	for _, op := range desktopOverflowVRAMCopies {
		total += uint32(op.byteCount)
	}
	for i := uint8(0); i < vramCopyQueueLen; i++ {
		total += uint32(vramCopyQueue[i].byteCount)
	}
	for _, b := range desktopOverflowPlaneBulks {
		total += uint32(len(b.planeBytes))
	}
	for i := uint8(0); i < s.planeBulkQueueLen; i++ {
		total += uint32(len(s.planeBulkQueue[i].planeBytes))
	}
	for _, op := range desktopOverflowMapOps {
		switch op.kind {
		case mapOpFillRect:
			total += uint32(op.w) * uint32(op.h) * 2
		case mapOpHLine, mapOpVLine:
			total += uint32(len(op.tiles)) * 2
		}
	}
	for i := uint8(0); i < s.mapOpQueueLen; i++ {
		op := &s.mapOpQueue[i]
		switch op.kind {
		case mapOpFillRect:
			total += uint32(op.w) * uint32(op.h) * 2
		case mapOpHLine, mapOpVLine:
			total += uint32(op.count) * 2
		}
	}
	total += uint32(len(desktopOverflowCells)+int(s.cellQueueLen)) * 2
	return total
}

func flushScreen(s *Screen) {
	vdp := desktopVDP
	if vdp != nil {
		// Compute effective VBlank DMA budget before draining queues.
		// Honest-by-default desktop parity enforces the 7.2 KB NTSC VBlank cap
		// (plus extended VBlank scanlines) unless CHIBITEN_UNRESTRICTED=1 or display is blanked.
		unrestricted := ebitenhost.UnrestrictedDesktop()
		budgetActive := !s.displayBlanked && !unrestricted
		var capBytes uint32
		var remBudget uint32
		var vblankSpilled bool
		if budgetActive {
			capBytes = uint32(DefaultNTSCVBlankDMABytes) + uint32(s.extVBlankLines)*uint32(ExtVBlankBytesPerLine)
			if s.dmaBudgetBytes > 0 && uint32(s.dmaBudgetBytes) < capBytes {
				capBytes = uint32(s.dmaBudgetBytes)
			}
			overhead := estimateDesktopVBlankOverhead(s)
			if overhead < capBytes {
				remBudget = capBytes - overhead
			} else if overhead > capBytes {
				vblankSpilled = true
			}
		}

		flushDesktopLayout(vdp, s)
		if s.extVBlankDirty {
			vdp.SetExtendedVBlankLines(s.extVBlankLines)
		}
		if s.displayEnableDirty {
			vdp.SetDisplayEnabled(!s.displayBlanked)
		}
		if s.highlightShadowDirty {
			vdp.VDPSetHighlightShadow(s.highlightShadow)
		}
		for pal := uint8(0); pal < md.CRAMPalettes; pal++ {
			mask := s.cramDirtyMask[pal]
			if mask == 0 {
				continue
			}
			for idx := uint8(0); idx < md.ColorsPerPalette; idx++ {
				if (mask & (uint16(1) << idx)) != 0 {
					vdp.SetCRAMRaw(pal, idx, s.cram[pal][idx])
				}
			}
		}
		if s.backdropDirty {
			vdp.SetBackdrop(s.backdropPal, s.backdropIdx)
		}
		s.lastFrameDMABytes = 0
		for _, op := range desktopOverflowVRAMFills {
			vdp.FillVRAM(op.dstVRAM, op.fillByte, op.byteCount)
		}
		for i := uint8(0); i < vramFillQueueLen; i++ {
			op := vramFillQueue[i]
			vdp.FillVRAM(op.dstVRAM, op.fillByte, op.byteCount)
		}
		for _, b := range desktopOverflowTileBulks {
			vdp.LoadTilesBulk(b.startTile, b.tileBytes)
			s.lastFrameDMABytes += uint32(len(b.tileBytes))
		}
		for i := uint8(0); i < s.tileBulkQueueLen; i++ {
			b := s.tileBulkQueue[i]
			vdp.LoadTilesBulk(b.startTile, b.tileBytes)
			s.lastFrameDMABytes += uint32(len(b.tileBytes))
		}
		var dmaFlushed uint32
		overflowConsumed := 0
		for _, e := range desktopOverflowDMAs {
			bytes := uint32(e.tileCount) * uint32(md.TileBytes)
			if budgetActive && dmaFlushed+bytes > remBudget {
				vblankSpilled = true
				if !(overflowConsumed == 0 && bytes > remBudget) {
					break
				}
			}
			flushOneDMADesktop(vdp, e.dstTile, e.srcStr, e.srcBytes, e.byteOff, e.tileCount, e.isBytes)
			dmaFlushed += bytes
			overflowConsumed++
		}
		if overflowConsumed < len(desktopOverflowDMAs) {
			if overflowConsumed > 0 {
				rem := len(desktopOverflowDMAs) - overflowConsumed
				copy(desktopOverflowDMAs[:rem], desktopOverflowDMAs[overflowConsumed:])
				clear(desktopOverflowDMAs[rem:])
				desktopOverflowDMAs = desktopOverflowDMAs[:rem]
			}
		} else {
			clear(desktopOverflowDMAs)
			desktopOverflowDMAs = desktopOverflowDMAs[:0]
		}
		dmaConsumed := uint8(0)
		if len(desktopOverflowDMAs) == 0 {
			for i := uint8(0); i < s.dmaQueueLen; i++ {
				e := s.dmaQueue[i]
				bytes := uint32(e.tileCount) * uint32(md.TileBytes)
				if budgetActive && dmaFlushed+bytes > remBudget {
					vblankSpilled = true
					if !(overflowConsumed == 0 && dmaConsumed == 0 && bytes > remBudget) {
						break
					}
				}
				flushOneDMADesktop(vdp, e.dstTile, e.srcStr, nil, e.byteOff, e.tileCount, false)
				dmaFlushed += bytes
				dmaConsumed++
			}
		}
		s.lastFrameDMABytes += dmaFlushed
		if dmaConsumed < s.dmaQueueLen {
			if dmaConsumed > 0 {
				rem := s.dmaQueueLen - dmaConsumed
				for i := uint8(0); i < rem; i++ {
					s.dmaQueue[i] = s.dmaQueue[dmaConsumed+i]
				}
				for i := rem; i < s.dmaQueueLen; i++ {
					s.dmaQueue[i].srcStr = ""
				}
				s.dmaQueueLen = rem
			}
		} else {
			for i := uint8(0); i < s.dmaQueueLen; i++ {
				s.dmaQueue[i].srcStr = ""
			}
			s.dmaQueueLen = 0
		}
		if dmaBytesUsed {
			var bytesFlushed uint32
			bytesConsumed := uint8(0)
			if len(desktopOverflowDMAs) == 0 && s.dmaQueueLen == 0 {
				for i := uint8(0); i < dmaBytesQueueLen; i++ {
					e := dmaBytesQueue[i]
					bytes := uint32(e.tileCount) * uint32(md.TileBytes)
					if budgetActive && dmaFlushed+bytesFlushed+bytes > remBudget {
						vblankSpilled = true
						if !(overflowConsumed == 0 && dmaConsumed == 0 && bytesConsumed == 0 && bytes > remBudget) {
							break
						}
					}
					flushOneDMADesktop(vdp, e.dstTile, "", e.srcBytes, 0, e.tileCount, true)
					bytesFlushed += bytes
					dmaBytesQueue[i].srcBytes = nil
					bytesConsumed++
				}
			}
			s.lastFrameDMABytes += bytesFlushed
			if bytesConsumed < dmaBytesQueueLen {
				if bytesConsumed > 0 {
					rem := dmaBytesQueueLen - bytesConsumed
					for i := uint8(0); i < rem; i++ {
						dmaBytesQueue[i] = dmaBytesQueue[bytesConsumed+i]
					}
					for i := rem; i < dmaBytesQueueLen; i++ {
						dmaBytesQueue[i].srcBytes = nil
					}
					dmaBytesQueueLen = rem
				}
			} else {
				dmaBytesQueueLen = 0
			}
		}
		if vblankSpilled {
			s.vblankSpillCount++
		}
		for _, t := range desktopOverflowTiles {
			vdp.LoadTile(t.idx, t.data)
		}
		for i := uint16(0); i < tileQueueLen; i++ {
			vdp.LoadTile(tileQueue[i].idx, tileQueue[i].data)
		}
		for _, op := range desktopOverflowVRAMCopies {
			vdp.CopyVRAMToVRAM(op.srcVRAM, op.dstVRAM, op.byteCount)
		}
		for i := uint8(0); i < vramCopyQueueLen; i++ {
			op := vramCopyQueue[i]
			vdp.CopyVRAMToVRAM(op.srcVRAM, op.dstVRAM, op.byteCount)
		}
		for _, b := range desktopOverflowPlaneBulks {
			vdp.LoadPlaneBulk(b.planeBase, b.planeBytes)
		}
		for i := uint8(0); i < s.planeBulkQueueLen; i++ {
			b := s.planeBulkQueue[i]
			vdp.LoadPlaneBulk(b.planeBase, b.planeBytes)
		}
		flushDesktopMapAndCells(vdp, s)
		if s.scrollDirty {
			hMode, vMode := s.effectiveScrollModes()
			vdp.VDPSetScrollMode(hMode, vMode)
			s.appliedHScrollMode = hMode
			s.appliedVScrollMode = vMode
			switch hMode {
			case HScrollLine:
				for y := 0; y < md.ScreenHeight; y++ {
					hA, hB := s.lineHScroll(y)
					vdp.SetHScrollLine(uint8(y), hA, hB)
				}
			case HScrollCell:
				for row := uint8(0); row < md.ScreenCellRows; row++ {
					hA, hB := s.cellRowHScroll(row)
					vdp.SetHScrollCell(row, hA, hB)
				}
			default:
				vdp.SetScrollFull(false, s.hScrollA, s.vScrollA)
				vdp.SetScrollFull(true, s.hScrollB, s.vScrollB)
			}
			if vMode == VScroll2Tile {
				for col := uint8(0); col < md.VScrollColumns; col++ {
					vA, vB := s.colVScroll(int(col))
					vdp.SetVScrollColumn(col, vA, vB)
				}
			} else {
				vdp.SetVScrollFull(s.vScrollA, s.vScrollB)
			}
		}
		if s.winDirty {
			vdp.SetWindow(s.winRight, s.winXCells, s.winDown, s.winYCells)
			s.winApplied = true
		}
		if s.satDirty {
			count := s.buildSATLinks()
			if count == 0 {
				vdp.WriteSATEntry(0, 0, 0, 0, 0)
			} else {
				tbl := s.satUploadTable()
				for i := uint8(0); i < count; i++ {
					e := tbl[i]
					vdp.WriteSATEntry(i, e.Y, e.SizeLink, e.Attr, e.X)
				}
			}
		}
		engine.SyncHBlankDesktop(vdp)
	}

	s.vramLayoutDirty = false
	s.planeSizeDirty = false
	s.displayModeDirty = false
	s.extVBlankDirty = false
	s.displayEnableDirty = false
	s.highlightShadowDirty = false
	s.cramDirtyMask = [md.CRAMPalettes]uint16{}
	s.cramAnyDirty = false
	s.backdropDirty = false
	desktopOverflowTileBulks = desktopOverflowTileBulks[:0]
	for i := uint8(0); i < s.tileBulkQueueLen; i++ {
		s.tileBulkQueue[i].tileBytes = ""
	}
	s.tileBulkQueueLen = 0
	if vdp == nil {
		desktopOverflowDMAs = desktopOverflowDMAs[:0]
		for i := uint8(0); i < s.dmaQueueLen; i++ {
			s.dmaQueue[i].srcStr = ""
		}
		s.dmaQueueLen = 0
		if dmaBytesUsed {
			for i := uint8(0); i < dmaBytesQueueLen; i++ {
				dmaBytesQueue[i].srcBytes = nil
			}
			dmaBytesQueueLen = 0
		}
	}
	desktopOverflowTiles = desktopOverflowTiles[:0]
	tileQueueLen = 0
	desktopOverflowVRAMCopies = desktopOverflowVRAMCopies[:0]
	vramCopyQueueLen = 0
	desktopOverflowVRAMFills = desktopOverflowVRAMFills[:0]
	vramFillQueueLen = 0
	desktopOverflowPlaneBulks = desktopOverflowPlaneBulks[:0]
	for i := uint8(0); i < s.planeBulkQueueLen; i++ {
		s.planeBulkQueue[i].planeBytes = ""
	}
	s.planeBulkQueueLen = 0
	desktopOverflowMapOps = desktopOverflowMapOps[:0]
	s.mapOpQueueLen = 0
	s.mapTileLen = 0
	desktopOverflowCells = desktopOverflowCells[:0]
	s.cellQueueLen = 0
	s.scrollApplied = true
	s.appliedVScrollA = s.vScrollA
	s.appliedVScrollB = s.vScrollB
	s.hScrollFullDirty = false
	s.hScrollADirty = false
	s.hScrollBDirty = false
	s.vScrollDirty = false
	s.hStripBMinDirty = 0
	s.hStripBMaxDirty = 0
	s.scrollDirty = false
	if s.winDirty {
		s.winApplied = true
	}
	s.winDirty = false
	s.satDirty = false
}
