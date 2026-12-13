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

import "github.com/danicat/chibiten/examples/aethervanguard/shared"

// Enemy spawn / behavior flags (stored on Enemy.flags).
const (
	efTopMount uint8 = 1 << 0 // Ceiling-mounted Station Turret (flipY = true)
	efAltPath  uint8 = 1 << 1 // Inverted sine / alternate drift direction
	efTwinPair uint8 = 1 << 2 // Also spawns mirrored wingman/pair slightly staggered
	efEscort   uint8 = 1 << 3 // Also spawns flanking seeker/pod escort
)

// waveEvent describes a single authored spawn beat in a stage phase.
// Compact 4-byte layout keeps all 3 stages' choreography tiny in PRG-RAM .rodata.
type waveEvent struct {
	delay uint8
	kind  EnemyKind
	y     uint8
	flags uint8
}

// Stage 1 — Phase 1A: Exploding Colony Station Escape (~15s).
var act1PhaseAWaves = [20]waveEvent{
	{42, enemyInterceptor, 96, 0},
	{36, enemyStationTurret, 174, 0},
	{40, enemyInterceptor, 64, efTwinPair},
	{38, enemyStationTurret, 26, efTopMount},
	{44, enemySpreadTurret, 112, 0},
	{38, enemyInterceptor, 140, efAltPath},
	{34, enemyStationTurret, 174, efTwinPair},
	{44, enemyInterceptor, 76, efTwinPair},
	{42, enemyHomingDrone, 116, 0},
	{38, enemyStationTurret, 26, efTopMount},
	{46, enemySpreadTurret, 84, 0},
	{38, enemyStationTurret, 174, 0},
	{40, enemyInterceptor, 144, efTwinPair},
	{44, enemyShieldCarrier, 108, 0},
	{38, enemyStationTurret, 26, efTopMount | efTwinPair},
	{42, enemyHomingDrone, 72, efTwinPair},
	{44, enemySpreadTurret, 136, 0},
	{40, enemyInterceptor, 96, efTwinPair},
	{38, enemyStationTurret, 174, 0},
	{48, enemyShieldCarrier, 92, efEscort},
}

// Stage 1 — Phase 1B: Armada Pursuit in Deep Space (~13s).
var act1PhaseBWaves = [18]waveEvent{
	{38, enemyInterceptor, 68, efTwinPair},
	{42, enemyHomingDrone, 112, 0},
	{40, enemySpreadTurret, 80, 0},
	{44, enemyInterceptor, 148, efAltPath},
	{42, enemyHomingDrone, 64, efTwinPair},
	{46, enemyShieldCarrier, 110, 0},
	{40, enemySpreadTurret, 144, 0},
	{38, enemyInterceptor, 88, efTwinPair},
	{44, enemyRailStriker, 108, 0},
	{40, enemyHomingDrone, 156, 0},
	{42, enemyHomingDrone, 60, efAltPath},
	{46, enemySpreadTurret, 76, efEscort},
	{40, enemyInterceptor, 124, efTwinPair},
	{48, enemyShieldCarrier, 96, 0},
	{42, enemyRailStriker, 142, 0},
	{40, enemyHomingDrone, 84, efTwinPair},
	{44, enemySpreadTurret, 128, 0},
	{48, enemyShieldCarrier, 112, efEscort},
}

// Stage 1 — Phase 1C: Dense Asteroid Belt (~16s).
var act1PhaseCWaves = [24]waveEvent{
	{36, enemyAsteroidMed, 64, 0},
	{34, enemyAsteroidMed, 144, efAltPath},
	{44, enemyAsteroidLarge, 104, 0},
	{38, enemyInterceptor, 56, 0},
	{36, enemyAsteroidMed, 162, 0},
	{44, enemyAsteroidLarge, 72, efAltPath},
	{40, enemyHomingDrone, 136, 0},
	{36, enemyAsteroidMed, 92, efTwinPair},
	{46, enemyAsteroidLarge, 148, 0},
	{42, enemySpreadTurret, 68, 0},
	{36, enemyAsteroidMed, 120, 0},
	{44, enemyAsteroidLarge, 86, efAltPath},
	{40, enemyInterceptor, 152, efTwinPair},
	{38, enemyAsteroidMed, 52, efAltPath},
	{46, enemyShieldCarrier, 112, 0},
	{40, enemyAsteroidLarge, 138, 0},
	{36, enemyAsteroidMed, 74, efTwinPair},
	{42, enemyHomingDrone, 100, efTwinPair},
	{44, enemyAsteroidLarge, 64, 0},
	{38, enemyAsteroidMed, 156, efAltPath},
	{44, enemySpreadTurret, 128, 0},
	{40, enemyAsteroidLarge, 108, efAltPath},
	{42, enemyRailStriker, 78, 0},
	{48, enemyShieldCarrier, 96, 0},
}

