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
	"encoding/binary"
	"image"
	"math"
)

const (
	earthASICMaxStamps   = 128   // Hardware/asic.Viewport cap: 128 x 128 B = 16,384 B
	earthASICStampBytes  = 128   // 16x16 4bpp = 4 col-major 8x8 tiles (TL, BL, TR, BR)
	earthASICMapBytes    = 512   // 16x16 big-endian uint16 stamp map (256x256 px virtual canvas)
	earthASICCenterCoord = 128.0 // Exact globe center in 256x256 stamp-map coordinates
)

// packStamp16x16 encodes one 16x16 4bpp Sega CD ASIC stamp in column-major sub-tile order:
// TL (0..31), BL (32..63), TR (64..95), BR (96..127).
func packStamp16x16(c *canvas, ox, oy int) [earthASICStampBytes]byte {
	var stamp [earthASICStampBytes]byte
	copy(stamp[0:32], c.packTile(ox, oy))
	copy(stamp[32:64], c.packTile(ox, oy+8))
	copy(stamp[64:96], c.packTile(ox+8, oy))
	copy(stamp[96:128], c.packTile(ox+8, oy+8))
	return stamp
}

// earthContinentElevation evaluates layered spherical continents (Americas + Afro-Eurasia +
// southern archipelago + organic coastline fBm) in spherical longitude/latitude radians.
// Positive values are land, negative values are ocean.
func earthContinentElevation(lon, lat float64) (elev, aridity float64) {
	// Rich multi-octave organic coastline turbulence (broken peninsulas, bays & islands!)
	coastNoise := 0.14*math.Sin(lon*4.8+lat*3.9+0.5) +
		0.10*math.Cos(lon*8.7-lat*7.1-0.6) +
		0.065*math.Sin(lon*14.5+lat*11.8+1.2) +
		0.04*math.Cos(lon*23.0-lat*19.0)

	blob := func(clon, clat, rx, ry float64) float64 {
		dl := (lon - clon) / rx
		da := (lat - clat) / ry
		return 1.0 - math.Hypot(dl, da)
	}

	// 1. Western Hemisphere (jagged North America -> slender Isthmus -> sweeping South America)
	na := blob(-0.76, -0.50, 0.36, 0.32)
	naEast := blob(-0.56, -0.44, 0.22, 0.18)
	ca := blob(-0.56, -0.10, 0.13, 0.18)
	sa := blob(-0.42, 0.34, 0.25, 0.38)
	saTip := blob(-0.48, 0.68, 0.12, 0.22)

	// 2. Eastern Hemisphere (broken Europe/Eurasia + broad Sahara Africa + Southern Africa)
	eur := blob(0.46, -0.58, 0.46, 0.24)
	nAf := blob(0.38, -0.14, 0.34, 0.26)
	sAf := blob(0.44, 0.32, 0.22, 0.34)
	arabia := blob(0.74, -0.18, 0.16, 0.16)

	// 3. Far-eastern island continent & archipelagos
	aus := blob(0.88, 0.48, 0.22, 0.18)
	isl1 := blob(-0.12, -0.54, 0.14, 0.11) // Greenland / North Atlantic island
	isl2 := blob(0.08, 0.12, 0.08, 0.07)   // Mid-ocean archipelago

	e := na
	for _, v := range []float64{naEast, ca, sa, saTip, eur, nAf, sAf, arabia, aus, isl1, isl2} {
		if v > e {
			e = v
		}
	}
	// Carve Mediterranean / Gulf of Mexico style sea inlets for recognizable organic silhouette!
	medSea := blob(0.36, -0.38, 0.22, 0.09)
	gulf := blob(-0.62, -0.24, 0.14, 0.11)
	if medSea > 0 {
		e -= medSea * 0.45
	}
	if gulf > 0 {
		e -= gulf * 0.38
	}
	elev = e + coastNoise

	// Aridity peaks across subtropical desert belts (Sahara at +0.36,-0.16, Arabia, SW Americas, Outback)
	sahara := blob(0.36, -0.16, 0.34, 0.17)
	arabDesert := blob(0.74, -0.18, 0.15, 0.13)
	swUS := blob(-0.80, -0.28, 0.17, 0.13)
	outback := blob(0.88, 0.48, 0.16, 0.12)
	aridity = sahara
	for _, v := range []float64{arabDesert, swUS, outback} {
		if v > aridity {
			aridity = v
		}
	}
	aridity += 0.14 * math.Sin(lon*6.5-lat*5.5)
	return elev, aridity
}

