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

package ir

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/internal/analysis"
	"github.com/danicat/chibiten/internal/bake"
)

// LowerConfig configures Go-to-IR lowering.
type LowerConfig struct {
	Target        string   // Target profile ("md" default)
	EntryPkg      string   // Optional main package path override
	Dir           string   // Working directory for LoadAndLower
	BuildFlags    []string // Defaults to []string{"-tags=chibiten_md"}
	AllFuncs      bool     // When true, lower all package functions even without main.main
	RuntimePkgs   []*packages.Package
	DirectiveBake *bake.DirectiveBakeSet
}

// LoadAndLower loads Go packages matching patterns under -tags=chibiten_md and
// lowers them into a Chibiten Program.
func LoadAndLower(cfg LowerConfig, patterns ...string) (*Program, error) {
	if len(patterns) == 0 {
		return nil, fmt.Errorf("ir: at least one package pattern is required")
	}
	flags := cfg.BuildFlags
	if len(flags) == 0 {
		flags = []string{"-tags=chibiten_md"}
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
		return nil, fmt.Errorf("ir: failed to load packages: %w", err)
	}
	for _, r := range roots {
		if len(r.Errors) > 0 {
			return nil, fmt.Errorf("ir: package %s load error: %s", r.PkgPath, r.Errors[0].Error())
		}
	}
	return LowerPackages(cfg, roots)
}

// LowerPackages lowers type-checked Go packages into a Chibiten SSA Program.
func LowerPackages(cfg LowerConfig, roots []*packages.Package) (*Program, error) {
	if len(roots) == 0 {
		return nil, fmt.Errorf("ir: no packages provided to LowerPackages")
	}
	target := cfg.Target
	if target == "" {
		target = "md"
	}

	var pkgs []*packages.Package
	seen := make(map[string]bool)
	var collect func(*packages.Package)
	collect = func(p *packages.Package) {
		if p == nil || seen[p.PkgPath] {
			return
		}
		seen[p.PkgPath] = true
		if len(p.Errors) > 0 {
			return
		}
		if isExcludedExternalPkg(p) {
			return
		}
		// Visit imports in post-order for deterministic Go package init ordering.
		impPaths := make([]string, 0, len(p.Imports))
		for k := range p.Imports {
			impPaths = append(impPaths, k)
		}
		sort.Strings(impPaths)
		for _, k := range impPaths {
			collect(p.Imports[k])
		}
		pkgs = append(pkgs, p)
	}
	for _, r := range cfg.RuntimePkgs {
		if r == nil {
			continue
		}
		if len(r.Errors) > 0 {
			return nil, fmt.Errorf("ir: runtime package %s error: %s", r.PkgPath, r.Errors[0].Error())
		}
		collect(r)
	}
	for _, r := range roots {
		if len(r.Errors) > 0 {
			return nil, fmt.Errorf("ir: package %s error: %s", r.PkgPath, r.Errors[0].Error())
		}
		collect(r)
	}

	var ebitenrtPkg *packages.Package
	for _, p := range pkgs {
		if isPkgSuffix(p.PkgPath, ebitenrtPkgSuffix) {
			ebitenrtPkg = p
			break
		}
	}

	var arch Arch
	var unitName string
	switch strings.ToLower(strings.TrimSpace(target)) {
	case "", "md", "megadrive", "genesis", "segacd", "mcd", "megacd", "32x", "m32x", "mega32x":
		arch = ArchM68k
		unitName = "main68k"
	case "sub68k", "scd_sub":
		arch = ArchSub68k
		unitName = "sub68k"
	case "sh2_master", "32x_master":
		arch = ArchSH2Master
		unitName = "sh2_master"
	case "sh2_slave", "32x_slave":
		arch = ArchSH2Slave
		unitName = "sh2_slave"
	case "z80", "md-z80":
		arch = ArchZ80
		unitName = "z80"
	default:
		return nil, fmt.Errorf("ir: unsupported lower target %q", target)
	}

	mainUnit, z80Launches, err := lowerSingleUnit(arch, unitName, pkgs, ebitenrtPkg, cfg, nil)
	if err != nil {
		return nil, err
	}

	units := []*CPUUnit{mainUnit}
	for _, zl := range z80Launches {
		zPkgs := collectTransitivePkgs(pkgs, zl.entry.Pkg())
		zUnit, _, err := lowerSingleUnit(ArchZ80, "z80:"+zl.entry.Name(), zPkgs, nil, cfg, zl.entry)
		if err != nil {
			return nil, fmt.Errorf("ir: lower z80.Launch(%s): %w", zl.entry.FullName(), err)
		}
		zUnit.EmbeddedBlobSym = zl.blobGlobal.Name
		zUnit.EmbeddedStrSym = zl.strGlobal.Name
		units = append(units, zUnit)
	}

	return &Program{
		Target: target,
		Units:  units,
	}, nil
}

func collectTransitivePkgs(allPkgs []*packages.Package, rootTypesPkg *types.Package) []*packages.Package {
	if rootTypesPkg == nil {
		return allPkgs
	}
	byTypes := make(map[*types.Package]*packages.Package, len(allPkgs))
	for _, p := range allPkgs {
		if p.Types != nil {
			byTypes[p.Types] = p
		}
	}
	rootPkg := byTypes[rootTypesPkg]
	if rootPkg == nil {
		return allPkgs
	}
	seen := make(map[string]bool)
	var out []*packages.Package
	var visit func(p *packages.Package)
	visit = func(p *packages.Package) {
		if p == nil || p.Types == nil || byTypes[p.Types] == nil || seen[p.PkgPath] {
			return
		}
		seen[p.PkgPath] = true
		keys := make([]string, 0, len(p.Imports))
		for k := range p.Imports {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			visit(p.Imports[k])
		}
		out = append(out, p)
	}
	visit(rootPkg)
	return out
}

func lowerSingleUnit(arch Arch, unitName string, pkgs []*packages.Package, ebitenrtPkg *packages.Package, cfg LowerConfig, entryOverride *types.Func) (*CPUUnit, []*z80LaunchSpec, error) {
	l := &lowerer{
		arch:                  arch,
		pkgs:                  pkgs,
		ebitenrtPkg:           ebitenrtPkg,
		directiveBake:         cfg.DirectiveBake,
		pkgByTypes:            make(map[*types.Package]*packages.Package),
		typeCache:             make(map[types.Type]*Type),
		implMap:               make(map[*types.Interface]types.Type),
		errorType:             types.Universe.Lookup("error").Type(),
		errorIDs:              make(map[string]int32),
		writtenVars:           make(map[*types.Var]bool),
		paramReadOnlyMemo:     make(map[paramReadOnlyKey]bool),
		paramReadOnlyVisiting: make(map[paramReadOnlyKey]bool),
		globals:               make(map[*types.Var]*Global),
		embedPayloads:         make(map[*types.Var]embedPayload),
		roStrings:             make(map[string]*Global),
		z80LaunchByFn:         make(map[*types.Func]*z80LaunchSpec),
		foldedInitLoops:       make(map[ast.Node]bool),
		funcs:                 make(map[*types.Func]*Func),
		funcDecls:             make(map[*types.Func]funcAST),
		unit: &CPUUnit{
			Name: unitName,
			Arch: arch,
		},
	}

	for _, p := range pkgs {
		if p.Types != nil {
			l.pkgByTypes[p.Types] = p
		}
	}

	if err := l.indexASTs(); err != nil {
		return nil, nil, err
	}
	if err := l.collectInterfaceImpls(); err != nil {
		return nil, nil, err
	}
	l.discoverFoldableInitLoops()
	l.analyzeWrittenGlobals()
	if err := l.lowerGlobalsAndInits(); err != nil {
		return nil, nil, err
	}

	mainFn := entryOverride
	if mainFn == nil {
		for _, p := range pkgs {
			if p.Name == "main" && (cfg.EntryPkg == "" || p.PkgPath == cfg.EntryPkg) {
				if fn, ok := p.Types.Scope().Lookup("main").(*types.Func); ok {
					mainFn = fn
					break
				}
			}
		}
	}

	if mainFn != nil && (entryOverride != nil || !cfg.AllFuncs) {
		if _, err := l.ensureFuncLowered(mainFn); err != nil {
			return nil, nil, err
		}
	} else {
		for _, p := range pkgs {
			for _, f := range p.Syntax {
				for _, decl := range f.Decls {
					fd, ok := decl.(*ast.FuncDecl)
					if !ok || fd.Name == nil {
						continue
					}
					if isIntrinsicFuncDecl(p.PkgPath, fd.Name.Name) {
						continue
					}
					if obj, ok := p.TypesInfo.Defs[fd.Name].(*types.Func); ok {
						if _, err := l.ensureFuncLowered(obj); err != nil {
							return nil, nil, err
						}
					}
				}
			}
		}
	}

	// Drain pending lowered call targets.
	if err := l.drainWorklist(); err != nil {
		return nil, nil, err
	}
	if entryOverride == nil {
		if err := l.ensureEbitenBootInit(); err != nil {
			return nil, nil, err
		}
		if err := l.drainWorklist(); err != nil {
			return nil, nil, err
		}
		if err := l.discoverHBlankISR(); err != nil {
			return nil, nil, err
		}
	} else {
		// Coprocessor launch sub-units start directly at entryOverride without host 68K init().
		l.unit.InitFuncs = nil
	}

	// Wire entry function: run InitFuncs before main.main if any inits exist.
	if mainFn != nil {
		mainIR := l.funcs[mainFn]
		if len(l.unit.InitFuncs) == 0 {
			l.unit.Entry = mainIR
		} else {
			entry := l.createStartupWrapper(mainIR)
			l.unit.Entry = entry
		}
	} else if len(l.unit.Funcs) > 0 {
		l.unit.Entry = l.unit.Funcs[0]
	}

	if err := LayoutUnit(l.unit); err != nil {
		return nil, nil, err
	}

	return l.unit, l.z80Launches, nil
}

