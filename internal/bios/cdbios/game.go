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
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/audio/csb"
	"github.com/danicat/chibiten/compress"
	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/x/palette"
)

type biosScreen uint8

const (
	screenIntro biosScreen = iota
	screenHome
	screenCDPlayer
	screenMemory
)

const (
	homeOptBoot   uint8 = 0
	homeOptPlayer uint8 = 1
	homeOptMemory uint8 = 2
	homeOptCount  uint8 = 3

	cdBtnPlay  uint8 = 0
	cdBtnPause uint8 = 1
	cdBtnStop  uint8 = 2
	cdBtnPrev  uint8 = 3
	cdBtnNext  uint8 = 4
	cdBtnLoop  uint8 = 5
	cdBtnCount uint8 = 6

	memConfirmNone   uint8 = 0
	memConfirmDelete uint8 = 1
	memConfirmFormat uint8 = 2

	minAudioTrack uint16 = 2
	maxAudioTrack uint16 = 99

	introDurationFrames uint16 = 327 // 3 bars at 132 BPM (5.45 s at 60 FPS, Bar 4 downbeat)
)

// Static WRAM buffer for ZX0-unpacked Chibiten logo tiles (6,976 B).
var logoTileBuf [logoRawTileBytes]byte

type cdBIOSGame struct {
	initialized   bool
	vdpInit       bool
	bootPending   bool // Boot Disc requested: cleanly reset VDP hooks in Draw before jumping to IP/SP
	menuEffectsOn bool // x/palette HBlank aurora gradient + Shadow/Highlight active on menu screens
	frame         uint32
	prevBtns      input.Button
	scrollX       int16

	activeScreen biosScreen
	screenDirty  bool // full Plane A redraw needed
	uiDirty      bool // incremental UI update needed
	bgmPlaying   bool // BIOS main theme active on YM2612+PSG

	// Boot intro state (Option 1 x/palette + S/H by default, or Option 2 1M/1M Direct Color under cdbios_directcolor).
	introFrame   uint16
	intro        introState
	seamlessHome bool // intro pre-populated PlaneA + PlaneWindow for zero-blink handoff

	// x/palette HBlank aurora raster table for menu screens.
	menuRaster palette.RasterTable

	// Home screen state.
	homeCursor         uint8
	bootNotice         uint8 // 0=none, 1=checking/no-disc message
	lastDiscReady      bool
	homeDrawn          bool
	prevHomeCursor     uint8
	prevHomeDiscReady  bool
	prevHomeBootNotice uint8

	// CD Audio Player state.
	cdTrack      uint16
	cdLoop       bool
	cdBtnCursor  uint8
	cdElapsedFrm uint32 // 60fps frames elapsed on current track
	cdElapsedMin uint16
	cdElapsedSec uint16
	cdEqLevels   [8]uint8
	cdEqDirty    bool

	// Backup RAM Memory Manager state.
	mem           buramManager
	memCursor     uint8
	memConfirm    uint8
	memStatus     uint8 // 0=none, 1=deleted, 2=formatted
	memCursorOnly bool
	prevMemCursor uint8
}

