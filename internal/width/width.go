package width

import (
	"iter"
	"strings"
	"unicode/utf8"

	"github.com/Mido191020/bayan-v2/internal/ucd"
)

// Cluster represents a UAX #29 grapheme cluster and its terminal display width.
type Cluster struct {
	Text  string
	Width int
}

// RuneWidth returns the terminal display width (0, 1, or 2) of r.
// Box-drawing U+2500..U+257F and U+FDFD always return 1.
func RuneWidth(r rune) int {
	return ucd.LookupWidth(r)
}

// StringWidth returns the total display width of s.
func StringWidth(s string) int {
	total := 0
	for c := range Clusters(s) {
		total += c.Width
	}
	return total
}

func isRI(r rune) bool {
	return r >= 0x1F1E6 && r <= 0x1F1FF
}

func isSkinTone(r rune) bool {
	return r >= 0x1F3FB && r <= 0x1F3FF
}

func isExtendedPictographic(r rune) bool {
	return (r >= 0x1F300 && r <= 0x1FAFF) ||
		(r >= 0x2600 && r <= 0x27BF) ||
		(r >= 0x231A && r <= 0x23FF) ||
		r == 0x00A9 || r == 0x00AE || r == 0x2122
}

func isHangulL(r rune) bool { return (r >= 0x1100 && r <= 0x115F) || (r >= 0xA960 && r <= 0xA97C) }
func isHangulV(r rune) bool { return (r >= 0x1160 && r <= 0x11A7) || (r >= 0xD7B0 && r <= 0xD7C6) }
func isHangulT(r rune) bool { return (r >= 0x11A8 && r <= 0x11FF) || (r >= 0xD7CB && r <= 0xD7FB) }
func isHangulLV(r rune) bool {
	return r >= 0xAC00 && r <= 0xD7A3 && (r-0xAC00)%28 == 0
}
func isHangulLVT(r rune) bool {
	return r >= 0xAC00 && r <= 0xD7A3 && (r-0xAC00)%28 != 0
}

// Clusters yields UAX #29-style grapheme clusters from s.
func Clusters(s string) iter.Seq[Cluster] {
	return func(yield func(Cluster) bool) {
		i := 0
		for i < len(s) {
			r, sz := utf8.DecodeRuneInString(s[i:])
			start := i
			w := RuneWidth(r)
			i += sz

			// GB3: CR x LF
			if r == '\r' && i < len(s) && s[i] == '\n' {
				i++
				if !yield(Cluster{Text: s[start:i], Width: 0}) {
					return
				}
				continue
			}
			// GB4: (Control | CR | LF) ÷
			if r == '\r' || r == '\n' || (r >= 0x0000 && r <= 0x001F) || r == 0x007F {
				if !yield(Cluster{Text: s[start:i], Width: 0}) {
					return
				}
				continue
			}
			// GB6-GB8: Hangul syllable composition
			if isHangulL(r) || isHangulLV(r) || isHangulLVT(r) || isHangulV(r) {
				prev := r
				for i < len(s) {
					next, nsz := utf8.DecodeRuneInString(s[i:])
					if (isHangulL(prev) && (isHangulL(next) || isHangulV(next) || isHangulLV(next) || isHangulLVT(next))) ||
						((isHangulLV(prev) || isHangulV(prev)) && (isHangulV(next) || isHangulT(next))) ||
						((isHangulLVT(prev) || isHangulT(prev)) && isHangulT(next)) {
						prev = next
						i += nsz
						continue
					}
					break
				}
			}

			// Regional_Indicator pair: 2 RIs = 1 cluster of width 2
			if isRI(r) {
				if i < len(s) {
					next, nsz := utf8.DecodeRuneInString(s[i:])
					if isRI(next) {
						i += nsz
						w = 2
					}
				}
				if !yield(Cluster{Text: s[start:i], Width: w}) {
					return
				}
				continue
			}

			inEmoji := isExtendedPictographic(r)
			for i < len(s) {
				next, nsz := utf8.DecodeRuneInString(s[i:])
				if next == 0x200D {
					i += nsz
					// GB11: Extended_Pictographic (Extend*) ZWJ x Extended_Pictographic
					if inEmoji && i < len(s) {
						after, asz := utf8.DecodeRuneInString(s[i:])
						if isExtendedPictographic(after) {
							i += asz
							w = 2
							continue
						}
					}
					// Non-emoji ZWJ (e.g. Arabic): ZWJ attaches, break after ZWJ
					break
				}
				if isExtending(next) || isSkinTone(next) {
					i += nsz
					continue
				}
				break
			}
			if !yield(Cluster{Text: s[start:i], Width: w}) {
				return
			}
		}
	}
}

func isExtending(r rune) bool {
	bc := ucd.LookupBidi(r)
	return bc == ucd.BidiNSM || r == 0x200C || r == 0x200D ||
		(r >= 0xFE00 && r <= 0xFE0F) ||
		(r >= 0xE0100 && r <= 0xE01EF) ||
		(r >= 0xE0020 && r <= 0xE007F)
}

// Truncate truncates s to fit within maxCols display columns.
func Truncate(s string, maxCols int) string {
	if maxCols <= 0 {
		return ""
	}
	var b strings.Builder
	cols := 0
	for c := range Clusters(s) {
		if cols+c.Width > maxCols {
			break
		}
		b.WriteString(c.Text)
		cols += c.Width
	}
	return b.String()
}

// WrapLogical wraps s into lines of at most maxCols display columns.
func WrapLogical(s string, maxCols int) []string {
	if maxCols <= 0 {
		return nil
	}
	var lines []string
	var cur strings.Builder
	cols := 0
	for c := range Clusters(s) {
		if cols+c.Width > maxCols && cur.Len() > 0 {
			lines = append(lines, cur.String())
			cur.Reset()
			cols = 0
		}
		cur.WriteString(c.Text)
		cols += c.Width
	}
	if cur.Len() > 0 {
		lines = append(lines, cur.String())
	}
	return lines
}
