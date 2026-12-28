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

package disc

// Stage CPAK entry names and big-endian binary layout constants.
const (
	StageEntryHeader      = "STGHDR"
	StageEntryPalettes    = "PAL"
	StageEntryTiles       = "TILES"
	StageEntryMetatiles   = "META"
	StageEntryCollision   = "COLL"
	StageEntryMap         = "MAP"
	StageEntrySpawns      = "SPAWNS"
	StageEntryBackdropMap = "BGMAP"
	StageEntryParallax    = "PRLX"

	StagePackMagic        = "STG1"
	StagePackVersion      = uint16(1)
	StageHeaderSize       = 28
	StagePalettesBytes    = 4 * 16 * 2 // 128 bytes (4 CRAM palettes x 16 BGR333 words)
	StageMetatileBytes    = 8          // 4 VDP cell words: [TL, TR, BL, BR]
	StageSpawnRecordSize  = 16
	StageParallaxBandSize = 8

	StageFlagHasBackdrop      uint8 = 1 << 0
	StageFlagBackdropPriority uint8 = 1 << 1
	StageFlagMap16Bit         uint8 = 1 << 2
)

// Sprite CPAK entry names and big-endian binary layout constants.
const (
	SpriteEntryHeader   = "SPRHDR"
	SpriteEntryPalettes = "PALS"
	SpriteEntryTiles    = "TILES"
	SpriteEntryFrames   = "FRAMES"
	SpriteEntryParts    = "PARTS"
	SpriteEntryClips    = "CLIPS"
	SpriteEntrySteps    = "STEPS"

	SpritePackMagic       = "SPR1"
	SpritePackVersion     = uint16(1)
	SpriteHeaderSize      = 16
	SpriteSheetRecordSize = 32
	SpritePaletteBytes    = 16 * 2 // 32 bytes per sheet palette
	SpriteFrameRecordSize = 24
	SpritePartRecordSize  = 8
	SpriteClipRecordSize  = 16
	SpriteStepRecordSize  = 4

	SpriteFrameFlagSmear uint8 = 1 << 0
	SpritePartFlagHFlip  uint8 = 1 << 0
	SpritePartFlagVFlip  uint8 = 1 << 1
	SpritePartFlagPrio   uint8 = 1 << 2
	SpriteClipFlagLoop   uint8 = 1 << 0
	SpriteStepFlagSmear  uint8 = 1 << 0
)

// Cutscene CPAK entry names, big-endian layout constants, and transition FX codes.
const (
	CutsceneEntryHeader        = "CUTHDR"
	CutsceneEntryParts         = "PARTS"
	CutsceneEntryPanels        = "PANELS"
	CutsceneEntryPalettes      = "PALS"
	CutsceneEntryPanelTiles    = "PTILES"
	CutsceneEntryPanelMaps     = "PMAPS"
	CutsceneEntryOverlayTiles  = "OVLTILES"
	CutsceneEntryOverlayMaps   = "OVLMAPS"
	CutsceneEntryOverlaySheets = "OVLSHTS"
	CutsceneEntryShots         = "SHOTS"
	CutsceneEntryOverlayCues   = "OVLCUES"
	CutsceneEntrySubtitles     = "SUBS"
	CutsceneEntrySubtitleText  = "SUBTXT"
	CutsceneEntrySplits        = "SPLITS"

	CutscenePackMagic              = "CUT1"
	CutscenePackVersion            = uint16(1)
	CutsceneHeaderSize             = 24
	CutscenePartRecordSize         = 32
	CutscenePanelRecordSize        = 16
	CutsceneOverlaySheetRecordSize = 16
	CutscenePaletteSetBytes        = 4 * 16 * 2 // 128 bytes (4 CRAM palettes x 16 BGR333 words)
	CutsceneShotRecordSize         = 28
	CutsceneOverlayCueSize         = 16
	CutsceneSubtitleSize           = 12
	CutsceneSplitRecordSize        = 16
	CutsceneMaxPanelTiles          = 1088 // PlaneSize64x64 1,344 usable VRAM tiles minus 256 font/overlay tiles

	CutsceneShotFlagActiveDMA uint8 = 1 << 0

	CutsceneFXNone    uint8 = 0
	CutsceneFXFadeIn  uint8 = 1
	CutsceneFXFadeOut uint8 = 2
	CutsceneFXFlash   uint8 = 3
	CutsceneFXWipe    uint8 = 4
	CutsceneFXShake   uint8 = 5
	CutsceneFXASICRot uint8 = 6
)

// StageHeader holds decoded metadata from a Stage CPAK STGHDR entry.
type StageHeader struct {
	WidthBlocks       uint16
	HeightBlocks      uint16
	MetatileCount     uint16
	TileCount         uint16
	SpawnCount        uint16
	BackdropW         uint16
	BackdropH         uint16
	ParallaxBandCount uint16
	StageTrack        uint8
	BossTrack         uint8
	FGPalSlot         uint8
	BGPalSlot         uint8
	BackdropPalSlot   uint8
	Flags             uint8
}

// StageSpawn describes one entity or trigger placement decoded from SPAWNS.
type StageSpawn struct {
	Kind       uint8
	Flags      uint8
	X          int16
	Y          int16
	Width      uint16
	Height     uint16
	Param      uint16
	PatrolMinX int16
	PatrolMaxX int16
}

// StageParallaxBand describes one cell-row horizontal scroll parallax band from PRLX.
type StageParallaxBand struct {
	RowStart  uint8
	RowEnd    uint8
	RatioNum  int16
	RatioDen  int16
	AutoSpeed int16
}

