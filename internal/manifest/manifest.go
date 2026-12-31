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

// Package manifest parses Chibiten's optional chibiten.toml project manifest
// for both console builds (internal/compiler) and desktop/WASM parity (segacd).
package manifest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// FileName is the optional project manifest filename recognized by
// chibiten build, chibiten run, and desktop/WASM segacd.Run.
const FileName = "chibiten.toml"

// Normalized Sega CD mode, Word RAM, and layout values.
const (
	SegaCDModeSingle  = "single-cpu"
	SegaCDModeDualCPU = "dual-cpu"

	SegaCDWordRAM1M = "1m"
	SegaCDWordRAM2M = "2m"

	SegaCDLayout2M   = "2m"
	SegaCDLayoutWRAM = "wram"

	S32XModeSingleCPU = "single-cpu"
	S32XModeMultiCPU  = "multi-cpu"
)

// Manifest represents optional project-level defaults loaded from chibiten.toml.
// CLI flags always take precedence over values from chibiten.toml.
type Manifest struct {
	Dir    string // Directory containing chibiten.toml
	Title  string
	Target string
	Region string
	SegaCD SegaCDManifest
	S32X   S32XManifest
}

// S32XManifest holds Sega 32X and 32X CD settings from [s32x] in chibiten.toml.
type S32XManifest struct {
	Mode          string // "" / "single-cpu" or "multi-cpu"
	MainPackage   string // Main-68K Go package (e.g. "./main68k")
	MasterPackage string // Master SH-2 Go package (e.g. "./master")
	SlavePackage  string // Slave SH-2 Go package (e.g. "./slave")
	SubPackage    string // Optional Sub-68K Go package for -target 32xcd (e.g. "./sub68k")
}

// NormalizeS32XMode normalizes and validates a Sega 32X execution mode.
func NormalizeS32XMode(mode string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "single", S32XModeSingleCPU:
		return S32XModeSingleCPU, nil
	case "multi", S32XModeMultiCPU:
		return S32XModeMultiCPU, nil
	default:
		return "", fmt.Errorf("compiler: unsupported 32X mode %q (want %q or %q)", mode, S32XModeSingleCPU, S32XModeMultiCPU)
	}
}

// SegaCDManifest holds Sega CD-specific settings from [segacd] in chibiten.toml.
type SegaCDManifest struct {
	Mode          string   // "" / "single-cpu" (default) or "dual-cpu"
	WordRAM       string   // Dual-CPU Word RAM mode: "1m" (default) or "2m"
	Layout        string   // Single-CPU Main layout: "wram" or "2m"
	MainPackage   string   // Dual-CPU Main-68K Go package (e.g. "./view")
	SubPackage    string   // Sub-68K Go package ("./sim" in dual-cpu, or optional custom SP)
	DataDir       string   // ISO-9660 root data directory
	AudioTracks   []string // Optional Red Book CD-DA audio track paths
	SubRaw        bool     // Bare-metal $006000 takeover when true
	BIOS          string   // Optional path to 128 KB Sega CD BIOS
	SecurityBlock string   // Optional path to raw <= 0x600-byte security block
}

// NormalizeSegaCDMode normalizes and validates a Sega CD architecture mode.
func NormalizeSegaCDMode(mode string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", "single", SegaCDModeSingle:
		return SegaCDModeSingle, nil
	case "dual", SegaCDModeDualCPU:
		return SegaCDModeDualCPU, nil
	default:
		return "", fmt.Errorf("compiler: unsupported Sega CD mode %q (want %q or %q)", mode, SegaCDModeSingle, SegaCDModeDualCPU)
	}
}

// NormalizeSegaCDWordRAM normalizes and validates a Dual-CPU Sega CD Word RAM mode.
func NormalizeSegaCDWordRAM(wordRAM string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(wordRAM)) {
	case "", SegaCDWordRAM1M, "1m/1m":
		return SegaCDWordRAM1M, nil
	case SegaCDWordRAM2M:
		return SegaCDWordRAM2M, nil
	default:
		return "", fmt.Errorf("compiler: unsupported Sega CD word_ram %q (want %q or %q)", wordRAM, SegaCDWordRAM1M, SegaCDWordRAM2M)
	}
}

