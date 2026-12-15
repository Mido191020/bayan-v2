//go:build windows

package conpty

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/Mido191020/bayan-v2/internal/pty"
	"golang.org/x/sys/windows"
)

const (
	stillActive                        = 259
	loadLibrarySearchSystem32          = 0x00000800
	procThreadAttributePseudoConsole   = 0x00020016
	extendedStartupinfoPresent         = 0x00080000
	createSuspended                    = 0x00000004
)

var (
	kernel32                      = windows.NewLazySystemDLL("kernel32.dll")
	procSetDefaultDllDirectories  = kernel32.NewProc("SetDefaultDllDirectories")
	procCreatePseudoConsole       = kernel32.NewProc("CreatePseudoConsole")
	procResizePseudoConsole       = kernel32.NewProc("ResizePseudoConsole")
	procClosePseudoConsole        = kernel32.NewProc("ClosePseudoConsole")
	procInitializeProcThreadAttr  = kernel32.NewProc("InitializeProcThreadAttributeList")
	procUpdateProcThreadAttr      = kernel32.NewProc("UpdateProcThreadAttribute")
	procDeleteProcThreadAttr      = kernel32.NewProc("DeleteProcThreadAttributeList")
)

type coord struct {
	X int16
	Y int16
}

type startupInfoEx struct {
	StartupInfo   windows.StartupInfo
	AttributeList unsafe.Pointer
}

type conptySession struct {
	hpc       windows.Handle
	inWrite   *os.File
	outRead   *os.File
	proc      windows.Handle
	thread    windows.Handle
	job       windows.Handle
	mu        sync.Mutex
	closed    bool
}

// Start launches cfg.Command attached to a Windows ConPTY pseudo-console.
func Start(ctx context.Context, cfg pty.Config) (pty.Session, error) {
	if cfg.Command == "" {
		return nil, errors.New("conpty: empty command")
	}
	_, _, _ = procSetDefaultDllDirectories.Call(uintptr(loadLibrarySearchSystem32))

	cols, rows := pty.ClampSize(cfg.Cols, cfg.Rows)

	var inRead, inWrite, outRead, outWrite windows.Handle
	if err := windows.CreatePipe(&inRead, &inWrite, nil, 0); err != nil {
		return nil, fmt.Errorf("conpty: CreatePipe(in): %w", err)
	}
	if err := windows.CreatePipe(&outRead, &outWrite, nil, 0); err != nil {
		_ = windows.CloseHandle(inRead)
		_ = windows.CloseHandle(inWrite)
		return nil, fmt.Errorf("conpty: CreatePipe(out): %w", err)
	}

	sz := coord{X: int16(cols), Y: int16(rows)}
	packedCoord := uintptr(uint16(sz.X)) | (uintptr(uint16(sz.Y)) << 16)
	var hpc windows.Handle
	r1, _, err := procCreatePseudoConsole.Call(
		packedCoord,
		uintptr(inRead),
		uintptr(outWrite),
		0, // dwFlags = 0
		uintptr(unsafe.Pointer(&hpc)),
	)
	_ = windows.CloseHandle(inRead)
	_ = windows.CloseHandle(outWrite)
	if r1 != 0 {
		_ = windows.CloseHandle(inWrite)
		_ = windows.CloseHandle(outRead)
		return nil, fmt.Errorf("conpty: CreatePseudoConsole: 0x%x (%v)", r1, err)
	}

	var attrSize uintptr
	_, _, _ = procInitializeProcThreadAttr.Call(0, 1, 0, uintptr(unsafe.Pointer(&attrSize)))
	attrBuf := make([]byte, attrSize)
	attrList := unsafe.Pointer(&attrBuf[0])
	ok, _, err := procInitializeProcThreadAttr.Call(uintptr(attrList), 1, 0, uintptr(unsafe.Pointer(&attrSize)))
	if ok == 0 {
		_, _, _ = procClosePseudoConsole.Call(uintptr(hpc))
		_ = windows.CloseHandle(inWrite)
		_ = windows.CloseHandle(outRead)
		return nil, fmt.Errorf("conpty: InitializeProcThreadAttributeList: %w", err)
	}
	defer procDeleteProcThreadAttr.Call(uintptr(attrList))

	ok, _, err = procUpdateProcThreadAttr.Call(
		uintptr(attrList),
		0,
		uintptr(procThreadAttributePseudoConsole),
		uintptr(hpc),
		unsafe.Sizeof(hpc),
		0,
		0,
	)
	if ok == 0 {
		_, _, _ = procClosePseudoConsole.Call(uintptr(hpc))
		_ = windows.CloseHandle(inWrite)
		_ = windows.CloseHandle(outRead)
		return nil, fmt.Errorf("conpty: UpdateProcThreadAttribute: %w", err)
	}

	var cmdParts []string
	cmdParts = append(cmdParts, QuoteCmdArg(cfg.Command))
	for _, a := range cfg.Args {
		cmdParts = append(cmdParts, QuoteCmdArg(a))
	}
	cmdLinePtr, err := windows.UTF16PtrFromString(strings.Join(cmdParts, " "))
	if err != nil {
		_, _, _ = procClosePseudoConsole.Call(uintptr(hpc))
		_ = windows.CloseHandle(inWrite)
		_ = windows.CloseHandle(outRead)
		return nil, err
	}

	var siEx startupInfoEx
	siEx.StartupInfo.Cb = uint32(unsafe.Sizeof(siEx))
	siEx.AttributeList = attrList

	var pi windows.ProcessInformation
	flags := uint32(extendedStartupinfoPresent | createSuspended)
	if err := windows.CreateProcess(nil, cmdLinePtr, nil, nil, false, flags, nil, nil, &siEx.StartupInfo, &pi); err != nil {
		_, _, _ = procClosePseudoConsole.Call(uintptr(hpc))
		_ = windows.CloseHandle(inWrite)
		_ = windows.CloseHandle(outRead)
		return nil, fmt.Errorf("conpty: CreateProcess: %w", err)
	}

	job, jobErr := windows.CreateJobObject(nil, nil)
	if jobErr == nil {
		var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
		info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
		_, _ = windows.SetInformationJobObject(
			job,
			windows.JobObjectExtendedLimitInformation,
			uintptr(unsafe.Pointer(&info)),
			uint32(unsafe.Sizeof(info)),
		)
		_ = windows.AssignProcessToJobObject(job, pi.Process)
	}

	_, _ = windows.ResumeThread(pi.Thread)

	sess := &conptySession{
		hpc:     hpc,
		inWrite: os.NewFile(uintptr(inWrite), "conpty-in"),
		outRead: os.NewFile(uintptr(outRead), "conpty-out"),
		proc:    pi.Process,
		thread:  pi.Thread,
		job:     job,
	}

	if ctx != nil {
		go func() {
			<-ctx.Done()
			_ = sess.Close()
		}()
	}

	return sess, nil
}