// StagePackView is a zero-copy, zero-WRAM reader over a baked Stage CPAK bundle.
type StagePackView struct {
	hdr      StageHeader
	palettes string
	tiles    string
	meta     string
	coll     string
	levelMap string
	spawns   string
	bgMap    string
	parallax string
}

// OpenStagePack validates a Stage CPAK bundle and returns a zero-copy StagePackView.
func OpenStagePack(data string) (StagePackView, error) {
	pv, err := OpenPack(data)
	if err != nil {
		return StagePackView{}, err
	}
	hdrRaw, ok := pv.Lookup(StageEntryHeader)
	if !ok || len(hdrRaw) < StageHeaderSize {
		return StagePackView{}, ErrInvalidPack
	}
	if hdrRaw[0] != 'S' || hdrRaw[1] != 'T' || hdrRaw[2] != 'G' || hdrRaw[3] != '1' {
		return StagePackView{}, ErrInvalidPack
	}
	if readBE16(hdrRaw, 4) != StagePackVersion {
		return StagePackView{}, ErrPackVersion
	}
	hdr := StageHeader{
		WidthBlocks:       readBE16(hdrRaw, 6),
		HeightBlocks:      readBE16(hdrRaw, 8),
		MetatileCount:     readBE16(hdrRaw, 10),
		TileCount:         readBE16(hdrRaw, 12),
		SpawnCount:        readBE16(hdrRaw, 14),
		BackdropW:         readBE16(hdrRaw, 16),
		BackdropH:         readBE16(hdrRaw, 18),
		ParallaxBandCount: readBE16(hdrRaw, 20),
		StageTrack:        hdrRaw[22],
		BossTrack:         hdrRaw[23],
		FGPalSlot:         hdrRaw[24],
		BGPalSlot:         hdrRaw[25],
		BackdropPalSlot:   hdrRaw[26],
		Flags:             hdrRaw[27],
	}

	pal, ok := pv.Lookup(StageEntryPalettes)
	if !ok || len(pal) < StagePalettesBytes {
		return StagePackView{}, ErrInvalidPack
	}
	tiles, ok := pv.Lookup(StageEntryTiles)
	if !ok || uint32(len(tiles)) < uint32(hdr.TileCount)*32 {
		return StagePackView{}, ErrInvalidPack
	}
	meta, ok := pv.Lookup(StageEntryMetatiles)
	if !ok || uint32(len(meta)) < uint32(hdr.MetatileCount)*StageMetatileBytes {
		return StagePackView{}, ErrInvalidPack
	}
	coll, ok := pv.Lookup(StageEntryCollision)
	if !ok || uint32(len(coll)) < (uint32(hdr.MetatileCount)+1)/2 {
		return StagePackView{}, ErrInvalidPack
	}
	levelMap, ok := pv.Lookup(StageEntryMap)
	mapCells := uint32(hdr.WidthBlocks) * uint32(hdr.HeightBlocks)
	if !ok {
		return StagePackView{}, ErrInvalidPack
	}
	if (hdr.Flags & StageFlagMap16Bit) != 0 {
		if uint32(len(levelMap))/2 < mapCells {
			return StagePackView{}, ErrInvalidPack
		}
	} else if uint32(len(levelMap)) < mapCells {
		return StagePackView{}, ErrInvalidPack
	}
	spawns, ok := pv.Lookup(StageEntrySpawns)
	if !ok || uint32(len(spawns)) < uint32(hdr.SpawnCount)*StageSpawnRecordSize {
		return StagePackView{}, ErrInvalidPack
	}
	var bgMap string
	if hdr.BackdropW > 0 && hdr.BackdropH > 0 {
		bgMap, ok = pv.Lookup(StageEntryBackdropMap)
		if !ok || uint32(len(bgMap))/2 < uint32(hdr.BackdropW)*uint32(hdr.BackdropH) {
			return StagePackView{}, ErrInvalidPack
		}
	}
	var prlx string
	if hdr.ParallaxBandCount > 0 {
		prlx, ok = pv.Lookup(StageEntryParallax)
		if !ok || uint32(len(prlx)) < uint32(hdr.ParallaxBandCount)*StageParallaxBandSize {
			return StagePackView{}, ErrInvalidPack
		}
	}
	return StagePackView{
		hdr:      hdr,
		palettes: pal,
		tiles:    tiles,
		meta:     meta,
		coll:     coll,
		levelMap: levelMap,
		spawns:   spawns,
		bgMap:    bgMap,
		parallax: prlx,
	}, nil
}

// Header returns the decoded stage header metadata.
func (v StagePackView) Header() StageHeader { return v.hdr }

// Tiles returns the zero-copy 4bpp tile pattern bytes (slots 1..TileCount).
func (v StagePackView) Tiles() string { return v.tiles }

// MapBytes returns the zero-copy row-major metatile index buffer.
func (v StagePackView) MapBytes() string { return v.levelMap }

// PaletteColor returns the BGR333 word for CRAM palette slot (0..3) and color index (0..15).
func (v StagePackView) PaletteColor(slot, idx uint8) uint16 {
	if slot >= 4 || idx >= 16 {
		return 0
	}
	off := (uint32(slot)*16 + uint32(idx)) * 2
	return readBE16(v.palettes, off)
}