// earthCloudDensity evaluates swirling trade-wind weather bands and a cyclonic storm spiral
// while keeping ~74% of the planet clear so blue oceans and green/tan continents dominate!
func earthCloudDensity(lon, lat float64) float64 {
	// Sweeping northern mid-latitude frontal band
	b1 := 1.0 - math.Abs(lat+0.44-0.18*math.Sin(lon*2.5+0.4))/0.13
	b1 *= 0.50 + 0.50*math.Sin(lon*2.0-0.4)

	// Equatorial / southern trade-wind cloud ribbon
	b2 := 1.0 - math.Abs(lat-0.26-0.14*math.Cos(lon*2.7-0.6))/0.11
	b2 *= 0.48 + 0.52*math.Cos(lon*2.2+0.5)

	// Iconic cyclonic hurricane swirl over the mid-Atlantic ocean (-0.08, -0.02)
	cx := (lon + 0.08) / 0.24
	cy := (lat + 0.02) / 0.22
	cr := math.Hypot(cx, cy)
	cang := math.Atan2(cy, cx)
	cyclone := (1.0 - cr) * (0.58 + 0.52*math.Sin(2.0*cang+cr*5.8))
	if cr < 0.15 {
		cyclone -= 0.40 // crisp hurricane eye
	}

	// Southern ocean swirling weather front
	b3 := 1.0 - math.Abs(lat-0.64+0.09*math.Sin(lon*3.2))/0.10
	b3 *= 0.50 + 0.50*math.Sin(lon*2.8+1.2)

	d := b1
	for _, v := range []float64{b2, cyclone, b3} {
		if v > d {
			d = v
		}
	}
	// Feathered wispy cloud billow modulation
	d += 0.16*math.Sin(lon*11.5+lat*9.5) + 0.09*math.Cos(lon*18.0-lat*14.0)
	return d
}

