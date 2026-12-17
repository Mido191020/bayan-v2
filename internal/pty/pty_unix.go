//go:build linux

package pty

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"

	"golang.org/x/sys/unix"
)

type unixSession struct {
	ptm    *os.File
	cmd    *exec.Cmd
	mu     sync.Mutex
	closed bool
}

// StartUnix starts a command attached to a Unix /dev/ptmx pseudo-terminal.
func StartUnix(ctx context.Context, cfg Config) (Session, error) {
	if cfg.Command == "" {
		return nil, errors.New("pty: empty command")
	}
	cols, rows := ClampSize(cfg.Cols, cfg.Rows)

	ptmFd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("pty: open /dev/ptmx: %w", err)
	}
	ptm := os.NewFile(uintptr(ptmFd), "/dev/ptmx")

	var unlock int32
	if err := unix.IoctlSetPointerInt(ptmFd, unix.TIOCSPTLCK, int(unlock)); err != nil {
		_ = ptm.Close()
		return nil, fmt.Errorf("pty: TIOCSPTLCK: %w", err)
	}
	ptsNum, err := unix.IoctlGetInt(ptmFd, unix.TIOCGPTN)
	if err != nil {
		_ = ptm.Close()
		return nil, fmt.Errorf("pty: TIOCGPTN: %w", err)
	}
	ptsName := fmt.Sprintf("/dev/pts/%d", ptsNum)
	pts, err := os.OpenFile(ptsName, os.O_RDWR, 0) // #nosec G304 -- Only the kernel-provided integer varies under /dev/pts.
	if err != nil {
		_ = ptm.Close()
		return nil, fmt.Errorf("pty: open %s: %w", ptsName, err)
	}

	if termios, err := unix.IoctlGetTermios(int(pts.Fd()), unix.TCGETS); err == nil {
		termios.Iflag |= unix.IUTF8
		_ = unix.IoctlSetTermios(int(pts.Fd()), unix.TCSETSW, termios)
	}

	ws := &unix.Winsize{Row: rows, Col: cols, Xpixel: 0, Ypixel: 0}
	_ = unix.IoctlSetWinsize(ptmFd, unix.TIOCSWINSZ, ws)

	cmd := exec.CommandContext(ctx, cfg.Command, cfg.Args...) // #nosec G204 -- Execute the caller-selected command directly without a shell.
	if len(cfg.Env) > 0 {
		cmd.Env = cfg.Env
	}
	cmd.Stdin = pts
	cmd.Stdout = pts
	cmd.Stderr = pts
	cmd.SysProcAttr = &unix.SysProcAttr{Setsid: true, Setctty: true, Pdeathsig: unix.SIGTERM}

	if err := cmd.Start(); err != nil {
		_ = pts.Close()
		_ = ptm.Close()
		return nil, fmt.Errorf("pty: start: %w", err)
	}
	_ = pts.Close()
	_ = unix.SetNonblock(ptmFd, true)

	return &unixSession{ptm: ptm, cmd: cmd}, nil
}

func (s *unixSession) Read(p []byte) (int, error) {
	n, err := s.ptm.Read(p)
	if n > 0 {
		return n, nil
	}
	if errors.Is(err, unix.EIO) {
		return 0, io.EOF
	}
	return n, err
}

func (s *unixSession) Write(p []byte) (int, error) {
	return s.ptm.Write(p)
}

func (s *unixSession) Resize(cols, rows uint16) error {
	cols, rows = ClampSize(cols, rows)
	ws := &unix.Winsize{Row: rows, Col: cols}
	return unix.IoctlSetWinsize(int(s.ptm.Fd()), unix.TIOCSWINSZ, ws)
}

func (s *unixSession) Wait() (int, error) {
	err := s.cmd.Wait()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), nil
		}
		return 1, err
	}
	return 0, nil
}

func (s *unixSession) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return s.ptm.Close()
}
