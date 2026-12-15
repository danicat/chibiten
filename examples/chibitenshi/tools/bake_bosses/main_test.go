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
	"bytes"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

func TestQueenHoneybellBakeAndRoundTrip(t *testing.T) {
	t.Chdir(filepath.Join("..", "..", "..", ".."))

	frames := buildQueenHoneybellFrames()
	if len(frames) != 12 {
		t.Fatalf("got %d Queen Honeybell frames, want 12", len(frames))
	}

	var encoded []byte
	for i, c := range frames {
		if c.W != 48 || c.H != 48 {
			t.Fatalf("frame %d size = %dx%d, want 48x48", i, c.W, c.H)
		}
		v2 := bakeart.AuditSpriteV2(c, bossSelOutOpts)
		if !v2.Pass {
			t.Fatalf("frame %d failed AuditSpriteV2: %v", i, v2.Reasons)
		}
		fb := bakeart.EncodeMultiSprite(c, bakeart.PiecesBossTick48x48)
		if len(fb) != 1152 {
			t.Fatalf("frame %d encoded %d bytes, want 1152", i, len(fb))
		}
		dec := bakeart.DecodeMultiSprite(fb, c.W, c.H, bakeart.PiecesBossTick48x48)
		if !bytes.Equal(dec.Pix, c.Pix) {
			t.Fatalf("frame %d round-trip decode mismatch", i)
		}
		encoded = append(encoded, fb...)
	}
	if len(encoded) != 13824 {
		t.Fatalf("total Queen Honeybell bytes = %d, want 13824", len(encoded))
	}
	for _, f := range []int{10, 11} {
		if a := frames[f].AuditSprite(); a.MaxY != 47 {
			t.Fatalf("frame %d MaxY = %d, want 47", f, a.MaxY)
		}
	}
}

func TestHoneybellFXBakeAndAudit(t *testing.T) {
	canvases, labels, raw := buildHoneybellFX()
	if len(canvases) != 5 || len(labels) != 5 {
		t.Fatalf("got %d canvases / %d labels, want 5", len(canvases), len(labels))
	}
	if len(raw) != 512 {
		t.Fatalf("Honeybell FX bytes = %d, want 512", len(raw))
	}
	for i, c := range canvases {
		v2 := bakeart.AuditSpriteV2(c, bossSelOutOpts)
		if !v2.Pass {
			t.Fatalf("Honeybell FX #%d (%s) failed AuditSpriteV2: %v", i, labels[i], v2.Reasons)
		}
	}
}
