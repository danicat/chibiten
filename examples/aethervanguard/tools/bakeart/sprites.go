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

import "math"

// canvas is a 4bpp indexed pixel drawing surface with outline & Mega Drive tile pack helpers.
type canvas struct {
	w, h int
	pix  []uint8
}

func newCanvas(w, h int) *canvas {
	return &canvas{w: w, h: h, pix: make([]uint8, w*h)}
}

func (c *canvas) set(x, y int, col uint8) {
	if x >= 0 && x < c.w && y >= 0 && y < c.h {
		c.pix[y*c.w+x] = col & 0x0F
	}
}

func (c *canvas) get(x, y int) uint8 {
	if x < 0 || x >= c.w || y < 0 || y >= c.h {
		return 0
	}
	return c.pix[y*c.w+x]
}

func (c *canvas) rect(x0, y0, w, h int, col uint8) {
	for y := y0; y < y0+h; y++ {
		for x := x0; x < x0+w; x++ {
			c.set(x, y, col)
		}
	}
}

func (c *canvas) circle(cx, cy, r float64, col uint8) {
	r2 := r * r
	for y := int(math.Floor(cy - r - 1)); y <= int(math.Ceil(cy+r+1)); y++ {
		for x := int(math.Floor(cx - r - 1)); x <= int(math.Ceil(cx+r+1)); x++ {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			if dx*dx+dy*dy <= r2 {
				c.set(x, y, col)
			}
		}
	}
}

func (c *canvas) ellipse(cx, cy, rx, ry float64, col uint8) {
	for y := int(math.Floor(cy - ry - 1)); y <= int(math.Ceil(cy+ry+1)); y++ {
		for x := int(math.Floor(cx - rx - 1)); x <= int(math.Ceil(cx+rx+1)); x++ {
			dx := (float64(x) + 0.5 - cx) / rx
			dy := (float64(y) + 0.5 - cy) / ry
			if dx*dx+dy*dy <= 1.0 {
				c.set(x, y, col)
			}
		}
	}
}

func (c *canvas) line(x0, y0, x1, y1 int, col uint8) {
	dx := x1 - x0
	if dx < 0 {
		dx = -dx
	}
	dy := y1 - y0
	if dy < 0 {
		dy = -dy
	}
	sx := 1
	if x0 > x1 {
		sx = -1
	}
	sy := 1
	if y0 > y1 {
		sy = -1
	}
	err := dx - dy
	for {
		c.set(x0, y0, col)
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := err * 2
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

func (c *canvas) tri(x0, y0, x1, y1, x2, y2 int, col uint8) {
	minX := min3(x0, x1, x2)
	maxX := max3(x0, x1, x2)
	minY := min3(y0, y1, y2)
	maxY := max3(y0, y1, y2)
	edge := func(ax, ay, bx, by, px, py int) int {
		return (px-ax)*(by-ay) - (py-ay)*(bx-ax)
	}
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			e0 := edge(x0, y0, x1, y1, x, y)
			e1 := edge(x1, y1, x2, y2, x, y)
			e2 := edge(x2, y2, x0, y0, x, y)
			if (e0 >= 0 && e1 >= 0 && e2 >= 0) || (e0 <= 0 && e1 <= 0 && e2 <= 0) {
				c.set(x, y, col)
			}
		}
	}
}

func (c *canvas) quad(x0, y0, x1, y1, x2, y2, x3, y3 int, col uint8) {
	c.tri(x0, y0, x1, y1, x2, y2, col)
	c.tri(x0, y0, x2, y2, x3, y3, col)
}

func min3(a, b, c int) int {
	if b < a {
		a = b
	}
	if c < a {
		a = c
	}
	return a
}

func max3(a, b, c int) int {
	if b > a {
		a = b
	}
	if c > a {
		a = c
	}
	return a
}

// addOutline wraps every non-zero pixel with a crisp 1px outline color on transparent neighbors.
func (c *canvas) addOutline(outlineCol uint8) {
	src := make([]uint8, len(c.pix))
	copy(src, c.pix)
	at := func(x, y int) uint8 {
		if x < 0 || x >= c.w || y < 0 || y >= c.h {
			return 0
		}
		return src[y*c.w+x]
	}
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			if src[y*c.w+x] != 0 {
				continue
			}
			if at(x-1, y) != 0 || at(x+1, y) != 0 || at(x, y-1) != 0 || at(x, y+1) != 0 {
				c.set(x, y, outlineCol)
			}
		}
	}
}

// packRowMajor encodes a WxH canvas into row-major 8x8 4bpp Mega Drive tiles.
func (c *canvas) packRowMajor() []byte {
	tx := c.w / 8
	ty := c.h / 8
	out := make([]byte, 0, tx*ty*32)
	for cy := 0; cy < ty; cy++ {
		for cx := 0; cx < tx; cx++ {
			out = append(out, c.packTile(cx*8, cy*8)...)
		}
	}
	return out
}

// packColMajor encodes a WxH sprite canvas into Mega Drive column-major hardware sprite order.
func (c *canvas) packColMajor() []byte {
	tx := c.w / 8
	ty := c.h / 8
	out := make([]byte, 0, tx*ty*32)
	for cx := 0; cx < tx; cx++ {
		for cy := 0; cy < ty; cy++ {
			out = append(out, c.packTile(cx*8, cy*8)...)
		}
	}
	return out
}

func (c *canvas) packTile(ox, oy int) []byte {
	var tile [32]byte
	for py := 0; py < 8; py++ {
		for px := 0; px < 8; px += 2 {
			hi := c.get(ox+px, oy+py) & 0x0F
			lo := c.get(ox+px+1, oy+py) & 0x0F
			tile[py*4+px/2] = (hi << 4) | lo
		}
	}
	return tile[:]
}

// packSprite48x32 packs a 48x32 sprite as a 32x32 left sprite (16 tiles col-major) + 16x32 right sprite (8 tiles col-major).
func packSprite48x32(c *canvas) []byte {
	out := make([]byte, 0, 24*32)
	for cx := 0; cx < 4; cx++ {
		for cy := 0; cy < 4; cy++ {
			out = append(out, c.packTile(cx*8, cy*8)...)
		}
	}
	for cx := 4; cx < 6; cx++ {
		for cy := 0; cy < 4; cy++ {
			out = append(out, c.packTile(cx*8, cy*8)...)
		}
	}
	return out
}

