//go:build linux || darwin

package pty

import (
	"os"

	"golang.org/x/sys/unix"
)

func resizeMaster(master *os.File, cols, rows uint16) error {
	conn, err := master.SyscallConn()
	if err != nil {
		return err
	}
	cols, rows = ClampSize(cols, rows)
	var ioctlErr error
	if err := conn.Control(func(fd uintptr) {
		ioctlErr = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, &unix.Winsize{Row: rows, Col: cols})
	}); err != nil {
		return err
	}
	return ioctlErr
}
