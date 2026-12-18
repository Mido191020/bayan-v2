package render

import (
	"strings"
	"testing"
	"unique"

	"github.com/Mido191020/bayan-v2/internal/grid"
)

func TestFenceRepaint(t *testing.T) {
	const arabic = "مرحبا"
	for _, tc := range []struct {
		name       string
		editRow    int
		closeFence bool
		wantCode   bool
	}{
		{"redrawn opener with clean closer", 3, true, false},
		{"clean boundaries", 1, true, true},
		{"unclosed fence below prose", 0, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := grid.New(40, 5)
			put := func(y int, s string) {
				g.CursorX, g.CursorY = 0, y
				for _, ch := range s {
					g.PutRune(ch, 1, unique.Make(grid.Style{}), unique.Make(grid.Hyperlink{}))
				}
			}
			var r Renderer
			if tc.closeFence {
				put(0, "~~~go")
				put(1, "code")
				put(2, "~~~")
			} else {
				put(2, "~~~go")
			}
			r.RenderANSI(g, nil)
			if tc.editRow == 3 {
				g.MarkDirty(0)
				r.RenderANSI(g, nil)
			}
			put(tc.editRow, arabic)
			out := string(r.RenderANSI(g, nil))
			if out == "" || strings.Contains(out, arabic) != tc.wantCode {
				t.Fatalf("want code mode %t, got %q", tc.wantCode, out)
			}
		})
	}
}
