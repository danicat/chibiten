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

package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio/pcm"
	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/examples/aethervanguard/shared"
	"github.com/danicat/chibiten/examples/aethervanguard/sim"
	"github.com/danicat/chibiten/examples/aethervanguard/view"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/rom"
	"github.com/danicat/chibiten/segacd"
	"github.com/danicat/chibiten/sram"
	"github.com/danicat/chibiten/target"
)

const (
	mainWRAMBudgetBytes  uint32 = 64384  // $FF0080..$FFFBFF
	subPRGRAMBudgetBytes uint32 = 491392 // $008080..$07FFFF
	maxFramePacketBytes  uint32 = 4096
	droneRegenFrames     uint16 = 900 // Exact 15s at 60 FPS
	transExpectedFrames  int    = 180
)

func setupDualRunner(t *testing.T) (*sim.Sim, *view.View, *segacd.HeadlessRunner[shared.FramePacket]) {
	t.Helper()
	if err := target.SetDesktopTarget("scd"); err != nil {
		t.Fatalf("SetDesktopTarget(scd): %v", err)
	}
	disc.SetRootDir("data")
	_ = sram.Clear()

	s := sim.New()
	v := view.New()
	r, err := segacd.NewHeadlessRunner[shared.FramePacket](s, v, shared.DualConfig())
	if err != nil {
		t.Fatalf("NewHeadlessRunner: %v", err)
	}
	r.SetAudioSynthesis(false)
	r.SetVideoRender(false)
	return s, v, r
}

func stepFrame(t *testing.T, r *segacd.HeadlessRunner[shared.FramePacket], btn segacd.Button) shared.FramePacket {
	t.Helper()
	if err := r.Step(btn, 0); err != nil {
		t.Fatalf("runner.Step(0x%X): %v", uint16(btn), err)
	}
	if spills := r.MainContext().Screen.VBlankSpillCount(); spills != 0 {
		fr := r.LastDrawnFrame()
		t.Fatalf("VBlankSpillCount() = %d at frame=%d (state=%d phase=%d), want 0",
			spills, fr.Frame, fr.State, fr.ActPhase)
	}
	return r.LastDrawnFrame()
}

// bootAndStartGame boots through Intro -> Title -> Start into Stage 1A (StateAct1).
// Returns the first drawn Stage 1A FramePacket.
func bootAndStartGame(t *testing.T, r *segacd.HeadlessRunner[shared.FramePacket]) shared.FramePacket {
	t.Helper()
	for i := 0; i < 4; i++ {
		stepFrame(t, r, 0)
	}
	stepFrame(t, r, segacd.BtnStart) // Skip Intro -> Title
	for i := 0; i < 20; i++ {
		stepFrame(t, r, 0)
	}
	stepFrame(t, r, segacd.BtnStart) // Title -> Stage 1A
	fr := stepFrame(t, r, 0)         // Pipelined 1M/1M: draw the Stage 1A frame
	if fr.State != shared.StateAct1 {
		fr = stepFrame(t, r, 0)
	}
	if fr.State != shared.StateAct1 {
		t.Fatalf("expected StateAct1 after boot/start, got state=%d", fr.State)
	}
	return fr
}

func countFramePixels(rgba []byte) (nonBlack int, distinctFromBackdrop int) {
	if len(rgba) < 4 {
		return 0, 0
	}
	bgR, bgG, bgB := rgba[0], rgba[1], rgba[2]
	for i := 0; i < len(rgba); i += 4 {
		r, g, b := rgba[i], rgba[i+1], rgba[i+2]
		if r != 0 || g != 0 || b != 0 {
			nonBlack++
		}
		if r != bgR || g != bgG || b != bgB {
			distinctFromBackdrop++
		}
	}
	return nonBlack, distinctFromBackdrop
}

func saveVDPScreenshot2x(t *testing.T, host *chibiten.HeadlessHost, dir, filename string) {
	t.Helper()
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("MkdirAll(%q): %v", dir, err)
	}
	const (
		w     = chibiten.ScreenWidth
		h     = chibiten.ScreenHeight
		scale = 2
	)
	img := image.NewNRGBA(image.Rect(0, 0, w*scale, h*scale))
	host.VDP.RenderFrame()
	src := host.VDP.FrameRGBA[:]
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			si := (y*w + x) * 4
			r, g, b := src[si], src[si+1], src[si+2]
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					di := ((y*scale+dy)*(w*scale) + (x*scale + dx)) * 4
					img.Pix[di+0] = r
					img.Pix[di+1] = g
					img.Pix[di+2] = b
					img.Pix[di+3] = 255
				}
			}
		}
	}
	outPath := filepath.Join(dir, filename)
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatalf("Create(%q): %v", outPath, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("png.Encode(%q): %v", outPath, err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("Close(%q): %v", outPath, err)
	}
}

// --- Black-Box Sprite-Guided Scene Scanner & Arcade Pilot ---

type enemyKindTag uint8

const (
	ekInterceptor enemyKindTag = iota
	ekSpreadTurret
	ekHomingDrone
	ekShieldCarrier
	ekRailStriker
	ekWreckage
	ekAsteroidLarge
	ekAsteroidMed
	ekLaserSat
	ekPodSat
	ekStationTurret
)

type scannedEnemy struct {
	cx, cy     int16
	kind       enemyKindTag
	siphonWpn  uint8
	siphonable bool
}

type scannedPoint struct {
	x, y int16
}

type scannedScene struct {
	hasHero      bool
	px, py       int16 // Hero origin (playerX, playerY)
	hasDrone     bool
	droneX       int16
	droneY       int16
	hasBoss      bool
	bossX, bossY int16
	enemies      []scannedEnemy
	eBullets     []scannedPoint
	pickups      []scannedPoint
	explosions   int
	bombRings    int
	chgSprites   [5]int // Count of charged sprites per weapon (0..4)
	chgPulseRows map[int16]bool
}

func classifyEnemySprite(tile uint16) (enemyKindTag, int16, int16, bool) {
	switch tile {
	case shared.TileEnemyBase:
		return ekInterceptor, 24, 16, true
	case shared.TileGunshipBase:
		return ekSpreadTurret, 16, 16, true
	case shared.TileSeekerBase, shared.TileSeekerBase + 4:
		return ekHomingDrone, 8, 8, true
	case shared.TileCarrierBase:
		return ekShieldCarrier, 16, 16, true
	case shared.TileStrikerBase:
		return ekRailStriker, 16, 8, true
	case shared.TileWreckBase:
		return ekWreckage, 16, 16, true
	case shared.TileAstLargeBase, shared.TileAstLargeBase + 16:
		return ekAsteroidLarge, 16, 16, true
	case shared.TileAstMedBase, shared.TileAstMedBase + 4:
		return ekAsteroidMed, 8, 8, true
	case shared.TileLaserSatBase, shared.TileLaserSatBase + 16:
		return ekLaserSat, 16, 16, true
	case shared.TilePodSatBase, shared.TilePodSatBase + 4:
		return ekPodSat, 8, 8, true
	case shared.TileStationTurBase:
		return ekStationTurret, 16, 16, true
	default:
		return 0, 0, 0, false
	}
}

func siphonWeaponForTag(k enemyKindTag) (uint8, bool) {
	switch k {
	case ekWreckage, ekAsteroidLarge, ekAsteroidMed:
		return 0xFF, false
	case ekSpreadTurret, ekStationTurret:
		return shared.WeaponSpread, true
	case ekHomingDrone:
		return shared.WeaponHoming, true
	case ekShieldCarrier, ekPodSat:
		return shared.WeaponOrbital, true
	case ekRailStriker, ekLaserSat:
		return shared.WeaponMegaBeam, true
	default:
		return shared.WeaponPulse, true
	}
}

func scanScene(fr shared.FramePacket) scannedScene {
	sc := scannedScene{
		chgPulseRows: make(map[int16]bool),
	}
	n := int(fr.SpriteCount)
	if n > shared.MaxSprites {
		n = shared.MaxSprites
	}
	for i := 0; i < n; i++ {
		sp := fr.Sprites[i]
		tile := sp.Attr & 0x07FF
		switch {
		case tile == shared.TileHeroUp || tile == shared.TileHeroMid || tile == shared.TileHeroDown:
			sc.hasHero = true
			sc.px = sp.X + 16
			sc.py = sp.Y + 8
		case tile >= shared.TileDroneBase && tile < shared.TileDroneBase+16:
			sc.hasDrone = true
			sc.droneX = sp.X + 8
			sc.droneY = sp.Y + 8
		case tile == shared.TileBossBase+16 || tile == shared.TileBossBase+64:
			// Boss body tile (offset varies by cell; core center approximates x+64, y+48 from TileBossBase).
			if !sc.hasBoss {
				sc.hasBoss = true
				if tile == shared.TileBossBase+16 {
					sc.bossX = sp.X + 32
					sc.bossY = sp.Y + 48
				} else {
					sc.bossX = sp.X + 64
					sc.bossY = sp.Y + 16
				}
			}
		case tile == shared.TileBulletEnemy || tile == shared.TileBulletEnemy+1 || tile == shared.TileLaserBeam+2:
			sc.eBullets = append(sc.eBullets, scannedPoint{x: sp.X + 4, y: sp.Y + 4})
		case tile == shared.TilePickupBase || tile == shared.TilePickupBase+4:
			sc.pickups = append(sc.pickups, scannedPoint{x: sp.X + 8, y: sp.Y + 8})
		case tile == shared.TileExpBase || tile == shared.TileExpBase+16 || tile == shared.TileExpBase+32:
			sc.explosions++
		case tile == shared.TileBombRing:
			sc.bombRings++
		case tile == shared.TileChgPulse:
			sc.chgSprites[shared.WeaponPulse]++
			sc.chgPulseRows[sp.Y] = true
		case tile == shared.TileChgSpread:
			sc.chgSprites[shared.WeaponSpread]++
		case tile == shared.TileChgHoming:
			sc.chgSprites[shared.WeaponHoming]++
		case tile == shared.TileChgOrbital:
			sc.chgSprites[shared.WeaponOrbital]++
		case tile == shared.TileChgMega:
			sc.chgSprites[shared.WeaponMegaBeam]++
		default:
			if kind, ox, oy, ok := classifyEnemySprite(tile); ok {
				wpn, siph := siphonWeaponForTag(kind)
				sc.enemies = append(sc.enemies, scannedEnemy{
					cx:         sp.X + ox,
					cy:         sp.Y + oy,
					kind:       kind,
					siphonWpn:  wpn,
					siphonable: siph,
				})
			}
		}
	}
	return sc
}

func absI16(v int16) int16 {
	if v < 0 {
		return -v
	}
	return v
}

func hasCSBSFX(fr shared.FramePacket, id uint8) bool {
	n := int(fr.SFXCount)
	if n > shared.MaxSFXCues {
		n = shared.MaxSFXCues
	}
	for i := 0; i < n; i++ {
		if fr.SFXCues[i] == id {
			return true
		}
	}
	return false
}

// smartPilotSteer returns directional buttons to dodge imminent hazards and align with goalY.
func smartPilotSteer(fr shared.FramePacket, sc scannedScene, px, py, goalX, goalY int16) segacd.Button {
	var btn segacd.Button

	// Dodge Stage 3 / Boss lightning strike column with priority.
	wantX := goalX
	if fr.LightningTimer > 0 && absI16((px+8)-fr.LightningX) < 34 {
		if fr.LightningX > 88 {
			wantX = 24
		} else {
			wantX = fr.LightningX + 42
		}
	}
	if px > wantX+4 {
		btn |= segacd.BtnLeft
	} else if px < wantX-4 {
		btn |= segacd.BtnRight
	}

	// Score candidate Y positions (up, stay, down) for hazard clearance and goal alignment.
	pcx := px + 8
	pcy := py + 8
	dangerAt := func(candY int16) int32 {
		if candY < 30 || candY > 188 {
			return 100000
		}
		var risk int32
		cy := candY + 8
		for _, b := range sc.eBullets {
			dx := b.x - pcx
			if dx < -18 || dx > 76 {
				continue
			}
			dy := absI16(b.y - cy)
			if dy < 22 {
				risk += int32(24-dy) * int32(84-absI16(dx))
			}
		}
		for _, e := range sc.enemies {
			dx := e.cx - pcx
			if dx < -24 || dx > 68 {
				continue
			}
			dy := absI16(e.cy - cy)
			if dy < 28 {
				risk += int32(30-dy) * int32(76-absI16(dx)) * 2
			}
		}
		return risk
	}

	curRisk := dangerAt(py)
	if curRisk > 0 {
		bestY := py
		bestRisk := curRisk
		for _, delta := range []int16{-18, 18, -32, 32, -8, 8} {
			cy := py + delta
			r := dangerAt(cy)
			if r < bestRisk {
				bestRisk = r
				bestY = cy
			}
		}
		if bestY < py-2 {
			btn |= segacd.BtnUp
		} else if bestY > py+2 {
			btn |= segacd.BtnDown
		}
		return btn
	}

	if goalY < pcy-6 && dangerAt(py-4) == 0 {
		btn |= segacd.BtnUp
	} else if goalY > pcy+6 && dangerAt(py+4) == 0 {
		btn |= segacd.BtnDown
	}
	return btn
}