type funcAST struct {
	pkg  *packages.Package
	decl *ast.FuncDecl
}

type paramReadOnlyKey struct {
	fn       *types.Func
	paramIdx int
}

type lowerer struct {
	arch             Arch
	pkgs             []*packages.Package
	ebitenrtPkg      *packages.Package
	directiveBake    *bake.DirectiveBakeSet
	ebitenBaked      ebitenBakedGlobals
	ebitenBootNeeded bool
	pkgByTypes       map[*types.Package]*packages.Package
	typeCache        map[types.Type]*Type
	implMap          map[*types.Interface]types.Type
	errorType        types.Type
	errorIDs         map[string]int32
	nextErrID        int32

	writtenVars           map[*types.Var]bool
	paramReadOnlyMemo     map[paramReadOnlyKey]bool
	paramReadOnlyVisiting map[paramReadOnlyKey]bool
	ro                    *analysis.ROAnalyzer
	globals               map[*types.Var]*Global
	embedPayloads         map[*types.Var]embedPayload
	roStrings             map[string]*Global
	roCounter             int
	litCounter            int
	z80Launches           []*z80LaunchSpec
	z80LaunchByFn         map[*types.Func]*z80LaunchSpec

	funcs     map[*types.Func]*Func
	funcDecls map[*types.Func]funcAST
	worklist  []*types.Func
	unit      *CPUUnit

	mapDescCache    map[mapHelperKey]*Type
	mapHelpers      map[mapHelperKey]*mapHelperEntry
	mapHelperSeq    int
	mapLenFn        *Func
	mapStrcmpFn     *Func
	foldedInitLoops map[ast.Node]bool
}

type z80LaunchSpec struct {
	entry      *types.Func
	blobGlobal *Global
	strGlobal  *Global
}

func (l *lowerer) registerZ80Launch(entry *types.Func) *z80LaunchSpec {
	if existing, ok := l.z80LaunchByFn[entry]; ok {
		return existing
	}
	idx := len(l.z80Launches)
	blobSym := fmt.Sprintf("__chibiten_z80_blob_%d", idx)
	strSym := fmt.Sprintf("__chibiten_z80_str_%d", idx)

	blobGlobal := &Global{
		Name:     blobSym,
		Type:     ArrayType(U8Type, 1),
		Align:    2,
		ReadOnly: true,
		InitData: []byte{0},
	}
	strGlobal := &Global{
		Name:     strSym,
		Type:     StringType(),
		Align:    2,
		ReadOnly: true,
		InitData: make([]byte, 8),
		Relocs: []GlobalReloc{
			{Offset: 0, Target: blobSym},
		},
	}
	l.unit.Rodata = append(l.unit.Rodata, blobGlobal, strGlobal)
	spec := &z80LaunchSpec{
		entry:      entry,
		blobGlobal: blobGlobal,
		strGlobal:  strGlobal,
	}
	l.z80Launches = append(l.z80Launches, spec)
	l.z80LaunchByFn[entry] = spec
	return spec
}

type embedPayload struct {
	backing *Global
	dataLen uint32
}

type varDirective struct {
	align         uint32
	embedPatterns []string
	srcFile       string
	hasRodata     bool
	hasOverlay    bool
	overlayGroup  string
	overlaySlot   string
}

func isIntrinsicFuncDecl(pkgPath, name string) bool {
	if isPkgSuffix(pkgPath, "/fixed") && (name == "FromFloat" || name == "FromFloat16") {
		return true
	}
	if isPkgSuffix(pkgPath, "/internal/hal/reg") {
		switch name {
		case "Read8", "Write8", "Read16", "Write16", "Read32", "Write32",
			"Nop", "DisableInterrupts", "EnableInterrupts", "WaitVBlank",
			"StringDataAddr", "BytesDataAddr", "MakeString", "MakeBytes", "EmitM68k", "Asm":
			return true
		}
	}
	if isPkgSuffix(pkgPath, "/internal/hal/dma") && (name == "Invalidate" || name == "Clean") {
		return true
	}
	if (isPkgSuffix(pkgPath, "/internal/hal/m32x") || isPkgSuffix(pkgPath, "/hw/32x")) &&
		(name == "InvalidateCache" || name == "CleanCache") {
		return true
	}
	if isPkgSuffix(pkgPath, "/compress") {
		switch name {
		case "ZX0Unpack", "ZX0UnpackString", "UFTCUnpack", "UFTCUnpackString":
			return true
		}
	}
	if isPkgSuffix(pkgPath, "/segacd") {
		switch name {
		case "Run", "RunMain", "RunSub":
			return true
		}
	}
	if isPkgSuffix(pkgPath, "/s32x") {
		switch name {
		case "Run", "RunMain", "RunMaster", "RunSlave":
			return true
		}
	}
	return false
}

func isPkgSuffix(pkgPath, suffix string) bool {
	return pkgPath == strings.TrimPrefix(suffix, "/") || strings.HasSuffix(pkgPath, suffix)
}

func (l *lowerer) indexASTs() error {
	for _, p := range l.pkgs {
		if p.TypesInfo == nil {
			return fmt.Errorf("ir: missing TypesInfo for package %s", p.PkgPath)
		}
		for _, f := range p.Syntax {
			for _, decl := range f.Decls {
				fd, ok := decl.(*ast.FuncDecl)
				if !ok || fd.Name == nil {
					continue
				}
				if obj, ok := p.TypesInfo.Defs[fd.Name].(*types.Func); ok {
					l.funcDecls[obj] = funcAST{pkg: p, decl: fd}
				}
			}
		}
	}
	return nil
}

