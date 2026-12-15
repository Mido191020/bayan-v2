> **Precedence Rule:** When this document and existing repository code disagree, follow the conventions in the existing code and report each inconsistency in your final reply.

# Module Specification: `internal/conpty`, `internal/pty`, `internal/a11y` & Supervision (Bayan v1.0)

> **Scope:** Pure-Go (`CGO_ENABLED=0`) OS-abstraction layer for `bayan` v1.0 — Win32 ConPTY kernel lifecycle, Job Objects, Win32 input/IME/clipboard/Git-Bash/`.cmd` shims, Unix `/dev/ptmx` `termios`/`netpoller`/`EIO`/`VDSUSP` parity, screen-reader/Braille accessibility auto-detection, double-BiDi host negotiation, and lock-free 3-goroutine runtime supervision. (`unsafe.Pointer` is strictly confined to `internal/conpty` and `internal/pty` syscalls.)

---

## 1. Architecture, Conflict Resolutions & Exact Go Data Structures

### 1.1 Canonical Conflict Resolutions

| Topic | Conflicting Round Signals | Final Canonical Decision (`v1.0.0`) & Rationale |
| :--- | :--- | :--- |
| **`PSEUDOCONSOLE_INHERIT_CURSOR`** | Start pump before `dwFlags=1` (`R251`) vs avoid `CSI 6 n` startup hang (`R1312`, `R1739`) | **Default `dwFlags = 0` unconditionally.** Eliminates 3s/indefinite `DSR 6 n` hangs on slow, nested, or CI hosts `[R1312, R1739]`. |
| **Win32 Job Object `BREAKAWAY_OK`** | Include `BREAKAWAY_OK` (`R91` `opencode#64457`) vs omit for strict containment (`R1732`) | **Default `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE \| JOB_OBJECT_LIMIT_BREAKAWAY_OK`** (kills zombie foreground trees on crash while letting intentionally detached `Start-Process` dev servers survive). Expose `--strict-job` (omits `BREAKAWAY_OK`) for CI runs `[R91, R1732]`. |
| **Close Deadlock vs Grandchild Hold** | Drain output concurrently during `ClosePseudoConsole` (`R52`, `R321`, `R1311`) vs orphaned grandchild holding pipe (`R1185`) | **4-Step Teardown:** `WaitForSingleObject` → `GetExitCodeProcess` → concurrent drain (`PeekNamedPipe` + `250 ms` grace) during `ClosePseudoConsole` → **`5 s` watchdog calling `CancelIoEx(hPipeOutRead, nil)`** + `CloseHandle` `[R52, R321, R1022–1023, R1185, R1311, R1635]`. |
| **Windows Stdin (`ReadConsoleInputW` vs `ReadFile`)** | `ENABLE_VIRTUAL_TERMINAL_INPUT` via `ReadFile` (`R523`, `R1817`) vs `ReadConsoleInputW` surrogates/`Alt+Shift`/resizes (`R144`, `R1211–1220`, `R1627`) | On real Win32 console handles (`FILE_TYPE_CHAR`), enable `ENABLE_VIRTUAL_TERMINAL_INPUT \| ENABLE_WINDOW_INPUT` and read batched `128` `INPUT_RECORD`s via `ReadConsoleInputW` (event-driven `WINDOW_BUFFER_SIZE_EVENT` with `0%` polling CPU, filters bare `Alt+Shift`, preserves `Ctrl+Space` `0x00`, reassembles UTF-16 surrogates, handles `AltGr`). On Git Bash `\msys-*-pty` named pipes, read UTF-8 directly via `ReadFile` `[R144, R523–524, R1211–1220, R1421, R1623, R1627]`. |
| **`ENABLE_QUICK_EDIT_MODE` Clearing** | Disable QuickEdit (`R611–612`) vs keep native mouse selection (`R1218`) | Clear QuickEdit (`(mode &^ 0x0040) \| 0x0080`) **on legacy `conhost.exe` (`WT_SESSION == ""`) OR when child enables mouse tracking (`1000..1006`)**; always restore original mode on exit `[R611–612, R1218, R1734]`. |
| **Hotkeys (`Ctrl+E` vs `Ctrl+Alt+*`)** | `Ctrl+E` composer (`R4`, `R1005`) vs `Ctrl+E` Readline EOL collision (`Path B`, `R1056`) | Non-colliding defaults: **`Ctrl+Alt+B`** (`--a11y`), **`Ctrl+Alt+D`** (`dir` cycle), **`Ctrl+Alt+F`** (scrollback search), **`Ctrl+Alt+H`** (help/status), **`Ctrl+Y`** (logical copy, configurable), **`Ctrl+Shift+Space`** (multiline composer, Insert-Only, `?2004h`-gated `<=512 B`, never auto-`Enter`); disableable via `hotkeys.enabled = false` `[Path B, R1056, R1404, R1556, R1629]`. |
| **Side-by-Side `conpty.dll`** | Zero-DLL `kernel32.dll` (`R1318`) vs side-by-side `conpty.dll` + `OpenConsole.exe` (`R143`) | **Default `windows.NewLazySystemDLL("kernel32.dll")`** (zero DLLs). Optional opt-in loader probes binary-adjacent `conpty.dll` (app arch) + `OpenConsole.exe` (OS kernel arch) ONLY if explicitly present & enabled `[R143, R1318, R1384]`. |

