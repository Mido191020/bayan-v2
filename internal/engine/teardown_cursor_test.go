package engine_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/Mido191020/bayan-v2/internal/engine"
)

type cursorTestSession struct {
	chunks [][]byte
	idx    int
}

func (s *cursorTestSession) Read(p []byte) (int, error) {
	if s.idx >= len(s.chunks) {
		return 0, io.EOF
	}
	n := copy(p, s.chunks[s.idx])
	s.idx++
	return n, nil
}
func (s *cursorTestSession) Write(p []byte) (int, error)    { return len(p), nil }
func (s *cursorTestSession) Resize(cols, rows uint16) error { return nil }
func (s *cursorTestSession) Wait() (int, error)             { return 0, nil }
func (s *cursorTestSession) Close() error                   { return nil }

// Regression for r0733: if a child hides the cursor (CSI ? 25 l) and exits
// without showing it (CSI ? 25 h), engine teardown must restore DECTCEM.
func TestCursorRestoredAfterChildExit(t *testing.T) {
	t.Setenv("BAYAN_ACTIVE", "")
	t.Setenv("TERM", "xterm-256color")

	t.Run("alt-screen-hide-restored", func(t *testing.T) {
		sess := &cursorTestSession{chunks: [][]byte{[]byte("\x1b[?1049h\x1b[?25lSPIN")}}
		var out bytes.Buffer
		code, err := engine.New().Run(t.Context(), engine.RunConfig{
			Cols:    80,
			Rows:    24,
			Session: sess,
			Stdout:  &out,
		})
		if err != nil || code != 0 {
			t.Fatalf("Run: code=%d err=%v output=%q", code, err, out.String())
		}
		got := out.String()
		idx := strings.Index(got, "SPIN")
		if idx < 0 {
			t.Fatalf("alt-screen output missing SPIN: %q", got)
		}
		if tail := got[idx+len("SPIN"):]; !strings.Contains(tail, "\x1b[?25h") {
			t.Errorf("teardown tail %q missing DECTCEM restore \\x1b[?25h", tail)
		}
	})

	t.Run("normal-screen-hide-restored", func(t *testing.T) {
		sess := &cursorTestSession{chunks: [][]byte{[]byte("\x1b[?25lLOADING")}}
		var out bytes.Buffer
		code, err := engine.New().Run(t.Context(), engine.RunConfig{
			Cols:    80,
			Rows:    24,
			Session: sess,
			Stdout:  &out,
		})
		if err != nil || code != 0 {
			t.Fatalf("Run: code=%d err=%v", code, err)
		}
		if !strings.HasSuffix(out.String(), "\x1b[?25h") {
			t.Errorf("normal-screen hidden cursor not restored on exit: out=%q", out.String())
		}
	})

	t.Run("control-never-hidden-no-extra-escape", func(t *testing.T) {
		sess := &cursorTestSession{chunks: [][]byte{[]byte("PLAIN")}}
		var out bytes.Buffer
		code, err := engine.New().Run(t.Context(), engine.RunConfig{
			Cols:    80,
			Rows:    24,
			Session: sess,
			Stdout:  &out,
		})
		if err != nil || code != 0 {
			t.Fatalf("Run: code=%d err=%v", code, err)
		}
		if strings.Contains(out.String(), "\x1b[?25h") {
			t.Errorf("spurious DECTCEM emitted when cursor was never hidden: out=%q", out.String())
		}
	})
}
