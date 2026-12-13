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

package view

import (
	"testing"

	"github.com/danicat/chibiten/examples/aethervanguard/shared"
	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/segacd"
)

type stubSub struct {
	nextFrame shared.FramePacket
	stageData string
	asicData  []byte
}

func (s *stubSub) Init(ctx *segacd.SubContext) error {
	return ctx.WriteMirroredCSBString(shared.BootSFXBank)
}

func (s *stubSub) Update(ctx *segacd.SubContext, _ segacd.InputSnapshot, out *shared.FramePacket) error {
	*out = s.nextFrame
	if len(s.stageData) > 0 {
		if err := ctx.WriteTileStageString(0, s.stageData); err != nil {
			return err
		}
		s.stageData = ""
	}
	if len(s.asicData) > 0 {
		ctx.WriteASICImage(s.asicData)
	}
	return nil
}

func TestViewPerWidgetHUDDirtyAndPaletteCache(t *testing.T) {
	sub := &stubSub{
		stageData: string(make([]byte, int(shared.BootTilesTotal)*32)),
		nextFrame: shared.FramePacket{
			Frame:          1,
			State:          shared.StateAct1,
			ActPhase:       0,
			StageRev:       1,
			StageKind:      shared.StageKindBoot,
			StageVRAMTile:  1,
			StageTileCount: shared.BootTilesTotal,
			StageBulk:      true,
			StageReadyMask: shared.StageReadyBoot,
			PalRev:         1,
			Pal0:           shared.PalStation,
			Lives:          3,
			Shield:         3,
			SpeedLevel:     2,
			Weapon:         shared.WeaponPulse,
			WeaponMask:     1 << shared.WeaponPulse,
			WeaponLevels:   [5]uint8{1, 0, 0, 0, 0},
			Score:          0,
			SpriteCount:    2,
			Sprites: [shared.MaxSprites]shared.SpriteDesc{
				{X: 48, Y: 100, SizeBits: shared.PackSpriteSize(4, 4), Attr: shared.PackSpriteAttr(shared.TileHeroMid, 1, false, false, false)},
				{X: 80, Y: 100, SizeBits: shared.PackSpriteSize(2, 4), Attr: shared.PackSpriteAttr(shared.TileHeroMid+16, 1, false, false, false)},
			},
		},
	}
	v := New()
	cfg := shared.DualConfig()
	cfg.Lockstep = true
	runner, err := segacd.NewHeadlessRunner(sub, v, cfg)
	if err != nil {
		t.Fatalf("NewHeadlessRunner: %v", err)
	}

	// Frame 1: boot bulk tile upload + initial HUD + initial palette.
	if err := runner.Step(0, 0); err != nil {
		t.Fatalf("Step 1: %v", err)
	}
	if v.PalLoadsLastFrame() != 1 {
		t.Fatalf("Frame 1 PalLoadsLastFrame = %d, want 1", v.PalLoadsLastFrame())
	}
	if got := runner.MainContext().Screen.VBlankSpillCount(); got != 0 {
		t.Fatalf("Frame 1 VBlankSpillCount = %d, want 0", got)
	}

	// Frame 2: full Plane A/B DMA rebuild via StageKindPlaneRebuild.
	sub.stageData = string(make([]byte, shared.PlaneRebuildTotalBytes))
	sub.nextFrame.Frame = 2
	sub.nextFrame.StageRev = 2
	sub.nextFrame.StageKind = shared.StageKindPlaneRebuild
	sub.nextFrame.StageVRAMTile = 0
	sub.nextFrame.StageTileCount = 0
	sub.nextFrame.StageBulk = true
	if err := runner.Step(0, 0); err != nil {
		t.Fatalf("Step 2: %v", err)
	}
	if v.PalLoadsLastFrame() != 0 {
		t.Fatalf("Frame 2 PalLoadsLastFrame = %d, want 0", v.PalLoadsLastFrame())
	}

	// Frame 3: completely quiet gameplay frame -> 0 HUD writes, 0 palette loads!
	sub.nextFrame.Frame = 3
	sub.nextFrame.StageBulk = false
	if err := runner.Step(0, 0); err != nil {
		t.Fatalf("Step 3: %v", err)
	}
	if v.HUDWritesLastFrame() != 0 {
		t.Fatalf("Quiet frame HUDWritesLastFrame = %d, want 0", v.HUDWritesLastFrame())
	}
	if v.PalLoadsLastFrame() != 0 {
		t.Fatalf("Quiet frame PalLoadsLastFrame = %d, want 0", v.PalLoadsLastFrame())
	}

	// Frame 4: score-only tick -> strictly 6 tiles written (vs 96 baseline = 16x reduction!).
	sub.nextFrame.Frame = 4
	sub.nextFrame.Score = 150
	if err := runner.Step(0, 0); err != nil {
		t.Fatalf("Step 4: %v", err)
	}
	if v.HUDWritesLastFrame() != 6 {
		t.Fatalf("Score-tick HUDWritesLastFrame = %d, want 6", v.HUDWritesLastFrame())
	}
	if v.PalLoadsLastFrame() != 0 {
		t.Fatalf("Score-tick PalLoadsLastFrame = %d, want 0", v.PalLoadsLastFrame())
	}

	// Frame 5: palette rev bump -> exactly 1 palette update, 0 HUD writes.
	sub.nextFrame.Frame = 5
	sub.nextFrame.PalRev = 2
	sub.nextFrame.Pal0 = shared.PalSpace
	if err := runner.Step(0, 0); err != nil {
		t.Fatalf("Step 5: %v", err)
	}
	if v.HUDWritesLastFrame() != 0 {
		t.Fatalf("Pal-only frame HUDWritesLastFrame = %d, want 0", v.HUDWritesLastFrame())
	}
	if v.PalLoadsLastFrame() != 1 {
		t.Fatalf("Pal-only frame PalLoadsLastFrame = %d, want 1", v.PalLoadsLastFrame())
	}

	// Frame 6: live PlaneRows + Parallax + Boss HP bar + Boss core pulse + Black Hole atomic 8x8.
	sub.nextFrame.Frame = 6
	sub.nextFrame.State = shared.StateBoss
	sub.nextFrame.BossActive = true
	sub.nextFrame.BossHP = 120
	sub.nextFrame.BossMaxHP = 240
	sub.nextFrame.BossPhase = 2
	sub.nextFrame.BHAnimFrame = 1
	sub.nextFrame.BHDrawRev = 1
	sub.nextFrame.ParallaxCount = 3
	sub.nextFrame.Parallax[0] = shared.ParallaxBandDesc{StartRow: 0, EndRow: 7, Scroll: -8}
	sub.nextFrame.Parallax[1] = shared.ParallaxBandDesc{StartRow: 7, EndRow: 19, Scroll: 2}
	sub.nextFrame.Parallax[2] = shared.ParallaxBandDesc{StartRow: 19, EndRow: 28, Scroll: -16}
	sub.nextFrame.PlaneRowCount = 1
	sub.nextFrame.PlaneRows[0] = shared.PlaneRowCmd{Plane: shared.PlaneIDPlaneB, Row: 2, Col: 0, Count: 64}
	if err := runner.Step(0, 0); err != nil {
		t.Fatalf("Step 6: %v", err)
	}
	if got := runner.MainContext().Screen.VBlankSpillCount(); got != 0 {
		t.Fatalf("Boss/BH VBlankSpillCount = %d, want 0", got)
	}

	// Frame 7: 1-HP chip that does NOT change Boss HP bar pips -> 0 HUD writes!
	sub.nextFrame.Frame = 7
	sub.nextFrame.PlaneRowCount = 0
	sub.nextFrame.BossHP = 119
	if err := runner.Step(0, 0); err != nil {
		t.Fatalf("Step 7: %v", err)
	}
	if v.HUDWritesLastFrame() != 0 {
		t.Fatalf("Sub-pip Boss HP chip HUDWritesLastFrame = %d, want 0", v.HUDWritesLastFrame())
	}

	// Frame 8: Drone offline 15s countdown + Bomb disabled flash + Weapon switch.
	sub.nextFrame.Frame = 8
	sub.nextFrame.State = shared.StateAct1
	sub.nextFrame.BossActive = false
	sub.nextFrame.DroneState = shared.DroneOffline
	sub.nextFrame.DroneRecharge = 900
	sub.nextFrame.BombDisabledFlash = 4
	sub.nextFrame.WeaponMask = (1 << shared.WeaponPulse) | (1 << shared.WeaponSpread)
	sub.nextFrame.WeaponLevels = [5]uint8{1, 2, 0, 0, 0}
	sub.nextFrame.Weapon = shared.WeaponSpread
	sub.nextFrame.ChargeTimer = 40
	sub.nextFrame.ChargeTier = 1
	if err := runner.Step(0, 0); err != nil {
		t.Fatalf("Step 8: %v", err)
	}
	if v.HUDWritesLastFrame() == 0 {
		t.Fatal("expected non-zero HUD writes on weapon/drone/charge/alert change")
	}
	if got := runner.MainContext().Screen.VBlankSpillCount(); got != 0 {
		t.Fatalf("VBlankSpillCount = %d, want 0", got)
	}
}

