package engine

import (
	"context"
	"testing"

	"github.com/Mido191020/bayan-v2/internal/conpty"
	"github.com/Mido191020/bayan-v2/internal/pty"
)

func TestDoctorEnvAllowlist(t *testing.T) {
	t.Setenv("AWS_SECRET_ACCESS_KEY", "supersecret")
	t.Setenv("TERM", "xterm-256color")
	rep := BuildDoctorReport("v2.0.0")
	if _, leaked := rep.AllowedEnv["AWS_SECRET_ACCESS_KEY"]; leaked {
		t.Fatal("doctor leaked non-allowlisted env var")
	}
	if rep.AllowedEnv["TERM"] != "xterm-256color" {
		t.Fatalf("expected TERM=xterm-256color, got %q", rep.AllowedEnv["TERM"])
	}
	if rep.FontFace != "Cascadia Mono, Courier New" {
		t.Fatalf("unexpected FontFace %q", rep.FontFace)
	}
}

func TestBypassGuardsAndExitCodes(t *testing.T) {
	t.Setenv("BAYAN_ACTIVE", "1")
	eng := New()
	code, err := eng.Run(context.Background(), RunConfig{Cols: 80, Rows: 24})
	if err != nil || code != 0 {
		t.Fatalf("expected (0, nil) on BAYAN_ACTIVE=1, got (%d, %v)", code, err)
	}
}

func TestConPTYQuoteAndMockSession(t *testing.T) {
	if got := conpty.QuoteCmdArg(`a b"c\`); got != `"a b\"c\\"` {
		t.Fatalf("QuoteCmdArg = %s", got)
	}
	m := pty.NewMockSession(0, 0)
	defer m.Close()
	if m.Cols != 80 || m.Rows != 24 {
		t.Fatalf("expected 80x24 clamp, got %dx%d", m.Cols, m.Rows)
	}
}
