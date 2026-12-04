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
	"github.com/danicat/chibiten/compress"
	"github.com/danicat/chibiten/input"
)

type biosScreen uint8

const (
	screenHome biosScreen = iota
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
)

// Static WRAM buffer for ZX0-unpacked Chibiten logo tiles (6,976 B).
var logoTileBuf [logoRawTileBytes]byte

type cdBIOSGame struct {
	initialized bool
	vdpInit     bool
	frame       uint32
	prevBtns    input.Button
	scrollX     int16

	activeScreen biosScreen
	screenDirty  bool // full Plane A redraw needed
	uiDirty      bool // incremental UI update needed

	// Home screen state.
	homeCursor    uint8
	bootNotice    uint8 // 0=none, 1=checking/no-disc message
	lastDiscReady bool

	// CD Audio Player state.
	cdTrack      uint16
	cdLoop       bool
	cdBtnCursor  uint8
	cdElapsedFrm uint32 // 60fps frames elapsed on current track
	cdElapsedSec uint16
	cdEqLevels   [8]uint8
	cdEqDirty    bool

	// Backup RAM Memory Manager state.
	mem        buramManager
	memCursor  uint8
	memConfirm uint8
	memStatus  uint8 // 0=none, 1=deleted, 2=formatted
}

func (g *cdBIOSGame) Layout(outsideWidth, outsideHeight int) (int, int) {
	return chibiten.ScreenWidth, chibiten.ScreenHeight
}

func (g *cdBIOSGame) initIfNeeded() {
	if g.initialized {
		return
	}
	g.initialized = true
	g.activeScreen = screenHome
	g.screenDirty = true
	g.uiDirty = true
	g.cdTrack = minAudioTrack
	g.cdLoop = true
	biosInitHardware()
	g.mem.load()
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
	case screenHome:
		g.updateHome(pressed)
	case screenCDPlayer:
		g.updateCDPlayer(pressed)
	case screenMemory:
		g.updateMemory(pressed)
	}

	return nil
}

func (g *cdBIOSGame) switchScreen(next biosScreen) {
	g.activeScreen = next
	g.screenDirty = true
	g.uiDirty = true
	g.memConfirm = memConfirmNone
	g.memStatus = 0
	if next == screenMemory {
		g.mem.load()
		if g.mem.entryCount > 0 && g.memCursor >= g.mem.entryCount {
			g.memCursor = g.mem.entryCount - 1
		}
	}
}

