package engine

import (
	"context"
	"encoding/json"
	"os"
	"sync/atomic"
)

// RuntimeConfig holds hot-reloadable engine configuration.
type RuntimeConfig struct {
	Cols     int
	Rows     int
	A11yMode bool
}

// RunConfig configures a single Engine.Run invocation.
type RunConfig struct {
	Args []string
	Cols int
	Rows int
	A11y bool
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

// Run executes the engine, honoring BAYAN_ACTIVE=1 bypass guard.
func (e *DefaultEngine) Run(ctx context.Context, cfg RunConfig) (int, error) {
	if os.Getenv("BAYAN_ACTIVE") == "1" {
		return 0, nil
	}
	e.cfg.Store(&RuntimeConfig{
		Cols:     cfg.Cols,
		Rows:     cfg.Rows,
		A11yMode: cfg.A11y,
	})
	select {
	case <-ctx.Done():
		return 1, ctx.Err()
	default:
		return 0, nil
	}
}

// DoctorReport is the JSON output of `bayan doctor --json`.
type DoctorReport struct {
	Version    string            `json:"version"`
	FontFace   string            `json:"font_face"`
	AllowedEnv map[string]string `json:"allowed_env"`
}

var doctorAllowlist = []string{
	"TERM",
	"COLORTERM",
	"WT_SESSION",
	"NO_COLOR",
	"CLICOLOR_FORCE",
	"BAYAN_A11Y",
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
