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
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danicat/chibiten/input"
	"github.com/danicat/chibiten/internal/arch/m68k"
	"github.com/danicat/chibiten/internal/bake"
	"github.com/danicat/chibiten/internal/compiler"
	"github.com/danicat/chibiten/internal/hal/md"
	ebitenhost "github.com/danicat/chibiten/internal/host/ebiten"
	"github.com/danicat/chibiten/internal/ir"
	"github.com/danicat/chibiten/internal/rom"
)

func TestEbitenDemoBakeDirectiveAssets(t *testing.T) {
	inputs := []bake.DirectiveAssetInput{
		{
			VarName:  "stagePNG",
			FilePath: "assets/stage.png",
			Spec: bake.DirectiveSpec{
				Kind:    bake.DirectivePlane,
				Plane:   bake.PlaneRoleA,
				Palette: 0,
				HScroll: md.HScrollPlane,
				VScroll: md.VScrollPlane,
			},
		},
		{
			VarName:  "bgPNG",
			FilePath: "assets/bg.png",
			Spec: bake.DirectiveSpec{
				Kind:    bake.DirectivePlane,
				Plane:   bake.PlaneRoleB,
				Palette: 1,
				HScroll: md.HScrollCell,
				VScroll: md.VScrollPlane,
			},
		},
		{
			VarName:  "hudPNG",
			FilePath: "assets/hud.png",
			Spec: bake.DirectiveSpec{
				Kind:    bake.DirectivePlane,
				Plane:   bake.PlaneRoleWindow,
				Palette: 2,
				HScroll: md.HScrollPlane,
				VScroll: md.VScrollPlane,
			},
		},
		{
			VarName:  "spritesPNG",
			FilePath: "assets/sprites.png",
			Spec: bake.DirectiveSpec{
				Kind:    bake.DirectiveSprite,
				Palette: 3,
				FrameW:  16,
				FrameH:  16,
			},
		},
		{
			VarName:  "jumpWAV",
			FilePath: "assets/jump.wav",
			Spec: bake.DirectiveSpec{
				Kind: bake.DirectiveSFX,
			},
		},
	}

	set, err := bake.BakeDirectiveAssets(inputs, int(md.MaxVRAMTiles))
	if err != nil {
		t.Fatalf("BakeDirectiveAssets failed: %v", err)
	}
	if set.PlaneA == nil || set.PlaneA.TilesW != 96 || set.PlaneA.TilesH != 28 {
		t.Fatalf("unexpected Plane A dimensions: %+v", set.PlaneA)
	}
	if set.PlaneB == nil || set.PlaneB.TilesW != 64 || set.PlaneB.TilesH != 28 {
		t.Fatalf("unexpected Plane B dimensions: %+v", set.PlaneB)
	}
	if set.Window == nil || set.Window.TilesW != 40 || set.Window.TilesH != 3 {
		t.Fatalf("unexpected Window dimensions: %+v", set.Window)
	}
	if len(set.Sprites) != 1 || set.Sprites[0].FrameCount != 8 || set.Sprites[0].FrameW != 16 || set.Sprites[0].FrameH != 16 {
		t.Fatalf("unexpected Sprite bake result: %+v", set.Sprites)
	}
	if len(set.SFX) != 1 || set.SFX[0].Format != bake.DirectiveAudioPCM8U11025 || len(set.SFX[0].Data) == 0 {
		t.Fatalf("unexpected SFX bake result: %+v", set.SFX)
	}
	for pal := 0; pal < 4; pal++ {
		if set.Budget.CRAMColorsPerPal[pal] == 0 || set.Budget.CRAMColorsPerPal[pal] > 15 {
			t.Fatalf("palette %d opaque color count = %d, want 1..15", pal, set.Budget.CRAMColorsPerPal[pal])
		}
	}
	t.Logf("Directive budget: VRAM tiles=%d/%d (%d B), CRAM colors=%v, ROM=%d B (raw=%d B)",
		set.Budget.VRAMTilesUsed, set.Budget.VRAMTileBudget, set.Budget.VRAMBytesUsed,
		set.Budget.CRAMColorsPerPal, set.Budget.AssetROMBytes, set.Budget.RawInputBytes)
}

