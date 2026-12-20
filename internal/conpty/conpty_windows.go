//go:build windows

package conpty

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/Mido191020/bayan-v2/internal/pty"
	"golang.org/x/sys/windows"
)

const (
	stillActive                      = 259
	loadLibrarySearchSystem32        = 0x00000800
	procThreadAttributePseudoConsole = 0x00020016
	extendedStartupinfoPresent       = 0x00080000
	createSuspended                  = 0x00000004
)

var (
	kernel32                     = windows.NewLazySystemDLL("kernel32.dll")
	procSetDefaultDllDirectories = kernel32.NewProc("SetDefaultDllDirectories")
	procCreatePseudoConsole      = kernel32.NewProc("CreatePseudoConsole")
	procResizePseudoConsole      = kernel32.NewProc("ResizePseudoConsole")
	procClosePseudoConsole       = kernel32.NewProc("ClosePseudoConsole")
	procInitializeProcThreadAttr = kernel32.NewProc("InitializeProcThreadAttributeList")
	procUpdateProcThreadAttr     = kernel32.NewProc("UpdateProcThreadAttribute")
	procDeleteProcThreadAttr     = kernel32.NewProc("DeleteProcThreadAttributeList")
)

type startupInfoEx struct { //nolint:govet // STARTUPINFOEX requires StartupInfo first for the Windows ABI.
	StartupInfo   windows.StartupInfo
	AttributeList unsafe.Pointer
}

type conptySession struct {
	inWrite     *os.File
	outRead     *os.File
	output      *io.PipeReader
	drainDone   chan struct{}
	consoleDone chan struct{}
	done        chan struct{}
	waitErr     error
	hpc         windows.Handle
	closeOnce   sync.Once
	waitOnce    sync.Once
	code        int
	proc        windows.Handle
	thread      windows.Handle
	job         windows.Handle
	mu          sync.Mutex
	draining    bool
}

// resolveExecutable resolves cmd via exec.LookPath (which rejects implicit CWD
// matches with exec.ErrDot in Go 1.19+) and returns an absolute path suitable
// for Win32 CreateProcess lpApplicationName.
func resolveExecutable(cmd string) (string, error) {
	resolved, err := exec.LookPath(cmd)
	if err != nil {
		return "", fmt.Errorf("conpty: resolve %q: %w", cmd, err)
	}
	abs, err := filepath.Abs(resolved)
	if err != nil {
		return "", fmt.Errorf("conpty: abs %q: %w", resolved, err)
	}
	return abs, nil
}

func environmentBlock(env []string) ([]uint16, error) {
	if len(env) == 0 {
		return nil, nil
	}
	entries := slices.Clone(env)
	name := func(entry string) string {
		// Drive-specific entries can start with "=".
		key, _, _ := strings.Cut(strings.TrimPrefix(entry, "="), "=")
		return strings.ToUpper(key)
	}
	slices.SortStableFunc(entries, func(a, b string) int { return strings.Compare(name(a), name(b)) })
	var block []uint16
	for _, entry := range entries {
		encoded, err := windows.UTF16FromString(entry)
		if err != nil || entry == "" {
			return nil, errors.New("conpty: invalid environment entry")
		}
		block = append(block, encoded...)
	}
	return append(block, 0), nil
}

