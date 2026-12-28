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

// Package discpack compiles Mega CD human-editable authoring directories
// (Tiled 1.10 stage maps, multi-character sprite sheets, declarative 60 Hz
// cutscenes, RF5C164 PCM banks, and Red Book CD-DA WAV tracks) into single-seek
// CPAK bundles, CPCM banks, and validated CD-DA manifests.
package discpack

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/internal/bake"
	"github.com/danicat/chibiten/internal/hal/md"
	"github.com/danicat/chibiten/internal/redbook"
)

// Authoring schema identifiers accepted by the Mega CD disc-pack baker.
const (
	SchemaDiscPackV1     = "chibiten.discpack.v1"
	SchemaStageV1        = "chibiten.stage.v1"
	SchemaSpriteV1       = "chibiten.sprite.v1"
	SchemaCutsceneV1     = "chibiten.cutscene.v1"
	SchemaPCMV1          = "chibiten.pcm.v1"
	SchemaCDDAV1         = "chibiten.cdda.v1"
	SchemaCDDAManifestV1 = "chibiten.cdda_manifest.v1"
)

// Mega Drive / Sega CD NTSC active-display VBlank DMA budget constants.
// Active VBlank transfers share 7,200 bytes/frame with the 80-entry Sprite
// Attribute Table (640 B) and the 28-row cell-level horizontal scroll table (112 B).
const (
	NTSCVBlankDMABudgetBytes       = 7200
	VBlankSATOverheadBytes         = int(md.SATActiveBytes) // 80 sprites * 8 B = 640 B
	VBlankCellHScrollOverheadBytes = md.ScreenCellRows * 4  // 28 cell rows * 2 planes * 2 B = 112 B
	VBlankFixedOverheadBytes       = VBlankSATOverheadBytes + VBlankCellHScrollOverheadBytes
	VBlankAvailableTileDMABytes    = NTSCVBlankDMABudgetBytes - VBlankFixedOverheadBytes
)

// Options configures Mega CD disc-pack compilation.
type Options struct {
	// VBlankDMABudget overrides the NTSC 7,200-byte per-frame DMA ceiling when > 0.
	VBlankDMABudget int
}

func (o Options) vblankBudget() int {
	if o.VBlankDMABudget > 0 {
		return o.VBlankDMABudget
	}
	return NTSCVBlankDMABudgetBytes
}

// DiscPackManifest is the optional top-level project manifest (schema: "chibiten.discpack.v1").
type DiscPackManifest struct {
	Schema      string                 `json:"schema"`
	Stages      []string               `json:"stages,omitempty"`
	SpritePacks []SpritePackBundleSpec `json:"sprite_packs,omitempty"`
	Cutscenes   []string               `json:"cutscenes,omitempty"`
	PCMBanks    []string               `json:"pcm_banks,omitempty"`
	CDDA        string                 `json:"cdda,omitempty"`
	CDDATracks  []CDDATrackSpec        `json:"cdda_tracks,omitempty"`
}

// SpritePackBundleSpec groups one or more *.sprite.json sheets into a single CPAK bundle.
type SpritePackBundleSpec struct {
	PackName string   `json:"pack_name"`
	Sprites  []string `json:"sprites"`
}

// CDDASpec is the optional standalone Red Book track list (schema: "chibiten.cdda.v1").
type CDDASpec struct {
	Schema string          `json:"schema"`
	Tracks []CDDATrackSpec `json:"tracks"`
}

// CDDATrackSpec declares one Red Book CD-DA WAV track (Track 02..99).
type CDDATrackSpec struct {
	Track int    `json:"track,omitempty"`
	ID    string `json:"id,omitempty"`
	WAV   string `json:"wav"`
	Loop  bool   `json:"loop,omitempty"`
}

// CDDAManifest is the validated ISO/CUE-ready Red Book WAV manifest emitted as cdda_manifest.json.
type CDDAManifest struct {
	Schema        string              `json:"schema"`
	SampleRate    uint32              `json:"sample_rate"`
	BitsPerSample uint16              `json:"bits_per_sample"`
	Channels      uint16              `json:"channels"`
	FrameBytes    int                 `json:"frame_bytes"`
	AudioTracks   []string            `json:"audio_tracks"`
	Tracks        []CDDAManifestTrack `json:"tracks"`
}

