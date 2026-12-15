package pty

import (
	"testing"
)

func TestClampSize(t *testing.T) {
	c, r := ClampSize(0, 0)
	if c != 80 || r != 24 {
		t.Fatalf("ClampSize(0,0) = (%d,%d), want (80,24)", c, r)
	}
	c, r = ClampSize(120, 40)
	if c != 120 || r != 40 {
		t.Fatalf("ClampSize(120,40) = (%d,%d), want (120,40)", c, r)
	}
}

func TestMockSession(t *testing.T) {
	m := NewMockSession(80, 24)
	if _, err := m.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := m.Resize(100, 30); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	code, err := m.Wait()
	if err != nil || code != 0 {
		t.Fatalf("Wait = (%d, %v)", code, err)
	}
}
