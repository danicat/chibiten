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

package segacd

import (
	"fmt"
	"reflect"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/input"
)

type subContextHost struct {
	tileBanks   *[2][]byte
	csbBanks    *[2][]byte
	csbLen      *[2]uint32
	csbMaster   *[]byte
	wordRAM2M   *[]byte
	markCSBDirt func()
}

type mainContextHost struct {
	tileBanks *[2][]byte
	csbBanks  *[2][]byte
	wordRAM2M *[]byte
}

func (c *SubContext) platformWriteTileStage(offset uint32, data []byte) error {
	if c.host.tileBanks == nil {
		return ErrTileStageOverflow
	}
	bank := c.bank & 1
	if c.mode == Mode2M {
		bank = 0
	}
	buf := c.host.tileBanks[bank]
	if offset > uint32(len(buf)) || uint32(len(data)) > uint32(len(buf))-offset {
		return ErrTileStageOverflow
	}
	copy(buf[offset:], data)
	return nil
}

func (c *SubContext) platformWriteTileStageString(offset uint32, data string) error {
	if c.host.tileBanks == nil {
		return ErrTileStageOverflow
	}
	bank := c.bank & 1
	if c.mode == Mode2M {
		bank = 0
	}
	buf := c.host.tileBanks[bank]
	if offset > uint32(len(buf)) || uint32(len(data)) > uint32(len(buf))-offset {
		return ErrTileStageOverflow
	}
	copy(buf[offset:], data)
	return nil
}

func (c *SubContext) writeMirroredCSBHost(src []byte) error {
	if c.host.csbBanks == nil || c.host.csbMaster == nil {
		return ErrCSBOverflow
	}
	n := uint32(len(src))
	if n > uint32(len(c.host.csbBanks[0])) {
		return ErrCSBOverflow
	}
	master := make([]byte, n)
	copy(master, src)
	*c.host.csbMaster = master

	if c.inInit || c.mode == Mode2M {
		copy(c.host.csbBanks[0], src)
		copy(c.host.csbBanks[1], src)
		c.host.csbLen[0] = n
		c.host.csbLen[1] = n
		c.csbDirty = false
		return nil
	}
	bank := c.bank & 1
	copy(c.host.csbBanks[bank], src)
	c.host.csbLen[bank] = n
	c.csbDirty = true
	if c.host.markCSBDirt != nil {
		c.host.markCSBDirt()
	}
	return nil
}

func (c *SubContext) platformWriteMirroredCSB(data []byte) error {
	return c.writeMirroredCSBHost(data)
}

func (c *SubContext) platformWriteMirroredCSBString(data string) error {
	return c.writeMirroredCSBHost([]byte(data))
}

func (c *SubContext) platformWriteASICImage(data []byte) {
	if len(data) == 0 || !c.plan.HasASIC || c.plan.ASICImageSize == 0 || c.host.wordRAM2M == nil {
		return
	}
	wordRAM := *c.host.wordRAM2M
	off := c.plan.ASICImageOffset
	size := c.plan.ASICImageSize
	if off >= uint32(len(wordRAM)) || size > uint32(len(wordRAM))-off {
		return
	}
	dst := wordRAM[off : off+size]
	n := copy(dst, data)
	if uint32(n) < size {
		clear(dst[n:])
	}
}

func (c *SubContext) platformWriteASICImageString(data string) {
	if len(data) == 0 || !c.plan.HasASIC || c.plan.ASICImageSize == 0 || c.host.wordRAM2M == nil {
		return
	}
	wordRAM := *c.host.wordRAM2M
	off := c.plan.ASICImageOffset
	size := c.plan.ASICImageSize
	if off >= uint32(len(wordRAM)) || size > uint32(len(wordRAM))-off {
		return
	}
	dst := wordRAM[off : off+size]
	n := copy(dst, data)
	if uint32(n) < size {
		clear(dst[n:])
	}
}

func (c *MainContext) platformTileStage() string {
	if c.host.tileBanks == nil {
		return ""
	}
	bank := c.bank & 1
	if c.mode == Mode2M {
		bank = 0
	}
	buf := c.host.tileBanks[bank]
	if c.tileStageUsed > uint32(len(buf)) {
		return ""
	}
	return string(buf[:c.tileStageUsed])
}

func (c *MainContext) platformMirroredCSB() string {
	if c.host.csbBanks == nil {
		return ""
	}
	bank := c.bank & 1
	if c.mode == Mode2M {
		bank = 0
	}
	buf := c.host.csbBanks[bank]
	if c.mirroredCSBLen > uint32(len(buf)) {
		return ""
	}
	return string(buf[:c.mirroredCSBLen])
}