// CDDAManifestTrack describes one validated 44.1 kHz 16-bit stereo Red Book WAV track.
type CDDAManifestTrack struct {
	Track        int    `json:"track"`
	ID           string `json:"id"`
	WAVPath      string `json:"wav_path"`
	Loop         bool   `json:"loop"`
	DataBytes    int    `json:"data_bytes"`
	SampleFrames int    `json:"sample_frames"`
	CDSectors    int    `json:"cd_sectors"`
	DurationMS   int    `json:"duration_ms"`
}

// Result summarizes every Mega CD binary artifact produced by Bake.
type Result struct {
	OutputDir        string
	Stages           []BakedStagePack
	SpritePacks      []BakedSpritePack
	Cutscenes        []BakedCutscenePack
	PCMBanks         []BakedPCMBank
	CDDAManifest     *CDDAManifest
	CDDAManifestPath string
}

// BakedStagePack reports metadata for one emitted Stage CPAK bundle.
type BakedStagePack struct {
	ID            string
	PackName      string
	OutputPath    string
	Bytes         int
	TileCount     int
	MetatileCount int
	SpawnCount    int
	BackdropW     int
	BackdropH     int
}

// BakedSpritePack reports metadata for one emitted Sprite CPAK bundle.
type BakedSpritePack struct {
	PackName          string
	OutputPath        string
	Bytes             int
	SheetCount        int
	TotalTiles        int
	TotalFrames       int
	TotalClips        int
	PeakFrameDMABytes int
}

// BakedCutscenePack reports metadata for one emitted Cutscene CPAK bundle.
type BakedCutscenePack struct {
	ID               string
	PackName         string
	OutputPath       string
	Bytes            int
	PartCount        int
	PanelCount       int
	ShotCount        int
	MaxPanelTiles    int
	OverlayTileCount int
}

// BakedPCMBank reports metadata for one emitted RF5C164 CPCM sound bank.
type BakedPCMBank struct {
	BankName   string
	OutputPath string
	Bytes      int
	SampleRate uint32
	SlotCount  int
	SlotNames  []string
}

type discPaletteFile struct {
	Backdrop string            `json:"backdrop,omitempty"`
	Palettes []discPaletteSpec `json:"palettes"`
}

type discPaletteSpec struct {
	Slot                *int     `json:"slot,omitempty"`
	Name                string   `json:"name,omitempty"`
	Backdrop            string   `json:"backdrop,omitempty"`
	IncludesTransparent bool     `json:"includes_transparent,omitempty"`
	Colors              []string `json:"colors"`
}

type cddaRegistry struct {
	byTrack map[int]CDDAManifestTrack
	byPath  map[string]int
	next    int
}

func newCDDARegistry() *cddaRegistry {
	return &cddaRegistry{
		byTrack: make(map[int]CDDAManifestTrack),
		byPath:  make(map[string]int),
		next:    2,
	}
}