func (l *lowerer) collectInterfaceImpls() error {
	allImpls := make(map[*types.Interface][]types.Type)
	record := func(dstType, srcType types.Type) error {
		if dstType == nil || srcType == nil {
			return nil
		}
		if isEbitenMappedInterface(dstType) {
			return nil
		}
		iface, ok := dstType.Underlying().(*types.Interface)
		if !ok || types.Identical(dstType, l.errorType) || iface.NumMethods() == 0 {
			return nil
		}
		if b, ok := srcType.(*types.Basic); ok && b.Kind() == types.UntypedNil {
			return nil
		}
		if _, ok := srcType.(*types.Tuple); ok {
			return nil
		}
		if _, ok := srcType.Underlying().(*types.Interface); ok {
			return nil
		}
		for _, existing := range allImpls[iface] {
			if types.Identical(existing, srcType) {
				return nil
			}
		}
		allImpls[iface] = append(allImpls[iface], srcType)
		return nil
	}

	for _, p := range l.pkgs {
		for _, file := range p.Syntax {
			ast.Inspect(file, func(n ast.Node) bool {
				if n == nil {
					return false
				}
				switch node := n.(type) {
				case *ast.FuncDecl:
					var resTuple *types.Tuple
					if node.Name != nil {
						if fn, ok := p.TypesInfo.Defs[node.Name].(*types.Func); ok {
							if sig, ok := fn.Type().(*types.Signature); ok {
								resTuple = sig.Results()
							}
						}
					}
					if node.Body != nil {
						var walkReturns func(ast.Node, *types.Tuple)
						walkReturns = func(sub ast.Node, curRes *types.Tuple) {
							ast.Inspect(sub, func(child ast.Node) bool {
								if child == nil {
									return false
								}
								if fl, isLit := child.(*ast.FuncLit); isLit {
									var litRes *types.Tuple
									if sig, ok := p.TypesInfo.TypeOf(fl).(*types.Signature); ok {
										litRes = sig.Results()
									}
									if fl.Body != nil {
										walkReturns(fl.Body, litRes)
									}
									return false
								}
								if ret, isRet := child.(*ast.ReturnStmt); isRet && curRes != nil {
									if len(ret.Results) == 1 && curRes.Len() > 1 {
										if tup, ok := p.TypesInfo.TypeOf(ret.Results[0]).(*types.Tuple); ok {
											for i := 0; i < tup.Len() && i < curRes.Len(); i++ {
												_ = record(curRes.At(i).Type(), tup.At(i).Type())
											}
										}
									} else {
										for i, resExpr := range ret.Results {
											if i < curRes.Len() {
												_ = record(curRes.At(i).Type(), p.TypesInfo.TypeOf(resExpr))
											}
										}
									}
								}
								return true
							})
						}
						walkReturns(node.Body, resTuple)
					}
					return true
				case *ast.AssignStmt:
					if len(node.Lhs) > 1 && len(node.Rhs) == 1 {
						if tup, ok := p.TypesInfo.TypeOf(node.Rhs[0]).(*types.Tuple); ok {
							for i, lhs := range node.Lhs {
								if i < tup.Len() {
									_ = record(p.TypesInfo.TypeOf(lhs), tup.At(i).Type())
								}
							}
							break
						}
					}
					for i, lhs := range node.Lhs {
						if i < len(node.Rhs) {
							_ = record(p.TypesInfo.TypeOf(lhs), p.TypesInfo.TypeOf(node.Rhs[i]))
						}
					}
				case *ast.CallExpr:
					if fn := resolveCalledFunc(p, node); fn != nil {
						if fn.Pkg() != nil && isPkgSuffix(fn.Pkg().Path(), "/segacd") &&
							(fn.Name() == "Run" || fn.Name() == "RunMain" || fn.Name() == "RunSub") {
							break
						}
						if fn.Pkg() != nil && isPkgSuffix(fn.Pkg().Path(), "/s32x") &&
							(fn.Name() == "Run" || fn.Name() == "RunMain" || fn.Name() == "RunMaster" || fn.Name() == "RunSlave") {
							break
						}
						if sig, ok := fn.Type().(*types.Signature); ok && sig.Params() != nil {
							for i, arg := range node.Args {
								if i < sig.Params().Len() {
									_ = record(sig.Params().At(i).Type(), p.TypesInfo.TypeOf(arg))
								}
							}
						}
					}
				case *ast.ValueSpec:
					for i, name := range node.Names {
						if i < len(node.Values) {
							if obj := p.TypesInfo.Defs[name]; obj != nil {
								_ = record(obj.Type(), p.TypesInfo.TypeOf(node.Values[i]))
							}
						}
					}
				case *ast.CompositeLit:
					if t := p.TypesInfo.TypeOf(node); t != nil {
						if st, ok := t.Underlying().(*types.Struct); ok {
							for i, elt := range node.Elts {
								if kv, ok := elt.(*ast.KeyValueExpr); ok {
									if id, ok := kv.Key.(*ast.Ident); ok {
										if obj := p.TypesInfo.Uses[id]; obj != nil {
											_ = record(obj.Type(), p.TypesInfo.TypeOf(kv.Value))
										}
									}
								} else if i < st.NumFields() {
									_ = record(st.Field(i).Type(), p.TypesInfo.TypeOf(elt))
								}
							}
						}
					}
				}
				return true
			})
		}
	}

	for iface, impls := range allImpls {
		if len(impls) > 1 {
			names := make([]string, len(impls))
			for i, imp := range impls {
				names[i] = imp.String()
			}
			return fmt.Errorf("ir: ambiguous interface %s has multiple concrete implementations (%s)", iface.String(), strings.Join(names, ", "))
		}
		if len(impls) == 1 {
			l.implMap[iface] = impls[0]
		}
	}
	return nil
}

func (l *lowerer) goTypeToIR(t types.Type) *Type {
	if t == nil {
		return VoidType
	}
	if cached, ok := l.typeCache[t]; ok {
		return cached
	}

	if types.Identical(t, l.errorType) {
		l.typeCache[t] = I32Type
		return I32Type
	}
	if mapped, ok := l.mapEbitenTypeToIR(t); ok {
		l.typeCache[t] = mapped
		return mapped
	}

	if iface, ok := t.Underlying().(*types.Interface); ok {
		if concrete, found := l.implMap[iface]; found {
			res := l.goTypeToIR(concrete)
			l.typeCache[t] = res
			return res
		}
		// Unbound interface falls back to opaque 32-bit handle for unreachable signatures.
		l.typeCache[t] = PtrType(U8Type)
		return PtrType(U8Type)
	}

	switch ty := t.(type) {
	case *types.Named:
		if ty.Obj() != nil && ty.Obj().Pkg() != nil && ty.Obj().Name() == "error" {
			l.typeCache[t] = I32Type
			return I32Type
		}
		if st, ok := ty.Underlying().(*types.Struct); ok {
			res := &Type{Kind: TypeStruct, Name: ty.Obj().Name()}
			l.typeCache[t] = res
			res.Fields = l.lowerStructFields(st)
			LayoutType(l.arch, res)
			return res
		}
		res := l.goTypeToIR(ty.Underlying())
		l.typeCache[t] = res
		return res
	case *types.Alias:
		res := l.goTypeToIR(ty.Rhs())
		l.typeCache[t] = res
		return res
	case *types.Basic:
		switch ty.Kind() {
		case types.Bool, types.UntypedBool:
			return BoolType
		case types.Int8:
			return I8Type
		case types.Uint8:
			return U8Type
		case types.Int16:
			return I16Type
		case types.Uint16:
			return U16Type
		case types.Int, types.Int32, types.UntypedInt:
			return I32Type
		case types.Uint, types.Uint32, types.Uintptr, types.UnsafePointer:
			return U32Type
		case types.String, types.UntypedString:
			st := StringType()
			l.typeCache[t] = st
			return st
		case types.UntypedNil:
			return PtrType(U8Type)
		}
	case *types.Pointer:
		res := &Type{Kind: TypePtr}
		l.typeCache[t] = res
		res.Elem = l.goTypeToIR(ty.Elem())
		LayoutType(l.arch, res)
		return res
	case *types.Array:
		res := &Type{Kind: TypeArray, Len: uint32(ty.Len())}
		l.typeCache[t] = res
		res.Elem = l.goTypeToIR(ty.Elem())
		LayoutType(l.arch, res)
		return res
	case *types.Slice:
		elem := l.goTypeToIR(ty.Elem())
		res := SliceType(elem)
		l.typeCache[t] = res
		return res
	case *types.Map:
		keyIR := l.goTypeToIR(ty.Key())
		valIR := l.goTypeToIR(ty.Elem())
		res := PtrType(l.mapDescType(keyIR, valIR))
		l.typeCache[t] = res
		return res
	case *types.Struct:
		res := &Type{Kind: TypeStruct}
		l.typeCache[t] = res
		res.Fields = l.lowerStructFields(ty)
		LayoutType(l.arch, res)
		return res
	case *types.Signature:
		var params, results []*Type
		if ty.Recv() != nil {
			params = append(params, l.goTypeToIR(ty.Recv().Type()))
		}
		if ty.Params() != nil {
			for i := 0; i < ty.Params().Len(); i++ {
				params = append(params, l.goTypeToIR(ty.Params().At(i).Type()))
			}
		}
		if ty.Results() != nil {
			for i := 0; i < ty.Results().Len(); i++ {
				rt := l.goTypeToIR(ty.Results().At(i).Type())
				if rt.IsAggregate() {
					params = append(params, PtrType(rt))
				} else {
					results = append(results, rt)
				}
			}
		}
		res := FuncType(params, results)
		l.typeCache[t] = res
		return res
	}
	return I32Type
}

func (l *lowerer) lowerStructFields(st *types.Struct) []Field {
	fields := make([]Field, st.NumFields())
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		fields[i] = Field{
			Name: f.Name(),
			Type: l.goTypeToIR(f.Type()),
		}
	}
	return fields
}

func (l *lowerer) sentinelErrorID(key string) int32 {
	if id, ok := l.errorIDs[key]; ok {
		return id
	}
	l.nextErrID++
	l.errorIDs[key] = l.nextErrID
	return l.nextErrID
}

func (l *lowerer) funcSymbolName(fn *types.Func) string {
	pkgPath := "main"
	if fn.Pkg() != nil {
		pkgPath = fn.Pkg().Path()
	}
	sig, _ := fn.Type().(*types.Signature)
	if sig != nil && sig.Recv() != nil {
		return fmt.Sprintf("%s.(%s).%s", pkgPath, types.TypeString(sig.Recv().Type(), (*types.Package).Name), fn.Name())
	}
	return fmt.Sprintf("%s.%s", pkgPath, fn.Name())
}