---

### 1.2 Exact Go Interfaces, Win32/Unix Structs & Constants

#### A. `internal/pty/pty.go` (Platform-Neutral Session Contract)
```go
package pty

import (
	"context"
	"errors"
	"io"
)

const (
	EnvActiveSentinel = "BAYAN_ACTIVE" // "1" -> prevents nested double-shaping [R247, R1244]
	EnvDepthSentinel  = "BAYAN_DEPTH"  // Recursion counter [R1004]
	EnvA11y           = "BAYAN_A11Y"   // "1" -> force logical UTF-8 [R213]
	DefaultCols       = 80             // Clamp fallback when headless TIOCGWINSZ == 0x0 [R373]
	DefaultRows       = 24
)

var (
	ErrUnsupportedOS  = errors.New("pty: unsupported OS or Windows build < 10.0.17763")
	ErrAlreadyWrapped = errors.New("pty: BAYAN_ACTIVE=1 detected (nested session)")
)

type Winsize struct {
	Cols, Rows     uint16 // Clamped to [1, 32767] (fallback 80x24 if 0) [R373, R1314]
	Xpixel, Ypixel uint16 // Forwarded verbatim for Sixel / Kitty graphics scaling [R1325, R1748]
}

type Config struct {
	Command   string
	Args      []string
	Env       []string // Cloned from os.Environ() (never wiped!) + BAYAN_ACTIVE=1 [R1775]
	Dir       string
	Size      Winsize
	StrictJob bool     // Windows: omit JOB_OBJECT_LIMIT_BREAKAWAY_OK [R1732]
	UseConDLL bool     // Windows: opt-in side-by-side conpty.dll [R143]
}

// Session is the 5-method cross-platform PTY/ConPTY interface (+ pty_mock.go io.Pipe) [R1298, R1517].
type Session interface {
	io.ReadWriteCloser
	Resize(sz Winsize) error
	Wait(ctx context.Context) (exitCode int, err error)
}

// TTYKind classifies host stdin/stdout accurately across Win32, Git Bash, Unix & pipes [R1421, R1735].
type TTYKind uint8

const (
	TTYNone     TTYKind = iota // Pipe / Disk / NUL / CI / MCP stdio -> direct exec bypass [R331]
	TTYWin32                   // Real Win32 console handle (WT or conhost)
	TTYMSYSPipe                // Git Bash / MSYS2 / Cygwin \msys-*-pty named pipe [R1421]
	TTYUnix                    // POSIX /dev/tty / pts
)

type HostHostCap struct {
	Kind           TTYKind
	Terminal       string // "WindowsTerminal", "vscode", "mintty", "VTE", "Konsole", "WezTerm", "Ghostty", "Kitty", "Alacritty", "iTerm2", "Apple_Terminal", "JediTerm", "conhost"
	NativeBiDi     bool   // True on mintty, VTE>=5800, Konsole, WezTerm(bidi_enabled) [R34, R1411-1414]
	DisableBiDiSeq string // e.g. "\x1b[8l" (BDSM), "\x1b[?2501l" (VTE), "\x1b[?77096h" (mintty) [R4.1, R119, R1412]
	RestoreBiDiSeq string // Emitted on defer exit if DisableBiDiSeq was sent [R1412]
	IsDumb         bool   // TERM=dumb -> line-filter fallback [R331, R1879]
	IsNestedBayan  bool   // BAYAN_ACTIVE=1 [R247]
}
```

