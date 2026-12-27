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

package ebitenrt

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/audio"
	"github.com/danicat/chibiten/input"
)

// Asset role constants matching internal/bake.CookieRole*.
const (
	RoleNone   uint8 = 0
	RoleSprite uint8 = 1
	RolePlaneA uint8 = 2
	RolePlaneB uint8 = 3
	RoleWindow uint8 = 4
	RoleTiles  uint8 = 5
	RoleMusic  uint8 = 6
	RoleSFX    uint8 = 7
)

// Asset flag bits packed into AssetDesc.Flags.
const (
	FlagPrio      uint8 = 1 << 0
	FlagShadow    uint8 = 1 << 1
	FlagHighlight uint8 = 1 << 2
	FlagHCell     uint8 = 1 << 3
	FlagHLine     uint8 = 1 << 4
	FlagV2Tile    uint8 = 1 << 5
)

// Baked audio format constants matching internal/bake.DirectiveAudioFormat.
const (
	AudioFmtPCM8U uint8 = 1
	AudioFmtXGC   uint8 = 2
	AudioFmtPSG   uint8 = 3
)

// ImageHandle flag bits.
const (
	ImageFlagScreen uint16 = 1 << 0
)

const (
	screenWidthPx  = chibiten.ScreenWidth
	screenHeightPx = chibiten.ScreenHeight
	planeCellsW    = 64
	planeCellsH    = 32
	sfxPlayerCount = 4
	psgSFXChannel  = 2
	defaultPCMHz   = 11025
)

// AssetDesc describes one baked asset compiled into ROM .rodata by the Ebitengine-subset lowering pass.
type AssetDesc struct {
	Role, Pal, Flags, AudioFmt uint8
	WidthPx, HeightPx          uint16
	FrameW, FrameH             uint16
	FirstTile, TileCount       uint16
	MapW, MapH                 uint16
	AudioRate                  uint16
	DataWords                  []uint16
	AudioBytes                 []byte
}

// ImageHandle is a compact value handle representing either the screen or a baked image/sub-image.
type ImageHandle struct {
	AssetID    uint16
	SubX, SubY int16
	SubW, SubH int16
	Flags      uint16
}

// GeoM represents an integer-translated, axis-flipped 2D transform mapped to Mega Drive hardware.
type GeoM struct {
	TX, TY       int16
	FlipX, FlipY bool
}

// Reset restores g to the identity transform.
func (g *GeoM) Reset() {
	*g = GeoM{}
}

// Translate applies a translation by (tx, ty) pixels.
func (g *GeoM) Translate(tx, ty int16) {
	g.TX += tx
	g.TY += ty
}

// Scale applies axis reflection when sx or sy is negative, matching 2D affine matrix multiplication.
func (g *GeoM) Scale(sx, sy int16) {
	if sx < 0 {
		g.FlipX = !g.FlipX
		g.TX = -g.TX
	}
	if sy < 0 {
		g.FlipY = !g.FlipY
		g.TY = -g.TY
	}
}

// ColorScale represents a hardware CRAM palette tint/fade multiplier.
type ColorScale struct {
	Active  bool
	R, G, B uint8
}

// Reset restores c to the identity color scale.
func (c *ColorScale) Reset() {
	*c = ColorScale{}
}

// Scale multiplies c by normalized 0..255 RGB channels.
func (c *ColorScale) Scale(r, g, b, a uint8) {
	if !c.Active {
		c.Active = true
		c.R = r
		c.G = g
		c.B = b
		return
	}
	c.R = uint8((uint16(c.R) * (uint16(r) + 1)) >> 8)
	c.G = uint8((uint16(c.G) * (uint16(g) + 1)) >> 8)
	c.B = uint8((uint16(c.B) * (uint16(b) + 1)) >> 8)
}

// DrawImageOptions holds transform and color-scale options for DrawImage.
type DrawImageOptions struct {
	GeoM       GeoM
	ColorScale ColorScale
}

type planeState struct {
	assetID         uint16
	streamInit      bool
	prevCol         int32
	prevRow         int32
	hStripDirty     bool
	hStripNeedFlush bool
	hLineDirty      bool
	hLineNeedFlush  bool
	hStrips         [28]int16
	hLines          [chibiten.ScreenHeight]int16
}

type pcmEnvelopeState struct {
	active          bool
	assetID         uint16
	data            []byte
	pos             uint32
	samplesPerFrame uint32
	rate            uint32
}

type rtGame struct {
	update func() error
	draw   func(screen ImageHandle)
	layout func(w, h int) (int, int)
}

func (r *rtGame) Update() error {
	BeginFrame()
	if r.update != nil {
		return r.update()
	}
	return nil
}

func (r *rtGame) Draw(s *chibiten.Screen) {
	activeScreen = s
	BeginDraw()
	if r.draw != nil {
		r.draw(ScreenImage())
	}
	EndFrame()
}

func (r *rtGame) Layout(outsideWidth, outsideHeight int) (int, int) {
	if r.layout != nil {
		return r.layout(outsideWidth, outsideHeight)
	}
	return screenWidthPx, screenHeightPx
}

