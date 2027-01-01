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

package checker

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
)

const (
	CHB041 Code = "CHB041" // //chibiten:rodata variable mutated directly or via potentially mutating address
	CHB042 Code = "CHB042" // Invalid //chibiten:overlay directive or conflicting overlay slot writes
)

// ROMMetadata holds cartridge header metadata parsed from //chibiten:* build
// directives in package main.
type ROMMetadata struct {
	Title         string
	OverseasTitle string
	Copyright     string
	Serial        string
	Region        string
	EnableSRAM    bool
	SRAMStart     uint32
	SRAMEnd       uint32
}

// OverlaySpec identifies an overlay group and mutually exclusive slot name
// declared via //chibiten:overlay <group>:<slot>.
type OverlaySpec struct {
	Group string
	Slot  string
}

type headerDirectiveState struct {
	seenTitle         bool
	seenOverseasTitle bool
	seenCopyright     bool
	seenSerial        bool
	seenRegion        bool
	seenSRAM          bool
	sramHasRange      bool
}

type varDirectives struct {
	hasEmbed    bool
	hasRodata   bool
	hasOverlay  bool
	overlaySpec OverlaySpec
	overlayPos  token.Pos
	alignErr    string
	rodataErr   string
	overlayErr  string
}

func parseChibitenDirective(commentText string) (name, arg string, ok bool) {
	if !strings.HasPrefix(commentText, "//") {
		return "", "", false
	}
	trimmed := strings.TrimSpace(strings.TrimPrefix(commentText, "//"))
	if !strings.HasPrefix(trimmed, "chibiten:") {
		return "", "", false
	}
	rest := strings.TrimPrefix(trimmed, "chibiten:")
	idx := strings.IndexAny(rest, " \t")
	if idx < 0 {
		return rest, "", true
	}
	return rest[:idx], strings.TrimSpace(rest[idx+1:]), true
}

func parseDirectiveText(arg string, maxLen int, directive string) (string, string) {
	arg = strings.TrimSpace(arg)
	if arg == "" {
		return "", fmt.Sprintf("//chibiten:%s requires a non-empty value", directive)
	}
	val := arg
	if strings.HasPrefix(arg, `"`) {
		unquoted, err := strconv.Unquote(arg)
		if err != nil {
			return "", fmt.Sprintf("malformed quoted value in //chibiten:%s: %v", directive, err)
		}
		val = unquoted
	}
	if val == "" {
		return "", fmt.Sprintf("//chibiten:%s value must not be empty", directive)
	}
	if len(val) > maxLen {
		return "", fmt.Sprintf("//chibiten:%s value %q exceeds %d-character Mega Drive header limit", directive, val, maxLen)
	}
	return val, ""
}

func parseSRAMDirective(arg string) (start, end uint32, hasRange bool, errMsg string) {
	fields := strings.Fields(arg)
	if len(fields) == 0 {
		return 0, 0, false, ""
	}
	if len(fields) != 2 {
		return 0, 0, false, "//chibiten:sram expects no arguments or <start> <end>"
	}
	sVal, err := strconv.ParseUint(fields[0], 0, 32)
	if err != nil {
		return 0, 0, false, fmt.Sprintf("invalid //chibiten:sram start address %q: %v", fields[0], err)
	}
	eVal, err := strconv.ParseUint(fields[1], 0, 32)
	if err != nil {
		return 0, 0, false, fmt.Sprintf("invalid //chibiten:sram end address %q: %v", fields[1], err)
	}
	if eVal < sVal {
		return 0, 0, false, fmt.Sprintf("invalid //chibiten:sram range: end 0x%X < start 0x%X", eVal, sVal)
	}
	return uint32(sVal), uint32(eVal), true, ""
}

func isValidOverlayIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		isValid := (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '-'
		if !isValid {
			return false
		}
	}
	return true
}

