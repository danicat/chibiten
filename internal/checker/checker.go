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

// Package checker implements Strict Hardware Go v1 static validation
// (CHB diagnostics) over Go packages loaded under the chibiten_md build tag.
package checker

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"math"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/internal/analysis"
	"github.com/danicat/chibiten/internal/bake"
)

// Code identifies a Strict Hardware Go diagnostic rule from Spec 01.
type Code string

const (
	CHB001 Code = "CHB001" // Disallowed package import
	CHB002 Code = "CHB002" // Disallowed concurrency construct (go, chan, <-, select)
	CHB003 Code = "CHB003" // Disallowed container or dynamic allocation (map, make, new, append, delete)
	CHB004 Code = "CHB004" // Disallowed runtime float/complex or 64-bit integer
	CHB005 Code = "CHB005" // Disallowed closure capturing outer variables
	CHB006 Code = "CHB006" // Disallowed defer or recover
	CHB007 Code = "CHB007" // Disallowed runtime string concatenation or heap-allocating conversion
	CHB020 Code = "CHB020" // Non-constant argument passed to fixed.FromFloat or fixed.FromFloat16
	CHB021 Code = "CHB021" // Package global initializer with disallowed side effects
	CHB030 Code = "CHB030" // Address of local variable escapes stack frame
	CHB031 Code = "CHB031" // Direct or mutual recursion detected in static call graph
	CHB032 Code = "CHB032" // Estimated static WRAM footprint exceeds target hardware budget
	CHB040 Code = "CHB040" // Disallowed any/interface{}, type assertion, or ambiguous interface implementation
)

// DefaultMDWRAMBudget is Mega Drive's 64 KB WRAM minus the 4-byte vblank_count
// reserved at 0x00FF0000..0x00FF0003.
const DefaultMDWRAMBudget uint32 = 65536 - 4

// Sega CD memory budget defaults for checker.Config.WRAMBudget.
const (
	// DefaultSegaCDWordRAM2MBudget is the 256 KB 2M Word RAM window ($200000-$23FFFF).
	DefaultSegaCDWordRAM2MBudget uint32 = 256 * 1024
	// DefaultSegaCDSubPRGRAMBudget is the usable 512 KB Sub-CPU PRG RAM above the
	// 24 KB Sega CD BIOS work area ($000000-$005FFF).
	DefaultSegaCDSubPRGRAMBudget uint32 = 512*1024 - 0x6000
)

// Diagnostic describes a single Strict Hardware Go validation failure.
type Diagnostic struct {
	Code    Code
	Pos     token.Position
	Message string
}

// Error formats the diagnostic in standard Go file:line:col style.
func (d Diagnostic) Error() string {
	return fmt.Sprintf("%s:%d:%d: [%s] %s", d.Pos.Filename, d.Pos.Line, d.Pos.Column, d.Code, d.Message)
}

// Config configures package loading and Strict Hardware Go checking.
type Config struct {
	Dir        string
	BuildFlags []string
	WRAMBudget uint32
}

// Result holds loaded packages, diagnostics, devirtualization bindings, and call graph data.
type Result struct {
	Packages         []*packages.Package
	Diagnostics      []Diagnostic
	ImplMap          map[*types.Interface][]ifaceImpl
	CallGraph        map[*types.Func][]callEdge
	EstWRAMBytes     uint32
	ROMMetadata      ROMMetadata
	RodataVars       map[*types.Var]bool
	OverlayVars      map[*types.Var]OverlaySpec
	AsmFuncs         map[*types.Func]bool
	WRAMProfile      WRAMProfile
	UsesEbitenSubset bool
	DirectiveBake    *bake.DirectiveBakeSet
	HWProfile        HWProfile
}

// WRAMProfile summarizes estimated static WRAM and stack consumption across
// segments, overlay groups, individual globals, and address-spill warnings.
type WRAMProfile struct {
	StaticDataBytes   uint32
	StaticBSSBytes    uint32
	OverlaySavedBytes uint32
	EstStackBytes     uint32
	EstTotalBytes     uint32
	BudgetBytes       uint32
	Symbols           []WRAMSymbol
	SpillWarnings     []WRAMSpillWarning
	TopStackFrames    []StackFrameProfile
	MaxStackPath      []string
}

// StackFrameProfile reports the estimated stack frame cost of a single reachable function.
type StackFrameProfile struct {
	Pkg        string
	Name       string
	SelfBytes  uint32
	TotalBytes uint32
	Pos        token.Position
}

// WRAMSymbol describes a single package-level variable consuming WRAM.
type WRAMSymbol struct {
	Pkg               string
	Name              string
	Bytes             uint32
	Segment           string
	OverlayGroup      string
	OverlaySlot       string
	SpilledFromRodata bool
	Pos               token.Position
}

// WRAMSpillWarning reports a large statically initialized global that spilled
// from ROM (.rodata) into WRAM (.data) solely because its address was taken.
type WRAMSpillWarning struct {
	Pkg     string
	Name    string
	Bytes   uint32
	Pos     token.Position
	AddrPos token.Position
}

type ifaceImpl struct {
	Concrete types.Type
	Pos      token.Position
}

type callEdge struct {
	Callee *types.Func
	Pos    token.Position
}

// HasErrors reports whether any diagnostic failed.
func (r *Result) HasErrors() bool {
	return r != nil && len(r.Diagnostics) > 0
}

// Err returns a combined error when Diagnostics is non-empty, or nil otherwise.
func (r *Result) Err() error {
	if !r.HasErrors() {
		return nil
	}
	var sb strings.Builder
	for i, d := range r.Diagnostics {
		if i > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(d.Error())
	}
	return fmt.Errorf("%s", sb.String())
}

// LoadAndCheck loads Go packages matching patterns under -tags=chibiten_md and
// enforces Strict Hardware Go v1 rules.
func LoadAndCheck(cfg Config, patterns ...string) (*Result, error) {
	if len(patterns) == 0 {
		return nil, fmt.Errorf("checker: at least one package pattern is required")
	}
	flags := cfg.BuildFlags
	if len(flags) == 0 {
		flags = []string{"-tags=chibiten_md,chibiten_console,chibiten_target_md,chibiten_cpu_m68k"}
	}
	loadCfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedTypes | packages.NeedTypesInfo | packages.NeedDeps |
			packages.NeedImports | packages.NeedModule,
		Dir:        cfg.Dir,
		BuildFlags: flags,
	}
	roots, err := packages.Load(loadCfg, patterns...)
	if err != nil {
		return nil, fmt.Errorf("checker: failed to load packages: %w", err)
	}
	if len(roots) == 0 {
		return nil, fmt.Errorf("checker: no packages matched %v", patterns)
	}
	if err := collectLoadErrors(roots); err != nil {
		return nil, err
	}
	return CheckPackages(cfg, roots)
}

func collectLoadErrors(roots []*packages.Package) error {
	var errs []string
	packages.Visit(roots, nil, func(p *packages.Package) {
		for _, e := range p.Errors {
			errs = append(errs, fmt.Sprintf("%s: %s", p.PkgPath, e.Error()))
		}
	})
	if len(errs) > 0 {
		return fmt.Errorf("checker: package load/type errors:\n%s", strings.Join(errs, "\n"))
	}
	return nil
}

