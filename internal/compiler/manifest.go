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

package compiler

import "github.com/danicat/chibiten/internal/manifest"

// ManifestFileName is the optional project manifest filename recognized by
// chibiten build and chibiten run.
const ManifestFileName = manifest.FileName

// Manifest represents optional project-level defaults loaded from chibiten.toml.
// CLI flags always take precedence over values from chibiten.toml.
type Manifest = manifest.Manifest

// SegaCDManifest holds Sega CD-specific settings from [segacd] in chibiten.toml.
type SegaCDManifest = manifest.SegaCDManifest

// LoadManifest loads chibiten.toml from dir if present. If the file does not
// exist, LoadManifest returns (nil, nil). Malformed TOML fails fast with a
// line-numbered error.
func LoadManifest(dir string) (*Manifest, error) {
	return manifest.Load(dir)
}

// ParseManifest parses the Chibiten TOML subset from src with relative paths
// anchored at baseDir.
func ParseManifest(src, baseDir string) (*Manifest, error) {
	return manifest.Parse(src, baseDir)
}
