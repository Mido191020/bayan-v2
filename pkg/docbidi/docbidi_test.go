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

func TestShapeLineTashkeelJoiningAndPDFAlignment(t *testing.T) {
	got := docbidi.ShapeLine("بِسْمِ", bidi.DirRTL)
	// Expected visual order for LTR PDF sinks:
	//   [kasra U+0650, final Meem U+FEE2, sukun U+0652, medial Seen U+FEB4, kasra U+0650, initial Beh U+FE91]
	want := string([]rune{0x0650, 0xFEE2, 0x0652, 0xFEB4, 0x0650, 0xFE91})
	if got != want {
		t.Fatalf("ShapeLine(بِسْمِ) = %x, want %x", []rune(got), []rune(want))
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

func TestS16ParagraphBidiIndentAndClusterHardSplit(t *testing.T) {
	t.Run("gemini-31087-wrapped-punctuation-uses-paragraph-bidi", func(t *testing.T) {
		// Counterexample from Gemini CLI #31087:
		// Per-line DirAuto resolves ',' at EOL as level 1 (RTL) -> ",foo ﺎﺒﺣﺮﻣ".
		// Paragraph-level UAX #9 §3.4 keeps ',' at level 2 (LTR) -> "foo, ﺎﺒﺣﺮﻣ".
		lines := docbidi.WrapAndShape("مرحبا foo, bar", 12, bidi.DirAuto)
		if len(lines) != 2 {
			t.Fatalf("expected 2 wrapped lines, got %d: %q", len(lines), lines)
		}
		wantLine0 := "foo, " + docbidi.ShapeLine("مرحبا", bidi.DirRTL)
		if lines[0] != wantLine0 {
			t.Errorf("line 0 = %q, want %q (wrapped comma migrated to wrong visual side)", lines[0], wantLine0)
		}
		if lines[1] != "bar" {
			t.Errorf("line 1 = %q, want %q", lines[1], "bar")
		}
	})

	t.Run("paolo-perrone-ltr-sentence-quoting-rtl-preserves-ltr-order", func(t *testing.T) {
		in := `Added the label "مرحبا" to header.tsx, then ran the tests.`
		lines := docbidi.WrapAndShape(in, 32, bidi.DirAuto)
		joined := strings.Join(lines, " ")
		if !strings.HasPrefix(joined, `Added the label "`) {
			t.Errorf("LTR prefix scrambled on wrapped LTR-with-RTL-quote: %q (lines=%q)", joined, lines)
		}
		if !strings.Contains(joined, "header.tsx") || !strings.HasSuffix(joined, "ran the tests.") {
			t.Errorf("LTR clause order corrupted: %q (lines=%q)", joined, lines)
		}
	})

	t.Run("preserves-intentional-leading-indentation", func(t *testing.T) {
		// strings.Fields destroyed leading indentation.
		lines := docbidi.WrapAndShape("  مرحبا", 20, bidi.DirLTR)
		if len(lines) != 1 {
			t.Fatalf("expected 1 line, got %q", lines)
		}
		if !strings.HasPrefix(lines[0], "  ") {
			t.Errorf("leading 2-space indentation lost: got %q", lines[0])
		}
	})

	t.Run("hard-split-never-orphans-tashkeel-or-splits-lam-alef", func(t *testing.T) {
		// "بِسْمِ" shaped has 3 base letters + 3 combining marks (width 3).
		// Splitting at maxCols=2 must keep every combining mark attached to its base,
		// never leaving a line with only combining marks or losing marks.
		lines := docbidi.WrapAndShape("بِسْمِ", 2, bidi.DirRTL)
		if len(lines) != 2 {
			t.Fatalf("expected 2 lines for width-3 word at maxCols=2, got %d: %q", len(lines), lines)
		}
		// Line 0 should be "بِسْ" (2 base glyphs + 2 marks), line 1 "مِ" (1 base + 1 mark).
		want0 := docbidi.ShapeLine("بِسْ", bidi.DirRTL)
		want1 := docbidi.ShapeLine("مِ", bidi.DirRTL)
		// Note: shaping across hardSplit preserves contextual form on the paragraph; check mark counts & base counts.
		countMarks := func(s string) (bases, marks int) {
			for _, r := range s {
				if r >= 0x064B && r <= 0x065F {
					marks++
				} else {
					bases++
				}
			}
			return
		}
		b0, m0 := countMarks(lines[0])
		b1, m1 := countMarks(lines[1])
		if b0 != 2 || m0 != 2 || b1 != 1 || m1 != 1 {
			t.Errorf("hardSplit broke combining clusters: line0=(bases=%d,marks=%d %q) line1=(bases=%d,marks=%d %q); ref=(%q, %q)", b0, m0, lines[0], b1, m1, lines[1], want0, want1)
		}

		// Lam-Alef pair ("لا") must stay ligated (U+FEFB) even when hard-split at width 1.
		laLines := docbidi.WrapAndShape("لالا", 1, bidi.DirRTL)
		if len(laLines) != 2 {
			t.Fatalf("expected 2 ligated Lam-Alef lines for 'لالا' at maxCols=1, got %d: %q", len(laLines), laLines)
		}
		for i, l := range laLines {
			if !strings.ContainsRune(l, '\ufefb') && !strings.ContainsRune(l, '\ufefc') {
				t.Errorf("line %d split Lam-Alef ligature instead of keeping it atomic: %q (%x)", i, l, []rune(l))
			}
		}
	})

	t.Run("orphan_leading_combining_marks_and_bare_CR", func(t *testing.T) {
		// Orphan leading combining marks must not be reversed or panic.
		got := docbidi.ShapeLine("\u064E\u0650", bidi.DirLTR)
		if got != "\u064E\u0650" {
			t.Fatalf("orphan combining marks mutated: got %x want [064e 0650]", []rune(got))
		}
		// Bare \r must split lines identically to \r\n and \n.
		crLines := docbidi.WrapAndShape("abc\rdef", 10, bidi.DirLTR)
		if len(crLines) != 2 || crLines[0] != "abc" || crLines[1] != "def" {
			t.Fatalf("bare CR line break failed: got %q", crLines)
		}
	})
}
