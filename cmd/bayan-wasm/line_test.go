package main

import (
	"strings"
	"testing"
	"time"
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

func TestSanitizeEscapes(t *testing.T) {
	for name, seq := range map[string]string{
		"query":     "\x1b]52;c;?\a",
		"window":    "\x1b[21t",
		"enquiry":   "\x05",
		"rawST":     "\x1b]52;c;?\x9c",
		"rawCSI":    "\x9b21t",
		"rawOSC":    "\x9d52;c;?\x9c",
		"malformed": "\x1b]52;c;?bad\a",
		"oversized": "\x1b]52;c;" + strings.Repeat("x", 2<<20) + "\a",
		"remote":    "\x1b]8;;file://attacker/share\a",
		"unc":       "\x1b]8;;file:////host/share\a",
		"space":     "\x1b]8;;https://a b\a",
		"backslash": "\x1b]8;;https://a\\b\a",
		"id":        "\x1b]8;id=a:b;https://a\a",
	} {
		t.Run(name, func(t *testing.T) {
			for _, flags := range []uint32{preserve | sanitize, passthrough | sanitize} {
				if got := renderLine(seq+"hello", 0, flags); got != "hello" {
					t.Errorf("flags %d: got %.40q", flags, got)
				}
			}
		})
	}
	for _, seq := range []string{"\x1b]52;c;?", "\x1b[21", "\x1b]52;c;?\u061cМ\a"} {
		if got := renderLine(seq, 0, preserve|sanitize); got != "" {
			t.Errorf("malformed query leaked %q", got)
		}
	}
	const valid = "\x1b]8;id=x;https://example.org\x1b\\МЛН\u061c\x1b]8;;\a"
	if got := renderLine(valid, 1, passthrough|sanitize); got != valid {
		t.Errorf("passthrough changed %q", got)
	}
	for _, link := range []string{"\x1b]8;id=x;file:///tmp/doc\a", "\x1b]8;;\x1b\\", "\x1b]8;;https://safe.org\a"} {
		if got := renderLine(link, 0, preserve|sanitize); got != link {
			t.Errorf("valid link lost %q", got)
		}
	}
	const title = "\x1b]0;М\u061c\x9c"
	if got := renderLine(title, 0, preserve|sanitize); got != title {
		t.Errorf("UTF-8 split %q", got)
	}
}

func TestRenderLineLinearSGRAndNSM(t *testing.T) {
	const safe = sanitize | preserve
	const maxElapsed = 50 * time.Millisecond

	for _, tc := range []struct {
		name  string
		in    string
		flags uint32
		want  int // -1 skips exact length check
	}{
		{"SGR40k", strings.Repeat("\x1b[m", 40000), safe, 120000},
		{"SGR31_20k", strings.Repeat("\x1b[31m", 20000), safe, 100000},
		{"NSM40k_unsanitized", strings.Repeat("\u0300", 40000), 2, 16 * len("\u0300")},
		{"NSM40k_sanitized", strings.Repeat("\u0300", 40000), 2 | sanitize, 16 * len("\u0300")},
	} {
		start := time.Now()
		got := renderLine(tc.in, 80, tc.flags)
		elapsed := time.Since(start)
		if tc.want >= 0 && len(got) != tc.want {
			t.Errorf("%s: len(got)=%d, want %d", tc.name, len(got), tc.want)
		}
		if elapsed > maxElapsed {
			t.Errorf("%s: elapsed=%v exceeds %v budget", tc.name, elapsed, maxElapsed)
		}
	}
}

func TestRenderLineInterleavedNSMCapped(t *testing.T) {
	in := strings.Repeat("\u0300\x1b[m", 40000)
	out := renderLine(in, 80, sanitize|preserve)
	if n := len([]rune(strings.ReplaceAll(out, "\x1b[m", ""))); n != 16 {
		t.Fatalf("expected 16 combining marks across interleaved SGR runs, got %d", n)
	}
}