func (l *lowerer) ensureFuncLowered(fn *types.Func) (*Func, error) {
	if fn == nil {
		return nil, fmt.Errorf("ir: nil function reference")
	}
	if existing, ok := l.funcs[fn]; ok {
		return existing, nil
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return nil, fmt.Errorf("ir: function %s missing signature", fn.Name())
	}
	irFn := &Func{
		Name: l.funcSymbolName(fn),
	}
	if sig.Recv() != nil {
		irFn.Params = append(irFn.Params, Param{
			Name: sig.Recv().Name(),
			Type: l.goTypeToIR(sig.Recv().Type()),
		})
	}
	if sig.Params() != nil {
		for i := 0; i < sig.Params().Len(); i++ {
			p := sig.Params().At(i)
			irFn.Params = append(irFn.Params, Param{
				Name: p.Name(),
				Type: l.goTypeToIR(p.Type()),
			})
		}
	}
	if sig.Results() != nil {
		for i := 0; i < sig.Results().Len(); i++ {
			rt := l.goTypeToIR(sig.Results().At(i).Type())
			if rt.IsAggregate() {
				irFn.Params = append(irFn.Params, Param{
					Name: fmt.Sprintf("__ret_%d", i),
					Type: PtrType(rt),
				})
			} else {
				irFn.Results = append(irFn.Results, rt)
			}
		}
	}
	l.funcs[fn] = irFn
	l.unit.Funcs = append(l.unit.Funcs, irFn)
	l.worklist = append(l.worklist, fn)
	return irFn, nil
}

func (l *lowerer) lowerFuncBody(fn *types.Func) error {
	declInfo, ok := l.funcDecls[fn]
	if !ok || declInfo.decl.Body == nil {
		return nil
	}
	irFn := l.funcs[fn]
	fb := &funcBuilder{
		l:      l,
		pkg:    declInfo.pkg,
		fn:     irFn,
		goFn:   fn,
		locals: make(map[*types.Var]int),
	}
	return fb.lowerDecl(declInfo.decl, fn)
}

func (l *lowerer) drainWorklist() error {
	for len(l.worklist) > 0 {
		fn := l.worklist[0]
		l.worklist = l.worklist[1:]
		if err := l.lowerFuncBody(fn); err != nil {
			return err
		}
	}
	return nil
}

func (l *lowerer) discoverHBlankISR() error {
	var hblankFn *types.Func
	for fn := range l.funcDecls {
		if fn.Pkg() != nil && isPkgSuffix(fn.Pkg().Path(), "/internal/hal/md") && fn.Name() == "HBlankISR" {
			hblankFn = fn
			break
		}
	}
	if hblankFn == nil {
		return nil
	}
	usesHBlank := false
	for fn := range l.funcs {
		if fn.Pkg() == nil || !isPkgSuffix(fn.Pkg().Path(), "/internal/hal/md") {
			continue
		}
		switch fn.Name() {
		case "EnableHInt", "SetHIntCounter", "SetHBlankSplits", "SetHBlankCallback", "ArmHBlankFrame":
			usesHBlank = true
		}
		if usesHBlank {
			break
		}
	}
	if !usesHBlank {
		return nil
	}
	irFn, err := l.ensureFuncLowered(hblankFn)
	if err != nil {
		return err
	}
	if err := l.drainWorklist(); err != nil {
		return err
	}
	l.unit.HBlankSymbol = irFn.Name
	return nil
}

func (l *lowerer) createStartupWrapper(mainIR *Func) *Func {
	wrapper := &Func{Name: "__chibiten_start"}
	b := wrapper.NewBlock("entry")
	for _, initFn := range l.unit.InitFuncs {
		call := b.NewValue(OpCall, VoidType)
		call.AuxSymbol = initFn.Name
	}
	callMain := b.NewValue(OpCall, VoidType)
	callMain.AuxSymbol = mainIR.Name
	b.Term = Terminator{Kind: TermRet}
	l.unit.Funcs = append([]*Func{wrapper}, l.unit.Funcs...)
	return wrapper
}

type loopTarget struct {
	breakBlk       *BasicBlock
	continueBlk    *BasicBlock
	fallthroughBlk *BasicBlock
	label          string
}

type funcBuilder struct {
	l             *lowerer
	pkg           *packages.Package
	fn            *Func
	goFn          *types.Func
	cur           *BasicBlock
	locals        map[*types.Var]int
	outParams     []int // Param index for aggregate results, or -1 for scalar results
	resultGoTypes []types.Type
	retVars       []*types.Var
	loops         []loopTarget
	labels        map[string]*BasicBlock
}

func (fb *funcBuilder) lowerDecl(decl *ast.FuncDecl, fnObj *types.Func) error {
	fb.cur = fb.fn.NewBlock("entry")
	fb.labels = make(map[string]*BasicBlock)

	paramIdx := 0
	bindParam := func(v *types.Var) {
		if v == nil {
			paramIdx++
			return
		}
		pt := fb.l.goTypeToIR(v.Type())
		slot := fb.fn.AddLocal(v.Name(), pt)
		fb.locals[v] = slot
		dst := fb.addrOfLocal(slot, pt)
		if pt.IsAggregate() {
			src := fb.cur.NewValue(OpParamAddr, PtrType(pt))
			src.AuxInt = int64(paramIdx)
			cp := fb.cur.NewValue(OpMemCopy, VoidType, dst, src)
			cp.AuxInt = int64(pt.Size)
		} else {
			pval := fb.cur.NewValue(OpParam, pt)
			pval.AuxInt = int64(paramIdx)
			fb.cur.NewValue(OpStore, VoidType, dst, pval)
		}
		paramIdx++
	}

	if decl.Recv != nil {
		for _, field := range decl.Recv.List {
			if len(field.Names) == 0 {
				paramIdx++
			} else {
				for _, n := range field.Names {
					v, _ := fb.pkg.TypesInfo.Defs[n].(*types.Var)
					bindParam(v)
				}
			}
		}
	}
	if decl.Type != nil && decl.Type.Params != nil {
		for _, field := range decl.Type.Params.List {
			if len(field.Names) == 0 {
				paramIdx++
			} else {
				for _, n := range field.Names {
					v, _ := fb.pkg.TypesInfo.Defs[n].(*types.Var)
					bindParam(v)
				}
			}
		}
	}

	// Track aggregate out-pointer parameter indices and named return variables.
	if decl.Type != nil && decl.Type.Results != nil {
		outParamIdx := paramIdx
		for _, field := range decl.Type.Results.List {
			goFT := fb.pkg.TypesInfo.TypeOf(field.Type)
			ft := fb.l.goTypeToIR(goFT)
			count := len(field.Names)
			if count == 0 {
				count = 1
			}
			for i := 0; i < count; i++ {
				fb.resultGoTypes = append(fb.resultGoTypes, goFT)
				if ft.IsAggregate() {
					fb.outParams = append(fb.outParams, outParamIdx)
					outParamIdx++
				} else {
					fb.outParams = append(fb.outParams, -1)
				}
				var rv *types.Var
				if i < len(field.Names) {
					rv, _ = fb.pkg.TypesInfo.Defs[field.Names[i]].(*types.Var)
					if rv != nil {
						slot := fb.fn.AddLocal(rv.Name(), ft)
						fb.locals[rv] = slot
						fb.zeroLocal(slot, ft)
					}
				}
				fb.retVars = append(fb.retVars, rv)
			}
		}
	}

	if err := fb.lowerBlock(decl.Body); err != nil {
		return err
	}
	if fb.cur.Term.Kind == TermNone {
		if len(fb.fn.Results) == 0 {
			fb.cur.Term = Terminator{Kind: TermRet}
		} else if fb.hasAllNamedReturns() {
			vals, err := fb.collectNamedReturns()
			if err != nil {
				return err
			}
			fb.cur.Term = Terminator{Kind: TermRet, Results: vals}
		} else {
			fb.cur.Term = Terminator{Kind: TermTrap, TrapMsg: "unreachable end of non-void function"}
		}
	}
	_ = fnObj
	return nil
}

func (fb *funcBuilder) hasAllNamedReturns() bool {
	if len(fb.retVars) == 0 {
		return false
	}
	for _, rv := range fb.retVars {
		if rv == nil {
			return false
		}
	}
	return true
}

func (fb *funcBuilder) collectNamedReturns() ([]*Value, error) {
	var scalarRets []*Value
	for i, rv := range fb.retVars {
		if rv == nil {
			continue
		}
		rt := fb.l.goTypeToIR(rv.Type())
		slot := fb.locals[rv]
		addr := fb.addrOfLocal(slot, rt)
		if outIdx := fb.outParams[i]; outIdx >= 0 {
			outPtr := fb.cur.NewValue(OpParam, PtrType(rt))
			outPtr.AuxInt = int64(outIdx)
			cp := fb.cur.NewValue(OpMemCopy, VoidType, outPtr, addr)
			cp.AuxInt = int64(rt.Size)
		} else {
			scalarRets = append(scalarRets, fb.cur.NewValue(OpLoad, rt, addr))
		}
	}
	return scalarRets, nil
}

func (fb *funcBuilder) addrOfLocal(slot int, elemType *Type) *Value {
	v := fb.cur.NewValue(OpAddrLocal, PtrType(elemType))
	v.AuxInt = int64(slot)
	return v
}

func (fb *funcBuilder) zeroLocal(slot int, t *Type) {
	addr := fb.addrOfLocal(slot, t)
	if t.IsScalar() {
		fb.cur.NewValue(OpStore, VoidType, addr, fb.cur.ConstInt(t, 0))
	} else {
		mz := fb.cur.NewValue(OpMemZero, VoidType, addr)
		mz.AuxInt = int64(t.Size)
	}
}