// CheckPackages validates an already-loaded package graph and returns Result plus
// Result.Err() if any Strict Hardware Go rule was violated.
func CheckPackages(cfg Config, roots []*packages.Package) (*Result, error) {
	if err := collectLoadErrors(roots); err != nil {
		return nil, err
	}
	budget := cfg.WRAMBudget
	if budget == 0 {
		budget = DefaultMDWRAMBudget
	}

	var allPkgs []*packages.Package
	seen := make(map[string]bool)
	var mainModPath string
	for _, r := range roots {
		if r.Module != nil && r.Module.Main {
			mainModPath = r.Module.Path
			break
		}
	}

	packages.Visit(roots, func(p *packages.Package) bool {
		if p == nil || seen[p.PkgPath] {
			return false
		}
		seen[p.PkgPath] = true
		if isStdlibPkg(p) || isEbitenIntrinsicPkg(p.PkgPath) {
			return false
		}
		allPkgs = append(allPkgs, p)
		return true
	}, nil)

	chk := &checkerState{
		mainModPath:           mainModPath,
		wramBudget:            budget,
		errorType:             types.Universe.Lookup("error").Type(),
		embedVars:             make(map[*types.Var]bool),
		embedFileSizes:        make(map[*types.Var]uint64),
		writtenVars:           make(map[*types.Var]bool),
		directWrittenVars:     make(map[*types.Var]bool),
		directWritePos:        make(map[*types.Var]token.Position),
		addrTakenVars:         make(map[*types.Var]bool),
		addrTakenPos:          make(map[*types.Var]token.Position),
		addrTakenOnlyVars:     make(map[*types.Var]bool),
		unsafeAddrPos:         make(map[*types.Var]token.Position),
		staticInitVars:        make(map[*types.Var]bool),
		hasInitExprVars:       make(map[*types.Var]bool),
		nonZeroInitVars:       make(map[*types.Var]bool),
		varInitExprs:          make(map[*types.Var]varInitEntry),
		overlayExemptFuncs:    make(map[*types.Func]bool),
		funcASTs:              make(map[*types.Func]funcASTEntry),
		paramReadOnlyMemo:     make(map[paramKey]bool),
		paramReadOnlyVisiting: make(map[paramKey]bool),
		directCallFunNodes:    make(map[ast.Expr]bool),
		referencedFuncs:       make(map[*types.Func][]types.Type),
		roMapVars:             make(map[*types.Var]bool),
		foldedInitLoops:       make(map[ast.Node]bool),
		foldedInitVars:        make(map[*types.Var]bool),
		res: &Result{
			Packages:    allPkgs,
			ImplMap:     make(map[*types.Interface][]ifaceImpl),
			CallGraph:   make(map[*types.Func][]callEdge),
			RodataVars:  make(map[*types.Var]bool),
			OverlayVars: make(map[*types.Var]OverlaySpec),
			AsmFuncs:    make(map[*types.Func]bool),
		},
	}

	headerState := &headerDirectiveState{}
	for _, pkg := range allPkgs {
		chk.scanMainPackageHeaderDirectives(pkg, headerState)
		chk.indexPkgFuncs(pkg)
	}

	for _, pkg := range allPkgs {
		chk.checkPkg(pkg)
	}

	chk.resolveIndirectCallGraph()
	chk.checkInterfaceAmbiguity()
	chk.checkRecursion()
	chk.checkROMapMutations(allPkgs)
	chk.analyzeGlobalMutabilityAndInits(allPkgs)
	chk.checkRodataDirectives(allPkgs)
	chk.checkOverlayFunctionConflicts(allPkgs)
	chk.bakeDirectiveAssets()
	chk.checkWRAMBudget(allPkgs)
	chk.populateHWProfile(allPkgs)

	sort.SliceStable(chk.res.Diagnostics, func(i, j int) bool {
		a, b := chk.res.Diagnostics[i].Pos, chk.res.Diagnostics[j].Pos
		if a.Filename != b.Filename {
			return a.Filename < b.Filename
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Column != b.Column {
			return a.Column < b.Column
		}
		return chk.res.Diagnostics[i].Code < chk.res.Diagnostics[j].Code
	})

	return chk.res, chk.res.Err()
}

func isStdlibPkg(p *packages.Package) bool {
	if p.PkgPath == "unsafe" || p.PkgPath == "C" {
		return true
	}
	if p.Module != nil {
		return false
	}
	firstSeg := p.PkgPath
	if idx := strings.IndexByte(firstSeg, '/'); idx >= 0 {
		firstSeg = firstSeg[:idx]
	}
	return !strings.ContainsRune(firstSeg, '.')
}

func isHALOrEnginePkg(pkgPath string) bool {
	return pkgPath == "github.com/danicat/chibiten" ||
		pkgPath == "github.com/danicat/chibiten/audio" ||
		pkgPath == "github.com/danicat/chibiten/hw/z80" ||
		strings.HasSuffix(pkgPath, "/chibiten/hw/z80") ||
		pkgPath == "github.com/danicat/chibiten/hw/md" ||
		strings.HasSuffix(pkgPath, "/chibiten/hw/md") ||
		pkgPath == "github.com/danicat/chibiten/hw/mcd" ||
		strings.HasSuffix(pkgPath, "/chibiten/hw/mcd") ||
		pkgPath == "github.com/danicat/chibiten/disc" ||
		pkgPath == "github.com/danicat/chibiten/input" ||
		pkgPath == "github.com/danicat/chibiten/segacd" ||
		strings.HasSuffix(pkgPath, "/chibiten/segacd") ||
		pkgPath == "github.com/danicat/chibiten/s32x" ||
		strings.HasSuffix(pkgPath, "/chibiten/s32x") ||
		pkgPath == "github.com/danicat/chibiten/sram" ||
		pkgPath == "github.com/danicat/chibiten/compress" ||
		pkgPath == "github.com/danicat/chibiten/internal/engine" ||
		pkgPath == "github.com/danicat/chibiten/internal/ebitenrt" ||
		pkgPath == "github.com/danicat/chibiten/internal/hal" ||
		strings.HasPrefix(pkgPath, "github.com/danicat/chibiten/internal/hal/") ||
		strings.Contains(pkgPath, "/internal/hal/") ||
		pkgPath == "github.com/danicat/chibiten/internal/host/ebiten"
}

func isZ80Pkg(pkgPath string) bool {
	return pkgPath == "github.com/danicat/chibiten/hw/z80" || strings.HasSuffix(pkgPath, "/chibiten/hw/z80")
}

func isFixedPkg(pkgPath string) bool {
	return pkgPath == "github.com/danicat/chibiten/fixed" || strings.HasSuffix(pkgPath, "/fixed")
}

func isRegPkg(pkgPath string) bool {
	return pkgPath == "github.com/danicat/chibiten/internal/hal/reg" || strings.HasSuffix(pkgPath, "/internal/hal/reg")
}

type funcASTEntry struct {
	pkg  *packages.Package
	decl *ast.FuncDecl
}

type varInitEntry struct {
	pkg  *packages.Package
	expr ast.Expr
}

type paramKey struct {
	fn       *types.Func
	paramIdx int // -1 for receiver, 0..N-1 for parameter
}

type pendingIndirectCall struct {
	caller *types.Func
	sig    *types.Signature
	pos    token.Position
}

type pendingIfaceCall struct {
	pkg        *packages.Package
	caller     *types.Func
	iface      *types.Interface
	methodName string
	pos        token.Position
}

type checkerState struct {
	mainModPath           string
	wramBudget            uint32
	errorType             types.Type
	embedVars             map[*types.Var]bool
	writtenVars           map[*types.Var]bool
	directWrittenVars     map[*types.Var]bool
	directWritePos        map[*types.Var]token.Position
	addrTakenVars         map[*types.Var]bool
	addrTakenPos          map[*types.Var]token.Position
	addrTakenOnlyVars     map[*types.Var]bool
	unsafeAddrPos         map[*types.Var]token.Position
	staticInitVars        map[*types.Var]bool
	hasInitExprVars       map[*types.Var]bool
	nonZeroInitVars       map[*types.Var]bool
	varInitExprs          map[*types.Var]varInitEntry
	overlayExemptFuncs    map[*types.Func]bool
	funcASTs              map[*types.Func]funcASTEntry
	paramReadOnlyMemo     map[paramKey]bool
	paramReadOnlyVisiting map[paramKey]bool
	ro                    *analysis.ROAnalyzer
	directCallFunNodes    map[ast.Expr]bool
	referencedFuncs       map[*types.Func][]types.Type
	pendingIndirectCalls  []pendingIndirectCall
	pendingIfaceCalls     []pendingIfaceCall
	curInitVar            *types.Var
	containerAllocs       []containerAlloc
	roMapVars             map[*types.Var]bool
	foldedInitLoops       map[ast.Node]bool
	foldedInitVars        map[*types.Var]bool
	directiveAssets       []directiveAssetEntry
	embedFileSizes        map[*types.Var]uint64
	ebitenGameImpls       []types.Type
	usesEbitenRunGame     bool
	res                   *Result
}

func (c *checkerState) addDiag(fset *token.FileSet, pos token.Pos, code Code, msg string) {
	p := fset.Position(pos)
	for _, existing := range c.res.Diagnostics {
		if existing.Code == code && existing.Pos.Filename == p.Filename && existing.Pos.Line == p.Line && existing.Pos.Column == p.Column && existing.Message == msg {
			return
		}
	}
	c.res.Diagnostics = append(c.res.Diagnostics, Diagnostic{
		Code:    code,
		Pos:     p,
		Message: msg,
	})
}

func (c *checkerState) checkPkg(pkg *packages.Package) {
	if pkg.Types == nil || pkg.TypesInfo == nil || pkg.Fset == nil {
		return
	}
	if isEbitenIntrinsicPkg(pkg.PkgPath) {
		return
	}
	c.checkImports(pkg)
	for _, file := range pkg.Syntax {
		c.checkFile(pkg, file)
	}
}

func (c *checkerState) checkImports(pkg *packages.Package) {
	for _, file := range pkg.Syntax {
		for _, imp := range file.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			if path == "C" {
				c.addDiag(pkg.Fset, imp.Pos(), CHB001, `cgo import "C" is disallowed in Strict Hardware Go`)
				continue
			}
			if path == "unsafe" {
				if !isHALOrEnginePkg(pkg.PkgPath) {
					c.addDiag(pkg.Fset, imp.Pos(), CHB001, `import "unsafe" is restricted to chibiten/internal/hal and chibiten engine packages`)
				}
				continue
			}
			if path == "embed" {
				if (imp.Name != nil && imp.Name.Name == "_") || fileHasGoEmbed(file) {
					continue
				}
				c.addDiag(pkg.Fset, imp.Pos(), CHB001, `import "embed" requires blank import (_ "embed") or //go:embed directives`)
				continue
			}
			if path == "math" {
				continue
			}
			if c.checkEbitenImport(pkg, imp, path) {
				continue
			}
			imported, ok := pkg.Imports[path]
			if !ok {
				continue
			}
			if isStdlibPkg(imported) {
				c.addDiag(pkg.Fset, imp.Pos(), CHB001, fmt.Sprintf("standard library import %q is disallowed in Strict Hardware Go", path))
				continue
			}
			// Reject external third-party dependencies outside chibiten and the root module.
			if imported.Module != nil && !imported.Module.Main && imported.PkgPath != "github.com/danicat/chibiten" && !strings.HasPrefix(imported.PkgPath, "github.com/danicat/chibiten/") {
				if c.mainModPath == "" || !strings.HasPrefix(imported.PkgPath, c.mainModPath+"/") {
					c.addDiag(pkg.Fset, imp.Pos(), CHB001, fmt.Sprintf("external package import %q is disallowed in Strict Hardware Go", path))
				}
			}
		}
	}
}

