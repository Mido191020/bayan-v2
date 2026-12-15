package shaper

import "testing"

func TestShape(t *testing.T) {
	if got := Shape("hello"); got != "hello" {
		t.Fatalf("expected hello, got %q", got)
	}
	if got := Shape("سلام"); got == "" {
		t.Fatal("expected non-empty shaped Arabic")
	}
}
