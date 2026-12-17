package bidi

import (
	"encoding/binary"
	"slices"

	"github.com/Mido191020/bayan-v2/internal/ucd"
)

const (
	MaxDepth        = 125
	MaxBracketDepth = 63
)

// ParagraphDir specifies the base paragraph direction.
type ParagraphDir uint8

const (
	DirAuto ParagraphDir = iota
	DirLTR
	DirRTL
)

type overrideStatus uint8

const (
	overrideNone overrideStatus = iota
	overrideL
	overrideR
)

type statusEntry struct {
	level    uint8
	override overrideStatus
	isolate  bool
}

type bracketPair struct {
	openIdx  int
	closeIdx int
}

type bracketStackEntry struct {
	paired rune
	idx    int
}

// Scratch holds reusable buffers for zero-alloc BiDi reordering.
type Scratch struct {
	classes   []ucd.BidiClass
	origClass []ucd.BidiClass
	levels    []uint8
	order     []int
	visual    []rune
	runIdx    []int

	stack    [MaxDepth + 2]statusEntry
	bStack   [MaxBracketDepth]bracketStackEntry
	bPairs   []bracketPair
	isoMatch []int
	isoStack []int
}

// VisualOrder returns the visual-to-logical index mapping from the most recent reorder call.
// The slice belongs to Scratch. Treat it as read-only until the next call.
func (s *Scratch) VisualOrder() []int {
	return s.order
}

// IsASCIIBytes returns true if all bytes in b are < 0x80 using an 8-byte SWAR loop.
func IsASCIIBytes(b []byte) bool {
	i := 0
	for ; i+8 <= len(b); i += 8 {
		v := binary.LittleEndian.Uint64(b[i : i+8])
		if v&0x8080808080808080 != 0 {
			return false
		}
	}
	for ; i < len(b); i++ {
		if b[i] >= 0x80 {
			return false
		}
	}
	return true
}

// IsASCIIRunes returns true if all runes in r are < 0x80.
func IsASCIIRunes(r []rune) bool {
	for _, ch := range r {
		if uint32(ch) >= 0x80 {
			return false
		}
	}
	return true
}

func growSlice[T any](s []T, n int) []T {
	if cap(s) < n {
		return make([]T, n)
	}
	return s[:n]
}

// ReorderLogicalToVisual reorders logical runes into visual order using UAX #9.
// Returns (visualRunes, paraLevel).
func ReorderLogicalToVisual(logical []rune, dir ParagraphDir, scr *Scratch) ([]rune, uint8) {
	if scr == nil {
		scr = &Scratch{}
	}
	n := len(logical)
	if n == 0 || (dir != DirRTL && IsASCIIRunes(logical)) {
		order := growSlice(scr.order, n)
		for i := range order {
			order[i] = i
		}
		scr.order = order
		scr.visual = growSlice(scr.visual, n)
		copy(scr.visual, logical)
		return scr.visual, 0
	}

	scr.classes = growSlice(scr.classes, n)
	for i, r := range logical {
		scr.classes[i] = ucd.LookupBidi(r)
	}

	levels, order, paraLevel := reorderWithClasses(logical, scr.classes, dir, scr)
	// L3: restore clusters only within reversed logical spans.
	for start := 0; start < n; {
		end := start + 1
		for end < n && order[end] == order[end-1]-1 {
			end++
		}
		if end-start > 1 {
			preserveClusters(logical, order[start:end])
		}
		start = end
	}
	scr.visual = growSlice(scr.visual, n)
	for vIdx, lIdx := range order {
		ch := logical[lIdx]
		if levels[lIdx]%2 == 1 {
			if m, ok := ucd.LookupMirror(ch); ok {
				ch = m
			}
		}
		scr.visual[vIdx] = ch
	}
	return scr.visual, paraLevel
}

