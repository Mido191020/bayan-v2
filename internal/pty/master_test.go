//go:build linux || darwin

package pty

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func TestMasterPollAndResize(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	s, err := StartUnix(ctx, Config{Command: "/bin/sh", Args: []string{"-c", "read line; printf done"}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = s.Close(); _, _ = s.Wait() }()
	if err = s.Resize(91, 25); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := s.Read(make([]byte, 16)); done <- err }()
	select {
	case err := <-done:
		t.Errorf("idle read returned early: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	if err = s.Resize(80, 24); !errors.Is(err, os.ErrClosed) {
		t.Errorf("resize after close: %v", err)
	}
}
