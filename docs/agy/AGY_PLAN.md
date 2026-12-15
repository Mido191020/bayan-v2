# Bayan v2 — Master Plan, System Design & v1 Hardening Blueprint

This plan governs the autonomous background build of **Bayan v2** in a brand-new, isolated repository while also closing every verified gap identified for **Bayan v1 (`v0.4.0`)** without ever touching or risking the existing `bayan` `main` branch.

## 1. Repository & Branch Isolation Strategy (API v1/v2 Model)

Just like introducing `/api/v2` alongside a live `/api/v1` service, Bayan v2 is engineered in complete isolation so `bayan` (`v0.4.0` / Option E) stays shippable at all times.

| Track | Repository & Branch | Purpose | Rule |
|---|---|---|---|
| **Track A: New Repo Bootstrap & v2 Engine** | Brand-new repo `bayan-v2` (default branch `main` stays protected; all work on `feat/m0-*` .. `feat/m7-*` branches) | Clean-room infrastructure, system design, UCD 18.0.0 codegen, 8-script BiDi/Shaper, VT500/Grid/Render, ConPTY/Unix PTY, and Parity Harness | **Never commit directly to `main`.** Merge only via verified PRs after all CI gates pass. |
| **Track B: v1 Missing-Items Patch Set** | Exported as an isolated patch series / branch `fix/v1-hardening-delta` inside `bayan-v2/patches/v1/` (or a separate fork/branch never pushed to `bayan` `main`) | Captures every verified v1 hardening gap (Defender build flags, `install.ps1` `setx` removal, `Cascadia Mono` fallback, macOS `VDSUSP`, `Narrator.exe` detection, `0x9C`/`U+061C` C1 guard, starter `torture_100.json`) | **Never push to or modify `Mido191020/bayan` `main`.** Deliver review-ready patches/PR branches only. |

## 2. Locked Canonical Resolutions (Overrides All Older Corpus Docs)

Before writing a single line of code, lock these 4 baseline decisions from `BAYAN_CONFLICT_LEDGER.md` (`C01–C32`) and `milestones/AUDIT_REPORT.md` to eliminate the 4 live contradictions found in the research archive:

| Topic | Locked v2 Rule | Superseded Conflict |
|---|---|---|
| **`U+FDFD` (`﷽`)** | `BidiClass = AL` (`C02`), `DisplayWidth = 1` + `FlagWideAnomaly` | Overrides `04_SPEC` §1.1 (`ON`) |
| **Zalgo Combining Cap** | Configurable `4..16`, default `16` (`C09`) | Overrides `01_IMPL_TOC` (`4`) and `05_SPEC` (`8`) |
| **Pinned Unicode Version** | `const UnicodeVersion = "18.0.0"` (`cmd/gen-ucd` static `.rodata` tables) | Overrides Go 1.24 stdlib (`15.0.0`), `v3` (`16.0`), and `03_TEST` (`17.0.0`) |
| **Windows Build Flags** | **BAN** `-ldflags="-s -w"`, UPX, and garble on Windows `.exe` (`C30`); embed `go-winres` `.syso` metadata + Authenticode signing | Overrides `v3` `R1757` (prevents Defender `Wacatac!ml` false positives and preserves crash symbolization) |
| **ASCII Fast-Path Budget** | `< 500 ns/row` (`0.5 µs/row`) and `0 allocs/op` (`C26`) via 8-byte SWAR `< 0x80` | Never gate BiDi bypass on `ContainsArabic` (`UTC #189` `١-٢` fails) |
| **Sync Watchdog & Scrollback** | `DEC 2026` watchdog = `1 s` (`R222`, `R1205`), Scrollback = `10,000` rows (`R1151`) | Overrides `100 ms` (`R1235`) and smaller ring defaults |

## 3. Target System Architecture & Package DAG

Bayan v2 enforces a strict **Directed Acyclic Graph (DAG)** with `CGO_ENABLED=0`, zero `net/http` imports, zero `init()` side effects, zero `//go:linkname`, and zero `unsafe` outside `internal/conpty` and `internal/pty`.

