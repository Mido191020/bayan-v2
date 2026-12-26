package render

import (
	"slices"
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
	fragmentIDs    map[uint64]string
	linkReserved   map[string]bool
	linkFirst      map[uint64]int
	linkWrapped    map[uint64]int
	linkNext       map[uint64]string
	linkFragments  map[uint64]int
	syncTimer      *time.Timer
	OnSyncEnd      func()
	rowBuf         []rune
	fenceRows      []bool
	columns        []int
	ctrlBuf        []rune
	sanBuf         []rune
	unshapeBuf     []rune
	visBuf         []rune
	shapeScr       shaper.Scratch
	bidiScr        bidi.Scratch
	syncMu         sync.Mutex
	syncGen        uint64
	A11yMode       bool
	ExplicitBypass bool
	NoColor        bool
	Dir            bidi.ParagraphDir
	syncActive     bool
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
	r.syncGen++
	gen := r.syncGen
	r.syncTimer = time.AfterFunc(SyncWatchdog, func() { r.expireSync(gen) })
}

func (r *Renderer) expireSync(gen uint64) {
	r.syncMu.Lock()
	if !r.syncActive || gen != r.syncGen {
		r.syncMu.Unlock()
		return
	}
	r.syncActive = false
	r.syncTimer = nil
	notify := r.OnSyncEnd
	r.syncMu.Unlock()
	if notify != nil {
		notify()
	}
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
	var paragraph paragraphDirection
	for y := 0; y < g.Rows; y++ {
		r.rowBuf = g.RowRunes(y, r.rowBuf)
		if len(r.rowBuf) > 0 {
			r.ctrlBuf = security.SanitizeControlRunes(r.rowBuf, r.ctrlBuf)
			r.sanBuf = security.SanitizeRunes(r.ctrlBuf, r.sanBuf)
			dst = r.appendPlainRow(dst, paragraph.forRow(g, y, r))
		}
		if y+1 < g.Rows {
			dst = append(dst, '\n')
		}
	}
	return dst
}

func (r *Renderer) appendPlainRow(dst []byte, dir bidi.ParagraphDir) []byte {
	if r.A11yMode || bidi.IsASCIIRunes(r.sanBuf) {
		for _, ch := range r.sanBuf {
			dst = utf8.AppendRune(dst, ch)
		}
		return dst
	}
	var budget bidi.IsolateBudget
	segs := isolate.SplitBarriers(string(r.sanBuf))
	hasTable := slices.Contains(segs, "│")
	for _, seg := range segs {
		switch seg {
		case "│", "|", "\t":
			dst = append(dst, seg...)
			continue
		}
		if !hasTable && len(segs) > 1 && len(seg) > 1 && seg[0] == ' ' {
			dst = append(dst, ' ')
			seg = seg[1:]
		}
		dst = r.appendSegment(dst, seg, hasTable, dir, &budget)
	}
	return dst
}

func (r *Renderer) appendSegment(dst []byte, seg string, hasTable bool, dir bidi.ParagraphDir, budget *bidi.IsolateBudget) []byte {
	if g := bidi.GutterLength([]rune(seg)); g > 0 {
		runes := []rune(seg)
		prefix := string(runes[:g])
		rest := isolate.PreIsolateLimit(string(runes[g:]), budget.Remaining())
		r.unshapeBuf = shaper.UnshapePresentationForms([]rune(prefix+rest), r.unshapeBuf)
	} else {
		r.unshapeBuf = shaper.UnshapePresentationForms([]rune(isolate.PreIsolateLimit(seg, budget.Remaining())), r.unshapeBuf)
	}
	vis, _ := r.shapeVisualGutter(dir, budget)
	for _, ch := range vis {
		if !isDirectionControl(ch) {
			dst = utf8.AppendRune(dst, ch)
		}
	}
	if hasTable {
		for range r.shapeScr.CollapsedCells {
			dst = append(dst, ' ')
		}
	}
	return dst
}

