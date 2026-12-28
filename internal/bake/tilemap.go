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

package bake

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/danicat/chibiten/internal/hal/md"
)

const (
	tiledFlipH   uint32 = 0x80000000
	tiledFlipV   uint32 = 0x40000000
	tiledFlipD   uint32 = 0x20000000
	tiledGIDMask uint32 = 0x1FFFFFFF
)

// SpawnKind codes emitted into BakedSpawn.Kind and assets_gen.go.
const (
	SpawnKindGeneric uint8 = 0
	SpawnKindPlayer  uint8 = 1
	SpawnKindDoor    uint8 = 2
	SpawnKindAltar   uint8 = 3
	SpawnKindSwitch  uint8 = 4
	SpawnKindEnemy   uint8 = 5
	SpawnKindPickup  uint8 = 6
)

type tmjMap struct {
	Width       int          `json:"width"`
	Height      int          `json:"height"`
	TileWidth   int          `json:"tilewidth"`
	TileHeight  int          `json:"tileheight"`
	Orientation string       `json:"orientation"`
	Infinite    bool         `json:"infinite"`
	Tilesets    []tmjTileset `json:"tilesets"`
	Layers      []tmjLayer   `json:"layers"`
}

type tmjTileset struct {
	FirstGID   uint32    `json:"firstgid"`
	Source     string    `json:"source,omitempty"`
	Name       string    `json:"name,omitempty"`
	Image      string    `json:"image,omitempty"`
	TileWidth  int       `json:"tilewidth,omitempty"`
	TileHeight int       `json:"tileheight,omitempty"`
	Columns    int       `json:"columns,omitempty"`
	TileCount  int       `json:"tilecount,omitempty"`
	Tiles      []tmjTile `json:"tiles,omitempty"`
}

type tmjTile struct {
	ID         int           `json:"id"`
	Type       string        `json:"type,omitempty"`
	Class      string        `json:"class,omitempty"`
	Properties []tmjProperty `json:"properties,omitempty"`
}

type tmjLayer struct {
	Name        string        `json:"name"`
	Type        string        `json:"type"`
	Width       int           `json:"width"`
	Height      int           `json:"height"`
	Encoding    string        `json:"encoding,omitempty"`
	Compression string        `json:"compression,omitempty"`
	Data        []uint32      `json:"data,omitempty"`
	Objects     []tmjObject   `json:"objects,omitempty"`
	Layers      []tmjLayer    `json:"layers,omitempty"`
	Properties  []tmjProperty `json:"properties,omitempty"`
}

type tmjObject struct {
	ID         int           `json:"id"`
	Name       string        `json:"name"`
	Type       string        `json:"type"`
	Class      string        `json:"class"`
	X          float64       `json:"x"`
	Y          float64       `json:"y"`
	Width      float64       `json:"width"`
	Height     float64       `json:"height"`
	Properties []tmjProperty `json:"properties,omitempty"`
}

type tmjProperty struct {
	Name  string          `json:"name"`
	Type  string          `json:"type"`
	Value json.RawMessage `json:"value"`
}

type jsonRoomMap struct {
	Width     int             `json:"width"`
	Height    int             `json:"height"`
	Tileset   string          `json:"tileset,omitempty"`
	Palette   string          `json:"palette,omitempty"`
	PaletteID *int            `json:"palette_id,omitempty"`
	ZeroBased bool            `json:"zero_based,omitempty"`
	PlaneA    *jsonLayerSpec  `json:"plane_a,omitempty"`
	PlaneB    *jsonLayerSpec  `json:"plane_b,omitempty"`
	Window    *jsonLayerSpec  `json:"window,omitempty"`
	Collision []uint8         `json:"collision,omitempty"`
	Spawns    []jsonSpawnSpec `json:"spawns,omitempty"`
}

type jsonLayerSpec struct {
	Width     int     `json:"width,omitempty"`
	Height    int     `json:"height,omitempty"`
	Tileset   string  `json:"tileset,omitempty"`
	Palette   string  `json:"palette,omitempty"`
	PaletteID *int    `json:"palette_id,omitempty"`
	Priority  *bool   `json:"priority,omitempty"`
	ZeroBased *bool   `json:"zero_based,omitempty"`
	Data      []int64 `json:"data"`
}