var (
	rtAssets        []AssetDesc
	rtTileBytes     []byte
	rtBasePalettes  [chibiten.CRAMPalettes][chibiten.ColorsPerPalette]chibiten.Color
	rtPalettesValid bool
	rtBooted        bool
	rtUploaded      bool

	activeScreen      *chibiten.Screen
	nextSpriteSlot    uint8
	rtHighlightShadow bool
	rtWindowRowOff    uint16
	rtWinConfigured   bool
	rtWinDown         bool
	rtWinCells        uint8
	rtFillValid       bool
	rtFillR           uint8
	rtFillG           uint8
	rtFillB           uint8

	rtPalScaled [chibiten.CRAMPalettes]bool
	rtPalScaleR [chibiten.CRAMPalettes]uint8
	rtPalScaleG [chibiten.CRAMPalettes]uint8
	rtPalScaleB [chibiten.CRAMPalettes]uint8

	rtPlaneA planeState
	rtPlaneB planeState

	rtMusicPlayer  Player
	rtMusicAssetID uint16
	rtSFXPlayers   [sfxPlayerCount]Player
	rtSFXAssetIDs  [sfxPlayerCount]uint16
	rtSFXNextSlot  uint8
	rtPCMState     pcmEnvelopeState

	rtColBuf [planeCellsH]uint16
	rtRowBuf [planeCellsW]uint16

	rtGameInst rtGame
)

//chibiten:rodata
var pcmCrossPeriodLUT = [64]uint16{
	512, 1023, 1023, 1023, 928, 743, 619, 530,
	464, 413, 371, 338, 309, 286, 265, 248,
	232, 218, 206, 195, 186, 177, 169, 161,
	155, 149, 143, 138, 133, 128, 124, 120,
	116, 113, 109, 106, 103, 100, 98, 95,
	93, 91, 88, 86, 84, 83, 81, 79,
	77, 76, 74, 73, 71, 70, 69, 68,
	66, 65, 64, 63, 62, 61, 60, 59,
}

// ScreenImage returns the ImageHandle representing the active display target.
func ScreenImage() ImageHandle {
	return ImageHandle{
		SubW:  screenWidthPx,
		SubH:  screenHeightPx,
		Flags: ImageFlagScreen,
	}
}

// Boot stores baked asset descriptors, tile data, and CRAM palettes for runtime upload.
func Boot(assets []AssetDesc, tileBytes []byte, palettes *[4][16]uint16) {
	rtAssets = assets
	rtTileBytes = tileBytes
	if palettes != nil {
		for p := 0; p < chibiten.CRAMPalettes; p++ {
			for i := 0; i < chibiten.ColorsPerPalette; i++ {
				rtBasePalettes[p][i] = chibiten.ColorFromRaw(palettes[p][i])
			}
		}
		rtPalettesValid = true
	} else {
		rtBasePalettes = [chibiten.CRAMPalettes][chibiten.ColorsPerPalette]chibiten.Color{}
		rtPalettesValid = false
	}
	rtBooted = true
	rtUploaded = false
	nextSpriteSlot = 0
	rtHighlightShadow = false
	rtWindowRowOff = 0
	rtWinConfigured = false
	rtWinDown = false
	rtWinCells = 0
	rtFillValid = false
	rtPalScaled = [chibiten.CRAMPalettes]bool{}
	rtPalScaleR = [chibiten.CRAMPalettes]uint8{}
	rtPalScaleG = [chibiten.CRAMPalettes]uint8{}
	rtPalScaleB = [chibiten.CRAMPalettes]uint8{}
	rtPlaneA = planeState{}
	rtPlaneB = planeState{}
	rtMusicPlayer.Stop()
	rtMusicAssetID = 0
	for i := 0; i < sfxPlayerCount; i++ {
		rtSFXPlayers[i].Stop()
		rtSFXAssetIDs[i] = 0
	}
	rtSFXNextSlot = 0
	rtPCMState = pcmEnvelopeState{}
}

// SetActiveScreen binds s as the target chibiten.Screen for direct unit testing.
func SetActiveScreen(s *chibiten.Screen) {
	activeScreen = s
}

// RunGameLoop starts the main 60 FPS frame loop on Mega Drive hardware or desktop host.
func RunGameLoop(update func() error, draw func(screen ImageHandle), layout func(w, h int) (int, int)) error {
	if !rtBooted {
		panic("ebitenrt: RunGameLoop called before Boot")
	}
	rtGameInst = rtGame{
		update: update,
		draw:   draw,
		layout: layout,
	}
	return chibiten.Run(&rtGameInst)
}

// BeginFrame advances frame-stepped baked audio streams.
func BeginFrame() {
	if rtMusicPlayer.Playing() {
		rtMusicPlayer.Step()
	}
	for i := 0; i < sfxPlayerCount; i++ {
		if rtSFXPlayers[i].Playing() {
			rtSFXPlayers[i].Step()
		}
	}
	stepPCMToPSG()
}

