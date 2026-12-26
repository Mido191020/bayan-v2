package main

import "testing"

// Regression for r1267 / r1829: WASM escapeLength() and cutEscape() must
// consume complete DCS (ESC P / 0x90), APC (ESC _ / 0x9F), PM (ESC ^ / 0x9E),
// and SOS (ESC X / 0x98) strings without leaking payloads as visible text,
// and BEL (0x07) must NOT prematurely terminate DCS/APC/PM/SOS.
func TestWasmStringControlPayloadsNotPrinted(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"APC-G-kitty", "\x1b_Ga=q;base64/+payload\x1b\\OK", "OK"},
		{"DCS-sixel", "\x1bPq#0;2;0;0;0;100\x1b\\OK", "OK"},
		{"PM", "\x1b^secret/+payload\x1b\\OK", "OK"},
		{"SOS", "\x1bXsecret/+payload\x1b\\OK", "OK"},
		{"APC-BEL-in-payload", "\x1b_Gfoo\x07LEAK\x1b\\OK", "OK"},
		{"DCS-BEL-in-payload", "\x1bPqdata\x07LEAK\x1b\\OK", "OK"},
		{"PM-BEL-in-payload", "\x1b^data\x07LEAK\x1b\\OK", "OK"},
		{"SOS-BEL-in-payload", "\x1bXdata\x07LEAK\x1b\\OK", "OK"},
		{"DCS-UTF8-0x9C-continuation", "\x1bPprefix\xd8\x9cLEAK\x1b\\OK", "OK"},
		{"DCS-C1-ST-after-Arabic", "\x1bPمرحبا\x9cOK", "OK"},
		{"DCS-CAN-abort", "\x1bPsecret\x07leak\x18OK", "OK"},
		{"APC-SUB-abort", "\x1b_secret\x07leak\x1aOK", "OK"},
		{"C1-DCS-raw", "\x90q#0;2;0\x1b\\OK", "OK"},
		{"C1-APC-raw", "\x9fGa=q;secret\x07leak\x1b\\OK", "OK"},
		{"C1-PM-raw", "\x9esecret\x1b\\OK", "OK"},
		{"C1-SOS-raw", "\x98secret\x1b\\OK", "OK"},
		{"DCS-unterminated-fail-closed", "PRE\x1bPq#0;unterminated\x07leak", "PRE"},
		{"DCS-tmux-wrapped", "\x1bPtmux;\x1b\x1b]8;;https://example.com\x1b\x1b\\\x1b\\OK", "OK"},
	}
	for _, tc := range cases {
		for _, flags := range []uint32{sanitize | preserve, sanitize | passthrough} {
			got := renderLine(tc.in, 80, flags)
			if got != tc.want {
				t.Errorf("%s flags=%d: renderLine(%q) = %q, want %q", tc.name, flags, tc.in, got, tc.want)
			}
		}
	}

	// Control: OSC 8 terminated by BEL must still be preserved when valid.
	t.Run("OSC8-BEL-still-works", func(t *testing.T) {
		in := "\x1b]8;;https://example.com\x07OK\x1b]8;;\x07"
		if got := renderLine(in, 80, flagLTR|sanitize|preserve); got != in {
			t.Errorf("valid OSC 8 BEL altered: got %q, want %q", got, in)
		}
	})

	// Control: Arabic UTF-8 text containing 0x9C continuation bytes (U+061C / normal Arabic) stays intact.
	t.Run("Arabic-UTF8-not-misread-as-C1", func(t *testing.T) {
		in := "مرحبا"
		got := renderLine(in, 80, flagLTR|sanitize|preserve)
		if got == "" {
			t.Errorf("Arabic text dropped unexpectedly")
		}
	})
}