func (g *cdBIOSGame) Layout(outsideWidth, outsideHeight int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

//go:noinline
func (g *cdBIOSGame) initIfNeeded() {
	if g.initialized {
		return
	}
	g.initialized = true
	g.activeScreen = screenIntro
	g.introFrame = 0
	g.introInit()
	fillAuroraRaster11(&g.menuRaster, &menuAuroraStops)
	g.screenDirty = true
	g.uiDirty = true
	g.cdTrack = minAudioTrack
	g.cdLoop = true
	biosInitHardware()
	if isDesktopHost {
		g.mem.load()
	}
	csb.Start(biosSoundBank)
}

// 7 rich cosmic twilight RGB333 stops shared seamlessly by the intro and Home menu.
var menuAuroraStops = [7][3]uint8{
	{0, 0, 1}, // y = 0:   deep space zenith
	{2, 0, 4}, // y = 40:  cosmic indigo
	{4, 1, 5}, // y = 80:  deep twilight violet
	{3, 2, 6}, // y = 120: starry royal lavender
	{0, 4, 5}, // y = 140: luminous aurora teal
	{1, 2, 5}, // y = 180: midnight navy
	{0, 0, 2}, // y = 200: deep ocean horizon
}

// 11 fixed scanlines (multiples of 20, 0..200 -> 10 HBlank ISRs/frame, 24 scanlines
// of margin before VBlank) shared by the intro aurora and menu twilight sky.
// Each pair {a, b} blends stop a and stop b at 50% (a == b selects stop a directly).
var auroraBands11 = [11][2]uint8{
	{0, 0}, // y = 0
	{0, 1}, // y = 20
	{1, 1}, // y = 40
	{1, 2}, // y = 60
	{2, 2}, // y = 80
	{2, 3}, // y = 100
	{3, 3}, // y = 120
	{4, 4}, // y = 140
	{4, 5}, // y = 160
	{5, 5}, // y = 180
	{6, 6}, // y = 200
}

// fillAuroraRaster11 populates an 11-band CRAM[0] HBlank RasterTable directly
// (10 HBlank ISRs/frame, step=20, zero sorting or Q12 overhead).
func fillAuroraRaster11(tbl *palette.RasterTable, stopRGB *[7][3]uint8) {
	tbl.Count = 11
	var line uint8
	for i := uint8(0); i < 11; i++ {
		a, b := auroraBands11[i][0], auroraBands11[i][1]
		r := (stopRGB[a][0] + stopRGB[b][0] + 1) >> 1
		gr := (stopRGB[a][1] + stopRGB[b][1] + 1) >> 1
		bl := (stopRGB[a][2] + stopRGB[b][2] + 1) >> 1
		sp := &tbl.Splits[i]
		sp.Line = line
		sp.StartIndex = 0
		sp.Count = 1
		sp.Colors[0] = (uint16(bl) << 9) | (uint16(gr) << 5) | (uint16(r) << 1)
		line += 20
	}
}

func (g *cdBIOSGame) leaveIntro() {
	g.seamlessHome = false
	g.introLeave()
	if g.seamlessHome {
		g.activeScreen = screenHome
		g.uiDirty = true
		return
	}
	g.switchScreen(screenHome)
}

// setPlaneBRainbow paints the 6-row Nyan-Cat rainbow ribbon onto Plane B rows 7..12
// (Home screen) or clears it back to dark space (CD Player, Memory Manager, disc boot).
//
//go:noinline
func setPlaneBRainbow(screen *chibiten.Screen, enabled bool) {
	for x := uint8(0); x < 40; x++ {
		for i := uint8(0); i < 6; i++ {
			var t uint16
			if enabled {
				t = tileRainbowBase + uint16(i)
			}
			setUITile(screen, chibiten.PlaneB, x, 7+i, t)
		}
	}
}

//go:noinline
func (g *cdBIOSGame) setMenuEffects(screen *chibiten.Screen, enabled bool) {
	if enabled && g.seamlessHome {
		// Intro already armed the identical menuAuroraStops raster and Shadow/Highlight;
		// return directly for a 100% flicker-free handoff.
		g.menuEffectsOn = true
		return
	}
	g.introClearOverlay()
	if enabled {
		_ = palette.ApplyRasterTable(screen, &g.menuRaster)
	} else {
		palette.ClearRasterTable(screen)
	}
	setPlaneBRainbow(screen, enabled && g.activeScreen == screenHome)
	palette.SetShadowHighlight(screen, enabled)
	g.menuEffectsOn = enabled
}

// prepareDiscBootVDP resets Direct Color overlay, HBlank raster table, and Shadow/Highlight
// so booted Sega CD games inherit a 100% clean VDP state.
func (g *cdBIOSGame) prepareDiscBootVDP(screen *chibiten.Screen) {
	g.setMenuEffects(screen, false)
}

func (g *cdBIOSGame) tryBootDisc(screen *chibiten.Screen) {
	g.prepareDiscBootVDP(screen)
	if g.bgmPlaying {
		csb.StopBGM()
		g.bgmPlaying = false
	}
	csb.Stop()
	if !biosBootDisc() {
		csb.Start(biosSoundBank)
		csb.PlayBGM(bgmBiosTheme)
		g.bgmPlaying = true
		g.setMenuEffects(screen, true)
		g.bootNotice = 1
		g.uiDirty = true
	}
}

func (g *cdBIOSGame) Update() error {
	g.initIfNeeded()
	g.frame++

	// Gentle scrolling starfield on Plane B.
	if g.frame&1 == 0 {
		g.scrollX--
	}

	btns := input.PadState(0)
	pressed := btns &^ g.prevBtns
	g.prevBtns = btns

	// Update CD Audio elapsed timer & animated equalizer bars.
	g.tickCDPlayer()

	// Refresh Home screen automatically whenever Sub-CPU CDD ready state changes.
	if g.activeScreen == screenHome {
		ready := biosDiscReady()
		if ready != g.lastDiscReady {
			g.lastDiscReady = ready
			g.uiDirty = true
		}
	}

	switch g.activeScreen {
	case screenIntro:
		g.updateIntro(pressed)
	case screenHome:
		g.updateHome(pressed)
	case screenCDPlayer:
		g.updateCDPlayer(pressed)
	case screenMemory:
		g.updateMemory(pressed)
	}

	return nil
}

func (g *cdBIOSGame) updateIntro(pressed input.Button) {
	if pressed&(input.BtnStart|input.BtnA|input.BtnB|input.BtnC) != 0 {
		g.leaveIntro()
		return
	}
	g.introFrame++
	if g.introFrame >= introDurationFrames {
		g.leaveIntro()
	}
}

func (g *cdBIOSGame) switchScreen(next biosScreen) {
	g.activeScreen = next
	g.screenDirty = true
	g.uiDirty = true
	g.memConfirm = memConfirmNone
	g.memStatus = 0
	if next == screenCDPlayer {
		if g.bgmPlaying {
			csb.StopBGM()
			g.bgmPlaying = false
		}
	} else if !g.bgmPlaying && biosTrackState() != audio.TrackPlaying {
		csb.PlayBGM(bgmBiosTheme)
		g.bgmPlaying = true
	}
	if next == screenMemory {
		g.mem.load()
		if g.mem.entryCount > 0 && g.memCursor >= g.mem.entryCount {
			g.memCursor = g.mem.entryCount - 1
		}
	}
}

func stepCursor(cur, count uint8, dec, inc bool) (uint8, bool) {
	if count == 0 {
		return cur, false
	}
	changed := false
	if dec {
		if cur == 0 {
			cur = count - 1
		} else {
			cur--
		}
		changed = true
	}
	if inc {
		cur++
		if cur >= count {
			cur = 0
		}
		changed = true
	}
	return cur, changed
}

func (g *cdBIOSGame) updateHome(pressed input.Button) {
	if next, ok := stepCursor(g.homeCursor, homeOptCount, pressed&input.BtnUp != 0, pressed&input.BtnDown != 0); ok {
		g.homeCursor = next
		g.bootNotice = 0
		g.uiDirty = true
	}
	if pressed&(input.BtnA|input.BtnStart) != 0 {
		switch g.homeCursor {
		case homeOptBoot:
			g.bootPending = true
		case homeOptPlayer:
			g.switchScreen(screenCDPlayer)
		case homeOptMemory:
			g.memCursor = 0
			g.switchScreen(screenMemory)
		}
	}
}

func (g *cdBIOSGame) tickCDPlayer() {
	state := biosTrackState()
	if state == audio.TrackPlaying {
		g.cdElapsedFrm++
		if g.cdElapsedFrm >= 60 {
			g.cdElapsedFrm = 0
			g.cdElapsedSec++
			if g.cdElapsedSec >= 60 {
				g.cdElapsedSec = 0
				if g.cdElapsedMin < 99 {
					g.cdElapsedMin++
				}
			}
			if g.activeScreen == screenCDPlayer {
				g.uiDirty = true
			}
		}
		// Animate 8 equalizer bars smoothly every 4 frames.
		if g.frame&3 == 0 {
			phase := uint8(g.frame >> 2)
			for i := uint8(0); i < 8; i++ {
				// Deterministic musical wave pattern per band.
				v := ((phase*(i+3) + i*5) ^ (phase >> 1)) & 7
				if v < 1 {
					v = 1
				}
				g.cdEqLevels[i] = v + 1 // 1..8
			}
			if g.activeScreen == screenCDPlayer {
				g.cdEqDirty = true
			}
		}
	} else if g.frame&3 == 0 {
		decayed := false
		for i := 0; i < 8; i++ {
			if g.cdEqLevels[i] > 0 {
				g.cdEqLevels[i]--
				decayed = true
			}
		}
		if decayed && g.activeScreen == screenCDPlayer {
			g.cdEqDirty = true
		}
	}
}

func (g *cdBIOSGame) resetCDTimer() {
	g.cdElapsedFrm = 0
	g.cdElapsedMin = 0
	g.cdElapsedSec = 0
}

func (g *cdBIOSGame) updateCDPlayer(pressed input.Button) {
	if pressed&input.BtnB != 0 {
		g.switchScreen(screenHome)
		return
	}
	if next, ok := stepCursor(g.cdBtnCursor, cdBtnCount, pressed&input.BtnLeft != 0, pressed&input.BtnRight != 0); ok {
		g.cdBtnCursor = next
	}
	if pressed&input.BtnUp != 0 {
		g.stepTrack(1)
	}
	if pressed&input.BtnDown != 0 {
		g.stepTrack(-1)
	}
	if pressed&input.BtnC != 0 {
		g.cdLoop = !g.cdLoop
		g.uiDirty = true
	}
	if pressed&(input.BtnA|input.BtnStart) != 0 {
		switch g.cdBtnCursor {
		case cdBtnPlay:
			if biosTrackState() == audio.TrackPaused && biosCurrentTrack() == g.cdTrack {
				biosResumeTrack()
			} else {
				g.resetCDTimer()
				biosPlayTrack(g.cdTrack, g.cdLoop)
			}
		case cdBtnPause:
			if biosTrackState() == audio.TrackPaused {
				biosResumeTrack()
			} else if biosTrackState() == audio.TrackPlaying {
				biosPauseTrack()
			}
		case cdBtnStop:
			biosStopTrack()
			g.resetCDTimer()
		case cdBtnPrev:
			g.stepTrack(-1)
		case cdBtnNext:
			g.stepTrack(1)
		case cdBtnLoop:
			g.cdLoop = !g.cdLoop
		}
		g.uiDirty = true
	}
}

func (g *cdBIOSGame) stepTrack(delta int16) {
	wasPlaying := biosTrackState() == audio.TrackPlaying
	next := int16(g.cdTrack) + delta
	if next < int16(minAudioTrack) {
		next = int16(maxAudioTrack)
	} else if next > int16(maxAudioTrack) {
		next = int16(minAudioTrack)
	}
	g.cdTrack = uint16(next)
	g.resetCDTimer()
	if wasPlaying {
		biosPlayTrack(g.cdTrack, g.cdLoop)
	}
	g.uiDirty = true
}

func (g *cdBIOSGame) updateMemory(pressed input.Button) {
	if g.memConfirm != memConfirmNone {
		if pressed&(input.BtnA|input.BtnStart) != 0 {
			if g.memConfirm == memConfirmDelete {
				if g.memCursor < g.mem.entryCount && biosDeleteBURAMEntry(&g.mem, g.memCursor) {
					if g.mem.entryCount == 0 {
						g.memCursor = 0
					} else if g.memCursor >= g.mem.entryCount {
						g.memCursor = g.mem.entryCount - 1
					}
					g.memStatus = 1
				}
			} else if g.memConfirm == memConfirmFormat {
				biosFormatBURAMAll(&g.mem)
				g.memCursor = 0
				g.memStatus = 2
			}
		} else if pressed&input.BtnB == 0 {
			return
		}
		g.memConfirm = memConfirmNone
		g.memCursorOnly = false
		g.uiDirty = true
		return
	}

	if pressed&input.BtnB != 0 {
		g.switchScreen(screenHome)
		return
	}
	if next, ok := stepCursor(g.memCursor, g.mem.entryCount, pressed&input.BtnUp != 0, pressed&input.BtnDown != 0); ok {
		g.memCursor = next
		if g.memStatus == 0 && !g.uiDirty {
			g.memCursorOnly = true
		} else {
			g.memStatus = 0
			g.memCursorOnly = false
		}
		g.uiDirty = true
	}
	if pressed&input.BtnA != 0 && g.mem.entryCount > 0 {
		g.memConfirm = memConfirmDelete
	} else if pressed&input.BtnC != 0 {
		g.memConfirm = memConfirmFormat
	} else {
		return
	}
	g.memStatus = 0
	g.memCursorOnly = false
	g.uiDirty = true
}

//go:noinline
func (g *cdBIOSGame) initVDP(screen *chibiten.Screen) {
	g.vdpInit = true

	screen.BeginBulkLoad()

	// Load Palettes 0..2 (3-palette Chibiten logo) and Palette 3 (UI chrome/font/stars).
	// Keep CRAM[0] black ({0,0,0}) during the blanked bulk load so display-off output stays
	// pure black with zero mid-frame navy tear; it switches to {0,0,1} cleanly at first VBlank.
	for p := uint8(0); p < 4; p++ {
		for idx := uint8(0); idx < 16; idx++ {
			var c [3]uint8
			if p < 3 {
				c = logoPalettes[p][idx]
			} else {
				c = uiPalette3[idx]
			}
			screen.SetPaletteColor(p, idx, c[0], c[1], c[2])
		}
	}
	screen.SetBackdrop(0, 0)

	// Upload UI chrome + 3-color font tiles + Shadow/Highlight operator tiles.
	loadUIAndFontTiles(screen)

	// Decompress ZX0 Chibiten logo tile bank and upload to VRAM.
	compress.ZX0UnpackString(logoTilesZX0, logoTileBuf[:])
	screen.LoadRawTiles(tileLogoBase, logoTileBuf[:], logoUniqueTiles)
	g.loadIntroTilesBulk(screen)

	// Populate Plane B with pure starry space across all 32 wrap rows.
	// The 6-color Nyan-Cat rainbow ribbon is painted progressively onto rows 7..12
	// as Pure Cat Paprika flies across the sky (zero bottom-of-screen wrap leak!).
	for y := uint8(0); y < 32; y++ {
		for x := uint8(0); x < 64; x++ {
			var tile uint16
			h := (uint16(x)*17 + uint16(y)*31) & 31
			if h == 0 {
				tile = tileStarBright
			} else if h == 7 || h == 19 {
				tile = tileStarDim
			}
			setUITile(screen, chibiten.PlaneB, x, y, tile)
		}
	}
	// Flush logoTileBuf to VRAM while display is still blanked so drawChibitenLogo
	// can safely reuse logoTileBuf for logoNametableZX0 without aliasing.
	screen.Commit()
}

func (g *cdBIOSGame) Draw(screen *chibiten.Screen) {
	justInitVDP := !g.vdpInit
	if justInitVDP {
		g.initVDP(screen)
	}

	if g.bootPending {
		g.bootPending = false
		g.tryBootDisc(screen)
	}

	if g.activeScreen != screenIntro && !g.menuEffectsOn {
		g.setMenuEffects(screen, true)
	}
	if g.seamlessHome && g.activeScreen == screenHome {
		g.introFinishHome(screen)
	}

	if g.screenDirty {
		g.screenDirty = false
		g.uiDirty = false
		g.cdEqDirty = false
		if !justInitVDP {
			screen.BeginBulkLoad()
			screen.Commit()
			screen.ClearPlane(chibiten.PlaneA)
			screen.ClearPlane(chibiten.PlaneWindow)
		}
		if g.activeScreen == screenHome {
			screen.DockWindowBottom(10) // rows 18..27 pinned to non-scrolling Window plane
		} else {
			screen.HideWindow()
		}
		if g.activeScreen != screenIntro {
			setPlaneBRainbow(screen, g.activeScreen == screenHome)
		}
		switch g.activeScreen {
		case screenIntro:
			g.drawIntroStatic(screen)
		case screenHome:
			g.drawHomeStatic(screen)
			g.drawHomeDynamic(screen)
		case screenCDPlayer:
			g.drawCDPlayerStatic(screen)
			g.drawCDPlayerDynamic(screen)
			g.drawCDEqualizer(screen)
		case screenMemory:
			g.drawMemoryStatic(screen)
			g.drawMemoryDynamic(screen)
		}
		screen.EndBulkLoad()
		if g.activeScreen == screenIntro {
			g.introEnter(screen)
		}
		if justInitVDP {
			// Switch backdrop CRAM[0] to deep space navy {0,0,1} on the first active VBlank
			// and launch the 132 BPM BIOS theme in exact sync with intro frame 0.
			screen.SetPaletteColor(0, 0, 0, 0, 1)
			csb.PlayBGM(bgmBiosTheme)
			g.bgmPlaying = true
		}
	} else {
		if g.uiDirty && !g.seamlessHome {
			g.uiDirty = false
			switch g.activeScreen {
			case screenHome:
				g.drawHomeDynamic(screen)
			case screenCDPlayer:
				g.drawCDPlayerDynamic(screen)
			case screenMemory:
				g.drawMemoryDynamic(screen)
			}
		}
		if g.cdEqDirty && g.activeScreen == screenCDPlayer {
			g.cdEqDirty = false
			g.drawCDEqualizer(screen)
		}
	}

	switch g.activeScreen {
	case screenIntro:
		g.drawIntroFrame(screen)
		return
	case screenHome:
		applyHomeHardwareShowcase(screen, g.frame, g.scrollX, g.homeCursor, !g.seamlessHome)
	case screenCDPlayer:
		applyCDPlayerHardwareEffects(screen, g.frame, g.scrollX, g.cdBtnCursor)
	case screenMemory:
		applyMemoryHardwareEffects(screen, g.frame, g.scrollX, g.mem.entryCount, g.memCursor)
	}
	screen.Commit()
}

var (
	homeStaticLabels = [2]uiLabel{
		{7, 18, tileFontWhite, "CHIBITEN UNIVERSAL CD BIOS"},
		{6, 26, tileFontCyan, "UP/DN:SELECT  A/START:OPEN"},
	}
	homeOptLabels = [homeOptCount]string{
		"BOOT DISC",
		"CD PLAYER",
		"MEMORY   ",
	}
	cdPlayerLabels = [7]uiLabel{
		{12, 2, tileFontCyan, "CD AUDIO PLAYER"},
		{4, 5, tileFontCyan, "TRACK:"},
		{17, 5, tileFontCyan, "STATE:"},
		{4, 7, tileFontCyan, "TIME :"},
		{17, 7, tileFontCyan, "LOOP :"},
		{4, 10, tileFontCyan, "SPECTRUM ANALYZER"},
		{3, 25, tileFontCyan, "L/R:BTN  A:ACT  U/D:TRK  B:BACK"},
	}
	cdBtnLabels = [cdBtnCount]string{
		"[PLAY]", "[PAUSE]", "[STOP]", "[PREV]", "[NEXT]", "[LOOP]",
	}
	memoryStaticLabels = [7]uiLabel{
		{11, 2, tileFontCyan, "BACKUP RAM MEMORY"},
		{4, 5, tileFontCyan, "USED:"},
		{13, 5, tileFontWhite, "/125 BLK"},
		{24, 5, tileFontCyan, "FREE:"},
		{5, 9, tileFontCyan, "SAVE FILE"},
		{24, 9, tileFontCyan, "BLOCKS"},
		{4, 25, tileFontCyan, "A:DELETE  C:FORMAT  B:BACK"},
	}
)

// drawChibitenLogo unpacks the shared 38x16 (304x128 px) 3-palette Chibiten
// angel + chrome wordmark onto Plane A starting at tile row startRow.
//
//go:noinline
func drawChibitenLogo(screen *chibiten.Screen, startRow uint8) {
	compress.ZX0UnpackString(logoNametableZX0, logoTileBuf[:logoNametableBytes])
	off := 0
	for ty := uint8(0); ty < logoRows; ty++ {
		for tx := uint8(0); tx < logoCols; tx++ {
			cell := (uint16(logoTileBuf[off]) << 8) | uint16(logoTileBuf[off+1])
			off += 2
			if cell == 0 {
				continue
			}
			localIdx := cell & 0x07FF
			pal := uint8((cell >> 13) & 3)
			hFlip := (cell & (1 << 11)) != 0
			vFlip := (cell & (1 << 12)) != 0
			screen.SetTile(chibiten.PlaneA, 1+tx, startRow+ty, tileLogoBase+(localIdx-1), pal, hFlip, vFlip, true)
		}
	}
}

func (g *cdBIOSGame) drawHomeStatic(screen *chibiten.Screen) {
	// Center the 38x16 (304x128 px) 3-palette Chibiten logo at cols 1..38, rows 1..16.
	drawChibitenLogo(screen, 1)
	// Version banner, rule, and static menu labels on the docked Window plane (rows 18..27).
	drawLabelsOn(screen, chibiten.PlaneWindow, homeStaticLabels[:])
	drawRuleOn(screen, chibiten.PlaneWindow, 4, 19, 32)
	for i := uint8(0); i < homeOptCount; i++ {
		drawTextOn(screen, chibiten.PlaneWindow, 16, 20+i, homeOptLabels[i], tileFontWhite)
	}
	g.homeDrawn = false
}

//go:noinline
func (g *cdBIOSGame) drawHomeNotice(screen *chibiten.Screen, ready bool) {
	clearRowOn(screen, chibiten.PlaneWindow, 4, 24, 32)
	var notice string
	var nx uint8
	nFont := tileFontGold
	if g.bootNotice != 0 {
		nx, notice = 12, "NO DISC DETECTED"
	} else if ready {
		nx, notice, nFont = 6, "MEGA CD READY - PRESS START", tileFontCyan
	}
	if len(notice) > 0 {
		drawTextOn(screen, chibiten.PlaneWindow, nx, 24, notice, nFont)
	}
}

//go:noinline
func (g *cdBIOSGame) drawHomeDynamic(screen *chibiten.Screen) {
	ready := biosDiscReady()
	if !g.homeDrawn {
		drawTextOn(screen, chibiten.PlaneWindow, 14, 20+g.homeCursor, ">", tileFontGold)
		g.drawHomeNotice(screen, ready)
		g.prevHomeCursor = g.homeCursor
		g.prevHomeDiscReady = ready
		g.prevHomeBootNotice = g.bootNotice
		g.homeDrawn = true
		return
	}

	if g.homeCursor != g.prevHomeCursor {
		setUITile(screen, chibiten.PlaneWindow, 14, 20+g.prevHomeCursor, 0)
		drawTextOn(screen, chibiten.PlaneWindow, 14, 20+g.homeCursor, ">", tileFontGold)
		g.prevHomeCursor = g.homeCursor
	}
	if g.bootNotice != g.prevHomeBootNotice || ready != g.prevHomeDiscReady {
		g.drawHomeNotice(screen, ready)
		g.prevHomeBootNotice = g.bootNotice
		g.prevHomeDiscReady = ready
	}
}

var (
	cdPlayerRuleRows = [3]uint8{3, 9, 19}
	memoryRuleRows   = [3]uint8{3, 8, 21}
)

func (g *cdBIOSGame) drawCDPlayerStatic(screen *chibiten.Screen) {
	drawLabelsOn(screen, chibiten.PlaneA, cdPlayerLabels[:])
	drawRules(screen, 2, 36, cdPlayerRuleRows[:])
	drawText(screen, 13, 7, ":", tileFontWhite)
	// Static transport button labels highlighted by hardware S/H pills (0 tiles written on cursor move).
	for i := uint8(0); i < cdBtnCount; i++ {
		r := cdBtnRects[i]
		drawText(screen, r[0], r[1], cdBtnLabels[i], tileFontWhite)
	}
}

//go:noinline
func (g *cdBIOSGame) drawCDPlayerDynamic(screen *chibiten.Screen) {
	drawUint(screen, 11, 5, g.cdTrack, 2, tileFontGold)
	stText := "STOPPED"
	stFont := tileFontWhite
	switch biosTrackState() {
	case audio.TrackPlaying:
		stText = "PLAYING"
		stFont = tileFontGold
	case audio.TrackPaused:
		stText = "PAUSED "
	}
	drawText(screen, 24, 5, stText, stFont)
	drawUint(screen, 11, 7, g.cdElapsedMin, 2, tileFontWhite)
	drawUint(screen, 14, 7, g.cdElapsedSec, 2, tileFontWhite)

	loopText := "OFF"
	loopFont := tileFontWhite
	if g.cdLoop {
		loopText = "ON "
		loopFont = tileFontGold
	}
	drawText(screen, 24, 7, loopText, loopFont)
}

//go:noinline
func (g *cdBIOSGame) drawCDEqualizer(screen *chibiten.Screen) {
	// 8 vertical bars, each 3 tiles wide (with 1 tile gap), 6 rows tall (rows 12..17).
	for b := uint8(0); b < 8; b++ {
		lvl := g.cdEqLevels[b] // 0..8
		bx := 4 + b*4
		// Map lvl (0..8) onto 6 tile rows (rows 17 down to 12).
		for rowOff := uint8(0); rowOff < 6; rowOff++ {
			y := 17 - rowOff
			var tile uint16
			if lvl > rowOff {
				idx := lvl - rowOff
				if idx > 8 {
					idx = 8
				}
				tile = tileEqBase + uint16(idx-1)
			}
			setUITile(screen, chibiten.PlaneA, bx, y, tile)
			setUITile(screen, chibiten.PlaneA, bx+1, y, tile)
		}
	}
}

func (g *cdBIOSGame) drawMemoryStatic(screen *chibiten.Screen) {
	drawLabelsOn(screen, chibiten.PlaneA, memoryStaticLabels[:])
	drawRules(screen, 2, 36, memoryRuleRows[:])
	g.memCursorOnly = false
}

//go:noinline
func (g *cdBIOSGame) drawMemoryDynamic(screen *chibiten.Screen) {
	if g.memCursorOnly {
		g.memCursorOnly = false
		if g.memCursor != g.prevMemCursor {
			setUITile(screen, chibiten.PlaneA, 3, 11+g.prevMemCursor, 0)
			if g.memCursor < g.mem.entryCount {
				drawText(screen, 3, 11+g.memCursor, ">", tileFontGold)
			}
			g.prevMemCursor = g.memCursor
		}
		return
	}

	drawUint(screen, 10, 5, g.mem.usedBlocks, 3, tileFontGold)
	drawUint(screen, 30, 5, g.mem.freeBlocks, 3, tileFontGold)

	// 25-tile capacity bar on row 7 (each tile = 5 blocks, zero division).
	var filled uint8
	for rem := g.mem.usedBlocks + 4; rem >= 5; rem -= 5 {
		filled++
	}
	for i := uint8(0); i < 25; i++ {
		tile := tileBarEmpty
		if i < filled {
			tile = tileBarFull
		}
		setUITile(screen, chibiten.PlaneA, 7+i, 7, tile)
	}

	// Render up to 10 save entries on rows 11..20 (static white text + gold '>' cursor + S/H bar).
	for i := uint8(0); i < maxSaveEntries; i++ {
		y := 11 + i
		clearRow(screen, 3, y, 34)
		if i < g.mem.entryCount {
			e := g.mem.entries[i]
			if i == g.memCursor {
				drawText(screen, 3, y, ">", tileFontGold)
			}
			drawTextBytes(screen, 5, y, e.name[:], tileFontWhite)
			drawUint(screen, 24, y, e.blocks, 3, tileFontWhite)
			drawText(screen, 28, y, "BLK", tileFontWhite)
		}
	}
	if g.mem.entryCount == 0 {
		drawText(screen, 12, 13, "NO SAVED DATA", tileFontWhite)
	}
	g.prevMemCursor = g.memCursor

	// Confirmation / status bar on row 23.
	clearRow(screen, 2, 23, 36)
	var msg string
	var mx uint8
	mFont := tileFontGold
	switch g.memConfirm {
	case memConfirmDelete:
		mx, msg = 5, "DELETE SAVE?  A:YES  B:NO"
	case memConfirmFormat:
		mx, msg = 4, "FORMAT 8KB RAM? A:YES B:NO"
	default:
		mFont = tileFontCyan
		if g.memStatus == 1 {
			mx, msg = 12, "SAVE DELETED!"
		} else if g.memStatus == 2 {
			mx, msg = 10, "MEMORY FORMATTED!"
		}
	}
	if len(msg) > 0 {
		drawText(screen, mx, 23, msg, mFont)
	}
}
