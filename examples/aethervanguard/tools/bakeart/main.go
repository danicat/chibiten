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

// Command bakeart builds high-contrast 16-bit 4bpp tile art and per-act CPAK
// Sega CD disc bundles (BOOT.PAK, ACT2.PAK, ACT3.PAK, BOSS.PAK, EARTH_SC.PAK)
// for Aether Vanguard, plus art_palettes.go.
//
// Pass -preview <dir> to emit scaled PNG contact sheets of every tileset,
// sprite bank, Plane A foreground set, ASIC Earth zoom sequence, and stage mockup.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/disc"
)

type rgb3 [3]uint8 // Mega Drive RGB333 (0..7 per channel)

const (
	maxPackBytes = 32 * 1024 // 32 KB Sega CD 2M Word RAM Arena / Prefetcher pack staging cap
	maxVRAMTiles = 1536      // Default Mega Drive / Chibiten VDP tile cap
)

// Disjoint VRAM tile base layout (1,449 / 1,536 static+streamed tiles; zero overlap during stage swaps!
// Reserves 1456..1535 = 80 contiguous tiles for asic.Viewport 64x64 or 80x64 live planet/vortex!).
const (
	vramFontBase      = 1    //  80 tiles (   1..80  ) - 0..63 font/HUD + 64..79 weapon/charge/bomb icons
	vramSpaceBGBase   = 81   //  32 tiles (  81..112 ) - Stage 1B/1C Deep Space BG
	vramStationBGBase = 113  //  32 tiles ( 113..144 ) - Stage 1A Exploding Colony Station BG
	vramStage1FGBase  = 145  //  28 tiles ( 145..172 ) - Stage 1A Station FG (16t) + Stage 1C Asteroid FG (12t)
	vramCutsceneBase  = 173  //  48 tiles ( 173..220 ) - Cutscene borders, pilot visor, radar, catapult
	vramHeroBase      = 221  //  72 tiles ( 221..292 ) - 3x 48x32 Hero Starfighter
	vramEnemyBase     = 293  // 184 tiles ( 293..476 ) - 11 Enemy classes
	vramFXBase        = 477  // 220 tiles ( 477..696 ) - 0..151 FX + 152..219 distinct charged shots & vortex
	vramLogoBase      = 697  //  72 tiles ( 697..768 ) - 24x3 Metallic Title Emblem
	vramAct2BGBase    = 769  // 128 tiles ( 769..896 ) - Stage 2 Earth Orbit & Re-Entry BG
	vramAct2FGBase    = 897  //  24 tiles ( 897..920 ) - Stage 2 Diagonal TL->BR Plane A FG
	vramVoidBGBase    = 921  //  64 tiles ( 921..984 ) - Stage 3 Singularity Void & Earth Dawn BG
	vramAct3FGBase    = 985  //  16 tiles ( 985..1000) - Stage 3 Gravity-Well Plane A FG
	vramBHBase        = 1001 // 256 tiles (1001..1256) - 4x 64x64 Black Hole
	vramBossBase      = 1257 // 192 tiles (1257..1448) - 128x96 Dreadnought Boss
	vramTotalUsed     = 1449 // 0..1448 (<= 1450; leaves 87 tiles spare!)
	vramASICBase      = 1456 //  80 tiles (1456..1535) - Reserved asic.Viewport canvas (64x64 or 80x64)
	vramASICReserved  = 80
)

// Base 4x16 RGB333 palettes (Palette 0 = Stage 1B Deep Space Cobalt; Palettes 1..3 = Hero, Enemies, FX).
var basePalettes = [4][16]rgb3{
	// Palette 0: Stage 1B Deep Space Cobalt & Asteroid Belt (calm midnight backdrop so foreground pops)
	{
		{0, 0, 1}, // 0: backdrop midnight
		{0, 0, 2}, // 1: deep space shadow
		{0, 1, 3}, // 2: dark cobalt
		{1, 1, 4}, // 3: mid cobalt
		{1, 2, 5}, // 4: nebula indigo
		{1, 3, 6}, // 5: nebula blue
		{2, 4, 6}, // 6: soft cyan mist
		{3, 5, 7}, // 7: bright mist
		{5, 6, 7}, // 8: cool dim star
		{7, 7, 7}, // 9: crisp star white
		{3, 2, 1}, // 10: planet dark rim
		{5, 3, 2}, // 11: planet ochre
		{6, 5, 3}, // 12: planet highlight
		{2, 2, 3}, // 13: distant rock / station dark steel
		{4, 4, 5}, // 14: distant rock / station light steel
		{2, 7, 7}, // 15: cyan beacon / horizon
	},
	// Palette 1: Hero Starfighter, TOZ Siphon Drone, HUD & Cutscene UI
	{
		{0, 0, 0}, // 0: transparent
		{0, 0, 1}, // 1: crisp dark outline
		{1, 2, 3}, // 2: dark hull shadow
		{2, 3, 5}, // 3: mid blue-steel
		{4, 5, 6}, // 4: bright silver-blue
		{6, 6, 7}, // 5: highlight silver
		{7, 7, 7}, // 6: specular white
		{0, 4, 6}, // 7: cockpit deep cyan
		{2, 6, 7}, // 8: cockpit bright cyan
		{5, 7, 7}, // 9: canopy glint
		{6, 2, 0}, // 10: thruster dark orange
		{7, 4, 0}, // 11: thruster bright orange
		{7, 7, 2}, // 12: gold accent
		{0, 5, 2}, // 13: HUD bar dark green
		{2, 7, 4}, // 14: HUD bar ready emerald
		{7, 2, 2}, // 15: HUD alert red
	},
	// Palette 2: Enemy Fleet, Asteroids, Orbital Satellites, Station Turrets & Dreadnought Boss
	{
		{0, 0, 0}, // 0: transparent
		{1, 0, 1}, // 1: crisp dark outline
		{2, 1, 2}, // 2: deep shadow / crater floor
		{3, 2, 3}, // 3: dark gunmetal / asteroid shadow
		{4, 4, 5}, // 4: mid armor steel / satellite strut
		{6, 6, 6}, // 5: steel specular / lit rock ridge
		{4, 0, 1}, // 6: dark crimson
		{6, 1, 1}, // 7: crimson hull
		{7, 2, 2}, // 8: scarlet highlight
		{6, 3, 0}, // 9: dark amber core / gold foil shadow
		{7, 5, 0}, // 10: bright amber core / satellite gold foil (boss pulsed)
		{7, 7, 3}, // 11: core hot center / gold foil glint (boss pulsed)
		{1, 4, 6}, // 12: sapphire solar wing / dark rail cyan
		{3, 7, 7}, // 13: bright solar grid / rail cyan
		{5, 4, 3}, // 14: asteroid warm sandstone rock
		{7, 7, 7}, // 15: white specular flash
	},
	// Palette 3: Projectiles, Charge Glow, TOZ Shield Flash, Lightning, Explosions & Emblem
	{
		{0, 0, 0}, // 0: transparent
		{1, 0, 1}, // 1: dark outline
		{7, 1, 1}, // 2: enemy bullet red outer
		{7, 3, 2}, // 3: enemy bullet coral
		{7, 7, 6}, // 4: enemy bullet bright core
		{0, 4, 7}, // 5: plasma shot outer
		{2, 6, 7}, // 6: plasma shot mid
		{6, 7, 7}, // 7: plasma shot core / TOZ shield cyan
		{7, 7, 7}, // 8: incandescent white / lightning core
		{4, 1, 0}, // 9: explosion dark red
		{6, 2, 0}, // 10: explosion deep orange
		{7, 4, 0}, // 11: explosion orange
		{7, 6, 1}, // 12: explosion gold / pickup
		{7, 7, 4}, // 13: explosion flash yellow
		{4, 2, 7}, // 14: lightning violet aura
		{1, 7, 4}, // 15: shield pickup / TOZ barrier emerald
	},
}

