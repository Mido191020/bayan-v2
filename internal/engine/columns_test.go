package engine

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/Mido191020/bayan-v2/internal/grid"
	"github.com/Mido191020/bayan-v2/internal/render"
	"github.com/Mido191020/bayan-v2/internal/vt"
)

func TestCombiningAndWideOSC8Span(t *testing.T) {
	const open = "\x1b]8;id=1;https://go.dev\x1b\\"
	const close = "\x1b]8;;\x1b\\"
	for _, prefix := range []string{"界", "界A\u0301", "界بَ", "界שָ", "界فارسی", "界\ufefb", "界\U000E0001"} {
		for _, a11y := range []bool{true, false} {
			g := grid.New(30, 1)
			p := vt.NewParser(g)
			for _, b := range []byte(prefix + open + "X\u0301" + close + "Y") {
				p.Feed([]byte{b})
			}
			rnd := render.Renderer{A11yMode: a11y}
			got := string(rnd.RenderANSI(g, nil))
			if !strings.Contains(got, open+"X\u0301"+close+"Y") || strings.Count(got, open) != 1 {
				t.Errorf("a11y=%t prefix=%q: %q", a11y, prefix, got)
			}
		}
	}
}

func TestMarksAtMargin(t *testing.T) {
	for _, line := range []string{"بَت", "A\u0301B", "界"} {
		g := grid.New(2, 2)
		p := vt.NewParser(g)
		p.Feed([]byte(line))
		g.ClearDirty()
		p.Feed([]byte("\u0301"))
		if !g.PendingWrap || g.CursorY != 0 || !g.IsDirty(0) || string(g.RowRunes(0, nil)) != line+"\u0301" {
			t.Fatalf("margin %q: %q cursor %d,%d wrap %t", line, string(g.RowRunes(0, nil)), g.CursorX, g.CursorY, g.PendingWrap)
		}
		p.Feed([]byte("Z"))
		if string(g.RowRunes(1, nil)) != "Z" {
			t.Fatal("missing wrap")
		}
		p.Feed([]byte("\x1b[1;1HXY"))
		if string(g.RowRunes(0, nil)) != "XY" {
			t.Fatal("stale marks after overwrite")
		}
	}
}

func TestRenderSparseRows(t *testing.T) {
	const open = "\x1b[0;31m\x1b]8;;https://example.com\x1b\\"
	const reset = "\x1b[0m\x1b]8;;\x1b\\"
	for _, tc := range []struct {
		name, input  string
		a11y, bypass bool
	}{
		{"tab", "A\tB", false, false},
		{"cursor", "A\x1b[7CB", false, false},
		{"a11y", "A\tسلام", true, false},
		{"bypass", "A\tفارسی", false, true},
		{"fence", "A\tשלום", false, false},
		{"visual", "A\t\u05d0", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := grid.New(80, 24)
			p := vt.NewParser(g)
			if tc.name == "fence" {
				p.Feed([]byte("\x60\x60\x60\r\n"))
			}
			p.Feed([]byte("\x1b[31m\x1b]8;;https://example.com\x07" + tc.input))
			r := render.Renderer{A11yMode: tc.a11y, ExplicitBypass: tc.bypass}
			out := r.RenderANSI(g, nil)
			if !bytes.Contains(out, []byte(open+"A"+reset+"       "+open)) {
				t.Fatalf("expected seven unstyled, unlinked spaces between styled cells, got %q", out)
			}
		})
	}
}

func FuzzVTToRender(f *testing.F) {
	f.Add([]byte("A\tB"))
	f.Add([]byte("A\x1b[10Gسلام"))
	f.Add([]byte("A\x1b[3X\tB"))
	f.Add([]byte("A\x1b[2K\tB"))
	f.Add([]byte("\x1b[1;1H\xd8\xb3\xd9\x84\xd8\xa7\xd9\x85"))
	f.Add([]byte("\x1b]8;;https://example.com\x07link\x1b]8;;\x07"))
	f.Fuzz(func(t *testing.T, data []byte) {
		renderANSI := func(chunkSize int) []byte {
			g := grid.New(80, 24)
			p := vt.NewParser(g)
			for chunk := range slices.Chunk(data, chunkSize) {
				p.Feed(chunk)
			}
			var r render.Renderer
			return r.RenderANSI(g, nil)
		}

		single := renderANSI(max(1, len(data)))
		chunked := renderANSI(1)
		if !bytes.Equal(single, chunked) {
			t.Fatalf("chunked RenderANSI differs from single-buffer output: single=%q chunked=%q", single, chunked)
		}
	})
}
