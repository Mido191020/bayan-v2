package bidi

import (
	"strings"
	"testing"
	"time"
)

func TestBidiTrailingNSMLinear(t *testing.T) {
	var budget IsolateBudget
	var scr Scratch
	measure := func(n int) time.Duration {
		in := []rune(strings.Repeat("\u0300", n))
		start := time.Now()
		vis, _ := budget.Reorder(in, DirRTL, &scr)
		elapsed := time.Since(start)
		if len(vis) != n {
			t.Fatalf("n=%d: len(vis)=%d, want %d", n, len(vis), n)
		}
		return elapsed
	}
	t10k := measure(10000)
	t40k := measure(40000)
	// Quadratic takes ~16x for 4x input; linear takes ~4x.
	if t10k > 0 && t40k > 8*t10k {
		t.Fatalf("non-linear trailing NSM scaling: 10k=%v, 40k=%v (ratio=%.1fx)", t10k, t40k, float64(t40k)/float64(t10k))
	}
}