func (l *jsonLayerSpec) UnmarshalJSON(raw []byte) error {
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "[") {
		var arr []int64
		if err := json.Unmarshal(raw, &arr); err != nil {
			return err
		}
		l.Data = arr
		return nil
	}
	type alias jsonLayerSpec
	var obj alias
	if err := json.Unmarshal(raw, &obj); err != nil {
		return err
	}
	*l = jsonLayerSpec(obj)
	return nil
}

type jsonSpawnSpec struct {
	Kind   string `json:"kind"`
	Name   string `json:"name,omitempty"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"w,omitempty"`
	Height int    `json:"h,omitempty"`
	Target string `json:"target,omitempty"`
	Param  int    `json:"param,omitempty"`
	Flags  int    `json:"flags,omitempty"`
}

type resolvedTileset struct {
	firstGID uint32
	img      *BakedImage
}

func bakeSceneTilemap(proj *BakedProject, sc *BakedScene, spec TilemapSpec, baseDir string, alloc allocAssetFn) (*BakedTilemap, error) {
	if strings.TrimSpace(spec.Path) == "" {
		return nil, fmt.Errorf("bake: tilemap %q in scene %q has empty path", spec.Name, sc.Name)
	}
	fullPath := spec.Path
	if !filepath.IsAbs(fullPath) {
		fullPath = filepath.Join(baseDir, fullPath)
	}
	raw, err := os.ReadFile(fullPath)
	if err != nil {
		return nil, fmt.Errorf("bake: read tilemap %q: %w", spec.Path, err)
	}

	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, fmt.Errorf("bake: parse tilemap %q: %w", spec.Path, err)
	}

	assetID, constName, err := alloc("Asset", qualifySceneAssetName(sc, spec.Name), KindTilemap, sc.ID)
	if err != nil {
		return nil, err
	}

	isTMJ := strings.EqualFold(filepath.Ext(spec.Path), ".tmj")
	if _, hasLayers := probe["layers"]; hasLayers {
		isTMJ = true
	}

	if isTMJ {
		var tmj tmjMap
		if err := json.Unmarshal(raw, &tmj); err != nil {
			return nil, fmt.Errorf("bake: parse Tiled .tmj %q: %w", spec.Path, err)
		}
		return compileTMJRoomMap(proj, sc, spec, fullPath, assetID, constName, &tmj, baseDir, alloc)
	}

	var jmap jsonRoomMap
	if err := json.Unmarshal(raw, &jmap); err != nil {
		return nil, fmt.Errorf("bake: parse JSON room map %q: %w", spec.Path, err)
	}
	return compileJSONRoomMap(proj, sc, spec, assetID, constName, &jmap, alloc)
}

