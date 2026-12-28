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
	"flag"
	"io"
	"strings"

	"github.com/danicat/chibiten/internal/bake"
	"github.com/danicat/chibiten/internal/bake/discpack"
)

func runBake(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "discpack" {
		return runBakeDiscPack(args[1:], stdout, stderr)
	}

	fs := flag.NewFlagSet("bake", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outGo := fs.String("o", "", "output generated Go file path (default assets_gen.go)")
	pkgName := fs.String("pkg", "", "target Go package name override")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	rest := fs.Args()
	if len(rest) != 1 {
		writeln(stderr, "chibiten bake: expected single <manifest.json> path (usage: chibiten bake [-o FILE] [-pkg PKG] <manifest.json> | chibiten bake discpack -o DIR <authoring-dir-or-manifest.json>)")
		return 1
	}

	res, err := bake.BakeFile(rest[0], bake.Options{
		PackageName: *pkgName,
		OutputGo:    *outGo,
	})
	if err != nil {
		writeln(stderr, err)
		return 1
	}

	palSummary := "none"
	if len(res.Summary.PaletteSummaries) > 0 {
		palSummary = strings.Join(res.Summary.PaletteSummaries, ", ")
	}
	writef(stdout, "Baked %s: tiles=%d unique (%d active incl. blank Tile 0), palettes=[%s], scenes=%d, maps=%d, audio=%d\n",
		res.OutputGoPath, res.Summary.UniqueTiles, res.Summary.ActiveTiles, palSummary,
		res.Summary.SceneCount, res.Summary.TilemapCount, res.Summary.AudioCount)
	return 0
}

func runBakeDiscPack(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("bake discpack", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outDir := fs.String("o", "", "output directory for Mega CD CPAK bundles, CPCM banks, and cdda_manifest.json")
	vblankBudget := fs.Int("vblank-budget", discpack.NTSCVBlankDMABudgetBytes, "NTSC active VBlank DMA budget in bytes")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	rest := fs.Args()
	if len(rest) != 1 {
		writeln(stderr, "chibiten bake discpack: expected single <authoring-dir-or-manifest.json> path (usage: chibiten bake discpack -o DIR [-vblank-budget BYTES] <input>)")
		return 1
	}
	if strings.TrimSpace(*outDir) == "" {
		writeln(stderr, "chibiten bake discpack: missing required -o DIR output directory")
		return 1
	}
	if *vblankBudget <= 0 {
		writef(stderr, "chibiten bake discpack: -vblank-budget must be > 0 (got %d)\n", *vblankBudget)
		return 1
	}

	res, err := discpack.Bake(rest[0], *outDir, discpack.Options{
		VBlankDMABudget: *vblankBudget,
	})
	if err != nil {
		writeln(stderr, err)
		return 1
	}

	trackCount := 0
	if res.CDDAManifest != nil {
		trackCount = len(res.CDDAManifest.Tracks)
	}
	writef(stdout, "Baked Mega CD discpack -> %s: stages=%d, sprite_packs=%d, cutscenes=%d, pcm_banks=%d, cdda_tracks=%d\n",
		res.OutputDir, len(res.Stages), len(res.SpritePacks), len(res.Cutscenes), len(res.PCMBanks), trackCount)
	for _, s := range res.Stages {
		writef(stdout, "  stage   %-12s  %7d B  tiles=%d metatiles=%d spawns=%d backdrop=%dx%d\n",
			s.PackName, s.Bytes, s.TileCount, s.MetatileCount, s.SpawnCount, s.BackdropW, s.BackdropH)
	}
	for _, sp := range res.SpritePacks {
		writef(stdout, "  sprite  %-12s  %7d B  sheets=%d tiles=%d frames=%d clips=%d peak_dma=%d B\n",
			sp.PackName, sp.Bytes, sp.SheetCount, sp.TotalTiles, sp.TotalFrames, sp.TotalClips, sp.PeakFrameDMABytes)
	}
	for _, cs := range res.Cutscenes {
		writef(stdout, "  scene   %-12s  %7d B  parts=%d panels=%d shots=%d max_panel_tiles=%d overlay_tiles=%d\n",
			cs.PackName, cs.Bytes, cs.PartCount, cs.PanelCount, cs.ShotCount, cs.MaxPanelTiles, cs.OverlayTileCount)
	}
	for _, pb := range res.PCMBanks {
		writef(stdout, "  pcm     %-12s  %7d B  rate=%d Hz slots=%d\n",
			pb.BankName, pb.Bytes, pb.SampleRate, pb.SlotCount)
	}
	if res.CDDAManifestPath != "" {
		writef(stdout, "  cdda    %-12s  tracks=%d (44100 Hz 16-bit stereo Red Book)\n",
			"cdda_manifest.json", trackCount)
	}
	return 0
}
