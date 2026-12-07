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
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/internal/analysis"
)

func (c *checkerState) roAnalyzer() *analysis.ROAnalyzer {
	if c.ro == nil {
		c.ro = analysis.NewROAnalyzer(c.res.Packages, c.isExprUseReadOnly, c.isLocalVarReadOnly)
	}
	return c.ro
}

func (c *checkerState) cachedParents(body *ast.BlockStmt) map[ast.Node]ast.Node {
	return c.roAnalyzer().CachedParents(body)
}

func (c *checkerState) isReturnReadOnly(fn *types.Func, resIdx int) bool {
	return c.roAnalyzer().IsReturnReadOnly(fn, resIdx)
}

func (c *checkerState) isFieldBackingReadOnly(field *types.Var) bool {
	return c.roAnalyzer().IsFieldBackingReadOnly(field)
}

func (c *checkerState) isContainerUseReadOnly(pkg *packages.Package, body *ast.BlockStmt, parents map[ast.Node]ast.Node, expr ast.Expr, checkedContainers, checkedVars map[*types.Var]bool) bool {
	return c.roAnalyzer().IsContainerUseReadOnly(pkg, body, parents, expr, checkedContainers, checkedVars)
}
