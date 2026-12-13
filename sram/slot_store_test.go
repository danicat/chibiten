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

package sram

import "testing"

func TestSlotStoreSaveLoadBackupAndErase(t *testing.T) {
	store := SlotStore{
		BaseOffset:  0,
		SlotStride:  64,
		PayloadSize: 32,
		SlotCount:   3,
		Version:     1,
		Magic:       [4]byte{'T', 'E', 'S', 'T'},
		BackupBase:  256,
	}

	payload := []byte("HERO_LV9_STAGE3")
	if err := store.Save(1, payload); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	var out [32]byte
	n, ok, err := store.Load(1, out[:])
	if err != nil || !ok || string(out[:n]) != string(payload) {
		t.Fatalf("Load got (%q, %v, %v), want (%q, true, nil)", string(out[:n]), ok, err, string(payload))
	}

	// Corrupt primary slot and verify automatic backup recovery + primary self-heal.
	if err := WriteUint8(store.BaseOffset+64+10, 0xFF); err != nil {
		t.Fatalf("corrupt write failed: %v", err)
	}
	n, ok, err = store.Load(1, out[:])
	if err != nil || !ok || string(out[:n]) != string(payload) {
		t.Fatalf("backup recovery Load got (%q, %v, %v), want (%q, true, nil)", string(out[:n]), ok, err, string(payload))
	}
	// Verify primary slot was self-healed by reading directly from primary without backup.
	primaryOnly := store
	primaryOnly.BackupBase = 0
	n, ok, err = primaryOnly.Load(1, out[:])
	if err != nil || !ok || string(out[:n]) != string(payload) {
		t.Fatalf("primary self-heal check got (%q, %v, %v), want (%q, true, nil)", string(out[:n]), ok, err, string(payload))
	}

	// Erase invalidates both primary and backup.
	if err := store.Erase(1); err != nil {
		t.Fatalf("Erase failed: %v", err)
	}
	_, ok, err = store.Load(1, out[:])
	if err != nil || ok {
		t.Fatalf("Load after Erase got (ok=%v, err=%v), want (false, nil)", ok, err)
	}
}

func TestSlotStoreRejectsUndersizedStride(t *testing.T) {
	store := SlotStore{
		SlotStride:  8, // smaller than SlotHeaderSize (10) + PayloadSize (4)
		PayloadSize: 4,
		SlotCount:   1,
		Version:     1,
		Magic:       [4]byte{'T', 'E', 'S', 'T'},
	}
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic when SlotStride < SlotHeaderSize + PayloadSize")
		}
	}()
	_ = store.Save(0, []byte("abcd"))
}
