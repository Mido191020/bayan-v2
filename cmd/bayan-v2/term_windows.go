//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

func getTermSize() (int, int) {
	h := windows.Handle(os.Stdout.Fd())
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(h, &info); err != nil {
		return 80, 24
	}
	cols := int(info.Window.Right - info.Window.Left + 1)
	rows := int(info.Window.Bottom - info.Window.Top + 1)
	if cols <= 0 || rows <= 0 {
		return 80, 24
	}
	return cols, rows
}

func makeRaw() (func(), error) {
	inH := windows.Handle(os.Stdin.Fd())
	var inMode uint32
	if err := windows.GetConsoleMode(inH, &inMode); err != nil {
		return func() {}, nil // Not a console (e.g. piped)
	}
	rawIn := (inMode &^ (windows.ENABLE_ECHO_INPUT | windows.ENABLE_LINE_INPUT | windows.ENABLE_PROCESSED_INPUT)) | windows.ENABLE_VIRTUAL_TERMINAL_INPUT
	if err := windows.SetConsoleMode(inH, rawIn); err != nil {
		return func() {}, err
	}

	outH := windows.Handle(os.Stdout.Fd())
	var outMode uint32
	hasOut := windows.GetConsoleMode(outH, &outMode) == nil
	if hasOut {
		_ = windows.SetConsoleMode(outH, outMode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
	}

	return func() {
		_ = windows.SetConsoleMode(inH, inMode)
		if hasOut {
			_ = windows.SetConsoleMode(outH, outMode)
		}
	}, nil
}
