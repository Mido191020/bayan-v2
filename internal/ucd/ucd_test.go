package ucd

import (
	"testing"
	"unicode/utf8"
)

func TestGeneratedTablesSanity(t *testing.T) {
	if UCDVersion != "18.0.0" {
		t.Fatalf("expected UCDVersion 18.0.0, got %s", UCDVersion)
	}

	cases := []struct {
		name string
		r    rune
		bidi BidiClass
		join JoinType
		w    int
	}{
		{"U+FDFD Bismillah = AL", 0xFDFD, BidiAL, JoinU, 1},
		{"U+060C Arabic Comma = CS (C01)", 0x060C, BidiCS, JoinU, 1},
		{"U+061B Arabic Semicolon = AL (C02)", 0x061B, BidiAL, JoinU, 1},
		{"U+061F Arabic Question = AL (C02)", 0x061F, BidiAL, JoinU, 1},
		{"U+0640 Tatweel = C", 0x0640, BidiAL, JoinC, 1},
		{"U+06BA Noon Ghunna = D", 0x06BA, BidiAL, JoinD, 1},
		{"U+2028 Line Sep = WS", 0x2028, BidiWS, JoinU, 1},
		{"U+06E5 Small Waw = AL width 1", 0x06E5, BidiAL, JoinU, 1},
		{"U+06E6 Small Yeh = AL width 1", 0x06E6, BidiAL, JoinU, 1},
		{"U+0649 Alef Maksura = D", 0x0649, BidiAL, JoinD, 1},
		{"U+2500 Box Drawing = ON width 1 (C13)", 0x2500, BidiON, JoinU, 1},
		{"U+FD3E Ornate Left Paren = ON (B5)", 0xFD3E, BidiON, JoinU, 1},
		{"U+FD3F Ornate Right Paren = ON (B5)", 0xFD3F, BidiON, JoinU, 1},
		{"U+202F NNBSP = CS (T012)", 0x202F, BidiCS, JoinU, 1},
		{"U+06DD End of Ayah = U", 0x06DD, BidiAN, JoinU, 0},
		{"U+FEFF BOM = BN width 0", 0xFEFF, BidiBN, JoinU, 0},
		{"U+0660 Arabic-Indic Digit Zero = AN", 0x0660, BidiAN, JoinU, 1},
		{"U+06F0 Extended Arabic-Indic Digit Zero = EN", 0x06F0, BidiEN, JoinU, 1},
		{"U+0750 Beh 3-dots = D", 0x0750, BidiAL, JoinD, 1},
		{"U+0759 Dal 2-dots = R", 0x0759, BidiAL, JoinR, 1},
		{"U+08A0 Beh V-below = D", 0x08A0, BidiAL, JoinD, 1},
		{"U+1F3FB Skin Tone Light = width 0", 0x1F3FB, BidiON, JoinU, 0},
		{"U+1F3FD Skin Tone Medium = width 0", 0x1F3FD, BidiON, JoinU, 0},
		{"U+1F3FF Skin Tone Dark = width 0", 0x1F3FF, BidiON, JoinU, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := LookupBidi(tc.r); got != tc.bidi {
				t.Errorf("LookupBidi(%U) = %d, want %d", tc.r, got, tc.bidi)
			}
			if got := LookupJoin(tc.r); got != tc.join {
				t.Errorf("LookupJoin(%U) = %d, want %d", tc.r, got, tc.join)
			}
			if got := LookupWidth(tc.r); got != tc.w {
				t.Errorf("LookupWidth(%U) = %d, want %d", tc.r, got, tc.w)
			}
		})
	}
}

func TestInvalidRuneSafety(t *testing.T) {
	invalids := []rune{-1, -100, utf8.MaxRune + 1, 0x7FFFFFFF}
	for _, r := range invalids {
		if got := LookupBidi(r); got != BidiL {
			t.Errorf("LookupBidi(%d) = %d, want BidiL", r, got)
		}
		if got := LookupJoin(r); got != JoinU {
			t.Errorf("LookupJoin(%d) = %d, want JoinU", r, got)
		}
		if got := LookupWidth(r); got != 0 {
			t.Errorf("LookupWidth(%d) = %d, want 0", r, got)
		}
	}
}

func TestAllocsUCD(t *testing.T) {
	allocs := testing.AllocsPerRun(100, func() {
		_ = LookupBidi(0x0627)
		_ = LookupJoin(0x0649)
		_ = LookupWidth(0xFDFD)
		_, _ = LookupMirror('(')
		_, _ = LookupBracket('[')
	})
	if allocs > 0 {
		t.Fatalf("expected 0 allocs/op, got %v", allocs)
	}
}

func TestLookupMirrorAndBracket(t *testing.T) {
	if m, ok := LookupMirror('('); !ok || m != ')' {
		t.Fatalf("LookupMirror('(') = (%U, %v), want (')', true)", m, ok)
	}
	if m, ok := LookupMirror('['); !ok || m != ']' {
		t.Fatalf("LookupMirror('[') = (%U, %v), want (']', true)", m, ok)
	}
	if _, ok := LookupMirror('A'); ok {
		t.Fatal("LookupMirror('A') should be false")
	}
	if _, ok := LookupMirror(0xFD3E); ok {
		t.Fatal("LookupMirror(U+FD3E) should be false (B5)")
	}
	if bt, paired := LookupBracket('('); bt != BracketOpen || paired != ')' {
		t.Fatalf("LookupBracket('(') = (%d, %U), want (BracketOpen, ')')", bt, paired)
	}
	if bt, paired := LookupBracket(']'); bt != BracketClose || paired != '[' {
		t.Fatalf("LookupBracket(']') = (%d, %U), want (BracketClose, '[')", bt, paired)
	}
	if bt, _ := LookupBracket(0xFD3E); bt != BracketNone {
		t.Fatalf("LookupBracket(U+FD3E) = %d, want BracketNone (B5)", bt)
	}
}