// BeginDraw prepares the active screen for a frame's DrawImage calls and uploads initial assets on frame 1.
func BeginDraw() {
	if !rtBooted {
		panic("ebitenrt: BeginDraw called before Boot")
	}
	if activeScreen == nil {
		panic("ebitenrt: BeginDraw called with nil active Screen")
	}
	if !rtUploaded {
		ensureUploaded(activeScreen)
	}
	activeScreen.ClearSprites()
	nextSpriteSlot = 0
}

// EndFrame finalizes frame staging on the active screen.
func EndFrame() {
	if activeScreen != nil {
		if rtPlaneA.hLineNeedFlush {
			activeScreen.SetHScrollLines(chibiten.PlaneA, rtPlaneA.hLines)
			rtPlaneA.hLineNeedFlush = false
		} else if rtPlaneA.hStripNeedFlush {
			activeScreen.SetHScrollStrips(chibiten.PlaneA, rtPlaneA.hStrips)
			rtPlaneA.hStripNeedFlush = false
		}
		if rtPlaneB.hLineNeedFlush {
			activeScreen.SetHScrollLines(chibiten.PlaneB, rtPlaneB.hLines)
			rtPlaneB.hLineNeedFlush = false
		} else if rtPlaneB.hStripNeedFlush {
			activeScreen.SetHScrollStrips(chibiten.PlaneB, rtPlaneB.hStrips)
			rtPlaneB.hStripNeedFlush = false
		}
		activeScreen.Commit()
	}
}

func ensureUploaded(s *chibiten.Screen) {
	if rtUploaded || s == nil {
		return
	}
	tileCount := len(rtTileBytes) / 32
	if (len(rtTileBytes) % 32) != 0 {
		panic("ebitenrt: tileBytes length must be a multiple of 32")
	}

	s.SetDisplayEnabled(false)
	if 1+tileCount > int(chibiten.MaxTiles) {
		panic("ebitenrt: baked tile count exceeds 1536-tile contiguous VRAM budget (overlaps Plane A at 0xC000)")
	}

	if tileCount > 0 {
		s.LoadRawTiles(1, rtTileBytes, uint16(tileCount))
	}

	if rtPalettesValid {
		for pal := uint8(0); pal < chibiten.CRAMPalettes; pal++ {
			for idx := uint8(0); idx < chibiten.ColorsPerPalette; idx++ {
				s.SetPaletteEntry(pal, idx, rtBasePalettes[pal][idx])
			}
		}
	}

	for id := 1; id < len(rtAssets); id++ {
		d := &rtAssets[id]
		switch d.Role {
		case RolePlaneA:
			uploadPlaneInitial(s, chibiten.PlaneA, d.DataWords, d.MapW, d.MapH)
			rtPlaneA.assetID = uint16(id)
			rtPlaneA.streamInit = true
			rtPlaneA.prevCol = 0
			rtPlaneA.prevRow = 0
		case RolePlaneB:
			uploadPlaneInitial(s, chibiten.PlaneB, d.DataWords, d.MapW, d.MapH)
			rtPlaneB.assetID = uint16(id)
			rtPlaneB.streamInit = true
			rtPlaneB.prevCol = 0
			rtPlaneB.prevRow = 0
		case RoleWindow:
			uploadPlaneInitial(s, chibiten.PlaneWindow, d.DataWords, d.MapW, d.MapH)
			rtWindowRowOff = 0
		}
	}

	s.Commit()
	s.SetDisplayEnabled(true)
	s.SyncNextVBlank()
	rtUploaded = true
}

func uploadPlaneInitial(s *chibiten.Screen, plane chibiten.Plane, words []uint16, mapW, mapH uint16) {
	if len(words) == 0 || mapW == 0 || mapH == 0 {
		return
	}
	copyW := mapW
	if copyW > planeCellsW {
		copyW = planeCellsW
	}
	copyH := mapH
	if copyH > planeCellsH {
		copyH = planeCellsH
	}
	for row := uint16(0); row < copyH; row++ {
		off := uint32(row) * uint32(mapW)
		end := off + uint32(copyW)
		if end > uint32(len(words)) {
			panic("ebitenrt: plane nametable DataWords truncated")
		}
		s.MapHLine(plane, words[off:end], 0, row, copyW)
	}
}

func parseAssetCookie(raw []byte) uint16 {
	if len(raw) != 8 || raw[0] != 'C' || raw[1] != 'H' || raw[2] != 'B' || raw[3] != 'A' {
		panic("ebitenrt: invalid CHBA asset cookie")
	}
	id := (uint16(raw[4]) << 8) | uint16(raw[5])
	if id == 0 || int(id) >= len(rtAssets) {
		panic("ebitenrt: asset ID out of range")
	}
	return id
}

