package render_test

import (
	"strings"
	"testing"

	"github.com/Mido191020/bayan-v2/internal/grid"
	"github.com/Mido191020/bayan-v2/internal/render"
	"github.com/Mido191020/bayan-v2/internal/vt"
)

// Regression for r1258: LRM (U+200E), RLM (U+200F), and ALM (U+061C) must be
// stripped from final visual output (RenderGrid & RenderANSI) so host terminals
// do not re-reorder already visual-order cells, while A11yMode logical output
// preserves them verbatim.
func TestDirectionalMarksStrippedInVisualPreservedInA11y(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{"LRM", "A\u200EB"},
		{"RLM", "A\u200FB"},
		{"ALM", "A\u061CB"},
		{"RLM-in-Arabic", "مرحبا\u200F 123"},
		{"ALM-in-Arabic", "العدد\u061C 42"},
	}

	for _, tc := range cases {
		t.Run(tc.name+"/visual", func(t *testing.T) {
			g := grid.New(32, 2)
			vt.NewParser(g).Feed([]byte(tc.in))
			r := &render.Renderer{}

			plain := string(r.RenderGrid(g, nil))
			if strings.ContainsAny(plain, "\u200E\u200F\u061C") {
				t.Errorf("RenderGrid emitted directional mark(s): %q (from %q)", plain, tc.in)
			}
			ansi := string(r.RenderANSI(g, nil))
			if strings.ContainsAny(ansi, "\u200E\u200F\u061C") {
				t.Errorf("RenderANSI emitted directional mark(s): %q (from %q)", ansi, tc.in)
			}
		})

		t.Run(tc.name+"/a11y-control", func(t *testing.T) {
			g := grid.New(32, 2)
			vt.NewParser(g).Feed([]byte(tc.in))
			r := &render.Renderer{A11yMode: true}

			plain := string(r.RenderGrid(g, nil))
			if !strings.ContainsAny(plain, "\u200E\u200F\u061C") {
				t.Errorf("A11yMode RenderGrid stripped logical directional mark: got %q (from %q)", plain, tc.in)
			}
		})
	}
}
