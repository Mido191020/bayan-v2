//go:build windows

package conpty

import (
	"context"
	"testing"
	"time"

	"github.com/Mido191020/bayan-v2/internal/pty"
)

func TestConPTYExit259(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	sess, err := Start(ctx, pty.Config{
		Command: "cmd.exe",
		Args:    []string{"/c", "exit 259"},
		Cols:    80,
		Rows:    24,
	})
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer func() { _ = sess.Close() }()

	code, err := sess.Wait()
	if err != nil {
		t.Fatalf("Wait failed: %v", err)
	}
	if code != 259 {
		t.Fatalf("exit code = %d, want 259", code)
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
	defer func() {
		if err := sess.Close(); err != nil {
			t.Error(err)
		}
	}()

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

func TestConPTYCloseWithStoppedReader(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sess, err := Start(ctx, pty.Config{
		Command: "cmd.exe",
		Args:    []string{"/d", "/c", "for /L %i in (1,1,100000) do @echo flood"},
		Cols:    80, Rows: 24,
	})
	if err != nil {
		t.Fatal(err)
	}
	var one [1]byte
	if _, err := sess.Read(one[:]); err != nil {
		t.Fatal(err)
	}
	waited := make(chan error, 1)
	go func() {
		_, err := sess.Wait()
		waited <- err
	}()
	cancel()
	closed := make(chan error, 1)
	go func() { closed <- sess.Close() }()
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
		if err := <-waited; err != nil {
			t.Fatalf("concurrent Wait: %v", err)
		}
	case <-time.After(7 * time.Second):
		t.Fatal("Close blocked with stopped output reader")
	}
}
