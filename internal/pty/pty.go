package pty

import "io"

// Session abstracts a pseudo-terminal session (ConPTY on Windows, /dev/ptmx on Unix, or mock).
type Session interface {
	io.ReadWriteCloser
	Resize(cols, rows uint16) error
	Wait() (int, error)
}

// ClampSize clamps 0x0 terminal dimensions to 80x24.
func ClampSize(cols, rows uint16) (uint16, uint16) {
	if cols == 0 {
		cols = 80
	}
	if rows == 0 {
		rows = 24
	}
	return cols, rows
}
