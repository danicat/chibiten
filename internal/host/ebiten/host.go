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

package ebiten

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

var (
	windowTitleMu sync.RWMutex
	windowTitle   = "Chibiten (Mega Drive H40)"
)

// SetWindowTitle configures the desktop Ebitengine window title used by Run.
func SetWindowTitle(title string) {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return
	}
	windowTitleMu.Lock()
	windowTitle = trimmed
	windowTitleMu.Unlock()
}

func currentWindowTitle() string {
	windowTitleMu.RLock()
	defer windowTitleMu.RUnlock()
	return windowTitle
}

// Joypad bitmask constants aligned with internal/hal/md and chibiten/input.
const (
	PadUp    uint16 = 1 << 0
	PadDown  uint16 = 1 << 1
	PadLeft  uint16 = 1 << 2
	PadRight uint16 = 1 << 3
	PadA     uint16 = 1 << 4
	PadB     uint16 = 1 << 5
	PadC     uint16 = 1 << 6
	PadStart uint16 = 1 << 7
	PadX     uint16 = 1 << 8
	PadY     uint16 = 1 << 9
	PadZ     uint16 = 1 << 10
	PadMode  uint16 = 1 << 11
)

// Driver bridges a chibiten Game and Screen to the Ebitengine desktop host without import cycles.
type Driver interface {
	Update() error
	Draw(vdp *VDPRenderer)
	Layout(outsideWidth, outsideHeight int) (int, int)
	SyncInput(p0, p1 uint16, p0Six, p0Conn, p1Six, p1Conn bool)
	SyncAudio(psg *PSGSynth)
}

// YM2612Driver is an optional Driver extension for syncing YM2612 FM synthesizer state.
type YM2612Driver interface {
	SyncYM2612(ym *YM2612Synth)
}

// XGMDriver is an optional Driver extension for syncing XGM music and 4-channel PCM SFX.
type XGMDriver interface {
	SyncXGM(xgm *XGMPlayer)
}

// RF5C164Driver is an optional Driver extension for syncing Sega CD RF5C164 8-channel PCM state.
type RF5C164Driver interface {
	SyncRF5C164(rf *RF5C164Synth)
}

// PWMDriver is an optional Driver extension for syncing Sega 32X stereo PWM audio state.
type PWMDriver interface {
	SyncPWM(pwm *PWMSynth)
}

// VDPAttachDriver is an optional Driver extension invoked before the first Update
// so single-pass FrameGame drivers can flush VDP commands during Update.
type VDPAttachDriver interface {
	AttachVDP(vdp *VDPRenderer)
}

type hostGame struct {
	driver      Driver
	vdp         *VDPRenderer
	psg         *PSGSynth
	ym          *YM2612Synth
	xgm         *XGMPlayer
	mixer       *AudioMixer
	audioCtx    *audio.Context
	audioPlayer *audio.Player
	offscreen   *ebiten.Image
	gamepadIDs  []ebiten.GamepadID
	sixButton   bool
	debugMode   int
}

func initialDebugModeFromEnv() int {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("CHIBITEN_DEBUG"))) {
	case "1", "true", "hud":
		return DebugOverlayHUD
	case "2", "vram":
		return DebugOverlayVRAM
	default:
		return DebugOverlayOff
	}
}

// Run launches the Ebitengine desktop window wrapping VDPRenderer, 6-button input mapping, and PSG+YM2612 audio.
func Run(d Driver) error {
	if d == nil {
		panic("ebiten host: Driver must not be nil")
	}

	psg := NewPSGSynth(psgDefaultSR)
	ym := NewYM2612Synth(psgDefaultSR)
	xgm := NewXGMPlayer(psg, ym)
	mixer := NewAudioMixer(psg, ym)
	mixer.SetXGM(xgm)
	SetActiveAudioMixer(mixer)
	defer SetActiveAudioMixer(nil)
	audioCtx := audio.CurrentContext()
	if audioCtx == nil {
		audioCtx = audio.NewContext(psgDefaultSR)
	}
	player, err := audioCtx.NewPlayerF32(mixer.StreamF32())
	if err != nil {
		return fmt.Errorf("ebiten host: create audio player: %w", err)
	}
	defer player.PauseAndStopReading()
	mixer.Prewarm(3)
	player.SetBufferSize(80 * time.Millisecond)
	player.Play()

	hg := &hostGame{
		driver:      d,
		vdp:         NewVDPRenderer(),
		psg:         psg,
		ym:          ym,
		xgm:         xgm,
		mixer:       mixer,
		audioCtx:    audioCtx,
		audioPlayer: player,
		offscreen:   ebiten.NewImage(ScreenWidth, ScreenHeight),
		sixButton:   true,
		debugMode:   initialDebugModeFromEnv(),
	}
	if ad, ok := d.(VDPAttachDriver); ok {
		ad.AttachVDP(hg.vdp)
	}

	ebiten.SetWindowSize(ScreenWidth*2, ScreenHeight*2)
	ebiten.SetWindowTitle(currentWindowTitle())
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)

	return ebiten.RunGame(hg)
}

