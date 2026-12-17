package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRestoreBeforeExit(t *testing.T) {
	if os.Getenv("BAYAN_TEST_MAIN") == "1" {
		os.Args = append(os.Args[:1], os.Args[2:]...)
		main()
		return
	}
	t.Setenv("BAYAN_ACTIVE", "1")
	t.Setenv("VTE_VERSION", "7000")
	for _, tc := range []struct {
		name string
		args []string
		code int
	}{
		{"success", nil, 0},
		{"launch failure", []string{filepath.Join(t.TempDir(), "missing")}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestRestoreBeforeExit$"}, tc.args...)...)
			cmd.Env = append(os.Environ(), "BAYAN_TEST_MAIN=1")
			out, err := cmd.Output()
			var exit *exec.ExitError
			if err != nil && !errors.As(err, &exit) {
				t.Fatal(err)
			}
			if got := cmd.ProcessState.ExitCode(); got != tc.code {
				t.Errorf("exit code = %d, want %d", got, tc.code)
			}
			if got, want := string(out), "\x1b[8l\x1b[8h"; got != want {
				t.Errorf("terminal sequence = %q, want %q", got, want)
			}
		})
	}
}
