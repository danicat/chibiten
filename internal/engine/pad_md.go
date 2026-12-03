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

//go:build chibiten_md

package engine

import "github.com/danicat/chibiten/internal/hal/md"

// PollPadsMD reads both Mega Drive controller ports and updates frame edge state.
func PollPadsMD() {
	b0, six0, conn0 := md.ReadPad(0)
	UpdatePadFrame(0, b0, six0, conn0)
	b1, six1, conn1 := md.ReadPad(1)
	UpdatePadFrame(1, b1, six1, conn1)
}
