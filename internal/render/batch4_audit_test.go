package render

import (
	"testing"

	"github.com/Mido191020/bayan-v2/internal/grid"
)

func TestAuditBatch4_RenderFenceIdempotentAndED2(t *testing.T) {
	g := grid.New(80, 24)
	for i, ch := range "```" {
		g.Cells[i].Rune = ch
		g.Cells[i].Width = 1
	}
	g.MarkDirty(0)

	var r Renderer
	_ = r.RenderANSI(g, nil)
	if !r.fenceRows[1] {
		t.Fatalf("expected row 1 to be inside fence after row 0")
	}
	// Redrawing row 0 must be idempotent
	g.MarkDirty(0)
	_ = r.RenderANSI(g, nil)
	if !r.fenceRows[1] {
		t.Fatalf("E-5: redrawing dirty fence row toggled fence state off")
	}
	// ED2 must clear fence state immediately and re-render rows below
	g.EraseInDisplay(2)
	_ = r.RenderANSI(g, nil)
	if r.fenceRows[1] {
		t.Fatalf("E-5: fence state remained active after EraseInDisplay(2)")
	}
}
