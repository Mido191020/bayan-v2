package grid

import (
	"testing"
	"unique"
	"unsafe"
)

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