// ReorderClasses runs UAX #9 on a slice of BidiClass values (used by BidiTest.txt).
// Returns (levels, visualOrder, paraLevel).
func ReorderClasses(classes []ucd.BidiClass, dir ParagraphDir, scr *Scratch) ([]uint8, []int, uint8) {
	if scr == nil {
		scr = &Scratch{}
	}
	n := len(classes)
	if n == 0 {
		scr.order = scr.order[:0]
		scr.levels = scr.levels[:0]
		return scr.levels, scr.order, 0
	}
	scr.classes = growSlice(scr.classes, n)
	copy(scr.classes, classes)
	return reorderWithClasses(nil, scr.classes, dir, scr)
}

func reorderWithClasses(runes []rune, classes []ucd.BidiClass, dir ParagraphDir, scr *Scratch) ([]uint8, []int, uint8) {
	n := len(classes)
	scr.origClass = growSlice(scr.origClass, n)
	copy(scr.origClass, classes)
	scr.levels = growSlice(scr.levels, n)
	scr.order = growSlice(scr.order, n)

	// P2-P3: Determine paragraph embedding level (skipping isolate scopes).
	paraLevel := resolveParagraphLevel(classes, dir)

	// Match LRI/RLI/FSI with PDI for P2/P3 & X10.
	scr.isoMatch = growSlice(scr.isoMatch, n)
	for i := 0; i < n; i++ {
		scr.isoMatch[i] = -1
	}
	scr.isoStack = scr.isoStack[:0]
	for i, c := range classes {
		switch c {
		case ucd.BidiLRI, ucd.BidiRLI, ucd.BidiFSI:
			scr.isoStack = append(scr.isoStack, i)
		case ucd.BidiPDI:
			if len(scr.isoStack) > 0 {
				open := scr.isoStack[len(scr.isoStack)-1]
				scr.isoStack = scr.isoStack[:len(scr.isoStack)-1]
				scr.isoMatch[open] = i
				scr.isoMatch[i] = open
			}
		}
	}

	// X1-X8: Explicit levels and directions.
	sp := 0
	scr.stack[0] = statusEntry{level: paraLevel, override: overrideNone, isolate: false}
	overflowIsolate := 0
	overflowEmbedding := 0
	validIsolate := 0

	for i := 0; i < n; i++ {
		c := classes[i]
		cur := scr.stack[sp]
		switch c {
		case ucd.BidiRLE, ucd.BidiLRE, ucd.BidiRLO, ucd.BidiLRO:
			scr.levels[i] = cur.level
			isRTL := c == ucd.BidiRLE || c == ucd.BidiRLO
			var newLevel uint8
			if isRTL {
				newLevel = (cur.level + 1) | 1
			} else {
				newLevel = (cur.level + 2) &^ 1
			}
			if newLevel <= MaxDepth && overflowIsolate == 0 && overflowEmbedding == 0 {
				ov := overrideNone
				if c == ucd.BidiRLO {
					ov = overrideR
				} else if c == ucd.BidiLRO {
					ov = overrideL
				}
				sp++
				scr.stack[sp] = statusEntry{level: newLevel, override: ov, isolate: false}
			} else if overflowIsolate == 0 {
				overflowEmbedding++
			}
		case ucd.BidiRLI, ucd.BidiLRI, ucd.BidiFSI:
			if cur.override == overrideL {
				classes[i] = ucd.BidiL
			} else if cur.override == overrideR {
				classes[i] = ucd.BidiR
			}
			scr.levels[i] = cur.level
			isRTL := c == ucd.BidiRLI
			if c == ucd.BidiFSI {
				end := scr.isoMatch[i]
				if end < 0 {
					end = n
				}
				isRTL = resolveParagraphLevel(classes[i+1:end], DirAuto) == 1
			}
			var newLevel uint8
			if isRTL {
				newLevel = (cur.level + 1) | 1
			} else {
				newLevel = (cur.level + 2) &^ 1
			}
			if newLevel <= MaxDepth && overflowIsolate == 0 && overflowEmbedding == 0 {
				validIsolate++
				sp++
				scr.stack[sp] = statusEntry{level: newLevel, override: overrideNone, isolate: true}
			} else {
				overflowIsolate++
			}
		case ucd.BidiPDI:
			if overflowIsolate > 0 {
				overflowIsolate--
			} else if validIsolate > 0 {
				overflowEmbedding = 0
				for sp > 0 && !scr.stack[sp].isolate {
					sp--
				}
				if sp > 0 {
					sp--
				}
				validIsolate--
			}
			cur = scr.stack[sp]
			scr.levels[i] = cur.level
			if cur.override == overrideL {
				classes[i] = ucd.BidiL
			} else if cur.override == overrideR {
				classes[i] = ucd.BidiR
			}
		case ucd.BidiPDF:
			scr.levels[i] = cur.level
			if overflowIsolate == 0 {
				if overflowEmbedding > 0 {
					overflowEmbedding--
				} else if !cur.isolate && sp > 0 {
					sp--
				}
			}
		case ucd.BidiB:
			scr.levels[i] = paraLevel
		default:
			scr.levels[i] = cur.level
			if cur.override == overrideL && c != ucd.BidiBN {
				classes[i] = ucd.BidiL
			} else if cur.override == overrideR && c != ucd.BidiBN {
				classes[i] = ucd.BidiR
			}
		}
	}

	// X10: Process isolating run sequences (sos/eos, W1-W7, N0-N2, I1-I2).
	resolveRuns(runes, classes, scr.origClass, scr.levels, paraLevel, scr)

	// L1: Reset whitespace/separators at end of line and before B/S.
	for i := n - 1; i >= 0; i-- {
		oc := scr.origClass[i]
		if oc == ucd.BidiWS || oc == ucd.BidiFSI || oc == ucd.BidiLRI || oc == ucd.BidiRLI || oc == ucd.BidiPDI || isExplicitOrBN(oc) {
			scr.levels[i] = paraLevel
		} else {
			break
		}
	}
	for i := 0; i < n; i++ {
		if scr.origClass[i] == ucd.BidiB || scr.origClass[i] == ucd.BidiS {
			scr.levels[i] = paraLevel
			for j := i - 1; j >= 0; j-- {
				oc := scr.origClass[j]
				if oc == ucd.BidiWS || oc == ucd.BidiFSI || oc == ucd.BidiLRI || oc == ucd.BidiRLI || oc == ucd.BidiPDI || isExplicitOrBN(oc) {
					scr.levels[j] = paraLevel
				} else {
					break
				}
			}
		}
	}

	// Retain X9 controls for the terminal index map without splitting L2 spans.
	previous := paraLevel
	for i, c := range scr.origClass {
		scr.order[i] = i
		if isExplicitOrBN(c) {
			scr.levels[i] = previous
		}
		previous = scr.levels[i]
	}
	// L2: Reverse contiguous sequences at each level >= maxLevel down to minOddLevel.
	var maxLevel uint8
	minOdd := uint8(255)
	for _, lv := range scr.levels {
		if lv > maxLevel {
			maxLevel = lv
		}
		if lv%2 == 1 && lv < minOdd {
			minOdd = lv
		}
	}
	if minOdd <= maxLevel {
		for lv := maxLevel; lv >= minOdd; lv-- {
			i := 0
			for i < n {
				if scr.levels[i] >= lv {
					start := i
					for i < n && scr.levels[i] >= lv {
						i++
					}
					reverseOrder(scr.order[start:i])

				} else {
					i++
				}
			}
		}
	}

	return scr.levels, scr.order, paraLevel
}

