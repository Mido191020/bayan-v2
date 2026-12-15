# 03 — Concurrency, Lifecycle & OS-Boundary FMEA (Bayan v2)

> **Normative Language:** `MUST`, `MUST NOT`, `SHALL`, `SHOULD`, `MAY` per RFC 2119.
> **Locked Baselines:** `DEC 2026` watchdog = `1 s`, Resize debounce = `20 ms`, Frame tick = `16 ms` (`8 ms` coalesce), ConPTY `CancelIoEx` watchdog = `5 s`, Read scratch = `32 KiB`, Pool discard = `64 KiB`.

---

## 1. Lock-Free 3-Goroutine Supervision Topology

```mermaid
sequenceDiagram
    participant Host as Host Stdin/Stdout
    participant G1 as G1: Stdin Pump
    participant G2 as G2: PTY->VT->Render
    participant G3 as G3: Resize/Signals
    participant PTY as OS PTY / ConPTY

    Host->>G1: ReadConsoleInputW (128) / raw termios
    alt Hotkey (Ctrl+Y / Ctrl+Alt+B/D/F/H)
        G1->>G1: atomic.Pointer[RuntimeConfig].Store(newCfg)
        G1-->>G2: non-blocking signal on redrawCh
    else Normal Input
        G1->>PTY: Session.Write (verbatim, <1 ms)
    end

    PTY->>G2: Session.Read (32 KiB scratch)
    G2->>G2: VT500 -> Grid -> 8-16 ms coalesce / 1 s DEC 2026
    G2->>Host: Single atomic writeFull (<=256 KiB)

    Host->>G3: WINDOW_BUFFER_SIZE_EVENT / SIGWINCH
    G3->>G3: 20 ms debounce (latest cols,rows)
    G3->>PTY: Session.Resize(sz)
    G3-->>G2: Reset DEC 2026 sync on resize

    PTY-->>G3: Child exits -> Wait() returns exitCode
    G3->>G2: context.WithCancelCause + 250 ms drain + 5 s CancelIoEx
    G3->>Host: Restore console mode / termios + TCSADRAIN
```

### Goroutine Ownership Invariants
1. **G1 (Raw Stdin Pump):** Owns host stdin exclusively. Updates `RuntimeConfig` via `atomic.Pointer[RuntimeConfig]` and signals `redrawCh` (buffered `1`, non-blocking send). MUST NEVER block on `G2` or stdout writes (`p99 < 16 ms` input latency).
2. **G2 (Output Pipeline):** Owns `vt.Parser`, `grid.Screen`, `render.Emitter`, `bidi.Scratch`, `isolate.Isolator`, and `syncTmr`/`coalesceTmr` exclusively (**zero mutexes**). Reads `32 KiB` chunks directly via `Session.Read` (never `bufio.Scanner`, never `io.Pipe`). Discards any `sync.Pool` buffer `> 64 KiB`.
3. **G3 (Resize & Signal Coordinator):** Owns `Session.Wait`, `20 ms` resize debounce, `SetConsoleCtrlHandler` / `SIGWINCH` / `SIGTSTP` / `SIGCONT` / `SIGHUP` / `SIGTERM`, and `context.WithCancelCause` + `context.AfterFunc` cancellation.

### 1.1 `testing/synctest` Deterministic Testability Contract

Because real OS PTY handles, ConPTY pipes, and `os.File` descriptors are **not** durably blocking inside Go `testing/synctest` bubbles:
1. **Injected `Session` Port:** `internal/vt`, `internal/render`, and `internal/engine` MUST depend on an abstract `Session` (`io.ReadWriteCloser` + `Resize`/`Wait`) rather than concrete `*os.File` / `HPCON` handles, so deterministic tests inject `net.Pipe()` or channel-backed `Session` implementations that are durably blocking inside the bubble.
2. **Wait Barrier Rule:** Every `synctest` test advancing fake time via `time.Sleep(...)` MUST call `synctest.Wait()` immediately afterward before asserting state transitions (e.g., `1 s` `DEC 2026` watchdog, `8–16 ms` frame coalescing, `20 ms` resize debounce, `5 s` ConPTY teardown watchdog).
3. **Go Toolchain Entry-Point:** Go `1.24` uses `synctest.Run(func() { ... })` under `GOEXPERIMENT=synctest -tags goexperiment.synctest`; Go `1.25+` promotes this to `synctest.Test(t, func(t *testing.T) { ... })`.

---

## 2. State Machines as Data

### 2.1 `DEC 2026` Synchronized Output & Frame Pacer

| Current State | Event | Action | Next State |
|---|---|---|---|
| `Idle` | `DirtyRows != 0` (normal) | Arm `coalesceTmr` (`8 ms`, max `16 ms` tick) | `Coalescing` |
| `Idle` | `CSI ? 2026 h` | Set `SyncActive = true`, arm `syncTmr` (`1 s`) | `SyncHold` |
| `Coalescing` | `coalesceTmr` fires OR `\n` / `OSC 133;B` / `CSI 6 n` / tiny echo `<= 8 B` | `FlushDirty(screen)` | `Idle` |
| `SyncHold` | `CSI ? 2026 l` | Cancel `syncTmr`, `SyncActive = false`, `FlushDirty` immediately | `Idle` |
| `SyncHold` | `syncTmr` fires (`1 s` watchdog) | `SyncActive = false`, `FlushDirty` | `Idle` |
| `SyncHold` | Terminal Resize (`20 ms` debounce) | Cancel `syncTmr`, `SyncActive = false`, `Resize` + `FlushDirty` | `Idle` |

