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

package bakeart

import "fmt"

// AllowSeamMask bit flags for AuditSelOut.
const (
	SeamLeft   uint8 = 1 << 0
	SeamRight  uint8 = 1 << 1
	SeamTop    uint8 = 1 << 2
	SeamBottom uint8 = 1 << 3
)

// SelOutOpts configures the v2 Sel-Out & Anti-Jaggy silhouette auditor.
type SelOutOpts struct {
	// InkIdx is the pure-black / deepest-ink palette index (default 1 when 0).
	InkIdx uint8
	// MaxBlackExtPct is the max allowed percentage (0..100) of exterior silhouette pixels using InkIdx.
	// Default 45 when 0. Set higher (e.g. 60) only if intentionally dark/void-cat.
	MaxBlackExtPct int
	// AllowSeamMask bitmask: 1=Left, 2=Right, 4=Top, 8=Bottom canvas borders ignored as seams.
	AllowSeamMask uint8
}

// SelOutAudit holds automated selective-outlining and anti-jaggy metrics for a sprite Canvas.
type SelOutAudit struct {
	ExteriorPixels      int
	BlackExteriorPixels int
	BlackExteriorPct    int      // 0..100
	ExtBlackDoubleCount int      // 2x2 blocks of InkIdx touching exterior/transparent (classic jaggy doubles)
	ExtBlackDoubles     [][2]int // top-left coords of 2x2 exterior InkIdx clumps
	Pass                bool
	Reasons             []string
}

// SpriteAuditV2 combines baseline/hygiene metrics (SpriteAudit) with Sel-Out & Anti-Jaggy metrics.
type SpriteAuditV2 struct {
	Hygiene SpriteAudit
	SelOut  SelOutAudit
	Pass    bool
	Reasons []string
}

// Canonical hue-shifted selective outline lookup tables matching V2_REFINEMENT_SPEC.md Section 1.
var (
	// SelOutMapPal1 maps Pal1Paprika surface indices to their hue-shifted lit-edge sel-out shades.
	// Index roles:
	//   1=ink, 2..4=void fur ramp, 5..6=peach skin, 7=rose-tan blush/sel-out,
	//   8..9=emerald eyes, 10=sky tunic, 11=deep sky, 12=white, 13=periwinkle,
	//   14=gold, 15=amber.
	SelOutMapPal1 = [16]uint8{
		0:  0,
		1:  1,
		2:  2,
		3:  2,
		4:  2,
		5:  7,
		6:  7,
		7:  3,
		8:  2,
		9:  2,
		10: 11,
		11: 3,
		12: 13,
		13: 4,
		14: 15,
		15: 15,
	}

	// SelOutMapPal2 maps Pal2Universal surface indices to their hue-shifted lit-edge sel-out shades.
	// Index roles:
	//   1=ink, 2..3=void fur/slate, 4=white, 5=periwinkle, 6=gold, 7=amber, 8=bronze,
	//   9=crimson, 10=deep crimson, 11=pink, 12=emerald, 13=deep teal, 14=cyan, 15=cobalt.
	SelOutMapPal2 = [16]uint8{
		0:  0,
		1:  1,
		2:  2,
		3:  2,
		4:  5,
		5:  3,
		6:  7,
		7:  8,
		8:  8,
		9:  10,
		10: 2,
		11: 10,
		12: 13,
		13: 2,
		14: 15,
		15: 3,
	}
)

