package engine

import (
	"context"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// Cancel the pending console or pipe read without closing the borrowed handle.
// Cancellation can race entry into Read, so retry until Read acknowledges it.
// Join the callback before the next session can borrow this handle.
func readInputFile(ctx context.Context, f *os.File, p []byte) (int, error) {
	handle := windows.Handle(f.Fd())
	done := make(chan struct{})
	stopped := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(stopped)
		const retry = 10 * time.Millisecond
		timer := time.NewTimer(retry)
		defer timer.Stop() // Go 1.26 guarantees no stale ticks after Stop.
		for {
			_ = windows.CancelIoEx(handle, nil)
			select {
			case <-done:
				return
			case <-timer.C:
				timer.Reset(retry)
			}
		}
	})
	n, err := f.Read(p)
	close(done)
	if !stop() {
		<-stopped
	}
	return n, err
}

func terminalOutput() bool {
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(os.Stdout.Fd()), &mode) == nil
}
