package main

import (
	"strings"
	"testing"
)

func TestRenderLineControls(t *testing.T) {
	const safe = sanitize | preserve
	for _, tc := range []struct {
		in, want    string
		cols, flags uint32
	}{
		{"a\x1b]52;c;?\ab\x1b]52;;?\x1b\\c", "abc", 0, safe},
		{"a\x1b[21tb\x1b[021;1tc", "abc", 0, safe},
		{"\x1b[31mx\x1b[0m", "\x1b[31mx\x1b[0m", 0, safe},
		{"\x1b[21t", "\x1b[21t", 0, preserve},
		{"a\x1b7b\x1b8c", "abc", 0, 0},
		{"a\x1b7b\x1b8c", "a\x1b7b\x1b8", 2, preserve},
		{"a\tb", "a   ", 4, safe},
		{"界\tb", "界      b", 9, a11y},
		{"ab\t", "ab", 2, 0},
	} {
		if got := renderLine(tc.in, tc.cols, tc.flags); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestIsolatesAcrossRuns(t *testing.T) {
	for _, sep := range []string{"|", "\x1b[0m"} {
		in := strings.Repeat("\u2066א A\u2069"+sep, 40)
		want := strings.Repeat("א A"+sep, 32) + strings.Repeat("A א"+sep, 8)
		if got := renderLine(in, 0, preserve|barriers); got != want {
			t.Errorf("separator %q: got %q, want %q", sep, got, want)
		}
	}
}