func (c *checkerState) checkFile(pkg *packages.Package, file *ast.File) {
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			c.checkGenDecl(pkg, d)
		case *ast.FuncDecl:
			c.checkFuncDecl(pkg, d)
		}
	}
}

func (c *checkerState) checkGenDecl(pkg *packages.Package, decl *ast.GenDecl) {
	if decl.Tok == token.CONST {
		// Compile-time constants (including untyped/float constants for fixed.FromFloat)
		// are allowed unless they introduce forbidden types like chan/map/any.
		for _, spec := range decl.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			if vs.Type != nil {
				c.checkTypeExpr(pkg, vs.Type, true)
			}
		}
		return
	}

	if decl.Tok == token.TYPE {
		for _, spec := range decl.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			c.checkTypeExpr(pkg, ts.Type, false)
			if obj := pkg.TypesInfo.Defs[ts.Name]; obj != nil {
				c.checkRuntimeType(pkg.Fset, ts.Pos(), obj.Type(), false)
			}
		}
		return
	}

	if decl.Tok == token.VAR {
		for _, spec := range decl.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			dirs := scanVarDirectives(decl, vs)
			if dirs.alignErr != "" {
				c.addDiag(pkg.Fset, vs.Pos(), CHB021, dirs.alignErr)
			}
			if dirs.rodataErr != "" {
				c.addDiag(pkg.Fset, vs.Pos(), CHB021, dirs.rodataErr)
			}
			if dirs.overlayErr != "" {
				c.addDiag(pkg.Fset, vs.Pos(), CHB042, dirs.overlayErr)
			}
			for i, name := range vs.Names {
				if obj := pkg.TypesInfo.Defs[name]; obj != nil {
					c.checkRuntimeType(pkg.Fset, name.Pos(), obj.Type(), false)
					v, isVar := obj.(*types.Var)
					if isVar && len(vs.Values) > 0 {
						c.hasInitExprVars[v] = true
						if len(vs.Values) != len(vs.Names) || !isZeroInitExpr(pkg, vs.Values[i]) {
							c.nonZeroInitVars[v] = true
						}
						if len(vs.Values) == len(vs.Names) {
							c.varInitExprs[v] = varInitEntry{pkg: pkg, expr: vs.Values[i]}
						}
					}
					if dirs.hasEmbed {
						if isVar {
							c.embedVars[v] = true
						}
						if len(vs.Names) != 1 || len(vs.Values) != 0 {
							c.addDiag(pkg.Fset, name.Pos(), CHB021, "//go:embed must apply to a single uninitialized package-level variable")
						} else if !isAllowedEmbedType(obj.Type()) {
							c.addDiag(pkg.Fset, name.Pos(), CHB003, fmt.Sprintf("//go:embed variable %s must have type string, []byte, or [N]byte (got %s)", name.Name, obj.Type().String()))
						}
					}
					if dirs.hasRodata && isVar {
						c.res.RodataVars[v] = true
					}
					if dirs.hasOverlay {
						if dirs.hasRodata {
							c.addDiag(pkg.Fset, name.Pos(), CHB042, fmt.Sprintf("//chibiten:overlay variable %s cannot be combined with //chibiten:rodata", name.Name))
						}
						if dirs.hasEmbed {
							c.addDiag(pkg.Fset, name.Pos(), CHB042, fmt.Sprintf("//chibiten:overlay variable %s cannot be combined with //go:embed", name.Name))
						}
						if len(vs.Values) > 0 {
							if len(vs.Values) != len(vs.Names) || !isZeroInitExpr(pkg, vs.Values[i]) {
								c.addDiag(pkg.Fset, name.Pos(), CHB042, fmt.Sprintf("//chibiten:overlay variable %s must not have a non-zero initializer", name.Name))
							}
						}
						if isVar {
							c.res.OverlayVars[v] = dirs.overlaySpec
						}
					}
				}
			}
			c.scanEbitenEmbedDirectives(pkg, decl, vs, dirs)
			for i, valExpr := range vs.Values {
				var targetType types.Type
				var targetVar *types.Var
				if i < len(vs.Names) {
					if obj := pkg.TypesInfo.Defs[vs.Names[i]]; obj != nil {
						targetType = obj.Type()
						targetVar, _ = obj.(*types.Var)
					}
				}
				c.checkGlobalInitExpr(pkg, valExpr, targetType)
				prevInitVar := c.curInitVar
				c.curInitVar = targetVar
				c.checkExprTree(pkg, nil, valExpr, false)
				c.curInitVar = prevInitVar
			}
		}
	}
}

func (c *checkerState) checkGlobalInitExpr(pkg *packages.Package, expr ast.Expr, targetType types.Type) {
	if expr == nil {
		return
	}
	if tv, ok := pkg.TypesInfo.Types[expr]; ok && tv.Value != nil {
		return
	}
	c.recordInterfaceAssignment(pkg, expr.Pos(), targetType, pkg.TypesInfo.TypeOf(expr))

	ast.Inspect(expr, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		switch node := n.(type) {
		case *ast.CallExpr:
			if c.isFixedFromFloatCall(pkg, node) != "" {
				return false
			}
			// Check whether the callee is a disallowed runtime side effect at global init.
			fn := c.calledFunc(pkg, node)
			if fn != nil && fn.Pkg() != nil && isRegPkg(fn.Pkg().Path()) {
				c.addDiag(pkg.Fset, node.Pos(), CHB021, "package global initializer cannot perform MMIO register operations")
				return false
			}
		}
		return true
	})
}

func (c *checkerState) checkFuncDecl(pkg *packages.Package, fnDecl *ast.FuncDecl) {
	var fnObj *types.Func
	if fnDecl.Name != nil {
		if obj, ok := pkg.TypesInfo.Defs[fnDecl.Name].(*types.Func); ok {
			fnObj = obj
		}
	}

	// Skip body runtime-float checks inside compiler intrinsic stubs themselves.
	if isIntrinsicBody(pkg.PkgPath, fnDecl) {
		return
	}

	if fnDecl.Type != nil {
		c.checkFuncType(pkg, fnDecl.Type)
	}
	if fnDecl.Body != nil {
		c.checkFuncBody(pkg, fnObj, fnDecl, fnDecl.Body)
	}
}

func (c *checkerState) indexPkgFuncs(pkg *packages.Package) {
	if pkg == nil || pkg.TypesInfo == nil || isEbitenIntrinsicPkg(pkg.PkgPath) {
		return
	}
	for _, file := range pkg.Syntax {
		for _, decl := range file.Decls {
			fnDecl, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			var fnObj *types.Func
			if fnDecl.Name != nil {
				fnObj, _ = pkg.TypesInfo.Defs[fnDecl.Name].(*types.Func)
			}
			isAsm, isOverlayExempt, errMsg, errPos := scanFuncDirectives(fnDecl)
			if errMsg != "" {
				c.addDiag(pkg.Fset, errPos, CHB021, errMsg)
			}
			if fnObj != nil {
				if isAsm {
					c.res.AsmFuncs[fnObj] = true
				}
				if isOverlayExempt {
					c.overlayExemptFuncs[fnObj] = true
				}
				if fnDecl.Body != nil {
					c.funcASTs[fnObj] = funcASTEntry{pkg: pkg, decl: fnDecl}
				}
			}
		}
	}
}

func isIntrinsicBody(pkgPath string, fnDecl *ast.FuncDecl) bool {
	if fnDecl.Name == nil {
		return false
	}
	name := fnDecl.Name.Name
	if isFixedPkg(pkgPath) && (name == "FromFloat" || name == "FromFloat16") {
		return true
	}
	if isRegPkg(pkgPath) {
		switch name {
		case "Read8", "Write8", "Read16", "Write16", "Read32", "Write32",
			"Nop", "DisableInterrupts", "EnableInterrupts", "WaitVBlank",
			"StringDataAddr", "BytesDataAddr", "MakeString", "Asm", "EmitM68k":
			return true
		}
	}
	if isSegaCDPkgPath(pkgPath) && (name == "Run" || name == "RunMain" || name == "RunSub") {
		return true
	}
	return false
}