func compileTMJRoomMap(
	proj *BakedProject,
	sc *BakedScene,
	spec TilemapSpec,
	fullMapPath string,
	assetID uint16,
	constName string,
	tmj *tmjMap,
	baseDir string,
	alloc allocAssetFn,
) (*BakedTilemap, error) {
	if tmj.Infinite {
		return nil, fmt.Errorf("bake: Tiled map %q uses infinite mode, which is not supported", spec.Path)
	}
	if tmj.Orientation != "" && tmj.Orientation != "orthogonal" {
		return nil, fmt.Errorf("bake: Tiled map %q orientation %q must be orthogonal", spec.Path, tmj.Orientation)
	}
	if tmj.Width <= 0 || tmj.Height <= 0 {
		return nil, fmt.Errorf("bake: Tiled map %q has invalid dimensions %dx%d", spec.Path, tmj.Width, tmj.Height)
	}
	tw, th := tmj.TileWidth, tmj.TileHeight
	if tw == 0 {
		tw = 8
	}
	if th == 0 {
		th = 8
	}
	if (tw != 8 && tw != 16) || tw != th {
		return nil, fmt.Errorf("bake: Tiled map %q tile size %dx%d must be 8x8 or 16x16", spec.Path, tw, th)
	}
	scale := tw / 8
	outW := tmj.Width * scale
	outH := tmj.Height * scale

	defaultPal, err := resolveOrCreateScenePalette(proj, sc, spec.Palette, spec.PaletteID, alloc)
	if err != nil {
		return nil, fmt.Errorf("bake: tilemap %q: %w", spec.Path, err)
	}

	mapDir := filepath.Dir(fullMapPath)
	tilesets, err := resolveTMJTilesets(proj, sc, tmj.Tilesets, mapDir, baseDir, defaultPal, spec.Path, alloc)
	if err != nil {
		return nil, err
	}

	out := &BakedTilemap{
		AssetID:   assetID,
		ConstName: constName,
		Name:      spec.Name,
		SceneID:   sc.ID,
		Width:     uint16(outW),
		Height:    uint16(outH),
	}

	var walkLayers func([]tmjLayer) error
	walkLayers = func(layers []tmjLayer) error {
		for _, layer := range layers {
			switch layer.Type {
			case "group":
				if err := walkLayers(layer.Layers); err != nil {
					return err
				}
			case "objectgroup":
				for _, obj := range layer.Objects {
					out.Spawns = append(out.Spawns, tmjObjectToSpawn(obj))
				}
			case "tilelayer":
				if layer.Encoding == "base64" || layer.Compression != "" {
					return fmt.Errorf("bake: Tiled layer %q in %q uses encoding=%q compression=%q (uncompressed JSON array data is required)",
						layer.Name, spec.Path, layer.Encoding, layer.Compression)
				}
				lw := layer.Width
				lh := layer.Height
				if lw == 0 {
					lw = tmj.Width
				}
				if lh == 0 {
					lh = tmj.Height
				}
				if lw <= 0 || lh <= 0 || lw > tmj.Width || lh > tmj.Height {
					return fmt.Errorf("bake: Tiled layer %q in %q has invalid size %dx%d (map %dx%d)",
						layer.Name, spec.Path, lw, lh, tmj.Width, tmj.Height)
				}
				if len(layer.Data) != lw*lh {
					return fmt.Errorf("bake: Tiled layer %q in %q has %d cells, want %d (%dx%d)",
						layer.Name, spec.Path, len(layer.Data), lw*lh, lw, lh)
				}

				role := resolveTMJLayerRole(layer)
				if role == "collision" {
					colGrid := make([]byte, outW*outH)
					for y := 0; y < lh; y++ {
						for x := 0; x < lw; x++ {
							rawGID := layer.Data[y*lw+x] & tiledGIDMask
							if rawGID == 0 {
								continue
							}
							val := byte(1)
							if ts, ok := findTMJTileset(tilesets, rawGID); ok {
								localID := rawGID - ts.firstGID + 1
								if localID > 0 && localID <= 255 {
									val = byte(localID)
								}
							}
							for sy := 0; sy < scale; sy++ {
								for sx := 0; sx < scale; sx++ {
									ox := x*scale + sx
									oy := y*scale + sy
									colGrid[oy*outW+ox] = val
								}
							}
						}
					}
					out.Collision = colGrid
					continue
				}

				pal, prio, err := resolveTMJLayerStyle(proj, sc, spec, layer, role, defaultPal, alloc)
				if err != nil {
					return fmt.Errorf("bake: Tiled layer %q in %q: %w", layer.Name, spec.Path, err)
				}

				planeBytes := make([]byte, outW*outH*2)
				for y := 0; y < lh; y++ {
					for x := 0; x < lw; x++ {
						gid := layer.Data[y*lw+x]
						if (gid & tiledGIDMask) == 0 {
							continue
						}
						if (gid & tiledFlipD) != 0 {
							return fmt.Errorf("bake: Tiled layer %q in %q at (%d, %d) uses diagonal/90-degree flip (not supported by Mega Drive VDP)",
								layer.Name, spec.Path, x, y)
						}
						hFlip := (gid & tiledFlipH) != 0
						vFlip := (gid & tiledFlipV) != 0
						rawGID := gid & tiledGIDMask

						ts, ok := findTMJTileset(tilesets, rawGID)
						if !ok || ts.img == nil {
							return fmt.Errorf("bake: Tiled layer %q in %q at (%d, %d) references unknown GID %d",
								layer.Name, spec.Path, x, y, rawGID)
						}
						localID := int(rawGID - ts.firstGID)
						if scale == 1 {
							cell, err := packTilesetCell(ts.img, localID, pal.Slot, hFlip, vFlip, prio, spec.Path, layer.Name, x, y)
							if err != nil {
								return err
							}
							off := (y*outW + x) * 2
							planeBytes[off] = byte(cell >> 8)
							planeBytes[off+1] = byte(cell)
						} else {
							metaCols := int(ts.img.WidthTiles) / scale
							if metaCols <= 0 {
								return fmt.Errorf("bake: tileset %q too narrow (%d tiles) for %dx%d metatiles", ts.img.Name, ts.img.WidthTiles, tw, th)
							}
							mx := localID % metaCols
							my := localID / metaCols
							for sy := 0; sy < scale; sy++ {
								srcSY := sy
								if vFlip {
									srcSY = scale - 1 - sy
								}
								for sx := 0; sx < scale; sx++ {
									srcSX := sx
									if hFlip {
										srcSX = scale - 1 - sx
									}
									tileX := mx*scale + srcSX
									tileY := my*scale + srcSY
									subIdx := tileY*int(ts.img.WidthTiles) + tileX
									cell, err := packTilesetCell(ts.img, subIdx, pal.Slot, hFlip, vFlip, prio, spec.Path, layer.Name, x, y)
									if err != nil {
										return err
									}
									ox := x*scale + sx
									oy := y*scale + sy
									off := (oy*outW + ox) * 2
									planeBytes[off] = byte(cell >> 8)
									planeBytes[off+1] = byte(cell)
								}
							}
						}
					}
				}

				switch role {
				case "plane_a":
					out.PlaneA = planeBytes
				case "plane_b":
					out.PlaneB = planeBytes
				case "window":
					out.Window = planeBytes
				}
			}
		}
		return nil
	}

	if err := walkLayers(tmj.Layers); err != nil {
		return nil, err
	}
	return out, nil
}