// NormalizeSegaCDLayout normalizes and validates a Sega CD Main-CPU layout mode.
func NormalizeSegaCDLayout(layout string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(layout)) {
	case "", SegaCDLayout2M:
		return SegaCDLayout2M, nil
	case SegaCDLayoutWRAM, "1m", "1m/1m":
		return SegaCDLayoutWRAM, nil
	default:
		return "", fmt.Errorf("compiler: unsupported Sega CD layout %q (want %q or %q)", layout, SegaCDLayout2M, SegaCDLayoutWRAM)
	}
}

// Load loads chibiten.toml from dir if present. If the file does not exist,
// Load returns (nil, nil). Malformed TOML fails fast with a line-numbered error.
func Load(dir string) (*Manifest, error) {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	p := filepath.Join(dir, FileName)
	data, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("compiler: read %s: %w", p, err)
	}
	m, err := Parse(string(data), dir)
	if err != nil {
		return nil, fmt.Errorf("compiler: %s: %w", p, err)
	}
	return m, nil
}

// LoadFS loads a chibiten.toml manifest from an fs.FS (such as embed.FS on
// desktop or WebAssembly). Relative paths are anchored using slash-separated
// fs.FS paths relative to path.Dir(name).
func LoadFS(fsys fs.FS, name string) (*Manifest, error) {
	if fsys == nil {
		return nil, errors.New("manifest: fs.FS must not be nil")
	}
	if strings.TrimSpace(name) == "" {
		name = FileName
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("manifest: read %s: %w", name, err)
	}
	baseDir := path.Dir(name)
	m, err := parseWithJoin(string(data), baseDir, resolveFSPath)
	if err != nil {
		return nil, fmt.Errorf("manifest: %s: %w", name, err)
	}
	return m, nil
}

// Parse parses the Chibiten TOML subset from src with relative paths anchored at baseDir.
func Parse(src, baseDir string) (*Manifest, error) {
	return parseWithJoin(src, baseDir, resolveOSPath)
}

func parseWithJoin(src, baseDir string, joinFn func(baseDir, p string) string) (*Manifest, error) {
	m := &Manifest{Dir: baseDir}
	lines := strings.Split(src, "\n")
	section := ""

	for i := 0; i < len(lines); i++ {
		lineNo := i + 1
		line := stripTOMLComment(lines[i])
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if !strings.HasSuffix(line, "]") {
				return nil, fmt.Errorf("line %d: unterminated section header %q", lineNo, line)
			}
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			switch section {
			case "", "project", "segacd", "cd", "s32x", "32x":
			default:
				return nil, fmt.Errorf("line %d: unknown section [%s]", lineNo, section)
			}
			continue
		}

		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			return nil, fmt.Errorf("line %d: expected key = value, got %q", lineNo, line)
		}
		key := strings.ToLower(strings.TrimSpace(line[:eq]))
		rawVal := strings.TrimSpace(line[eq+1:])

		if strings.HasPrefix(rawVal, "[") && !hasClosingBracket(rawVal) {
			var b strings.Builder
			b.WriteString(rawVal)
			for i+1 < len(lines) {
				i++
				next := strings.TrimSpace(stripTOMLComment(lines[i]))
				if next == "" {
					continue
				}
				b.WriteByte(' ')
				b.WriteString(next)
				if hasClosingBracket(next) {
					break
				}
			}
			rawVal = b.String()
		}

		if err := applyManifestKV(m, section, key, rawVal, lineNo, joinFn); err != nil {
			return nil, err
		}
	}

	if m.SegaCD.Mode != "" {
		norm, err := NormalizeSegaCDMode(m.SegaCD.Mode)
		if err != nil {
			return nil, err
		}
		m.SegaCD.Mode = norm
	}
	if m.SegaCD.WordRAM != "" {
		norm, err := NormalizeSegaCDWordRAM(m.SegaCD.WordRAM)
		if err != nil {
			return nil, err
		}
		m.SegaCD.WordRAM = norm
	}
	if m.SegaCD.Layout != "" {
		norm, err := NormalizeSegaCDLayout(m.SegaCD.Layout)
		if err != nil {
			return nil, err
		}
		m.SegaCD.Layout = norm
	}
	if m.S32X.Mode != "" {
		norm, err := NormalizeS32XMode(m.S32X.Mode)
		if err != nil {
			return nil, err
		}
		m.S32X.Mode = norm
	}
	return m, nil
}

