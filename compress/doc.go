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

// Package compress provides zero-heap ZX0 and UFTC ROM decompression primitives.
//
// On Mega Drive targets, ZX0Unpack and UFTCUnpack lower directly to inline
// MC68000 assembly intrinsics (__rt_zx0_unpack and __rt_uftc_unpack) and treat
// baked ROM streams as trusted invariants (trapping on hardware or panicking on
// desktop if a stream is truncated or corrupt).
package compress