#### B. `internal/conpty/conpty_windows.go` (`//go:build windows` — Exact Win32 Constants & Structs)
```go
//go:build windows

package conpty

import (
	"sync/atomic"
	"golang.org/x/sys/windows"
)

const (
	minConPTYBuild uint32 = 17763 // Windows 10 1809 / Server 2019 [R381, R1636]
	pipeBufSize    uint32 = 64 * 1024

	// DLL & Error Mode Hardening [R1384, R1737]
	loadLibrarySearchSystem32 = 0x00000800
	semFailCriticalErrors     = 0x0001
	semNoOpenFileErrorBox     = 0x8000

	// Process & ConPTY Creation Flags [R141, R325, R1731]
	extendedStartupInfoPresent       = 0x00080000
	createUnicodeEnvironment         = 0x00000400
	createSuspended                  = 0x00000004
	procThreadAttributePseudoConsole = 0x00020016
	startfUseStdHandles              = 0x00000100
	handleFlagInherit                = 0x00000001

	// Job Object Limits [R91, R1732]
	jobObjectLimitBreakawayOK    = 0x00000800
	jobObjectLimitKillOnJobClose = 0x00002000

	// Console Input/Output Modes [R523, R612, R1317, R1734]
	enableProcessedInput            = 0x0001
	enableLineInput                 = 0x0002
	enableEchoInput                 = 0x0004
	enableWindowInput               = 0x0008
	enableQuickEditMode             = 0x0040
	enableExtendedFlags             = 0x0080
	enableVirtualTerminalInput      = 0x0200
	enableProcessedOutput           = 0x0001
	enableWrapAtEOLOutput           = 0x0002
	enableVirtualTerminalProcessing = 0x0004
	disableNewlineAutoReturn        = 0x0008

	// Exit & Error Sentinels [R1022, R1029, R1315]
	stillActive          uint32 = 259
	errOperationAborted         = windows.Errno(995)
	errBrokenPipe               = windows.Errno(109)
	errNotFound                 = windows.Errno(1168)
	errElevationRequired        = windows.Errno(740)

	// Clipboard [R613, R614]
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

// packCOORD packs (X=cols, Y=rows) into a single 64-bit ABI uintptr [R426].
func packCOORD(cols, rows uint16) uintptr {
	return uintptr(uint32(rows)<<16 | uint32(cols))
}

// ConPTY owns all Win32 kernel handles with atomic double-close protection + runtime.AddCleanup [R1025, R1222].
type ConPTY struct {
	hPC       windows.Handle // HPCON
	inWrite   windows.Handle // Parent writes stdin -> child
	outRead   windows.Handle // Parent reads child stdout
	hProcess  windows.Handle
	hJob      windows.Handle
	closed    atomic.Bool
	drainDone chan struct{}
}
```

#### C. `internal/pty/pty_unix.go` (`//go:build unix`)
```go
//go:build unix

package pty

import (
	"os"
	"os/exec"
	"sync/atomic"
)

type UnixPTY struct {
	master *os.File // Opened O_RDWR|O_NOCTTY|O_CLOEXEC|O_NONBLOCK -> Go netpoller! [R1321, R1327]
	cmd    *exec.Cmd
	closed atomic.Bool
}
```

#### D. `internal/a11y/a11y.go` (Accessibility Auto-Detection)
```go
package a11y

const (
	spiGetHighContrast = 0x0042 // SystemParametersInfoW [R1276]
	spiGetScreenReader = 0x0046 // NVDA/JAWS set this; Windows Narrator does NOT! [R213]
)

type Status struct {
	ScreenReaderActive bool
	Source             string // "flag:--a11y", "env:BAYAN_A11Y", "SPI_GETSCREENREADER", "proc:Narrator.exe", "proc:nvda.exe"
	HighContrast       bool
	NoColor            bool   // NO_COLOR != "" (overridden only by explicit --color=always) [R731]
	ColorForce         bool   // CLICOLOR_FORCE != "" [R732]
}

// Detect runs lazily via sync.OnceValue (zero init() cost) [R1471].
// On Windows MUST check BOTH SPI_GETSCREENREADER (0x0046) AND process list for Narrator.exe / nvda.exe [R213, R792].
func Detect(flagA11y bool, envLookup func(string) (string, bool)) Status
```

---

## 2. Exact Kernel Lifecycles, Syscall Algorithms & Edge-Case Rules

### 2.1 Windows ConPTY Lifecycle (`internal/conpty`)
1. **Startup Hardening (Before Any Proc Calls):**
   - Load all system DLLs exclusively via `windows.NewLazySystemDLL("kernel32.dll")`, `NewLazySystemDLL("ntdll.dll")`, `NewLazySystemDLL("user32.dll")` and call `SetDefaultDllDirectories(LOAD_LIBRARY_SEARCH_SYSTEM32)` — blocking CWD DLL-planting (`CWE-427`) `[R421, R1384]`.
   - Call `SetErrorMode(SEM_FAILCRITICALERRORS | SEM_NOOPENFILEERRORBOX)` to prevent modal GUI crash popups in SSH/headless sessions `[R1028, R1737]`.
   - Probe `ntdll!RtlGetVersion` (never manifest-capped `GetVersionExW`) AND `kernel32!CreatePseudoConsole.Find()`; if `build < 17763` or proc missing, return `ErrUnsupportedOS` with actionable fallback hint (`<cmd> | bayan --filter`) `[R381, R1636, R1873]`.
