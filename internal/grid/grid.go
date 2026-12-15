package grid

import (
	"unique"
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
	URI string
	ID  string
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

// Grid represents the terminal screen buffer, scrollback ring, and cursor state.
type Grid struct {
	Cols        int
	Rows        int
	CursorX     int
	CursorY     int
	PendingWrap bool
	TopMargin   int
	BotMargin   int
	LeftMargin  int
	RightMargin int
	Cells       []Cell
	Scrollback  [][]Cell
	MaxScroll   int
	AltActive   bool
	SavedX      int
	SavedY      int
	AltCells        []Cell
	DirtyRows       []uint64
	ScrollbackBytes int
}

const (
	MaxScrollbackBytes     = 64 * 1024 * 1024
	MaxScrollbackLineBytes = 64 * 1024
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
		DirtyRows:   make([]uint64, (rows+63)/64),
	}
}

// PutRune writes a rune at the current cursor position, handling pendingWrap (xenl).
func (g *Grid) PutRune(r rune, w uint8, st unique.Handle[Style], lk unique.Handle[Hyperlink]) {
	if g.PendingWrap {
		g.PendingWrap = false
		g.CursorX = g.LeftMargin
		g.lineFeed()
	}
	if g.CursorX >= g.Cols {
		g.CursorX = g.Cols - 1
	}
	if g.CursorY >= g.Rows {
		g.CursorY = g.Rows - 1
	}
	idx := g.CursorY*g.Cols + g.CursorX
	// V5: clear orphan half of wide cell if overwriting lead or spacer
	if g.Cells[idx].Width == 2 && g.CursorX+1 < g.Cols {
		g.Cells[idx+1] = Cell{}
	} else if g.Cells[idx].Rune == 0 && g.Cells[idx].Width == 0 && g.CursorX > 0 && g.Cells[idx-1].Width == 2 {
		g.Cells[idx-1] = Cell{}
	}
	g.Cells[idx] = Cell{
		Style: st,
		Link:  lk,
		Rune:  r,
		Width: w,
	}
	if w == 2 && g.CursorX+1 < g.Cols {
		g.Cells[idx+1] = Cell{Style: st, Link: lk}
	}
	g.MarkDirty(g.CursorY)
	step := int(w)
	if step < 1 {
		step = 1
	}
	if g.CursorX+step >= g.Cols {
		g.PendingWrap = true
	} else {
		g.CursorX += step
	}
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
}

// CarriageReturn moves cursor to LeftMargin (CR).
func (g *Grid) CarriageReturn() {
	g.PendingWrap = false
	g.CursorX = g.LeftMargin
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
			rowCopy := make([]Cell, g.Cols)
			copy(rowCopy, g.Cells[0:g.Cols])
			const cellSize = 24
			maxCells := MaxScrollbackLineBytes / cellSize
			if len(rowCopy) > maxCells {
				rowCopy = rowCopy[:maxCells]
			}
			rowBytes := len(rowCopy) * cellSize
			for len(g.Scrollback) > 0 && (len(g.Scrollback) >= g.MaxScroll || g.ScrollbackBytes+rowBytes > MaxScrollbackBytes) {
				g.ScrollbackBytes -= len(g.Scrollback[0]) * cellSize
				if g.ScrollbackBytes < 0 {
					g.ScrollbackBytes = 0
				}
				copy(g.Scrollback, g.Scrollback[1:])
				g.Scrollback = g.Scrollback[:len(g.Scrollback)-1]
			}
			g.Scrollback = append(g.Scrollback, rowCopy)
			g.ScrollbackBytes += rowBytes
		}
		for r := top; r < bot; r++ {
			copy(g.Cells[r*g.Cols:(r+1)*g.Cols], g.Cells[(r+1)*g.Cols:(r+2)*g.Cols])
			g.MarkDirty(r)
		}
		clearRow := g.Cells[bot*g.Cols : (bot+1)*g.Cols]
		for i := range clearRow {
			clearRow[i] = Cell{}
		}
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

// EnterAltScreen switches to the alternate screen buffer (DECSET 1049).
func (g *Grid) EnterAltScreen() {
	if g.AltActive {
		return
	}
	g.SavedX = g.CursorX
	g.SavedY = g.CursorY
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
	}
	g.AltCells = nil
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
	newCells := make([]Cell, cols*rows)
	copyRows := g.Rows
	if rows < copyRows {
		copyRows = rows
	}
	copyCols := g.Cols
	if cols < copyCols {
		copyCols = cols
	}
	for r := 0; r < copyRows; r++ {
		copy(newCells[r*cols:r*cols+copyCols], g.Cells[r*g.Cols:r*g.Cols+copyCols])
	}
	g.Cells = newCells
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

// EraseInDisplay implements CSI J (ED).
func (g *Grid) EraseInDisplay(mode int) {
	switch mode {
	case 0:
		g.EraseInLine(0)
		for r := g.CursorY + 1; r < g.Rows; r++ {
			row := g.Cells[r*g.Cols : (r+1)*g.Cols]
			for i := range row {
				row[i] = Cell{}
			}
			g.MarkDirty(r)
		}
	case 1:
		for r := 0; r < g.CursorY; r++ {
			row := g.Cells[r*g.Cols : (r+1)*g.Cols]
			for i := range row {
				row[i] = Cell{}
			}
			g.MarkDirty(r)
		}
		g.EraseInLine(1)
	case 2, 3:
		for i := range g.Cells {
			g.Cells[i] = Cell{}
		}
		for r := 0; r < g.Rows; r++ {
			g.MarkDirty(r)
		}
		if mode == 3 {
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
	switch mode {
	case 0:
		for x := g.CursorX; x < g.Cols; x++ {
			row[x] = Cell{}
		}
	case 1:
		for x := 0; x <= g.CursorX && x < g.Cols; x++ {
			row[x] = Cell{}
		}
	case 2:
		for x := range row {
			row[x] = Cell{}
		}
	}
	g.MarkDirty(g.CursorY)
}

// Reset resets the grid to its initial empty state (RIS).
func (g *Grid) Reset() {
	g.AltActive = false
	g.AltCells = nil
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
	g.Scrollback = g.Scrollback[:0]
	g.ScrollbackBytes = 0
	for r := 0; r < g.Rows; r++ {
		g.MarkDirty(r)
	}
}

// RowRunes extracts the non-empty runes of row y into dst.
func (g *Grid) RowRunes(y int, dst []rune) []rune {
	dst = dst[:0]
	if y < 0 || y >= g.Rows {
		return dst
	}
	row := g.Cells[y*g.Cols : (y+1)*g.Cols]
	lastNonZero := -1
	for i := len(row) - 1; i >= 0; i-- {
		if row[i].Rune != 0 {
			lastNonZero = i
			break
		}
	}
	for i := 0; i <= lastNonZero; i++ {
		r := row[i].Rune
		if r == 0 {
			if i > 0 && row[i-1].Width == 2 {
				continue // skip wide-cell spacer
			}
			r = ' '
		}
		dst = append(dst, r)
	}
	return dst
}