func (r *cddaRegistry) register(track int, id, wavPath string, loop bool) (int, error) {
	if strings.TrimSpace(wavPath) == "" {
		return 0, fmt.Errorf("bake discpack: empty Red Book WAV path for track %q", id)
	}
	absPath, err := filepath.Abs(wavPath)
	if err != nil {
		return 0, fmt.Errorf("bake discpack: resolve Red Book WAV path %q: %w", wavPath, err)
	}
	wavInfo, _, err := redbook.ValidateWAVFile(absPath)
	if err != nil {
		return 0, fmt.Errorf("bake discpack: %w", err)
	}

	if existingTrack, seen := r.byPath[absPath]; seen {
		if track != 0 && track != existingTrack {
			return 0, fmt.Errorf("bake discpack: Red Book WAV %q assigned conflicting track numbers %d and %d", wavPath, existingTrack, track)
		}
		return existingTrack, nil
	}

	assigned := track
	if assigned == 0 {
		for {
			if _, used := r.byTrack[r.next]; !used {
				assigned = r.next
				r.next++
				break
			}
			r.next++
		}
	}
	if assigned < 2 || assigned > 99 {
		return 0, fmt.Errorf("bake discpack: Red Book CD-DA track number %d for %q must be in 2..99 (Track 01 is ISO-9660 data)", assigned, wavPath)
	}
	if prev, dup := r.byTrack[assigned]; dup {
		return 0, fmt.Errorf("bake discpack: duplicate Red Book CD-DA track %02d (%q and %q)", assigned, prev.WAVPath, absPath)
	}
	if strings.TrimSpace(id) == "" {
		id = strings.TrimSuffix(filepath.Base(absPath), filepath.Ext(absPath))
	}

	r.byTrack[assigned] = CDDAManifestTrack{
		Track:        assigned,
		ID:           id,
		WAVPath:      absPath,
		Loop:         loop,
		DataBytes:    wavInfo.DataBytes,
		SampleFrames: wavInfo.SampleFrames,
		CDSectors:    wavInfo.CDSectors,
		DurationMS:   wavInfo.DurationMS,
	}
	r.byPath[absPath] = assigned
	return assigned, nil
}

func (r *cddaRegistry) buildManifest(baseDir string) *CDDAManifest {
	if len(r.byTrack) == 0 {
		return nil
	}
	nums := make([]int, 0, len(r.byTrack))
	for n := range r.byTrack {
		nums = append(nums, n)
	}
	sort.Ints(nums)

	m := &CDDAManifest{
		Schema:        SchemaCDDAManifestV1,
		SampleRate:    redbook.SampleRate,
		BitsPerSample: redbook.BitsPerSample,
		Channels:      redbook.Channels,
		FrameBytes:    redbook.FrameBytes,
		AudioTracks:   make([]string, 0, len(nums)),
		Tracks:        make([]CDDAManifestTrack, 0, len(nums)),
	}
	absBase := ""
	if baseDir != "" {
		if ab, err := filepath.Abs(baseDir); err == nil {
			absBase = ab
		}
	}
	for _, n := range nums {
		tr := r.byTrack[n]
		if absBase != "" {
			if rel, err := filepath.Rel(absBase, tr.WAVPath); err == nil && !strings.HasPrefix(rel, "..") {
				tr.WAVPath = filepath.ToSlash(rel)
			}
		}
		m.AudioTracks = append(m.AudioTracks, tr.WAVPath)
		m.Tracks = append(m.Tracks, tr)
	}
	return m
}

// ValidateISO83OutputName verifies that name is a strict uppercase ISO-9660
// Level 1 8.3 root filename (no leading slash, no version suffix, no lowercase).
func ValidateISO83OutputName(name string) error {
	if name == "" {
		return fmt.Errorf("bake discpack: empty ISO-9660 8.3 output filename")
	}
	if strings.ContainsAny(name, `/\;`) {
		return fmt.Errorf("bake discpack: invalid ISO-9660 8.3 output filename %q (must be root-only without '/', '\\', or ';')", name)
	}
	if name != strings.ToUpper(name) {
		return fmt.Errorf("bake discpack: ISO-9660 8.3 output filename %q must be uppercase (e.g. %q)", name, strings.ToUpper(name))
	}
	if !disc.IsValidISO83Name(name) {
		return fmt.Errorf("bake discpack: invalid ISO-9660 8.3 output filename %q (want 1..8 base + optional 1..3 ext using A-Z, 0-9, '_')", name)
	}
	return nil
}

