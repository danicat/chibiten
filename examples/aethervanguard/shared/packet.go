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

// Package shared defines the flat cross-CPU FramePacket, palette tables,
// VRAM tile layout, audio identifiers, and Dual-CPU Sega CD MemoryPlan shared
// between Aether Vanguard's 12.5 MHz Sub-68K simulation (./sim) and 7.67 MHz
// Main-68K WRAM presentation engine (./view).
package shared

// GameState tracks the active scene of Aether Vanguard's 3-Stage Campaign.
const (
	StateIntro     uint8 = 0
	StateTitle     uint8 = 1
	StateAct1      uint8 = 2 // Stage 1: Station Escape -> Armada Pursuit -> Asteroid Belt
	StateTrans1To2 uint8 = 3 // 180-frame smooth transition: Belt Exit -> Approaching Earth
	StateAct2      uint8 = 4 // Stage 2: Earth Orbital Satellites -> Atmospheric Re-Entry
	StateTrans2To3 uint8 = 5 // 180-frame smooth transition: Earth Sky -> Singularity Violet
	StateAct3      uint8 = 6 // Stage 3: Singularity Horizon (Gravity Well + Lightning)
	StateBoss      uint8 = 7 // Multi-Phase Dreadnought Boss + Chain-Explosion Climax
	StateEnding    uint8 = 8 // Earth Dawn Ending
	StateGameOver  uint8 = 9 // Game Over
)

// WeaponKind identifies the active default or TOZ-siphoned weapon system.
const (
	WeaponPulse    uint8 = 0
	WeaponSpread   uint8 = 1
	WeaponHoming   uint8 = 2
	WeaponOrbital  uint8 = 3
	WeaponMegaBeam uint8 = 4
)

// DroneState models the Gaiares-inspired TOZ Siphon Drone lifecycle.
const (
	DroneDocked      uint8 = 0
	DroneLaunching   uint8 = 1
	DroneLatched     uint8 = 2
	DroneLatchedBoss uint8 = 3
	DroneReturning   uint8 = 4
	DroneOffline     uint8 = 5 // Recharging after Drone Sacrifice Bomb (900 frames / 15s)
)

// PlaneSwapKind identifies incremental Plane B row-sweep targets (zero BeginBulkLoad mid-run).
const (
	PlaneSwapNone        uint8 = 0
	PlaneSwapSpace       uint8 = 1 // Stage 1A Station -> Stage 1B/1C Deep Space
	PlaneSwapEarth       uint8 = 2 // Trans 1->2: Deep Space -> Stage 2 Earth Orbital/Re-Entry
	PlaneSwapSingularity uint8 = 3 // Trans 2->3: Earth Sky -> Stage 3 Void + Black Hole
)

// Plane IDs for PlaneRowCmd.Plane.
const (
	PlaneIDPlaneA uint8 = 0
	PlaneIDPlaneB uint8 = 1
)

// StageKind identifies the tile-stage payload written to SubContext.WriteTileStageString.
const (
	StageKindNone         uint8 = 0
	StageKindBoot         uint8 = 1 // BOOT.PAK contiguous 768 tiles -> VRAM 1..768 (StageBulk=true, 24,576 B)
	StageKindAct2         uint8 = 2 // ACT2.PAK live chunks (<= 64 tiles/VBlank)
	StageKindAct3         uint8 = 3 // ACT3.PAK live chunks (<= 64 tiles/VBlank)
	StageKindBoss         uint8 = 4 // BOSS.PAK live chunks (<= 64 tiles/VBlank)
	StageKindPlaneRebuild uint8 = 5 // Full Plane B (4,096 B BE) + Plane A (4,096 B BE) = 8,192 B (StageBulk=true)
)

// PlaneRebuild payload layout inside ctx.TileStage() when StageKind == StageKindPlaneRebuild.
const (
	PlaneRebuildPlaneBBytes = 64 * 32 * 2 // 4,096 B big-endian Plane B nametable
	PlaneRebuildPlaneABytes = 64 * 32 * 2 // 4,096 B big-endian Plane A nametable
	PlaneRebuildTotalBytes  = PlaneRebuildPlaneBBytes + PlaneRebuildPlaneABytes
)

// StageReadyMask bit flags indicating which streamed tile packs have finished staging.
const (
	StageReadyBoot uint8 = 1 << 0
	StageReadyAct2 uint8 = 1 << 1
	StageReadyAct3 uint8 = 1 << 2
	StageReadyBoss uint8 = 1 << 3
)

// RadioID indexes Aether Vanguard's radio & pause callout strings without crossing CPUs with Go strings.
// Sub-68K also emits radio/pause text directly into FramePacket.Sprites so Main-68K holds zero radio strings.
const (
	RadioNone          uint8 = 0
	RadioStage1        uint8 = 1
	RadioArmada        uint8 = 2
	RadioAsteroidBelt  uint8 = 3
	RadioEarthOrbit    uint8 = 4
	RadioStage2        uint8 = 5
	RadioReentry       uint8 = 6
	RadioGravity       uint8 = 7
	RadioStage3        uint8 = 8
	RadioEventHorizon  uint8 = 9
	RadioBossWarn      uint8 = 10
	RadioBossOverdrive uint8 = 11
	RadioBossMeltdown  uint8 = 12
	RadioBossDestroyed uint8 = 13
	RadioPaused        uint8 = 14
)

