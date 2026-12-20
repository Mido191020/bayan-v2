//go:build !race

package bidi

import (
	"strings"
	"testing"
	"time"
)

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

	// Sample well beyond a single scheduler tick on Windows.
	const iters = 100_000
	start := time.Now()
	for i := 0; i < iters; i++ {
		ReorderLogicalToVisual(in, DirAuto, &s)
	}
	perOp := time.Since(start) / iters
	if perOp > 500*time.Nanosecond {
		t.Fatalf("ASCII BiDi latency %v > 500ns", perOp)
	}
}

func TestAllocsBidiMixedArabic(t *testing.T) {
	var s Scratch
	in := []rune("Hello مرحبا 123 (بالعالم) world")
	ReorderLogicalToVisual(in, DirAuto, &s)

	allocs := testing.AllocsPerRun(50, func() {
		ReorderLogicalToVisual(in, DirAuto, &s)
	})
	if allocs > 0 {
		t.Fatalf("expected 0 allocs/op on mixed Arabic/LTR BiDi, got %v", allocs)
	}
}

func TestLatencyBidiTrailingNSM(t *testing.T) {
	in := []rune(strings.Repeat("\u0300", 40000))
	var budget IsolateBudget
	var scr Scratch
	start := time.Now()
	vis, _ := budget.Reorder(in, DirRTL, &scr)
	elapsed := time.Since(start)
	if len(vis) != len(in) {
		t.Fatalf("len(vis)=%d, want %d", len(vis), len(in))
	}
	if elapsed > 50*time.Millisecond {
		t.Fatalf("Reorder(40k trailing NSM) elapsed=%v, want <= 50ms", elapsed)
	}
}