func (fb *funcBuilder) allocTemp(name string, t *Type) (int, *Value) {
	slot := fb.fn.AddLocal(name, t)
	addr := fb.addrOfLocal(slot, t)
	return slot, addr
}

func (fb *funcBuilder) lowerBlock(blk *ast.BlockStmt) error {
	for _, stmt := range blk.List {
		if fb.cur.Term.Kind != TermNone {
			if _, isLabeled := stmt.(*ast.LabeledStmt); !isLabeled {
				continue
			}
		}
		if err := fb.lowerStmt(stmt, ""); err != nil {
			return err
		}
	}
	return nil
}

func (fb *funcBuilder) lowerStmt(stmt ast.Stmt, label string) error {
	if fb.l.foldedInitLoops[stmt] {
		return nil
	}
	switch st := stmt.(type) {
	case *ast.EmptyStmt:
		return nil
	case *ast.BlockStmt:
		return fb.lowerBlock(st)
	case *ast.LabeledStmt:
		if isLoopOrSwitch(st.Stmt) {
			return fb.lowerStmt(st.Stmt, st.Label.Name)
		}
		lblBlk := fb.getOrCreateLabel(st.Label.Name)
		if fb.cur.Term.Kind == TermNone {
			fb.cur.Term = Terminator{Kind: TermJump, Target: lblBlk}
		}
		fb.cur = lblBlk
		return fb.lowerStmt(st.Stmt, "")
	case *ast.DeclStmt:
		gd, ok := st.Decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			return nil
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				v, _ := fb.pkg.TypesInfo.Defs[name].(*types.Var)
				if v == nil || name.Name == "_" {
					if i < len(vs.Values) {
						if _, err := fb.lowerExpr(vs.Values[i]); err != nil {
							return err
						}
					}
					continue
				}
				irT := fb.l.goTypeToIR(v.Type())
				slot := fb.fn.AddLocal(v.Name(), irT)
				fb.locals[v] = slot
				if i < len(vs.Values) {
					addr := fb.addrOfLocal(slot, irT)
					if isFloat32Type(v.Type()) {
						fv, err := fb.lowerFloat32AsColorScaledI32(vs.Values[i])
						if err != nil {
							return err
						}
						fb.cur.NewValue(OpStore, VoidType, addr, fb.convertIfNeeded(fv, irT))
					} else if err := fb.assignExprToAddr(addr, irT, vs.Values[i], v.Type()); err != nil {
						return err
					}
				} else {
					fb.zeroLocal(slot, irT)
				}
			}
		}
		return nil

	case *ast.ExprStmt:
		_, err := fb.lowerExpr(st.X)
		return err

	case *ast.IncDecStmt:
		return fb.lowerIncDec(st)

	case *ast.AssignStmt:
		return fb.lowerAssign(st)

	case *ast.IfStmt:
		return fb.lowerIf(st)

	case *ast.ForStmt:
		return fb.lowerFor(st, label)

	case *ast.RangeStmt:
		return fb.lowerRange(st, label)

	case *ast.SwitchStmt:
		return fb.lowerSwitch(st, label)

	case *ast.BranchStmt:
		return fb.lowerBranch(st)

	case *ast.ReturnStmt:
		return fb.lowerReturn(st)

	default:
		return fmt.Errorf("ir: unsupported statement %T", stmt)
	}
}

func isLoopOrSwitch(st ast.Stmt) bool {
	switch st.(type) {
	case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt:
		return true
	}
	return false
}

func (fb *funcBuilder) getOrCreateLabel(name string) *BasicBlock {
	if b, ok := fb.labels[name]; ok {
		return b
	}
	b := fb.fn.NewBlock("lbl_" + name)
	fb.labels[name] = b
	return b
}

func (fb *funcBuilder) lowerIncDec(st *ast.IncDecStmt) error {
	if idx, ok := unwrapASTParen(st.X).(*ast.IndexExpr); ok {
		if xT := fb.pkg.TypesInfo.TypeOf(idx.X); xT != nil {
			if mt, isMap := xT.Underlying().(*types.Map); isMap {
				return fb.lowerMapIncDec(idx, mt, st.Tok)
			}
		}
	}
	addr, elemType, err := fb.lowerAddr(st.X)
	if err != nil {
		return err
	}
	curVal := fb.cur.NewValue(OpLoad, elemType, addr)
	one := fb.cur.ConstInt(elemType, 1)
	op := OpAdd
	if st.Tok == token.DEC {
		op = OpSub
	}
	nextVal := fb.cur.NewValue(op, elemType, curVal, one)
	fb.cur.NewValue(OpStore, VoidType, addr, nextVal)
	return nil
}

