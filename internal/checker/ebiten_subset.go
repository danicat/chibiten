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
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/internal/bake"
	"github.com/danicat/chibiten/internal/hal/md"
)

const (
	CHB050 Code = "CHB050" // Disallowed or unsupported Ebitengine package or API
	CHB051 Code = "CHB051" // Unsupported GeoM, ColorScale, DrawImage, shader, or triangle operation
	CHB052 Code = "CHB052" // Invalid //chibiten:* asset directive
	CHB053 Code = "CHB053" // Invalid embedded asset file or image/audio decode failure
	CHB054 Code = "CHB054" // CRAM palette overflow or duplicate Plane A/B/Window directive
	CHB055 Code = "CHB055" // VRAM tile budget overflow
	CHB056 Code = "CHB056" // Unsupported ebiten.Key constant
	CHB057 Code = "CHB057" // Unsupported Ebitengine audio API or sample rate
	CHB058 Code = "CHB058" // Estimated ROM size exceeds Mega Drive limit
	CHB059 Code = "CHB059" // Unsupported Ebitengine type assertion or runtime conversion
)

const (
	pkgEbiten          = "github.com/hajimehoshi/ebiten/v2"
	pkgEbitenInpututil = "github.com/hajimehoshi/ebiten/v2/inpututil"
	pkgEbitenAudio     = "github.com/hajimehoshi/ebiten/v2/audio"
	pkgEbitenWAV       = "github.com/hajimehoshi/ebiten/v2/audio/wav"
)

type directiveAssetEntry struct {
	v     *types.Var
	pos   token.Pos
	fset  *token.FileSet
	input bake.DirectiveAssetInput
}

func isEbitenIntrinsicPkg(pkgPath string) bool {
	return pkgPath == pkgEbiten ||
		strings.HasPrefix(pkgPath, pkgEbiten+"/") ||
		pkgPath == "github.com/ebitengine" ||
		strings.HasPrefix(pkgPath, "github.com/ebitengine/") ||
		strings.HasPrefix(pkgPath, "golang.org/x/") ||
		pkgPath == "github.com/jfreymuth/pulse" ||
		strings.HasPrefix(pkgPath, "github.com/jfreymuth/pulse/")
}

func (c *checkerState) checkEbitenImport(pkg *packages.Package, imp *ast.ImportSpec, path string) bool {
	switch path {
	case pkgEbiten, pkgEbitenInpututil, pkgEbitenAudio, pkgEbitenWAV:
		c.res.UsesEbitenSubset = true
		return true
	case "image", "image/color", "image/png", "bytes", "io":
		return true
	}
	if strings.HasPrefix(path, pkgEbiten+"/") || path == "github.com/ebitengine" || strings.HasPrefix(path, "github.com/ebitengine/") {
		c.addDiag(pkg.Fset, imp.Pos(), CHB050, fmt.Sprintf("unsupported Ebitengine package %q in Chibiten Ebitengine subset", path))
		return true
	}
	return false
}

func isAllowedEbitenNamedType(t *types.Named) (allowed bool, owned bool) {
	if t == nil || t.Obj() == nil || t.Obj().Pkg() == nil {
		return false, false
	}
	return isAllowedEbitenObjType(t.Obj().Pkg().Path(), t.Obj().Name())
}

func isAllowedEbitenObjType(pkgPath, name string) (allowed bool, owned bool) {
	switch pkgPath {
	case pkgEbiten:
		switch name {
		case "Image", "Game", "GeoM", "ColorScale", "DrawImageOptions", "Key", "Filter":
			return true, true
		default:
			return false, true
		}
	case pkgEbitenAudio:
		switch name {
		case "Context", "Player":
			return true, true
		default:
			return false, true
		}
	case pkgEbitenWAV:
		if name == "Stream" {
			return true, true
		}
		return false, true
	case "image":
		switch name {
		case "Image", "Rectangle", "Point":
			return true, true
		default:
			return false, true
		}
	case "image/color":
		switch name {
		case "RGBA", "NRGBA", "Color", "Gray16", "Alpha16":
			return true, true
		default:
			return false, true
		}
	case "bytes":
		if name == "Reader" {
			return true, true
		}
		return false, true
	case "io":
		switch name {
		case "Reader", "ReadSeeker", "Seeker":
			return true, true
		default:
			return false, true
		}
	}
	return false, false
}