// nearestEnemyY returns the Y coordinate of the best combat target (or Boss / pickup).
func nearestCombatGoalY(fr shared.FramePacket, sc scannedScene, px, py int16) (int16, bool) {
	// Prioritize Shield pickups whenever damaged!
	if fr.Shield < 3 && len(sc.pickups) > 0 {
		return sc.pickups[0].y, true
	}
	bestDist := int16(32000)
	var bestY int16
	found := false
	for _, e := range sc.enemies {
		if e.cx < px+8 || e.cx > 316 {
			continue
		}
		d := absI16(e.cx-px) + absI16(e.cy-(py+8))
		if d < bestDist {
			bestDist = d
			bestY = e.cy
			found = true
		}
	}
	if !found && fr.BossActive && sc.hasBoss {
		return sc.bossY, true
	}
	if !found && fr.BossActive {
		return 104, true
	}
	return bestY, found
}

// --- 1. Cross-CPU FramePacket Layout & Checker Parity ---

func TestCrossCPUFramePacketLayoutAndParity(t *testing.T) {
	if got := unsafe.Sizeof(shared.SpriteDesc{}); got != 8 {
		t.Errorf("unsafe.Sizeof(shared.SpriteDesc{}) = %d, want 8", got)
	}
	if got := unsafe.Sizeof(shared.HighScoreEntry{}); got != 8 {
		t.Errorf("unsafe.Sizeof(shared.HighScoreEntry{}) = %d, want 8", got)
	}
	if got := unsafe.Sizeof(shared.ParallaxBandDesc{}); got != 4 {
		t.Errorf("unsafe.Sizeof(shared.ParallaxBandDesc{}) = %d, want 4", got)
	}
	if got := unsafe.Sizeof(shared.PlaneRowCmd{}); got != 132 {
		t.Errorf("unsafe.Sizeof(shared.PlaneRowCmd{}) = %d, want 132", got)
	}

	loadTyped := func(tags, pattern string) []*packages.Package {
		t.Helper()
		cfg := &packages.Config{
			Mode: packages.NeedName |
				packages.NeedFiles |
				packages.NeedCompiledGoFiles |
				packages.NeedImports |
				packages.NeedDeps |
				packages.NeedTypes |
				packages.NeedSyntax |
				packages.NeedTypesInfo,
			BuildFlags: []string{"-tags=" + tags},
		}
		pkgs, err := packages.Load(cfg, pattern)
		if err != nil {
			t.Fatalf("packages.Load(%q): %v", pattern, err)
		}
		if packages.PrintErrors(pkgs) > 0 {
			t.Fatalf("packages.Load(%q) reported type errors", pattern)
		}
		return pkgs
	}

	mainPkgs := loadTyped("chibiten_md,chibiten_scd,chibiten_console,chibiten_target_scd,chibiten_cpu_m68k,chibiten_cpu_main68k,chibiten_scd_dual_main", "./view/cmd")
	subPkgs := loadTyped("chibiten_scd_sub,chibiten_console,chibiten_target_scd,chibiten_cpu_sub68k,chibiten_scd_dual_sub", "./sim/cmd")

	mainFT, _, err := checker.FindSegaCDFrameStateType(mainPkgs)
	if err != nil || mainFT == nil {
		t.Fatalf("FindSegaCDFrameStateType(view/cmd): ft=%v err=%v", mainFT, err)
	}
	subFT, _, err := checker.FindSegaCDFrameStateType(subPkgs)
	if err != nil || subFT == nil {
		t.Fatalf("FindSegaCDFrameStateType(sim/cmd): ft=%v err=%v", subFT, err)
	}

	mainLayout, err := checker.CheckFrameStateType(mainFT, maxFramePacketBytes)
	if err != nil {
		t.Fatalf("CheckFrameStateType(Main-68K): %v", err)
	}
	subLayout, err := checker.CheckFrameStateType(subFT, maxFramePacketBytes)
	if err != nil {
		t.Fatalf("CheckFrameStateType(Sub-68K): %v", err)
	}

	if mainLayout.Size == 0 || mainLayout.Size > maxFramePacketBytes {
		t.Fatalf("FramePacket size = %d B, want 1..%d B", mainLayout.Size, maxFramePacketBytes)
	}
	if mainLayout.Size != subLayout.Size || mainLayout.Align != subLayout.Align {
		t.Fatalf("Main/Sub FramePacket mismatch: Main=(%d B align %d) Sub=(%d B align %d)",
			mainLayout.Size, mainLayout.Align, subLayout.Size, subLayout.Align)
	}
	if len(mainLayout.Fields) != len(subLayout.Fields) {
		t.Fatalf("Main/Sub FramePacket field count mismatch: Main=%d Sub=%d",
			len(mainLayout.Fields), len(subLayout.Fields))
	}
	for i := range mainLayout.Fields {
		mf, sf := mainLayout.Fields[i], subLayout.Fields[i]
		if mf != sf {
			t.Fatalf("FramePacket field %d drift: Main=%+v Sub=%+v", i, mf, sf)
		}
	}

	// Verify Word RAM MemoryPlan fits both 1M/1M and dynamic 2M modes.
	cfg := shared.DualConfig()
	if _, err := cfg.Plan.ResolveForMode(segacd.Mode1M, mainLayout.Size); err != nil {
		t.Fatalf("MemoryPlan.ResolveForMode(Mode1M, %d): %v", mainLayout.Size, err)
	}
	if _, err := cfg.Plan.ResolveForMode(segacd.Mode2M, mainLayout.Size); err != nil {
		t.Fatalf("MemoryPlan.ResolveForMode(Mode2M, %d): %v", mainLayout.Size, err)
	}

	// Verify full compiler.CheckSegaCDDual with profiling agrees bit-for-bit.
	dualRes, err := compiler.CheckSegaCDDual(compiler.SegaCDDualCheckConfig{
		WordRAM:     compiler.SegaCDWordRAM1M,
		MainPackage: "./view/cmd",
		SubPackage:  "./sim/cmd",
		Profile:     true,
	})
	if err != nil {
		t.Fatalf("compiler.CheckSegaCDDual: %v", err)
	}
	if dualRes.FrameStateBytes != mainLayout.Size {
		t.Fatalf("CheckSegaCDDual.FrameStateBytes = %d, want %d", dualRes.FrameStateBytes, mainLayout.Size)
	}
	if dualRes.MainWRAMProfile == nil || dualRes.MainWRAMProfile.TotalBytes > mainWRAMBudgetBytes {
		t.Fatalf("Main-68K WRAM profile exceeds %d B: %+v", mainWRAMBudgetBytes, dualRes.MainWRAMProfile)
	}
	if dualRes.SubPRGRAMProfile == nil || dualRes.SubPRGRAMProfile.TotalBytes > subPRGRAMBudgetBytes {
		t.Fatalf("Sub-68K PRG-RAM profile exceeds %d B: %+v", subPRGRAMBudgetBytes, dualRes.SubPRGRAMProfile)
	}
	t.Logf("Cross-CPU FramePacket PASS: %s = %d B (<= %d B, %d fields exact Main/Sub parity); Main WRAM=%d/%d B; Sub PRG-RAM=%d/%d B",
		mainLayout.TypeName, mainLayout.Size, maxFramePacketBytes, len(mainLayout.Fields),
		dualRes.MainWRAMProfile.TotalBytes, mainWRAMBudgetBytes,
		dualRes.SubPRGRAMProfile.TotalBytes, subPRGRAMBudgetBytes)
}

// --- 2. Collect-First Weapon Arsenal & TOZ Siphon Upgrades ---

func TestCollectFirstWeaponArsenalAndTOZSiphonUpgrades(t *testing.T) {
	_, _, r := setupDualRunner(t)
	fr := bootAndStartGame(t, r)

	// 1. Collect-first start invariant: strictly WeaponPulse Lv 1 only!
	if fr.Weapon != shared.WeaponPulse {
		t.Fatalf("initial Weapon = %d, want WeaponPulse (%d)", fr.Weapon, shared.WeaponPulse)
	}
	if fr.WeaponMask != (1 << shared.WeaponPulse) {
		t.Fatalf("initial WeaponMask = 0x%02X, want 0x%02X", fr.WeaponMask, 1<<shared.WeaponPulse)
	}
	wantLevels := [5]uint8{1, 0, 0, 0, 0}
	if fr.WeaponLevels != wantLevels {
		t.Fatalf("initial WeaponLevels = %v, want %v", fr.WeaponLevels, wantLevels)
	}

	// 2. Pressing BtnX with only Pulse does NOT switch to any unowned weapon.
	sawDisabledCue := false
	for i := 0; i < 6; i++ {
		f1 := stepFrame(t, r, segacd.BtnX)
		f2 := stepFrame(t, r, 0)
		if hasCSBSFX(f1, shared.CSBSFXDisabled) || hasCSBSFX(f2, shared.CSBSFXDisabled) {
			sawDisabledCue = true
		}
		if f1.Weapon != shared.WeaponPulse || f2.Weapon != shared.WeaponPulse {
			t.Fatalf("BtnX switched to unowned weapon on press %d: %d/%d", i, f1.Weapon, f2.Weapon)
		}
	}
	if !sawDisabledCue {
		t.Fatal("expected CSBSFXDisabled cue when pressing BtnX with only Pulse owned")
	}

	// Set Overdrive speed (Lv 3) for responsive siphoning.
	stepFrame(t, r, segacd.BtnA)
	fr = stepFrame(t, r, 0)

	// Helper: fly cleanly in live gameplay until TOZ Siphon Drone steals wantWpn from a real enemy!
	px, py := int16(56), int16(104)
	siphonWeapon := func(wantWpn uint8, maxFrames int) shared.FramePacket {
		t.Helper()
		startLv := fr.WeaponLevels[wantWpn]
		startOwned := (fr.WeaponMask & (1 << wantWpn)) != 0
		prevState := fr.DroneState
		sawLatchOnTarget := false
		for f := 0; f < maxFrames; f++ {
			sc := scanScene(fr)
			if sc.hasHero {
				px, py = sc.px, sc.py
			}

			// Find a visible siphonable enemy yielding wantWpn.
			var target *scannedEnemy
			bestX := int16(999)
			for i := range sc.enemies {
				e := &sc.enemies[i]
				if e.siphonable && e.siphonWpn == wantWpn && e.cx > px+26 && e.cx < 312 {
					if e.cx < bestX {
						bestX = e.cx
						target = e
					}
				}
			}

			goalY := py + 8
			var btn segacd.Button
			if target != nil {
				goalY = target.cy
				btn = smartPilotSteer(fr, sc, px, py, 52, goalY)
				// Launch drone when aligned with target (do NOT fire while targeting it!).
				if fr.DroneState == shared.DroneDocked && absI16(target.cy-(py+8)) < 26 {
					btn |= segacd.BtnC
				}
			} else {
				if gy, ok := nearestCombatGoalY(fr, sc, px, py); ok {
					goalY = gy
				}
				btn = smartPilotSteer(fr, sc, px, py, 52, goalY)
				// Clear non-target enemies to advance waves quickly.
				if fr.DroneState == shared.DroneDocked {
					btn |= segacd.BtnY
				}
			}

			fr = stepFrame(t, r, btn)
			if fr.State == shared.StateGameOver {
				t.Fatalf("unexpected GameOver while seeking weapon %d", wantWpn)
			}
			if fr.DroneState == shared.DroneLatched {
				sawLatchOnTarget = true
			}
			if sawLatchOnTarget && prevState != shared.DroneDocked && fr.DroneState == shared.DroneDocked {
				if !startOwned && (fr.WeaponMask&(1<<wantWpn)) != 0 {
					return fr
				}
				if startOwned && fr.WeaponLevels[wantWpn] > startLv {
					return fr
				}
				if startOwned && startLv == 3 && fr.Weapon == wantWpn && fr.WeaponLevels[wantWpn] == 3 {
					return fr
				}
				sawLatchOnTarget = false
			}
			prevState = fr.DroneState
		}
		t.Fatalf("timed out siphoning weapon %d (state=%d phase=%d mask=0x%02X levels=%v)",
			wantWpn, fr.State, fr.ActPhase, fr.WeaponMask, fr.WeaponLevels)
		return fr
	}

	// 3. Siphon Spread -> unlocks Lv 1 and auto-selects it.
	fr = siphonWeapon(shared.WeaponSpread, 600)
	if (fr.WeaponMask&(1<<shared.WeaponSpread)) == 0 || fr.WeaponLevels[shared.WeaponSpread] != 1 || fr.Weapon != shared.WeaponSpread {
		t.Fatalf("1st Spread steal failed: mask=0x%02X lv=%d active=%d", fr.WeaponMask, fr.WeaponLevels[shared.WeaponSpread], fr.Weapon)
	}

	// 4. BtnX cycles strictly between owned weapons (Spread -> Pulse -> Spread), skipping unowned!
	stepFrame(t, r, segacd.BtnX)
	fr = stepFrame(t, r, 0)
	if fr.Weapon != shared.WeaponPulse {
		t.Fatalf("BtnX from Spread -> got %d, want WeaponPulse", fr.Weapon)
	}
	stepFrame(t, r, segacd.BtnX)
	fr = stepFrame(t, r, 0)
	if fr.Weapon != shared.WeaponSpread {
		t.Fatalf("BtnX from Pulse -> got %d, want WeaponSpread", fr.Weapon)
	}

	// 5. Siphon Spread again -> Lv 2 -> Lv 3 -> stays capped at Lv 3!
	fr = siphonWeapon(shared.WeaponSpread, 600)
	if fr.WeaponLevels[shared.WeaponSpread] != 2 {
		t.Fatalf("Spread level after 2nd siphon = %d, want 2", fr.WeaponLevels[shared.WeaponSpread])
	}
	fr = siphonWeapon(shared.WeaponSpread, 600)
	if fr.WeaponLevels[shared.WeaponSpread] != 3 {
		t.Fatalf("Spread level after 3rd siphon = %d, want 3", fr.WeaponLevels[shared.WeaponSpread])
	}
	fr = siphonWeapon(shared.WeaponSpread, 800)
	if fr.WeaponLevels[shared.WeaponSpread] != 3 {
		t.Fatalf("Spread level after 4th siphon = %d, want capped at 3", fr.WeaponLevels[shared.WeaponSpread])
	}

	// 6. Unlock remaining 3 stolen weapon families (Homing, Orbital, MegaBeam) in Stage 1A/1B!
	fr = siphonWeapon(shared.WeaponHoming, 900)
	if (fr.WeaponMask&(1<<shared.WeaponHoming)) == 0 || fr.WeaponLevels[shared.WeaponHoming] == 0 || fr.Weapon != shared.WeaponHoming {
		t.Fatalf("Homing steal failed: mask=0x%02X lv=%d active=%d", fr.WeaponMask, fr.WeaponLevels[shared.WeaponHoming], fr.Weapon)
	}
	fr = siphonWeapon(shared.WeaponOrbital, 1200)
	if (fr.WeaponMask&(1<<shared.WeaponOrbital)) == 0 || fr.WeaponLevels[shared.WeaponOrbital] == 0 || fr.Weapon != shared.WeaponOrbital {
		t.Fatalf("Orbital steal failed: mask=0x%02X lv=%d active=%d", fr.WeaponMask, fr.WeaponLevels[shared.WeaponOrbital], fr.Weapon)
	}
	fr = siphonWeapon(shared.WeaponMegaBeam, 2400)
	if (fr.WeaponMask&(1<<shared.WeaponMegaBeam)) == 0 || fr.WeaponLevels[shared.WeaponMegaBeam] == 0 || fr.Weapon != shared.WeaponMegaBeam {
		t.Fatalf("MegaBeam steal failed: mask=0x%02X lv=%d active=%d", fr.WeaponMask, fr.WeaponLevels[shared.WeaponMegaBeam], fr.Weapon)
	}
	t.Logf("Collect-first & TOZ siphon PASS: mask=0x%02X levels=%v", fr.WeaponMask, fr.WeaponLevels)
}

