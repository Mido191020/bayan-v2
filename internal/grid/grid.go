package grid

import (
	"unicode"
	"unique"

	"github.com/Mido191020/bayan-v2/internal/security"
)

// Style represents cell SGR attributes (interned via unique.Handle).
type Style struct {
	FG    uint32
	BG    uint32
	Attrs uint16
	_     [2]byte
}

// Hyperlink represents an OSC 8 hyperlink (interned via unique.Handle).
type Hyperlink struct {
	URI  string
	ID   string
	Span uint64 // Parser-local serial for anonymous OSC 8 spans.
}

// Cell is 24 bytes (pointer-first, zero padding).
type Cell struct {
	Style unique.Handle[Style]
	Link  unique.Handle[Hyperlink]
	Rune  rune
	Width uint8
	Flags uint8
	_     [2]byte
}

// Keep marks outside the 24-byte cell. Only rows with marks allocate a map.
type rowMarks map[int][]rune

const leadingControls = -1 // Row prefix, before the first cell.

// Grid represents the terminal screen buffer, scrollback ring, and cursor state.
type Grid struct {
	Cells           []Cell
	marks, altMarks []rowMarks
	wraps, altWraps []uint8
	Scrollback      [][]Cell
	scrollMarks     []rowMarks
	scrollLinkBytes []int
	AltCells        []Cell
	DirtyRows       []uint64
	eraseStyle      unique.Handle[Style]
	Cols            int
	Rows            int
	CursorX         int
	CursorY         int
	TopMargin       int
	BotMargin       int
	LeftMargin      int
	RightMargin     int
	MaxScroll       int
	SavedX          int
	SavedY          int
	ScrollbackBytes int
	PendingWrap     bool
	AltActive       bool
	CloseLink       bool // RIS requires an explicit OSC 8 close even with an empty screen.
}

const (
	MaxScrollbackBytes     = 64 * 1024 * 1024
	MaxScrollbackLineBytes = 64 * 1024
	hyperlinkOverhead      = 48
)

// MarkDirty marks row as dirty in the DirtyRows bitset.
func (g *Grid) MarkDirty(row int) {
	if row < 0 || row >= g.Rows {
		return
	}
	word := row / 64
	if word >= len(g.DirtyRows) {
		return
	}
	g.DirtyRows[word] |= 1 << (uint(row) % 64)
}

// IsDirty reports whether row is marked dirty.
func (g *Grid) IsDirty(row int) bool {
	if row < 0 || row >= g.Rows {
		return false
	}
	word := row / 64
	if word >= len(g.DirtyRows) {
		return false
	}
	return (g.DirtyRows[word] & (1 << (uint(row) % 64))) != 0
}

// ClearDirty resets all dirty row bits.
func (g *Grid) ClearDirty() {
	for i := range g.DirtyRows {
		g.DirtyRows[i] = 0
	}
}

// New creates a Grid with the given dimensions.
func New(cols, rows int) *Grid {
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	return &Grid{
		Cols:        cols,
		Rows:        rows,
		TopMargin:   0,
		BotMargin:   rows - 1,
		LeftMargin:  0,
		RightMargin: cols - 1,
		Cells:       make([]Cell, cols*rows),
		MaxScroll:   10000,
		marks:       make([]rowMarks, rows),
		wraps:       make([]uint8, rows),
		DirtyRows:   make([]uint64, (rows+63)/64),
	}
}