func (c *checkerState) checkFuncType(pkg *packages.Package, ft *ast.FuncType) {
	checkFieldList := func(fl *ast.FieldList) {
		if fl == nil {
			return
		}
		for _, field := range fl.List {
			c.checkTypeExpr(pkg, field.Type, false)
			for _, name := range field.Names {
				if obj := pkg.TypesInfo.Defs[name]; obj != nil {
					c.checkRuntimeType(pkg.Fset, name.Pos(), obj.Type(), false)
				}
			}
			if len(field.Names) == 0 {
				if t := pkg.TypesInfo.TypeOf(field.Type); t != nil {
					c.checkRuntimeType(pkg.Fset, field.Type.Pos(), t, false)
				}
			}
		}
	}
	checkFieldList(ft.Params)
	checkFieldList(ft.Results)
}

func (c *checkerState) checkTypeExpr(pkg *packages.Package, expr ast.Expr, allowFloat bool) {
	if expr == nil {
		return
	}
	ast.Inspect(expr, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		switch node := n.(type) {
		case *ast.ChanType:
			c.addDiag(pkg.Fset, node.Pos(), CHB002, "channel types are disallowed in Strict Hardware Go v1")
		case *ast.MapType:
			// Validated via checkRuntimeType below so valid map[K]V types pass.
		case *ast.InterfaceType:
			if node.Methods == nil || len(node.Methods.List) == 0 {
				c.addDiag(pkg.Fset, node.Pos(), CHB040, "empty interface (any / interface{}) is disallowed in Strict Hardware Go")
			}
		case *ast.Ident:
			if node.Name == "any" && pkg.TypesInfo.Uses[node] != nil {
				c.addDiag(pkg.Fset, node.Pos(), CHB040, "empty interface (any) is disallowed in Strict Hardware Go")
			}
		}
		return true
	})
	if t := pkg.TypesInfo.TypeOf(expr); t != nil {
		c.checkRuntimeType(pkg.Fset, expr.Pos(), t, allowFloat)
	}
}

func (c *checkerState) checkRuntimeType(fset *token.FileSet, pos token.Pos, t types.Type, allowFloat bool) {
	if t == nil {
		return
	}
	visited := make(map[types.Type]bool)
	var walk func(types.Type)
	walk = func(cur types.Type) {
		if cur == nil || visited[cur] {
			return
		}
		visited[cur] = true

		switch ty := cur.(type) {
		case *types.Basic:
			switch ty.Kind() {
			case types.Float32, types.Float64, types.Complex64, types.Complex128:
				if !allowFloat {
					c.addDiag(fset, pos, CHB004, fmt.Sprintf("runtime floating-point/complex type %s is disallowed (target has no FPU)", ty.Name()))
				}
			case types.Int64, types.Uint64:
				if !allowFloat {
					c.addDiag(fset, pos, CHB004, fmt.Sprintf("runtime 64-bit integer type %s is disallowed in Strict Hardware Go v1", ty.Name()))
				}
			}
		case *types.Chan:
			c.addDiag(fset, pos, CHB002, "channel types are disallowed in Strict Hardware Go v1")
		case *types.Map:
			if msg, ok := validateMapType(ty); !ok {
				c.addDiag(fset, pos, CHB003, msg)
			}
			walk(ty.Key())
			walk(ty.Elem())
		case *types.Interface:
			if ty.NumMethods() == 0 && !types.Identical(ty, c.errorType) {
				c.addDiag(fset, pos, CHB040, "empty interface (any / interface{}) is disallowed in Strict Hardware Go")
			}
		case *types.Named:
			if obj := ty.Obj(); obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "embed" {
				c.addDiag(fset, pos, CHB001, fmt.Sprintf("type embed.%s is disallowed in Strict Hardware Go (use //go:embed with string, []byte, or [N]byte)", obj.Name()))
				return
			}
			if types.Identical(ty, c.errorType) {
				return
			}
			if allowed, owned := isAllowedEbitenNamedType(ty); owned {
				if !allowed {
					c.addDiag(fset, pos, CHB050, fmt.Sprintf("unsupported type %s.%s in Chibiten Ebitengine subset", ty.Obj().Pkg().Path(), ty.Obj().Name()))
				}
				return
			}
			walk(ty.Underlying())
		case *types.Alias:
			if obj := ty.Obj(); obj != nil && obj.Pkg() != nil {
				if allowed, owned := isAllowedEbitenObjType(obj.Pkg().Path(), obj.Name()); owned {
					if !allowed {
						c.addDiag(fset, pos, CHB050, fmt.Sprintf("unsupported type %s.%s in Chibiten Ebitengine subset", obj.Pkg().Path(), obj.Name()))
					}
					return
				}
			}
			walk(ty.Rhs())
		case *types.Pointer:
			walk(ty.Elem())
		case *types.Array:
			walk(ty.Elem())
		case *types.Slice:
			walk(ty.Elem())
		case *types.Struct:
			for i := 0; i < ty.NumFields(); i++ {
				walk(ty.Field(i).Type())
			}
		case *types.Signature:
			if ty.Params() != nil {
				for i := 0; i < ty.Params().Len(); i++ {
					walk(ty.Params().At(i).Type())
				}
			}
			if ty.Results() != nil {
				for i := 0; i < ty.Results().Len(); i++ {
					walk(ty.Results().At(i).Type())
				}
			}
		}
	}
	walk(t)
}

func (c *checkerState) checkFuncBody(pkg *packages.Package, fnObj *types.Func, fnDecl ast.Node, body *ast.BlockStmt) {
	c.checkExprTree(pkg, fnObj, body, false)
	c.checkEscapes(pkg, fnObj, fnDecl, body)
}