// --- 3. 4-Rule Sacrifice Bomb ---

func TestFourRuleSacrificeBomb(t *testing.T) {
	t.Run("Rule1_SacrificesSelectedAndHighestStolenWeapon", func(t *testing.T) {
		_, _, r := setupDualRunner(t)
		bootAndStartGame(t, r)
		stepFrame(t, r, segacd.BtnA)
		fr := stepFrame(t, r, 0)

		px, py := int16(56), int16(104)
		// Siphon Spread (Wave 1/3/4) and Homing (Wave 8) so we hold Pulse + Spread + Homing.
		wantSeq := []uint8{shared.WeaponSpread, shared.WeaponHoming}
		for _, wantWpn := range wantSeq {
			got := false
			for f := 0; f < 1000 && !got; f++ {
				sc := scanScene(fr)
				if sc.hasHero {
					px, py = sc.px, sc.py
				}
				var btn segacd.Button
				var target *scannedEnemy
				for i := range sc.enemies {
					e := &sc.enemies[i]
					if e.siphonable && e.siphonWpn == wantWpn && e.cx > px+24 && e.cx < 308 {
						target = e
						break
					}
				}
				if target != nil {
					btn = smartPilotSteer(fr, sc, px, py, 52, target.cy)
					if fr.DroneState == shared.DroneDocked && absI16(target.cy-(py+8)) < 26 {
						btn |= segacd.BtnC
					}
				} else {
					gy, _ := nearestCombatGoalY(fr, sc, px, py)
					btn = smartPilotSteer(fr, sc, px, py, 52, gy)
					if fr.DroneState == shared.DroneDocked {
						btn |= segacd.BtnY
					}
				}
				fr = stepFrame(t, r, btn)
				if (fr.WeaponMask & (1 << wantWpn)) != 0 {
					got = true
				}
			}
			if !got {
				t.Fatalf("failed to siphon weapon %d for Rule 1 setup", wantWpn)
			}
		}

		// Wait until at least one enemy bullet is visible on screen (without shooting).
		for f := 0; f < 240; f++ {
			sc := scanScene(fr)
			if sc.hasHero {
				px, py = sc.px, sc.py
			}
			if len(sc.eBullets) > 0 && fr.Weapon == shared.WeaponHoming {
				break
			}
			btn := smartPilotSteer(fr, sc, px, py, 52, 104)
			fr = stepFrame(t, r, btn)
		}

		// Trigger Rule 1 with selected stolen weapon (Homing).
		stepFrame(t, r, segacd.BtnZ)
		fr = stepFrame(t, r, 0)
		if (fr.WeaponMask&(1<<shared.WeaponHoming)) != 0 || fr.WeaponLevels[shared.WeaponHoming] != 0 {
			t.Fatalf("Rule 1 failed to sacrifice selected Homing: mask=0x%02X lv=%d", fr.WeaponMask, fr.WeaponLevels[shared.WeaponHoming])
		}
		if fr.BombKind != 0 || fr.DroneState == shared.DroneOffline || fr.DroneRecharge != 0 {
			t.Fatalf("Rule 1 should not sacrifice drone: bombKind=%d drone=%d recharge=%d", fr.BombKind, fr.DroneState, fr.DroneRecharge)
		}
		if sc := scanScene(fr); len(sc.eBullets) != 0 || sc.bombRings == 0 {
			t.Fatalf("Rule 1 bomb frame bullets=%d rings=%d, want 0 bullets and >0 rings", len(sc.eBullets), sc.bombRings)
		}
		if (fr.WeaponMask&(1<<fr.Weapon)) == 0 || fr.WeaponLevels[fr.Weapon] == 0 {
			t.Fatalf("switched to unowned weapon %d after Rule 1 sacrifice", fr.Weapon)
		}

		// Sub-case: select Pulse while Spread is still owned -> BtnZ sacrifices Spread, keeps Pulse & Drone!
		for tries := 0; tries < 5 && fr.Weapon != shared.WeaponPulse; tries++ {
			stepFrame(t, r, segacd.BtnX)
			fr = stepFrame(t, r, 0)
		}
		if fr.Weapon != shared.WeaponPulse {
			t.Fatalf("failed to cycle to WeaponPulse, got %d", fr.Weapon)
		}
		stepFrame(t, r, segacd.BtnZ)
		fr = stepFrame(t, r, 0)
		if (fr.WeaponMask&(1<<shared.WeaponSpread)) != 0 || fr.WeaponLevels[shared.WeaponSpread] != 0 {
			t.Fatalf("Rule 1 (Pulse selected) failed to sacrifice Spread: mask=0x%02X lv=%d", fr.WeaponMask, fr.WeaponLevels[shared.WeaponSpread])
		}
		if fr.Weapon != shared.WeaponPulse || fr.DroneRecharge != 0 || fr.DroneState == shared.DroneOffline {
			t.Fatalf("Rule 1 (Pulse selected) corrupted Pulse or Drone: w=%d drone=%d recharge=%d", fr.Weapon, fr.DroneState, fr.DroneRecharge)
		}
	})

	t.Run("Rule2_And_Rule3_DroneSacrifice900fAndDisabled", func(t *testing.T) {
		_, _, r := setupDualRunner(t)
		bootAndStartGame(t, r)
		stepFrame(t, r, segacd.BtnA)
		fr := stepFrame(t, r, 0)

		px, py := int16(56), int16(104)
		// Wait for enemy bullet on screen with only Pulse owned.
		for f := 0; f < 240; f++ {
			sc := scanScene(fr)
			if sc.hasHero {
				px, py = sc.px, sc.py
			}
			if len(sc.eBullets) > 0 {
				break
			}
			fr = stepFrame(t, r, smartPilotSteer(fr, sc, px, py, 48, 104))
		}

		// Rule 2: BtnZ sacrifices TOZ Drone -> exact 900-frame (15s) recharge!
		stepFrame(t, r, segacd.BtnZ)
		fr = stepFrame(t, r, 0) // Drawn packet for the bomb press frame!
		if fr.BombKind != 1 || fr.DroneState != shared.DroneOffline || fr.DroneRecharge != droneRegenFrames {
			t.Fatalf("Rule 2 bomb failed: bombKind=%d drone=%d recharge=%d (want 1/Offline/%d)",
				fr.BombKind, fr.DroneState, fr.DroneRecharge, droneRegenFrames)
		}
		if sc := scanScene(fr); len(sc.eBullets) != 0 {
			t.Fatalf("Rule 2 bomb did not clear enemy bullets: %d remain", len(sc.eBullets))
		}

		// Step safely through the 900-frame recharge and exercise Rule 3 mid-way!
		testedRule3 := false
		// Note: we already stepped 1 frame after the bomb press (which decremented recharge to 899 in Sub).
		// On frame index 898 below (total 899 steps after bomb), drawn frame has DroneRecharge == 1;
		// on frame index 899 (total 900 steps after bomb), drawn frame has DroneRecharge == 0 & DroneDocked!
		for f := 1; f <= int(droneRegenFrames); f++ {
			sc := scanScene(fr)
			if sc.hasHero {
				px, py = sc.px, sc.py
			}
			gy, _ := nearestCombatGoalY(fr, sc, px, py)
			btn := smartPilotSteer(fr, sc, px, py, 48, gy)

			// Rule 3 check: press BtnZ while only Pulse remains and Drone is offline with enemy bullet active.
			if !testedRule3 && f > 60 && f < 600 && len(sc.eBullets) > 0 {
				prevBullets := len(sc.eBullets)
				stepFrame(t, r, btn|segacd.BtnZ)
				f++
				fr = stepFrame(t, r, btn)
				if fr.BombDisabledFlash == 0 {
					t.Fatalf("Rule 3 failed: BombDisabledFlash = 0 when bomb disabled at recharge=%d", fr.DroneRecharge)
				}
				if !hasCSBSFX(fr, shared.CSBSFXDisabled) {
					t.Fatal("Rule 3 failed: expected CSBSFXDisabled cue")
				}
				scAfter := scanScene(fr)
				if scAfter.bombRings != 0 {
					t.Fatalf("Rule 3 failed: disabled bomb spawned %d shockwave rings", scAfter.bombRings)
				}
				if len(scAfter.eBullets) == 0 && prevBullets > 0 {
					t.Fatal("Rule 3 failed: disabled bomb must NOT clear enemy bullets")
				}
				testedRule3 = true
				continue
			}

			// Keep firing Pulse to stay safe and clear waves (except while waiting for bullets for Rule 3).
			if testedRule3 || f < 40 {
				btn |= segacd.BtnY
			}
			fr = stepFrame(t, r, btn)
			if fr.State == shared.StateGameOver {
				t.Fatalf("unexpected GameOver during 900-frame Drone recharge at f=%d", f)
			}
			if f == int(droneRegenFrames)-1 {
				if fr.DroneRecharge != 1 || fr.DroneState != shared.DroneOffline {
					t.Fatalf("at 899 frames after bomb: recharge=%d state=%d, want 1/Offline", fr.DroneRecharge, fr.DroneState)
				}
			}
		}
		if !testedRule3 {
			t.Fatal("did not encounter enemy bullets to test Rule 3 during Drone recharge")
		}
		if fr.DroneRecharge != 0 || fr.DroneState != shared.DroneDocked {
			t.Fatalf("after exact 900 frames: recharge=%d state=%d, want 0/Docked", fr.DroneRecharge, fr.DroneState)
		}
	})

	t.Run("Rule4_BossProtectedAtHighHPAndFinishedAtLowHP", func(t *testing.T) {
		_, _, r := setupDualRunner(t)
		bootAndStartGame(t, r)
		stepFrame(t, r, segacd.BtnA)
		fr := stepFrame(t, r, 0)

		px, py := int16(56), int16(104)
		// Play cleanly to Dreadnought Boss, stealing MegaBeam along the way to melt waves quickly!
		for f := 0; f < 16000 && fr.State != shared.StateBoss; f++ {
			sc := scanScene(fr)
			if sc.hasHero {
				px, py = sc.px, sc.py
			}
			gy, hasGoal := nearestCombatGoalY(fr, sc, px, py)
			if !hasGoal {
				gy = 104
			}
			btn := smartPilotSteer(fr, sc, px, py, 52, gy)
			// Siphon MegaBeam (or Spread) early for fast wave clear.
			wantSiphon := false
			if fr.DroneState == shared.DroneDocked && fr.WeaponLevels[shared.WeaponMegaBeam] < 3 {
				for _, e := range sc.enemies {
					if e.siphonable && e.siphonWpn == shared.WeaponMegaBeam && e.cx > px+26 && absI16(e.cy-(py+8)) < 24 {
						wantSiphon = true
						break
					}
				}
			}
			if !wantSiphon && fr.DroneState == shared.DroneDocked && fr.WeaponLevels[shared.WeaponSpread] < 2 && fr.WeaponLevels[shared.WeaponMegaBeam] == 0 {
				for _, e := range sc.enemies {
					if e.siphonable && e.siphonWpn == shared.WeaponSpread && e.cx > px+26 && absI16(e.cy-(py+8)) < 24 {
						wantSiphon = true
						break
					}
				}
			}
			if wantSiphon {
				btn |= segacd.BtnC
			} else if fr.State != shared.StateAct3 || fr.ActPhase != 1 || len(sc.enemies) > 0 {
				btn |= segacd.BtnY
			}
			fr = stepFrame(t, r, btn)
			if fr.State == shared.StateGameOver {
				t.Fatalf("unexpected GameOver reaching Boss for Rule 4 at frame %d (state=%d phase=%d)", f, fr.State, fr.ActPhase)
			}
		}
		if fr.State != shared.StateBoss {
			t.Fatalf("did not reach StateBoss within 16000 frames (got state=%d phase=%d)", fr.State, fr.ActPhase)
		}

		// Wait until Boss finishes entry glide (sc.bossX <= 242) without firing.
		for f := 0; f < 90; f++ {
			sc := scanScene(fr)
			if sc.hasHero {
				px, py = sc.px, sc.py
			}
			fr = stepFrame(t, r, smartPilotSteer(fr, sc, px, py, 52, 104))
			if sc.hasBoss && sc.bossX <= 242 {
				break
			}
		}
		// Ensure we have a stolen weapon or docked drone before high-HP bomb test.
		if (fr.WeaponMask&^(1<<shared.WeaponPulse)) == 0 && fr.DroneState == shared.DroneOffline {
			t.Fatal("neither stolen weapon nor drone available for Boss Rule 4 high-HP test")
		}

		// High HP (> 25%): Sacrifice Bomb MUST NOT instant-kill the Boss!
		hpBefore := fr.BossHP
		if hpBefore <= fr.BossMaxHP>>2 {
			t.Fatalf("Boss HP already low before Rule 4 high-HP test: %d/%d", hpBefore, fr.BossMaxHP)
		}
		stepFrame(t, r, segacd.BtnZ)
		fr = stepFrame(t, r, 0)
		if fr.State != shared.StateBoss || fr.BossHP <= 0 {
			t.Fatalf("Rule 4 violated: bomb instant-killed Boss at high HP (before=%d after=%d state=%d)", hpBefore, fr.BossHP, fr.State)
		}
		if fr.BossHP >= hpBefore {
			t.Fatalf("Rule 4: expected capped damage on Boss, HP stayed %d -> %d", hpBefore, fr.BossHP)
		}

		// Chip Boss down until 0 < BossHP <= BossMaxHP/4 (25% threshold), keeping Drone online or a stolen weapon!
		threshold := fr.BossMaxHP >> 2
		for f := 0; f < 4000 && fr.BossHP > threshold; f++ {
			sc := scanScene(fr)
			if sc.hasHero {
				px, py = sc.px, sc.py
			}
			gy, _ := nearestCombatGoalY(fr, sc, px, py)
			btn := smartPilotSteer(fr, sc, px, py, 52, gy)
			// Switch to Pulse when Boss gets close to threshold so piercing MegaBeam doesn't overshoot past 0!
			if fr.BossHP < threshold+30 && fr.Weapon != shared.WeaponPulse {
				btn |= segacd.BtnX
			} else if fr.BossHP > threshold+4 {
				btn |= segacd.BtnY
			} else if (f & 7) == 0 {
				btn |= segacd.BtnY
			}
			fr = stepFrame(t, r, btn)
			if fr.State != shared.StateBoss || fr.BossHP == 0 {
				t.Fatalf("Boss died before testing Rule 4 <=25%% bomb finish (state=%d hp=%d)", fr.State, fr.BossHP)
			}
		}

		// Wait if needed until Drone is online (or we already hold a stolen weapon).
		for f := 0; f < 920 && (fr.WeaponMask&^(1<<shared.WeaponPulse)) == 0 && fr.DroneState == shared.DroneOffline; f++ {
			sc := scanScene(fr)
			if sc.hasHero {
				px, py = sc.px, sc.py
			}
			fr = stepFrame(t, r, smartPilotSteer(fr, sc, px, py, 48, 104))
		}

		// Low HP (<= 25%): Sacrifice Bomb FINISHES the Boss!
		if fr.BossHP <= 0 || fr.BossHP > threshold {
			t.Fatalf("unexpected Boss HP before low-HP finish: %d (want 1..%d)", fr.BossHP, threshold)
		}
		stepFrame(t, r, segacd.BtnZ)
		fr = stepFrame(t, r, 0)
		if fr.BossHP != 0 {
			t.Fatalf("Rule 4 low-HP bomb failed to finish Boss: BossHP=%d (threshold=%d)", fr.BossHP, threshold)
		}
		// Step through 90-frame death climax -> StateEnding!
		for f := 0; f < 110 && fr.State != shared.StateEnding; f++ {
			fr = stepFrame(t, r, 0)
		}
		if fr.State != shared.StateEnding {
			t.Fatalf("expected StateEnding after Rule 4 Boss finish, got state=%d", fr.State)
		}
	})
}

