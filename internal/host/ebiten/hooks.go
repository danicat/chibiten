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

package ebiten

import "sync"

// DirectColorHook overlays a direct-color CRAM DMA band onto vdp.FrameRGBA
// (and vdp.FrameRGBAInterlaced when Interlace2 is active) after VDP scanlines finish rendering.
type DirectColorHook func(vdp *VDPRenderer)

// ScanlineHook runs before each visible scanline visLine (0..223) during VDPRenderer.RenderFrame.
// Any CRAM or backdrop changes made to vdp are automatically restored when RenderFrame finishes.
type ScanlineHook func(visLine uint8, vdp *VDPRenderer)

var (
	desktopHooksMu    sync.RWMutex
	directColorHookFn DirectColorHook
	rasterScanlineFn  ScanlineHook
	shOverrideActive  bool
	shOverrideEnabled bool
	desktopSuperVDP   *SuperVDP
)

// SetDesktopSuperVDP registers or clears (when sv == nil) a shared SuperVDP
// instance composited by VDPRenderer.RenderFrame when no per-renderer SuperVDP
// is explicitly attached.
func SetDesktopSuperVDP(sv *SuperVDP) {
	desktopHooksMu.Lock()
	desktopSuperVDP = sv
	desktopHooksMu.Unlock()
}

// ClearDesktopSuperVDP removes any registered shared desktop SuperVDP.
func ClearDesktopSuperVDP() {
	SetDesktopSuperVDP(nil)
}

func snapshotDesktopSuperVDP() *SuperVDP {
	desktopHooksMu.RLock()
	sv := desktopSuperVDP
	desktopHooksMu.RUnlock()
	return sv
}

// SetDirectColorHook registers or clears (when fn == nil) the Desktop/Headless
// direct-color CRAM DMA post-frame overlay hook.
func SetDirectColorHook(fn DirectColorHook) {
	desktopHooksMu.Lock()
	directColorHookFn = fn
	desktopHooksMu.Unlock()
}

// ClearDirectColorHook removes any active direct-color overlay hook.
func ClearDirectColorHook() {
	SetDirectColorHook(nil)
}

// SetRasterScanlineHook registers or clears (when fn == nil) a per-scanline desktop
// hook invoked before rendering each visible scanline (0..223).
func SetRasterScanlineHook(fn ScanlineHook) {
	desktopHooksMu.Lock()
	rasterScanlineFn = fn
	desktopHooksMu.Unlock()
}

// ClearRasterScanlineHook removes any active per-scanline raster hook.
func ClearRasterScanlineHook() {
	SetRasterScanlineHook(nil)
}

// SetShadowHighlightOverride forces VDPRenderer Shadow/Highlight compositing on or off
// during RenderFrame without mutating core chibiten.Screen WRAM state.
func SetShadowHighlightOverride(enabled bool) {
	desktopHooksMu.Lock()
	shOverrideActive = true
	shOverrideEnabled = enabled
	desktopHooksMu.Unlock()
}

// ClearShadowHighlightOverride removes any Shadow/Highlight override so VDPRenderer
// uses its own HighlightShadow flag.
func ClearShadowHighlightOverride() {
	desktopHooksMu.Lock()
	shOverrideActive = false
	shOverrideEnabled = false
	desktopHooksMu.Unlock()
}

// ShadowHighlightOverride reports the current override state as (enabled, active).
func ShadowHighlightOverride() (enabled bool, active bool) {
	desktopHooksMu.RLock()
	enabled = shOverrideEnabled
	active = shOverrideActive
	desktopHooksMu.RUnlock()
	return enabled, active
}

// ResetDesktopHooks clears all registered optional desktop preview hooks.
func ResetDesktopHooks() {
	desktopHooksMu.Lock()
	directColorHookFn = nil
	rasterScanlineFn = nil
	shOverrideActive = false
	shOverrideEnabled = false
	desktopSuperVDP = nil
	desktopHooksMu.Unlock()
}

func snapshotDesktopHooks() (DirectColorHook, ScanlineHook, bool, bool) {
	desktopHooksMu.RLock()
	dc := directColorHookFn
	rs := rasterScanlineFn
	shActive := shOverrideActive
	shVal := shOverrideEnabled
	desktopHooksMu.RUnlock()
	return dc, rs, shActive, shVal
}

// SetCRAMIndexRaw sets a raw 9-bit BGR333 color word at linear CRAM index cramIdx (0..63).
func (r *VDPRenderer) SetCRAMIndexRaw(cramIdx uint8, bgr333 uint16) {
	if cramIdx >= 64 {
		panic("vdp: CRAM index out of range")
	}
	r.CRAM[cramIdx>>4][cramIdx&0x0F] = bgr333 & 0x0EEE
}