func TestEbitenDemoUpdateGemsShotsAndWaveLUT(t *testing.T) {
	if bobWaveLUT[0] != 0 {
		t.Fatalf("bobWaveLUT[0] = %d, want 0", bobWaveLUT[0])
	}
	wantQuarter := int(math.Round(math.Sin(math.Pi/2.0) * 4.0))
	if bobWaveLUT[16] != wantQuarter {
		t.Fatalf("bobWaveLUT[16] = %d, want %d", bobWaveLUT[16], wantQuarter)
	}
	wantThreeQuarter := int(math.Round(math.Sin(3.0*math.Pi/2.0) * 4.0))
	if bobWaveLUT[48] != wantThreeQuarter {
		t.Fatalf("bobWaveLUT[48] = %d, want %d", bobWaveLUT[48], wantThreeQuarter)
	}

	var g Game
	if err := g.Update(); err != nil {
		t.Fatalf("initial Update() failed: %v", err)
	}
	if !g.loaded {
		t.Fatal("expected Game.loaded = true after first Update()")
	}
	if len(g.gems) != numGems {
		t.Fatalf("initial len(g.gems) = %d, want %d", len(g.gems), numGems)
	}
	if cap(g.shots) != 16 {
		t.Fatalf("cap(g.shots) = %d, want 16", cap(g.shots))
	}

	g.fireShot()
	if len(g.shots) != 1 {
		t.Fatalf("expected 1 shot after fireShot(), got %d", len(g.shots))
	}
	for i := 0; i < 60 && g.drones[0].Alive; i++ {
		if err := g.Update(); err != nil {
			t.Fatalf("Update() step %d failed: %v", i, err)
		}
	}
	if g.drones[0].Alive {
		t.Fatal("expected shot to hit and destroy drone 0")
	}
	if g.score < gemScoreTable[5] {
		t.Fatalf("expected drone bonus %d in score, got %d", gemScoreTable[5], g.score)
	}

	scoreBefore := g.score
	g.collectGemsAt(gemStartX[0], gemStartY[0])
	if len(g.gems) != numGems-1 {
		t.Fatalf("len(g.gems) after collecting gem 0 = %d, want %d", len(g.gems), numGems-1)
	}
	if g.score != scoreBefore+gemScoreTable[0] {
		t.Fatalf("score after collecting gem 0 = %d, want %d", g.score, scoreBefore+gemScoreTable[0])
	}

	for id := 1; id < numGems; id++ {
		g.collectGemsAt(gemStartX[id], gemStartY[id])
	}
	if len(g.gems) != numGems {
		t.Fatalf("expected gems to respawn after clearing all gems, got len=%d", len(g.gems))
	}
	if g.hudFlash == 0 {
		t.Fatal("expected hudFlash > 0 after collecting full gem wave")
	}
}

func TestEbitenDemoStockDesktopBuild(t *testing.T) {
	cmd := exec.Command("go", "build", "-o", filepath.Join(t.TempDir(), "ebiten_starter_test"), ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("stock go build ./examples/ebiten_starter failed: %v\n%s", err, string(out))
	}
}