func compileJSONRoomMap(
	proj *BakedProject,
	sc *BakedScene,
	spec TilemapSpec,
	assetID uint16,
	constName string,
	jmap *jsonRoomMap,
	alloc allocAssetFn,
) (*BakedTilemap, error) {
	if jmap.Width <= 0 || jmap.Height <= 0 {
		return nil, fmt.Errorf("bake: JSON room map %q has invalid dimensions %dx%d", spec.Path, jmap.Width, jmap.Height)
	}

	defaultPalName := spec.Palette
	defaultPalID := spec.PaletteID
	if defaultPalName == "" && jmap.Palette != "" {
		defaultPalName = jmap.Palette
	}
	if defaultPalID == nil && jmap.PaletteID != nil {
		defaultPalID = jmap.PaletteID
	}
	defaultPal, err := resolveOrCreateScenePalette(proj, sc, defaultPalName, defaultPalID, alloc)
	if err != nil {
		return nil, fmt.Errorf("bake: room map %q: %w", spec.Path, err)
	}

	defaultTilesetName := spec.Tileset
	if defaultTilesetName == "" {
		defaultTilesetName = jmap.Tileset
	}

	out := &BakedTilemap{
		AssetID:   assetID,
		ConstName: constName,
		Name:      spec.Name,
		SceneID:   sc.ID,
		Width:     uint16(jmap.Width),
		Height:    uint16(jmap.Height),
	}

	if jmap.PlaneA != nil {
		palName := firstNonEmptyStr(spec.PlaneAPalette, jmap.PlaneA.Palette)
		bytes, err := compileJSONPlane(proj, sc, spec, "plane_a", jmap.Width, jmap.Height, defaultTilesetName, defaultPal, palName, jmap.ZeroBased, jmap.PlaneA, alloc)
		if err != nil {
			return nil, err
		}
		out.PlaneA = bytes
	}
	if jmap.PlaneB != nil {
		palName := firstNonEmptyStr(spec.PlaneBPalette, jmap.PlaneB.Palette)
		bytes, err := compileJSONPlane(proj, sc, spec, "plane_b", jmap.Width, jmap.Height, defaultTilesetName, defaultPal, palName, jmap.ZeroBased, jmap.PlaneB, alloc)
		if err != nil {
			return nil, err
		}
		out.PlaneB = bytes
	}
	if jmap.Window != nil {
		palName := firstNonEmptyStr(spec.WindowPalette, jmap.Window.Palette)
		bytes, err := compileJSONPlane(proj, sc, spec, "window", jmap.Width, jmap.Height, defaultTilesetName, defaultPal, palName, jmap.ZeroBased, jmap.Window, alloc)
		if err != nil {
			return nil, err
		}
		out.Window = bytes
	}

	if len(jmap.Collision) > 0 {
		want := jmap.Width * jmap.Height
		if len(jmap.Collision) != want {
			return nil, fmt.Errorf("bake: room map %q collision grid has %d entries, want %d (%dx%d)",
				spec.Path, len(jmap.Collision), want, jmap.Width, jmap.Height)
		}
		out.Collision = append([]byte(nil), jmap.Collision...)
	}

	for _, sp := range jmap.Spawns {
		out.Spawns = append(out.Spawns, BakedSpawn{
			Kind:       parseSpawnKind(sp.Kind),
			Flags:      uint8(sp.Flags),
			X:          int16(sp.X),
			Y:          int16(sp.Y),
			Width:      uint16(sp.Width),
			Height:     uint16(sp.Height),
			Param:      uint16(sp.Param),
			TargetName: sp.Target,
			Name:       sp.Name,
		})
	}
	return out, nil
}

