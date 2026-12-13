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

package sim

import (
	"github.com/danicat/chibiten/asic"
	"github.com/danicat/chibiten/audio/pcm"
	"github.com/danicat/chibiten/disc"
	"github.com/danicat/chibiten/examples/aethervanguard/shared"
	"github.com/danicat/chibiten/segacd"
)

// BOOT.PAK CPAK entry indices (9 entries; 24,576 B total tile payload = 768 tiles).
const (
	bootFont      = 0
	bootSpaceBG   = 1
	bootCutscene  = 2
	bootHero      = 3
	bootEnemies   = 4
	bootFX        = 5
	bootLogo      = 6
	bootStationBG = 7
	bootFGTiles   = 8
	bootEntries   = 9
)

// Streamed CPAK filenames on the Sega CD ISO-9660 disc.
const (
	bootPakFile    = "BOOT.PAK"
	earthSCPakFile = "EARTH_SC.PAK"
	act2PakFile    = "ACT2.PAK"
	act3PakFile    = "ACT3.PAK"
	bossPakFile    = "BOSS.PAK"
)

// Music bank table indices (matching shared.MusBankMenu..MusBankS3).
const (
	musIdxMenu uint8 = 0
	musIdxS1   uint8 = 1
	musIdxS2   uint8 = 2
	musIdxS3   uint8 = 3
	musIdxNone uint8 = 0xFF
)

// preloadDiscAssets loads SFX_PCM.BIN directly into RF5C164 Wave RAM via Sub-68K
// disc.Cache (then resets the cache to reclaim its 64 KB) and preloads all remaining
// .PAK and .CSB assets into Sub-68K PRG-RAM (~124 KB total, zero gameplay disc stalls).
func (s *Sim) preloadDiscAssets(ctx *segacd.SubContext) error {
	base, capBytes := ctx.PRGCacheRange()
	s.cache = disc.NewCache(base, capBytes)

	// 1. Load 16-slot stereo RF5C164 PCM bank directly into Wave RAM, then reclaim PRG-RAM.
	pcmRaw, err := s.cache.Load(shared.PCMSFXBankFile)
	if err != nil {
		return err
	}
	if err := s.sfx.LoadFromBytes(pcmRaw); err != nil {
		return err
	}
	s.cache.Reset()

	// 2. Load BOOT.PAK (9 tile sheets = 768 tiles).
	bootPack, err := s.cache.OpenPack(bootPakFile)
	if err != nil {
		return err
	}
	for i := 0; i < bootEntries; i++ {
		entry, ok := bootPack.Entry(i)
		if !ok {
			return disc.ErrInvalidPack
		}
		s.boot[i] = entry
	}
	s.bootLoaded = len(s.boot[bootFont]) >= 80*32 &&
		len(s.boot[bootSpaceBG]) >= 32*32 &&
		len(s.boot[bootStationBG]) >= 32*32 &&
		len(s.boot[bootFGTiles]) >= 28*32 &&
		len(s.boot[bootCutscene]) >= 48*32 &&
		len(s.boot[bootHero]) >= 72*32 &&
		len(s.boot[bootEnemies]) >= 184*32 &&
		len(s.boot[bootFX]) >= 220*32 &&
		len(s.boot[bootLogo]) >= 72*32

	// 3. Load all 4 multi-act .CSB music banks into PRG-RAM cache.
	musFiles := [4]string{
		shared.MusBankMenu,
		shared.MusBankS1,
		shared.MusBankS2,
		shared.MusBankS3,
	}
	for i := 0; i < 4; i++ {
		raw, lerr := s.cache.Load(musFiles[i])
		if lerr != nil {
			return lerr
		}
		s.musData[i] = raw
	}

	// 4. Load EARTH_SC.PAK (64x64 Approaching Planet Earth Graphics ASIC scene).
	earthPack, err := s.cache.OpenPack(earthSCPakFile)
	if err != nil {
		return err
	}
	stamps, okS := earthPack.Entry(0)
	smap, okM := earthPack.Entry(1)
	if !okS || !okM || len(stamps) == 0 || len(smap) < asic.StampMapBytes {
		return disc.ErrInvalidPack
	}
	s.earthStamps = stamps
	s.earthMap = smap
	s.earthPackLoaded = true

	// 5. Load ACT2.PAK (128t BG + 24t FG).
	act2Pack, err := s.cache.OpenPack(act2PakFile)
	if err != nil {
		return err
	}
	if bg, ok := act2Pack.Entry(0); ok && len(bg) >= 128*32 {
		s.act2BGData = bg
	} else {
		return disc.ErrInvalidPack
	}
	if fg, ok := act2Pack.Entry(3); ok && len(fg) >= 24*32 {
		s.act2FGData = fg
	} else {
		return disc.ErrInvalidPack
	}

	// 6. Load ACT3.PAK (256t Black Hole anim + 64t Void BG + 16t FG).
	act3Pack, err := s.cache.OpenPack(act3PakFile)
	if err != nil {
		return err
	}
	if bh, ok := act3Pack.Entry(0); ok && len(bh) >= 4*64*32 {
		s.bhAnimData = bh
	} else {
		return disc.ErrInvalidPack
	}
	if bg, ok := act3Pack.Entry(1); ok && len(bg) >= 64*32 {
		s.voidBGData = bg
	} else {
		return disc.ErrInvalidPack
	}
	if fg, ok := act3Pack.Entry(4); ok && len(fg) >= 16*32 {
		s.act3FGData = fg
	} else {
		return disc.ErrInvalidPack
	}

	// 7. Load BOSS.PAK (192t 128x96 Dreadnought Boss).
	bossPack, err := s.cache.OpenPack(bossPakFile)
	if err != nil {
		return err
	}
	if b, ok := bossPack.Entry(0); ok && len(b) >= 192*32 {
		s.bossData = b
	} else {
		return disc.ErrInvalidPack
	}

	// Mirror initial MUS_MENU.CSB into both 1M Word RAM banks during Init so Main starts ready.
	if err := ctx.WriteMirroredCSBString(s.musData[musIdxMenu]); err != nil {
		return err
	}
	s.activeMusicBank = musIdxMenu
	s.csbBankRev = 1
	return nil
}