// CheckVBlankDMABudget enforces the NTSC 7.2 KB active VBlank DMA ceiling,
// explicitly accounting for the 80-entry SAT (640 B) and 28-row cell HScroll (112 B).
func CheckVBlankDMABudget(label string, payloadBytes, budgetBytes int) error {
	if budgetBytes <= VBlankFixedOverheadBytes {
		return fmt.Errorf("bake discpack: VBlank DMA budget %d B is smaller than fixed SAT+HScroll overhead (%d B)", budgetBytes, VBlankFixedOverheadBytes)
	}
	total := payloadBytes + VBlankFixedOverheadBytes
	if total > budgetBytes {
		return fmt.Errorf(
			"bake discpack: %s requires %d B tile DMA + %d B fixed VBlank overhead (%d B 80-sprite SAT + %d B cell HScroll) = %d B, exceeding %d B NTSC VBlank DMA budget (available for tiles: %d B)",
			label, payloadBytes, VBlankFixedOverheadBytes, VBlankSATOverheadBytes, VBlankCellHScrollOverheadBytes,
			total, budgetBytes, budgetBytes-VBlankFixedOverheadBytes,
		)
	}
	return nil
}

// Bake compiles a Mega CD authoring directory, discpack.json manifest,
// or single authoring JSON file into CPAK bundles, RF5C164 CPCM banks, and a
// validated Red Book CD-DA WAV manifest inside outDir.
func Bake(inputPath, outDir string, opts Options) (*Result, error) {
	if strings.TrimSpace(inputPath) == "" {
		return nil, fmt.Errorf("bake discpack: input path is required")
	}
	if strings.TrimSpace(outDir) == "" {
		return nil, fmt.Errorf("bake discpack: output directory (-o) is required")
	}

	plan, rootDir, err := discoverDiscPackPlan(inputPath)
	if err != nil {
		return nil, err
	}
	if len(plan.stages) == 0 && len(plan.spritePacks) == 0 && len(plan.cutscenes) == 0 && len(plan.pcmBanks) == 0 && len(plan.cddaTracks) == 0 {
		return nil, fmt.Errorf("bake discpack: no authoring manifests found in %q (expected schemas %q, %q, %q, %q, or %q)",
			inputPath, SchemaStageV1, SchemaSpriteV1, SchemaCutsceneV1, SchemaPCMV1, SchemaCDDAV1)
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, fmt.Errorf("bake discpack: create output dir %q: %w", outDir, err)
	}

	res := &Result{OutputDir: outDir}
	cdda := newCDDARegistry()
	seenOut := make(map[string]string)
	claimOutput := func(filename, source string) (string, error) {
		if err := ValidateISO83OutputName(filename); err != nil {
			return "", fmt.Errorf("%s: %w", source, err)
		}
		if prev, dup := seenOut[filename]; dup {
			return "", fmt.Errorf("bake discpack: duplicate ISO-9660 output filename %q (produced by %q and %q)", filename, prev, source)
		}
		seenOut[filename] = source
		return filepath.Join(outDir, filename), nil
	}

	// Register explicit CD-DA tracks first so stage/cutscene WAV references match assigned track numbers.
	for _, tr := range plan.cddaTracks {
		if _, err := cdda.register(tr.Track, tr.ID, tr.WAV, tr.Loop); err != nil {
			return nil, err
		}
	}

	budget := opts.vblankBudget()

	for _, stPath := range plan.stages {
		baked, err := bakeStageDiscPack(stPath, claimOutput, cdda, budget)
		if err != nil {
			return nil, err
		}
		res.Stages = append(res.Stages, baked)
	}

	for _, spBundle := range plan.spritePacks {
		baked, err := bakeSpriteDiscPack(spBundle, claimOutput, budget)
		if err != nil {
			return nil, err
		}
		res.SpritePacks = append(res.SpritePacks, baked)
	}

	for _, cutPath := range plan.cutscenes {
		baked, err := bakeCutsceneDiscPack(cutPath, claimOutput, cdda, budget)
		if err != nil {
			return nil, err
		}
		res.Cutscenes = append(res.Cutscenes, baked)
	}

	for _, pcmPath := range plan.pcmBanks {
		baked, err := bakePCMDiscBank(pcmPath, claimOutput)
		if err != nil {
			return nil, err
		}
		res.PCMBanks = append(res.PCMBanks, baked)
	}

	if manifest := cdda.buildManifest(rootDir); manifest != nil {
		raw, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("bake discpack: encode cdda_manifest.json: %w", err)
		}
		raw = append(raw, '\n')
		mPath := filepath.Join(outDir, "cdda_manifest.json")
		if err := os.WriteFile(mPath, raw, 0o644); err != nil {
			return nil, fmt.Errorf("bake discpack: write %q: %w", mPath, err)
		}
		res.CDDAManifest = manifest
		res.CDDAManifestPath = mPath
	}

	return res, nil
}

