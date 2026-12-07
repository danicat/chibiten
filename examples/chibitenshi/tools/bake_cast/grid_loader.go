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
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"

	"github.com/danicat/chibiten/examples/chibitenshi/tools/bakeart"
)

const (
	// tileMeadowBase is 1-based tile 321 (scr.LoadTilesBulk(1, artStaticTiles) loads starting at tile 1).
	// Its top grass row spans 16 tiles (321..336) = 512 bytes at offset (321-1)*32 = 10240.
	meadowTopRowTileBase = 321
	meadowTopRowTiles    = 16
	meadowTopRowOffset   = (meadowTopRowTileBase - 1) * 32
	meadowTopRowBytes    = meadowTopRowTiles * 32
)

// loadASCIIGridBank strictly parses a hand-crafted ASCII palette grid file (.txt)
// containing wantFrames sequential "# FRAME <n>" blocks of exact dimensions wantW x wantH.
// Pixels are loaded verbatim with zero algorithmic mutation.
func loadASCIIGridBank(path string, wantFrames, wantW, wantH int) ([]*bakeart.Canvas, error) {
	if wantFrames <= 0 || wantW <= 0 || wantH <= 0 {
		return nil, fmt.Errorf("%s: invalid target dimensions frames=%d w=%d h=%d", path, wantFrames, wantW, wantH)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read grid %s: %w", path, err)
	}

	lines := strings.Split(string(raw), "\n")
	frames := make([]*bakeart.Canvas, 0, wantFrames)
	var cur *bakeart.Canvas
	curIdx := -1
	curRow := 0

	finishFrame := func(lineNo int) error {
		if cur == nil {
			return nil
		}
		if curRow != wantH {
			return fmt.Errorf("%s:%d: frame %d has %d row(s), want %d", path, lineNo, curIdx, curRow, wantH)
		}
		frames = append(frames, cur)
		cur = nil
		curRow = 0
		return nil
	}

	for i, rawLine := range lines {
		lineNo := i + 1
		line := strings.TrimRight(rawLine, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			rest := strings.TrimSpace(trimmed[1:])
			fields := strings.Fields(rest)
			if len(fields) >= 1 && strings.EqualFold(fields[0], "FRAME") {
				if len(fields) != 2 {
					return nil, fmt.Errorf("%s:%d: malformed frame header %q (expected \"# FRAME <index>\")", path, lineNo, trimmed)
				}
				idx, err := strconv.Atoi(fields[1])
				if err != nil {
					return nil, fmt.Errorf("%s:%d: invalid frame index %q: %w", path, lineNo, fields[1], err)
				}
				if err := finishFrame(lineNo); err != nil {
					return nil, err
				}
				wantIdx := len(frames)
				if idx != wantIdx {
					return nil, fmt.Errorf("%s:%d: expected \"# FRAME %d\", got \"# FRAME %d\"", path, lineNo, wantIdx, idx)
				}
				cur = bakeart.NewCanvas(wantW, wantH)
				curIdx = idx
				curRow = 0
			}
			continue
		}

		if cur == nil {
			return nil, fmt.Errorf("%s:%d: pixel row appeared before \"# FRAME 0\"", path, lineNo)
		}
		if curRow >= wantH {
			return nil, fmt.Errorf("%s:%d: frame %d exceeds expected height %d (extra row %d)", path, lineNo, curIdx, wantH, curRow+1)
		}
		if len(line) != wantW {
			return nil, fmt.Errorf("%s:%d: frame %d row %d has width %d, want %d", path, lineNo, curIdx, curRow, len(line), wantW)
		}

		for x := 0; x < wantW; x++ {
			v, ok := decodePaletteChar(line[x])
			if !ok {
				return nil, fmt.Errorf("%s:%d:%d: frame %d row %d invalid palette char %q (allowed: '.', '0'-'9', 'A'-'F', 'a'-'f')",
					path, lineNo, x+1, curIdx, curRow, line[x])
			}
			cur.Set(x, curRow, v)
		}
		curRow++
	}

	if err := finishFrame(len(lines)); err != nil {
		return nil, err
	}
	if len(frames) != wantFrames {
		return nil, fmt.Errorf("%s: parsed %d frame(s), want %d", path, len(frames), wantFrames)
	}
	return frames, nil
}

func decodePaletteChar(ch byte) (uint8, bool) {
	switch {
	case ch == '.' || ch == '0':
		return 0, true
	case ch >= '1' && ch <= '9':
		return ch - '0', true
	case ch >= 'A' && ch <= 'F':
		return ch - 'A' + 10, true
	case ch >= 'a' && ch <= 'f':
		return ch - 'a' + 10, true
	default:
		return 0, false
	}
}

