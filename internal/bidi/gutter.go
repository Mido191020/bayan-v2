package bidi

// Opt-in log-gutter reorder barrier (UTS #55 product rule, r0275).
//
// ReorderLogicalToVisual is a pure UAX #9 implementation. Console/log renderers
// that want a leading "[api-1] ", "12:00:00 ", or "service-1 | " gutter pinned
// to the visual left opt in by calling ReorderLineWithGutter / ReorderWithGutter.

const maxGutterRunes = 64

// GutterLength returns the number of leading runes in line that form a
// conservative LTR log gutter, or 0 when none is recognized.
func GutterLength(line []rune) int {
	for _, r := range line {
		if r == 0x1b {
			return 0
		}
	}
	limit := min(len(line), maxGutterRunes)
	n := 0
	for n < limit && (line[n] == '\t' || (line[n] >= 0x20 && line[n] <= 0x7e)) {
		n++
	}
	if n < 3 || n == limit {
		return 0
	}
	end := n
	for end > 0 && (line[end-1] == ' ' || line[end-1] == '\t') {
		end--
	}
	if end == 0 || end == n || !gutterCore(line[:end]) {
		return 0
	}
	return n
}

func gutterCore(core []rune) bool {
	switch core[len(core)-1] {
	case ']', '|', ':':
		return true
	}
	hasColon := false
	for _, r := range core {
		switch {
		case r >= '0' && r <= '9':
		case r == ':':
			hasColon = true
		default:
			return false
		}
	}
	return hasColon
}

// ReorderLineWithGutter reorders logical into visual order while keeping a
// leading LTR log gutter pinned to the visual left.
func ReorderLineWithGutter(logical []rune, dir ParagraphDir, scr *Scratch) ([]rune, uint8) {
	var budget IsolateBudget
	return budget.ReorderWithGutter(logical, dir, scr)
}

// ReorderWithGutter is ReorderLineWithGutter sharing b's isolate budget.
func (b *IsolateBudget) ReorderWithGutter(logical []rune, dir ParagraphDir, scr *Scratch) ([]rune, uint8) {
	if scr == nil {
		scr = &Scratch{}
	}
	g := GutterLength(logical)
	if g == 0 {
		return b.Reorder(logical, dir, scr)
	}
	body, lvl := b.Reorder(logical[g:], dir, scr)
	bodyOrder := scr.order
	n := g + len(bodyOrder)
	order := make([]int, n)
	for i := 0; i < g; i++ {
		order[i] = i
	}
	for i, idx := range bodyOrder {
		order[g+i] = g + idx
	}
	scr.order = order
	out := make([]rune, n)
	copy(out, logical[:g])
	copy(out[g:], body)
	return out, lvl
}
