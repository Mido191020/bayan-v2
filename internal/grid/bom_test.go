package grid_test

import (
	"testing"
	"unique"

	"github.com/Mido191020/bayan-v2/internal/grid"
)

// Regression for r0178: leading U+FEFF BOM is preserved in row prefix while
// leading combining marks and ZWJ remain dropped at column 0.
func TestLeadingBOMPreservedMarksDropped(t *testing.T) {
	g := grid.New(16, 2)
	st := unique.Make(grid.Style{})
	lk := unique.Make(grid.Hyperlink{})
	g.PutRune('\uFEFF', 0, st, lk)
	g.PutRune('a', 1, st, lk)
	g.PutRune('b', 1, st, lk)
	if got := string(g.RowRunes(0, nil)); got != "\uFEFFab" {
		t.Errorf("leading BOM dropped: got %q, want %q", got, "\uFEFFab")
	}

	g2 := grid.New(16, 2)
	g2.PutRune('\u064E', 0, st, lk) // Fatha at col 0 must stay dropped
	g2.PutRune('\u200D', 0, st, lk) // ZWJ at col 0 must stay dropped
	g2.PutRune('a', 1, st, lk)
	if got := string(g2.RowRunes(0, nil)); got != "a" {
		t.Errorf("leading combining mark/ZWJ leaked: got %q, want %q", got, "a")
	}
}
