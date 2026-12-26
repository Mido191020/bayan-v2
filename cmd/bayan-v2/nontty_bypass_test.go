package main

import (
	"bytes"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
)

// Regression for r1305: when stdout is not a terminal (pipe/redirect/CI),
// bayan-v2 must auto-bypass terminal rendering and emit zero ANSI/OSC escapes.
func TestNonTTYStdoutBypassesANSI(t *testing.T) {
	t.Setenv("BAYAN_ACTIVE", "")
	t.Setenv("TERM", "xterm-256color")

	args := []string{"--"}
	if runtime.GOOS == "windows" {
		args = append(args, "cmd", "/c", "echo", "hi")
	} else {
		args = append(args, "/bin/sh", "-c", "echo hi")
	}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	code := run(args)
	os.Stdout = old
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	_ = r.Close()
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)

	if code != 0 {
		t.Fatalf("run exit code = %d, stdout = %q", code, out)
	}
	if bytes.IndexByte(data, 0x1b) >= 0 || bytes.IndexByte(data, 0x9b) >= 0 {
		t.Fatalf("non-TTY redirected stdout contains escape bytes: %q", out)
	}
	if !strings.Contains(strings.ToLower(out), "hi") {
		t.Fatalf("child output missing from redirected stdout: %q", out)
	}
}
