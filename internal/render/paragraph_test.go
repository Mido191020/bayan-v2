package render

import (
	"strings"
	"testing"
	"unique"

	"github.com/Mido191020/bayan-v2/internal/grid"
)

func TestWrappedParagraphLimit(t *testing.T) {
	g := grid.New(4, 151)
	st, lk := unique.Make(grid.Style{}), unique.Make(grid.Hyperlink{})
	write := func(s string) {
		for _, ch := range s {
			g.PutRune(ch, 1, st, lk)
		}
	}
	write("abcd" + strings.Repeat("אב A", 119))
	r := new(Renderer)
	check := func(rows int, want string) {
		t.Helper()
		lines := strings.Split(string(r.RenderGrid(g, nil)), "\n")
		for _, y := range []int{1, rows - 1} {
			if lines[y] != want {
				t.Fatalf("rows %d line %d got %q want %q", rows, y, lines[y], want)
			}
		}
		if out := string(r.RenderANSI(g, nil)); strings.Count(out, want) != rows-1 {
			t.Fatalf("rows %d expected %d ANSI rows with %q, got %d", rows, rows-1, want, strings.Count(out, want))
		}
	}
	check(120, "בא A")
	write("אב A")
	check(121, "A בא")
	write(strings.Repeat("אב A", 29))
	for y := range 150 {
		g.MarkDirty(y)
	}
	check(150, "A בא")
	g.CarriageReturn()
	g.NewLine()
	write("אב A")
	if got := string(r.RenderANSI(g, nil)); !strings.Contains(got, "A בא") {
		t.Fatalf("hard line %q", got)
	}
}

func TestWrappedParagraphRedraw(t *testing.T) {
	g := grid.New(4, 3)
	st, lk := unique.Make(grid.Style{}), unique.Make(grid.Hyperlink{})
	for _, ch := range "abcdאב Aאב A" {
		g.PutRune(ch, 1, st, lk)
	}
	r := new(Renderer)
	r.RenderANSI(g, nil)
	g.CursorY = 0
	g.CarriageReturn()
	g.PutRune('א', 1, st, lk)
	if got := string(r.RenderANSI(g, nil)); strings.Count(got, "A בא") != 2 {
		t.Fatalf("stale continuations after editing first row: %q", got)
	}
}

func TestWrappedParagraphFlood(t *testing.T) {
	g := grid.New(80, 24)
	st, lk := unique.Make(grid.Style{}), unique.Make(grid.Hyperlink{})
	for range 500 * 1024 {
		g.PutRune('x', 1, st, lk)
	}
	g.PutRune('ع', 1, st, lk)
	for y := range g.Rows {
		if g.ParagraphStart(y) != y {
			t.Fatalf("row %d inherited overflow direction", y)
		}
	}
	if got := new(Renderer).RenderANSI(g, nil); len(got) > 4096 {
		t.Fatalf("rendered beyond visible rows: %d bytes", len(got))
	}
}

func TestBreakingWrappedParagraph(t *testing.T) {
	for _, erase := range []bool{false, true} {
		g := grid.New(4, 3)
		st, lk := unique.Make(grid.Style{}), unique.Make(grid.Hyperlink{})
		for _, ch := range "abcdאב Aאב A" {
			g.PutRune(ch, 1, st, lk)
		}
		r := new(Renderer)
		r.RenderANSI(g, nil)
		g.CarriageReturn()
		if erase {
			g.CursorY = 1
			g.EraseInLine(2)
		} else {
			g.CursorY = 0
			g.NewLine()
		}
		if got := string(r.RenderANSI(g, nil)); !strings.Contains(got, "\x1b[3;1H") || !strings.Contains(got, "A בא") {
			t.Errorf("erase %t: %q", erase, got)
		}
	}
}

func TestWrappedNeutralHead(t *testing.T) {
	for _, head := range []string{"1234", "----", "    ", "\x01\u202e12", "\u2066AB\u2069"} {
		t.Run(head, func(t *testing.T) {
			g := grid.New(4, 2)
			st, lk := unique.Make(grid.Style{}), unique.Make(grid.Hyperlink{})
			for _, ch := range head + "اب A" {
				g.PutRune(ch, 1, st, lk)
			}
			const want = "A \ufe8f\ufe8d"
			r := new(Renderer)
			if got := string(r.RenderGrid(g, nil)); !strings.HasSuffix(got, "\n"+want) || strings.ContainsRune(got, '\x01') {
				t.Errorf("plain output %q, want continuation %q", got, want)
			}
			if got := string(r.RenderANSI(g, nil)); !strings.Contains(got, want) || strings.ContainsAny(got, "\x01\u202e") {
				t.Errorf("ANSI output %q", got)
			}
			g.MarkDirty(1)
			if got := string(r.RenderANSI(g, nil)); !strings.Contains(got, want) {
				t.Errorf("partial repaint %q", got)
			}
		})
	}
}
