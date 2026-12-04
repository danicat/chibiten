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

package chibiten

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// tier1Packages lists every public Tier-1 portable API package relative to the module root.
// Subpackages that implement Tier-2 hardware drivers (such as audio/csb) are intentionally excluded.
var tier1Packages = []string{
	".",
	"actor",
	"audio",
	"compress",
	"disc",
	"fixed",
	"input",
	"physics",
	"scene",
	"sprite",
	"sram",
	"target",
	"tilemap",
	"ui",
}

var forbiddenTier1ExportNames = map[string]string{
	// Raw color / VDP / HV leaks
	"PackBGR333":   "hardware-specific color packing name",
	"BGR333":       "hardware-specific color encoding name",
	"BGR555":       "hardware-specific color encoding name",
	"HVCounter":    "raw VDP HV counter register export",
	"VDPStatus":    "raw VDP status register export",
	"VDPData":      "raw VDP MMIO data port register name",
	"VDPControl":   "raw VDP MMIO control port register name",
	"VDPHVCounter": "raw VDP MMIO HV counter register name",

	// Raw Mega Drive MMIO / bus / audio register names
	"YM2612Addr0":    "raw YM2612 MMIO register name",
	"YM2612Data0":    "raw YM2612 MMIO register name",
	"YM2612Addr1":    "raw YM2612 MMIO register name",
	"YM2612Data1":    "raw YM2612 MMIO register name",
	"PSGPort":        "raw PSG MMIO register name",
	"Z80BusReq":      "raw Z80 bus request register name",
	"Z80Reset":       "raw Z80 reset register name",
	"Z80RAMBase":     "raw Z80 RAM base address name",
	"TMSSReg":        "raw Mega Drive TMSS register name",
	"IOVersion":      "raw Mega Drive I/O version register name",
	"Pad1Data":       "raw joypad MMIO register name",
	"Pad1Ctrl":       "raw joypad MMIO register name",
	"Pad2Data":       "raw joypad MMIO register name",
	"Pad2Ctrl":       "raw joypad MMIO register name",
	"SRAMReg":        "raw SRAM bank control register name",
	"WriteYM2612Reg": "raw YM2612 register write leak",
	"WritePSGRaw":    "raw PSG register write leak",
	"SetYM2612DAC":   "raw YM2612 DAC write leak",
	"WriteYM2612DAC": "raw YM2612 DAC write leak",
	"RawYM2612Write": "raw YM2612 register write leak",
	"LoadZ80Driver":  "raw Z80 driver loader leak (belongs in chibiten/hw/z80)",
	"Z80LoadDriver":  "raw Z80 driver loader leak (belongs in chibiten/hw/z80)",
	"Z80WriteRAM":    "raw Z80 RAM write leak (belongs in chibiten/hw/z80)",
	"Z80ReadRAM":     "raw Z80 RAM read leak (belongs in chibiten/hw/z80)",
	"Z80Send":        "raw Z80 IPC leak (belongs in chibiten/hw/z80)",
	"XGMInit":        "hardware-specific XGM driver export",
	"XGMMusicPlay":   "hardware-specific XGM driver export",
	"XGMMusicPause":  "hardware-specific XGM driver export",
	"XGMMusicResume": "hardware-specific XGM driver export",
	"XGMPCMSet":      "hardware-specific XGM driver export",
	"XGMPCMPlay":     "hardware-specific XGM driver export",
	"XGMManager":     "hardware-specific XGM driver export",

	// Raw Sega CD ASIC register/address leaks
	"ASICParams":      "raw Sega CD ASIC struct leak",
	"ASIC":            "raw Sega CD ASIC hardware leak",
	"RenderStampMap":  "raw Sega CD ASIC method leak",
	"StampMapAddr":    "raw Sega CD ASIC byte address leak",
	"ImageBufferAddr": "raw Sega CD ASIC byte address leak",
	"TraceTableAddr":  "raw Sega CD ASIC byte address leak",
}

