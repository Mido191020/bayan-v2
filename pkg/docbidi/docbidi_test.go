package docbidi_test

import (
	"strings"
	"testing"

	"github.com/Mido191020/bayan-v2/pkg/bidi"
	"github.com/Mido191020/bayan-v2/pkg/docbidi"
)

func hasBidiFormatControl(s string) bool {
	for _, r := range s {
		if (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069) || r == 0x200E || r == 0x200F || r == 0x061C {
			return true
		}
	}
	return false
}

func TestZATCAInvoiceLinePreservesNumbersDatesIBANAndShapesArabic(t *testing.T) {
	cases := []struct {
		name      string
		in        string
		mustKeep  []string
		mustNotBe []string
	}{
		{
			name:      "vat-and-sar-amount",
			in:        "الإجمالي شامل الضريبة (15%): SAR 1,250.50",
			mustKeep:  []string{"1,250.50", "SAR", "15"},
			mustNotBe: []string{"05.052,1", "RAS", "51"},
		},
		{
			name:      "iso-date-and-sku",
			in:        "تاريخ الفاتورة 2026-12-27 رقم INV-2026-0042",
			mustKeep:  []string{"2026-12-27", "INV-2026-0042"},
			mustNotBe: []string{"72-21-6202", "2400-6202-VNI"},
		},
		{
			name:      "saudi-vat-and-iban",
			in:        "الرقم الضريبي 310123456700003 آيبان SA4420000001234567891234",
			mustKeep:  []string{"310123456700003", "SA4420000001234567891234"},
			mustNotBe: []string{"300007654321013", "4321987654321000000244AS"},
		},
		{
			name:     "lam-alef-and-pashto-urdu",
			in:       "لا توجد ضريبة — پښتو — اردو",
			mustKeep: []string{"\ufefb"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := docbidi.ShapeLine(tc.in, bidi.DirAuto)
			if hasBidiFormatControl(got) {
				t.Errorf("ShapeLine leaked BiDi format control (causes PDF/ESC-POS tofu): %q", got)
			}
			for _, sub := range tc.mustKeep {
				if !strings.Contains(got, sub) {
					t.Errorf("ShapeLine(%q) = %q, missing %q", tc.in, got, sub)
				}
			}
			for _, bad := range tc.mustNotBe {
				if strings.Contains(got, bad) {
					t.Errorf("ShapeLine(%q) = %q, unexpectedly contains reversed token %q", tc.in, got, bad)
				}
			}
		})
	}
}

func TestWrapAndShapePreservesLogicalTopToBottomOrder(t *testing.T) {
	// Long Arabic invoice note wrapped to 20 columns must keep the first logical
	// words ("فاتورة") on line 0 and the final logical words ("الرياض") on the last line.
	in := "فاتورة ضريبية مبسطة شركة بيان الرياض"
	lines := docbidi.WrapAndShape(in, 20, bidi.DirRTL)
	if len(lines) < 2 {
		t.Fatalf("expected >= 2 wrapped lines at width 20, got %d: %q", len(lines), lines)
	}
	firstLine := lines[0]
	lastLine := lines[len(lines)-1]

	// "فاتورة" shaped contains Feh initial U+FED3; "الرياض" contains Alef/Lam/Reh/Yeh/Alef/Dad.
	// Verify logical first word is NOT pushed to the last line (vertical inversion bug).
	firstWordShaped := docbidi.ShapeLine("فاتورة", bidi.DirRTL)
	lastWordShaped := docbidi.ShapeLine("الرياض", bidi.DirRTL)
	if !strings.Contains(firstLine, firstWordShaped) {
		t.Errorf("line 0 missing first logical word %q: lines=%q", firstWordShaped, lines)
	}
	if !strings.Contains(lastLine, lastWordShaped) {
		t.Errorf("last line missing final logical word %q: lines=%q", lastWordShaped, lines)
	}
	for i, l := range lines {
		if hasBidiFormatControl(l) {
			t.Errorf("wrapped line %d leaked BiDi format control: %q", i, l)
		}
	}
}