func resolveParagraphLevel(classes []ucd.BidiClass, dir ParagraphDir) uint8 {
	if dir == DirLTR {
		return 0
	}
	if dir == DirRTL {
		return 1
	}
	isoDepth := 0
	for _, c := range classes {
		switch c {
		case ucd.BidiLRI, ucd.BidiRLI, ucd.BidiFSI:
			isoDepth++
		case ucd.BidiPDI:
			if isoDepth > 0 {
				isoDepth--
			}
		case ucd.BidiL:
			if isoDepth == 0 {
				return 0
			}
		case ucd.BidiR, ucd.BidiAL:
			if isoDepth == 0 {
				return 1
			}
		}
	}
	return 0
}

func isExplicitOrBN(c ucd.BidiClass) bool {
	return c == ucd.BidiLRE || c == ucd.BidiRLE || c == ucd.BidiLRO || c == ucd.BidiRLO || c == ucd.BidiPDF || c == ucd.BidiBN
}

func levelDir(lv uint8) ucd.BidiClass {
	if lv%2 == 1 {
		return ucd.BidiR
	}
	return ucd.BidiL
}

func resolveRuns(runes []rune, classes, origClass []ucd.BidiClass, levels []uint8, paraLevel uint8, scr *Scratch) {
	// X9: temporarily use order as the logical list of retained positions.
	active := scr.order[:0]
	for i, c := range origClass {
		if isExplicitOrBN(c) {
			continue
		}
		if c == ucd.BidiPDI && scr.isoMatch[i] >= 0 {
			// Map the opener to its matching PDI's position in the compact list.
			scr.isoMatch[scr.isoMatch[i]] = len(active)
		}
		active = append(active, i)
	}
	for start, first := range active {
		lv := levels[first]
		if start > 0 && levels[active[start-1]] == lv {
			continue
		}
		// A run starting at a matched PDI continues its opener's sequence.
		if origClass[first] == ucd.BidiPDI && scr.isoMatch[first] >= 0 {
			continue
		}
		prev := paraLevel
		if start > 0 {
			prev = levels[active[start-1]]
		}
		scr.runIdx = scr.runIdx[:0]
		end := start
		for {
			for end < len(active) && levels[active[end]] == lv {
				scr.runIdx = append(scr.runIdx, active[end])
				end++
			}
			last := active[end-1]
			if !isIsolateStart(origClass[last]) || scr.isoMatch[last] < 0 {
				break
			}
			end = scr.isoMatch[last]
		}
		next := paraLevel
		if end < len(active) && !isIsolateStart(origClass[active[end-1]]) {
			next = levels[active[end]]
		}
		resolveRunSequence(runes, classes, scr.runIdx, lv, levelDir(maxU8(lv, prev)), levelDir(maxU8(lv, next)), scr)
	}
	// Keep explicit levels intact until all sequence boundaries have been read.
	// I1-I2: Implicit levels
	for _, p := range active {
		lv := levels[p]
		c := classes[p]
		if lv%2 == 0 {
			if c == ucd.BidiR {
				scr.levels[p] = lv + 1
			} else if c == ucd.BidiAN || c == ucd.BidiEN {
				scr.levels[p] = lv + 2
			}
		} else {
			if c == ucd.BidiL || c == ucd.BidiEN || c == ucd.BidiAN {
				scr.levels[p] = lv + 1
			}
		}
	}
}

