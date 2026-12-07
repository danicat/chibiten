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
	"strings"
	"testing"
)

func TestAllStagesBuildValidateAndEmitCleanly(t *testing.T) {
	totalStars, totalFood, totalBalls := 0, 0, 0
	for i, fn := range stageBuilders {
		if fn == nil {
			t.Fatalf("stage %d builder not registered", i+1)
		}
		spec := fn()
		built, err := Build(spec)
		if err != nil {
			t.Fatalf("stage %d Build failed: %v", i+1, err)
		}
		if errs := ValidateStage(spec, built); len(errs) > 0 {
			t.Fatalf("stage %d ValidateStage failed:\n%s", i+1, strings.Join(errs, "\n"))
		}
		stars, food := countTreats(spec.Treats)
		totalStars += stars
		totalFood += food
		totalBalls += len(spec.Balls)

		// Climax bells (in arena) must not share non-zero IDs with mid-stage Slumber Gates.
		arenaStartX := int16(spec.ArenaStartCol * 8)
		for gi, gz := range spec.Gizmos {
			if gz.Kind == "gizmoBellSwitch" && gz.X >= arenaStartX && gz.ID != 0 {
				t.Errorf("stage %d climax BellSwitch[%d] at x=%d has non-zero ID=%d", i+1, gi, gz.X, gz.ID)
			}
			if gz.Kind == "gizmoSlumberGate" && gz.RangePx != 48 {
				t.Errorf("stage %d SlumberGate[%d] RangePx=%d, want 48", i+1, gi, gz.RangePx)
			}
		}

		src, err := emitStageGo(i+1, spec, built)
		if err != nil {
			t.Fatalf("stage %d emitStageGo failed: %v", i+1, err)
		}
		text := string(src)
		if !strings.Contains(text, "//chibiten:rodata\nvar stage") {
			t.Errorf("stage %d missing //chibiten:rodata on stageNMap", i+1)
		}
		if strings.Contains(text, "\ttilesROM:") || strings.Contains(text, "\tattrROM:") {
			t.Errorf("stage %d emitted unread tilesROM/attrROM fields on stageDesc", i+1)
		}
	}
	if totalStars != 130 || totalFood != 15 || totalBalls != 40 {
		t.Fatalf("totals mismatch: stars=%d food=%d balls=%d (want 130/15/40)", totalStars, totalFood, totalBalls)
	}
}

func TestBuildRejectsHorizontalOutOfBounds(t *testing.T) {
	cases := []struct {
		name string
		spec StageSpec
	}{
		{
			name: "negative ground C0",
			spec: StageSpec{Index: 0, WidthTiles: 40, GroundSpans: []GroundSpan{{C0: -1, C1: 5, TopRow: 22}}},
		},
		{
			name: "pillar past width",
			spec: StageSpec{Index: 0, WidthTiles: 40, PillarBoxes: []PillarBox{{C0: 35, C1: 40, R0: 10, R1: 20}}},
		},
		{
			name: "tunnel past width",
			spec: StageSpec{Index: 0, WidthTiles: 40, CatTunnels: []CatTunnel{{C0: 30, C1: 42, FloorRow: 22, CeilingThickness: 1}}},
		},
		{
			name: "ledge negative C0",
			spec: StageSpec{Index: 0, WidthTiles: 40, LedgeSpans: []LedgeSpan{{C0: -2, C1: 3, Row: 16}}},
		},
		{
			name: "hazard past width",
			spec: StageSpec{Index: 0, WidthTiles: 40, HazardStrips: []HazardStrip{{C0: 38, C1: 40, R0: 20, R1: 21}}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Build(tc.spec); err == nil {
				t.Fatalf("expected Build to reject %s, got nil error", tc.name)
			}
		})
	}
}