// MetatileQuad returns the 4 VDP nametable cell words [TL, TR, BL, BR] for metatile id.
func (v StagePackView) MetatileQuad(id uint16) [4]uint16 {
	if id >= v.hdr.MetatileCount {
		return [4]uint16{}
	}
	off := uint32(id) * StageMetatileBytes
	return [4]uint16{
		readBE16(v.meta, off),
		readBE16(v.meta, off+2),
		readBE16(v.meta, off+4),
		readBE16(v.meta, off+6),
	}
}

// CollisionAt returns the 4-bit collision attribute code for metatile id.
func (v StagePackView) CollisionAt(id uint16) uint8 {
	if id >= v.hdr.MetatileCount {
		return 0
	}
	b := v.coll[id>>1]
	if (id & 1) == 0 {
		return b >> 4
	}
	return b & 0x0F
}

// BlockAt returns the 16x16 metatile ID at block coordinates (bx, by), or 0 if out of bounds.
func (v StagePackView) BlockAt(bx, by uint16) uint16 {
	if bx >= v.hdr.WidthBlocks || by >= v.hdr.HeightBlocks {
		return 0
	}
	idx := uint32(by)*uint32(v.hdr.WidthBlocks) + uint32(bx)
	if (v.hdr.Flags & StageFlagMap16Bit) != 0 {
		return readBE16(v.levelMap, idx*2)
	}
	return uint16(v.levelMap[idx])
}

// Spawn returns spawn record i (0..Header().SpawnCount-1).
func (v StagePackView) Spawn(i int) (StageSpawn, bool) {
	if i < 0 || i >= int(v.hdr.SpawnCount) {
		return StageSpawn{}, false
	}
	off := uint32(i) * StageSpawnRecordSize
	return StageSpawn{
		Kind:       v.spawns[off],
		Flags:      v.spawns[off+1],
		X:          int16(readBE16(v.spawns, off+2)),
		Y:          int16(readBE16(v.spawns, off+4)),
		Width:      readBE16(v.spawns, off+6),
		Height:     readBE16(v.spawns, off+8),
		Param:      readBE16(v.spawns, off+10),
		PatrolMinX: int16(readBE16(v.spawns, off+12)),
		PatrolMaxX: int16(readBE16(v.spawns, off+14)),
	}, true
}

// BackdropCell returns the VDP nametable cell word at backdrop tile (tx, ty).
func (v StagePackView) BackdropCell(tx, ty uint16) uint16 {
	if tx >= v.hdr.BackdropW || ty >= v.hdr.BackdropH {
		return 0
	}
	off := (uint32(ty)*uint32(v.hdr.BackdropW) + uint32(tx)) * 2
	return readBE16(v.bgMap, off)
}

// ParallaxBand returns parallax scroll band i (0..Header().ParallaxBandCount-1).
func (v StagePackView) ParallaxBand(i int) (StageParallaxBand, bool) {
	if i < 0 || i >= int(v.hdr.ParallaxBandCount) {
		return StageParallaxBand{}, false
	}
	off := uint32(i) * StageParallaxBandSize
	return StageParallaxBand{
		RowStart:  v.parallax[off],
		RowEnd:    v.parallax[off+1],
		RatioNum:  int16(readBE16(v.parallax, off+2)),
		RatioDen:  int16(readBE16(v.parallax, off+4)),
		AutoSpeed: int16(readBE16(v.parallax, off+6)),
	}, true
}

// SpritePackHeader holds top-level metadata from a Sprite CPAK SPRHDR entry.
type SpritePackHeader struct {
	SheetCount        uint16
	TotalTiles        uint16
	TotalFrames       uint16
	TotalClips        uint16
	PeakFrameDMABytes uint16
}

// SpriteSheetMeta describes one character/entity sprite sheet bundled inside a Sprite CPAK.
type SpriteSheetMeta struct {
	Name             string
	PaletteSlot      uint8
	PaletteIdx       uint8
	FrameW           uint8
	FrameH           uint8
	AnchorX          int16
	AnchorY          int16
	FrameOff         uint16
	FrameCount       uint16
	ClipOff          uint16
	ClipCount        uint16
	TileOff          uint16
	TileCount        uint16
	MaxFrameDMABytes uint16
	Flags            uint16
}

// SpriteBox represents an integer-pixel hurtbox or hitbox relative to the sprite foot anchor.
type SpriteBox struct {
	X int16
	Y int16
	W int16
	H int16
}

// SpriteFrameRecord describes one metasprite frame decoded from FRAMES.
type SpriteFrameRecord struct {
	PartOff  uint16
	PartCnt  uint8
	Flags    uint8
	WidthPx  uint8
	HeightPx uint8
	DMABytes uint16
	Hurtbox  SpriteBox
	Hitbox   SpriteBox
}

// SpritePartRecord describes one hardware sprite piece decoded from PARTS.
type SpritePartRecord struct {
	TileOff uint16
	WTiles  uint8
	HTiles  uint8
	Size    uint8
	Flags   uint8
	DX      int16
	DY      int16
}

// SpriteClipRecord describes one named animation clip decoded from CLIPS.
type SpriteClipRecord struct {
	Name    string
	StepOff uint16
	StepCnt uint8
	Flags   uint8
}

// SpriteStepRecord describes one 60 Hz animation step decoded from STEPS.
type SpriteStepRecord struct {
	FrameID uint16
	Ticks   uint8
	Flags   uint8
}

// SpritePackView is a zero-copy, zero-WRAM reader over a baked Sprite CPAK bundle.
type SpritePackView struct {
	hdr      SpritePackHeader
	hdrRaw   string
	palettes string
	tiles    string
	frames   string
	parts    string
	clips    string
	steps    string
}

