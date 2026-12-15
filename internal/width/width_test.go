package width

import "testing"

func TestBoxDrawingWidthAlwaysOne(t *testing.T) {
	for r := rune(0x2500); r <= 0x257F; r++ {
		if w := RuneWidth(r); w != 1 {
			t.Fatalf("RuneWidth(%U) = %d, want 1", r, w)
		}
	}
	if w := RuneWidth(0xFDFD); w != 1 {
		t.Fatalf("RuneWidth(U+FDFD) = %d, want 1", w)
	}
}

func TestAllocsWidth(t *testing.T) {
	allocs := testing.AllocsPerRun(100, func() {
		_ = RuneWidth('a')
		_ = RuneWidth(0x0627)
		_ = RuneWidth(0x2500)
		_ = StringWidth("Hello \u0633\u0644\u0627\u0645")
	})
	if allocs > 0 {
		t.Fatalf("expected 0 allocs/op, got %v", allocs)
	}
}

func TestUAX29Clusters(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantCnt  int
		wantCols int
	}{
		{"RI flag EG", "🇪🇬", 1, 2},
		{"RI two flags", "🇪🇬🇺🇸", 2, 4},
		{"Emoji ZWJ woman technologist", "👩‍💻", 1, 2},
		{"Fitzpatrick skin tone", "👋🏽", 1, 2},
		{"Arabic with harakat", "مَرْحَبًا", 5, 5},
		{"Arabic ZWJ breaks after ZWJ", "\u0628\u200D\u064A", 2, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cnt := 0
			for range Clusters(tc.input) {
				cnt++
			}
			if cnt != tc.wantCnt {
				t.Errorf("Clusters(%q) count = %d, want %d", tc.input, cnt, tc.wantCnt)
			}
			if got := StringWidth(tc.input); got != tc.wantCols {
				t.Errorf("StringWidth(%q) = %d, want %d", tc.input, got, tc.wantCols)
			}
		})
	}
}
