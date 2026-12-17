package grid

import (
	"slices"
	"testing"
	"unique"
	"unsafe"
)

func TestLeadingBidiControls(t *testing.T) {
	g := New(4, 1)
	st, lk := unique.Make(Style{}), unique.Make(Hyperlink{})
	for _, r := range "\u200f\u2067" {
		g.PutRune(r, 0, st, lk)
	}
	g.PutRune('ع', 1, st, lk)
	row, cols := g.RowRunesWithColumns(0, nil, []int{})
	if string(row) != "\u200f\u2067ع" || !slices.Equal(cols, []int{0, 0, 0}) || g.CursorX != 1 {
		t.Fatalf("row %q, columns %v, cursor %d", string(row), cols, g.CursorX)
	}
	g.EraseInLine(2)
	if got := g.RowRunes(0, nil); len(got) != 0 {
		t.Fatalf("stale prefix %q", string(got))
	}
}

func TestCellSize(t *testing.T) {
	if sz := unsafe.Sizeof(Cell{}); sz > 24 {
		t.Fatalf("expected Cell size <= 24, got %d", sz)
	}
}

func TestPendingWrapAndAltScreen(t *testing.T) {
	g := New(4, 2)
	st := unique.Make(Style{})
	lk := unique.Make(Hyperlink{})
	for _, r := range []rune{'A', 'B', 'C', 'D'} {
		g.PutRune(r, 1, st, lk)
	}
	if !g.PendingWrap {
		t.Fatal("expected PendingWrap=true at right margin")
	}
	g.PutRune('E', 1, st, lk)
	if g.CursorY != 1 || g.CursorX != 1 {
		t.Fatalf("expected cursor (1,1) after wrap, got (%d,%d)", g.CursorX, g.CursorY)
	}

	g.EnterAltScreen()
	if !g.AltActive {
		t.Fatal("expected AltActive=true")
	}
	g.ExitAltScreen()
	if g.AltActive {
		t.Fatal("expected AltActive=false")
	}
}

func TestMarkLifecycle(t *testing.T) {
	g := New(3, 2)
	st, lk := unique.Make(Style{}), unique.Make(Hyperlink{})
	g.PutRune('ب', 1, st, lk)
	g.PutRune('\u064e', 0, st, lk)
	check := func(y int, want string) {
		t.Helper()
		if got := string(g.RowRunes(y, nil)); got != want {
			t.Fatalf("row %d got %q want %q", y, got, want)
		}
	}
	g.InsertLines(1)
	check(0, "")
	check(1, "بَ")
	g.ScrollUp(1)
	check(0, "بَ")
	g.EnterAltScreen()
	g.PutRune('A', 1, st, lk)
	g.PutRune('\u0301', 0, st, lk)
	g.Resize(2, 3)
	check(0, "A\u0301")
	g.ExitAltScreen()
	check(0, "بَ")
	check(2, "")
	g.EraseInDisplay(2)
	g.CursorX = 1
	g.PutRune('B', 1, st, lk)
	check(0, " B")
}
