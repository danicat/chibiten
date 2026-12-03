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

//go:build !chibiten_md

package ui

import (
	"testing"

	"github.com/danicat/chibiten"
)

func TestTileStripDrawBarAndUpload(t *testing.T) {
	var strip TileStrip
	strip.Init(4, 1) // 32x8 px (4 tiles)
	strip.DrawBar(0, 0, 32, 8, 16, 32, 5, 1)
	// First 16 pixels (tiles 0..1) should be color 5 (0x55), last 16 pixels (tiles 2..3) color 1 (0x11).
	if strip.Data[0] != 0x55 || strip.Data[63] != 0x55 {
		t.Fatalf("left half pixels = (0x%02X, 0x%02X), want (0x55, 0x55)", strip.Data[0], strip.Data[63])
	}
	if strip.Data[64] != 0x11 || strip.Data[127] != 0x11 {
		t.Fatalf("right half pixels = (0x%02X, 0x%02X), want (0x11, 0x11)", strip.Data[64], strip.Data[127])
	}
	var scr chibiten.Screen
	strip.Upload(&scr, 10)
	if scr.PendingDMABytes() != 128 {
		t.Fatalf("PendingDMABytes = %d, want 128", scr.PendingDMABytes())
	}
}