// PutRune writes a rune at the current cursor position, handling pendingWrap (xenl).
func (g *Grid) PutRune(r rune, w uint8, st unique.Handle[Style], lk unique.Handle[Hyperlink]) {
	if w == 0 {
		g.attachMark(r)
		return
	}
	if g.PendingWrap {
		g.softWrap()
	}
	if g.CursorX >= g.Cols {
		g.CursorX = g.Cols - 1
	}
	if g.CursorY >= g.Rows {
		g.CursorY = g.Rows - 1
	}
	if w == 2 {
		if g.Cols == 1 {
			w = 1
		} else if g.CursorX == g.Cols-1 {
			idx := g.CursorY*g.Cols + g.CursorX
			if g.Cells[idx].Rune == 0 && g.Cells[idx].Width == 0 && g.CursorX > 0 && g.Cells[idx-1].Width == 2 {
				delete(g.marks[g.CursorY], g.CursorX-1)
				g.Cells[idx-1] = Cell{}
			}
			delete(g.marks[g.CursorY], g.CursorX)
			g.Cells[idx] = Cell{}
			g.MarkDirty(g.CursorY)
			g.softWrap()
		}
	}
	idx := g.CursorY*g.Cols + g.CursorX
	marks := g.marks[g.CursorY]
	delete(marks, g.CursorX)
	// V5: clear orphan half of wide cell if overwriting lead or spacer
	if g.Cells[idx].Width == 2 && g.CursorX+1 < g.Cols {
		g.Cells[idx+1] = Cell{}
	} else if g.Cells[idx].Rune == 0 && g.Cells[idx].Width == 0 && g.CursorX > 0 && g.Cells[idx-1].Width == 2 {
		delete(marks, g.CursorX-1)
		g.Cells[idx-1] = Cell{}
	}
	g.Cells[idx] = Cell{
		Style: st,
		Link:  lk,
		Rune:  r,
		Width: w,
	}
	if w == 2 && g.CursorX+1 < g.Cols {
		delete(marks, g.CursorX+1)
		g.Cells[idx+1] = Cell{Style: st, Link: lk}
	}
	g.MarkDirty(g.CursorY)
	step := int(w)

	if g.CursorX+step >= g.Cols {
		g.PendingWrap = true
	} else {
		g.CursorX += step
	}
}

func (g *Grid) attachMark(r rune) {
	// Pending wrap leaves the cursor on the lead cell, even for a wide glyph.
	x, y := g.CursorX, g.CursorY
	if !g.PendingWrap {
		x--
	}
	if x < leadingControls || x >= g.Cols || y < 0 || y >= g.Rows {
		return
	}
	row := g.Cells[y*g.Cols : (y+1)*g.Cols]
	if x > 0 && row[x].Rune == 0 && row[x-1].Width == 2 {
		x--
	}
	if x == leadingControls {
		if !unicode.Is(unicode.Bidi_Control, r) && r != '\uFEFF' {
			return
		}
	} else if row[x].Rune == 0 {
		return
	}
	if len(g.marks[y][x]) >= security.MaxCombining {
		return
	}
	if g.marks[y] == nil {
		g.marks[y] = make(rowMarks)
	}
	g.marks[y][x] = append(g.marks[y][x], r)
	g.MarkDirty(y)
}

func (g *Grid) lineFeed() {
	if g.CursorY >= g.BotMargin {
		g.ScrollUp(1)
	} else {
		g.CursorY++
	}
}

// NewLine advances to the next line (LF).
func (g *Grid) NewLine() {
	g.PendingWrap = false
	g.lineFeed()
	g.breakWrap(g.CursorY)
}

// CarriageReturn moves cursor to LeftMargin (CR).
func (g *Grid) CarriageReturn() {
	g.PendingWrap = false
	g.CursorX = g.LeftMargin
}

// InsertLines shifts the cursor row and its marks down inside the scrolling region.
func (g *Grid) InsertLines(n int) {
	top, end := g.CursorY, min(g.Rows, g.BotMargin+1)
	if top < g.TopMargin || top >= end || n <= 0 {
		return
	}
	n = min(n, end-top)
	copy(g.Cells[(top+n)*g.Cols:end*g.Cols], g.Cells[top*g.Cols:end*g.Cols])
	clear(g.Cells[top*g.Cols : (top+n)*g.Cols])
	copy(g.wraps[top+n:end], g.wraps[top:end])
	clear(g.wraps[top : top+n])
	if top+n < end {
		g.breakWrap(top + n)
	}
	copy(g.marks[top+n:end], g.marks[top:end])
	clear(g.marks[top : top+n])
	for r := top; r < end; r++ {
		g.MarkDirty(r)
	}
}

func (m rowMarks) bytes() int {
	size := 0
	for _, marks := range m {
		size += 4 * len(marks)
	}
	return size
}

