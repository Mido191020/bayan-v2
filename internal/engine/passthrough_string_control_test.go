package engine_test

import (
	"strings"
	"testing"

	"github.com/Mido191020/bayan-v2/internal/engine"
)

// Regression for r0481 (alt-screen passthrough string controls):
// PassthroughSanitizer must preserve valid DCS/APC/PM/SOS (including
// DCS tmux; doubled-ESC payloads) across arbitrary chunk splits, while
// never allowing OSC 52, CSI 21 t, ENQ, or unbounded memory DoS to bypass.
func TestPassthroughStringControlsPreserved(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{"APC-kitty-ST", "\x1b_Ga=q;base64\x1b\\OK"},
		{"DCS-sixel-ST", "\x1bPq#0;2;0;0;0\x1b\\OK"},
		{"PM-ST", "\x1b^secret\x1b\\OK"},
		{"SOS-ST", "\x1bXsecret\x1b\\OK"},
		{"DCS-BEL-inside-payload", "\x1bPqdata\x07more\x1b\\OK"},
		{"DCS-UTF8-0x9C-continuation", "\x1bPمرحبا\xd8\x9c\x1b\\OK"},
		{"DCS-C1-ST-after-Arabic", "\x1bPمرحبا\x9cOK"},
		{"DCS-tmux-wrapped-OSC8", "\x1bPtmux;\x1b\x1b]8;;https://example.com\x1b\x1b\\\x1b\\OK"},
		{"DCS-tmux-wrapped-OSC0-BEL", "\x1bPtmux;\x1b\x1b]0;title\x07\x1b\\OK"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Full chunk
			var s engine.PassthroughSanitizer
			if got := string(s.Sanitize([]byte(tc.in))); got != tc.in {
				t.Errorf("full chunk altered string sequence:\n got: %q\nwant: %q", got, tc.in)
			}

			// 1-byte chunk boundary invariance
			var s1 engine.PassthroughSanitizer
			var out []byte
			for i := 0; i < len(tc.in); i++ {
				out = append(out, s1.Sanitize([]byte{tc.in[i]})...)
			}
			if got := string(out); got != tc.in {
				t.Errorf("1-byte chunk altered string sequence:\n got: %q\nwant: %q", got, tc.in)
			}
		})
	}
}

func TestPassthroughStringControlsSecurityGuards(t *testing.T) {
	blocked := []struct {
		name string
		in   string
		want string
	}{
		{"tmux-wrapped-OSC52-query", "\x1bPtmux;\x1b\x1b]52;c;?\x07\x1b\\KEEP", "KEEP"},
		{"tmux-wrapped-OSC52-ST", "\x1bPtmux;\x1b\x1b]52;c;?\x1b\x1b\\\x1b\\KEEP", "KEEP"},
		{"tmux-wrapped-CSI21t", "\x1bPtmux;\x1b\x1b[21t\x1b\\KEEP", "KEEP"},
		{"tmux-wrapped-ENQ", "\x1bPtmux;\x05\x1b\\KEEP", "KEEP"},
		{"DCS-oversized-fail-closed", "\x1bP" + strings.Repeat("A", 70000) + "\x1b\\KEEP", "KEEP"},
		{"DCS-unterminated-aborts-on-alt-exit", "\x1bPfoo\x1b[?1049lKEEP", "\x1b[?1049lKEEP"},
		{"raw-OSC52-CSI21t-ENQ-still-stripped", "\x1b]52;c;?\x07\x1b[21t\x05KEEP", "KEEP"},
	}

	for _, tc := range blocked {
		t.Run(tc.name, func(t *testing.T) {
			var s engine.PassthroughSanitizer
			if got := string(s.Sanitize([]byte(tc.in))); got != tc.want {
				t.Errorf("full chunk %s: got %q, want %q", tc.name, got, tc.want)
			}

			var s1 engine.PassthroughSanitizer
			var out []byte
			for i := 0; i < len(tc.in); i++ {
				out = append(out, s1.Sanitize([]byte{tc.in[i]})...)
			}
			if got := string(out); got != tc.want {
				t.Errorf("1-byte chunk %s: got %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}
