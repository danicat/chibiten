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

func TestPortraitsAuditAndRoundTrip(t *testing.T) {
	portraits, _, err := buildAllPortraits()
	if err != nil {
		t.Fatalf("buildAllPortraits failed: %v", err)
	}
	if len(portraits) != 7 {
		t.Fatalf("expected 7 portraits, got %d", len(portraits))
	}

	wantSlugs := []string{
		"paprika",
		"shoyu",
		"sophie",
		"grumblepuff",
		"ticktock",
		"nemu",
		"honeybell",
	}

	totalBytes := 0
	for i, p := range portraits {
		if p.slug != wantSlugs[i] {
			t.Errorf("portrait[%d] slug = %q, want %q", i, p.slug, wantSlugs[i])
		}

		for fi, c := range p.frames {
			if c == nil {
				t.Fatalf("%s F%d is nil", p.name, fi)
			}
			if c.W != portraitW || c.H != portraitH {
				t.Fatalf("%s F%d dimensions = %dx%d, want %dx%d", p.name, fi, c.W, c.H, portraitW, portraitH)
			}

			a := auditOpaquePortrait(c)
			if a.transparentCount != 0 {
				t.Errorf("%s F%d has %d transparent index-0 pixels; expected full-bleed opaque backdrop", p.name, fi, a.transparentCount)
			}
			if a.uniqueColors < 6 {
				t.Errorf("%s F%d has only %d unique colors; expected >= 6", p.name, fi, a.uniqueColors)
			}

			enc := bakeart.EncodeMultiSprite(c, piecesPortrait48x64)
			if len(enc) != portraitFrameLen {
				t.Fatalf("%s F%d encoded length = %d, want %d", p.name, fi, len(enc), portraitFrameLen)
			}

			dec := bakeart.DecodeMultiSprite(enc, portraitW, portraitH, piecesPortrait48x64)
			if len(dec.Pix) != len(c.Pix) {
				t.Fatalf("%s F%d decoded pixel len = %d, want %d", p.name, fi, len(dec.Pix), len(c.Pix))
			}
			for px := range c.Pix {
				if dec.Pix[px] != c.Pix[px] {
					t.Fatalf("%s F%d round-trip mismatch at (%d,%d): got %d, want %d",
						p.name, fi, px%portraitW, px/portraitW, dec.Pix[px], c.Pix[px])
				}
			}
			totalBytes += len(enc)
		}

		// Verify Frame 0 (neutral) and Frame 1 (talking) are visibly distinct.
		diff := 0
		for px := range p.frames[0].Pix {
			if p.frames[0].Pix[px] != p.frames[1].Pix[px] {
				diff++
			}
		}
		if diff == 0 {
			t.Errorf("%s F0 and F1 are identical; expected distinct talking mouth frame", p.name)
		}
	}

	if totalBytes != portraitTotalLen {
		t.Errorf("total portrait ROM bytes = %d, want %d", totalBytes, portraitTotalLen)
	}
}
