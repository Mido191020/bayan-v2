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

func assertNoOrphanWideCells(t *testing.T, g *Grid) {
	t.Helper()
	for y := 0; y < g.Rows; y++ {
		row := g.Cells[y*g.Cols : (y+1)*g.Cols]
		for x := 0; x < g.Cols; x++ {
			if row[x].Width == 2 {
				if x+1 >= g.Cols || row[x+1].Rune != 0 || row[x+1].Width != 0 {
					t.Fatalf("row %d col %d: orphaned wide lead cell %+v (next=%+v)", y, x, row[x], func() Cell {
						if x+1 < g.Cols {
							return row[x+1]
						}
						return Cell{}
					}())
				}
			}
		}
	}
}

func TestWideCharOrphanPrevention(t *testing.T) {
	st, lk := unique.Make(Style{}), unique.Make(Hyperlink{})

	// 1. Last-column wrap: writing width-2 glyph at Cols-1 must wrap to next line.
	g := New(4, 2)
	for _, r := range []rune{'A', 'B', 'C'} {
		g.PutRune(r, 1, st, lk)
	}
	g.PutRune('界', 2, st, lk)
	assertNoOrphanWideCells(t, g)
	if g.Cells[3].Width == 2 {
		t.Fatalf("wide glyph left orphaned at last column: %+v", g.Cells[3])
	}
	if g.Cells[4].Rune != '界' || g.Cells[4].Width != 2 {
		t.Fatalf("expected wide glyph wrapped to (0,1), got %+v", g.Cells[4])
	}

	// 2. Resize shrink across a wide glyph must clear the split lead cell.
	g2 := New(4, 2)
	g2.PutRune('A', 1, st, lk)
	g2.PutRune('界', 2, st, lk) // occupies cols 1..2
	g2.Resize(2, 2)
	assertNoOrphanWideCells(t, g2)
	if g2.Cells[1].Rune != 0 || g2.Cells[1].Width != 0 {
		t.Fatalf("Resize left orphaned wide lead cell at col 1: %+v", g2.Cells[1])
	}

	// 3. EraseInLine(0) starting on wide spacer half must clear lead cell.
	g3 := New(4, 1)
	g3.PutRune('界', 2, st, lk) // cols 0..1
	g3.CursorX = 1
	g3.EraseInLine(0)
	assertNoOrphanWideCells(t, g3)
	if g3.Cells[0].Rune != 0 || g3.Cells[0].Width != 0 {
		t.Fatalf("EL(0) on spacer left orphaned wide lead cell: %+v", g3.Cells[0])
	}

	// 4. EraseInLine(1) ending on wide lead half must clear spacer cell.
	g4 := New(4, 1)
	g4.PutRune('A', 1, st, lk)
	g4.PutRune('界', 2, st, lk) // cols 1..2
	g4.CursorX = 1
	g4.EraseInLine(1)
	assertNoOrphanWideCells(t, g4)
	if g4.Cells[2].Style != (unique.Handle[Style]{}) || g4.Cells[2].Link != (unique.Handle[Hyperlink]{}) {
		t.Fatalf("EL(1) on lead left stale spacer cell: %+v", g4.Cells[2])
	}
}