func checkExportedTier1Name(fset *token.FileSet, pos token.Pos, kind, name string, violations *[]string) {
	if name == "" || !ast.IsExported(name) {
		return
	}
	if strings.HasPrefix(name, "VDP") {
		*violations = append(*violations, fmt.Sprintf("%s: forbidden Tier-1 exported %s %q (VDP* prefix belongs to internal/hal/md or chibiten/hw)", fset.Position(pos), kind, name))
		return
	}
	if reason, bad := forbiddenTier1ExportNames[name]; bad {
		*violations = append(*violations, fmt.Sprintf("%s: forbidden Tier-1 exported %s %q (%s)", fset.Position(pos), kind, name, reason))
	}
	for _, prefix := range []string{"Valis", "MD00", "COMM", "WordRAM", "SuperVDP", "PWM", "MARS"} {
		if strings.HasPrefix(name, prefix) {
			*violations = append(*violations, fmt.Sprintf("%s: forbidden Tier-1 exported %s %q (forbidden prefix %q)", fset.Position(pos), kind, name, prefix))
		}
	}
}

func checkExportedTypeExpr(fset *token.FileSet, expr ast.Expr, halAliases map[string]bool, context string, violations *[]string) {
	if expr == nil {
		return
	}
	ast.Inspect(expr, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		ident, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		if halAliases[ident.Name] {
			*violations = append(*violations, fmt.Sprintf("%s: internal HAL package %s.%s leaked into exported %s signature", fset.Position(sel.Pos()), ident.Name, sel.Sel.Name, context))
		}
		return true
	})
}

func checkExportedFieldList(fset *token.FileSet, list *ast.FieldList, halAliases map[string]bool, context string, checkParamNames bool, violations *[]string) {
	if list == nil {
		return
	}
	for _, field := range list.List {
		checkExportedTypeExpr(fset, field.Type, halAliases, context, violations)
		if !checkParamNames {
			continue
		}
		for _, id := range field.Names {
			lower := strings.ToLower(id.Name)
			if lower == "bgr333" || lower == "bgr555" {
				*violations = append(*violations, fmt.Sprintf("%s: raw hardware color parameter name %q in exported %s", fset.Position(id.Pos()), id.Name, context))
			}
		}
	}
}

