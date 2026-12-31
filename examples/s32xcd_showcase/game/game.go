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

// Package game implements the shared simulation, 256 KB SDRAM MemoryPlan,
// ISO-9660 -> Word RAM -> DREQ packet framing, and dual-SH-2 split-band
// SuperVDP renderer for the Starbreaker 32X CD demonstration.
package game

import "github.com/danicat/chibiten/s32x"

const (
	ScreenW     = 320
	ScreenH     = 224
	SplitY      = 112 // Master SH-2 renders y=0..111, Slave SH-2 renders y=112..223
	MaxBullets  = 4
	MaxEnemies  = 6
	StageMagic0 = uint16(0x5354) // "ST"
	StageMagic1 = uint16(0x4731) // "G1"
)

// ShowcasePlan declares the deterministic 256 KB SDRAM budget for 32X CD,
// accounting for SDRAM-resident Master/Slave code, a 16 KB DREQ scene overlay
// slot, private .data/.bss/stacks, uncached FrameState, and DMA rings.
var ShowcasePlan = s32x.MemoryPlan{
	ResidentCodeBytes: 48 * 1024,
	OverlayCodeBytes:  16 * 1024,
	MasterDataBytes:   4096,
	MasterBSSBytes:    8192,
	MasterStackBytes:  4096,
	SlaveDataBytes:    4096,
	SlaveBSSBytes:     8192,
	SlaveStackBytes:   4096,
	FrameStateBytes:   256,
	ExtraMailboxBytes: 128,
	DMARingBytes:      4096,
}

// FrameState is the flat cross-CPU state synchronized between Main-68K,
// Master SH-2, and Slave SH-2 every frame.
type FrameState struct {
	Tick       uint32
	Wave       uint16
	Theme      uint16
	PlayerX    uint16
	PlayerY    uint16
	PlayerBank int16 // -1 left, 0 center, +1 right
	Score      uint16
	FireFlash  uint16
	CDLoaded   uint16 // 1 when STAGE1.BIN was streamed from ISO-9660 via Sub-68K -> Word RAM
	DREQOK     uint16 // 1 when Master SH-2 verified the DREQ FIFO burst checksum
	DREQSum    uint16
	WaveSeed   uint16
	EnemyMask  uint16 // bitmask of active enemies (0..5)
	EnemyPhase uint16
	BulletX    [MaxBullets]uint16
	BulletY    [MaxBullets]uint16
	BulletOn   [MaxBullets]uint8
	HitFlash   uint8
	Pad0       uint16
	Pad1       uint16
}

// StageWave describes one enemy formation streamed from discdata/STAGE1.BIN.
type StageWave struct {
	CenterX uint16
	CenterY uint16
	Speed   uint16
	Theme   uint16
	Count   uint16
	Spread  uint16
	Amp     uint16
	Freq    uint16
}

// StageTable holds the 8 waves decoded from STAGE1.BIN (ISO-9660 -> Word RAM).
type StageTable struct {
	Loaded   bool
	Checksum uint16
	Waves    [8]StageWave
}

func readBE16(b []byte, off int) uint16 {
	return (uint16(b[off]) << 8) | uint16(b[off+1])
}

// ParseStageSector decodes the 2048-byte STAGE1.BIN sector streamed from ISO-9660.
func ParseStageSector(sector []byte) StageTable {
	var st StageTable
	if len(sector) < 144 {
		return st
	}
	if readBE16(sector, 0) != StageMagic0 || readBE16(sector, 2) != StageMagic1 {
		return st
	}
	wantSum := readBE16(sector, 8)
	var calc uint16
	for off := 16; off < 144; off += 2 {
		calc += readBE16(sector, off)
	}
	if calc != wantSum {
		return st
	}
	for i := 0; i < 8; i++ {
		base := 16 + i*16
		st.Waves[i] = StageWave{
			CenterX: readBE16(sector, base+0),
			CenterY: readBE16(sector, base+2),
			Speed:   readBE16(sector, base+4),
			Theme:   readBE16(sector, base+6),
			Count:   readBE16(sector, base+8),
			Spread:  readBE16(sector, base+10),
			Amp:     readBE16(sector, base+12),
			Freq:    readBE16(sector, base+14),
		}
	}
	st.Loaded = true
	st.Checksum = calc
	return st
}

