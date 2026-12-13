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

package view

import (
	"github.com/danicat/chibiten"
	"github.com/danicat/chibiten/examples/aethervanguard/shared"
)

// Hardware VDP Window Plane HUD layout (40 cols x 2 rows on chibiten.PlaneWindow):
//
// Row 0: [P] S H O M | S:000000 | SH==== | L1L2L3 >>2 | ST1-A
//        0..10       11 12..19  20 21..25 26 27..32  33 34..38
// Row 1:  ^  1 2     | [112233] | BM DRN | PULSE LV1 ◆◇◇  (or HP [#########])
//        0..10       11 12..19  20 21..25 26 27..39

type alertSpec struct {
	icon uint16
	iPal uint8
	tPal uint8
	text string
}

var (
	wpnNamesShort = [5]string{"PULSE", "SPRD ", "HOME ", "ORBIT", "MEGA "}
	stageBadges   = [10]string{"ST1-A", "ST1-B", "ST1-C", "ORBIT", "ST2-A", "ST2-B", "WARP!", "ST3-A", "ST3-B", "BOSS!"}
	pow10         = [6]uint32{100000, 10000, 1000, 100, 10, 1}
	alertSpecs    = [7]alertSpec{
		{icon: shared.GlyphDroneAlert, iPal: 3, tPal: 3, text: " TOZ BLOCK! "},  // 1 (code 2)
		{icon: shared.GlyphWarnIcon, iPal: 3, tPal: 3, text: " GRAVITY!!  "},    // 2 (code 3)
		{icon: shared.GlyphWarnIcon, iPal: 3, tPal: 3, text: " ESCAPE!!   "},    // 3 (code 4)
		{icon: shared.GlyphBombDisabled, iPal: 3, tPal: 3, text: "BOMB OFFLINE"}, // 4 (code 5)
		{icon: shared.GlyphChargeLv1, iPal: 1, tPal: 1, text: " LV1 CHARGE "},   // 5 (code 11)
		{icon: shared.GlyphChargeLv2, iPal: 1, tPal: 3, text: " LV2 CHARGE "},   // 6 (code 12)
		{icon: shared.GlyphChargeLv3, iPal: 3, tPal: 3, text: " MAX CHARGE!"},   // 7 (code 13)
	}
)

func winCell(tile uint16, pal uint8) uint16 {
	if tile == 0 {
		return 0
	}
	return tile | (uint16(pal) << 13) | (1 << 15)
}

func charCell(ch byte, pal uint8) uint16 {
	var idx uint16
	switch {
	case ch >= '0' && ch <= '9':
		idx = uint16(ch - '0')
	case ch >= 'A' && ch <= 'Z':
		idx = uint16(10 + ch - 'A')
	case ch == ':':
		idx = 36
	case ch == '-':
		idx = 37
	case ch == '!':
		idx = 38
	default:
		return 0
	}
	return winCell(shared.TileFontBase+idx, pal)
}

func digitCell(d, pal uint8) uint16 {
	if d > 9 {
		d = 9
	}
	return winCell(shared.TileFontBase+uint16(d), pal)
}

func (v *View) fillStr(off uint8, s string, pal uint8) {
	for i := 0; i < len(s); i++ {
		v.rowBuf[off+uint8(i)] = charCell(s[i], pal)
	}
}

func (v *View) clearRowBuf(n uint8) {
	for i := uint8(0); i < n; i++ {
		v.rowBuf[i] = 0
	}
}

func (v *View) emitWin(scr *chibiten.Screen, x, y, count uint8) {
	scr.MapHLine(chibiten.PlaneWindow, v.rowBuf[:count], uint16(x), uint16(y), uint16(count))
	v.hudWritesLast += uint16(count)
	v.hudMapOps++
}

func (v *View) clearHUDWindow(scr *chibiten.Screen) {
	v.clearRowBuf(40)
	scr.MapHLine(chibiten.PlaneWindow, v.rowBuf[:40], 0, 0, 40)
	scr.MapHLine(chibiten.PlaneWindow, v.rowBuf[:40], 0, 1, 40)
}