// AuditSelOut audits a Canvas for 16-bit selective-outlining balance and 2x2 exterior black doubles.
func AuditSelOut(c *Canvas, opts SelOutOpts) SelOutAudit {
	if c == nil || c.W <= 0 || c.H <= 0 {
		return SelOutAudit{Pass: true}
	}
	inkIdx := opts.InkIdx
	if inkIdx == 0 {
		inkIdx = 1
	}
	maxPct := opts.MaxBlackExtPct
	if maxPct == 0 {
		maxPct = 45
	}

	isTransparentOrUnseamedBorder := func(x, y int) bool {
		if x < 0 {
			return (opts.AllowSeamMask & SeamLeft) == 0
		}
		if x >= c.W {
			return (opts.AllowSeamMask & SeamRight) == 0
		}
		if y < 0 {
			return (opts.AllowSeamMask & SeamTop) == 0
		}
		if y >= c.H {
			return (opts.AllowSeamMask & SeamBottom) == 0
		}
		return c.Pix[y*c.W+x] == 0
	}

	isExterior := func(x, y int) bool {
		if c.Pix[y*c.W+x] == 0 {
			return false
		}
		return isTransparentOrUnseamedBorder(x-1, y) ||
			isTransparentOrUnseamedBorder(x+1, y) ||
			isTransparentOrUnseamedBorder(x, y-1) ||
			isTransparentOrUnseamedBorder(x, y+1)
	}

	touchesTransparent8 := func(x, y int) bool {
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if dx == 0 && dy == 0 {
					continue
				}
				if isTransparentOrUnseamedBorder(x+dx, y+dy) {
					return true
				}
			}
		}
		return false
	}

	var audit SelOutAudit
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			if !isExterior(x, y) {
				continue
			}
			audit.ExteriorPixels++
			if c.Pix[y*c.W+x] == inkIdx {
				audit.BlackExteriorPixels++
			}
		}
	}
	if audit.ExteriorPixels > 0 {
		audit.BlackExteriorPct = (audit.BlackExteriorPixels * 100) / audit.ExteriorPixels
	}

	for y := 0; y < c.H-1; y++ {
		for x := 0; x < c.W-1; x++ {
			if c.Pix[y*c.W+x] != inkIdx ||
				c.Pix[y*c.W+x+1] != inkIdx ||
				c.Pix[(y+1)*c.W+x] != inkIdx ||
				c.Pix[(y+1)*c.W+x+1] != inkIdx {
				continue
			}
			if touchesTransparent8(x, y) ||
				touchesTransparent8(x+1, y) ||
				touchesTransparent8(x, y+1) ||
				touchesTransparent8(x+1, y+1) {
				audit.ExtBlackDoubles = append(audit.ExtBlackDoubles, [2]int{x, y})
			}
		}
	}
	audit.ExtBlackDoubleCount = len(audit.ExtBlackDoubles)

	if audit.BlackExteriorPct > maxPct {
		audit.Reasons = append(audit.Reasons, fmt.Sprintf(
			"black exterior %d%% exceeds max %d%% (%d/%d exterior px)",
			audit.BlackExteriorPct, maxPct, audit.BlackExteriorPixels, audit.ExteriorPixels))
	}
	if audit.ExtBlackDoubleCount > 0 {
		first := audit.ExtBlackDoubles[0]
		audit.Reasons = append(audit.Reasons, fmt.Sprintf(
			"found %d exterior 2x2 black double(s), first at (%d,%d)",
			audit.ExtBlackDoubleCount, first[0], first[1]))
	}
	audit.Pass = audit.BlackExteriorPct <= maxPct && audit.ExtBlackDoubleCount == 0
	return audit
}

// AuditSpriteV2 runs both Canvas.AuditSprite() (holes, strays, baseline) and AuditSelOut().
func AuditSpriteV2(c *Canvas, opts SelOutOpts) SpriteAuditV2 {
	if c == nil {
		return SpriteAuditV2{Pass: true}
	}
	hyg := c.AuditSprite()
	sel := AuditSelOut(c, opts)
	var reasons []string
	if hyg.InteriorHoleCount > 0 {
		reasons = append(reasons, fmt.Sprintf("found %d interior transparency hole(s)", hyg.InteriorHoleCount))
	}
	if hyg.StrayPixelCount > 0 {
		reasons = append(reasons, fmt.Sprintf("found %d stray pixel(s)", hyg.StrayPixelCount))
	}
	reasons = append(reasons, sel.Reasons...)
	return SpriteAuditV2{
		Hygiene: hyg,
		SelOut:  sel,
		Pass:    hyg.InteriorHoleCount == 0 && hyg.StrayPixelCount == 0 && sel.Pass,
		Reasons: reasons,
	}
}

