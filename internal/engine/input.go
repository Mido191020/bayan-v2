package engine

import (
	"context"
	"io"
	"os"
)

// pumpInput has exclusive use of src until it returns. A reusable source can
// implement ReadContext so cancellation never needs to close the shared input.
func pumpInput(ctx context.Context, src io.Reader, dst io.Writer) {
	read := src.Read
	switch s := src.(type) {
	case interface {
		ReadContext(context.Context, []byte) (int, error)
	}:
		read = func(p []byte) (int, error) { return s.ReadContext(ctx, p) }
	case *os.File:
		read = func(p []byte) (int, error) { return readInputFile(ctx, s, p) }
	case io.ReadCloser:
		closed := make(chan struct{})
		stop := context.AfterFunc(ctx, func() { defer close(closed); _ = s.Close() })
		defer func() {
			if stop() {
				_ = s.Close()
			} else {
				<-closed
			}
		}()
	}

	buf := make([]byte, 4096)
	for ctx.Err() == nil {
		n, err := read(buf)
		if n > 0 && ctx.Err() == nil {
			if written, writeErr := dst.Write(buf[:n]); writeErr != nil || written != n {
				return
			}
		}
		if err != nil {
			return
		}
	}
}