// PalMode selects Palette 0 rendering and crossfade behavior.
const (
	PalModeSpace                uint8 = 0 // Solid PalSpace
	PalModeStation              uint8 = 1 // PalStation + emergency red alarm strobe (PalAlpha = AlarmPulse)
	PalModeStationToSpace       uint8 = 2 // Crossfade PalStation -> PalSpace by PalAlpha
	PalModeSpaceBelt            uint8 = 3 // Solid PalSpaceBelt
	PalModeBeltToEarth          uint8 = 4 // Crossfade PalSpaceBelt -> PalEarthOrbit by PalAlpha
	PalModeSpaceToEarth         uint8 = 5 // Crossfade PalSpace -> PalEarthOrbit by PalAlpha
	PalModeEarthToReentry       uint8 = 6 // Crossfade PalEarthOrbit -> PalReentry by PalAlpha
	PalModeReentryToSingularity uint8 = 7 // 2-stage lerp: Lerp(PalEarthOrbit, PalReentry, ReentryHeat) -> PalSingularity by PalAlpha
	PalModeSingularity          uint8 = 8 // PalSingularity + gravity-well ring wave (PalAlpha = GravityPulse)
	PalModeDawn                 uint8 = 9 // Solid PalDawn
)

// PalFlash selects optional CRAM backdrop index-0 flash overlays for Palette 0.
const (
	PalFlashNone            uint8 = 0
	PalFlashWarmPlasma      uint8 = 1 // (4, 2, 1)
	PalFlashHeroHitCrimson  uint8 = 2 // (4, 1, 1)
	PalFlashSingularityBlue uint8 = 3 // (2, 1, 5)
	PalFlashVioletTelegraph uint8 = 4 // (1, 0, 3)
)

const (
	MaxSprites       = 80
	MaxHighScores    = 5
	MaxSFXCues       = 4
	MaxPlaneRowCmds  = 2
	MaxParallaxBands = 8
)

// HighScoreEntry holds one arcade Top-5 leaderboard row (exact 8 bytes on 68000 and host).
type HighScoreEntry struct {
	Name  [3]byte
	Pad   uint8
	Score uint32
}

// SpriteDesc is a pre-packed Mega Drive hardware SAT descriptor (exact 8 bytes, LSL #3 stride).
// Main-68K feeds it directly into Screen.AddSpriteRaw(s.X, s.Y, s.SizeBits, s.Attr) with zero bit-packing.
type SpriteDesc struct {
	X        int16
	Y        int16
	Attr     uint16 // Packed VDP attr: (tile & 0x07FF) | (hFlip<<11) | (vFlip<<12) | (pal<<13) | (prio<<15)
	SizeBits uint8  // Packed VDP size: ((wTiles-1) << 2) | (hTiles-1) (0..15)
	Flags    uint8  // Reserved/auxiliary flags (0)
}

// PlaneRowCmd carries one live MapHLine row update (exact 132 bytes, even-aligned on 68000).
type PlaneRowCmd struct {
	Plane uint8 // PlaneIDPlaneA (0) or PlaneIDPlaneB (1)
	Row   uint8 // 0..31
	Col   uint8 // Starting column (0..63)
	Count uint8 // Number of cells to write (1..64)
	Cells [64]uint16
}

// ParallaxBandDesc carries one coherent Plane B horizontal parallax band (exact 4 bytes on 68000).
type ParallaxBandDesc struct {
	StartRow uint8
	EndRow   uint8
	Scroll   int16
}

// PackSpriteSize encodes 1..4 tile sprite dimensions into Mega Drive VDP SizeBits (0..15).
func PackSpriteSize(wTiles, hTiles uint8) uint8 {
	return ((wTiles - 1) << 2) | (hTiles - 1)
}

// PackSpriteAttr encodes tile index, palette (0..3), flip bits, and priority into a VDP Attr word.
func PackSpriteAttr(tile uint16, pal uint8, hFlip, vFlip, prio bool) uint16 {
	attr := (tile & 0x07FF) | (uint16(pal&3) << 13)
	if hFlip {
		attr |= 1 << 11
	}
	if vFlip {
		attr |= 1 << 12
	}
	if prio {
		attr |= 1 << 15
	}
	return attr
}

// PackTileCell encodes tile index, palette (0..3), flip bits, and priority into a raw VDP nametable word.
func PackTileCell(tile uint16, pal uint8, hFlip, vFlip, prio bool) uint16 {
	if tile == 0 {
		return 0
	}
	return PackSpriteAttr(tile, pal, hFlip, vFlip, prio)
}