// Per-stage Palette 0 variants (48 bytes = 16 * RGB333 each).
// Indices are carefully aligned so RGB333 CRAM crossfades look dramatic and smooth.
var (
	// Stage 1A: Exploding Orbital Station Escape (industrial steel, caution amber, red emergency alarm)
	stationPalette = [16]rgb3{
		{0, 0, 1}, // 0: deep vacuum backdrop
		{1, 0, 1}, // 1: girder cavity / recessed shadow
		{1, 1, 2}, // 2: dark hull shadow
		{2, 2, 3}, // 3: dark station steel
		{3, 3, 4}, // 4: mid bulkhead steel
		{4, 4, 5}, // 5: lit steel panel bevel
		{5, 5, 6}, // 6: bright metallic specular edge
		{6, 6, 7}, // 7: steel highlight / dim star
		{6, 4, 0}, // 8: caution stripe dark amber
		{7, 7, 7}, // 9: star / weld spark white
		{4, 0, 0}, // 10: emergency alarm dark red / breach
		{6, 1, 0}, // 11: emergency strobe crimson / vent glow
		{7, 3, 0}, // 12: fire glow / warning beacon orange
		{7, 6, 1}, // 13: caution stripe bright yellow
		{1, 3, 5}, // 14: cold steel blue trim
		{2, 7, 7}, // 15: station cyan telemetry lamp
	}

	// Stage 2A: Earth Orbital Defense Ring (deep space -> glowing azure limb -> blue oceans, green & tan continents, white clouds!)
	earthOrbitPalette = [16]rgb3{
		{0, 0, 1}, // 0: orbital deep space black-blue
		{0, 1, 3}, // 1: deep abyssal Earth ocean
		{0, 2, 5}, // 2: rich cobalt Earth ocean
		{0, 4, 7}, // 3: sunlit azure ocean / coastal water
		{1, 5, 7}, // 4: outer atmospheric blue limb halo
		{3, 6, 7}, // 5: bright atmospheric cyan-blue limb
		{5, 6, 7}, // 6: swirling cloud shadow silver-blue
		{7, 7, 7}, // 7: crisp swirling white clouds / stars
		{1, 3, 1}, // 8: deep forest green continent
		{2, 5, 1}, // 9: lush emerald Earth landmass
		{4, 6, 2}, // 10: sunlit highland green
		{5, 4, 2}, // 11: warm savanna / tan continent
		{6, 5, 3}, // 12: bright sunlit Sahara tan / ochre
		{2, 2, 3}, // 13: distant satellite debris dark steel
		{3, 4, 5}, // 14: subtle orbital ion streak
		{5, 7, 7}, // 15: bright orbital glint / solar spark
	}

	// Stage 2B: Earth Atmospheric Re-Entry Firestorm (incandescent orange/amber upper atmosphere -> sunlit blue oceans & green/tan continents below!)
	// Note: ocean (1..3) and continent (8..12) indices stay unmistakably Earth while sky (0), limb (4..5), clouds (6..7), and streaks (13..15) ignite!
	reentryPalette = [16]rgb3{
		{2, 0, 0}, // 0: dark crimson upper re-entry sky
		{0, 1, 4}, // 1: deep sunlit Earth ocean below
		{0, 3, 6}, // 2: sunlit cobalt Earth ocean below
		{1, 5, 7}, // 3: bright cerulean Earth sea / lower sky
		{5, 1, 0}, // 4: fiery crimson-orange upper plasma glow
		{7, 3, 0}, // 5: incandescent re-entry orange plasma wave
		{7, 5, 2}, // 6: warm amber cloud underside / heat shimmer
		{7, 7, 6}, // 7: blinding white-gold plasma / sunlit clouds
		{1, 4, 1}, // 8: forest green continents below
		{2, 5, 2}, // 9: sunlit emerald landmass below
		{4, 6, 2}, // 10: sunlit highland green below
		{6, 4, 2}, // 11: warm sunlit tan continents below
		{7, 6, 3}, // 12: sunlit desert gold / warm horizon
		{4, 1, 0}, // 13: charred burning satellite hull / dark ember
		{7, 3, 0}, // 14: blazing re-entry plasma streak orange
		{7, 7, 3}, // 15: incandescent yellow-white plasma flare
	}

	// Stage 3: Singularity Horizon (deep violet void, pure black event horizon, accretion gold/cyan)
	singularityPalette = [16]rgb3{
		{0, 0, 1}, // 0: abyssal void
		{1, 0, 2}, // 1: deep violet
		{2, 0, 4}, // 2: cosmic indigo
		{3, 1, 5}, // 3: singularity purple
		{4, 1, 6}, // 4: plasma violet
		{5, 2, 7}, // 5: bright lavender
		{2, 5, 7}, // 6: electric cyan outer
		{4, 7, 7}, // 7: electric cyan core
		{7, 5, 1}, // 8: accretion disc gold
		{7, 7, 7}, // 9: blinding white / photon ring
		{0, 0, 0}, // 10: PURE BLACK event horizon center
		{5, 2, 0}, // 11: accretion deep amber
		{7, 3, 0}, // 12: accretion hot orange
		{1, 0, 3}, // 13: void dust / outer gravity ring
		{3, 2, 6}, // 14: gravity lensing distortion streak
		{7, 7, 5}, // 15: horizon ring highlight
	}

	// Ending: Earth Dawn (peaceful golden sunrise over sunlit blue sky, white clouds & saved orbital ring)
	dawnPalette = [16]rgb3{
		{0, 1, 3}, // 0: upper morning sky
		{0, 2, 4}, // 1: deep azure sky
		{1, 3, 5}, // 2: morning sky blue
		{2, 4, 6}, // 3: sunlit sky blue
		{3, 5, 7}, // 4: bright horizon cyan
		{5, 6, 7}, // 5: soft morning cloud shadow
		{7, 7, 7}, // 6: crisp cloud white
		{7, 6, 4}, // 7: sunrise peach
		{7, 5, 2}, // 8: sunrise gold
		{7, 7, 6}, // 9: sun glare
		{1, 4, 2}, // 10: tranquil Earth green
		{4, 5, 6}, // 11: orbital ring steel
		{6, 7, 7}, // 12: orbital ring glint
		{1, 2, 4}, // 13: distant horizon azure
		{3, 4, 5}, // 14: cloud base shadow
		{7, 6, 3}, // 15: warm dawn glow
	}
)

func packPaletteBytes(p [16]rgb3) []byte {
	out := make([]byte, 48)
	for i := 0; i < 16; i++ {
		out[i*3+0] = p[i][0]
		out[i*3+1] = p[i][1]
		out[i*3+2] = p[i][2]
	}
	return out
}

