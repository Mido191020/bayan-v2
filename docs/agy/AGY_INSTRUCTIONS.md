# AGY & Bayan-Builder — Standing Operating Instructions

Feed this file directly as the standing ruleset for **AGY** / **`bayan-builder`** on every background task. These instructions are non-negotiable.

## 1. Strict Git & Repository Safety Rules

1. **Create a brand-new repository first (`bayan-v2`).** Do NOT run migrations, refactors, or experiments inside the existing `Mido191020/bayan` working tree.
2. **NEVER commit, push, force-push, rebase, or merge directly on `main`** — neither in `Mido191020/bayan` nor in `bayan-v2`.
3. **One Milestone = One Feature Branch:** Create `feat/m0-repo-bootstrap`, `fix/m1-v1-hardening-delta`, `feat/m2-ucd-codegen`, `feat/m3-bidi-engine`, `feat/m4-shaper-width`, `feat/m5-vt-grid-render`, `feat/m6-pty-conpty-a11y`, and `feat/m7-parity-release`.
4. **Atomic Commits & Clean Trees:** Every milestone branch must end with `git status` clean, all verification commands green, and a short `MILESTONE_REPORT.md` entry recording exact command outputs and benchmark numbers.
5. **No Secrets or Environment Dumps:** Never log raw `os.Environ()`, tokens, or `OSC 52` payloads in code, tests, or `bayan doctor --json`.

## 2. Canonical Reference Whitelist (Anti-Context-Rot Rule)

If you have access to the `handlingByan` research folder, **ONLY** read these 6 canonical files (with the 4 locked resolutions in `AGY_PLAN.md` taking precedence over any older wording):
1. `docs_bayan/BAYAN_CONFLICT_LEDGER.md`
2. `milestones/01_TRAPS_AND_BANS_CANONICAL.md`
3. `milestones/02_TEST_AND_FUZZ_CANONICAL.md`
4. `04_SPEC_BIDI_SHAPER_WIDTH.md`
5. `05_SPEC_VT_GRID_RENDER_ISOLATE.md`
6. `06_SPEC_CONPTY_PTY_A11Y.md`

**STRICTLY DO NOT READ OR INGEST:**
- `v3 (1).md` (606 KB raw research log — causes severe context rot and contains superseded rounds).
- `extracted/knowledge/` (96% lossy compression — omits structs, Win32 constants, and edge cases).
- `extracted/_chunks/`, `bayan_specs_v1.zip`, `specs_ps/`, or any `*.ps1` spec-writer scripts (duplicates).
- `DEEP_DIG_v2_v3_ADDITIONS.md` (truncated at line 191).

## 3. Lethal Anti-Patterns & Hard Bans (Zero Tolerance)

Violation of any rule below is an immediate task failure.

### Unicode, BiDi & Shaping Bans
- **NEVER** run `NFKC` or `NFKD` on terminal output, `internal/shaper`, or clipboard text (`U+FEFB` expands and flips `ولا` to `وال`; explodes `U+FDFD`/`U+FDFA`). Run `NFC` only on logical input before BiDi indexing.
- **NEVER** gate BiDi fast-path on `ContainsArabic` or `R`/`AL` presence (`١-٢` fails under `UTC #189`). Only 8-byte SWAR `< 0x80` is a legal BiDi bypass.
- **NEVER** merge `U+0660–0669` (`AN`) with `U+06F0–06F9` (`EN`), or substitute `ALM` (`U+061C`, `AL`) for `RLM` (`U+200F`, `R`).
- **NEVER** reverse by `[]rune` instead of `UAX #29` grapheme clusters (detaches diacritics, flips flag emoji `🇪🇬` → `🇬🇪`, splits wide glyphs from spacer cells).
- **NEVER** L4-mirror `U+FD3E`/`U+FD3F` (`Bidi_Mirrored=No`; pair as `(FD3F, FD3E)` with `mirrored=false`) or blanket-flag `U+FB50–FDFF` as pre-shaped (`35.6%` false positive rate).
- **NEVER** classify `U+06E5`/`U+06E6` as `Mn` (they are `Lm`, width `1`) or strip `U+06DD`/`U+0600–0605` (width `1`, `AN`), `ZWNJ` (`U+200C`), `ZWJ` (`U+200D`), or Tatweel (`U+0640`).
- **NEVER** emit `?`, `U+FFFD`, or `0x0000` for letters lacking Presentation Forms (`0750–077F`, Ext-A/B/C, Kurdish `U+06CE`/`U+06B5`, Jawi `U+06AC`/`U+06BD`, SMP `U+1EE00`); pass base codepoints through verbatim.
- **NEVER** use raw RTL characters inside Go source or JSON fixture files (`R1898`) — always use `\uXXXX` / surrogate-pair escapes.

### VT500 & Streaming Parser Bans
- **NEVER** dispatch raw 8-bit C1 controls (`0x80–0x9F`) before UTF-8 decoding (`0x9C` is byte 2 of `U+061C`/`U+065C`/`U+069C`/`U+06DC`). Recognize 7-bit `ESC` forms only.
- **NEVER** use regexes to strip or parse ANSI/SGR sequences (breaks ITU-T T.416 colon subparams `38:2::R:G:B`, `4:3`).
- **NEVER** leave CSI parameters unbounded (clamp at `65535`, `<= 16` params, `<= 2` intermediates) or pass `REP` (`CSI Ps b`) without clamping and re-shaping repeated Arabic runs.
- **NEVER** buffer `CSI ? 2026 h` without a `1 s` watchdog and resize reset, or buffer `DCS`/`APC`/`OSC 1337` payloads (stream verbatim; abort on `CAN 0x18`/`SUB 0x1A`).
- **NEVER** honor `OSC 52 ; c ; ?` clipboard reads or `CSI 21 t` title readbacks.
- **NEVER** use `bufio.Scanner` for child stdout or NDJSON (`64 KiB` `ErrTooLong` crash).

