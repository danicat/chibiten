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

//go:build chibiten_md && !chibiten_scd

package directcolor

// adjustDMASourcePlatform leaves cartridge ROM (>2 MB at $200000+) and WRAM DMA
// addresses untouched on plain Mega Drive cartridges.
func adjustDMASourcePlatform(srcAddr uint32, words uint16) (uint32, uint16, error) {
	return srcAddr, words, nil
}
