package isolate

import (
	"strings"
	"testing"
)

func TestSplitBarriers(t *testing.T) {
	segs := SplitBarriers("│col1  col2|col3\tcol4│")
	if len(segs) != 9 {
		t.Fatalf("expected 9 segments, got %d: %#v", len(segs), segs)
	}
}

func TestPreIsolateTokens(t *testing.T) {
	in := `Run --flag=1 on C:\dev\bayan at 2026-12-15`
	got := PreIsolate(in)
	for _, tok := range []string{"--flag=1", `C:\dev\bayan`, "2026-12-15"} {
		want := string(LRI) + tok + string(PDI)
		if !strings.Contains(got, want) {
			t.Errorf("expected %q to contain %q", got, want)
		}
	}
}

func TestAdjacentArguments(t *testing.T) {
	const input = "رابط https://example.com --flag=1 2026-12-15 אב /tmp  --help فارسی"
	const want = "رابط \u2066https://example.com --flag=1 2026-12-15\u2069 אב \u2066/tmp\u2069  \u2066--help\u2069 فارسی"
	if got := PreIsolate(input); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func FuzzPreIsolate(f *testing.F) {
	f.Add("hello https://example.com مرحبا")
	f.Add("C:\\dev\\bayan-v2\\main.go")
	f.Fuzz(func(t *testing.T, s string) {
		_ = PreIsolate(s)
	})
}

func TestTechnicalBoundaries(t *testing.T) {
	for in, want := range map[string]string{
		"x--a / -- 2026-12-15!": "x--a / -- \u20662026-12-15\u2069!",
		"(`a b` /tmp),x":        "(\u2066`a b` /tmp\u2069),x",
		"xhttp://host; /home|":  "x\u2066http://host\u2069; \u2066/home\u2069|",
	} {
		if got := PreIsolate(in); got != want {
			t.Errorf("%q got %q want %q", in, got, want)
		}
	}
}

func TestPreIsolateLimit(t *testing.T) {
	for _, prefix := range []string{"", strings.Repeat("\u2067א\u2069", 20)} {
		in := prefix + strings.Repeat(" --flag, ", 40)
		got := PreIsolate(in)
		if n := strings.Count(got, "\u2069"); n != 32 {
			t.Errorf("got %d close marks, want 32", n)
		}
		if n := strings.Count(got, "\u2066") + strings.Count(got, "\u2067"); n != 32 {
			t.Errorf("got %d open marks, want 32", n)
		}
		if strings.ReplaceAll(got, "\u2066--flag\u2069", "--flag") != in {
			t.Fatal("token text lost")
		}
	}
}
