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

package manifest

import "testing"

func TestParseS32XAnd32XCDManifest(t *testing.T) {
	const src = `
title = "HYPER 32X CD"
target = "32xcd"
region = "us"

[segacd]
data_dir = "discdata"
sub_package = "./sub68k"
word_ram = "1m"

[s32x]
mode = "multi-cpu"
main_package = "./main68k"
master_package = "./master"
slave_package = "./slave"
`
	m, err := Parse(src, "/work/game")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if m.Title != "HYPER 32X CD" || m.Target != "32xcd" || m.Region != "us" {
		t.Fatalf("unexpected top-level fields: %+v", m)
	}
	if m.SegaCD.SubPackage != "./sub68k" || m.SegaCD.WordRAM != SegaCDWordRAM1M {
		t.Fatalf("unexpected [segacd] fields: %+v", m.SegaCD)
	}
	if m.S32X.Mode != S32XModeMultiCPU ||
		m.S32X.MainPackage != "./main68k" ||
		m.S32X.MasterPackage != "./master" ||
		m.S32X.SlavePackage != "./slave" {
		t.Fatalf("unexpected [s32x] fields: %+v", m.S32X)
	}
}

func TestParseS32XInvalidMode(t *testing.T) {
	const src = `
[s32x]
mode = "quad-turbo"
`
	if _, err := Parse(src, "."); err == nil {
		t.Fatal("expected error for unsupported [s32x].mode")
	}
}

func TestParseS32XRejectsDuplicateSubPackage(t *testing.T) {
	const src = `
[s32x]
sub_package = "./sub68k"
`
	if _, err := Parse(src, "."); err == nil {
		t.Fatal("expected error for duplicate [s32x].sub_package key (use [segacd].sub_package)")
	}
}