func main() {
	previewDir := flag.String("preview", "", "optional directory to write visual inspection PNG contact sheets")
	flag.Parse()

	baseDir := resolveBaseDir()
	dataDir := filepath.Join(baseDir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		fatalf("mkdir %s: %v", dataDir, err)
	}

	// Build all 16-bit 4bpp tile banks.
	fontDat := bakeFontTiles()         //  80 tiles (   1..80  )
	spaceBG := bakeSpaceBGTiles()      //  32 tiles (  81..112 )
	stationBG := bakeStationBGTiles()  //  32 tiles ( 113..144 )
	stage1FG := bakeStage1FGTiles()    //  28 tiles ( 145..172 )
	cutsceneDat := bakeCutsceneTiles() //  48 tiles ( 173..220 )
	heroDat := bakeHero3Frames()       //  72 tiles ( 221..292 )
	enemiesDat := bakeEnemySprites()   // 184 tiles ( 293..476 )
	fxDat := bakeFXSprites()           // 220 tiles ( 477..696 )
	logoDat := bakeTitleEmblem()       //  72 tiles ( 697..768 )

	act2BG := bakeEarthReentryBGTiles()     // 128 tiles ( 769..896 )
	act2FG := bakeStage2FGTiles()           //  24 tiles ( 897..920 )
	voidBG := bakeVoidBGTiles()             //  64 tiles ( 921..984 )
	act3FG := bakeStage3FGTiles()           //  16 tiles ( 985..1000)
	bhFrames := bakeBlackHoleFrames(4)      // 256 tiles (1001..1256)
	bossDat := bakeDreadnoughtBossSprites() // 192 tiles (1257..1448)

	// Build Approaching Planet Earth Sega CD Graphics ASIC stamp sheet & stamp map (EARTH_SC.PAK).
	earthStamps, earthStampMap, earthStampCount := bakeEarthASICScene()

	// Strictly validate expected tile counts, ASIC limits, and total VRAM budget.
	assertTiles("FONT", fontDat, 80)
	assertTiles("SPACE_BG", spaceBG, 32)
	assertTiles("STATION_BG", stationBG, 32)
	assertTiles("FG_TILES", stage1FG, 28)
	assertTiles("CUTSCENE", cutsceneDat, 48)
	assertTiles("HERO", heroDat, 72)
	assertTiles("ENEMIES", enemiesDat, 184)
	assertTiles("FX", fxDat, 220)
	assertTiles("LOGO", logoDat, 72)
	assertTiles("ACT2_BG", act2BG, 128)
	assertTiles("ACT2_FG", act2FG, 24)
	assertTiles("VOID_BG", voidBG, 64)
	assertTiles("ACT3_FG", act3FG, 16)
	assertTiles("BH_ANIM", bhFrames, 256)
	assertTiles("BOSS", bossDat, 192)
	if len(earthStamps) == 0 || len(earthStamps) > earthASICMaxStamps*earthASICStampBytes {
		fatalf("EARTH_SC STAMPS len = %d B, want 1..%d B", len(earthStamps), earthASICMaxStamps*earthASICStampBytes)
	}
	if len(earthStampMap) != earthASICMapBytes {
		fatalf("EARTH_SC STMPMAP len = %d B, want %d B", len(earthStampMap), earthASICMapBytes)
	}
	if vramTotalUsed > 1450 {
		fatalf("static+streamed VRAM budget exceeded: %d > 1450", vramTotalUsed)
	}
	if vramASICBase < vramTotalUsed || vramASICBase+vramASICReserved > maxVRAMTiles {
		fatalf("ASIC VRAM region %d..%d invalid (used=%d, max=%d)", vramASICBase, vramASICBase+vramASICReserved-1, vramTotalUsed, maxVRAMTiles)
	}

	bootEntries := []disc.PackInput{
		{Name: "FONT", Data: fontDat},
		{Name: "SPACE_BG", Data: spaceBG},
		{Name: "CUTSCENE", Data: cutsceneDat},
		{Name: "HERO", Data: heroDat},
		{Name: "ENEMIES", Data: enemiesDat},
		{Name: "FX", Data: fxDat},
		{Name: "LOGO", Data: logoDat},
		{Name: "STATION", Data: stationBG},
		{Name: "FG_TILES", Data: stage1FG},
	}
	bootPak, err := disc.BuildPack(bootEntries)
	if err != nil {
		fatalf("build BOOT.PAK: %v", err)
	}

	act2Entries := []disc.PackInput{
		{Name: "ACT2_BG", Data: act2BG},
		{Name: "ACT2_PAL", Data: packPaletteBytes(reentryPalette)},
		{Name: "EARTHPAL", Data: packPaletteBytes(earthOrbitPalette)},
		{Name: "ACT2_FG", Data: act2FG},
	}
	act2Pak, err := disc.BuildPack(act2Entries)
	if err != nil {
		fatalf("build ACT2.PAK: %v", err)
	}

	act3Entries := []disc.PackInput{
		{Name: "BH_ANIM", Data: bhFrames},
		{Name: "VOID_BG", Data: voidBG},
		{Name: "VOID_PAL", Data: packPaletteBytes(singularityPalette)},
		{Name: "DAWN_PAL", Data: packPaletteBytes(dawnPalette)},
		{Name: "ACT3_FG", Data: act3FG},
	}
	act3Pak, err := disc.BuildPack(act3Entries)
	if err != nil {
		fatalf("build ACT3.PAK: %v", err)
	}

	bossEntries := []disc.PackInput{
		{Name: "BOSS", Data: bossDat},
	}
	bossPak, err := disc.BuildPack(bossEntries)
	if err != nil {
		fatalf("build BOSS.PAK: %v", err)
	}

	earthEntries := []disc.PackInput{
		{Name: "STAMPS", Data: earthStamps},
		{Name: "STMPMAP", Data: earthStampMap},
		{Name: "EARTHPAL", Data: packPaletteBytes(earthOrbitPalette)},
	}
	earthPak, err := disc.BuildPack(earthEntries)
	if err != nil {
		fatalf("build EARTH_SC.PAK: %v", err)
	}

	writeFile(filepath.Join(dataDir, "BOOT.PAK"), bootPak)
	writeFile(filepath.Join(dataDir, "ACT2.PAK"), act2Pak)
	writeFile(filepath.Join(dataDir, "ACT3.PAK"), act3Pak)
	writeFile(filepath.Join(dataDir, "BOSS.PAK"), bossPak)
	writeFile(filepath.Join(dataDir, "EARTH_SC.PAK"), earthPak)

	// Emit shared/palettes.go with Apache-2.0 header and all stage palettes for smooth CRAM crossfading.
	writeArtPalettesGo(filepath.Join(baseDir, "shared", "palettes.go"))

	fmt.Printf("Baked Aether Vanguard 16-bit Sega CD CPAK bundles (VRAM: %d/%d static+streamed + %d ASIC reserved @ %d..%d = %d/%d):\n",
		vramTotalUsed, maxVRAMTiles, vramASICReserved, vramASICBase, vramASICBase+vramASICReserved-1,
		vramASICBase+vramASICReserved, maxVRAMTiles)
	verifyAndPrintPack("BOOT.PAK", bootPak, bootEntries)
	verifyAndPrintPack("ACT2.PAK", act2Pak, act2Entries)
	verifyAndPrintPack("ACT3.PAK", act3Pak, act3Entries)
	verifyAndPrintPack("BOSS.PAK", bossPak, bossEntries)
	verifyAndPrintPack("EARTH_SC.PAK", earthPak, earthEntries)
	fmt.Printf("  EARTH_SC ASIC stamps: %d/%d unique 16x16 stamps (%d B stamps + %d B map)\n",
		earthStampCount, earthASICMaxStamps, len(earthStamps), len(earthStampMap))

	if *previewDir != "" {
		if err := renderPreviews(*previewDir, previewAssets{
			font: fontDat, spaceBG: spaceBG, stationBG: stationBG, stage1FG: stage1FG,
			cutscene: cutsceneDat, hero: heroDat, enemies: enemiesDat, fx: fxDat, logo: logoDat,
			act2BG: act2BG, act2FG: act2FG, voidBG: voidBG, act3FG: act3FG,
			bhFrames: bhFrames, boss: bossDat, earthStamps: earthStamps, earthMap: earthStampMap,
		}); err != nil {
			fatalf("render previews: %v", err)
		}
		fmt.Printf("Wrote visual preview sheets to %s\n", *previewDir)
	}
}

