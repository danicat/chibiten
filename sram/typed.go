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

// ReadUint8 reads an unsigned 8-bit integer from battery SRAM at offset.
func ReadUint8(offset uint32) (uint8, error) {
	var b [1]byte
	if err := Read(offset, b[:]); err != nil {
		return 0, err
	}
	return b[0], nil
}

// WriteUint8 writes an unsigned 8-bit integer to battery SRAM at offset.
func WriteUint8(offset uint32, v uint8) error {
	var b [1]byte
	b[0] = v
	return Write(offset, b[:])
}

// ReadUint16 reads a big-endian 16-bit integer from battery SRAM at offset.
func ReadUint16(offset uint32) (uint16, error) {
	var b [2]byte
	if err := Read(offset, b[:]); err != nil {
		return 0, err
	}
	return (uint16(b[0]) << 8) | uint16(b[1]), nil
}

// WriteUint16 writes a big-endian 16-bit integer to battery SRAM at offset.
func WriteUint16(offset uint32, v uint16) error {
	var b [2]byte
	b[0] = uint8(v >> 8)
	b[1] = uint8(v)
	return Write(offset, b[:])
}

// ReadUint32 reads a big-endian 32-bit integer from battery SRAM at offset.
func ReadUint32(offset uint32) (uint32, error) {
	var b [4]byte
	if err := Read(offset, b[:]); err != nil {
		return 0, err
	}
	return (uint32(b[0]) << 24) | (uint32(b[1]) << 16) | (uint32(b[2]) << 8) | uint32(b[3]), nil
}

// WriteUint32 writes a big-endian 32-bit integer to battery SRAM at offset.
func WriteUint32(offset uint32, v uint32) error {
	var b [4]byte
	b[0] = uint8(v >> 24)
	b[1] = uint8(v >> 16)
	b[2] = uint8(v >> 8)
	b[3] = uint8(v)
	return Write(offset, b[:])
}