func compileJSONPlane(
	proj *BakedProject,
	sc *BakedScene,
	spec TilemapSpec,
	layerName string,
	mapW, mapH int,
	defaultTileset string,
	defaultPal *BakedPalette,
	overridePalName string,
	defaultZeroBased bool,
	layer *jsonLayerSpec,
	alloc allocAssetFn,
) ([]byte, error) {
	lw, lh := layer.Width, layer.Height
	if lw == 0 {
		lw = mapW
	}
	if lh == 0 {
		lh = mapH
	}
	if lw <= 0 || lh <= 0 || lw > mapW || lh > mapH {
		return nil, fmt.Errorf("bake: room map %q layer %q dimensions %dx%d exceed map %dx%d", spec.Path, layerName, lw, lh, mapW, mapH)
	}
	if len(layer.Data) != lw*lh {
		return nil, fmt.Errorf("bake: room map %q layer %q has %d entries, want %d (%dx%d)", spec.Path, layerName, len(layer.Data), lw*lh, lw, lh)
	}

	tsName := firstNonEmptyStr(layer.Tileset, defaultTileset)
	tsImg, err := resolveSceneTilesetByName(sc, tsName, spec.Path, layerName)
	if err != nil {
		return nil, err
	}

	pal := defaultPal
	if overridePalName != "" || layer.PaletteID != nil {
		pal, err = resolveOrCreateScenePalette(proj, sc, overridePalName, layer.PaletteID, alloc)
		if err != nil {
			return nil, fmt.Errorf("bake: room map %q layer %q: %w", spec.Path, layerName, err)
		}
	}

	prio := spec.Priority
	if layer.Priority != nil {
		prio = *layer.Priority
	}
	zeroBased := defaultZeroBased
	if layer.ZeroBased != nil {
		zeroBased = *layer.ZeroBased
	}

	out := make([]byte, mapW*mapH*2)
	for y := 0; y < lh; y++ {
		for x := 0; x < lw; x++ {
			rawVal := layer.Data[y*lw+x]
			if zeroBased && rawVal < 0 {
				continue
			}
			if !zeroBased && rawVal == 0 {
				continue
			}
			if rawVal < 0 {
				return nil, fmt.Errorf("bake: room map %q layer %q at (%d, %d) has invalid negative tile index %d", spec.Path, layerName, x, y, rawVal)
			}
			u := uint32(rawVal)
			if (u & tiledFlipD) != 0 {
				return nil, fmt.Errorf("bake: room map %q layer %q at (%d, %d) uses unsupported diagonal flip", spec.Path, layerName, x, y)
			}
			hFlip := (u & tiledFlipH) != 0
			vFlip := (u & tiledFlipV) != 0
			localIdx := int(u & tiledGIDMask)
			if !zeroBased {
				localIdx--
			}
			cell, err := packTilesetCell(tsImg, localIdx, pal.Slot, hFlip, vFlip, prio, spec.Path, layerName, x, y)
			if err != nil {
				return nil, err
			}
			off := (y*mapW + x) * 2
			out[off] = byte(cell >> 8)
			out[off+1] = byte(cell)
		}
	}
	return out, nil
}

func resolveSceneTilesetByName(sc *BakedScene, name, mapPath, layerName string) (*BakedImage, error) {
	if name != "" {
		if img, ok := sc.ImagesByID[name]; ok {
			return img, nil
		}
		return nil, fmt.Errorf("bake: room map %q layer %q references unknown tileset %q in scene %q", mapPath, layerName, name, sc.Name)
	}
	for _, img := range sc.Images {
		if img.Kind == KindTileset {
			return img, nil
		}
	}
	for _, img := range sc.Images {
		return img, nil
	}
	return nil, fmt.Errorf("bake: room map %q layer %q has no tileset declared in scene %q", mapPath, layerName, sc.Name)
}

