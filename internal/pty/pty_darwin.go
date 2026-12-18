//go:build darwin

package pty

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"
)

type darwinSession struct {
	ptm    *os.File
	cmd    *exec.Cmd
	mu     sync.Mutex
	closed bool
}

// StartUnix starts a command attached to a macOS /dev/ptmx pseudo-terminal with VDSUSP=0.
func StartUnix(ctx context.Context, cfg Config) (Session, error) {
	if cfg.Command == "" {
		return nil, errors.New("pty: empty command")
	}
	cols, rows := ClampSize(cfg.Cols, cfg.Rows)

	ptmFd, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("pty: open /dev/ptmx: %w", err)
	}

	if err := unix.IoctlSetInt(ptmFd, unix.TIOCPTYGRANT, 0); err != nil {
		_ = unix.Close(ptmFd)
		return nil, fmt.Errorf("pty: TIOCPTYGRANT: %w", err)
	}
	if err := unix.IoctlSetInt(ptmFd, unix.TIOCPTYUNLK, 0); err != nil {
		_ = unix.Close(ptmFd)
		return nil, fmt.Errorf("pty: TIOCPTYUNLK: %w", err)
	}

	var nameBuf [128]byte
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(ptmFd), uintptr(unix.TIOCPTYGNAME), uintptr(unsafe.Pointer(&nameBuf[0]))); errno != 0 { //nolint:staticcheck,gosec // x/sys has no TIOCPTYGNAME wrapper. Darwin writes into the fixed 128-byte buffer.
		_ = unix.Close(ptmFd)
		return nil, fmt.Errorf("pty: TIOCPTYGNAME: %w", errno)
	}
	ptsName := unix.ByteSliceToString(nameBuf[:])
	pts, err := os.OpenFile(ptsName, os.O_RDWR, 0) // #nosec G304 -- Device name returned by the kernel for this PTY.
	if err != nil {
		_ = unix.Close(ptmFd)
		return nil, fmt.Errorf("pty: open %s: %w", ptsName, err)
	}

	// Open the slave before registering the nonblocking master with kqueue.
	if err := unix.SetNonblock(ptmFd, true); err != nil {
		_ = pts.Close()
		_ = unix.Close(ptmFd)
		return nil, fmt.Errorf("pty: set nonblocking: %w", err)
	}
	ptm := os.NewFile(uintptr(ptmFd), "/dev/ptmx")

	if termios, err := unix.IoctlGetTermios(int(pts.Fd()), unix.TIOCGETA); err == nil {
		termios.Iflag |= unix.IUTF8
		termios.Cc[unix.VDSUSP] = 0
		_ = unix.IoctlSetTermios(int(pts.Fd()), unix.TIOCSETAW, termios)
	}

	ws := &unix.Winsize{Row: rows, Col: cols}
	_ = unix.IoctlSetWinsize(ptmFd, unix.TIOCSWINSZ, ws)

	cmd := exec.CommandContext(ctx, cfg.Command, cfg.Args...) // #nosec G204 -- Execute the caller-selected command directly without a shell.
	if len(cfg.Env) > 0 {
		cmd.Env = cfg.Env
	}
	cmd.Stdin = pts
	cmd.Stdout = pts
	cmd.Stderr = pts
	cmd.SysProcAttr = &unix.SysProcAttr{Setsid: true, Setctty: true}

	if err := cmd.Start(); err != nil {
		_ = pts.Close()
		_ = ptm.Close()
		return nil, fmt.Errorf("pty: start: %w", err)
	}
	_ = pts.Close()

	return &darwinSession{ptm: ptm, cmd: cmd}, nil
}

func (s *darwinSession) Read(p []byte) (int, error) {
	n, err := s.ptm.Read(p)
	if n > 0 {
		return n, nil
	}
	if errors.Is(err, unix.EIO) {
		return 0, io.EOF
	}
	return n, err
}

func (s *darwinSession) Write(p []byte) (int, error) {
	return s.ptm.Write(p)
}

func (s *darwinSession) Resize(cols, rows uint16) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return os.ErrClosed
	}
	return resizeMaster(s.ptm, cols, rows)
}

func (s *darwinSession) Wait() (int, error) {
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

func (s *darwinSession) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return s.ptm.Close()
}
