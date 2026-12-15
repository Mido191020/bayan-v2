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
	for _, r := range s {
		total += RuneWidth(r)
	}
	return total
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
			for i < len(s) {
				next, nsz := utf8.DecodeRuneInString(s[i:])
				if isExtending(next) {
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
	return bc == ucd.BidiNSM || r == 0x200D || (r >= 0xFE00 && r <= 0xFE0F)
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