func (g *cdBIOSGame) updateHome(pressed input.Button) {
	if pressed&input.BtnUp != 0 {
		if g.homeCursor == 0 {
			g.homeCursor = homeOptCount - 1
		} else {
			g.homeCursor--
		}
		g.bootNotice = 0
		g.uiDirty = true
	}
	if pressed&input.BtnDown != 0 {
		g.homeCursor++
		if g.homeCursor >= homeOptCount {
			g.homeCursor = 0
		}
		g.bootNotice = 0
		g.uiDirty = true
	}
	if pressed&(input.BtnA|input.BtnStart) != 0 {
		switch g.homeCursor {
		case homeOptBoot:
			if !biosBootDisc() {
				g.bootNotice = 1
				g.uiDirty = true
			}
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
			if g.cdElapsedSec < 5999 {
				g.cdElapsedSec++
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

func (g *cdBIOSGame) updateCDPlayer(pressed input.Button) {
	if pressed&input.BtnB != 0 {
		g.switchScreen(screenHome)
		return
	}
	if pressed&input.BtnLeft != 0 {
		if g.cdBtnCursor == 0 {
			g.cdBtnCursor = cdBtnCount - 1
		} else {
			g.cdBtnCursor--
		}
		g.uiDirty = true
	}
	if pressed&input.BtnRight != 0 {
		g.cdBtnCursor++
		if g.cdBtnCursor >= cdBtnCount {
			g.cdBtnCursor = 0
		}
		g.uiDirty = true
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
				g.cdElapsedFrm = 0
				g.cdElapsedSec = 0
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
			g.cdElapsedFrm = 0
			g.cdElapsedSec = 0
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
	g.cdElapsedFrm = 0
	g.cdElapsedSec = 0
	if wasPlaying {
		biosPlayTrack(g.cdTrack, g.cdLoop)
	}
	g.uiDirty = true
}

func (g *cdBIOSGame) updateMemory(pressed input.Button) {
	if g.memConfirm != memConfirmNone {
		if pressed&input.BtnB != 0 {
			g.memConfirm = memConfirmNone
			g.uiDirty = true
			return
		}
		if pressed&(input.BtnA|input.BtnStart) != 0 {
			if g.memConfirm == memConfirmDelete {
				if g.mem.deleteEntry(g.memCursor) {
					if g.mem.entryCount > 0 && g.memCursor >= g.mem.entryCount {
						g.memCursor = g.mem.entryCount - 1
					} else if g.mem.entryCount == 0 {
						g.memCursor = 0
					}
					g.memStatus = 1
				}
			} else if g.memConfirm == memConfirmFormat {
				g.mem.formatAll()
				g.memCursor = 0
				g.memStatus = 2
			}
			g.memConfirm = memConfirmNone
			g.uiDirty = true
		}
		return
	}

	if pressed&input.BtnB != 0 {
		g.switchScreen(screenHome)
		return
	}
	if pressed&input.BtnUp != 0 && g.mem.entryCount > 0 {
		if g.memCursor == 0 {
			g.memCursor = g.mem.entryCount - 1
		} else {
			g.memCursor--
		}
		g.memStatus = 0
		g.uiDirty = true
	}
	if pressed&input.BtnDown != 0 && g.mem.entryCount > 0 {
		g.memCursor++
		if g.memCursor >= g.mem.entryCount {
			g.memCursor = 0
		}
		g.memStatus = 0
		g.uiDirty = true
	}
	if pressed&input.BtnA != 0 && g.mem.entryCount > 0 {
		g.memConfirm = memConfirmDelete
		g.memStatus = 0
		g.uiDirty = true
	}
	if pressed&input.BtnC != 0 {
		g.memConfirm = memConfirmFormat
		g.memStatus = 0
		g.uiDirty = true
	}
}

func (g *cdBIOSGame) initVDP(screen *chibiten.Screen) {
	if g.vdpInit {
		return
	}
	g.vdpInit = true

	screen.BeginBulkLoad()

	// Load Palettes 0..2 for the 3-palette Chibiten logo (up to 46 simultaneous colors).
	for p := uint8(0); p < 3; p++ {
		for idx := uint8(0); idx < 16; idx++ {
			c := logoPalettes[p][idx]
			screen.SetPaletteColor(p, idx, c[0], c[1], c[2])
		}
	}

	// Palette 3: BIOS UI chrome, bitmap font, cursor, stars, and equalizer bars.
	screen.SetPaletteColor(3, 0, 0, 1, 3) // backdrop: deep night sky indigo
	screen.SetPaletteColor(3, uiColDarkPanel, 0, 1, 2)
	screen.SetPaletteColor(3, uiColBorder, 2, 3, 5)
	screen.SetPaletteColor(3, uiColWhite, 7, 7, 7)
	screen.SetPaletteColor(3, uiColGold, 7, 6, 1)
	screen.SetPaletteColor(3, uiColCyan, 2, 6, 7)
	screen.SetPaletteColor(3, uiColLavender, 5, 5, 7)
	screen.SetPaletteColor(3, uiColGreen, 1, 6, 3)
	screen.SetPaletteColor(3, uiColAmber, 7, 5, 1)
	screen.SetPaletteColor(3, uiColRed, 7, 2, 2)
	screen.SetPaletteColor(3, uiColStarDim, 3, 4, 6)
	screen.SetPaletteColor(3, uiColStarHi, 6, 7, 7)
	screen.SetPaletteColor(3, uiColSkyLow, 1, 2, 4)
	screen.SetPaletteColor(3, uiColSkyMid, 1, 3, 5)
	screen.SetPaletteColor(3, uiColCloud, 4, 5, 6)
	screen.SetPaletteColor(3, uiColShadow, 0, 0, 1)
	screen.SetBackdrop(3, 0)

	// Upload UI chrome + 3-color font tiles.
	loadUIAndFontTiles(screen)

	// Decompress ZX0 Chibiten logo tile bank and upload to VRAM.
	compress.ZX0UnpackString(logoTilesZX0, logoTileBuf[:])
	screen.LoadRawTiles(tileLogoBase, logoTileBuf[:], logoUniqueTiles)

	// Populate Plane B with an animated twilight sky & starfield backdrop.
	for y := uint8(0); y < 23; y++ {
		for x := uint8(0); x < 64; x++ {
			h := (uint16(x)*17 + uint16(y)*31) & 31
			if h == 0 {
				screen.SetTile(chibiten.PlaneB, x, y, tileStarBright, 3, false, false, false)
			} else if h == 7 || h == 19 {
				screen.SetTile(chibiten.PlaneB, x, y, tileStarDim, 3, false, false, false)
			}
		}
	}
	for x := uint8(0); x < 64; x++ {
		screen.SetTile(chibiten.PlaneB, x, 24, tileHorizon1, 3, false, false, false)
		screen.SetTile(chibiten.PlaneB, x, 25, tileHorizon2, 3, false, false, false)
		screen.SetTile(chibiten.PlaneB, x, 26, tileHorizon2, 3, false, false, false)
		screen.SetTile(chibiten.PlaneB, x, 27, tileHorizon2, 3, false, false, false)
	}

	screen.EndBulkLoad()
}

func (g *cdBIOSGame) Draw(screen *chibiten.Screen) {
	g.initIfNeeded()
	g.initVDP(screen)

	if g.screenDirty {
		g.screenDirty = false
		g.uiDirty = false
		g.cdEqDirty = false
		screen.BeginBulkLoad()
		screen.ClearPlane(chibiten.PlaneA)
		screen.ClearPlane(chibiten.PlaneWindow)
		switch g.activeScreen {
		case screenHome:
			screen.DockWindowBottom(10) // rows 18..27 pinned to non-scrolling Window plane
			g.drawHomeStatic(screen)
			g.drawHomeDynamic(screen)
		case screenCDPlayer:
			screen.HideWindow()
			g.drawCDPlayerStatic(screen)
			g.drawCDPlayerDynamic(screen)
			g.drawCDEqualizer(screen)
		case screenMemory:
			screen.HideWindow()
			g.drawMemoryStatic(screen)
			g.drawMemoryDynamic(screen)
		}
		screen.EndBulkLoad()
	} else {
		if g.uiDirty {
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

	if g.activeScreen == screenHome {
		applyHomeHardwareShowcase(screen, g.frame, g.scrollX)
	} else {
		applySubScreenHardwareEffects(screen, g.frame, g.scrollX)
	}
	screen.Commit()
}

func (g *cdBIOSGame) drawHomeStatic(screen *chibiten.Screen) {
	// Center the 38x16 (304x128 px) 3-palette Chibiten logo at cols 1..38, rows 1..16.
	for ty := uint8(0); ty < logoRows; ty++ {
		for tx := uint8(0); tx < logoCols; tx++ {
			cell := logoNametable[int(ty)*logoCols+int(tx)]
			if cell == 0 {
				continue
			}
			localIdx := cell & 0x07FF
			pal := uint8((cell >> 13) & 3)
			hFlip := (cell & (1 << 11)) != 0
			vFlip := (cell & (1 << 12)) != 0
			screen.SetTile(chibiten.PlaneA, 1+tx, 1+ty, tileLogoBase+(localIdx-1), pal, hFlip, vFlip, true)
		}
	}

	// Version banner & rule on the docked non-scrolling Window plane (rows 18..27).
	drawTextOn(screen, chibiten.PlaneWindow, 7, 18, "CHIBITEN UNIVERSAL CD BIOS", tileFontCyan)
	drawRuleOn(screen, chibiten.PlaneWindow, 4, 19, 32)
	drawTextOn(screen, chibiten.PlaneWindow, 6, 26, "UP/DN:SELECT  A/START:OPEN", tileFontCyan)
}

func (g *cdBIOSGame) drawHomeDynamic(screen *chibiten.Screen) {
	drawMenuRowOn(screen, chibiten.PlaneWindow, 14, 20, g.homeCursor == homeOptBoot, "BOOT DISC")
	drawMenuRowOn(screen, chibiten.PlaneWindow, 14, 21, g.homeCursor == homeOptPlayer, "CD PLAYER")
	drawMenuRowOn(screen, chibiten.PlaneWindow, 14, 22, g.homeCursor == homeOptMemory, "MEMORY   ")

	clearRowOn(screen, chibiten.PlaneWindow, 4, 24, 32)
	if g.bootNotice != 0 {
		drawTextOn(screen, chibiten.PlaneWindow, 12, 24, "NO DISC DETECTED", tileFontGold)
	} else if biosDiscReady() {
		drawTextOn(screen, chibiten.PlaneWindow, 6, 24, "MEGA CD READY - PRESS START", tileFontCyan)
	}
}

func drawMenuRowOn(screen *chibiten.Screen, plane chibiten.Plane, x, y uint8, selected bool, label string) {
	if selected {
		drawTextOn(screen, plane, x-2, y, "> ", tileFontGold)
		drawTextOn(screen, plane, x, y, label, tileFontGold)
	} else {
		drawTextOn(screen, plane, x-2, y, "  ", tileFontWhite)
		drawTextOn(screen, plane, x, y, label, tileFontWhite)
	}
}

func (g *cdBIOSGame) drawCDPlayerStatic(screen *chibiten.Screen) {
	drawText(screen, 12, 2, "CD AUDIO PLAYER", tileFontCyan)
	drawRule(screen, 2, 3, 36)

	drawText(screen, 4, 5, "TRACK:", tileFontCyan)
	drawText(screen, 17, 5, "STATE:", tileFontCyan)
	drawText(screen, 4, 7, "TIME :", tileFontCyan)
	drawText(screen, 17, 7, "LOOP :", tileFontCyan)

	drawRule(screen, 2, 9, 36)
	drawText(screen, 4, 10, "SPECTRUM ANALYZER", tileFontCyan)
	drawRule(screen, 2, 19, 36)

	drawText(screen, 3, 25, "L/R:BTN  A:ACT  U/D:TRK  B:BACK", tileFontCyan)
}

func (g *cdBIOSGame) drawCDPlayerDynamic(screen *chibiten.Screen) {
	// Track number (02..99).
	drawUint2(screen, 11, 5, g.cdTrack, tileFontGold)

	// Playback state.
	switch biosTrackState() {
	case audio.TrackPlaying:
		drawText(screen, 24, 5, "PLAYING", tileFontGold)
	case audio.TrackPaused:
		drawText(screen, 24, 5, "PAUSED ", tileFontWhite)
	default:
		drawText(screen, 24, 5, "STOPPED", tileFontWhite)
	}

	// Elapsed MM:SS timer.
	mins := g.cdElapsedSec / 60
	secs := g.cdElapsedSec - mins*60
	drawUint2(screen, 11, 7, mins, tileFontWhite)
	drawText(screen, 13, 7, ":", tileFontWhite)
	drawUint2(screen, 14, 7, secs, tileFontWhite)

	// Loop toggle.
	if g.cdLoop {
		drawText(screen, 24, 7, "ON ", tileFontGold)
	} else {
		drawText(screen, 24, 7, "OFF", tileFontWhite)
	}

	// Transport controls across rows 21..22.
	drawCDButton(screen, 3, 21, g.cdBtnCursor == cdBtnPlay, "[PLAY]")
	drawCDButton(screen, 11, 21, g.cdBtnCursor == cdBtnPause, "[PAUSE]")
	drawCDButton(screen, 20, 21, g.cdBtnCursor == cdBtnStop, "[STOP]")
	drawCDButton(screen, 3, 23, g.cdBtnCursor == cdBtnPrev, "[PREV]")
	drawCDButton(screen, 11, 23, g.cdBtnCursor == cdBtnNext, "[NEXT]")
	drawCDButton(screen, 20, 23, g.cdBtnCursor == cdBtnLoop, "[LOOP]")
}

func drawCDButton(screen *chibiten.Screen, x, y uint8, selected bool, label string) {
	font := tileFontWhite
	if selected {
		font = tileFontGold
	}
	drawText(screen, x, y, label, font)
}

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
			screen.SetTile(chibiten.PlaneA, bx, y, tile, 3, false, false, true)
			screen.SetTile(chibiten.PlaneA, bx+1, y, tile, 3, false, false, true)
		}
	}
}

func (g *cdBIOSGame) drawMemoryStatic(screen *chibiten.Screen) {
	drawText(screen, 11, 2, "BACKUP RAM MEMORY", tileFontCyan)
	drawRule(screen, 2, 3, 36)

	drawText(screen, 4, 5, "USED:", tileFontCyan)
	drawText(screen, 13, 5, "/125 BLK", tileFontWhite)
	drawText(screen, 24, 5, "FREE:", tileFontCyan)

	drawRule(screen, 2, 8, 36)
	drawText(screen, 5, 9, "SAVE FILE", tileFontCyan)
	drawText(screen, 24, 9, "BLOCKS", tileFontCyan)
	drawRule(screen, 2, 20, 36)
	drawText(screen, 4, 25, "A:DELETE  C:FORMAT  B:BACK", tileFontCyan)
}

func (g *cdBIOSGame) drawMemoryDynamic(screen *chibiten.Screen) {
	drawUint3(screen, 10, 5, g.mem.usedBlocks, tileFontGold)
	drawUint3(screen, 30, 5, g.mem.freeBlocks, tileFontGold)

	// 25-tile capacity bar on row 7 (each tile = 5 blocks).
	filled := uint8(g.mem.usedBlocks / 5)
	if g.mem.usedBlocks > 0 && filled == 0 {
		filled = 1
	}
	if filled > 25 {
		filled = 25
	}
	for i := uint8(0); i < 25; i++ {
		tile := tileBarEmpty
		if i < filled {
			tile = tileBarFull
		}
		screen.SetTile(chibiten.PlaneA, 7+i, 7, tile, 3, false, false, true)
	}

	// Render up to 8 save entries on rows 11..18.
	for i := uint8(0); i < maxSaveEntries; i++ {
		y := 11 + i
		clearRow(screen, 3, y, 34)
		if i < g.mem.entryCount {
			e := g.mem.entries[i]
			font := tileFontWhite
			if i == g.memCursor {
				font = tileFontGold
				drawText(screen, 3, y, ">", tileFontGold)
			}
			drawTextBytes(screen, 5, y, e.name[:], font)
			drawUint3(screen, 24, y, e.blocks, font)
			drawText(screen, 28, y, "BLK", font)
		}
	}
	if g.mem.entryCount == 0 {
		drawText(screen, 12, 13, "NO SAVED DATA", tileFontWhite)
	}

	// Confirmation / status bar on row 22.
	clearRow(screen, 2, 22, 36)
	switch g.memConfirm {
	case memConfirmDelete:
		drawText(screen, 5, 22, "DELETE SAVE?  A:YES  B:NO", tileFontGold)
	case memConfirmFormat:
		drawText(screen, 4, 22, "FORMAT 8KB RAM? A:YES B:NO", tileFontGold)
	default:
		switch g.memStatus {
		case 1:
			drawText(screen, 12, 22, "SAVE DELETED!", tileFontCyan)
		case 2:
			drawText(screen, 10, 22, "MEMORY FORMATTED!", tileFontCyan)
		}
	}
}