func applyManifestKV(m *Manifest, section, key, rawVal string, lineNo int, joinFn func(baseDir, p string) string) error {
	isSegaCD := section == "segacd" || section == "cd"
	isS32X := section == "s32x" || section == "32x"
	switch {
	case !isSegaCD && !isS32X && key == "title":
		s, err := parseTOMLString(rawVal, lineNo)
		if err != nil {
			return err
		}
		m.Title = s
	case !isSegaCD && !isS32X && key == "target":
		s, err := parseTOMLString(rawVal, lineNo)
		if err != nil {
			return err
		}
		m.Target = s
	case !isSegaCD && !isS32X && key == "region":
		s, err := parseTOMLString(rawVal, lineNo)
		if err != nil {
			return err
		}
		m.Region = s
	case isS32X && key == "mode":
		s, err := parseTOMLString(rawVal, lineNo)
		if err != nil {
			return err
		}
		m.S32X.Mode = s
	case isS32X && key == "main_package":
		s, err := parseTOMLString(rawVal, lineNo)
		if err != nil {
			return err
		}
		m.S32X.MainPackage = s
	case isS32X && key == "master_package":
		s, err := parseTOMLString(rawVal, lineNo)
		if err != nil {
			return err
		}
		m.S32X.MasterPackage = s
	case isS32X && key == "slave_package":
		s, err := parseTOMLString(rawVal, lineNo)
		if err != nil {
			return err
		}
		m.S32X.SlavePackage = s
	case isS32X && key == "sub_package":
		s, err := parseTOMLString(rawVal, lineNo)
		if err != nil {
			return err
		}
		m.S32X.SubPackage = s
	case isSegaCD && key == "mode":
		s, err := parseTOMLString(rawVal, lineNo)
		if err != nil {
			return err
		}
		m.SegaCD.Mode = s
	case isSegaCD && key == "word_ram":
		s, err := parseTOMLString(rawVal, lineNo)
		if err != nil {
			return err
		}
		m.SegaCD.WordRAM = s
	case isSegaCD && key == "layout":
		s, err := parseTOMLString(rawVal, lineNo)
		if err != nil {
			return err
		}
		m.SegaCD.Layout = s
	case isSegaCD && key == "main_package":
		s, err := parseTOMLString(rawVal, lineNo)
		if err != nil {
			return err
		}
		m.SegaCD.MainPackage = s
	case isSegaCD && key == "data_dir":
		s, err := parseTOMLString(rawVal, lineNo)
		if err != nil {
			return err
		}
		m.SegaCD.DataDir = joinFn(m.Dir, s)
	case isSegaCD && key == "audio_tracks":
		arr, err := parseTOMLStringArray(rawVal, lineNo)
		if err != nil {
			return err
		}
		out := make([]string, len(arr))
		for i, p := range arr {
			out[i] = joinFn(m.Dir, p)
		}
		m.SegaCD.AudioTracks = out
	case isSegaCD && key == "sub_package":
		s, err := parseTOMLString(rawVal, lineNo)
		if err != nil {
			return err
		}
		m.SegaCD.SubPackage = s
	case isSegaCD && key == "sub_raw":
		b, err := parseTOMLBool(rawVal, lineNo)
		if err != nil {
			return err
		}
		m.SegaCD.SubRaw = b
	case isSegaCD && key == "bios":
		s, err := parseTOMLString(rawVal, lineNo)
		if err != nil {
			return err
		}
		if strings.EqualFold(s, "universal") {
			m.SegaCD.BIOS = s
		} else {
			m.SegaCD.BIOS = joinFn(m.Dir, s)
		}
	case isSegaCD && key == "security_block":
		s, err := parseTOMLString(rawVal, lineNo)
		if err != nil {
			return err
		}
		m.SegaCD.SecurityBlock = joinFn(m.Dir, s)
	default:
		return fmt.Errorf("line %d: unknown key %q in section [%s]", lineNo, key, section)
	}
	return nil
}

