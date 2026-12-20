package engine

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestPoC_CSI21t_LeadingZeroBypass(t *testing.T) {
	var s PassthroughSanitizer
	seq := "\x1b[" + strings.Repeat("0", 300) + "21t"
	out := append([]byte(nil), s.Sanitize([]byte(seq))...)
	if len(out) != 0 {
		t.Fatalf("expected fail-closed drop of oversized CSI 21 t, got len=%d out=%q", len(out), string(out))
	}
}

func TestPoC_CSI21t_ShortIsDropped(t *testing.T) {
	var s PassthroughSanitizer
	out := s.Sanitize([]byte("\x1b[21t"))
	if len(out) != 0 {
		t.Fatalf("expected drop, got %q", out)
	}
}

func TestPoC_OSC52_OversizedTargetBypass(t *testing.T) {
	var s PassthroughSanitizer
	targets := strings.Repeat("c;", 2100)
	seq := "\x1b]52;" + targets + "?\x07"
	out := s.Sanitize([]byte(seq))
	if len(out) != 0 {
		t.Fatalf("expected fail-closed drop of oversized OSC 52 query, got len=%d", len(out))
	}
}

func TestPoC_OSC52_C1STBypass(t *testing.T) {
	var s PassthroughSanitizer
	seq := "\x1b]52;c;?\x9c"
	out := append([]byte(nil), s.Sanitize([]byte(seq))...)
	filler := bytes.Repeat([]byte("A"), maxOSCBuf+10)
	out = append(out, s.Sanitize(filler)...)
	if bytes.Contains(out, []byte("\x1b]52;")) {
		t.Fatalf("expected OSC 52 C1 ST query dropped, got prefix=%q", out[:min(len(out), 24)])
	}
}

func TestPoC_OSC52_ShortIsDropped(t *testing.T) {
	var s PassthroughSanitizer
	out := s.Sanitize([]byte("\x1b]52;c;?\x07"))
	if len(out) != 0 {
		t.Fatalf("expected drop, got %q", out)
	}
}

func TestPoC_OSC8_Forwarded(t *testing.T) {
	var s PassthroughSanitizer
	in := "\x1b]8;;https://example.com\x07"
	out := s.Sanitize([]byte(in))
	if string(out) != in {
		t.Fatalf("expected verbatim forward, got %q", out)
	}
}

func TestPoC_Extra(t *testing.T) {
	dropCases := []struct{ name, in string }{
		{"OSC52 leading-zero command", "\x1b]052;c;?\x07"},
		{"OSC52 leading-zero ST", "\x1b]052;p;?\x1b\\"},
		{"OSC52 normal", "\x1b]52;c;?\x07"},
		{"CSI21t leading zero short", "\x1b[021t"},
		{"CSI21t >256 zeros", "\x1b[" + strings.Repeat("0", 300) + "21t"},
		{"CSI21t 253 zeros", "\x1b[" + strings.Repeat("0", 253) + "21t"},
	}
	for _, c := range dropCases {
		var s PassthroughSanitizer
		out := string(s.Sanitize([]byte(c.in)))
		if out != "" {
			t.Errorf("%s: expected dropped, got %q", c.name, out)
		}
	}
}

func TestPoC_C0InsideCSI(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{"LF inside CSI", "\x1b[21\nt"},
		{"BEL inside CSI", "\x1b[21\x07t"},
		{"NUL inside CSI", "\x1b[2\x001t"},
	}
	for _, c := range cases {
		var s PassthroughSanitizer
		out := string(s.Sanitize([]byte(c.in)))
		if out == c.in || strings.Contains(out, "\x1b[21t") {
			t.Errorf("%s: unsafe C0-in-CSI forwarded: in=%q out=%q", c.name, c.in, out)
		}
	}
}

func TestPoC_ENQSplices(t *testing.T) {
	cases := []struct{ name, in, forbidden string }{
		{"ESC ENQ [21t", "\x1b\x05[21t", "\x1b[21t"},
		{"ESC ] ENQ 52 query", "\x1b]\x0552;c;?\x07", "\x1b]52;c;?\x07"},
		{"ESC ] 5 ENQ 2 query", "\x1b]5\x052;c;?\x07", "\x1b]52;c;?\x07"},
		{"ESC ] ENQ 0 52 query", "\x1b]\x05052;c;?\x07", "\x1b]052;c;?\x07"},
	}
	for _, c := range cases {
		var s PassthroughSanitizer
		out := string(s.Sanitize([]byte(c.in)))
		if strings.Contains(out, c.forbidden) || strings.ContainsRune(out, 0x05) {
			t.Errorf("%s: leaked forbidden=%q or ENQ: out=%q", c.name, c.forbidden, out)
		}
	}
}

