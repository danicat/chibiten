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

import "fmt"

var (
	canonicalStageWidths = [5]int{240, 260, 280, 280, 300}
	canonicalStageStars  = [5]int{20, 25, 25, 30, 30}
	canonicalStageFood   = [5]int{2, 3, 3, 3, 4}
	canonicalStageBalls  = [5]int{6, 8, 8, 8, 10}
)

var validSongConsts = map[string]bool{
	"songStage1": true,
	"songStage2": true,
	"songStage3": true,
	"songStage4": true,
	"songStage5": true,
}

var validBossSongConsts = map[string]bool{
	"":              true,
	"songNone":      true,
	"songBoss":      true,
	"songFinalBoss": true,
}

var validBossConsts = map[string]bool{
	"bossNone":        true,
	"bossKingGrumble": true,
	"bossHoneybell":   true,
	"bossTicktock":    true,
	"bossCountNemu":   true,
}

var validUpgradeConsts = map[string]bool{
	"":               true,
	"0":              true,
	"upgStarClaws":   true,
	"upgTwinHalo":    true,
	"upgPounceLunge": true,
	"upgSeraphWave":  true,
}

var validEnemyKinds = map[string]bool{
	"enemyGrumblepuff":  true,
	"enemyZippyBee":     true,
	"enemySnoozeTurret": true,
	"enemyShellSnorer":  true,
	"enemyPrismBat":     true,
	"enemyGearHopper":   true,
}

var validGizmoKinds = map[string]bool{
	"gizmoBounceCloud": true,
	"gizmoWindUpdraft": true,
	"gizmoBellSwitch":  true,
	"gizmoSlumberGate": true,
	"gizmoMovingPlat":  true,
	"gizmoCheckpoint":  true,
}

const (
	defaultUpdraftHeight = 96
	defaultPlatRangePx   = 64
)

func effectiveUpdraftRange(gz GizmoSpec) int {
	if gz.RangePx > 0 {
		return int(gz.RangePx)
	}
	return defaultUpdraftHeight
}

func effectivePlatRange(gz GizmoSpec) int {
	if gz.RangePx > 0 {
		return int(gz.RangePx)
	}
	return defaultPlatRangePx
}

func movingPlatTileBox(gz GizmoSpec, width int) (cMin, cMax, rMin, rMax int) {
	rPx := effectivePlatRange(gz)
	x := int(gz.X)
	y := int(gz.Y)
	if gz.Mode == 0 {
		cMin = x >> 3
		cMax = (x + rPx + 47) >> 3
		rMin = y >> 3
		rMax = rMin
	} else {
		cMin = x >> 3
		cMax = (x + 47) >> 3
		rMin = (y - rPx) >> 3
		rMax = y >> 3
	}
	if cMin < 0 {
		cMin = 0
	}
	if cMax >= width {
		cMax = width - 1
	}
	if rMin < 4 {
		rMin = 4
	}
	if rMax >= worldH {
		rMax = worldH - 1
	}
	return cMin, cMax, rMin, rMax
}

func iabs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func isWalkableAttr(a uint8) bool {
	return a == AttrSolid || a == AttrOneWay
}

func isSolidOrHazard(a uint8) bool {
	return a == AttrSolid || a == AttrHazard
}

func attrAt(built *BuiltStage, c, r int) uint8 {
	if c < 0 || c >= built.Width || r < 0 || r >= mapHeightTiles {
		return AttrAir
	}
	return built.Attrs[c][r]
}

// boxHitsSolidOrHazard checks every 8x8 tile cell intersecting [x0..x1] x [y0..y1] inclusive.
func boxHitsSolidOrHazard(built *BuiltStage, x0, y0, x1, y1 int) (bool, int, int, uint8) {
	if x0 > x1 || y0 > y1 {
		return false, 0, 0, AttrAir
	}
	c0 := x0 >> 3
	c1 := x1 >> 3
	r0 := y0 >> 3
	r1 := y1 >> 3
	for c := c0; c <= c1; c++ {
		for r := r0; r <= r1; r++ {
			a := attrAt(built, c, r)
			if isSolidOrHazard(a) {
				return true, c, r, a
			}
		}
	}
	return false, 0, 0, AttrAir
}

// hasWalkableInBox returns true if any 8x8 tile intersecting [x0..x1] x [y0..y1] is Solid or OneWay.
func hasWalkableInBox(built *BuiltStage, x0, y0, x1, y1 int) bool {
	c0 := x0 >> 3
	c1 := x1 >> 3
	r0 := y0 >> 3
	r1 := y1 >> 3
	for c := c0; c <= c1; c++ {
		for r := r0; r <= r1; r++ {
			if isWalkableAttr(attrAt(built, c, r)) {
				return true
			}
		}
	}
	return false
}

// isWalkableStandCell returns true if tile (c, r) is Solid or OneWay with at least 3 rows
// of non-solid, non-hazard clearance immediately above it (24 px Pure Cat headroom).
func isWalkableStandCell(built *BuiltStage, c, r int) bool {
	if c < 0 || c >= built.Width || r < 4 || r >= worldH {
		return false
	}
	if !isWalkableAttr(built.Attrs[c][r]) {
		return false
	}
	for dr := 1; dr <= 3; dr++ {
		if isSolidOrHazard(built.Attrs[c][r-dr]) {
			return false
		}
	}
	return true
}

func cellInCarveRects(carves []CarveRect, c, r int) bool {
	for _, cr := range carves {
		if c >= cr.C0 && c <= cr.C1 && r >= cr.R0 && r <= cr.R1 {
			return true
		}
	}
	return false
}