// --- Z80 .CSB Music & Atomic SFX Forwarding ---

func (s *Sim) queueCSBSFX(sfxID uint8) {
	if s.frameSFXCount >= shared.MaxSFXCues {
		return
	}
	s.frameSFXCues[s.frameSFXCount] = sfxID
	s.frameSFXCount++
}

func (s *Sim) stopMusic() {
	s.stopBGM = true
	s.stopBGMRev++
	s.songPlaying = false
	s.musicSwapPending = false
	s.musicSwapDelay = 0
}

// requestMusic switches song immediately within the active bank, or schedules a
// glitch-free 2-frame StopBGM -> WriteMirroredCSBString -> SwapBank+PlayBGM handoff
// when changing act music banks across pipelined 1M/1M Word RAM.
func (s *Sim) requestMusic(bankIdx uint8, song uint8) {
	if bankIdx >= 4 {
		return
	}
	if s.activeMusicBank == bankIdx && !s.musicSwapPending {
		s.stopBGM = false
		if !s.songPlaying || s.songID != song {
			s.songID = song
			s.songRev++
			s.songPlaying = true
		}
		return
	}
	if s.musicSwapPending && s.pendingMusicBank == bankIdx {
		s.pendingSong = song
		return
	}
	// Stop Z80 BGM cleanly BEFORE overwriting the mirrored .CSB Word RAM region.
	s.stopBGM = true
	s.stopBGMRev++
	s.songPlaying = false
	s.pendingMusicBank = bankIdx
	s.pendingSong = song
	s.musicSwapPending = true
	s.musicSwapDelay = 2
}

func (s *Sim) stepMusicBank(ctx *segacd.SubContext) error {
	if !s.musicSwapPending {
		return nil
	}
	if s.musicSwapDelay > 0 {
		s.musicSwapDelay--
		return nil
	}
	bankIdx := s.pendingMusicBank
	if bankIdx >= 4 {
		s.musicSwapPending = false
		return nil
	}
	if err := ctx.WriteMirroredCSBString(s.musData[bankIdx]); err != nil {
		return err
	}
	s.activeMusicBank = bankIdx
	s.csbBankRev++
	s.songID = s.pendingSong
	s.songRev++
	s.stopBGM = false
	s.songPlaying = true
	s.musicSwapPending = false
	return nil
}