// DecodeAsset validates an 8-byte CHBA asset cookie and returns its ImageHandle.
func DecodeAsset(raw []byte) ImageHandle {
	if !rtBooted {
		panic("ebitenrt: DecodeAsset called before Boot")
	}
	id := parseAssetCookie(raw)
	desc := &rtAssets[id]
	if desc.Role == RoleNone || desc.Role == RoleMusic || desc.Role == RoleSFX {
		panic("ebitenrt: DecodeAsset called on non-image asset")
	}
	return ImageHandle{
		AssetID: id,
		SubW:    int16(desc.WidthPx),
		SubH:    int16(desc.HeightPx),
	}
}

// SubImage returns a cropped ImageHandle over img covering [x0, y0) to [x1, y1).
func SubImage(img ImageHandle, x0, y0, x1, y1 int32) ImageHandle {
	if (img.Flags & ImageFlagScreen) != 0 {
		panic("ebitenrt: SubImage is not supported on ScreenImage")
	}
	if img.AssetID == 0 || int(img.AssetID) >= len(rtAssets) {
		panic("ebitenrt: SubImage called on invalid ImageHandle")
	}
	desc := &rtAssets[img.AssetID]
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	maxW := int32(desc.WidthPx)
	maxH := int32(desc.HeightPx)
	if x1 > maxW {
		x1 = maxW
	}
	if y1 > maxH {
		y1 = maxH
	}
	w := x1 - x0
	h := y1 - y0
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	return ImageHandle{
		AssetID: img.AssetID,
		SubX:    int16(x0),
		SubY:    int16(y0),
		SubW:    int16(w),
		SubH:    int16(h),
		Flags:   img.Flags,
	}
}

// Bounds returns (0, 0, width, height) for img or the 320x224 display bounds for ScreenImage.
func Bounds(img ImageHandle) (x0, y0, x1, y1 int32) {
	if (img.Flags & ImageFlagScreen) != 0 {
		return 0, 0, screenWidthPx, screenHeightPx
	}
	if img.AssetID == 0 || int(img.AssetID) >= len(rtAssets) {
		panic("ebitenrt: Bounds called on invalid ImageHandle")
	}
	if img.SubW > 0 && img.SubH > 0 {
		return 0, 0, int32(img.SubW), int32(img.SubH)
	}
	desc := &rtAssets[img.AssetID]
	return 0, 0, int32(desc.WidthPx), int32(desc.HeightPx)
}

// Fill sets CRAM palette 0 index 0 to the quantized BGR333 color and selects it as backdrop.
func Fill(r, g, b uint8) {
	if activeScreen == nil {
		panic("ebitenrt: Fill called with nil active Screen")
	}
	if !rtUploaded {
		ensureUploaded(activeScreen)
	}
	r3 := r >> 5
	g3 := g >> 5
	b3 := b >> 5
	if rtFillValid && rtFillR == r3 && rtFillG == g3 && rtFillB == b3 {
		return
	}
	rtFillValid = true
	rtFillR = r3
	rtFillG = g3
	rtFillB = b3
	activeScreen.SetPaletteColor(0, 0, r3, g3, b3)
	activeScreen.SetBackdrop(0, 0)
}

// DrawImage renders img onto the active Mega Drive plane, window, or sprite hardware layer.
func DrawImage(img ImageHandle, op *DrawImageOptions) {
	if activeScreen == nil {
		panic("ebitenrt: DrawImage called with nil active Screen")
	}
	if !rtBooted {
		panic("ebitenrt: DrawImage called before Boot")
	}
	if !rtUploaded {
		ensureUploaded(activeScreen)
	}
	if (img.Flags & ImageFlagScreen) != 0 {
		return
	}
	if img.AssetID == 0 || int(img.AssetID) >= len(rtAssets) {
		panic("ebitenrt: DrawImage called with invalid AssetID")
	}

	desc := &rtAssets[img.AssetID]
	imgW := img.SubW
	imgH := img.SubH
	if imgW <= 0 {
		imgW = int16(desc.WidthPx)
	}
	if imgH <= 0 {
		imgH = int16(desc.HeightPx)
	}

	var drawX, drawY int16
	var flipX, flipY bool
	var hasColorScale bool
	var csR, csG, csB uint8
	if op != nil {
		drawX = op.GeoM.TX
		drawY = op.GeoM.TY
		flipX = op.GeoM.FlipX
		flipY = op.GeoM.FlipY
		if flipX {
			drawX -= imgW
		}
		if flipY {
			drawY -= imgH
		}
		if op.ColorScale.Active {
			hasColorScale = true
			csR = op.ColorScale.R
			csG = op.ColorScale.G
			csB = op.ColorScale.B
		}
	}

	applyAssetColorScale(activeScreen, desc.Pal, hasColorScale, csR, csG, csB)

	switch desc.Role {
	case RolePlaneA:
		drawPlane(activeScreen, chibiten.PlaneA, &rtPlaneA, desc, img, drawX, drawY)
	case RolePlaneB:
		drawPlane(activeScreen, chibiten.PlaneB, &rtPlaneB, desc, img, drawX, drawY)
	case RoleWindow:
		drawWindow(activeScreen, desc, drawY)
	case RoleSprite:
		drawSprite(activeScreen, desc, img, drawX, drawY, flipX, flipY)
	default:
		panic("ebitenrt: DrawImage called on unsupported asset role")
	}
}

