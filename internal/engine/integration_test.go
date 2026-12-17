//go:build integration

package engine

import (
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
	wantCode := 259
	if runtime.GOOS != "windows" {
		wantCode = 259 & 0xff
	}
	if code != wantCode {
		t.Fatalf("expected exit code %d, got %d", wantCode, code)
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
