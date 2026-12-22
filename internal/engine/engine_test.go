package engine

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/Mido191020/bayan-v2/internal/conpty"
	"github.com/Mido191020/bayan-v2/internal/pty"
)

func TestDoctorEnvAllowlist(t *testing.T) {
	t.Setenv("AWS_SECRET_ACCESS_KEY", "supersecret")
	t.Setenv("TERM", "xterm-256color")
	rep := BuildDoctorReport("v2.0.0")
	if _, leaked := rep.AllowedEnv["AWS_SECRET_ACCESS_KEY"]; leaked {
		t.Fatal("doctor leaked non-allowlisted env var")
	}
	if rep.AllowedEnv["TERM"] != "xterm-256color" {
		t.Fatalf("expected TERM=xterm-256color, got %q", rep.AllowedEnv["TERM"])
	}
	if rep.FontFace != "Cascadia Mono, Courier New" {
		t.Fatalf("unexpected FontFace %q", rep.FontFace)
	}
}

func TestBypassGuardsAndExitCodes(t *testing.T) {
	t.Run("BAYAN_ACTIVE=1", func(t *testing.T) {
		t.Setenv("BAYAN_ACTIVE", "1")
		eng := New()
		code, err := eng.Run(context.Background(), RunConfig{Cols: 80, Rows: 24})
		if err != nil || code != 0 {
			t.Fatalf("expected (0, nil) on BAYAN_ACTIVE=1, got (%d, %v)", code, err)
		}
	})
	t.Run("TERM=dumb", func(t *testing.T) {
		t.Setenv("BAYAN_ACTIVE", "")
		t.Setenv("TERM", "dumb")
		eng := New()
		code, err := eng.Run(context.Background(), RunConfig{Cols: 80, Rows: 24})
		if err != nil || code != 0 {
			t.Fatalf("expected (0, nil) on TERM=dumb, got (%d, %v)", code, err)
		}
	})
	t.Run("non-zero exit without PTY", func(t *testing.T) {
		t.Setenv("BAYAN_ACTIVE", "1")
		eng := New()
		code, err := eng.Run(context.Background(), RunConfig{
			Cols: 80,
			Rows: 24,
			Args: []string{"/nonexistent-bayan-binary-for-test"},
		})
		if err == nil || code == 0 {
			t.Fatalf("expected non-zero exit & error for missing binary, got (%d, %v)", code, err)
		}
	})
}

func TestConPTYQuoteAndMockSession(t *testing.T) {
	if got := conpty.QuoteCmdArg(`a b"c\`); got != `"a b\"c\\"` {
		t.Fatalf("QuoteCmdArg = %s", got)
	}
	m := pty.NewMockSession(0, 0)
	defer func() {
		if err := m.Close(); err != nil {
			t.Error(err)
		}
	}()
	if m.Cols != 80 || m.Rows != 24 {
		t.Fatalf("expected 80x24 clamp, got %dx%d", m.Cols, m.Rows)
	}
}

func TestPassthroughSanitizerChunkSplit(t *testing.T) {
	payload := []byte(
		"\x1b[?1049h" +
			"hello " +
			"\x1b]52;c;?\x07" +
			"\x1b]52;p;?\x1b\\" +
			"\x1b[21t" +
			"\x05" +
			"\x1b]52;c;SGVsbG8=\x07" +
			"\x1b]0;MyTitle\x07" +
			"\x1b[31m" +
			"\x1b[20t" +
			"مرحبا" +
			"\x1b[?1049l",
	)
	want := "\x1b[?1049hhello \x1b]52;c;SGVsbG8=\x07\x1b]0;MyTitle\x07\x1b[31m\x1b[20tمرحبا\x1b[?1049l"

	// Feed 1 byte at a time to stress chunk boundaries
	var san PassthroughSanitizer
	var out []byte
	for i := 0; i < len(payload); i++ {
		out = append(out, san.Sanitize(payload[i:i+1])...)
	}
	if string(out) != want {
		t.Fatalf("1-byte chunk sanitize:\ngot:  %q\nwant: %q", string(out), want)
	}

	// Feed all at once
	san.Reset()
	outAll := string(san.Sanitize(payload))
	if outAll != want {
		t.Fatalf("single-chunk sanitize:\ngot:  %q\nwant: %q", outAll, want)
	}
}

type chunkedMockSession struct {
	chunks [][]byte
	idx    int
}

func (s *chunkedMockSession) Read(p []byte) (int, error) {
	if s.idx >= len(s.chunks) {
		return 0, io.EOF
	}
	n := copy(p, s.chunks[s.idx])
	s.idx++
	return n, nil
}
func (s *chunkedMockSession) Write(p []byte) (int, error)    { return len(p), nil }
func (s *chunkedMockSession) Resize(cols, rows uint16) error { return nil }
func (s *chunkedMockSession) Wait() (int, error)             { return 0, nil }
func (s *chunkedMockSession) Close() error                   { return nil }

func TestEngineAltScreenSanitization(t *testing.T) {
	t.Setenv("BAYAN_ACTIVE", "")
	t.Setenv("TERM", "xterm-256color")
	enter := []byte("\x1b[?1049h")
	body := []byte("ALT\x1b]52;c;?\x07-\x1b[21t-\x05OK\x1b[?1049l")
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
	want := "\x1b[?1049hALT--OK\x1b[?1049l"
	if got != want {
		t.Fatalf("alt-screen output:\ngot:  %q\nwant: %q", got, want)
	}
}

func TestRunConfigDirOverride(t *testing.T) {
	t.Setenv("BAYAN_ACTIVE", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("BAYAN_DIR", "auto")
	runWithDir := func(dir string) string {
		sess := &chunkedMockSession{
			chunks: [][]byte{[]byte("abc \xd9\x85\xd8\xb1\xd8\xad\xd8\xa8\xd8\xa7")},
		}
		var out bytes.Buffer
		eng := New()
		code, err := eng.Run(context.Background(), RunConfig{
			Cols:    40,
			Rows:    4,
			Dir:     dir,
			Session: sess,
			Stdout:  &out,
		})
		if err != nil || code != 0 {
			t.Fatalf("Run(dir=%q) failed: code=%d err=%v", dir, code, err)
		}
		return out.String()
	}

	ltrOut := runWithDir("ltr")
	rtlOut := runWithDir("rtl")
	if ltrOut == rtlOut {
		t.Fatalf("expected --dir=ltr and --dir=rtl to produce different visual order, both got %q", ltrOut)
	}
	firstArabic := func(s string) int {
		for i, r := range s {
			if (r >= 0x0600 && r <= 0x06FF) || (r >= 0xFB50 && r <= 0xFDFF) || (r >= 0xFE70 && r <= 0xFEFF) {
				return i
			}
		}
		return -1
	}
	ltrABC := strings.Index(ltrOut, "abc")
	ltrAr := firstArabic(ltrOut)
	if ltrABC < 0 || ltrAr < 0 || ltrABC >= ltrAr {
		t.Fatalf("expected LTR to place 'abc' before Arabic (abc=%d, ar=%d): %q", ltrABC, ltrAr, ltrOut)
	}
	rtlABC := strings.Index(rtlOut, "abc")
	rtlAr := firstArabic(rtlOut)
	if rtlABC < 0 || rtlAr < 0 || rtlAr >= rtlABC {
		t.Fatalf("expected RTL to place Arabic before 'abc' (ar=%d, abc=%d): %q", rtlAr, rtlABC, rtlOut)
	}
}
