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

//go:build !chibiten_md && !chibiten_z80

package mdtest

import (
	"bufio"
	"strings"
	"testing"
)

func TestReadRSPLoop(t *testing.T) {
	t.Run("ValidPackets", func(t *testing.T) {
		stream := "+" + rspPacket("OK") + "+" + rspPacket("S05")
		out := make(chan rspResult, 4)
		readRSPLoop(bufio.NewReader(strings.NewReader(stream)), out)
		r1 := <-out
		if r1.err != nil || r1.s != "OK" {
			t.Fatalf("pkt 1: got (%q, %v), want (\"OK\", nil)", r1.s, r1.err)
		}
		r2 := <-out
		if r2.err != nil || r2.s != "S05" {
			t.Fatalf("pkt 2: got (%q, %v), want (\"S05\", nil)", r2.s, r2.err)
		}
	})

	t.Run("ChecksumMismatch", func(t *testing.T) {
		out := make(chan rspResult, 2)
		readRSPLoop(bufio.NewReader(strings.NewReader("$OK#00")), out)
		r := <-out
		if r.err == nil {
			t.Fatalf("expected checksum mismatch error, got payload %q", r.s)
		}
	})

	t.Run("TruncatedChecksum", func(t *testing.T) {
		out := make(chan rspResult, 2)
		readRSPLoop(bufio.NewReader(strings.NewReader("$OK#9")), out)
		r := <-out
		if r.err == nil {
			t.Fatalf("expected EOF error on truncated checksum, got payload %q", r.s)
		}
	})
}
