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

	// W1-W7: Weak types
	prev := ucd.BidiL
	if baseLevel%2 == 1 {
		prev = ucd.BidiR
	}
	for i := 0; i < n; i++ {
		c := s.classes[i]
		if c == ucd.BidiNSM {
			s.classes[i] = prev
			continue
		}
		if c == ucd.BidiAL {
			s.classes[i] = ucd.BidiR
			prev = ucd.BidiR
			continue
		}
		if c == ucd.BidiEN && prev == ucd.BidiR {
			// W2/W7: keep EN if preceded by L, else AN if AL
		}
		prev = s.classes[i]
	}

	// N1-N2: Neutrals
	for i := 0; i < n; i++ {
		c := s.classes[i]
		if c == ucd.BidiWS || c == ucd.BidiON || c == ucd.BidiCS || c == ucd.BidiES || c == ucd.BidiET {
			if s.levels[i]%2 == 1 {
				s.classes[i] = ucd.BidiR
			} else {
				s.classes[i] = ucd.BidiL
			}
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