func applyAssetColorScale(s *chibiten.Screen, pal uint8, active bool, r, g, b uint8) {
	if !rtPalettesValid || pal >= chibiten.CRAMPalettes {
		return
	}
	if !active {
		if !rtPalScaled[pal] {
			return
		}
		s.SetPaletteColors(pal*chibiten.ColorsPerPalette+1, rtBasePalettes[pal][1:])
		rtPalScaled[pal] = false
		return
	}
	if rtPalScaled[pal] && rtPalScaleR[pal] == r && rtPalScaleG[pal] == g && rtPalScaleB[pal] == b {
		return
	}
	rScale := uint16(r) + 1
	gScale := uint16(g) + 1
	bScale := uint16(b) + 1
	var scaled [chibiten.ColorsPerPalette - 1]chibiten.Color
	base := &rtBasePalettes[pal]
	for idx := uint8(1); idx < chibiten.ColorsPerPalette; idx++ {
		c := base[idx].Raw()
		r3 := (((c >> 1) & 0x07) * rScale) >> 8
		g3 := (((c >> 5) & 0x07) * gScale) >> 8
		b3 := (((c >> 9) & 0x07) * bScale) >> 8
		scaled[idx-1] = chibiten.ColorFromRaw(((b3 & 0x07) << 9) | ((g3 & 0x07) << 5) | ((r3 & 0x07) << 1))
	}
	s.SetPaletteColors(pal*chibiten.ColorsPerPalette+1, scaled[:])
	rtPalScaled[pal] = true
	rtPalScaleR[pal] = r
	rtPalScaleG[pal] = g
	rtPalScaleB[pal] = b
}

func drawPlane(s *chibiten.Screen, plane chibiten.Plane, st *planeState, desc *AssetDesc, img ImageHandle, drawX, drawY int16) {
	hOff := drawX - img.SubX
	if img.SubW > 0 && img.SubH > 0 && img.SubH < int16(desc.HeightPx) {
		yStart := int(img.SubY)
		yEnd := int(img.SubY) + int(img.SubH)
		if yStart < 0 {
			yStart = 0
		}
		if yEnd > screenHeightPx {
			yEnd = screenHeightPx
		}
		if (desc.Flags & FlagHLine) != 0 {
			if st.hStripDirty {
				s.ClearHScrollStrips(plane)
				st.hStripDirty = false
				st.hStripNeedFlush = false
			}
			for y := yStart; y < yEnd; y++ {
				st.hLines[y] = hOff
			}
			st.hLineDirty = true
			st.hLineNeedFlush = true
			return
		}
		if st.hLineDirty {
			s.ClearHScrollLines(plane)
			st.hLineDirty = false
			st.hLineNeedFlush = false
		}
		startRow := yStart >> 3
		endRow := (yEnd + 7) >> 3
		if endRow > 28 {
			endRow = 28
		}
		for row := startRow; row < endRow; row++ {
			st.hStrips[row] = hOff
		}
		st.hStripDirty = true
		st.hStripNeedFlush = true
		return
	}

	if st.hStripDirty {
		s.ClearHScrollStrips(plane)
		st.hStripDirty = false
		st.hStripNeedFlush = false
	}
	if st.hLineDirty {
		s.ClearHScrollLines(plane)
		st.hLineDirty = false
		st.hLineNeedFlush = false
	}

	vOff := -drawY + img.SubY
	s.SetScroll(plane, hOff, vOff)

	if desc.MapW > planeCellsW || desc.MapH > planeCellsH {
		streamPlaneTiles(s, plane, st, desc, -hOff, vOff)
	}
}

func streamPlaneTiles(s *chibiten.Screen, plane chibiten.Plane, st *planeState, desc *AssetDesc, camX, camY int16) {
	mapW := int32(desc.MapW)
	mapH := int32(desc.MapH)
	if mapW == 0 || mapH == 0 || len(desc.DataWords) == 0 {
		return
	}

	var newCol int32
	if desc.MapW > planeCellsW {
		newCol = int32(camX) >> 3
		if newCol < 0 {
			newCol = 0
		}
		maxCol := mapW - 40
		if maxCol < 0 {
			maxCol = 0
		}
		if newCol > maxCol {
			newCol = maxCol
		}
	}

	var newRow int32
	if desc.MapH > planeCellsH {
		newRow = int32(camY) >> 3
		if newRow < 0 {
			newRow = 0
		}
		maxRow := mapH - 28
		if maxRow < 0 {
			maxRow = 0
		}
		if newRow > maxRow {
			newRow = maxRow
		}
	}

	if !st.streamInit {
		st.prevCol = newCol
		st.prevRow = newRow
		st.streamInit = true
	}

	if desc.MapW > planeCellsW && newCol != st.prevCol {
		if newCol > st.prevCol {
			diff := newCol - st.prevCol
			startC := st.prevCol + planeCellsW
			if diff >= planeCellsW {
				startC = newCol
			}
			endC := newCol + planeCellsW
			for c := startC; c < endC; c++ {
				writePlaneCol(s, plane, desc.DataWords, mapW, mapH, c, st.prevRow)
			}
		} else {
			diff := st.prevCol - newCol
			endC := st.prevCol
			if diff >= planeCellsW {
				endC = newCol + planeCellsW
			}
			for c := newCol; c < endC; c++ {
				writePlaneCol(s, plane, desc.DataWords, mapW, mapH, c, st.prevRow)
			}
		}
		st.prevCol = newCol
	}

	if desc.MapH > planeCellsH && newRow != st.prevRow {
		if newRow > st.prevRow {
			diff := newRow - st.prevRow
			startR := st.prevRow + planeCellsH
			if diff >= planeCellsH {
				startR = newRow
			}
			endR := newRow + planeCellsH
			for r := startR; r < endR; r++ {
				writePlaneRow(s, plane, desc.DataWords, mapW, mapH, r, st.prevCol)
			}
		} else {
			diff := st.prevRow - newRow
			endR := st.prevRow
			if diff >= planeCellsH {
				endR = newRow + planeCellsH
			}
			for r := newRow; r < endR; r++ {
				writePlaneRow(s, plane, desc.DataWords, mapW, mapH, r, st.prevCol)
			}
		}
		st.prevRow = newRow
	}
}