// PackDREQPacket packs the live 4-word (8-byte) gameplay + CD wave packet
// streamed from Main-68K -> DREQ FIFO -> Master SH-2 SDRAM every frame.
func PackDREQPacket(f *FrameState) [8]byte {
	w0 := (f.PlayerX & 0x01FF) | ((f.Theme & 3) << 9) | ((f.CDLoaded & 1) << 11) | ((uint16(f.HitFlash) & 1) << 12) | ((f.FireFlash & 1) << 13)
	w1 := (f.EnemyMask & 0x003F) | ((f.Wave & 7) << 6) | ((uint16(f.PlayerBank+1) & 3) << 9)
	w2 := f.Score
	w3 := f.WaveSeed ^ uint16(f.Tick)
	var out [8]byte
	out[0] = byte(w0 >> 8)
	out[1] = byte(w0)
	out[2] = byte(w1 >> 8)
	out[3] = byte(w1)
	out[4] = byte(w2 >> 8)
	out[5] = byte(w2)
	out[6] = byte(w3 >> 8)
	out[7] = byte(w3)
	return out
}

// UnpackDREQPacket decodes the 4-word DREQ packet and returns its 16-bit additive word checksum.
func UnpackDREQPacket(raw []byte) (words [4]uint16, sum uint16) {
	if len(raw) < 8 {
		return words, 0
	}
	for i := 0; i < 4; i++ {
		w := (uint16(raw[i*2]) << 8) | uint16(raw[i*2+1])
		words[i] = w
		sum += w
	}
	return words, sum
}

// Sim holds Main-68K gameplay state for Starbreaker 32X CD.
type Sim struct {
	Tick       uint32
	Stage      StageTable
	Wave       uint16
	Theme      uint16
	PlayerX    int16
	PlayerY    int16
	PlayerBank int16
	Score      uint16
	FireCD     uint16
	FireFlash  uint16
	HitFlash   uint8
	EnemyMask  uint16
	EnemyPhase uint16
	BulletX    [MaxBullets]int16
	BulletY    [MaxBullets]int16
	BulletOn   [MaxBullets]uint8
	AutoDir    int16
}

// Init initializes gameplay state with the decoded STAGE1.BIN table.
func (s *Sim) Init(stage StageTable) {
	s.Stage = stage
	s.PlayerX = 160
	s.PlayerY = 176
	s.AutoDir = 2
	s.spawnWave(0)
}

func (s *Sim) spawnWave(w uint16) {
	s.Wave = w & 7
	if s.Stage.Loaded {
		s.Theme = s.Stage.Waves[s.Wave].Theme & 3
		cnt := s.Stage.Waves[s.Wave].Count
		if cnt > MaxEnemies {
			cnt = MaxEnemies
		}
		if cnt == 0 {
			cnt = 5
		}
		s.EnemyMask = (uint16(1) << cnt) - 1
	} else {
		s.Theme = s.Wave & 3
		s.EnemyMask = 0x001F
	}
	s.EnemyPhase = 0
}