func assertTiles(name string, data []byte, wantTiles int) {
	if len(data) != wantTiles*32 {
		fatalf("%s byte len = %d (%d tiles), want %d (%d tiles)", name, len(data), len(data)/32, wantTiles*32, wantTiles)
	}
}

func writeArtPalettesGo(path string) {
	var sb strings.Builder
	sb.WriteString("// Copyright 2026 Daniela Petruzalek\n")
	sb.WriteString("//\n")
	sb.WriteString("// Licensed under the Apache License, Version 2.0 (the \"License\");\n")
	sb.WriteString("// you may not use this file except in compliance with the License.\n")
	sb.WriteString("// You may obtain a copy of the License at\n")
	sb.WriteString("//\n")
	sb.WriteString("//     http://www.apache.org/licenses/LICENSE-2.0\n")
	sb.WriteString("//\n")
	sb.WriteString("// Unless required by applicable law or agreed to in writing, software\n")
	sb.WriteString("// distributed under the License is distributed on an \"AS IS\" BASIS,\n")
	sb.WriteString("// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.\n")
	sb.WriteString("// See the License for the specific language governing permissions and\n")
	sb.WriteString("// limitations under the License.\n\n")
	sb.WriteString("// Code generated by examples/aethervanguard/tools/bakeart; DO NOT EDIT.\n\n")
	sb.WriteString("package shared\n\n")
	sb.WriteString("// Read-only pre-flattened 48-byte RGB333 palettes (0..7 per channel, 16 colors each).\n")
	sb.WriteString("// Kept strictly immutable so chibitenc places them in .rodata (0 bytes Main-68K WRAM .bss/.data).\n")
	sb.WriteString("var (\n")

	writeFlat48 := func(indent string, pal [16]rgb3) {
		for c := 0; c < 16; c += 4 {
			fmt.Fprintf(&sb, "%s%d, %d, %d, %d, %d, %d, %d, %d, %d, %d, %d, %d,\n",
				indent,
				pal[c][0], pal[c][1], pal[c][2],
				pal[c+1][0], pal[c+1][1], pal[c+1][2],
				pal[c+2][0], pal[c+2][1], pal[c+2][2],
				pal[c+3][0], pal[c+3][1], pal[c+3][2],
			)
		}
	}

	sb.WriteString("\t// InitPalettes holds the 4 initial CRAM palettes (Pal 0 Space BG, Pal 1 Hero/HUD, Pal 2 Enemies/Boss, Pal 3 FX/Bullets).\n")
	sb.WriteString("\tInitPalettes = [4][48]byte{\n")
	for p := 0; p < 4; p++ {
		sb.WriteString("\t\t{\n")
		writeFlat48("\t\t\t", basePalettes[p])
		sb.WriteString("\t\t},\n")
	}
	sb.WriteString("\t}\n\n")

	emitSinglePal := func(comment, varName string, pal [16]rgb3) {
		fmt.Fprintf(&sb, "\t// %s\n", comment)
		fmt.Fprintf(&sb, "\t%s = [48]byte{\n", varName)
		writeFlat48("\t\t", pal)
		sb.WriteString("\t}\n\n")
	}

	spaceBeltPalette := basePalettes[0]
	spaceBeltPalette[13] = rgb3{3, 2, 2}
	spaceBeltPalette[14] = rgb3{5, 4, 4}

	emitSinglePal("PalStation is the Stage 1A Exploding Colony Station Palette 0.", "PalStation", stationPalette)
	emitSinglePal("PalSpace is the Stage 1B Deep Cobalt Space Palette 0.", "PalSpace", basePalettes[0])
	emitSinglePal("PalSpaceBelt is the Stage 1C Asteroid Belt Palette 0 (warm rocky boulder tint on indices 13..14).", "PalSpaceBelt", spaceBeltPalette)
	emitSinglePal("PalEarthOrbit is the Stage 2A Earth Orbital Blue-and-Green Palette 0.", "PalEarthOrbit", earthOrbitPalette)
	emitSinglePal("PalReentry is the Stage 2B Atmospheric Re-Entry Firestorm Palette 0.", "PalReentry", reentryPalette)
	emitSinglePal("PalSingularity is the Stage 3 & Boss Singularity Violet Palette 0.", "PalSingularity", singularityPalette)
	emitSinglePal("PalDawn is the Earth Dawn Ending Palette 0.", "PalDawn", dawnPalette)

	sb.WriteString(")\n")

	writeFile(path, []byte(sb.String()))
}

func resolveBaseDir() string {
	for _, c := range []string{filepath.Join("examples", "aethervanguard"), "."} {
		if _, err := os.Stat(filepath.Join(c, "tools", "bakeart", "main.go")); err == nil {
			return c
		}
	}
	fatalf("cannot locate examples/aethervanguard from cwd")
	return ""
}

func writeFile(path string, data []byte) {
	if err := os.WriteFile(path, data, 0o644); err != nil {
		fatalf("write %s: %v", path, err)
	}
}

func verifyAndPrintPack(name string, pak []byte, entries []disc.PackInput) {
	if len(pak) > maxPackBytes {
		fatalf("%s size %d B exceeds %d B cap", name, len(pak), maxPackBytes)
	}
	fmt.Printf("  %-10s : %6d B (%2d sectors, %d entries)\n", name, len(pak), (len(pak)+2047)/2048, len(entries))
	if _, err := disc.OpenPack(string(pak)); err != nil {
		fatalf("verify %s: %v", name, err)
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "bakeart: "+format+"\n", args...)
	os.Exit(1)
}

// --- Optional Visual Inspection PNG Preview Renderer (-preview <dir>) ---

func rgb3ToRGBA(c rgb3) color.RGBA {
	scale := func(v uint8) uint8 { return uint8(int(v) * 255 / 7) }
	return color.RGBA{R: scale(c[0]), G: scale(c[1]), B: scale(c[2]), A: 255}
}

func decodeTile4bpp(data []byte, tileIdx int) [8][8]uint8 {
	var px [8][8]uint8
	base := tileIdx * 32
	for y := 0; y < 8; y++ {
		for x := 0; x < 4; x++ {
			b := data[base+y*4+x]
			px[y][x*2] = b >> 4
			px[y][x*2+1] = b & 0x0F
		}
	}
	return px
}

func blitTile(img *image.RGBA, data []byte, tileIdx, dx, dy int, pal [16]rgb3, hFlip, vFlip, opaqueZero bool) {
	px := decodeTile4bpp(data, tileIdx)
	for y := 0; y < 8; y++ {
		sy := y
		if vFlip {
			sy = 7 - y
		}
		for x := 0; x < 8; x++ {
			sx := x
			if hFlip {
				sx = 7 - x
			}
			ci := px[sy][sx]
			if ci == 0 && !opaqueZero {
				continue
			}
			img.SetRGBA(dx+x, dy+y, rgb3ToRGBA(pal[ci]))
		}
	}
}

