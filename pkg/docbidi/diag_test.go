package docbidi_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Mido191020/bayan-v2/pkg/bidi"
	"github.com/Mido191020/bayan-v2/pkg/docbidi"
)

func TestDiagnoseLineSeparatesFontShapingBidiAndEscapesHTML(t *testing.T) {
	ar := docbidi.DiagnoseLine("01", "الإجمالي (15%): SAR 1,250.50", 24, bidi.DirAuto)
	if !ar.NeedsShaping || !ar.NeedsBidi || !ar.RequiresPresentationFormsFont {
		t.Fatalf("expected shaping+bidi+font flags for Arabic invoice, got %+v", ar)
	}
	if len(ar.Wrapped) == 0 {
		t.Fatalf("expected wrapped output when maxCols=24")
	}

	ltr := docbidi.DiagnoseLine("10", "Refund USD 42.50 / SKU-108", 0, bidi.DirAuto)
	if ltr.NeedsShaping || ltr.NeedsBidi || ltr.RequiresPresentationFormsFont {
		t.Fatalf("expected pure LTR control to need no RTL flags, got %+v", ltr)
	}

	xss := docbidi.DiagnoseLine("xss", "<script>alert(1)</script> \u202e1250.50", 0, bidi.DirRTL)
	if !xss.HadSpoofingControls {
		t.Fatalf("expected HadSpoofingControls=true for RLO input")
	}
	report := docbidi.RenderDiagnosticHTML([]docbidi.DiagResult{ar, ltr, xss})
	if strings.Contains(report, "<script>") {
		t.Fatalf("RenderDiagnosticHTML failed to escape HTML script tag")
	}
	if strings.Contains(report, "http://") || strings.Contains(report, "https://") {
		t.Fatalf("RenderDiagnosticHTML must be zero-CDN (no external URLs)")
	}
	if !strings.Contains(report, "Font: U+FE70-FEFF") || !strings.Contains(report, "LTR Control") {
		t.Fatalf("RenderDiagnosticHTML missing expected layer tags")
	}
}

func TestDiagnoseLineHardeningCapsCRLFAndCSVSafe(t *testing.T) {
	big := strings.Repeat("a", 2<<20)
	r := docbidi.DiagnoseLine("big", big, 99999, bidi.DirLTR)
	if len(r.Logical) > 1<<20 {
		t.Fatalf("expected logical capped to 1 MiB, got %d", len(r.Logical))
	}

	a := docbidi.DiagnoseLine("id", "x\r\ny", 0, bidi.DirLTR)
	b := docbidi.DiagnoseLine("id", "x\ny", 0, bidi.DirLTR)
	if a.Logical != b.Logical || a.Visual != b.Visual {
		t.Fatalf("CRLF drift detected: %+v vs %+v", a, b)
	}

	for _, in := range []string{"=1+1", "+cmd", "-10", "@SUM(A1)", "\tab", "\rcd"} {
		if got := docbidi.CSVSafe(in); !strings.HasPrefix(got, "'") {
			t.Errorf("CSVSafe(%q) = %q, expected leading apostrophe", in, got)
		}
	}
	if got := docbidi.CSVSafe("SAR 1,250.50"); got != "SAR 1,250.50" {
		t.Errorf("CSVSafe altered safe value: %q", got)
	}
}

func TestS17ADiagBreakerHardening(t *testing.T) {
	t.Run("spoofing-controls-include-isolates-and-directional-marks", func(t *testing.T) {
		spoofs := []struct {
			name string
			in   string
		}{
			{"LRI-PDI", "سعر\u2066فاتورة\u2069: 123"},
			{"RLI-PDI", "total \u20671250\u2069 SAR"},
			{"FSI-PDI", "item \u2068abc\u2069"},
			{"LRM", "123\u200E456"},
			{"RLM", "مرحبا\u200F123"},
			{"ALM", "\u061C123 مرحبا"},
		}
		for _, tc := range spoofs {
			r := docbidi.DiagnoseLine(tc.name, tc.in, 0, bidi.DirAuto)
			if !r.HadSpoofingControls {
				t.Errorf("%s: expected HadSpoofingControls=true, got false", tc.name)
			}
		}
	})

	t.Run("utf8-safe-truncation-at-1MiB-boundary", func(t *testing.T) {
		// 1 ASCII byte + 2-byte Arabic runes puts byte 1<<20 in the middle of a 2-byte rune.
		in := "a" + strings.Repeat("س", (1<<20)/2+5)
		r := docbidi.DiagnoseLine("utf8-cut", in, 0, bidi.DirAuto)
		if !utf8.ValidString(r.Logical) {
			t.Fatalf("DiagnoseLine produced invalid UTF-8 after 1MiB truncation (len=%d)", len(r.Logical))
		}
		if len(r.Logical) > 1<<20 {
			t.Fatalf("Logical exceeded 1MiB cap: %d", len(r.Logical))
		}
	})

	t.Run("persian-digits-need-bidi-and-pure-arabic-does-not-false-positive", func(t *testing.T) {
		fa := docbidi.DiagnoseLine("fa-digits", "سعر: ۱۲۵۰٫۵۰", 0, bidi.DirRTL)
		if !fa.NeedsBidi {
			t.Errorf("expected NeedsBidi=true for Persian digits U+06F0..06F9, got false")
		}
		pureAr := docbidi.DiagnoseLine("pure-ar", "مرحبا بالعالم", 0, bidi.DirRTL)
		if pureAr.NeedsBidi {
			t.Errorf("expected NeedsBidi=false for pure Arabic with no LTR/digits, got true")
		}
		if !pureAr.NeedsShaping {
			t.Errorf("expected NeedsShaping=true for pure Arabic, got false")
		}
	})

	t.Run("csvsafe-catches-leading-whitespace-formula-bypass", func(t *testing.T) {
		for _, in := range []string{" =1+1", "  +cmd", " @SUM(A1)", " -10"} {
			if got := docbidi.CSVSafe(in); !strings.HasPrefix(got, "'") {
				t.Errorf("CSVSafe(%q) = %q, expected leading apostrophe", in, got)
			}
		}
	})
}