// AutoSelOut adds a clean 1px 4-connected selective outline around all non-zero pixels without
// overwriting existing pixels. Empty pixels strictly beneath a non-zero pixel (bottom underside)
// receive inkIdx; lit top/left/right edges receive the hue-shifted selMap shade of the adjacent pixel.
// Diagonal-only empty corners are skipped so curves stay crisp 1px without L-corner doubles.
func AutoSelOut(c *Canvas, selMap [16]uint8, inkIdx uint8) {
	if c == nil || c.W <= 0 || c.H <= 0 {
		return
	}
	if inkIdx == 0 {
		inkIdx = 1
	}
	orig := make([]uint8, len(c.Pix))
	copy(orig, c.Pix)
	atOrig := func(x, y int) uint8 {
		if x < 0 || y < 0 || x >= c.W || y >= c.H {
			return 0
		}
		return orig[y*c.W+x]
	}

	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			if orig[y*c.W+x] != 0 {
				continue
			}
			up := atOrig(x, y-1)
			down := atOrig(x, y+1)
			left := atOrig(x-1, y)
			right := atOrig(x+1, y)
			if up == 0 && down == 0 && left == 0 && right == 0 {
				continue
			}

			// Bottom underside shadow: strictly below a filled body pixel with nothing below or beside it.
			if up != 0 && down == 0 && left == 0 && right == 0 {
				c.Set(x, y, inkIdx)
				continue
			}

			// Lit top/side edges: pick representative neighbor (prefer top-facing down, then sides, then up).
			var src uint8
			switch {
			case down != 0:
				src = down
			case left != 0:
				src = left
			case right != 0:
				src = right
			default:
				src = up
			}
			col := selMap[src&0x0F]
			if col == 0 {
				col = inkIdx
			}
			c.Set(x, y, col)
		}
	}
}

// SoftenBlackOutline converts an existing harsh exterior inkIdx outline into hue-shifted sel-out
// shades on lit top and side edges while preserving inkIdx on deep bottom undersides.
func SoftenBlackOutline(c *Canvas, selMap [16]uint8, inkIdx uint8) {
	if c == nil || c.W <= 0 || c.H <= 0 {
		return
	}
	if inkIdx == 0 {
		inkIdx = 1
	}
	orig := make([]uint8, len(c.Pix))
	copy(orig, c.Pix)
	atOrig := func(x, y int) uint8 {
		if x < 0 || y < 0 || x >= c.W || y >= c.H {
			return 0
		}
		return orig[y*c.W+x]
	}
	isBody := func(v uint8) bool {
		return v != 0 && v != inkIdx
	}

	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			if orig[y*c.W+x] != inkIdx {
				continue
			}
			up := atOrig(x, y-1)
			down := atOrig(x, y+1)
			left := atOrig(x-1, y)
			right := atOrig(x+1, y)

			// Only soften exterior outline pixels (4-connected to transparent/border).
			if up != 0 && down != 0 && left != 0 && right != 0 {
				continue
			}

			// Preserve deep bottom underside shadows directly underneath body pixels.
			if isBody(up) && down == 0 && !isBody(left) && !isBody(right) {
				continue
			}

			// Pick adjacent non-ink body pixel on lit top or side edge.
			var bodyCol uint8
			switch {
			case isBody(down):
				bodyCol = down
			case isBody(left):
				bodyCol = left
			case isBody(right):
				bodyCol = right
			case isBody(up):
				bodyCol = up
			default:
				// Outer corner pixel: inspect diagonal body neighbors.
				dl := atOrig(x-1, y+1)
				dr := atOrig(x+1, y+1)
				ul := atOrig(x-1, y-1)
				ur := atOrig(x+1, y-1)
				switch {
				case isBody(dl):
					bodyCol = dl
				case isBody(dr):
					bodyCol = dr
				case isBody(ul):
					bodyCol = ul
				case isBody(ur):
					bodyCol = ur
				}
			}

			if bodyCol == 0 {
				continue
			}
			soft := selMap[bodyCol&0x0F]
			if soft != 0 {
				c.Set(x, y, soft)
			}
		}
	}
}

