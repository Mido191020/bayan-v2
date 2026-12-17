package engine

import (
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

type sharedInput struct {
	started chan struct{}
	keys    chan string
}

func (s *sharedInput) Read(p []byte) (int, error) {
	return s.ReadContext(context.Background(), p)
}

func (s *sharedInput) ReadContext(ctx context.Context, p []byte) (int, error) {
	select {
	case s.started <- struct{}{}:
	case <-ctx.Done():
		return 0, ctx.Err()
	}
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case keys := <-s.keys:
		return copy(p, keys), io.EOF
	}
}

type inputSession struct {
	wait    func()
	written chan string
	chunkedMockSession
}

func (s *inputSession) Wait() (int, error)          { s.wait(); return 0, nil }
func (s *inputSession) Write(p []byte) (int, error) { s.written <- string(p); return len(p), nil }

func TestRunInputOwnership(t *testing.T) {
	t.Setenv("BAYAN_ACTIVE", "")
	t.Setenv("TERM", "xterm")
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	source := &sharedInput{make(chan struct{}), make(chan string)}
	first := &inputSession{written: make(chan string, 1)}
	first.wait = func() {
		select {
		case <-source.started:
		case <-ctx.Done():
		}
	}
	const keys = "عאپ\u0627"
	var got string
	second := &inputSession{written: make(chan string, 1)}
	second.wait = func() {
		first.wait()
		select {
		case source.keys <- keys:
		case <-ctx.Done():
			return
		}
		select {
		case got = <-second.written:
		case <-ctx.Done():
		}
	}
	eng := New()
	for _, sess := range []*inputSession{first, second} {
		if _, err := eng.Run(ctx, RunConfig{Session: sess, Stdin: source}); err != nil {
			t.Fatal(err)
		}
	}
	if len(first.written) != 0 || got != keys {
		t.Fatalf("first got %d writes, second got %q", len(first.written), got)
	}
}

func TestPumpInputFileReuse(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	defer func() {
		if w != nil {
			if err := w.Close(); err != nil {
				t.Error(err)
			}
		}
	}()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); pumpInput(ctx, r, io.Discard) }()
	time.Sleep(30 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("file input did not stop")
	}
	if _, err := io.WriteString(w, "next"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	w = nil
	var out bytes.Buffer
	pumpInput(t.Context(), r, &out)
	if out.String() != "next" {
		t.Fatalf("second input got %q", out.String())
	}
}

type failedInputWriter struct{}

func (failedInputWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestPumpInputStopsOnWriteError(t *testing.T) {
	src := strings.NewReader(strings.Repeat("x", 8192))
	pumpInput(t.Context(), src, failedInputWriter{})
	if src.Len() != 4096 {
		t.Fatalf("remaining bytes %d", src.Len())
	}
}

func TestPumpInputClosesOwnedPipe(t *testing.T) {
	r, w := io.Pipe()
	defer func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	}()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		pumpInput(ctx, r, io.Discard)
	}()
	if _, err := w.Write([]byte("a")); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("owned input failed to stop")
	}
	if _, err := w.Write([]byte("b")); err != io.ErrClosedPipe {
		t.Fatalf("write after cancel: %v", err)
	}
}