// --- Tile-Stage Streaming (BOOT bulk + live <= 2,048 B/VBlank chunks, 0 spills!) ---

func (s *Sim) triggerAct2Stream() {
	if s.act2Staged || s.streamStep < 8 {
		return
	}
	s.act2Staged = true
	s.streamKind = shared.StageKindAct2
	s.streamStep = 0
}

func (s *Sim) triggerAct3Stream() {
	if s.act3Staged || s.streamStep < 8 {
		return
	}
	s.act3Staged = true
	s.streamKind = shared.StageKindAct3
	s.streamStep = 0
}

func (s *Sim) triggerBossStream() {
	if s.bossStaged || !s.act3Staged || s.streamStep < 8 {
		return
	}
	s.bossStaged = true
	s.streamKind = shared.StageKindBoss
	s.streamStep = 0
}

func (s *Sim) writeBootEntry(ctx *segacd.SubContext, off *uint32, idx int, tiles uint32) bool {
	n := tiles * 32
	if uint32(len(s.boot[idx])) < n {
		return false
	}
	if err := ctx.WriteTileStageString(*off, s.boot[idx][:n]); err != nil {
		return false
	}
	*off += n
	return true
}

// stepTileStage writes at most one tile-stage payload into ctx.TileStage() on this frame.
// Returns true if a tile chunk was staged this frame (so ASIC Earth skips DMA on the same VBlank).
func (s *Sim) stepTileStage(ctx *segacd.SubContext) bool {
	s.stageChunkKind = shared.StageKindNone
	s.stageChunkVRAM = 0
	s.stageChunkCount = 0
	s.stageChunkBulk = false
	s.stageChunkLast = false

	// One-time BOOT.PAK bulk upload (all 768 contiguous tiles = 24,576 B in VRAM order 1..768).
	if !s.bootStaged && s.bootLoaded {
		var off uint32
		if s.writeBootEntry(ctx, &off, bootFont, 80) &&
			s.writeBootEntry(ctx, &off, bootSpaceBG, 32) &&
			s.writeBootEntry(ctx, &off, bootStationBG, 32) &&
			s.writeBootEntry(ctx, &off, bootFGTiles, 28) &&
			s.writeBootEntry(ctx, &off, bootCutscene, 48) &&
			s.writeBootEntry(ctx, &off, bootHero, 72) &&
			s.writeBootEntry(ctx, &off, bootEnemies, 184) &&
			s.writeBootEntry(ctx, &off, bootFX, 220) &&
			s.writeBootEntry(ctx, &off, bootLogo, 72) {
			s.bootStaged = true
			s.stageReadyMask |= shared.StageReadyBoot
			s.stageRev++
			s.stageChunkKind = shared.StageKindBoot
			s.stageChunkVRAM = shared.TileFontBase
			s.stageChunkCount = shared.BootTilesTotal
			s.stageChunkBulk = true
			s.stageChunkLast = true
			return true
		}
	}

	// Full-screen Plane B + Plane A bulk nametable upload (Intro, Title, Stage 1 start, Ending, GameOver).
	if s.planeRebuildPending && s.bootStaged && s.streamStep >= 8 {
		s.buildFullPlanes()
		if err := ctx.WriteTileStage(0, s.planeBuf[:]); err == nil {
			s.planeRebuildPending = false
			s.stageRev++
			s.stageChunkKind = shared.StageKindPlaneRebuild
			s.stageChunkVRAM = 0
			s.stageChunkCount = 0
			s.stageChunkBulk = true
			s.stageChunkLast = true
			return true
		}
	}

	if s.streamStep >= 8 {
		return false
	}

	switch s.streamKind {
	case shared.StageKindAct2: // Steps 0..1 = 64t ACT2_BG, Step 2 = 24t ACT2_FG (<= 2,048 B/frame)
		switch s.streamStep {
		case 0, 1:
			chunk := uint32(s.streamStep)
			start := chunk * 64 * 32
			if err := ctx.WriteTileStageString(0, s.act2BGData[start:start+64*32]); err == nil {
				s.stageRev++
				s.stageChunkKind = shared.StageKindAct2
				s.stageChunkVRAM = shared.TileAct2BGBase + uint16(chunk)*64
				s.stageChunkCount = 64
			}
			s.streamStep++
			return true
		case 2:
			if err := ctx.WriteTileStageString(0, s.act2FGData[:24*32]); err == nil {
				s.stageRev++
				s.stageChunkKind = shared.StageKindAct2
				s.stageChunkVRAM = shared.TileAct2FGBase
				s.stageChunkCount = 24
				s.stageChunkLast = true
			}
			s.streamStep = 8
			s.stageReadyMask |= shared.StageReadyAct2
			return true
		default:
			s.streamStep = 8
		}

	case shared.StageKindAct3: // Step 0 = 64t VOID_BG, Steps 1..4 = 4x64t BH_ANIM, Step 5 = 16t ACT3_FG
		switch {
		case s.streamStep == 0:
			if err := ctx.WriteTileStageString(0, s.voidBGData[:64*32]); err == nil {
				s.stageRev++
				s.stageChunkKind = shared.StageKindAct3
				s.stageChunkVRAM = shared.TileVoidBGBase
				s.stageChunkCount = 64
			}
			s.streamStep = 1
			return true
		case s.streamStep <= 4:
			fi := uint32(s.streamStep - 1)
			start := fi * 64 * 32
			if err := ctx.WriteTileStageString(0, s.bhAnimData[start:start+64*32]); err == nil {
				s.stageRev++
				s.stageChunkKind = shared.StageKindAct3
				s.stageChunkVRAM = shared.TileBHBase + uint16(fi)*64
				s.stageChunkCount = 64
			}
			s.streamStep++
			return true
		case s.streamStep == 5:
			if err := ctx.WriteTileStageString(0, s.act3FGData[:16*32]); err == nil {
				s.stageRev++
				s.stageChunkKind = shared.StageKindAct3
				s.stageChunkVRAM = shared.TileAct3FGBase
				s.stageChunkCount = 16
				s.stageChunkLast = true
			}
			s.streamStep = 8
			s.stageReadyMask |= shared.StageReadyAct3
			s.bhTileDirty = true
			return true
		default:
			s.streamStep = 8
		}

	case shared.StageKindBoss: // 3 chunks x 64 tiles = 192 tiles (2,048 B each)
		if s.streamStep < 3 {
			chunk := uint32(s.streamStep)
			start := chunk * 64 * 32
			if err := ctx.WriteTileStageString(0, s.bossData[start:start+64*32]); err == nil {
				s.stageRev++
				s.stageChunkKind = shared.StageKindBoss
				s.stageChunkVRAM = shared.TileBossBase + uint16(chunk)*64
				s.stageChunkCount = 64
				s.stageChunkLast = s.streamStep == 2
			}
			s.streamStep++
			if s.streamStep == 3 {
				s.streamStep = 8
				s.stageReadyMask |= shared.StageReadyBoss
			}
			return true
		}
		s.streamStep = 8

	default:
		s.streamStep = 8
	}
	return false
}

