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
	"testing"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

func TestEnemiesAuditAndRoundTrip(t *testing.T) {
	enemies := []enemyDef{
		{name: "GRUMBLEPUFF", code: "GRUMBLE", w: 24, h: 24, frames: buildGrumblepuff()},
		{name: "ZIPPY BEE", code: "BEE", w: 24, h: 24, frames: buildZippyBee()},
		{name: "SNOOZE-TURRET", code: "TURRET", w: 24, h: 24, frames: buildSnoozeTurret()},
		{name: "SHELL-SNORER", code: "SHELL", w: 32, h: 24, frames: buildShellSnorer()},
		{name: "PRISM-BAT", code: "BAT", w: 24, h: 24, frames: buildPrismBat()},
		{name: "GEAR-HOPPER", code: "GEAR", w: 24, h: 32, frames: buildGearHopper()},
	}

	selOpts := bakeart.SelOutOpts{MaxBlackExtPct: 35}
	totalFrames := 0
	totalBytes := 0

	for _, e := range enemies {
		for fi, c := range e.frames {
			totalFrames++
			if c.W != e.w || c.H != e.h {
				t.Fatalf("%s F%d: size %dx%d != expected %dx%d", e.name, fi, c.W, c.H, e.w, e.h)
			}

			v2 := bakeart.AuditSpriteV2(c, selOpts)
			if !v2.Pass {
				t.Errorf("%s F%d failed AuditSpriteV2 (MaxBlackExtPct=35): %v", e.name, fi, v2.Reasons)
			}

			switch e.code {
			case "GRUMBLE", "BEE", "TURRET", "BAT":
				if v2.Hygiene.MaxY != 20 {
					t.Errorf("%s F%d: flyer baseline MaxY=%d, want 20", e.name, fi, v2.Hygiene.MaxY)
				}
			case "SHELL":
				if v2.Hygiene.MaxY != 23 {
					t.Errorf("%s F%d: shell baseline MaxY=%d, want 23", e.name, fi, v2.Hygiene.MaxY)
				}
			case "GEAR":
				wantY := 31
				if fi == 2 {
					wantY = 23
				}
				if v2.Hygiene.MaxY != wantY {
					t.Errorf("%s F%d: gear baseline MaxY=%d, want %d", e.name, fi, v2.Hygiene.MaxY, wantY)
				}
			}

			enc := bakeart.EncodeSpriteColMajor(c)
			totalBytes += len(enc)
			dec := bakeart.DecodeSpriteColMajor(enc, c.W/8, c.H/8)
			for y := 0; y < c.H; y++ {
				for x := 0; x < c.W; x++ {
					if got, want := dec.Get(x, y), c.Get(x, y); got != want {
						t.Fatalf("%s F%d round-trip mismatch at (%d,%d): got %d, want %d", e.name, fi, x, y, got, want)
					}
				}
			}
		}
	}

	if totalFrames != 22 {
		t.Errorf("totalFrames = %d, want 22", totalFrames)
	}
	if totalBytes != 222*32 {
		t.Errorf("totalBytes = %d (%d tiles), want %d (222 tiles)", totalBytes, totalBytes/32, 222*32)
	}
}