func TestEbitenDemoBlastEm60FPS(t *testing.T) {
	romOutPath := filepath.Join("..", "..", "build", "ebiten_starter.md")
	res, err := compiler.BuildToFile(compiler.BuildConfig{
		Target: compiler.TargetMegaDrive,
		Title:  "EBITEN DEMO",
	}, romOutPath, ".")
	if err != nil {
		t.Fatalf("compiler.BuildToFile failed: %v", err)
	}
	if !res.CheckResult.UsesEbitenSubset {
		t.Fatal("expected UsesEbitenSubset=true")
	}
	if res.CheckResult.DirectiveBake == nil || len(res.CheckResult.DirectiveBake.Assets) != 5 {
		t.Fatalf("expected 5 baked directive assets")
	}
	if bytes.Contains(res.ROM, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatal("ROM contains raw PNG payload")
	}
	if bytes.Contains(res.ROM, []byte("WAVEfmt ")) {
		t.Fatal("ROM contains raw WAV payload")
	}
	if hdrSum, calcSum := binary.BigEndian.Uint16(res.ROM[0x18E:0x190]), rom.ComputeChecksum(res.ROM); hdrSum != calcSum {
		t.Fatalf("checksum mismatch: header=0x%04X computed=0x%04X", hdrSum, calcSum)
	}

	if testing.Short() {
		t.Skip("skipping BlastEm emulator verification in -short mode")
	}
	blastemPath, err := exec.LookPath("blastem")
	if err != nil {
		t.Fatalf("blastem is required on PATH: %v", err)
	}

	haltSeq := []byte{0x46, 0xFC, 0x27, 0x00, 0x4E, 0x72, 0x27, 0x00}
	haltIdx := bytes.Index(res.ROM[0x200:], haltSeq)
	if haltIdx < 6 {
		t.Fatalf("could not locate halt sequence in boot stub")
	}
	jsrIdx := 0x200 + haltIdx - 6
	entryAddr := binary.BigEndian.Uint32(res.ROM[jsrIdx+2 : jsrIdx+6])
	codeBase := entryAddr - res.CompiledUnit.EntryOffset

	resolveWRAM := func(sym m68k.SymbolDef) uint32 {
		if sym.Section == m68k.SecData {
			return rom.MDWRAMDataStart + sym.Offset
		}
		dataLen := uint32(len(res.CompiledUnit.Data))
		if dataLen%2 != 0 {
			dataLen++
		}
		return rom.MDWRAMDataStart + dataLen + sym.Offset
	}

	mustSym := func(name string) m68k.SymbolDef {
		s, ok := res.CompiledUnit.Symbols[name]
		if !ok {
			t.Fatalf("missing symbol %q", name)
		}
		return s
	}

	updatePC := codeBase + mustSym("github.com/danicat/chibiten/examples/ebiten_starter.(*main.Game).Update").Offset
	afterFlushPC := codeBase + mustSym("github.com/danicat/chibiten/internal/engine.FlushAudioMD").Offset
	padAddr := resolveWRAM(mustSym("github.com/danicat/chibiten/internal/engine.padCurr"))
	gameAddr := resolveWRAM(mustSym("github.com/danicat/chibiten/examples/ebiten_starter.demoGame"))
	screenAddr := resolveWRAM(mustSym("github.com/danicat/chibiten.mdScreen"))
	planeAAddr := resolveWRAM(mustSym("github.com/danicat/chibiten/internal/ebitenrt.rtPlaneA"))

	// Lookup exact IR struct field offsets for demoGame, mdScreen, and rtPlaneA.
	findGlobal := func(name string) *ir.Global {
		for _, u := range res.Program.Units {
			for _, g := range u.Globals {
				if g.Name == name {
					return g
				}
			}
		}
		t.Fatalf("missing IR global %q", name)
		return nil
	}
	fieldOff := func(typ *ir.Type, field string) uint32 {
		for _, f := range typ.Fields {
			if f.Name == field {
				return f.Offset
			}
		}
		t.Fatalf("missing field %q on IR struct %s", field, typ.Name)
		return 0
	}

	gameType := findGlobal("github.com/danicat/chibiten/examples/ebiten_starter.demoGame").Type
	screenType := findGlobal("github.com/danicat/chibiten.mdScreen").Type
	planeAType := findGlobal("github.com/danicat/chibiten/internal/ebitenrt.rtPlaneA").Type

	cmd := exec.Command(blastemPath, "-b", "400", "-D", romOutPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("StdinPipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start blastem: %v", err)
	}
	rd := bufio.NewReader(stdout)
	send := func(pkt string) string {
		t.Helper()
		if _, err := io.WriteString(stdin, rspPacket(pkt)); err != nil {
			t.Fatalf("write RSP %q: %v", pkt, err)
		}
		rep, err := readRSPPacket(rd, 8*time.Second)
		if err != nil {
			t.Fatalf("read RSP %q: %v (stderr: %s)", pkt, err, stderr.String())
		}
		return rep
	}
	readMem := func(addr, size uint32) []byte {
		t.Helper()
		var out []byte
		for off := uint32(0); off < size; {
			chunk := size - off
			if chunk > 128 {
				chunk = 128
			}
			hexStr := send(fmt.Sprintf("m%x,%x", addr+off, chunk))
			b, err := hex.DecodeString(hexStr)
			if err != nil || uint32(len(b)) != chunk {
				t.Fatalf("readMem(0x%x, %d) got %q (len=%d, err=%v)", addr+off, chunk, hexStr, len(b), err)
			}
			out = append(out, b...)
			off += chunk
		}
		return out
	}

	if rep := send(fmt.Sprintf("Z0,%x,2", updatePC)); rep != "OK" {
		t.Fatalf("Z0 update reply = %q", rep)
	}

	// Step 112 frames with startup settle, moving right, jumping onto platform + collecting gem, and shooting!
	const totalFrames = 112
	var prevVbl uint32
	steadyCount := 0
	for frame := 0; frame < totalFrames; frame++ {
		rep := send("c")
		if !strings.HasPrefix(rep, "S") && !strings.HasPrefix(rep, "T") {
			t.Fatalf("continue frame %d reply = %q", frame, rep)
		}

		// Inject player controls directly into padCurr after PollPadsMD.
		var pad uint16
		switch {
		case frame >= 18 && frame < 48:
			pad = uint16(input.BtnRight)
		case frame == 48:
			pad = uint16(input.BtnRight | input.BtnB) // Jump onto brick platform & gem!
		case frame > 48 && frame < 76:
			pad = uint16(input.BtnRight)
		case frame == 76:
			pad = uint16(input.BtnRight | input.BtnA) // Shoot energy bolt!
		case frame > 76 && frame < 103:
			pad = uint16(input.BtnRight)
		case frame == 104:
			pad = uint16(input.BtnA) // Fire bolt 1 visible in capture!
		case frame == 107:
			pad = uint16(input.BtnA) // Fire bolt 2 visible in capture!
		case frame == 110:
			pad = uint16(input.BtnA) // Fire bolt 3 visible in capture!
		}
		if rep := send(fmt.Sprintf("M%x,2:%04x", padAddr, pad)); rep != "OK" {
			t.Fatalf("M padCurr frame %d reply = %q", frame, rep)
		}

		vblBytes := readMem(0x00FF0000, 4)
		curVbl := binary.BigEndian.Uint32(vblBytes)
		if frame >= 16 {
			if curVbl-prevVbl != 1 {
				hv := binary.BigEndian.Uint16(readMem(0x00C00008, 2))
				t.Fatalf("frame %d took %d VBlanks (expected 1 = 60.0 FPS) at V=%d H=%d", frame, curVbl-prevVbl, hv>>8, hv&0xFF)
			}
			steadyCount++
		}
		prevVbl = curVbl
	}

	// Continue to FlushAudioMD on frame 112 (right after flushScreen builds SAT links & flushes VDP).
	if rep := send(fmt.Sprintf("z0,%x,2", updatePC)); rep != "OK" {
		t.Fatalf("z0 update reply = %q", rep)
	}
	if rep := send(fmt.Sprintf("Z0,%x,2", afterFlushPC)); rep != "OK" {
		t.Fatalf("Z0 FlushAudioMD reply = %q", rep)
	}
	if rep := send("c"); !strings.HasPrefix(rep, "S") && !strings.HasPrefix(rep, "T") {
		t.Fatalf("continue to FlushAudioMD reply = %q", rep)
	}

	// Read demoGame, rtPlaneA, and mdScreen directly from BlastEm's live 68000 WRAM!
	gameMem := readMem(gameAddr, gameType.Size)
	planeAMem := readMem(planeAAddr, planeAType.Size)
	scrMem := readMem(screenAddr, screenType.Size)

	_, _ = io.WriteString(stdin, rspPacket("k"))
	_ = stdin.Close()
	_ = cmd.Wait()

	if steadyCount < 90 {
		t.Fatalf("expected >= 90 steady 60 FPS frames, checked %d", steadyCount)
	}

	readI32 := func(buf []byte, off uint32) int32 {
		return int32(binary.BigEndian.Uint32(buf[off : off+4]))
	}
	readI16 := func(buf []byte, off uint32) int16 {
		return int16(binary.BigEndian.Uint16(buf[off : off+2]))
	}
	readU16 := func(buf []byte, off uint32) uint16 {
		return binary.BigEndian.Uint16(buf[off : off+2])
	}

	gotTick := readI32(gameMem, fieldOff(gameType, "tick"))
	gotFade := readI32(gameMem, fieldOff(gameType, "fadeTick"))
	gotPlayerX := readI32(gameMem, fieldOff(gameType, "playerX"))
	gotCamX := readI32(gameMem, fieldOff(gameType, "cameraX"))
	gotScore := readI32(gameMem, fieldOff(gameType, "score"))
	prevCol := readI32(planeAMem, fieldOff(planeAType, "prevCol"))

	if gotTick < 96 || gotFade != fadeFrames {
		t.Fatalf("unexpected BlastEm runtime ticks: tick=%d fadeTick=%d", gotTick, gotFade)
	}
	if gotPlayerX <= 160 || gotCamX <= 8 {
		t.Fatalf("expected BlastEm player & camera to scroll right: playerX=%d cameraX=%d", gotPlayerX, gotCamX)
	}
	if prevCol <= 0 {
		t.Fatalf("expected Plane A >512px column streaming prevCol > 0, got %d", prevCol)
	}
	if gotScore <= 0 {
		t.Fatalf("expected non-zero score from gem/drone collection in BlastEm, got %d", gotScore)
	}

	satCount := scrMem[fieldOff(screenType, "satMaxPlusOne")]
	hStripActiveB := scrMem[fieldOff(screenType, "hStripActiveB")] != 0
	appliedHScrollMode := scrMem[fieldOff(screenType, "appliedHScrollMode")]
	hScrollA := readI16(scrMem, fieldOff(screenType, "hScrollA"))
	winYCells := scrMem[fieldOff(screenType, "winYCells")]
	winDown := scrMem[fieldOff(screenType, "winDown")] != 0

	if satCount < 5 {
		t.Fatalf("expected >= 5 active SAT sprites in BlastEm, got %d (playerX=%d camX=%d score=%d)", satCount, gotPlayerX, gotCamX, gotScore)
	}
	if !hStripActiveB || appliedHScrollMode != md.HScrollCell {
		t.Fatalf("expected Plane B hStripActiveB=true and appliedHScrollMode=HScrollCell (%d), got active=%v mode=%d",
			md.HScrollCell, hStripActiveB, appliedHScrollMode)
	}
	if hScrollA >= -8 {
		t.Fatalf("expected Plane A hScrollA < -8, got %d", hScrollA)
	}
	if winDown || winYCells != 3 {
		t.Fatalf("expected top Window HUD (winDown=false winYCells=3), got winDown=%v winYCells=%d", winDown, winYCells)
	}

	// Render the live BlastEm VDP state via VDPRenderer to capture the real BlastEm frame PNG.
	bakeSet := res.CheckResult.DirectiveBake
	vdp := ebitenhost.NewVDPRenderer()
	tileCount := len(bakeSet.TileBytes) / int(md.TileBytes)
	for i := 0; i < tileCount; i++ {
		var tile [32]byte
		copy(tile[:], bakeSet.TileBytes[i*32:(i+1)*32])
		vdp.LoadTile(uint16(i+1), tile)
	}

	cramOff := fieldOff(screenType, "cram")
	for pal := uint8(0); pal < 4; pal++ {
		for idx := uint8(0); idx < 16; idx++ {
			off := cramOff + (uint32(pal)*16+uint32(idx))*2
			bgr := readU16(scrMem, off)
			r3 := uint8((bgr >> 1) & 0x07)
			g3 := uint8((bgr >> 5) & 0x07)
			b3 := uint8((bgr >> 9) & 0x07)
			vdp.SetPaletteColor(pal, idx, r3, g3, b3)
		}
	}
	vdp.SetBackdrop(scrMem[fieldOff(screenType, "backdropPal")], scrMem[fieldOff(screenType, "backdropIdx")])

	// Populate Plane A with the exact streamed 64-column ring window at prevCol.
	for row := 0; row < bakeSet.PlaneA.TilesH && row < 32; row++ {
		for c := int32(0); c < 64; c++ {
			srcCol := prevCol + c
			if srcCol >= int32(bakeSet.PlaneA.TilesW) {
				continue
			}
			w := bakeSet.PlaneA.NametableWords[row*bakeSet.PlaneA.TilesW+int(srcCol)]
			vx := uint8(srcCol & 63)
			vdp.SetTileCell(ebitenhost.VRAMPlaneABase, vx, uint8(row), w)
		}
	}
	for row := 0; row < bakeSet.PlaneB.TilesH && row < 32; row++ {
		for col := 0; col < bakeSet.PlaneB.TilesW && col < 64; col++ {
			w := bakeSet.PlaneB.NametableWords[row*bakeSet.PlaneB.TilesW+col]
			vdp.SetTileCell(ebitenhost.VRAMPlaneBBase, uint8(col), uint8(row), w)
		}
	}
	for row := 0; row < bakeSet.Window.TilesH && row < 32; row++ {
		for col := 0; col < bakeSet.Window.TilesW && col < 64; col++ {
			w := bakeSet.Window.NametableWords[row*bakeSet.Window.TilesW+col]
			vdp.SetTileCell(ebitenhost.VRAMWindowBase, uint8(col), uint8(row), w)
		}
	}

	vdp.SetWindow(scrMem[fieldOff(screenType, "winRight")] != 0, scrMem[fieldOff(screenType, "winXCells")], winDown, winYCells)
	vdp.SetHScrollMode(ebitenhost.HScrollMode(appliedHScrollMode))
	stripsBOff := fieldOff(screenType, "hStripsB")
	var stripBytes [28]int16
	for r := 0; r < 28; r++ {
		stripBytes[r] = readI16(scrMem, stripsBOff+uint32(r*2))
	}
	// Verify distinct parallax bands on Plane B.
	if stripBytes[3] == stripBytes[10] || stripBytes[10] == stripBytes[20] {
		t.Fatalf("expected distinct Plane B parallax band offsets across cell rows, got clouds=%d mtn=%d city=%d",
			stripBytes[3], stripBytes[10], stripBytes[20])
	}
	vScrollA := readI16(scrMem, fieldOff(screenType, "vScrollA"))
	vScrollB := readI16(scrMem, fieldOff(screenType, "vScrollB"))
	vdp.VSRAM[0] = uint16(vScrollA)
	vdp.VSRAM[1] = uint16(vScrollB)
	for row := 0; row < 28; row++ {
		for y := row * 8; y < (row+1)*8; y++ {
			addr := ebitenhost.VRAMHScrollBase + uint16(y)*4
			vdp.VRAM[addr] = byte(uint16(hScrollA) >> 8)
			vdp.VRAM[addr+1] = byte(uint16(hScrollA))
			vdp.VRAM[addr+2] = byte(uint16(stripBytes[row]) >> 8)
			vdp.VRAM[addr+3] = byte(uint16(stripBytes[row]))
		}
	}

	satOff := fieldOff(screenType, "sat")
	for slot := uint8(0); slot < satCount; slot++ {
		eOff := satOff + uint32(slot)*8
		y := readU16(scrMem, eOff)
		sz := readU16(scrMem, eOff+2)
		attr := readU16(scrMem, eOff+4)
		x := readU16(scrMem, eOff+6)
		vramOff := ebitenhost.VRAMSATBase + uint16(slot)*8
		binary.BigEndian.PutUint16(vdp.VRAM[vramOff:], y)
		binary.BigEndian.PutUint16(vdp.VRAM[vramOff+2:], sz)
		binary.BigEndian.PutUint16(vdp.VRAM[vramOff+4:], attr)
		binary.BigEndian.PutUint16(vdp.VRAM[vramOff+6:], x)
	}

	vdp.RenderFrame()
	if vdp.ScanlineOverflowCount != 0 {
		t.Fatalf("unexpected VDP scanline sprite overflow: %d", vdp.ScanlineOverflowCount)
	}
	if err := writeScaledPNG(filepath.Join(t.TempDir(), "ebiten_starter_blastem.png"), vdp.FrameRGBA[:], ebitenhost.ScreenWidth, ebitenhost.ScreenHeight, 2); err != nil {
		t.Fatalf("write BlastEm screenshot failed: %v", err)
	}

	t.Logf("BlastEm 60.0 FPS verified (%d steady frames): playerX=%d camX=%d prevCol=%d score=%d satCount=%d strips=[%d,%d,%d,%d]",
		steadyCount, gotPlayerX, gotCamX, prevCol, gotScore, satCount, stripBytes[0], stripBytes[4], stripBytes[10], stripBytes[20])
}