func (r *Renderer) shapeVisualGutter(dir bidi.ParagraphDir, budget *bidi.IsolateBudget) ([]rune, []shaper.ShapedGlyph) {
	glyphs := shaper.Shape(r.unshapeBuf, &r.shapeScr)
	r.visBuf = r.visBuf[:0]
	for _, gl := range glyphs {
		r.visBuf = append(r.visBuf, gl.Rune)
	}
	vis, _ := budget.ReorderWithGutter(r.visBuf, dir, &r.bidiScr)
	return vis, glyphs
}

func isDirectionControl(ch rune) bool {
	return (ch >= 0x202A && ch <= 0x202E) || (ch >= 0x2066 && ch <= 0x2069) || ch == 0x200E || ch == 0x200F || ch == 0x061C
}

func (r *Renderer) shapeVisual(dir bidi.ParagraphDir, budget *bidi.IsolateBudget) ([]rune, []shaper.ShapedGlyph) {
	glyphs := shaper.Shape(r.unshapeBuf, &r.shapeScr)
	r.visBuf = r.visBuf[:0]
	for _, gl := range glyphs {
		r.visBuf = append(r.visBuf, gl.Rune)
	}
	vis, _ := budget.Reorder(r.visBuf, dir, &r.bidiScr)
	return vis, glyphs
}

// Sanitization only deletes runes and appends balancing controls.
// Compact source columns in place. Synthetic controls have no cell.
func sanitizedColumns(cols []int, row, clean []rune) []int {
	src := 0
	for i, ch := range clean {
		for src < len(row) && row[src] != ch {
			src++
		}
		if src == len(row) {
			return cols[:i]
		}
		cols[i] = cols[src]
		src++
	}
	return cols[:len(clean)]
}

// RenderANSI emits differential ANSI sequences for dirty rows in g, honoring DEC 2026 sync mode.
func (r *Renderer) RenderANSI(g *grid.Grid, dst []byte) []byte {
	dst = dst[:0]
	if r.IsSyncActive() {
		return dst
	}
	var paragraph paragraphDirection
	state := r.frameLinks(g)
	r.updateFenceRows(g)
	if g.CloseLink {
		dst = appendOSC8(dst, grid.Hyperlink{})
		g.CloseLink = false
	}
	for y := 0; y < g.Rows; y++ {
		// Editing the paragraph head can change the base direction of every continuation.
		if !g.IsDirty(y) && !g.IsDirty(g.ParagraphStart(y)) {
			continue
		}
		dst = append(dst, "\x1b["...)
		dst = strconv.AppendInt(dst, int64(y+1), 10)
		dst = append(dst, ";1H\x1b[0K"...)

		if !r.prepareRow(g, y) {
			continue
		}
		row := g.Cells[y*g.Cols : (y+1)*g.Cols]
		if r.A11yMode || r.ExplicitBypass || r.fenceRows[y] || bidi.IsASCIIRunes(r.sanBuf) {
			for x, ch := range r.sanBuf {
				dst = state.appendRune(dst, row, r.columns, x, ch)
			}
			dst = state.endRow(dst)
			continue
		}
		dst = r.appendVisualRow(dst, row, &state, paragraph.forRow(g, y, r))
	}
	g.ClearDirty()
	if state.generated != nil {
		r.fragmentIDs, r.linkNext = state.generated, r.fragmentIDs
	} else {
		clear(r.fragmentIDs)
	}
	return dst
}

// Clean delimiters still affect later rows. Prepare only candidates so
// sanitized prefixes are treated the same way as on dirty rows.
func (r *Renderer) cleanRowFence(g *grid.Grid, y int, fence rune) rune {
	for _, cell := range g.Cells[y*g.Cols : (y+1)*g.Cols] {
		if cell.Rune == '~' || cell.Rune == '`' {
			if r.prepareRow(g, y) {
				return nextFence(fence, r.sanBuf)
			}
			break
		}
	}
	return fence
}