func isIsolateStart(c ucd.BidiClass) bool {
	return c == ucd.BidiLRI || c == ucd.BidiRLI || c == ucd.BidiFSI
}

func maxU8(a, b uint8) uint8 {
	if a > b {
		return a
	}
	return b
}

func resolveRunSequence(runes []rune, classes []ucd.BidiClass, idx []int, lv uint8, sos, eos ucd.BidiClass, scr *Scratch) {
	m := len(idx)
	// W1: NSM -> prev type (or sos)
	prev := sos
	for k := 0; k < m; k++ {
		p := idx[k]
		if classes[p] == ucd.BidiNSM {
			if prev == ucd.BidiLRI || prev == ucd.BidiRLI || prev == ucd.BidiFSI || prev == ucd.BidiPDI {
				classes[p] = ucd.BidiON
			} else {
				classes[p] = prev
			}
		}
		prev = classes[p]
	}

	// W2: EN -> AN if last strong type was AL
	lastStrong := sos
	for k := 0; k < m; k++ {
		p := idx[k]
		c := classes[p]
		if c == ucd.BidiL || c == ucd.BidiR || c == ucd.BidiAL {
			lastStrong = c
		} else if c == ucd.BidiEN && lastStrong == ucd.BidiAL {
			classes[p] = ucd.BidiAN
		}
	}

	// W3: AL -> R
	for k := 0; k < m; k++ {
		p := idx[k]
		if classes[p] == ucd.BidiAL {
			classes[p] = ucd.BidiR
		}
	}

	// W4: Single ES between EN..EN -> EN; single CS between EN..EN -> EN or AN..AN -> AN
	for k := 1; k+1 < m; k++ {
		p := idx[k]
		prevC := classes[idx[k-1]]
		nextC := classes[idx[k+1]]
		if classes[p] == ucd.BidiES && prevC == ucd.BidiEN && nextC == ucd.BidiEN {
			classes[p] = ucd.BidiEN
		} else if classes[p] == ucd.BidiCS && prevC == nextC && (prevC == ucd.BidiEN || prevC == ucd.BidiAN) {
			classes[p] = prevC
		}
	}

	// W5: ET adjacent to EN -> EN
	for k := 0; k < m; k++ {
		if classes[idx[k]] == ucd.BidiET {
			hasEN := false
			for l := k - 1; l >= 0; l-- {
				if classes[idx[l]] == ucd.BidiET {
					continue
				}
				if classes[idx[l]] == ucd.BidiEN {
					hasEN = true
				}
				break
			}
			if !hasEN {
				for r := k + 1; r < m; r++ {
					if classes[idx[r]] == ucd.BidiET {
						continue
					}
					if classes[idx[r]] == ucd.BidiEN {
						hasEN = true
					}
					break
				}
			}
			if hasEN {
				classes[idx[k]] = ucd.BidiEN
			}
		}
	}

	// W6: Remaining separators/terminators -> ON
	for k := 0; k < m; k++ {
		p := idx[k]
		if classes[p] == ucd.BidiES || classes[p] == ucd.BidiET || classes[p] == ucd.BidiCS {
			classes[p] = ucd.BidiON
		}
	}

	// W7: EN -> L if last strong type was L
	lastStrong = sos
	for k := 0; k < m; k++ {
		p := idx[k]
		c := classes[p]
		if c == ucd.BidiL || c == ucd.BidiR {
			lastStrong = c
		} else if c == ucd.BidiEN && lastStrong == ucd.BidiL {
			classes[p] = ucd.BidiL
		}
	}

	// N0: Paired brackets
	if runes != nil {
		resolveBrackets(runes, classes, idx, lv, sos, scr)
	}

	// N1-N2: Neutrals
	embedDir := levelDir(lv)
	for k := 0; k < m; k++ {
		if !isNeutralOrIsolate(classes[idx[k]]) {
			continue
		}
		end := k + 1
		for end < m && isNeutralOrIsolate(classes[idx[end]]) {
			end++
		}
		lead := sos
		if k > 0 {
			lead = strongForNeutral(classes[idx[k-1]])
		}
		trail := eos
		if end < m {
			trail = strongForNeutral(classes[idx[end]])
		}
		rep := embedDir
		if lead == trail {
			rep = lead
		}
		for t := k; t < end; t++ {
			classes[idx[t]] = rep
		}
		k = end - 1
	}

}

