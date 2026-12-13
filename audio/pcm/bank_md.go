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

package pcm

func (b *Bank) platformLoad(_ string) error                            { return ErrNotSupported }
func (b *Bank) platformLoadFromBytes(_ string) error                   { return ErrNotSupported }
func (b *Bank) platformPlay(_, _, _ uint8, _, _ uint16, _ uint8) bool  { return true }
func (b *Bank) platformStop(_ uint8)                                   {}
