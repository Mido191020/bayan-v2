package engine

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Mido191020/bayan-v2/internal/a11y"
	"github.com/Mido191020/bayan-v2/internal/grid"
	"github.com/Mido191020/bayan-v2/internal/pty"
	"github.com/Mido191020/bayan-v2/internal/render"
	"github.com/Mido191020/bayan-v2/internal/vt"
)

// RuntimeConfig holds hot-reloadable engine configuration.
type RuntimeConfig struct {
	Cols     int
	Rows     int
	A11yMode bool
}

// RunConfig configures a single Engine.Run invocation.
type RunConfig struct {
	Args    []string
	Cols    int
	Rows    int
	A11y    bool
	Dir     string
	Session pty.Session
	Stdin   io.Reader
	Stdout  io.Writer
}

// Engine is the Strangler Fig contract decoupling CLI from the text engine.
type Engine interface {
	Run(ctx context.Context, cfg RunConfig) (exitCode int, err error)
}

// DefaultEngine implements Engine with atomic.Pointer[RuntimeConfig].
type DefaultEngine struct {
	cfg atomic.Pointer[RuntimeConfig]
}

// New creates a DefaultEngine.
func New() *DefaultEngine {
	e := &DefaultEngine{}
	e.cfg.Store(&RuntimeConfig{Cols: 80, Rows: 24})
	return e
}

// Run executes the 3-goroutine supervision loop, honoring BAYAN_ACTIVE=1 and TERM=dumb bypasses.
func (e *DefaultEngine) Run(ctx context.Context, cfg RunConfig) (int, error) {
	if os.Getenv("BAYAN_ACTIVE") == "1" || os.Getenv("TERM") == "dumb" {
		if len(cfg.Args) == 0 {
			return 0, nil
		}
		c := exec.CommandContext(ctx, cfg.Args[0], cfg.Args[1:]...)
		c.Stdin = cfg.Stdin
		c.Stdout = cfg.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				return ee.ExitCode(), nil
			}
			return 1, err
		}
		return 0, nil
	}
	cols, rows := pty.ClampSize(uint16(cfg.Cols), uint16(cfg.Rows))
	a11yState := a11y.Detect()
	e.cfg.Store(&RuntimeConfig{
		Cols:     int(cols),
		Rows:     int(rows),
		A11yMode: cfg.A11y || a11yState.ScreenReader,
	})

	sess := cfg.Session
	if sess == nil {
		var cmd string
		var args []string
		if len(cfg.Args) > 0 {
			cmd = cfg.Args[0]
			args = cfg.Args[1:]
		}
		var err error
		sess, err = startSession(ctx, pty.Config{
			Command: cmd,
			Args:    args,
			Cols:    cols,
			Rows:    rows,
		})
		if err != nil {
			return 1, err
		}
	}

	g := grid.New(int(cols), int(rows))
	parser := vt.NewParser(g)
	rnd := &render.Renderer{A11yMode: e.cfg.Load().A11yMode}
	if cfg.Dir != "" {
		rnd.SetDir(cfg.Dir)
	} else if dir := os.Getenv("BAYAN_DIR"); dir != "" {
		rnd.SetDir(dir)
	}

	var wg sync.WaitGroup
	// G1: stdin -> session (detached from wg so blocking Stdin.Read never deadlocks child exit)
	if cfg.Stdin != nil {
		go func() {
			buf := make([]byte, 4096)
			for {
				n, err := cfg.Stdin.Read(buf)
				if n > 0 {
					_, _ = sess.Write(buf[:n])
				}
				if err != nil {
					return
				}
			}
		}()
	}

	// G2: session -> vt -> grid -> render -> stdout (with 8ms coalesce / 16ms frame tick)
	g2Done := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(g2Done)

		chunks := make(chan []byte, 16)
		go func() {
			defer close(chunks)
			buf := make([]byte, 4096)
			for {
				n, err := sess.Read(buf)
				if n > 0 {
					cp := make([]byte, n)
					copy(cp, buf[:n])
					chunks <- cp
				}
				if err != nil {
					return
				}
			}
		}()

		var outBuf []byte
		var altSan PassthroughSanitizer
		prevSync := false
		prevSCPDir := ""
		dirty := false
		var coalesceTimer *time.Timer
		var coalesceC <-chan time.Time
		frameTicker := time.NewTicker(render.FrameTick)
		defer frameTicker.Stop()

		flush := func() {
			if !dirty || cfg.Stdout == nil {
				return
			}
			outBuf = rnd.RenderANSI(g, outBuf)
			if len(outBuf) > 0 {
				_, _ = cfg.Stdout.Write(outBuf)
			}
			dirty = false
		}

		for {
			select {
			case chunk, ok := <-chunks:
				if !ok {
					if coalesceTimer != nil {
						coalesceTimer.Stop()
					}
					flush()
					return
				}
				wasAlt := g.AltActive
				parser.Feed(chunk)
				rnd.ExplicitBypass = parser.ExplicitBidi
				if parser.SCPDir != prevSCPDir {
					prevSCPDir = parser.SCPDir
					if cfg.Dir == "" && parser.SCPDir != "" {
						rnd.SetDir(parser.SCPDir)
					}
				}
				if parser.SyncMode != prevSync {
					if parser.SyncMode {
						rnd.BeginSyncUpdate()
					} else {
						rnd.EndSyncUpdate()
					}
					prevSync = parser.SyncMode
				}
				if cfg.Stdout != nil {
					if g.AltActive || wasAlt {
						if sanitized := altSan.Sanitize(chunk); len(sanitized) > 0 {
							_, _ = cfg.Stdout.Write(sanitized)
						}
						dirty = false
					} else {
						altSan.Reset()
						dirty = true
						if coalesceTimer == nil {
							coalesceTimer = time.NewTimer(render.CoalesceWindow)
							coalesceC = coalesceTimer.C
						} else {
							coalesceTimer.Reset(render.CoalesceWindow)
						}
					}
				}
			case <-coalesceC:
				coalesceC = nil
				coalesceTimer = nil
				flush()
			case <-frameTicker.C:
				if dirty && !rnd.IsSyncActive() {
					if coalesceTimer != nil {
						coalesceTimer.Stop()
						coalesceTimer = nil
						coalesceC = nil
					}
					flush()
				}
			}
		}
	}()

	// G3: context cancellation / teardown
	done := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		select {
		case <-ctx.Done():
			_ = sess.Close()
		case <-done:
		}
	}()

	code, err := sess.Wait()
	close(done)
	select {
	case <-g2Done:
	case <-time.After(200 * time.Millisecond):
		_ = sess.Close()
	}
	wg.Wait()
	_ = sess.Close()
	return code, err
}