func (c *checkerState) checkExprTree(pkg *packages.Package, caller *types.Func, root ast.Node, insideConstArg bool) {
	if root == nil {
		return
	}
	var walk func(ast.Node)
	walk = func(n ast.Node) {
		if n == nil {
			return
		}
		switch node := n.(type) {
		case *ast.GoStmt:
			c.addDiag(pkg.Fset, node.Pos(), CHB002, "go statement is disallowed in Strict Hardware Go v1")
		case *ast.SendStmt:
			c.addDiag(pkg.Fset, node.Pos(), CHB002, "channel send (<-) is disallowed in Strict Hardware Go v1")
		case *ast.SelectStmt:
			c.addDiag(pkg.Fset, node.Pos(), CHB002, "select statement is disallowed in Strict Hardware Go v1")
		case *ast.DeferStmt:
			c.addDiag(pkg.Fset, node.Pos(), CHB006, "defer statement is disallowed in Strict Hardware Go v1")
		case *ast.TypeSwitchStmt:
			c.addDiag(pkg.Fset, node.Pos(), CHB040, "type switch is disallowed in Strict Hardware Go")
		case *ast.TypeAssertExpr:
			if !c.isAllowedEbitenTypeAssert(pkg, node) {
				c.addDiag(pkg.Fset, node.Pos(), CHB040, "type assertion is disallowed in Strict Hardware Go")
			}
		case *ast.ChanType:
			c.addDiag(pkg.Fset, node.Pos(), CHB002, "channel type is disallowed in Strict Hardware Go v1")
		case *ast.MapType:
			if t := pkg.TypesInfo.TypeOf(node); t != nil {
				c.checkRuntimeType(pkg.Fset, node.Pos(), t, false)
			}
		case *ast.ForStmt, *ast.RangeStmt:
			if caller != nil && caller.Name() == "init" {
				if sig, ok := caller.Type().(*types.Signature); ok && sig.Recv() == nil {
					if st, ok := n.(ast.Stmt); ok && c.tryCheckFoldableInitLoop(pkg, st) {
						return
					}
				}
			}
		case *ast.InterfaceType:
			if node.Methods == nil || len(node.Methods.List) == 0 {
				c.addDiag(pkg.Fset, node.Pos(), CHB040, "empty interface (any / interface{}) is disallowed in Strict Hardware Go")
			}
		case *ast.UnaryExpr:
			if node.Op == token.ARROW {
				c.addDiag(pkg.Fset, node.Pos(), CHB002, "channel receive (<-) is disallowed in Strict Hardware Go v1")
			}
		case *ast.BinaryExpr:
			if node.Op == token.ADD {
				if tv, ok := pkg.TypesInfo.Types[node]; ok {
					if b, isBasic := tv.Type.Underlying().(*types.Basic); isBasic && b.Kind() == types.String && tv.Value == nil {
						c.addDiag(pkg.Fset, node.Pos(), CHB007, "runtime string concatenation is disallowed (use compile-time constant strings only)")
					}
				}
			}
		case *ast.ValueSpec:
			for _, name := range node.Names {
				if obj := pkg.TypesInfo.Defs[name]; obj != nil {
					c.checkRuntimeType(pkg.Fset, name.Pos(), obj.Type(), false)
				}
			}
		case *ast.AssignStmt:
			if node.Tok == token.ADD_ASSIGN && len(node.Lhs) == 1 {
				if lhsType := pkg.TypesInfo.TypeOf(node.Lhs[0]); lhsType != nil {
					if b, isBasic := lhsType.Underlying().(*types.Basic); isBasic && b.Kind() == types.String {
						c.addDiag(pkg.Fset, node.TokPos, CHB007, "runtime string concatenation is disallowed (use compile-time constant strings only)")
					}
				}
			}
			for _, lhs := range node.Lhs {
				if node.Tok == token.DEFINE {
					if id, ok := lhs.(*ast.Ident); ok {
						if obj := pkg.TypesInfo.Defs[id]; obj != nil {
							c.checkRuntimeType(pkg.Fset, id.Pos(), obj.Type(), false)
						}
					}
				}
			}
			if len(node.Lhs) > 1 && len(node.Rhs) == 1 {
				if tup, ok := pkg.TypesInfo.TypeOf(node.Rhs[0]).(*types.Tuple); ok {
					for i, lhs := range node.Lhs {
						if i < tup.Len() {
							c.recordInterfaceAssignment(pkg, node.Rhs[0].Pos(), pkg.TypesInfo.TypeOf(lhs), tup.At(i).Type())
						}
					}
					break
				}
			}
			for i, lhs := range node.Lhs {
				if i < len(node.Rhs) {
					c.recordInterfaceAssignment(pkg, node.Rhs[i].Pos(), pkg.TypesInfo.TypeOf(lhs), pkg.TypesInfo.TypeOf(node.Rhs[i]))
				}
			}
		case *ast.ReturnStmt:
			if caller != nil {
				if sig, ok := caller.Type().(*types.Signature); ok && sig.Results() != nil {
					for i, resExpr := range node.Results {
						if i < sig.Results().Len() {
							c.recordInterfaceAssignment(pkg, resExpr.Pos(), sig.Results().At(i).Type(), pkg.TypesInfo.TypeOf(resExpr))
						}
					}
				}
			}
		case *ast.CompositeLit:
			c.checkCompositeLit(pkg, node)
		case *ast.FuncLit:
			c.checkFuncLit(pkg, node)
		case *ast.CallExpr:
			if c.handleCallExpr(pkg, caller, node) {
				return
			}
		case *ast.Ident:
			if !c.directCallFunNodes[node] {
				if fn, ok := pkg.TypesInfo.Uses[node].(*types.Func); ok {
					if sig := pkg.TypesInfo.TypeOf(node); sig != nil {
						c.recordReferencedFunc(fn, sig)
					}
				}
			}
		case *ast.SelectorExpr:
			c.checkEbitenSelectorExpr(pkg, node)
			if !c.directCallFunNodes[node] {
				if sel, ok := pkg.TypesInfo.Selections[node]; ok {
					if fn, ok := sel.Obj().(*types.Func); ok && (sel.Kind() == types.MethodExpr || sel.Kind() == types.MethodVal) {
						if sig := pkg.TypesInfo.TypeOf(node); sig != nil {
							c.recordReferencedFunc(fn, sig)
						}
					}
				} else if fn, ok := pkg.TypesInfo.Uses[node.Sel].(*types.Func); ok {
					if sig := pkg.TypesInfo.TypeOf(node); sig != nil {
						c.recordReferencedFunc(fn, sig)
					}
				}
			}
		}

		// Check runtime non-constant float/complex/int64 expression types unless inside
		// a constant-folded fixed.FromFloat* argument.
		if !insideConstArg {
			if expr, ok := n.(ast.Expr); ok {
				if tv, ok := pkg.TypesInfo.Types[expr]; ok && tv.Value == nil && tv.Type != nil {
					if b, isBasic := tv.Type.Underlying().(*types.Basic); isBasic {
						switch b.Kind() {
						case types.Float32, types.Float64, types.Complex64, types.Complex128:
							c.addDiag(pkg.Fset, expr.Pos(), CHB004, fmt.Sprintf("runtime %s expression is disallowed (target has no FPU)", b.Name()))
						case types.Int64, types.Uint64:
							c.addDiag(pkg.Fset, expr.Pos(), CHB004, fmt.Sprintf("runtime %s expression is disallowed in Strict Hardware Go v1", b.Name()))
						}
					}
				}
			}
		}

		// Recurse into child AST nodes.
		ast.Inspect(n, func(child ast.Node) bool {
			if child == nil || child == n {
				return true
			}
			walk(child)
			return false
		})
	}
	walk(root)
}

func (c *checkerState) checkCompositeLit(pkg *packages.Package, lit *ast.CompositeLit) {
	litType := pkg.TypesInfo.TypeOf(lit)
	if litType == nil {
		return
	}
	if mt, isMap := litType.Underlying().(*types.Map); isMap {
		c.checkMapCompositeLit(pkg, lit, mt)
		return
	}
	st, ok := litType.Underlying().(*types.Struct)
	if !ok {
		return
	}
	for i, elt := range lit.Elts {
		switch e := elt.(type) {
		case *ast.KeyValueExpr:
			if id, ok := e.Key.(*ast.Ident); ok {
				if fieldObj, ok := pkg.TypesInfo.Uses[id]; ok {
					c.recordInterfaceAssignment(pkg, e.Value.Pos(), fieldObj.Type(), pkg.TypesInfo.TypeOf(e.Value))
				}
			}
		default:
			if i < st.NumFields() {
				c.recordInterfaceAssignment(pkg, elt.Pos(), st.Field(i).Type(), pkg.TypesInfo.TypeOf(elt))
			}
		}
	}
}

func (c *checkerState) checkFuncLit(pkg *packages.Package, lit *ast.FuncLit) {
	c.checkFuncType(pkg, lit.Type)
	c.checkEscapes(pkg, nil, lit, lit.Body)
	litStart := lit.Pos()
	litEnd := lit.End()
	reported := make(map[*types.Var]bool)

	ast.Inspect(lit.Body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		obj := pkg.TypesInfo.Uses[id]
		v, ok := obj.(*types.Var)
		if !ok || reported[v] {
			return true
		}
		// Package-level globals are allowed; variables declared inside the FuncLit are allowed.
		if v.Parent() == pkg.Types.Scope() || v.IsField() {
			return true
		}
		if v.Pos() >= litStart && v.Pos() <= litEnd {
			return true
		}
		reported[v] = true
		c.addDiag(pkg.Fset, id.Pos(), CHB005, fmt.Sprintf("closure captures outer variable %q (closures with captured locals are disallowed)", v.Name()))
		return true
	})
}

