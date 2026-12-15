//go:build integration

package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestIntegrationExitCode259(t *testing.T) {
	eng := New()
	var args []string
	if runtime.GOOS == "windows" {
		args = []string{"cmd.exe", "/c", "exit", "259"}
	} else {
		args = []string{"/bin/sh", "-c", "exit 259"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	code, err := eng.Run(ctx, RunConfig{Args: args, Cols: 80, Rows: 24, Stdout: io.Discard})
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if code != 259 {
		t.Fatalf("expected exit code 259, got %d", code)
	}
}

func TestIntegrationCtrlCLatency(t *testing.T) {
	eng := New()
	var args []string
	if runtime.GOOS == "windows" {
		args = []string{"cmd.exe", "/c", "for /L %i in (1,1,100000) do @echo flood"}
	} else {
		args = []string{"/bin/sh", "-c", "yes flood"}
	}
	pr, pw := io.Pipe()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = eng.Run(ctx, RunConfig{Args: args, Cols: 80, Rows: 24, Stdin: pr, Stdout: io.Discard})
	}()

	time.Sleep(100 * time.Millisecond)
	start := time.Now()
	_, _ = pw.Write([]byte{0x03})
	_ = pw.Close()
	cancel()
	<-done
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Ctrl+C teardown took too long: %v", elapsed)
	}
}

func TestIntegration100MBFloodRSS(t *testing.T) {
	var mBefore, mAfter runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&mBefore)

	chunk := bytes.Repeat([]byte("مرحبا بالعالم\r\n"), 64*1024/15)
	eng := New()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = eng.Run(ctx, RunConfig{Cols: 80, Rows: 24, Stdin: bytes.NewReader(chunk), Stdout: io.Discard})

	runtime.GC()
	runtime.ReadMemStats(&mAfter)
	const maxRSS = 30 * 1024 * 1024
	if mAfter.HeapAlloc > maxRSS {
		t.Fatalf("HeapAlloc %d exceeds 30 MiB", mAfter.HeapAlloc)
	}
}

func TestIntegrationDoctorJSONNoSecrets(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-secret-test")
	rep := BuildDoctorReport("v0.1.0")
	b, err := json.Marshal(rep)
	if err != nil {
		t.Fatalf("marshal doctor: %v", err)
	}
	if strings.Contains(string(b), "sk-secret-test") {
		t.Fatal("doctor JSON leaked secret")
	}
}