// Start launches cfg.Command attached to a Windows ConPTY pseudo-console.
func Start(ctx context.Context, cfg pty.Config) (pty.Session, error) {
	if cfg.Command == "" {
		return nil, errors.New("conpty: empty command")
	}
	envBlock, err := environmentBlock(cfg.Env)
	if err != nil {
		return nil, err
	}
	appPath, err := resolveExecutable(cfg.Command)
	if err != nil {
		return nil, err
	}
	appNamePtr, err := windows.UTF16PtrFromString(appPath)
	if err != nil {
		return nil, err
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

	packedCoord := uintptr(cols) | uintptr(rows)<<16
	var hpc windows.Handle
	r1, _, err := procCreatePseudoConsole.Call(
		packedCoord,
		uintptr(inRead),
		uintptr(outWrite),
		0,                             // dwFlags = 0
		uintptr(unsafe.Pointer(&hpc)), // #nosec G103 -- typed storage passed to the synchronous Win32 API.
	)
	_ = windows.CloseHandle(inRead)
	_ = windows.CloseHandle(outWrite)
	if r1 != 0 {
		_ = windows.CloseHandle(inWrite)
		_ = windows.CloseHandle(outRead)
		return nil, fmt.Errorf("conpty: CreatePseudoConsole: 0x%x (%v)", r1, err)
	}

	var attrSize uintptr
	_, _, probeErr := procInitializeProcThreadAttr.Call(0, 1, 0, uintptr(unsafe.Pointer(&attrSize))) // #nosec G103 -- typed storage passed to the synchronous Win32 API.
	if attrSize == 0 {
		_, _, _ = procClosePseudoConsole.Call(uintptr(hpc))
		_ = windows.CloseHandle(inWrite)
		_ = windows.CloseHandle(outRead)
		return nil, fmt.Errorf("conpty: attribute list size: %w", probeErr)
	}
	attrBuf := make([]byte, attrSize)
	// The list lives in Go memory. The pseudoconsole attribute itself
	// is an opaque handle passed by value, not a pointer to hpc.
	var pin runtime.Pinner
	pin.Pin(&attrBuf[0])
	defer pin.Unpin()
	defer runtime.KeepAlive(attrBuf)
	attrList := unsafe.Pointer(&attrBuf[0])                                                                      // #nosec G103 -- typed storage passed to the synchronous Win32 API.
	ok, _, err := procInitializeProcThreadAttr.Call(uintptr(attrList), 1, 0, uintptr(unsafe.Pointer(&attrSize))) // #nosec G103 -- typed storage passed to the synchronous Win32 API.
	if ok == 0 {
		_, _, _ = procClosePseudoConsole.Call(uintptr(hpc))
		_ = windows.CloseHandle(inWrite)
		_ = windows.CloseHandle(outRead)
		return nil, fmt.Errorf("conpty: InitializeProcThreadAttributeList: %w", err)
	}
	defer func() { _, _, _ = procDeleteProcThreadAttr.Call(uintptr(attrList)) }() // Win32 returns void.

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
	cmdParts = append(cmdParts, QuoteCmdArg(appPath))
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
	// Leave all three standard handles unset so redirected parent streams
	// cannot bypass the pseudoconsole (for example when run under go test).
	siEx.StartupInfo.Flags = windows.STARTF_USESTDHANDLES
	siEx.AttributeList = attrList

	var pi windows.ProcessInformation
	flags := uint32(extendedStartupinfoPresent | createSuspended)
	var env *uint16
	if len(envBlock) > 0 {
		flags |= windows.CREATE_UNICODE_ENVIRONMENT
		env = &envBlock[0]
	}
	err = windows.CreateProcess(appNamePtr, cmdLinePtr, nil, nil, false, flags, env, nil, &siEx.StartupInfo, &pi)
	runtime.KeepAlive(envBlock)
	if err != nil {
		_, _, _ = procClosePseudoConsole.Call(uintptr(hpc))
		_ = windows.CloseHandle(inWrite)
		_ = windows.CloseHandle(outRead)
		return nil, fmt.Errorf("conpty: CreateProcess: %w", err)
	}

	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		_ = windows.TerminateProcess(pi.Process, 1)
		_ = windows.CloseHandle(pi.Thread)
		_ = windows.CloseHandle(pi.Process)
		_, _, _ = procClosePseudoConsole.Call(uintptr(hpc))
		_ = windows.CloseHandle(inWrite)
		_ = windows.CloseHandle(outRead)
		return nil, fmt.Errorf("conpty: CreateJobObject: %w", err)
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), // #nosec G103 -- typed storage passed to the synchronous Win32 API.
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		_ = windows.CloseHandle(job)
		_ = windows.TerminateProcess(pi.Process, 1)
		_ = windows.CloseHandle(pi.Thread)
		_ = windows.CloseHandle(pi.Process)
		_, _, _ = procClosePseudoConsole.Call(uintptr(hpc))
		_ = windows.CloseHandle(inWrite)
		_ = windows.CloseHandle(outRead)
		return nil, fmt.Errorf("conpty: SetInformationJobObject: %w", err)
	}
	if err := windows.AssignProcessToJobObject(job, pi.Process); err != nil {
		_ = windows.CloseHandle(job)
		_ = windows.TerminateProcess(pi.Process, 1)
		_ = windows.CloseHandle(pi.Thread)
		_ = windows.CloseHandle(pi.Process)
		_, _, _ = procClosePseudoConsole.Call(uintptr(hpc))
		_ = windows.CloseHandle(inWrite)
		_ = windows.CloseHandle(outRead)
		return nil, fmt.Errorf("conpty: AssignProcessToJobObject: %w", err)
	}

	if _, err := windows.ResumeThread(pi.Thread); err != nil {
		_ = windows.CloseHandle(job)
		_ = windows.TerminateProcess(pi.Process, 1)
		_ = windows.CloseHandle(pi.Thread)
		_ = windows.CloseHandle(pi.Process)
		_, _, _ = procClosePseudoConsole.Call(uintptr(hpc))
		_ = windows.CloseHandle(inWrite)
		_ = windows.CloseHandle(outRead)
		return nil, fmt.Errorf("conpty: ResumeThread: %w", err)
	}

	sess := &conptySession{
		hpc:     hpc,
		inWrite: os.NewFile(uintptr(inWrite), "conpty-in"),
		outRead: os.NewFile(uintptr(outRead), "conpty-out"),
		proc:    pi.Process,
		thread:  pi.Thread,
		job:     job,
		done:    make(chan struct{}),
	}

	sess.drainDone = make(chan struct{})
	sess.consoleDone = make(chan struct{})
	reader, writer := io.Pipe()
	sess.output = reader
	go sess.forwardOutput(writer)

	if ctx != nil {
		go func() {
			select {
			case <-ctx.Done():
				_ = sess.Close()
			case <-sess.done:
			}
		}()
	}

	return sess, nil
}

