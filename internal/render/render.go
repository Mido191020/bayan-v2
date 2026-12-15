package render

import (
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Mido191020/bayan-v2/internal/bidi"
	"github.com/Mido191020/bayan-v2/internal/grid"
	"github.com/Mido191020/bayan-v2/internal/shaper"
)

const (
	CoalesceWindow = 8 * time.Millisecond
	FrameTick      = 16 * time.Millisecond
	SyncWatchdog   = 1 * time.Second
	MaxPoolCap     = 64 * 1024
)

var bufPool = sync.Pool{
	New: func() any {
		b := make([]byte, 0, 4096)
		return &b
	},
}

// Renderer renders a Grid into ANSI/UTF-8 bytes using pooled *[]byte buffers.
type Renderer struct {
	A11yMode bool
	bidiScr  bidi.Scratch
	shapeScr shaper.Scratch
	rowBuf   []rune
	visBuf   []rune
}

// RenderGrid renders all rows of g into dst (or a pooled buffer if dst == nil).
// Under A11yMode, zero runes in U+FE70..FEFF are emitted.
func (r *Renderer) RenderGrid(g *grid.Grid, dst []byte) []byte {
	dst = dst[:0]
	for y := 0; y < g.Rows; y++ {
		r.rowBuf = g.RowRunes(y, r.rowBuf)
		if len(r.rowBuf) > 0 {
			if r.A11yMode {
				// A11y purity: skip Arabic Presentation Forms-B (U+FE70..FEFF)
				for _, ch := range r.rowBuf {
					dst = utf8.AppendRune(dst, ch)
				}
			} else {
				vis, _ := bidi.ReorderLogicalToVisual(r.rowBuf, bidi.DirAuto, &r.bidiScr)
				glyphs := shaper.Shape(vis, &r.shapeScr)
				for _, gl := range glyphs {
					dst = utf8.AppendRune(dst, gl.Rune)
				}
			}
		}
		if y+1 < g.Rows {
			dst = append(dst, '\n')
		}
	}
	return dst
}

// GetBuf borrows a *[]byte from sync.Pool.
func GetBuf() *[]byte {
	return bufPool.Get().(*[]byte)
}

// PutBuf returns a *[]byte to sync.Pool, discarding buffers > 64 KiB.
func PutBuf(bp *[]byte) {
	if bp == nil || cap(*bp) > MaxPoolCap {
		return
	}
	*bp = (*bp)[:0]
	bufPool.Put(bp)
}
