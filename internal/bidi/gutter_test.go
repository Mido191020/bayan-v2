package bidi_test

import (
	"strings"
	"testing"

	"github.com/Mido191020/bayan-v2/internal/bidi"
)

// Regression for r0275: opt-in LTR log gutters stay visually left under DirRTL
// while leaving raw UAX #9 ReorderLogicalToVisual untouched.
func TestReorderLineWithGutter(t *testing.T) {
	cases := []struct {
		name   string
		in     string
		prefix string
	}{
		{"bracket-tag", "[api-1] بيان", "[api-1] "},
		{"timestamp", "12:00:00 بيان", "12:00:00 "},
		{"pipe-prefix", "service-1 | بيان", "service-1 | "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			vis, _ := bidi.ReorderLineWithGutter([]rune(tc.in), bidi.DirRTL, nil)
			if got := string(vis); !strings.HasPrefix(got, tc.prefix) {
				t.Errorf("gutter %q not pinned left: got %q", tc.prefix, got)
			}
		})
	}

	// Negative controls: ESC-bearing lines and pure Arabic must not trigger gutter.
	if n := bidi.GutterLength([]rune("\x1b[31m[api-1] بيان")); n != 0 {
		t.Errorf("ESC line triggered gutter: %d", n)
	}
	if n := bidi.GutterLength([]rune("مرحبا بالعالم")); n != 0 {
		t.Errorf("pure Arabic triggered gutter: %d", n)
	}
}