// bakeEarthASICScene renders a vibrant 16-bit 3D Planet Earth onto a 256x256 canvas using
// earthOrbitPalette (deep cobalt oceans, lush green & warm tan continents, swirling white
// clouds, and a glowing atmospheric blue limb halo — unmistakably EARTH, never an ice planet!),
// then packs deduplicated 16x16 4bpp stamps + 512 B big-endian stamp map for asic.Viewport.
func bakeEarthASICScene() (stamps []byte, stampMap []byte, uniqueStamps int) {
	c := newCanvas(256, 256)

	const (
		rEarth = 81.5
		rAtmo  = 87.5
	)
	// Upper-left directional sunlight (mostly sunlit so Earth's colors pop dramatically at every zoom!)
	const (
		lx = -0.40
		ly = -0.32
		lz = 0.8586 // unit length: sqrt(0.16 + 0.1024 + 0.7372) ≈ 1.0
	)

	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			dx := float64(x) + 0.5 - earthASICCenterCoord
			dy := float64(y) + 0.5 - earthASICCenterCoord
			r := math.Hypot(dx, dy)
			if r > rAtmo {
				continue
			}

			dith := (bayer2x2(x, y) - 0.5) * 0.24

			// Outer atmospheric Rayleigh blue limb glow outside solid Earth sphere!
			if r > rEarth {
				t := (r - rEarth) / (rAtmo - rEarth) // 0 at horizon -> 1 at outer halo edge
				// Smooth continuous sunlit Rayleigh taper (brilliant on upper-left, fading seamlessly on twilight side!)
				sunSide := (-dx*0.65 - dy*0.55) / r
				v := (1.0 - t) + 0.45*sunSide + dith*1.3
				switch {
				case v > 0.94 && sunSide > 0.05:
					c.set(x, y, 15) // dazzling cyan-white sunlit limb rim
				case v > 0.62:
					c.set(x, y, 5) // bright atmospheric cyan-blue limb
				case v > 0.34:
					c.set(x, y, 4) // outer atmospheric azure halo
				case v > 0.14 && t < 0.55:
					c.set(x, y, 1) // soft twilight cobalt fade
				}
				continue
			}

			// 3D sphere surface normal & spherical coordinates
			nx := dx / rEarth
			ny := dy / rEarth
			nz2 := 1.0 - nx*nx - ny*ny
			if nz2 < 0 {
				nz2 = 0
			}
			nz := math.Sqrt(nz2)

			lon := math.Atan2(nx, nz)
			lat := math.Asin(math.Max(-1.0, math.Min(1.0, ny)))

			// Directional sunlight + subtle day/night crescent shadow along bottom-right edge
			ndotl := nx*lx + ny*ly + nz*lz
			// Fresnel limb factor (0 at center -> 1 at horizon rim)
			limb := 1.0 - nz

			// Strong sunlit atmospheric rim scattering right inside the sphere edge!
			if limb > 0.74 && ndotl > -0.05 {
				rimV := limb + dith*0.35
				if rimV > 0.89 && ndotl > 0.35 {
					c.set(x, y, 15) // crisp sunlit upper-left horizon glow
					continue
				}
				if rimV > 0.83 {
					c.set(x, y, 5) // glowing cyan atmospheric limb
					continue
				}
				if rimV > 0.77 && ndotl > 0.15 {
					c.set(x, y, 4) // azure atmospheric scatter
					continue
				}
			}

			// Deep twilight/night terminator shadow along bottom-right rim for bold 3D sphere depth!
			if ndotl < -0.04+dith*0.25 {
				if ndotl < -0.18+dith*0.20 {
					c.set(x, y, 13) // deep night-side crescent shadow
				} else {
					c.set(x, y, 1) // abyssal twilight blue shadow
				}
				continue
			}

			// Evaluate swirling clouds first (with slight offset shadow check for 3D elevation!)
			cloud := earthCloudDensity(lon, lat) + dith*0.45
			if cloud > 0.56 {
				if cloud > 0.72 && ndotl > 0.18 {
					c.set(x, y, 7) // crisp bright white sunlit cloud tops!
				} else {
					c.set(x, y, 6) // silver-blue cloud shadow / twilight cloud
				}
				continue
			}
			inCloudShadow := earthCloudDensity(lon-0.025, lat-0.022) > 0.62

			// Evaluate Earth continents & oceans!
			elev, arid := earthContinentElevation(lon, lat)
			eDith := elev + dith*0.18

			// Subtle tiny polar cap glint ONLY at extreme northern/southern pole tips (|lat| > 1.32)
			if math.Abs(lat) > 1.32+dith*0.14 {
				if ndotl > 0.20 {
					c.set(x, y, 7)
				} else {
					c.set(x, y, 6)
				}
				continue
			}

			if eDith > 0.08 {
				// Vibrant Earth Continents: coastal forest green -> lush emerald -> sunlit highland green -> warm Sahara tan!
				switch {
				case ndotl < 0.16 || inCloudShadow:
					c.set(x, y, 8) // shaded coastal/twilight forest green
				case arid > 0.34 && eDith > 0.20:
					if arid > 0.56 && ndotl > 0.45 {
						c.set(x, y, 12) // bright sunlit Sahara desert tan
					} else {
						c.set(x, y, 11) // warm savanna / ochre plateau
					}
				case eDith > 0.34 && ndotl > 0.42:
					c.set(x, y, 10) // sunlit vibrant highland green
				case eDith > 0.16:
					c.set(x, y, 9) // lush emerald Earth landmass
				default:
					c.set(x, y, 8) // deep coastal forest green
				}
			} else {
				// Deep Cobalt Earth Oceans with shallow turquoise coastlines & subtle specular sunlit ocean sheen!
				coastal := eDith > -0.05
				spec := ndotl + (bayer2x2(x, y)-0.5)*0.12
				switch {
				case ndotl < 0.18 || inCloudShadow:
					c.set(x, y, 1) // deep abyssal cobalt shadow
				case coastal && ndotl > 0.25:
					c.set(x, y, 3) // sunlit turquoise-azure shallow coastal shelf!
				case spec > 0.78:
					c.set(x, y, 3) // broad sunlit azure ocean shimmer
				case spec > 0.34:
					c.set(x, y, 2) // rich cobalt Earth ocean!
				default:
					c.set(x, y, 1) // deep abyssal ocean toward terminator
				}
			}
		}
	}

	// Deduplicate all 16x16 stamps (stamp 0 is ALWAYS 128 zero bytes = transparent!).
	var blankStamp [earthASICStampBytes]byte
	stamps = make([]byte, 0, earthASICMaxStamps*earthASICStampBytes)
	stamps = append(stamps, blankStamp[:]...)
	stampIndex := map[[earthASICStampBytes]byte]uint16{
		blankStamp: 0,
	}
	nextID := uint16(1)

	stampMap = make([]byte, earthASICMapBytes)
	for row := 0; row < 16; row++ {
		for col := 0; col < 16; col++ {
			st := packStamp16x16(c, col*16, row*16)
			id, ok := stampIndex[st]
			if !ok {
				if int(nextID) >= earthASICMaxStamps {
					fatalf("EARTH_SC.PAK exceeded %d ASIC stamps (got %d at cell %d,%d)", earthASICMaxStamps, nextID+1, col, row)
				}
				id = nextID
				nextID++
				stampIndex[st] = id
				stamps = append(stamps, st[:]...)
			}
			off := (row*16 + col) * 2
			binary.BigEndian.PutUint16(stampMap[off:off+2], id)
		}
	}

	return stamps, stampMap, int(nextID)
}