func (h *hostGame) pollKeyboardP1() uint16 {
	var mask uint16
	if ebiten.IsKeyPressed(ebiten.KeyArrowUp) {
		mask |= PadUp
	}
	if ebiten.IsKeyPressed(ebiten.KeyArrowDown) {
		mask |= PadDown
	}
	if ebiten.IsKeyPressed(ebiten.KeyArrowLeft) {
		mask |= PadLeft
	}
	if ebiten.IsKeyPressed(ebiten.KeyArrowRight) {
		mask |= PadRight
	}
	if ebiten.IsKeyPressed(ebiten.KeyZ) {
		mask |= PadA
	}
	if ebiten.IsKeyPressed(ebiten.KeyX) {
		mask |= PadB
	}
	if ebiten.IsKeyPressed(ebiten.KeyC) {
		mask |= PadC
	}
	if ebiten.IsKeyPressed(ebiten.KeyEnter) {
		mask |= PadStart
	}
	if h.sixButton {
		if ebiten.IsKeyPressed(ebiten.KeyA) {
			mask |= PadX
		}
		if ebiten.IsKeyPressed(ebiten.KeyS) {
			mask |= PadY
		}
		if ebiten.IsKeyPressed(ebiten.KeyD) {
			mask |= PadZ
		}
		if ebiten.IsKeyPressed(ebiten.KeyShiftRight) || ebiten.IsKeyPressed(ebiten.KeyTab) {
			mask |= PadMode
		}
	}
	return mask
}

func pollStandardGamepad(id ebiten.GamepadID, sixButton bool) uint16 {
	if !ebiten.IsStandardGamepadLayoutAvailable(id) {
		return 0
	}
	var mask uint16
	if ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonLeftTop) {
		mask |= PadUp
	}
	if ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonLeftBottom) {
		mask |= PadDown
	}
	if ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonLeftLeft) {
		mask |= PadLeft
	}
	if ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonLeftRight) {
		mask |= PadRight
	}
	if ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonRightLeft) {
		mask |= PadA
	}
	if ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonRightBottom) {
		mask |= PadB
	}
	if ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonRightRight) {
		mask |= PadC
	}
	if ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonCenterRight) {
		mask |= PadStart
	}
	if sixButton {
		if ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonFrontTopLeft) {
			mask |= PadX
		}
		if ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonRightTop) {
			mask |= PadY
		}
		if ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonFrontTopRight) {
			mask |= PadZ
		}
		if ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonCenterLeft) {
			mask |= PadMode
		}
	}
	return mask
}

func (h *hostGame) Update() error {
	if inpututil.IsKeyJustPressed(ebiten.KeyF6) {
		h.sixButton = !h.sixButton
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyF7) || inpututil.IsKeyJustPressed(ebiten.KeyF12) {
		h.debugMode = (h.debugMode + 1) % debugOverlayMax
	}

	h.gamepadIDs = ebiten.AppendGamepadIDs(h.gamepadIDs[:0])
	p0 := h.pollKeyboardP1()
	p1 := uint16(0)
	p1Conn := false
	if len(h.gamepadIDs) >= 1 {
		p0 |= pollStandardGamepad(h.gamepadIDs[0], h.sixButton)
	}
	if len(h.gamepadIDs) >= 2 {
		p1 = pollStandardGamepad(h.gamepadIDs[1], h.sixButton)
		p1Conn = true
	}

	h.driver.SyncInput(p0, p1, h.sixButton, true, h.sixButton && p1Conn, p1Conn)
	if err := h.driver.Update(); err != nil {
		return err
	}
	h.driver.SyncAudio(h.psg)
	if fmd, ok := h.driver.(YM2612Driver); ok {
		fmd.SyncYM2612(h.ym)
	}
	if xgmd, ok := h.driver.(XGMDriver); ok {
		xgmd.SyncXGM(h.xgm)
	}
	if rfd, ok := h.driver.(RF5C164Driver); ok {
		rfd.SyncRF5C164(h.mixer.RF5C164())
	}
	if pwmd, ok := h.driver.(PWMDriver); ok {
		pwmd.SyncPWM(h.mixer.PWM())
	}
	h.mixer.StepFrame()
	return nil
}

func (h *hostGame) Draw(screen *ebiten.Image) {
	h.driver.Draw(h.vdp)
	h.vdp.RenderFrame()

	if h.debugMode != DebugOverlayOff {
		h.vdp.RenderDebugOverlay(h.debugMode)
	}

	h.offscreen.WritePixels(h.vdp.FrameRGBA[:])

	activeW := h.vdp.ActiveScreenWidth()
	src := h.offscreen
	if activeW < ScreenWidth {
		src = h.offscreen.SubImage(image.Rect(0, 0, activeW, ScreenHeight)).(*ebiten.Image)
	}

	screen.Fill(color.Black)
	op := &ebiten.DrawImageOptions{
		Filter: ebiten.FilterNearest,
	}
	sw, sh := screen.Bounds().Dx(), screen.Bounds().Dy()
	scaleX := float64(sw) / float64(activeW)
	scaleY := float64(sh) / float64(ScreenHeight)
	scale := scaleX
	if scaleY < scale {
		scale = scaleY
	}
	if scale <= 0 {
		scale = 1
	}
	tx := (float64(sw) - float64(activeW)*scale) * 0.5
	ty := (float64(sh) - float64(ScreenHeight)*scale) * 0.5
	op.GeoM.Scale(scale, scale)
	op.GeoM.Translate(tx, ty)
	screen.DrawImage(src, op)

	if h.debugMode != DebugOverlayOff {
		var stats DebugStats
		if sd, ok := h.driver.(DebugStatsDriver); ok {
			stats = sd.DebugStats()
		}
		ebitenutil.DebugPrintAt(screen, FormatDebugStatus(h.vdp, stats, h.debugMode), 6, 4)
	}
}

func (h *hostGame) Layout(outsideWidth, outsideHeight int) (int, int) {
	w, height := h.driver.Layout(outsideWidth, outsideHeight)
	if w <= 0 || height <= 0 {
		return ScreenWidth, ScreenHeight
	}
	return w, height
}