// Step advances one 60 Hz gameplay frame and populates out.
func (s *Sim) Step(in s32x.InputSnapshot, out *FrameState) {
	if s.FireFlash > 0 {
		s.FireFlash--
	}
	if s.HitFlash > 0 {
		s.HitFlash--
	}
	if s.FireCD > 0 {
		s.FireCD--
	}

	// Player movement (D-Pad) with smooth attract-mode autopilot when idle.
	s.PlayerBank = 0
	if in.Pressed(0, s32x.BtnLeft) {
		s.PlayerX -= 3
		s.PlayerBank = -1
	} else if in.Pressed(0, s32x.BtnRight) {
		s.PlayerX += 3
		s.PlayerBank = 1
	} else if in.Pad0 == 0 {
		s.PlayerX += s.AutoDir
		if s.PlayerX < 64 {
			s.AutoDir = 2
		} else if s.PlayerX > 256 {
			s.AutoDir = -2
		}
		if s.AutoDir < 0 {
			s.PlayerBank = -1
		} else {
			s.PlayerBank = 1
		}
	}
	if in.Pressed(0, s32x.BtnUp) {
		s.PlayerY -= 2
	} else if in.Pressed(0, s32x.BtnDown) {
		s.PlayerY += 2
	}
	if s.PlayerX < 36 {
		s.PlayerX = 36
	} else if s.PlayerX > 284 {
		s.PlayerX = 284
	}
	if s.PlayerY < 136 {
		s.PlayerY = 136
	} else if s.PlayerY > 192 {
		s.PlayerY = 192
	}

	if in.JustPressed(0, s32x.BtnStart) {
		s.spawnWave(s.Wave + 1)
	}

	// Fire plasma bolts on A/B/C or periodic attract fire.
	wantFire := in.Pressed(0, s32x.BtnA) || in.Pressed(0, s32x.BtnB) || in.Pressed(0, s32x.BtnC)
	if !wantFire && in.Pad0 == 0 && (s.Tick%18) == 0 {
		wantFire = true
	}
	if wantFire && s.FireCD == 0 {
		for i := 0; i < MaxBullets; i++ {
			if s.BulletOn[i] == 0 {
				s.BulletOn[i] = 1
				s.BulletX[i] = s.PlayerX
				s.BulletY[i] = s.PlayerY - 14
				s.FireCD = 9
				s.FireFlash = 4
				break
			}
		}
	}

	// Advance enemy formation phase.
	speed := uint16(2)
	if s.Stage.Loaded && s.Stage.Waves[s.Wave].Speed > 0 {
		speed = s.Stage.Waves[s.Wave].Speed
	}
	s.EnemyPhase += speed

	// Advance plasma bolts and check collisions against active enemies.
	for i := 0; i < MaxBullets; i++ {
		if s.BulletOn[i] == 0 {
			continue
		}
		s.BulletY[i] -= 6
		if s.BulletY[i] < 18 {
			s.BulletOn[i] = 0
			continue
		}
		bx := s.BulletX[i]
		by := s.BulletY[i]
		for e := 0; e < MaxEnemies; e++ {
			if (s.EnemyMask & (1 << uint(e))) == 0 {
				continue
			}
			ex, ey := EnemyPos(s.Wave, e, s.EnemyPhase)
			dx := bx - ex
			if dx < 0 {
				dx = -dx
			}
			dy := by - ey
			if dy < 0 {
				dy = -dy
			}
			if dx <= 12 && dy <= 10 {
				s.EnemyMask &^= (1 << uint(e))
				s.BulletOn[i] = 0
				s.Score += 100
				s.HitFlash = 6
				break
			}
		}
	}

	if s.EnemyMask == 0 {
		s.Score += 500
		s.spawnWave(s.Wave + 1)
	}

	var cdFlag uint16
	if s.Stage.Loaded {
		cdFlag = 1
	}
	*out = FrameState{
		Tick:       s.Tick,
		Wave:       s.Wave,
		Theme:      s.Theme,
		PlayerX:    uint16(s.PlayerX),
		PlayerY:    uint16(s.PlayerY),
		PlayerBank: s.PlayerBank,
		Score:      s.Score,
		FireFlash:  s.FireFlash,
		CDLoaded:   cdFlag,
		DREQOK:     1,
		WaveSeed:   s.Stage.Checksum,
		EnemyMask:  s.EnemyMask,
		EnemyPhase: s.EnemyPhase,
		HitFlash:   s.HitFlash,
		Pad0:       uint16(in.Pad0),
	}
	for i := 0; i < MaxBullets; i++ {
		out.BulletX[i] = uint16(s.BulletX[i])
		out.BulletY[i] = uint16(s.BulletY[i])
		out.BulletOn[i] = s.BulletOn[i]
	}
	s.Tick++
}

// sin32 is a compact 32-entry signed sine wave (-16..+16) for smooth enemy motion.
var sin32 = [32]int16{
	0, 3, 6, 9, 11, 13, 15, 16,
	16, 16, 15, 13, 11, 9, 6, 3,
	0, -3, -6, -9, -11, -13, -15, -16,
	-16, -16, -15, -13, -11, -9, -6, -3,
}

// EnemyPos computes the deterministic screen position of enemy slot e (0..5).
func EnemyPos(wave uint16, slot int, phase uint16) (int16, int16) {
	spread := int16(38)
	baseX := int16(65) + int16(slot)*spread
	ang := (int(phase>>2) + slot*5 + int(wave)*3) & 31
	sway := sin32[ang] * 2
	bob := sin32[(ang+8)&31] >> 1
	x := baseX + sway
	if x < 28 {
		x = 28
	} else if x > 292 {
		x = 292
	}
	y := int16(46) + int16((slot&1)*16) + bob
	return x, y
}