// --- 4. 5x3 Distinct Multi-Tier Charged Shots ---

func TestMultiTierChargedShotsAll5Weapons(t *testing.T) {
	_, _, r := setupDualRunner(t)
	bootAndStartGame(t, r)
	stepFrame(t, r, segacd.BtnA)
	fr := stepFrame(t, r, 0)

	// Expected distinct charged sprite counts per weapon (0..4) x tier (1..3).
	wantCounts := [5][3]int{
		{1, 2, 3}, // Pulse: distinct Y lances (TileChgPulse)
		{1, 2, 3}, // Spread: starburst novas (TileChgSpread)
		{3, 5, 8}, // Homing: seeker cluster pods (TileChgHoming)
		{1, 2, 4}, // Orbital: giant saw rings (TileChgOrbital)
		{1, 2, 3}, // MegaBeam: chained 32x32 giga segments (TileChgMega)
	}
	var tested [5][3]bool
	testedTotal := 0

	px, py := int16(56), int16(104)

	// Helper: switch to wpn, hold BtnB 100 frames (verifying exact tier cap), release & check charged sprites!
	testWeaponTier := func(wpn, tier uint8) {
		t.Helper()
		for tries := 0; tries < 6 && fr.Weapon != wpn; tries++ {
			sc := scanScene(fr)
			if sc.hasHero {
				px, py = sc.px, sc.py
			}
			stepFrame(t, r, smartPilotSteer(fr, sc, px, py, 44, 104)|segacd.BtnX)
			fr = stepFrame(t, r, smartPilotSteer(fr, sc, px, py, 44, 104))
		}
		if fr.Weapon != wpn {
			t.Fatalf("failed to select weapon %d (mask=0x%02X levels=%v)", wpn, fr.WeaponMask, fr.WeaponLevels)
		}

		// Hold BtnB for 100 frames while dodging hazards & pickups -> verify ChargeTier caps strictly at tier!
		var maxTierSeen uint8
		var maxTimerSeen uint8
		for f := 0; f < 100; f++ {
			sc := scanScene(fr)
			if sc.hasHero {
				px, py = sc.px, sc.py
			}
			holdY := int16(104)
			for _, pk := range sc.pickups {
				if pk.x > px-28 && pk.x < px+160 {
					if pk.y >= 104 {
						holdY = 36
					} else {
						holdY = 180
					}
					break
				}
			}
			btn := smartPilotSteer(fr, sc, px, py, 44, holdY) | segacd.BtnB
			fr = stepFrame(t, r, btn)
			if fr.State == shared.StateGameOver {
				t.Fatalf("GameOver while charging wpn=%d tier=%d", wpn, tier)
			}
			if fr.ChargeTier > maxTierSeen {
				maxTierSeen = fr.ChargeTier
			}
			if fr.ChargeTimer > maxTimerSeen {
				maxTimerSeen = fr.ChargeTimer
			}
		}
		actualTier := fr.WeaponLevels[wpn]
		if maxTierSeen != actualTier {
			t.Fatalf("wpn=%d Lv %d held 100f: maxChargeTier=%d, want strictly capped at %d", wpn, actualTier, maxTierSeen, actualTier)
		}
		if actualTier == 3 && maxTimerSeen != 90 {
			t.Fatalf("wpn=%d Lv 3 maxChargeTimer=%d, want 90", wpn, maxTimerSeen)
		}

		// Keep holding BtnB until the firing lane directly in front of the ship is clear,
		// so non-piercing charged shots (Spread/Homing) do not immediately detonate on frame 0!
		for wait := 0; wait < 120; wait++ {
			sc := scanScene(fr)
			if sc.hasHero {
				px, py = sc.px, sc.py
			}
			laneClear := true
			avoidY := int16(104)
			for _, e := range sc.enemies {
				if e.cx > px+4 && e.cx < px+130 && absI16(e.cy-(py+8)) < 50 {
					laneClear = false
					if e.cy >= 108 {
						avoidY = 44
					} else {
						avoidY = 172
					}
					break
				}
			}
			if laneClear {
				break
			}
			btn := smartPilotSteer(fr, sc, px, py, 36, avoidY) | segacd.BtnB
			fr = stepFrame(t, r, btn)
			if fr.State == shared.StateGameOver {
				t.Fatalf("GameOver waiting for clear lane wpn=%d tier=%d", wpn, actualTier)
			}
		}
		actualTier = fr.WeaponLevels[wpn]

		// Release BtnB and observe charged projectile sprites over the next 6 frames.
		maxObserved := 0
		for f := 0; f < 6; f++ {
			sc := scanScene(fr)
			if sc.hasHero {
				px, py = sc.px, sc.py
			}
			fr = stepFrame(t, r, smartPilotSteer(fr, sc, px, py, 44, 104))
			scNow := scanScene(fr)
			got := scNow.chgSprites[wpn]
			if wpn == shared.WeaponPulse {
				got = len(scNow.chgPulseRows)
			}
			if got > maxObserved {
				maxObserved = got
			}
		}
		want := wantCounts[wpn][actualTier-1]
		if maxObserved < want {
			t.Fatalf("wpn=%d tier=%d: observed max %d charged sprites, want >= %d", wpn, actualTier, maxObserved, want)
		}
		if !tested[wpn][actualTier-1] {
			tested[wpn][actualTier-1] = true
			testedTotal++
		}
	}

	// Test Pulse Lv 1 immediately at Stage 1A start (clear open lane)!
	testWeaponTier(shared.WeaponPulse, 1)

	// Play through Stage 1A -> Stage 2A, siphoning every weapon that still needs levels 1..3!
	for f := 0; f < 10000 && testedTotal < 15; f++ {
		// Check if any currently owned weapon is at an untested level!
		ranTest := false
		for w := uint8(0); w < 5; w++ {
			lv := fr.WeaponLevels[w]
			if (fr.WeaponMask&(1<<w)) != 0 && lv >= 1 && lv <= 3 && !tested[w][lv-1] {
				// Wait until immediate front lane isn't blocked so non-piercing Spread/Homing salvo isn't eaten on frame 0.
				sc := scanScene(fr)
				if sc.hasHero {
					px, py = sc.px, sc.py
				}
				laneClear := true
				for _, e := range sc.enemies {
					if e.cx > px+16 && e.cx < px+96 && absI16(e.cy-(py+8)) < 36 {
						laneClear = false
						break
					}
				}
				if laneClear {
					testWeaponTier(w, lv)
					ranTest = true
					break
				}
			}
		}
		if ranTest || testedTotal >= 15 {
			continue
		}

		sc := scanScene(fr)
		if sc.hasHero {
			px, py = sc.px, sc.py
		}

		// Pick any visible siphonable enemy whose weapon still needs upgrades!
		var target *scannedEnemy
		bestX := int16(999)
		for i := range sc.enemies {
			e := &sc.enemies[i]
			if !e.siphonable || e.cx <= px+26 || e.cx >= 312 {
				continue
			}
			w := e.siphonWpn
			if fr.WeaponLevels[w] < 3 {
				if e.cx < bestX {
					bestX = e.cx
					target = e
				}
			}
		}

		var btn segacd.Button
		if target != nil {
			btn = smartPilotSteer(fr, sc, px, py, 48, target.cy)
			if fr.DroneState == shared.DroneDocked && absI16(target.cy-(py+8)) < 26 {
				btn |= segacd.BtnC
			}
		} else {
			gy, ok := nearestCombatGoalY(fr, sc, px, py)
			if !ok {
				gy = 104
			}
			btn = smartPilotSteer(fr, sc, px, py, 48, gy)
			if fr.DroneState == shared.DroneDocked {
				btn |= segacd.BtnY
			}
		}

		fr = stepFrame(t, r, btn)
		if fr.State == shared.StateGameOver {
			t.Fatalf("unexpected GameOver in 5x3 charged shot test at frame %d (tested=%d/15 levels=%v)", f, testedTotal, fr.WeaponLevels)
		}
	}

	if testedTotal != 15 {
		t.Fatalf("tested %d/15 (weapon x tier) charged shots (levels=%v, tested=%v)", testedTotal, fr.WeaponLevels, tested)
	}
	t.Logf("All 5x3 = 15 multi-tier charged shots PASS (levels=%v)", fr.WeaponLevels)
}

