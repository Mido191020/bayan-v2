package docbidi

import (
	"html"
	"strings"
	"unicode/utf8"

	"github.com/Mido191020/bayan-v2/pkg/bidi"
)

// DiagResult summarizes the exact rendering layers required for a single
// logical invoice or document line, separating font-coverage requirements
// from shaping and BiDi/wrapping fixes.
type DiagResult struct {
	ID                            string   `json:"id"`
	Logical                       string   `json:"logical"`
	Visual                        string   `json:"visual"`
	Wrapped                       []string `json:"wrapped,omitempty"`
	NeedsShaping                  bool     `json:"needs_shaping"`
	NeedsBidi                     bool     `json:"needs_bidi"`
	RequiresPresentationFormsFont bool     `json:"requires_presentation_forms_font"`
	HadSpoofingControls           bool     `json:"had_spoofing_controls"`
}

const (
	maxLogicalBytes = 1 << 20 // 1 MiB per line cap (OOM/DoS guard)
	maxDiagCols     = 4096
	maxDiagRows     = 100_000
)

// CSVSafe neutralizes leading spreadsheet formula triggers (=, +, -, @, \t, \r),
// including leading-whitespace bypasses like " =1+1", for downstream CSV exporters
// without mutating DiagResult.Logical.
func CSVSafe(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	trimmed := strings.TrimLeft(s, " \t\r")
	if trimmed != "" {
		switch trimmed[0] {
		case '=', '+', '-', '@':
			return "'" + s
		}
	}
	return s
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// DiagnoseLine inspects a logical UTF-8 line and returns both its visual
// Bayan output and layer-by-layer diagnostic flags (shaping, BiDi, font
// coverage for Arabic Presentation Forms-B, and spoofing controls).
func DiagnoseLine(id, logical string, maxCols int, dir bidi.ParagraphDir) DiagResult {
	logical = truncateUTF8(logical, maxLogicalBytes)
	logical = strings.ReplaceAll(strings.ReplaceAll(logical, "\r\n", "\n"), "\r", "\n")
	if maxCols > maxDiagCols {
		maxCols = maxDiagCols
	}
	res := DiagResult{
		ID:      id,
		Logical: logical,
		Visual:  ShapeLine(logical, dir),
	}
	if maxCols > 0 {
		res.Wrapped = WrapAndShape(logical, maxCols, dir)
	}
	var hasRTL, hasLTRorDigit bool
	for _, r := range logical {
		switch {
		case isBidiFormatControl(r) || (r >= 0xE0000 && r <= 0xE007F):
			res.HadSpoofingControls = true
		case (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') ||
			(r >= '0' && r <= '9') ||
			(r >= 0x0660 && r <= 0x0669) ||
			(r >= 0x06F0 && r <= 0x06F9):
			hasLTRorDigit = true
		case isPersoArabic(r):
			hasRTL = true
		}
	}
	for _, r := range res.Visual {
		if (r >= 0xFB50 && r <= 0xFDFF) || (r >= 0xFE70 && r <= 0xFEFF) {
			res.RequiresPresentationFormsFont = true
			break
		}
	}
	res.NeedsShaping = hasRTL && res.RequiresPresentationFormsFont
	res.NeedsBidi = hasRTL && hasLTRorDigit
	return res
}

// RenderDiagnosticHTML renders a self-contained, zero-CDN, HTML-escaped
// diagnostic report comparing logical input vs. Bayan visual output and
// flagging font-coverage vs. shaping/BiDi requirements per row.
func RenderDiagnosticHTML(results []DiagResult) string {
	if len(results) > maxDiagRows {
		results = results[:maxDiagRows]
	}
	var b strings.Builder
	b.WriteString("<!DOCTYPE html><html lang=\"en\"><head><meta charset=\"utf-8\">")
	b.WriteString("<title>Bayan v2 — Arabic PDF &amp; Invoice Diagnostic Report</title>")
	b.WriteString("<style>body{font-family:system-ui,sans-serif;background:#0f1318;color:#e6edf3;padding:20px}")
	b.WriteString("table{width:100%;border-collapse:collapse;margin-top:12px}th,td{border:1px solid #2a3444;padding:8px;text-align:left;vertical-align:top}")
	b.WriteString("th{background:#171d26}.mono{font-family:ui-monospace,Consolas,monospace;white-space:pre-wrap}.tag{display:inline-block;padding:2px 6px;border-radius:4px;font-size:12px;margin:2px;background:#21262d}</style></head><body>")
	b.WriteString("<h1>Bayan v2 — Arabic PDF &amp; Invoice Diagnostic Report</h1>")
	b.WriteString("<p>Separates <strong>Font Coverage</strong> (Arabic Presentation Forms-B U+FE70-U+FEFF) from <strong>Contextual Shaping</strong> and <strong>UAX #9 BiDi / Wrap</strong> layers.</p>")
	b.WriteString("<table><thead><tr><th>ID</th><th>Logical Input</th><th>Bayan Visual Output</th><th>Layers Detected</th></tr></thead><tbody>")
	for _, r := range results {
		b.WriteString("<tr><td>")
		b.WriteString(html.EscapeString(r.ID))
		b.WriteString("</td><td class=\"mono\">")
		b.WriteString(html.EscapeString(r.Logical))
		b.WriteString("</td><td class=\"mono\">")
		b.WriteString(html.EscapeString(r.Visual))
		b.WriteString("</td><td>")
		if r.NeedsShaping {
			b.WriteString("<span class=\"tag\">Shaping</span>")
		}
		if r.NeedsBidi {
			b.WriteString("<span class=\"tag\">BiDi</span>")
		}
		if r.RequiresPresentationFormsFont {
			b.WriteString("<span class=\"tag\">Font: U+FE70-FEFF</span>")
		}
		if r.HadSpoofingControls {
			b.WriteString("<span class=\"tag\">Sanitized RLO/Tag</span>")
		}
		if !r.NeedsShaping && !r.NeedsBidi && !r.HadSpoofingControls {
			b.WriteString("<span class=\"tag\">LTR Control</span>")
		}
		b.WriteString("</td></tr>")
	}
	b.WriteString("</tbody></table></body></html>")
	return b.String()
}

func isPersoArabic(r rune) bool {
	return (r >= 0x0600 && r <= 0x06FF) ||
		(r >= 0x0750 && r <= 0x077F) ||
		(r >= 0x08A0 && r <= 0x08FF)
}