func (fb *funcBuilder) lowerAssign(st *ast.AssignStmt) error {
	// Compound assignment (+=, -=, |=, ...).
	if st.Tok != token.ASSIGN && st.Tok != token.DEFINE {
		if idx, ok := unwrapASTParen(st.Lhs[0]).(*ast.IndexExpr); ok {
			if xT := fb.pkg.TypesInfo.TypeOf(idx.X); xT != nil {
				if mt, isMap := xT.Underlying().(*types.Map); isMap {
					return fb.lowerMapCompoundAssign(idx, mt, st.Tok, st.Rhs[0])
				}
			}
		}
		addr, lhsT, err := fb.lowerAddr(st.Lhs[0])
		if err != nil {
			return err
		}
		lhsVal := fb.cur.NewValue(OpLoad, lhsT, addr)
		rhsVal, err := fb.lowerExpr(st.Rhs[0])
		if err != nil {
			return err
		}
		op, err := compoundAssignOp(st.Tok, lhsT.IsSigned())
		if err != nil {
			return err
		}
		if st.Tok == token.AND_NOT_ASSIGN {
			inv := fb.cur.NewValue(OpNot, lhsT, fb.convertIfNeeded(rhsVal, lhsT))
			res := fb.cur.NewValue(OpAnd, lhsT, lhsVal, inv)
			fb.cur.NewValue(OpStore, VoidType, addr, res)
			return nil
		}
		if op == OpShl || op == OpShr || op == OpSar {
			rhsVal = fb.convertIfNeeded(rhsVal, U32Type)
		} else {
			rhsVal = fb.convertIfNeeded(rhsVal, lhsT)
		}
		res := fb.cur.NewValue(op, lhsT, lhsVal, rhsVal)
		fb.cur.NewValue(OpStore, VoidType, addr, res)
		return nil
	}

	// Ensure all := variables have LocalSlots before evaluating RHS.
	if st.Tok == token.DEFINE {
		for _, lhs := range st.Lhs {
			if id, ok := unwrapASTParen(lhs).(*ast.Ident); ok && id.Name != "_" {
				if v, ok := fb.pkg.TypesInfo.Defs[id].(*types.Var); ok {
					if _, exists := fb.locals[v]; !exists {
						irT := fb.l.goTypeToIR(v.Type())
						fb.locals[v] = fb.fn.AddLocal(v.Name(), irT)
					}
				}
			}
		}
	}

	// Handle multi-return call or map lookup: a, b := fn(...) or v, ok := m[k]
	if len(st.Lhs) > 1 && len(st.Rhs) == 1 {
		if idx, ok := unwrapASTParen(st.Rhs[0]).(*ast.IndexExpr); ok {
			if xT := fb.pkg.TypesInfo.TypeOf(idx.X); xT != nil {
				if mt, isMap := xT.Underlying().(*types.Map); isMap {
					val, okVal, valIR, err := fb.lowerMapGetCall(idx, mt)
					if err != nil {
						return err
					}
					if len(st.Lhs) >= 1 && !isBlankIdent(st.Lhs[0]) {
						addr0, lhs0T, err := fb.lowerAddr(st.Lhs[0])
						if err != nil {
							return err
						}
						if valIR.IsAggregate() {
							cp := fb.cur.NewValue(OpMemCopy, VoidType, addr0, val)
							cp.AuxInt = int64(lhs0T.Size)
						} else {
							fb.cur.NewValue(OpStore, VoidType, addr0, fb.convertIfNeeded(val, lhs0T))
						}
					}
					if len(st.Lhs) >= 2 && !isBlankIdent(st.Lhs[1]) {
						addr1, lhs1T, err := fb.lowerAddr(st.Lhs[1])
						if err != nil {
							return err
						}
						fb.cur.NewValue(OpStore, VoidType, addr1, fb.convertIfNeeded(okVal, lhs1T))
					}
					return nil
				}
			}
		}
		if ta, ok := unwrapASTParen(st.Rhs[0]).(*ast.TypeAssertExpr); ok {
			valPtr, _, err := fb.lowerAggregatePtr(ta.X)
			if err != nil {
				return err
			}
			if len(st.Lhs) >= 1 && !isBlankIdent(st.Lhs[0]) {
				addr0, lhs0T, err := fb.lowerAddr(st.Lhs[0])
				if err != nil {
					return err
				}
				if lhs0T.IsAggregate() {
					cp := fb.cur.NewValue(OpMemCopy, VoidType, addr0, valPtr)
					cp.AuxInt = int64(lhs0T.Size)
				} else {
					fb.cur.NewValue(OpStore, VoidType, addr0, fb.convertIfNeeded(valPtr, lhs0T))
				}
			}
			if len(st.Lhs) >= 2 && !isBlankIdent(st.Lhs[1]) {
				addr1, lhs1T, err := fb.lowerAddr(st.Lhs[1])
				if err != nil {
					return err
				}
				fb.cur.NewValue(OpStore, VoidType, addr1, fb.convertIfNeeded(fb.cur.ConstInt(BoolType, 1), lhs1T))
			}
			return nil
		}
		call, ok := unwrapASTParen(st.Rhs[0]).(*ast.CallExpr)
		if !ok {
			return fmt.Errorf("ir: expected multi-return call in assignment")
		}
		vals, goTypes, err := fb.lowerCallValues(call)
		if err != nil {
			return err
		}
		for i, lhs := range st.Lhs {
			if isBlankIdent(lhs) || i >= len(vals) {
				continue
			}
			addr, lhsT, err := fb.lowerAddr(lhs)
			if err != nil {
				return err
			}
			if lhsT.IsAggregate() {
				cp := fb.cur.NewValue(OpMemCopy, VoidType, addr, vals[i])
				cp.AuxInt = int64(lhsT.Size)
			} else {
				v := fb.convertIfNeeded(vals[i], lhsT)
				fb.cur.NewValue(OpStore, VoidType, addr, v)
			}
			_ = goTypes
		}
		return nil
	}

	// Handle single aggregate assignment of a composite literal (T{} or T{f: v, ...}) in place without a stack temp.
	if len(st.Lhs) == 1 && len(st.Rhs) == 1 && !isBlankIdent(st.Lhs[0]) {
		isMapIdx := false
		if idx, ok := unwrapASTParen(st.Lhs[0]).(*ast.IndexExpr); ok {
			if xT := fb.pkg.TypesInfo.TypeOf(idx.X); xT != nil {
				_, isMapIdx = xT.Underlying().(*types.Map)
			}
		}
		if !isMapIdx {
			if cl, ok := unwrapASTParen(st.Rhs[0]).(*ast.CompositeLit); ok {
				addr, lhsT, err := fb.lowerAddr(st.Lhs[0])
				if err != nil {
					return err
				}
				if lhsT.IsAggregate() {
					if len(cl.Elts) == 0 {
						mz := fb.cur.NewValue(OpMemZero, VoidType, addr)
						mz.AuxInt = int64(lhsT.Size)
						return nil
					}
					done, err := fb.tryAssignCompositeLitInPlace(addr, lhsT, cl, fb.pkg.TypesInfo.TypeOf(st.Lhs[0]))
					if err != nil {
						return err
					}
					if done {
						return nil
					}
				}
			}
		}
	}

	// Evaluate all RHS expressions into values/pointers before storing (preserves swap semantics).
	type rhsEval struct {
		val    *Value
		irType *Type
		goType types.Type
	}
	evals := make([]rhsEval, len(st.Rhs))
	for i, rhs := range st.Rhs {
		var lhsGoT types.Type
		if i < len(st.Lhs) && !isBlankIdent(st.Lhs[i]) {
			lhsGoT = fb.pkg.TypesInfo.TypeOf(st.Lhs[i])
		}
		goT := fb.pkg.TypesInfo.TypeOf(rhs)
		irT := fb.l.goTypeToIR(goT)
		if lhsGoT != nil && types.Identical(lhsGoT, fb.l.errorType) {
			v, err := fb.lowerExprAs(rhs, lhsGoT)
			if err != nil {
				return err
			}
			evals[i] = rhsEval{val: v, irType: I32Type, goType: lhsGoT}
		} else if (lhsGoT != nil && isFloat32Type(lhsGoT)) || isFloat32Type(goT) {
			v, err := fb.lowerFloat32AsColorScaledI32(rhs)
			if err != nil {
				return err
			}
			evals[i] = rhsEval{val: v, irType: I32Type, goType: goT}
		} else if irT.IsAggregate() {
			ptr, _, err := fb.lowerAggregatePtr(rhs)
			if err != nil {
				return err
			}
			if len(st.Rhs) > 1 && irT.Size > 0 {
				_, tmpAddr := fb.allocTemp("__assign_rhs", irT)
				cp := fb.cur.NewValue(OpMemCopy, VoidType, tmpAddr, ptr)
				cp.AuxInt = int64(irT.Size)
				ptr = tmpAddr
			}
			evals[i] = rhsEval{val: ptr, irType: irT, goType: goT}
		} else {
			v, err := fb.lowerExpr(rhs)
			if err != nil {
				return err
			}
			evals[i] = rhsEval{val: v, irType: irT, goType: goT}
		}
	}

	for i, lhs := range st.Lhs {
		if isBlankIdent(lhs) {
			continue
		}
		if idx, ok := unwrapASTParen(lhs).(*ast.IndexExpr); ok {
			if xT := fb.pkg.TypesInfo.TypeOf(idx.X); xT != nil {
				if mt, isMap := xT.Underlying().(*types.Map); isMap {
					if err := fb.lowerMapSetCall(idx, mt, nil, evals[i].val); err != nil {
						return err
					}
					continue
				}
			}
		}
		addr, lhsT, err := fb.lowerAddr(lhs)
		if err != nil {
			return err
		}
		ev := evals[i]
		if lhsT.IsAggregate() {
			cp := fb.cur.NewValue(OpMemCopy, VoidType, addr, ev.val)
			cp.AuxInt = int64(lhsT.Size)
		} else {
			v := fb.convertIfNeeded(ev.val, lhsT)
			fb.cur.NewValue(OpStore, VoidType, addr, v)
		}
	}
	return nil
}

func (fb *funcBuilder) assignExprToAddr(dst *Value, dstType *Type, rhs ast.Expr, lhsGoType types.Type) error {
	if dstType.IsAggregate() {
		if cl, ok := unwrapASTParen(rhs).(*ast.CompositeLit); ok {
			if len(cl.Elts) == 0 {
				mz := fb.cur.NewValue(OpMemZero, VoidType, dst)
				mz.AuxInt = int64(dstType.Size)
				return nil
			}
			done, err := fb.tryAssignCompositeLitInPlace(dst, dstType, cl, lhsGoType)
			if err != nil {
				return err
			}
			if done {
				return nil
			}
		}
		srcPtr, _, err := fb.lowerAggregatePtr(rhs)
		if err != nil {
			return err
		}
		cp := fb.cur.NewValue(OpMemCopy, VoidType, dst, srcPtr)
		cp.AuxInt = int64(dstType.Size)
		return nil
	}
	v, err := fb.lowerExprAs(rhs, lhsGoType)
	if err != nil {
		return err
	}
	v = fb.convertIfNeeded(v, dstType)
	fb.cur.NewValue(OpStore, VoidType, dst, v)
	return nil
}

func compoundAssignOp(tok token.Token, signed bool) (OpKind, error) {
	switch tok {
	case token.ADD_ASSIGN:
		return OpAdd, nil
	case token.SUB_ASSIGN:
		return OpSub, nil
	case token.MUL_ASSIGN:
		return OpMul, nil
	case token.QUO_ASSIGN:
		return OpDiv, nil
	case token.REM_ASSIGN:
		return OpMod, nil
	case token.AND_ASSIGN:
		return OpAnd, nil
	case token.OR_ASSIGN:
		return OpOr, nil
	case token.XOR_ASSIGN:
		return OpXor, nil
	case token.AND_NOT_ASSIGN:
		return OpAnd, nil
	case token.SHL_ASSIGN:
		return OpShl, nil
	case token.SHR_ASSIGN:
		if signed {
			return OpSar, nil
		}
		return OpShr, nil
	default:
		return OpInvalid, fmt.Errorf("ir: unsupported compound assign token %s", tok)
	}
}

func isBlankIdent(e ast.Expr) bool {
	id, ok := unwrapASTParen(e).(*ast.Ident)
	return ok && id.Name == "_"
}

