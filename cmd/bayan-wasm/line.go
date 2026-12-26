package main

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Mido191020/bayan-v2/internal/bidi"
	"github.com/Mido191020/bayan-v2/internal/isolate"
	"github.com/Mido191020/bayan-v2/internal/security"
	"github.com/Mido191020/bayan-v2/internal/shaper"
	"github.com/Mido191020/bayan-v2/internal/ucd"
	"github.com/Mido191020/bayan-v2/internal/width"
)

const (
	a11y = 1 << (iota + 2)
	sanitize
	passthrough
	barriers
	preserve
)

// Escape sequences divide independently styled text runs. Count visual
// cells across runs, but keep closing escapes even after clipping text.
func renderLine(line string, cols, flags uint32) string {
	if flags&passthrough != 0 && flags&sanitize == 0 {
		return line
	}
	var out strings.Builder
	out.Grow(len(line))
	var comb int
	var shape shaper.Scratch
	var reorder bidi.Scratch
	var budget bidi.IsolateBudget
	var cells int64
	clipped := false
	for len(line) > 0 {
		text, seq, rest := cutEscape(line, flags)
		if flags&sanitize != 0 {
			text = string(security.SanitizeControlRunes(security.SanitizeRunes([]rune(text), nil), nil))
		}
		if flags&passthrough != 0 {
			out.WriteString(text)
		} else if text != "" && !clipped {
			text = capCombining(text, &comb)
			cells, clipped = writeRun(&out, text, flags, &shape, &reorder, &budget, cells, int64(cols), clipped)
		}
		if len(seq) > 0 && flags&(preserve|passthrough) != 0 && (flags&sanitize == 0 || !unsafeQuery(seq[1:])) {
			out.WriteString(seq)
		}
		line = rest
	}
	return out.String()
}

// Only interpret raw C1 bytes at rune boundaries. The byte values also
// occur as continuation bytes in ordinary Arabic and Cyrillic text.
func cutEscape(line string, flags uint32) (text, seq, rest string) {
	for i, r := range line {
		if r == 0x1b {
			tail := line[i+1:]
			n := escapeLength(tail)
			return line[:i], line[i : i+1+n], tail[n:]
		}
		if flags&sanitize == 0 {
			continue
		}
		if r == utf8.RuneError && line[i] >= 0x80 && line[i] <= 0x9f {
			r = rune(line[i])
		}
		if r >= 0x80 && r <= 0x9f {
			_, size := utf8.DecodeRuneInString(line[i:])
			tail := line[i+size:]
			switch r {
			case 0x9b:
				tail = tail[csiLength(tail):]
			case 0x9d:
				tail = tail[oscLength(tail):]
			case 0x90, 0x98, 0x9e, 0x9f:
				tail = tail[stringControlLength(tail, r == 0x90):]
			}
			return line[:i], "", tail
		}
	}
	return line, "", ""
}

func writeRun(out *strings.Builder, text string, flags uint32, shape *shaper.Scratch, reorder *bidi.Scratch, budget *bidi.IsolateBudget, cells, cols int64, clipped bool) (int64, bool) {
	parts := []string{text}
	if flags&barriers != 0 {
		parts = isolate.SplitBarriers(text)
	}
	for _, part := range parts {
		if clipped {
			break
		}
		visual := visualRun(part, flags, shape, reorder, budget)
		cells, clipped = writeClusters(out, visual, cells, cols)
	}
	return cells, clipped
}

func visualRun(part string, flags uint32, shape *shaper.Scratch, reorder *bidi.Scratch, budget *bidi.IsolateBudget) string {
	runes := shaper.UnshapePresentationForms([]rune(part), nil)
	if flags&a11y == 0 {
		glyphs := shaper.Shape(runes, shape)
		runes = runes[:0]
		for _, g := range glyphs {
			runes = append(runes, g.Rune)
		}
		runes, _ = budget.Reorder(runes, bidi.ParagraphDir(flags&3), reorder)
		runes = slices.DeleteFunc(runes, func(r rune) bool {
			return r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069
		})
	}
	return string(runes)
}

func writeClusters(out *strings.Builder, visual string, cells, cols int64) (int64, bool) {
	for cluster := range width.Clusters(visual) {
		if cluster.Text == "\t" && cols != 0 {
			spaces := min(8-cells%8, cols-cells)
			out.WriteString("        "[:spaces])
			cells += spaces
			continue
		}
		cells += int64(cluster.Width)
		if cols != 0 && cells > cols {
			return cells, true
		}
		out.WriteString(cluster.Text)
	}
	return cells, false
}

