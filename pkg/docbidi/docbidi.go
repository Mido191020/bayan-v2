// Package docbidi prepares logical UTF-8 Arabic, Persian, Urdu, Pashto, and
// mixed LTR/RTL text for fixed-glyph PDF engines (fpdf, maroto, pdfcpu,
// pdf-lib, jsPDF) and ESC/POS thermal receipt printers.
//
// Pipeline order (normative):
//  1. Sanitize C0/Tag/RLO spoofing controls
//  2. Unshape any legacy Arabic presentation forms (idempotency)
//  3. Wrap logical lines FIRST (prevents vertical line inversion)
//  4. Isolate inline LTR technical/date tokens (LRI..PDI)
//  5. Apply 8-script Perso-Arabic contextual shaping (incl. Lam-Alef)
//  6. Apply Unicode 18.0.0 UAX #9 BiDi reordering
//  7. Strip BiDi format controls (zero tofu boxes in PDF/ESC-POS renderers)
package docbidi

import (
	"strings"

	ibidi "github.com/Mido191020/bayan-v2/internal/bidi"
	"github.com/Mido191020/bayan-v2/internal/isolate"
	"github.com/Mido191020/bayan-v2/internal/security"
	ishaper "github.com/Mido191020/bayan-v2/internal/shaper"
	"github.com/Mido191020/bayan-v2/internal/width"
	"github.com/Mido191020/bayan-v2/pkg/bidi"
)

// ShapeLine sanitizes, shapes, and reorders a single logical line for PDF or
// thermal receipt output, stripping invisible BiDi format controls so
// fixed-glyph renderers never draw tofu boxes.
func ShapeLine(line string, dir bidi.ParagraphDir) string {
	if line == "" {
		return ""
	}
	clean := sanitizeForDocument([]rune(line))
	if len(clean) == 0 {
		return ""
	}
	if dir != bidi.DirRTL && ibidi.IsASCIIRunes(clean) {
		return string(clean)
	}

	unshaped := ishaper.UnshapePresentationForms(clean, nil)
	isolated := isolate.PreIsolate(string(unshaped))

	var shapeScr ishaper.Scratch
	glyphs := ishaper.Shape([]rune(isolated), &shapeScr)
	visIn := make([]rune, len(glyphs))
	for i, g := range glyphs {
		visIn[i] = g.Rune
	}

	var bidiScr ibidi.Scratch
	vis, _ := ibidi.ReorderLogicalToVisual(visIn, dir, &bidiScr)

	out := make([]rune, 0, len(vis))
	for _, r := range vis {
		if !isBidiFormatControl(r) {
			out = append(out, r)
		}
	}
	return string(out)
}

// WrapAndShape wraps logical text to maxCols display cells FIRST, then shapes
// and reorders each wrapped line independently so multi-line Arabic paragraphs
// keep their top-to-bottom reading order.
func WrapAndShape(text string, maxCols int, dir bidi.ParagraphDir) []string {
	if text == "" {
		return nil
	}
	rawLines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var out []string
	for _, raw := range rawLines {
		if maxCols <= 0 {
			out = append(out, ShapeLine(raw, dir))
			continue
		}
		for _, wrapped := range wrapLogical(raw, maxCols) {
			out = append(out, ShapeLine(wrapped, dir))
		}
	}
	return out
}

// FormatReceiptRow formats a two-column RTL receipt row (e.g., Arabic item
// label on the visual right, LTR price such as "SAR 18.50" on the visual left)
// padded to cols display columns. If label+value exceeds cols, the label is
// truncated in logical order before shaping so the price is never truncated.
func FormatReceiptRow(label, value string, cols int) string {
	left := ShapeLine(value, bidi.DirLTR)
	lw := displayWidth(left)
	right := ShapeLine(label, bidi.DirRTL)
	rw := displayWidth(right)
	if cols > 0 && lw+1+rw > cols {
		budget := max(0, cols-lw-1)
		right = ShapeLine(truncateLogicalToShapedWidth(label, budget), bidi.DirRTL)
		rw = displayWidth(right)
	}
	if right == "" {
		return left
	}
	gap := max(1, cols-lw-rw)
	return left + strings.Repeat(" ", gap) + right
}

func sanitizeForDocument(in []rune) []rune {
	ctrl := security.SanitizeControlRunes(in, nil)
	san := security.SanitizeRunes(ctrl, nil)
	// Strip explicit BiDi overrides/embeddings (LRE/RLE/PDF/LRO/RLO) so Trojan
	// Source payloads cannot spoof invoice amounts or dates.
	out := make([]rune, 0, len(san))
	for _, r := range san {
		if r >= 0x202A && r <= 0x202E {
			continue
		}
		out = append(out, r)
	}
	return out
}

func isBidiFormatControl(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) ||
		(r >= 0x2066 && r <= 0x2069) ||
		r == 0x200E || r == 0x200F || r == 0x061C
}

func displayWidth(s string) int {
	total := 0
	for _, r := range s {
		w := width.RuneWidth(r)
		if w > 0 {
			total += w
		}
	}
	return total
}

func shapedWidth(s string) int {
	clean := sanitizeForDocument([]rune(s))
	if len(clean) == 0 {
		return 0
	}
	unshaped := ishaper.UnshapePresentationForms(clean, nil)
	var scr ishaper.Scratch
	glyphs := ishaper.Shape(unshaped, &scr)
	total := 0
	for _, g := range glyphs {
		if isBidiFormatControl(g.Rune) {
			continue
		}
		if w := width.RuneWidth(g.Rune); w > 0 {
			total += w
		}
	}
	return total
}

func truncateLogicalToShapedWidth(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	runes := []rune(s)
	for len(runes) > 0 && shapedWidth(string(runes)) > maxW {
		runes = runes[:len(runes)-1]
	}
	return strings.TrimSpace(string(runes))
}

func wrapLogical(line string, maxCols int) []string {
	words := strings.Fields(line)
	if len(words) == 0 {
		return []string{""}
	}
	var lines []string
	var cur strings.Builder
	curW := 0
	flush := func() {
		if cur.Len() > 0 {
			lines = append(lines, cur.String())
			cur.Reset()
			curW = 0
		}
	}
	for _, word := range words {
		w := shapedWidth(word)
		if w > maxCols {
			flush()
			lines = append(lines, hardSplit(word, maxCols)...)
			continue
		}
		if curW == 0 {
			cur.WriteString(word)
			curW = w
			continue
		}
		if curW+1+w <= maxCols {
			cur.WriteByte(' ')
			cur.WriteString(word)
			curW += 1 + w
			continue
		}
		flush()
		cur.WriteString(word)
		curW = w
	}
	flush()
	return lines
}

func hardSplit(word string, maxCols int) []string {
	var out []string
	var cur strings.Builder
	curW := 0
	for _, r := range word {
		rw := width.RuneWidth(r)
		if rw < 0 {
			rw = 0
		}
		if curW+rw > maxCols && cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
			curW = 0
		}
		cur.WriteRune(r)
		curW += rw
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}
