package bidi

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Mido191020/bayan-v2/internal/ucd"
)

func TestSWARASCII(t *testing.T) {
	if !IsASCIIBytes([]byte("hello world 1234567890!")) {
		t.Fatal("expected ASCII true")
	}
	if IsASCIIBytes([]byte("hello \xD8\xA7")) {
		t.Fatal("expected non-ASCII false")
	}
}

func TestBidiBasicAndMirroring(t *testing.T) {
	var s Scratch
	// Arabic + parens: logical "سلام (1)" -> RTL base level 1
	in := []rune{0x0633, 0x0644, 0x0627, 0x0645, ' ', '(', '1', ')'}
	vis, lvl := ReorderLogicalToVisual(in, DirAuto, &s)
	if lvl != 1 {
		t.Fatalf("expected RTL base level 1, got %d", lvl)
	}
	if len(vis) != len(in) {
		t.Fatalf("length mismatch: %d vs %d", len(vis), len(in))
	}
	// U+FD3E / U+FD3F must NOT be mirrored (B5)
	ornate := []rune{0x0633, 0xFD3E, 0x0645, 0xFD3F}
	visOrnate, _ := ReorderLogicalToVisual(ornate, DirRTL, &s)
	foundOpen, foundClose := false, false
	for _, r := range visOrnate {
		if r == 0xFD3E {
			foundOpen = true
		}
		if r == 0xFD3F {
			foundClose = true
		}
	}
	if !foundOpen || !foundClose {
		t.Fatal("U+FD3E/U+FD3F must not be mirrored")
	}
}

func FuzzBidi(f *testing.F) {
	f.Add("hello world")
	f.Add("\u0633\u0644\u0627\u0645")
	f.Add("abc \u0645\u0631\u062d\u0628\u0627 123")
	var s Scratch
	f.Fuzz(func(t *testing.T, str string) {
		r := []rune(str)
		vis, _ := ReorderLogicalToVisual(r, DirAuto, &s)
		if len(vis) != len(r) {
			t.Fatalf("length mismatch: %d != %d", len(vis), len(r))
		}
	})
}

func BenchmarkEuropeanTerminators(b *testing.B) {
	for _, suffix := range []string{"", "1"} {
		for n := 1024; n <= 8192; n *= 2 {
			input := []rune("א" + strings.Repeat("$", n) + suffix)
			b.Run(fmt.Sprintf("digit=%t/n=%d", suffix != "", n), func(b *testing.B) {
				var s Scratch
				for b.Loop() {
					ReorderLogicalToVisual(input, DirAuto, &s)
				}
			})
		}
	}
}

func TestIsolateLimit(t *testing.T) {
	for _, open := range []string{"\u2066", "\u2067", "\u2068"} {
		for _, tc := range []struct {
			pairs int
			want  uint8
		}{{32, 0}, {40, 1}} {
			input := []rune(strings.Repeat(open+"א\u2069", tc.pairs))
			var scratch Scratch
			vis, base := ReorderLogicalToVisual(input, DirAuto, &scratch)
			if base != tc.want {
				t.Errorf("%q x%d: paragraph direction %d, want %d", open, tc.pairs, base, tc.want)
			}
			if len(input) != len(vis) {
				t.Fatalf("lost source positions: %d != %d", len(vis), len(input))
			}
			for i, pos := range scratch.VisualOrder() {
				if input[pos] != vis[i] {
					t.Fatal("incorrect source index")
				}
			}
		}
	}
}

func TestNestedIsolateLimit(t *testing.T) {
	var input []ucd.BidiClass
	for range 40 {
		input = append(input, ucd.BidiLRI)
	}
	input = append(input, ucd.BidiL)
	for range 40 {
		input = append(input, ucd.BidiPDI, ucd.BidiL)
	}
	levels, _, _ := ReorderClasses(input, DirLTR, nil)
	// Each LRI advances two levels. The first eight PDI close ignored openers.
	for i := 0; i <= 40; i++ {
		if want := 2 * min(32, 40-i); int(levels[40+2*i]) != want {
			t.Fatalf("after %d closers, level=%d want %d", i, levels[40+2*i], want)
		}
	}
}

func BenchmarkASCII80(b *testing.B) {
	in := []rune(strings.Repeat("0123456789", 8))
	var s Scratch
	ReorderLogicalToVisual(in, DirAuto, &s)
	b.ReportAllocs()
	for b.Loop() {
		ReorderLogicalToVisual(in, DirAuto, &s)
	}
}