// FramePacket is the 100% flat cross-CPU presentation snapshot written by Sub-68K
// directly into the active Word RAM bank ($0C0000 in 1M, $080000 in 2M) and read
// directly by Main-68K ($200000+) with zero WRAM copy.
//
// Exact 68000 layout: ~1,144 bytes (strictly <= 4,096 B, zero pointers/slices/strings/maps).
type FramePacket struct {
	// 32-bit counters & score (8 B).
	// Frame == 0 indicates an uninitialized priming bank in pipelined 1M/1M mode; Main-68K skips cleanly.
	Frame uint32
	Score uint32

	// 16-bit scene, HUD, scroll, palette, streaming, ASIC, and audio state (56 B).
	PlaneRebuildRev uint16 // Bumped ONLY on full-screen menu/cutscene/Stage1-start/Ending/GameOver rebuilds
	PhaseTimer      uint16
	TransProgress   uint16
	LightningX      int16
	PlaneSwapRev    uint16 // Bumped whenever a new incremental Plane B row-sweep begins
	BHDrawRev       uint16 // Bumped when 8x8 Black Hole frame advances once Singularity BG is swept past row 17
	Combo           uint16
	DroneRecharge   uint16 // 900..0 while Drone regenerates after Drone Sacrifice Bomb (15s)
	DroneBlocks     uint16 // Total projectiles deflected by TOZ Drone
	BossHP          int16
	BossMaxHP       int16
	ScrollFar       int16
	ScrollMid       int16
	ScrollNear      int16
	ScrollFGX       int16
	ScrollFGY       int16
	ScrollDiagY     int16
	PlaneAX         int16  // Precomputed SetDualScroll Plane A HScroll (with shake applied)
	PlaneAY         int16  // Precomputed SetDualScroll Plane A VScroll (with shake applied)
	PlaneBY         int16  // Precomputed SetDualScroll Plane B VScroll (with shake applied)
	PalRev          uint16 // Bumped ONLY when Pal0 quantized RGB333 bytes actually change
	StageRev        uint16 // Bumped whenever a fresh tile-stage or plane-rebuild payload is placed in ctx.TileStage()
	StageVRAMTile   uint16 // Destination VRAM tile index for tile chunks (0 for StageKindPlaneRebuild)
	StageTileCount  uint16 // Number of 32-byte tiles for tile chunks (0 for StageKindPlaneRebuild)
	EarthFrameRev   uint16 // Bumped whenever Sub-68K renders a fresh 64x64 Earth frame to 2M Word RAM
	CSBBankRev      uint16 // Bumped whenever Sub-68K mirrors a new .CSB music bank via WriteMirroredCSBString
	SongRev         uint16 // Bumped whenever Sub-68K requests csb.PlayBGM(SongID)
	StopBGMRev      uint16 // Bumped whenever Sub-68K requests csb.StopBGM()

	// 8-bit & boolean scene, HUD, palette, streaming, ASIC, and audio fields (44 B).
	State             uint8
	ActPhase          uint8
	Paused            bool
	CutBeat           uint8
	RadioID           uint8
	AlarmPulse        uint8
	ReentryHeat       uint8
	GravityPulse      uint8
	FlashTimer        uint8
	ShakeTimer        uint8
	BHAnimFrame       uint8
	LightningTimer    uint8
	PlaneSwapKind     uint8
	PlaneSwapRow      uint8
	Shield            uint8
	Lives             uint8
	SpeedLevel        uint8
	Weapon            uint8
	WeaponMask        uint8
	ChargeTimer       uint8
	ChargeTier        uint8
	BombKind          uint8
	BombDisabledFlash uint8
	DroneState        uint8
	DroneBlockFlash   uint8
	BossActive        bool
	BossPhase         uint8
	PalMode           uint8
	PalAlpha          uint8
	PalFlash          uint8
	StageKind         uint8
	StageBulk         bool  // true = BeginBulkLoad/LoadTilesBulk (boot) or LoadPlaneDMA (plane rebuild)
	StageLastChunk    bool  // true on final chunk of a pack
	StageReadyMask    uint8 // Bitmask of StageReadyBoot..StageReadyBoss
	EarthActive       bool
	EarthRow          uint8
	EarthCol          uint8
	SongID            uint8
	StopBGM           bool
	SFXCount          uint8 // 0..4 atomic CSB SFX cues emitted for this frame
	SRAMSaved         bool
	SpriteCount       uint8
	PlaneRowCount     uint8 // 0..2 live MapHLine row commands in PlaneRows
	ParallaxCount     uint8 // 0..8 precomputed Plane B parallax bands in Parallax

	// Fixed-size flat arrays.
	WeaponLevels [5]uint8
	SFXCues      [MaxSFXCues]uint8
	Pad0         [3]uint8 // Explicit 4-byte alignment so HighScores sits at offset 464 on both 68000 and host Go
	Pal0         [48]byte
	Parallax     [MaxParallaxBands]ParallaxBandDesc
	PlaneRows    [MaxPlaneRowCmds]PlaneRowCmd
	HighScores   [MaxHighScores]HighScoreEntry
	Sprites      [MaxSprites]SpriteDesc
}