type discPackPlan struct {
	stages      []string
	spritePacks []SpritePackBundleSpec
	cutscenes   []string
	pcmBanks    []string
	cddaTracks  []CDDATrackSpec
}

func discoverDiscPackPlan(inputPath string) (*discPackPlan, string, error) {
	info, err := os.Stat(inputPath)
	if err != nil {
		return nil, "", fmt.Errorf("bake discpack: stat %q: %w", inputPath, err)
	}
	if !info.IsDir() {
		return discoverSingleFilePlan(inputPath)
	}

	// If <dir>/discpack.json exists, treat it as the authoritative manifest.
	topManifest := filepath.Join(inputPath, "discpack.json")
	if st, err := os.Stat(topManifest); err == nil && !st.IsDir() {
		return discoverSingleFilePlan(topManifest)
	}

	plan := &discPackPlan{}
	spritesByPack := make(map[string][]string)

	var jsonFiles []string
	err = filepath.WalkDir(inputPath, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if strings.EqualFold(filepath.Ext(p), ".json") {
			jsonFiles = append(jsonFiles, p)
		}
		return nil
	})
	if err != nil {
		return nil, "", fmt.Errorf("bake discpack: scan %q: %w", inputPath, err)
	}
	sort.Strings(jsonFiles)

	for _, path := range jsonFiles {
		schema, err := peekJSONSchema(path)
		if err != nil {
			return nil, "", fmt.Errorf("bake discpack: invalid JSON in %q: %w", path, err)
		}
		if schema == "" {
			continue
		}
		switch schema {
		case SchemaStageV1:
			plan.stages = append(plan.stages, path)
		case SchemaSpriteV1:
			packName, err := peekSpritePackName(path)
			if err != nil {
				return nil, "", err
			}
			spritesByPack[packName] = append(spritesByPack[packName], path)
		case SchemaCutsceneV1:
			plan.cutscenes = append(plan.cutscenes, path)
		case SchemaPCMV1:
			plan.pcmBanks = append(plan.pcmBanks, path)
		case SchemaCDDAV1:
			tracks, err := loadCDDAFile(path)
			if err != nil {
				return nil, "", err
			}
			plan.cddaTracks = append(plan.cddaTracks, tracks...)
		}
	}

	packNames := make([]string, 0, len(spritesByPack))
	for k := range spritesByPack {
		packNames = append(packNames, k)
	}
	sort.Strings(packNames)
	for _, pn := range packNames {
		list := spritesByPack[pn]
		sort.Strings(list)
		plan.spritePacks = append(plan.spritePacks, SpritePackBundleSpec{
			PackName: pn,
			Sprites:  list,
		})
	}
	return plan, inputPath, nil
}

