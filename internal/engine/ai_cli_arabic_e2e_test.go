package engine_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Mido191020/bayan-v2/internal/engine"
)

// End-to-end verification of streaming AI CLI output (print mode + alt-screen
// transition) across 1-byte crawl, 7-byte, and full-buffer chunk splits:
// mixed Arabic/English prose, Lam-Alef + Tashkeel, Persian/Urdu scripts,
// fenced code blocks, ISO dates, bracketed dates, log gutters, 24-bit colon
// SGR, curly underlines, OSC 8 links, box-drawing tables, DEC 2026 sync,
// alt-screen OSC 52 strip, emoji, and hidden-cursor recovery.
func TestAICLIStreamingArabicEndToEnd(t *testing.T) {
	t.Setenv("BAYAN_ACTIVE", "")
	t.Setenv("TERM", "xterm-256color")

	stream := strings.Join([]string{
		"\x1b[?1049h\x1b]52;c;?\x07TUI\x1b[?1049l",
		"\x1b[?2026h",
		"\x1b[38:2::80:200:255m\x1b[4:3mمرحبا بك في Bayan v2!\x1b[4:0m\x1b[0m\r\n",
		"لا توجد أخطاء في بِسْمِ اللَّهِ\r\n",
		"سجل [2026-12-14] والتاريخ 2026-12-26\r\n",
		"[api-1] بيان يعمل بنجاح\r\n",
		"│ العربية │ English │\r\n",
		"\x1b]8;;https://github.com/Mido191020/bayan-v2\x07رابط بيان\x1b]8;;\x07\r\n",
		"```go\r\n",
		"fmt.Println(\"hello\")\r\n",
		"```\r\n",
		"سلام دنیا 👍🏽\r\n",
		"\x1b[?25l",
		"\x1b[?2026l",
	}, "")

	for _, stride := range []struct {
		name string
		size int
	}{
		{"1-byte-crawl", 1},
		{"7-byte-split", 7},
		{"full-buffer", len(stream)},
	} {
		t.Run(stride.name, func(t *testing.T) {
			var chunks [][]byte
			raw := []byte(stream)
			for i := 0; i < len(raw); i += stride.size {
				end := min(i+stride.size, len(raw))
				chunks = append(chunks, raw[i:end])
			}

			var out bytes.Buffer
			code, err := engine.New().Run(t.Context(), engine.RunConfig{
				Cols:    80,
				Rows:    24,
				Session: &cursorTestSession{chunks: chunks},
				Stdout:  &out,
			})
			if err != nil || code != 0 {
				t.Fatalf("AI CLI E2E Run failed: code=%d err=%v", code, err)
			}
			got := out.String()

			// 1. Alt-screen TUI passed through while embedded OSC 52 query was stripped.
			if !strings.Contains(got, "\x1b[?1049hTUI\x1b[?1049l") {
				t.Errorf("alt-screen TUI transition mangled: %q", got)
			}
			if strings.Contains(got, "52;c;?") {
				t.Errorf("OSC 52 query leaked through alt-screen: %q", got)
			}

			// 2. Arabic contextually shaped (Presentation Forms-B) + Lam-Alef ligature.
			if !strings.ContainsAny(got, "\uFE80\uFE81\uFE8E\uFE91\uFE92\uFEAE\uFEB3\uFEE3\uFEE4\uFEF3\uFEF4") {
				t.Errorf("expected shaped Arabic presentation forms: %q", got)
			}
			if !strings.ContainsAny(got, "\uFEFB\uFEFC") {
				t.Errorf("expected Lam-Alef ligature (U+FEFB/U+FEFC): %q", got)
			}

			// 3. 24-bit colon SGR, OSC 8 wrapper, ISO dates, code fence, and English tokens preserved.
			for _, want := range []string{
				"38;2;80;200;255",
				"\x1b]8;;https://github.com/Mido191020/bayan-v2\x1b\\",
				"Bayan v2",
				"2026-12-14",
				"2026-12-26",
				"fmt.Println(\"hello\")",
				"English",
			} {
				if !strings.Contains(got, want) {
					t.Errorf("AI CLI output lost or reversed %q: %q", want, got)
				}
			}
			if strings.Contains(got, "14-12-2026") || strings.Contains(got, "26-12-2026") {
				t.Errorf("ISO date reversed in AI CLI Arabic output: %q", got)
			}

			// 4. Zero stray directional controls + hidden cursor restored on exit (?25h).
			if strings.ContainsAny(got, "\u200E\u200F\u061C\u202E") {
				t.Errorf("stray directional control leaked: %q", got)
			}
			if !strings.HasSuffix(got, "\x1b[?25h") {
				t.Errorf("AI CLI hidden cursor not restored on teardown: tail=%q", got[max(0, len(got)-24):])
			}
		})
	}
}