// forwardOutput is the sole reader of the native pipe. Backpressure from
// the engine is bounded to one buffer. Only an explicit Close (abandoning
// delivery) or the watchdog may interrupt forwarding.
func (s *conptySession) forwardOutput(dst *io.PipeWriter) {
	defer close(s.drainDone)
	_, err := io.Copy(dst, s.outRead)
	_ = dst.CloseWithError(err)
	if err != nil {
		// A stopped consumer must not deadlock ClosePseudoConsole on older Windows.
		_, _ = io.Copy(io.Discard, s.outRead)
	}
}

func (s *conptySession) Read(p []byte) (int, error) {
	return s.output.Read(p)
}

func (s *conptySession) Write(p []byte) (int, error) {
	return s.inWrite.Write(p)
}

func (s *conptySession) Resize(cols, rows uint16) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.draining {
		return os.ErrClosed
	}
	cols, rows = pty.ClampSize(cols, rows)
	packedCoord := uintptr(uint16(cols)) | (uintptr(uint16(rows)) << 16)
	r1, _, err := procResizePseudoConsole.Call(uintptr(s.hpc), packedCoord)
	if r1 != 0 {
		return fmt.Errorf("conpty: ResizePseudoConsole: 0x%x (%v)", r1, err)
	}
	return nil
}

func (s *conptySession) Wait() (int, error) {
	// Close can race a caller waiting on the process. Keep the process
	// handle valid until both the wait and exit-code query have finished.
	s.waitOnce.Do(func() {
		if _, err := windows.WaitForSingleObject(s.proc, windows.INFINITE); err != nil {
			s.code, s.waitErr = 1, err
			return
		}
		var code uint32
		if err := windows.GetExitCodeProcess(s.proc, &code); err != nil {
			s.code, s.waitErr = 1, err
			return
		}
		s.code = int(code)
	})
	return s.code, s.waitErr
}

// BeginDrain requests EOF after the engine's post-exit grace period.
// ClosePseudoConsole may block on a full pipe, so the consumer must stay live.
func (s *conptySession) BeginDrain() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.draining {
		return
	}
	s.draining = true
	go func() {
		defer close(s.consoleDone)
		watchdog := time.AfterFunc(5*time.Second, func() {
			_ = s.output.CloseWithError(os.ErrDeadlineExceeded)
			// os.File.Close on a Windows pipe calls CancelIoEx before
			// waiting for pending synchronous I/O to finish.
			_ = s.outRead.Close()
		})
		defer watchdog.Stop()
		_, _, _ = procClosePseudoConsole.Call(uintptr(s.hpc))
		<-s.drainDone
	}()
}

func (s *conptySession) Close() error {
	s.closeOnce.Do(func() {
		close(s.done)
		_ = s.output.Close()
		s.BeginDrain()
		// Kill any remaining children before waiting on a blocked input write.
		_ = windows.CloseHandle(s.job)
		_ = s.inWrite.Close()
		<-s.consoleDone
		_ = s.outRead.Close()
		_, _ = s.Wait()
		_ = windows.CloseHandle(s.thread)
		_ = windows.CloseHandle(s.proc)
	})
	return nil
}
