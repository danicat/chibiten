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

package disc

// StaticError is a zero-allocation compile-time error string compatible with Strict Hardware Go v1.
type StaticError string

// Error returns the error message.
func (e StaticError) Error() string {
	return string(e)
}

// Sentinel errors returned by portable disc operations.
const (
	ErrNotFound       StaticError = "disc: file not found"
	ErrBufferTooSmall StaticError = "disc: destination buffer too small"
	ErrNotSupported   StaticError = "disc: disc access is not supported on this target"
	ErrNotConfigured  StaticError = "disc: desktop root directory or filesystem not configured"
	ErrReadFailed     StaticError = "disc: file read failed"
	ErrArenaFull      StaticError = "disc: arena capacity exceeded"
	ErrInvalidName    StaticError = "disc: invalid ISO-9660 8.3 root filename"
	ErrStaleArenaView StaticError = "disc: arena view invalidated by Reset"
)

// IsValidISO83Name reports whether name is a valid root-only ISO-9660 8.3
// filename (1..8 base chars, optional '.' + 1..3 extension chars, optional
// ";1" version suffix, no directory separators).
func IsValidISO83Name(name string) bool {
	if len(name) > 0 && name[0] == '/' {
		name = name[1:]
	}
	n := len(name)
	if n == 0 {
		return false
	}
	end := n
	for i := 0; i < n; i++ {
		c := name[i]
		if c == '/' || c == '\\' {
			return false
		}
		if c == ';' {
			// Only the canonical ISO-9660 version suffix ";1" is valid.
			if i+2 != n || name[i+1] != '1' {
				return false
			}
			end = i
			break
		}
	}
	if end == 0 {
		return false
	}
	baseLen := 0
	extLen := 0
	inExt := false
	for i := 0; i < end; i++ {
		c := name[i]
		if c == '.' {
			if inExt || baseLen == 0 {
				return false
			}
			inExt = true
			continue
		}
		// ISO-9660 Level 1 d-characters: A-Z, 0-9, '_' (case-insensitive on input).
		isAlphaNum := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_'
		if !isAlphaNum {
			return false
		}
		if inExt {
			extLen++
			if extLen > 3 {
				return false
			}
		} else {
			baseLen++
			if baseLen > 8 {
				return false
			}
		}
	}
	if baseLen == 0 {
		return false
	}
	if inExt && extLen == 0 {
		return false
	}
	return true
}

// FileSize looks up name on the active disc/filesystem and returns its byte size and true if found.
func FileSize(name string) (uint32, bool) {
	return platformFileSize(name)
}

// ReadFile reads the entire contents of name into dst and returns the number of bytes read.
// Returns ErrBufferTooSmall if len(dst) is smaller than the file size, ErrNotFound if missing,
// or ErrNotSupported on targets without a disc drive.
func ReadFile(name string, dst []byte) (int, error) {
	return platformReadFile(name, dst)
}
