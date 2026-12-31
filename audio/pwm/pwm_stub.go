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

//go:build chibiten_console && !chibiten_cpu_sh2

package pwm

func platformInit(_ uint32, _ uint16) error { return ErrNotSupported }
func platformSubmit(_ []int16, _ uint8) int { return 0 }
func platformSetVolume(_ uint8)             {}
func platformService() bool                 { return false }
func platformQueued() int                   { return 0 }
func platformStop()                         {}