func (r *Renderer) prepareRow(g *grid.Grid, y int) bool {
	if r.columns == nil {
		r.columns = make([]int, 0, g.Cols)
	}
	r.rowBuf, r.columns = g.RowRunesWithColumns(y, r.rowBuf, r.columns)
	if len(r.rowBuf) == 0 {
		return false
	}
	r.ctrlBuf = security.SanitizeControlRunes(r.rowBuf, r.ctrlBuf)
	r.sanBuf = security.SanitizeRunes(r.ctrlBuf, r.sanBuf)
	r.columns = sanitizedColumns(r.columns, r.rowBuf, r.sanBuf)
	return true
}

type ansiState struct {
	reserved  map[string]bool
	generated map[uint64]string
	fragments map[uint64]int
	style     unique.Handle[grid.Style]
	link      unique.Handle[grid.Hyperlink]
	noColor   bool
}

// Avoid indexing the full screen when no anonymous link needs rendering.
func hasDirtySpan(g *grid.Grid) bool {
	for y := 0; y < g.Rows; y++ {
		if !g.IsDirty(y) && !g.IsDirty(g.ParagraphStart(y)) {
			continue
		}
		for _, cell := range g.Cells[y*g.Cols : (y+1)*g.Cols] {
			if valueOrZero(cell.Link).Span != 0 {
				return true
			}
		}
	}
	return false
}

// Retain generated IDs only for visible spans, including clean rows.
// A later write can turn a previously painted single-row link into a wrap.
func (r *Renderer) frameLinks(g *grid.Grid) ansiState {
	state := ansiState{noColor: r.NoColor, fragments: r.linkFragments}
	if len(r.fragmentIDs) == 0 && !hasDirtySpan(g) {
		return state
	}
	if r.linkReserved == nil {
		r.linkReserved = make(map[string]bool)
		r.linkFirst = make(map[uint64]int)
		r.linkWrapped = make(map[uint64]int)
	} else {
		clear(r.linkReserved)
		clear(r.linkFirst)
		clear(r.linkWrapped)
	}
	if r.linkNext == nil {
		r.linkNext = make(map[uint64]string)
	} else {
		clear(r.linkNext)
	}
	state.reserved = r.linkReserved
	state.generated = r.linkNext
	for i, cell := range g.Cells {
		lk := valueOrZero(cell.Link)
		if lk.ID != "" {
			state.reserved[lk.ID] = true
		}
		if lk.Span == 0 {
			continue
		}
		y := i / g.Cols
		if firstY, seen := r.linkFirst[lk.Span]; !seen {
			r.linkFirst[lk.Span] = y
		} else if y != firstY {
			r.linkWrapped[lk.Span] = y
		}
	}
	for span, firstY := range r.linkFirst {
		old := r.fragmentIDs[span]
		if old != "" && !state.reserved[old] {
			state.generated[span] = old
			continue
		}
		wrapY, wrapped := r.linkWrapped[span]
		if old != "" || wrapped {
			state.fragmentID(span)
			endY := firstY
			if wrapped && wrapY > endY {
				endY = wrapY
			}
			for y := firstY; y <= endY; y++ {
				g.MarkDirty(y)
			}
		}
	}
	return state
}

func (state *ansiState) fragmentID(span uint64) string {
	if id := state.generated[span]; id != "" {
		return id
	}
	if state.generated == nil {
		state.generated = make(map[uint64]string)
	}
	base := "b" + strconv.FormatUint(span, 36)
	id := base
	for n := 1; state.reserved[id]; n++ {
		id = base + "-" + strconv.Itoa(n)
	}
	state.generated[span] = id
	return id
}

func (state *ansiState) appendRune(dst []byte, row []grid.Cell, cols []int, src int, ch rune) []byte {
	if src >= 0 && src < len(cols) && cols[src] >= 0 && cols[src] < len(row) {
		cell := row[cols[src]]
		if !state.noColor && cell.Style != state.style {
			dst = appendSGR(dst, valueOrZero(cell.Style))
			state.style = cell.Style
		}
		if cell.Link != state.link {
			lk := valueOrZero(cell.Link)
			if lk.Span != 0 && (state.generated[lk.Span] != "" || state.fragments[lk.Span] > 0) {
				lk.ID = state.fragmentID(lk.Span)
			}
			dst = appendOSC8(dst, lk)
			state.link = cell.Link
		}
	}
	return utf8.AppendRune(dst, ch)
}