// PruneExtBlackDoubles detects and resolves 2x2 exterior inkIdx clumps ("jaggy doubles").
// If replaceFn is non-nil, it is queried for the replacement color: non-zero replacements soften
// the innermost corner of the 2x2 block to preserve a solid 1px silhouette; zero replacements trim
// the outermost corner pixel. If replaceFn is nil, the innermost pixel is softened using an adjacent
// non-ink body pixel (or the outermost pixel is cleared to 0 if no body neighbor exists).
// Returns the number of pixels modified.
func PruneExtBlackDoubles(c *Canvas, inkIdx uint8, replaceFn func(x, y int) uint8) int {
	if c == nil || c.W < 2 || c.H < 2 {
		return 0
	}
	if inkIdx == 0 {
		inkIdx = 1
	}

	countBody4 := func(x, y int) (int, uint8) {
		dirs := [4][2]int{{0, -1}, {-1, 0}, {1, 0}, {0, 1}}
		cnt := 0
		var sample uint8
		for _, d := range dirs {
			v := c.Get(x+d[0], y+d[1])
			if v != 0 && v != inkIdx {
				cnt++
				if sample == 0 {
					sample = v
				}
			}
		}
		return cnt, sample
	}

	countZero4 := func(x, y int) int {
		dirs := [4][2]int{{0, -1}, {-1, 0}, {1, 0}, {0, 1}}
		cnt := 0
		for _, d := range dirs {
			if c.Get(x+d[0], y+d[1]) == 0 {
				cnt++
			}
		}
		return cnt
	}

	countZero8 := func(x, y int) int {
		cnt := 0
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if dx == 0 && dy == 0 {
					continue
				}
				if c.Get(x+dx, y+dy) == 0 {
					cnt++
				}
			}
		}
		return cnt
	}

	pruned := 0
	maxIter := c.W * c.H
	for iter := 0; iter < maxIter; iter++ {
		audit := AuditSelOut(c, SelOutOpts{InkIdx: inkIdx})
		if audit.ExtBlackDoubleCount == 0 {
			break
		}
		changed := false
		for _, dbl := range audit.ExtBlackDoubles {
			x, y := dbl[0], dbl[1]
			// Re-verify block is still a 2x2 inkIdx double (an earlier fix in this pass may have resolved it).
			if c.Get(x, y) != inkIdx || c.Get(x+1, y) != inkIdx ||
				c.Get(x, y+1) != inkIdx || c.Get(x+1, y+1) != inkIdx {
				continue
			}

			corners := [4][2]int{{x, y}, {x + 1, y}, {x, y + 1}, {x + 1, y + 1}}
			innerIdx := 0
			bestBody, bestInnerZero4, bestInnerZero8 := -1, 99, 99
			var innerSample uint8
			outerIdx := 0
			bestOuterZero4, bestOuterZero8, bestOuterBody := -1, -1, 99

			for i, pt := range corners {
				bCnt, sample := countBody4(pt[0], pt[1])
				z4 := countZero4(pt[0], pt[1])
				z8 := countZero8(pt[0], pt[1])
				if bCnt > bestBody ||
					(bCnt == bestBody && z4 < bestInnerZero4) ||
					(bCnt == bestBody && z4 == bestInnerZero4 && z8 < bestInnerZero8) {
					bestBody = bCnt
					bestInnerZero4 = z4
					bestInnerZero8 = z8
					innerIdx = i
					innerSample = sample
				}
				if z4 > bestOuterZero4 ||
					(z4 == bestOuterZero4 && z8 > bestOuterZero8) ||
					(z4 == bestOuterZero4 && z8 == bestOuterZero8 && bCnt < bestOuterBody) {
					bestOuterZero4 = z4
					bestOuterZero8 = z8
					bestOuterBody = bCnt
					outerIdx = i
				}
			}

			if replaceFn == nil {
				if innerSample != 0 {
					pt := corners[innerIdx]
					c.Set(pt[0], pt[1], innerSample)
				} else {
					pt := corners[outerIdx]
					c.Set(pt[0], pt[1], 0)
				}
				pruned++
				changed = true
				continue
			}

			// Query replaceFn: non-zero softens innermost corner; zero trims outermost corner.
			inPt := corners[innerIdx]
			col := replaceFn(inPt[0], inPt[1])
			if col != 0 && col != inkIdx {
				c.Set(inPt[0], inPt[1], col)
				pruned++
				changed = true
				continue
			}
			outPt := corners[outerIdx]
			if col == 0 {
				outCol := replaceFn(outPt[0], outPt[1])
				if outCol != inkIdx {
					c.Set(outPt[0], outPt[1], outCol)
					pruned++
					changed = true
					continue
				}
			}
			// Fallback: try remaining corners in case replaceFn only replaces specific coords.
			for _, pt := range corners {
				alt := replaceFn(pt[0], pt[1])
				if alt != inkIdx {
					c.Set(pt[0], pt[1], alt)
					pruned++
					changed = true
					break
				}
			}
		}
		if !changed {
			break
		}
	}
	return pruned
}