// OpenSpritePack validates a Sprite CPAK bundle and returns a zero-copy SpritePackView.
func OpenSpritePack(data string) (SpritePackView, error) {
	pv, err := OpenPack(data)
	if err != nil {
		return SpritePackView{}, err
	}
	hdrRaw, ok := pv.Lookup(SpriteEntryHeader)
	if !ok || len(hdrRaw) < SpriteHeaderSize {
		return SpritePackView{}, ErrInvalidPack
	}
	if hdrRaw[0] != 'S' || hdrRaw[1] != 'P' || hdrRaw[2] != 'R' || hdrRaw[3] != '1' {
		return SpritePackView{}, ErrInvalidPack
	}
	if readBE16(hdrRaw, 4) != SpritePackVersion {
		return SpritePackView{}, ErrPackVersion
	}
	hdr := SpritePackHeader{
		SheetCount:        readBE16(hdrRaw, 6),
		TotalTiles:        readBE16(hdrRaw, 8),
		TotalFrames:       readBE16(hdrRaw, 10),
		TotalClips:        readBE16(hdrRaw, 12),
		PeakFrameDMABytes: readBE16(hdrRaw, 14),
	}
	wantHdrLen := uint32(SpriteHeaderSize) + uint32(hdr.SheetCount)*SpriteSheetRecordSize
	if uint32(len(hdrRaw)) < wantHdrLen {
		return SpritePackView{}, ErrInvalidPack
	}
	pals, ok := pv.Lookup(SpriteEntryPalettes)
	if !ok || uint32(len(pals)) < uint32(hdr.SheetCount)*SpritePaletteBytes {
		return SpritePackView{}, ErrInvalidPack
	}
	tiles, ok := pv.Lookup(SpriteEntryTiles)
	if !ok || uint32(len(tiles)) < uint32(hdr.TotalTiles)*32 {
		return SpritePackView{}, ErrInvalidPack
	}
	frames, ok := pv.Lookup(SpriteEntryFrames)
	if !ok || uint32(len(frames)) < uint32(hdr.TotalFrames)*SpriteFrameRecordSize {
		return SpritePackView{}, ErrInvalidPack
	}
	parts, ok := pv.Lookup(SpriteEntryParts)
	if !ok || (len(parts)%SpritePartRecordSize) != 0 {
		return SpritePackView{}, ErrInvalidPack
	}
	clips, ok := pv.Lookup(SpriteEntryClips)
	if !ok || uint32(len(clips)) < uint32(hdr.TotalClips)*SpriteClipRecordSize {
		return SpritePackView{}, ErrInvalidPack
	}
	steps, ok := pv.Lookup(SpriteEntrySteps)
	if !ok || (len(steps)%SpriteStepRecordSize) != 0 {
		return SpritePackView{}, ErrInvalidPack
	}
	return SpritePackView{
		hdr:      hdr,
		hdrRaw:   hdrRaw,
		palettes: pals,
		tiles:    tiles,
		frames:   frames,
		parts:    parts,
		clips:    clips,
		steps:    steps,
	}, nil
}

// Header returns the top-level sprite pack header.
func (v SpritePackView) Header() SpritePackHeader { return v.hdr }

// Tiles returns the zero-copy 4bpp tile buffer (0-based tile indices).
func (v SpritePackView) Tiles() string { return v.tiles }

// Sheet returns sprite sheet descriptor i (0..Header().SheetCount-1).
func (v SpritePackView) Sheet(i int) (SpriteSheetMeta, bool) {
	if i < 0 || i >= int(v.hdr.SheetCount) {
		return SpriteSheetMeta{}, false
	}
	off := uint32(SpriteHeaderSize) + uint32(i)*SpriteSheetRecordSize
	return SpriteSheetMeta{
		Name:             trimFixedName(v.hdrRaw, off),
		PaletteSlot:      v.hdrRaw[off+8],
		PaletteIdx:       v.hdrRaw[off+9],
		FrameW:           v.hdrRaw[off+10],
		FrameH:           v.hdrRaw[off+11],
		AnchorX:          int16(readBE16(v.hdrRaw, off+12)),
		AnchorY:          int16(readBE16(v.hdrRaw, off+14)),
		FrameOff:         readBE16(v.hdrRaw, off+16),
		FrameCount:       readBE16(v.hdrRaw, off+18),
		ClipOff:          readBE16(v.hdrRaw, off+20),
		ClipCount:        readBE16(v.hdrRaw, off+22),
		TileOff:          readBE16(v.hdrRaw, off+24),
		TileCount:        readBE16(v.hdrRaw, off+26),
		MaxFrameDMABytes: readBE16(v.hdrRaw, off+28),
		Flags:            readBE16(v.hdrRaw, off+30),
	}, true
}

// LookupSheet finds a bundled sprite sheet by ASCII name (case-insensitive, 1..8 chars).
func (v SpritePackView) LookupSheet(name string) (SpriteSheetMeta, bool) {
	nlen := len(name)
	if nlen == 0 || nlen > PackMaxNameLen {
		return SpriteSheetMeta{}, false
	}
	for i := 0; i < int(v.hdr.SheetCount); i++ {
		off := uint32(SpriteHeaderSize) + uint32(i)*SpriteSheetRecordSize
		if matchPackName(v.hdrRaw, off, name) {
			return v.Sheet(i)
		}
	}
	return SpriteSheetMeta{}, false
}

