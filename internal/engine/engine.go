package engine

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"strings"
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

// Run supervises a PTY session, honoring BAYAN_ACTIVE=1, TERM=dumb, and non-TTY stdout bypasses.
func (e *DefaultEngine) Run(ctx context.Context, cfg RunConfig) (int, error) {
	stdoutIsProcess := cfg.Stdout == nil || cfg.Stdout == os.Stdout
	if os.Getenv("BAYAN_ACTIVE") == "1" || os.Getenv("TERM") == "dumb" || (cfg.Session == nil && stdoutIsProcess && !terminalOutput()) {
		return runBypass(ctx, cfg)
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
	sess, err := openSession(ctx, cfg, cols, rows)
	if err != nil {
		return 1, err
	}

	g := grid.New(int(cols), int(rows))
	parser := vt.NewParser(g)
	rnd := &render.Renderer{
		A11yMode: e.cfg.Load().A11yMode,
		NoColor:  a11yState.NoColor && !a11yState.ForceColor,
	}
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
		readErr = readSession(ctx, sess, chunks)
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
	sinkErr := drainOutput(sess, outputDone, closeSession)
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

func runBypass(ctx context.Context, cfg RunConfig) (int, error) {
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

func openSession(ctx context.Context, cfg RunConfig, cols, rows uint16) (pty.Session, error) {
	if cfg.Session != nil {
		return cfg.Session, nil
	}
	cmd := pty.Config{Cols: cols, Rows: rows}
	if len(cfg.Args) > 0 {
		cmd.Command, cmd.Args = cfg.Args[0], cfg.Args[1:]
	}
	return startSession(ctx, cmd)
}

func readSession(ctx context.Context, sess pty.Session, chunks chan<- []byte) error {
	defer close(chunks)
	buf := make([]byte, 4096)
	for {
		n, err := sess.Read(buf)
		if n > 0 {
			select {
			case chunks <- append([]byte(nil), buf[:n]...):
			case <-ctx.Done():
				return nil
			}
		}
		if err != nil {
			return err
		}
	}
}

func drainOutput(sess pty.Session, outputDone <-chan error, closeSession func()) error {
	t1 := time.NewTimer(250 * time.Millisecond)
	defer t1.Stop()
	select {
	case err := <-outputDone:
		return err
	case <-t1.C:
		if d, ok := sess.(interface{ BeginDrain() }); ok {
			d.BeginDrain()
			t2 := time.NewTimer(250 * time.Millisecond)
			defer t2.Stop()
			select {
			case err := <-outputDone:
				return err
			case <-t2.C:
				closeSession()
			}
		} else {
			closeSession()
		}
		return <-outputDone
	}
}

func renderOutput(ctx context.Context, cfg RunConfig, parser *vt.Parser, rnd *render.Renderer, chunks <-chan []byte) error {
	if pipe, ok := cfg.Stdout.(*io.PipeWriter); ok {
		stop := context.AfterFunc(ctx, func() { _ = pipe.CloseWithError(ctx.Err()) })
		defer stop()
	}

	out := screenOutput{ctx: ctx, stdout: cfg.Stdout, dir: cfg.Dir, parser: parser, rnd: rnd}
	defer rnd.EndSyncUpdate()

	frame := time.NewTicker(render.FrameTick)
	defer frame.Stop()
	timer := time.NewTimer(render.CoalesceWindow)
	timer.Stop()
	defer timer.Stop()
	for out.err == nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case chunk, ok := <-chunks:
			if !ok {
				rnd.EndSyncUpdate()
				out.flush()
				if parser.CursorHidden {
					out.write([]byte("\x1b[?25h"))
				}
				return out.err
			}
			out.consume(chunk)
			if out.dirty {
				timer.Reset(render.CoalesceWindow)
			}
		case <-timer.C:
			out.flush()
		case <-frame.C:
			out.flush()
		}
	}
	return out.err
}

type screenOutput struct {
	ctx             context.Context
	stdout          io.Writer
	err             error
	parser          *vt.Parser
	rnd             *render.Renderer
	dir, prevSCPDir string
	outBuf          []byte
	altSan          PassthroughSanitizer
	dirty, prevSync bool
}

func (o *screenOutput) write(data []byte) {
	if o.err != nil || len(data) == 0 || o.stdout == nil {
		return
	}
	var n int
	if w, ok := o.stdout.(interface {
		WriteContext(context.Context, []byte) (int, error)
	}); ok {
		n, o.err = w.WriteContext(o.ctx, data)
	} else {
		n, o.err = o.stdout.Write(data)
	}
	if o.err != nil && o.ctx.Err() != nil && errors.Is(o.err, io.ErrClosedPipe) {
		o.err = o.ctx.Err()
	}
	if o.err == nil && n != len(data) {
		o.err = io.ErrShortWrite
	}
}

func (o *screenOutput) updateModes() {
	o.rnd.ExplicitBypass = o.parser.ExplicitBidi
	if o.parser.SCPDir != o.prevSCPDir {
		o.prevSCPDir = o.parser.SCPDir
		if o.dir == "" && o.parser.SCPDir != "" {
			o.rnd.SetDir(o.parser.SCPDir)
		}
	}
	if o.parser.SyncMode != o.prevSync {
		if o.parser.SyncMode {
			o.rnd.BeginSyncUpdate()
		} else {
			o.rnd.EndSyncUpdate()
		}
		o.prevSync = o.parser.SyncMode
	}
}

func (o *screenOutput) flush() {
	if !o.dirty || o.parser.Grid.AltActive || o.rnd.IsSyncActive() || o.stdout == nil {
		return
	}
	o.outBuf = o.rnd.RenderANSI(o.parser.Grid, o.outBuf)
	o.write(o.outBuf)
	o.dirty = false
}

func (o *screenOutput) beforeAlt(seq []byte) {
	o.updateModes()
	o.dirty = true
	o.rnd.EndSyncUpdate()
	o.flush()
	o.altSan.Reset()
	o.write(o.altSan.Sanitize(seq))
}

func (o *screenOutput) consume(chunk []byte) {
	for len(chunk) > 0 && o.err == nil {
		alt := o.parser.Grid.AltActive
		n := o.parser.FeedScreen(chunk, o.beforeAlt)
		o.updateModes()
		if alt {
			o.write(o.altSan.Sanitize(chunk[:n]))
			if !o.parser.Grid.AltActive {
				// DECRST already restored the host's primary screen.
				o.parser.Grid.ClearDirty()
			}
		} else if !o.parser.Grid.AltActive {
			o.dirty = true
		}
		chunk = chunk[n:]
	}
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

// SupportsExplicitBidiEnv reports whether the host terminal environment safely
// supports direct ECMA-48 explicit BiDi mode toggles (CSI 8 l / CSI 1 SP k).
// Inside terminal multiplexers (TMUX or GNU screen STY), inherited outer-terminal
// env vars like VTE_VERSION or TERM_PROGRAM do not guarantee passthrough, so
// explicit mode is disabled unless BAYAN_EXPLICIT_BIDI=1 is set.
func SupportsExplicitBidiEnv(getenv func(string) string) bool {
	if getenv("BAYAN_EXPLICIT_BIDI") == "1" {
		return true
	}
	if getenv("TMUX") != "" || getenv("STY") != "" {
		return false
	}
	program := strings.ToLower(getenv("TERM_PROGRAM"))
	return getenv("VTE_VERSION") != "" ||
		program == "mintty" ||
		program == "swiftterm" ||
		program == "tecolot" ||
		getenv("TERM") == "mintty"
}

// EnableRawMode puts the host terminal into raw/VT mode and returns a restore function.
// Explicit mode prevents the host from reordering already visual text.
func EnableRawMode() func() {
	restore := pty.EnableRawMode()
	if os.Getenv("BAYAN_ACTIVE") == "1" || os.Getenv("TERM") == "dumb" || !terminalOutput() {
		return restore
	}
	explicit := SupportsExplicitBidiEnv(os.Getenv)
	if explicit {
		_, _ = os.Stdout.WriteString("\x1b[8l\x1b[1 k")
	}
	return func() {
		const closeLink = "\x1b]8;;\x1b\\"
		if explicit {
			_, _ = os.Stdout.WriteString(closeLink + "\x1b[8h\x1b[0 k")
		} else {
			_, _ = os.Stdout.WriteString(closeLink)
		}
		restore()
	}
}