// Renderer performs dual-SH-2 split-band 32X SuperVDP rendering.
// Color 0 sets Through=1 so Mega Drive Plane A/B starfield & HUD shine through!
type Renderer struct {
	palInited bool
	lastTheme uint16
}

func bgr555(r, g, b uint8, through bool) uint16 {
	c := (uint16(b&31) << 10) | (uint16(g&31) << 5) | uint16(r&31)
	if through {
		c |= 0x8000
	}
	return c
}

// PrepareMasterFrame updates the 256-color BGR555 palette and Auto-Fills the
// draw framebuffer to color 0 (Through=1) before dispatching Slave SH-2.
func (r *Renderer) PrepareMasterFrame(surf *s32x.FrameSurface, f *FrameState) error {
	theme := f.Theme & 3
	if !r.palInited || theme != r.lastTheme {
		r.palInited = true
		r.lastTheme = theme
		var pal [32]uint16
		// Color 0: transparent Through=1 so Genesis Plane A/B HUD & starfield show through!
		pal[0] = bgr555(0, 0, 0, true)
		// 1..9: player starfighter, plasma bolts, enemies, and 4-CPU CD->DREQ badges
		pal[1] = bgr555(31, 31, 31, false) // cockpit white
		pal[2] = bgr555(10, 28, 31, false) // hull cyan
		pal[3] = bgr555(4, 14, 24, false)  // wing deep blue
		pal[4] = bgr555(31, 20, 4, false)  // thruster flame
		pal[5] = bgr555(31, 31, 10, false) // plasma core yellow
		pal[6] = bgr555(31, 8, 22, false)  // enemy crimson
		pal[7] = bgr555(31, 24, 6, false)  // enemy gold trim
		pal[8] = bgr555(6, 30, 12, false)  // 4-CPU CD->DREQ OK green
		pal[9] = bgr555(28, 6, 6, false)   // error red

		// Theme-tinted horizon & cyber-grid ramp (indices 16..31).
		for i := uint8(0); i < 16; i++ {
			t := i * 2
			switch theme {
			case 0: // Neon Cyan/Blue
				pal[16+i] = bgr555(t>>2, t, 31, false)
			case 1: // Sunset Magenta/Gold
				pal[16+i] = bgr555(31, t>>1, 20+(t>>2), false)
			case 2: // Emerald Matrix
				pal[16+i] = bgr555(t>>2, 31, t>>1, false)
			default: // Solar Amber
				pal[16+i] = bgr555(31, 10+(t>>1), t>>2, false)
			}
		}
		surf.SetPalette(0, pal[:])
	}
	surf.Clear(0)
	return nil
}

func fillRectClamped(surf *s32x.FrameSurface, x, y, w, h, yMin, yMax int, color uint8) {
	x0 := x
	x1 := x + w
	if x0 < 0 {
		x0 = 0
	}
	if x1 > ScreenW {
		x1 = ScreenW
	}
	y0 := y
	y1 := y + h
	if y0 < yMin {
		y0 = yMin
	}
	if y1 > yMax {
		y1 = yMax
	}
	if x0 >= x1 || y0 >= y1 {
		return
	}
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			surf.SetPixel8(px, py, color)
		}
	}
}