func isExpandedAlef(ch rune) bool {
	return ch == 'آ' || ch == 'أ' || ch == 'إ' || ch == 'ا'
}

func (r *Renderer) appendVisualRow(dst []byte, row []grid.Cell, state *ansiState, dir bidi.ParagraphDir) []byte {
	r.unshapeBuf = shaper.UnshapePresentationForms(r.sanBuf, r.unshapeBuf)
	// Each lam-alef presentation form expands into two runes from one cell.
	if extra := len(r.unshapeBuf) - len(r.sanBuf); extra > 0 {
		r.columns = slices.Grow(r.columns, extra)[:len(r.columns)+extra]
		// Shift sources right so we can follow the unshaper's output in place.
		src := r.columns[extra:]
		copy(src, r.columns)
		for i, j := 0, 0; i < len(src); i, j = i+1, j+1 {
			col := src[i]
			r.columns[j] = col
			if r.sanBuf[i] < 0xfef5 || r.sanBuf[i] > 0xfefc {
				continue
			}
			// Transparent marks retain their own cells before the expanded Alef.
			j++
			for !isExpandedAlef(r.unshapeBuf[j]) {
				i++
				r.columns[j] = src[i]
				j++
			}
			r.columns[j] = col
		}
	}
	var budget bidi.IsolateBudget
	r.applyVisualIsolates(&budget)
	vis, glyphs := r.shapeVisualGutter(dir, &budget)
	order := r.bidiScr.VisualOrder()
	state.countFragments(row, r.columns, vis, glyphs, order)
	for vIdx, ch := range vis {
		if !isDirectionControl(ch) {
			dst = state.appendRune(dst, row, r.columns, visualSource(vIdx, glyphs, order), ch)
		}
	}
	dst = state.endRow(dst)
	clear(state.fragments)
	r.linkFragments = state.fragments
	return dst
}

// applyVisualIsolates wraps inline LTR technical tokens (ISO dates, paths, URLs,
// flags) in LRI...PDI on the visual ANSI path while keeping r.columns aligned.
func (r *Renderer) applyVisualIsolates(budget *bidi.IsolateBudget) {
	if len(r.unshapeBuf) == 0 {
		return
	}
	g := bidi.GutterLength(r.unshapeBuf)
	if !hasTokenHint(r.unshapeBuf[g:]) {
		return
	}
	tail := string(r.unshapeBuf[g:])
	iso := isolate.PreIsolateLimit(tail, budget.Remaining())
	if iso == tail {
		return
	}
	isoRunes := []rune(iso)
	newBuf := make([]rune, 0, g+len(isoRunes))
	newCols := make([]int, 0, g+len(isoRunes))
	newBuf = append(newBuf, r.unshapeBuf[:g]...)
	newCols = append(newCols, r.columns[:g]...)
	src := g
	for _, ch := range isoRunes {
		newBuf = append(newBuf, ch)
		if src < len(r.unshapeBuf) && r.unshapeBuf[src] == ch {
			newCols = append(newCols, r.columns[src])
			src++
		} else {
			newCols = append(newCols, -1)
		}
	}
	r.unshapeBuf = newBuf
	r.columns = newCols
}

// hasTokenHint performs a zero-allocation scan for characters that can start
// or compose an isolatable token (backtick, path, URL, CLI flag, ISO date).
func hasTokenHint(runes []rune) bool {
	for _, ch := range runes {
		switch ch {
		case '`', '/', '\\', ':', '-':
			return true
		}
	}
	return false
}

func (state *ansiState) endRow(dst []byte) []byte {
	if valueOrZero(state.link).URI != "" {
		dst = appendOSC8(dst, grid.Hyperlink{})
		state.link = unique.Handle[grid.Hyperlink]{}
	}
	if state.style != (unique.Handle[grid.Style]{}) {
		dst = append(dst, "\x1b[0m"...)
		state.style = unique.Handle[grid.Style]{}
	}
	return dst
}

