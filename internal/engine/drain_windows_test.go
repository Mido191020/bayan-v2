//go:build windows

package engine

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Mido191020/bayan-v2/internal/conpty"
	"github.com/Mido191020/bayan-v2/internal/pty"
)

// Keep the engine's bounded queue smaller than the child's output even if
// Windows coalesces the entire command into one native pipe read.
type narrowReads struct {
	pty.Session
	seen int
}

func (s *narrowReads) BeginDrain() { s.Session.(interface{ BeginDrain() }).BeginDrain() }

func (s *narrowReads) Read(buf []byte) (int, error) {
	n, err := s.Session.Read(buf[:min(len(buf), 8)])
	s.seen += n
	if s.seen >= 100 && s.seen-n < 100 {
		// Let the first frame reach stdout before reading the trailer.
		time.Sleep(40 * time.Millisecond)
	}
	return n, err
}

type slowFirstFrame struct {
	bytes.Buffer
}

func (w *slowFirstFrame) Write(p []byte) (int, error) {
	if w.Len() == 0 {
		time.Sleep(350 * time.Millisecond)
	}
	return w.Buffer.Write(p)
}

func TestConPTYSlowStdoutRetainsTrailer(t *testing.T) {
	t.Setenv("BAYAN_ACTIVE", "")
	t.Setenv("TERM", "xterm")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	const marker = "BAYAN_TRAILER_731"
	sess, err := conpty.Start(ctx, pty.Config{
		Command: "cmd.exe",
		Args:    []string{"/d", "/c", "echo " + strings.Repeat("x", 600) + marker},
		Cols:    80, Rows: 24,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := sess.Close(); err != nil {
			t.Error(err)
		}
	}()
	var out slowFirstFrame
	code, err := New().Run(ctx, RunConfig{
		Session: &narrowReads{Session: sess}, Stdout: &out, Cols: 80, Rows: 24,
	})
	if err != nil || code != 0 {
		t.Fatalf("Run returned %d, %v", code, err)
	}
	if got := strings.Count(out.String(), marker); got != 1 {
		t.Fatalf("trailer count = %d, want 1 in %q", got, out.String())
	}
}