// handleCallExpr checks builtin calls, fixed.FromFloat*, string conversions,
// call graph edges, and interface parameter bindings. It returns true if children
// were already handled (such as folded fixed.FromFloat constant arguments).
func (c *checkerState) handleCallExpr(pkg *packages.Package, caller *types.Func, call *ast.CallExpr) bool {
	// 1. Check builtins and conversions.
	if funIdent, ok := unwrapParen(call.Fun).(*ast.Ident); ok {
		if obj := pkg.TypesInfo.Uses[funIdent]; obj != nil {
			if builtin, isBuiltin := obj.(*types.Builtin); isBuiltin {
				switch builtin.Name() {
				case "make":
					c.checkMakeCall(pkg, call)
				case "new":
					c.addDiag(pkg.Fset, call.Pos(), CHB003, "dynamic new(...) heap allocation is disallowed in Strict Hardware Go v1")
				case "append":
					// Allowed for fixed-capacity slices (runtime capacity check traps on overflow).
				case "delete":
					// Allowed for mutable maps (RO map mutations are rejected in checkROMapMutations).
				case "recover":
					c.addDiag(pkg.Fset, call.Pos(), CHB006, "recover() is disallowed in Strict Hardware Go v1")
				}
				return false
			}
		}
	}

	// Check runtime string / []byte / []rune conversions:
	// string(runtimeBytes), string(runtimeInt), []byte(runtimeStr), []rune(str).
	if tv, ok := pkg.TypesInfo.Types[call.Fun]; ok && tv.IsType() && len(call.Args) == 1 {
		target := tv.Type.Underlying()
		argTV := pkg.TypesInfo.Types[call.Args[0]]
		if b, ok := target.(*types.Basic); ok && b.Kind() == types.String && argTV.Value == nil {
			if argTV.Type != nil {
				switch at := argTV.Type.Underlying().(type) {
				case *types.Slice:
					c.addDiag(pkg.Fset, call.Pos(), CHB007, "runtime []byte-to-string conversion allocates on heap and is disallowed")
				case *types.Basic:
					if at.Info()&types.IsInteger != 0 {
						c.addDiag(pkg.Fset, call.Pos(), CHB007, "runtime integer-to-string conversion allocates on heap and is disallowed")
					}
				}
			}
		}
		if sl, ok := target.(*types.Slice); ok && argTV.Type != nil {
			if argB, ok := argTV.Type.Underlying().(*types.Basic); ok && argB.Kind() == types.String {
				if elemB, ok := sl.Elem().Underlying().(*types.Basic); ok {
					switch elemB.Kind() {
					case types.Byte:
						if argTV.Value == nil {
							c.addDiag(pkg.Fset, call.Pos(), CHB007, "runtime string-to-[]byte conversion allocates on heap and is disallowed")
						}
					case types.Rune:
						c.addDiag(pkg.Fset, call.Pos(), CHB007, "string-to-[]rune conversion allocates on heap and is disallowed")
					}
				}
			}
		}
		if c.checkConstFloatIntCast(pkg, call) {
			return true
		}
		return false
	}

	// 2. Check fixed.FromFloat / fixed.FromFloat16 constant folding intrinsic.
	if kind := c.isFixedFromFloatCall(pkg, call); kind != "" {
		if len(call.Args) != 1 {
			c.addDiag(pkg.Fset, call.Pos(), CHB020, fmt.Sprintf("fixed.%s expects 1 argument", kind))
			return true
		}
		arg := call.Args[0]
		val, okF, reason := c.evalConstFloat64(pkg, arg, nil)
		if !okF {
			msg := fmt.Sprintf("non-constant argument passed to fixed.%s (must fold at compile time)", kind)
			if reason != "" {
				msg = fmt.Sprintf("invalid argument passed to fixed.%s: %s", kind, reason)
			}
			c.addDiag(pkg.Fset, arg.Pos(), CHB020, msg)
			return false
		}
		if kind == "FromFloat" {
			scaled := math.Round(val * 65536.0)
			if scaled < math.MinInt32 || scaled > math.MaxInt32 {
				c.addDiag(pkg.Fset, arg.Pos(), CHB020, fmt.Sprintf("constant %g overflows Q16_16 range in fixed.FromFloat", val))
			}
		} else {
			scaled := math.Round(val * 256.0)
			if scaled < math.MinInt16 || scaled > math.MaxInt16 {
				c.addDiag(pkg.Fset, arg.Pos(), CHB020, fmt.Sprintf("constant %g overflows Q8_8 range in fixed.FromFloat16", val))
			}
		}
		return true
	}

	if c.checkEbitenCallExpr(pkg, caller, call) {
		return true
	}

	// 3. Check reg.Asm / reg.EmitM68k intrinsics, interface parameter assignments, and call graph edges.
	callee := c.calledFunc(pkg, call)
	if callee != nil {
		c.directCallFunNodes[unwrapParen(call.Fun)] = true
		if callee.Pkg() != nil && isRegPkg(callee.Pkg().Path()) {
			switch callee.Name() {
			case "Asm":
				c.checkRegAsmCall(pkg, caller, call)
			case "EmitM68k":
				c.checkRegEmitM68kCall(pkg, caller, call)
			}
		}
		if callee.Pkg() != nil && isZ80Pkg(callee.Pkg().Path()) && callee.Name() == "Launch" {
			c.checkZ80LaunchCall(pkg, call)
		}
		isSegaCDRun := callee.Pkg() != nil && isSegaCDPkgPath(callee.Pkg().Path()) &&
			(callee.Name() == "RunMain" || callee.Name() == "RunSub")
		if isSegaCDRun {
			c.checkSegaCDRunCall(pkg, caller, call, callee)
		}
		isS32XRun := callee.Pkg() != nil && isS32XPkgPath(callee.Pkg().Path()) &&
			(callee.Name() == "RunMain" || callee.Name() == "RunMaster" || callee.Name() == "RunSlave")
		if isS32XRun {
			c.checkS32XRunCall(pkg, caller, call, callee)
		}
		c.checkS32XCoherencyCall(pkg, call, callee)
		if caller != nil {
			c.res.CallGraph[caller] = append(c.res.CallGraph[caller], callEdge{
				Callee: callee,
				Pos:    pkg.Fset.Position(call.Pos()),
			})
		}
		if !isSegaCDRun && !isS32XRun {
			if sig, ok := callee.Type().(*types.Signature); ok && sig.Params() != nil {
				for i, arg := range call.Args {
					if i < sig.Params().Len() {
						c.recordInterfaceAssignment(pkg, arg.Pos(), sig.Params().At(i).Type(), pkg.TypesInfo.TypeOf(arg))
					}
				}
			}
		}
	} else if caller != nil {
		c.recordIndirectCall(pkg, caller, call)
	}
	return false
}

func (c *checkerState) checkZ80LaunchCall(pkg *packages.Package, call *ast.CallExpr) {
	if len(call.Args) != 1 || call.Ellipsis.IsValid() {
		c.addDiag(pkg.Fset, call.Pos(), CHB021, "z80.Launch expects 1 static package-level func() argument")
		return
	}
	arg := unwrapParen(call.Args[0])
	var fn *types.Func
	switch ex := arg.(type) {
	case *ast.Ident:
		fn, _ = pkg.TypesInfo.Uses[ex].(*types.Func)
	case *ast.SelectorExpr:
		if pkg.TypesInfo.Selections[ex] == nil {
			fn, _ = pkg.TypesInfo.Uses[ex.Sel].(*types.Func)
		}
	}
	if fn == nil {
		c.addDiag(pkg.Fset, arg.Pos(), CHB021, "z80.Launch requires a statically known package-level function (no closures, method values, or function variables)")
		return
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() != nil || (sig.Params() != nil && sig.Params().Len() != 0) || (sig.Results() != nil && sig.Results().Len() != 0) {
		c.addDiag(pkg.Fset, arg.Pos(), CHB021, "z80.Launch entry function must be a package-level func() with no parameters or return values")
	}
}

func (c *checkerState) checkRegAsmCall(pkg *packages.Package, caller *types.Func, call *ast.CallExpr) {
	if !isHALOrEnginePkg(pkg.PkgPath) && (caller == nil || !c.res.AsmFuncs[caller]) {
		c.addDiag(pkg.Fset, call.Pos(), CHB001, "reg.Asm requires //chibiten:asm directive on enclosing function or HAL/engine package")
	}
	if len(call.Args) != 1 || call.Ellipsis.IsValid() {
		c.addDiag(pkg.Fset, call.Pos(), CHB021, "reg.Asm expects 1 constant string argument")
		return
	}
	tv, ok := pkg.TypesInfo.Types[call.Args[0]]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		c.addDiag(pkg.Fset, call.Args[0].Pos(), CHB021, "reg.Asm requires a compile-time constant string argument")
	}
}

func (c *checkerState) checkRegEmitM68kCall(pkg *packages.Package, caller *types.Func, call *ast.CallExpr) {
	if !isHALOrEnginePkg(pkg.PkgPath) && (caller == nil || !c.res.AsmFuncs[caller]) {
		c.addDiag(pkg.Fset, call.Pos(), CHB001, "reg.EmitM68k requires //chibiten:asm directive on enclosing function or HAL/engine package")
	}
	if len(call.Args) == 0 {
		c.addDiag(pkg.Fset, call.Pos(), CHB021, "reg.EmitM68k requires at least one constant uint16 argument")
		return
	}
	if call.Ellipsis.IsValid() {
		c.addDiag(pkg.Fset, call.Pos(), CHB021, "reg.EmitM68k does not allow non-constant slice expansion (...)")
		return
	}
	for _, arg := range call.Args {
		tv, ok := pkg.TypesInfo.Types[arg]
		if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
			c.addDiag(pkg.Fset, arg.Pos(), CHB021, "reg.EmitM68k arguments must be compile-time constant integers")
			continue
		}
		if constant.Sign(tv.Value) < 0 {
			c.addDiag(pkg.Fset, arg.Pos(), CHB021, "reg.EmitM68k constant argument must fit in uint16 (0..65535)")
			continue
		}
		u, exact := constant.Uint64Val(tv.Value)
		if !exact || u > 0xFFFF {
			c.addDiag(pkg.Fset, arg.Pos(), CHB021, fmt.Sprintf("reg.EmitM68k constant argument %s overflows uint16 (0..65535)", tv.Value.String()))
		}
	}
}

func (c *checkerState) recordReferencedFunc(fn *types.Func, sig types.Type) {
	if fn == nil || sig == nil {
		return
	}
	for _, existing := range c.referencedFuncs[fn] {
		if types.Identical(existing, sig) {
			return
		}
	}
	c.referencedFuncs[fn] = append(c.referencedFuncs[fn], sig)
}

