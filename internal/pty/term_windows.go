//go:build windows

package pty

import (
	"os"

	"golang.org/x/sys/windows"
)

func GetTerminalSize() (int, int) {
	h := windows.Handle(os.Stdout.Fd())
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(h, &info); err != nil {
		return 80, 24
	}
	cols := int(info.Window.Right - info.Window.Left + 1)
	rows := int(info.Window.Bottom - info.Window.Top + 1)
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	return cols, rows
}

func EnableRawMode() func() {
	inH := windows.Handle(os.Stdin.Fd())
	outH := windows.Handle(os.Stdout.Fd())

	var inMode, outMode uint32
	inErr := windows.GetConsoleMode(inH, &inMode)
	outErr := windows.GetConsoleMode(outH, &outMode)

	if inErr == nil {
		newIn := (inMode &^ (windows.ENABLE_ECHO_INPUT | windows.ENABLE_LINE_INPUT | windows.ENABLE_PROCESSED_INPUT)) | windows.ENABLE_VIRTUAL_TERMINAL_INPUT
		_ = windows.SetConsoleMode(inH, newIn)
	}
	if outErr == nil {
		newOut := outMode | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING | windows.DISABLE_NEWLINE_AUTO_RETURN
		_ = windows.SetConsoleMode(outH, newOut)
	}

	return func() {
		if inErr == nil {
			_ = windows.SetConsoleMode(inH, inMode)
		}
		if outErr == nil {
			_ = windows.SetConsoleMode(outH, outMode)
		}
	}
}
