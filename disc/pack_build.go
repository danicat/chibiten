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

//go:build !chibiten_md && !chibiten_scd_sub

package disc

import (
	"encoding/binary"
	"fmt"
)

// PackInput describes a single named asset to include in a CPAK bundle.
type PackInput struct {
	Name string
	Data []byte
}

// BuildPack encodes entries into a single-seek CPAK v1 binary bundle with
// 2-byte-aligned payloads. Entry names must be 1..8 ASCII characters
// ([A-Za-z0-9_.-]) and unique after uppercase normalization.
func BuildPack(entries []PackInput) ([]byte, error) {
	if len(entries) > 0xFFFF {
		return nil, fmt.Errorf("%w: too many entries (%d > 65535)", ErrInvalidPack, len(entries))
	}

	seen := make(map[[PackMaxNameLen]byte]struct{}, len(entries))
	names := make([][PackMaxNameLen]byte, len(entries))

	totalSize := uint64(PackHeaderSize) + uint64(len(entries))*uint64(PackEntrySize)
	for i, e := range entries {
		norm, err := normalizePackName(e.Name)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[norm]; dup {
			return nil, fmt.Errorf("%w: %q", ErrPackDuplicate, e.Name)
		}
		seen[norm] = struct{}{}
		names[i] = norm

		paddedLen := (uint64(len(e.Data)) + 1) &^ 1
		totalSize += paddedLen
		if totalSize > 0xFFFFFFFF {
			return nil, fmt.Errorf("%w: bundle exceeds 4 GiB limit", ErrInvalidPack)
		}
	}

	out := make([]byte, totalSize)
	copy(out[0:4], PackMagic)
	binary.BigEndian.PutUint16(out[4:6], PackVersion)
	binary.BigEndian.PutUint16(out[6:8], uint16(len(entries)))

	payloadOff := uint32(PackHeaderSize + len(entries)*PackEntrySize)
	for i, e := range entries {
		entOff := PackHeaderSize + i*PackEntrySize
		copy(out[entOff:entOff+PackMaxNameLen], names[i][:])
		binary.BigEndian.PutUint32(out[entOff+8:entOff+12], payloadOff)
		binary.BigEndian.PutUint32(out[entOff+12:entOff+16], uint32(len(e.Data)))
		copy(out[payloadOff:], e.Data)
		payloadOff += (uint32(len(e.Data)) + 1) &^ 1
	}

	return out, nil
}

func normalizePackName(name string) ([PackMaxNameLen]byte, error) {
	var out [PackMaxNameLen]byte
	if len(name) == 0 || len(name) > PackMaxNameLen {
		return out, fmt.Errorf("%w: %q must be 1..%d ASCII characters", ErrPackEntryName, name, PackMaxNameLen)
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		isValid := (c >= 'A' && c <= 'Z') ||
			(c >= 'a' && c <= 'z') ||
			(c >= '0' && c <= '9') ||
			c == '_' || c == '-' || c == '.'
		if !isValid {
			return out, fmt.Errorf("%w: invalid character %q in %q", ErrPackEntryName, c, name)
		}
		out[i] = upperASCII(c)
	}
	return out, nil
}