// ScrollUp scrolls the active margin region up by n lines, saving evicted top lines to Scrollback.
// Enforces GHSA-w9q4-5jvv-mcv4 cursor-eviction isolation by clamping cursor within bounds.
func (g *Grid) ScrollUp(n int) {
	if n <= 0 {
		return
	}
	top := g.TopMargin
	bot := g.BotMargin
	if top < 0 {
		top = 0
	}
	if bot >= g.Rows {
		bot = g.Rows - 1
	}
	for k := 0; k < n; k++ {
		if !g.AltActive && top == 0 {
			g.saveTopRow()
		}
		copy(g.wraps[top:bot], g.wraps[top+1:bot+1])
		g.wraps[bot] = 0
		if g.wraps[top] > 0 {
			g.breakWrap(top)
		}
		copy(g.marks[top:bot], g.marks[top+1:bot+1])
		g.marks[bot] = nil
		copy(g.Cells[top*g.Cols:bot*g.Cols], g.Cells[(top+1)*g.Cols:(bot+1)*g.Cols])
		for r := top; r < bot; r++ {
			g.MarkDirty(r)
		}
		clear(g.Cells[bot*g.Cols : (bot+1)*g.Cols])
		g.MarkDirty(bot)
	}
	// GHSA-w9q4-5jvv-mcv4: clamp cursor
	if g.CursorY < 0 {
		g.CursorY = 0
	}
	if g.CursorY >= g.Rows {
		g.CursorY = g.Rows - 1
	}
	if g.CursorX < 0 {
		g.CursorX = 0
	}
	if g.CursorX >= g.Cols {
		g.CursorX = g.Cols - 1
	}
}

// accountRowLinks counts distinct OSC 8 hyperlink bytes (URI + ID + overhead)
// in row and clears links that would push rowBytes past MaxScrollbackLineBytes.
func accountRowLinks(row []Cell, baseBytes int) int {
	var zero unique.Handle[Hyperlink]
	emptyLink := unique.Make(Hyperlink{})
	var seen map[unique.Handle[Hyperlink]]struct{}
	linkBytes := 0
	for i := range row {
		h := row[i].Link
		if h == zero || h == emptyLink {
			continue
		}
		if seen == nil {
			seen = make(map[unique.Handle[Hyperlink]]struct{})
		}
		if _, ok := seen[h]; ok {
			continue
		}
		link := h.Value()
		if link.URI == "" && link.ID == "" {
			continue
		}
		cost := len(link.URI) + len(link.ID) + hyperlinkOverhead
		if baseBytes+linkBytes+cost > MaxScrollbackLineBytes {
			row[i].Link = emptyLink
			continue
		}
		seen[h] = struct{}{}
		linkBytes += cost
	}
	return linkBytes
}

func (g *Grid) saveTopRow() {
	if g.MaxScroll <= 0 {
		return
	}
	const cellSize = 24
	size := min(g.Cols, MaxScrollbackLineBytes/cellSize)
	var rowCopy []Cell
	marks := g.marks[0]
	for x := range marks {
		if x >= size {
			delete(marks, x)
		}
	}
	rowBytes := size*cellSize + marks.bytes()
	for rowBytes > MaxScrollbackLineBytes {
		x := size - 1
		rowBytes -= cellSize + 4*len(marks[x])
		delete(marks, x)
		size = x
	}
	rowCopy = make([]Cell, size)
	copy(rowCopy, g.Cells[:size])
	linkBytes := accountRowLinks(rowCopy, rowBytes)
	rowBytes += linkBytes
	for len(g.Scrollback) > 0 && (len(g.Scrollback) >= g.MaxScroll || g.ScrollbackBytes+rowBytes > MaxScrollbackBytes) {
		g.ScrollbackBytes -= len(g.Scrollback[0])*cellSize + g.scrollMarks[0].bytes() + g.scrollLinkBytes[0]
		g.scrollMarks[0] = nil
		g.scrollMarks = g.scrollMarks[1:]
		g.scrollLinkBytes = g.scrollLinkBytes[1:]
		if g.ScrollbackBytes < 0 {
			g.ScrollbackBytes = 0
		}
		g.Scrollback[0] = nil
		g.Scrollback = g.Scrollback[1:]
	}
	g.Scrollback = append(g.Scrollback, rowCopy)
	g.scrollMarks = append(g.scrollMarks, marks)
	g.scrollLinkBytes = append(g.scrollLinkBytes, linkBytes)
	g.ScrollbackBytes += rowBytes
}