func checkTier1FileAST(filename string, src any) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return nil, err
	}

	var violations []string
	halAliases := map[string]bool{"md": true, "mcd": true, "reg": true}

	// 1. Check imports: no Tier-1 package may import chibiten/hw/* or legacy chibiten/z80.
	//    Record local package aliases for internal/hal/* so aliased leaks are caught.
	for _, imp := range file.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return nil, fmt.Errorf("%s: unquote import %s: %w", filename, imp.Path.Value, err)
		}
		if strings.HasPrefix(importPath, "github.com/danicat/chibiten/internal/hal/") {
			if imp.Name != nil && imp.Name.Name != "_" && imp.Name.Name != "." {
				halAliases[imp.Name.Name] = true
			} else if idx := strings.LastIndexByte(importPath, '/'); idx >= 0 {
				halAliases[importPath[idx+1:]] = true
			}
		}
		if importPath == "github.com/danicat/chibiten/hw" || strings.HasPrefix(importPath, "github.com/danicat/chibiten/hw/") {
			violations = append(violations, fmt.Sprintf("%s: Tier-1 package imports Tier-2 hardware package %q", fset.Position(imp.Pos()), importPath))
		}
		if importPath == "github.com/danicat/chibiten/z80" || strings.HasPrefix(importPath, "github.com/danicat/chibiten/z80/") {
			violations = append(violations, fmt.Sprintf("%s: Tier-1 package imports legacy hardware package %q", fset.Position(imp.Pos()), importPath))
		}
	}

	// 2. Check exported declarations and signatures.
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if !ast.IsExported(d.Name.Name) {
				continue
			}
			kind := "function"
			ctx := "function " + d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				kind = "method"
				ctx = "method " + d.Name.Name
			}
			checkExportedTier1Name(fset, d.Name.Pos(), kind, d.Name.Name, &violations)
			checkExportedFieldList(fset, d.Type.Params, halAliases, ctx, true, &violations)
			checkExportedFieldList(fset, d.Type.Results, halAliases, ctx, false, &violations)

		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.ValueSpec:
					kind := "var"
					if d.Tok == token.CONST {
						kind = "const"
					}
					for _, id := range s.Names {
						if !ast.IsExported(id.Name) {
							continue
						}
						checkExportedTier1Name(fset, id.Pos(), kind, id.Name, &violations)
						checkExportedTypeExpr(fset, s.Type, halAliases, kind+" "+id.Name, &violations)
					}

				case *ast.TypeSpec:
					if !ast.IsExported(s.Name.Name) {
						continue
					}
					checkExportedTier1Name(fset, s.Name.Pos(), "type", s.Name.Name, &violations)
					switch t := s.Type.(type) {
					case *ast.StructType:
						if t.Fields == nil {
							continue
						}
						for _, field := range t.Fields.List {
							if len(field.Names) == 0 {
								// Embedded field: check if its type leaks internal HAL.
								checkExportedTypeExpr(fset, field.Type, halAliases, "struct "+s.Name.Name, &violations)
								continue
							}
							for _, id := range field.Names {
								if !ast.IsExported(id.Name) {
									continue
								}
								// HeadlessHost.VDP is the !chibiten_md desktop simulator renderer handle used by tests.
								if s.Name.Name == "HeadlessHost" && id.Name == "VDP" {
									continue
								}
								checkExportedTier1Name(fset, id.Pos(), "struct field", id.Name, &violations)
								checkExportedTypeExpr(fset, field.Type, halAliases, "struct field "+s.Name.Name+"."+id.Name, &violations)
							}
						}

					case *ast.InterfaceType:
						if t.Methods == nil {
							continue
						}
						for _, m := range t.Methods.List {
							if len(m.Names) == 0 {
								checkExportedTypeExpr(fset, m.Type, halAliases, "interface "+s.Name.Name, &violations)
								continue
							}
							for _, id := range m.Names {
								if !ast.IsExported(id.Name) {
									continue
								}
								checkExportedTier1Name(fset, id.Pos(), "interface method", id.Name, &violations)
								if ft, ok := m.Type.(*ast.FuncType); ok {
									ctx := "interface method " + s.Name.Name + "." + id.Name
									checkExportedFieldList(fset, ft.Params, halAliases, ctx, true, &violations)
									checkExportedFieldList(fset, ft.Results, halAliases, ctx, false, &violations)
								}
							}
						}

					default:
						// Type aliases (e.g. type FMPatch = md.FMPatch) are excluded when s.Assign is valid;
						// defined exported types must not wrap internal md.*/reg.* types directly.
						if !s.Assign.IsValid() {
							checkExportedTypeExpr(fset, s.Type, halAliases, "type "+s.Name.Name, &violations)
						}
					}
				}
			}
		}
	}

	return violations, nil
}

// TestTier1BoundaryGuardrail scans every non-test Go file in all Tier-1 portable packages
// and fails if any package imports Tier-2 hardware packages (chibiten/hw/*, chibiten/z80)
// or exports VDP* methods, PackBGR333, VDPStatus, HVCounter, raw hardware register names,
// or internal HAL types/constants in public signatures.
func TestTier1BoundaryGuardrail(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}

	scannedFiles := 0
	var allViolations []string

	for _, pkgDir := range tier1Packages {
		absDir := filepath.Join(wd, pkgDir)
		entries, err := os.ReadDir(absDir)
		if err != nil {
			t.Fatalf("read Tier-1 package dir %q: %v", pkgDir, err)
		}
		pkgFiles := 0
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			fullPath := filepath.Join(absDir, name)
			violations, err := checkTier1FileAST(fullPath, nil)
			if err != nil {
				t.Fatalf("parse %s: %v", fullPath, err)
			}
			allViolations = append(allViolations, violations...)
			pkgFiles++
			scannedFiles++
		}
		if pkgFiles == 0 {
			t.Fatalf("expected at least one non-test .go file in Tier-1 package %q", pkgDir)
		}
	}

	if scannedFiles < 30 {
		t.Fatalf("unexpectedly low Tier-1 scanned file count: %d", scannedFiles)
	}
	if len(allViolations) > 0 {
		t.Fatalf("Tier-1 boundary violations detected (%d):\n  - %s", len(allViolations), strings.Join(allViolations, "\n  - "))
	}
}