// --- Direct Sub-68K Graphics ASIC Planet Earth (Dynamic 1M -> 2M -> 1M) ---

func (s *Sim) earthCoords() (col, row uint8) {
	col = shared.EarthVPCol
	if s.earthX > 0 && s.earthX <= 256 {
		col = uint8(s.earthX >> 3)
	}
	row = shared.EarthVPRow
	if s.earthY >= 16 && s.earthY <= 160 {
		row = uint8(s.earthY >> 3)
	}
	return col, row
}

// stepEarthASIC manages dynamic 1M <-> 2M Word RAM switching and direct Sub-68K
// Graphics ASIC rendering of Approaching Planet Earth (64x64, NoWrap: true).
func (s *Sim) stepEarthASIC(ctx *segacd.SubContext, stagedThisFrame bool) {
	eCol, eRow := s.earthCoords()
	earthSwapLimit := uint8(27) - (eRow + 7)
	wantEarth := s.earthPackLoaded && s.earthActive &&
		(s.state == shared.StateAct1 ||
			(s.state == shared.StateTrans1To2 && (s.planeSwapKind != shared.PlaneSwapEarth || s.planeSwapRow < earthSwapLimit)))

	s.earthVisible = false
	s.earthCol = eCol
	s.earthRow = eRow

	if !wantEarth {
		if s.earthBound {
			s.earthBound = false
			if s.planeSwapKind == shared.PlaneSwapNone && s.subSwapKind == bgKindNone &&
				s.state >= shared.StateAct1 && s.state <= shared.StateBoss {
				s.subSwapKind = s.activeBGKind
				s.subSwapRow = s.earthRow
				s.subSwapEnd = s.earthRow + 8
			}
		}
		s.earthSceneUploaded = false
		if ctx.Mode() == segacd.Mode2M {
			ctx.RequestMode1M()
		}
		return
	}

	if ctx.Mode() != segacd.Mode2M {
		s.earthSceneUploaded = false
		_ = ctx.RequestMode2M()
		return
	}

	// Upload stamps + stamp map once after entering 2M Word RAM mode.
	if !s.earthSceneUploaded {
		s.earthVP = asic.NewViewport(shared.ASICViewportW, shared.ASICViewportH, shared.TileASICBase)
		if err := s.earthVP.SetWordRAMLayout(
			ctx.ASICStampsOffset(),
			ctx.ASICMapOffset(),
			ctx.ASICTraceOffset(),
			ctx.ASICImageOffset(),
		); err != nil {
			return
		}
		if err := s.earthVP.LoadScene(s.earthStamps, s.earthMap); err != nil {
			return
		}
		s.earthSceneUploaded = true
	}

	s.earthVisible = true
	s.earthBound = true

	// Never compete with a 2 KB tile-stage DMA chunk on the same VBlank (0 spills!).
	if stagedThisFrame {
		return
	}

	sc := s.earthScale
	if sc == 0 {
		sc = earthScaleFar
	}
	if err := s.earthVP.RenderAffineDirect(asic.Affine{
		CenterX: 128,
		CenterY: 128,
		ScaleX:  sc,
		ScaleY:  sc,
		Angle:   s.earthAngle,
		NoWrap:  true,
	}); err == nil {
		syncEarthASICDesktop(ctx, &s.earthVP)
		s.earthFrameRev++
	}
}