func TestPoC_EngineAltBypassEndToEnd(t *testing.T) {
	t.Setenv("BAYAN_ACTIVE", "")
	t.Setenv("TERM", "xterm-256color")
	enter := []byte("\x1b[?1049h")
	body := []byte(
		"A" +
			"\x1b\x05[21t" +
			"B" +
			"\x1b]5\x052;c;?\x07" +
			"C" +
			"\x1b]052;c;?\x07" +
			"D" +
			"\x1b[" + strings.Repeat("0", 300) + "21t" +
			"E" +
			"\x1b]52;" + strings.Repeat("c;", 2100) + "?\x07" +
			"F" +
			"\x1b[?1049l")
	chunks := [][]byte{enter}
	for i := 0; i < len(body); i++ {
		chunks = append(chunks, body[i:i+1])
	}
	sess := &chunkedMockSession{chunks: chunks}
	var out bytes.Buffer
	eng := New()
	code, err := eng.Run(context.Background(), RunConfig{
		Cols:    80,
		Rows:    24,
		Session: sess,
		Stdout:  &out,
	})
	if err != nil || code != 0 {
		t.Fatalf("Run failed: code=%d err=%v", code, err)
	}
	got := out.String()
	checks := map[string]bool{
		"CSI21t ENQ splice":  strings.Contains(got, "A\x1b[21tB"),
		"OSC52 ENQ splice":   strings.Contains(got, "B\x1b]52;c;?\x07C"),
		"OSC52 leading zero": strings.Contains(got, "C\x1b]052;c;?\x07D"),
		"CSI21t overflow":    strings.Contains(got, "D\x1b["+strings.Repeat("0", 300)+"21tE"),
		"OSC52 overflow":     strings.Contains(got, "E\x1b]52;"+strings.Repeat("c;", 2100)+"?\x07F"),
	}
	for k, v := range checks {
		if v {
			t.Errorf("bypass forwarded: %s", k)
		}
	}
}

func TestPoC_AltExitSwallowedByBufferedOSC(t *testing.T) {
	t.Setenv("BAYAN_ACTIVE", "")
	t.Setenv("TERM", "xterm-256color")
	chunks := [][]byte{
		[]byte("\x1b[?1049h"),
		[]byte("ALT\x1b]52;c;?"),
		[]byte("\x1b[?1049l"),
		[]byte("PROMPT"),
	}
	sess := &chunkedMockSession{chunks: chunks}
	var out bytes.Buffer
	eng := New()
	code, err := eng.Run(context.Background(), RunConfig{
		Cols:    80,
		Rows:    24,
		Session: sess,
		Stdout:  &out,
	})
	if err != nil || code != 0 {
		t.Fatalf("Run failed: code=%d err=%v", code, err)
	}
	got := out.String()
	if !strings.Contains(got, "\x1b[?1049h") {
		t.Errorf("missing alt-enter in output=%q", got)
	}
	if !strings.Contains(got, "\x1b[?1049l") {
		t.Errorf("alt-exit swallowed by buffered OSC in output=%q", got)
	}
	if !strings.Contains(got, "PROMPT") {
		t.Errorf("missing PROMPT in output=%q", got)
	}
	if strings.Contains(got, "\x1b]52;c;?") {
		t.Errorf("aborted OSC 52 query leaked in output=%q", got)
	}
}

