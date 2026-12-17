package grid

// The sentinel means that the paragraph exceeded the limit. Keeping it
// saturated also bounds work after the beginning scrolls off screen.
const maximumBidiParagraphRows = 120

func (g *Grid) softWrap() {
	depth := g.wraps[g.CursorY]
	g.PendingWrap = false
	g.CursorX = g.LeftMargin
	g.lineFeed()
	if depth < maximumBidiParagraphRows {
		depth++
	}
	if g.wraps[g.CursorY] != depth {
		g.breakWrap(g.CursorY)
	}
	g.wraps[g.CursorY] = depth
	if depth != maximumBidiParagraphRows {
		return
	}
	// On the first overflow, repaint earlier visible continuations locally.
	for y := g.CursorY - 1; y >= g.TopMargin && g.wraps[y] == depth-1; y-- {
		g.wraps[y] = maximumBidiParagraphRows
		g.MarkDirty(y)
		depth--
		if depth == 1 {
			break
		}
	}
}

// ParagraphStart returns y itself for hard breaks, truncated paragraphs
// and paragraphs over the limit. It never reads scrollback.
func (g *Grid) ParagraphStart(y int) int {
	n := int(g.wraps[y])
	if n >= maximumBidiParagraphRows || n > y || g.wraps[y-n] != 0 {
		return y
	}
	for i := y; i > y-n; i-- {
		if g.wraps[i] != g.wraps[i-1]+1 {
			return y
		}
	}
	return y - n
}

// A hard break invalidates every continuation that inherited the old
// direction. A saturated paragraph is already rendered row by row.
func (g *Grid) breakWrap(y int) {
	depth := g.wraps[y]
	g.wraps[y] = 0
	if depth == 0 || depth == maximumBidiParagraphRows {
		return
	}
	g.MarkDirty(y)
	for y++; y < g.Rows && g.wraps[y] == depth+1 && g.wraps[y] < maximumBidiParagraphRows; y++ {
		depth++
		g.wraps[y] = 0
		g.MarkDirty(y)
	}
}