// patchMeadowGrassTopRow loads the 128x8 Stage 1 organic grass top-row grid, encodes its
// 16 tiles (tiles 321..336 = 512 bytes) to Mega Drive 4bpp format, and replaces bytes
// [10240 : 10752] inside "const artStaticTiles" within staticWorldBlock while preserving
// every other byte of artStaticTiles and every other symbol verbatim.
func patchMeadowGrassTopRow(staticWorldBlock, grassGridPath string) (string, error) {
	frames, err := loadASCIIGridBank(grassGridPath, 1, meadowTopRowTiles*8, 8)
	if err != nil {
		return "", fmt.Errorf("load Stage 1 grass top row: %w", err)
	}
	grass := frames[0]

	grassBytes := make([]byte, 0, meadowTopRowBytes)
	for tx := 0; tx < meadowTopRowTiles; tx++ {
		tile := bakeart.EncodeTile4bpp(grass, tx, 0)
		grassBytes = append(grassBytes, tile[:]...)
	}
	if len(grassBytes) != meadowTopRowBytes {
		return "", fmt.Errorf("encoded %d grass tile bytes, want %d", len(grassBytes), meadowTopRowBytes)
	}

	const prefix = "package p\n"
	wrapped := prefix + staticWorldBlock
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "staticWorld", wrapped, 0)
	if err != nil {
		return "", fmt.Errorf("parse static world block: %w", err)
	}

	var targetDecl *ast.GenDecl
	var targetExpr ast.Expr
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for idx, name := range vs.Names {
				if name.Name == "artStaticTiles" {
					if len(vs.Names) != 1 || idx >= len(vs.Values) {
						return "", fmt.Errorf("const artStaticTiles must be a standalone single-value declaration")
					}
					targetDecl = gd
					targetExpr = vs.Values[idx]
					break
				}
			}
			if targetDecl != nil {
				break
			}
		}
		if targetDecl != nil {
			break
		}
	}
	if targetDecl == nil || targetExpr == nil {
		return "", fmt.Errorf("could not locate const artStaticTiles in static world block")
	}

	origBytes, err := evalStringConstExpr(targetExpr)
	if err != nil {
		return "", fmt.Errorf("decode const artStaticTiles: %w", err)
	}
	if len(origBytes) < meadowTopRowOffset+meadowTopRowBytes {
		return "", fmt.Errorf("artStaticTiles too short (%d bytes), need at least %d bytes for tiles 321..336",
			len(origBytes), meadowTopRowOffset+meadowTopRowBytes)
	}

	updated := make([]byte, len(origBytes))
	copy(updated, origBytes)
	copy(updated[meadowTopRowOffset:meadowTopRowOffset+meadowTopRowBytes], grassBytes)
	if len(updated) != len(origBytes) {
		return "", fmt.Errorf("artStaticTiles length changed from %d to %d", len(origBytes), len(updated))
	}

	startOff := fset.Position(targetDecl.Pos()).Offset - len(prefix)
	endOff := fset.Position(targetDecl.End()).Offset - len(prefix)
	if startOff < 0 || endOff > len(staticWorldBlock) || startOff >= endOff {
		return "", fmt.Errorf("invalid AST byte span [%d:%d] for artStaticTiles (block len %d)",
			startOff, endOff, len(staticWorldBlock))
	}

	formattedConst := strings.TrimRight(bakeart.FormatGoStringConst("artStaticTiles", updated), "\n")
	patched := staticWorldBlock[:startOff] + formattedConst + staticWorldBlock[endOff:]
	return patched, nil
}

// evalStringConstExpr evaluates a Go string constant expression composed of string
// literals joined by '+' and returns its exact raw byte sequence.
func evalStringConstExpr(expr ast.Expr) ([]byte, error) {
	var out []byte
	var walk func(ast.Expr) error
	walk = func(e ast.Expr) error {
		switch n := e.(type) {
		case *ast.BasicLit:
			if n.Kind != token.STRING {
				return fmt.Errorf("unexpected literal kind %s in string constant", n.Kind)
			}
			s, err := strconv.Unquote(n.Value)
			if err != nil {
				return fmt.Errorf("unquote string literal: %w", err)
			}
			out = append(out, s...)
			return nil
		case *ast.BinaryExpr:
			if n.Op != token.ADD {
				return fmt.Errorf("unexpected binary operator %s in string constant", n.Op)
			}
			if err := walk(n.X); err != nil {
				return err
			}
			return walk(n.Y)
		case *ast.ParenExpr:
			return walk(n.X)
		default:
			return fmt.Errorf("unsupported expression type %T in string constant", e)
		}
	}
	if err := walk(expr); err != nil {
		return nil, err
	}
	return out, nil
}