| Layer | Package | Responsibility | Purity & Performance Invariant |
|---|---|---|---|
| **L0: Codegen** | `cmd/gen-ucd` | Deterministic offline generator from pinned UCD `18.0.0` (`DerivedBidiClass.txt`, `DerivedJoiningType.txt`, `BidiBrackets.txt`, `BidiMirroring.txt`, `EastAsianWidth.txt`) | Zero timestamps, sorted keys; `go generate ./... && git diff --exit-code` |
| **L1: Unicode Core** | `internal/ucd` | 2-stage flat `.rodata` tables (`[65536]uint8` BMP + SMP binary search) packing 5-bit `BidiClass` + 3-bit `JoiningType` | Pure Go, `GOOS=wasip1`-clean, zero runtime parsing |
| **L1: BiDi Engine** | `internal/bidi` | Full UAX #9 (`X1–I2` per logical paragraph, `L1–L4` per wrapped visual line), 8-byte SWAR ASCII fast-path, `Scratch` stack `[127]`, `N0` brackets `[63]` | `100%` pass on `BidiTest.txt` (770,241) + `BidiCharacterTest.txt` (91,707) + `UTC #189`; `0 allocs/op` on ASCII and `<=16`-run BiDi |
| **L1: Shaper & Width** | `internal/shaper`, `internal/width` | 8-script Perso-Arabic shaping (`ar`, `fa`, `ur`, `ckb`, `ps`, `sd`, `ms-Arab`, `ug`), Lam+`[Mn*]`+Alef ligatures with `-1` column compensation, `UAX #29` grapheme clustering (`iter.Seq[Cluster]`), logical-first unshaping (`UnshapePresentationForms`) | Never `NFKC`/`NFKD` on terminal/clipboard text; pass through letters lacking Presentation Forms verbatim |
| **L2: VT & Grid** | `internal/vt`, `internal/grid`, `internal/security` | Paul Williams VT500 FSM (UTF-8 decoded before C1; 7-bit `ESC` only), `Cell <= 24 B` with `unique.Handle[Style]`/`Hyperlink`, `pendingWrap`/`xenl`, `DECSTBM`/`DECSLRM`, streaming pass-through for `DCS`/`APC`/`OSC 1337`, Trojan Source & `U+E0000–E007F` stripping | Zero regex ANSI parsing; clamp CSI params at `65535`, `<=16` params; drop `OSC 52 ?` reads |
| **L2: Isolate & Render** | `internal/isolate`, `internal/render` | HL4/UTS #55 `LRI…PDI` isolation (URLs, paths, flags, ISO dates, inline `` `code` ``, fenced ```` ``` ```` state across chunks), barrier splitting (`U+2500–257F`, `|`), 3-Tier Alt-Screen (`1049h` allowlist for `claude`/`codex`/`gemini`, raw bypass for `vim`/`htop`/`less`), `60 Hz` diff renderer + `1 s` `DEC 2026` watchdog | `80x24` mixed frame `< 2 ms`; deterministic timer tests via `testing/synctest` |
| **L3: OS PTY Layer** | `internal/conpty`, `internal/pty`, `internal/a11y` | Cross-platform `Session` interface; Win32 ConPTY (`CREATE_SUSPENDED` + Job Object `KILL_ON_JOB_CLOSE`, `dwFlags=0`, concurrent pipe drain + `CancelIoEx` `5 s` watchdog, `.cmd` shim `SysProcAttr.CmdLine`, `NewLazySystemDLL`); Unix PTY (`O_NONBLOCK`, `EIO=EOF`, `IUTF8`, `TCSADRAIN`, `VDSUSP=0` on macOS/BSD); `SPI_GETSCREENREADER` + `Narrator.exe`/`nvda.exe` auto-`--a11y` | Zero goroutine leaks (`goleak.VerifyTestMain`); exact child exit code propagation (including `259`) |
| **L4: Engine Contract & CLI** | `internal/engine`, `cmd/bayan-v2`, `internal/parity` | Unified `v1`/`v2` `Engine` interface, 3-goroutine lock-free supervision (`G1 stdin`, `G2 PTY/VT/Render`, `G3 Resize/Signals`), `bayan doctor --json` (strict env allowlist), WT Fragment generator (`"Cascadia Mono, Courier New"`), `v1` vs `v2` Parity Harness | Cold start `< 10 ms`; RSS `< 20 MiB` after 100 MB flood; `BAYAN_ACTIVE=1` double-wrap guard |

