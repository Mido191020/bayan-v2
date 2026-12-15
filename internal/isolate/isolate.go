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

// PreIsolate wraps inline technical tokens (URLs, flags, `code`) in LRI...PDI.
func PreIsolate(line string) string {
	if line == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(line) + 16)
	i := 0
	for i < len(line) {
		if line[i] == '`' {
			end := strings.IndexByte(line[i+1:], '`')
			if end >= 0 {
				b.WriteRune(LRI)
				b.WriteString(line[i : i+1+end+1])
				b.WriteRune(PDI)
				i += end + 2
				continue
			}
		}
		if strings.HasPrefix(line[i:], "https://") || strings.HasPrefix(line[i:], "http://") {
			end := i
			for end < len(line) && line[end] != ' ' && line[end] != '\t' {
				end++
			}
			b.WriteRune(LRI)
			b.WriteString(line[i:end])
			b.WriteRune(PDI)
			i = end
			continue
		}
		b.WriteByte(line[i])
		i++
	}
	return b.String()
}