func discoverSingleFilePlan(filePath string) (*discPackPlan, string, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, "", fmt.Errorf("bake discpack: read %q: %w", filePath, err)
	}
	var probe struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, "", fmt.Errorf("bake discpack: parse JSON %q: %w", filePath, err)
	}
	baseDir := filepath.Dir(filePath)
	plan := &discPackPlan{}

	switch probe.Schema {
	case SchemaDiscPackV1:
		var m DiscPackManifest
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, "", fmt.Errorf("bake discpack: parse %q: %w", filePath, err)
		}
		for _, p := range m.Stages {
			plan.stages = append(plan.stages, resolveRelPath(baseDir, p))
		}
		for _, sp := range m.SpritePacks {
			bundle := SpritePackBundleSpec{
				PackName: sp.PackName,
				Sprites:  make([]string, 0, len(sp.Sprites)),
			}
			for _, p := range sp.Sprites {
				bundle.Sprites = append(bundle.Sprites, resolveRelPath(baseDir, p))
			}
			plan.spritePacks = append(plan.spritePacks, bundle)
		}
		for _, p := range m.Cutscenes {
			plan.cutscenes = append(plan.cutscenes, resolveRelPath(baseDir, p))
		}
		for _, p := range m.PCMBanks {
			plan.pcmBanks = append(plan.pcmBanks, resolveRelPath(baseDir, p))
		}
		if strings.TrimSpace(m.CDDA) != "" {
			tracks, err := loadCDDAFile(resolveRelPath(baseDir, m.CDDA))
			if err != nil {
				return nil, "", err
			}
			plan.cddaTracks = append(plan.cddaTracks, tracks...)
		}
		for _, tr := range m.CDDATracks {
			tr.WAV = resolveRelPath(baseDir, tr.WAV)
			plan.cddaTracks = append(plan.cddaTracks, tr)
		}
		return plan, baseDir, nil

	case SchemaStageV1:
		plan.stages = []string{filePath}
		return plan, baseDir, nil

	case SchemaSpriteV1:
		packName, err := peekSpritePackName(filePath)
		if err != nil {
			return nil, "", err
		}
		plan.spritePacks = []SpritePackBundleSpec{{
			PackName: packName,
			Sprites:  []string{filePath},
		}}
		return plan, baseDir, nil

	case SchemaCutsceneV1:
		plan.cutscenes = []string{filePath}
		return plan, baseDir, nil

	case SchemaPCMV1:
		plan.pcmBanks = []string{filePath}
		return plan, baseDir, nil

	case SchemaCDDAV1:
		tracks, err := loadCDDAFile(filePath)
		if err != nil {
			return nil, "", err
		}
		plan.cddaTracks = tracks
		return plan, baseDir, nil

	default:
		return nil, "", fmt.Errorf("bake discpack: %q has unsupported schema %q", filePath, probe.Schema)
	}
}

func peekJSONSchema(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var probe struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		// Allow top-level JSON arrays (e.g. standalone palettes.json array) while
		// still failing fast on invalid JSON syntax.
		var arr []json.RawMessage
		if arrErr := json.Unmarshal(raw, &arr); arrErr == nil {
			return "", nil
		}
		return "", err
	}
	return probe.Schema, nil
}

func loadCDDAFile(path string) ([]CDDATrackSpec, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("bake discpack: read CD-DA manifest %q: %w", path, err)
	}
	var spec CDDASpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return nil, fmt.Errorf("bake discpack: parse CD-DA manifest %q: %w", path, err)
	}
	if spec.Schema != "" && spec.Schema != SchemaCDDAV1 {
		return nil, fmt.Errorf("bake discpack: %q has schema %q, want %q", path, spec.Schema, SchemaCDDAV1)
	}
	dir := filepath.Dir(path)
	out := make([]CDDATrackSpec, 0, len(spec.Tracks))
	for _, tr := range spec.Tracks {
		tr.WAV = resolveRelPath(dir, tr.WAV)
		out = append(out, tr)
	}
	return out, nil
}

func resolveRelPath(baseDir, p string) string {
	p = strings.TrimSpace(p)
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(baseDir, p)
}

func loadOrBuildPaletteSlots(dir, palettesFile string, inline []discPaletteSpec, label string) ([md.CRAMPalettes]*bake.BakedPalette, error) {
	if strings.TrimSpace(palettesFile) != "" && len(inline) > 0 {
		return [md.CRAMPalettes]*bake.BakedPalette{}, fmt.Errorf("bake discpack: %s specifies both palettes file and inline palette_specs", label)
	}
	switch {
	case strings.TrimSpace(palettesFile) != "":
		return loadDiscPaletteSet(resolveRelPath(dir, palettesFile))
	case len(inline) > 0:
		return buildDiscPaletteSlots(inline, "", label)
	default:
		return buildDiscPaletteSlots(nil, "", label)
	}
}

