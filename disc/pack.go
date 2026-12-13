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

package disc

// CPAK binary format constants (big-endian integers, 2-byte aligned payloads).
const (
	PackMagic      = "CPAK"
	PackVersion    = uint16(1)
	PackHeaderSize = 8
	PackEntrySize  = 16
	PackMaxNameLen = 8
)

// Sentinel errors returned by CPAK bundle operations.
const (
	ErrInvalidPack   StaticError = "disc: invalid CPAK bundle"
	ErrPackVersion   StaticError = "disc: unsupported CPAK version"
	ErrPackEntryName StaticError = "disc: invalid CPAK entry name"
	ErrPackDuplicate StaticError = "disc: duplicate CPAK entry name"
)

// PackView is a zero-WRAM, read-only view over a single-seek CPAK bundle
// loaded into an immutable string (such as a Word RAM Arena view on Sega CD).
// Lookup and Entry return zero-copy sub-string slices directly inside the
// backing storage, with every payload guaranteed 2-byte aligned for VDP DMA.
type PackView struct {
	data  string
	count uint16
}

// OpenPack validates a raw CPAK bundle string and returns a PackView.
// It fails fast with ErrInvalidPack or ErrPackVersion on truncated, malformed,
// unaligned, or out-of-bounds bundles.
func OpenPack(data string) (PackView, error) {
	n := uint32(len(data))
	if n < PackHeaderSize {
		return PackView{}, ErrInvalidPack
	}
	if data[0] != 'C' || data[1] != 'P' || data[2] != 'A' || data[3] != 'K' {
		return PackView{}, ErrInvalidPack
	}
	ver := readBE16(data, 4)
	if ver != PackVersion {
		return PackView{}, ErrPackVersion
	}
	count := readBE16(data, 6)
	dirEnd := uint32(PackHeaderSize) + uint32(count)*uint32(PackEntrySize)
	if dirEnd > n {
		return PackView{}, ErrInvalidPack
	}
	for i := uint16(0); i < count; i++ {
		entOff := uint32(PackHeaderSize) + uint32(i)*uint32(PackEntrySize)
		if data[entOff] == 0 {
			return PackView{}, ErrInvalidPack
		}
		off := readBE32(data, entOff+8)
		length := readBE32(data, entOff+12)
		if (off&1) != 0 || off < dirEnd || off > n || length > n-off {
			return PackView{}, ErrInvalidPack
		}
	}
	return PackView{data: data, count: count}, nil
}

// Count returns the number of entries in the bundle.
func (p PackView) Count() int {
	return int(p.count)
}

// Entry returns the zero-copy payload slice for entry index idx (0..Count()-1).
func (p PackView) Entry(idx int) (string, bool) {
	if idx < 0 || idx >= int(p.count) {
		return "", false
	}
	entOff := uint32(PackHeaderSize) + uint32(idx)*uint32(PackEntrySize)
	off := readBE32(p.data, entOff+8)
	length := readBE32(p.data, entOff+12)
	return p.data[off : off+length], true
}

// EntryName returns the zero-copy ASCII name of entry index idx (0..Count()-1).
func (p PackView) EntryName(idx int) (string, bool) {
	if idx < 0 || idx >= int(p.count) {
		return "", false
	}
	entOff := uint32(PackHeaderSize) + uint32(idx)*uint32(PackEntrySize)
	end := entOff + PackMaxNameLen
	for k := entOff; k < end; k++ {
		if p.data[k] == 0 {
			return p.data[entOff:k], true
		}
	}
	return p.data[entOff:end], true
}

// Lookup finds the entry matching name (case-insensitive ASCII, 1..8 chars)
// and returns its zero-copy payload slice directly inside the backing storage.
func (p PackView) Lookup(name string) (string, bool) {
	nlen := len(name)
	if nlen == 0 || nlen > PackMaxNameLen {
		return "", false
	}
	for i := uint16(0); i < p.count; i++ {
		entOff := uint32(PackHeaderSize) + uint32(i)*uint32(PackEntrySize)
		if matchPackName(p.data, entOff, name) {
			off := readBE32(p.data, entOff+8)
			length := readBE32(p.data, entOff+12)
			return p.data[off : off+length], true
		}
	}
	return "", false
}

func matchPackName(data string, entOff uint32, query string) bool {
	qlen := len(query)
	for k := 0; k < PackMaxNameLen; k++ {
		ec := data[entOff+uint32(k)]
		if k < qlen {
			qc := upperASCII(query[k])
			if upperASCII(ec) != qc {
				return false
			}
		} else {
			return ec == 0
		}
	}
	return true
}

func upperASCII(c byte) byte {
	if c >= 'a' && c <= 'z' {
		return c - ('a' - 'A')
	}
	return c
}

func readBE16(s string, off uint32) uint16 {
	return (uint16(s[off]) << 8) | uint16(s[off+1])
}

func readBE32(s string, off uint32) uint32 {
	return (uint32(s[off]) << 24) |
		(uint32(s[off+1]) << 16) |
		(uint32(s[off+2]) << 8) |
		uint32(s[off+3])
}