func (c *checkerState) recordIndirectCall(pkg *packages.Package, caller *types.Func, call *ast.CallExpr) {
	funExpr := unwrapParen(call.Fun)
	if _, isLit := funExpr.(*ast.FuncLit); isLit {
		return
	}
	if sel, ok := funExpr.(*ast.SelectorExpr); ok {
		if s := pkg.TypesInfo.Selections[sel]; s != nil {
			if iface, isIface := s.Recv().Underlying().(*types.Interface); isIface {
				c.pendingIfaceCalls = append(c.pendingIfaceCalls, pendingIfaceCall{
					pkg:        pkg,
					caller:     caller,
					iface:      iface,
					methodName: sel.Sel.Name,
					pos:        pkg.Fset.Position(call.Pos()),
				})
				return
			}
		}
	}
	funType := pkg.TypesInfo.TypeOf(funExpr)
	if funType == nil {
		return
	}
	sig, ok := funType.Underlying().(*types.Signature)
	if !ok {
		return
	}
	if sig.Params() != nil {
		for i, arg := range call.Args {
			if i < sig.Params().Len() {
				c.recordInterfaceAssignment(pkg, arg.Pos(), sig.Params().At(i).Type(), pkg.TypesInfo.TypeOf(arg))
			}
		}
	}
	c.pendingIndirectCalls = append(c.pendingIndirectCalls, pendingIndirectCall{
		caller: caller,
		sig:    sig,
		pos:    pkg.Fset.Position(call.Pos()),
	})
}

func (c *checkerState) resolveIndirectCallGraph() {
	hasEdge := make(map[*types.Func]map[*types.Func]bool)
	addEdge := func(caller, callee *types.Func, pos token.Position) {
		if caller == nil || callee == nil {
			return
		}
		if hasEdge[caller] == nil {
			hasEdge[caller] = make(map[*types.Func]bool)
			for _, e := range c.res.CallGraph[caller] {
				hasEdge[caller][e.Callee] = true
			}
		}
		if hasEdge[caller][callee] {
			return
		}
		hasEdge[caller][callee] = true
		c.res.CallGraph[caller] = append(c.res.CallGraph[caller], callEdge{
			Callee: callee,
			Pos:    pos,
		})
	}

	for _, ic := range c.pendingIfaceCalls {
		for _, impl := range c.res.ImplMap[ic.iface] {
			obj, _, _ := types.LookupFieldOrMethod(impl.Concrete, true, ic.pkg.Types, ic.methodName)
			if fn, ok := obj.(*types.Func); ok {
				addEdge(ic.caller, fn, ic.pos)
			}
		}
	}

	var refList []*types.Func
	for fn := range c.referencedFuncs {
		refList = append(refList, fn)
	}
	sort.Slice(refList, func(i, j int) bool {
		return refList[i].FullName() < refList[j].FullName()
	})

	for _, call := range c.pendingIndirectCalls {
		for _, fn := range refList {
			for _, refType := range c.referencedFuncs[fn] {
				if types.Identical(refType.Underlying(), call.sig) {
					addEdge(call.caller, fn, call.pos)
					break
				}
			}
		}
	}
}

func (c *checkerState) isFixedFromFloatCall(pkg *packages.Package, call *ast.CallExpr) string {
	fn := c.calledFunc(pkg, call)
	if fn == nil || fn.Pkg() == nil {
		return ""
	}
	if !isFixedPkg(fn.Pkg().Path()) {
		return ""
	}
	if fn.Name() == "FromFloat" || fn.Name() == "FromFloat16" {
		return fn.Name()
	}
	return ""
}

func (c *checkerState) calledFunc(pkg *packages.Package, call *ast.CallExpr) *types.Func {
	fun := unwrapParen(call.Fun)
	switch ex := fun.(type) {
	case *ast.IndexExpr:
		fun = unwrapParen(ex.X)
	case *ast.IndexListExpr:
		fun = unwrapParen(ex.X)
	}
	switch f := fun.(type) {
	case *ast.Ident:
		if fn, ok := pkg.TypesInfo.Uses[f].(*types.Func); ok {
			return fn
		}
	case *ast.SelectorExpr:
		if sel, ok := pkg.TypesInfo.Selections[f]; ok {
			if fn, ok := sel.Obj().(*types.Func); ok {
				return fn
			}
		}
		if fn, ok := pkg.TypesInfo.Uses[f.Sel].(*types.Func); ok {
			return fn
		}
	}
	return nil
}

func (c *checkerState) checkSegaCDRunCall(pkg *packages.Package, caller *types.Func, call *ast.CallExpr, callee *types.Func) {
	if len(call.Args) != 2 || call.Ellipsis.IsValid() {
		c.addDiag(pkg.Fset, call.Pos(), CHB040, fmt.Sprintf("segacd.%s expects 2 arguments (app, cfg)", callee.Name()))
		return
	}
	_, instIdent := resolveSegaCDRunIdent(pkg, call)
	if instIdent != nil {
		if inst, ok := pkg.TypesInfo.Instances[instIdent]; ok && inst.TypeArgs != nil && inst.TypeArgs.Len() >= 1 {
			ft := inst.TypeArgs.At(0)
			if _, err := CheckFrameStateType(ft, 0); err != nil {
				c.addDiag(pkg.Fset, call.Pos(), CHB040, err.Error())
			}
		}
	}
	appT := pkg.TypesInfo.TypeOf(call.Args[0])
	if appT == nil {
		return
	}
	if _, isIface := appT.Underlying().(*types.Interface); isIface {
		c.addDiag(pkg.Fset, call.Args[0].Pos(), CHB040, fmt.Sprintf("segacd.%s requires a concrete app implementation (got interface %s)", callee.Name(), appT.String()))
		return
	}
	pos := pkg.Fset.Position(call.Pos())
	hwName := "runMainHW"
	stepName := "Draw"
	if callee.Name() == "RunSub" {
		hwName = "runSubHW"
		stepName = "Update"
	}
	if caller != nil {
		if hwObj, ok := callee.Pkg().Scope().Lookup(hwName).(*types.Func); ok {
			c.res.CallGraph[caller] = append(c.res.CallGraph[caller], callEdge{Callee: hwObj, Pos: pos})
		}
		for _, mName := range []string{"Init", stepName} {
			if obj, _, _ := types.LookupFieldOrMethod(appT, true, pkg.Types, mName); obj != nil {
				if fn, ok := obj.(*types.Func); ok {
					c.res.CallGraph[caller] = append(c.res.CallGraph[caller], callEdge{Callee: fn, Pos: pos})
				}
			}
		}
	}
}