// BD16 treats the two canonically equivalent closing angle brackets alike.
func canonicalClose(r rune) rune {
	if r == 0x232A {
		return 0x3009
	}
	return r
}

func resolveBrackets(runes []rune, classes []ucd.BidiClass, idx []int, lv uint8, sos ucd.BidiClass, scr *Scratch) {
	scr.bPairs = scr.bPairs[:0]
	bsp := 0
	for k, p := range idx {
		if classes[p] != ucd.BidiON {
			continue
		}
		bt, paired := ucd.LookupBracket(runes[p])
		if bt == ucd.BracketOpen {
			if bsp >= MaxBracketDepth {
				break
			}
			scr.bStack[bsp] = bracketStackEntry{paired: paired, idx: k}
			bsp++
		} else if bt == ucd.BracketClose {
			for s := bsp - 1; s >= 0; s-- {
				if canonicalClose(scr.bStack[s].paired) == canonicalClose(runes[p]) {
					scr.bPairs = append(scr.bPairs, bracketPair{openIdx: scr.bStack[s].idx, closeIdx: k})
					bsp = s
					break
				}
			}
		}
	}
	embedDir := levelDir(lv)
	oppDir := ucd.BidiR
	if embedDir == ucd.BidiR {
		oppDir = ucd.BidiL
	}
	// N0 resolves outer pairs first, in opening-position order.
	slices.SortFunc(scr.bPairs, func(a, b bracketPair) int { return a.openIdx - b.openIdx })
	for _, bp := range scr.bPairs {
		foundEmbed := false
		foundOpp := false
		for k := bp.openIdx + 1; k < bp.closeIdx; k++ {
			c := strongForNeutral(classes[idx[k]])
			if c == embedDir {
				foundEmbed = true
				break
			}
			if c == oppDir {
				foundOpp = true
			}
		}
		if foundEmbed {
			classes[idx[bp.openIdx]] = embedDir
			classes[idx[bp.closeIdx]] = embedDir
		} else if foundOpp {
			ctx := sos
			for k := bp.openIdx - 1; k >= 0; k-- {
				c := strongForNeutral(classes[idx[k]])
				if c == ucd.BidiL || c == ucd.BidiR {
					ctx = c
					break
				}
			}
			classes[idx[bp.openIdx]] = ctx
			classes[idx[bp.closeIdx]] = ctx
		} else {
			continue
		}
		for _, pos := range [...]int{bp.openIdx, bp.closeIdx} {
			for k := pos + 1; k < len(idx) && scr.origClass[idx[k]] == ucd.BidiNSM; k++ {
				classes[idx[k]] = classes[idx[pos]]
			}
		}
	}
}