func writeScaledPNG(path string, rgba []byte, width, height, scale int) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	img := image.NewNRGBA(image.Rect(0, 0, width*scale, height*scale))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			off := (y*width + x) * 4
			c := color.NRGBA{
				R: rgba[off],
				G: rgba[off+1],
				B: rgba[off+2],
				A: rgba[off+3],
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					img.SetNRGBA(x*scale+dx, y*scale+dy, c)
				}
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return png.Encode(f, img)
}

func readRSPPacket(r *bufio.Reader, timeout time.Duration) (string, error) {
	type res struct {
		pkt string
		err error
	}
	ch := make(chan res, 1)
	go func() {
		for {
			b, err := r.ReadByte()
			if err != nil {
				ch <- res{"", err}
				return
			}
			if b == '+' || b == '-' {
				continue
			}
			if b == '$' {
				body, err := r.ReadString('#')
				if err != nil {
					ch <- res{"", err}
					return
				}
				var csum [2]byte
				if _, err := io.ReadFull(r, csum[:]); err != nil {
					ch <- res{"", err}
					return
				}
				ch <- res{strings.TrimSuffix(body, "#"), nil}
				return
			}
		}
	}()
	select {
	case out := <-ch:
		return out.pkt, out.err
	case <-time.After(timeout):
		return "", fmt.Errorf("timeout waiting for BlastEm RSP packet")
	}
}

func rspPacket(payload string) string {
	var sum byte
	for i := 0; i < len(payload); i++ {
		sum += payload[i]
	}
	return "$" + payload + "#" + string([]byte{hexChar(sum >> 4), hexChar(sum & 0xF)})
}

func hexChar(b byte) byte {
	if b < 10 {
		return '0' + b
	}
	return 'a' + (b - 10)
}
