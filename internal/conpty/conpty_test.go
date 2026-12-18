//go:build windows

package conpty

import (
	"context"
	"slices"
	"testing"
	"time"
	"unicode/utf16"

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

func TestChildEnvironment(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	sess, err := Start(ctx, pty.Config{Command: "cmd.exe", Args: []string{"/d", "/c", "exit %BAYAN_TEST_CODE%"}, Env: []string{"Zulu=آخر", "BAYAN_TEST_CODE=42"}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sess.Close() }()
	if code, err := sess.Wait(); code != 42 || err != nil {
		t.Fatalf("child exit %d, %v", code, err)
	}
}

func TestEnvironmentBlockLayout(t *testing.T) {
	env := []string{"Zulu=آخر", "ab=2", "a=1", "Ä=🧪"}
	block, err := environmentBlock(env)
	want := utf16.Encode([]rune("a=1\x00ab=2\x00Zulu=آخر\x00Ä=🧪\x00\x00"))
	if err != nil || !slices.Equal(block, want) || env[0] != "Zulu=آخر" {
		t.Fatalf("block %v, env %v, error %v", block, env, err)
	}
	if _, err := environmentBlock([]string{"a=b\x00x=y"}); err == nil {
		t.Fatal("accepted embedded NUL")
	}
}
