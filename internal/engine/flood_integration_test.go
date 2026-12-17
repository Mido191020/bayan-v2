//go:build integration && !race

package engine

import (
	"bytes"
	"context"
	"io"
	"runtime"
	"testing"
	"time"
)

type floodSession struct {
	chunk []byte
	rem   int64
}

func (f *floodSession) Read(p []byte) (int, error) {
	if f.rem <= 0 {
		return 0, io.EOF
	}
	n := copy(p, f.chunk)
	if int64(n) > f.rem {
		n = int(f.rem)
	}
	f.rem -= int64(n)
	return n, nil
}
func (f *floodSession) Write(p []byte) (int, error)    { return len(p), nil }
func (f *floodSession) Resize(cols, rows uint16) error { return nil }
func (f *floodSession) Wait() (int, error)             { return 0, nil }
func (f *floodSession) Close() error                   { return nil }

func TestIntegration100MBFloodRSS(t *testing.T) {
	var mBefore, mAfter runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&mBefore)

	chunk := bytes.Repeat([]byte("مرحبا بالعالم\r\n"), 64*1024/15)
	sess := &floodSession{chunk: chunk, rem: 100 * 1024 * 1024}
	eng := New()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	code, err := eng.Run(ctx, RunConfig{Cols: 80, Rows: 24, Session: sess, Stdout: io.Discard})
	if err != nil || code != 0 {
		t.Fatalf("eng.Run failed: code=%d err=%v", code, err)
	}

	runtime.GC()
	runtime.ReadMemStats(&mAfter)
	const maxRSS = 30 * 1024 * 1024
	if mAfter.HeapAlloc > maxRSS {
		t.Fatalf("HeapAlloc %d exceeds 30 MiB", mAfter.HeapAlloc)
	}
}