func TestAdversarial_AllC0SplicesAndChunking(t *testing.T) {
	payloads := []string{
		"\x1b[21t",
		"\x1b[00021t",
		"\x1b[" + strings.Repeat("0", 300) + "21t",
		"\x1b]52;c;?\x07",
		"\x1b]00052;c;?\x07",
		"\x1b]00052;p;?\x1b\\",
		"\x1b]52;c;?\x9c",
		"\x1b]52;" + strings.Repeat("c;", 2100) + "?\x07",
	}
	for b := byte(0x00); b < 0x20; b++ {
		if b == 0x1B {
			continue
		}
		cs := string([]byte{b})
		payloads = append(payloads,
			"\x1b"+cs+"[21t",
			"\x1b["+cs+"21t",
			"\x1b[2"+cs+"1t",
			"\x1b[21"+cs+"t",
			"\x1b"+cs+"]52;c;?\x07",
			"\x1b]"+cs+"52;c;?\x07",
			"\x1b]5"+cs+"2;c;?\x07",
			"\x1b]"+cs+"00052;c;?\x07",
		)
	}
	forbidden := []string{
		"\x1b[21t",
		"\x1b[00021t",
		"21t",
		"\x1b]52;",
		"\x1b]00052;",
		"\x05",
	}
	for _, p := range payloads {
		// 1-byte at a time
		var s PassthroughSanitizer
		var out []byte
		for i := 0; i < len(p); i++ {
			out = append(out, s.Sanitize([]byte{p[i]})...)
		}
		got := string(out)
		for _, f := range forbidden {
			if f == "21t" {
				if strings.Contains(got, "\x1b[") && strings.Contains(got, "21t") {
					t.Fatalf("1-byte chunk leaked CSI 21 t for payload=%q out=%q", p, got)
				}
				continue
			}
			if strings.Contains(got, f) {
				t.Fatalf("1-byte chunk leaked %q for payload=%q out=%q", f, p, got)
			}
		}
		// Pseudo-random chunk sizes
		s.Reset()
		out = out[:0]
		step := 1
		for i := 0; i < len(p); {
			end := min(i+step, len(p))
			out = append(out, s.Sanitize([]byte(p[i:end]))...)
			i = end
			step = (step*7 + 3) % 11
			if step == 0 {
				step = 1
			}
		}
		got = string(out)
		if strings.Contains(got, "\x1b]52;") || strings.Contains(got, "\x1b]00052;") || strings.ContainsRune(got, 0x05) {
			t.Fatalf("random chunk leaked query for payload=%q out=%q", p, got)
		}
		if strings.Contains(got, "\x1b[") && strings.Contains(got, "21t") {
			t.Fatalf("random chunk leaked CSI 21 t for payload=%q out=%q", p, got)
		}
	}
}

func TestAdversarial_OSCCanSubAndALM(t *testing.T) {
	// CAN and SUB abort incomplete OSC 52 cleanly so following text is emitted.
	for _, abort := range []byte{0x18, 0x1A} {
		var s PassthroughSanitizer
		in := []byte("\x1b]52;c;?" + string(abort) + "OK")
		out := string(s.Sanitize(in))
		if out != "OK" {
			t.Errorf("abort 0x%02x: got %q, want %q", abort, out, "OK")
		}
	}
	// U+061C (ALM: 0xD8 0x9C) inside OSC 8 must not prematurely terminate the link.
	var s PassthroughSanitizer
	in := "\x1b]8;;https://example.com/\u061cpath\x07"
	if out := string(s.Sanitize([]byte(in))); out != in {
		t.Errorf("OSC 8 with U+061C corrupted: got %q, want %q", out, in)
	}
}

func TestAdversarial_EngineChunkedAltScreen(t *testing.T) {
	t.Setenv("BAYAN_ACTIVE", "")
	t.Setenv("TERM", "xterm-256color")
	enter := []byte("\x1b[?1049h")
	body := []byte(
		"S" +
			"\x1b]00052;c;?\x07" +
			"\x1b[00021t" +
			"\x1b]52;c;?" + // unterminated OSC aborted by alt-exit
			"\x1b[?1049l" +
			"AFTER")
	chunks := [][]byte{enter}
	for i := 0; i < len(body); i++ {
		chunks = append(chunks, body[i:i+1])
	}
	sess := &chunkedMockSession{chunks: chunks}
	var out bytes.Buffer
	eng := New()
	code, err := eng.Run(context.Background(), RunConfig{Cols: 80, Rows: 24, Session: sess, Stdout: &out})
	if err != nil || code != 0 {
		t.Fatalf("Run failed: code=%d err=%v", code, err)
	}
	got := out.String()
	if !strings.Contains(got, "\x1b[?1049l") || !strings.Contains(got, "AFTER") {
		t.Fatalf("alt-exit or trailing text lost: %q", got)
	}
	if strings.Contains(got, "\x1b]00052;") || strings.Contains(got, "\x1b]52;") || strings.Contains(got, "\x1b[00021t") {
		t.Fatalf("forbidden query leaked: %q", got)
	}
}