func isIntrinsicSubsetInterface(t types.Type) bool {
	if t == nil {
		return false
	}
	if named, ok := t.(*types.Named); ok && named.Obj() != nil && named.Obj().Pkg() != nil {
		p := named.Obj().Pkg().Path()
		n := named.Obj().Name()
		if (p == "image" && n == "Image") ||
			(p == "image/color" && n == "Color") ||
			(p == "io" && (n == "Reader" || n == "ReadSeeker" || n == "Seeker")) {
			return true
		}
	}
	return false
}

func isEbitenImagePtrType(t types.Type) bool {
	if t == nil {
		return false
	}
	ptr, ok := t.Underlying().(*types.Pointer)
	if !ok {
		return false
	}
	named, ok := ptr.Elem().(*types.Named)
	return ok && named.Obj() != nil && named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Path() == pkgEbiten && named.Obj().Name() == "Image"
}

func (c *checkerState) isAllowedEbitenTypeAssert(pkg *packages.Package, ta *ast.TypeAssertExpr) bool {
	if ta == nil || ta.Type == nil {
		return false
	}
	targetType := pkg.TypesInfo.TypeOf(ta.Type)
	if !isEbitenImagePtrType(targetType) {
		return false
	}
	call, ok := unwrapParen(ta.X).(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := c.calledFunc(pkg, call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != pkgEbiten || fn.Name() != "SubImage" {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	return ok && sig.Recv() != nil && isEbitenImagePtrType(sig.Recv().Type())
}

func (c *checkerState) checkEbitenSelectorExpr(pkg *packages.Package, selExpr *ast.SelectorExpr) {
	if selExpr == nil {
		return
	}
	if sel := pkg.TypesInfo.Selections[selExpr]; sel != nil && sel.Kind() == types.FieldVal {
		recvType := sel.Recv()
		if ptr, ok := recvType.Underlying().(*types.Pointer); ok {
			recvType = ptr.Elem()
		}
		if named, ok := recvType.(*types.Named); ok && named.Obj() != nil && named.Obj().Pkg() != nil &&
			named.Obj().Pkg().Path() == pkgEbiten && named.Obj().Name() == "DrawImageOptions" {
			switch selExpr.Sel.Name {
			case "GeoM", "ColorScale", "Filter":
			default:
				c.addDiag(pkg.Fset, selExpr.Pos(), CHB051,
					fmt.Sprintf("ebiten.DrawImageOptions.%s is unsupported in Chibiten Ebitengine subset (only GeoM and ColorScale are supported)", selExpr.Sel.Name))
			}
		}
	}
	// Validate ebiten.Key* constants when directly referenced.
	if pkg.TypesInfo.Selections[selExpr] == nil {
		if cObj, ok := pkg.TypesInfo.Uses[selExpr.Sel].(*types.Const); ok && cObj.Pkg() != nil && cObj.Pkg().Path() == pkgEbiten {
			if named, ok := cObj.Type().(*types.Named); ok && named.Obj() != nil && named.Obj().Name() == "Key" {
				if keyVal, okInt := constant.Int64Val(cObj.Val()); okInt {
					if !isSupportedEbitenKey(ebiten.Key(keyVal)) {
						c.addDiag(pkg.Fset, selExpr.Pos(), CHB056, fmt.Sprintf("unsupported ebiten.Key %s (no Mega Drive pad mapping)", selExpr.Sel.Name))
					}
				}
			} else if named, ok := cObj.Type().(*types.Named); ok && named.Obj() != nil && named.Obj().Name() == "Filter" {
				if cObj.Name() != "FilterNearest" {
					c.addDiag(pkg.Fset, selExpr.Pos(), CHB051, fmt.Sprintf("unsupported ebiten.%s (Mega Drive uses nearest-neighbor rendering)", cObj.Name()))
				}
			}
		}
	}
}

func isSupportedEbitenKey(k ebiten.Key) bool {
	switch k {
	case ebiten.KeyArrowUp, ebiten.KeyW,
		ebiten.KeyArrowDown, ebiten.KeyS,
		ebiten.KeyArrowLeft, ebiten.KeyA,
		ebiten.KeyArrowRight, ebiten.KeyD,
		ebiten.KeyZ, ebiten.KeyJ,
		ebiten.KeyX, ebiten.KeyK, ebiten.KeySpace,
		ebiten.KeyC, ebiten.KeyL,
		ebiten.KeyEnter, ebiten.KeyNumpadEnter,
		ebiten.KeyQ,
		ebiten.KeyE,
		ebiten.KeyR,
		ebiten.KeyTab, ebiten.KeyShift, ebiten.KeyShiftLeft, ebiten.KeyShiftRight:
		return true
	default:
		return false
	}
}

func (c *checkerState) checkEbitenCallExpr(pkg *packages.Package, caller *types.Func, call *ast.CallExpr) bool {
	callee := c.calledFunc(pkg, call)
	if callee == nil || callee.Pkg() == nil {
		return false
	}
	pkgPath := callee.Pkg().Path()
	name := callee.Name()
	sig, _ := callee.Type().(*types.Signature)
	recvTypeName := ""
	if sig != nil && sig.Recv() != nil {
		rt := sig.Recv().Type()
		if ptr, ok := rt.Underlying().(*types.Pointer); ok {
			rt = ptr.Elem()
		}
		if named, ok := rt.(*types.Named); ok && named.Obj() != nil {
			recvTypeName = named.Obj().Name()
		}
	}

	switch pkgPath {
	case pkgEbiten:
		if recvTypeName == "" {
			switch name {
			case "RunGame":
				c.usesEbitenRunGame = true
				if len(call.Args) == 1 {
					if argT := pkg.TypesInfo.TypeOf(call.Args[0]); argT != nil {
						c.recordEbitenGameEdges(pkg, caller, call.Pos(), argT)
					}
				}
				return false
			case "SetWindowSize", "SetWindowTitle", "SetTPS", "NewImageFromImage":
				return false
			case "IsKeyPressed":
				if len(call.Args) == 1 {
					c.checkEbitenKeyArg(pkg, call.Args[0])
				}
				return false
			default:
				c.addDiag(pkg.Fset, call.Pos(), CHB050, fmt.Sprintf("unsupported function ebiten.%s in Chibiten Ebitengine subset", name))
				return false
			}
		}

		switch recvTypeName {
		case "Image":
			switch name {
			case "DrawImage", "SubImage", "Bounds", "Fill", "Size":
				return false
			case "DrawTriangles", "DrawTriangles32", "DrawRectShader", "DrawTrianglesShader", "DrawTrianglesShader32":
				c.addDiag(pkg.Fset, call.Pos(), CHB051, fmt.Sprintf("(*ebiten.Image).%s is unsupported on Mega Drive hardware", name))
				return false
			default:
				c.addDiag(pkg.Fset, call.Pos(), CHB050, fmt.Sprintf("unsupported method (*ebiten.Image).%s in Chibiten Ebitengine subset", name))
				return false
			}

		case "GeoM":
			c.checkGeoMCall(pkg, caller, call, name)
			return true

		case "ColorScale":
			c.checkColorScaleCall(pkg, caller, call, name)
			return true

		case "Game":
			switch name {
			case "Update", "Draw", "Layout":
				return false
			}
		}

	case pkgEbitenInpututil:
		if recvTypeName == "" && (name == "IsKeyJustPressed" || name == "IsKeyJustReleased") {
			if len(call.Args) == 1 {
				c.checkEbitenKeyArg(pkg, call.Args[0])
			}
			return false
		}
		c.addDiag(pkg.Fset, call.Pos(), CHB050, fmt.Sprintf("unsupported function inpututil.%s in Chibiten Ebitengine subset", name))
		return false

	case pkgEbitenAudio:
		if recvTypeName == "" {
			switch name {
			case "NewContext":
				if len(call.Args) == 1 {
					if sr, ok := c.evalConstIntEnv(pkg, call.Args[0], nil); ok && sr <= 0 {
						c.addDiag(pkg.Fset, call.Args[0].Pos(), CHB057, fmt.Sprintf("audio.NewContext sample rate must be positive (got %d)", sr))
					}
				}
				return false
			case "NewPlayer":
				return false
			default:
				c.addDiag(pkg.Fset, call.Pos(), CHB057, fmt.Sprintf("unsupported function audio.%s in Chibiten Ebitengine subset", name))
				return false
			}
		}
		if recvTypeName == "Context" {
			if name == "NewPlayer" {
				return false
			}
			c.addDiag(pkg.Fset, call.Pos(), CHB057, fmt.Sprintf("unsupported method (*audio.Context).%s in Chibiten Ebitengine subset", name))
			return false
		}
		if recvTypeName == "Player" {
			switch name {
			case "Rewind", "Play", "Pause", "IsPlaying":
				return false
			default:
				c.addDiag(pkg.Fset, call.Pos(), CHB057, fmt.Sprintf("unsupported method (*audio.Player).%s in Chibiten Ebitengine subset", name))
				return false
			}
		}

	case pkgEbitenWAV:
		if recvTypeName == "" && name == "DecodeWithSampleRate" {
			if len(call.Args) >= 1 {
				if sr, ok := c.evalConstIntEnv(pkg, call.Args[0], nil); ok && sr <= 0 {
					c.addDiag(pkg.Fset, call.Args[0].Pos(), CHB057, fmt.Sprintf("wav.DecodeWithSampleRate sample rate must be positive (got %d)", sr))
				}
			}
			return false
		}
		c.addDiag(pkg.Fset, call.Pos(), CHB057, fmt.Sprintf("unsupported function wav.%s in Chibiten Ebitengine subset", name))
		return false

	case "bytes":
		if recvTypeName == "" && name == "NewReader" {
			return false
		}
		c.addDiag(pkg.Fset, call.Pos(), CHB050, fmt.Sprintf("unsupported bytes.%s in Chibiten Ebitengine subset", name))
		return false

	case "image":
		if recvTypeName == "" {
			switch name {
			case "Decode", "Rect", "Pt":
				return false
			default:
				c.addDiag(pkg.Fset, call.Pos(), CHB050, fmt.Sprintf("unsupported image.%s in Chibiten Ebitengine subset", name))
				return false
			}
		}
		if recvTypeName == "Image" && name == "Bounds" {
			return false
		}
		if recvTypeName == "Rectangle" {
			switch name {
			case "Dx", "Dy", "Empty", "Overlaps", "In", "Eq", "Add", "Sub", "Intersect", "Union", "Bounds", "Size":
				return false
			}
		}
		if recvTypeName == "Point" {
			switch name {
			case "Add", "Sub", "Eq", "In":
				return false
			}
		}
		c.addDiag(pkg.Fset, call.Pos(), CHB050, fmt.Sprintf("unsupported method image.%s.%s in Chibiten Ebitengine subset", recvTypeName, name))
		return false

	case "image/png":
		if recvTypeName == "" && name == "Decode" {
			return false
		}
		c.addDiag(pkg.Fset, call.Pos(), CHB050, fmt.Sprintf("unsupported png.%s in Chibiten Ebitengine subset", name))
		return false
	}

	return false
}

func (c *checkerState) checkEbitenKeyArg(pkg *packages.Package, arg ast.Expr) {
	if tv, ok := pkg.TypesInfo.Types[arg]; ok && tv.Value != nil && tv.Value.Kind() == constant.Int {
		if v, okInt := constant.Int64Val(tv.Value); okInt {
			if !isSupportedEbitenKey(ebiten.Key(v)) {
				c.addDiag(pkg.Fset, arg.Pos(), CHB056, fmt.Sprintf("unsupported ebiten.Key value %d (no Mega Drive pad mapping)", v))
			}
		}
	}
}

func (c *checkerState) recordEbitenGameEdges(pkg *packages.Package, caller *types.Func, pos token.Pos, gameType types.Type) {
	if _, isIface := gameType.Underlying().(*types.Interface); isIface {
		return
	}
	c.ebitenGameImpls = append(c.ebitenGameImpls, gameType)
	if caller == nil {
		return
	}
	callPos := pkg.Fset.Position(pos)
	for _, mName := range []string{"Layout", "Update", "Draw"} {
		obj, _, _ := types.LookupFieldOrMethod(gameType, true, pkg.Types, mName)
		if fn, ok := obj.(*types.Func); ok {
			c.res.CallGraph[caller] = append(c.res.CallGraph[caller], callEdge{
				Callee: fn,
				Pos:    callPos,
			})
		}
	}
}

func (c *checkerState) checkGeoMCall(pkg *packages.Package, caller *types.Func, call *ast.CallExpr, name string) {
	c.directCallFunNodes[unwrapParen(call.Fun)] = true
	if sel, ok := unwrapParen(call.Fun).(*ast.SelectorExpr); ok {
		c.checkExprTree(pkg, caller, sel.X, false)
	}
	switch name {
	case "Reset":
		return
	case "Translate":
		if len(call.Args) != 2 {
			c.addDiag(pkg.Fset, call.Pos(), CHB051, "GeoM.Translate expects 2 arguments")
			return
		}
		for _, arg := range call.Args {
			c.checkGeoMTranslateArg(pkg, caller, arg)
		}
	case "Scale":
		if len(call.Args) != 2 {
			c.addDiag(pkg.Fset, call.Pos(), CHB051, "GeoM.Scale expects 2 arguments")
			return
		}
		for _, arg := range call.Args {
			val, ok, reason := c.evalConstFloat64(pkg, arg, nil)
			if !ok {
				msg := "GeoM.Scale arguments must be constant 1 or -1"
				if reason != "" {
					msg = fmt.Sprintf("GeoM.Scale invalid constant: %s", reason)
				}
				c.addDiag(pkg.Fset, arg.Pos(), CHB051, msg)
				continue
			}
			if val != 1.0 && val != -1.0 {
				c.addDiag(pkg.Fset, arg.Pos(), CHB051, fmt.Sprintf("GeoM.Scale(%g) is unsupported (only constant 1 and -1 hardware flips are allowed)", val))
			}
		}
	default:
		c.addDiag(pkg.Fset, call.Pos(), CHB051, fmt.Sprintf("GeoM.%s is unsupported on Mega Drive hardware (only Reset, Translate, and ±1 Scale are allowed)", name))
	}
}

func (c *checkerState) checkGeoMTranslateArg(pkg *packages.Package, caller *types.Func, arg ast.Expr) {
	if _, ok, _ := c.evalConstFloat64(pkg, arg, nil); ok {
		return
	}
	cur := unwrapParen(arg)
	for {
		un, ok := cur.(*ast.UnaryExpr)
		if !ok || (un.Op != token.ADD && un.Op != token.SUB) {
			break
		}
		cur = unwrapParen(un.X)
	}
	if conv, ok := cur.(*ast.CallExpr); ok && len(conv.Args) == 1 {
		if tv, okT := pkg.TypesInfo.Types[conv.Fun]; okT && tv.IsType() && isFloatType(tv.Type) {
			inner := conv.Args[0]
			innerType := pkg.TypesInfo.TypeOf(inner)
			if innerType != nil {
				if b, isBasic := innerType.Underlying().(*types.Basic); isBasic && (b.Info()&types.IsInteger) != 0 {
					c.checkExprTree(pkg, caller, inner, false)
					return
				}
			}
		}
	}
	if bin, ok := cur.(*ast.BinaryExpr); ok && (bin.Op == token.ADD || bin.Op == token.SUB || bin.Op == token.MUL) {
		c.checkGeoMTranslateArg(pkg, caller, bin.X)
		c.checkGeoMTranslateArg(pkg, caller, bin.Y)
		return
	}
	c.addDiag(pkg.Fset, arg.Pos(), CHB051, "GeoM.Translate arguments must be constant floats or float64(intExpr)")
}

func (c *checkerState) checkColorScaleCall(pkg *packages.Package, caller *types.Func, call *ast.CallExpr, name string) {
	c.directCallFunNodes[unwrapParen(call.Fun)] = true
	if sel, ok := unwrapParen(call.Fun).(*ast.SelectorExpr); ok {
		c.checkExprTree(pkg, caller, sel.X, false)
	}
	switch name {
	case "Reset":
		return
	case "Scale":
		if len(call.Args) != 4 {
			c.addDiag(pkg.Fset, call.Pos(), CHB051, "ColorScale.Scale expects 4 arguments (r, g, b, a)")
			return
		}
		for _, arg := range call.Args {
			c.checkColorScaleArg(pkg, caller, arg)
		}
	default:
		c.addDiag(pkg.Fset, call.Pos(), CHB051, fmt.Sprintf("ColorScale.%s is unsupported in Chibiten Ebitengine subset (only Reset and Scale are allowed)", name))
	}
}

func (c *checkerState) checkColorScaleArg(pkg *packages.Package, caller *types.Func, arg ast.Expr) {
	if _, ok, _ := c.evalConstFloat64(pkg, arg, nil); ok {
		return
	}
	cur := unwrapParen(arg)
	switch ex := cur.(type) {
	case *ast.UnaryExpr:
		if ex.Op == token.ADD || ex.Op == token.SUB {
			c.checkColorScaleArg(pkg, caller, ex.X)
			return
		}
	case *ast.BinaryExpr:
		if ex.Op == token.ADD || ex.Op == token.SUB || ex.Op == token.MUL || ex.Op == token.QUO {
			c.checkColorScaleArg(pkg, caller, ex.X)
			c.checkColorScaleArg(pkg, caller, ex.Y)
			return
		}
	case *ast.CallExpr:
		if tv, ok := pkg.TypesInfo.Types[ex.Fun]; ok && tv.IsType() && len(ex.Args) == 1 && isFloatType(tv.Type) {
			inner := ex.Args[0]
			innerType := pkg.TypesInfo.TypeOf(inner)
			if innerType != nil {
				if isFloatType(innerType) {
					c.checkColorScaleArg(pkg, caller, inner)
					return
				}
				if b, isBasic := innerType.Underlying().(*types.Basic); isBasic && (b.Info()&types.IsInteger) != 0 {
					c.checkExprTree(pkg, caller, inner, false)
					return
				}
			}
		}
	}
	c.addDiag(pkg.Fset, arg.Pos(), CHB051, "ColorScale.Scale arguments must be constant floats or float32(intExpr) arithmetic expressions")
}

func isKnownNonAssetDirective(name string) bool {
	switch name {
	case "rodata", "align", "overlay", "overlay_exempt", "asm",
		"title", "overseas_title", "copyright", "serial", "region", "sram":
		return true
	default:
		return false
	}
}

func (c *checkerState) scanEbitenEmbedDirectives(pkg *packages.Package, decl *ast.GenDecl, vs *ast.ValueSpec, dirs varDirectives) {
	if vs == nil {
		return
	}
	var embedPatterns []string
	var assetSpec bake.DirectiveSpec
	var hasAssetSpec bool
	var assetPos token.Pos

	scanGroup := func(cg *ast.CommentGroup) {
		if cg == nil {
			return
		}
		for _, comment := range cg.List {
			if strings.HasPrefix(comment.Text, "//go:embed") {
				rest := strings.TrimPrefix(comment.Text, "//go:embed")
				if rest == "" || rest[0] == ' ' || rest[0] == '\t' {
					pats, err := splitEmbedPatternsChecker(rest)
					if err != nil {
						c.addDiag(pkg.Fset, comment.Pos(), CHB053, err.Error())
					} else {
						embedPatterns = append(embedPatterns, pats...)
					}
				}
			}
			spec, found, err := bake.ParseAssetDirective(comment.Text)
			if err != nil {
				c.addDiag(pkg.Fset, comment.Pos(), CHB052, err.Error())
				continue
			}
			if found {
				if hasAssetSpec {
					c.addDiag(pkg.Fset, comment.Pos(), CHB052, "multiple //chibiten asset directives on the same variable")
					continue
				}
				hasAssetSpec = true
				assetSpec = spec
				assetPos = comment.Pos()
				continue
			}
			if name, _, ok := parseChibitenDirective(comment.Text); ok && dirs.hasEmbed && !isKnownNonAssetDirective(name) {
				c.addDiag(pkg.Fset, comment.Pos(), CHB052, fmt.Sprintf("unknown //chibiten:%s asset directive", name))
			}
		}
	}

	if decl != nil && len(decl.Specs) == 1 {
		scanGroup(decl.Doc)
	}
	scanGroup(vs.Doc)
	scanGroup(vs.Comment)

	srcFile := pkg.Fset.Position(vs.Pos()).Filename

	if dirs.hasEmbed && len(embedPatterns) > 0 && len(vs.Names) == 1 && len(vs.Values) == 0 {
		if v, ok := pkg.TypesInfo.Defs[vs.Names[0]].(*types.Var); ok {
			if path, err := resolveEmbedSingleFile(srcFile, embedPatterns); err == nil {
				if info, statErr := os.Stat(path); statErr == nil {
					if c.embedFileSizes == nil {
						c.embedFileSizes = make(map[*types.Var]uint64)
					}
					c.embedFileSizes[v] = uint64(info.Size())
				}
			}
		}
	}

	if !hasAssetSpec {
		return
	}

	if !dirs.hasEmbed || len(vs.Names) != 1 || len(vs.Values) != 0 {
		c.addDiag(pkg.Fset, assetPos, CHB052, "//chibiten asset directive must annotate a single uninitialized //go:embed variable")
		return
	}
	obj := pkg.TypesInfo.Defs[vs.Names[0]]
	v, ok := obj.(*types.Var)
	if !ok || !isAllowedEmbedType(v.Type()) {
		c.addDiag(pkg.Fset, assetPos, CHB052, "//chibiten asset directive variable must have type []byte, string, or [N]byte")
		return
	}

	filePath, err := resolveEmbedSingleFile(srcFile, embedPatterns)
	if err != nil {
		c.addDiag(pkg.Fset, assetPos, CHB053, fmt.Sprintf("//go:embed asset for %s: %v", v.Name(), err))
		return
	}

	c.directiveAssets = append(c.directiveAssets, directiveAssetEntry{
		v:    v,
		pos:  assetPos,
		fset: pkg.Fset,
		input: bake.DirectiveAssetInput{
			VarName:  pkg.PkgPath + "." + v.Name(),
			FilePath: filePath,
			Spec:     assetSpec,
		},
	})
}

func (c *checkerState) bakeDirectiveAssets() {
	if len(c.directiveAssets) == 0 {
		return
	}
	inputs := make([]bake.DirectiveAssetInput, len(c.directiveAssets))
	for i, entry := range c.directiveAssets {
		inputs[i] = entry.input
	}
	set, err := bake.BakeDirectiveAssets(inputs, int(md.MaxVRAMTiles))
	if err != nil {
		code := classifyDirectiveBakeError(err)
		entry := c.directiveAssets[0]
		errMsg := err.Error()
		for _, candidate := range c.directiveAssets {
			if strings.Contains(errMsg, candidate.input.VarName) {
				entry = candidate
				break
			}
		}
		c.addDiag(entry.fset, entry.pos, code, errMsg)
		return
	}
	c.res.DirectiveBake = set
}

func classifyDirectiveBakeError(err error) Code {
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "multiple plane") ||
		strings.Contains(msg, "exceeds 15 opaque") ||
		strings.Contains(msg, "palette") ||
		strings.Contains(msg, "cram"):
		return CHB054
	case strings.Contains(msg, "tile pool") ||
		strings.Contains(msg, "maxtiles") ||
		strings.Contains(msg, "vram"):
		return CHB055
	case strings.Contains(msg, "decode png") ||
		strings.Contains(msg, "wav") ||
		strings.Contains(msg, "xgc") ||
		strings.Contains(msg, "vgm") ||
		strings.Contains(msg, "read asset") ||
		strings.Contains(msg, "dimensions") ||
		strings.Contains(msg, "divisible") ||
		strings.Contains(msg, "unsupported format"):
		return CHB053
	default:
		return CHB052
	}
}

func splitEmbedPatternsChecker(s string) ([]string, error) {
	var pats []string
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			break
		}
		if s[i] == '"' || s[i] == '`' {
			quote := s[i]
			start := i
			i++
			for i < len(s) && s[i] != quote {
				if quote == '"' && s[i] == '\\' && i+1 < len(s) {
					i++
				}
				i++
			}
			if i >= len(s) {
				return nil, fmt.Errorf("unterminated quoted //go:embed pattern")
			}
			i++
			unq, err := strconv.Unquote(s[start:i])
			if err != nil {
				return nil, fmt.Errorf("invalid //go:embed pattern %s: %w", s[start:i], err)
			}
			pats = append(pats, unq)
		} else {
			start := i
			for i < len(s) && s[i] != ' ' && s[i] != '\t' {
				i++
			}
			pats = append(pats, s[start:i])
		}
	}
	return pats, nil
}

