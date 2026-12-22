package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// The Linux script utility gives the CLI a real controlling PTY. The child
// signals its parent only after the proxy has started it.
func TestProxyTerminal(t *testing.T) {
	if child := os.Getenv("BAYAN_TEST_PTY_CHILD"); child != "" {
		os.Args = []string{"bayan-v2", "/bin/true"}
		switch child {
		case "SIGTERM":
			os.Args = []string{"bayan-v2", "/bin/sh", "-c", "kill -TERM $PPID"}
		case "failure":
			os.Args = []string{"bayan-v2", "/nonexistent/bayan-missing-command"}
		}
		main()
		return
	}
	t.Setenv("BAYAN_ACTIVE", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("BAYAN_TEST_BIN", os.Args[0])
	for _, tc := range []struct{ name, vte, program string }{
		{"VTE", "7000", ""},
		{"Mintty", "", "mintty"},
		{"SwiftTerm", "", "SwiftTerm"},
		{"SIGTERM", "7000", ""},
		{"failure", "7000", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("VTE_VERSION", tc.vte)
			t.Setenv("TERM_PROGRAM", tc.program)
			t.Setenv("BAYAN_TEST_PTY_CHILD", tc.name)
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "script", "-q", "-e", "-c", `exec "$BAYAN_TEST_BIN" -test.run=^TestProxyTerminal$`, "/dev/null")
			out, err := cmd.CombinedOutput()
			if tc.name == "failure" {
				if err == nil {
					t.Fatalf("expected non-zero exit for %s, got nil (out=%q)", tc.name, out)
				}
			} else if tc.name != "SIGTERM" && err != nil {
				t.Fatalf("%v: %q", err, out)
			}
			const start = "\x1b[8l\x1b[1 k"
			const end = "\x1b]8;;\x1b\\\x1b[8h\x1b[0 k"
			if !strings.HasPrefix(string(out), start) || !strings.HasSuffix(string(out), end) {
				t.Fatalf("unbalanced terminal modes: %q", out)
			}
		})
	}
}

func TestProxyPipe(t *testing.T) {
	t.Setenv("BAYAN_ACTIVE", "")
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("VTE_VERSION", "7000")
	t.Setenv("BAYAN_TEST_PTY_CHILD", "VTE")
	out, err := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestProxyTerminal$").Output()
	if err != nil || len(out) > 0 {
		t.Fatalf("redirected output %q, error %v", out, err)
	}
}
