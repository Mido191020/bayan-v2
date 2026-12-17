//go:build unix

package engine

import (
	"context"
	"math"
	"os"

	"golang.org/x/sys/unix"
)

// Poll the borrowed terminal or pipe without changing its blocking mode.
func readInputFile(ctx context.Context, f *os.File, p []byte) (int, error) {
	fd := f.Fd()
	if fd > math.MaxInt32 {
		return 0, unix.EBADF
	}
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	for ctx.Err() == nil {
		n, err := unix.Poll(fds, 25)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return 0, err
		}
		if n > 0 && ctx.Err() == nil {
			return f.Read(p)
		}
	}
	return 0, ctx.Err()
}

func terminalOutput() bool {
	_, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	return err == nil
}
