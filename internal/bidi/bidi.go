package bidi

import (
	"encoding/binary"
	"slices"

	"github.com/Mido191020/bayan-v2/internal/ucd"
)

const (
	MaxDepth           = 125
	maxIsolatesPerLine = 32
	MaxBracketDepth    = 63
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
	bPairs    []bracketPair
	isoMatch  []int
	isoStack  []int
	stack     [MaxDepth + 2]statusEntry
	bStack    [MaxBracketDepth]bracketStackEntry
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
		if ch < 0 || ch >= 0x80 {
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
	var budget IsolateBudget
	return budget.Reorder(logical, dir, scr)
}

// IsolateBudget shares the row limit across independently reordered segments.
// Use a fresh zero value for each terminal line.
type IsolateBudget struct {
	used int
}

// Remaining returns the number of isolate initiators still allowed on this row.
func (b *IsolateBudget) Remaining() int { return maxIsolatesPerLine - b.used }

// Ignore excess controls as X9 boundary neutrals without losing source indices.
// Count ignored nesting so an inner PDI cannot close an accepted outer isolate.
func (b *IsolateBudget) limit(classes []ucd.BidiClass) {
	overflow := 0
	for i, c := range classes {
		switch c {
		case ucd.BidiLRI, ucd.BidiRLI, ucd.BidiFSI:
			if b.used < maxIsolatesPerLine {
				b.used++
				continue
			}
			overflow++
			classes[i] = ucd.BidiBN
		case ucd.BidiPDI:
			if overflow > 0 {
				overflow--
				classes[i] = ucd.BidiBN
			}
		}
	}
}

func (b *IsolateBudget) classify(logical []rune, scr *Scratch) {
	scr.classes = growSlice(scr.classes, len(logical))
	for i, r := range logical {
		scr.classes[i] = ucd.LookupBidi(r)
	}

	b.limit(scr.classes)
}

// Reorder applies ReorderLogicalToVisual to one segment of the current row.
func (b *IsolateBudget) Reorder(logical []rune, dir ParagraphDir, scr *Scratch) ([]rune, uint8) {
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

	b.classify(logical, scr)
	levels, order, paraLevel := reorderWithClasses(logical, scr.classes, dir, scr)
	restoreClusters(logical, order)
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

func restoreClusters(logical []rune, order []int) {
	n := len(order)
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
	var budget IsolateBudget
	budget.limit(scr.classes)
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

	scr.matchIsolates(classes)
	scr.resolveExplicit(classes, paraLevel)
	// X10: Process isolating run sequences (sos/eos, W1-W7, N0-N2, I1-I2).
	resolveRuns(runes, classes, scr.origClass, scr.levels, paraLevel, scr)
	scr.resetWhitespace(paraLevel)
	scr.reorderLevels(paraLevel)
	return scr.levels, scr.order, paraLevel
}

func (scr *Scratch) matchIsolates(classes []ucd.BidiClass) {
	n := len(classes)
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
}

func (cur statusEntry) applyOverride(c ucd.BidiClass) ucd.BidiClass {
	if c != ucd.BidiBN {
		switch cur.override {
		case overrideL:
			return ucd.BidiL
		case overrideR:
			return ucd.BidiR
		}
	}
	return c
}

func (cur statusEntry) nextLevel(rtl bool) uint8 {
	if rtl {
		return (cur.level + 1) | 1
	}
	return (cur.level + 2) &^ 1
}

type explicitState struct {
	sp, overflowIsolate, overflowEmbedding, validIsolate int
}

func (state *explicitState) push(scr *Scratch, entry statusEntry) {
	if entry.level > MaxDepth || state.overflowIsolate != 0 || state.overflowEmbedding != 0 {
		if entry.isolate {
			state.overflowIsolate++
		} else if state.overflowIsolate == 0 {
			state.overflowEmbedding++
		}
		return
	}
	if entry.isolate {
		state.validIsolate++
	}
	state.sp++
	scr.stack[state.sp] = entry
}

func (state *explicitState) popIsolate(scr *Scratch) {
	if state.overflowIsolate > 0 {
		state.overflowIsolate--
		return
	}
	if state.validIsolate == 0 {
		return
	}
	state.overflowEmbedding = 0
	for state.sp > 0 && !scr.stack[state.sp].isolate {
		state.sp--
	}
	if state.sp > 0 {
		state.sp--
	}
	state.validIsolate--
}

func (state *explicitState) popEmbedding(cur statusEntry) {
	if state.overflowIsolate != 0 {
		return
	}
	if state.overflowEmbedding > 0 {
		state.overflowEmbedding--
	} else if !cur.isolate && state.sp > 0 {
		state.sp--
	}
}

func (scr *Scratch) isolateRTL(classes []ucd.BidiClass, i int) bool {
	if classes[i] != ucd.BidiFSI {
		return classes[i] == ucd.BidiRLI
	}
	end := scr.isoMatch[i]
	if end < 0 {
		end = len(classes)
	}
	return resolveParagraphLevel(classes[i+1:end], DirAuto) == 1
}

// X1-X8: Explicit levels and directions.
func (scr *Scratch) resolveExplicit(classes []ucd.BidiClass, paraLevel uint8) {
	var state explicitState
	scr.stack[0] = statusEntry{level: paraLevel}
	for i, c := range classes {
		cur := scr.stack[state.sp]
		scr.levels[i] = cur.level
		switch c {
		case ucd.BidiRLE, ucd.BidiLRE, ucd.BidiRLO, ucd.BidiLRO:
			isRTL := c == ucd.BidiRLE || c == ucd.BidiRLO
			ov := overrideNone
			switch c {
			case ucd.BidiRLO:
				ov = overrideR
			case ucd.BidiLRO:
				ov = overrideL
			}

			state.push(scr, statusEntry{level: cur.nextLevel(isRTL), override: ov})
		case ucd.BidiRLI, ucd.BidiLRI, ucd.BidiFSI:
			rtl := scr.isolateRTL(classes, i)
			classes[i] = cur.applyOverride(c)
			state.push(scr, statusEntry{level: cur.nextLevel(rtl), isolate: true})
		case ucd.BidiPDI:
			state.popIsolate(scr)
			cur = scr.stack[state.sp]
			scr.levels[i] = cur.level
			classes[i] = cur.applyOverride(c)
		case ucd.BidiPDF:
			state.popEmbedding(cur)
		case ucd.BidiB:
			scr.levels[i] = paraLevel
		default:
			classes[i] = cur.applyOverride(c)
		}
	}
}

// L1: Reset whitespace/separators at end of line and before B/S.
func (scr *Scratch) resetWhitespace(paraLevel uint8) {
	trailing := true
	for i := len(scr.origClass) - 1; i >= 0; i-- {
		c := scr.origClass[i]
		switch {
		case c == ucd.BidiB || c == ucd.BidiS:
			trailing = true
		case c == ucd.BidiWS || isIsolateStart(c) || c == ucd.BidiPDI || isExplicitOrBN(c):
		default:
			trailing = false
		}
		if trailing {
			scr.levels[i] = paraLevel
		}
	}
}

func (scr *Scratch) reorderLevels(paraLevel uint8) {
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
	for lv := maxLevel; lv >= minOdd; lv-- {
		scr.reverseLevel(lv)
	}
}

func (scr *Scratch) reverseLevel(lv uint8) {
	n := len(scr.levels)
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

// FirstStrong returns the UAX #9 P2 direction outside isolate scopes.
// A neutral head leaves direction automatic for soft-wrapped continuations.
func (scr *Scratch) FirstStrong(runes []rune) ParagraphDir {
	var budget IsolateBudget
	budget.classify(runes, scr)
	return firstStrong(scr.classes)
}

func resolveParagraphLevel(classes []ucd.BidiClass, dir ParagraphDir) uint8 {
	if dir == DirLTR {
		return 0
	}
	if dir == DirRTL || firstStrong(classes) == DirRTL {
		return 1
	}
	return 0
}

func firstStrong(classes []ucd.BidiClass) ParagraphDir {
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
				return DirLTR
			}
		case ucd.BidiR, ucd.BidiAL:
			if isoDepth == 0 {
				return DirRTL
			}
		}
	}
	return DirAuto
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
	active := scr.activePositions(origClass)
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
		end := scr.collectRun(active, start, lv)
		next := paraLevel
		if end < len(active) && !isIsolateStart(origClass[active[end-1]]) {
			next = levels[active[end]]
		}
		resolveRunSequence(runes, classes, scr.runIdx, lv, levelDir(maxU8(lv, prev)), levelDir(maxU8(lv, next)), scr)
	}
	// Keep explicit levels intact until all sequence boundaries have been read.
	scr.resolveImplicit(active, classes)
}

