//go:build !race

package shaper

import "testing"

func TestAllocsShaper(t *testing.T) {
	var s Scratch
	in := []rune{0x0633, 0x0644, 0x0627, 0x0645}
	Shape(in, &s)
	allocs := testing.AllocsPerRun(100, func() {
		Shape(in, &s)
	})
	if allocs > 0 {
		t.Fatalf("expected 0 allocs/op, got %v", allocs)
	}
}
