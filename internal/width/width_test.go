package width

import "testing"

func TestBoxDrawingWidthAlwaysOne(t *testing.T) {
	for r := rune(0x2500); r <= 0x257F; r++ {
		if w := RuneWidth(r); w != 1 {
			t.Fatalf("RuneWidth(%U) = %d, want 1", r, w)
		}
	}
	if w := RuneWidth(0xFDFD); w != 1 {
		t.Fatalf("RuneWidth(U+FDFD) = %d, want 1", w)
	}
}

func TestAllocsWidth(t *testing.T) {
	allocs := testing.AllocsPerRun(100, func() {
		_ = RuneWidth('a')
		_ = RuneWidth(0x0627)
		_ = RuneWidth(0x2500)
		_ = StringWidth("Hello \u0633\u0644\u0627\u0645")
	})
	if allocs > 0 {
		t.Fatalf("expected 0 allocs/op, got %v", allocs)
	}
}
