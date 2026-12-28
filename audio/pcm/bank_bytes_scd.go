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

//go:build chibiten_md && chibiten_scd

package pcm

import halmcd "github.com/danicat/chibiten/internal/hal/mcd"

func (b *Bank) platformLoadFromBytes(data string) error {
	n := len(data)
	if n < HeaderPageBytes {
		return ErrInvalidBank
	}
	if n > MaxBankBytes {
		return ErrBankTooLarge
	}
	if err := b.parseHeader(data[:HeaderPageBytes]); err != nil {
		return err
	}

	if err := halmcd.WaitWordRAMMain(); err != nil {
		b.loaded = false
		return ErrLoadFailed
	}
	if err := halmcd.StopPCM(0xFF); err != nil {
		b.loaded = false
		return ErrLoadFailed
	}
	const chunkSize = 256
	var buf [chunkSize]byte
	for off := 0; off < n; off += chunkSize {
		end := off + chunkSize
		if end > n {
			end = n
		}
		chunkLen := end - off
		for i := 0; i < chunkLen; i++ {
			buf[i] = data[off+i]
		}
		if err := halmcd.UploadPCM(uint16(off), scdPCMHeaderStageOffset, buf[:chunkLen]); err != nil {
			b.loaded = false
			return ErrLoadFailed
		}
	}
	return nil
}