func writePlaneCol(s *chibiten.Screen, plane chibiten.Plane, words []uint16, mapW, mapH, col, startRow int32) {
	if col < 0 || col >= mapW {
		return
	}
	rows := mapH
	if rows > planeCellsH {
		rows = planeCellsH
	}
	r0 := startRow
	if r0 < 0 {
		r0 = 0
	}
	if r0+rows > mapH {
		rows = mapH - r0
	}
	if rows <= 0 {
		return
	}
	vramX := uint16(col & (planeCellsW - 1))
	idx := r0*mapW + col
	for i := int32(0); i < rows; i++ {
		rtColBuf[i] = words[idx]
		idx += mapW
	}
	vramY := uint16(r0 & (planeCellsH - 1))
	first := int32(planeCellsH) - int32(vramY)
	if first >= rows {
		s.MapVLine(plane, rtColBuf[:rows], vramX, vramY, uint16(rows))
		return
	}
	s.MapVLine(plane, rtColBuf[:first], vramX, vramY, uint16(first))
	s.MapVLine(plane, rtColBuf[first:rows], vramX, 0, uint16(rows-first))
}

func writePlaneRow(s *chibiten.Screen, plane chibiten.Plane, words []uint16, mapW, mapH, row, startCol int32) {
	if row < 0 || row >= mapH {
		return
	}
	cols := mapW
	if cols > planeCellsW {
		cols = planeCellsW
	}
	c0 := startCol
	if c0 < 0 {
		c0 = 0
	}
	if c0+cols > mapW {
		cols = mapW - c0
	}
	if cols <= 0 {
		return
	}
	vramY := uint16(row & (planeCellsH - 1))
	base := row*mapW + c0
	for i := int32(0); i < cols; i++ {
		rtRowBuf[i] = words[base+i]
	}
	vramX := uint16(c0 & (planeCellsW - 1))
	first := int32(planeCellsW) - int32(vramX)
	if first >= cols {
		s.MapHLine(plane, rtRowBuf[:cols], vramX, vramY, uint16(cols))
		return
	}
	s.MapHLine(plane, rtRowBuf[:first], vramX, vramY, uint16(first))
	s.MapHLine(plane, rtRowBuf[first:cols], 0, vramY, uint16(cols-first))
}

func drawWindow(s *chibiten.Screen, desc *AssetDesc, drawY int16) {
	hCells := uint8((int(desc.HeightPx) + 7) >> 3)
	if hCells == 0 {
		if !rtWinConfigured || rtWinDown || rtWinCells != 0 {
			s.SetWindow(false, 0, false, 0)
			rtWinConfigured = true
			rtWinDown = false
			rtWinCells = 0
		}
		return
	}
	if drawY >= screenHeightPx/2 {
		startRow := uint16(drawY >> 3)
		if startRow > 28 {
			startRow = 28
		}
		if startRow != rtWindowRowOff && desc.MapW > 0 && desc.MapH > 0 && len(desc.DataWords) > 0 {
			copyW := desc.MapW
			if copyW > planeCellsW {
				copyW = planeCellsW
			}
			for r := uint16(0); r < desc.MapH && startRow+r < planeCellsH; r++ {
				off := uint32(r) * uint32(desc.MapW)
				end := off + uint32(copyW)
				if end <= uint32(len(desc.DataWords)) {
					s.MapHLine(chibiten.PlaneWindow, desc.DataWords[off:end], 0, startRow+r, copyW)
				}
			}
			rtWindowRowOff = startRow
		}
		sr := uint8(startRow)
		if !rtWinConfigured || !rtWinDown || rtWinCells != sr {
			s.SetWindow(false, 0, true, sr)
			rtWinConfigured = true
			rtWinDown = true
			rtWinCells = sr
		}
		return
	}

	bottomCells := uint8((int(drawY) + int(desc.HeightPx) + 7) >> 3)
	if bottomCells > 28 {
		bottomCells = 28
	}
	if rtWindowRowOff != 0 && desc.MapW > 0 && desc.MapH > 0 && len(desc.DataWords) > 0 {
		uploadPlaneInitial(s, chibiten.PlaneWindow, desc.DataWords, desc.MapW, desc.MapH)
		rtWindowRowOff = 0
	}
	if !rtWinConfigured || rtWinDown || rtWinCells != bottomCells {
		s.SetWindow(false, 0, false, bottomCells)
		rtWinConfigured = true
		rtWinDown = false
		rtWinCells = bottomCells
	}
}

