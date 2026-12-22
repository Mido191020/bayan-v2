package main

import (
	"bytes"
	"debug/buildinfo"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRedirectedOutput(t *testing.T) {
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
			cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestRedirectedOutput$"}, tc.args...)...)
			cmd.Env = append(os.Environ(), "BAYAN_TEST_MAIN=1")
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			var exit *exec.ExitError
			if err != nil && !errors.As(err, &exit) {
				t.Fatal(err)
			}
			if got := cmd.ProcessState.ExitCode(); got != tc.code {
				t.Errorf("exit code = %d, want %d", got, tc.code)
			}
			if got, want := string(out), ""; got != want {
				t.Errorf("terminal sequence = %q, want %q", got, want)
			}
			if tc.code != 0 && stderr.Len() == 0 {
				t.Errorf("expected diagnostic message on stderr for exit code %d", tc.code)
			}
		})
	}
}

func TestCLIVersion(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bayan-v2")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	for _, flags := range []string{"", "-X main.version=0.2.1 -X main.commit=testing"} {
		if out, err := exec.Command("go", "build", "-ldflags", flags, "-o", bin, ".").CombinedOutput(); err != nil {
			t.Fatalf("build: %v\n%s", err, out)
		}
		info, err := buildinfo.ReadFile(bin)
		if err != nil {
			t.Fatal(err)
		}
		want := info.Main.Version
		if want == "" || want == "(devel)" {
			want = "dev"
		}
		if flags != "" {
			want = "0.2.1 (testing)"
		}
		out, err := exec.Command(bin, "--version").CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != "bayan-v2 "+want {
			t.Fatalf("--version = %q, %v, want bayan-v2 %s", out, err, want)
		}
	}
}
