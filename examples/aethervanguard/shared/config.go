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

package shared

import "github.com/danicat/chibiten/segacd"

// Screen dimensions duplicated here so ./sim never imports root package chibiten on Sub-68K.
const (
	ScreenWidth  = 320
	ScreenHeight = 224
)

// Disjoint VRAM Tile Allocation (1,449 static+streamed + 80 ASIC reserved = 1,536 / 1,536; zero overlap!).
const (
	TileFontBase      uint16 = 1   // 80 tiles (1..80): 0..63 font/HUD + 64..79 weapon/charge/bomb icons
	TileSpaceBGBase   uint16 = 81  // 32 tiles (81..112): stars, 4x2 nebula, warp, asteroids, colony, 4x2 planet
	TileStationBGBase uint16 = 113 // 32 tiles (113..144): Stage 1A exploding colony station BG
	TileStage1FGBase  uint16 = 145 // 28 tiles (145..172): Stage 1A Station FG (0..15) + Stage 1C Asteroid FG (16..27)
	TileCutsceneBase  uint16 = 173 // 48 tiles (173..220): letterbox, pilot visor, radar, launch rail
	TileHeroUp        uint16 = 221 // 24 tiles (221..244): Hero banking UP (48x32)
	TileHeroMid       uint16 = 245 // 24 tiles (245..268): Hero level flight (48x32)
	TileHeroDown      uint16 = 269 // 24 tiles (269..292): Hero banking DOWN (48x32)

	TileEnemyBase      uint16 = 293 // 184 tiles (293..476): 11 cohesive enemy classes (Pal 2)
	TileGunshipBase    uint16 = 317 // +24: 16 tiles (32x32)
	TileSeekerBase     uint16 = 333 // +40: 8 tiles (2f x 16x16)
	TileCarrierBase    uint16 = 341 // +48: 16 tiles (32x32)
	TileStrikerBase    uint16 = 357 // +64: 8 tiles (32x16)
	TileWreckBase      uint16 = 365 // +72: 16 tiles (32x32 burning atmospheric debris)
	TileAstLargeBase   uint16 = 381 // +88: 32 tiles (2f x 32x32 tumbling boulder)
	TileAstMedBase     uint16 = 413 // +120: 8 tiles (2f x 16x16 tumbling rock)
	TileLaserSatBase   uint16 = 421 // +128: 32 tiles (2f x 32x32: f0=patrol, f1=charging)
	TilePodSatBase     uint16 = 453 // +160: 8 tiles (2f x 16x16 rotating sensor pod)
	TileStationTurBase uint16 = 461 // +168: 16 tiles (32x32 bottom-mounted; flipY on top mount)

	TileFXBase       uint16 = 477 // 220 tiles (477..696)
	TileDroneBase    uint16 = 477 // +0:   16 tiles (4f x 16x16 TOZ Siphon Drone)
	TileDroneShield  uint16 = 493 // +16:  8 tiles (2f x 16x16: f0=barrier ring, f1=block starburst)
	TileBulletPulse  uint16 = 501 // +24:  2 tiles (16x8)
	TileBulletSpread uint16 = 503 // +26:  1 tile (8x8)
	TileBulletHoming uint16 = 504 // +27:  2 tiles (16x8)
	TileBulletOrbit  uint16 = 506 // +29:  1 tile (8x8)
	TileBulletMega   uint16 = 507 // +30:  8 tiles (32x16 standard MEGA)
	TileBulletEnemy  uint16 = 515 // +38:  2 tiles (2f x 8x8 high-contrast coral orb)
	TileFlameBase    uint16 = 517 // +40:  4 tiles (2f x 16x8 hero thruster)
	TilePickupBase   uint16 = 521 // +44:  8 tiles (2f x 16x16 power/shield crystal)
	TileLightning    uint16 = 529 // +52:  16 tiles (2f x 16x32 jagged forked lightning)
	TileBombRing     uint16 = 545 // +68:  16 tiles (32x32 shockwave ring)
	TileExpBase      uint16 = 561 // +84:  48 tiles (3f x 32x32 arcade fireball explosions)
	TileReentryNose  uint16 = 609 // +132: 16 tiles (2f x 16x32 plasma bow-shock nose shield)
	TileLaserBeam    uint16 = 625 // +148: 4 tiles (2f x 16x8: f0=dashed telegraph, f1=active/tether)
	TileChgPulse     uint16 = 629 // +152: 8 tiles (32x16 Plasma Rail Lance)
	TileChgSpread    uint16 = 637 // +160: 16 tiles (32x32 Starburst Fireball Nova)
	TileChgHoming    uint16 = 653 // +176: 8 tiles (32x16 Heavy Seeker Cluster Pod)
	TileChgOrbital   uint16 = 661 // +184: 16 tiles (32x32 Giant Orbital Saw Ring)
	TileChgMega      uint16 = 677 // +200: 16 tiles (32x32 Colossal Giga Beam)
	TileChgVortex    uint16 = 693 // +216: 4 tiles (16x16 Charging Nose Vortex Aura)

	TileLogoBase   uint16 = 697  // 72 tiles (697..768: 24x3 metallic title emblem)
	TileAct2BGBase uint16 = 769  // 128 tiles (769..896: streamed Earth & Re-Entry BG)
	TileAct2FGBase uint16 = 897  // 24 tiles (897..920: streamed Stage 2 Diagonal TL->BR Plane A FG)
	TileVoidBGBase uint16 = 921  // 64 tiles (921..984: streamed Singularity & Dawn BG)
	TileAct3FGBase uint16 = 985  // 16 tiles (985..1000: streamed Stage 3 Gravity-Well Plane A FG)
	TileBHBase     uint16 = 1001 // 256 tiles (1001..1256: 4f x 64x64 Black Hole)
	TileBossBase   uint16 = 1257 // 192 tiles (1257..1448: streamed 128x96 Dreadnought Boss)
	TileASICBase   uint16 = 1456 // 64 tiles (1456..1519: Sega CD Graphics ASIC Viewport 64x64 = 2,048 B)

	// Outlined arcade HUD icon & bar glyph indices (TileFontBase + idx).
	GlyphBarFull     uint16 = TileFontBase + 44
	GlyphBarEmpty    uint16 = TileFontBase + 45
	GlyphShield      uint16 = TileFontBase + 46
	GlyphArrow       uint16 = TileFontBase + 47
	GlyphLifeIcon    uint16 = TileFontBase + 48
	GlyphWpnPipFull  uint16 = TileFontBase + 49
	GlyphWpnPipEmpty uint16 = TileFontBase + 50
	GlyphBarLeft     uint16 = TileFontBase + 51
	GlyphBarRight    uint16 = TileFontBase + 52
	GlyphBarHalf     uint16 = TileFontBase + 53
	GlyphDroneIcon   uint16 = TileFontBase + 54
	GlyphDroneAlert  uint16 = TileFontBase + 55
	GlyphBossBarL    uint16 = TileFontBase + 56
	GlyphBossBarFill uint16 = TileFontBase + 57
	GlyphBossBarEmp  uint16 = TileFontBase + 58
	GlyphBossBarR    uint16 = TileFontBase + 59
	GlyphSpeedPip    uint16 = TileFontBase + 60
	GlyphWarnIcon    uint16 = TileFontBase + 61
	GlyphFrameH      uint16 = TileFontBase + 62
	GlyphSolidPanel  uint16 = TileFontBase + 63

	// Weapon Select, 3-Tier Charge, Bomb/Regen & Divider HUD glyphs (TileFontBase + 64..79).
	GlyphWpnPulse     uint16 = TileFontBase + 64
	GlyphWpnSpread    uint16 = TileFontBase + 65
	GlyphWpnHoming    uint16 = TileFontBase + 66
	GlyphWpnOrbital   uint16 = TileFontBase + 67
	GlyphWpnMega      uint16 = TileFontBase + 68
	GlyphWpnLocked    uint16 = TileFontBase + 69
	GlyphWpnFrameL    uint16 = TileFontBase + 70
	GlyphWpnFrameR    uint16 = TileFontBase + 71
	GlyphWpnCursor    uint16 = TileFontBase + 72
	GlyphChargeLv1    uint16 = TileFontBase + 73
	GlyphChargeLv2    uint16 = TileFontBase + 74
	GlyphChargeLv3    uint16 = TileFontBase + 75
	GlyphBombReady    uint16 = TileFontBase + 76
	GlyphDroneRegen   uint16 = TileFontBase + 77
	GlyphBombDisabled uint16 = TileFontBase + 78
	GlyphHudDivider   uint16 = TileFontBase + 79

	// Approaching Planet Earth ASIC 64x64 (8x8 tile) Plane B placement.
	EarthVPCol uint8 = 27
	EarthVPRow uint8 = 12
)