func unwrapParen(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

func (c *checkerState) recordInterfaceAssignment(pkg *packages.Package, pos token.Pos, dstType, srcType types.Type) {
	if dstType == nil || srcType == nil {
		return
	}
	iface, ok := dstType.Underlying().(*types.Interface)
	if !ok || types.Identical(dstType, c.errorType) {
		return
	}
	if iface.NumMethods() == 0 {
		return
	}
	if isIntrinsicSubsetInterface(dstType) {
		return
	}
	// Ignore nil or interface-to-interface flows; only track concrete implementations.
	if b, isBasic := srcType.(*types.Basic); isBasic && b.Kind() == types.UntypedNil {
		return
	}
	if _, isTup := srcType.(*types.Tuple); isTup {
		return
	}
	if _, isIface := srcType.Underlying().(*types.Interface); isIface {
		return
	}
	// Key by canonical interface pointer if named, or underlying interface.
	key := iface
	for _, existing := range c.res.ImplMap[key] {
		if types.Identical(existing.Concrete, srcType) {
			return
		}
	}
	c.res.ImplMap[key] = append(c.res.ImplMap[key], ifaceImpl{
		Concrete: srcType,
		Pos:      pkg.Fset.Position(pos),
	})
}

func (c *checkerState) checkInterfaceAmbiguity() {
	for _, impls := range c.res.ImplMap {
		if len(impls) > 1 {
			names := make([]string, len(impls))
			for i, imp := range impls {
				names[i] = imp.Concrete.String()
			}
			c.res.Diagnostics = append(c.res.Diagnostics, Diagnostic{
				Code:    CHB040,
				Pos:     impls[1].Pos,
				Message: fmt.Sprintf("ambiguous multi-implementation interface cannot be devirtualized (concrete types: %s)", strings.Join(names, ", ")),
			})
		}
	}
}

// checkEscapes performs intra-procedural local address escape analysis (CHB030).
func (c *checkerState) checkEscapes(pkg *packages.Package, fnObj *types.Func, fnDecl ast.Node, body *ast.BlockStmt) {
	fnStart := fnDecl.Pos()
	fnEnd := fnDecl.End()

	isLocalVar := func(v *types.Var) bool {
		if v == nil || v.IsField() {
			return false
		}
		if v.Parent() == pkg.Types.Scope() {
			return false
		}
		return v.Pos() >= fnStart && v.Pos() <= fnEnd
	}

	// Collect named return parameters for bare-return escape checks.
	var namedResults []*types.Var
	var fnType *ast.FuncType
	switch fd := fnDecl.(type) {
	case *ast.FuncDecl:
		fnType = fd.Type
	case *ast.FuncLit:
		fnType = fd.Type
	}
	if fnType != nil && fnType.Results != nil {
		for _, field := range fnType.Results.List {
			for _, name := range field.Names {
				if name.Name == "_" {
					continue
				}
				if rv, ok := pkg.TypesInfo.Defs[name].(*types.Var); ok {
					namedResults = append(namedResults, rv)
				}
			}
		}
	}

	// Map tainted local pointer/slice/struct/array vars back to the escaped local description.
	tainted := make(map[*types.Var]string)

	var exprEscapesLocal func(ast.Expr) (string, bool)
	exprEscapesLocal = func(e ast.Expr) (string, bool) {
		if e == nil {
			return "", false
		}
		if tv, ok := pkg.TypesInfo.Types[e]; ok && tv.Type != nil && !typeCanHoldPointer(tv.Type) {
			return "", false
		}
		switch ex := unwrapParen(e).(type) {
		case *ast.Ident:
			if v, ok := pkg.TypesInfo.Uses[ex].(*types.Var); ok {
				if root, isTainted := tainted[v]; isTainted {
					return root, true
				}
			}
		case *ast.UnaryExpr:
			if ex.Op == token.AND {
				if base := rootLocalIdent(pkg, ex.X); base != nil && isLocalVar(base) {
					return base.Name(), true
				}
				if hasRootCompositeLit(pkg, ex.X) {
					return "composite literal", true
				}
			}
		case *ast.SliceExpr:
			if base := rootLocalIdent(pkg, ex.X); base != nil {
				if tv, ok := pkg.TypesInfo.Types[ex.X]; ok {
					if _, isArr := tv.Type.Underlying().(*types.Array); isArr && isLocalVar(base) {
						return base.Name(), true
					}
				}
			}
			if hasRootCompositeLit(pkg, ex.X) {
				return "composite literal", true
			}
			return exprEscapesLocal(ex.X)
		case *ast.SelectorExpr:
			return exprEscapesLocal(ex.X)
		case *ast.IndexExpr:
			return exprEscapesLocal(ex.X)
		case *ast.CompositeLit:
			if tv, ok := pkg.TypesInfo.Types[ex]; ok && tv.Type != nil {
				if _, isSlice := tv.Type.Underlying().(*types.Slice); isSlice {
					return "slice literal", true
				}
			}
			for _, elt := range ex.Elts {
				val := elt
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					val = kv.Value
				}
				if desc, esc := exprEscapesLocal(val); esc {
					return desc, true
				}
			}
		case *ast.CallExpr:
			if id, ok := unwrapParen(ex.Fun).(*ast.Ident); ok {
				if b, isBuiltin := pkg.TypesInfo.Uses[id].(*types.Builtin); isBuiltin && b.Name() == "append" && len(ex.Args) >= 1 {
					return exprEscapesLocal(ex.Args[0])
				}
			}
		}
		return "", false
	}

	// Propagate taint over local variable, local struct-field, and local array-element assignments until fixed point.
	changed := true
	for changed {
		changed = false
		ast.Inspect(body, func(n ast.Node) bool {
			if _, isLit := n.(*ast.FuncLit); isLit {
				return false
			}
			switch st := n.(type) {
			case *ast.AssignStmt:
				for i, lhs := range st.Lhs {
					if i >= len(st.Rhs) {
						continue
					}
					var targetVar *types.Var
					if id, ok := unwrapParen(lhs).(*ast.Ident); ok {
						targetVar, _ = pkg.TypesInfo.Defs[id].(*types.Var)
						if targetVar == nil {
							targetVar, _ = pkg.TypesInfo.Uses[id].(*types.Var)
						}
					} else {
						// Catch struct-field taint (s.P = &x) and local array-element taint (arr[i] = &x).
						targetVar = rootLocalIdent(pkg, lhs)
					}
					if targetVar != nil && isLocalVar(targetVar) && tainted[targetVar] == "" {
						if root, esc := exprEscapesLocal(st.Rhs[i]); esc {
							tainted[targetVar] = root
							changed = true
						}
					}
				}
			case *ast.ValueSpec:
				for i, name := range st.Names {
					if i >= len(st.Values) {
						continue
					}
					if v, ok := pkg.TypesInfo.Defs[name].(*types.Var); ok && isLocalVar(v) && tainted[v] == "" {
						if root, esc := exprEscapesLocal(st.Values[i]); esc {
							tainted[v] = root
							changed = true
						}
					}
				}
			}
			return true
		})
	}

	// Check escape sinks: return statements (explicit and bare), stores to globals, stores through non-local pointers.
	ast.Inspect(body, func(n ast.Node) bool {
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		switch st := n.(type) {
		case *ast.ReturnStmt:
			if len(st.Results) == 0 {
				for _, rv := range namedResults {
					if desc, isTainted := tainted[rv]; isTainted {
						c.addDiag(pkg.Fset, st.Pos(), CHB030, fmt.Sprintf("address of local variable %q escapes stack frame via return", desc))
					}
				}
			} else {
				for _, r := range st.Results {
					if desc, esc := exprEscapesLocal(r); esc {
						c.addDiag(pkg.Fset, r.Pos(), CHB030, fmt.Sprintf("address of local variable %q escapes stack frame via return", desc))
					}
				}
			}
		case *ast.AssignStmt:
			for i, lhs := range st.Lhs {
				if i >= len(st.Rhs) {
					continue
				}
				desc, esc := exprEscapesLocal(st.Rhs[i])
				if !esc {
					continue
				}
				if lhsEscapesOutOfFrame(pkg, lhs, isLocalVar) {
					c.addDiag(pkg.Fset, st.Rhs[i].Pos(), CHB030, fmt.Sprintf("address of local variable %q escapes stack frame via assignment", desc))
				}
			}
		}
		return true
	})
	_ = fnObj
}

func typeCanHoldPointer(t types.Type) bool {
	if t == nil {
		return true
	}
	switch u := t.Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Chan, *types.Interface, *types.Signature:
		return true
	case *types.Basic:
		return u.Kind() == types.UnsafePointer
	case *types.Array:
		return typeCanHoldPointer(u.Elem())
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if typeCanHoldPointer(u.Field(i).Type()) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

func hasRootCompositeLit(pkg *packages.Package, e ast.Expr) bool {
	for {
		switch ex := unwrapParen(e).(type) {
		case *ast.CompositeLit:
			return true
		case *ast.SelectorExpr:
			if tv, ok := pkg.TypesInfo.Types[ex.X]; ok && tv.Type != nil {
				if _, isPtr := tv.Type.Underlying().(*types.Pointer); isPtr {
					return false
				}
			}
			e = ex.X
		case *ast.IndexExpr:
			if tv, ok := pkg.TypesInfo.Types[ex.X]; ok && tv.Type != nil {
				if _, isArr := tv.Type.Underlying().(*types.Array); !isArr {
					return false
				}
			}
			e = ex.X
		default:
			return false
		}
	}
}

func rootLocalIdent(pkg *packages.Package, e ast.Expr) *types.Var {
	for {
		switch ex := unwrapParen(e).(type) {
		case *ast.Ident:
			v, _ := pkg.TypesInfo.Uses[ex].(*types.Var)
			return v
		case *ast.SelectorExpr:
			if tv, ok := pkg.TypesInfo.Types[ex.X]; ok {
				if _, isPtr := tv.Type.Underlying().(*types.Pointer); isPtr {
					return nil
				}
			}
			e = ex.X
		case *ast.IndexExpr:
			if tv, ok := pkg.TypesInfo.Types[ex.X]; ok {
				if _, isArr := tv.Type.Underlying().(*types.Array); !isArr {
					return nil
				}
			}
			e = ex.X
		default:
			return nil
		}
	}
}

func lhsEscapesOutOfFrame(pkg *packages.Package, lhs ast.Expr, isLocalVar func(*types.Var) bool) bool {
	switch l := unwrapParen(lhs).(type) {
	case *ast.Ident:
		if v, ok := pkg.TypesInfo.Uses[l].(*types.Var); ok {
			return !isLocalVar(v)
		}
	case *ast.StarExpr:
		return true
	case *ast.SelectorExpr:
		base := rootLocalIdent(pkg, l.X)
		return base == nil || !isLocalVar(base)
	case *ast.IndexExpr:
		base := rootLocalIdent(pkg, l.X)
		return base == nil || !isLocalVar(base)
	}
	return false
}

func (c *checkerState) checkRecursion() {
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := make(map[*types.Func]int, len(c.res.CallGraph))
	reported := make(map[*types.Func]bool)

	var fns []*types.Func
	for fn := range c.res.CallGraph {
		fns = append(fns, fn)
	}
	sort.Slice(fns, func(i, j int) bool {
		return fns[i].FullName() < fns[j].FullName()
	})

	var dfs func(*types.Func)
	dfs = func(fn *types.Func) {
		state[fn] = visiting
		for _, edge := range c.res.CallGraph[fn] {
			switch state[edge.Callee] {
			case visiting:
				if !reported[edge.Callee] {
					reported[edge.Callee] = true
					c.res.Diagnostics = append(c.res.Diagnostics, Diagnostic{
						Code:    CHB031,
						Pos:     edge.Pos,
						Message: fmt.Sprintf("recursion detected calling %s (call stack must be statically bounded)", edge.Callee.Name()),
					})
				}
			case unvisited:
				dfs(edge.Callee)
			}
		}
		state[fn] = visited
	}

	for _, fn := range fns {
		if state[fn] == unvisited {
			dfs(fn)
		}
	}
}
