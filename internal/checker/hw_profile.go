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
	"go/constant"
	"go/token"
	"go/types"

	"golang.org/x/tools/go/packages"

	"github.com/danicat/chibiten/internal/hal/md"
)

const (
	DefaultMDStandardROMBytes uint64 = 4 * 1024 * 1024
	DefaultMDSSF2ROMBytes     uint64 = 32 * 1024 * 1024
	DefaultMDSSF2BankBytes    uint64 = 512 * 1024
)

// HWProfile aggregates all 4 Mega Drive hardware budgets: WRAM, VRAM, CRAM, and ROM.
type HWProfile struct {
	WRAM WRAMProfile
	VRAM VRAMProfile
	CRAM CRAMProfile
	ROM  ROMProfile
}

// VRAMProfile summarizes 64 KB Video RAM tile and nametable usage.
type VRAMProfile struct {
	ActiveTiles  int
	MaxTiles     int
	BytesUsed    int
	BudgetBytes  int
	PlaneAUsed   bool
	PlaneBUsed   bool
	WindowUsed   bool
	HasExactBake bool
}

// CRAMProfile summarizes 4x16 (64-color) Color RAM palette usage.
type CRAMProfile struct {
	PalettesUsed int
	MaxPalettes  int
	ColorsPerPal [md.CRAMPalettes]int
	TotalColors  int
	MaxColors    int
	HasExactBake bool
}

// ROMProfile summarizes cartridge ROM usage against standard 4 MB and SSF2 32 MB limits.
type ROMProfile struct {
	AssetROMBytes    uint64
	RawInputBytes    uint64
	EstRodataBytes   uint64
	StandardMaxBytes uint64
	SSF2MaxBytes     uint64
	SSF2Enabled      bool
	SSF2Banks        int
}

func (c *checkerState) populateHWProfile(pkgs []*packages.Package) {
	hp := HWProfile{
		WRAM: c.res.WRAMProfile,
		VRAM: VRAMProfile{
			MaxTiles:    int(md.MaxTiles),
			BudgetBytes: int(md.VRAMSize),
		},
		CRAM: CRAMProfile{
			MaxPalettes: md.CRAMPalettes,
			MaxColors:   md.CRAMColors,
		},
		ROM: ROMProfile{
			StandardMaxBytes: DefaultMDStandardROMBytes,
			SSF2MaxBytes:     DefaultMDSSF2ROMBytes,
		},
	}

	if c.res.DirectiveBake != nil {
		b := c.res.DirectiveBake.Budget
		hp.VRAM.ActiveTiles = b.VRAMTilesUsed
		hp.VRAM.MaxTiles = b.VRAMTileBudget
		hp.VRAM.BytesUsed = b.VRAMBytesUsed
		hp.VRAM.PlaneAUsed = b.PlaneAUsed
		hp.VRAM.PlaneBUsed = b.PlaneBUsed
		hp.VRAM.WindowUsed = b.WindowUsed
		hp.VRAM.HasExactBake = true

		hp.CRAM.PalettesUsed = b.CRAMPalettesUsed
		hp.CRAM.ColorsPerPal = b.CRAMColorsPerPal
		totalColors := 0
		for _, n := range b.CRAMColorsPerPal {
			totalColors += n
		}
		hp.CRAM.TotalColors = totalColors
		hp.CRAM.HasExactBake = true
	}

	directiveVars := make(map[*types.Var]bool, len(c.directiveAssets))
	for _, entry := range c.directiveAssets {
		directiveVars[entry.v] = true
	}

	var mainFn *types.Func
	var mainPkg *packages.Package
	for _, pkg := range pkgs {
		if pkg.Name == "main" {
			mainPkg = pkg
			if obj, ok := pkg.Types.Scope().Lookup("main").(*types.Func); ok {
				mainFn = obj
				break
			}
		}
	}
	liveVars, _ := c.computeLiveWRAMVars(pkgs, mainFn)

	var rodataBytes uint64
	var nonDirectiveEmbedBytes uint64
	seenConstStrings := make(map[*types.Const]bool)
	for _, pkg := range pkgs {
		if pkg.Types == nil {
			continue
		}
		scope := pkg.Types.Scope()
		for _, name := range scope.Names() {
			v, ok := scope.Lookup(name).(*types.Var)
			if !ok {
				continue
			}
			if liveVars != nil && !liveVars[v] {
				continue
			}
			if c.embedVars[v] {
				if !directiveVars[v] {
					sz := c.embedFileSizes[v]
					rodataBytes += sz
					nonDirectiveEmbedBytes += sz
				}
				continue
			}
			if c.res.RodataVars[v] || (c.staticInitVars[v] && !c.writtenVars[v]) {
				rodataBytes += uint64(estimateGoTypeSize(v.Type()))
			}
		}
		// Count referenced package-level const string payloads baked into ROM .rodata.
		if pkg.TypesInfo != nil {
			for _, obj := range pkg.TypesInfo.Uses {
				cObj, ok := obj.(*types.Const)
				if !ok || seenConstStrings[cObj] || cObj.Val() == nil || cObj.Val().Kind() != constant.String {
					continue
				}
				seenConstStrings[cObj] = true
				rodataBytes += uint64(len(constant.StringVal(cObj.Val())))
			}
		}
	}

	hp.ROM.EstRodataBytes = rodataBytes
	if c.res.DirectiveBake != nil {
		b := c.res.DirectiveBake.Budget
		hp.ROM.AssetROMBytes = uint64(b.AssetROMBytes) + nonDirectiveEmbedBytes
		hp.ROM.RawInputBytes = uint64(b.RawInputBytes) + nonDirectiveEmbedBytes
	} else {
		hp.ROM.AssetROMBytes = rodataBytes
		hp.ROM.RawInputBytes = nonDirectiveEmbedBytes
	}

	var totalROM uint64
	if c.res.DirectiveBake != nil {
		// AssetROMBytes already includes nonDirectiveEmbedBytes, which is also counted in rodataBytes.
		totalROM = hp.ROM.AssetROMBytes + (rodataBytes - nonDirectiveEmbedBytes)
	} else {
		// For traditional games, AssetROMBytes already equals rodataBytes.
		totalROM = rodataBytes
	}
	if totalROM > hp.ROM.StandardMaxBytes {
		hp.ROM.SSF2Enabled = true
		hp.ROM.SSF2Banks = int((totalROM + DefaultMDSSF2BankBytes - 1) / DefaultMDSSF2BankBytes)
	}
	if totalROM > hp.ROM.SSF2MaxBytes {
		pos := token.Position{Filename: "<rom>", Line: 1, Column: 1}
		if mainPkg != nil && len(mainPkg.GoFiles) > 0 {
			pos.Filename = mainPkg.GoFiles[0]
		}
		c.res.Diagnostics = append(c.res.Diagnostics, Diagnostic{
			Code:    CHB058,
			Pos:     pos,
			Message: fmt.Sprintf("estimated ROM asset/rodata footprint (%d bytes) exceeds 32 MB SSF2 cartridge limit (%d bytes)", totalROM, hp.ROM.SSF2MaxBytes),
		})
	}

	c.res.HWProfile = hp
}
