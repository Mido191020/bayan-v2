package render

import (
	"github.com/Mido191020/bayan-v2/internal/bidi"
	"github.com/Mido191020/bayan-v2/internal/grid"
	"github.com/Mido191020/bayan-v2/internal/security"
)

// Soft wraps can share a base direction, but never join row buffers.
// Cache the first row once per paragraph, even on a partial repaint.
type paragraphDirection struct {
	start  int
	dir    bidi.ParagraphDir
	cached bool
}

func (p *paragraphDirection) forRow(g *grid.Grid, y int, r *Renderer) bidi.ParagraphDir {
	if r.Dir != bidi.DirAuto || r.A11yMode {
		return r.Dir
	}
	first := g.ParagraphStart(y)
	if first == y || bidi.IsASCIIRunes(r.sanBuf) {
		return r.Dir
	}
	if !p.cached || p.start != first {
		// The current row and its source columns are still needed for painting.
		// Reuse the now-idle control buffer for the head, compacting in place.
		r.ctrlBuf = g.RowRunes(first, r.ctrlBuf)
		r.ctrlBuf = security.SanitizeControlRunes(r.ctrlBuf, r.ctrlBuf)
		r.ctrlBuf = security.SanitizeRunes(r.ctrlBuf, r.ctrlBuf)
		p.dir = r.bidiScr.FirstStrong(r.ctrlBuf)
		p.start = first
		p.cached = true
	}
	return p.dir
}