func resolveEmbedSingleFile(srcFile string, patterns []string) (string, error) {
	if srcFile == "" {
		return "", fmt.Errorf("missing source file path for //go:embed")
	}
	if len(patterns) == 0 {
		return "", fmt.Errorf("//go:embed requires a file pattern")
	}
	pkgDir := filepath.Dir(srcFile)
	seen := make(map[string]bool)
	var files []string
	for _, pat := range patterns {
		if pat == "" || strings.HasPrefix(pat, "/") || strings.Contains(pat, "..") {
			return "", fmt.Errorf("invalid //go:embed pattern %q", pat)
		}
		cleanPat := filepath.Clean(filepath.FromSlash(pat))
		if filepath.IsAbs(cleanPat) || strings.HasPrefix(cleanPat, "..") {
			return "", fmt.Errorf("invalid //go:embed pattern %q", pat)
		}
		fullPat := filepath.Join(pkgDir, cleanPat)
		matches, err := filepath.Glob(fullPat)
		if err != nil {
			return "", fmt.Errorf("glob %q: %w", pat, err)
		}
		if len(matches) == 0 {
			return "", fmt.Errorf("pattern %q matched no files in %s", pat, pkgDir)
		}
		for _, m := range matches {
			info, err := os.Stat(m)
			if err != nil {
				return "", fmt.Errorf("stat %q: %w", m, err)
			}
			if info.IsDir() {
				return "", fmt.Errorf("pattern %q matched directory %q (single file required)", pat, m)
			}
			if !seen[m] {
				seen[m] = true
				files = append(files, m)
			}
		}
	}
	if len(files) != 1 {
		return "", fmt.Errorf("expected exactly 1 embedded file, matched %d", len(files))
	}
	return files[0], nil
}
