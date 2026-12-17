package engine

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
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
	Session pty.Session
	// Files stay open. Reusable blocking sources implement ReadContext.
	// Other ReadClosers transfer ownership and must unblock on Close.
	// Plain readers must return promptly.
	Stdin io.Reader
	// Blocking sinks should implement WriteContext(context.Context, []byte)
	// (int, error). Cancellation also interrupts an io.PipeWriter.
	Stdout io.Writer
	Dir    string
	Args   []string
	Cols   int
	Rows   int
	A11y   bool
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

// Run supervises a PTY session, honoring BAYAN_ACTIVE=1 and TERM=dumb bypasses.
func (e *DefaultEngine) Run(ctx context.Context, cfg RunConfig) (int, error) {
	if os.Getenv("BAYAN_ACTIVE") == "1" || os.Getenv("TERM") == "dumb" {
		if len(cfg.Args) == 0 {
			return 0, nil
		}
		c := exec.CommandContext(ctx, cfg.Args[0], cfg.Args[1:]...) // #nosec G204 -- bypass executes the caller-selected command directly, without a shell.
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
	if cfg.Cols < 0 || cfg.Cols > math.MaxUint16 || cfg.Rows < 0 || cfg.Rows > math.MaxUint16 {
		return 1, errors.New("invalid terminal dimensions")
	}
	cols, rows := pty.ClampSize(uint16(cfg.Cols), uint16(cfg.Rows))
	a11yState := a11y.Detect()
	e.cfg.Store(&RuntimeConfig{
		Cols:     int(cols),
		Rows:     int(rows),
		A11yMode: cfg.A11y || a11yState.ScreenReader,
	})

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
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
	inputCtx, stopInput := context.WithCancel(ctx)
	if cfg.Stdin != nil {
		wg.Go(func() { pumpInput(inputCtx, cfg.Stdin, sess) })
	}

	var closeOnce sync.Once
	closeSession := func() { closeOnce.Do(func() { _ = sess.Close() }) }
	wg.Go(func() {
		<-ctx.Done()
		closeSession()
	})

	// Only this goroutine reads the PTY, including during ConPTY shutdown.
	var readErr error
	chunks := make(chan []byte, 16)
	wg.Go(func() {
		defer close(chunks)
		buf := make([]byte, 4096)
		for {
			n, err := sess.Read(buf)
			if n > 0 {
				select {
				case chunks <- append([]byte(nil), buf[:n]...):
				case <-ctx.Done():
					return
				}
			}
			if err != nil {
				readErr = err
				return
			}
		}
	})
	outputDone := make(chan error, 1)
	wg.Go(func() {
		err := renderOutput(ctx, cfg, parser, rnd, chunks)
		if err != nil {
			cancel()
		}
		outputDone <- err
	})

	code, err := sess.Wait()
	stopInput()
	var sinkErr error
	select {
	case sinkErr = <-outputDone:
	case <-time.After(250 * time.Millisecond):
		if d, ok := sess.(interface{ BeginDrain() }); ok {
			d.BeginDrain()
		} else {
			closeSession()
		}
		sinkErr = <-outputDone
	}
	cancel()
	wg.Wait()
	// A ConPTY watchdog timeout means the reader lost part of the output.
	if sinkErr == nil && errors.Is(readErr, os.ErrDeadlineExceeded) {
		sinkErr = readErr
	}
	if sinkErr != nil {
		if code == 0 {
			code = 1
		}
		return code, sinkErr
	}
	return code, err
}

func renderOutput(ctx context.Context, cfg RunConfig, parser *vt.Parser, rnd *render.Renderer, chunks <-chan []byte) error {
	if pipe, ok := cfg.Stdout.(*io.PipeWriter); ok {
		stop := context.AfterFunc(ctx, func() { _ = pipe.CloseWithError(ctx.Err()) })
		defer stop()
	}
	var sinkErr error
	write := func(data []byte) {
		if sinkErr != nil || len(data) == 0 || cfg.Stdout == nil {
			return
		}
		var n int
		if w, ok := cfg.Stdout.(interface {
			WriteContext(context.Context, []byte) (int, error)
		}); ok {
			n, sinkErr = w.WriteContext(ctx, data)
		} else {
			n, sinkErr = cfg.Stdout.Write(data)
		}
		if sinkErr != nil && ctx.Err() != nil && errors.Is(sinkErr, io.ErrClosedPipe) {
			sinkErr = ctx.Err()
		}
		if sinkErr == nil && n != len(data) {
			sinkErr = io.ErrShortWrite
		}
	}
	g := parser.Grid
	var outBuf []byte
	var altSan PassthroughSanitizer
	prevSCPDir := ""
	prevSync := false
	defer rnd.EndSyncUpdate()
	updateModes := func() {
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
	}
	dirty := false
	flush := func() {
		if !dirty || g.AltActive || rnd.IsSyncActive() || cfg.Stdout == nil {
			return
		}
		outBuf = rnd.RenderANSI(g, outBuf)
		write(outBuf)
		dirty = false
	}
	beforeAlt := func(seq []byte) {
		updateModes()
		dirty = true
		rnd.EndSyncUpdate()
		flush()
		altSan.Reset()
		write(altSan.Sanitize(seq))
	}
	frame := time.NewTicker(render.FrameTick)
	defer frame.Stop()
	timer := time.NewTimer(render.CoalesceWindow)
	timer.Stop()
	defer timer.Stop()
	for sinkErr == nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case chunk, ok := <-chunks:
			if !ok {
				rnd.EndSyncUpdate()
				flush()
				return sinkErr
			}
			for len(chunk) > 0 && sinkErr == nil {
				alt := g.AltActive
				n := parser.FeedScreen(chunk, beforeAlt)
				updateModes()
				if alt {
					write(altSan.Sanitize(chunk[:n]))
					if !g.AltActive {
						// DECRST already restored the host's primary screen.
						g.ClearDirty()
					}
				} else if !g.AltActive {
					dirty = true
				}
				chunk = chunk[n:]
			}
			if dirty {
				timer.Reset(render.CoalesceWindow)
			}
		case <-timer.C:
			flush()
		case <-frame.C:
			flush()
		}
	}
	return sinkErr
}

// DoctorReport is the JSON output of `bayan doctor --json`.
type DoctorReport struct {
	AllowedEnv map[string]string `json:"allowed_env"`
	Version    string            `json:"version"`
	FontFace   string            `json:"font_face"`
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
