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

package disc

func platformFileSize(name string) (uint32, bool) {
	_ = name
	return 0, false
}

func platformReadFile(name string, dst []byte) (int, error) {
	_, _ = name, dst
	return 0, ErrNotSupported
}

func platformArenaLoad(a *Arena, name string) (string, error) {
	_, _ = a, name
	return "", ErrNotSupported
}

func platformArenaReset(a *Arena) {
	a.used = 0
	a.epoch++
}
