package isolate

import "strings"

const (
	LRI = '\u2066'
	PDI = '\u2069'
)

// Isolator tracks multi-line code fence state across lines (16 bytes).
type Isolator struct {
	FenceChar rune
	FenceLen  uint32
	InFence   bool
	_         [7]byte
}

// ProcessLine applies O(n) zero-regex isolation (LRI...PDI) for URLs, paths,
// flags, ISO dates, and inline `code`, while tracking ``` / ~~~ fences.
func (iso *Isolator) ProcessLine(line string) string {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
		ch := rune(trimmed[0])
		if !iso.InFence {
			iso.InFence = true
			iso.FenceChar = ch
			iso.FenceLen = 3
		} else if iso.FenceChar == ch {
			iso.InFence = false
			iso.FenceChar = 0
			iso.FenceLen = 0
		}
		return line
	}
	if iso.InFence {
		return line
	}
	return PreIsolate(line)
}

// SplitBarriers splits a line into segments separated by visual barriers:
// box-drawing runes (U+2500..U+257F), '|', '\t', or 2+ consecutive spaces.
// Each barrier itself is returned as its own segment so callers can reassemble.
func SplitBarriers(line string) []string {
	if line == "" {
		return nil
	}
	var segs []string
	start := 0
	i := 0
	for i < len(line) {
		b := line[i]
		if b == '|' || b == '\t' {
			if i > start {
				segs = append(segs, line[start:i])
			}
			segs = append(segs, line[i:i+1])
			i++
			start = i
			continue
		}
		if b == ' ' && i+1 < len(line) && line[i+1] == ' ' {
			if i > start {
				segs = append(segs, line[start:i])
			}
			j := i
			for j < len(line) && line[j] == ' ' {
				j++
			}
			segs = append(segs, line[i:j])
			i = j
			start = i
			continue
		}
		// Box drawing U+2500..U+257F (UTF-8: E2 94 80 .. E2 95 BF)
		if b == 0xE2 && i+2 < len(line) && (line[i+1] == 0x94 || line[i+1] == 0x95) {
			if i > start {
				segs = append(segs, line[start:i])
			}
			segs = append(segs, line[i:i+3])
			i += 3
			start = i
			continue
		}
		i++
	}
	if start < len(line) {
		segs = append(segs, line[start:])
	}
	return segs
}

func isTokenEnd(b byte) bool {
	return b == ' ' || b == '\t' || b == '|' || b == ')' || b == ']' || b == ',' || b == ';'
}

func isISODate(s string) bool {
	if len(s) < 10 {
		return false
	}
	for _, idx := range []int{0, 1, 2, 3, 5, 6, 8, 9} {
		if s[idx] < '0' || s[idx] > '9' {
			return false
		}
	}
	return s[4] == '-' && s[7] == '-'
}

// PreIsolate wraps inline technical tokens (URLs, paths, flags, ISO dates, `code`) in LRI...PDI.
func PreIsolate(line string) string {
	if line == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(line) + 16)
	// Keep adjacent command arguments in one LTR span. Separate isolates
	// would be reordered as independent neutrals in an RTL paragraph.
	written := 0
	writeToken := func(start, end int) {
		if written > 0 && line[written:start] == " " {
			b.WriteByte(' ')
		} else {
			if written > 0 {
				b.WriteRune(PDI)
			}
			b.WriteString(line[written:start])
			b.WriteRune(LRI)
		}
		b.WriteString(line[start:end])
		written = end
	}
	i := 0
	for i < len(line) {
		if line[i] == '`' {
			end := strings.IndexByte(line[i+1:], '`')
			if end >= 0 {
				writeToken(i, i+end+2)
				i += end + 2
				continue
			}
		}
		if strings.HasPrefix(line[i:], "https://") || strings.HasPrefix(line[i:], "http://") {
			end := i
			for end < len(line) && !isTokenEnd(line[end]) {
				end++
			}
			writeToken(i, end)
			i = end
			continue
		}
		// Windows path (e.g. C:\dev\bayan) or Unix path (/usr/bin) at token boundary
		atBoundary := i == 0 || line[i-1] == ' ' || line[i-1] == '\t' || line[i-1] == '('
		if atBoundary && ((i+2 < len(line) && ((line[i] >= 'A' && line[i] <= 'Z') || (line[i] >= 'a' && line[i] <= 'z')) && line[i+1] == ':' && line[i+2] == '\\') ||
			(line[i] == '/' && i+1 < len(line) && line[i+1] != ' ')) {
			end := i
			for end < len(line) && !isTokenEnd(line[end]) {
				end++
			}
			writeToken(i, end)
			i = end
			continue
		}
		// CLI flags (--flag=1)
		if atBoundary && strings.HasPrefix(line[i:], "--") && i+2 < len(line) && line[i+2] != ' ' {
			end := i
			for end < len(line) && !isTokenEnd(line[end]) {
				end++
			}
			writeToken(i, end)
			i = end
			continue
		}
		// ISO date (YYYY-MM-DD)
		if atBoundary && isISODate(line[i:]) {
			end := i + 10
			writeToken(i, end)
			i = end
			continue
		}
		i++
	}
	if written == 0 {
		return line
	}
	b.WriteRune(PDI)
	b.WriteString(line[written:])
	return b.String()
}