func (v *View) initHUDWindowFrame(scr *chibiten.Screen) {
	div := winCell(shared.GlyphHudDivider, 1)
	v.clearRowBuf(40)
	v.rowBuf[11] = div
	v.rowBuf[12] = charCell('S', 1)
	v.rowBuf[13] = charCell(':', 1)
	v.rowBuf[20] = div
	v.rowBuf[26] = div
	v.rowBuf[31] = winCell(shared.GlyphSpeedPip, 1)
	v.rowBuf[33] = div
	v.emitWin(scr, 0, 0, 40)

	v.clearRowBuf(40)
	v.rowBuf[11] = div
	v.rowBuf[12] = winCell(shared.GlyphBarLeft, 1)
	v.rowBuf[19] = winCell(shared.GlyphBarRight, 1)
	v.rowBuf[20] = div
	v.rowBuf[26] = div
	v.emitWin(scr, 0, 1, 40)

	v.hudWinReady = true
	v.hudForceAll = true
}

func currentHUDAlertIdx(frame *shared.FramePacket) uint8 {
	switch {
	case frame.BombDisabledFlash > 0:
		return 4
	case frame.ChargeTier >= 1 && frame.ChargeTier <= 3:
		return 4 + frame.ChargeTier
	case frame.DroneBlockFlash > 0:
		return 1
	case (frame.State == shared.StateAct3 || frame.State == shared.StateBoss) && frame.GravityPulse >= 160:
		return 2
	case frame.State == shared.StateAct1 && frame.ActPhase == 0 && frame.AlarmPulse >= 160:
		return 3
	default:
		return 0
	}
}

func chargeMeterStep(timer, tier, maxTier uint8) uint8 {
	if timer == 0 {
		return 0
	}
	var step uint8
	switch {
	case tier >= 3:
		step = 6
	case tier == 2:
		if maxTier >= 3 && timer >= 72 {
			step = 5
		} else {
			step = 4
		}
	case tier == 1:
		if maxTier >= 2 && timer >= 39 {
			step = 3
		} else {
			step = 2
		}
	default:
		if timer >= 12 {
			step = 1
		}
	}
	if maxStep := maxTier << 1; step > maxStep {
		step = maxStep
	}
	return step
}

func rechargeSeconds(frames uint16) uint8 {
	if frames == 0 {
		return 0
	}
	sec := uint8(1)
	for frames > 60 && sec < 99 {
		frames -= 60
		sec++
	}
	return sec
}

func bossHPBarPips(hp, maxHP int16) uint8 {
	if hp <= 0 || maxHP <= 0 {
		return 0
	}
	rem := int32(hp) * 9
	denom := int32(maxHP)
	pips := uint8(0)
	for rem >= denom && pips < 9 {
		rem -= denom
		pips++
	}
	if pips == 0 {
		return 1
	}
	return pips
}

func stageBadgeID(state, actPhase uint8) uint8 {
	switch state {
	case shared.StateAct1:
		if actPhase < 2 {
			return actPhase
		}
		return 2
	case shared.StateTrans1To2:
		return 3
	case shared.StateAct2:
		if actPhase == 0 {
			return 4
		}
		return 5
	case shared.StateTrans2To3:
		return 6
	case shared.StateAct3:
		if actPhase == 0 {
			return 7
		}
		return 8
	case shared.StateBoss:
		return 9
	default:
		return 0
	}
}

