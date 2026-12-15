package bidi

import (
	"encoding/binary"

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

// Scratch holds reusable buffers for zero-alloc BiDi reordering.
type Scratch struct {
	classes []ucd.BidiClass
	levels  []uint8
	order   []int
	visual  []rune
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

// ReorderLogicalToVisual reorders logical runes into visual order using UAX #9.
// Returns the visual slice (backed by s.visual) and the resolved base level (0=LTR, 1=RTL).
func ReorderLogicalToVisual(logical []rune, dir ParagraphDir, s *Scratch) ([]rune, uint8) {
	n := len(logical)
	if n == 0 {
		return nil, 0
	}
	if dir != DirRTL && IsASCIIRunes(logical) {
		s.visual = append(s.visual[:0], logical...)
		return s.visual, 0
	}

	s.classes = ensureCap(s.classes, n)
	s.levels = ensureCap(s.levels, n)
	s.order = ensureCap(s.order, n)
	s.visual = ensureCap(s.visual, n)

	for i, r := range logical {
		s.classes[i] = ucd.LookupBidi(r)
		s.order[i] = i
	}

	// P1-P3: Determine base paragraph level
	baseLevel := uint8(0)
	switch dir {
	case DirRTL:
		baseLevel = 1
	case DirLTR:
		baseLevel = 0
	default:
		for i := 0; i < n; i++ {
			c := s.classes[i]
			if c == ucd.BidiL {
				baseLevel = 0
				break
			}
			if c == ucd.BidiR || c == ucd.BidiAL {
				baseLevel = 1
				break
			}
		}
	}

	// X1-X8: Explicit levels and directional overrides (simplified stack up to 127)
	type stackEntry struct {
		level    uint8
		override ucd.BidiClass
	}
	var stack [MaxDepth + 2]stackEntry
	sp := 0
	stack[0] = stackEntry{level: baseLevel, override: ucd.BidiON}
	for i := 0; i < n; i++ {
		c := s.classes[i]
		cur := stack[sp]
		switch c {
		case ucd.BidiRLE, ucd.BidiRLO:
			next := (cur.level + 1) | 1
			if next <= MaxDepth && sp+1 < len(stack) {
				sp++
				ov := ucd.BidiON
				if c == ucd.BidiRLO {
					ov = ucd.BidiR
				}
				stack[sp] = stackEntry{level: next, override: ov}
			}
			s.levels[i] = cur.level
		case ucd.BidiLRE, ucd.BidiLRO:
			next := (cur.level + 2) &^ 1
			if next <= MaxDepth && sp+1 < len(stack) {
				sp++
				ov := ucd.BidiON
				if c == ucd.BidiLRO {
					ov = ucd.BidiL
				}
				stack[sp] = stackEntry{level: next, override: ov}
			}
			s.levels[i] = cur.level
		case ucd.BidiPDF:
			if sp > 0 {
				sp--
			}
			s.levels[i] = stack[sp].level
		default:
			s.levels[i] = cur.level
			if cur.override != ucd.BidiON {
				s.classes[i] = cur.override
			}
		}
	}

	// W1: NSM takes previous class (or sos)
	// Also treat LRI..PDI spans as BidiL so isolated tokens stay LTR
	inLRI := false
	for i := 0; i < n; i++ {
		if logical[i] == 0x2066 {
			inLRI = true
			if baseLevel%2 == 1 {
				s.classes[i] = ucd.BidiR
			} else {
				s.classes[i] = ucd.BidiON
			}
			continue
		}
		if logical[i] == 0x2069 {
			inLRI = false
			if baseLevel%2 == 1 {
				s.classes[i] = ucd.BidiR
			} else {
				s.classes[i] = ucd.BidiON
			}
			continue
		}
		if inLRI {
			s.classes[i] = ucd.BidiL
		}
	}
	prev := ucd.BidiL
	if baseLevel%2 == 1 {
		prev = ucd.BidiR
	}
	for i := 0; i < n; i++ {
		if s.classes[i] == ucd.BidiNSM {
			s.classes[i] = prev
		} else {
			prev = s.classes[i]
		}
	}

	// W2: EN becomes AN if last strong type was AL
	lastStrong := ucd.BidiL
	if baseLevel%2 == 1 {
		lastStrong = ucd.BidiR
	}
	for i := 0; i < n; i++ {
		c := s.classes[i]
		if c == ucd.BidiL || c == ucd.BidiR || c == ucd.BidiAL {
			lastStrong = c
		} else if c == ucd.BidiEN && lastStrong == ucd.BidiAL {
			s.classes[i] = ucd.BidiAN
		}
	}

	// W3: AL becomes R
	for i := 0; i < n; i++ {
		if s.classes[i] == ucd.BidiAL {
			s.classes[i] = ucd.BidiR
		}
	}

	// W4: Single ES/CS between EN/AN
	for i := 1; i < n-1; i++ {
		c := s.classes[i]
		if c == ucd.BidiES && s.classes[i-1] == ucd.BidiEN && s.classes[i+1] == ucd.BidiEN {
			s.classes[i] = ucd.BidiEN
		} else if c == ucd.BidiCS {
			if s.classes[i-1] == ucd.BidiEN && s.classes[i+1] == ucd.BidiEN {
				s.classes[i] = ucd.BidiEN
			} else if s.classes[i-1] == ucd.BidiAN && s.classes[i+1] == ucd.BidiAN {
				s.classes[i] = ucd.BidiAN
			}
		}
	}

	// W5: ET adjacent to EN becomes EN
	for i := 0; i < n; i++ {
		if s.classes[i] == ucd.BidiET {
			j := i
			for j < n && s.classes[j] == ucd.BidiET {
				j++
			}
			if (i > 0 && s.classes[i-1] == ucd.BidiEN) || (j < n && s.classes[j] == ucd.BidiEN) {
				for k := i; k < j; k++ {
					s.classes[k] = ucd.BidiEN
				}
			}
			i = j - 1
		}
	}

	// W6: Remaining ES, ET, CS become ON
	for i := 0; i < n; i++ {
		c := s.classes[i]
		if c == ucd.BidiES || c == ucd.BidiET || c == ucd.BidiCS {
			s.classes[i] = ucd.BidiON
		}
	}

	// W7: EN becomes L if last strong type was L
	lastStrong = ucd.BidiL
	if baseLevel%2 == 1 {
		lastStrong = ucd.BidiR
	}
	for i := 0; i < n; i++ {
		c := s.classes[i]
		if c == ucd.BidiL || c == ucd.BidiR {
			lastStrong = c
		} else if c == ucd.BidiEN && lastStrong == ucd.BidiL {
			s.classes[i] = ucd.BidiL
		}
	}

	// N1-N2: Neutrals
	for i := 0; i < n; i++ {
		c := s.classes[i]
		if c == ucd.BidiWS || c == ucd.BidiON {
			j := i
			for j < n && (s.classes[j] == ucd.BidiWS || s.classes[j] == ucd.BidiON) {
				j++
			}
			// N1: surrounding strong types
			leftStrong := ucd.BidiL
			if s.levels[i]%2 == 1 {
				leftStrong = ucd.BidiR
			}
			if i > 0 {
				lc := s.classes[i-1]
				if lc == ucd.BidiL {
					leftStrong = ucd.BidiL
				} else if lc == ucd.BidiR || lc == ucd.BidiEN || lc == ucd.BidiAN {
					leftStrong = ucd.BidiR
				}
			}
			rightStrong := ucd.BidiL
			if s.levels[j-1]%2 == 1 {
				rightStrong = ucd.BidiR
			}
			if j < n {
				rc := s.classes[j]
				if rc == ucd.BidiL {
					rightStrong = ucd.BidiL
				} else if rc == ucd.BidiR || rc == ucd.BidiEN || rc == ucd.BidiAN {
					rightStrong = ucd.BidiR
				}
			}
			resolved := ucd.BidiL
			if leftStrong == rightStrong {
				resolved = leftStrong
			} else if s.levels[i]%2 == 1 {
				// N2: embedding direction
				resolved = ucd.BidiR
			}
			for k := i; k < j; k++ {
				s.classes[k] = resolved
			}
			i = j - 1
		}
	}

	// I1-I2: Implicit levels
	for i := 0; i < n; i++ {
		c := s.classes[i]
		if s.levels[i]%2 == 0 {
			if c == ucd.BidiR {
				s.levels[i]++
			} else if c == ucd.BidiAN || c == ucd.BidiEN {
				s.levels[i] += 2
			}
		} else {
			if c == ucd.BidiL || c == ucd.BidiEN || c == ucd.BidiAN {
				s.levels[i]++
			}
		}
	}

	// L1: Reset trailing whitespace to baseLevel
	for i := n - 1; i >= 0; i-- {
		orig := ucd.LookupBidi(logical[i])
		if orig == ucd.BidiWS || orig == ucd.BidiS || orig == ucd.BidiB {
			s.levels[i] = baseLevel
		} else {
			break
		}
	}

	// L2: Reverse contiguous runs at each level from maxLevel down to 1
	maxLvl := uint8(0)
	for i := 0; i < n; i++ {
		if s.levels[i] > maxLvl {
			maxLvl = s.levels[i]
		}
	}
	for lvl := maxLvl; lvl >= 1; lvl-- {
		i := 0
		for i < n {
			if s.levels[i] >= lvl {
				j := i
				for j < n && s.levels[j] >= lvl {
					j++
				}
				for l, r := i, j-1; l < r; l, r = l+1, r-1 {
					s.order[l], s.order[r] = s.order[r], s.order[l]
				}
				i = j
			} else {
				i++
			}
		}
	}

	// L4: Mirroring for odd levels (U+FD3E/U+FD3F excluded by LookupMirror)
	for i := 0; i < n; i++ {
		idx := s.order[i]
		r := logical[idx]
		if s.levels[idx]%2 == 1 {
			if m, ok := ucd.LookupMirror(r); ok {
				r = m
			}
		}
		s.visual[i] = r
	}

	// Cluster-atomic L2 fix: keep combining marks, skin-tone modifiers, and RI pairs in logical order
	for i := 0; i < n; {
		// Detect reversed cluster: if s.order[i] > s.order[i+1] and they belong to same cluster
		j := i + 1
		for j < n && s.order[j] == s.order[j-1]-1 && (isClusterContinuation(logical[s.order[j-1]]) || logical[s.order[j]] == 0x200D) {
			j++
		}
		if j-i > 1 {
			for l, r := i, j-1; l < r; l, r = l+1, r-1 {
				s.visual[l], s.visual[r] = s.visual[r], s.visual[l]
			}
		}
		i = j
	}

	return s.visual[:n], baseLevel
}

// VisualToLogical reverses visual runes back to logical order.
func VisualToLogical(visual []rune, dir ParagraphDir, s *Scratch) []rune {
	vis, _ := ReorderLogicalToVisual(visual, dir, s)
	return vis
}

func ensureCap[T any](sl []T, n int) []T {
	if cap(sl) < n {
		return make([]T, n)
	}
	return sl[:n]
}

func isClusterContinuation(r rune) bool {
	bc := ucd.LookupBidi(r)
	return bc == ucd.BidiNSM || r == 0x200D || (r >= 0xFE00 && r <= 0xFE0F) ||
		(r >= 0x1F3FB && r <= 0x1F3FF) || (r >= 0x1F1E6 && r <= 0x1F1FF)
}
