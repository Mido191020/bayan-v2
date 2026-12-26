package main

import (
	"strings"
	"testing"
)

const flagLTR = 1

func TestPoC_RenderLine_PassthroughIntact(t *testing.T) {
	in := "a\x1b]52;c;?\x07b\u202e"
	out := renderLine(in, 80, flagLTR|passthrough)
	if out != in {
		t.Fatalf("documented passthrough (bit 4) changed: got %q, want %q", out, in)
	}
}

func TestPoC_RenderLine_PreserveLeadingZerosAndC1ST(t *testing.T) {
	const safe = flagLTR | sanitize | preserve
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"CSI leading zeros", "x\x1b[0000000021ty", "xy"},
		{"CSI 21t", "x\x1b[21ty", "xy"},
		{"OSC 052 BEL", "x\x1b]052;c;?\x07y", "xy"},
		{"OSC 52 C1 ST", "x\x1b]52;c;?\x9cy", "xy"},
		{"OSC 052 ST", "x\x1b]052;c;?\x1b\\y", "xy"},
	}
	for _, tc := range cases {
		if got := renderLine(tc.in, 80, safe); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestPoC_WasmBypass(t *testing.T) {
	const safe = sanitize | preserve
	for _, in := range []string{"\x1b[21\nt", "\x1b[21\x07t", "\x1b[2\x001t"} {
		out := renderLine(in, 0, safe)
		if out == in || strings.Contains(out, "\x1b[21t") {
			t.Errorf("wasm embedded C0 bypassed: in=%q out=%q", in, out)
		}
	}
	for _, in := range []string{"\x1b]052;c;?\x07", "\x1b[021t", "\x1b[021;1t"} {
		if out := renderLine(in, 0, safe); out != "" {
			t.Errorf("wasm leading-zero bypassed: in=%q out=%q", in, out)
		}
	}
}

func TestPoC_WasmReconstruct(t *testing.T) {
	const safe = sanitize | preserve
	for _, in := range []string{
		"\x1b\x1b[21t[21t",
		"\x1b\x1b]52;c;?\x1b\\]52;c;?\x1b\\",
		"abc\x1b",
	} {
		out := renderLine(in, 0, safe)
		if strings.Contains(out, "\x1b[21t") || strings.Contains(out, "\x1b]52;c;?") || strings.HasSuffix(out, "\x1b") {
			t.Errorf("wasm reconstruct/trailing ESC bypassed: in=%q out=%q", in, out)
		}
	}
	l1 := renderLine("abc\x1b", 0, safe)
	l2 := renderLine("[21t", 0, safe)
	if strings.Contains(l1+l2, "\x1b[21t") {
		t.Errorf("crossline CSI reconstruction: %q + %q = %q", l1, l2, l1+l2)
	}
	l1 = renderLine("abc\x1b", 0, safe)
	l2 = renderLine("]52;c;?\x1b\\", 0, safe)
	if strings.Contains(l1+l2, "\x1b]52;c;?") {
		t.Errorf("crossline OSC reconstruction: %q + %q = %q", l1, l2, l1+l2)
	}
}

func TestAdversarial_ConsecutiveLinesAndAllC0(t *testing.T) {
	const safe = flagLTR | sanitize | preserve
	for _, end := range []string{"\x1b", "\x1b\x1b", "x\x1b", "x\x1b\x1b"} {
		l1 := renderLine(end, 80, safe)
		if strings.HasSuffix(l1, "\x1b") {
			t.Errorf("dangling ESC kept for %q -> %q", end, l1)
		}
		for _, next := range []string{"[21t", "[00021t", "]52;c;?\x07", "]00052;c;?\x1b\\", "]52;c;?\x9c"} {
			l2 := renderLine(next, 80, safe)
			joined := l1 + l2
			if strings.Contains(joined, "\x1b[") || strings.Contains(joined, "\x1b]") {
				t.Errorf("cross-line reconstruction for %q + %q -> %q", end, next, joined)
			}
		}
	}
	for b := byte(0x00); b < 0x20; b++ {
		if b == 0x1B || b == '\t' {
			continue
		}
		in := "\x1b[21" + string([]byte{b}) + "t"
		out := renderLine(in, 80, safe)
		if strings.ContainsRune(out, rune(b)) || strings.Contains(out, "\x1b[21t") {
			t.Errorf("embedded C0 0x%02x bypassed: in=%q out=%q", b, in, out)
		}
	}
}

func FuzzRenderLine(f *testing.F) {
	f.Add("abc\x1b", uint32(80), uint32(flagLTR|sanitize|preserve))
	f.Add("\x1b\x1b[21t[21t", uint32(80), uint32(flagLTR|sanitize|preserve))
	f.Add("\x1b]00052;c;?\x9c", uint32(80), uint32(flagLTR|sanitize|preserve))
	f.Add("\x1b[0000000021t", uint32(80), uint32(flagLTR|sanitize|preserve))
	f.Add("\x1b[21\nt", uint32(0), uint32(flagLTR|sanitize|preserve))
	f.Add("\x1b[31mאב\x1b[0m", uint32(80), uint32(flagLTR|sanitize|preserve))
	f.Fuzz(func(t *testing.T, line string, cols, flags uint32) {
		flags &= (1 << 7) - 1
		if flags&3 == 3 {
			flags &^= 1
		}
		out := renderLine(line, cols%256, flags)
		if flags&passthrough != 0 && flags&sanitize == 0 {
			if out != line {
				t.Fatalf("passthrough modified input")
			}
			return
		}
		if flags&sanitize != 0 && flags&preserve != 0 {
			if strings.HasSuffix(out, "\x1b") {
				t.Fatalf("trailing bare ESC leaked: in=%q out=%q", line, out)
			}
			if strings.Contains(out, "\x1b[21t") || strings.Contains(out, "\x1b]52;c;?\x07") || strings.Contains(out, "\x1b]52;c;?\x9c") {
				t.Fatalf("unsafe query leaked: in=%q out=%q", line, out)
			}
		}
	})
}

func TestAuditFollowUps_ProbeB_And_D3_To_D5(t *testing.T) {
	safe := uint32(sanitize | preserve)
	blocked := []struct {
		name      string
		in        string
		forbidden string
	}{
		{"DCS_DECRQSS", "\x1bP1$q\"p\x1b\\", "\x1bP"},
		{"SOS", "\x1bXhello\x1b\\", "\x1bX"},
		{"PM", "\x1b^hello\x1b\\", "\x1b^"},
		{"APC_Kitty", "\x1b_Ga=q\x1b\\", "\x1b_"},
		{"ESC_Z_DECID", "\x1bZ", "\x1bZ"},
		{"ESC_c_RIS", "\x1bc", "\x1bc"},
		{"CSI_21_space_t", "\x1b[21 t", "\x1b[21 t"},
		{"CSI_21_subparam_t", "\x1b[21:0t", "\x1b[21:0t"},
		{"OSC_52_space_q", "\x1b]52;c; ?\a", "\x1b]52;"},
		{"OSC_52_d8_9c_then_bel", "\x1b]52;c;?\u061c\a", "\x1b]52;"},
	}
	for _, tc := range blocked {
		if out := renderLine(tc.in, 0, safe); strings.Contains(out, tc.forbidden) {
			t.Errorf("%s: forbidden %q leaked in out=%q", tc.name, tc.forbidden, out)
		}
	}
}

func TestReviewRound2_WasmStrictOSCAndEscAllowlist(t *testing.T) {
	safe := uint32(sanitize | preserve)
	for _, tc := range []struct{ name, in, forbidden string }{
		{"OSC52_write_blocked", "\x1b]52;c;YWI=\a", "\x1b]52;"},
		{"OSC8_javascript_blocked", "\x1b]8;;javascript:alert(1)\ax\x1b]8;;\a", "javascript:"},
		{"OSC8_valid_https_kept", "\x1b]8;;https://example.com\ax\x1b]8;;\a", "DO_NOT_MATCH"},
		{"ESC_N_SS2_blocked", "\x1bN", "\x1bN"},
		{"ESC_O_SS3_blocked", "\x1bO", "\x1bO"},
		{"ESC_eq_blocked", "\x1b=", "\x1b="},
		{"ESC_gt_blocked", "\x1b>", "\x1b>"},
	} {
		if out := renderLine(tc.in, 0, safe); strings.Contains(out, tc.forbidden) {
			t.Errorf("%s: forbidden %q leaked in %q", tc.name, tc.forbidden, out)
		}
	}
	// Complete UTF-8 Arabic before 8-bit C1 ST terminates cleanly
	if got := renderLine("\x1b]0;مرحبا\x9cAFTER", 0, safe); got != "\x1b]0;مرحبا\x9cAFTER" {
		t.Errorf("arabic OSC C1 ST: got %q, want %q", got, "\x1b]0;مرحبا\x9cAFTER")
	}
}