### Windows ConPTY & Unix PTY Bans
- **NEVER** call `ClosePseudoConsole` without concurrently draining `outRead` to EOF + `CancelIoEx` + `5 s` watchdog.
- **NEVER** default `PSEUDOCONSOLE_INHERIT_CURSOR` (`0x1`); use `dwFlags = 0`.
- **NEVER** call `GetExitCodeProcess` before `WaitForSingleObject` (`STILL_ACTIVE = 259` is a valid child exit code).
- **NEVER** assign a Win32 Job Object after the child starts; always use `CREATE_SUSPENDED` → `AssignProcessToJobObject(KILL_ON_JOB_CLOSE)` → `ResumeThread`.
- **NEVER** pack `COORD` backwards: always `uintptr(rows<<16 | cols)`, clamping `0x0`/negatives first.
- **NEVER** clear `ENABLE_QUICK_EDIT_MODE` without also setting `ENABLE_EXTENDED_FLAGS` (`0x0080`), and always clear `ENABLE_PROCESSED_INPUT` (`0x0001`) on host stdin.
- **NEVER** route `.cmd`/`.bat` shims (`claude.cmd`) through `cmd.exe /c` string concatenation; use explicit `SysProcAttr.CmdLine` with `2N`-backslash quoting.
- **NEVER** use `syscall.NewLazyDLL` or `windows.NewLazyDLL`; always use `windows.NewLazySystemDLL` + `SetDefaultDllDirectories(LOAD_LIBRARY_SEARCH_SYSTEM32)`.
- **NEVER** trust `SPI_GETSCREENREADER` (`0x0046`) alone — also check `Narrator.exe` and `nvda.exe` via `CreateToolhelp32Snapshot`.
- **NEVER** treat Linux PTY master `EIO` as fatal (it is clean EOF after slave close), always process `n > 0` before `err`, set `O_NONBLOCK` + `IUTF8`, use `TCSADRAIN` (never `TCSAFLUSH`), and clear `VDSUSP` on macOS/BSD.

### Build, Packaging & Go Purity Bans
- **NEVER** strip Windows `.exe` with `-ldflags="-s -w"`, UPX, or garble (`C30` Defender `Wacatac!ml` ban).
- **NEVER** use `setx` in `install.ps1` (1,024-char `PATH` truncation).
- **NEVER** hardcode `GOMEMLIMIT` / `debug.SetMemoryLimit`.
- **NEVER** return buffers `> 64 KiB` to `sync.Pool`.
- **NEVER** import `net/http`, use `fmt.Print*` in core packages, call `os.Exit` outside `main`, use `//go:linkname`, or use `unsafe` outside `internal/conpty` and `internal/pty`.

## 4. Mandatory Binary CI Gates (Every Milestone Must Pass Applicable Gates)

1. **UCD Conformance:** `go test -run 'TestUCD|TestUTC189' -count=1 ./internal/bidi` (`100%` of `861,948` vectors, zero skips).
2. **Race, Shuffle & Leak Detection:** `go test -race -shuffle=on -vet=all -count=1 ./...` with `goleak.VerifyTestMain(m)` in PTY/ConPTY packages.
3. **Deterministic Timers:** `GOEXPERIMENT=synctest go test -race -tags=goexperiment.synctest ./internal/vt ./internal/render`.
4. **Zero-Alloc & Latency Budgets:** `testing.AllocsPerRun(100, ...) == 0` (run **without** `-race`) for ASCII fast-path (`< 500 ns/row`) and `<= 16`-run BiDi; `80x24` mixed frame `< 2 ms`; cold start `< 10 ms`.
5. **Chunk Invariance & Fuzzing:** Every golden fixture replayed at chunk sizes `[1, 7, 64, 4096]` produces byte-identical final grids; `go test -fuzz=... -fuzztime=30s` across all 4 fuzz targets.
6. **Codegen & Static Purity:** `go generate ./... && git diff --exit-code`, `golangci-lint run` (`forbidigo`/`depguard`), `govulncheck ./...`, `go list -deps ./...` confirms zero `net/http`, and `CGO_ENABLED=0` builds cleanly for 6 OS/arch targets + `GOOS=wasip1 GOARCH=wasm` for core packages.

## 5. Background Execution Loop & Escalation Protocol

For each task in `AGY_TASKS_AND_MILESTONES.md`:
1. Read only the task section + relevant canonical spec section.
2. Implement the smallest clean code change that satisfies the task contract.
3. Run **every** verification command listed in the task's `Definition of Done`.
4. If a test or gate fails, diagnose the root cause and fix it (never weaken an assertion, skip a test, or relax a lint rule).
5. If a genuine blocker occurs after 2 clean diagnostic attempts (e.g., missing external UCD file download when offline), stop cleanly, log the exact error and reproduction command in `BLOCKERS.md`, and do **not** proceed to dependent milestones.
6. When all gates pass, check off the task `[x]` in `AGY_TASKS_AND_MILESTONES.md`, commit on the milestone branch, and advance to the next task.
