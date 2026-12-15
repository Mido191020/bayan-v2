package bidi

import (
	"bytes"
	"testing"
)

func TestReorderAndFilterWriter(t *testing.T) {
	if got := Reorder("hello", DirAuto); got != "hello" {
		t.Fatalf("expected hello, got %q", got)
	}
	var buf bytes.Buffer
	w := NewFilterWriter(&buf)
	if _, err := w.Write([]byte("hello")); err != nil {
		t.Fatalf("Write error: %v", err)
	}
	if buf.String() != "hello" {
		t.Fatalf("expected hello, got %q", buf.String())
	}
}
