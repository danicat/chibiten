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

//go:build js && wasm

package engine

import (
	"encoding/base64"
	"fmt"
	"syscall/js"

	"github.com/danicat/chibiten/internal/hal/md"
)

const defaultWASMSRAMKey = "chibiten:sram:default"

func safeJSRun(fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("chibiten: browser localStorage error: %v", r)
		}
	}()
	return fn()
}

func wasmLocalStorage() (ls js.Value, err error) {
	err = safeJSRun(func() error {
		win := js.Global().Get("window")
		if win.IsUndefined() || win.IsNull() {
			return fmt.Errorf("chibiten: window.localStorage is unavailable")
		}
		v := win.Get("localStorage")
		if v.IsUndefined() || v.IsNull() {
			return fmt.Errorf("chibiten: window.localStorage is unavailable")
		}
		ls = v
		return nil
	})
	return ls, err
}

func (d *DesktopSRAMState) wasmStorageKey() string {
	if d.filePath != "" {
		return "chibiten:sram:" + d.filePath
	}
	return defaultWASMSRAMKey
}

func (d *DesktopSRAMState) ensureWASMLoaded() {
	if d.wasmLoaded {
		return
	}
	d.wasmLoaded = true
	// Best-effort initial hydration on first ReadSRAM/WriteSRAM; explicit LoadFromFile
	// returns any storage or decode error directly.
	_ = d.LoadFromFile()
}

func (d *DesktopSRAMState) commitPlatformSRAM() error {
	return d.FlushToFile()
}

// LoadFromFile loads persisted SRAM bytes from browser localStorage on WebAssembly.
func (d *DesktopSRAMState) LoadFromFile() error {
	ls, err := wasmLocalStorage()
	if err != nil {
		return err
	}
	var val js.Value
	if err := safeJSRun(func() error {
		val = ls.Call("getItem", d.wasmStorageKey())
		return nil
	}); err != nil {
		return err
	}
	d.wasmLoaded = true
	if val.IsNull() || val.IsUndefined() {
		d.buf = [md.SRAMSize]byte{}
		d.dirty = false
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(val.String())
	if err != nil {
		return fmt.Errorf("chibiten: decode SRAM localStorage %q: %w", d.wasmStorageKey(), err)
	}
	if uint32(len(raw)) > md.SRAMSize {
		return fmt.Errorf("chibiten: SRAM localStorage %q size %d exceeds %d bytes", d.wasmStorageKey(), len(raw), md.SRAMSize)
	}
	d.buf = [md.SRAMSize]byte{}
	copy(d.buf[:], raw)
	d.dirty = false
	return nil
}

// FlushToFile writes SRAM bytes to browser localStorage on WebAssembly.
func (d *DesktopSRAMState) FlushToFile() error {
	ls, err := wasmLocalStorage()
	if err != nil {
		return err
	}
	encoded := base64.StdEncoding.EncodeToString(d.buf[:])
	if err := safeJSRun(func() error {
		ls.Call("setItem", d.wasmStorageKey(), encoded)
		return nil
	}); err != nil {
		return err
	}
	d.dirty = false
	return nil
}