func packTilesetCell(img *BakedImage, localIdx int, palSlot uint8, hFlip, vFlip, prio bool, mapPath, layerName string, x, y int) (uint16, error) {
	if localIdx < 0 || localIdx >= len(img.Placements) {
		return 0, fmt.Errorf("bake: room map %q layer %q at (%d, %d) tile index %d out of range for tileset %q (0..%d)",
			mapPath, layerName, x, y, localIdx, img.Name, len(img.Placements)-1)
	}
	pl := img.Placements[localIdx]
	return md.PackCell(pl.TileID, palSlot, hFlip != pl.HFlip, vFlip != pl.VFlip, prio), nil
}

func resolveTMJTilesets(proj *BakedProject, sc *BakedScene, tsList []tmjTileset, mapDir, baseDir string, defaultPal *BakedPalette, mapPath string, alloc allocAssetFn) ([]resolvedTileset, error) {
	var out []resolvedTileset
	for idx, ts := range tsList {
		if ts.Source != "" {
			extPath := ts.Source
			if !filepath.IsAbs(extPath) {
				extPath = filepath.Join(mapDir, extPath)
			}
			rawTS, err := os.ReadFile(extPath)
			if err != nil {
				return nil, fmt.Errorf("bake: Tiled map %q read external tileset %q: %w", mapPath, ts.Source, err)
			}
			var loaded tmjTileset
			if err := json.Unmarshal(rawTS, &loaded); err != nil {
				return nil, fmt.Errorf("bake: Tiled map %q parse external tileset %q: %w", mapPath, ts.Source, err)
			}
			loaded.FirstGID = ts.FirstGID
			if loaded.Image != "" && !filepath.IsAbs(loaded.Image) {
				loaded.Image = filepath.Join(filepath.Dir(extPath), loaded.Image)
			}
			ts = loaded
		}

		var match *BakedImage
		if ts.Name != "" {
			if img, ok := sc.ImagesByID[ts.Name]; ok {
				match = img
			}
		}
		if match == nil && ts.Image != "" {
			cleanTSImg := filepath.Clean(ts.Image)
			baseTSImg := filepath.Base(cleanTSImg)
			for _, img := range sc.Images {
				if filepath.Clean(img.Path) == cleanTSImg || filepath.Base(img.Path) == baseTSImg {
					match = img
					break
				}
			}
		}
		if match == nil && ts.Image != "" {
			imgPath := ts.Image
			if !filepath.IsAbs(imgPath) {
				imgPath = filepath.Join(mapDir, imgPath)
			}
			name := ts.Name
			if name == "" {
				name = strings.TrimSuffix(filepath.Base(imgPath), filepath.Ext(imgPath))
			}
			img, err := bakeSceneImage(proj, sc, ImageSpec{
				Name:      fmt.Sprintf("%s_ts%d", name, idx),
				Path:      imgPath,
				Kind:      "tileset",
				Palette:   defaultPal.Name,
				PaletteID: ptrInt(int(defaultPal.Slot)),
			}, baseDir, alloc)
			if err != nil {
				return nil, fmt.Errorf("bake: Tiled map %q tileset %q: %w", mapPath, ts.Image, err)
			}
			sc.Images = append(sc.Images, img)
			sc.ImagesByID[img.Name] = img
			proj.Images = append(proj.Images, img)
			match = img
		}
		if match == nil {
			return nil, fmt.Errorf("bake: Tiled map %q tileset %q could not resolve image", mapPath, ts.Name)
		}
		out = append(out, resolvedTileset{firstGID: ts.FirstGID, img: match})
	}
	return out, nil
}

func findTMJTileset(list []resolvedTileset, rawGID uint32) (resolvedTileset, bool) {
	var best resolvedTileset
	found := false
	for _, ts := range list {
		if ts.firstGID <= rawGID && (!found || ts.firstGID > best.firstGID) {
			best = ts
			found = true
		}
	}
	return best, found
}

func resolveTMJLayerRole(layer tmjLayer) string {
	for _, prop := range layer.Properties {
		if strings.EqualFold(prop.Name, "plane") || strings.EqualFold(prop.Name, "role") {
			var s string
			if err := json.Unmarshal(prop.Value, &s); err == nil {
				if norm := normalizeLayerRole(s); norm != "" {
					return norm
				}
			}
		}
	}
	if norm := normalizeLayerRole(layer.Name); norm != "" {
		return norm
	}
	return "plane_a"
}

