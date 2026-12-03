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

package compress

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/danicat/chibiten/internal/bake"
	"github.com/danicat/chibiten/internal/checker"
	"github.com/danicat/chibiten/internal/compiler"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, ".."))
}

func TestUFTCUnpackSyntheticTilesetAndPartialSlices(t *testing.T) {
	// Build a deterministic 48-tile 4bpp pattern sheet with repeated & unique 4x4 blocks.
	const totalTiles = 48
	rawTiles := make([]byte, totalTiles*UFTCTileBytes)
	for ti := 0; ti < totalTiles; ti++ {
		for b := 0; b < UFTCTileBytes; b++ {
			rawTiles[ti*UFTCTileBytes+b] = byte((ti*17 + b*3) ^ (ti >> 1))
		}
	}
	compressed, err := bake.CompressUFTC(rawTiles, true)
	if err != nil {
		t.Fatalf("bake.CompressUFTC: %v", err)
	}

	numTiles := UFTCTileCount(compressed)
	if numTiles != totalTiles {
		t.Fatalf("UFTCTileCount = %d, want %d", numTiles, totalTiles)
	}
	if gotStr := UFTCTileCountString(string(compressed)); gotStr != numTiles {
		t.Fatalf("UFTCTileCountString = %d, want %d", gotStr, numTiles)
	}

	wantFull, err := bake.DecompressUFTC(compressed, 0, int(numTiles))
	if err != nil {
		t.Fatalf("bake.DecompressUFTC: %v", err)
	}

	gotFull := make([]byte, int(numTiles)*UFTCTileBytes)
	UFTCUnpack(compressed, gotFull, 0, numTiles)
	if !bytes.Equal(gotFull, wantFull) {
		t.Fatalf("UFTCUnpack full mismatch (len=%d)", len(gotFull))
	}

	gotStrFull := make([]byte, int(numTiles)*UFTCTileBytes)
	UFTCUnpackString(string(compressed), gotStrFull, 0, numTiles)
	if !bytes.Equal(gotStrFull, wantFull) {
		t.Fatalf("UFTCUnpackString full mismatch")
	}

	// Partial slice unpack starting at non-zero startTile.
	const startTile = 7
	const subCount = 19
	wantSub, err := bake.DecompressUFTC(compressed, startTile, subCount)
	if err != nil {
		t.Fatalf("bake.DecompressUFTC slice: %v", err)
	}
	gotSub := make([]byte, subCount*UFTCTileBytes)
	UFTCUnpack(compressed, gotSub, startTile, subCount)
	if !bytes.Equal(gotSub, wantSub) {
		t.Fatalf("UFTCUnpack partial slice mismatch")
	}

	// Zero-tile unpack is a valid no-op.
	UFTCUnpack(compressed, nil, 0, 0)
	UFTCUnpackString(string(compressed), nil, 0, 0)

	// Zero heap allocations in UFTCUnpack.
	if allocs := testing.AllocsPerRun(50, func() {
		UFTCUnpack(compressed, gotSub, startTile, subCount)
	}); allocs != 0 {
		t.Fatalf("UFTCUnpack allocated %.1f times, want 0", allocs)
	}

	// Bounds failures must fail fast.
	for _, bad := range []func(){
		func() { UFTCUnpack([]byte{0x00}, gotSub, 0, 1) },
		func() { UFTCUnpack(compressed, gotSub[:subCount*UFTCTileBytes-1], startTile, subCount) },
		func() { UFTCUnpack(compressed, gotFull, numTiles, 1) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid UFTCUnpack args")
				}
			}()
			bad()
		}()
	}
}

