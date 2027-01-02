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
	"github.com/Mido191020/bayan-v2/internal/ucd"
	"github.com/Mido191020/bayan-v2/internal/width"
	"github.com/Mido191020/bayan-v2/pkg/bidi"
)

// prepareShapedRunes runs the shared document pipeline (unshape -> pre-isolate -> shape).
func prepareShapedRunes(clean []rune) []rune {
	unshaped := ishaper.UnshapePresentationForms(clean, nil)
	isolated := isolate.PreIsolate(string(unshaped))

	var shapeScr ishaper.Scratch
	glyphs := ishaper.Shape([]rune(isolated), &shapeScr)
	shaped := make([]rune, len(glyphs))
	for i, g := range glyphs {
		shaped[i] = g.Rune
	}
	return shaped
}

func finalizeSingleLine(shaped []rune, dir bidi.ParagraphDir) string {
	var bidiScr ibidi.Scratch
	vis, _ := ibidi.ReorderLogicalToVisual(shaped, dir, &bidiScr)

	out := make([]rune, 0, len(vis))
	for _, r := range vis {
		if !isBidiFormatControl(r) {
			out = append(out, r)
		}
	}
	return string(reorderCombiningMarksForPDF(out))
}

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
	return finalizeSingleLine(prepareShapedRunes(clean), dir)
}

// reorderCombiningMarksForPDF moves trailing Arabic combining marks (JoinT)
// immediately before their preceding base glyph so LTR fixed-glyph PDF
// renderers (e.g. gopdf/fpdf without OpenType GPOS) align tashkeel over/under
// the intended letter. Leading orphan marks without a base are preserved in place.
func reorderCombiningMarksForPDF(runes []rune) []rune {
	out := make([]rune, 0, len(runes))
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if ucd.LookupJoin(r) == ucd.JoinT && len(out) > 0 {
			baseIdx := len(out) - 1
			for baseIdx > 0 && ucd.LookupJoin(out[baseIdx]) == ucd.JoinT {
				baseIdx--
			}
			// Guard: if input starts with orphan combining marks (no preceding base), do not reorder.
			if ucd.LookupJoin(out[baseIdx]) == ucd.JoinT {
				out = append(out, r)
				continue
			}
			// Insert r right before the base glyph (preserving mark order).
			out = append(out, 0)
			copy(out[baseIdx+1:], out[baseIdx:])
			out[baseIdx] = r
			continue
		}
		out = append(out, r)
	}
	return out
}

// WrapAndShape wraps logical text to maxCols display cells using UAX #9 §3.4
// paragraph-level BiDi resolution before line breaking, preserving intentional
// leading indentation and keeping combining/Lam-Alef clusters atomic.
func WrapAndShape(text string, maxCols int, dir bidi.ParagraphDir) []string {
	if text == "" {
		return nil
	}
	normalized := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	rawLines := strings.Split(normalized, "\n")
	var out []string
	for _, raw := range rawLines {
		if maxCols <= 0 {
			out = append(out, ShapeLine(raw, dir))
			continue
		}
		out = append(out, wrapAndShapeParagraph(raw, maxCols, dir)...)
	}
	return out
}

func wrapAndShapeParagraph(raw string, maxCols int, dir bidi.ParagraphDir) []string {
	clean := sanitizeForDocument([]rune(raw))
	if len(clean) == 0 {
		return []string{""}
	}
	if dir != bidi.DirRTL && ibidi.IsASCIIRunes(clean) {
		return wrapASCIIPreservingIndent(string(clean), maxCols)
	}

	shaped := prepareShapedRunes(clean)
	spans := wrapShapedRunes(shaped, maxCols)
	if len(spans) <= 1 {
		return []string{finalizeSingleLine(shaped, dir)}
	}

	classes := make([]ucd.BidiClass, len(shaped))
	for i, r := range shaped {
		classes[i] = ucd.LookupBidi(r)
	}
	var bidiScr ibidi.Scratch
	paraLevels, _, paraLevel := ibidi.ReorderClasses(classes, dir, &bidiScr)

	out := make([]string, 0, len(spans))
	for _, sp := range spans {
		seg := shaped[sp.start:sp.end]
		segLevels := make([]uint8, len(seg))
		copy(segLevels, paraLevels[sp.start:sp.end])
		segOrig := classes[sp.start:sp.end]
		out = append(out, finalizeWrappedLine(seg, segLevels, segOrig, paraLevel))
	}
	return out
}

type runeSpan struct {
	start int
	end   int
}

func isCombiningOrMark(r rune) bool {
	if isBidiFormatControl(r) {
		return false
	}
	return ucd.LookupJoin(r) == ucd.JoinT || width.RuneWidth(r) == 0
}

func cellWidthForWrap(r rune) int {
	if isBidiFormatControl(r) {
		return 0
	}
	w := width.RuneWidth(r)
	if w < 0 {
		return 0
	}
	return w
}

