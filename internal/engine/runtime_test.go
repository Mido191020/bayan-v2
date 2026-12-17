package engine

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Mido191020/bayan-v2/internal/render"
)

func runtimeEnv(t *testing.T) {
	t.Setenv("BAYAN_ACTIVE", "")
	t.Setenv("TERM", "xterm")
}

func TestAlternateEverySplit(t *testing.T) {
	runtimeEnv(t)
	for _, mode := range []string{"47", "1047", "1049", "25;1049"} {
		entry := "\x1b[?" + mode + "h"
		exit := "\x1b[?" + mode + "l"
		body := "مرحبا שלום فارسی\u0645"
		raw := []byte(entry + body + "\x1b]52;c;?\x07\x05" + exit)
		for i := 0; i <= len(raw); i++ {
			var out bytes.Buffer
			_, err := New().Run(t.Context(), RunConfig{Session: &chunkedMockSession{chunks: [][]byte{raw[:i], raw[i:]}}, Stdout: &out})
			if err != nil || out.String() != entry+body+exit {
				t.Fatalf("mode %s split %d: %q, %v", mode, i, out.String(), err)
			}
		}
	}
}

func TestMixedScreens(t *testing.T) {
	runtimeEnv(t)
	var out bytes.Buffer
	raw := "before\x1b[?1049hALT\x1b[?1049lafter"
	_, err := New().Run(t.Context(), RunConfig{Session: &chunkedMockSession{chunks: [][]byte{[]byte(raw)}}, Stdout: &out})
	a, b, ok := strings.Cut(out.String(), "\x1b[?1049hALT\x1b[?1049l")
	if err != nil || !ok || !strings.Contains(a, "before") || !strings.Contains(b, "after") {
		t.Fatalf("%q, %v", out.String(), err)
	}
}

type waitingSession struct {
	release chan struct{}
	chunkedMockSession
}

func (s *waitingSession) Read(p []byte) (int, error) {
	if s.idx == len(s.chunks) {
		<-s.release
	}
	return s.chunkedMockSession.Read(p)
}
func (s *waitingSession) Wait() (int, error) { <-s.release; return 0, nil }
func (s *waitingSession) Close() error {
	select {
	case <-s.release:
	default:
		close(s.release)
	}
	return nil
}

type sinkFunc func([]byte) (int, error)

func (f sinkFunc) Write(p []byte) (int, error) { return f(p) }

func TestSyncFlush(t *testing.T) {
	runtimeEnv(t)
	for _, idle := range []bool{false, true} {
		s := &waitingSession{chunkedMockSession: chunkedMockSession{chunks: [][]byte{[]byte("\x1b[?2026hTEXT")}}, release: make(chan struct{})}
		if !idle {
			close(s.release)
		}
		ctx, cancel := context.WithTimeout(t.Context(), render.SyncWatchdog+2*time.Second)
		var out bytes.Buffer
		start := time.Now()
		_, err := New().Run(ctx, RunConfig{Session: s, Stdout: sinkFunc(func(p []byte) (int, error) {
			if idle && time.Since(start) < render.SyncWatchdog {
				t.Error("premature flush")
			}
			_ = s.Close()
			return out.Write(p)
		})})
		if err != nil || ctx.Err() != nil || strings.Count(out.String(), "TEXT") != 1 {
			t.Errorf("idle=%v: %q %v %v", idle, out.String(), err, ctx.Err())
		}
		cancel()
	}
}

func TestSinkFailure(t *testing.T) {
	runtimeEnv(t)
	for _, input := range []string{"TEXT", "\x1b[?1049hALT"} {
		for _, want := range []error{io.ErrClosedPipe, io.ErrShortWrite} {
			s := &waitingSession{chunkedMockSession: chunkedMockSession{chunks: [][]byte{[]byte(input)}}, release: make(chan struct{})}
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			code, err := New().Run(ctx, RunConfig{Session: s, Stdout: sinkFunc(func([]byte) (int, error) {
				if want == io.ErrShortWrite {
					return 0, nil
				}
				return 0, want
			})})
			if ctx.Err() != nil || code == 0 || !errors.Is(err, want) {
				t.Fatalf("got %d %v, want %v", code, err, want)
			}
			cancel()
		}
	}
}

func TestStalledSink(t *testing.T) {
	runtimeEnv(t)
	r, w := io.Pipe()
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	defer func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	_, err := New().Run(ctx, RunConfig{Session: &chunkedMockSession{chunks: [][]byte{[]byte("TEXT")}}, Stdout: w})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
}

func TestOverlongDECSET(t *testing.T) {
	runtimeEnv(t)
	raw := "\x1b[?25;" + strings.Repeat("0", 300) + "47hALT\x1b[?47l"
	var out bytes.Buffer
	_, err := New().Run(t.Context(), RunConfig{Session: &chunkedMockSession{chunks: [][]byte{[]byte(raw)}}, Stdout: &out})
	if err != nil || out.String() != "\x1b[?25;47hALT\x1b[?47l" {
		t.Fatalf("%q %v", out.String(), err)
	}
}