func (v *View) updateHUD(scr *chibiten.Screen, frame *shared.FramePacket) {
	if frame.State < shared.StateAct1 || frame.State > shared.StateBoss {
		return
	}
	if !v.hudWinReady {
		v.initHUDWindowFrame(scr)
	}

	force := v.hudForceAll
	v.hudForceAll = false

	selW := frame.Weapon
	if selW >= 5 {
		selW = shared.WeaponPulse
	}

	// Widget 1: Panel 1 (cols 0..10, rows 0..1) — Visual 5-Weapon Select Strip + Level/Caret.
	if force || selW != v.hudWeapon || frame.WeaponMask != v.hudMask || frame.WeaponLevels != v.hudLevels {
		v.hudWeapon = selW
		v.hudMask = frame.WeaponMask
		v.hudLevels = frame.WeaponLevels
		v.clearRowBuf(22)
		for w := uint8(0); w < 5; w++ {
			col := 1 + w*2
			lv := frame.WeaponLevels[w]
			if lv == 0 || (frame.WeaponMask&(1<<w)) == 0 {
				v.rowBuf[col] = winCell(shared.GlyphWpnLocked, 1)
				continue
			}
			icon := shared.GlyphWpnPulse + uint16(w)
			if w == selW {
				v.rowBuf[col-1] = winCell(shared.GlyphWpnFrameL, 1)
				v.rowBuf[col] = winCell(icon, 3)
				v.rowBuf[col+1] = winCell(shared.GlyphWpnFrameR, 1)
				v.rowBuf[11+col] = winCell(shared.GlyphWpnCursor, 1)
			} else {
				v.rowBuf[col] = winCell(icon, 1)
				v.rowBuf[11+col] = digitCell(lv, 1)
			}
		}
		scr.MapHLine(chibiten.PlaneWindow, v.rowBuf[0:11], 0, 0, 11)
		scr.MapHLine(chibiten.PlaneWindow, v.rowBuf[11:22], 0, 1, 11)
		v.hudWritesLast += 22
		v.hudMapOps += 2
	}

	// Widget 2: Panel 2 Row 0 (cols 14..19) — 6-Digit Score (ONLY 6 tiles on score-tick frames!).
	if force || frame.Score != v.hudScore {
		v.hudScore = frame.Score
		val := frame.Score
		if val > 999999 {
			val = 999999
		}
		for i := uint8(0); i < 6; i++ {
			p := pow10[i]
			d := uint8(0)
			for val >= p {
				val -= p
				d++
			}
			v.rowBuf[i] = digitCell(d, 3)
		}
		v.emitWin(scr, 14, 0, 6)
	}

	// Widget 3: Panel 2 Row 1 (cols 13..18) — 3-Tier Charge Meter.
	maxTier := frame.WeaponLevels[selW]
	if maxTier < 1 {
		maxTier = 1
	} else if maxTier > 3 {
		maxTier = 3
	}
	cStep := chargeMeterStep(frame.ChargeTimer, frame.ChargeTier, maxTier)
	cFlash := frame.ChargeTier >= 3 && (frame.Frame&4) == 0
	if force || maxTier != v.hudChargeTier || cStep != v.hudChargeStep || cFlash != v.hudChargeFlash {
		v.hudChargeTier = maxTier
		v.hudChargeStep = cStep
		v.hudChargeFlash = cFlash
		maxCells := maxTier << 1
		for p := uint8(0); p < 6; p++ {
			tile := shared.GlyphBarEmpty
			pal := uint8(1)
			if p >= maxCells {
				tile = shared.GlyphWpnLocked
			} else if p < cStep {
				tile = shared.GlyphChargeLv1 + uint16(p>>1)
				if p >= 4 && cFlash {
					pal = 3
				}
			}
			v.rowBuf[p] = winCell(tile, pal)
		}
		v.emitWin(scr, 13, 1, 6)
	}

	// Widget 4: Panel 3 Row 0 (cols 21..25) — Shield Icon + 4-Cell Bar.
	if force || frame.Shield != v.hudShield {
		v.hudShield = frame.Shield
		if frame.Shield == 0 {
			v.rowBuf[0] = winCell(shared.GlyphWarnIcon, 3)
		} else {
			v.rowBuf[0] = winCell(shared.GlyphShield, 1)
		}
		for p := uint8(0); p < 4; p++ {
			tile := shared.GlyphBarEmpty
			if p < frame.Shield {
				tile = shared.GlyphBarFull
			}
			v.rowBuf[1+p] = winCell(tile, 1)
		}
		v.emitWin(scr, 21, 0, 5)
	}

	// Widget 5: Panel 3 Row 1 (cols 21..25) — Bomb & TOZ Drone Regen Status.
	hasStolen := (frame.WeaponMask &^ (1 << shared.WeaponPulse)) != 0
	droneOffline := frame.DroneState == shared.DroneOffline || frame.DroneRecharge > 0
	blk := frame.DroneBlockFlash > 0
	siph := frame.DroneState == shared.DroneLatched || frame.DroneState == shared.DroneLatchedBoss
	bombFlash := frame.BombDisabledFlash > 0 && (frame.BombDisabledFlash&4) != 0
	regenSec := rechargeSeconds(frame.DroneRecharge)
	var bFlags uint8
	if hasStolen {
		bFlags |= 1
	}
	if droneOffline {
		bFlags |= 2
	}
	if bombFlash {
		bFlags |= 4
	}
	if blk {
		bFlags |= 8
	}
	if siph {
		bFlags |= 16
	}
	if force || bFlags != v.hudBombFlags || (droneOffline && regenSec != v.hudRegenSec) {
		v.hudBombFlags = bFlags
		v.hudRegenSec = regenSec
		bTile := shared.GlyphBombReady
		bPal := uint8(1)
		if !hasStolen && droneOffline {
			bTile = shared.GlyphBombDisabled
			if bombFlash {
				bPal = 3
			}
		} else if hasStolen {
			bPal = 3
		}
		v.rowBuf[0] = winCell(bTile, bPal)
		if droneOffline {
			dPal := uint8(1)
			if bombFlash {
				dPal = 3
			}
			v.rowBuf[1] = winCell(shared.GlyphDroneRegen, dPal)
			if bombFlash {
				v.fillStr(2, "NO!", 3)
			} else {
				sec := regenSec
				tens := uint8(0)
				for sec >= 10 {
					sec -= 10
					tens++
				}
				v.rowBuf[2] = 0
				if tens > 0 {
					v.rowBuf[2] = digitCell(tens, 1)
				}
				v.rowBuf[3] = digitCell(sec, 1)
				v.rowBuf[4] = charCell('S', 1)
			}
		} else {
			dGlyph := shared.GlyphDroneIcon
			dPal := uint8(1)
			lbl := "DRN"
			if blk {
				dGlyph = shared.GlyphDroneAlert
				dPal = 3
				lbl = "BLK"
			} else if siph {
				dPal = 3
				lbl = "TOZ"
			} else if hasStolen {
				lbl = "WPN"
			}
			v.rowBuf[1] = winCell(dGlyph, dPal)
			v.fillStr(2, lbl, dPal)
		}
		v.emitWin(scr, 21, 1, 5)
	}

	// Widget 6: Panel 4 Row 0 (cols 27..38) — Lives + Speed + Stage Badge.
	badge := stageBadgeID(frame.State, frame.ActPhase)
	if force || frame.Lives != v.hudLives || frame.SpeedLevel != v.hudSpeed || badge != v.hudStageBadge {
		v.hudLives = frame.Lives
		v.hudSpeed = frame.SpeedLevel
		v.hudStageBadge = badge
		v.clearRowBuf(12)
		for p := uint8(0); p < 3; p++ {
			if p < frame.Lives {
				v.rowBuf[p] = winCell(shared.GlyphLifeIcon, 1)
			}
		}
		v.rowBuf[4] = winCell(shared.GlyphSpeedPip, 1)
		v.rowBuf[5] = digitCell(frame.SpeedLevel, 3)
		v.rowBuf[6] = winCell(shared.GlyphHudDivider, 1)
		sPal := uint8(1)
		if frame.State == shared.StateBoss || frame.State == shared.StateTrans1To2 || frame.State == shared.StateTrans2To3 {
			sPal = 3
		}
		v.fillStr(7, stageBadges[badge], sPal)
		v.emitWin(scr, 27, 0, 12)
	}

	// Widget 7: Panel 4 Row 1 (cols 27..39, 13 cells) — Boss HP Bar / Alert / Active Weapon.
	if frame.State == shared.StateBoss && frame.BossActive {
		pips := bossHPBarPips(frame.BossHP, frame.BossMaxHP)
		if force || !v.hudBossVis || pips != v.hudBossPips {
			v.hudBossVis = true
			v.hudBossPips = pips
			v.rowBuf[0] = charCell('H', 3)
			v.rowBuf[1] = charCell('P', 3)
			v.rowBuf[2] = winCell(shared.GlyphBossBarL, 1)
			for p := uint8(0); p < 9; p++ {
				tile := shared.GlyphBossBarEmp
				if p < pips {
					tile = shared.GlyphBossBarFill
				}
				v.rowBuf[3+p] = winCell(tile, 1)
			}
			v.rowBuf[12] = winCell(shared.GlyphBossBarR, 1)
			v.emitWin(scr, 27, 1, 13)
		}
		return
	}

	alert := currentHUDAlertIdx(frame)
	selLv := frame.WeaponLevels[selW]
	if force || v.hudBossVis || alert != v.hudAlert || (alert == 0 && (selW != v.hudPanel4Wpn || selLv != v.hudPanel4Lv)) {
		v.hudBossVis = false
		v.hudAlert = alert
		v.hudPanel4Wpn = selW
		v.hudPanel4Lv = selLv
		v.clearRowBuf(13)
		if alert > 0 {
			sp := &alertSpecs[alert-1]
			v.rowBuf[0] = winCell(sp.icon, sp.iPal)
			v.fillStr(1, sp.text, sp.tPal)
		} else {
			v.fillStr(0, wpnNamesShort[selW], 1)
			v.rowBuf[6] = charCell('L', 1)
			v.rowBuf[7] = charCell('V', 1)
			v.rowBuf[8] = digitCell(selLv, 3)
			for p := uint8(0); p < 3; p++ {
				if p < selLv {
					v.rowBuf[10+p] = winCell(shared.GlyphWpnPipFull, 3)
				} else {
					v.rowBuf[10+p] = winCell(shared.GlyphWpnPipEmpty, 1)
				}
			}
		}
		v.emitWin(scr, 27, 1, 13)
	}
}
