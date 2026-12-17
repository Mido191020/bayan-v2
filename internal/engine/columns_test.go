package engine

import (
	"bytes"
	"testing"

	"github.com/Mido191020/bayan-v2/internal/grid"
	"github.com/Mido191020/bayan-v2/internal/render"
	"github.com/Mido191020/bayan-v2/internal/vt"
)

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
		g := grid.New(80, 24)
		p := vt.NewParser(g)
		p.Feed(bytes.Clone(data))
		var r render.Renderer
		r.RenderANSI(g, nil)
	})
}