func (c *MainContext) platformASICImage() string {
	if c.host.wordRAM2M == nil || len(*c.host.wordRAM2M) == 0 {
		return ""
	}
	off := c.plan.ASICImageOffset
	end := off + c.plan.ASICImageSize
	if end > uint32(len(*c.host.wordRAM2M)) {
		return ""
	}
	return string((*c.host.wordRAM2M)[off:end])
}

// m68kSizeOfReflect computes the exact 68000 byte size of a FrameState type
// (matching checker.CheckFrameStateType and internal/ir.LayoutType on 68000).
func m68kSizeOfReflect(rt reflect.Type) (uint32, uint32, error) {
	if rt == nil {
		return 0, 1, fmt.Errorf("segacd: FrameState type must not be nil")
	}
	switch rt.Kind() {
	case reflect.Bool, reflect.Int8, reflect.Uint8:
		return 1, 1, nil
	case reflect.Int16, reflect.Uint16:
		return 2, 2, nil
	case reflect.Int, reflect.Uint, reflect.Int32, reflect.Uint32:
		return 4, 2, nil
	case reflect.Array:
		es, ea, err := m68kSizeOfReflect(rt.Elem())
		if err != nil {
			return 0, 0, err
		}
		stride := alignUpU32(es, ea)
		return uint32(rt.Len()) * stride, ea, nil
	case reflect.Struct:
		var off uint32
		maxAlign := uint32(1)
		for i := 0; i < rt.NumField(); i++ {
			fs, fa, err := m68kSizeOfReflect(rt.Field(i).Type)
			if err != nil {
				return 0, 0, fmt.Errorf("field %s: %w", rt.Field(i).Name, err)
			}
			if fs >= 2 && fa < 2 {
				fa = 2
			}
			off = alignUpU32(off, fa)
			off += fs
			if fa > maxAlign {
				maxAlign = fa
			}
		}
		if off >= 2 && maxAlign < 2 {
			maxAlign = 2
		}
		return alignUpU32(off, maxAlign), maxAlign, nil
	default:
		return 0, 0, fmt.Errorf("segacd: FrameState contains non-flat type %s (kind %s)", rt.String(), rt.Kind())
	}
}

type dualDesktopEngine[F any] struct {
	sub  SubApp[F]
	main MainApp[F]
	cfg  Config
	plan ResolvedPlan

	frames     [2]F
	lastDrawn  F
	tileBanks  [2][]byte
	tileUsed   [2]uint32
	csbBanks   [2][]byte
	csbLen     [2]uint32
	csbMaster  []byte
	wordRAM2M  []byte
	cues       [2]AudioCue
	hasCues    [2]bool

	mode                WordRAMMode
	mainBank            uint8
	frameSeq            uint32
	initialized         bool
	hasNextFrame        bool
	hasPendingCSBMirror bool
	wantMode2M          bool
	wantMode1M          bool
	prevPad0            Button
	prevPad1            Button

	subCtx  SubContext
	mainCtx MainContext
}

func newDualDesktopEngine[F any](sub SubApp[F], main MainApp[F], cfg Config) (*dualDesktopEngine[F], error) {
	if sub == nil || main == nil {
		return nil, fmt.Errorf("%w: SubApp and MainApp must not be nil", ErrInvalidConfig)
	}
	var zero F
	frameSize, _, err := m68kSizeOfReflect(reflect.TypeOf(zero))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}
	plan, err := cfg.Plan.ResolveForMode(cfg.Mode, frameSize)
	if err != nil {
		return nil, err
	}

	eng := &dualDesktopEngine[F]{
		sub:      sub,
		main:     main,
		cfg:      cfg,
		plan:     plan,
		mode:     cfg.Mode,
		mainBank: 0,
	}
	if plan.TileStageSize > 0 {
		eng.tileBanks[0] = make([]byte, plan.TileStageSize)
		eng.tileBanks[1] = make([]byte, plan.TileStageSize)
	}
	if plan.MirroredCSBSize > 0 {
		eng.csbBanks[0] = make([]byte, plan.MirroredCSBSize)
		eng.csbBanks[1] = make([]byte, plan.MirroredCSBSize)
	}
	if cfg.Mode == Mode2M || plan.HasASIC {
		eng.wordRAM2M = make([]byte, WordRAM2MTotalBytes)
	}

	eng.subCtx = SubContext{
		plan:         plan,
		mode:         cfg.Mode,
		bank:         1,
		prgCacheBase: 0x010000,
		prgCacheCap:  0x06E000,
		host: subContextHost{
			tileBanks: &eng.tileBanks,
			csbBanks:  &eng.csbBanks,
			csbLen:    &eng.csbLen,
			csbMaster: &eng.csbMaster,
			wordRAM2M: &eng.wordRAM2M,
			markCSBDirt: func() {
				eng.hasPendingCSBMirror = true
			},
		},
	}
	if cfg.Mode == Mode2M {
		eng.subCtx.bank = 0
	}

	eng.mainCtx = MainContext{
		plan: plan,
		mode: cfg.Mode,
		bank: 0,
		host: mainContextHost{
			tileBanks: &eng.tileBanks,
			csbBanks:  &eng.csbBanks,
			wordRAM2M: &eng.wordRAM2M,
		},
	}
	return eng, nil
}