func fastDivPositiveInt(v, d int) int {
	switch d {
	case 8:
		return v >> 3
	case 16:
		return v >> 4
	case 32:
		return v >> 5
	case 64:
		return v >> 6
	default:
		return v / d
	}
}

func drawSprite(s *chibiten.Screen, desc *AssetDesc, img ImageHandle, drawX, drawY int16, flipX, flipY bool) {
	fw := int(desc.FrameW)
	fh := int(desc.FrameH)
	if fw <= 0 {
		fw = int(desc.WidthPx)
	}
	if fh <= 0 {
		fh = int(desc.HeightPx)
	}
	if fw <= 0 || fh <= 0 {
		return
	}

	if (desc.Flags&(FlagShadow|FlagHighlight)) != 0 && !rtHighlightShadow {
		s.SetHighlightShadow(true)
		rtHighlightShadow = true
	}

	fwTiles := fw >> 3
	fhTiles := fh >> 3
	tilesPerFrame := fwTiles * fhTiles
	framesX := fastDivPositiveInt(int(desc.WidthPx), fw)
	if framesX <= 0 {
		framesX = 1
	}

	fx := 0
	fy := 0
	if img.SubX > 0 {
		fx = fastDivPositiveInt(int(img.SubX), fw)
	}
	if img.SubY > 0 {
		fy = fastDivPositiveInt(int(img.SubY), fh)
	}
	frameIdx := fy*framesX + fx
	frameBaseTile := desc.FirstTile + uint16(frameIdx*tilesPerFrame)
	prio := (desc.Flags & FlagPrio) != 0

	if fwTiles <= 4 && fhTiles <= 4 {
		if nextSpriteSlot >= chibiten.MaxSprites {
			return
		}
		s.SetSprite(nextSpriteSlot, drawX, drawY, frameBaseTile, uint8(fwTiles), uint8(fhTiles), desc.Pal, flipX, flipY, prio)
		nextSpriteSlot++
		return
	}

	subCols := (fwTiles + 3) >> 2
	subRows := (fhTiles + 3) >> 2
	tileOff := uint16(0)

	for sy := 0; sy < subRows; sy++ {
		ch := fhTiles - (sy << 2)
		if ch > 4 {
			ch = 4
		}
		offY := sy << 5
		if flipY {
			offY = fh - offY - (ch << 3)
		}
		for sx := 0; sx < subCols; sx++ {
			cw := fwTiles - (sx << 2)
			if cw > 4 {
				cw = 4
			}
			offX := sx << 5
			if flipX {
				offX = fw - offX - (cw << 3)
			}
			if nextSpriteSlot >= chibiten.MaxSprites {
				return
			}
			s.SetSprite(
				nextSpriteSlot,
				drawX+int16(offX),
				drawY+int16(offY),
				frameBaseTile+tileOff,
				uint8(cw),
				uint8(ch),
				desc.Pal,
				flipX,
				flipY,
				prio,
			)
			nextSpriteSlot++
			tileOff += uint16(cw * ch)
		}
	}
}

// KeyPressed reports whether all buttons in btnMask are currently held on player 0.
func KeyPressed(btnMask uint16) bool {
	return input.IsHeld(0, input.Button(btnMask))
}

// KeyJustPressed reports whether all buttons in btnMask transitioned from released to pressed this frame.
func KeyJustPressed(btnMask uint16) bool {
	return input.JustPressed(0, input.Button(btnMask))
}

// KeyJustReleased reports whether all buttons in btnMask transitioned from pressed to released this frame.
func KeyJustReleased(btnMask uint16) bool {
	return input.JustReleased(0, input.Button(btnMask))
}

// DecodeAudio validates an 8-byte CHBA audio asset cookie and returns its asset ID.
func DecodeAudio(raw []byte) uint16 {
	if !rtBooted {
		panic("ebitenrt: DecodeAudio called before Boot")
	}
	id := parseAssetCookie(raw)
	desc := &rtAssets[id]
	if desc.Role != RoleMusic && desc.Role != RoleSFX {
		panic("ebitenrt: DecodeAudio called on non-audio asset")
	}
	return id
}