2. **Race-Free ConPTY + Job Object Spawn (`CreateProcessW`):**
   - Create two `64 KiB` anonymous pipes (`inRead/inWrite`, `outRead/outWrite`) with `bInheritHandle = FALSE` AND clear `HANDLE_FLAG_INHERIT` (`0`) on parent ends (`inWrite`, `outRead`) so child can never hold parent pipe ends open `[R145, R323, R1634]`.
   - Clamp `sz.Cols`, `sz.Rows` to `[1, 32767]` (`80×24` if `0`) and call `CreatePseudoConsole(packCOORD(cols, rows), inRead, outWrite, 0)` (`dwFlags = 0` — avoids `PSEUDOCONSOLE_INHERIT_CURSOR` hang!) `[R426, R1312, R1739]`.
   - Two-call `InitializeProcThreadAttributeList(nil, 1, 0, &attrSize)` → allocate opaque buffer → `InitializeProcThreadAttributeList` → `UpdateProcThreadAttribute(..., PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, hPC, sizeof(hPC))` pinning all Go pointers via `runtime.Pinner` (`defer pinner.Unpin()`, `defer DeleteProcThreadAttributeList`) `[R141, R1021, R1313]`.
   - Zero-init `STARTUPINFOEXW`, set `StartupInfo.Cb = uint32(unsafe.Sizeof(si))` and `Flags = STARTF_USESTDHANDLES` (required when parent handles may be redirected!).
   - Deduplicate child env keys case-insensitively (`PATH` vs `Path`), inject `BAYAN_ACTIVE=1`, `BAYAN_DEPTH=1`, `WSLENV=BAYAN_ACTIVE/u:...` (so WSL2 inherits `BAYAN_ACTIVE`!), preserve `COLORTERM=truecolor` & `SSH_AUTH_SOCK`, optionally set `PYTHONUTF8=1`, validate zero embedded `\x00` bytes (`UTF16PtrFromString` guard), and pass **`EXTENDED_STARTUPINFO_PRESENT | CREATE_UNICODE_ENVIRONMENT | CREATE_SUSPENDED`** (NEVER `CREATE_NO_WINDOW` or `DETACHED_PROCESS`!) `[R99, R141, R325, R423, R436, R1576, R1578, R1731, R1775]`.
   - Create Job Object (`CreateJobObjectW`), configure `JOBOBJECT_EXTENDED_LIMIT_INFORMATION` (`KILL_ON_JOB_CLOSE | BREAKAWAY_OK`, omitting `BREAKAWAY_OK` under `--strict-job`), call `AssignProcessToJobObject(hJob, pi.Process)` (ignoring `ERROR_ACCESS_DENIED` on pre-Win8 nested Scoop shims), call `ResumeThread(pi.Thread)`, and immediately close `pi.Thread`, `inRead`, and `outWrite`! `[R91, R326, R1428, R1731–1732]`.
   - Register `runtime.AddCleanup(c, closeRawHandles, rawHandlesStruct)` (capturing ONLY raw `uintptr` handles, never `*ConPTY`) as a GC leak safety net `[R422, R1222]`.