func isNeutralOrIsolate(c ucd.BidiClass) bool {
	return c == ucd.BidiB || c == ucd.BidiS || c == ucd.BidiWS || c == ucd.BidiON ||
		c == ucd.BidiLRI || c == ucd.BidiRLI || c == ucd.BidiFSI || c == ucd.BidiPDI
}

func strongForNeutral(c ucd.BidiClass) ucd.BidiClass {
	if c == ucd.BidiEN || c == ucd.BidiAN || c == ucd.BidiR {
		return ucd.BidiR
	}
	return c
}

func reverseOrder(s []int) {
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i]
	}
}

func preserveClusters(runes []rune, order []int) {
	i := 0
	for i < len(order) {
		r := runes[order[i]]
		if isRI(r) && i+1 < len(order) && isRI(runes[order[i+1]]) {
			order[i], order[i+1] = order[i+1], order[i]
			i += 2
			continue
		}
		// Keep combining marks (BidiNSM) after their base character in visual order:
		// after reverseOrder, marks precede their base in order[i..j], so rotate base to front.
		if ucd.LookupBidi(r) == ucd.BidiNSM {
			j := i + 1
			for j < len(order) && ucd.LookupBidi(runes[order[j]]) == ucd.BidiNSM {
				j++
			}
			if j < len(order) {
				// order[i..j-1] are marks, order[j] is base -> [base, marks...]
				base := order[j]
				copy(order[i+1:j+1], order[i:j])
				order[i] = base
				reverseOrder(order[i+1 : j+1])
				i = j + 1
				continue
			}
		}
		i++
	}
}

func isRI(r rune) bool {
	return r >= 0x1F1E6 && r <= 0x1F1FF
}

// VisualToLogical returns the inverse mapping (visual index -> logical index).
func VisualToLogical(visual []rune, dir ParagraphDir, scr *Scratch) []int {
	if scr == nil {
		scr = &Scratch{}
	}
	_, _ = ReorderLogicalToVisual(visual, dir, scr)
	inv := make([]int, len(scr.order))
	for vIdx, lIdx := range scr.order {
		inv[lIdx] = vIdx
	}
	return inv
}
