package render_test

import (
	"strings"
	"testing"

	"github.com/Mido191020/bayan-v2/internal/grid"
	"github.com/Mido191020/bayan-v2/internal/render"
	"github.com/Mido191020/bayan-v2/internal/vt"
)

// Regression for r0275, r0356, r1400: bracketed & bare ISO-8601 dates stay in
// calendar order inside RTL text, and LTR log gutters stay pinned visually left.
func TestRenderBracketedDatesAndLogGutters(t *testing.T) {
	t.Run("bracketed-ISO-date-in-RTL", func(t *testing.T) {
		g := grid.New(40, 2)
		vt.NewParser(g).Feed([]byte("سجل [2026-12-14] ok"))
		r := &render.Renderer{}
		out := string(r.RenderGrid(g, nil))
		if strings.Contains(out, "14-12-2026") || !strings.Contains(out, "2026-12-14") {
			t.Errorf("bracketed ISO date reversed in RTL render: %q", out)
		}
	})

	t.Run("bare-ISO-date-in-RTL", func(t *testing.T) {
		g := grid.New(40, 2)
		vt.NewParser(g).Feed([]byte("التاريخ 2026-12-14"))
		r := &render.Renderer{}
		out := string(r.RenderGrid(g, nil))
		if strings.Contains(out, "14-12-2026") || !strings.Contains(out, "2026-12-14") {
			t.Errorf("bare ISO date reversed in RTL render: %q", out)
		}
	})

	t.Run("LTR-log-gutter-pinned-left-under-RTL", func(t *testing.T) {
		g := grid.New(40, 2)
		vt.NewParser(g).Feed([]byte("[api-1] بيان"))
		r := &render.Renderer{}
		r.SetDir("rtl")
		out := string(r.RenderGrid(g, nil))
		if !strings.HasPrefix(out, "[api-1] ") {
			t.Errorf("LTR log gutter not pinned left under DirRTL: %q", out)
		}
	})
}