func FuzzPassthroughSanitizer(f *testing.F) {
	f.Add([]byte("\x1b[21t"))
	f.Add([]byte("\x1b[00021t"))
	f.Add([]byte("\x1b[" + strings.Repeat("0", 300) + "21t"))
	f.Add([]byte("\x1b]52;c;?\x07"))
	f.Add([]byte("\x1b]00052;c;?\x9c"))
	f.Add([]byte("\x1b\x05[21t"))
	f.Add([]byte("\x1b]5\x052;c;?\x07"))
	f.Add([]byte("\x1b]8;;https://example.com\x07"))
	f.Add([]byte("\x1b]52;c;?\x1b[?1049lPROMPT"))
	f.Fuzz(func(t *testing.T, data []byte) {
		var s PassthroughSanitizer
		out := append([]byte(nil), s.Sanitize(data)...)
		if bytes.IndexByte(out, 0x05) >= 0 {
			t.Fatalf("ENQ leaked for input=%q out=%q", data, out)
		}
		if bytes.Contains(out, []byte("\x1b]52;c;?\x07")) || bytes.Contains(out, []byte("\x1b]52;c;?\x9c")) {
			t.Fatalf("OSC 52 query leaked for input=%q out=%q", data, out)
		}
		if bytes.Contains(out, []byte("\x1b[21t")) || bytes.Contains(out, []byte("\x1b[021t")) {
			t.Fatalf("CSI 21 t leaked for input=%q out=%q", data, out)
		}
		// Chunking invariance: 1-byte feed must match bulk feed.
		var s1 PassthroughSanitizer
		var out1 []byte
		for _, b := range data {
			out1 = append(out1, s1.Sanitize([]byte{b})...)
		}
		if !bytes.Equal(out, out1) {
			t.Fatalf("chunking mismatch for input=%q: bulk=%q byte=%q", data, out, out1)
		}
	})
}

func TestAuditFollowUps_ProbeA_And_D1_To_D4(t *testing.T) {
	// Probe A + D-2: feedOSCDiscard must not reset on UTF-8 continuation 0x9C
	discardCases := []struct{ name, seq string }{
		{"oversized_ALM_d8_9c", "\x1b]52;" + strings.Repeat("c;", 2100) + "\xd8\x9cLEAK_TAIL\x07"},
		{"oversized_Uuml_c3_9c", "\x1b]52;" + strings.Repeat("c;", 2100) + "\xc3\x9cLEAK_TAIL\x07"},
		{"oversized_ESC_d8_9c", "\x1b]52;" + strings.Repeat("c;", 2100) + "\x1b\xd8\x9cLEAK_TAIL\x07"},
		{"oversized_U009C_c2_9c", "\x1b]52;" + strings.Repeat("c;", 2100) + "\xc2\x9cLEAK_TAIL\x07"},
		{"non_oversized_C0_d8_9c", "\x1b]52;c\x01\u061cLEAK_TAIL\x07"},
	}
	for _, tc := range discardCases {
		var s PassthroughSanitizer
		if out := string(s.Sanitize([]byte(tc.seq))); strings.Contains(out, "LEAK_TAIL") {
			t.Errorf("%s leaked: %q", tc.name, out)
		}
		// 1-byte chunked
		s.Reset()
		var b strings.Builder
		for i := 0; i < len(tc.seq); i++ {
			b.Write(s.Sanitize([]byte{tc.seq[i]}))
		}
		if out := b.String(); strings.Contains(out, "LEAK_TAIL") {
			t.Errorf("%s (1-byte chunked) leaked: %q", tc.name, out)
		}
	}

	// Control: real C1 ST (preceded by ASCII) still terminates discard cleanly.
	var s PassthroughSanitizer
	if got := string(s.Sanitize([]byte("\x1b]52;" + strings.Repeat("c;", 2100) + "a\x9cAFTER"))); got != "AFTER" {
		t.Errorf("real C1 ST after discard: got %q, want %q", got, "AFTER")
	}

	// D-1, D-3, D-4: 8-bit C1 CSI/OSC, space/subparam CSI 21 t, whitespace/DEL OSC 52
	blocked := []struct{ name, in string }{
		{"C1_CSI_21t", "\x9b21t"},
		{"C1_CSI_0021t", "\x9b0021t"},
		{"C1_OSC_52_BEL", "\x9d52;c;?\a"},
		{"C1_OSC_52_C1ST", "\x9d52;c;?\x9c"},
		{"C1_OSC_52_7bitST", "\x9d52;c;?\x1b\\"},
		{"CSI_21_space_t", "\x1b[21 t"},
		{"CSI_21_subparam_t", "\x1b[21:0t"},
		{"OSC_52_space_q", "\x1b]52;c; ?\a"},
		{"OSC_52_DEL_in_body", "\x1b]52;c;?\x7f\a"},
	}
	for _, tc := range blocked {
		s.Reset()
		if out := string(s.Sanitize([]byte(tc.in))); out != "" {
			t.Errorf("%s: expected dropped, got %q", tc.name, out)
		}
	}
}

