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

func FuzzPreIsolate(f *testing.F) {
	f.Add("hello https://example.com مرحبا")
	f.Add("C:\\dev\\bayan-v2\\main.go")
	f.Fuzz(func(t *testing.T, s string) {
		_ = PreIsolate(s)
	})
}