// wrapShapedRunes wraps already-shaped logical runes to maxCols display cells,
// preserving leading indentation and keeping combining marks glued to their base.
func wrapShapedRunes(runes []rune, maxCols int) []runeSpan {
	n := len(runes)
	if n == 0 {
		return []runeSpan{{0, 0}}
	}
	var spans []runeSpan
	i := 0
	firstLine := true
	for i < n {
		// On continuation lines, skip inter-word break spaces.
		if !firstLine {
			for i < n && runes[i] == ' ' {
				i++
			}
			if i >= n {
				break
			}
		}
		lineStart := i
		lineW := 0
		lastBreak := -1

		// Preserve leading indentation on the first line as long as it fits.
		if firstLine {
			for i < n && runes[i] == ' ' && lineW+1 <= maxCols {
				lineW++
				i++
			}
		}

		for i < n {
			if runes[i] == ' ' {
				// Record break point before space only if we already have content.
				if i > lineStart && lineW > 0 {
					lastBreak = i
				}
				if lineW+1 > maxCols && i > lineStart {
					break
				}
				lineW++
				i++
				continue
			}

			// Measure next atomic cluster (base rune + any trailing combining marks / zero-width controls).
			clusterEnd := i + 1
			for clusterEnd < n && (isCombiningOrMark(runes[clusterEnd]) || isBidiFormatControl(runes[clusterEnd])) {
				clusterEnd++
			}
			cw := 0
			for k := i; k < clusterEnd; k++ {
				cw += cellWidthForWrap(runes[k])
			}

			if lineW+cw <= maxCols {
				lineW += cw
				i = clusterEnd
				continue
			}

			// Overflow: prefer breaking at the last whitespace boundary on this line.
			if lastBreak > lineStart {
				spans = append(spans, runeSpan{lineStart, lastBreak})
				i = lastBreak + 1
				firstLine = false
				goto nextLine
			}

			// Overlong single word: flush accumulated clusters if non-empty, else emit this single cluster.
			if i > lineStart {
				spans = append(spans, runeSpan{lineStart, i})
				firstLine = false
				goto nextLine
			}
			spans = append(spans, runeSpan{lineStart, clusterEnd})
			i = clusterEnd
			firstLine = false
			goto nextLine
		}

		if i > lineStart {
			end := i
			if !firstLine {
				for end > lineStart && runes[end-1] == ' ' {
					end--
				}
			}
			if end > lineStart {
				spans = append(spans, runeSpan{lineStart, end})
			}
			firstLine = false
		}
	nextLine:
	}
	if len(spans) == 0 {
		return []runeSpan{{0, 0}}
	}
	return spans
}

func wrapASCIIPreservingIndent(s string, maxCols int) []string {
	runes := []rune(s)
	spans := wrapShapedRunes(runes, maxCols)
	out := make([]string, len(spans))
	for i, sp := range spans {
		out[i] = string(runes[sp.start:sp.end])
	}
	return out
}

// finalizeWrappedLine applies UAX #9 L1 (trailing whitespace reset), L2 (level
// span reversal), L4 (mirroring at odd levels), BiDi control stripping, and PDF
// combining-mark alignment to a single wrapped line using paragraph-resolved levels.
func finalizeWrappedLine(seg []rune, levels []uint8, orig []ucd.BidiClass, paraLevel uint8) string {
	n := len(seg)
	if n == 0 {
		return ""
	}
	// L1 rule 4: reset trailing WS / FSI / LRI / RLI / PDI / BN at end of wrapped line.
	for i := n - 1; i >= 0; i-- {
		switch orig[i] {
		case ucd.BidiWS, ucd.BidiFSI, ucd.BidiLRI, ucd.BidiRLI, ucd.BidiPDI, ucd.BidiBN, ucd.BidiS, ucd.BidiB:
			levels[i] = paraLevel
		default:
			goto doneL1
		}
	}
doneL1:
	// L1 rule 3: reset WS/isolates immediately before S or B.
	for i := 0; i < n; i++ {
		if orig[i] == ucd.BidiS || orig[i] == ucd.BidiB {
			levels[i] = paraLevel
			for j := i - 1; j >= 0; j-- {
				switch orig[j] {
				case ucd.BidiWS, ucd.BidiFSI, ucd.BidiLRI, ucd.BidiRLI, ucd.BidiPDI, ucd.BidiBN:
					levels[j] = paraLevel
				default:
					goto nextSB
				}
			}
		}
	nextSB:
	}

	// L2: find maxLevel and minOddLevel, then reverse contiguous spans >= lv.
	order := make([]int, n)
	var maxLv uint8
	minOdd := uint8(255)
	for i, lv := range levels {
		order[i] = i
		if lv > maxLv {
			maxLv = lv
		}
		if lv%2 == 1 && lv < minOdd {
			minOdd = lv
		}
	}
	if minOdd <= maxLv {
		for lv := maxLv; lv >= minOdd; lv-- {
			for i := 0; i < n; {
				if levels[order[i]] < lv {
					i++
					continue
				}
				j := i + 1
				for j < n && levels[order[j]] >= lv {
					j++
				}
				for l, r := i, j-1; l < r; l, r = l+1, r-1 {
					order[l], order[r] = order[r], order[l]
				}
				i = j
			}
			if lv == 0 {
				break
			}
		}
	}

	// L3/L4 + strip invisible BiDi controls.
	out := make([]rune, 0, n)
	for _, idx := range order {
		r := seg[idx]
		if isBidiFormatControl(r) {
			continue
		}
		if levels[idx]%2 == 1 {
			if m, ok := ucd.LookupMirror(r); ok {
				r = m
			}
		}
		out = append(out, r)
	}
	return string(reorderCombiningMarksForPDF(out))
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
