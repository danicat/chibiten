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

package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunVerifyCmdUsageErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := runVerifyCmd(nil, &stdout, &stderr); code == 0 {
		t.Fatalf("expected non-zero exit when missing ROM arg")
	}
	if !strings.Contains(stderr.String(), "expected single <rom-or-cue-path>") {
		t.Fatalf("unexpected stderr: %q", stderr.String())
	}

	stderr.Reset()
	if code := runVerifyCmd([]string{"-frames", "0", "dummy.md"}, &stdout, &stderr); code == 0 {
		t.Fatalf("expected non-zero exit for -frames 0")
	}

	stderr.Reset()
	if code := runVerifyCmd([]string{"-shot", "bad", "dummy.md"}, &stdout, &stderr); code == 0 {
		t.Fatalf("expected non-zero exit for invalid -shot")
	}

	stderr.Reset()
	if code := runVerifyCmd([]string{"-input", "10:bogus", "dummy.md"}, &stdout, &stderr); code == 0 {
		t.Fatalf("expected non-zero exit for invalid -input")
	}
}
