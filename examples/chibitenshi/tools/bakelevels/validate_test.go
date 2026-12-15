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
	"fmt"
	"testing"
)

func TestValidateAllStages(t *testing.T) {
	if mapHeightTiles != 48 || worldH != 48 || visibleRows != 25 {
		t.Fatalf("unexpected height constants: mapHeightTiles=%d worldH=%d visibleRows=%d (want 48, 48, 25)",
			mapHeightTiles, worldH, visibleRows)
	}

	for idx := 0; idx < len(stageBuilders); idx++ {
		stageNum := idx + 1
		t.Run(fmt.Sprintf("Stage%d", stageNum), func(t *testing.T) {
			fn := stageBuilders[idx]
			if fn == nil {
				t.Fatalf("stage %d: builder not registered", stageNum)
			}

			spec := fn()
			built, err := Build(spec)
			if err != nil {
				t.Fatalf("stage %d: Build failed: %v", stageNum, err)
			}

			errs := ValidateStage(spec, built)
			if len(errs) > 0 {
				for _, e := range errs {
					t.Errorf("validation error: %s", e)
				}
			}

			wantTilesROM := spec.WidthTiles * 96
			if len(built.TilesROM) != wantTilesROM {
				t.Errorf("stage %d: len(TilesROM) = %d, want %d (WidthTiles*48*2)", stageNum, len(built.TilesROM), wantTilesROM)
			}
			wantAttrROM := spec.WidthTiles * 24
			if len(built.AttrROM) != wantAttrROM {
				t.Errorf("stage %d: len(AttrROM) = %d, want %d (WidthTiles*48/2)", stageNum, len(built.AttrROM), wantAttrROM)
			}

			if n := len(spec.ParallaxBands); n < 5 || n > 7 {
				t.Errorf("stage %d: len(ParallaxBands) = %d, want 5..7", stageNum, n)
			}

			hasPrioTile := false
			for c := 0; c < built.Width && !hasPrioTile; c++ {
				for r := 0; r < mapHeightTiles; r++ {
					if (built.Tiles[c][r] & 0x8000) != 0 {
						hasPrioTile = true
						break
					}
				}
			}
			if !hasPrioTile {
				t.Errorf("stage %d: expected at least one frontal-priority tile (bit 0x8000) in built.Tiles", stageNum)
			}

			hasPrioROM := false
			for off := 0; off+1 < len(built.TilesROM); off += 2 {
				if (built.TilesROM[off] & 0x80) != 0 {
					hasPrioROM = true
					break
				}
			}
			if !hasPrioROM {
				t.Errorf("stage %d: expected at least one frontal-priority tile (bit 0x8000) in built.TilesROM", stageNum)
			}
		})
	}
}