// Stage 2 — Phase 2A: Earth Orbital Defense Ring (~20s).
var act2PhaseAWaves = [26]waveEvent{
	{44, enemyPodSat, 72, efTwinPair},
	{44, enemyLaserSat, 110, 0},
	{40, enemyInterceptor, 60, 0},
	{42, enemyPodSat, 148, efAltPath},
	{48, enemyLaserSat, 74, 0},
	{40, enemyPodSat, 108, efTwinPair},
	{44, enemyRailStriker, 144, 0},
	{46, enemyLaserSat, 142, 0},
	{42, enemyShieldCarrier, 96, 0},
	{40, enemyPodSat, 64, efTwinPair},
	{44, enemyHomingDrone, 128, efTwinPair},
	{48, enemyLaserSat, 84, efEscort},
	{42, enemyPodSat, 152, 0},
	{44, enemySpreadTurret, 66, 0},
	{42, enemyInterceptor, 116, efTwinPair},
	{48, enemyLaserSat, 136, 0},
	{40, enemyPodSat, 82, efAltPath},
	{44, enemyRailStriker, 68, 0},
	{46, enemyShieldCarrier, 124, 0},
	{42, enemyLaserSat, 68, 0},
	{44, enemyLaserSat, 152, efAltPath},
	{40, enemyPodSat, 108, efTwinPair},
	{44, enemyHomingDrone, 88, efTwinPair},
	{46, enemyRailStriker, 132, 0},
	{44, enemyLaserSat, 104, efEscort},
	{48, enemyShieldCarrier, 84, 0},
}

// Stage 2 — Phase 2B: Atmospheric Re-Entry Firestorm (~21s).
var act2PhaseBWaves = [28]waveEvent{
	{40, enemyWreckage, 42, 0},
	{38, enemyRailStriker, 98, 0},
	{40, enemyWreckage, 68, efAltPath},
	{44, enemyLaserSat, 138, 0},
	{38, enemyAsteroidMed, 54, 0},
	{42, enemyWreckage, 46, 0},
	{44, enemySpreadTurret, 148, 0},
	{40, enemyPodSat, 82, efTwinPair},
	{42, enemyWreckage, 62, 0},
	{44, enemyRailStriker, 64, 0},
	{46, enemyShieldCarrier, 114, 0},
	{38, enemyWreckage, 44, efAltPath},
	{42, enemyHomingDrone, 76, efTwinPair},
	{44, enemyLaserSat, 126, 0},
	{40, enemyWreckage, 58, 0},
	{42, enemyAsteroidMed, 104, efTwinPair},
	{46, enemyRailStriker, 144, 0},
	{40, enemyWreckage, 48, 0},
	{44, enemySpreadTurret, 84, efEscort},
	{42, enemyPodSat, 132, efTwinPair},
	{44, enemyWreckage, 64, efAltPath},
	{46, enemyLaserSat, 74, 0},
	{42, enemyHomingDrone, 146, efTwinPair},
	{46, enemyShieldCarrier, 104, 0},
	{40, enemyWreckage, 50, 0},
	{44, enemyRailStriker, 86, 0},
	{44, enemyLaserSat, 136, 0},
	{48, enemySpreadTurret, 108, efEscort},
}