// --- 5. TOZ Siphon Drone Defensive Bullet-Blocking & Non-Boss Absorb ---

func TestTOZSiphonDroneDefensiveBlockAndAbsorb(t *testing.T) {
	t.Run("BlocksBulletsWhileDocked", func(t *testing.T) {
		_, _, r := setupDualRunner(t)
		bootAndStartGame(t, r)
		stepFrame(t, r, segacd.BtnA)
		fr := stepFrame(t, r, 0)

		if fr.DroneState != shared.DroneDocked {
			t.Fatalf("initial DroneState = %d, want DroneDocked", fr.DroneState)
		}
		px, py := int16(56), int16(104)
		sawFlash := false
		for f := 0; f < 500 && fr.DroneBlocks < 3; f++ {
			sc := scanScene(fr)
			if sc.hasHero {
				px, py = sc.px, sc.py
			}
			// Position docked TOZ Drone (px+34, py+8) directly in front of incoming enemy bullets!
			var btn segacd.Button
			if px > 54 {
				btn |= segacd.BtnLeft
			} else if px < 46 {
				btn |= segacd.BtnRight
			}
			targetY := int16(104)
			bestX := int16(999)
			for _, b := range sc.eBullets {
				if b.x > px+32 && b.x < bestX {
					bestX = b.x
					targetY = b.y
				}
			}
			if targetY < py+6 {
				btn |= segacd.BtnUp
			} else if targetY > py+10 {
				btn |= segacd.BtnDown
			}
			fr = stepFrame(t, r, btn)
			if fr.DroneBlockFlash > 0 {
				sawFlash = true
			}
		}
		if fr.DroneBlocks < 3 {
			t.Fatalf("docked TOZ drone blocked %d bullets, want >= 3", fr.DroneBlocks)
		}
		if !sawFlash {
			t.Fatal("expected DroneBlockFlash > 0 during docked bullet block")
		}
		if fr.Score < 75 {
			t.Fatalf("Score after >=3 docked blocks = %d, want >= 75", fr.Score)
		}
		if fr.Shield != 3 || fr.Lives != 3 {
			t.Fatalf("player should remain undamaged by docked drone blocks: shield=%d lives=%d", fr.Shield, fr.Lives)
		}
	})

	t.Run("BlocksBulletsWhileInFlight", func(t *testing.T) {
		_, _, r := setupDualRunner(t)
		bootAndStartGame(t, r)
		stepFrame(t, r, segacd.BtnA)
		fr := stepFrame(t, r, 0)

		px, py := int16(56), int16(104)
		sawInFlightBlock := false
		sawFlash := false
		for f := 0; f < 700 && !sawInFlightBlock; f++ {
			sc := scanScene(fr)
			if sc.hasHero {
				px, py = sc.px, sc.py
			}
			var btn segacd.Button
			if px > 48 {
				btn |= segacd.BtnLeft
			}
			// Align with incoming enemy bullet ahead and launch TOZ Drone into it!
			for _, b := range sc.eBullets {
				if b.x > px+50 && b.x < 240 {
					if b.y < py+6 {
						btn |= segacd.BtnUp
					} else if b.y > py+10 {
						btn |= segacd.BtnDown
					}
					if fr.DroneState == shared.DroneDocked && absI16(b.y-(py+8)) < 14 {
						btn |= segacd.BtnC
					}
					break
				}
			}
			prevBlocks := fr.DroneBlocks
			fr = stepFrame(t, r, btn)
			if fr.DroneBlocks > prevBlocks && fr.DroneState != shared.DroneDocked {
				sawInFlightBlock = true
			}
			if fr.DroneBlockFlash > 0 {
				sawFlash = true
			}
		}
		if !sawInFlightBlock || !sawFlash {
			t.Fatalf("in-flight TOZ drone block failed: sawInFlight=%v sawFlash=%v blocks=%d",
				sawInFlightBlock, sawFlash, fr.DroneBlocks)
		}
		if fr.Shield != 3 || fr.Lives != 3 {
			t.Fatalf("player should remain undamaged during in-flight block: shield=%d lives=%d", fr.Shield, fr.Lives)
		}
	})

	t.Run("DestroysNonBossEnemyOnAbsorb", func(t *testing.T) {
		_, _, r := setupDualRunner(t)
		bootAndStartGame(t, r)
		stepFrame(t, r, segacd.BtnA)
		fr := stepFrame(t, r, 0)

		px, py := int16(56), int16(104)
		sawLatched := false
		sawAbsorbKill := false
		for f := 0; f < 500 && !sawAbsorbKill; f++ {
			sc := scanScene(fr)
			if sc.hasHero {
				px, py = sc.px, sc.py
			}
			var target *scannedEnemy
			for i := range sc.enemies {
				e := &sc.enemies[i]
				if e.siphonable && e.siphonWpn == shared.WeaponSpread && e.cx > px+28 && e.cx < 304 {
					target = e
					break
				}
			}
			var btn segacd.Button
			if target != nil {
				btn = smartPilotSteer(fr, sc, px, py, 48, target.cy)
				if fr.DroneState == shared.DroneDocked && absI16(target.cy-(py+8)) < 24 {
					btn |= segacd.BtnC
				}
			} else {
				btn = smartPilotSteer(fr, sc, px, py, 48, 174)
			}
			prevState := fr.DroneState
			prevExp := sc.explosions
			fr = stepFrame(t, r, btn)
			if fr.DroneState == shared.DroneLatched {
				sawLatched = true
			}
			if sawLatched && prevState == shared.DroneLatched && fr.DroneState == shared.DroneReturning {
				if scanScene(fr).explosions > prevExp || fr.Score > 0 {
					sawAbsorbKill = true
				}
			}
		}
		if !sawLatched || !sawAbsorbKill {
			t.Fatalf("TOZ drone did not latch & destroy enemy on absorb: latched=%v kill=%v", sawLatched, sawAbsorbKill)
		}
		// Wait for drone to dock and grant WeaponSpread.
		for f := 0; f < 90 && fr.Weapon != shared.WeaponSpread; f++ {
			fr = stepFrame(t, r, 0)
		}
		if fr.Weapon != shared.WeaponSpread || (fr.WeaponMask&(1<<shared.WeaponSpread)) == 0 {
			t.Fatalf("expected WeaponSpread stolen on return, got weapon=%d mask=0x%02X", fr.Weapon, fr.WeaponMask)
		}
	})
}

// --- 6. Player Mortality: Damage, Shield, Lives, Game Over & Restart ---

func TestPlayerNotImmortalDamageShieldLivesAndGameOver(t *testing.T) {
	_, _, r := setupDualRunner(t)
	bootAndStartGame(t, r)
	stepFrame(t, r, segacd.BtnA)
	fr := stepFrame(t, r, 0)

	if fr.Lives != 3 || fr.Shield != 3 {
		t.Fatalf("unexpected start lives/shield: %d/%d, want 3/3", fr.Lives, fr.Shield)
	}

	// Put TOZ Drone offline via Rule 2 Sacrifice Bomb so the drone never intercepts hits!
	stepFrame(t, r, segacd.BtnZ)
	fr = stepFrame(t, r, 0)

	px, py := int16(56), int16(104)
	sawShieldDrop := false
	sawLifeDrop := false
	sawHitFeedback := false
	prevShield := fr.Shield
	prevLives := fr.Lives

	// Intentionally steer hero fuselage into incoming enemies & enemy bullets until Game Over!
	for f := 0; f < 3600 && fr.State != shared.StateGameOver; f++ {
		sc := scanScene(fr)
		if sc.hasHero {
			px, py = sc.px, sc.py
		}
		var goalX, goalY int16 = 140, 104
		found := false
		// Prefer flying directly into nearest enemy or bullet.
		bestD := int16(32000)
		for _, b := range sc.eBullets {
			d := absI16(b.x-(px+8)) + absI16(b.y-(py+8))
			if d < bestD {
				bestD = d
				goalX, goalY = b.x-8, b.y-8
				found = true
			}
		}
		for _, e := range sc.enemies {
			d := absI16(e.cx-(px+8)) + absI16(e.cy-(py+8))
			if d < bestD {
				bestD = d
				goalX, goalY = e.cx-8, e.cy-8
				found = true
			}
		}
		var btn segacd.Button
		if found {
			if px < goalX-2 {
				btn |= segacd.BtnRight
			} else if px > goalX+2 {
				btn |= segacd.BtnLeft
			}
			if py < goalY-2 {
				btn |= segacd.BtnDown
			} else if py > goalY+2 {
				btn |= segacd.BtnUp
			}
		}
		fr = stepFrame(t, r, btn)
		if fr.Shield < prevShield {
			sawShieldDrop = true
			if fr.ShakeTimer > 0 {
				sawHitFeedback = true
			}
		}
		if fr.Lives < prevLives {
			sawLifeDrop = true
			if fr.Lives > 0 && fr.Shield != 3 {
				t.Fatalf("expected Shield reset to 3 after losing life, got lives=%d shield=%d", fr.Lives, fr.Shield)
			}
		}
		prevShield = fr.Shield
		prevLives = fr.Lives
	}

	if !sawShieldDrop || !sawLifeDrop || !sawHitFeedback {
		t.Fatalf("incomplete damage progression: shieldDrop=%v lifeDrop=%v feedback=%v",
			sawShieldDrop, sawLifeDrop, sawHitFeedback)
	}
	if fr.State != shared.StateGameOver || fr.Lives != 0 || fr.Shield != 0 {
		t.Fatalf("expected StateGameOver (0/0), got state=%d lives=%d shield=%d", fr.State, fr.Lives, fr.Shield)
	}
	if !fr.StopBGM {
		t.Fatal("expected StopBGM == true on Game Over")
	}

	// Step 2 frames so Game Over plane rebuild draws cleanly, then verify non-black pixels!
	stepFrame(t, r, 0)
	stepFrame(t, r, 0)
	r.Host().VDP.RenderFrame()
	nonBlack, distinct := countFramePixels(r.Host().VDP.FrameRGBA[:])
	if nonBlack < 1000 || distinct < 200 {
		t.Fatalf("Game Over frame too blank: nonBlack=%d distinct=%d", nonBlack, distinct)
	}

	// Start button on Game Over returns cleanly to Title!
	stepFrame(t, r, segacd.BtnStart)
	fr = stepFrame(t, r, 0)
	if fr.State != shared.StateTitle {
		t.Fatalf("state after Game Over Start = %d, want StateTitle", fr.State)
	}
}