3. **`.cmd` / `.bat` npm Shim Safe Quoting (`claude.cmd`, `codex.cmd`, `gemini.cmd`):**
   - Resolve executable via `exec.LookPath`; if it resolves to `.cmd`/`.bat`, construct `SysProcAttr.CmdLine` escaping `2*N` backslashes before `"` and at end of quoted args (`C:\مشاريع\` → `"C:\مشاريع\\"`) plus `cmd.exe` metacharacter safety (`&`, `|`, `<`, `>`, `^`, `%`) — never concatenating raw user args into `cmd /c` `[R1389, R1571, R1632]`.
   - Translate `ERROR_ELEVATION_REQUIRED (740)` into a clear 3-part error (`Run Windows Terminal as Administrator`) and missing binaries into exit code `127` `[R389, R1029]`.
4. **4-Step Deadlock-Free Teardown Protocol:**
   - Block on `WaitForSingleObject(hProcess, INFINITE)` (NEVER poll `GetExitCodeProcess == 259`!), then read exact `uint32` exit code via `GetExitCodeProcess` `[R1022, R1316]`.
   - Keep G2 draining `outRead` concurrently (using `PeekNamedPipe` + `250 ms` grace after child exit to avoid truncating fast `echo مرحبا` output!) while a goroutine calls `ClosePseudoConsole(hPC)` `[R52, R321, R328, R1311, R1635]`.
   - Arm a **`5 s` teardown watchdog**: if `drainDone` has not closed (grandchild holding pipe), call `windows.CancelIoEx(outRead, nil)` (ignoring `ERROR_NOT_FOUND`) + close `outRead` to unblock synchronous `ReadFile` (`ERROR_OPERATION_ABORTED` treated as clean shutdown) `[R1023, R1185, R1315]`.
   - Close `inWrite`, `hProcess`, `hJob` collecting errors with `errors.Join` `[R429, R1474]`.
5. **Host Console Setup, Input Surrogates, Clipboard & TTY Detection:**
   - Snapshot `GetConsoleMode(stdin/stdout)` + `GetConsoleCP()` + `GetConsoleOutputCP()`; set `SetConsoleCP(65001)` & `SetConsoleOutputCP(65001)` (both MUST match!), `ENABLE_VIRTUAL_TERMINAL_PROCESSING | DISABLE_NEWLINE_AUTO_RETURN | ENABLE_WRAP_AT_EOL_OUTPUT` on stdout (if `SetConsoleMode` fails on legacy Windows, degrade to ANSI-stripped `WriteConsoleW`), and `ENABLE_VIRTUAL_TERMINAL_INPUT | ENABLE_WINDOW_INPUT` (clearing `ENABLE_PROCESSED_INPUT | ENABLE_LINE_INPUT | ENABLE_ECHO_INPUT`, and clearing `ENABLE_QUICK_EDIT_MODE` paired with `ENABLE_EXTENDED_FLAGS 0x0080` on legacy `conhost` or active mouse tracking) `[R252–257, R523–525, R612, R1317, R1734, R1736]`.
   - Restore original console modes + codepages + cursor in `defer`, `SetConsoleCtrlHandler` (handles `CTRL_CLOSE_EVENT`/`CTRL_LOGOFF_EVENT`/`CTRL_SHUTDOWN_EVENT` within Windows' 5s budget without blocking on mutexes; isolates `CTRL_C_EVENT`/`CTRL_BREAK_EVENT` so `0x03` forwards to child!), AND `recover()` on all 3 goroutines `[R281, R1001, R1003, R1319, R1579]`.
   - **Batched `ReadConsoleInputW` (`128` records):**
     - `WINDOW_BUFFER_SIZE_EVENT` → debounced (`16–20 ms`) `ResizePseudoConsole` (zero polling CPU!) `[R144, R1314]`.
     - `KEY_EVENT_RECORD`: hold lone UTF-16 high surrogate (`0xD800–0xDBFF`) across intervening `FOCUS_EVENT`/`WINDOW_BUFFER_SIZE_EVENT` until matching low surrogate (`0xDC00–0xDFFF`) arrives → `utf16.DecodeRune(hi, lo)`; drop `MENU_EVENT_RECORD` and bare modifier presses (`VK_SHIFT`/`VK_CONTROL`/`VK_MENU`/`VK_LWIN`/`VK_RWIN` with `UnicodeChar == 0`, fixing `Alt+Shift` fake `ESC` in `vim`!); detect `Ctrl+Space` (`CTRL` held + `VK_SPACE` → forward `0x00`!); detect `AltGr` (`LEFT_CTRL | RIGHT_ALT` with `UnicodeChar != 0` → emit UTF-8 directly, never `ESC`-prefixed!); cap `wRepeatCount` at `64`; forward `CSI ? 9001 h` (`CSI ... _`) and `Lam-Alef` 2-codepoint keyboard bursts verbatim; never call `FlushConsoleInputBuffer` `[R1001, R1211–1220, R1623, R1627, R1817, R1819]`.
   - **TTY & Git Bash Detection:** Check `GetFileType(h)` (`FILE_TYPE_CHAR` + `GetConsoleMode` → `TTYWin32`; `FILE_TYPE_PIPE` + `GetFileInformationByHandleEx(FileNameInfo)` containing `\msys-` or `\cygwin-` + `-pty` → `TTYMSYSPipe`; `FILE_TYPE_DISK` or plain pipe → `TTYNone`) `[R1421, R1735]`.
   - **Clipboard Write (`Ctrl+Y`):** Emit `OSC 52` (`<=100 KiB`) AND/OR local Win32 `OpenClipboard(0)` with **5 retries × 10 ms backoff** on `ERROR_ACCESS_DENIED`, `GlobalAlloc(GMEM_MOVEABLE)` UTF-16 with mandatory trailing `0x0000` NUL word, `SetClipboardData(CF_UNICODETEXT)`, immediate `CloseClipboard()` `[R43, R402, R613–614, R1155]`.

### 2.2 Unix PTY Lifecycle (`internal/pty/pty_unix.go`, `//go:build unix`)
1. **Pure-Go Master/Slave Allocation (`CGO_ENABLED=0`):**
   - Open `/dev/ptmx` with `O_RDWR | O_NOCTTY | O_CLOEXEC | O_NONBLOCK` (`O_NONBLOCK` registers the FD with Go's `epoll`/`kqueue` `netpoller`, enabling native `SetReadDeadline` and zero OS-thread leaks!) `[R1321, R1327]`.
   - Linux: `TIOCSPTLCK` (unlock `0`) + `TIOCGPTN` → open `/dev/pts/<n>` (`O_RDWR | O_NOCTTY | O_CLOEXEC`). Darwin/macOS: `TIOCPTYGRANT` + `TIOCPTYUNLK` + `TIOCPTYGNAME` (`128`-byte buffer). Optional `TIOCEXCL` (ignore `EPERM`/`ENOTTY` in sandboxes). Keep `TIOCPKT` **disabled** `[R1321, R1328, R1744]`.
2. **Slave Initialization & Process Spawn:**
   - Copy host `Winsize` (`Row`, `Col`, `Xpixel`, `Ypixel` — clamping `0×0` to `80×24`) via `EINTR`-retried `TIOCSWINSZ` `[R373, R1325, R1743, R1748]`.
   - Leave slave `termios` in cooked mode (`OPOST | ONLCR | ICANON | ECHO | ISIG | IEXTEN`) and **ensure `IUTF8` is set** (`0x4000` Linux / `0x00004000` Darwin) so kernel canonical Backspace deletes full 2-byte Arabic runes `[R378, R1323, R1747]`.
   - Spawn child with `SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}` (+ `Pdeathsig: unix.SIGTERM` on Linux so `kill -9` on `bayan` never orphans child trees!) `[R1322, R1642]`.
   - **Close parent's copy of slave FD immediately after `cmd.Start()`** so child exit delivers immediate `EOF`/`EIO` (`< 100 ms`) `[R1750]`.
3. **Host Raw Mode & Signal Choreography:**
   - Put host TTY in raw mode using `cfmakeraw` + **`TCSADRAIN`** (never `TCSAFLUSH`, which drops user typeahead & `DA1` replies!), clearing `IXON`/`IXOFF` (frees `Ctrl+S`), `ISIG` (frees `Ctrl+C`/`Ctrl+\`), `IEXTEN`, and explicitly disabling **`VDSUSP` (`Ctrl+Y`, `0x19`)** on macOS/BSD (`c_cc[VDSUSP] = 0xFF`), with `VMIN=1, VTIME=0` `[R371, R642, R1186, R1745–1747]`.
   - `SIGWINCH`: debounce `20 ms`, `EINTR`-retry `TIOCGWINSZ` → `TIOCSWINSZ` preserving `Xpixel`/`Ypixel` `[R376, R1743, R1748]`.
   - `SIGTSTP`/`SIGCONT`: restore cooked `termios` before suspend; on `SIGCONT` re-apply raw `termios`, re-read `TIOCGWINSZ`, force full dirty redraw `[R1324, R1741]`.
   - `SIGHUP`/`SIGTERM`: close master FD (kernel sends `SIGHUP` to child foreground pgrp), wait up to `5 s`, restore cooked `termios` via `TCSADRAIN`, exit `128 + sig` `[R1308, R1742]`.
   - **Master `Read()` EOF Rule:** Always process `n > 0` bytes BEFORE checking `err != nil`; map Linux `errors.Is(err, unix.EIO)` (`errno 5`) to clean `io.EOF` (matching macOS `0, io.EOF`); treat `syscall.EPIPE` on stdout as quiet exit `0` `[R372, R374, R1326, R1479]`.

### 2.3 Lock-Free 3-Goroutine Supervision, Host Detection & Accessibility
1. **3-Goroutine Supervision (`context.WithCancelCause` + `context.AfterFunc`):**
   - **G1 (Stdin Pump):** Independent of stdout locks (`< 1 ms` latency, input-priority `select`). Intercepts `bayan` hotkeys (`Ctrl+Alt+B/D/F/H`, `Ctrl+Y`, including Kitty `CSI <cp>;<mods> u` encoding when active!) updating `atomic.Pointer[RuntimeConfig]` and signaling non-blocking `redrawCh`; forwards all other bytes (Bracketed Paste `200~..201~`, Kitty `CSI u`, Win32 `9001`, SGR `1006` mouse, `Ctrl+C` `0x03`, `Ctrl+D` `0x04`) verbatim `[R177, R225, R229, R1003, R1472, R1622, R1630]`.
   - **G2 (Output Pipeline):** Reads `32–64 KiB` chunks directly from `Session.Read` (no `bufio.Scanner`!), cancels via `context.AfterFunc` without extra watcher goroutines, drives `vt` → `grid` → `render` → single `writeFull(os.Stdout)` `[R177, R501, R1473, R1858]`.
   - **G3 (Lifecycle & Resize):** Coordinates `Session.Wait`, resize events, signals, and `debug.SetCrashOutput` (`%LOCALAPPDATA%\bayan\crash.log` / `$TMPDIR/bayan-crash.log`, `0600`) so panics restore host TTY cleanly without corrupting the screen `[R1181, R1857]`.
2. **Host Matrix & Double-BiDi Negotiation:**
   - Check `BAYAN_ACTIVE == "1"` (unless `--force-nested`) → direct `exec` bypass; check `!isatty(stdout)` or `TERM == "dumb"` (MCP/pipes/CI) → direct `exec` bypass preserving exact exit code `[R247, R331, R1305, R1470, R1780]`.
   - Detect native-BiDi hosts via env + silent `50 ms`-bounded `DECRQM` (`2501 $ p`, `2026 $ p`, `2027 $ p`, consuming startup replies so zero bytes leak to child stdin!): `mintty` (`CSI ? 77096 h` or auto-yield), `VTE >= 5800` (`CSI ? 2501 l` + `defer 2501 h` or yield), `Konsole` (`OSC 50`), `WezTerm` (`#8341` warning if `bidi_enabled`), `tmux -CC` (bypass!) `[R4.1, R34, R119, R1079, R1411–1414, R1655]`.
   - On Windows launched from Explorer (`GetConsoleProcessList <= 2`), keep error visible if child fails; never pause when `!isatty` `[R1026]`.
3. **Accessibility (`internal/a11y`):**
   - Check `--a11y`, `BAYAN_A11Y=1`, `SystemParametersInfoW(SPI_GETSCREENREADER=0x0046)` **AND** running `Narrator.exe` / `nvda.exe` (`CreateToolhelp32Snapshot`, because Windows Narrator does NOT set `0x0046`!), plus `SPI_GETHIGHCONTRAST (0x0042)`, `NO_COLOR`, and `CLICOLOR_FORCE` `[R213, R731–732, R792, R1276]`.
   - When active: set `cfg.A11yLogical = true` (zero Presentation Forms emitted, logical UTF-8 for `UIA TextPattern`, `AT-SPI2`/`Orca`, and `liblouis` Arabic Braille `ar-ar-g1.utb`/`ar-ar-comp8.utb`; throttle spinners `>=1000 ms`) `[R214, R220, R1271–1277]`.

---

## 3. Explicit Bans & Failure Modes (Module-Specific)

1. **Ban: `ClosePseudoConsole` Without Concurrent Output Drain + `CancelIoEx`** — Deadlocks Windows 10 / Win11 `<26100` indefinitely or hangs on grandchild pipe holds `[R52, R321, R1023, R1185, R1311]`.
2. **Ban: Polling `GetExitCodeProcess == 259` (`STILL_ACTIVE`)** — Spins forever if child legitimately exits with code `259`; always `WaitForSingleObject` first `[R1022, R1316]`.
3. **Ban: `CREATE_NO_WINDOW`, `DETACHED_PROCESS`, `0×0` `COORD`, or `PSEUDOCONSOLE_INHERIT_CURSOR=1`** — Breaks ConPTY attachment, returns `E_INVALIDARG`, or hangs startup on `CSI 6 n` `[R251, R1312, R1633, R1739]`.
4. **Ban: `syscall.NewLazyDLL` or Leaking Parent Pipe `HANDLE_FLAG_INHERIT`** — Enables CWD DLL hijacking (`CWE-427`) and prevents pipe EOF on child exit `[R421, R1384, R1634]`.
5. **Ban: Clearing `ENABLE_QUICK_EDIT_MODE` Without `ENABLE_EXTENDED_FLAGS` (`0x0080`)** — Win32 silently ignores the change; mouse clicks freeze stdout in `NtDeviceIoControlFile` `[R611–612]`.
6. **Ban: `GetConsoleMode`-Only TTY Checks, Naive `.cmd` Execution, or Forwarding Bare `Alt+Shift`** — Silently bypasses Git Bash (`\msys-*-pty`), mangles `claude.cmd` args, and injects fake `ESC` in `vim` `[R1421, R1571, R1627]`.
7. **Ban: Treating Linux `/dev/ptmx` `syscall.EIO` as an Error or Leaving Parent Slave FD Open** — Emits false error on every clean exit or hangs indefinitely waiting for EOF `[R372, R1750]`.
8. **Ban: `TCSAFLUSH` or Leaving `IXON`/`VDSUSP`/`ISIG` Active on Host Raw TTY** — Eats typeahead, freezes on `Ctrl+S`, and suspends `bayan` on macOS/BSD when pressing `Ctrl+Y` `[R371, R1745–1746]`.
9. **Ban: `SPI_GETSCREENREADER`-Only Accessibility Detection** — Completely misses Windows Narrator, reversing spoken Arabic and breaking `liblouis` Braille `[R213, R214]`.
10. **Ban: Processing `err != nil` Before `n > 0` on `Read()` or Hardcoding `/tmp`** — Truncates final line of fast commands (`bayan echo مرحبا`) and fails on Android Termux (`os.TempDir()`) `[R644, R1479]`.

---

## 4. Exhaustive Unit, Integration, Leak & Stress Test Matrix

| ID | OS / Target | Test Scenario | Pass Criterion | Round |
| :--- | :--- | :--- | :--- | :--- |
| **P01** | `windows-latest` | `TestConPTYCloseDrainDeadlock`: `cmd /c echo مرحبا` 100× + grandchild holding stdout open | All 100 iterations exit `0` with intact `مرحبا`; grandchild case unblocks via `CancelIoEx` within `5.2 s` (`0` goroutine leaks) | `[R52, R321, R1185, R1635]` |
| **P02** | `windows-latest` | `TestConPTYExitCode259AndJobKill`: `TestHelperProcess` exits `259` + spawns grandchild, then `bayan` closes `hJob` | Returns exact exit code `259`; grandchild terminates automatically on `hJob` close (`CREATE_SUSPENDED` atomic assign) | `[R1022, R1663, R1731]` |
| **P03** | `windows-latest` | `TestWin32InputEdgeCases`: split UTF-16 `0xD83D`+`0xDE00`, `Alt+Shift` bare modifiers, `Ctrl+Space`, `AltGr`, `claude.cmd "C:\مشاريع\"` | Emits `😀`, drops bare `Alt+Shift` (`0` bytes), forwards `0x00` for `Ctrl+Space`, preserves trailing backslash in `.cmd` arg | `[R1211, R1571, R1623, R1627, R1632]` |
| **P04** | `windows-latest` | `TestMSYSPipeAndA11yNarrator`: mock `\msys-1234-pty` name check + mock `Narrator.exe` with `SPI_GETSCREENREADER=0` | Classifies `TTYMSYSPipe`; activates `A11yLogical=true` (`0` runes in `U+FE70–FEFF` emitted) | `[R213, R220, R1421]` |
| **P05** | `ubuntu/macos` | `TestUnixPTYEIOAndFastExit`: `sh -c "echo مرحبا"` + `stty -a` check inside slave | Exits `0` in `<100 ms` (Linux `EIO` mapped to `io.EOF`); `iutf8` active on slave; `IXON`/`VDSUSP` cleared on host raw `termios` | `[R371–372, R1323, R1746, R1750]` |
| **P06** | `ubuntu/macos` | `TestUnixSignalsAndPixels`: `SIGWINCH` (`100×/s`) + `Xpixel`/`Ypixel` + `0×0` headless + `SIGTSTP`/`SIGCONT` + `SIGHUP` | `0` races (`-race`), `EINTR` retried, `Xpixel`/`Ypixel` preserved, `0×0` clamped to `80×24`, `termios` restored on `SIGHUP`/`SIGTSTP` | `[R373, R1324–1325, R1741–1748]` |
| **P07** | `all OS` | `TestBypassGuardsAndExitCodes`: `BAYAN_ACTIVE=1`, `!isatty` (`MCP` JSON-RPC pipe), `TERM=dumb`, exit codes `0/1/42/127/130` | Byte-exact raw pass-through (`0` ANSI injected) and exact exit-code propagation | `[R247, R331, R1305, R1470]` |
| **P08** | `all OS` | `TestChaosPipePartialRead`: mock `io.Pipe` returning `(n=15, err=io.EOF)`, `1`-byte UTF-8 splits, `ErrShortWrite` | Zero dropped bytes, zero `U+FFFD`, `writeFull` delivers complete frames | `[R375, R1479, R1664]` |
| **P09** | `all OS` | `TestMain` with `goleak.VerifyTestMain(m)` across `internal/pty` & `internal/conpty` | `0` leaked goroutines or FDs (`lsof` check on Linux) after every test | `[R1047, R1228, R1329]` |

```bash
# Cross-OS PTY / ConPTY / A11y Verification Gates
go test -race -shuffle=on -vet=all -count=1 ./internal/pty ./internal/a11y          # Linux & macOS (goleak enforced)
go test -shuffle=on -vet=all -count=1 ./internal/conpty ./internal/pty ./internal/a11y # Windows CI (real ConPTY)
# Verify minimal Win32 DLL import surface (zero COM / zero GUI DLLs) & zero CGO [R1737-1738]
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./cmd/bayan
CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build ./cmd/bayan
```

---

## 5. Traceability Checklist

- [x] **Win32 ConPTY Kernel & Job Objects:** `R52`, `R91`, `R141–149`, `R251–260`, `R281`, `R321–330`, `R381`, `R421–430`, `R521–530`, `R611–620`, `R1001`, `R1021–1030`, `R1185`, `R1309`, `R1311–1320`, `R1384`, `R1421–1430`, `R1571–1580`, `R1631–1640`, `R1731–1740`, `R1873`.
- [x] **Win32 Input, IME, Clipboard & `.cmd` Shims:** `Path B Traps`, `R41`, `R43–44`, `R67`, `R225`, `R229`, `R401–402`, `R613–614`, `R1155`, `R1211–1220`, `R1571`, `R1623`, `R1627`, `R1632`, `R1811–1820`.
- [x] **Unix PTY, `termios`, Signals & Cross-OS Parity:** `R246`, `R371–380`, `R641–646`, `R1071`, `R1186`, `R1308`, `R1321–1330`, `R1642–1650`, `R1741–1750`.
- [x] **Supervision, Guards & Host Matrix:** `R4.1`, `R34`, `R119`, `R177`, `R247`, `R331`, `R436`, `R1003–1004`, `R1079`, `R1181`, `R1222`, `R1228`, `R1244`, `R1298`, `R1305`, `R1411–1414`, `R1470–1479`, `R1517`, `R1655`, `R1780`, `R1857–1858`.
- [x] **Accessibility (`--a11y`, UIA, Braille, `NO_COLOR`):** `R23`, `R59`, `R211–220`, `R731–732`, `R791–793`, `R1161`, `R1170`, `R1271–1280`.
