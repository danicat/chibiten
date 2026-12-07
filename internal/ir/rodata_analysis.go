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
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/internal/analysis"
)

func (l *lowerer) roAnalyzer() *analysis.ROAnalyzer {
	if l.ro == nil {
		l.ro = analysis.NewROAnalyzer(l.pkgs, l.isExprUseReadOnly, l.isLocalVarReadOnly)
	}
	return l.ro
}

func (l *lowerer) cachedParents(body *ast.BlockStmt) map[ast.Node]ast.Node {
	return l.roAnalyzer().CachedParents(body)
}

func (l *lowerer) isReturnReadOnly(fn *types.Func, resIdx int) bool {
	return l.roAnalyzer().IsReturnReadOnly(fn, resIdx)
}

func (l *lowerer) isFieldBackingReadOnly(field *types.Var) bool {
	return l.roAnalyzer().IsFieldBackingReadOnly(field)
}

func (l *lowerer) isContainerUseReadOnly(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, expr ast.Expr, checkedContainers, checkedVars map[*types.Var]bool) bool {
	return l.roAnalyzer().IsContainerUseReadOnly(pkg, body, parents, expr, checkedContainers, checkedVars)
}