// --- 7. Multi-Act Mirrored .CSB Banks (Zero CD-DA) & 16-Slot Direct Sub-68K RF5C164 PCM SFX ---

func TestMultiActMirroredCSBBanksAnd16SlotPCMSFX(t *testing.T) {
	// 1. Verify all 4 .CSB banks exist, carry CSB1 magic, and fit inside shared.MirroredCSBBytes (20 KB).
	csbFiles := []string{shared.MusBankMenu, shared.MusBankS1, shared.MusBankS2, shared.MusBankS3}
	for _, name := range csbFiles {
		raw, err := os.ReadFile(filepath.Join("data", name))
		if err != nil {
			t.Fatalf("ReadFile(data/%s): %v", name, err)
		}
		if len(raw) < 4 || string(raw[:4]) != "CSB1" {
			t.Fatalf("%s missing CSB1 header magic", name)
		}
		if uint32(len(raw)) > shared.MirroredCSBBytes {
			t.Fatalf("%s size = %d B exceeds shared.MirroredCSBBytes (%d B)", name, len(raw), shared.MirroredCSBBytes)
		}
	}

	// 2. Verify chibiten.toml configures zero CD-DA audio tracks (100% mirrored .CSB + PCM SFX).
	m, err := compiler.LoadManifest(".")
	if err != nil || m == nil {
		t.Fatalf("LoadManifest(.): m=%v err=%v", m, err)
	}
	if len(m.SegaCD.AudioTracks) != 0 {
		t.Fatalf("chibiten.toml audio_tracks = %v, want empty (zero CD-DA)", m.SegaCD.AudioTracks)
	}

	// 3. Verify 16-slot direct Sub-68K RF5C164 PCM bank loads cleanly and drains all 16 slots with zero stalls.
	pcmRaw, err := os.ReadFile(filepath.Join("data", shared.PCMSFXBankFile))
	if err != nil {
		t.Fatalf("ReadFile(data/%s): %v", shared.PCMSFXBankFile, err)
	}
	if len(pcmRaw) > pcm.MaxBankBytes {
		t.Fatalf("%s size = %d B exceeds pcm.MaxBankBytes (%d B)", shared.PCMSFXBankFile, len(pcmRaw), pcm.MaxBankBytes)
	}
	var bank pcm.Bank
	if err := bank.LoadFromBytes(string(pcmRaw)); err != nil {
		t.Fatalf("pcm.Bank.LoadFromBytes(%s): %v", shared.PCMSFXBankFile, err)
	}
	if !bank.Loaded() || bank.SlotCount() != shared.PCMSFXSlotCount {
		t.Fatalf("SFX_PCM.BIN loaded=%v slots=%d, want true/%d", bank.Loaded(), bank.SlotCount(), shared.PCMSFXSlotCount)
	}
	before := bank.PlayCount()
	for slot := uint8(0); slot < shared.PCMSFXSlotCount; slot++ {
		bank.Play(slot&7, slot, 0xE0, pcm.PanCenter)
	}
	bank.Step()
	if bank.Pending() != 0 {
		t.Fatalf("bank.Pending() = %d after Step(), want 0", bank.Pending())
	}
	if delta := bank.PlayCount() - before; delta < uint32(shared.PCMSFXSlotCount) {
		t.Fatalf("PCM PlayCount delta = %d, want >= %d", delta, shared.PCMSFXSlotCount)
	}
}

// --- 8. Full 3-Stage Dual-CPU 1M/1M Campaign, Dynamic 1M->2M->1M ASIC Earth & 7 Screenshots ---