// RenderMaster renders the upper half (y=0..111) on Master SH-2:
// perspective horizon beams, enemy formation from STAGE1.BIN, upper plasma bolts,
// and live 4-CPU CD->WordRAM->DREQ telemetry bars.
func (r *Renderer) RenderMaster(surf *s32x.FrameSurface, f *FrameState) {
	// 1. Subtle neon horizon glow band near SplitY (y=96..111).
	for y := 96; y < SplitY; y += 2 {
		c := uint8(16 + ((y - 96) >> 1))
		fillRectClamped(surf, 16, y, ScreenW-32, 1, 16, SplitY, c)
	}

	// 2. Top telemetry badges (y=20..26): CD stream status + DREQ checksum OK + wave meter.
	cdCol := uint8(9)
	if f.CDLoaded != 0 {
		cdCol = 8
	}
	dreqCol := uint8(9)
	if f.DREQOK != 0 {
		dreqCol = 8
	}
	fillRectClamped(surf, 20, 20, 14, 6, 16, SplitY, cdCol)   // CD->WordRAM badge
	fillRectClamped(surf, 38, 20, 14, 6, 16, SplitY, dreqCol) // DREQ->SDRAM badge
	// Score progress bar
	scoreW := int((f.Score / 25) % 120)
	if scoreW < 8 {
		scoreW = 8
	}
	fillRectClamped(surf, 60, 21, scoreW, 4, 16, SplitY, 5)
	// Wave indicator pips
	for w := uint16(0); w <= (f.Wave & 7); w++ {
		fillRectClamped(surf, 210+int(w)*10, 20, 7, 6, 16, SplitY, 24)
	}

	// 3. Draw active enemy formation ships from STAGE1.BIN.
	for e := 0; e < MaxEnemies; e++ {
		if (f.EnemyMask & (1 << uint(e))) == 0 {
			continue
		}
		ex, ey := EnemyPos(f.Wave, e, f.EnemyPhase)
		ix, iy := int(ex), int(ey)
		// Wings
		fillRectClamped(surf, ix-10, iy-3, 20, 6, 16, SplitY, 6)
		// Core hull
		fillRectClamped(surf, ix-5, iy-6, 10, 12, 16, SplitY, 7)
		// Cockpit eye
		fillRectClamped(surf, ix-2, iy-2, 4, 4, 16, SplitY, 1)
	}

	// 4. Draw plasma bolts in the upper band.
	for i := 0; i < MaxBullets; i++ {
		if f.BulletOn[i] == 0 {
			continue
		}
		bx, by := int(f.BulletX[i]), int(f.BulletY[i])
		if by < SplitY {
			fillRectClamped(surf, bx-2, by-6, 4, 12, 16, SplitY, 5)
			fillRectClamped(surf, bx-1, by-4, 2, 8, 16, SplitY, 1)
		}
	}

	// 5. Hit flash starburst at top center when an enemy is destroyed.
	if f.HitFlash > 0 {
		fillRectClamped(surf, 148, 30, 24, 4, 16, SplitY, 1)
	}
}

// RenderSlave renders the lower half (y=112..223) on Slave SH-2 in parallel:
// scrolling neon perspective cyber-grid, lower plasma bolts, and the player starfighter.
func (r *Renderer) RenderSlave(surf *s32x.FrameSurface, f *FrameState) {
	// 1. Scrolling perspective horizontal grid lines (y=116..204).
	scroll := int(f.Tick & 15)
	for band := 0; band < 6; band++ {
		y := SplitY + 6 + band*14 + ((scroll * (band + 1)) >> 4)
		if y < 204 {
			c := uint8(18 + band*2)
			fillRectClamped(surf, 16, y, ScreenW-32, 2, SplitY, 206, c)
		}
	}

	// 2. Lower-band plasma bolts.
	for i := 0; i < MaxBullets; i++ {
		if f.BulletOn[i] == 0 {
			continue
		}
		bx, by := int(f.BulletX[i]), int(f.BulletY[i])
		if by+6 >= SplitY {
			fillRectClamped(surf, bx-2, by-6, 4, 12, SplitY, 206, 5)
			fillRectClamped(surf, bx-1, by-4, 2, 8, SplitY, 206, 1)
		}
	}

	// 3. Player starfighter with banking wings & animated thruster flame.
	px := int(f.PlayerX)
	py := int(f.PlayerY)
	bankOff := int(f.PlayerBank) * 3
	// Outer wings
	fillRectClamped(surf, px-16, py+2+bankOff, 10, 6, SplitY, 206, 3)
	fillRectClamped(surf, px+6, py+2-bankOff, 10, 6, SplitY, 206, 3)
	// Inner fuselage
	fillRectClamped(surf, px-7, py-6, 14, 16, SplitY, 206, 2)
	// Nose cone & cockpit
	fillRectClamped(surf, px-3, py-13, 6, 9, SplitY, 206, 1)
	// Animated twin thrusters
	flameH := 5 + int((f.Tick>>1)&3)*2
	fillRectClamped(surf, px-5, py+10, 4, flameH, SplitY, 206, 4)
	fillRectClamped(surf, px+1, py+10, 4, flameH, SplitY, 206, 4)
	// Cannon muzzle flash
	if f.FireFlash > 0 {
		fillRectClamped(surf, px-4, py-18, 8, 5, SplitY, 206, 5)
	}
}
