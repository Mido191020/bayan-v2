package main

import (
	"slices"
	"strings"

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
	if flags&passthrough != 0 {
		return line
	}
	var out strings.Builder
	out.Grow(len(line))
	var shape shaper.Scratch
	var reorder bidi.Scratch
	var budget bidi.IsolateBudget
	var cells int64
	var comb int
	clipped := false
	for len(line) > 0 {
		text, rest, esc := strings.Cut(line, "\x1b")
		if text != "" && !clipped {
			cells, clipped = writeTextRun(&out, text, flags, &shape, &reorder, &budget, cells, int64(cols), &comb)
		}
		if !esc {
			break
		}
		n := escapeLength(rest)
		if flags&preserve != 0 && (flags&sanitize == 0 || !unsafeQuery(rest[:n])) {
			out.WriteByte(0x1b)
			out.WriteString(rest[:n])
		}
		line = rest[n:]
	}
	return out.String()
}

func writeTextRun(out *strings.Builder, text string, flags uint32, shape *shaper.Scratch, reorder *bidi.Scratch, budget *bidi.IsolateBudget, cells, cols int64, comb *int) (int64, bool) {
	if flags&sanitize != 0 {
		text = string(security.SanitizeControlRunes(security.SanitizeRunes([]rune(text), nil), nil))
	}
	text = capCombining(text, comb)
	parts := []string{text}
	if flags&barriers != 0 {
		parts = isolate.SplitBarriers(text)
	}
	clipped := false
	for _, part := range parts {
		if clipped {
			break
		}
		visual := visualRun(part, flags, shape, reorder, budget)
		cells, clipped = writeClusters(out, visual, cells, cols)
	}
	return cells, clipped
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
	if strings.HasPrefix(seq, "[") && strings.HasSuffix(seq, "t") {
		op, _, _ := strings.Cut(seq[1:len(seq)-1], ";")
		return strings.TrimLeft(op, "0") == "21"
	}
	if strings.HasPrefix(seq, "]") {
		op, body, _ := strings.Cut(seq[1:], ";")
		body = strings.TrimSuffix(strings.TrimSuffix(body, "\a"), "\x1b\\")
		return strings.TrimLeft(op, "0") == "52" && (body == "?" || strings.HasSuffix(body, ";?"))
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
		if s[i] == 0x1b {
			if i+1 < len(s) && s[i+1] == '\\' {
				return i + 2
			}
			return i
		}
	}
	return len(s)
}