func TestSanitizesTrojanSourceRLOAndUnicodeTagsInBills(t *testing.T) {
	hostile := "المجموع: \u202e1250.50\u202c SAR\U000E0041"
	got := docbidi.ShapeLine(hostile, bidi.DirRTL)
	if hasBidiFormatControl(got) {
		t.Fatalf("hostile RLO/PDF leaked into visual output: %q", got)
	}
	if strings.ContainsRune(got, '\U000E0041') {
		t.Fatalf("Unicode Tag U+E0041 leaked into visual output: %q", got)
	}
	if !strings.Contains(got, "1250.50") || strings.Contains(got, "05.0521") {
		t.Fatalf("invoice amount spoofed by RLO: got %q", got)
	}
}

func TestPresentationFormIdempotency(t *testing.T) {
	logical := "لا توجد أخطاء 2026-12-27"
	alreadyShaped := "\ufefb توجد أخطاء 2026-12-27"
	a := docbidi.ShapeLine(logical, bidi.DirAuto)
	b := docbidi.ShapeLine(alreadyShaped, bidi.DirAuto)
	if a != b {
		t.Errorf("presentation-form input diverged:\n  logical: %q\n  shaped:  %q", a, b)
	}
}

func TestFormatReceiptRowAlignment(t *testing.T) {
	row := docbidi.FormatReceiptRow("قهوة عربية", "SAR 18.50", 32)
	if !strings.Contains(row, "SAR 18.50") {
		t.Fatalf("receipt row lost price: %q", row)
	}
	if hasBidiFormatControl(row) {
		t.Fatalf("receipt row leaked BiDi control: %q", row)
	}
	// On RTL receipts, LTR price is on the visual left and Arabic label on the visual right.
	if !strings.HasPrefix(row, "SAR 18.50") {
		t.Errorf("expected LTR price on visual left for RTL receipt row, got %q", row)
	}
}

func TestDog39BreakerEdgeCases(t *testing.T) {
	t.Run("overlong-IBAN-hard-splits-within-maxCols", func(t *testing.T) {
		iban := "SA0380000000608010167519"
		lines := docbidi.WrapAndShape(iban, 10, bidi.DirLTR)
		if len(lines) < 3 {
			t.Fatalf("expected >= 3 split lines for 24-char IBAN at width 10, got %q", lines)
		}
		for _, l := range lines {
			if len([]rune(l)) > 10 {
				t.Errorf("hard-split line exceeded 10 cols: %q", l)
			}
		}
		if strings.Join(lines, "") != iban {
			t.Errorf("lossy IBAN split: got %q", strings.Join(lines, ""))
		}
	})

	t.Run("lam-alef-wrap-uses-post-shaping-width", func(t *testing.T) {
		// 3 Lam-Alef pairs separated by spaces: logical=8 runes, shaped=5 glyphs ("ﻻ ﻻ ﻻ").
		lines := docbidi.WrapAndShape("لا لا لا", 5, bidi.DirRTL)
		if len(lines) != 1 {
			t.Fatalf("expected 1 line at width 5 after Lam-Alef collapse, got %d: %q", len(lines), lines)
		}
	})

	t.Run("receipt-row-overflow-truncates-label-never-money", func(t *testing.T) {
		row := docbidi.FormatReceiptRow("قهوة عربية فاخرة محمصة بالهيل", "SAR 1234.56", 20)
		if !strings.HasPrefix(row, "SAR 1234.56") {
			t.Fatalf("money was truncated or moved: %q", row)
		}
		if len([]rune(row)) > 20 {
			t.Fatalf("receipt row exceeded 20 cols (%d): %q", len([]rune(row)), row)
		}
	})

	t.Run("arabic-indic-amount-not-reversed", func(t *testing.T) {
		got := docbidi.ShapeLine("المجموع ١٬٢٥٠٫٥٠ ر.س", bidi.DirRTL)
		if !strings.Contains(got, "١٬٢٥٠٫٥٠") || strings.Contains(got, "٠٥٫٠٥٢٬١") {
			t.Fatalf("Arabic-Indic amount reversed: %q", got)
		}
	})
}