func (c *checkerState) scanMainPackageHeaderDirectives(pkg *packages.Package, state *headerDirectiveState) {
	if pkg == nil || pkg.Name != "main" {
		return
	}
	for _, file := range pkg.Syntax {
		for _, cg := range file.Comments {
			if posInsideFuncBody(file, cg.Pos()) {
				continue
			}
			for _, comment := range cg.List {
				name, arg, ok := parseChibitenDirective(comment.Text)
				if !ok {
					continue
				}
				switch name {
				case "title":
					val, errMsg := parseDirectiveText(arg, 48, "title")
					if errMsg != "" {
						c.addDiag(pkg.Fset, comment.Pos(), CHB021, errMsg)
						continue
					}
					if state.seenTitle && c.res.ROMMetadata.Title != val {
						c.addDiag(pkg.Fset, comment.Pos(), CHB021, fmt.Sprintf("conflicting //chibiten:title directives (%q vs %q)", c.res.ROMMetadata.Title, val))
						continue
					}
					state.seenTitle = true
					c.res.ROMMetadata.Title = val
				case "overseas_title":
					val, errMsg := parseDirectiveText(arg, 48, "overseas_title")
					if errMsg != "" {
						c.addDiag(pkg.Fset, comment.Pos(), CHB021, errMsg)
						continue
					}
					if state.seenOverseasTitle && c.res.ROMMetadata.OverseasTitle != val {
						c.addDiag(pkg.Fset, comment.Pos(), CHB021, fmt.Sprintf("conflicting //chibiten:overseas_title directives (%q vs %q)", c.res.ROMMetadata.OverseasTitle, val))
						continue
					}
					state.seenOverseasTitle = true
					c.res.ROMMetadata.OverseasTitle = val
				case "copyright":
					val, errMsg := parseDirectiveText(arg, 16, "copyright")
					if errMsg != "" {
						c.addDiag(pkg.Fset, comment.Pos(), CHB021, errMsg)
						continue
					}
					if state.seenCopyright && c.res.ROMMetadata.Copyright != val {
						c.addDiag(pkg.Fset, comment.Pos(), CHB021, fmt.Sprintf("conflicting //chibiten:copyright directives (%q vs %q)", c.res.ROMMetadata.Copyright, val))
						continue
					}
					state.seenCopyright = true
					c.res.ROMMetadata.Copyright = val
				case "serial":
					val, errMsg := parseDirectiveText(arg, 14, "serial")
					if errMsg != "" {
						c.addDiag(pkg.Fset, comment.Pos(), CHB021, errMsg)
						continue
					}
					if state.seenSerial && c.res.ROMMetadata.Serial != val {
						c.addDiag(pkg.Fset, comment.Pos(), CHB021, fmt.Sprintf("conflicting //chibiten:serial directives (%q vs %q)", c.res.ROMMetadata.Serial, val))
						continue
					}
					state.seenSerial = true
					c.res.ROMMetadata.Serial = val
				case "region":
					val, errMsg := parseDirectiveText(arg, 16, "region")
					if errMsg != "" {
						c.addDiag(pkg.Fset, comment.Pos(), CHB021, errMsg)
						continue
					}
					if state.seenRegion && c.res.ROMMetadata.Region != val {
						c.addDiag(pkg.Fset, comment.Pos(), CHB021, fmt.Sprintf("conflicting //chibiten:region directives (%q vs %q)", c.res.ROMMetadata.Region, val))
						continue
					}
					state.seenRegion = true
					c.res.ROMMetadata.Region = val
				case "sram":
					start, end, hasRange, errMsg := parseSRAMDirective(arg)
					if errMsg != "" {
						c.addDiag(pkg.Fset, comment.Pos(), CHB021, errMsg)
						continue
					}
					if state.seenSRAM && (state.sramHasRange != hasRange || c.res.ROMMetadata.SRAMStart != start || c.res.ROMMetadata.SRAMEnd != end) {
						c.addDiag(pkg.Fset, comment.Pos(), CHB021, "conflicting //chibiten:sram directives")
						continue
					}
					state.seenSRAM = true
					state.sramHasRange = hasRange
					c.res.ROMMetadata.EnableSRAM = true
					c.res.ROMMetadata.SRAMStart = start
					c.res.ROMMetadata.SRAMEnd = end
				}
			}
		}
	}
}

func posInsideFuncBody(file *ast.File, pos token.Pos) bool {
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
			if pos >= fn.Body.Pos() && pos <= fn.Body.End() {
				return true
			}
		}
	}
	return false
}

