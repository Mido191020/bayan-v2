package render

import (
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Mido191020/bayan-v2/internal/bidi"
	"github.com/Mido191020/bayan-v2/internal/grid"
	"github.com/Mido191020/bayan-v2/internal/isolate"
	"github.com/Mido191020/bayan-v2/internal/security"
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
	A11yMode   bool
	Dir        bidi.ParagraphDir
	bidiScr    bidi.Scratch
	shapeScr   shaper.Scratch
	rowBuf     []rune
	sanBuf     []rune
	visBuf     []rune
	syncMu     sync.Mutex
	syncActive bool
	syncTimer  *time.Timer
	OnSyncEnd  func()
}

// SetDir sets the paragraph direction from "ltr", "rtl", or "auto".
func (r *Renderer) SetDir(dir string) {
	switch dir {
	case "ltr":
		r.Dir = bidi.DirLTR
	case "rtl":
		r.Dir = bidi.DirRTL
	default:
		r.Dir = bidi.DirAuto
	}
}

// BeginSyncUpdate starts DEC 2026 synchronized output with a 1s watchdog.
func (r *Renderer) BeginSyncUpdate() {
	r.syncMu.Lock()
	defer r.syncMu.Unlock()
	r.syncActive = true
	if r.syncTimer != nil {
		r.syncTimer.Stop()
	}
	r.syncTimer = time.AfterFunc(SyncWatchdog, func() {
		r.EndSyncUpdate()
		if r.OnSyncEnd != nil {
			r.OnSyncEnd()
		}
	})
}

// EndSyncUpdate ends DEC 2026 synchronized output (2026 l or resize).
func (r *Renderer) EndSyncUpdate() {
	r.syncMu.Lock()
	defer r.syncMu.Unlock()
	r.syncActive = false
	if r.syncTimer != nil {
		r.syncTimer.Stop()
		r.syncTimer = nil
	}
}

// IsSyncActive reports whether DEC 2026 synchronized output is active.
func (r *Renderer) IsSyncActive() bool {
	r.syncMu.Lock()
	defer r.syncMu.Unlock()
	return r.syncActive
}

// RenderGrid renders all rows of g into dst (or a pooled buffer if dst == nil).
// Under A11yMode, zero runes in U+FE70..FEFF are emitted.
func (r *Renderer) RenderGrid(g *grid.Grid, dst []byte) []byte {
	dst = dst[:0]
	for y := 0; y < g.Rows; y++ {
		r.rowBuf = g.RowRunes(y, r.rowBuf)
		if len(r.rowBuf) > 0 {
			if r.A11yMode {
				// A11y purity: sanitize and emit logical order (zero U+FE70..FEFF)
				r.sanBuf = security.SanitizeRunes(r.rowBuf, r.sanBuf)
				for _, ch := range r.sanBuf {
					dst = utf8.AppendRune(dst, ch)
				}
			} else {
				// Pipeline order: Sanitize -> SplitBarriers/PreIsolate -> Shape (LOGICAL) -> BiDi (VISUAL)
				r.sanBuf = security.SanitizeRunes(r.rowBuf, r.sanBuf)
				if bidi.IsASCIIRunes(r.sanBuf) {
					for _, ch := range r.sanBuf {
						dst = utf8.AppendRune(dst, ch)
					}
					if y+1 < g.Rows {
						dst = append(dst, '\n')
					}
					continue
				}
				rowStr := string(r.sanBuf)
				segs := isolate.SplitBarriers(rowStr)
				hasTable := false
				for _, seg := range segs {
					if seg == "│" {
						hasTable = true
						break
					}
				}
				for _, seg := range segs {
					if seg == "│" || seg == "|" || seg == "\t" {
						dst = append(dst, seg...)
						continue
					}
					if !hasTable && len(segs) > 1 && len(seg) > 1 && seg[0] == ' ' {
						dst = append(dst, ' ')
						seg = seg[1:]
					}
					isoSeg := isolate.PreIsolate(seg)
					segRunes := []rune(isoSeg)
					glyphs := shaper.Shape(segRunes, &r.shapeScr)
					r.visBuf = r.visBuf[:0]
					for _, gl := range glyphs {
						r.visBuf = append(r.visBuf, gl.Rune)
					}
					vis, _ := bidi.ReorderLogicalToVisual(r.visBuf, r.Dir, &r.bidiScr)
					for _, ch := range vis {
						if (ch >= 0x202A && ch <= 0x202E) || (ch >= 0x2066 && ch <= 0x2069) {
							continue
						}
						dst = utf8.AppendRune(dst, ch)
					}
					if hasTable && r.shapeScr.CollapsedCells > 0 {
						for p := 0; p < r.shapeScr.CollapsedCells; p++ {
							dst = append(dst, ' ')
						}
					}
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