func (fb *funcBuilder) lowerIf(st *ast.IfStmt) error {
	if st.Init != nil {
		if err := fb.lowerStmt(st.Init, ""); err != nil {
			return err
		}
	}
	condVal, err := fb.lowerExpr(st.Cond)
	if err != nil {
		return err
	}
	thenBlk := fb.fn.NewBlock("if_then")
	mergeBlk := fb.fn.NewBlock("if_merge")
	elseBlk := mergeBlk
	if st.Else != nil {
		elseBlk = fb.fn.NewBlock("if_else")
	}

	fb.cur.Term = Terminator{
		Kind: TermIf,
		Cond: condVal,
		Then: thenBlk,
		Else: elseBlk,
	}

	fb.cur = thenBlk
	if err := fb.lowerBlock(st.Body); err != nil {
		return err
	}
	thenFallsThrough := fb.cur.Term.Kind == TermNone
	if thenFallsThrough {
		fb.cur.Term = Terminator{Kind: TermJump, Target: mergeBlk}
	}

	elseFallsThrough := true
	if st.Else != nil {
		elseFallsThrough = false
		fb.cur = elseBlk
		if err := fb.lowerStmt(st.Else, ""); err != nil {
			return err
		}
		if fb.cur.Term.Kind == TermNone {
			elseFallsThrough = true
			fb.cur.Term = Terminator{Kind: TermJump, Target: mergeBlk}
		}
	}

	if !thenFallsThrough && !elseFallsThrough {
		// Unreachable merge block still gets a safe TermRet/TermTrap if ever inspected,
		// or keep it omitted from Blocks if unused. Keep current block as mergeBlk if needed.
		mergeBlk.Term = Terminator{Kind: TermTrap, TrapMsg: "unreachable"}
	}
	fb.cur = mergeBlk
	return nil
}

func (fb *funcBuilder) lowerFor(st *ast.ForStmt, label string) error {
	if st.Init != nil {
		if err := fb.lowerStmt(st.Init, ""); err != nil {
			return err
		}
	}
	condBlk := fb.fn.NewBlock("for_cond")
	bodyBlk := fb.fn.NewBlock("for_body")
	postBlk := fb.fn.NewBlock("for_post")
	exitBlk := fb.fn.NewBlock("for_exit")

	fb.cur.Term = Terminator{Kind: TermJump, Target: condBlk}

	fb.cur = condBlk
	if st.Cond != nil {
		condVal, err := fb.lowerExpr(st.Cond)
		if err != nil {
			return err
		}
		fb.cur.Term = Terminator{Kind: TermIf, Cond: condVal, Then: bodyBlk, Else: exitBlk}
	} else {
		fb.cur.Term = Terminator{Kind: TermJump, Target: bodyBlk}
	}

	continueTarget := postBlk
	if st.Post == nil {
		continueTarget = condBlk
	}
	fb.loops = append(fb.loops, loopTarget{breakBlk: exitBlk, continueBlk: continueTarget, label: label})

	fb.cur = bodyBlk
	if err := fb.lowerBlock(st.Body); err != nil {
		return err
	}
	if fb.cur.Term.Kind == TermNone {
		fb.cur.Term = Terminator{Kind: TermJump, Target: continueTarget}
	}

	fb.loops = fb.loops[:len(fb.loops)-1]

	fb.cur = postBlk
	if st.Post != nil {
		if err := fb.lowerStmt(st.Post, ""); err != nil {
			return err
		}
	}
	fb.cur.Term = Terminator{Kind: TermJump, Target: condBlk}

	fb.cur = exitBlk
	return nil
}

func (fb *funcBuilder) lowerRange(st *ast.RangeStmt, label string) error {
	xType := fb.pkg.TypesInfo.TypeOf(st.X)
	if xType == nil {
		return fmt.Errorf("ir: range expression missing type")
	}

	// Determine iteration limit N and optional element access.
	var limitVal *Value
	var elemBase *Value
	var elemIRType *Type
	var elemStride uint32
	isIntRange := false

	switch ty := xType.Underlying().(type) {
	case *types.Basic:
		if ty.Kind() == types.String {
			addr, _, err := fb.lowerAggregatePtr(st.X)
			if err != nil {
				return err
			}
			elemBase = fb.loadStructField(addr, StringType(), 0)
			limitVal = fb.loadStructField(addr, StringType(), 1)
			elemIRType = U8Type
			elemStride = 1
		} else {
			v, err := fb.lowerExpr(st.X)
			if err != nil {
				return err
			}
			limitVal = fb.convertIfNeeded(v, I32Type)
			isIntRange = true
		}
	case *types.Array:
		addr, _, err := fb.lowerAggregatePtr(st.X)
		if err != nil {
			return err
		}
		elemIRType = fb.l.goTypeToIR(ty.Elem())
		elemStride = AlignUp(elemIRType.Size, elemIRType.Align)
		elemBase = fb.cur.NewValue(OpPtrAdd, PtrType(elemIRType), addr, fb.cur.ConstInt(I32Type, 0))
		limitVal = fb.cur.ConstInt(I32Type, ty.Len())
	case *types.Pointer:
		if arr, ok := ty.Elem().Underlying().(*types.Array); ok {
			addr, err := fb.lowerExpr(st.X)
			if err != nil {
				return err
			}
			elemIRType = fb.l.goTypeToIR(arr.Elem())
			elemStride = AlignUp(elemIRType.Size, elemIRType.Align)
			elemBase = fb.cur.NewValue(OpPtrAdd, PtrType(elemIRType), addr, fb.cur.ConstInt(I32Type, 0))
			limitVal = fb.cur.ConstInt(I32Type, arr.Len())
		}
	case *types.Slice:
		addr, _, err := fb.lowerAggregatePtr(st.X)
		if err != nil {
			return err
		}
		slType := SliceType(fb.l.goTypeToIR(ty.Elem()))
		elemBase = fb.loadStructField(addr, slType, 0)
		limitVal = fb.loadStructField(addr, slType, 1)
		elemIRType = slType.Elem
		elemStride = AlignUp(elemIRType.Size, elemIRType.Align)
	case *types.Map:
		return fb.lowerMapRange(st, ty, label)
	default:
		return fmt.Errorf("ir: unsupported range target type %s", xType.String())
	}

	idxSlot, idxAddr := fb.allocTemp("__range_idx", I32Type)
	fb.cur.NewValue(OpStore, VoidType, idxAddr, fb.cur.ConstInt(I32Type, 0))
	limitSlot, limitAddr := fb.allocTemp("__range_len", I32Type)
	fb.cur.NewValue(OpStore, VoidType, limitAddr, limitVal)
	_ = idxSlot
	_ = limitSlot

	condBlk := fb.fn.NewBlock("range_cond")
	bodyBlk := fb.fn.NewBlock("range_body")
	postBlk := fb.fn.NewBlock("range_post")
	exitBlk := fb.fn.NewBlock("range_exit")

	fb.cur.Term = Terminator{Kind: TermJump, Target: condBlk}

	fb.cur = condBlk
	curIdx := fb.cur.NewValue(OpLoad, I32Type, fb.addrOfLocal(idxSlot, I32Type))
	curLim := fb.cur.NewValue(OpLoad, I32Type, fb.addrOfLocal(limitSlot, I32Type))
	cond := fb.cur.NewValue(OpCmp, BoolType, curIdx, curLim)
	cond.AuxCond = CondLT
	fb.cur.Term = Terminator{Kind: TermIf, Cond: cond, Then: bodyBlk, Else: exitBlk}

	fb.loops = append(fb.loops, loopTarget{breakBlk: exitBlk, continueBlk: postBlk, label: label})
	fb.cur = bodyBlk

	iterIdx := fb.cur.NewValue(OpLoad, I32Type, fb.addrOfLocal(idxSlot, I32Type))
	if st.Key != nil && !isBlankIdent(st.Key) {
		if st.Tok == token.DEFINE {
			if id, ok := unwrapASTParen(st.Key).(*ast.Ident); ok {
				if v, ok := fb.pkg.TypesInfo.Defs[id].(*types.Var); ok {
					fb.locals[v] = fb.fn.AddLocal(v.Name(), fb.l.goTypeToIR(v.Type()))
				}
			}
		}
		kAddr, kT, err := fb.lowerAddr(st.Key)
		if err != nil {
			return err
		}
		fb.cur.NewValue(OpStore, VoidType, kAddr, fb.convertIfNeeded(iterIdx, kT))
	}
	if !isIntRange && st.Value != nil && !isBlankIdent(st.Value) {
		if st.Tok == token.DEFINE {
			if id, ok := unwrapASTParen(st.Value).(*ast.Ident); ok {
				if v, ok := fb.pkg.TypesInfo.Defs[id].(*types.Var); ok {
					fb.locals[v] = fb.fn.AddLocal(v.Name(), fb.l.goTypeToIR(v.Type()))
				}
			}
		}
		vAddr, vT, err := fb.lowerAddr(st.Value)
		if err != nil {
			return err
		}
		srcPtr := fb.cur.NewValue(OpIndexPtr, PtrType(elemIRType), elemBase, iterIdx)
		srcPtr.AuxInt = int64(elemStride)
		if vT.IsAggregate() {
			cp := fb.cur.NewValue(OpMemCopy, VoidType, vAddr, srcPtr)
			cp.AuxInt = int64(vT.Size)
		} else {
			elemVal := fb.cur.NewValue(OpLoad, elemIRType, srcPtr)
			fb.cur.NewValue(OpStore, VoidType, vAddr, fb.convertIfNeeded(elemVal, vT))
		}
	}

	if err := fb.lowerBlock(st.Body); err != nil {
		return err
	}
	if fb.cur.Term.Kind == TermNone {
		fb.cur.Term = Terminator{Kind: TermJump, Target: postBlk}
	}
	fb.loops = fb.loops[:len(fb.loops)-1]

	fb.cur = postBlk
	nextIdx := fb.cur.NewValue(OpAdd, I32Type,
		fb.cur.NewValue(OpLoad, I32Type, fb.addrOfLocal(idxSlot, I32Type)),
		fb.cur.ConstInt(I32Type, 1))
	fb.cur.NewValue(OpStore, VoidType, fb.addrOfLocal(idxSlot, I32Type), nextIdx)
	fb.cur.Term = Terminator{Kind: TermJump, Target: condBlk}

	fb.cur = exitBlk
	return nil
}