// PaletteColor returns the BGR333 word for sheet palette palIdx and color idx (0..15).
func (v SpritePackView) PaletteColor(palIdx, colorIdx uint8) uint16 {
	if uint16(palIdx) >= v.hdr.SheetCount || colorIdx >= 16 {
		return 0
	}
	off := (uint32(palIdx)*16 + uint32(colorIdx)) * 2
	return readBE16(v.palettes, off)
}

// Frame returns metasprite frame record i (0..Header().TotalFrames-1).
func (v SpritePackView) Frame(i int) (SpriteFrameRecord, bool) {
	if i < 0 || i >= int(v.hdr.TotalFrames) {
		return SpriteFrameRecord{}, false
	}
	off := uint32(i) * SpriteFrameRecordSize
	return SpriteFrameRecord{
		PartOff:  readBE16(v.frames, off),
		PartCnt:  v.frames[off+2],
		Flags:    v.frames[off+3],
		WidthPx:  v.frames[off+4],
		HeightPx: v.frames[off+5],
		DMABytes: readBE16(v.frames, off+6),
		Hurtbox: SpriteBox{
			X: int16(readBE16(v.frames, off+8)),
			Y: int16(readBE16(v.frames, off+10)),
			W: int16(readBE16(v.frames, off+12)),
			H: int16(readBE16(v.frames, off+14)),
		},
		Hitbox: SpriteBox{
			X: int16(readBE16(v.frames, off+16)),
			Y: int16(readBE16(v.frames, off+18)),
			W: int16(readBE16(v.frames, off+20)),
			H: int16(readBE16(v.frames, off+22)),
		},
	}, true
}

// Part returns hardware sprite part record i.
func (v SpritePackView) Part(i int) (SpritePartRecord, bool) {
	count := len(v.parts) / SpritePartRecordSize
	if i < 0 || i >= count {
		return SpritePartRecord{}, false
	}
	off := uint32(i) * SpritePartRecordSize
	sz := v.parts[off+2]
	return SpritePartRecord{
		TileOff: readBE16(v.parts, off),
		WTiles:  ((sz >> 2) & 0x03) + 1,
		HTiles:  (sz & 0x03) + 1,
		Size:    sz,
		Flags:   v.parts[off+3],
		DX:      int16(readBE16(v.parts, off+4)),
		DY:      int16(readBE16(v.parts, off+6)),
	}, true
}

// Clip returns animation clip record i (0..Header().TotalClips-1).
func (v SpritePackView) Clip(i int) (SpriteClipRecord, bool) {
	if i < 0 || i >= int(v.hdr.TotalClips) {
		return SpriteClipRecord{}, false
	}
	off := uint32(i) * SpriteClipRecordSize
	return SpriteClipRecord{
		Name:    trimFixedName(v.clips, off),
		StepOff: readBE16(v.clips, off+8),
		StepCnt: v.clips[off+10],
		Flags:   v.clips[off+11],
	}, true
}

// Step returns 60 Hz animation step record i.
func (v SpritePackView) Step(i int) (SpriteStepRecord, bool) {
	count := len(v.steps) / SpriteStepRecordSize
	if i < 0 || i >= count {
		return SpriteStepRecord{}, false
	}
	off := uint32(i) * SpriteStepRecordSize
	return SpriteStepRecord{
		FrameID: readBE16(v.steps, off),
		Ticks:   v.steps[off+2],
		Flags:   v.steps[off+3],
	}, true
}

// CutsceneHeader holds decoded metadata from a Cutscene CPAK CUTHDR entry.
type CutsceneHeader struct {
	PartCount        uint16
	PanelCount       uint16
	ShotCount        uint16
	OverlayCueCount  uint16
	SubtitleCount    uint16
	HBlankSplitCount uint16
	MaxPanelTiles    uint16
	OverlayTileCount uint16
	Flags            uint16
}

// CutscenePartRecord describes one audio-synced cutscene part from PARTS.
type CutscenePartRecord struct {
	ShotOff           uint16
	ShotCount         uint16
	AudioTrack        uint8
	OverlayPalSlot    uint8
	OverlayTileOff    uint16
	OverlayTileCount  uint16
	OverlaySheetW     uint16
	OverlaySheetH     uint16
	TotalFrames       uint16
	OverlayMapByteOff uint32
	OverlaySheetOff   uint16
	OverlaySheetCount uint16
}

// CutsceneOverlaySheetRecord describes one overlay cel sheet belonging to a cutscene part.
type CutsceneOverlaySheetRecord struct {
	WidthTiles  uint16
	HeightTiles uint16
	MapByteOff  uint32
	TileOff     uint16
	TileCount   uint16
}

// CutscenePanelRecord describes one deduplicated illustration panel from PANELS.
type CutscenePanelRecord struct {
	WidthTiles  uint16
	HeightTiles uint16
	TileCount   uint16
	PalIndex    uint16
	TileByteOff uint32
	MapByteOff  uint32
}

// CutsceneShotRecord describes one 60 Hz timed shot cue from SHOTS.
type CutsceneShotRecord struct {
	PanelID         uint16
	X               int16
	Y               int16
	PanX            int16
	PanY            int16
	Frames          uint16
	FX              uint8
	Flags           uint8
	OverlayCueOff   uint16
	OverlayCueCount uint16
	SubtitleOff     uint16
	SubtitleCount   uint16
	SplitOff        uint16
	SplitCount      uint16
	PalIndex        uint16
}

