package width_test

import (
	"strings"
	"testing"

	"github.com/Mido191020/bayan-v2/internal/width"
)

// Regression for r1363: emoji + skin-tone modifiers (including EAW=Neutral
// bases like U+261D) and ZWJ family sequences report display width 2 as a
// single grapheme cluster, and pathological combining runs stay bounded.
func TestEmojiSkinToneAndZWJClusters(t *testing.T) {
	cases := []struct {
		name      string
		in        string
		wantWidth int
		wantCount int
	}{
		{"thumbs-up-skin-tone", "\U0001F44D\U0001F3FD", 2, 1},
		{"index-pointing-up-skin-tone", "\u261D\U0001F3FD", 2, 1},
		{"family-ZWJ", "\U0001F468\u200D\U0001F469\u200D\U0001F467\u200D\U0001F466", 2, 1},
		{"flag-EG", "\U0001F1EA\U0001F1EC", 2, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			count := 0
			totalW := 0
			for c := range width.Clusters(tc.in) {
				count++
				totalW += c.Width
			}
			if count != tc.wantCount || totalW != tc.wantWidth {
				t.Errorf("%s: count=%d width=%d, want count=%d width=%d", tc.name, count, totalW, tc.wantCount, tc.wantWidth)
			}
		})
	}

	t.Run("bounded-combining-marks-no-giant-cluster", func(t *testing.T) {
		in := "a" + strings.Repeat("\u0301", 200)
		for c := range width.Clusters(in) {
			if len([]rune(c.Text)) > 33 {
				t.Fatalf("cluster exceeded bound: %d runes", len([]rune(c.Text)))
			}
			break
		}
	})
}
