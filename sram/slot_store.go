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

package sram

// SlotHeaderSize is the fixed per-slot header overhead: 4-byte magic + 2-byte version + 2-byte length + 2-byte checksum.
const SlotHeaderSize uint32 = 10

// SlotStore manages fixed-size, checksummed save slots in battery-backed SRAM with optional backup mirroring.
// Zero-heap and Strict Hardware Go compliant.
type SlotStore struct {
	BaseOffset  uint32  // starting byte offset in SRAM
	SlotStride  uint32  // bytes reserved per slot (must be >= SlotHeaderSize + PayloadSize)
	PayloadSize uint16  // max payload bytes per slot
	SlotCount   uint8   // number of logical slots
	Version     uint16  // schema version tag checked on load
	Magic       [4]byte // 4-byte game signature (e.g. [4]byte{'C','S','M','D'})
	BackupBase  uint32  // optional non-zero base offset for redundant mirror slots
}

// Checksum16 computes a deterministic 16-bit checksum over header metadata and payload bytes.
func Checksum16(magic [4]byte, version, length uint16, payload []byte) uint16 {
	var sum uint16 = 0x5A3C
	sum = (sum << 3) ^ (sum >> 13) ^ uint16(magic[0])
	sum = (sum << 3) ^ (sum >> 13) ^ uint16(magic[1])
	sum = (sum << 3) ^ (sum >> 13) ^ uint16(magic[2])
	sum = (sum << 3) ^ (sum >> 13) ^ uint16(magic[3])
	sum = (sum << 3) ^ (sum >> 13) ^ version
	sum = (sum << 3) ^ (sum >> 13) ^ length
	for i := 0; i < len(payload); i++ {
		sum = (sum << 3) ^ (sum >> 13) ^ uint16(payload[i])
	}
	return sum
}

func (s *SlotStore) slotOffset(base uint32, slotIdx uint8) uint32 {
	minStride := SlotHeaderSize + uint32(s.PayloadSize)
	if s.SlotStride < minStride {
		panic("github.com/danicat/chibiten/sram: SlotStride smaller than SlotHeaderSize + PayloadSize")
	}
	return base + uint32(slotIdx)*s.SlotStride
}

func (s *SlotStore) writeAt(off uint32, payload []byte) error {
	var hdr [SlotHeaderSize]byte
	hdr[0] = s.Magic[0]
	hdr[1] = s.Magic[1]
	hdr[2] = s.Magic[2]
	hdr[3] = s.Magic[3]
	hdr[4] = uint8(s.Version >> 8)
	hdr[5] = uint8(s.Version)
	pLen := uint16(len(payload))
	hdr[6] = uint8(pLen >> 8)
	hdr[7] = uint8(pLen)
	csum := Checksum16(s.Magic, s.Version, pLen, payload)
	hdr[8] = uint8(csum >> 8)
	hdr[9] = uint8(csum)

	if err := Write(off, hdr[:]); err != nil {
		return err
	}
	if len(payload) > 0 {
		if err := Write(off+SlotHeaderSize, payload); err != nil {
			return err
		}
	}
	return nil
}

func (s *SlotStore) readAt(off uint32, dst []byte) (uint16, bool, error) {
	var hdr [SlotHeaderSize]byte
	if err := Read(off, hdr[:]); err != nil {
		return 0, false, err
	}
	if hdr[0] != s.Magic[0] || hdr[1] != s.Magic[1] || hdr[2] != s.Magic[2] || hdr[3] != s.Magic[3] {
		return 0, false, nil
	}
	ver := (uint16(hdr[4]) << 8) | uint16(hdr[5])
	if ver != s.Version {
		return 0, false, nil
	}
	pLen := (uint16(hdr[6]) << 8) | uint16(hdr[7])
	if pLen > s.PayloadSize || int(pLen) > len(dst) {
		return 0, false, nil
	}
	wantCsum := (uint16(hdr[8]) << 8) | uint16(hdr[9])
	if pLen > 0 {
		if err := Read(off+SlotHeaderSize, dst[:pLen]); err != nil {
			return 0, false, err
		}
	}
	if Checksum16(s.Magic, ver, pLen, dst[:pLen]) != wantCsum {
		return 0, false, nil
	}
	return pLen, true, nil
}

// Save writes payload into slotIdx with magic, version, and checksum headers (and mirrors to BackupBase if set).
func (s *SlotStore) Save(slotIdx uint8, payload []byte) error {
	if slotIdx >= s.SlotCount {
		panic("github.com/danicat/chibiten/sram: slot index out of range")
	}
	if len(payload) > int(s.PayloadSize) {
		panic("github.com/danicat/chibiten/sram: payload exceeds slot capacity")
	}
	if err := s.writeAt(s.slotOffset(s.BaseOffset, slotIdx), payload); err != nil {
		return err
	}
	if s.BackupBase != 0 {
		if err := s.writeAt(s.slotOffset(s.BackupBase, slotIdx), payload); err != nil {
			return err
		}
	}
	return Commit()
}

// Load reads and verifies slotIdx into dst. If the primary slot fails magic/version/checksum
// verification and BackupBase is configured, it checks the backup slot automatically.
func (s *SlotStore) Load(slotIdx uint8, dst []byte) (n uint16, valid bool, err error) {
	if slotIdx >= s.SlotCount {
		panic("github.com/danicat/chibiten/sram: slot index out of range")
	}
	n, valid, err = s.readAt(s.slotOffset(s.BaseOffset, slotIdx), dst)
	if err != nil || valid {
		return n, valid, err
	}
	if s.BackupBase != 0 {
		n, valid, err = s.readAt(s.slotOffset(s.BackupBase, slotIdx), dst)
		if err == nil && valid {
			// Self-heal the corrupted primary slot from the verified backup copy.
			if healErr := s.writeAt(s.slotOffset(s.BaseOffset, slotIdx), dst[:n]); healErr == nil {
				_ = Commit()
			}
		}
		return n, valid, err
	}
	return 0, false, nil
}

// Erase invalidates the magic header of slotIdx (and its backup mirror if configured).
func (s *SlotStore) Erase(slotIdx uint8) error {
	if slotIdx >= s.SlotCount {
		panic("github.com/danicat/chibiten/sram: slot index out of range")
	}
	var zeros [SlotHeaderSize]byte
	if err := Write(s.slotOffset(s.BaseOffset, slotIdx), zeros[:]); err != nil {
		return err
	}
	if s.BackupBase != 0 {
		if err := Write(s.slotOffset(s.BackupBase, slotIdx), zeros[:]); err != nil {
			return err
		}
	}
	return Commit()
}