func TestTier1BoundaryGuardrailCatchesViolations(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{
			name: "import hw/md",
			src:  "package p\nimport _ \"github.com/danicat/chibiten/hw/md\"\n",
			want: "Tier-2 hardware package",
		},
		{
			name: "import hw/z80",
			src:  "package p\nimport _ \"github.com/danicat/chibiten/hw/z80\"\n",
			want: "Tier-2 hardware package",
		},
		{
			name: "import legacy z80",
			src:  "package p\nimport _ \"github.com/danicat/chibiten/z80\"\n",
			want: "legacy hardware package",
		},
		{
			name: "exported VDP method",
			src:  "package p\ntype Screen struct{}\nfunc (s *Screen) VDPMapHLine() {}\n",
			want: "VDP* prefix",
		},
		{
			name: "exported PackBGR333",
			src:  "package p\nfunc PackBGR333(r, g, b uint8) uint16 { return 0 }\n",
			want: "PackBGR333",
		},
		{
			name: "exported VDPStatus",
			src:  "package p\ntype Screen struct{}\nfunc (s *Screen) VDPStatus() uint16 { return 0 }\n",
			want: "VDP* prefix",
		},
		{
			name: "exported HVCounter",
			src:  "package p\ntype Screen struct{}\nfunc (s *Screen) HVCounter() uint16 { return 0 }\n",
			want: "HVCounter",
		},
		{
			name: "raw hardware register const",
			src:  "package p\nconst YM2612Addr0 = 0xA04000\n",
			want: "YM2612Addr0",
		},
		{
			name: "leaked md constant in signature",
			src:  "package p\nfunc Fade(pal *[md.CRAMColors]uint16) {}\n",
			want: "md.CRAMColors",
		},
		{
			name: "leaked bgr555 param name",
			src:  "package p\ntype FB interface { SetPixel(x, y int, bgr555 uint16) }\n",
			want: "bgr555",
		},
		{
			name: "leaked ASIC struct field",
			src:  "package p\ntype Params struct { StampMapAddr uint32 }\n",
			want: "StampMapAddr",
		},
		{
			name: "import hw/mcd",
			src:  "package p\nimport _ \"github.com/danicat/chibiten/hw/mcd\"\n",
			want: "Tier-2 hardware package",
		},
		{
			name: "exported COMM prefix",
			src:  "package p\nconst COMMFlagMain = 0xA1200E\n",
			want: "COMM",
		},
		{
			name: "exported WordRAM prefix",
			src:  "package p\nfunc WordRAMSwap() {}\n",
			want: "WordRAM",
		},
		{
			name: "exported SuperVDP prefix",
			src:  "package p\ntype SuperVDPMode uint8\n",
			want: "SuperVDP",
		},
		{
			name: "exported PWM prefix",
			src:  "package p\nfunc PWMWrite(ch uint8, v uint16) {}\n",
			want: "PWM",
		},
		{
			name: "exported MARS prefix",
			src:  "package p\nconst MARSAdapter = 0xA15100\n",
			want: "MARS",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			violations, err := checkTier1FileAST(tc.name+".go", tc.src)
			if err != nil {
				t.Fatalf("parse synthetic case %q: %v", tc.name, err)
			}
			if len(violations) == 0 {
				t.Fatalf("expected violation containing %q, got none", tc.want)
			}
			joined := strings.Join(violations, "; ")
			if !strings.Contains(joined, tc.want) {
				t.Fatalf("violations %q do not mention %q", joined, tc.want)
			}
		})
	}
}