func TestAetherVanguardDualCPUFullCampaignAndScreenshots(t *testing.T) {
	_, v, r := setupDualRunner(t)
	captureDir := os.Getenv("AETHER_CAPTURE_DIR")

	// Preload expected .CSB banks from disk to assert exact MirroredCSB() byte parity per Act!
	readBank := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join("data", name))
		if err != nil {
			t.Fatalf("ReadFile(data/%s): %v", name, err)
		}
		return string(b)
	}
	csbMenu := readBank(shared.MusBankMenu)
	csbS1 := readBank(shared.MusBankS1)
	csbS2 := readBank(shared.MusBankS2)
	csbS3 := readBank(shared.MusBankS3)

	// 1. Intro Cutscene: BOOT.PAK staged + MUS_MENU.CSB mirrored + SongMenuIntro.
	var fr shared.FramePacket
	for i := 0; i < 8; i++ {
		fr = stepFrame(t, r, 0)
	}
	if fr.State != shared.StateIntro {
		t.Fatalf("initial state = %d, want StateIntro", fr.State)
	}
	if (fr.StageReadyMask & shared.StageReadyBoot) == 0 {
		t.Fatalf("BOOT.PAK not staged: StageReadyMask=0x%02X", fr.StageReadyMask)
	}
	if got := r.MainContext().MirroredCSB(); got != csbMenu {
		t.Fatalf("Intro MirroredCSB mismatch: len=%d want=%d", len(got), len(csbMenu))
	}
	if fr.SongID != shared.SongMenuIntro || fr.StopBGM {
		t.Fatalf("Intro song = (%d, stop=%v), want (%d, false)", fr.SongID, fr.StopBGM, shared.SongMenuIntro)
	}

	// 2. Skip Intro -> Title Screen (MUS_MENU.CSB, SongMenuTitle).
	stepFrame(t, r, segacd.BtnStart)
	for i := 0; i < 20; i++ {
		fr = stepFrame(t, r, 0)
	}
	if fr.State != shared.StateTitle {
		t.Fatalf("state after intro skip = %d, want StateTitle", fr.State)
	}
	if fr.SongID != shared.SongMenuTitle || r.MainContext().MirroredCSB() != csbMenu {
		t.Fatalf("Title music mismatch: song=%d bankLen=%d", fr.SongID, len(r.MainContext().MirroredCSB()))
	}
	r.Host().VDP.RenderFrame()
	titleNB, titleDist := countFramePixels(r.Host().VDP.FrameRGBA[:])
	if titleNB < 500 || titleDist < 500 {
		t.Fatalf("Title frame too blank: nonBlack=%d distinct=%d", titleNB, titleDist)
	}

	// 3. Start -> Stage 1A: Station Escape!
	stepFrame(t, r, segacd.BtnStart)
	fr = stepFrame(t, r, 0)
	if fr.State != shared.StateAct1 || fr.ActPhase != 0 {
		fr = stepFrame(t, r, 0)
	}
	if fr.State != shared.StateAct1 || fr.ActPhase != 0 {
		t.Fatalf("state/phase after Start = %d/%d, want StateAct1/0", fr.State, fr.ActPhase)
	}
	if fr.Weapon != shared.WeaponPulse || fr.WeaponMask != (1<<shared.WeaponPulse) || fr.WeaponLevels[shared.WeaponPulse] != 1 {
		t.Fatalf("collect-first start violated: w=%d mask=0x%02X levels=%v", fr.Weapon, fr.WeaponMask, fr.WeaponLevels)
	}

	// Exercise BtnA speed shift (2 -> 3).
	stepFrame(t, r, segacd.BtnA)
	fr = stepFrame(t, r, 0)
	if fr.SpeedLevel != 3 {
		t.Fatalf("SpeedLevel after BtnA = %d, want 3", fr.SpeedLevel)
	}

	// Verify 0 Z80 BUSREQ pauses during 1M/1M Stage 1A boot!
	if pauses := r.MainContext().Z80BusPauseCount(); pauses != 0 {
		t.Fatalf("Z80BusPauseCount during 1M/1M Stage 1A = %d, want 0", pauses)
	}

	// Campaign milestone & screenshot tracking.
	var (
		sawS1Station       bool
		sawS1Turret        bool
		sawS1Armada        bool
		sawS1Asteroids     bool
		sawAsteroidKind    bool
		sawMode2MEarth     bool
		sawLiveEarthPixels bool
		sawReturn1MInAct2  bool
		trans1To2Frames    int
		trans1To2MinNB     = chibiten.ScreenWidth * chibiten.ScreenHeight
		trans1To2MinDist   = chibiten.ScreenWidth * chibiten.ScreenHeight
		sawS2Satellites    bool
		sawSatelliteKind   bool
		sawS2Reentry       bool
		sawDiagonalScroll  bool
		maxReentryHeat     uint8
		trans2To3Frames    int
		trans2To3MinNB     = chibiten.ScreenWidth * chibiten.ScreenHeight
		trans2To3MinDist   = chibiten.ScreenWidth * chibiten.ScreenHeight
		sawS3Gravity       bool
		sawS3Horizon       bool
		sawGravityPull     bool
		sawLightningStrike bool
		sawBHAnimMask      uint8
		sawBoss            bool
		maxBossPhase       uint8
		bossDyingFrames    int
		testedWeaponCycle  bool
		testedBomb         bool
		sawMusicS1Escape   bool
		sawMusicS1Armada   bool
		sawMusicS2Earth    bool
		sawMusicS2Reentry  bool
		sawMusicS3Void     bool
		sawMusicS3Boss     bool
		s1cChargeMode      bool
		bossChargeMode     bool
		bossShotReleased   bool
		captured           = map[string]bool{}
	)

	captureOnce := func(key, filename string) {
		if captured[key] {
			return
		}
		captured[key] = true
		if captureDir != "" {
			saveVDPScreenshot2x(t, r.Host(), captureDir, filename)
		}
	}

	px, py := int16(56), int16(104)
	const maxCampaignFrames = 22000
	for frame := 0; frame < maxCampaignFrames && fr.State != shared.StateEnding; frame++ {
		sc := scanScene(fr)
		if sc.hasHero {
			px, py = sc.px, sc.py
		}
		gy, hasGoal := nearestCombatGoalY(fr, sc, px, py)
		if !hasGoal {
			gy = 104
		}
		btn := smartPilotSteer(fr, sc, px, py, 52, gy)

		// Siphon Spread early, then MegaBeam in Stage 1B/1C/2A so our arsenal upgrades organically!
		wantSiphon := false
		if fr.DroneState == shared.DroneDocked {
			for _, e := range sc.enemies {
				if !e.siphonable || e.cx <= px+26 || e.cx >= 306 {
					continue
				}
				if (e.siphonWpn == shared.WeaponMegaBeam && fr.WeaponLevels[shared.WeaponMegaBeam] < 3) ||
					(e.siphonWpn == shared.WeaponSpread && fr.WeaponLevels[shared.WeaponSpread] < 2) ||
					(e.siphonWpn == shared.WeaponOrbital && fr.WeaponLevels[shared.WeaponOrbital] == 0) {
					if absI16(e.cy-(py+8)) < 24 {
						wantSiphon = true
						break
					}
				}
			}
		}

		// Stage 1C: hold BtnB to charge up a visible multi-tier charge HUD + nose vortex for screenshot #2!
		if fr.State == shared.StateAct1 && fr.ActPhase == 2 && fr.PhaseTimer > 150 && !captured["02_stage1c"] {
			s1cChargeMode = true
		}

		// Boss fight: wait for Boss entry glide (bossX <= 246), then charge & unleash multi-tier ult!
		if fr.State == shared.StateBoss && fr.BossActive && fr.BossHP > 0 && !captured["07_boss"] && !bossShotReleased {
			if sc.hasBoss && sc.bossX <= 246 {
				bossChargeMode = true
			}
		}

		switch {
		case s1cChargeMode && !captured["02_stage1c"] && fr.State == shared.StateAct1 && fr.ActPhase == 2:
			wantTier := fr.WeaponLevels[fr.Weapon]
			if wantTier < 1 {
				wantTier = 1
			}
			if fr.ChargeTier < wantTier {
				btn |= segacd.BtnB
			} else {
				btn |= segacd.BtnY
			}
		case fr.State == shared.StateBoss && (!sc.hasBoss || sc.bossX > 246):
			// Hold fire while Dreadnought Boss completes its dramatic entry glide into the arena!
		case bossChargeMode && !captured["07_boss"] && fr.State == shared.StateBoss && fr.BossHP > 0:
			// Switch to MegaBeam if owned and not currently active!
			if (fr.WeaponMask&(1<<shared.WeaponMegaBeam)) != 0 && fr.Weapon != shared.WeaponMegaBeam && fr.ChargeTimer == 0 {
				btn |= segacd.BtnX
			} else {
				wantTier := fr.WeaponLevels[fr.Weapon]
				if wantTier < 1 {
					wantTier = 1
				}
				if fr.ChargeTier < wantTier {
					btn |= segacd.BtnB
				} else {
					// Release BtnB this frame to unleash the multi-tier charged shot!
					bossShotReleased = true
					bossChargeMode = false
				}
			}
		case wantSiphon:
			btn |= segacd.BtnC
		case fr.State == shared.StateAct3 && fr.ActPhase == 1 && len(sc.enemies) == 0:
			// Hold fire between final Stage 3B wave and Boss entry so stray piercing beams don't clip Boss early.
		default:
			btn |= segacd.BtnY
		}

		// Exercise BtnX weapon cycling once a second weapon is owned.
		if !testedWeaponCycle && (fr.WeaponMask&^(1<<shared.WeaponPulse)) != 0 && fr.ChargeTimer == 0 && frame%17 == 0 {
			btn |= segacd.BtnX
			testedWeaponCycle = true
		}

		// Exercise BtnZ Sacrifice Bomb once in Stage 2A (keeping MegaBeam if possible by selecting Pulse or sacrificing an extra weapon).
		if fr.State == shared.StateAct2 && fr.ActPhase == 0 && !testedBomb && fr.PhaseTimer > 40 && fr.DroneRecharge == 0 {
			btn |= segacd.BtnZ
			testedBomb = true
		}

		fr = stepFrame(t, r, btn)
		if fr.State == shared.StateGameOver {
			t.Fatalf("unexpected GameOver during full campaign at frame=%d (state=%d phase=%d lives=%d shield=%d)",
				frame, fr.State, fr.ActPhase, fr.Lives, fr.Shield)
		}

		// Track mirrored .CSB music bank & song parity across all Acts!
		if !fr.StopBGM {
			curBank := r.MainContext().MirroredCSB()
			switch {
			case curBank == csbS1 && fr.SongID == shared.SongS1Escape:
				sawMusicS1Escape = true
			case curBank == csbS1 && fr.SongID == shared.SongS1Armada:
				sawMusicS1Armada = true
			case curBank == csbS2 && fr.SongID == shared.SongS2Earth:
				sawMusicS2Earth = true
			case curBank == csbS2 && fr.SongID == shared.SongS2Reentry:
				sawMusicS2Reentry = true
			case curBank == csbS3 && fr.SongID == shared.SongS3Void:
				sawMusicS3Void = true
			case curBank == csbS3 && fr.SongID == shared.SongS3Boss:
				sawMusicS3Boss = true
			}
		}

		// Track live enemy & projectile sightings from FramePacket sprites.
		scNow := scanScene(fr)
		visibleEnemies := 0
		hasLargeAsteroid := false
		hasVisibleSat := false
		for _, e := range scNow.enemies {
			if e.cx > 40 && e.cx < 304 {
				visibleEnemies++
			}
			switch e.kind {
			case ekStationTurret:
				sawS1Turret = true
			case ekAsteroidLarge:
				sawAsteroidKind = true
				if e.cx > 110 && e.cx < 294 {
					hasLargeAsteroid = true
				}
			case ekAsteroidMed:
				sawAsteroidKind = true
			case ekLaserSat, ekPodSat:
				sawSatelliteKind = true
				if e.cx > 60 && e.cx < 296 {
					hasVisibleSat = true
				}
			}
		}
		hasAnyCharged := scNow.chgSprites[0]+scNow.chgSprites[1]+scNow.chgSprites[2]+scNow.chgSprites[3]+scNow.chgSprites[4] > 0

		// Verify dynamic 1M -> 2M Mode + live ASIC Planet Earth pixels!
		if fr.EarthActive && r.MainContext().Mode() == segacd.Mode2M && v.EarthBound() {
			img := r.MainContext().ASICImage()
			for i := 0; i < len(img); i++ {
				if img[i] != 0 {
					sawMode2MEarth = true
					break
				}
			}
		}

		switch fr.State {
		case shared.StateAct1:
			switch fr.ActPhase {
			case 0:
				sawS1Station = true
				if scNow.explosions >= 1 && fr.AlarmPulse >= 160 && visibleEnemies >= 1 && fr.PhaseTimer > 120 {
					captureOnce("01_stage1a", "01_dual_stage1a_fg_hud.png")
				}
			case 1:
				sawS1Armada = true
			default:
				sawS1Asteroids = true
				if hasLargeAsteroid && fr.ChargeTier >= 1 && fr.PhaseTimer > 160 {
					captureOnce("02_stage1c", "02_dual_stage1c_asteroids.png")
				} else if fr.PhaseTimer > 350 && fr.ChargeTier >= 1 {
					captureOnce("02_stage1c", "02_dual_stage1c_asteroids.png")
				}
			}

		case shared.StateTrans1To2:
			trans1To2Frames++
			if !r.Host().VDP.DisplayEnabled {
				t.Fatalf("DisplayEnabled=false during StateTrans1To2 at progress=%d (black-screen cut!)", fr.TransProgress)
			}
			if fr.StageBulk {
				t.Fatalf("StageBulk=true during StateTrans1To2 at progress=%d (forbidden bulk load!)", fr.TransProgress)
			}
			r.Host().VDP.RenderFrame()
			nb, dist := countFramePixels(r.Host().VDP.FrameRGBA[:])
			if nb < trans1To2MinNB {
				trans1To2MinNB = nb
			}
			if dist < trans1To2MinDist {
				trans1To2MinDist = dist
			}
			if nb < 10000 || dist < 1000 {
				t.Fatalf("blank frame during StateTrans1To2 progress=%d: nonBlack=%d distinct=%d", fr.TransProgress, nb, dist)
			}
			// At TransProgress == 130: inspect live 64x64 Planet Earth region for round blue-green globe pixels!
			if fr.TransProgress == 130 {
				blueGreenCenter := 0
				rgba := r.Host().VDP.FrameRGBA[:]
				ex0 := int(fr.EarthCol) * 8
				ey0 := int(fr.EarthRow) * 8
				for y := ey0 + 14; y < ey0+50; y++ {
					for x := ex0 + 14; x < ex0+50; x++ {
						si := (y*chibiten.ScreenWidth + x) * 4
						red, grn, blu := rgba[si], rgba[si+1], rgba[si+2]
						if (blu > red && blu >= 64) || (grn > red && grn >= 64) {
							blueGreenCenter++
						}
					}
				}
				if blueGreenCenter < 200 {
					t.Fatalf("ASIC Earth close-up lacks blue-green globe pixels: got %d in center box (%d,%d)",
						blueGreenCenter, ex0, ey0)
				}
				sawLiveEarthPixels = true
				captureOnce("03_trans1to2", "03_dual_trans1to2_asic_earth.png")
			}

		case shared.StateAct2:
			if r.MainContext().Mode() == segacd.Mode1M {
				sawReturn1MInAct2 = true
			}
			if fr.ActPhase == 0 {
				sawS2Satellites = true
				if hasVisibleSat && visibleEnemies >= 2 && fr.PhaseTimer > 180 {
					captureOnce("04_stage2a", "04_dual_stage2a_earth_orbit.png")
				}
			} else {
				sawS2Reentry = true
				if fr.ScrollFGX < 0 && fr.ScrollFGY > 0 && fr.ScrollDiagY > 0 {
					sawDiagonalScroll = true
				}
				if fr.ReentryHeat > maxReentryHeat {
					maxReentryHeat = fr.ReentryHeat
				}
				if fr.ReentryHeat >= 230 && visibleEnemies >= 1 && fr.PhaseTimer > 380 {
					captureOnce("05_stage2b", "05_dual_stage2b_diagonal_reentry.png")
				}
			}

		case shared.StateTrans2To3:
			trans2To3Frames++
			if !r.Host().VDP.DisplayEnabled {
				t.Fatalf("DisplayEnabled=false during StateTrans2To3 at progress=%d (black-screen cut!)", fr.TransProgress)
			}
			if fr.StageBulk {
				t.Fatalf("StageBulk=true during StateTrans2To3 at progress=%d (forbidden bulk load!)", fr.TransProgress)
			}
			r.Host().VDP.RenderFrame()
			nb, dist := countFramePixels(r.Host().VDP.FrameRGBA[:])
			if nb < trans2To3MinNB {
				trans2To3MinNB = nb
			}
			if dist < trans2To3MinDist {
				trans2To3MinDist = dist
			}
			if nb < 10000 || dist < 1000 {
				t.Fatalf("blank frame during StateTrans2To3 progress=%d: nonBlack=%d distinct=%d", fr.TransProgress, nb, dist)
			}

		case shared.StateAct3:
			if fr.ActPhase == 0 {
				sawS3Gravity = true
			} else {
				sawS3Horizon = true
			}
			if fr.GravityPulse >= 160 {
				sawGravityPull = true
			}
			if fr.LightningTimer > 0 && fr.LightningTimer <= 12 {
				sawLightningStrike = true
				if fr.GravityPulse >= 140 && visibleEnemies >= 1 {
					captureOnce("06_stage3", "06_dual_stage3_singularity.png")
				} else if fr.PhaseTimer > 200 {
					captureOnce("06_stage3", "06_dual_stage3_singularity.png")
				}
			}
			sawBHAnimMask |= 1 << (fr.BHAnimFrame & 3)

		case shared.StateBoss:
			sawBoss = true
			if fr.BossPhase > maxBossPhase {
				maxBossPhase = fr.BossPhase
			}
			if fr.BossHP == 0 {
				bossDyingFrames++
			} else if fr.BossActive && hasAnyCharged && scNow.hasBoss && scNow.bossX <= 248 {
				captureOnce("07_boss", "07_dual_boss_ult.png")
			}
		}
	}

	// Assert EVERY campaign milestone, asset pack, dynamic 1M->2M->1M ASIC Earth, music bank, and Boss climax!
	if !sawS1Station || !sawS1Turret || !sawS1Armada || !sawS1Asteroids || !sawAsteroidKind {
		t.Fatalf("Stage 1 milestones incomplete: station=%v turret=%v armada=%v belt=%v asteroid=%v",
			sawS1Station, sawS1Turret, sawS1Armada, sawS1Asteroids, sawAsteroidKind)
	}
	if !sawMode2MEarth || !sawLiveEarthPixels || !sawReturn1MInAct2 {
		t.Fatalf("Dynamic 1M->2M->1M ASIC Earth incomplete: mode2M=%v livePixels=%v return1M=%v",
			sawMode2MEarth, sawLiveEarthPixels, sawReturn1MInAct2)
	}
	if trans1To2Frames < transExpectedFrames-1 {
		t.Fatalf("Transition 1->2 frames = %d, want >= %d", trans1To2Frames, transExpectedFrames-1)
	}
	if (fr.StageReadyMask&shared.StageReadyAct2) == 0 || !sawS2Satellites || !sawSatelliteKind || !sawS2Reentry || !sawDiagonalScroll || maxReentryHeat < 200 {
		t.Fatalf("Stage 2 milestones incomplete: ready=0x%02X sats=%v satKind=%v reentry=%v diag=%v maxHeat=%d",
			fr.StageReadyMask, sawS2Satellites, sawSatelliteKind, sawS2Reentry, sawDiagonalScroll, maxReentryHeat)
	}
	if trans2To3Frames < transExpectedFrames-1 {
		t.Fatalf("Transition 2->3 frames = %d, want >= %d", trans2To3Frames, transExpectedFrames-1)
	}
	if (fr.StageReadyMask&shared.StageReadyAct3) == 0 || (fr.StageReadyMask&shared.StageReadyBoss) == 0 ||
		!sawS3Gravity || !sawS3Horizon || !sawGravityPull || !sawLightningStrike || sawBHAnimMask != 0x0F {
		t.Fatalf("Stage 3 milestones incomplete: ready=0x%02X s3a=%v s3b=%v grav=%v bolt=%v bhMask=0x%X",
			fr.StageReadyMask, sawS3Gravity, sawS3Horizon, sawGravityPull, sawLightningStrike, sawBHAnimMask)
	}
	if !sawBoss || maxBossPhase < 1 || bossDyingFrames < 80 {
		t.Fatalf("Boss milestones incomplete: sawBoss=%v maxPhase=%d dyingFrames=%d", sawBoss, maxBossPhase, bossDyingFrames)
	}
	if !sawMusicS1Escape || !sawMusicS1Armada || !sawMusicS2Earth || !sawMusicS2Reentry || !sawMusicS3Void || !sawMusicS3Boss {
		t.Fatalf("Multi-act mirrored .CSB music swaps incomplete: s1a=%v s1b=%v s2a=%v s2b=%v s3=%v boss=%v",
			sawMusicS1Escape, sawMusicS1Armada, sawMusicS2Earth, sawMusicS2Reentry, sawMusicS3Void, sawMusicS3Boss)
	}
	if !testedWeaponCycle || !testedBomb {
		t.Fatalf("6-button checks incomplete: cycle=%v bomb=%v", testedWeaponCycle, testedBomb)
	}
	if fr.State != shared.StateEnding {
		t.Fatalf("campaign did not reach StateEnding: state=%d", fr.State)
	}

	// Verify Earth Dawn Ending music, combat-button guard, Start -> Title, and _BURAM round-trip!
	for i := 0; i < 4; i++ {
		fr = stepFrame(t, r, 0)
	}
	if r.MainContext().MirroredCSB() != csbS3 || fr.SongID != shared.SongS3Ending {
		t.Fatalf("Ending music mismatch: song=%d bankOK=%v", fr.SongID, r.MainContext().MirroredCSB() == csbS3)
	}
	for f := 0; f < 65; f++ {
		fr = stepFrame(t, r, segacd.BtnB|segacd.BtnC|segacd.BtnY)
		if fr.State != shared.StateEnding {
			t.Fatalf("Ending skipped prematurely on combat buttons at frame %d: state=%d", f, fr.State)
		}
	}
	if !fr.SRAMSaved {
		t.Fatal("expected high score persisted to Sega CD _BURAM")
	}
	finalScore := fr.Score
	stepFrame(t, r, segacd.BtnStart)
	fr = stepFrame(t, r, 0)
	if fr.State != shared.StateTitle {
		t.Fatalf("state after Ending Start = %d, want StateTitle", fr.State)
	}

	if captureDir != "" {
		wantKeys := []string{"01_stage1a", "02_stage1c", "03_trans1to2", "04_stage2a", "05_stage2b", "06_stage3", "07_boss"}
		for _, k := range wantKeys {
			if !captured[k] {
				t.Errorf("screenshot key %q was NOT captured during campaign", k)
			}
		}
	}

	// Verify _BURAM high score persists into a fresh Dual-CPU runner instance!
	savedSRAM := r.Host().SRAMBytes()
	s2 := sim.New()
	v2 := view.New()
	r2, err := segacd.NewHeadlessRunner[shared.FramePacket](s2, v2, shared.DualConfig())
	if err != nil {
		t.Fatalf("NewHeadlessRunner reload: %v", err)
	}
	r2.Host().LoadSRAMBytes(savedSRAM)
	var fr2 shared.FramePacket
	for i := 0; i < 3; i++ {
		fr2 = stepFrame(t, r2, 0)
	}
	foundScore := false
	for i := 0; i < shared.MaxHighScores; i++ {
		if fr2.HighScores[i].Score == finalScore {
			foundScore = true
			break
		}
	}
	if !foundScore {
		t.Fatalf("_BURAM round-trip missing saved score %d in %+v", finalScore, fr2.HighScores)
	}

	t.Logf("Dual-CPU Full Campaign PASS: score=%d trans1->2(f=%d minNB=%d minDist=%d) trans2->3(f=%d minNB=%d minDist=%d) bossDying=%d spills=%d",
		finalScore, trans1To2Frames, trans1To2MinNB, trans1To2MinDist,
		trans2To3Frames, trans2To3MinNB, trans2To3MinDist,
		bossDyingFrames, r.MainContext().Screen.VBlankSpillCount())
}