func scanVarDirectives(decl *ast.GenDecl, vs *ast.ValueSpec) varDirectives {
	var res varDirectives
	scanGroup := func(cg *ast.CommentGroup) {
		if cg == nil {
			return
		}
		for _, comment := range cg.List {
			if strings.HasPrefix(comment.Text, "//go:embed") {
				rest := strings.TrimPrefix(comment.Text, "//go:embed")
				if rest == "" || rest[0] == ' ' || rest[0] == '\t' {
					if strings.TrimSpace(rest) == "" {
						res.alignErr = "//go:embed directive requires at least one file pattern"
					}
					res.hasEmbed = true
				}
			}
			name, arg, ok := parseChibitenDirective(comment.Text)
			if !ok {
				continue
			}
			switch name {
			case "align":
				n, err := strconv.ParseUint(arg, 10, 32)
				if err != nil || n == 0 || (n&(n-1)) != 0 {
					res.alignErr = fmt.Sprintf("invalid //chibiten:align %q (expected positive power of two)", arg)
				}
			case "rodata":
				if arg != "" {
					res.rodataErr = fmt.Sprintf("//chibiten:rodata takes no arguments (got %q)", arg)
				}
				res.hasRodata = true
			case "overlay":
				if arg == "" || strings.ContainsAny(arg, " \t") {
					res.overlayErr = fmt.Sprintf("malformed //chibiten:overlay %q (expected <group>:<slot>)", arg)
					continue
				}
				group, slot, found := strings.Cut(arg, ":")
				if !found || strings.Contains(slot, ":") || !isValidOverlayIdent(group) || !isValidOverlayIdent(slot) {
					res.overlayErr = fmt.Sprintf("malformed //chibiten:overlay %q (expected <group>:<slot> matching [A-Za-z0-9_-]+)", arg)
					continue
				}
				spec := OverlaySpec{Group: group, Slot: slot}
				if res.hasOverlay && res.overlaySpec != spec {
					res.overlayErr = fmt.Sprintf("conflicting //chibiten:overlay directives on variable (%s:%s vs %s:%s)",
						res.overlaySpec.Group, res.overlaySpec.Slot, spec.Group, spec.Slot)
					continue
				}
				res.hasOverlay = true
				res.overlaySpec = spec
				res.overlayPos = comment.Pos()
			}
		}
	}
	if decl != nil && len(decl.Specs) == 1 {
		scanGroup(decl.Doc)
	}
	if vs != nil {
		scanGroup(vs.Doc)
		scanGroup(vs.Comment)
	}
	return res
}

func scanFuncDirectives(fnDecl *ast.FuncDecl) (isAsm bool, isOverlayExempt bool, errMsg string, errPos token.Pos) {
	if fnDecl == nil || fnDecl.Doc == nil {
		return false, false, "", token.NoPos
	}
	for _, comment := range fnDecl.Doc.List {
		name, arg, ok := parseChibitenDirective(comment.Text)
		if !ok {
			continue
		}
		switch name {
		case "asm":
			if arg != "" {
				return false, false, fmt.Sprintf("//chibiten:asm takes no arguments (got %q)", arg), comment.Pos()
			}
			isAsm = true
		case "overlay_exempt":
			if arg != "" {
				return false, false, fmt.Sprintf("//chibiten:overlay_exempt takes no arguments (got %q)", arg), comment.Pos()
			}
			isOverlayExempt = true
		}
	}
	return isAsm, isOverlayExempt, "", token.NoPos
}

func isZeroInitExpr(pkg *packages.Package, expr ast.Expr) bool {
	if expr == nil {
		return true
	}
	expr = unwrapParen(expr)
	if tv, ok := pkg.TypesInfo.Types[expr]; ok && tv.Value != nil {
		switch tv.Value.Kind() {
		case constant.Bool:
			return !constant.BoolVal(tv.Value)
		case constant.String:
			return constant.StringVal(tv.Value) == ""
		case constant.Int:
			return constant.Sign(tv.Value) == 0
		case constant.Float, constant.Complex:
			return constant.Sign(tv.Value) == 0
		}
		return false
	}
	switch ex := expr.(type) {
	case *ast.Ident:
		return ex.Name == "nil"
	case *ast.CompositeLit:
		for _, elt := range ex.Elts {
			val := elt
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				val = kv.Value
			}
			if !isZeroInitExpr(pkg, val) {
				return false
			}
		}
		return true
	case *ast.UnaryExpr:
		if ex.Op == token.ADD || ex.Op == token.SUB {
			return isZeroInitExpr(pkg, ex.X)
		}
	case *ast.CallExpr:
		if tv, ok := pkg.TypesInfo.Types[ex.Fun]; ok && tv.IsType() && len(ex.Args) == 1 {
			return isZeroInitExpr(pkg, ex.Args[0])
		}
	}
	return false
}