func resolveOSPath(baseDir, p string) string {
	if p == "" || filepath.IsAbs(p) || baseDir == "" || baseDir == "." {
		return p
	}
	return filepath.Join(baseDir, p)
}

func resolveFSPath(baseDir, p string) string {
	if strings.TrimSpace(p) == "" {
		return ""
	}
	clean := path.Clean(strings.ReplaceAll(p, "\\", "/"))
	if clean == "" || strings.HasPrefix(clean, "/") || baseDir == "" || baseDir == "." {
		return strings.TrimPrefix(clean, "/")
	}
	return path.Clean(path.Join(baseDir, clean))
}

func stripTOMLComment(line string) string {
	inQuotes := false
	escaped := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' && inQuotes {
			escaped = true
			continue
		}
		if c == '"' {
			inQuotes = !inQuotes
			continue
		}
		if c == '#' && !inQuotes {
			return line[:i]
		}
	}
	return line
}

func hasClosingBracket(s string) bool {
	inQuotes := false
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' && inQuotes {
			escaped = true
			continue
		}
		if c == '"' {
			inQuotes = !inQuotes
			continue
		}
		if c == ']' && !inQuotes {
			return true
		}
	}
	return false
}

func parseTOMLString(raw string, lineNo int) (string, error) {
	if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return "", fmt.Errorf("line %d: expected quoted string, got %q", lineNo, raw)
	}
	s, err := strconv.Unquote(raw)
	if err != nil {
		return "", fmt.Errorf("line %d: invalid string %q: %w", lineNo, raw, err)
	}
	return s, nil
}

func parseTOMLBool(raw string, lineNo int) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("line %d: expected boolean true/false, got %q", lineNo, raw)
	}
}

func parseTOMLStringArray(raw string, lineNo int) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) < 2 || raw[0] != '[' || raw[len(raw)-1] != ']' {
		return nil, fmt.Errorf("line %d: expected string array [...], got %q", lineNo, raw)
	}
	inner := strings.TrimSpace(raw[1 : len(raw)-1])
	if inner == "" {
		return nil, nil
	}
	var out []string
	var cur strings.Builder
	inQuotes := false
	escaped := false
	for i := 0; i < len(inner); i++ {
		c := inner[i]
		if escaped {
			cur.WriteByte(c)
			escaped = false
			continue
		}
		if c == '\\' && inQuotes {
			cur.WriteByte(c)
			escaped = true
			continue
		}
		if c == '"' {
			inQuotes = !inQuotes
			cur.WriteByte(c)
			continue
		}
		if c == ',' && !inQuotes {
			tok := strings.TrimSpace(cur.String())
			if tok == "" {
				return nil, fmt.Errorf("line %d: empty element in array", lineNo)
			}
			s, err := parseTOMLString(tok, lineNo)
			if err != nil {
				return nil, err
			}
			out = append(out, s)
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	if inQuotes {
		return nil, fmt.Errorf("line %d: unterminated string in array", lineNo)
	}
	if tok := strings.TrimSpace(cur.String()); tok != "" {
		s, err := parseTOMLString(tok, lineNo)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}
