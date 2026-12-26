package engine_test

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Mido191020/bayan-v2/internal/engine"
)

type stuckDrainSession struct {
	unblock chan struct{}
	closed  chan struct{}
}

func (s *stuckDrainSession) Read(p []byte) (int, error) {
	select {
	case <-s.unblock:
		return 0, io.EOF
	case <-s.closed:
		return 0, io.EOF
	}
}
func (s *stuckDrainSession) Write(p []byte) (int, error)    { return len(p), nil }
func (s *stuckDrainSession) Resize(cols, rows uint16) error { return nil }
func (s *stuckDrainSession) Wait() (int, error)             { return 0, nil }
func (s *stuckDrainSession) BeginDrain()                    {} // simulates stalled ConPTY drain
func (s *stuckDrainSession) Close() error {
	select {
	case <-s.closed:
	default:
		close(s.closed)
	}
	return nil
}

// Regression for Dog 25 Finding 1: if BeginDrain() fails to unblock Read(),
// drainOutput must fall back to closeSession() within a bounded window instead
// of hanging forever.
func TestDrainOutputDoesNotHangWhenBeginDrainStalls(t *testing.T) {
	t.Setenv("BAYAN_ACTIVE", "")
	t.Setenv("TERM", "xterm-256color")

	sess := &stuckDrainSession{
		unblock: make(chan struct{}),
		closed:  make(chan struct{}),
	}
	done := make(chan error, 1)
	go func() {
		_, err := engine.New().Run(context.Background(), engine.RunConfig{
			Cols:    80,
			Rows:    24,
			Session: sess,
			Stdin:   strings.NewReader(""),
			Stdout:  io.Discard,
		})
		done <- err
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("engine.Run returned unexpected error: %v", err)
		}
	case <-time.After(2 * time.Second):
		close(sess.unblock)
		t.Fatal("engine.Run hung indefinitely when BeginDrain() did not unblock Read()")
	}
}