// PlayAudio starts playback of baked music or SFX assetID.
func PlayAudio(assetID uint16) {
	if !rtBooted {
		panic("ebitenrt: PlayAudio called before Boot")
	}
	if assetID == 0 || int(assetID) >= len(rtAssets) {
		panic("ebitenrt: PlayAudio assetID out of range")
	}
	desc := &rtAssets[assetID]
	if desc.Role != RoleMusic && desc.Role != RoleSFX {
		panic("ebitenrt: PlayAudio called on non-audio asset")
	}

	switch desc.AudioFmt {
	case AudioFmtPSG:
		if desc.Role == RoleMusic {
			rtMusicPlayer.StartBytes(desc.AudioBytes)
			rtMusicAssetID = assetID
			rtMusicPlayer.Step()
			return
		}
		slot := sfxPlayerCount
		for i := 0; i < sfxPlayerCount; i++ {
			if !rtSFXPlayers[i].Playing() {
				slot = i
				break
			}
		}
		if slot == sfxPlayerCount {
			slot = int(rtSFXNextSlot)
			rtSFXNextSlot = (rtSFXNextSlot + 1) % sfxPlayerCount
		}
		rtSFXPlayers[slot].StartSFXBytes(desc.AudioBytes)
		rtSFXAssetIDs[slot] = assetID
		rtSFXPlayers[slot].Step()

	case AudioFmtPCM8U:
		if len(desc.AudioBytes) == 0 {
			return
		}
		rate := uint32(desc.AudioRate)
		if rate == 0 {
			rate = defaultPCMHz
		}
		spf := rate / 60
		if spf == 0 {
			spf = 1
		}
		rtPCMState = pcmEnvelopeState{
			active:          true,
			assetID:         assetID,
			data:            desc.AudioBytes,
			pos:             0,
			samplesPerFrame: spf,
			rate:            rate,
		}
		stepPCMToPSG()

	case AudioFmtXGC:
		panic("ebitenrt: XGC playback requires explicit XGM driver initialization")

	default:
		panic("ebitenrt: unsupported AudioFmt in PlayAudio")
	}
}

// PauseAudio stops playback of assetID if currently active without silencing unrelated channels.
func PauseAudio(assetID uint16) {
	if assetID == 0 {
		return
	}
	stoppedMusic := false
	if rtMusicAssetID == assetID && rtMusicPlayer.Playing() {
		rtMusicPlayer.Stop()
		stoppedMusic = true
	}
	stoppedSFX := false
	for i := 0; i < sfxPlayerCount; i++ {
		if rtSFXAssetIDs[i] == assetID && rtSFXPlayers[i].Playing() {
			rtSFXPlayers[i].Stop()
			stoppedSFX = true
		}
	}
	if rtPCMState.active && rtPCMState.assetID == assetID {
		rtPCMState.active = false
		audio.SetPSGTone(psgSFXChannel, 0, 0)
	}
	anySFX := rtPCMState.active
	for i := 0; i < sfxPlayerCount; i++ {
		if rtSFXPlayers[i].Playing() {
			anySFX = true
			break
		}
	}
	if stoppedMusic {
		if !anySFX {
			audio.SilenceAll()
		} else {
			audio.SilenceFM()
		}
	} else if stoppedSFX {
		if !rtMusicPlayer.Playing() && !anySFX {
			audio.SilencePSG()
		} else if !anySFX {
			audio.SetPSGTone(psgSFXChannel, 0, 0)
		}
	}
}

// IsAudioPlaying reports whether assetID is currently playing.
func IsAudioPlaying(assetID uint16) bool {
	if assetID == 0 {
		return false
	}
	if rtMusicAssetID == assetID && rtMusicPlayer.Playing() {
		return true
	}
	for i := 0; i < sfxPlayerCount; i++ {
		if rtSFXAssetIDs[i] == assetID && rtSFXPlayers[i].Playing() {
			return true
		}
	}
	if rtPCMState.active && rtPCMState.assetID == assetID {
		return true
	}
	return false
}

func stepPCMToPSG() {
	if !rtPCMState.active {
		return
	}
	n := uint32(len(rtPCMState.data))
	if rtPCMState.pos >= n {
		rtPCMState.active = false
		audio.SetPSGTone(psgSFXChannel, 0, 0)
		return
	}
	start := rtPCMState.pos
	end := start + rtPCMState.samplesPerFrame
	if end > n {
		end = n
	}

	var minV uint8 = 255
	var maxV uint8 = 0
	var crossings uint8
	prevHigh := rtPCMState.data[start] >= 128
	for i := start; i < end; i += 8 {
		s := rtPCMState.data[i]
		if s < minV {
			minV = s
		}
		if s > maxV {
			maxV = s
		}
		high := s >= 128
		if high != prevHigh {
			if crossings < 63 {
				crossings++
			}
			prevHigh = high
		}
	}
	rtPCMState.pos = end

	amp := maxV - minV
	if amp < 8 {
		audio.SetPSGTone(psgSFXChannel, 0, 0)
		return
	}
	vol := amp >> 4
	if vol == 0 {
		vol = 1
	} else if vol > 15 {
		vol = 15
	}

	period := pcmCrossPeriodLUT[crossings]
	audio.SetPSGTone(psgSFXChannel, period, vol)
}