// Word RAM plan constants shared between Main-68K, Sub-68K, and Desktop/Headless runners.
const (
	BootTilesTotal   uint16 = 768
	TileStageBytes   uint32 = uint32(BootTilesTotal) * 32 // 24,576 B: fits entire BOOT.PAK in 1 bulk frame + live <= 2 KB chunks
	MirroredCSBBytes uint32 = 20480                       // 20 KB: fits largest act bank (MUS_S3.CSB = 17,021 B)
	ASICStampsBytes  uint32 = 16384                       // 16 KB: fits EARTH_SC.PAK stamps (14,720 B)
	ASICViewportW    uint16 = 64
	ASICViewportH    uint16 = 64
)

// DualConfig returns the deterministic Dual-CPU 1M/1M Word RAM configuration
// shared across Sega CD Main-68K (./view/cmd), Sub-68K (./sim/cmd), and Desktop (.).
func DualConfig() segacd.Config {
	return segacd.Config{
		Mode:        segacd.Mode1M,
		Lockstep:    false,
		WindowTitle: "AETHER VANGUARD",
		Plan: segacd.MemoryPlan{
			TileStageBytes:   TileStageBytes,
			MirroredCSBBytes: MirroredCSBBytes,
			ASICStampsBytes:  ASICStampsBytes,
			ASICViewportW:    ASICViewportW,
			ASICViewportH:    ASICViewportH,
		},
	}
}