// bakeHero3Frames draws 3 sculpted Macross Plus / Gaiares-inspired right-facing 48x32 Hero Starfighter frames:
// Frame 0: HERO_UP (dorsal banking), Frame 1: HERO_MID (level), Frame 2: HERO_DN (ventral banking).
func bakeHero3Frames() []byte {
	out := make([]byte, 0, 72*32)
	for _, bank := range []int{-1, 0, +1} {
		c := newCanvas(48, 32)
		// Swept cranked-arrow delta wings with strong banking foreshortening!
		topWingY := 3
		botWingY := 28
		if bank < 0 { // Banking UP: broad sunlit upper dorsal wing, tucked ventral wing
			topWingY = 1
			botWingY = 23
		} else if bank > 0 { // Banking DOWN: tucked dorsal wing, broad shadowed lower wing
			topWingY = 8
			botWingY = 30
		}

		// Upper swept wing (lit silver-blue with panel line & orange-red squadron stripe)
		c.quad(7, 14, 24, 12, 18, topWingY+2, 8, topWingY, 3)
		c.quad(9, 14, 22, 13, 17, topWingY+3, 10, topWingY+1, 4)
		c.line(9, topWingY+1, 21, 12, 5)           // bright leading edge bevel
		c.line(9, topWingY+2, 16, topWingY+4, 15)  // red squadron accent stripe
		c.line(10, topWingY+3, 17, topWingY+5, 11) // bright orange wing trim
		// Upper wingtip laser pod
		c.rect(14, topWingY+1, 6, 2, 4)
		c.set(20, topWingY+1, 8)

		// Lower swept wing (deeper shaded underside)
		c.quad(7, 18, 24, 20, 18, botWingY-2, 8, botWingY, 2)
		c.quad(9, 18, 22, 19, 17, botWingY-3, 10, botWingY-1, 3)
		c.line(9, botWingY-1, 21, 20, 4)
		c.line(9, botWingY-2, 16, botWingY-4, 10)
		// Lower wingtip laser pod
		c.rect(14, botWingY-2, 6, 2, 3)
		c.set(20, botWingY-2, 7)

		// Twin rear tail stabilizers (shift with bank!)
		if bank <= 0 {
			c.tri(5, 13, 13, 12, 6, 7, 4)
			c.line(6, 7, 12, 12, 6)
		}
		if bank >= 0 {
			c.tri(5, 19, 13, 20, 6, 24, 3)
		}

		// Side air intake nacelles flanking main hull
		c.rect(11, 10, 11, 4, 3)
		c.line(12, 10, 21, 10, 5)
		c.rect(21, 11, 2, 2, 1) // dark intake mouth
		c.rect(11, 18, 11, 4, 2)
		c.line(12, 21, 21, 21, 3)
		c.rect(21, 19, 2, 2, 1)

		// Central sleek tapered fuselage cone (multi-tone silver-white armor!)
		c.tri(8, 11, 46, 16, 8, 21, 4)
		c.tri(10, 12, 44, 16, 10, 16, 5)
		c.line(12, 13, 43, 16, 6) // gleaming dorsal specular spine
		c.line(14, 12, 34, 14, 6)
		c.tri(10, 16, 44, 16, 10, 20, 3)
		c.line(12, 19, 38, 17, 2) // fuselage underside shadow
		// Armor panel seam notches
		c.line(18, 12, 18, 20, 2)
		c.line(33, 14, 33, 18, 3)

		// Twin vectored thruster engine housing
		c.rect(4, 12, 6, 8, 2)
		c.rect(5, 13, 5, 6, 3)
		c.line(5, 13, 9, 13, 5)
		c.rect(3, 13, 2, 2, 8) // upper thruster nozzle glow (blue ion)
		c.rect(3, 17, 2, 2, 8) // lower thruster nozzle glow (blue ion)
		c.set(4, 13, 7)
		c.set(4, 17, 7)
		c.set(3, 14, 9)
		c.set(3, 18, 9)
		c.set(3, 15, 2)

		// Sculpted jewel-like cyan cockpit canopy (shifts vertically with bank!)
		canY := 14.5 + float64(bank)*1.6
		c.ellipse(26, canY, 6.8, 3.0, 2)
		c.ellipse(26, canY, 6.0, 2.4, 7)
		c.ellipse(27, canY-0.4, 4.4, 1.5, 8)
		c.line(24, int(canY-1), 29, int(canY-1), 9) // canopy cyan glint
		c.set(26, int(canY-1), 6)                   // crisp white specular spot

		// Forward plasma cannon nose emitter
		c.rect(41, 15, 5, 2, 8)
		c.set(45, 15, 9)
		c.set(46, 16, 6)

		c.addOutline(1)
		out = append(out, packSprite48x32(c)...)
	}
	return out
}

// drawCraggyAsteroid renders an asymmetric, faceted, cratered 16-bit asteroid boulder onto c.
func drawCraggyAsteroid(c *canvas, cx, cy, rx, ry, rot float64) {
	w, h := c.w, c.h
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			// Rotate local rock coords so Frame 0 and Frame 1 tumble crisply!
			lx := dx*math.Cos(rot) - dy*math.Sin(rot)
			ly := dx*math.Sin(rot) + dy*math.Cos(rot)
			nx := lx / rx
			ny := ly / ry
			ang := math.Atan2(ny, nx)
			r := math.Hypot(nx, ny)
			// Chunky craggy polygonal space boulder contour (never pinched!)
			contour := 0.90 + 0.08*math.Cos(3.0*ang+0.4) + 0.05*math.Sin(5.0*ang-0.8) + 0.04*math.Cos(2.0*ang)
			if r > contour {
				continue
			}
			// World-space top-left directional lighting so spinning rock stays naturally lit!
			light := (-dx*0.70 - dy*0.68) / math.Max(rx, ry)
			facet := 0.18 * math.Sin(lx*0.50+ly*0.35)
			v := light + facet + (bayer2x2(x, y)-0.5)*0.16
			switch {
			case v > 0.58:
				c.set(x, y, 5) // crisp sunlit mineral rim highlight
			case v > 0.00:
				c.set(x, y, 14) // warm rocky sandstone face
			case v > -0.36:
				c.set(x, y, 3) // shaded dark rock
			default:
				c.set(x, y, 2) // deep shadow underside
			}
		}
	}
}

