package render

import (
	"github.com/Mido191020/bayan-v2/internal/bidi"
	"github.com/Mido191020/bayan-v2/internal/grid"
)

// Soft wraps can share a base direction, but never join row buffers.
// Cache the first row once per paragraph, even on a partial repaint.
type paragraphDirection struct {
	start int
	dir   bidi.ParagraphDir
}

func (p *paragraphDirection) forRow(g *grid.Grid, y int, r *Renderer) bidi.ParagraphDir {
	if r.Dir != bidi.DirAuto || r.A11yMode {
		return r.Dir
	}
	first := g.ParagraphStart(y)
	if first == y || bidi.IsASCIIRunes(r.sanBuf) {
		return r.Dir
	}
	if p.dir == bidi.DirAuto || p.start != first {
		p.start = first
		r.rowBuf = g.RowRunes(first, r.rowBuf)
		_, level := bidi.ReorderLogicalToVisual(r.rowBuf, bidi.DirAuto, &r.bidiScr)
		p.dir = bidi.DirLTR
		if level == 1 {
			p.dir = bidi.DirRTL
		}
	}
	return p.dir
}
