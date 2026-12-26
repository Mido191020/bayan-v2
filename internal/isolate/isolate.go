package isolate

import "strings"

const (
	maxIsolatesPerLine = 32
	LRI                = '\u2066'
	PDI                = '\u2069'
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
		n := 0
		for n < len(trimmed) && rune(trimmed[n]) == ch {
			n++
		}
		if !iso.InFence {
			iso.InFence = true
			iso.FenceChar = ch
			iso.FenceLen = uint32(n)
		} else if iso.FenceChar == ch && uint32(n) >= iso.FenceLen && strings.TrimSpace(trimmed[n:]) == "" {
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
	var segs []string
	start := 0
	for i := 0; i < len(line); {
		n := barrierLength(line[i:])
		if n == 0 {
			i++
			continue
		}
		if start < i {
			segs = append(segs, line[start:i])
		}
		segs = append(segs, line[i:i+n])
		i += n
		start = i
	}
	if start < len(line) {
		segs = append(segs, line[start:])
	}
	return segs
}

func barrierLength(s string) int {
	switch s[0] {
	case '|', '\t':
		return 1
	case ' ':
		n := 1
		for n < len(s) && s[n] == ' ' {
			n++
		}
		if n >= 2 {
			return n
		}
	case 0xe2:
		// Box drawing U+2500..U+257F.
		if len(s) >= 3 && (s[1] == 0x94 || s[1] == 0x95) {
			return 3
		}
	}
	return 0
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
	return PreIsolateLimit(line, maxIsolatesPerLine)
}

// PreIsolateLimit reserves space for explicit isolates before adding LTR spans.
func PreIsolateLimit(line string, remaining int) string {
	if strings.IndexByte(line, 0x1b) >= 0 {
		return line
	}
	return wrapTokens(line, min(remaining, maxIsolatesPerLine)-explicitIsolates(line))
}

func explicitIsolates(line string) int {
	count := 0
	for _, r := range line {
		if r >= LRI && r < PDI {
			count++
		}
	}
	return count
}

func wrapTokens(line string, remaining int) string {
	if remaining <= 0 || line == "" {
		return line
	}
	var b strings.Builder
	b.Grow(len(line) + 16)
	// Keep adjacent command arguments in one LTR span. Separate isolates
	// would be reordered as independent neutrals in an RTL paragraph.
	written := 0
	writeToken := func(start, end int) bool {
		if written > 0 && line[written:start] == " " {
			b.WriteByte(' ')
		} else {
			if remaining == 0 {
				return false
			}
			remaining--
			if written > 0 {
				b.WriteRune(PDI)
			}
			b.WriteString(line[written:start])
			b.WriteRune(LRI)
		}
		b.WriteString(line[start:end])
		written = end
		return true
	}
	for i := 0; i < len(line); {
		n := tokenLength(line, i)
		if n == 0 {
			i++
			continue
		}
		if !writeToken(i, i+n) {
			break
		}
		i += n
	}
	if written == 0 {
		return line
	}
	b.WriteRune(PDI)
	b.WriteString(line[written:])
	return b.String()
}

func tokenLength(line string, i int) int {
	s := line[i:]
	if s[0] == '`' {
		if end := strings.IndexByte(s[1:], '`'); end >= 0 {
			return end + 2
		}
	}
	url := strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://")
	if !url {
		if i > 0 && !strings.ContainsRune(" \t([", rune(line[i-1])) {
			return 0
		}
		if isISODate(s) {
			return 10
		}
		if !pathOrFlag(s) {
			return 0
		}
	}
	n := 0
	for n < len(s) && !isTokenEnd(s[n]) {
		n++
	}
	return n
}

func pathOrFlag(s string) bool {
	if len(s) > 1 && s[0] == '/' {
		return s[1] != ' '
	}
	if len(s) < 3 {
		return false
	}
	if strings.HasPrefix(s, "--") {
		return s[2] != ' '
	}
	drive := s[0] >= 'A' && s[0] <= 'Z' || s[0] >= 'a' && s[0] <= 'z'
	return drive && s[1] == ':' && s[2] == '\\'
}