## 4. Concurrency & Memory Model (3-Goroutine Lock-Free Topology)

1. **G1 (Raw `stdin` Pump):** Owns raw host input, `Ctrl+Y` logical clipboard copy, runtime toggles via `atomic.Pointer[RuntimeConfig]`, and input-priority `select` so typing never stalls during heavy output floods.
2. **G2 (PTY Read → VT/BiDi/Shaper → Atomic Host Write):** Reads `32–64 KiB` chunks directly (never `bufio.Scanner`, never unbuffered `io.Pipe`), owns the `Grid` and `DEC 2026` timer without mutexes, discards `sync.Pool` buffers `> 64 KiB`, and coalesces flood output at `16 ms`.
3. **G3 (Resize & Signal Coordinator):** Debounces `WINDOW_BUFFER_SIZE_EVENT` / `SIGWINCH` at `20 ms`, coordinates graceful teardown via `context.WithCancelCause` + `context.AfterFunc`, and guarantees terminal/termios/console-mode restoration on every exit path (normal, signal, panic, `CTRL_CLOSE_EVENT`).

## 5. Missing v1 Hardening Items (Included in Milestone M1)

Every high-ROI safety gap found during the `handlingByan` audit is scheduled immediately in **Milestone M1** (isolated on a patch branch, never directly on `bayan` `main`):

1. **Defender-Safe Windows Build (`C30`):** Remove `-s -w` and any UPX/garble flags from Windows release targets; add `go-winres` `.syso` metadata.
2. **Safe Windows Installer (`R1171`):** Replace any `setx` usage in `install.ps1` with `[Environment]::SetEnvironmentVariable("Path", ..., "User")` to prevent 1,024-character `PATH` truncation.
3. **`Cascadia Mono` Fallback (`C12`):** Emit `"Cascadia Mono, Courier New"` in Windows Terminal JSON Fragment generation and add a `Cascadia Mono` Presentation Forms-B warning in `bayan doctor`.
4. **macOS/BSD `Ctrl+Y` Fix (`R1731`):** Clear `VDSUSP` (`031`) in Unix raw `termios` setup so `Ctrl+Y` logical copy never suspends the process on macOS.
5. **Windows Narrator Detection (`R213`, `R792`):** Pair `SPI_GETSCREENREADER` (`0x0046`) with `CreateToolhelp32Snapshot` process checks for `Narrator.exe` and `nvda.exe` to auto-enable `--a11y` logical passthrough.
6. **UTF-8-Before-C1 Guard (`R671`, `R1828`):** Ensure 8-bit C1 (`0x80–0x9F`) is never dispatched before UTF-8 decoding so `U+061C` (`0xD8 0x9C`) cannot terminate `OSC 8` hyperlinks.
7. **Regression Seed Pack:** Commit the 15 `testdata/torture_100.json` seed fixtures (`T001–T015`) and 10 Go fuzz seeds (`testdata/fuzz/`) as permanent CI guards.

## 6. Post-v2 Expansion Hooks (Explicitly Deferred Until M7 Passes)

Do **not** build these during M0–M7 (zero bloat policy):
- Public zero-dependency Go library export (`pkg/bidi`, `pkg/shaper`, `NewFilterWriter`) for the `bubbletea`/`lipgloss` ecosystem.
- Browser playground via `GOOS=wasip1` + `//go:wasmexport` (`< 300 KiB`).
- Lua/WASM plugin runtimes, background daemons, or outbound telemetry (permanently banned in v2 core).