func visualSource(i int, glyphs []shaper.ShapedGlyph, order []int) int {
	if i < len(order) && order[i] >= 0 && order[i] < len(glyphs) {
		return int(glyphs[order[i]].SourceIdx)
	}
	return i
}

// Count additional visual fragments relative to logical runs. A gap
// already present in the source (e.g. a tab) does not require an ID.
func (state *ansiState) countFragments(row []grid.Cell, cols []int, vis []rune, glyphs []shaper.ShapedGlyph, order []int) {
	var last uint64
	for _, col := range cols {
		if col < 0 || col >= len(row) {
			continue
		}
		span := valueOrZero(row[col].Link).Span
		if span != 0 && span != last {
			if state.fragments == nil {
				state.fragments = make(map[uint64]int)
			}
			state.fragments[span]--
		}
		last = span
	}
	if len(state.fragments) == 0 {
		return
	}
	last = 0
	for i, ch := range vis {
		if isDirectionControl(ch) {
			continue
		}
		src := visualSource(i, glyphs, order)
		if src < 0 || src >= len(cols) || cols[src] < 0 || cols[src] >= len(row) {
			continue
		}
		span := valueOrZero(row[cols[src]].Link).Span
		if span != 0 && span != last {
			state.fragments[span]++
		}
		last = span
	}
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
	dst = appendColor(dst, st.FG, 30)
	dst = appendColor(dst, st.BG, 40)
	return append(dst, 'm')
}

// SGR uses bases 30 and 40 for foreground and background colors.
func appendColor(dst []byte, color uint32, base int64) []byte {
	switch color >> 24 {
	case 1:
		index := int64(color & 0xff)
		if index >= 8 {
			base += 60
			index -= 8
		}
		dst = append(dst, ';')
		dst = strconv.AppendInt(dst, base+index, 10)
	case 2, 3:
		dst = append(dst, ';')
		dst = strconv.AppendInt(dst, base+8, 10)
		if color>>24 == 2 {
			dst = append(dst, ";5;"...)
		} else {
			dst = append(dst, ";2;"...)
			dst = strconv.AppendInt(dst, int64((color>>16)&0xff), 10)
			dst = append(dst, ';')
			dst = strconv.AppendInt(dst, int64((color>>8)&0xff), 10)
			dst = append(dst, ';')
		}
		dst = strconv.AppendInt(dst, int64(color&0xff), 10)
	}
	return dst
}

func appendOSC8(dst []byte, lk grid.Hyperlink) []byte {
	if !security.ValidateOSC8URI(lk.URI) || !security.ValidateOSC8ID(lk.ID) {
		lk = grid.Hyperlink{}
	}
	dst = append(dst, "\x1b]8;"...)
	if lk.ID != "" {
		dst = append(dst, "id="...)
		dst = append(dst, lk.ID...)
	}
	dst = append(dst, ';')
	dst = append(dst, lk.URI...)
	return append(dst, "\x1b\\"...)
}

func nextFence(current rune, r []rune) rune {
	i := 0
	for i < len(r) && (r[i] == ' ' || r[i] == '\t') {
		i++
	}
	if i+2 >= len(r) || (r[i] != '`' && r[i] != '~') || r[i+1] != r[i] || r[i+2] != r[i] {
		return current
	}
	if current == r[i] {
		return 0
	}
	if current == 0 {
		return r[i]
	}
	return current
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

// Repaint unchanged rows when an earlier edit changes their fence membership.
func (r *Renderer) updateFenceRows(g *grid.Grid) {
	sameSize := len(r.fenceRows) == g.Rows
	if !sameSize {
		r.fenceRows = make([]bool, g.Rows)
	}
	var fence rune
	for y := 0; y < g.Rows; y++ {
		fence = r.cleanRowFence(g, y, fence)
		inside := fence != 0
		if sameSize && r.fenceRows[y] != inside {
			g.MarkDirty(y)
		}
		r.fenceRows[y] = inside
	}
}