// CutsceneOverlayCue describes one timed portrait/overlay cel cue from OVLCUES.
type CutsceneOverlayCue struct {
	StartFrame uint16
	Frames     uint16
	Cel        uint16
	X          int16
	Y          int16
	WTiles     uint8
	HTiles     uint8
	DMABytes   uint16
	SheetIdx   uint8
	Flags      uint8
}

// CutsceneSubtitle describes one timed subtitle cue from SUBS.
type CutsceneSubtitle struct {
	StartFrame uint16
	Frames     uint16
	TextOff    uint32
	TextLen    uint16
	Flags      uint16
}

// CutsceneHBlankSplit describes one aligned HBlank CRAM color split from SPLITS.
type CutsceneHBlankSplit struct {
	Scanline    uint16
	PaletteSlot uint8
	ColorStart  uint8
	ColorCount  uint8
	Colors      [4]uint16
}

// CutscenePackView is a zero-copy, zero-WRAM reader over a baked Cutscene CPAK bundle.
type CutscenePackView struct {
	hdr         CutsceneHeader
	parts       string
	panels      string
	palettes    string
	panelTiles  string
	panelMaps   string
	ovlTiles    string
	ovlMaps     string
	ovlSheets   string
	shots       string
	ovlCues     string
	subtitles   string
	subText     string
	splits      string
	palSetCount uint16
}

// OpenCutscenePack validates a Cutscene CPAK bundle and returns a zero-copy CutscenePackView.
func OpenCutscenePack(data string) (CutscenePackView, error) {
	pv, err := OpenPack(data)
	if err != nil {
		return CutscenePackView{}, err
	}
	hdrRaw, ok := pv.Lookup(CutsceneEntryHeader)
	if !ok || len(hdrRaw) < CutsceneHeaderSize {
		return CutscenePackView{}, ErrInvalidPack
	}
	if hdrRaw[0] != 'C' || hdrRaw[1] != 'U' || hdrRaw[2] != 'T' || hdrRaw[3] != '1' {
		return CutscenePackView{}, ErrInvalidPack
	}
	if readBE16(hdrRaw, 4) != CutscenePackVersion {
		return CutscenePackView{}, ErrPackVersion
	}
	hdr := CutsceneHeader{
		PartCount:        readBE16(hdrRaw, 6),
		PanelCount:       readBE16(hdrRaw, 8),
		ShotCount:        readBE16(hdrRaw, 10),
		OverlayCueCount:  readBE16(hdrRaw, 12),
		SubtitleCount:    readBE16(hdrRaw, 14),
		HBlankSplitCount: readBE16(hdrRaw, 16),
		MaxPanelTiles:    readBE16(hdrRaw, 18),
		OverlayTileCount: readBE16(hdrRaw, 20),
		Flags:            readBE16(hdrRaw, 22),
	}
	parts, ok := pv.Lookup(CutsceneEntryParts)
	if !ok || uint32(len(parts)) < uint32(hdr.PartCount)*CutscenePartRecordSize {
		return CutscenePackView{}, ErrInvalidPack
	}
	panels, ok := pv.Lookup(CutsceneEntryPanels)
	if !ok || uint32(len(panels)) < uint32(hdr.PanelCount)*CutscenePanelRecordSize {
		return CutscenePackView{}, ErrInvalidPack
	}
	pals, ok := pv.Lookup(CutsceneEntryPalettes)
	if !ok || len(pals) < CutscenePaletteSetBytes || (len(pals)%CutscenePaletteSetBytes) != 0 {
		return CutscenePackView{}, ErrInvalidPack
	}
	panelTiles, ok := pv.Lookup(CutsceneEntryPanelTiles)
	if !ok {
		return CutscenePackView{}, ErrInvalidPack
	}
	panelMaps, ok := pv.Lookup(CutsceneEntryPanelMaps)
	if !ok {
		return CutscenePackView{}, ErrInvalidPack
	}
	shots, ok := pv.Lookup(CutsceneEntryShots)
	if !ok || uint32(len(shots)) < uint32(hdr.ShotCount)*CutsceneShotRecordSize {
		return CutscenePackView{}, ErrInvalidPack
	}

	ovlTiles, _ := pv.Lookup(CutsceneEntryOverlayTiles)
	if uint32(len(ovlTiles)) < uint32(hdr.OverlayTileCount)*32 {
		return CutscenePackView{}, ErrInvalidPack
	}
	ovlMaps, _ := pv.Lookup(CutsceneEntryOverlayMaps)
	ovlSheets, _ := pv.Lookup(CutsceneEntryOverlaySheets)
	if (len(ovlSheets) % CutsceneOverlaySheetRecordSize) != 0 {
		return CutscenePackView{}, ErrInvalidPack
	}
	ovlCues, _ := pv.Lookup(CutsceneEntryOverlayCues)
	if uint32(len(ovlCues)) < uint32(hdr.OverlayCueCount)*CutsceneOverlayCueSize {
		return CutscenePackView{}, ErrInvalidPack
	}
	subs, _ := pv.Lookup(CutsceneEntrySubtitles)
	if uint32(len(subs)) < uint32(hdr.SubtitleCount)*CutsceneSubtitleSize {
		return CutscenePackView{}, ErrInvalidPack
	}
	subTxt, _ := pv.Lookup(CutsceneEntrySubtitleText)
	splits, _ := pv.Lookup(CutsceneEntrySplits)
	if uint32(len(splits)) < uint32(hdr.HBlankSplitCount)*CutsceneSplitRecordSize {
		return CutscenePackView{}, ErrInvalidPack
	}

	return CutscenePackView{
		hdr:         hdr,
		parts:       parts,
		panels:      panels,
		palettes:    pals,
		panelTiles:  panelTiles,
		panelMaps:   panelMaps,
		ovlTiles:    ovlTiles,
		ovlMaps:     ovlMaps,
		ovlSheets:   ovlSheets,
		shots:       shots,
		ovlCues:     ovlCues,
		subtitles:   subs,
		subText:     subTxt,
		splits:      splits,
		palSetCount: uint16(len(pals) / CutscenePaletteSetBytes),
	}, nil
}