// bakeEnemySprites packs all 11 cohesive left-facing enemy classes (184 tiles total, col-major):
//
//	+0   (24): 0  enemyInterceptor   (48x32 via packSprite48x32)
//	+24  (16): 1  enemySpreadTurret  (32x32 Heavy Twin-Cannon Gunship)
//	+40  ( 8): 2  enemyHomingDrone   (2 frames x 16x16 Hunter-Seeker)
//	+48  (16): 3  enemyShieldCarrier (32x32 Armored Shield Frigate)
//	+64  ( 8): 4  enemyRailStriker   (32x16 Needle-Nose Railgun Sniper)
//	+72  (16): 5  enemyWreckage      (32x32 Burning Orbital Wreckage for Stage 2B)
//	+88  (32): 6  enemyAsteroidLarge (2 frames x 32x32 Craggy Rotating Boulder)
//	+120 ( 8): 7  enemyAsteroidMed   (2 frames x 16x16 Jagged Rotating Rock)
//	+128 (32): 8  enemyLaserSat      (2 frames x 32x32 Solar-Wing Orbital Defense Laser Satellite)
//	+160 ( 8): 9  enemyPodSat        (2 frames x 16x16 Rotating Orbital Sensor Pod)
//	+168 (16): 10 enemyStationTurret (32x32 Bottom-Mounted Station Defense Turret; flipY for ceiling!)
func bakeEnemySprites() []byte {
	out := make([]byte, 0, 184*32)

	// 0: Interceptor (+0, 48x32 = 24 tiles, sleek forward-swept crimson/steel imperial dart)
	{
		c := newCanvas(48, 32)
		// Forward-swept predatory crimson wings
		c.quad(6, 15, 34, 12, 38, 3, 24, 5, 6)
		c.quad(10, 15, 32, 13, 35, 5, 25, 7, 7)
		c.line(25, 5, 37, 4, 8) // sunlit wing edge
		c.quad(6, 17, 34, 20, 38, 29, 24, 27, 6)
		c.quad(10, 17, 32, 19, 35, 27, 25, 25, 2)
		// Twin forward laser wingtip needles
		c.rect(14, 5, 11, 2, 4)
		c.set(13, 5, 13)
		c.rect(14, 25, 11, 2, 3)
		c.set(13, 25, 12)
		// Sleek central crimson armored fuselage
		c.tri(3, 16, 42, 9, 42, 23, 7)
		c.tri(6, 16, 40, 11, 40, 16, 8)
		c.tri(6, 16, 40, 16, 40, 21, 6)
		c.line(8, 15, 38, 11, 5) // steel dorsal spine highlight
		// Gunmetal engine pods & glowing amber exhaust
		c.rect(36, 11, 8, 10, 3)
		c.rect(38, 12, 5, 8, 4)
		c.rect(43, 13, 2, 2, 10)
		c.rect(43, 17, 2, 2, 10)
		// Predatory glowing amber cockpit slit
		c.ellipse(19, 16, 5.8, 2.6, 2)
		c.ellipse(19, 16, 4.8, 2.0, 9)
		c.ellipse(18, 15.4, 3.0, 1.2, 10)
		c.line(16, 15, 19, 15, 11)
		c.addOutline(1)
		out = append(out, packSprite48x32(c)...)
	}

	// 1: Heavy Twin-Cannon Spread Gunship (+24, 32x32 = 16 tiles)
	{
		c := newCanvas(32, 32)
		// Twin protruding heavy assault cannons
		c.rect(1, 5, 14, 5, 3)
		c.rect(2, 6, 12, 3, 4)
		c.line(2, 6, 13, 6, 5)
		c.rect(1, 6, 2, 3, 13) // cyan muzzle glow
		c.rect(1, 22, 14, 5, 3)
		c.rect(2, 23, 12, 3, 4)
		c.line(2, 23, 13, 23, 5)
		c.rect(1, 23, 2, 3, 13)
		// Bulky armored crimson hull
		c.ellipse(19, 16, 10.8, 12.0, 6)
		c.ellipse(19, 15.5, 9.6, 10.5, 7)
		c.ellipse(18, 13.5, 7.2, 7.2, 8)
		// Central steel bulkhead armor ribs
		c.rect(15, 10, 13, 12, 3)
		c.rect(16, 11, 11, 10, 4)
		c.line(16, 11, 26, 11, 5)
		c.rect(18, 13, 7, 6, 2)
		c.line(21, 11, 21, 20, 3)
		// Glowing amber command bridge dome
		c.ellipse(13, 16, 4.2, 4.8, 9)
		c.ellipse(12.5, 15.5, 3.0, 3.4, 10)
		c.ellipse(11.5, 14.5, 1.5, 1.8, 11)
		// Twin rear cyan ion drives
		c.rect(28, 10, 2, 4, 12)
		c.set(29, 11, 13)
		c.rect(28, 18, 2, 4, 12)
		c.set(29, 19, 13)
		c.addOutline(1)
		out = append(out, c.packColMajor()...)
	}

	// 2: 2-Frame Homing Hunter-Seeker Drone (+40, 2 x 16x16 = 8 tiles)
	for f := 0; f < 2; f++ {
		c := newCanvas(16, 16)
		if f == 0 {
			c.rect(7, 1, 2, 14, 4)
			c.rect(1, 7, 14, 2, 4)
			c.set(7, 1, 8)
			c.set(8, 14, 8)
			c.set(1, 7, 8)
			c.set(14, 8, 8)
		} else {
			c.line(2, 2, 13, 13, 4)
			c.line(3, 2, 13, 12, 5)
			c.line(2, 13, 13, 2, 4)
			c.line(3, 13, 13, 3, 5)
			c.set(2, 2, 8)
			c.set(13, 13, 8)
			c.set(2, 13, 8)
			c.set(13, 2, 8)
		}
		c.circle(8, 8, 5.2, 3)
		c.circle(7.6, 7.6, 4.0, 4)
		c.circle(7.0, 7.2, 2.6, 7)
		c.circle(6.4, 7.2, 1.8, 10+uint8(f))
		c.set(6, 7, 15)
		c.addOutline(1)
		out = append(out, c.packColMajor()...)
	}

	// 3: Armored Shield Carrier Frigate (+48, 32x32 = 16 tiles)
	{
		c := newCanvas(32, 32)
		// Outer armored shield projector wings
		c.tri(2, 16, 20, 2, 29, 11, 3)
		c.tri(4, 15, 20, 4, 27, 11, 4)
		c.line(4, 15, 20, 4, 5)
		c.tri(2, 16, 29, 21, 20, 30, 2)
		c.tri(4, 17, 27, 21, 20, 28, 3)
		// Glowing cyan energy shield emitter strips
		c.tri(6, 15, 20, 6, 25, 12, 12)
		c.line(8, 14, 20, 6, 13)
		c.line(10, 14, 21, 8, 15)
		c.tri(6, 17, 25, 20, 20, 26, 12)
		c.line(8, 18, 20, 26, 13)
		// Central armored housing
		c.rect(11, 10, 17, 12, 3)
		c.rect(13, 11, 13, 10, 4)
		c.line(13, 11, 25, 11, 5)
		// Exposed amber-gold power reactor core
		c.circle(19, 16, 5.0, 2)
		c.circle(19, 16, 4.0, 9)
		c.circle(19, 16, 2.8, 10)
		c.circle(18, 15, 1.6, 11)
		c.set(17, 14, 15)
		c.addOutline(1)
		out = append(out, c.packColMajor()...)
	}

	// 4: Railgun Striker Sniper (+64, 32x16 = 8 tiles)
	{
		c := newCanvas(32, 16)
		// Swept crimson tail fins
		c.tri(15, 7, 30, 1, 27, 8, 7)
		c.line(16, 6, 29, 1, 8)
		c.tri(15, 9, 27, 8, 30, 15, 6)
		// Sleek main fuselage
		c.tri(9, 8, 29, 4, 29, 12, 7)
		c.tri(11, 8, 28, 5, 28, 8, 8)
		c.rect(17, 6, 10, 4, 4)
		c.line(18, 6, 26, 6, 5)
		c.set(29, 7, 10)
		c.set(29, 8, 11)
		// Long glowing cyan electromagnetic railgun barrel
		c.rect(1, 5, 16, 6, 3)
		c.rect(1, 6, 15, 4, 12)
		c.rect(1, 7, 15, 2, 13)
		c.line(1, 7, 6, 7, 15) // muzzle charge spark
		c.addOutline(1)
		out = append(out, c.packColMajor()...)
	}

	// 5: Burning Orbital Wreckage (+72, 32x32 = 16 tiles — charred tumbling satellite hull for Stage 2B!)
	{
		c := newCanvas(32, 32)
		// Broken bent solar wing stub on top-right
		c.quad(18, 4, 28, 2, 26, 11, 17, 10, 12)
		c.line(19, 5, 27, 3, 13)
		c.line(22, 4, 21, 10, 4)
		// Charred torn orbital hull block
		c.quad(4, 14, 16, 6, 28, 16, 16, 27, 2)
		c.quad(6, 15, 16, 8, 25, 16, 15, 24, 3)
		c.quad(8, 14, 16, 10, 21, 15, 13, 19, 4)
		c.line(8, 13, 16, 9, 5) // metallic rim glint
		// Incandescent glowing atmospheric entry cracks & molten bow edge!
		c.line(5, 15, 13, 19, 9)
		c.line(13, 19, 22, 15, 10)
		c.line(13, 19, 16, 25, 9)
		c.line(5, 15, 9, 21, 7)
		c.line(6, 16, 11, 22, 10)
		c.set(6, 15, 11)
		c.set(13, 19, 11)
		c.set(14, 18, 15)
		c.addOutline(1)
		out = append(out, c.packColMajor()...)
	}

	// 6: Large Asteroid (+88, 2 frames x 32x32 = 32 tiles — craggy faceted rotating space boulder!)
	for f := 0; f < 2; f++ {
		c := newCanvas(32, 32)
		rot := float64(f) * 0.85
		drawCraggyAsteroid(c, 16.0, 16.0, 13.6, 12.2, rot)
		// Sculpted concave impact craters (rotated with rock!)
		craters := [][3]float64{
			{-4.5, -3.0, 3.2},
			{4.8, 2.2, 3.6},
			{-1.5, 5.5, 2.4},
		}
		for _, cr := range craters {
			cx := 16.0 + cr[0]*math.Cos(rot) - cr[1]*math.Sin(rot)
			cy := 16.0 + cr[0]*math.Sin(rot) + cr[1]*math.Cos(rot)
			r := cr[2]
			// Crater shadow pit + sunlit bottom-right inner rim
			c.circle(cx+0.8, cy+0.8, r, 5)
			c.circle(cx, cy, r, 3)
			c.circle(cx-0.5, cy-0.5, r*0.72, 2)
		}
		c.addOutline(1)
		out = append(out, c.packColMajor()...)
	}

	// 7: Medium Asteroid (+120, 2 frames x 16x16 = 8 tiles — compact jagged rotating space rock!)
	for f := 0; f < 2; f++ {
		c := newCanvas(16, 16)
		rot := float64(f) * 1.05
		drawCraggyAsteroid(c, 8.0, 8.0, 6.4, 5.8, rot)
		cx := 8.0 + 1.8*math.Cos(rot)
		cy := 8.0 + 1.8*math.Sin(rot)
		c.circle(cx, cy, 1.8, 2)
		c.set(int(cx+1.2), int(cy+1.2), 5)
		c.addOutline(1)
		out = append(out, c.packColMajor()...)
	}

	// 8: Orbital Defense Laser Satellite (+128, 2 frames x 32x32 = 32 tiles — unmistakable Earth orbit platform!)
	// Frame 0 = standby patrol; Frame 1 = solar arrays shimmering & laser aperture charging hot white-amber!
	for f := 0; f < 2; f++ {
		c := newCanvas(32, 32)
		// Top gridded sapphire solar panel wing (y=1..9)
		c.rect(8, 1, 21, 8, 4)
		c.rect(9, 2, 19, 6, 12)
		for gx := 12; gx <= 24; gx += 4 {
			c.line(gx, 2, gx, 7, 4)
		}
		c.line(9, 5, 27, 5, 4)
		// Solar cell highlights (brighter in charging frame!)
		glint := uint8(13)
		if f == 1 {
			glint = 15
		}
		c.line(9, 2, 27, 2, 13)
		c.set(10, 3, glint)
		c.set(14, 3, glint)
		c.set(18, 3, glint)
		c.set(22, 3, glint)
		c.set(26, 3, glint)

		// Bottom gridded sapphire solar panel wing (y=23..30)
		c.rect(8, 23, 21, 8, 3)
		c.rect(9, 24, 19, 6, 12)
		for gx := 12; gx <= 24; gx += 4 {
			c.line(gx, 24, gx, 29, 3)
		}
		c.line(9, 27, 27, 27, 3)
		c.line(9, 24, 27, 24, 13)
		if f == 1 {
			c.set(10, 25, 15)
			c.set(18, 25, 15)
			c.set(26, 25, 15)
		}

		// Central vertical truss mast linking wings to bus
		c.rect(17, 9, 4, 14, 4)
		c.line(17, 9, 17, 22, 5)
		c.line(20, 9, 20, 22, 2)

		// Octagonal gold thermal-foil satellite bus (center-right)
		c.rect(12, 11, 14, 10, 9)
		c.rect(13, 12, 12, 8, 10)
		c.line(13, 12, 24, 12, 11) // sunlit gold foil crease
		c.line(18, 12, 18, 19, 9)
		c.rect(25, 13, 4, 6, 4) // rear telemetry dish/thruster
		c.line(28, 12, 28, 19, 5)

		// Left-facing heavy crimson armored laser projector cannon!
		c.rect(4, 12, 10, 8, 6)
		c.rect(5, 13, 8, 6, 7)
		c.line(5, 13, 12, 13, 8)
		// Focusing prongs & lens aperture
		c.rect(2, 12, 3, 2, 4)
		c.rect(2, 18, 3, 2, 4)
		if f == 0 {
			c.rect(3, 14, 3, 4, 9)
			c.rect(3, 15, 2, 2, 10)
		} else {
			// Blazing charged laser lens telegraph!
			c.circle(3.5, 16.0, 3.2, 10)
			c.circle(3.0, 16.0, 2.2, 11)
			c.circle(2.5, 16.0, 1.3, 15)
		}
		c.addOutline(1)
		out = append(out, c.packColMajor()...)
	}

	// 9: Rotating Orbital Sensor Pod (+160, 2 frames x 16x16 = 8 tiles)
	for f := 0; f < 2; f++ {
		c := newCanvas(16, 16)
		// Rotating miniature solar vanes (vertical in frame 0, diagonal in frame 1)
		if f == 0 {
			c.rect(7, 1, 2, 4, 12)
			c.set(7, 1, 13)
			c.rect(7, 11, 2, 4, 12)
			c.set(7, 14, 13)
			c.line(12, 8, 14, 8, 5) // rear comm whip antenna
		} else {
			c.line(3, 2, 6, 5, 12)
			c.line(4, 2, 6, 4, 13)
			c.line(10, 11, 13, 14, 12)
			c.line(10, 12, 12, 14, 13)
			c.line(11, 4, 14, 2, 5)
		}
		// Gold-and-steel spherical orbital sensor chassis
		c.circle(8, 8, 4.4, 3)
		c.circle(8, 8, 3.6, 10)
		c.circle(7.5, 7.2, 2.2, 11)
		c.rect(4, 6, 3, 4, 4) // left-facing armored optical shroud
		// Blinking crimson targeting eye
		if f == 0 {
			c.rect(4, 7, 2, 2, 7)
			c.set(4, 7, 8)
		} else {
			c.rect(4, 7, 2, 2, 8)
			c.set(4, 7, 15)
		}
		c.addOutline(1)
		out = append(out, c.packColMajor()...)
	}

	// 10: Station Defense Turret (+168, 32x32 = 16 tiles — bottom-mounted floor turret; flipY=true for ceiling!)
	{
		c := newCanvas(32, 32)
		// Wide flat riveted armored steel mounting base along bottom (y=23..30)
		c.rect(2, 24, 28, 7, 3)
		c.rect(4, 25, 24, 5, 4)
		c.line(3, 24, 28, 24, 5) // top bevel highlight
		c.line(2, 30, 29, 30, 2)
		// Warning bolts along turret base
		c.rect(6, 26, 2, 2, 10)
		c.rect(15, 26, 2, 2, 10)
		c.rect(24, 26, 2, 2, 10)

		// Rotating armored pedestal collar
		c.rect(7, 20, 18, 4, 3)
		c.rect(9, 21, 14, 3, 4)
		c.line(8, 20, 23, 20, 5)

		// Twin heavy angled forward/left-upward autocannon barrels!
		c.quad(2, 11, 16, 13, 16, 16, 2, 14, 4)
		c.line(2, 11, 15, 13, 5)
		c.rect(1, 11, 2, 3, 13) // upper muzzle cyan flash vent

		c.quad(3, 16, 16, 17, 16, 20, 3, 19, 3)
		c.line(3, 16, 15, 17, 4)
		c.rect(2, 16, 2, 3, 12) // lower muzzle vent

		// Sculpted armored crimson & gunmetal turret cupola dome
		c.ellipse(18, 16, 9.2, 8.2, 6)
		c.ellipse(18, 15.5, 8.0, 7.0, 7)
		c.ellipse(17, 13.5, 5.6, 4.4, 8)
		c.rect(17, 11, 8, 9, 3)
		c.rect(18, 12, 6, 7, 4)
		c.line(18, 12, 23, 12, 5)
		// Glowing amber target-acquisition optics visor
		c.rect(11, 13, 5, 4, 9)
		c.rect(11, 14, 4, 2, 10)
		c.set(12, 14, 11)
		c.set(11, 14, 15)
		c.addOutline(1)
		out = append(out, c.packColMajor()...)
	}

	return out
}

