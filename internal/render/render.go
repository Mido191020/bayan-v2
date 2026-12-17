package render

import (
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Mido191020/bayan-v2/internal/bidi"
	"github.com/Mido191020/bayan-v2/internal/grid"
	"github.com/Mido191020/bayan-v2/internal/isolate"
	"github.com/Mido191020/bayan-v2/internal/security"
	"github.com/Mido191020/bayan-v2/internal/shaper"
	"unique"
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
	A11yMode       bool
	ExplicitBypass bool
	Dir            bidi.ParagraphDir
	isolator       isolate.Isolator
	bidiScr        bidi.Scratch
	shapeScr       shaper.Scratch
	rowBuf         []rune
	ctrlBuf        []rune
	sanBuf         []rune
	unshapeBuf []rune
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
					r.unshapeBuf = shaper.UnshapePresentationForms([]rune(isoSeg), r.unshapeBuf)
					glyphs := shaper.Shape(r.unshapeBuf, &r.shapeScr)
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

// RenderANSI emits differential ANSI sequences for dirty rows in g, honoring DEC 2026 sync mode.
func (r *Renderer) RenderANSI(g *grid.Grid, dst []byte) []byte {
	dst = dst[:0]
	if r.IsSyncActive() {
		return dst
	}
	var lastStyle unique.Handle[grid.Style]
	var lastLink unique.Handle[grid.Hyperlink]
	for y := 0; y < g.Rows; y++ {
		if !g.IsDirty(y) {
			continue
		}
		dst = append(dst, "\x1b["...)
		dst = strconv.AppendInt(dst, int64(y+1), 10)
		dst = append(dst, ";1H\x1b[0K"...)

		r.rowBuf = g.RowRunes(y, r.rowBuf)
		if len(r.rowBuf) == 0 {
			continue
		}
		r.ctrlBuf = security.SanitizeControlRunes(r.rowBuf, r.ctrlBuf)
		r.sanBuf = security.SanitizeRunes(r.ctrlBuf, r.sanBuf)
		if isFenceRunes(r.sanBuf) {
			_ = r.isolator.ProcessLine(string(r.sanBuf))
		}
		if r.A11yMode || r.ExplicitBypass || bidi.IsASCIIRunes(r.sanBuf) {
			rowBase := y * g.Cols
			for x := 0; x < len(r.sanBuf) && x < g.Cols; x++ {
				cell := g.Cells[rowBase+x]
				if cell.Style != lastStyle {
					dst = appendSGR(dst, valueOrZero(cell.Style))
					lastStyle = cell.Style
				}
				if cell.Link != lastLink {
					dst = appendOSC8(dst, valueOrZero(cell.Link))
					lastLink = cell.Link
				}
				dst = utf8.AppendRune(dst, r.sanBuf[x])
			}
			continue
		}
		rowBase := y * g.Cols
		if r.isolator.InFence {
			for x := 0; x < len(r.sanBuf) && x < g.Cols; x++ {
				cell := g.Cells[rowBase+x]
				if cell.Style != lastStyle {
					dst = appendSGR(dst, valueOrZero(cell.Style))
					lastStyle = cell.Style
				}
				if cell.Link != lastLink {
					dst = appendOSC8(dst, valueOrZero(cell.Link))
					lastLink = cell.Link
				}
				dst = utf8.AppendRune(dst, r.sanBuf[x])
			}
			continue
		}
		r.unshapeBuf = shaper.UnshapePresentationForms(r.sanBuf, r.unshapeBuf)
		glyphs := shaper.Shape(r.unshapeBuf, &r.shapeScr)
		r.visBuf = r.visBuf[:0]
		for _, gl := range glyphs {
			r.visBuf = append(r.visBuf, gl.Rune)
		}
		vis, _ := bidi.ReorderLogicalToVisual(r.visBuf, r.Dir, &r.bidiScr)
		order := r.bidiScr.VisualOrder()
		for vIdx, ch := range vis {
			if (ch >= 0x202A && ch <= 0x202E) || (ch >= 0x2066 && ch <= 0x2069) {
				continue
			}
			srcIdx := vIdx
			if vIdx < len(order) {
				gIdx := order[vIdx]
				if gIdx >= 0 && gIdx < len(glyphs) {
					srcIdx = int(glyphs[gIdx].SourceIdx)
				}
			}
			if srcIdx >= 0 && srcIdx < g.Cols {
				cell := g.Cells[rowBase+srcIdx]
				if cell.Style != lastStyle {
					dst = appendSGR(dst, valueOrZero(cell.Style))
					lastStyle = cell.Style
				}
				if cell.Link != lastLink {
					dst = appendOSC8(dst, valueOrZero(cell.Link))
					lastLink = cell.Link
				}
			}
			dst = utf8.AppendRune(dst, ch)
		}
	}
	g.ClearDirty()
	if lastLink != (unique.Handle[grid.Hyperlink]{}) {
		dst = append(dst, "\x1b]8;;\x1b\\"...)
	}
	if lastStyle != (unique.Handle[grid.Style]{}) {
		dst = append(dst, "\x1b[0m"...)
	}
	return dst
}

// Unwritten grid cells have zero handles, which represent the default style and no link.
func valueOrZero[T comparable](h unique.Handle[T]) T {
	if h == (unique.Handle[T]{}) {
		var zero T
		return zero
	}
	return h.Value()
}

func appendSGR(dst []byte, st grid.Style) []byte {
	dst = append(dst, "\x1b[0"...)
	for bit := uint16(0); bit < 9; bit++ {
		if st.Attrs&(1<<bit) != 0 {
			dst = append(dst, ';')
			dst = strconv.AppendInt(dst, int64(bit+1), 10)
		}
	}
	if st.FG != 0 {
		switch st.FG >> 24 {
		case 1:
			c := st.FG & 0xFF
			if c < 8 {
				dst = append(dst, ';')
				dst = strconv.AppendInt(dst, int64(30+c), 10)
			} else {
				dst = append(dst, ';')
				dst = strconv.AppendInt(dst, int64(90+c-8), 10)
			}
		case 2:
			dst = append(dst, ";38;5;"...)
			dst = strconv.AppendInt(dst, int64(st.FG&0xFF), 10)
		case 3:
			dst = append(dst, ";38;2;"...)
			dst = strconv.AppendInt(dst, int64((st.FG>>16)&0xFF), 10)
			dst = append(dst, ';')
			dst = strconv.AppendInt(dst, int64((st.FG>>8)&0xFF), 10)
			dst = append(dst, ';')
			dst = strconv.AppendInt(dst, int64(st.FG&0xFF), 10)
		}
	}
	if st.BG != 0 {
		switch st.BG >> 24 {
		case 1:
			c := st.BG & 0xFF
			if c < 8 {
				dst = append(dst, ';')
				dst = strconv.AppendInt(dst, int64(40+c), 10)
			} else {
				dst = append(dst, ';')
				dst = strconv.AppendInt(dst, int64(100+c-8), 10)
			}
		case 2:
			dst = append(dst, ";48;5;"...)
			dst = strconv.AppendInt(dst, int64(st.BG&0xFF), 10)
		case 3:
			dst = append(dst, ";48;2;"...)
			dst = strconv.AppendInt(dst, int64((st.BG>>16)&0xFF), 10)
			dst = append(dst, ';')
			dst = strconv.AppendInt(dst, int64((st.BG>>8)&0xFF), 10)
			dst = append(dst, ';')
			dst = strconv.AppendInt(dst, int64(st.BG&0xFF), 10)
		}
	}
	return append(dst, 'm')
}

func appendOSC8(dst []byte, lk grid.Hyperlink) []byte {
	dst = append(dst, "\x1b]8;"...)
	if lk.ID != "" {
		dst = append(dst, "id="...)
		dst = append(dst, lk.ID...)
	}
	dst = append(dst, ';')
	dst = append(dst, lk.URI...)
	return append(dst, "\x1b\\"...)
}

func isFenceRunes(r []rune) bool {
	i := 0
	for i < len(r) && (r[i] == ' ' || r[i] == '\t') {
		i++
	}
	if i+2 >= len(r) {
		return false
	}
	return (r[i] == '`' && r[i+1] == '`' && r[i+2] == '`') ||
		(r[i] == '~' && r[i+1] == '~' && r[i+2] == '~')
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