// ValidateStage enforces all architectural, geometry, placement, tunnel, gap, and reachability invariants.
// Returns an empty slice when all checks pass.
func ValidateStage(spec StageSpec, built *BuiltStage) []string {
	var errs []string
	addErr := func(format string, args ...any) {
		errs = append(errs, fmt.Sprintf("stage %d: "+format, append([]any{spec.Index + 1}, args...)...))
	}

	if spec.Index < 0 || spec.Index >= 5 {
		addErr("invalid Index %d (want 0..4)", spec.Index)
		return errs
	}
	if built == nil {
		addErr("built stage is nil")
		return errs
	}

	// 1. Canonical dimensions & ROM byte counts.
	wantW := canonicalStageWidths[spec.Index]
	if spec.WidthTiles != wantW {
		addErr("WidthTiles = %d, want %d", spec.WidthTiles, wantW)
	}
	if built.Width != spec.WidthTiles {
		addErr("built.Width = %d, want %d", built.Width, spec.WidthTiles)
	}
	if len(built.TilesROM) != spec.WidthTiles*96 {
		addErr("len(TilesROM) = %d, want %d", len(built.TilesROM), spec.WidthTiles*96)
	}
	if len(built.AttrROM) != spec.WidthTiles*24 {
		addErr("len(AttrROM) = %d, want %d", len(built.AttrROM), spec.WidthTiles*24)
	}

	// 2. Metadata & constant validity.
	if spec.Name == "" || len(spec.Name) > 24 {
		addErr("Name %q must be 1..24 ASCII chars", spec.Name)
	}
	if spec.ChimeName == "" || len(spec.ChimeName) > 24 {
		addErr("ChimeName %q must be 1..24 ASCII chars", spec.ChimeName)
	}
	if !validSongConsts[spec.SongConst] {
		addErr("invalid SongConst %q", spec.SongConst)
	}
	if !validBossSongConsts[spec.BossSongConst] {
		addErr("invalid BossSongConst %q", spec.BossSongConst)
	}
	if !validBossConsts[spec.BossConst] {
		addErr("invalid BossConst %q", spec.BossConst)
	}
	if !validUpgradeConsts[spec.ShrineUpgrade] {
		addErr("invalid ShrineUpgrade %q", spec.ShrineUpgrade)
	}
	if len(spec.ParallaxBands) < 5 || len(spec.ParallaxBands) > 7 {
		addErr("len(ParallaxBands) = %d, want 5..7", len(spec.ParallaxBands))
	} else {
		if spec.ParallaxBands[0].StartRow != 0 {
			addErr("ParallaxBands[0].StartRow = %d, want 0", spec.ParallaxBands[0].StartRow)
		}
		for i, band := range spec.ParallaxBands {
			if band.StartRow >= band.EndRow {
				addErr("ParallaxBands[%d] invalid row range [%d..%d)", i, band.StartRow, band.EndRow)
			}
			if i > 0 && band.StartRow != spec.ParallaxBands[i-1].EndRow {
				addErr("ParallaxBands[%d].StartRow = %d does not abut ParallaxBands[%d].EndRow = %d",
					i, band.StartRow, i-1, spec.ParallaxBands[i-1].EndRow)
			}
		}
		last := spec.ParallaxBands[len(spec.ParallaxBands)-1]
		if last.EndRow != 28 {
			addErr("ParallaxBands[%d].EndRow = %d, want 28", len(spec.ParallaxBands)-1, last.EndRow)
		}
	}

	// 3. Collectible counts & pool caps.
	wantStars := canonicalStageStars[spec.Index]
	wantFood := canonicalStageFood[spec.Index]
	wantBalls := canonicalStageBalls[spec.Index]
	if spec.ExpectedStars != 0 && spec.ExpectedStars != wantStars {
		addErr("ExpectedStars = %d, canonical quota is %d", spec.ExpectedStars, wantStars)
	}
	if spec.ExpectedFood != 0 && spec.ExpectedFood != wantFood {
		addErr("ExpectedFood = %d, canonical quota is %d", spec.ExpectedFood, wantFood)
	}
	if spec.ExpectedBalls != 0 && spec.ExpectedBalls != wantBalls {
		addErr("ExpectedBalls = %d, canonical quota is %d", spec.ExpectedBalls, wantBalls)
	}

	starCount := 0
	foodCount := 0
	for _, tr := range spec.Treats {
		if tr.IsFood {
			foodCount++
		} else {
			starCount++
		}
	}
	if starCount != wantStars {
		addErr("Star Treat count (IsFood=false) = %d, want %d", starCount, wantStars)
	}
	if foodCount != wantFood {
		addErr("Food Bowl count (IsFood=true) = %d, want %d", foodCount, wantFood)
	}
	if len(spec.Balls) != wantBalls {
		addErr("Paper Ball count = %d, want %d", len(spec.Balls), wantBalls)
	}
	if len(spec.Treats) > maxTreats {
		addErr("len(Treats) = %d exceeds cap %d", len(spec.Treats), maxTreats)
	}
	if len(spec.Balls) > maxBalls {
		addErr("len(Balls) = %d exceeds cap %d", len(spec.Balls), maxBalls)
	}
	if len(spec.Enemies) > maxEnemies {
		addErr("len(Enemies) = %d exceeds cap %d", len(spec.Enemies), maxEnemies)
	}
	if len(spec.Gizmos) > maxGizmos {
		addErr("len(Gizmos) = %d exceeds cap %d", len(spec.Gizmos), maxGizmos)
	}

	// 4. Arena lock, Boss Gate, & canonical row 42 boss/climax arena integrity.
	wantArenaStart := spec.WidthTiles - 40
	wantArenaLock := spec.WidthTiles - 37
	wantBossGate := spec.WidthTiles - 42
	if spec.ArenaStartCol != wantArenaStart {
		addErr("ArenaStartCol = %d, want %d (WidthTiles-40)", spec.ArenaStartCol, wantArenaStart)
	}
	if spec.ArenaLockCol != wantArenaLock {
		addErr("ArenaLockCol = %d, want %d (WidthTiles-37)", spec.ArenaLockCol, wantArenaLock)
	}
	if spec.BossGateCol != wantBossGate {
		addErr("BossGateCol = %d, want %d (WidthTiles-42)", spec.BossGateCol, wantBossGate)
	}
	if wantArenaStart >= 0 && spec.WidthTiles <= built.Width {
		for c := wantArenaStart; c < spec.WidthTiles; c++ {
			for r := 42; r <= 47; r++ {
				if built.Attrs[c][r] != AttrSolid {
					addErr("arena floor integrity failure at col %d row %d: attr=%d, want AttrSolid(1)", c, r, built.Attrs[c][r])
					break
				}
			}
		}
		for c := wantArenaStart; c <= wantArenaLock && c < built.Width; c++ {
			for r := 39; r <= 41; r++ {
				if isSolidOrHazard(built.Attrs[c][r]) {
					addErr("arena entry blocked at col %d row %d: attr=%d", c, r, built.Attrs[c][r])
				}
			}
		}
	}

	// 5. HUD guardrail (y >= 24) and world X/Y bounds.
	worldPx := spec.WidthTiles * 8
	worldHPx := worldH * 8
	checkHUDAndBounds := func(label string, x, y int16) {
		if y < 24 {
			addErr("%s at (%d,%d) violates HUD guardrail (y < 24)", label, x, y)
		}
		if int(y) >= worldHPx {
			addErr("%s at (%d,%d) outside vertical bounds [24,%d)", label, x, y, worldHPx)
		}
		if int(x) < 0 || int(x) >= worldPx {
			addErr("%s at (%d,%d) outside horizontal bounds [0,%d)", label, x, y, worldPx)
		}
	}

	checkHUDAndBounds("Spawn", spec.SpawnX, spec.SpawnY)
	if spec.CheckpointX != 0 || spec.CheckpointY != 0 {
		checkHUDAndBounds("Checkpoint", spec.CheckpointX, spec.CheckpointY)
	}
	if spec.ShoyuX >= 0 && spec.ShoyuY >= 0 {
		checkHUDAndBounds("Shoyu", spec.ShoyuX, spec.ShoyuY)
	}
	if spec.SophieX >= 0 && spec.SophieY >= 0 {
		checkHUDAndBounds("Sophie", spec.SophieX, spec.SophieY)
	}
	if spec.ShrineX >= 0 && spec.ShrineY >= 0 {
		checkHUDAndBounds("Shrine", spec.ShrineX, spec.ShrineY)
	}
	checkHUDAndBounds("Chime", spec.ChimeX, spec.ChimeY)
	if spec.DispenserX != 0 || spec.DispenserY != 0 {
		checkHUDAndBounds("Dispenser", spec.DispenserX, spec.DispenserY)
	}

	for i, tr := range spec.Treats {
		checkHUDAndBounds(fmt.Sprintf("Treat[%d]", i), tr.X, tr.Y)
	}
	for i, bl := range spec.Balls {
		checkHUDAndBounds(fmt.Sprintf("Ball[%d]", i), bl.X, bl.Y)
	}
	for i, en := range spec.Enemies {
		checkHUDAndBounds(fmt.Sprintf("Enemy[%d](%s)", i, en.Kind), en.X, en.Y)
	}
	for i, gz := range spec.Gizmos {
		checkHUDAndBounds(fmt.Sprintf("Gizmo[%d](%s)", i, gz.Kind), gz.X, gz.Y)
	}

	// 6. Zero overlaps (treat-ball, treat-treat, ball-ball).
	for i, tr := range spec.Treats {
		for j, bl := range spec.Balls {
			if iabs(int(tr.X)-int(bl.X)) < 16 && iabs(int(tr.Y)-int(bl.Y)) < 16 {
				addErr("Treat[%d](%d,%d) overlaps Ball[%d](%d,%d)", i, tr.X, tr.Y, j, bl.X, bl.Y)
			}
		}
		for j := i + 1; j < len(spec.Treats); j++ {
			tr2 := spec.Treats[j]
			if iabs(int(tr.X)-int(tr2.X)) < 12 && iabs(int(tr.Y)-int(tr2.Y)) < 12 {
				addErr("Treat[%d](%d,%d) overlaps Treat[%d](%d,%d)", i, tr.X, tr.Y, j, tr2.X, tr2.Y)
			}
		}
	}
	for i := 0; i < len(spec.Balls); i++ {
		for j := i + 1; j < len(spec.Balls); j++ {
			if iabs(int(spec.Balls[i].X)-int(spec.Balls[j].X)) < 12 && iabs(int(spec.Balls[i].Y)-int(spec.Balls[j].Y)) < 12 {
				addErr("Ball[%d](%d,%d) overlaps Ball[%d](%d,%d)", i, spec.Balls[i].X, spec.Balls[i].Y, j, spec.Balls[j].X, spec.Balls[j].Y)
			}
		}
	}

	// 7. Zero solid/hazard tile clipping & surface grounding.
	for i, tr := range spec.Treats {
		if hit, c, r, a := boxHitsSolidOrHazard(built, int(tr.X), int(tr.Y), int(tr.X)+15, int(tr.Y)+15); hit {
			addErr("Treat[%d](%d,%d) clips tile (%d,%d) attr=%d", i, tr.X, tr.Y, c, r, a)
		}
	}
	for i, bl := range spec.Balls {
		if hit, c, r, a := boxHitsSolidOrHazard(built, int(bl.X)+2, int(bl.Y)+2, int(bl.X)+13, int(bl.Y)+12); hit {
			addErr("Ball[%d](%d,%d) clips tile (%d,%d) attr=%d", i, bl.X, bl.Y, c, r, a)
		}
		if !hasWalkableInBox(built, int(bl.X)+2, int(bl.Y)+14, int(bl.X)+13, int(bl.Y)+18) {
			addErr("Ball[%d](%d,%d) has no walkable surface within 4 px below y+14", i, bl.X, bl.Y)
		}
	}

	// Player Spawn: [spawnX-7, spawnX+7] x [spawnY-23, spawnY+7] clear, walkable floor at spawnY+8.
	if hit, c, r, a := boxHitsSolidOrHazard(built, int(spec.SpawnX)-7, int(spec.SpawnY)-23, int(spec.SpawnX)+7, int(spec.SpawnY)+7); hit {
		addErr("Spawn(%d,%d) clips tile (%d,%d) attr=%d", spec.SpawnX, spec.SpawnY, c, r, a)
	}
	if !hasWalkableInBox(built, int(spec.SpawnX)-7, int(spec.SpawnY)+8, int(spec.SpawnX)+7, int(spec.SpawnY)+8) {
		addErr("Spawn(%d,%d) has no walkable floor at y=%d", spec.SpawnX, spec.SpawnY, int(spec.SpawnY)+8)
	}

	// Companions (optional per stage: Stage 0 = Shoyu, Stage 1 = none, Stage 2 = Sophie,
	// Stage 3 = none, Stage 4 = both Shoyu & Sophie).
	// When present: positive coords, before boss/climax arena, walkable floor at y,
	// clear headroom [y-24..y-1], separated from each other, and clear of Treats, Balls, and Enemy patrol zones.
	rectsOverlap := func(ax0, ay0, ax1, ay1, bx0, by0, bx1, by1 int) bool {
		return ax0 <= bx1 && ax1 >= bx0 && ay0 <= by1 && ay1 >= by0
	}
	checkCompanion := func(name string, x, y int16) {
		if x <= 0 || y <= 0 {
			addErr("%s(%d,%d) must have non-zero positive coordinates", name, x, y)
			return
		}
		if int(x) >= spec.ArenaStartCol*8 {
			addErr("%s(%d,%d) must be placed before boss/climax arena (x < %d)", name, x, y, spec.ArenaStartCol*8)
		}
		if !hasWalkableInBox(built, int(x)-7, int(y), int(x)+7, int(y)) {
			addErr("%s(%d,%d) has no walkable floor at y=%d", name, x, y, y)
		}
		if hit, c, r, a := boxHitsSolidOrHazard(built, int(x)-7, int(y)-24, int(x)+7, int(y)-1); hit {
			addErr("%s(%d,%d) clips tile (%d,%d) attr=%d", name, x, y, c, r, a)
		}
		nx0, ny0, nx1, ny1 := int(x)-8, int(y)-24, int(x)+7, int(y)-1
		for i, tr := range spec.Treats {
			if rectsOverlap(nx0, ny0, nx1, ny1, int(tr.X), int(tr.Y), int(tr.X)+15, int(tr.Y)+15) {
				addErr("%s(%d,%d) overlaps Treat[%d](%d,%d)", name, x, y, i, tr.X, tr.Y)
			}
		}
		for i, bl := range spec.Balls {
			if rectsOverlap(nx0, ny0, nx1, ny1, int(bl.X), int(bl.Y), int(bl.X)+15, int(bl.Y)+15) {
				addErr("%s(%d,%d) overlaps Ball[%d](%d,%d)", name, x, y, i, bl.X, bl.Y)
			}
		}
		for i, en := range spec.Enemies {
			switch en.Kind {
			case "enemyGrumblepuff", "enemySnoozeTurret", "enemyShellSnorer", "enemyGearHopper":
				if (int(en.Y)>>3) == (int(y)>>3) || iabs(int(en.Y)-int(y)) < 16 {
					half := iabs(int(en.PatrolHalf))
					spanMin := int(en.X) - half - 15
					spanMax := int(en.X) + half + 15
					if int(x) >= spanMin && int(x) <= spanMax {
						addErr("%s(%d,%d) within 16px of ground Enemy[%d](%s at %d,%d patrol=%d)",
							name, x, y, i, en.Kind, en.X, en.Y, en.PatrolHalf)
					}
				}
			case "enemyZippyBee", "enemyPrismBat":
				if rectsOverlap(nx0, ny0, nx1, ny1, int(en.X)-15, int(en.Y)-15, int(en.X)+15, int(en.Y)+15) {
					addErr("%s(%d,%d) overlaps flying Enemy[%d](%s at %d,%d)", name, x, y, i, en.Kind, en.X, en.Y)
				}
			}
		}
	}
	if (spec.ShoyuX < 0) != (spec.ShoyuY < 0) {
		addErr("Shoyu(%d,%d) must have both coords < 0 when absent or both >= 0 when present", spec.ShoyuX, spec.ShoyuY)
	}
	if (spec.SophieX < 0) != (spec.SophieY < 0) {
		addErr("Sophie(%d,%d) must have both coords < 0 when absent or both >= 0 when present", spec.SophieX, spec.SophieY)
	}
	wantShoyu := spec.Index == 0 || spec.Index == 4
	wantSophie := spec.Index == 2 || spec.Index == 4
	hasShoyu := spec.ShoyuX >= 0 && spec.ShoyuY >= 0
	hasSophie := spec.SophieX >= 0 && spec.SophieY >= 0
	if hasShoyu != wantShoyu {
		addErr("Shoyu presence = %t, want %t for stage %d", hasShoyu, wantShoyu, spec.Index+1)
	}
	if hasSophie != wantSophie {
		addErr("Sophie presence = %t, want %t for stage %d", hasSophie, wantSophie, spec.Index+1)
	}
	if hasShoyu {
		checkCompanion("Shoyu", spec.ShoyuX, spec.ShoyuY)
	}
	if hasSophie {
		checkCompanion("Sophie", spec.SophieX, spec.SophieY)
	}
	if hasShoyu && hasSophie && iabs(int(spec.ShoyuX)-int(spec.SophieX)) < 32 && iabs(int(spec.ShoyuY)-int(spec.SophieY)) < 32 {
		addErr("Shoyu(%d,%d) and Sophie(%d,%d) must be separated by at least 32px",
			spec.ShoyuX, spec.ShoyuY, spec.SophieX, spec.SophieY)
	}

	// Optional Star Shrine placement & upgrade validation.
	if (spec.ShrineX < 0) != (spec.ShrineY < 0) {
		addErr("Shrine(%d,%d) must have both coords < 0 when absent or both >= 0 when present", spec.ShrineX, spec.ShrineY)
	}
	if spec.ShrineX >= 0 && spec.ShrineY >= 0 {
		if int(spec.ShrineX) >= spec.ArenaStartCol*8 {
			addErr("Shrine(%d,%d) must be placed before boss/climax arena (x < %d)", spec.ShrineX, spec.ShrineY, spec.ArenaStartCol*8)
		}
		if !hasWalkableInBox(built, int(spec.ShrineX)-12, int(spec.ShrineY), int(spec.ShrineX)+11, int(spec.ShrineY)) {
			addErr("Shrine(%d,%d) has no walkable floor at y=%d", spec.ShrineX, spec.ShrineY, spec.ShrineY)
		}
		if hit, c, r, a := boxHitsSolidOrHazard(built, int(spec.ShrineX)-12, int(spec.ShrineY)-24, int(spec.ShrineX)+11, int(spec.ShrineY)-1); hit {
			addErr("Shrine(%d,%d) clips tile (%d,%d) attr=%d", spec.ShrineX, spec.ShrineY, c, r, a)
		}
		if spec.ShrineUpgrade == "" || spec.ShrineUpgrade == "0" || !validUpgradeConsts[spec.ShrineUpgrade] {
			addErr("Shrine(%d,%d) requires a non-empty valid ShrineUpgrade, got %q", spec.ShrineX, spec.ShrineY, spec.ShrineUpgrade)
		}
	} else if spec.ShrineUpgrade != "" && spec.ShrineUpgrade != "0" {
		addErr("ShrineUpgrade %q set without a Star Shrine (ShrineX=%d, ShrineY=%d)", spec.ShrineUpgrade, spec.ShrineX, spec.ShrineY)
	}

	// Enemies: kind validation, Stage 5 VRAM roster guardrail, and grounded vs flying placement.
	for i, en := range spec.Enemies {
		if !validEnemyKinds[en.Kind] {
			addErr("Enemy[%d] has unknown Kind %q", i, en.Kind)
			continue
		}
		if spec.Index == 4 && (en.Kind == "enemyGrumblepuff" || en.Kind == "enemyZippyBee") {
			addErr("Enemy[%d](%s) forbidden in Stage 5 (VRAM roster allows only enemySnoozeTurret, enemyShellSnorer, enemyPrismBat, enemyGearHopper)", i, en.Kind)
		}
		switch en.Kind {
		case "enemyGrumblepuff", "enemySnoozeTurret", "enemyShellSnorer", "enemyGearHopper":
			footRow := int(en.Y) >> 3
			half := int(en.PatrolHalf)
			if half < 0 {
				half = -half
			}
			x0 := int(en.X) - half
			x1 := int(en.X) + half
			if half == 0 {
				x0 = int(en.X) - 4
				x1 = int(en.X) + 4
			}
			c0 := x0 >> 3
			c1 := x1 >> 3
			for c := c0; c <= c1; c++ {
				if !isWalkableAttr(attrAt(built, c, footRow)) {
					addErr("Enemy[%d](%s at %d,%d patrol=%d) missing walkable floor at col %d row %d",
						i, en.Kind, en.X, en.Y, en.PatrolHalf, c, footRow)
					break
				}
				if isSolidOrHazard(attrAt(built, c, footRow-1)) || isSolidOrHazard(attrAt(built, c, footRow-2)) {
					addErr("Enemy[%d](%s at %d,%d patrol=%d) clips solid/hazard in body rows %d..%d at col %d",
						i, en.Kind, en.X, en.Y, en.PatrolHalf, footRow-2, footRow-1, c)
					break
				}
			}
		case "enemyZippyBee", "enemyPrismBat":
			if isSolidOrHazard(attrAt(built, int(en.X)>>3, int(en.Y)>>3)) {
				addErr("Enemy[%d](%s at %d,%d) spawns inside solid/hazard tile", i, en.Kind, en.X, en.Y)
			}
			if en.Kind == "enemyZippyBee" && en.PatrolHalf > 0 {
				row := int(en.Y) >> 3
				c0 := (int(en.X) - int(en.PatrolHalf)) >> 3
				c1 := (int(en.X) + int(en.PatrolHalf)) >> 3
				for c := c0; c <= c1; c++ {
					if isSolidOrHazard(attrAt(built, c, row)) {
						addErr("Enemy[%d](%s at %d,%d patrol=%d) clips solid/hazard at col %d row %d",
							i, en.Kind, en.X, en.Y, en.PatrolHalf, c, row)
						break
					}
				}
			}
		}
	}

	// Gizmos: kind validation, solid/hazard clipping, checkpoint sync, and updraft HUD bound.
	for i, gz := range spec.Gizmos {
		if !validGizmoKinds[gz.Kind] {
			addErr("Gizmo[%d] has unknown Kind %q", i, gz.Kind)
			continue
		}
		x := int(gz.X)
		y := int(gz.Y)
		switch gz.Kind {
		case "gizmoBounceCloud":
			if hit, c, r, a := boxHitsSolidOrHazard(built, x, y, x+31, y+15); hit {
				addErr("Gizmo[%d](gizmoBounceCloud at %d,%d) clips tile (%d,%d) attr=%d", i, x, y, c, r, a)
			}
		case "gizmoWindUpdraft":
			hPx := effectiveUpdraftRange(gz)
			topY := y - hPx
			if topY < 24 {
				addErr("Gizmo[%d](gizmoWindUpdraft at %d,%d range=%d) topY=%d violates HUD guardrail (< 24)", i, x, y, hPx, topY)
			}
		case "gizmoMovingPlat":
			rPx := effectivePlatRange(gz)
			if gz.Mode == 0 {
				if x+rPx+48 > worldPx {
					addErr("Gizmo[%d](gizmoMovingPlat mode=0 at %d,%d range=%d) sweeps past world right edge %d", i, x, y, rPx, worldPx)
				}
				if hit, c, r, a := boxHitsSolidOrHazard(built, x, y, x+rPx+47, y+15); hit {
					addErr("Gizmo[%d](gizmoMovingPlat mode=0 sweep [%d..%d]x[%d..%d]) clips tile (%d,%d) attr=%d",
						i, x, x+rPx+47, y, y+15, c, r, a)
				}
			} else {
				if y-rPx < 24 {
					addErr("Gizmo[%d](gizmoMovingPlat mode=1 at %d,%d range=%d) topY=%d violates HUD guardrail (< 24)", i, x, y, rPx, y-rPx)
				}
				if hit, c, r, a := boxHitsSolidOrHazard(built, x, y-rPx, x+47, y+15); hit {
					addErr("Gizmo[%d](gizmoMovingPlat mode=1 sweep [%d..%d]x[%d..%d]) clips tile (%d,%d) attr=%d",
						i, x, x+47, y-rPx, y+15, c, r, a)
				}
			}
		case "gizmoCheckpoint":
			if hit, c, r, a := boxHitsSolidOrHazard(built, x, y, x+31, y+31); hit {
				addErr("Gizmo[%d](gizmoCheckpoint at %d,%d) clips tile (%d,%d) attr=%d", i, x, y, c, r, a)
			}
			if gz.X+16 != spec.CheckpointX || gz.Y+24 != spec.CheckpointY {
				addErr("Gizmo[%d](gizmoCheckpoint at %d,%d) mismatch with stage Checkpoint(%d,%d): want (%d,%d)",
					i, gz.X, gz.Y, spec.CheckpointX, spec.CheckpointY, gz.X+16, gz.Y+24)
			}
		case "gizmoBellSwitch":
			if hit, c, r, a := boxHitsSolidOrHazard(built, x, y, x+15, y+15); hit {
				addErr("Gizmo[%d](gizmoBellSwitch at %d,%d) clips tile (%d,%d) attr=%d", i, x, y, c, r, a)
			}
		case "gizmoSlumberGate":
			if hit, c, r, a := boxHitsSolidOrHazard(built, x, y, x+15, y+47); hit {
				addErr("Gizmo[%d](gizmoSlumberGate at %d,%d) clips tile (%d,%d) attr=%d", i, x, y, c, r, a)
			}
		}
	}

	// 8. Strict 3-tile Cat-Tunnel clearance.
	for i, t := range spec.CatTunnels {
		for c := t.C0; c <= t.C1; c++ {
			for r := t.FloorRow - 3; r <= t.FloorRow-1; r++ {
				if attrAt(built, c, r) != AttrAir {
					addErr("CatTunnel[%d] col %d row %d must be AttrAir(0), got %d", i, c, r, attrAt(built, c, r))
				}
			}
			if attrAt(built, c, t.FloorRow-4) != AttrSolid {
				addErr("CatTunnel[%d] ceiling at col %d row %d must be AttrSolid(1), got %d", i, c, t.FloorRow-4, attrAt(built, c, t.FloorRow-4))
			}
			if !cellInCarveRects(spec.CarveRects, c, t.FloorRow) && attrAt(built, c, t.FloorRow) != AttrSolid {
				addErr("CatTunnel[%d] floor at col %d row %d must be AttrSolid(1), got %d", i, c, t.FloorRow, attrAt(built, c, t.FloorRow))
			}
		}
	}

	// 9. Frontal-priority Plane A depth prop presence check.
	hasFrontalPrio := false
	for c := 0; c < built.Width && !hasFrontalPrio; c++ {
		for r := 0; r < mapHeightTiles; r++ {
			if (built.Tiles[c][r] & 0x8000) != 0 {
				hasFrontalPrio = true
				break
			}
		}
	}
	if !hasFrontalPrio {
		addErr("stage has no frontal-priority Plane A tiles (vdpWordPrio bit 0x8000)")
	}

	// 10. Jump-Gap scan & BFS progression reachability check.
	validateJumpGaps(spec, built, addErr)
	validateReachability(spec, built, addErr)

	return errs
}