func TestReviewRound2_UTF8C1AndDoubleEsc(t *testing.T) {
	var s PassthroughSanitizer
	// Complete Arabic UTF-8 char before 8-bit C1 CSI / OSC must still be blocked
	for _, tc := range []struct{ name, in, want string }{
		{"arabic_then_C1_CSI21t", "م\x9b21t", "م"},
		{"arabic_then_C1_OSC52", "م\x9d52;c;?\x07", "م"},
		{"arabic_OSC_C1_ST_terminates", "\x1b]0;مرحبا\x9cAFTER", "\x1b]0;مرحبا\x9cAFTER"},
		{"arabic_OSC52_C1_ST_blocked", "\x1b]52;c;?\x9cAFTER", "AFTER"},
		{"OSC52_double_ESC_ST_no_leak", "\x1b]52;c;?\x1b\x1b\\", ""},
		{"OSC_double_ESC_c_no_swallow", "\x1b]0;title\x1b\x1bcAFTER", "\x1bcAFTER"},
	} {
		s.Reset()
		if got := string(s.Sanitize([]byte(tc.in))); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
		// 1-byte chunked
		s.Reset()
		var b strings.Builder
		for i := 0; i < len(tc.in); i++ {
			b.Write(s.Sanitize([]byte{tc.in[i]}))
		}
		if got := b.String(); got != tc.want {
			t.Errorf("%s (chunked): got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestQueryBoundaries(t *testing.T) {
	for name, q := range map[string]string{
		"osc":         "\x1b]052;c;?\a",
		"csi":         "\x1b[0021t",
		"longOSC":     "\x1b]52;" + strings.Repeat("c", 5000) + ";?\a",
		"longST":      "\x1b]52;" + strings.Repeat("c", 5000) + ";?\x1b\\",
		"longCSI":     "\x1b[" + strings.Repeat("0", 300) + "21t",
		"invalidUTF8": "\xf4\x9d52;c;?\x9c",
		"embedded":    "\x1b]52;c;\x1b[21t\a",
		"rawOSC":      "\x9d52;c;?\x9c",
		"rawCSI":      "\x9b21t",
	} {
		input := []byte("ЛНМ" + q + "ok")
		for _, step := range []int{1, len(input)} {
			var s PassthroughSanitizer
			var out []byte
			for i := 0; i < len(input); i += step {
				out = append(out, s.Sanitize(input[i:i+step])...)
			}
			want := "ЛНМok"
			if name == "invalidUTF8" {
				want = "ЛНМ\xf4ok"
			}
			if string(out) != want {
				t.Errorf("%s step %d leaked or lost bytes: %.25q", name, step, out)
			}
		}
	}
}

func FuzzPassthroughChunks(f *testing.F) {
	f.Add("ЛНМ\x1b]052;c;?\a")
	f.Add("\x1b]52;c;SGVsbG8=\x1b\\")
	f.Fuzz(func(t *testing.T, input string) {
		var whole, split PassthroughSanitizer
		data := []byte(input)
		want := whole.Sanitize(data)
		var got []byte
		for i := range data {
			got = append(got, split.Sanitize(data[i:i+1])...)
		}
		if string(got) != string(want) {
			t.Fatal("chunk-dependent output")
		}
	})
}