### 2.2 Win32 ConPTY 4-Step Deadlock-Free Teardown

1. `WaitForSingleObject(hProcess, INFINITE)` completes.
2. `GetExitCodeProcess(hProcess, &exitCode)` captures exact `uint32` (including `259` `STILL_ACTIVE`).
3. Concurrent drain: `G2` drains `outRead` (`PeekNamedPipe` + `250 ms` grace) while a goroutine calls `ClosePseudoConsole(hPC)`.
4. `5 s` watchdog: if `drainDone` has not closed, call `windows.CancelIoEx(outRead, nil)` (ignore `ERROR_NOT_FOUND`) + `CloseHandle(outRead)` (`ERROR_OPERATION_ABORTED = 995` treated as clean EOF).

---

## 3. OS-Boundary Failure Mode & Effects Analysis (FMEA)

Every OS boundary MUST have a 6-column FMEA entry and deterministic verification test:

| Boundary | Failure Mode | Root Cause | Blast Radius | Detection | Recovery | Deterministic Test |
|---|---|---|---|---|---|---|
| **ConPTY** | `ClosePseudoConsole` deadlock | Pre-26100 Windows blocks `ClosePseudoConsole` while `outRead` has unread bytes or orphan grandchild holds pipe | Process hangs forever on exit | `5 s` teardown timer expires without `drainDone` | Concurrent drain + `250 ms` grace + `CancelIoEx(outRead, nil)` + `CloseHandle` | `TestConPTYCloseDrainDeadlock` (`P01`) |
| **ConPTY** | Exit code `259` infinite spin | Polling `GetExitCodeProcess == STILL_ACTIVE (259)` instead of `WaitForSingleObject` | `100%` CPU spin on child exiting `259` | `WaitForSingleObject` first | `WaitForSingleObject(INFINITE)` before `GetExitCodeProcess` | `TestConPTYExitCode259AndJobKill` (`P02`) |
| **ConPTY** | Startup `CSI 6 n` hang | `PSEUDOCONSOLE_INHERIT_CURSOR` (`0x1`) waits for host cursor reply | `3 s` to infinite startup freeze | `dwFlags == 0` invariant | Unconditionally pass `dwFlags = 0` | `TestConPTYFlagsZero` (`C2`) |
| **ConPTY** | Orphan grandchild survives crash | Job Object assigned after `CreateProcessW` or missing `KILL_ON_JOB_CLOSE` | Zombie background processes | `CREATE_SUSPENDED` + `AssignProcessToJobObject` | `CREATE_SUSPENDED` → `AssignProcessToJobObject` → `ResumeThread` | `TestConPTYExitCode259AndJobKill` (`P02`) |
| **ConPTY** | `.cmd` shim arg injection / mangling | Concatenating args into `cmd.exe /c` | Broken paths (`C:\مشاريع\`) or command injection | `.cmd`/`.bat` extension check | `SysProcAttr.CmdLine` with `2N`-backslash quoting | `TestWin32InputEdgeCases` (`P03`, `C7`) |
| **Unix PTY** | False error on clean exit | Linux `/dev/ptmx` returns `EIO` (`errno 5`) when slave closes | Non-zero exit or truncated output | `errors.Is(err, unix.EIO)` | Process `n > 0` before `err`; map `EIO` to `io.EOF`; close parent slave FD post-`Start()` | `TestUnixPTYEIOAndFastExit` (`P05`) |
| **Unix PTY** | macOS `Ctrl+Y` suspends proxy | `VDSUSP` (`0x19`) left active in raw `termios` | `bayan-v2` stops (`SIGTSTP`) on logical copy | `c_cc[VDSUSP] == 0xFF` check | Clear `VDSUSP` (`0xFF`), `IXON`, `ISIG`, `IEXTEN` via `TCSADRAIN` | `TestUnixPTYEIOAndFastExit` (`P05`, `P2`) |
| **Unix PTY** | `0×0` headless `TIOCGWINSZ` | CI/Docker PTY reports `0` cols/rows | Division by zero or `E_INVALIDARG` | `sz.Cols == 0 \|\| sz.Rows == 0` | Clamp to `80×24`, retry `EINTR`, preserve `Xpixel`/`Ypixel` | `TestUnixSignalsAndPixels` (`P06`) |
| **Clipboard** | Win32 `OpenClipboard` contention | Another app holds clipboard lock | `Ctrl+Y` copy fails | `ERROR_ACCESS_DENIED` on `OpenClipboard` | `5` retries × `10 ms` backoff; `OSC 52` `<= 100 KiB` + Win32 UTF-16 `NUL` fallback | `TestClipboardRetryAndCap` |
| **Screen Reader** | Narrator speaks reversed Arabic | `SPI_GETSCREENREADER` (`0x0046`) returns `0` when Windows Narrator is running | Accessibility broken for Narrator users | `CreateToolhelp32Snapshot` scan | Check BOTH `0x0046` AND `Narrator.exe`/`nvda.exe`; force `A11yLogical=true` | `TestMSYSPipeAndA11yNarrator` (`P04`) |
| **Installer** | `PATH` truncated at `1,024` chars | `install.ps1` uses `setx` | Corrupts user `PATH` on Windows | CI grep/lint on `install.ps1` | Use `[Environment]::SetEnvironmentVariable("Path", ..., "User")` | `TestInstallerNoSetx` (CI lint) |