// Header returns the decoded cutscene header.
func (v CutscenePackView) Header() CutsceneHeader { return v.hdr }

// OverlayTiles returns the zero-copy deduplicated 4bpp overlay tile buffer.
func (v CutscenePackView) OverlayTiles() string { return v.ovlTiles }

// OverlayMaps returns the zero-copy concatenated overlay sheet VDP cell maps.
func (v CutscenePackView) OverlayMaps() string { return v.ovlMaps }

// Part returns cutscene part i (0..Header().PartCount-1).
func (v CutscenePackView) Part(i int) (CutscenePartRecord, bool) {
	if i < 0 || i >= int(v.hdr.PartCount) {
		return CutscenePartRecord{}, false
	}
	off := uint32(i) * CutscenePartRecordSize
	return CutscenePartRecord{
		ShotOff:           readBE16(v.parts, off),
		ShotCount:         readBE16(v.parts, off+2),
		AudioTrack:        v.parts[off+4],
		OverlayPalSlot:    v.parts[off+5],
		OverlayTileOff:    readBE16(v.parts, off+6),
		OverlayTileCount:  readBE16(v.parts, off+8),
		OverlaySheetW:     readBE16(v.parts, off+10),
		OverlaySheetH:     readBE16(v.parts, off+12),
		TotalFrames:       readBE16(v.parts, off+14),
		OverlayMapByteOff: readBE32(v.parts, off+16),
		OverlaySheetOff:   readBE16(v.parts, off+20),
		OverlaySheetCount: readBE16(v.parts, off+22),
	}, true
}

// OverlaySheet returns overlay sheet descriptor i from OVLSHTS.
func (v CutscenePackView) OverlaySheet(i int) (CutsceneOverlaySheetRecord, bool) {
	count := len(v.ovlSheets) / CutsceneOverlaySheetRecordSize
	if i < 0 || i >= count {
		return CutsceneOverlaySheetRecord{}, false
	}
	off := uint32(i) * CutsceneOverlaySheetRecordSize
	return CutsceneOverlaySheetRecord{
		WidthTiles:  readBE16(v.ovlSheets, off),
		HeightTiles: readBE16(v.ovlSheets, off+2),
		MapByteOff:  readBE32(v.ovlSheets, off+4),
		TileOff:     readBE16(v.ovlSheets, off+8),
		TileCount:   readBE16(v.ovlSheets, off+10),
	}, true
}

// OverlaySheetMap returns the zero-copy row-major big-endian VDP cell map for overlay sheet i.
func (v CutscenePackView) OverlaySheetMap(i int) (string, bool) {
	sh, ok := v.OverlaySheet(i)
	if !ok {
		return "", false
	}
	cells := uint32(sh.WidthTiles) * uint32(sh.HeightTiles)
	if sh.MapByteOff > uint32(len(v.ovlMaps)) || (uint32(len(v.ovlMaps))-sh.MapByteOff)/2 < cells {
		return "", false
	}
	size := cells * 2
	return v.ovlMaps[sh.MapByteOff : sh.MapByteOff+size], true
}

// PartOverlayTiles returns the zero-copy self-contained 4bpp overlay tiles for part i.
func (v CutscenePackView) PartOverlayTiles(i int) (string, bool) {
	pt, ok := v.Part(i)
	if !ok {
		return "", false
	}
	byteOff := uint32(pt.OverlayTileOff) * 32
	size := uint32(pt.OverlayTileCount) * 32
	if byteOff > uint32(len(v.ovlTiles)) || size > uint32(len(v.ovlTiles))-byteOff {
		return "", false
	}
	return v.ovlTiles[byteOff : byteOff+size], true
}

// Panel returns panel descriptor i (0..Header().PanelCount-1).
func (v CutscenePackView) Panel(i int) (CutscenePanelRecord, bool) {
	if i < 0 || i >= int(v.hdr.PanelCount) {
		return CutscenePanelRecord{}, false
	}
	off := uint32(i) * CutscenePanelRecordSize
	return CutscenePanelRecord{
		WidthTiles:  readBE16(v.panels, off),
		HeightTiles: readBE16(v.panels, off+2),
		TileCount:   readBE16(v.panels, off+4),
		PalIndex:    readBE16(v.panels, off+6),
		TileByteOff: readBE32(v.panels, off+8),
		MapByteOff:  readBE32(v.panels, off+12),
	}, true
}

// PanelTiles returns the zero-copy 4bpp tile payload for panel i.
func (v CutscenePackView) PanelTiles(i int) (string, bool) {
	p, ok := v.Panel(i)
	if !ok {
		return "", false
	}
	size := uint32(p.TileCount) * 32
	if p.TileByteOff > uint32(len(v.panelTiles)) || size > uint32(len(v.panelTiles))-p.TileByteOff {
		return "", false
	}
	return v.panelTiles[p.TileByteOff : p.TileByteOff+size], true
}