// EnterAltScreen switches to the alternate screen buffer (DECSET 1049).
func (g *Grid) EnterAltScreen() {
	if g.AltActive {
		return
	}
	g.SavedX = g.CursorX
	g.SavedY = g.CursorY
	g.altWraps, g.wraps = g.wraps, make([]uint8, g.Rows)
	g.altMarks, g.marks = g.marks, make([]rowMarks, g.Rows)
	g.AltCells = make([]Cell, len(g.Cells))
	copy(g.AltCells, g.Cells)
	for i := range g.Cells {
		g.Cells[i] = Cell{}
	}
	g.CursorX = 0
	g.CursorY = 0
	g.PendingWrap = false
	g.AltActive = true
	for r := 0; r < g.Rows; r++ {
		g.MarkDirty(r)
	}
}

// ExitAltScreen restores the primary screen buffer (DECRST 1049).
func (g *Grid) ExitAltScreen() {
	if !g.AltActive {
		return
	}
	if len(g.AltCells) == len(g.Cells) {
		copy(g.Cells, g.AltCells)
		g.marks = g.altMarks
		g.wraps = g.altWraps
	}
	g.AltCells = nil
	g.altMarks = nil
	g.altWraps = nil
	g.CursorX = g.SavedX
	g.CursorY = g.SavedY
	g.PendingWrap = false
	g.AltActive = false
	for r := 0; r < g.Rows; r++ {
		g.MarkDirty(r)
	}
}

// Resize resizes the grid to (cols, rows), preserving overlapping content.
func (g *Grid) Resize(cols, rows int) {
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	resizeScreen := func(cells []Cell, marks []rowMarks) ([]Cell, []rowMarks) {
		newCells := make([]Cell, cols*rows)
		newMarks := make([]rowMarks, rows)
		copy(newMarks, marks)
		copyCols := min(cols, g.Cols)
		for r := 0; r < min(rows, g.Rows); r++ {
			copy(newCells[r*cols:r*cols+copyCols], cells[r*g.Cols:r*g.Cols+copyCols])
			if copyCols > 0 && newCells[r*cols+copyCols-1].Width == 2 {
				newCells[r*cols+copyCols-1] = Cell{}
				delete(newMarks[r], copyCols-1)
			}
			for x := range newMarks[r] {
				if x >= cols {
					delete(newMarks[r], x)
				}
			}
		}
		return newCells, newMarks
	}
	g.wraps = make([]uint8, rows)
	g.Cells, g.marks = resizeScreen(g.Cells, g.marks)
	if g.AltActive {
		g.altWraps = make([]uint8, rows)
		g.AltCells, g.altMarks = resizeScreen(g.AltCells, g.altMarks)
		g.SavedX = min(g.SavedX, cols-1)
		g.SavedY = min(g.SavedY, rows-1)
	}
	g.Cols = cols
	g.Rows = rows
	g.TopMargin = 0
	g.BotMargin = rows - 1
	g.LeftMargin = 0
	g.RightMargin = cols - 1
	g.DirtyRows = make([]uint64, (rows+63)/64)
	for r := 0; r < rows; r++ {
		g.MarkDirty(r)
	}
	if g.CursorX >= cols {
		g.CursorX = cols - 1
	}
	if g.CursorY >= rows {
		g.CursorY = rows - 1
	}
	g.PendingWrap = false
}

// SetEraseBG updates the cached BCE background-only style used by EL/ED/ECH.
func (g *Grid) SetEraseBG(bg uint32) {
	if bg == 0 {
		g.eraseStyle = unique.Handle[Style]{}
		return
	}
	g.eraseStyle = unique.Make(Style{BG: bg})
}

func (g *Grid) blankCell() Cell {
	var zero unique.Handle[Style]
	if g.eraseStyle == zero {
		return Cell{}
	}
	return Cell{Style: g.eraseStyle}
}

