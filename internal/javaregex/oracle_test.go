// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package javaregex

import (
	"encoding/json"
	"os"
	"testing"
)

type oracle struct {
	Inputs   []string `json:"inputs"`
	Patterns []struct {
		Pattern string `json:"pattern"`
		OK      bool   `json:"ok"`
		Matches string `json:"matches"`
		Find    string `json:"find"`
		Error   string `json:"error"`
	} `json:"patterns"`
}

// unsupported lists Java features that are deliberately rejected (they need large Unicode tables: character names and
// grapheme cluster break properties). Patterns using them fail to compile instead of behaving differently.
var unsupported = map[string]bool{`\N{LATIN SMALL LETTER A}`: true, `\X`: true}

// TestJavaOracle compares compilation and matching with results recorded from java.util.regex.
func TestJavaOracle(t *testing.T) {
	raw, err := os.ReadFile("testdata/java-oracle.json")
	if err != nil {
		t.Fatal(err)
	}
	var o oracle
	if err := json.Unmarshal(raw, &o); err != nil {
		t.Fatal(err)
	}
	for _, p := range o.Patterns {
		re, err := Compile(p.Pattern, 0)
		if unsupported[p.Pattern] {
			if err == nil || !p.OK {
				t.Errorf("%q: expected to be rejected as unsupported", p.Pattern)
			}
			continue
		}
		if (err == nil) != p.OK {
			t.Errorf("%q: compile ok=%v, Java ok=%v (go err: %v, java err: %q)", p.Pattern, err == nil, p.OK, err, p.Error)
			continue
		}
		if err != nil {
			if err.Error() != p.Error {
				t.Logf("%q: message differs\n go:   %q\n java: %q", p.Pattern, err.Error(), p.Error)
			}
			continue
		}
		for i, in := range o.Inputs {
			if got := re.Matches(in); got != (p.Matches[i] == '1') {
				t.Errorf("%q matches %q: go=%v java=%v", p.Pattern, in, got, !got)
			}
			if got := re.Find(in); got != (p.Find[i] == '1') {
				t.Errorf("%q find %q: go=%v java=%v", p.Pattern, in, got, !got)
			}
		}
	}
}