func unsafeQuery(seq string) bool {
	if len(seq) == 0 {
		return true
	}
	switch seq[0] {
	case '[':
		last := seq[len(seq)-1]
		if len(seq) < 2 || last < 0x40 || last > 0x7e {
			return true
		}
		for _, r := range seq[1 : len(seq)-1] {
			if r < 0x20 || r > 0x3f {
				return true
			}
		}
		op := seq[1 : len(seq)-1]
		for i, c := range op {
			if c < '0' || c > '9' {
				op = op[:i]
				break
			}
		}
		return last == 't' && strings.TrimLeft(op, "0") == "21"
	case ']':
		return !safeOSC(seq[1:])
	case '7', '8', 'M':
		return len(seq) != 1
	}
	return true
}

func safeOSC(seq string) bool {
	// Match the VT parser string limit without importing the parser.
	if len(seq) > 2<<20 {
		return false
	}
	switch {
	case strings.HasSuffix(seq, "\x1b\\"), strings.HasSuffix(seq, "\u009c"):
		seq = seq[:len(seq)-2]
	case strings.HasSuffix(seq, "\a"), strings.HasSuffix(seq, "\x9c") && !utf8.ValidString(seq):
		seq = seq[:len(seq)-1]
	default:
		return false
	}
	if !utf8.ValidString(seq) {
		return false
	}
	for _, r := range seq {
		if r < 0x20 || r >= 0x7f && r <= 0x9f {
			return false
		}
	}
	op, body, _ := strings.Cut(seq, ";")
	switch strings.TrimLeft(op, "0") {
	case "52":
		return false
	case "8":
		return safeHyperlink(body)
	}
	return true
}

func safeHyperlink(body string) bool {
	params, uri, ok := strings.Cut(body, ";")
	if !ok || strings.ContainsAny(body, " \\") || !security.ValidateOSC8URI(uri) {
		return false
	}
	if strings.HasPrefix(uri, "file:") && (!strings.HasPrefix(uri, "file:///") || strings.HasPrefix(uri, "file:////")) {
		return false
	}
	if params == "" {
		return true
	}
	id, ok := strings.CutPrefix(params, "id=")
	return ok && security.ValidateOSC8ID(id)
}

// Length after ESC, including the CSI final byte or OSC/string terminator.
func escapeLength(s string) int {
	if len(s) == 0 {
		return 0
	}
	switch s[0] {
	case '[':
		return 1 + csiLength(s[1:])
	case ']':
		return 1 + oscLength(s[1:])
	case 'P', '_', '^', 'X':
		return 1 + stringControlLength(s[1:], s[0] == 'P')
	default:
		if s[0] >= 0x30 && s[0] <= 0x7e {
			return 1
		}
		return 0
	}
}

// stringControlLength returns the byte length of a DCS/APC/PM/SOS payload up
// to and including its terminator (7-bit ST, non-UTF8 C1 ST 0x9C, CAN, or SUB).
// Per ECMA-48, BEL (0x07) does not terminate these string controls.
func stringControlLength(s string, isDCS bool) int {
	isTmux := isDCS && strings.HasPrefix(s, "tmux;")
	for i := 0; i < len(s); {
		b := s[i]
		if b < utf8.RuneSelf {
			next, done := stringASCIIStep(s, i, b, isTmux)
			if done {
				return next
			}
			i = next
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == 0x9c || (r == utf8.RuneError && size == 1 && b == 0x9c) {
			return i + size
		}
		i += size
	}
	return len(s)
}

func stringASCIIStep(s string, i int, b byte, isTmux bool) (int, bool) {
	switch b {
	case 0x18, 0x1a: // CAN / SUB abort
		return i + 1, true
	case 0x1b:
		if isTmux && i+1 < len(s) && s[i+1] == 0x1b {
			return i + 2, false
		}
		if i+1 < len(s) && s[i+1] == '\\' {
			return i + 2, true
		}
	}
	return i + 1, false
}

func csiLength(s string) int {
	for i := range len(s) {
		if s[i] == 0x1b {
			return i
		}
		if s[i] >= 0x40 && s[i] <= 0x7e {
			return i + 1
		}
	}
	return len(s)
}

func oscLength(s string) int {
	for i, r := range s {
		if r == 0x9c {
			return i + 2
		}
		if s[i] == 7 || s[i] == 0x9c {
			return i + 1
		}
		if s[i] == 0x1b {
			if i+1 < len(s) && s[i+1] == '\\' {
				return i + 2
			}
			return i
		}
	}
	return len(s)
}

// capCombining enforces security.MaxCombining consecutive NSM marks across
// escape-divided text runs at the WASM boundary.
func capCombining(s string, comb *int) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		*comb = 0
		return s
	}
	runes := []rune(s)
	out := runes[:0]
	for _, r := range runes {
		if ucd.LookupBidi(r) == ucd.BidiNSM {
			*comb++
			if *comb > security.MaxCombining {
				continue
			}
		} else {
			*comb = 0
		}
		out = append(out, r)
	}
	if len(out) == len(runes) {
		return s
	}
	return string(out)
}