// EraseChars implements CSI n X (ECH): erases n cells starting at CursorX
// with the active BCE background without moving the cursor.
func (g *Grid) EraseChars(n int) {
	if n <= 0 || g.CursorY < 0 || g.CursorY >= g.Rows || g.CursorX < 0 || g.CursorX >= g.Cols {
		return
	}
	row := g.Cells[g.CursorY*g.Cols : (g.CursorY+1)*g.Cols]
	end := min(g.Cols, g.CursorX+n)
	blank := g.blankCell()
	if g.CursorX > 0 && row[g.CursorX].Rune == 0 && row[g.CursorX].Width == 0 && row[g.CursorX-1].Width == 2 {
		delete(g.marks[g.CursorY], g.CursorX-1)
		row[g.CursorX-1] = blank
	}
	if end < g.Cols && row[end-1].Width == 2 {
		delete(g.marks[g.CursorY], end)
		row[end] = blank
	}
	for x := g.CursorX; x < end; x++ {
		delete(g.marks[g.CursorY], x)
		row[x] = blank
	}
	g.MarkDirty(g.CursorY)
}

// InsertRune writes a rune in IRM (insert mode), shifting existing cells on
// the active row right by w columns up to RightMargin before placing the rune.
func (g *Grid) InsertRune(r rune, w uint8, st unique.Handle[Style], lk unique.Handle[Hyperlink]) {
	if w == 0 {
		g.attachMark(r)
		return
	}
	if g.PendingWrap {
		g.softWrap()
	}
	g.CursorX = min(g.CursorX, g.Cols-1)
	g.CursorY = min(g.CursorY, g.Rows-1)
	if right := min(g.RightMargin, g.Cols-1); g.CursorX <= right {
		g.shiftRowRight(int(w), right)
	}
	g.PutRune(r, w, st, lk)
}

func (g *Grid) shiftRowRight(shift, right int) {
	row := g.Cells[g.CursorY*g.Cols : (g.CursorY+1)*g.Cols]
	marks := g.marks[g.CursorY]
	if g.CursorX > 0 && row[g.CursorX].Rune == 0 && row[g.CursorX].Width == 0 && row[g.CursorX-1].Width == 2 {
		delete(marks, g.CursorX-1)
		row[g.CursorX-1] = Cell{}
	}
	for x := right; x >= g.CursorX; x-- {
		dst := x + shift
		if dst <= right {
			row[dst] = row[x]
			moveMark(marks, x, dst)
		} else {
			delete(marks, x)
		}
	}
	if row[right].Width == 2 {
		row[right] = Cell{}
		delete(marks, right)
	}
	for x := g.CursorX; x < min(g.CursorX+shift, right+1); x++ {
		row[x] = Cell{}
		delete(marks, x)
	}
}

func moveMark(marks rowMarks, src, dst int) {
	if marks == nil {
		return
	}
	if m, ok := marks[src]; ok {
		marks[dst] = m
	} else {
		delete(marks, dst)
	}
}

// EraseInDisplay implements CSI J (ED).
func (g *Grid) EraseInDisplay(mode int) {
	blank := g.blankCell()
	switch mode {
	case 0:
		g.EraseInLine(0)
		for r := g.CursorY + 1; r < g.Rows; r++ {
			g.breakWrap(r)
			g.marks[r] = nil
			row := g.Cells[r*g.Cols : (r+1)*g.Cols]
			for i := range row {
				row[i] = blank
			}
			g.MarkDirty(r)
		}
	case 1:
		for r := 0; r < g.CursorY; r++ {
			g.breakWrap(r)
			g.marks[r] = nil
			row := g.Cells[r*g.Cols : (r+1)*g.Cols]
			for i := range row {
				row[i] = blank
			}
			g.MarkDirty(r)
		}
		g.EraseInLine(1)
	case 2, 3:
		clear(g.wraps)
		clear(g.marks)
		for i := range g.Cells {
			g.Cells[i] = blank
		}
		for r := 0; r < g.Rows; r++ {
			g.MarkDirty(r)
		}
		if mode == 3 {
			g.scrollMarks = nil
			g.scrollLinkBytes = nil
			clear(g.Scrollback)
			g.Scrollback = g.Scrollback[:0]
			g.ScrollbackBytes = 0
		}
	}
}