// sampleEarthASICViewport software-rasterizes a viewport of size (w, h) using the exact
// Sega CD / asic.Viewport affine sampler (NoWrap = true, 16x16 col-major stamps, 512 B BE map)
// so bakeart -preview can visually verify Planet Earth at multiple approach zoom scales!
func sampleEarthASICViewport(dst *image.RGBA, dstX, dstY, w, h int, stamps, stampMap []byte, pal [16]rgb3, scale uint16, angle uint8) {
	rad := float64(angle) * 2.0 * math.Pi / 256.0
	sinA := math.Sin(rad)
	cosA := math.Cos(rad)
	sc := float64(scale) / 256.0

	dxdx := cosA * sc
	dydx := sinA * sc
	dxdy := -sinA * sc
	dydy := cosA * sc

	halfX := float64(w) * 0.5
	halfY := float64(h) * 0.5
	startX0 := earthASICCenterCoord - halfX*dxdx - halfY*dxdy
	startY0 := earthASICCenterCoord - halfX*dydx - halfY*dydy

	for y := 0; y < h; y++ {
		curX := startX0 + float64(y)*dxdy
		curY := startY0 + float64(y)*dydy
		for x := 0; x < w; x++ {
			u := int(math.Floor(curX))
			v := int(math.Floor(curY))
			curX += dxdx
			curY += dydx
			// RPT=0 (NoWrap): out-of-bounds is transparent space!
			if u < 0 || u >= 256 || v < 0 || v >= 256 {
				continue
			}
			mapOff := ((v>>4)*16 + (u >> 4)) * 2
			stampWord := binary.BigEndian.Uint16(stampMap[mapOff : mapOff+2])
			stampID := int(stampWord & 0x07FF)
			if stampID == 0 {
				continue
			}
			sx := u & 15
			sy := v & 15
			subTile := ((sx >> 3) << 1) | (sy >> 3)
			srcOff := stampID*128 + subTile*32 + (sy&7)*4 + ((sx & 7) >> 1)
			if srcOff >= len(stamps) {
				continue
			}
			b := stamps[srcOff]
			var px uint8
			if (sx & 1) == 0 {
				px = b >> 4
			} else {
				px = b & 0x0F
			}
			if px == 0 {
				continue
			}
			dst.SetRGBA(dstX+x, dstY+y, rgb3ToRGBA(pal[px]))
		}
	}
}
