package main

import (
	"slices"
	"strings"

	"github.com/Mido191020/bayan-v2/internal/bidi"
	"github.com/Mido191020/bayan-v2/internal/isolate"
	"github.com/Mido191020/bayan-v2/internal/security"
	"github.com/Mido191020/bayan-v2/internal/shaper"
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
	if flags&passthrough != 0 {
		return line
	}
	var out strings.Builder
	var shape shaper.Scratch
	var reorder bidi.Scratch
	var budget bidi.IsolateBudget
	var cells int64
	clipped := false
	for len(line) > 0 {
		text, rest, esc := strings.Cut(line, "\x1b")
		if flags&sanitize != 0 {
			text = string(security.SanitizeControlRunes(security.SanitizeRunes([]rune(text), nil), nil))
		}
		parts := []string{text}
		if flags&barriers != 0 {
			parts = isolate.SplitBarriers(text)
		}
		for _, part := range parts {
			if clipped {
				break
			}
			visual := visualRun(part, flags, &shape, &reorder, &budget)
			cells, clipped = writeClusters(&out, visual, cells, int64(cols))
		}
		if !esc {
			break
		}
		n := escapeLength(rest)
		seq := rest[:n]
		if flags&preserve != 0 && (flags&sanitize == 0 || isSafePreservedEscape(seq)) {
			out.WriteByte(0x1b)
			out.WriteString(seq)
		}
		line = rest[n:]
	}
	return out.String()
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

func isSafePreservedEscape(seq string) bool {
	if len(seq) == 0 || unsafeQuery(seq) {
		return false
	}
	switch seq[0] {
	case '[':
		return isSafeCSI(seq)
	case ']':
		return isSafeOSC(seq)
	case 'P', 'X', '^', '_', 'Z', 'c':
		return false
	default:
		return len(seq) == 1 && seq[0] >= 0x30 && seq[0] <= 0x7e
	}
}

func isSafeCSI(seq string) bool {
	if len(seq) < 2 {
		return false
	}
	last := seq[len(seq)-1]
	if last < 0x40 || last > 0x7e {
		return false
	}
	for i := 1; i < len(seq)-1; i++ {
		if seq[i] < 0x20 || seq[i] > 0x3f {
			return false
		}
	}
	return true
}

func isSafeOSC(seq string) bool {
	var body string
	switch {
	case strings.HasSuffix(seq, "\a"):
		body = seq[1 : len(seq)-1]
	case strings.HasSuffix(seq, "\x1b\\"):
		body = seq[1 : len(seq)-2]
	case strings.HasSuffix(seq, "\x9c") && len(seq) >= 2 && seq[len(seq)-2] < 0x80:
		body = seq[1 : len(seq)-1]
	default:
		return false
	}
	for i := 0; i < len(body); i++ {
		if body[i] < 0x20 || body[i] == 0x7f {
			return false
		}
	}
	return true
}

func unsafeQuery(seq string) bool {
	if strings.HasPrefix(seq, "[") && strings.HasSuffix(seq, "t") {
		params := seq[1 : len(seq)-1]
		end := 0
		for end < len(params) && params[end] >= '0' && params[end] <= '9' {
			end++
		}
		return end > 0 && strings.TrimLeft(params[:end], "0") == "21"
	}
	if strings.HasPrefix(seq, "]") {
		op, body, _ := strings.Cut(seq[1:], ";")
		switch {
		case strings.HasSuffix(body, "\a"):
			body = body[:len(body)-1]
		case strings.HasSuffix(body, "\x1b\\"):
			body = body[:len(body)-2]
		case strings.HasSuffix(body, "\x9c") && len(body) >= 2 && body[len(body)-2] < 0x80:
			body = body[:len(body)-1]
		}
		if strings.TrimLeft(op, "0") != "52" {
			return false
		}
		if idx := strings.LastIndexByte(body, ';'); idx >= 0 {
			body = body[idx+1:]
		}
		return strings.Trim(body, " \t\u061c") == "?"
	}
	return false
}

// Length after ESC, including the CSI final byte or OSC terminator.
func escapeLength(s string) int {
	if len(s) == 0 {
		return 0
	}
	switch s[0] {
	case '[':
		for i := 1; i < len(s); i++ {
			if s[i] == 0x1b {
				return i
			}
			if s[i] >= 0x40 && s[i] <= 0x7e {
				return i + 1
			}
		}
	case ']':
		return oscLength(s)
	default:
		if s[0] >= 0x30 && s[0] <= 0x7e {
			return 1
		}
		return 0
	}
	return len(s)
}

func oscLength(s string) int {
	for i := 1; i < len(s); i++ {
		if s[i] == 7 {
			return i + 1
		}
		if s[i] == 0x9c && s[i-1] < 0x80 {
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