func loadDiscPaletteSet(path string) ([md.CRAMPalettes]*bake.BakedPalette, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return [md.CRAMPalettes]*bake.BakedPalette{}, fmt.Errorf("bake discpack: read palettes %q: %w", path, err)
	}
	return parseDiscPaletteSetBytes(raw, path)
}

func parseDiscPaletteSetBytes(raw []byte, label string) ([md.CRAMPalettes]*bake.BakedPalette, error) {
	trimmed := strings.TrimSpace(string(raw))
	var specs []discPaletteSpec
	var globalBackdrop string
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal(raw, &specs); err != nil {
			return [md.CRAMPalettes]*bake.BakedPalette{}, fmt.Errorf("bake discpack: parse palettes %q: %w", label, err)
		}
	} else {
		var pf discPaletteFile
		if err := json.Unmarshal(raw, &pf); err != nil {
			return [md.CRAMPalettes]*bake.BakedPalette{}, fmt.Errorf("bake discpack: parse palettes %q: %w", label, err)
		}
		globalBackdrop = pf.Backdrop
		specs = pf.Palettes
	}
	return buildDiscPaletteSlots(specs, globalBackdrop, label)
}

func buildDiscPaletteSlots(specs []discPaletteSpec, globalBackdrop, label string) ([md.CRAMPalettes]*bake.BakedPalette, error) {
	var slots [md.CRAMPalettes]*bake.BakedPalette
	if len(specs) > md.CRAMPalettes {
		return slots, fmt.Errorf("bake discpack: %s defines %d palettes, exceeding Mega Drive 4-palette CRAM limit", label, len(specs))
	}

	nextAutoSlot := 0
	for i, sp := range specs {
		slotIdx := nextAutoSlot
		if sp.Slot != nil {
			slotIdx = *sp.Slot
		} else {
			for slotIdx < md.CRAMPalettes && slots[slotIdx] != nil {
				slotIdx++
			}
		}
		if slotIdx < 0 || slotIdx >= md.CRAMPalettes {
			return slots, fmt.Errorf("bake discpack: %s palette[%d] slot %d out of range 0..3 (max 4 CRAM palettes)", label, i, slotIdx)
		}
		if slots[slotIdx] != nil {
			return slots, fmt.Errorf("bake discpack: %s defines duplicate CRAM palette slot %d", label, slotIdx)
		}
		pal, err := buildSingleDiscPalette(sp, uint8(slotIdx), globalBackdrop, label)
		if err != nil {
			return slots, err
		}
		slots[slotIdx] = pal
		nextAutoSlot = slotIdx + 1
	}

	for s := 0; s < md.CRAMPalettes; s++ {
		if slots[s] == nil {
			slots[s] = bake.NewBakedPalette(fmt.Sprintf("slot_%d", s), uint8(s), false)
		}
	}
	return slots, nil
}

func buildSingleDiscPalette(sp discPaletteSpec, slot uint8, globalBackdrop, label string) (*bake.BakedPalette, error) {
	name := sp.Name
	if name == "" {
		name = fmt.Sprintf("slot_%d", slot)
	}

	pal := bake.NewBakedPalette(name, slot, len(sp.Colors) > 0)

	opaqueColors := sp.Colors
	if sp.IncludesTransparent {
		if strings.TrimSpace(sp.Backdrop) != "" {
			return nil, fmt.Errorf("bake discpack: %s palette %q (slot %d) cannot set both backdrop and includes_transparent", label, name, slot)
		}
		if len(sp.Colors) > md.ColorsPerPalette {
			return nil, fmt.Errorf("bake discpack: %s palette %q (slot %d) defines %d colors, exceeding 16-color RGB333 CRAM slot limit",
				label, name, slot, len(sp.Colors))
		}
		if len(sp.Colors) > 0 {
			c0, err := bake.ParseManifestColor(sp.Colors[0])
			if err != nil {
				return nil, fmt.Errorf("bake discpack: %s palette %q color[0] %q: %w", label, name, sp.Colors[0], err)
			}
			bake.SetPaletteColor(pal, 0, c0)
			opaqueColors = sp.Colors[1:]
		}
	} else {
		if len(sp.Colors) > bake.MaxOpaqueColorsPerPalette {
			return nil, fmt.Errorf("bake discpack: %s palette %q (slot %d) defines %d opaque colors, exceeding %d (index 0 is transparent; set includes_transparent: true to supply 16 entries including index 0)",
				label, name, slot, len(sp.Colors), bake.MaxOpaqueColorsPerPalette)
		}
		bdStr := strings.TrimSpace(sp.Backdrop)
		if bdStr == "" {
			bdStr = strings.TrimSpace(globalBackdrop)
		}
		if bdStr != "" {
			c, err := bake.ParseManifestColor(bdStr)
			if err != nil {
				return nil, fmt.Errorf("bake discpack: %s palette %q backdrop %q: %w", label, name, bdStr, err)
			}
			bake.SetPaletteColor(pal, 0, c)
		}
	}

	for i, cs := range opaqueColors {
		c, err := bake.ParseManifestColor(cs)
		if err != nil {
			return nil, fmt.Errorf("bake discpack: %s palette %q color[%d] %q: %w", label, name, i, cs, err)
		}
		bake.SetPaletteColor(pal, uint8(i+1), c)
	}
	return pal, nil
}

