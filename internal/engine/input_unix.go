//go:build unix

package engine

import (
	"context"
	"os"

	"golang.org/x/sys/unix"
)

// Poll the borrowed terminal or pipe without changing its blocking mode.
func readInputFile(ctx context.Context, f *os.File, p []byte) (int, error) {
	fds := []unix.PollFd{{Fd: int32(f.Fd()), Events: unix.POLLIN}}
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
