//go:build windows

package a11y

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const spiGetScreenReader = 0x0046

var (
	user32                   = windows.NewLazySystemDLL("user32.dll")
	procSystemParametersInfo = user32.NewProc("SystemParametersInfoW")
)

func detectScreenReaderOS() bool {
	// 1. Check SPI_GETSCREENREADER (0x0046)
	var sr uint32
	r1, _, _ := procSystemParametersInfo.Call(
		uintptr(spiGetScreenReader),
		0,
		uintptr(unsafe.Pointer(&sr)), // #nosec G103 -- SPI_GETSCREENREADER writes one DWORD synchronously.
		0,
	)
	if r1 != 0 && sr != 0 {
		return true
	}

	// 2. Check running processes for Narrator.exe / nvda.exe
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(snap) }()

	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	if err := windows.Process32First(snap, &pe); err != nil {
		return false
	}
	for {
		name := strings.ToLower(windows.UTF16ToString(pe.ExeFile[:]))
		if name == "narrator.exe" || name == "nvda.exe" {
			return true
		}
		if err := windows.Process32Next(snap, &pe); err != nil {
			break
		}
	}
	return false
}