func (e *dualDesktopEngine[F]) Layout(outsideWidth, outsideHeight int) (int, int) {
	_, _ = outsideWidth, outsideHeight
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (e *dualDesktopEngine[F]) initOnce(screen *chibiten.Screen) error {
	if e.initialized {
		return nil
	}
	e.subCtx.inInit = true
	e.subCtx.mode = e.mode
	if e.mode == Mode2M {
		e.subCtx.bank = 0
	} else {
		e.subCtx.bank = e.mainBank ^ 1
	}
	if err := e.sub.Init(&e.subCtx); err != nil {
		e.subCtx.inInit = false
		return err
	}
	e.subCtx.inInit = false

	e.mainCtx.Screen = screen
	e.mainCtx.mode = e.mode
	e.mainCtx.bank = e.mainBank
	e.mainCtx.mirroredCSBLen = e.csbLen[e.mainBank]
	if err := e.main.Init(&e.mainCtx); err != nil {
		return err
	}
	e.initialized = true
	return nil
}

func (e *dualDesktopEngine[F]) Step(screen *chibiten.Screen) error {
	if err := e.initOnce(screen); err != nil {
		return err
	}

	p0 := Button(input.PadState(0))
	p1 := Button(input.PadState(1))
	snap := InputSnapshot{
		Pad0:     p0,
		Pad1:     p1,
		PrevPad0: e.prevPad0,
		PrevPad1: e.prevPad1,
	}
	e.prevPad0 = p0
	e.prevPad1 = p1

	// Apply any dynamic 1M <-> 2M Word RAM mode switch requested by SubApp on the previous frame.
	returning1M := false
	if e.mode == Mode1M && e.wantMode2M {
		e.mode = Mode2M
		e.wantMode2M = false
		if len(e.wordRAM2M) == 0 {
			e.wordRAM2M = make([]byte, WordRAM2MTotalBytes)
		}
	} else if e.mode == Mode2M && e.wantMode1M {
		e.mode = Mode1M
		e.wantMode1M = false
		e.mainBank = 0
		returning1M = true
		if len(e.csbMaster) > 0 {
			if e.plan.MirroredCSBSize > 0 {
				e.mainCtx.z80BusPauseCount++
			}
			copy(e.csbBanks[0], e.csbMaster)
			copy(e.csbBanks[1], e.csbMaster)
			e.csbLen[0] = uint32(len(e.csbMaster))
			e.csbLen[1] = uint32(len(e.csbMaster))
			e.hasPendingCSBMirror = false
		}
	}

	if e.mode == Mode2M {
		// 2M Word RAM frame: Main stays live in WRAM, pauses Z80 only if MirroredCSBBytes > 0.
		if e.plan.MirroredCSBSize > 0 {
			e.mainCtx.z80BusPauseCount++
		}
		e.hasNextFrame = false
		e.subCtx.mode = Mode2M
		e.subCtx.bank = 0
		e.subCtx.frameSeq = e.frameSeq
		e.subCtx.tileStageUsed = 0
		e.subCtx.hasAudioCue = false
		e.subCtx.wantModeChange = false

		if err := e.sub.Update(&e.subCtx, snap, &e.frames[0]); err != nil {
			return err
		}
		if e.subCtx.wantModeChange && e.subCtx.requestedMode == Mode1M {
			e.wantMode1M = true
		}

		e.mainCtx.Screen = screen
		e.mainCtx.mode = Mode2M
		e.mainCtx.bank = 0
		e.mainCtx.frameSeq = e.frameSeq
		e.mainCtx.tileStageUsed = e.subCtx.tileStageUsed
		e.mainCtx.mirroredCSBLen = uint32(len(e.csbMaster))
		e.mainCtx.hasAudioCue = e.subCtx.hasAudioCue
		e.mainCtx.audioCue = e.subCtx.audioCue

		e.main.Draw(&e.mainCtx, &e.frames[0])
		e.lastDrawn = e.frames[0]
		e.frameSeq++
		return nil
	}

	if e.cfg.Lockstep || returning1M {
		// Opt-in 1M/1M Lockstep (0-frame latency, zero Z80 BUSREQ), or atomic 2M -> 1M return frame.
		subBank := e.mainBank ^ 1
		if e.hasPendingCSBMirror {
			if len(e.csbMaster) > 0 {
				copy(e.csbBanks[subBank], e.csbMaster)
			}
			e.csbLen[subBank] = uint32(len(e.csbMaster))
			e.hasPendingCSBMirror = false
		}

		e.subCtx.mode = Mode1M
		e.subCtx.bank = subBank
		e.subCtx.frameSeq = e.frameSeq
		e.subCtx.tileStageUsed = 0
		e.subCtx.hasAudioCue = false
		e.subCtx.wantModeChange = false

		if err := e.sub.Update(&e.subCtx, snap, &e.frames[subBank]); err != nil {
			return err
		}
		e.tileUsed[subBank] = e.subCtx.tileStageUsed
		e.cues[subBank] = e.subCtx.audioCue
		e.hasCues[subBank] = e.subCtx.hasAudioCue
		if e.subCtx.wantModeChange && e.subCtx.requestedMode == Mode2M {
			e.wantMode2M = true
		}

		// Atomic bank flip so Main draws the frame Sub just wrote on the same frame.
		e.mainBank = subBank
		if returning1M && e.hasPendingCSBMirror {
			// Match DualCmdReturn1MStep on hardware: mirror any CSB written during the
			// 2M->1M return frame into the second 1M bank immediately and clear dirty.
			otherBank := e.mainBank ^ 1
			if len(e.csbMaster) > 0 {
				copy(e.csbBanks[otherBank], e.csbMaster)
			}
			e.csbLen[otherBank] = uint32(len(e.csbMaster))
			e.hasPendingCSBMirror = false
			e.subCtx.csbDirty = false
		}
		e.hasNextFrame = false
		e.mainCtx.Screen = screen
		e.mainCtx.mode = Mode1M
		e.mainCtx.bank = e.mainBank
		e.mainCtx.frameSeq = e.frameSeq
		e.mainCtx.tileStageUsed = e.tileUsed[e.mainBank]
		e.mainCtx.mirroredCSBLen = e.csbLen[e.mainBank]
		e.mainCtx.hasAudioCue = e.hasCues[e.mainBank]
		e.mainCtx.audioCue = e.cues[e.mainBank]

		e.main.Draw(&e.mainCtx, &e.frames[e.mainBank])
		e.lastDrawn = e.frames[e.mainBank]
		e.frameSeq++
		return nil
	}

	// Default: pipelined 1M/1M (+1 frame / 16.6 ms latency, zero Z80 BUSREQ).
	if e.hasNextFrame {
		e.mainBank ^= 1
		subBank := e.mainBank ^ 1
		if e.hasPendingCSBMirror {
			if len(e.csbMaster) > 0 {
				copy(e.csbBanks[subBank], e.csbMaster)
			}
			e.csbLen[subBank] = uint32(len(e.csbMaster))
			e.hasPendingCSBMirror = false
		}
	}
	subBank := e.mainBank ^ 1
	e.hasNextFrame = true

	e.subCtx.mode = Mode1M
	e.subCtx.bank = subBank
	e.subCtx.frameSeq = e.frameSeq
	e.subCtx.tileStageUsed = 0
	e.subCtx.hasAudioCue = false
	e.subCtx.wantModeChange = false

	if err := e.sub.Update(&e.subCtx, snap, &e.frames[subBank]); err != nil {
		return err
	}
	e.tileUsed[subBank] = e.subCtx.tileStageUsed
	e.cues[subBank] = e.subCtx.audioCue
	e.hasCues[subBank] = e.subCtx.hasAudioCue
	if e.subCtx.wantModeChange && e.subCtx.requestedMode == Mode2M {
		e.wantMode2M = true
	}

	e.mainCtx.Screen = screen
	e.mainCtx.mode = Mode1M
	e.mainCtx.bank = e.mainBank
	e.mainCtx.frameSeq = e.frameSeq
	e.mainCtx.tileStageUsed = e.tileUsed[e.mainBank]
	e.mainCtx.mirroredCSBLen = e.csbLen[e.mainBank]
	e.mainCtx.hasAudioCue = e.hasCues[e.mainBank]
	e.mainCtx.audioCue = e.cues[e.mainBank]

	e.main.Draw(&e.mainCtx, &e.frames[e.mainBank])
	e.lastDrawn = e.frames[e.mainBank]
	e.frameSeq++
	return nil
}

// HeadlessRunner executes a Dual-CPU Sega CD SubApp + MainApp frame-by-frame
// without opening an OS window, faithfully reproducing pipelined 1M/1M (+1 frame),
// Lockstep (0-frame), Mode2M, mirrored .CSB banks, and dynamic 1M <-> 2M switches.
type HeadlessRunner[F any] struct {
	eng  *dualDesktopEngine[F]
	host *chibiten.HeadlessHost
}

// NewHeadlessRunner constructs a deterministic headless Dual-CPU runner for go test.
func NewHeadlessRunner[F any](sub SubApp[F], main MainApp[F], cfg Config) (*HeadlessRunner[F], error) {
	eng, err := newDualDesktopEngine(sub, main, cfg)
	if err != nil {
		return nil, err
	}
	host := chibiten.NewHeadlessHostFrame(eng)
	return &HeadlessRunner[F]{
		eng:  eng,
		host: host,
	}, nil
}

// Step advances one simulated 60 Hz dual-CPU frame with player 1 and 2 button masks.
func (r *HeadlessRunner[F]) Step(p0, p1 Button) error {
	return r.host.Step(input.Button(p0), input.Button(p1))
}

// SetAudioSynthesis toggles per-frame software FM/PSG/PCM audio synthesis during Step.
// Defaults to true; disabling it speeds up gameplay and VDP tests under -race.
func (r *HeadlessRunner[F]) SetAudioSynthesis(enabled bool) {
	r.host.SetAudioSynthesis(enabled)
}

// SetVideoRender toggles per-frame 320x224 RGBA pixel rasterization during Step.
// Defaults to true; disabling it speeds up long simulation tests under -race while
// keeping VDP state/spill checks live (call r.Host().VDP.RenderFrame() before reading FrameRGBA).
func (r *HeadlessRunner[F]) SetVideoRender(enabled bool) {
	r.host.SetVideoRender(enabled)
}

// Host returns the underlying Chibiten desktop VDP/audio simulator host.
func (r *HeadlessRunner[F]) Host() *chibiten.HeadlessHost { return r.host }

// Plan returns the resolved hardware-aligned Word RAM MemoryPlan.
func (r *HeadlessRunner[F]) Plan() ResolvedPlan { return r.eng.plan }

// SubContext returns the live Sub-68K simulation context.
func (r *HeadlessRunner[F]) SubContext() *SubContext { return &r.eng.subCtx }

// MainContext returns the live Main-68K presentation context.
func (r *HeadlessRunner[F]) MainContext() *MainContext { return &r.eng.mainCtx }

// FrameCount returns the number of completed 60 Hz frames.
func (r *HeadlessRunner[F]) FrameCount() uint32 { return r.eng.frameSeq }

// LastDrawnFrame returns a copy of the FrameState most recently drawn by MainApp.
func (r *HeadlessRunner[F]) LastDrawnFrame() F { return r.eng.lastDrawn }

// Run executes sub and main together on desktop Ebitengine over a [2]F double buffer
// faithfully reproducing Sega CD pipelined 1M/1M, Lockstep, Mode2M, and 1M <-> 2M semantics.
// On native desktop hosts, if chibiten.toml is present in the working directory, Run
// automatically configures target="scd", [segacd].data_dir (when no disc FS is set),
// [segacd].audio_tracks (Tracks 2..99), and the window title.
func Run[F any](sub SubApp[F], main MainApp[F], cfg Config) error {
	if err := configureDesktopFromManifest("."); err != nil {
		return err
	}
	eng, err := newDualDesktopEngine(sub, main, cfg)
	if err != nil {
		return err
	}
	return chibiten.RunFrame(eng)
}

// RunMain is only valid on the Sega CD Main-68K target (use segacd.Run on desktop).
func RunMain[F any](main MainApp[F], cfg Config) error {
	_, _ = main, cfg
	return ErrNotSupported
}

// RunSub is only valid on the Sega CD Sub-68K target (use segacd.Run on desktop).
func RunSub[F any](sub SubApp[F], cfg Config) error {
	_, _ = sub, cfg
	return ErrNotSupported
}