func blitColMajorSprite(img *image.RGBA, data []byte, baseTile, tw, th, dx, dy int, pal [16]rgb3) {
	t := baseTile
	for cx := 0; cx < tw; cx++ {
		for cy := 0; cy < th; cy++ {
			blitTile(img, data, t, dx+cx*8, dy+cy*8, pal, false, false, false)
			t++
		}
	}
}

func blitSprite48x32(img *image.RGBA, data []byte, baseTile, dx, dy int, pal [16]rgb3) {
	blitColMajorSprite(img, data, baseTile, 4, 4, dx, dy, pal)
	blitColMajorSprite(img, data, baseTile+16, 2, 4, dx+32, dy, pal)
}

func savePNGScaled(path string, src *image.RGBA, scale int) error {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx()*scale, b.Dy()*scale))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			c := src.RGBAAt(x, y)
			for sy := 0; sy < scale; sy++ {
				for sx := 0; sx < scale; sx++ {
					dst.SetRGBA(x*scale+sx, y*scale+sy, c)
				}
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	err = png.Encode(f, dst)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

func fillRGBA(img *image.RGBA, c color.RGBA) {
	b := img.Bounds()
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

type previewAssets struct {
	font, spaceBG, stationBG, stage1FG []byte
	cutscene, hero, enemies, fx, logo  []byte
	act2BG, act2FG, voidBG, act3FG     []byte
	bhFrames, boss                     []byte
	earthStamps, earthMap              []byte
}

func renderPreviews(dir string, a previewAssets) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	// 1. Sprites, Full 80-Tile Font/HUD & Distinct Multi-Tier Charged Shots Contact Sheet
	sheet := image.NewRGBA(image.Rect(0, 0, 320, 356))
	fillRGBA(sheet, rgb3ToRGBA(basePalettes[0][0]))

	// Logo at top
	for r := 0; r < 3; r++ {
		for c := 0; c < 24; c++ {
			blitTile(sheet, a.logo, r*24+c, 64+c*8, 4+r*8, basePalettes[3], false, false, false)
		}
	}
	// Font 80 tiles (2 rows of 32 + row 3 of 16 new HUD icons in Pal 1 & Pal 3!)
	for i := 0; i < 80; i++ {
		blitTile(sheet, a.font, i, 8+(i%32)*9, 32+(i/32)*10, basePalettes[1], false, false, false)
	}
	// Also preview the 16 new HUD icons (64..79) in Pal 3 (active/highlight palette) on right of row 3!
	for i := 0; i < 16; i++ {
		blitTile(sheet, a.font, 64+i, 168+i*9, 52, basePalettes[3], false, false, false)
	}
	// Hero 3 frames
	for f := 0; f < 3; f++ {
		blitSprite48x32(sheet, a.hero, f*24, 8+f*56, 68, basePalettes[1])
	}
	// TOZ Drone 4 frames + Shield Flash 2 frames
	for f := 0; f < 4; f++ {
		blitColMajorSprite(sheet, a.fx, f*4, 2, 2, 180+f*20, 70, basePalettes[1])
	}
	for f := 0; f < 2; f++ {
		blitColMajorSprite(sheet, a.fx, 16+f*4, 2, 2, 264+f*20, 70, basePalettes[3])
	}
	// Enemies row 1: Interceptor, Gunship, Seeker x2, ShieldCarrier, RailStriker, Wreckage
	blitSprite48x32(sheet, a.enemies, 0, 6, 106, basePalettes[2])
	blitColMajorSprite(sheet, a.enemies, 24, 4, 4, 58, 106, basePalettes[2])
	blitColMajorSprite(sheet, a.enemies, 40, 2, 2, 94, 114, basePalettes[2])
	blitColMajorSprite(sheet, a.enemies, 44, 2, 2, 114, 114, basePalettes[2])
	blitColMajorSprite(sheet, a.enemies, 48, 4, 4, 134, 106, basePalettes[2])
	blitColMajorSprite(sheet, a.enemies, 64, 4, 2, 170, 114, basePalettes[2])
	blitColMajorSprite(sheet, a.enemies, 72, 4, 4, 206, 106, basePalettes[2])
	// Enemies row 2: Lg Asteroid x2, Md Asteroid x2, LaserSat x2, PodSat x2, StationTurret
	blitColMajorSprite(sheet, a.enemies, 88, 4, 4, 6, 144, basePalettes[2])
	blitColMajorSprite(sheet, a.enemies, 104, 4, 4, 42, 144, basePalettes[2])
	blitColMajorSprite(sheet, a.enemies, 120, 2, 2, 78, 152, basePalettes[2])
	blitColMajorSprite(sheet, a.enemies, 124, 2, 2, 98, 152, basePalettes[2])
	blitColMajorSprite(sheet, a.enemies, 128, 4, 4, 118, 144, basePalettes[2])
	blitColMajorSprite(sheet, a.enemies, 144, 4, 4, 154, 144, basePalettes[2])
	blitColMajorSprite(sheet, a.enemies, 160, 2, 2, 190, 152, basePalettes[2])
	blitColMajorSprite(sheet, a.enemies, 164, 2, 2, 210, 152, basePalettes[2])
	blitColMajorSprite(sheet, a.enemies, 168, 4, 4, 232, 144, basePalettes[2])
	// Standard FX row
	blitColMajorSprite(sheet, a.fx, 24, 2, 1, 6, 184, basePalettes[3])
	blitColMajorSprite(sheet, a.fx, 26, 1, 1, 26, 184, basePalettes[3])
	blitColMajorSprite(sheet, a.fx, 27, 2, 1, 38, 184, basePalettes[3])
	blitColMajorSprite(sheet, a.fx, 29, 1, 1, 58, 184, basePalettes[3])
	blitColMajorSprite(sheet, a.fx, 30, 4, 2, 70, 180, basePalettes[3])
	blitColMajorSprite(sheet, a.fx, 38, 1, 1, 106, 184, basePalettes[3])
	blitColMajorSprite(sheet, a.fx, 39, 1, 1, 118, 184, basePalettes[3])
	blitColMajorSprite(sheet, a.fx, 40, 2, 1, 130, 184, basePalettes[3])
	blitColMajorSprite(sheet, a.fx, 42, 2, 1, 150, 184, basePalettes[3])
	blitColMajorSprite(sheet, a.fx, 44, 2, 2, 170, 180, basePalettes[3])
	blitColMajorSprite(sheet, a.fx, 48, 2, 2, 190, 180, basePalettes[1])
	blitColMajorSprite(sheet, a.fx, 52, 2, 4, 210, 180, basePalettes[3])
	blitColMajorSprite(sheet, a.fx, 60, 2, 4, 230, 180, basePalettes[3])
	blitColMajorSprite(sheet, a.fx, 132, 2, 4, 250, 180, basePalettes[3])
	blitColMajorSprite(sheet, a.fx, 140, 2, 4, 270, 180, basePalettes[3])
	blitColMajorSprite(sheet, a.fx, 148, 2, 1, 292, 184, basePalettes[3])
	blitColMajorSprite(sheet, a.fx, 150, 2, 1, 292, 196, basePalettes[3])
	// NEW: All 5 Distinct Charged Shots + Charge Vortex Aura row (y=216..248)!
	blitColMajorSprite(sheet, a.fx, 152, 4, 2, 6, 224, basePalettes[3])   // Pulse: Plasma Rail Lance (32x16)
	blitColMajorSprite(sheet, a.fx, 160, 4, 4, 46, 216, basePalettes[3])  // Spread: Starburst Fireball (32x32)
	blitColMajorSprite(sheet, a.fx, 176, 4, 2, 86, 224, basePalettes[3])  // Homing: Heavy Seeker Pod (32x16)
	blitColMajorSprite(sheet, a.fx, 184, 4, 4, 126, 216, basePalettes[3]) // Orbital: Giant Orbital Saw Ring (32x32)
	blitColMajorSprite(sheet, a.fx, 200, 4, 4, 166, 216, basePalettes[3]) // Mega: Colossal Giga Beam (32x32)
	blitColMajorSprite(sheet, a.fx, 216, 2, 2, 208, 224, basePalettes[3]) // Charge Vortex Aura (16x16)
	// Shockwave + 3 explosion frames + Cutscene portraits + Dreadnought Boss
	blitColMajorSprite(sheet, a.fx, 68, 4, 4, 6, 256, basePalettes[3])
	for f := 0; f < 3; f++ {
		blitColMajorSprite(sheet, a.fx, 84+f*16, 4, 4, 42+f*36, 256, basePalettes[3])
	}
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			blitTile(sheet, a.cutscene, 4+r*4+c, 6+c*8, 296+r*8, basePalettes[1], false, false, true)
			blitTile(sheet, a.cutscene, 20+r*4+c, 44+c*8, 296+r*8, basePalettes[1], false, false, true)
		}
	}
	t := 0
	for sy := 0; sy < 3; sy++ {
		for sx := 0; sx < 4; sx++ {
			blitColMajorSprite(sheet, a.boss, t, 4, 4, 184+sx*32, 254+sy*32, basePalettes[2])
			t += 16
		}
	}
	if err := savePNGScaled(filepath.Join(dir, "sprites_sheet.png"), sheet, 2); err != nil {
		return err
	}

	// 2. HUD Weapon Select / 3-Tier Charge / Bomb States + All Plane A Foreground Tiles Sheet
	fgSheet := image.NewRGBA(image.Rect(0, 0, 320, 224))
	fillRGBA(fgSheet, rgb3ToRGBA(basePalettes[0][0]))
	// Simulated 2-row Window Plane HUD mockup at top (rows 0..1)
	for x := 0; x < 40; x++ {
		blitTile(fgSheet, a.font, 63, x*8, 0, basePalettes[1], false, false, true)
		blitTile(fgSheet, a.font, 63, x*8, 8, basePalettes[1], false, false, true)
	}
	// Weapon select strip: [P] active, S owned, H owned, O owned, M active-pal, locked + cursor below P
	blitTile(fgSheet, a.font, 70, 1*8, 0, basePalettes[1], false, false, false)
	blitTile(fgSheet, a.font, 64, 2*8, 0, basePalettes[3], false, false, false)
	blitTile(fgSheet, a.font, 71, 3*8, 0, basePalettes[1], false, false, false)
	blitTile(fgSheet, a.font, 72, 2*8, 8, basePalettes[1], false, false, false)
	blitTile(fgSheet, a.font, 65, 4*8, 0, basePalettes[1], false, false, false)
	blitTile(fgSheet, a.font, 66, 5*8, 0, basePalettes[1], false, false, false)
	blitTile(fgSheet, a.font, 67, 6*8, 0, basePalettes[1], false, false, false)
	blitTile(fgSheet, a.font, 68, 7*8, 0, basePalettes[3], false, false, false)
	blitTile(fgSheet, a.font, 69, 8*8, 0, basePalettes[1], false, false, false)
	blitTile(fgSheet, a.font, 79, 10*8, 0, basePalettes[1], false, false, false)
	// 3-tier Charge Bar (Lv1 cyan, Lv2 emerald, Lv3 MAX fire!)
	blitTile(fgSheet, a.font, 51, 12*8, 0, basePalettes[1], false, false, false)
	blitTile(fgSheet, a.font, 73, 13*8, 0, basePalettes[1], false, false, false)
	blitTile(fgSheet, a.font, 73, 14*8, 0, basePalettes[1], false, false, false)
	blitTile(fgSheet, a.font, 74, 15*8, 0, basePalettes[1], false, false, false)
	blitTile(fgSheet, a.font, 74, 16*8, 0, basePalettes[1], false, false, false)
	blitTile(fgSheet, a.font, 75, 17*8, 0, basePalettes[1], false, false, false)
	blitTile(fgSheet, a.font, 75, 18*8, 0, basePalettes[1], false, false, false)
	blitTile(fgSheet, a.font, 52, 19*8, 0, basePalettes[1], false, false, false)
	// Bomb-ready, Drone-regen, Bomb-disabled badges
	blitTile(fgSheet, a.font, 76, 22*8, 0, basePalettes[1], false, false, false)
	blitTile(fgSheet, a.font, 77, 24*8, 0, basePalettes[1], false, false, false)
	blitTile(fgSheet, a.font, 78, 26*8, 0, basePalettes[1], false, false, false)
	// Stage 1A Station FG (0..15)
	for i := 0; i < 16; i++ {
		blitTile(fgSheet, a.stage1FG, i, 8+i*12, 32, stationPalette, false, false, false)
	}
	// Stage 1C Asteroid FG (16..27: 2x 16x16 + 4x 8x8)
	for r := 0; r < 2; r++ {
		for c := 0; c < 2; c++ {
			blitTile(fgSheet, a.stage1FG, 16+r*2+c, 8+c*8, 52+r*8, basePalettes[0], false, false, false)
			blitTile(fgSheet, a.stage1FG, 20+r*2+c, 32+c*8, 52+r*8, basePalettes[0], false, false, false)
		}
	}
	for i := 0; i < 4; i++ {
		blitTile(fgSheet, a.stage1FG, 24+i, 60+i*12, 56, basePalettes[0], false, false, false)
	}
	// Stage 2 Diagonal FG (0..23) in BOTH Earth Orbit (2A) and Re-Entry Firestorm (2B) palettes!
	for pIdx, pal := range [2][16]rgb3{earthOrbitPalette, reentryPalette} {
		oy := 84 + pIdx*48
		// Tile seamless 2x2 plasma trails (0..3) and 2x2 wispy clouds (4..7) across 4x4 tiles to prove H+V continuity!
		for ty := 0; ty < 4; ty++ {
			for tx := 0; tx < 4; tx++ {
				blitTile(fgSheet, a.act2FG, (ty&1)*2+(tx&1), 8+tx*8, oy+ty*8, pal, false, false, false)
				blitTile(fgSheet, a.act2FG, 4+(ty&1)*2+(tx&1), 48+tx*8, oy+ty*8, pal, false, false, false)
			}
		}
		// 32x16 diagonal cloud plume (8..15)
		for ty := 0; ty < 2; ty++ {
			for tx := 0; tx < 4; tx++ {
				blitTile(fgSheet, a.act2FG, 8+ty*4+tx, 92+tx*8, oy+8+ty*8, pal, false, false, false)
			}
		}
		// 2x 16x16 burning satellite hull fragments (16..23)
		for ty := 0; ty < 2; ty++ {
			for tx := 0; tx < 2; tx++ {
				blitTile(fgSheet, a.act2FG, 16+ty*2+tx, 136+tx*8, oy+8+ty*8, pal, false, false, false)
				blitTile(fgSheet, a.act2FG, 20+ty*2+tx, 162+tx*8, oy+8+ty*8, pal, false, false, false)
			}
		}
	}
	// Stage 3 Gravity-Well FG (0..15)
	for ty := 0; ty < 4; ty++ {
		for tx := 0; tx < 4; tx++ {
			blitTile(fgSheet, a.act3FG, (ty&1)*2+(tx&1), 8+tx*8, 182+ty*8, singularityPalette, false, false, false)
		}
	}
	for ty := 0; ty < 2; ty++ {
		for tx := 0; tx < 2; tx++ {
			blitTile(fgSheet, a.act3FG, 4+ty*2+tx, 52+tx*8, 190+ty*8, singularityPalette, false, false, false)
			blitTile(fgSheet, a.act3FG, 8+ty*2+tx, 76+tx*8, 190+ty*8, singularityPalette, false, false, false)
		}
	}
	for i := 0; i < 4; i++ {
		blitTile(fgSheet, a.act3FG, 12+i, 104+i*12, 194, singularityPalette, false, false, false)
	}
	if err := savePNGScaled(filepath.Join(dir, "hud_and_fg_sheet.png"), fgSheet, 2); err != nil {
		return err
	}

	// 3. Approaching Planet Earth ASIC Stamp Canvas + 6-Stage Zoom Sequence (tiny globe -> massive planet!)
	earthImg := image.NewRGBA(image.Rect(0, 0, 416, 272))
	fillRGBA(earthImg, rgb3ToRGBA(earthOrbitPalette[0]))
	// Left panel: full 256x256 1:1 ASIC Earth stamp map
	sampleEarthASICViewport(earthImg, 8, 8, 256, 256, a.earthStamps, a.earthMap, earthOrbitPalette, 0x0100, 0)
	// Right panels: 6 live 64x64 asic.Viewport affine zoom stages (NoWrap=true, slow planetary rotation!)
	zoomScales := [6]uint16{0x0A00, 0x0600, 0x0400, 0x02A0, 0x01A0, 0x0100}
	zoomAngles := [6]uint8{0, 6, 12, 18, 24, 30}
	for idx := 0; idx < 6; idx++ {
		px := 276 + (idx%2)*68
		py := 16 + (idx/2)*84
		borderCol := rgb3ToRGBA(earthOrbitPalette[13])
		for bx := -1; bx <= 64; bx++ {
			earthImg.SetRGBA(px+bx, py-1, borderCol)
			earthImg.SetRGBA(px+bx, py+64, borderCol)
		}
		for by := -1; by <= 64; by++ {
			earthImg.SetRGBA(px-1, py+by, borderCol)
			earthImg.SetRGBA(px+64, py+by, borderCol)
		}
		sampleEarthASICViewport(earthImg, px, py, 64, 64, a.earthStamps, a.earthMap, earthOrbitPalette, zoomScales[idx], zoomAngles[idx])
	}
	if err := savePNGScaled(filepath.Join(dir, "earth_asic_zoom.png"), earthImg, 2); err != nil {
		return err
	}

	// 4. Stage 2 Earth Orbital vs Stage 2B Diagonal Atmospheric Re-Entry Mockup (with Plane A FG!)
	renderEarthScene := func(pal [16]rgb3, outName string, showReentry bool) error {
		img := image.NewRGBA(image.Rect(0, 0, 320, 224))
		fillRGBA(img, rgb3ToRGBA(pal[0]))
		for y := 0; y < 14; y++ {
			for x := 0; x < 40; x++ {
				if showReentry && y >= 2 && y < 11 {
					if y == 5 || y == 6 {
						blitTile(img, a.act2BG, 16+(y-5)*4+(x&3), x*8, y*8, pal, false, false, false)
					} else if (x+y)%3 == 0 {
						blitTile(img, a.act2BG, 8+(y&1)*2+(x&1), x*8, y*8, pal, false, false, false)
					}
				} else if (x*7+y*13)&15 == 0 && y < 11 {
					blitTile(img, a.act2BG, (x+y)&3, x*8, y*8, pal, false, false, false)
				}
			}
		}
		for c := 0; c < 20; c++ {
			blitTile(img, a.act2BG, 24+c, c*8, 14*8, pal, false, false, false)
			blitTile(img, a.act2BG, 44+c, c*8, 15*8, pal, false, false, false)
			blitTile(img, a.act2BG, 24+c, (39-c)*8, 14*8, pal, true, false, false)
			blitTile(img, a.act2BG, 44+c, (39-c)*8, 15*8, pal, true, false, false)
		}
		for y := 16; y < 28; y++ {
			for x := 0; x < 40; x++ {
				blitTile(img, a.act2BG, 64+((x+y*3)&3), x*8, y*8, pal, false, false, true)
			}
		}
		for r := 0; r < 4; r++ {
			for c := 0; c < 8; c++ {
				blitTile(img, a.act2BG, 68+r*8+c, (5+c)*8, (18+r)*8, pal, false, false, true)
				blitTile(img, a.act2BG, 68+r*8+c, (33-c)*8, (18+r)*8, pal, true, false, true)
			}
		}
		for r := 0; r < 2; r++ {
			for c := 0; c < 8; c++ {
				blitTile(img, a.act2BG, 100+r*8+c, (15+c)*8, (23+r)*8, pal, false, false, true)
				blitTile(img, a.act2BG, 100+r*8+c, (2+c)*8, (25+r)*8, pal, false, false, true)
			}
		}
		blitSprite48x32(img, a.hero, 24, 48, 88, basePalettes[1])
		if showReentry {
			blitColMajorSprite(img, a.fx, 132, 2, 4, 86, 88, basePalettes[3])
			blitColMajorSprite(img, a.enemies, 72, 4, 4, 210, 72, basePalettes[2])
			for ty := 2; ty < 26; ty++ {
				for tx := 0; tx < 40; tx++ {
					if ((tx - ty + 40) % 10) < 2 {
						blitTile(img, a.act2FG, (ty&1)*2+(tx&1), tx*8, ty*8, pal, false, false, false)
					}
				}
			}
			for r := 0; r < 2; r++ {
				for c := 0; c < 4; c++ {
					blitTile(img, a.act2FG, 8+r*4+c, (16+c)*8, (13+r)*8, pal, false, false, false)
					blitTile(img, a.act2FG, 8+r*4+c, (30+c)*8, (21+r)*8, pal, false, false, false)
				}
			}
			for r := 0; r < 2; r++ {
				for c := 0; c < 2; c++ {
					blitTile(img, a.act2FG, 16+r*2+c, (11+c)*8, (4+r)*8, pal, false, false, false)
					blitTile(img, a.act2FG, 20+r*2+c, (28+c)*8, (16+r)*8, pal, false, false, false)
				}
			}
		} else {
			blitColMajorSprite(img, a.enemies, 128, 4, 4, 220, 64, basePalettes[2])
			blitColMajorSprite(img, a.enemies, 144, 4, 4, 260, 104, basePalettes[2])
			blitColMajorSprite(img, a.enemies, 160, 2, 2, 180, 96, basePalettes[2])
			for r := 0; r < 2; r++ {
				for c := 0; c < 4; c++ {
					blitTile(img, a.act2FG, 8+r*4+c, (12+c)*8, (16+r)*8, pal, false, false, false)
				}
			}
		}
		return savePNGScaled(filepath.Join(dir, outName), img, 2)
	}
	if err := renderEarthScene(earthOrbitPalette, "stage2_earth_orbit.png", false); err != nil {
		return err
	}
	if err := renderEarthScene(reentryPalette, "stage2_reentry.png", true); err != nil {
		return err
	}

	// 5. Stage 1A Station Escape (composited WITH Plane A Foreground beams/pillars/cables IN FRONT!)
	st1 := image.NewRGBA(image.Rect(0, 0, 320, 224))
	fillRGBA(st1, rgb3ToRGBA(stationPalette[0]))
	for y := 0; y < 28; y++ {
		for x := 0; x < 40; x++ {
			switch {
			case y == 2:
				blitTile(st1, a.stationBG, 28+(x&1), x*8, y*8, stationPalette, false, false, true)
			case y == 3:
				blitTile(st1, a.stationBG, 8+(x&1), x*8, y*8, stationPalette, false, false, true)
			case y == 25:
				blitTile(st1, a.stationBG, 8+(x&1), x*8, y*8, stationPalette, false, false, true)
			case y >= 26:
				blitTile(st1, a.stationBG, 30+(x&1), x*8, y*8, stationPalette, false, false, true)
			case y >= 4 && y <= 6:
				blitTile(st1, a.stationBG, (x+y)&3, x*8, y*8, stationPalette, false, false, true)
			case y == 14 || y == 15:
				blitTile(st1, a.stationBG, 4+((x+y)&3), x*8, y*8, stationPalette, false, false, false)
			case y >= 22 && y <= 24:
				blitTile(st1, a.stationBG, 12+(x&3), x*8, y*8, stationPalette, false, false, true)
			default:
				if (x*11+y*17)&15 == 0 {
					blitTile(st1, a.spaceBG, (x+y)&3, x*8, y*8, stationPalette, false, false, false)
				}
			}
		}
	}
	for r := 0; r < 2; r++ {
		for c := 0; c < 4; c++ {
			blitTile(st1, a.stationBG, 20+r*4+c, (12+c)*8, (18+r)*8, stationPalette, false, false, true)
		}
	}
	blitTile(st1, a.stationBG, 16, 4*8, 10*8, stationPalette, false, false, true)
	blitTile(st1, a.stationBG, 17, 6*8, 10*8, stationPalette, false, false, true)
	blitSprite48x32(st1, a.hero, 24, 60, 100, basePalettes[1])
	blitColMajorSprite(st1, a.fx, 84, 4, 4, 16, 92, basePalettes[3])
	blitColMajorSprite(st1, a.enemies, 168, 4, 4, 240, 168, basePalettes[2])
	for x := 0; x < 40; x++ {
		blitTile(st1, a.stage1FG, x&1, x*8, 2*8, stationPalette, false, false, false)
		blitTile(st1, a.stage1FG, 2+(x&1), x*8, 27*8, stationPalette, false, false, false)
	}
	for y := 3; y < 27; y++ {
		blitTile(st1, a.stage1FG, 4, 22*8, y*8, stationPalette, false, false, false)
		blitTile(st1, a.stage1FG, 5, 23*8, y*8, stationPalette, false, false, false)
	}
	blitTile(st1, a.stage1FG, 6, 21*8, 3*8, stationPalette, true, false, false)
	blitTile(st1, a.stage1FG, 6, 24*8, 3*8, stationPalette, false, false, false)
	blitTile(st1, a.stage1FG, 6, 21*8, 26*8, stationPalette, true, true, false)
	blitTile(st1, a.stage1FG, 6, 24*8, 26*8, stationPalette, false, true, false)
	blitTile(st1, a.stage1FG, 8, 13*8, 3*8, stationPalette, false, false, false)
	blitTile(st1, a.stage1FG, 9, 13*8, 4*8, stationPalette, false, false, false)
	blitTile(st1, a.stage1FG, 10, 13*8, 5*8, stationPalette, false, false, false)
	blitTile(st1, a.stage1FG, 11, 8*8, 3*8, stationPalette, false, false, false)
	blitTile(st1, a.stage1FG, 12, 34*8, 26*8, stationPalette, false, false, false)
	if err := savePNGScaled(filepath.Join(dir, "stage1_station.png"), st1, 2); err != nil {
		return err
	}

	// 6. Stage 3 Singularity Horizon (seamless 96x96 halo + 64x64 Black Hole + Plane A Gravity FG!)
	st3 := image.NewRGBA(image.Rect(0, 0, 320, 224))
	fillRGBA(st3, rgb3ToRGBA(singularityPalette[0]))
	for y := 0; y < 28; y++ {
		for x := 0; x < 40; x++ {
			if y >= 20 && y <= 21 {
				blitTile(st3, a.voidBG, 8+(y-20)*4+(x&3), x*8, y*8, singularityPalette, false, false, false)
			} else if (x*9+y*13)&7 == 0 {
				blitTile(st3, a.voidBG, (x+y)&7, x*8, y*8, singularityPalette, false, false, false)
			}
		}
	}
	for r := 0; r < 2; r++ {
		for c := 0; c < 6; c++ {
			ti := 24 + r*6 + c
			blitTile(st3, a.voidBG, ti, (20+c)*8, (6+r)*8, singularityPalette, false, false, false)
			blitTile(st3, a.voidBG, ti, (31-c)*8, (6+r)*8, singularityPalette, true, false, false)
			blitTile(st3, a.voidBG, ti, (20+c)*8, (17-r)*8, singularityPalette, false, true, false)
			blitTile(st3, a.voidBG, ti, (31-c)*8, (17-r)*8, singularityPalette, true, true, false)
		}
	}
	for r := 0; r < 4; r++ {
		for c := 0; c < 2; c++ {
			ti := 36 + r*2 + c
			blitTile(st3, a.voidBG, ti, (20+c)*8, (8+r)*8, singularityPalette, false, false, false)
			blitTile(st3, a.voidBG, ti, (31-c)*8, (8+r)*8, singularityPalette, true, false, false)
			blitTile(st3, a.voidBG, ti, (20+c)*8, (15-r)*8, singularityPalette, false, true, false)
			blitTile(st3, a.voidBG, ti, (31-c)*8, (15-r)*8, singularityPalette, true, true, false)
		}
	}
	for r := 0; r < 8; r++ {
		for c := 0; c < 8; c++ {
			blitTile(st3, a.bhFrames, r*8+c, (22+c)*8, (8+r)*8, singularityPalette, false, false, false)
		}
	}
	blitSprite48x32(st3, a.hero, 24, 48, 100, basePalettes[1])
	blitColMajorSprite(st3, a.fx, 52, 2, 4, 150, 64, basePalettes[3])
	blitColMajorSprite(st3, a.fx, 60, 2, 4, 150, 96, basePalettes[3])
	for r := 0; r < 2; r++ {
		for c := 0; c < 2; c++ {
			blitTile(st3, a.act3FG, 4+r*2+c, (11+c)*8, (4+r)*8, singularityPalette, false, false, false)
			blitTile(st3, a.act3FG, 8+r*2+c, (15+c)*8, (22+r)*8, singularityPalette, false, false, false)
			blitTile(st3, a.act3FG, r*2+c, (3+c)*8, (16+r)*8, singularityPalette, false, false, false)
		}
	}
	if err := savePNGScaled(filepath.Join(dir, "stage3_singularity.png"), st3, 2); err != nil {
		return err
	}

	return nil
}