// --- 9. Dual-CPU 1M/1M Sega CD ISO + CUE Build Verification ---

func TestAetherVanguardBuildDualCPUSegaCDISOAndCUE(t *testing.T) {
	m, err := compiler.LoadManifest(".")
	if err != nil {
		t.Fatalf("LoadManifest(.): %v", err)
	}
	if m == nil {
		t.Fatal("expected chibiten.toml manifest to load")
	}
	if m.SegaCD.Mode != compiler.SegaCDModeDualCPU {
		t.Fatalf("chibiten.toml segacd.mode = %q, want %q", m.SegaCD.Mode, compiler.SegaCDModeDualCPU)
	}
	if m.SegaCD.WordRAM != compiler.SegaCDWordRAM1M {
		t.Fatalf("chibiten.toml segacd.word_ram = %q, want %q", m.SegaCD.WordRAM, compiler.SegaCDWordRAM1M)
	}
	if m.SegaCD.MainPackage != "./view/cmd" || m.SegaCD.SubPackage != "./sim/cmd" {
		t.Fatalf("chibiten.toml packages = (%q, %q), want (./view/cmd, ./sim/cmd)", m.SegaCD.MainPackage, m.SegaCD.SubPackage)
	}
	if len(m.SegaCD.AudioTracks) != 0 {
		t.Fatalf("chibiten.toml audio_tracks = %v, want empty (zero CD-DA)", m.SegaCD.AudioTracks)
	}

	outISO := filepath.Join(t.TempDir(), "aethervanguard.iso")
	res, err := compiler.BuildToFile(compiler.BuildConfig{
		Target:            compiler.TargetSegaCD,
		SegaCDMode:        m.SegaCD.Mode,
		SegaCDWordRAM:     m.SegaCD.WordRAM,
		SegaCDMainPackage: m.SegaCD.MainPackage,
		SegaCDSubPackage:  m.SegaCD.SubPackage,
		SegaCDDataDir:     m.SegaCD.DataDir,
		Region:            m.Region,
	}, outISO, ".")
	if err != nil {
		t.Fatalf("compiler.BuildToFile(TargetSegaCD Dual-CPU) failed: %v", err)
	}

	if res.Target != compiler.TargetSegaCD || res.SegaCDMode != compiler.SegaCDModeDualCPU || res.SegaCDWordRAM != compiler.SegaCDWordRAM1M {
		t.Fatalf("unexpected BuildResult: target=%q mode=%q wordRAM=%q", res.Target, res.SegaCDMode, res.SegaCDWordRAM)
	}
	if res.MainWRAMProfile == nil || res.SubPRGRAMProfile == nil {
		t.Fatal("BuildResult missing MainWRAMProfile or SubPRGRAMProfile")
	}
	mp := res.MainWRAMProfile
	sp := res.SubPRGRAMProfile
	if mp.TotalBytes == 0 || mp.TotalBytes > mainWRAMBudgetBytes || mp.HeadroomBytes <= 0 {
		t.Fatalf("MAIN.BIN WRAM budget violation: total=%d/%d B headroom=%d B", mp.TotalBytes, mainWRAMBudgetBytes, mp.HeadroomBytes)
	}
	if sp.TotalBytes == 0 || sp.TotalBytes > subPRGRAMBudgetBytes || sp.HeadroomBytes <= 0 {
		t.Fatalf("SUB.BIN PRG-RAM budget violation: total=%d/%d B headroom=%d B", sp.TotalBytes, subPRGRAMBudgetBytes, sp.HeadroomBytes)
	}
	if res.FrameStateBytes == 0 || res.FrameStateBytes > maxFramePacketBytes {
		t.Fatalf("FrameStateBytes = %d B, want 1..%d B", res.FrameStateBytes, maxFramePacketBytes)
	}

	// Verify Sega CD System Area header + Dual-CPU Boot SP in the ISO image.
	if len(res.ROM) < 0x8000 || string(res.ROM[0x00:0x10]) != rom.SegaCDHeaderMagic {
		t.Fatalf("ISO missing %q header magic", rom.SegaCDHeaderMagic)
	}
	spOff := binary.BigEndian.Uint32(res.ROM[0x40:0x44])
	spSize := binary.BigEndian.Uint32(res.ROM[0x44:0x48])
	wantSP, err := rom.BuildDualCPUSegaCDSP()
	if err != nil {
		t.Fatalf("BuildDualCPUSegaCDSP: %v", err)
	}
	if spSize < uint32(len(wantSP)) || int(spOff)+len(wantSP) > len(res.ROM) {
		t.Fatalf("invalid Boot SP header range: off=0x%X size=%d want>=%d", spOff, spSize, len(wantSP))
	}
	if !bytes.Equal(res.ROM[spOff:int(spOff)+len(wantSP)], wantSP) {
		t.Fatalf("ISO System Area at 0x%X does not match BuildDualCPUSegaCDSP()", spOff)
	}

	// Verify every required ISO-9660 file is present and within hardware budgets.
	parsed, err := rom.ParseISO9660(res.ROM)
	if err != nil {
		t.Fatalf("rom.ParseISO9660 failed: %v", err)
	}
	requiredFiles := []string{
		"MAIN.BIN", "SUB.BIN",
		"BOOT.PAK", "ACT2.PAK", "ACT3.PAK", "BOSS.PAK", "EARTH_SC.PAK",
		"SFX_PCM.BIN",
		"MUS_MENU.CSB", "MUS_S1.CSB", "MUS_S2.CSB", "MUS_S3.CSB",
	}
	for _, name := range requiredFiles {
		data, rerr := parsed.ReadFile(name)
		if rerr != nil || len(data) == 0 {
			t.Fatalf("ISO missing or empty %s: err=%v len=%d", name, rerr, len(data))
		}
		switch {
		case name == "MAIN.BIN":
			if len(data) != res.MainBinSize {
				t.Fatalf("MAIN.BIN len = %d, want %d", len(data), res.MainBinSize)
			}
		case name == "SUB.BIN":
			if len(data) != res.SubBinSize {
				t.Fatalf("SUB.BIN len = %d, want %d", len(data), res.SubBinSize)
			}
		case strings.HasSuffix(name, ".CSB"):
			if len(data) < 4 || string(data[:4]) != "CSB1" {
				t.Fatalf("%s missing CSB1 header magic", name)
			}
			if uint32(len(data)) > shared.MirroredCSBBytes {
				t.Fatalf("%s size = %d B exceeds shared.MirroredCSBBytes (%d B)", name, len(data), shared.MirroredCSBBytes)
			}
		case name == "SFX_PCM.BIN":
			if len(data) > pcm.MaxBankBytes {
				t.Fatalf("%s size = %d B exceeds pcm.MaxBankBytes (%d B)", name, len(data), pcm.MaxBankBytes)
			}
		}
	}

	// Verify CUE sheet sits alongside ISO with Track 01 data only (zero CD-DA).
	cueBytes, err := os.ReadFile(res.CUEPath)
	if err != nil {
		t.Fatalf("read CUE %q: %v", res.CUEPath, err)
	}
	cue := string(cueBytes)
	for _, want := range []string{
		`FILE "aethervanguard.iso" BINARY`,
		"TRACK 01 MODE1/2048",
	} {
		if !strings.Contains(cue, want) {
			t.Fatalf("CUE missing %q:\n%s", want, cue)
		}
	}
	if strings.Contains(cue, "AUDIO") {
		t.Fatalf("CUE unexpectedly contains CD-DA AUDIO track:\n%s", cue)
	}

	t.Logf("Dual-CPU 1M/1M ISO PASS: MAIN.BIN=%d B (WRAM %d/%d B, free %d B) | SUB.BIN=%d B (PRG-RAM %d/%d B, cache %d B) | BootSP=%d B | FramePacket=%d B | ISO=%d B",
		res.MainBinSize, mp.TotalBytes, mainWRAMBudgetBytes, mp.HeadroomBytes,
		res.SubBinSize, sp.TotalBytes, subPRGRAMBudgetBytes, sp.CacheBytes,
		len(wantSP), res.FrameStateBytes, len(res.ROM))
}