// PanelMap returns the zero-copy row-major big-endian VDP nametable map for panel i.
func (v CutscenePackView) PanelMap(i int) (string, bool) {
	p, ok := v.Panel(i)
	if !ok {
		return "", false
	}
	cells := uint32(p.WidthTiles) * uint32(p.HeightTiles)
	if p.MapByteOff > uint32(len(v.panelMaps)) || (uint32(len(v.panelMaps))-p.MapByteOff)/2 < cells {
		return "", false
	}
	size := cells * 2
	return v.panelMaps[p.MapByteOff : p.MapByteOff+size], true
}

// PaletteColor returns the BGR333 word for palette set palSetIdx, CRAM slot (0..3), and color (0..15).
func (v CutscenePackView) PaletteColor(palSetIdx uint16, slot, colorIdx uint8) uint16 {
	if palSetIdx >= v.palSetCount || slot >= 4 || colorIdx >= 16 {
		return 0
	}
	off := uint32(palSetIdx)*CutscenePaletteSetBytes + (uint32(slot)*16+uint32(colorIdx))*2
	return readBE16(v.palettes, off)
}

// Shot returns shot cue i (0..Header().ShotCount-1).
func (v CutscenePackView) Shot(i int) (CutsceneShotRecord, bool) {
	if i < 0 || i >= int(v.hdr.ShotCount) {
		return CutsceneShotRecord{}, false
	}
	off := uint32(i) * CutsceneShotRecordSize
	return CutsceneShotRecord{
		PanelID:         readBE16(v.shots, off),
		X:               int16(readBE16(v.shots, off+2)),
		Y:               int16(readBE16(v.shots, off+4)),
		PanX:            int16(readBE16(v.shots, off+6)),
		PanY:            int16(readBE16(v.shots, off+8)),
		Frames:          readBE16(v.shots, off+10),
		FX:              v.shots[off+12],
		Flags:           v.shots[off+13],
		OverlayCueOff:   readBE16(v.shots, off+14),
		OverlayCueCount: readBE16(v.shots, off+16),
		SubtitleOff:     readBE16(v.shots, off+18),
		SubtitleCount:   readBE16(v.shots, off+20),
		SplitOff:        readBE16(v.shots, off+22),
		SplitCount:      readBE16(v.shots, off+24),
		PalIndex:        readBE16(v.shots, off+26),
	}, true
}

// OverlayCue returns overlay cue i (0..Header().OverlayCueCount-1).
func (v CutscenePackView) OverlayCue(i int) (CutsceneOverlayCue, bool) {
	if i < 0 || i >= int(v.hdr.OverlayCueCount) {
		return CutsceneOverlayCue{}, false
	}
	off := uint32(i) * CutsceneOverlayCueSize
	return CutsceneOverlayCue{
		StartFrame: readBE16(v.ovlCues, off),
		Frames:     readBE16(v.ovlCues, off+2),
		Cel:        readBE16(v.ovlCues, off+4),
		X:          int16(readBE16(v.ovlCues, off+6)),
		Y:          int16(readBE16(v.ovlCues, off+8)),
		WTiles:     v.ovlCues[off+10],
		HTiles:     v.ovlCues[off+11],
		DMABytes:   readBE16(v.ovlCues, off+12),
		SheetIdx:   v.ovlCues[off+14],
		Flags:      v.ovlCues[off+15],
	}, true
}

// Subtitle returns subtitle cue i (0..Header().SubtitleCount-1).
func (v CutscenePackView) Subtitle(i int) (CutsceneSubtitle, bool) {
	if i < 0 || i >= int(v.hdr.SubtitleCount) {
		return CutsceneSubtitle{}, false
	}
	off := uint32(i) * CutsceneSubtitleSize
	return CutsceneSubtitle{
		StartFrame: readBE16(v.subtitles, off),
		Frames:     readBE16(v.subtitles, off+2),
		TextOff:    readBE32(v.subtitles, off+4),
		TextLen:    readBE16(v.subtitles, off+8),
		Flags:      readBE16(v.subtitles, off+10),
	}, true
}

// SubtitleText returns the zero-copy UTF-8 text slice referenced by sub.
func (v CutscenePackView) SubtitleText(sub CutsceneSubtitle) (string, bool) {
	if sub.TextOff > uint32(len(v.subText)) || uint32(sub.TextLen) > uint32(len(v.subText))-sub.TextOff {
		return "", false
	}
	return v.subText[sub.TextOff : sub.TextOff+uint32(sub.TextLen)], true
}

// HBlankSplit returns HBlank color split record i (0..Header().HBlankSplitCount-1).
func (v CutscenePackView) HBlankSplit(i int) (CutsceneHBlankSplit, bool) {
	if i < 0 || i >= int(v.hdr.HBlankSplitCount) {
		return CutsceneHBlankSplit{}, false
	}
	off := uint32(i) * CutsceneSplitRecordSize
	return CutsceneHBlankSplit{
		Scanline:    readBE16(v.splits, off),
		PaletteSlot: v.splits[off+2],
		ColorStart:  v.splits[off+3],
		ColorCount:  v.splits[off+4],
		Colors: [4]uint16{
			readBE16(v.splits, off+8),
			readBE16(v.splits, off+10),
			readBE16(v.splits, off+12),
			readBE16(v.splits, off+14),
		},
	}, true
}

func trimFixedName(s string, off uint32) string {
	end := off + PackMaxNameLen
	for k := off; k < end; k++ {
		if s[k] == 0 {
			return s[off:k]
		}
	}
	return s[off:end]
}