func (scr *Scratch) activePositions(origClass []ucd.BidiClass) []int {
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
	return active
}

func (scr *Scratch) collectRun(active []int, start int, lv uint8) int {
	levels, origClass := scr.levels, scr.origClass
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
	return end
}

func (scr *Scratch) resolveImplicit(active []int, classes []ucd.BidiClass) {
	levels := scr.levels
	// I1-I2: Implicit levels
	for _, p := range active {
		lv := levels[p]
		c := classes[p]
		if lv%2 == 0 {
			switch c {
			case ucd.BidiR:
				scr.levels[p] = lv + 1
			case ucd.BidiAN, ucd.BidiEN:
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
	resolveNonspacing(classes, idx, sos)
	resolveArabicNumbers(classes, idx, sos)
	resolveSeparators(classes, idx)
	resolveTerminators(classes, idx)
	resolveRemainingWeak(classes, idx, sos)
	// N0: Paired brackets
	if runes != nil {
		resolveBrackets(runes, classes, idx, lv, sos, scr)
	}

	resolveNeutrals(classes, idx, lv, sos, eos)
}

func resolveNonspacing(classes []ucd.BidiClass, idx []int, sos ucd.BidiClass) {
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
}

func resolveArabicNumbers(classes []ucd.BidiClass, idx []int, sos ucd.BidiClass) {
	m := len(idx)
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
}

func resolveSeparators(classes []ucd.BidiClass, idx []int) {
	m := len(idx)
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
}

func resolveTerminators(classes []ucd.BidiClass, idx []int) {
	m := len(idx)
	// W5: visit each maximal ET span once, including spans across isolate boundaries.
	for k := 0; k < m; {
		if classes[idx[k]] != ucd.BidiET {
			k++
			continue
		}
		start := k
		for k < m && classes[idx[k]] == ucd.BidiET {
			k++
		}
		if (start > 0 && classes[idx[start-1]] == ucd.BidiEN) || (k < m && classes[idx[k]] == ucd.BidiEN) {
			for _, p := range idx[start:k] {
				classes[p] = ucd.BidiEN
			}
		}
	}
}

func resolveRemainingWeak(classes []ucd.BidiClass, idx []int, sos ucd.BidiClass) {
	m := len(idx)
	// W6: Remaining separators/terminators -> ON
	for k := 0; k < m; k++ {
		p := idx[k]
		if classes[p] == ucd.BidiES || classes[p] == ucd.BidiET || classes[p] == ucd.BidiCS {
			classes[p] = ucd.BidiON
		}
	}

	// W7: EN -> L if last strong type was L
	lastStrong := sos
	for k := 0; k < m; k++ {
		p := idx[k]
		c := classes[p]
		if c == ucd.BidiL || c == ucd.BidiR {
			lastStrong = c
		} else if c == ucd.BidiEN && lastStrong == ucd.BidiL {
			classes[p] = ucd.BidiL
		}
	}
}

func resolveNeutrals(classes []ucd.BidiClass, idx []int, lv uint8, sos, eos ucd.BidiClass) {
	m := len(idx)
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
	scr.matchBrackets(runes, classes, idx)
	embedDir := levelDir(lv)
	oppDir := ucd.BidiR
	if embedDir == ucd.BidiR {
		oppDir = ucd.BidiL
	}
	// N0 resolves outer pairs first, in opening-position order.
	slices.SortFunc(scr.bPairs, func(a, b bracketPair) int { return a.openIdx - b.openIdx })
	for _, bp := range scr.bPairs {
		dir, ok := bp.direction(classes, idx, embedDir, oppDir, sos)
		if !ok {
			continue
		}
		classes[idx[bp.openIdx]] = dir
		classes[idx[bp.closeIdx]] = dir
		for _, pos := range [...]int{bp.openIdx, bp.closeIdx} {
			for k := pos + 1; k < len(idx) && scr.origClass[idx[k]] == ucd.BidiNSM; k++ {
				classes[idx[k]] = classes[idx[pos]]
			}
		}
	}
}

func (scr *Scratch) matchBrackets(runes []rune, classes []ucd.BidiClass, idx []int) {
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
}

func (bp bracketPair) direction(classes []ucd.BidiClass, idx []int, embedDir, oppDir, sos ucd.BidiClass) (ucd.BidiClass, bool) {
	foundOpp := false
	for _, p := range idx[bp.openIdx+1 : bp.closeIdx] {
		c := strongForNeutral(classes[p])
		if c == embedDir {
			return embedDir, true
		}
		if c == oppDir {
			foundOpp = true
		}
	}
	if !foundOpp {
		return ucd.BidiON, false
	}
	for k := bp.openIdx - 1; k >= 0; k-- {
		c := strongForNeutral(classes[idx[k]])
		if c == ucd.BidiL || c == ucd.BidiR {
			return c, true
		}
	}
	return sos, true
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
			if j >= len(order) {
				// Trailing NSM suffix has no following base character; stop in O(N).
				break
			}
			// order[i..j-1] are marks, order[j] is base -> [base, marks...]
			base := order[j]
			copy(order[i+1:j+1], order[i:j])
			order[i] = base
			reverseOrder(order[i+1 : j+1])
			i = j + 1
			continue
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