func (fb *funcBuilder) lowerSwitch(st *ast.SwitchStmt, label string) error {
	if st.Init != nil {
		if err := fb.lowerStmt(st.Init, ""); err != nil {
			return err
		}
	}
	exitBlk := fb.fn.NewBlock("sw_exit")
	fb.loops = append(fb.loops, loopTarget{breakBlk: exitBlk, label: label})

	var tagVal *Value
	var tagType *Type
	if st.Tag != nil {
		var err error
		tagVal, err = fb.lowerExpr(st.Tag)
		if err != nil {
			return err
		}
		tagType = tagVal.Type
	}

	var allClauses []*ast.CaseClause
	var clauseBlks []*BasicBlock
	var caseClauses []*ast.CaseClause
	var caseBlks []*BasicBlock
	defaultBlk := exitBlk

	for _, stmt := range st.Body.List {
		cc, ok := stmt.(*ast.CaseClause)
		if !ok {
			continue
		}
		allClauses = append(allClauses, cc)
		if len(cc.List) == 0 {
			defaultBlk = fb.fn.NewBlock("sw_default")
			clauseBlks = append(clauseBlks, defaultBlk)
		} else {
			blk := fb.fn.NewBlock(fmt.Sprintf("sw_case_%d", len(caseClauses)))
			caseClauses = append(caseClauses, cc)
			caseBlks = append(caseBlks, blk)
			clauseBlks = append(clauseBlks, blk)
		}
	}

	// Lower dispatch chain as explicit comparisons so TermSwitch or complex expressions work uniformly.
	if st.Tag != nil && tagType.IsScalar() {
		allConst := true
		var swCases []SwitchCase
		seenCases := make(map[int64]bool)
		for i, cc := range caseClauses {
			for _, expr := range cc.List {
				tv, ok := fb.pkg.TypesInfo.Types[expr]
				if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
					allConst = false
					break
				}
				cval, okInt := constant.Int64Val(tv.Value)
				if !okInt {
					allConst = false
					break
				}
				if isEbitenKeyType(fb.pkg.TypesInfo.TypeOf(expr)) {
					cval = int64(mapEbitenKeyToPadMask(cval))
				}
				if seenCases[cval] {
					allConst = false
					break
				}
				seenCases[cval] = true
				swCases = append(swCases, SwitchCase{Value: cval, Target: caseBlks[i]})
			}
			if !allConst {
				break
			}
		}
		if allConst && len(swCases) > 0 {
			fb.cur.Term = Terminator{
				Kind:    TermSwitch,
				Tag:     tagVal,
				Cases:   swCases,
				Default: defaultBlk,
			}
		} else {
			if err := fb.lowerSwitchChain(tagVal, tagType, caseClauses, caseBlks, defaultBlk); err != nil {
				return err
			}
		}
	} else {
		if err := fb.lowerSwitchChain(tagVal, tagType, caseClauses, caseBlks, defaultBlk); err != nil {
			return err
		}
	}

	for i, cc := range allClauses {
		var nextBlk *BasicBlock
		if i+1 < len(allClauses) {
			nextBlk = clauseBlks[i+1]
		}
		fb.loops[len(fb.loops)-1].fallthroughBlk = nextBlk
		fb.cur = clauseBlks[i]
		for _, stmt := range cc.Body {
			if fb.cur.Term.Kind != TermNone {
				break
			}
			if err := fb.lowerStmt(stmt, ""); err != nil {
				return err
			}
		}
		if fb.cur.Term.Kind == TermNone {
			fb.cur.Term = Terminator{Kind: TermJump, Target: exitBlk}
		}
	}

	fb.loops = fb.loops[:len(fb.loops)-1]
	fb.cur = exitBlk
	return nil
}

func (fb *funcBuilder) lowerSwitchChain(tagVal *Value, tagType *Type, clauses []*ast.CaseClause, blks []*BasicBlock, defaultBlk *BasicBlock) error {
	for i, cc := range clauses {
		for j, expr := range cc.List {
			var cond *Value
			if tagVal == nil {
				var err error
				cond, err = fb.lowerExpr(expr)
				if err != nil {
					return err
				}
			} else {
				rhs, err := fb.lowerExpr(expr)
				if err != nil {
					return err
				}
				rhs = fb.convertIfNeeded(rhs, tagType)
				cond = fb.cur.NewValue(OpCmp, BoolType, tagVal, rhs)
				cond.AuxCond = CondEQ
			}
			nextTest := defaultBlk
			if i+1 < len(clauses) || j+1 < len(cc.List) {
				nextTest = fb.fn.NewBlock("sw_next")
			}
			fb.cur.Term = Terminator{Kind: TermIf, Cond: cond, Then: blks[i], Else: nextTest}
			if nextTest == defaultBlk {
				return nil
			}
			fb.cur = nextTest
		}
	}
	if fb.cur.Term.Kind == TermNone {
		fb.cur.Term = Terminator{Kind: TermJump, Target: defaultBlk}
	}
	return nil
}

func (fb *funcBuilder) lowerBranch(st *ast.BranchStmt) error {
	if st.Tok == token.GOTO && st.Label != nil {
		fb.cur.Term = Terminator{Kind: TermJump, Target: fb.getOrCreateLabel(st.Label.Name)}
		return nil
	}
	if st.Tok == token.FALLTHROUGH {
		for i := len(fb.loops) - 1; i >= 0; i-- {
			if fb.loops[i].fallthroughBlk != nil {
				fb.cur.Term = Terminator{Kind: TermJump, Target: fb.loops[i].fallthroughBlk}
				return nil
			}
		}
		return fmt.Errorf("ir: unresolved %s statement", st.Tok)
	}
	lbl := ""
	if st.Label != nil {
		lbl = st.Label.Name
	}
	for i := len(fb.loops) - 1; i >= 0; i-- {
		lt := fb.loops[i]
		if lbl != "" && lt.label != lbl {
			continue
		}
		if st.Tok == token.BREAK && lt.breakBlk != nil {
			fb.cur.Term = Terminator{Kind: TermJump, Target: lt.breakBlk}
			return nil
		}
		if st.Tok == token.CONTINUE && lt.continueBlk != nil {
			fb.cur.Term = Terminator{Kind: TermJump, Target: lt.continueBlk}
			return nil
		}
	}
	return fmt.Errorf("ir: unresolved %s statement", st.Tok)
}

func (fb *funcBuilder) lowerReturn(st *ast.ReturnStmt) error {
	if len(st.Results) == 0 {
		vals, err := fb.collectNamedReturns()
		if err != nil {
			return err
		}
		fb.cur.Term = Terminator{Kind: TermRet, Results: vals}
		return nil
	}

	var exprs []ast.Expr
	var retVals []*Value
	if len(st.Results) == 1 && len(fb.outParams) > 1 {
		call, ok := unwrapASTParen(st.Results[0]).(*ast.CallExpr)
		if !ok {
			return fmt.Errorf("ir: multi-value return expects call expression")
		}
		vals, _, err := fb.lowerCallValues(call)
		if err != nil {
			return err
		}
		retVals = vals
	} else {
		exprs = st.Results
	}

	var scalarRets []*Value
	for i := 0; i < len(fb.outParams); i++ {
		outIdx := fb.outParams[i]
		goResT := fb.resultGoTypes[i]
		irResT := fb.l.goTypeToIR(goResT)
		if outIdx >= 0 {
			outPtr := fb.cur.NewValue(OpParam, PtrType(irResT))
			outPtr.AuxInt = int64(outIdx)
			if retVals != nil {
				cp := fb.cur.NewValue(OpMemCopy, VoidType, outPtr, retVals[i])
				cp.AuxInt = int64(irResT.Size)
			} else if err := fb.assignExprToAddr(outPtr, irResT, exprs[i], goResT); err != nil {
				return err
			}
		} else {
			var v *Value
			if retVals != nil {
				v = retVals[i]
			} else {
				var err error
				v, err = fb.lowerExprAs(exprs[i], goResT)
				if err != nil {
					return err
				}
			}
			scalarRets = append(scalarRets, fb.convertIfNeeded(v, irResT))
		}
	}

	fb.cur.Term = Terminator{Kind: TermRet, Results: scalarRets}
	return nil
}
