//go:build windows

package conpty

import (
	"context"
	"testing"
	"time"

	"github.com/Mido191020/bayan-v2/internal/pty"
)

func TestQuoteCmdArg(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"", `""`},
		{"simple", "simple"},
		{"hello world", `"hello world"`},
		{`a"b`, `"a\"b"`},
		{`C:\path\`, `C:\path\`},
		{`C:\my path\`, `"C:\my path\\"`},
	}
	for _, tc := range cases {
		if got := QuoteCmdArg(tc.in); got != tc.want {
			t.Errorf("QuoteCmdArg(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestConPTYStartAndWait(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	sess, err := Start(ctx, pty.Config{
		Command: "cmd.exe",
		Args:    []string{"/c", "exit 0"},
		Cols:    80,
		Rows:    24,
	})
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer sess.Close()

	if err := sess.Resize(100, 30); err != nil {
		t.Fatalf("Resize failed: %v", err)
	}
	code, err := sess.Wait()
	if err != nil {
		t.Fatalf("Wait failed: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
}