// bakeFXSprites packs all 220 FX tiles (starting at vramFXBase = 477, col-major):
//
//	+0   (16): 4-frame TOZ Siphon Drone (4 x 16x16)
//	+16  ( 8): 2-frame TOZ Shield-Block Flash & Deflector Barrier Overlay (2 x 16x16)
//	+24  ( 2): Pulse Lance (16x8)
//	+26  ( 1): Spread Diamond (8x8)
//	+27  ( 2): Homing Missile (16x8)
//	+29  ( 1): Orbital Orb (8x8)
//	+30  ( 8): Charge Blast / MEGA BEAM (32x16)
//	+38  ( 2): 2-frame High-Contrast Enemy Coral Plasma Orb (2 x 8x8)
//	+40  ( 4): 2-frame Hero Thruster Flame (2 x 16x8)
//	+44  ( 8): 2-frame Power/Shield Crystal Pickups (2 x 16x16)
//	+52  (16): 2-frame Jagged Forked Lightning Bolt (2 x 16x32)
//	+68  (16): Drone Bomb Expanding Shockwave Ring (32x32)
//	+84  (48): 3-frame Crisp Fiery Explosion (3 x 32x32)
//	+132 (16): 2-frame Atmospheric Re-Entry Plasma Bow-Shock Nose Shield (2 x 16x32)
//	+148 ( 4): 2-frame Satellite Laser Telegraph / Active Beam Segment (2 x 16x8)
//	+152 ( 8): Charged Pulse — Plasma Rail Lance (32x16, 4x2)
//	+160 (16): Charged Spread — Starburst Fireball Nova (32x32, 4x4)
//	+176 ( 8): Charged Homing — Heavy Seeker Cluster Pod (32x16, 4x2)
//	+184 (16): Charged Orbital — Giant Orbital Saw Ring (32x32, 4x4)
//	+200 (16): Charged Mega — Colossal Giga Beam Wave Head (32x32, 4x4)
//	+216 ( 4): Charging Nose Vortex Aura (16x16, 2x2)
func bakeFXSprites() []byte {
	out := make([]byte, 0, 220*32)

	// +0..15: 4-frame spinning Gaiares-style TOZ Siphon Drone (16x16, Pal 1 normal / Pal 3 latched)
	for f := 0; f < 4; f++ {
		c := newCanvas(16, 16)
		ang := float64(f) * math.Pi / 4.0
		for b := 0; b < 4; b++ {
			a := ang + float64(b)*math.Pi/2.0
			x1 := 8 + int(math.Round(math.Cos(a)*6.4))
			y1 := 8 + int(math.Round(math.Sin(a)*6.4))
			x2 := 8 + int(math.Round(math.Cos(a+0.35)*5.0))
			y2 := 8 + int(math.Round(math.Sin(a+0.35)*5.0))
			c.line(8, 8, x1, y1, 8)
			c.line(x1, y1, x2, y2, 7)
			c.set(x1, y1, 9)
		}
		// Armored metallic gyro collar + glowing amber-gold siphon core
		c.circle(8, 8, 4.4, 3)
		c.circle(8, 8, 3.6, 5)
		c.circle(8, 8, 2.5, 11)
		c.circle(7.6, 7.6, 1.5, 12)
		c.set(7, 7, 6)
		c.addOutline(1)
		out = append(out, c.packColMajor()...)
	}

	// +16..23: 2-frame TOZ Shield-Block Flash & Energy Barrier Overlay (16x16, Pal 3)
	for f := 0; f < 2; f++ {
		c := newCanvas(16, 16)
		if f == 0 {
			// Crisp octagonal/circular emerald-cyan deflector shield bubble!
			for y := 0; y < 16; y++ {
				for x := 0; x < 16; x++ {
					dx := float64(x) + 0.5 - 8.0
					dy := float64(y) + 0.5 - 8.0
					d := math.Hypot(dx, dy)
					if d >= 5.2 && d <= 7.6 {
						if d >= 6.0 && d <= 6.9 {
							c.set(x, y, 8) // blazing white-cyan ring
						} else if dx > 0 {
							c.set(x, y, 15) // forward facing emerald deflector arc
						} else {
							c.set(x, y, 7) // glowing cyan ring
						}
					}
				}
			}
			// Directional spark streaks on forward impact edge
			c.line(12, 2, 15, 0, 8)
			c.line(12, 13, 15, 15, 8)
		} else {
			// Blinding starburst deflection flash when blocking an enemy shot!
			c.line(8, 0, 8, 15, 7)
			c.line(0, 8, 15, 8, 7)
			c.line(2, 2, 13, 13, 15)
			c.line(13, 2, 2, 13, 15)
			c.line(8, 2, 8, 13, 8)
			c.line(2, 8, 13, 8, 8)
			c.circle(8, 8, 4.0, 13)
			c.circle(8, 8, 2.4, 8)
		}
		out = append(out, c.packColMajor()...)
	}

	// +24..25: Pulse Lance (16x8)
	{
		c := newCanvas(16, 8)
		c.rect(1, 2, 14, 4, 5)
		c.rect(2, 3, 13, 2, 7)
		c.rect(9, 3, 6, 2, 8)
		c.set(15, 3, 8)
		c.set(15, 4, 8)
		out = append(out, c.packColMajor()...)
	}

	// +26: Spread Diamond (8x8)
	{
		c := newCanvas(8, 8)
		c.tri(4, 0, 7, 4, 4, 7, 11)
		c.tri(4, 0, 1, 4, 4, 7, 11)
		c.circle(4, 4, 2.2, 12)
		c.set(4, 3, 8)
		c.set(3, 4, 8)
		out = append(out, c.packColMajor()...)
	}

	// +27..28: Homing Missile (16x8)
	{
		c := newCanvas(16, 8)
		c.tri(0, 4, 4, 2, 4, 6, 11) // exhaust plume
		c.rect(2, 3, 2, 2, 13)
		c.rect(4, 2, 8, 4, 6)
		c.line(5, 2, 11, 2, 8)
		c.tri(11, 1, 15, 4, 11, 7, 2) // crimson warhead tip
		c.set(13, 3, 8)
		c.addOutline(1)
		out = append(out, c.packColMajor()...)
	}

	// +29: Orbital Orb (8x8)
	{
		c := newCanvas(8, 8)
		c.circle(4, 4, 3.5, 5)
		c.circle(4, 4, 2.4, 7)
		c.circle(3.5, 3.5, 1.3, 8)
		out = append(out, c.packColMajor()...)
	}

	// +30..37: Charge Blast / MEGA BEAM (32x16)
	{
		c := newCanvas(32, 16)
		c.ellipse(16, 8, 15.2, 7.2, 5)
		c.ellipse(18, 8, 13.4, 5.2, 6)
		c.ellipse(20, 8, 11.4, 3.4, 7)
		c.rect(6, 6, 23, 4, 7)
		c.rect(10, 7, 20, 2, 8)
		// Crescent leading plasma shock arc
		c.line(26, 2, 30, 5, 8)
		c.line(26, 13, 30, 10, 8)
		out = append(out, c.packColMajor()...)
	}

	// +38..39: 2-frame Ultra-Readable Enemy Coral Plasma Orb (2 x 8x8 — dark-outlined so it pops on ANY sky!)
	for f := 0; f < 2; f++ {
		c := newCanvas(8, 8)
		r := 3.0
		if f == 1 {
			r = 3.3
		}
		c.circle(4, 4, r, 2)
		c.circle(4, 4, r-0.9, 3)
		if f == 0 {
			c.circle(3.6, 3.6, 1.3, 4)
		} else {
			c.circle(4.0, 4.0, 1.7, 8)
		}
		c.addOutline(1)
		out = append(out, c.packColMajor()...)
	}

	// +40..43: 2-frame Hero Afterburner Thruster Flame (2 x 16x8, blue ion ramp)
	for f := 0; f < 2; f++ {
		c := newCanvas(16, 8)
		tip := 1 + f*3
		c.tri(tip, 4, 15, 1, 15, 7, 5)
		c.tri(tip+3, 4, 15, 2, 15, 6, 6)
		c.tri(tip+6, 4, 15, 3, 15, 5, 7)
		c.rect(12, 3, 4, 2, 8)
		out = append(out, c.packColMajor()...)
	}

	// +44..51: 2-frame Faceted Power/Shield Crystal Pickup (2 x 16x16)
	for f := 0; f < 2; f++ {
		c := newCanvas(16, 16)
		r := 6.2 - float64(f)*0.6
		c.circle(8, 8, r, 11)
		c.circle(8, 8, r-1.5, 12)
		c.circle(7.2, 7.2, r-3.0, 13)
		c.circle(6.8, 6.8, 1.6, 8)
		// Outer gleaming cross rays on alternate frame
		if f == 1 {
			c.line(8, 1, 8, 3, 8)
			c.line(8, 12, 8, 14, 8)
			c.line(1, 8, 3, 8, 8)
			c.line(12, 8, 14, 8, 8)
		}
		c.addOutline(1)
		out = append(out, c.packColMajor()...)
	}

	// +52..67: 2-frame Jagged Forked Lightning Bolt (2 x 16x32 = 16 tiles, Pal 3: 14 violet, 7 cyan, 8 white)
	bolts := [2][][2]int{
		{{9, 0}, {5, 6}, {11, 13}, {4, 20}, {10, 26}, {6, 31}},
		{{6, 0}, {11, 7}, {5, 14}, {11, 21}, {5, 27}, {9, 31}},
	}
	for f := 0; f < 2; f++ {
		c := newCanvas(16, 32)
		pts := bolts[f]
		for i := 0; i < len(pts)-1; i++ {
			c.line(pts[i][0]-2, pts[i][1], pts[i+1][0]-2, pts[i+1][1], 14)
			c.line(pts[i][0]+2, pts[i][1], pts[i+1][0]+2, pts[i+1][1], 14)
			c.line(pts[i][0]-1, pts[i][1], pts[i+1][0]-1, pts[i+1][1], 7)
			c.line(pts[i][0]+1, pts[i][1], pts[i+1][0]+1, pts[i+1][1], 7)
			c.line(pts[i][0], pts[i][1], pts[i+1][0], pts[i+1][1], 8)
		}
		// Crackling forked side branches
		if f == 0 {
			c.line(11, 13, 15, 19, 14)
			c.line(11, 13, 14, 18, 7)
			c.line(11, 13, 13, 16, 8)
			c.line(4, 20, 0, 26, 7)
		} else {
			c.line(5, 14, 1, 20, 14)
			c.line(5, 14, 2, 19, 7)
			c.line(11, 21, 15, 27, 7)
			c.line(11, 21, 13, 25, 8)
		}
		out = append(out, c.packColMajor()...)
	}

	// +68..83: Drone Bomb Expanding Shockwave Ring (32x32 = 16 tiles)
	{
		c := newCanvas(32, 32)
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				dx := float64(x) + 0.5 - 16.0
				dy := float64(y) + 0.5 - 16.0
				d := math.Hypot(dx, dy)
				if d >= 9.5 && d <= 15.6 {
					if d >= 12.0 && d <= 13.8 {
						c.set(x, y, 8)
					} else if d >= 10.8 && d <= 14.8 {
						c.set(x, y, 7)
					} else {
						c.set(x, y, 14)
					}
				}
			}
		}
		out = append(out, c.packColMajor()...)
	}

	// +84..131: 3-frame Crisp Arcade Fiery Explosion (3 x 32x32 = 48 tiles)
	for f := 0; f < 3; f++ {
		c := newCanvas(32, 32)
		switch f {
		case 0: // Blinding initial flash core + fiery plasma spikes!
			for a := 0; a < 8; a++ {
				ang := float64(a) * math.Pi / 4.0
				x1 := 16 + int(math.Round(math.Cos(ang)*14.0))
				y1 := 16 + int(math.Round(math.Sin(ang)*14.0))
				c.line(16, 16, x1, y1, 11)
			}
			c.circle(16, 16, 11.0, 11)
			c.circle(16, 16, 8.2, 12)
			c.circle(16, 16, 5.8, 13)
			c.circle(16, 16, 3.6, 8)
		case 1: // Full billowing multi-pocket arcade fireball!
			c.circle(16, 16, 14.2, 9)
			c.circle(13, 13, 9.5, 10)
			c.circle(20, 18, 9.0, 10)
			c.circle(18, 11, 7.5, 11)
			c.circle(12, 20, 7.5, 11)
			c.circle(16, 16, 8.2, 12)
			c.circle(15, 15, 5.0, 13)
			c.circle(14, 14, 2.8, 8)
		case 2: // Dissipating fiery smoke ring & flying hot embers!
			for a := 0; a < 8; a++ {
				ang := float64(a)*math.Pi/4.0 + 0.25
				px := 16.0 + math.Cos(ang)*10.2
				py := 16.0 + math.Sin(ang)*10.2
				c.circle(px, py, 4.6, 9)
				c.circle(px-0.6, py-0.6, 3.0, 10)
				c.circle(px-0.8, py-0.8, 1.6, 12)
			}
		}
		out = append(out, c.packColMajor()...)
	}

	// +132..147: 2-frame Atmospheric Re-Entry Plasma Bow-Shock Nose Shield (2 x 16x32 = 16 tiles, Pal 3)
	// Sweeps cleanly around the right-facing nose of the Hero Starfighter during Stage 2B peak re-entry!
	for f := 0; f < 2; f++ {
		c := newCanvas(16, 32)
		for y := 1; y < 31; y++ {
			dy := float64(y) + 0.5 - 16.0
			// Parabolic supersonic bow-shock curve x(y): apex at x=14.5, sweeps back toward x=1 at top/bottom
			apexX := 14.2 - 0.058*dy*dy + float64(f)*0.4*math.Sin(dy*0.7)
			for x := 0; x < 16; x++ {
				dx := apexX - (float64(x) + 0.5)
				if dx < -0.6 || dx > 6.5 {
					continue
				}
				// Thin intense stagnation point at nose tip (|dy|<5), streaming plasma whiskers at flanks!
				dist := math.Abs(dx)
				flicker := math.Sin(float64(y)*0.9+float64(f)*3.1) * 0.65
				switch {
				case dist < 1.2 && math.Abs(dy) < 6.0:
					c.set(x, y, 8) // incandescent white stagnation heat glow
				case dist < 2.2 && math.Abs(dy) < 10.5:
					c.set(x, y, 13) // blinding yellow plasma shock
				case dx >= 0 && dx < 3.5+flicker:
					c.set(x, y, 12) // hot golden plasma sheath
				case dx >= 0 && dx < 5.2+flicker:
					c.set(x, y, 11) // roaring orange entry plasma
				case dx >= 0 && dx < 6.4+flicker && ((x+y+f)&1) == 0:
					c.set(x, y, 10) // trailing red-orange friction sparks
				}
			}
		}
		out = append(out, c.packColMajor()...)
	}

	// +148..151: 2-frame Satellite Laser Telegraph / Active Laser Beam Segment (2 x 16x8 = 4 tiles, Pal 3)
	for f := 0; f < 2; f++ {
		c := newCanvas(16, 8)
		if f == 0 {
			// Frame 0: crisp thin dashed targeting telegraph beam
			for x := 0; x < 16; x++ {
				if (x & 3) < 3 {
					c.set(x, 3, 2)
					c.set(x, 4, 4)
				}
			}
		} else {
			// Frame 1: thick blazing orbital laser / TOZ siphon energy tether!
			c.rect(0, 1, 16, 6, 5)
			c.rect(0, 2, 16, 4, 7)
			c.rect(0, 3, 16, 2, 8)
		}
		out = append(out, c.packColMajor()...)
	}

	// +152..159: Charged Pulse — Plasma Rail Lance (32x16, 4x2 = 8 tiles, Pal 3)
	// Hyper-velocity piercing cyan-white railgun spear with violet Mach shock rings!
	{
		c := newCanvas(32, 16)
		// Ionized outer plasma wake tapering forward
		c.tri(0, 6, 30, 8, 0, 10, 5)
		c.tri(4, 4, 31, 8, 4, 12, 5)
		// Luminous cyan mid lance shaft
		c.tri(2, 6, 31, 8, 2, 10, 6)
		c.rect(5, 5, 22, 6, 6)
		c.tri(22, 4, 31, 8, 22, 12, 7)
		// Two glowing electromagnetic violet-cyan Mach shock rings around the lance
		for _, rx := range []int{10, 19} {
			c.ellipse(float64(rx), 8.0, 2.2, 6.8, 14)
			c.ellipse(float64(rx)+0.8, 8.0, 1.4, 5.2, 7)
			c.ellipse(float64(rx)+0.5, 8.0, 1.0, 3.6, 5)
		}
		// Razor-bright incandescent white core spine + piercing arrowhead tip
		c.rect(3, 6, 25, 4, 7)
		c.rect(6, 7, 24, 2, 8)
		c.line(23, 5, 30, 8, 8)
		c.line(23, 10, 30, 8, 8)
		c.set(31, 7, 8)
		c.set(31, 8, 8)
		out = append(out, c.packColMajor()...)
	}

	// +160..175: Charged Spread — Starburst Fireball Nova (32x32, 4x4 = 16 tiles, Pal 3)
	// Blazing 8-pointed solar starburst nova with fiery orange/gold/white corona spikes!
	{
		c := newCanvas(32, 32)
		// 8 radiant blazing solar flare spikes (4 cardinal long spikes + 4 diagonal corona spikes)
		c.tri(16, 0, 12, 14, 20, 14, 10)
		c.tri(16, 31, 12, 18, 20, 18, 10)
		c.tri(0, 16, 14, 12, 14, 20, 10)
		c.tri(31, 16, 18, 12, 18, 20, 10)
		c.tri(16, 2, 14, 14, 18, 14, 12)
		c.tri(16, 29, 14, 18, 18, 18, 12)
		c.tri(2, 16, 14, 14, 14, 18, 12)
		c.tri(29, 16, 18, 14, 18, 18, 12)
		// Diagonal golden-red solar corona flares
		c.tri(4, 4, 13, 10, 10, 13, 11)
		c.tri(27, 4, 19, 10, 22, 13, 11)
		c.tri(4, 27, 13, 22, 10, 19, 11)
		c.tri(27, 27, 19, 22, 22, 19, 11)
		c.line(5, 5, 26, 26, 13)
		c.line(26, 5, 5, 26, 13)
		// Turbulent multi-layered molten fireball core
		c.circle(16, 16, 10.2, 9)
		c.circle(16, 16, 8.8, 10)
		c.circle(15.5, 15.5, 7.2, 11)
		c.circle(16.0, 16.0, 5.6, 12)
		c.circle(15.6, 15.6, 4.0, 13)
		c.circle(16.0, 16.0, 2.5, 8)
		// Bright incandescent inner star cross
		c.line(16, 6, 16, 25, 8)
		c.line(6, 16, 25, 16, 8)
		out = append(out, c.packColMajor()...)
	}

	// +176..183: Charged Homing — Heavy Seeker Cluster Pod (32x16, 4x2 = 8 tiles, Pal 3)
	// Armored twin-warhead smart cluster torpedo with swept stabilizers & twin rocket plumes!
	{
		c := newCanvas(32, 16)
		// Twin roaring afterburner rocket exhaust flames at rear (x=0..8)
		c.tri(0, 5, 9, 2, 9, 8, 10)
		c.tri(2, 5, 9, 3, 9, 7, 11)
		c.tri(5, 5, 9, 4, 9, 6, 13)
		c.tri(0, 11, 9, 8, 9, 14, 10)
		c.tri(2, 11, 9, 9, 9, 13, 11)
		c.tri(5, 11, 9, 10, 9, 12, 13)
		// Swept aerodynamic crimson-edged stabilizer fins
		c.quad(8, 5, 18, 4, 15, 1, 7, 1, 5)
		c.line(8, 1, 15, 1, 2)
		c.quad(8, 11, 18, 12, 15, 15, 7, 15, 5)
		c.line(8, 14, 15, 14, 2)
		// Heavy cylindrical armored pod fuselage (x=8..23)
		c.rect(8, 4, 16, 8, 5)
		c.rect(9, 5, 14, 6, 6)
		c.line(9, 5, 22, 5, 7)
		c.line(10, 6, 20, 6, 8) // metallic specular top ridge
		// Vertical pod seam & glowing gold targeting optics
		c.line(15, 4, 15, 11, 1)
		c.rect(17, 6, 4, 4, 12)
		c.set(18, 7, 8)
		c.set(19, 7, 13)
		// Dual heavy crimson warhead nose cones (upper & lower cluster tips!)
		c.tri(22, 2, 30, 5, 22, 8, 2)
		c.tri(23, 3, 29, 5, 23, 6, 3)
		c.set(27, 5, 8)
		c.tri(22, 8, 30, 11, 22, 14, 2)
		c.tri(23, 9, 29, 11, 23, 12, 3)
		c.set(27, 11, 8)
		// Central seeker spike nose
		c.rect(24, 7, 6, 2, 7)
		c.set(30, 7, 8)
		c.set(30, 8, 8)
		c.addOutline(1)
		out = append(out, c.packColMajor()...)
	}

	// +184..199: Charged Orbital — Giant Orbital Saw Ring (32x32, 4x4 = 16 tiles, Pal 3)
	// Rotating serrated emerald/cyan/white plasma buzzsaw ring with 8 curved razor teeth!
	{
		c := newCanvas(32, 32)
		for y := 0; y < 32; y++ {
			for x := 0; x < 32; x++ {
				dx := float64(x) + 0.5 - 16.0
				dy := float64(y) + 0.5 - 16.0
				r := math.Hypot(dx, dy)
				ang := math.Atan2(dy, dx)
				// 8 asymmetric swept sawtooth blades around perimeter
				toothPhase := math.Mod(ang+math.Pi, math.Pi/4.0) / (math.Pi / 4.0)
				outerR := 11.4 + 4.2*toothPhase
				if toothPhase > 0.78 {
					outerR = 11.4 + 4.2*(1.0-(toothPhase-0.78)/0.22)
				}
				switch {
				case r <= 4.2:
					// Glowing central gyro core
					if r <= 2.0 {
						c.set(x, y, 8)
					} else if r <= 3.2 {
						c.set(x, y, 12)
					} else {
						c.set(x, y, 14)
					}
				case r > 4.2 && r < 7.8:
					// 4 energy plasma spokes linking hub to saw ring
					spoke := math.Abs(math.Sin(2.0 * ang))
					if spoke < 0.28 {
						if spoke < 0.12 {
							c.set(x, y, 7)
						} else {
							c.set(x, y, 5)
						}
					}
				case r >= 7.8 && r <= outerR:
					// Serrated outer cutting ring: blazing white tooth tips, neon emerald rim, cyan body!
					switch {
					case r >= outerR-1.4 && toothPhase > 0.45:
						c.set(x, y, 8) // razor-white cutting edge
					case r >= 11.0:
						c.set(x, y, 15) // vibrant neon emerald saw blades
					case r >= 9.3:
						c.set(x, y, 7) // luminous inner cyan ring
					default:
						c.set(x, y, 6) // deep plasma support rim
					}
				}
			}
		}
		out = append(out, c.packColMajor()...)
	}

	// +200..215: Charged Mega Beam — Colossal Giga Beam Wave Head (32x32, 4x4 = 16 tiles, Pal 3)
	// Towering 32px-tall plasma wave cannon crest; left edge x=0..18 tiles seamlessly for full-screen beam!
	{
		c := newCanvas(32, 32)
		for y := 0; y < 32; y++ {
			dy := math.Abs(float64(y)+0.5-16.0) / 15.0 // 0 at center, 1 at top/bottom
			// Parabolic forward wave-front bow reaching x=31 at center, sweeping back to x=14 at edges
			frontX := 31.2 - 17.5*dy*dy
			for x := 0; x < 32; x++ {
				fx := float64(x) + 0.5
				if fx > frontX {
					continue
				}
				// Wave distortion ripple along horizontal beam flanks
				ripple := math.Sin(fx*0.55) * 0.08
				rNorm := dy + ripple
				distToBow := frontX - fx
				switch {
				case distToBow < 2.2 && dy < 0.88:
					c.set(x, y, 8) // blinding white leading crescent shockwave bow!
				case distToBow < 4.4 && dy < 0.94:
					c.set(x, y, 13) // hot golden-yellow plasma compression wave
				case rNorm < 0.22:
					c.set(x, y, 8) // incandescent white core wall
				case rNorm < 0.44:
					c.set(x, y, 7) // blazing electric cyan inner beam
				case rNorm < 0.64:
					c.set(x, y, 6) // deep plasma mid beam
				case rNorm < 0.80:
					c.set(x, y, 5) // rich cobalt outer beam sheath
				case rNorm < 0.94:
					// Crackling electric violet energy arcs along top & bottom edges!
					if ((x + y) & 1) == 0 {
						c.set(x, y, 14)
					} else if distToBow < 7.0 {
						c.set(x, y, 12)
					}
				}
			}
		}
		out = append(out, c.packColMajor()...)
	}

	// +216..219: Charging Nose Vortex Aura (16x16, 2x2 = 4 tiles, Pal 3)
	// Swirling 4-arm converging energy vortex drawn at hero nose while charging Lv1 -> Lv3!
	{
		c := newCanvas(16, 16)
		for y := 0; y < 16; y++ {
			for x := 0; x < 16; x++ {
				dx := float64(x) + 0.5 - 8.0
				dy := float64(y) + 0.5 - 8.0
				r := math.Hypot(dx, dy)
				ang := math.Atan2(dy, dx)
				if r > 7.6 {
					continue
				}
				if r < 2.2 {
					c.set(x, y, 8)
					continue
				}
				spiral := math.Sin(4.0*ang + r*0.75)
				switch {
				case r < 3.6:
					c.set(x, y, 13) // bright yellow-white inner core
				case spiral > 0.45:
					c.set(x, y, 7) // electric cyan converging vortex arm
				case spiral > 0.05 && r < 6.4:
					c.set(x, y, 14) // violet plasma trail
				case r >= 5.6 && r <= 7.2 && spiral > -0.2:
					c.set(x, y, 15) // outer emerald charge corona
				}
			}
		}
		out = append(out, c.packColMajor()...)
	}

	return out
}