func TestViewASICEarthDMAAndBind(t *testing.T) {
	sub := &stubSub{
		asicData: make([]byte, 64*32),
		nextFrame: shared.FramePacket{
			Frame:         1,
			State:         shared.StateTrans1To2,
			EarthActive:   true,
			EarthCol:      shared.EarthVPCol,
			EarthRow:      shared.EarthVPRow,
			EarthFrameRev: 1,
		},
	}
	sub.asicData[0] = 0x5A
	v := New()
	cfg := shared.DualConfig()
	cfg.Mode = segacd.Mode2M
	cfg.Lockstep = true
	runner, err := segacd.NewHeadlessRunner(sub, v, cfg)
	if err != nil {
		t.Fatalf("NewHeadlessRunner(Mode2M): %v", err)
	}
	if err := runner.Step(0, 0); err != nil {
		t.Fatalf("Step ASIC Earth (frame 1): %v", err)
	}
	// Frame 1 initializes the full Window HUD (10 MapHLine ops), so stepEarthASIC
	// defers the 8-op Plane B bind to frame 2 to stay within the 16-op mapOpQueue cap.
	sub.nextFrame.Frame = 2
	if err := runner.Step(0, 0); err != nil {
		t.Fatalf("Step ASIC Earth (frame 2): %v", err)
	}
	if !v.EarthBound() {
		t.Fatal("expected View.EarthBound() == true after Mode2M ASIC Earth frame")
	}
	if got := runner.MainContext().Screen.VBlankSpillCount(); got != 0 {
		t.Fatalf("ASIC Earth VBlankSpillCount = %d, want 0", got)
	}
	sub.nextFrame.Frame = 3
	sub.nextFrame.EarthActive = false
	if err := runner.Step(0, 0); err != nil {
		t.Fatalf("Step ASIC Earth off: %v", err)
	}
	if v.EarthBound() {
		t.Fatal("expected View.EarthBound() == false after EarthActive clears")
	}
}