func (c *checkerState) checkOverlayFunctionConflicts(pkgs []*packages.Package) {
	for _, pkg := range pkgs {
		if pkg.Types == nil || pkg.TypesInfo == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			for _, decl := range file.Decls {
				fnDecl, ok := decl.(*ast.FuncDecl)
				if !ok || fnDecl.Body == nil {
					continue
				}
				var fnObj *types.Func
				if fnDecl.Name != nil {
					fnObj, _ = pkg.TypesInfo.Defs[fnDecl.Name].(*types.Func)
				}
				if fnObj != nil && c.overlayExemptFuncs[fnObj] {
					continue
				}
				fnName := "<func>"
				if fnObj != nil {
					fnName = fnObj.Name()
				}
				c.checkOverlayWritesInBlock(pkg, fnDecl.Body, fnName)
			}
		}
	}
}

func (c *checkerState) checkOverlayWritesInBlock(pkg *packages.Package, root *ast.BlockStmt, fnName string) {
	// group -> slot -> first write pos
	groupSlots := make(map[string]map[string]token.Pos)
	reportedGroup := make(map[string]bool)

	recordWrite := func(v *types.Var, pos token.Pos) {
		if v == nil {
			return
		}
		spec, isOverlay := c.res.OverlayVars[v]
		if !isOverlay {
			return
		}
		slots := groupSlots[spec.Group]
		if slots == nil {
			slots = make(map[string]token.Pos)
			groupSlots[spec.Group] = slots
		}
		if _, exists := slots[spec.Slot]; !exists {
			slots[spec.Slot] = pos
		}
		if len(slots) > 1 && !reportedGroup[spec.Group] {
			reportedGroup[spec.Group] = true
			var otherSlot string
			for s := range slots {
				if s != spec.Slot {
					otherSlot = s
					break
				}
			}
			c.addDiag(pkg.Fset, pos, CHB042,
				fmt.Sprintf("function %s writes to conflicting slots %q and %q in overlay group %q",
					fnName, otherSlot, spec.Slot, spec.Group))
		}
	}

	parents := buildParentMap(root)
	ast.Inspect(root, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		if fl, isLit := n.(*ast.FuncLit); isLit {
			if fl.Body != nil {
				c.checkOverlayWritesInBlock(pkg, fl.Body, "<closure>")
			}
			return false
		}
		switch node := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range node.Lhs {
				if v := rootPackageVar(pkg, lhs, true); v != nil {
					recordWrite(v, lhs.Pos())
				}
			}
		case *ast.IncDecStmt:
			if v := rootPackageVar(pkg, node.X, true); v != nil {
				recordWrite(v, node.Pos())
			}
		case *ast.RangeStmt:
			if node.Tok == token.ASSIGN {
				if v := rootPackageVar(pkg, node.Key, true); v != nil {
					recordWrite(v, node.Key.Pos())
				}
				if v := rootPackageVar(pkg, node.Value, true); v != nil {
					recordWrite(v, node.Value.Pos())
				}
			}
		case *ast.UnaryExpr:
			if node.Op == token.AND {
				if v := rootPackageVar(pkg, node.X, false); v != nil {
					if !c.isReadOnlyAddrExpr(pkg, root, parents, node) {
						recordWrite(v, node.Pos())
					}
				}
			}
		case *ast.SliceExpr:
			if t := pkg.TypesInfo.TypeOf(node.X); t != nil {
				switch t.Underlying().(type) {
				case *types.Basic, *types.Slice:
					return true
				}
			}
			if v := rootPackageVar(pkg, node.X, false); v != nil {
				if !c.isReadOnlyAddrExpr(pkg, root, parents, node) {
					recordWrite(v, node.Pos())
				}
			}
		}
		return true
	})
}