func validateJumpGaps(spec StageSpec, built *BuiltStage, addErr func(string, ...any)) {
	w := built.Width
	covered := make([]bool, w)
	topWalkRow := make([]int, w)
	botWalkRow := make([]int, w)
	for c := 0; c < w; c++ {
		topWalkRow[c] = -1
		botWalkRow[c] = -1
		for r := 4; r < worldH; r++ {
			if isWalkableStandCell(built, c, r) {
				covered[c] = true
				if topWalkRow[c] == -1 {
					topWalkRow[c] = r
				}
				botWalkRow[c] = r
			}
		}
	}

	// Mark horizontal columns assisted by MovingPlat, BounceCloud, or WindUpdraft.
	markCols := func(c0, c1 int) {
		if c0 < 0 {
			c0 = 0
		}
		if c1 >= w {
			c1 = w - 1
		}
		for c := c0; c <= c1; c++ {
			covered[c] = true
		}
	}
	for _, gz := range spec.Gizmos {
		switch gz.Kind {
		case "gizmoBounceCloud":
			markCols(int(gz.X)>>3, (int(gz.X)+31)>>3)
		case "gizmoWindUpdraft":
			markCols(int(gz.X)>>3, (int(gz.X)+23)>>3)
		case "gizmoMovingPlat":
			cMin, cMax, _, _ := movingPlatTileBox(gz, w)
			markCols(cMin, cMax)
		}
	}

	// Scan contiguous uncovered chasms.
	c := 0
	for c < w {
		if covered[c] {
			c++
			continue
		}
		start := c
		for c < w && !covered[c] {
			c++
		}
		end := c - 1
		gap := end - start + 1
		if gap <= 8 {
			continue
		}
		// Allow up to 10-tile Flutter spans when left rim drops >= 3 tiles to right rim.
		if gap <= 10 && start > 0 && end+1 < w && topWalkRow[start-1] >= 0 && botWalkRow[end+1] >= 0 {
			if botWalkRow[end+1]-topWalkRow[start-1] >= 3 {
				continue
			}
		}
		addErr("unassisted chasm across cols %d..%d (width %d tiles > 8)", start, end, gap)
	}
}