// --- 16-Slot Direct Sub-68K Stereo RF5C164 PCM SFX Helpers ---
// Channel map (8 hardware RF5C164 stereo channels):
//   Ch 0: Player primary weapon fire (PCMSFXPulseShot..PCMSFXMegaShot)
//   Ch 1: Charged shots (PCMSFXChargeLv1/Ult) & TOZ Drone (PCMSFXSiphonLaunch, PCMSFXTOZBlock)
//   Ch 2..4: Rotating stereo-panned explosions (PCMSFXExplosionSm, PCMSFXExplosionLg)
//   Ch 5: Enemy gunfire (PCMSFXEnemyShot, rate-limited) & orbital rail/laser zap (PCMSFXLaserZap)
//   Ch 6: Sacrifice Bomb (PCMSFXWeaponBomb) & Singularity lightning (PCMSFXThunder)
//   Ch 7: Dreadnought Boss roar (PCMSFXBossRoar)

func (s *Sim) playWeaponShotSFX(slot uint8) {
	s.sfx.PlayPanned(0, slot, 0xC4, s.playerCenterX())
}

func (s *Sim) playEnemyShotSFX(screenX int16) {
	if s.enemyShotSFXCD > 0 {
		return
	}
	s.enemyShotSFXCD = 7
	s.sfx.PlayPanned(5, shared.PCMSFXEnemyShot, 0xA8, screenX)
}

func (s *Sim) nextExplosionChannel() uint8 {
	ch := uint8(2) + s.expPCMChan
	s.expPCMChan++
	if s.expPCMChan >= 3 {
		s.expPCMChan = 0
	}
	return ch
}

func (s *Sim) playSFXExplosionSm(screenX int16) {
	s.sfx.PlayPanned(s.nextExplosionChannel(), shared.PCMSFXExplosionSm, 0xDC, screenX)
}

func (s *Sim) playSFXExplosionLg(screenX int16) {
	s.sfx.PlayPanned(s.nextExplosionChannel(), shared.PCMSFXExplosionLg, 0xF0, screenX)
}

func (s *Sim) playDroneBlockSFX() {
	s.queueCSBSFX(shared.CSBSFXHit)
	s.sfx.PlayPanned(1, shared.PCMSFXTOZBlock, 0xC8, s.drone.x)
}

// Ensure pcm import stays used cleanly for pcm.PanCenter callers in sim.go/weapons.go.
const pcmPanCenter = pcm.PanCenter
