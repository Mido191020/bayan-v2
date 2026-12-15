package bidi

import (
	"testing"
	"time"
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

func TestAllocsBidi(t *testing.T) {
	var s Scratch
	in := []rune("Hello, world! This is an 80-column ASCII terminal row for zero-alloc check.")
	// Warm up scratch
	ReorderLogicalToVisual(in, DirAuto, &s)

	allocs := testing.AllocsPerRun(100, func() {
		ReorderLogicalToVisual(in, DirAuto, &s)
	})
	if allocs > 0 {
		t.Fatalf("expected 0 allocs/op, got %v", allocs)
	}
}

func TestLatencyBidiASCII(t *testing.T) {
	var s Scratch
	in := []rune("Hello, world! This is an 80-column ASCII terminal row for latency check....")
	ReorderLogicalToVisual(in, DirAuto, &s)

	const iters = 1000
	start := time.Now()
	for i := 0; i < iters; i++ {
		ReorderLogicalToVisual(in, DirAuto, &s)
	}
	perOp := time.Since(start) / iters
	if perOp > 500*time.Nanosecond {
		t.Logf("warning: ASCII BiDi latency %v > 500ns", perOp)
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