// Stage 3 — Phase 3A: Singularity Gravity Well Gauntlet (~17s).
var act3PhaseAWaves = [22]waveEvent{
	{44, enemyHomingDrone, 72, efTwinPair},
	{46, enemyAsteroidLarge, 116, 0},
	{44, enemyRailStriker, 144, 0},
	{42, enemyAsteroidMed, 64, efTwinPair},
	{48, enemyLaserSat, 84, 0},
	{44, enemySpreadTurret, 148, 0},
	{42, enemyHomingDrone, 104, efTwinPair},
	{46, enemyShieldCarrier, 82, 0},
	{44, enemyAsteroidLarge, 136, efAltPath},
	{42, enemyRailStriker, 68, 0},
	{46, enemyPodSat, 112, efTwinPair},
	{48, enemyLaserSat, 144, 0},
	{42, enemyAsteroidMed, 88, 0},
	{44, enemySpreadTurret, 72, efEscort},
	{46, enemyHomingDrone, 132, efTwinPair},
	{44, enemyAsteroidLarge, 78, 0},
	{46, enemyRailStriker, 120, 0},
	{48, enemyShieldCarrier, 104, 0},
	{44, enemyLaserSat, 68, 0},
	{42, enemyAsteroidMed, 152, efAltPath},
	{46, enemySpreadTurret, 116, 0},
	{48, enemyHomingDrone, 84, efTwinPair},
}

// Stage 3 — Phase 3B: Event Horizon Final Assault (~15s) -> Dreadnought Boss.
var act3PhaseBWaves = [20]waveEvent{
	{42, enemyRailStriker, 74, 0},
	{42, enemyRailStriker, 146, efAltPath},
	{44, enemyLaserSat, 108, efEscort},
	{40, enemyAsteroidLarge, 68, 0},
	{44, enemyPodSat, 136, efTwinPair},
	{46, enemySpreadTurret, 84, 0},
	{42, enemyHomingDrone, 118, efTwinPair},
	{46, enemyShieldCarrier, 96, 0},
	{44, enemyLaserSat, 64, 0},
	{44, enemyLaserSat, 150, efAltPath},
	{40, enemyAsteroidMed, 104, efTwinPair},
	{44, enemyRailStriker, 86, 0},
	{42, enemyHomingDrone, 142, efTwinPair},
	{46, enemySpreadTurret, 72, efEscort},
	{44, enemyAsteroidLarge, 126, 0},
	{46, enemyShieldCarrier, 88, 0},
	{42, enemyPodSat, 112, efTwinPair},
	{44, enemyLaserSat, 136, 0},
	{44, enemyRailStriker, 72, 0},
	{48, enemyShieldCarrier, 110, efEscort},
}

// spawnWaveEvent spawns the primary enemy plus any paired wingman or escort.
func (s *Sim) spawnWaveEvent(w waveEvent) {
	y := int16(w.y)
	s.spawnEnemyWithFlags(w.kind, 326, y, w.flags)

	if w.flags&efTwinPair != 0 {
		my := int16(212) - y
		if my < 28 {
			my = 28
		} else if my > 184 {
			my = 184
		}
		twinFlags := (w.flags &^ (efTwinPair | efEscort)) ^ efAltPath
		if w.kind == enemyStationTurret {
			if w.flags&efTopMount != 0 {
				twinFlags &^= efTopMount
				my = 174
			} else {
				twinFlags |= efTopMount
				my = 26
			}
		}
		s.spawnEnemyWithFlags(w.kind, 342, my, twinFlags)
	}

	if w.flags&efEscort != 0 {
		ey := y + 28
		if ey > 180 {
			ey = y - 28
		}
		escortKind := enemyHomingDrone
		if s.state == shared.StateAct2 {
			escortKind = enemyPodSat
		}
		s.spawnEnemyWithFlags(escortKind, 346, ey, efAltPath)
	}
}

// stepWaveTable advances a phase wave table and reports true when all entries have spawned.
func (s *Sim) stepWaveTable(table []waveEvent) bool {
	if int(s.waveSpawned) >= len(table) {
		return true
	}
	if s.spawnTimer > 0 {
		s.spawnTimer--
		return false
	}
	w := table[s.waveSpawned]
	s.spawnWaveEvent(w)
	s.waveSpawned++
	if int(s.waveSpawned) < len(table) {
		s.spawnTimer = table[s.waveSpawned].delay
	}
	return false
}