func (s *conptySession) Read(p []byte) (int, error) {
	return s.outRead.Read(p)
}

func (s *conptySession) Write(p []byte) (int, error) {
	return s.inWrite.Write(p)
}

func (s *conptySession) Resize(cols, rows uint16) error {
	cols, rows = pty.ClampSize(cols, rows)
	packedCoord := uintptr(uint16(cols)) | (uintptr(uint16(rows)) << 16)
	r1, _, err := procResizePseudoConsole.Call(uintptr(s.hpc), packedCoord)
	if r1 != 0 {
		return fmt.Errorf("conpty: ResizePseudoConsole: 0x%x (%v)", r1, err)
	}
	return nil
}

func (s *conptySession) Wait() (int, error) {
	_, err := windows.WaitForSingleObject(s.proc, windows.INFINITE)
	if err != nil {
		return 1, err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(s.proc, &code); err != nil {
		return 1, err
	}
	if code == stillActive {
		return 0, nil
	}
	return int(code), nil
}

func (s *conptySession) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.mu.Unlock()

	// 4-step teardown:
	// 1. CancelIoEx on output pipe + close input pipe
	_ = windows.CancelIoEx(windows.Handle(s.outRead.Fd()), nil)
	_ = s.inWrite.Close()
	// 2. ClosePseudoConsole
	if s.hpc != 0 {
		_, _, _ = procClosePseudoConsole.Call(uintptr(s.hpc))
		s.hpc = 0
	}
	// 3. Wait up to 5s for process, then terminate via job/process handle
	ev, _ := windows.WaitForSingleObject(s.proc, uint32((5*time.Second)/time.Millisecond))
	if ev == uint32(windows.WAIT_TIMEOUT) {
		_ = windows.TerminateProcess(s.proc, 1)
	}
	// 4. Close handles
	_ = s.outRead.Close()
	if s.job != 0 {
		_ = windows.CloseHandle(s.job)
	}
	_ = windows.CloseHandle(s.thread)
	_ = windows.CloseHandle(s.proc)
	return nil
}