func TestViewMain68KWRAMFootprint(t *testing.T) {
	res, err := compiler.Build(compiler.BuildConfig{
		Target:       compiler.TargetSegaCD,
		SegaCDLayout: compiler.SegaCDLayoutWRAM,
		BuildFlags:   []string{"-tags=chibiten_md,chibiten_scd,chibiten_console,chibiten_target_scd,chibiten_cpu_m68k,chibiten_cpu_main68k,chibiten_scd_dual_main"},
	}, "./cmd")
	if err != nil {
		t.Fatalf("compiler.Build(./cmd) failed: %v", err)
	}
	mp := res.MainWRAMProfile
	if mp == nil {
		t.Fatal("missing MainWRAMProfile")
	}
	t.Logf("Main-68K WRAM: .text=%d .rodata=%d .data=%d .bss=%d stack=%d total=%d/%d B (headroom=%d B, MAIN.BIN=%d B)",
		mp.CodeBytes, mp.RodataBytes, mp.DataBytes, mp.BSSBytes, mp.StackBytes, mp.TotalBytes, mp.BudgetBytes, mp.HeadroomBytes, res.MainBinSize)
	const maxTargetWRAM = 54 * 1024 // <= 54 KB goal (leaving > 10 KB headroom out of 64,384 B)
	if mp.TotalBytes > maxTargetWRAM {
		t.Fatalf("Main-68K WRAM total %d B exceeds %d B budget (headroom=%d B)", mp.TotalBytes, maxTargetWRAM, mp.HeadroomBytes)
	}
}
