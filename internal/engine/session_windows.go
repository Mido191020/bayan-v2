//go:build windows

package engine

import (
	"context"

	"github.com/Mido191020/bayan-v2/internal/conpty"
	"github.com/Mido191020/bayan-v2/internal/pty"
)

func startSession(ctx context.Context, cfg pty.Config) (pty.Session, error) {
	return conpty.Start(ctx, cfg)
}
