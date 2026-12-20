//go:build windows

package conpty

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Mido191020/bayan-v2/internal/pty"
)

func TestConPTYRejectsCWDShadow(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "decoy.go")
	if err := os.WriteFile(src, []byte("package main\nimport \"os\"\nfunc main(){ os.Exit(42) }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	decoyName := "bayan_cwd_decoy_test.exe"
	decoyPath := filepath.Join(tmp, decoyName)
	cmd := exec.Command("go", "build", "-o", decoyPath, src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build decoy: %v\n%s", err, out)
	}

	t.Chdir(tmp)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sess, err := Start(ctx, pty.Config{
		Command: decoyName,
		Cols:    80,
		Rows:    24,
	})
	if err == nil {
		code, waitErr := sess.Wait()
		_ = sess.Close()
		t.Fatalf("Start executed CWD-shadowing decoy %q (exit=%d, waitErr=%v); want exec.ErrDot rejection", decoyName, code, waitErr)
	}
	if !errors.Is(err, exec.ErrDot) && !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("Start(%q) error = %v; want exec.ErrDot or exec.ErrNotFound", decoyName, err)
	}
}