// EraseInLine implements CSI K (EL).
func (g *Grid) EraseInLine(mode int) {
	if g.CursorY < 0 || g.CursorY >= g.Rows {
		return
	}
	row := g.Cells[g.CursorY*g.Cols : (g.CursorY+1)*g.Cols]
	blank := g.blankCell()
	if mode == 1 || mode == 2 || (mode == 0 && g.CursorX == 0) {
		g.breakWrap(g.CursorY)
		delete(g.marks[g.CursorY], leadingControls)
	}
	switch mode {
	case 0:
		if g.CursorX > 0 && g.CursorY+1 < g.Rows {
			g.breakWrap(g.CursorY + 1)
		}
		if g.CursorX > 0 && g.CursorX < g.Cols && row[g.CursorX].Rune == 0 && row[g.CursorX].Width == 0 && row[g.CursorX-1].Width == 2 {
			delete(g.marks[g.CursorY], g.CursorX-1)
			row[g.CursorX-1] = Cell{}
		}
		for x := g.CursorX; x < g.Cols; x++ {
			delete(g.marks[g.CursorY], x)
			row[x] = blank
		}
	case 1:
		if g.CursorX >= 0 && g.CursorX+1 < g.Cols && row[g.CursorX].Width == 2 {
			delete(g.marks[g.CursorY], g.CursorX+1)
			row[g.CursorX+1] = Cell{}
		}
		for x := 0; x <= g.CursorX && x < g.Cols; x++ {
			delete(g.marks[g.CursorY], x)
			row[x] = blank
		}
	case 2:
		for x := range row {
			delete(g.marks[g.CursorY], x)
			row[x] = blank
		}
	}
	g.MarkDirty(g.CursorY)
}

// Reset resets the grid to its initial empty state (RIS).
func (g *Grid) Reset() {
	g.CloseLink = true
	g.eraseStyle = unique.Handle[Style]{}
	clear(g.wraps)
	clear(g.marks)
	g.AltActive = false
	g.AltCells = nil
	g.altMarks = nil
	g.altWraps = nil
	for i := range g.Cells {
		g.Cells[i] = Cell{}
	}
	g.CursorX = 0
	g.CursorY = 0
	g.SavedX = 0
	g.SavedY = 0
	g.PendingWrap = false
	g.TopMargin = 0
	g.BotMargin = g.Rows - 1
	g.LeftMargin = 0
	g.RightMargin = g.Cols - 1
	g.scrollMarks = nil
	g.scrollLinkBytes = nil
	clear(g.Scrollback)
	g.Scrollback = g.Scrollback[:0]
	g.ScrollbackBytes = 0
	for r := 0; r < g.Rows; r++ {
		g.MarkDirty(r)
	}
}

// RowRunes extracts the non-empty runes of row y into dst.
func (g *Grid) RowRunes(y int, dst []rune) []rune {
	dst, _ = g.RowRunesWithColumns(y, dst, nil)
	return dst
}

// RowRunesWithColumns records the source column of each rune when cols is non-nil.
func (g *Grid) RowRunesWithColumns(y int, dst []rune, cols []int) ([]rune, []int) {
	dst = dst[:0]
	cols = cols[:0]
	if y < 0 || y >= g.Rows {
		return dst, cols
	}
	row := g.Cells[y*g.Cols : (y+1)*g.Cols]
	dst = append(dst, g.marks[y][leadingControls]...)
	if cols != nil {
		for range dst {
			cols = append(cols, 0)
		}
	}
	for i := range trimEmptyCells(row) {
		r := row[i].Rune
		if r == 0 {
			if i > 0 && row[i-1].Width == 2 {
				continue // skip wide-cell spacer
			}
			r = ' '
		}
		dst = append(dst, r)
		dst = append(dst, g.marks[y][i]...)
		if cols != nil {
			for len(cols) < len(dst) {
				cols = append(cols, i)
			}
		}
	}
	return dst, cols
}

func trimEmptyCells(row []Cell) []Cell {
	for len(row) > 0 && row[len(row)-1].Rune == 0 {
		row = row[:len(row)-1]
	}
	return row
}