func encodeFourPalettesBE(slots [md.CRAMPalettes]*bake.BakedPalette) []byte {
	out := make([]byte, disc.StagePalettesBytes)
	for s := 0; s < md.CRAMPalettes; s++ {
		if slots[s] == nil {
			continue
		}
		for c := 0; c < md.ColorsPerPalette; c++ {
			off := (s*md.ColorsPerPalette + c) * 2
			binary.BigEndian.PutUint16(out[off:off+2], slots[s].Colors[c])
		}
	}
	return out
}

func encodeSinglePaletteBE(pal *bake.BakedPalette) []byte {
	out := make([]byte, disc.SpritePaletteBytes)
	if pal == nil {
		return out
	}
	for c := 0; c < md.ColorsPerPalette; c++ {
		binary.BigEndian.PutUint16(out[c*2:c*2+2], pal.Colors[c])
	}
	return out
}

func checkUint16(label string, v int) (uint16, error) {
	if v < 0 || v > 0xFFFF {
		return 0, fmt.Errorf("bake discpack: %s (%d) out of uint16 range 0..65535", label, v)
	}
	return uint16(v), nil
}

func checkInt16(label string, v int) (int16, error) {
	if v < math.MinInt16 || v > math.MaxInt16 {
		return 0, fmt.Errorf("bake discpack: %s (%d) out of int16 range %d..%d", label, v, math.MinInt16, math.MaxInt16)
	}
	return int16(v), nil
}

func checkInt16Float(label string, v float64) (int16, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("bake discpack: %s (%v) must be a finite number", label, v)
	}
	r := math.Round(v)
	if r < math.MinInt16 || r > math.MaxInt16 {
		return 0, fmt.Errorf("bake discpack: %s (%v) out of int16 range %d..%d", label, v, math.MinInt16, math.MaxInt16)
	}
	return int16(r), nil
}

func checkUint16Float(label string, v float64) (uint16, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("bake discpack: %s (%v) must be a finite number", label, v)
	}
	r := math.Round(v)
	if r < 0 || r > math.MaxUint16 {
		return 0, fmt.Errorf("bake discpack: %s (%v) out of uint16 range 0..65535", label, v)
	}
	return uint16(r), nil
}

func validateAudioTrackField(label string, track int) error {
	if track == 1 {
		return fmt.Errorf("bake discpack: %s track 1 is reserved for ISO-9660 Mode 1 data (CD-DA tracks must be 0/unset or 2..99)", label)
	}
	if track < 0 || track > 99 {
		return fmt.Errorf("bake discpack: %s track %d out of range 0 or 2..99", label, track)
	}
	return nil
}

func writeFixedASCII8(dst []byte, name string) {
	upper := strings.ToUpper(strings.TrimSpace(name))
	for i := 0; i < len(dst) && i < len(upper); i++ {
		dst[i] = upper[i]
	}
}