// DoctorReport is the JSON output of `bayan doctor --json`.
type DoctorReport struct {
	Version    string            `json:"version"`
	FontFace   string            `json:"font_face"`
	AllowedEnv map[string]string `json:"allowed_env"`
}

var doctorAllowlist = []string{
	"TERM",
	"TERM_PROGRAM",
	"TERM_PROGRAM_VERSION",
	"COLORTERM",
	"WT_SESSION",
	"WT_PROFILE_ID",
	"ConEmuPID",
	"LANG",
	"LC_ALL",
	"LC_CTYPE",
	"NO_COLOR",
	"CLICOLOR",
	"CLICOLOR_FORCE",
	"BAYAN_A11Y",
	"BAYAN_ACTIVE",
	"BAYAN_DIR",
	"BAYAN_SHAPE",
	"BAYAN_ISOLATE",
}

// BuildDoctorReport builds a DoctorReport using a strict environment allowlist.
func BuildDoctorReport(version string) DoctorReport {
	env := make(map[string]string, len(doctorAllowlist))
	for _, k := range doctorAllowlist {
		if v, ok := os.LookupEnv(k); ok {
			env[k] = v
		}
	}
	return DoctorReport{
		Version:    version,
		FontFace:   "Cascadia Mono, Courier New",
		AllowedEnv: env,
	}
}

// MarshalDoctorJSON serializes the doctor report.
func MarshalDoctorJSON(version string) ([]byte, error) {
	return json.Marshal(BuildDoctorReport(version))
}

// GetTerminalSize returns the host terminal dimensions, defaulting to 80x24.
func GetTerminalSize() (int, int) {
	return pty.GetTerminalSize()
}

// EnableRawMode puts the host terminal into raw/VT mode and returns a restore function.
// When VTE_VERSION is set, it emits CSI 8 l (Explicit Mode) on startup and restores CSI 8 h on exit.
func EnableRawMode() func() {
	rawRestore := pty.EnableRawMode()
	vte := os.Getenv("VTE_VERSION") != ""
	if vte {
		_, _ = os.Stdout.WriteString("\x1b[8l")
	}
	return func() {
		if vte {
			_, _ = os.Stdout.WriteString("\x1b[8h")
		}
		rawRestore()
	}
}