func TestZX0UnpackSyntheticPayloads(t *testing.T) {
	// Build two deterministic structured tilemap payloads (small + large) to exercise literal & LZ runs.
	wantSmall := make([]byte, 4+32*20)
	wantSmall[0], wantSmall[1] = 0, 32
	wantSmall[2], wantSmall[3] = 0, 20
	for i := 4; i < len(wantSmall); i++ {
		wantSmall[i] = byte((i/7 + (i%5)*11) & 0xFF)
	}
	startComp, err := bake.CompressZX0(wantSmall)
	if err != nil {
		t.Fatalf("bake.CompressZX0(small): %v", err)
	}
	wantStartBake, err := bake.DecompressZX0(startComp)
	if err != nil {
		t.Fatalf("bake.DecompressZX0(small): %v", err)
	}
	if !bytes.Equal(wantStartBake, wantSmall) {
		t.Fatalf("bake ZX0 round-trip mismatch")
	}

	out := make([]byte, len(wantSmall)+64)
	n := ZX0Unpack(startComp, out)
	if n != len(wantSmall) {
		t.Fatalf("ZX0Unpack(small) len = %d, want %d", n, len(wantSmall))
	}
	if !bytes.Equal(out[:n], wantSmall) {
		t.Fatalf("ZX0Unpack(small) content mismatch")
	}

	outStr := make([]byte, len(wantSmall)+64)
	nStr := ZX0UnpackString(string(startComp), outStr)
	if nStr != n || !bytes.Equal(outStr[:nStr], wantSmall) {
		t.Fatalf("ZX0UnpackString(small) mismatch")
	}

	wantLarge := make([]byte, 4+64*48)
	wantLarge[0], wantLarge[1] = 0, 64
	wantLarge[2], wantLarge[3] = 0, 48
	for i := 4; i < len(wantLarge); i++ {
		wantLarge[i] = byte((i*3 ^ (i >> 4)) & 0x3F)
	}
	caveComp, err := bake.CompressZX0(wantLarge)
	if err != nil {
		t.Fatalf("bake.CompressZX0(large): %v", err)
	}
	wantCave := wantLarge
	caveOut := make([]byte, len(wantCave))
	nCave := ZX0Unpack(caveComp, caveOut)
	if nCave != len(wantCave) || !bytes.Equal(caveOut[:nCave], wantCave) {
		t.Fatalf("ZX0Unpack(large) mismatch: got %d, want %d", nCave, len(wantCave))
	}

	// Zero heap allocations in ZX0Unpack.
	if allocs := testing.AllocsPerRun(50, func() {
		_ = ZX0Unpack(caveComp, caveOut)
	}); allocs != 0 {
		t.Fatalf("ZX0Unpack allocated %.1f times, want 0", allocs)
	}

	// Bounds failures must fail fast.
	for _, bad := range []func(){
		func() { _ = ZX0Unpack(nil, caveOut) },
		func() { _ = ZX0Unpack(caveComp, caveOut[:len(wantCave)-1]) },
		func() { _ = ZX0Unpack(caveComp[:2], caveOut) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected panic on invalid ZX0Unpack args")
				}
			}()
			bad()
		}()
	}
}

func TestStrictHardwareGoCheckAndBuildComp(t *testing.T) {
	root := repoRoot(t)
	if _, err := checker.LoadAndCheck(checker.Config{Dir: root}, "./compress"); err != nil {
		t.Fatalf("chibiten check ./compress failed:\n%v", err)
	}

	modDir := t.TempDir()
	goMod := "module compcheck\n\ngo 1.26.0\n\nrequire github.com/danicat/chibiten v0.0.0\n\nreplace github.com/danicat/chibiten => " + root + "\n"
	if err := os.WriteFile(filepath.Join(modDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	mainSrc := `package main

import "github.com/danicat/chibiten/compress"

var outBuf [128]byte

func main() {
	var inBuf [32]byte
	compress.UFTCUnpack(inBuf[:], outBuf[:], 0, 0)
	_ = compress.ZX0UnpackString("\x00\x01", outBuf[:])
}
`
	if err := os.WriteFile(filepath.Join(modDir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.Build(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Dir:    modDir,
		Title:  "COMP CHECK",
	}, "."); err != nil {
		t.Fatalf("compiler.Build failed on compress:\n%v", err)
	}
}