type bfsNode struct {
	c, r int
}

// hasHorizontalPassage checks that no solid wall completely seals off cols strictly between c1 and c2
// across vertical arc window [minRow..maxRow].
func hasHorizontalPassage(built *BuiltStage, c1, r1, c2, r2, jumpApexUp int) bool {
	lo, hi := c1, c2
	if lo > hi {
		lo, hi = hi, lo
	}
	minR := r1
	if r2 < minR {
		minR = r2
	}
	maxR := r1
	if r2 > maxR {
		maxR = r2
	}
	arcTop := minR - jumpApexUp
	if arcTop < 3 {
		arcTop = 3
	}
	for mc := lo + 1; mc < hi; mc++ {
		// Need at least one 3-tile vertical non-solid window in [arcTop .. maxR-1].
		passable := false
		run := 0
		for mr := arcTop; mr <= maxR-1; mr++ {
			if built.Attrs[mc][mr] != AttrSolid {
				run++
				if run >= 3 {
					passable = true
					break
				}
			} else {
				run = 0
			}
		}
		if !passable {
			return false
		}
	}
	return true
}

func validateReachability(spec StageSpec, built *BuiltStage, addErr func(string, ...any)) {
	w := built.Width
	walkable := make([][worldH]bool, w)
	for c := 0; c < w; c++ {
		for r := 4; r < worldH; r++ {
			walkable[c][r] = isWalkableStandCell(built, c, r)
		}
	}

	visited := make([][worldH]bool, w)
	queue := make([]bfsNode, 0, 512)
	push := func(c, r int) {
		if c >= 0 && c < w && r >= 4 && r < worldH && walkable[c][r] && !visited[c][r] {
			visited[c][r] = true
			queue = append(queue, bfsNode{c: c, r: r})
		}
	}

	// Seed BFS at spawn stand cell.
	spawnCol := int(spec.SpawnX) >> 3
	spawnFloorRow := (int(spec.SpawnY) + 8) >> 3
	seeded := false
	for dc := -1; dc <= 1; dc++ {
		for dr := -1; dr <= 1; dr++ {
			c, r := spawnCol+dc, spawnFloorRow+dr
			if c >= 0 && c < w && r >= 4 && r < worldH && walkable[c][r] {
				push(c, r)
				seeded = true
			}
		}
	}
	if !seeded {
		addErr("reachability BFS could not find a walkable stand tile at Spawn(%d,%d)", spec.SpawnX, spec.SpawnY)
		return
	}

	// Precompute gizmo activation flags so each gizmo expands once when reached.
	gizmoVisited := make([]bool, len(spec.Gizmos))
	expandGizmo := func(idx int) {
		gz := spec.Gizmos[idx]
		gr := int(gz.Y) >> 3
		switch gz.Kind {
		case "gizmoBounceCloud":
			// 32x16 Bounce Cloud at top-left (x, y); lifts +9 tiles and spans up to 9 tiles horizontally (10 downward).
			gc := (int(gz.X) + 16) >> 3
			for nc := gc - 10; nc <= gc+10; nc++ {
				if nc < 0 || nc >= w {
					continue
				}
				dx := iabs(nc - gc)
				for nr := 4; nr < worldH; nr++ {
					if !walkable[nc][nr] || visited[nc][nr] {
						continue
					}
					if dx <= 9 && gr-nr <= 9 {
						if hasHorizontalPassage(built, gc, gr, nc, nr, 10) {
							push(nc, nr)
						}
					} else if dx <= 10 && nr-gr >= 3 {
						if hasHorizontalPassage(built, gc, gr, nc, nr, 6) {
							push(nc, nr)
						}
					}
				}
			}
		case "gizmoWindUpdraft":
			// 24 px wide updraft column [x .. x+23], rising from y up to y - effectiveUpdraftRange(gz).
			gc := (int(gz.X) + 12) >> 3
			hPx := effectiveUpdraftRange(gz)
			topRow := (int(gz.Y) - hPx) >> 3
			if topRow < 4 {
				topRow = 4
			}
			for nc := gc - 10; nc <= gc+10; nc++ {
				if nc < 0 || nc >= w {
					continue
				}
				for nr := topRow - 2; nr < worldH; nr++ {
					if nr < 4 || !walkable[nc][nr] || visited[nc][nr] {
						continue
					}
					if hasHorizontalPassage(built, gc, topRow, nc, nr, 5) {
						push(nc, nr)
					}
				}
			}
		case "gizmoMovingPlat":
			// 48x16 platform sweeping [x .. x+rangePx+47] (Mode 0) or [y-rangePx .. y] (Mode 1).
			cMin, cMax, rMin, _ := movingPlatTileBox(gz, w)
			// From any point in the platform's travel box, player can jump/pounce/flutter off.
			for nc := cMin - 10; nc <= cMax+10; nc++ {
				if nc < 0 || nc >= w {
					continue
				}
				// Nearest platform column to nc.
				pc := nc
				if pc < cMin {
					pc = cMin
				} else if pc > cMax {
					pc = cMax
				}
				dx := iabs(nc - pc)
				for nr := 4; nr < worldH; nr++ {
					if !walkable[nc][nr] || visited[nc][nr] {
						continue
					}
					if dx <= 8 && rMin-nr <= 7 {
						if hasHorizontalPassage(built, pc, rMin, nc, nr, 7) {
							push(nc, nr)
						}
					} else if dx <= 10 && nr-rMin >= 3 {
						if hasHorizontalPassage(built, pc, rMin, nc, nr, 5) {
							push(nc, nr)
						}
					}
				}
			}
		}
	}

	targetCol := spec.ArenaLockCol
	if targetCol < 0 {
		targetCol = 0
	}
	reachedArena := false

	for head := 0; head < len(queue); head++ {
		cur := queue[head]
		if cur.c >= targetCol {
			reachedArena = true
			break
		}

		// Check if cur can reach any unvisited assistive gizmo.
		for i, gz := range spec.Gizmos {
			if gizmoVisited[i] {
				continue
			}
			gr := int(gz.Y) >> 3
			switch gz.Kind {
			case "gizmoBounceCloud":
				gc := (int(gz.X) + 16) >> 3
				if (iabs(cur.c-gc) <= 8 && cur.r-gr <= 7) || (iabs(cur.c-gc) <= 10 && gr-cur.r >= 3) {
					if hasHorizontalPassage(built, cur.c, cur.r, gc, gr, 7) {
						gizmoVisited[i] = true
						expandGizmo(i)
					}
				}
			case "gizmoWindUpdraft":
				gc := (int(gz.X) + 12) >> 3
				if iabs(cur.c-gc) <= 8 && cur.r <= gr+4 {
					if hasHorizontalPassage(built, cur.c, cur.r, gc, gr, 7) {
						gizmoVisited[i] = true
						expandGizmo(i)
					}
				}
			case "gizmoMovingPlat":
				cMin, cMax, rMin, rMax := movingPlatTileBox(gz, w)
				pc := cur.c
				if pc < cMin {
					pc = cMin
				} else if pc > cMax {
					pc = cMax
				}
				pr := cur.r
				if pr < rMin {
					pr = rMin
				} else if pr > rMax {
					pr = rMax
				}
				dx := iabs(cur.c - pc)
				if (dx <= 8 && cur.r-rMax <= 7) || (dx <= 10 && rMin-cur.r >= 3) {
					if hasHorizontalPassage(built, cur.c, cur.r, pc, pr, 7) {
						gizmoVisited[i] = true
						expandGizmo(i)
					}
				}
			}
		}

		// Expand walkable neighbor cells via walking, jumping (<=5), Pure Cat pounce (<=7), or Flutter drop (<=10 horiz when dropping >=3).
		for nc := cur.c - 10; nc <= cur.c+10; nc++ {
			if nc < 0 || nc >= w {
				continue
			}
			dx := iabs(nc - cur.c)
			for nr := 4; nr < worldH; nr++ {
				if !walkable[nc][nr] || visited[nc][nr] {
					continue
				}
				up := cur.r - nr
				down := nr - cur.r
				reachable := false
				if dx <= 1 && up <= 1 && down <= 1 {
					reachable = true
				} else if dx <= 8 && up <= 7 {
					reachable = hasHorizontalPassage(built, cur.c, cur.r, nc, nr, 7)
				} else if dx <= 10 && down >= 3 {
					reachable = hasHorizontalPassage(built, cur.c, cur.r, nc, nr, 5)
				}
				if reachable {
					push(nc, nr)
				}
			}
		}
	}

	if !reachedArena {
		maxCol := 0
		for _, n := range queue {
			if n.c > maxCol {
				maxCol = n.c
			}
		}
		addErr("progression softlock: ArenaLockCol %d unreachable from Spawn(%d,%d) (furthest reachable col = %d)",
			targetCol, spec.SpawnX, spec.SpawnY, maxCol)
	}
}
