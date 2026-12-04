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

// Package disc provides Chibiten's Tier-1 portable read-only disc and asset file API.
//
// On Sega CD targets (chibiten_md && chibiten_scd), files are read from the
// ISO-9660 disc root directory via the Sub-CPU BIOS. On desktop targets, files
// are read from the directory or fs.FS configured via SetRootDir or SetFS using
// the same case-insensitive / ISO-9660 ";1" normalized lookup rules.
// On bare Mega Drive cartridges (chibiten_md && !chibiten_scd), disc operations
// fail fast with ErrNotSupported.
package disc
