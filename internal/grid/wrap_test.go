package grid

import (
	"testing"
	"unique"
)

func TestWrapBoundariesAfterEdit(t *testing.T) {
	for _, edit := range []string{"insert", "scroll", "erase"} {
		t.Run(edit, func(t *testing.T) {
			g := New(2, 5)
			write := func(n int) {
				for range n {
					g.PutRune('x', 1, unique.Make(Style{}), unique.Make(Hyperlink{}))
				}
			}
			write(10)
			if g.ParagraphStart(4) != 0 {
				t.Fatal("expected one wrapped paragraph")
			}
			g.CarriageReturn()
			g.CursorY = 1
			switch edit {
			case "insert":
				g.InsertLines(1)
			case "scroll":
				g.TopMargin = 1
				g.ScrollUp(1)
			case "erase":
				g.CursorX = 1
				g.ClearDirty()
				g.EraseInLine(0)
				if g.ParagraphStart(1) != 0 || !g.IsDirty(2) {
					t.Fatal("tail erase should detach the next row and retain current direction")
				}
				for y := 2; y < 5; y++ {
					if g.ParagraphStart(y) != y {
						t.Errorf("row %d still attached", y)
					}
				}
				return
			}
			write(3)
			if got := g.ParagraphStart(2); got != 1 {
				t.Fatalf("fresh wrap starts at %d, want 1", got)
			}
			for y := 3; y < 5; y++ {
				if got := g.ParagraphStart(y); got != y {
					t.Errorf("row %d reattached to %d", y, got)
				}
			}
		})
	}
}