// bakeDreadnoughtBossSprites draws a dramatic 128x96 left-facing Dreadnought Boss
// packed as 4x3 = 12 hardware sprites of 32x32 (192 tiles = 6,144 B, Pal 2).
func bakeDreadnoughtBossSprites() []byte {
	c := newCanvas(128, 96)

	// Massive swept imperial crimson & gunmetal upper and lower destructible assault wings
	// Upper wing (sits cleanly in top 32px row!)
	c.quad(24, 24, 118, 2, 122, 14, 104, 38, 6)
	c.quad(30, 24, 114, 6, 117, 14, 102, 34, 7)
	c.line(30, 23, 114, 5, 8) // sunlit upper wing ridge
	// Upper armored wing armor ribbing
	for x := 52; x <= 104; x += 16 {
		c.line(x, 14, x-8, 30, 2)
		c.line(x+1, 14, x-7, 30, 5)
	}
	// Upper heavy destructible wing cannon pod
	c.rect(12, 12, 36, 10, 3)
	c.rect(14, 13, 32, 8, 4)
	c.line(14, 13, 45, 13, 5)
	c.rect(6, 14, 12, 6, 4)
	c.line(6, 14, 17, 14, 5)
	c.rect(4, 15, 4, 4, 12)
	c.rect(4, 16, 3, 2, 13) // glowing cyan rail emitter

	// Lower wing (sits cleanly in bottom 32px row!)
	c.quad(24, 72, 118, 94, 122, 82, 104, 58, 6)
	c.quad(30, 72, 114, 90, 117, 82, 102, 62, 7)
	c.line(30, 73, 114, 91, 2)
	for x := 52; x <= 104; x += 16 {
		c.line(x, 82, x-8, 66, 2)
		c.line(x+1, 82, x-7, 66, 4)
	}
	// Lower heavy destructible wing cannon pod
	c.rect(12, 74, 36, 10, 3)
	c.rect(14, 75, 32, 8, 4)
	c.line(14, 75, 45, 75, 5)
	c.rect(6, 76, 12, 6, 4)
	c.rect(4, 77, 4, 4, 12)
	c.rect(4, 78, 3, 2, 13)

	// Central armored Dreadnought hull & fortress superstructure
	c.rect(28, 26, 88, 44, 2)
	c.rect(30, 28, 84, 40, 3)
	c.rect(34, 31, 76, 34, 4)
	c.line(34, 31, 109, 31, 5) // top armor bevel
	c.line(34, 64, 109, 64, 2)

	// Razor-sharp armored crimson ramming prow beak
	c.tri(2, 48, 36, 26, 36, 70, 6)
	c.tri(6, 48, 36, 29, 36, 67, 7)
	c.tri(10, 48, 36, 33, 36, 48, 8)
	c.line(6, 47, 35, 29, 5)
	// Prow forward sensor vents
	c.rect(14, 44, 6, 8, 2)
	c.rect(15, 45, 4, 6, 12)
	c.rect(15, 46, 2, 4, 13)

	// Heavy vertical battleship armor ribs & glowing hull deck ports
	for x := 62; x <= 102; x += 13 {
		c.rect(x, 29, 5, 38, 2)
		c.rect(x+1, 31, 3, 34, 4)
		c.line(x+1, 31, x+1, 64, 5)
		c.set(x+2, 35, 13) // bridge/deck telemetry ports
		c.set(x+2, 60, 13)
	}

	// Armored Command Bridge Tower (upper center-rear)
	c.rect(70, 20, 24, 11, 3)
	c.rect(72, 21, 20, 9, 4)
	c.line(72, 21, 91, 21, 5)
	c.rect(72, 24, 12, 3, 12) // glowing cyan command bridge slit
	c.line(73, 25, 82, 25, 13)

	// Exposed Glowing Singularity Reactor Core (centered at x=47, y=48; Pal 2 indices 10 & 11 pulse!)
	c.circle(47, 48, 15.2, 2)
	c.circle(47, 48, 13.4, 3)
	c.circle(47, 48, 11.6, 9)
	c.circle(47, 48, 8.8, 10)
	c.circle(45.5, 46.5, 5.4, 11)
	c.circle(44.5, 45.5, 2.8, 15)
	// Containment clamps gripping reactor core
	c.rect(45, 32, 4, 5, 5)
	c.rect(45, 59, 4, 5, 5)
	c.rect(31, 46, 5, 4, 5)
	c.rect(58, 46, 5, 4, 5)

	// Twin rear plasma ion thruster arrays
	for _, ty := range []int{32, 52} {
		c.rect(112, ty, 12, 12, 3)
		c.rect(114, ty+1, 8, 10, 4)
		c.rect(118, ty+2, 7, 8, 12)
		c.rect(121, ty+3, 4, 6, 13)
		c.rect(123, ty+4, 2, 4, 15)
	}

	c.addOutline(1)

	out := make([]byte, 0, 192*32)
	for sy := 0; sy < 96; sy += 32 {
		for sx := 0; sx < 128; sx += 32 {
			sub := newCanvas(32, 32)
			for y := 0; y < 32; y++ {
				for x := 0; x < 32; x++ {
					sub.set(x, y, c.get(sx+x, sy+y))
				}
			}
			out = append(out, sub.packColMajor()...)
		}
	}
	return out
}