func normalizeLayerRole(s string) string {
	norm := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), " ", "_"))
	switch norm {
	case "planea", "plane_a", "fg", "foreground":
		return "plane_a"
	case "planeb", "plane_b", "bg", "background":
		return "plane_b"
	case "window", "hud", "win":
		return "window"
	case "collision", "solid", "col":
		return "collision"
	default:
		return ""
	}
}

func resolveTMJLayerStyle(
	proj *BakedProject,
	sc *BakedScene,
	spec TilemapSpec,
	layer tmjLayer,
	role string,
	defaultPal *BakedPalette,
	alloc allocAssetFn,
) (*BakedPalette, bool, error) {
	palName := ""
	switch role {
	case "plane_a":
		palName = spec.PlaneAPalette
	case "plane_b":
		palName = spec.PlaneBPalette
	case "window":
		palName = spec.WindowPalette
	}
	var palID *int
	prio := spec.Priority

	for _, prop := range layer.Properties {
		switch strings.ToLower(prop.Name) {
		case "palette":
			var s string
			if err := json.Unmarshal(prop.Value, &s); err == nil {
				palName = s
			} else {
				var n int
				if err := json.Unmarshal(prop.Value, &n); err == nil {
					palID = &n
				}
			}
		case "priority":
			var b bool
			if err := json.Unmarshal(prop.Value, &b); err == nil {
				prio = b
			}
		}
	}

	if palName == "" && palID == nil {
		return defaultPal, prio, nil
	}
	pal, err := resolveOrCreateScenePalette(proj, sc, palName, palID, alloc)
	return pal, prio, err
}

func tmjObjectToSpawn(obj tmjObject) BakedSpawn {
	kindStr := obj.Type
	if kindStr == "" {
		kindStr = obj.Class
	}
	if kindStr == "" {
		kindStr = obj.Name
	}
	sp := BakedSpawn{
		Kind:   parseSpawnKind(kindStr),
		X:      int16(math.Round(obj.X)),
		Y:      int16(math.Round(obj.Y)),
		Width:  uint16(math.Round(obj.Width)),
		Height: uint16(math.Round(obj.Height)),
		Name:   obj.Name,
	}
	for _, prop := range obj.Properties {
		switch strings.ToLower(prop.Name) {
		case "target", "target_room", "room":
			var s string
			if err := json.Unmarshal(prop.Value, &s); err == nil {
				sp.TargetName = s
			}
		case "param", "id", "index":
			var n int
			if err := json.Unmarshal(prop.Value, &n); err == nil {
				sp.Param = uint16(n)
			}
		case "flags":
			var n int
			if err := json.Unmarshal(prop.Value, &n); err == nil {
				sp.Flags = uint8(n)
			}
		case "kind":
			var s string
			if err := json.Unmarshal(prop.Value, &s); err == nil {
				sp.Kind = parseSpawnKind(s)
			}
		}
	}
	return sp
}

func parseSpawnKind(s string) uint8 {
	norm := strings.ToLower(strings.TrimSpace(s))
	switch {
	case strings.HasPrefix(norm, "player") || norm == "start" || norm == "spawn":
		return SpawnKindPlayer
	case strings.HasPrefix(norm, "door") || strings.HasPrefix(norm, "gate") || strings.HasPrefix(norm, "portal"):
		return SpawnKindDoor
	case strings.HasPrefix(norm, "altar") || strings.HasPrefix(norm, "sanctuary") || strings.HasPrefix(norm, "save"):
		return SpawnKindAltar
	case strings.HasPrefix(norm, "switch") || strings.HasPrefix(norm, "lever") || strings.HasPrefix(norm, "trigger"):
		return SpawnKindSwitch
	case strings.HasPrefix(norm, "enemy") || strings.HasPrefix(norm, "boss") || strings.HasPrefix(norm, "sentinel"):
		return SpawnKindEnemy
	case strings.HasPrefix(norm, "pickup") || strings.HasPrefix(norm, "relic") || strings.HasPrefix(norm, "item"):
		return SpawnKindPickup
	default:
		return SpawnKindGeneric
	}
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func ptrInt(v int) *int {
	return &v
}
