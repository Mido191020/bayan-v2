# 00 — Arc42 System Architecture Overview (Bayan v2)

> **Status:** Phase 1 Architecture Baseline (`feat/m0-architecture-and-infra`)
> **Precedence:** Locked Baseline Resolutions (`AGY_PLAN.md`) > `BAYAN_CONFLICT_LEDGER.md` (`C01–C32`) > `01_TRAPS_AND_BANS_CANONICAL.md` > `04–06_SPEC` > Generic Best Practice.
> **Normative Language:** Key words `MUST`, `MUST NOT`, `SHALL`, `SHOULD`, and `MAY` are to be interpreted as described in RFC 2119.

---

## 1. Introduction and Goals

Bayan v2 is a clean-room, zero-runtime-dependency Go (`1.24`, `CGO_ENABLED=0`) bidirectional (BiDi) and Perso-Arabic contextual-shaping terminal proxy. It sits transparently between a host terminal emulator (`Windows Terminal`, `conhost`, `Alacritty`, `VS Code`, `Ghostty`, `Kitty`, `iTerm2`, `Apple_Terminal`) and any interactive CLI or AI coding agent (`claude`, `codex`, `gemini`, `psql`, `git`, `bash`, `pwsh`).

### 1.1 Driving Quality Goals (ATAM-Anchored)

| Priority | Quality Attribute | Concrete Target (ATAM Measure) |
|---|---|---|
| **Q1** | **Unicode & BiDi Correctness** | `100%` pass on `861,948` UCD `18.0.0` vectors (`BidiTest.txt` + `BidiCharacterTest.txt`) + `UTC #189 C1–C3/J1–J2` (zero skips). |
| **Q2** | **ASCII & BiDi Latency** | ASCII fast-path `< 500 ns/row` at `0 allocs/op`; `<= 16`-run BiDi `0 allocs/op`; `80×24` mixed Arabic frame `< 2 ms`; cold start `< 10 ms`. |
| **Q3** | **Memory & Flood Resilience** | RSS `< 20 MiB` (hard ceiling `< 30 MiB`) after `100 MB/s` flood; `ScrollbackRing` capped at `10,000` rows / `64 MiB` / `64 KiB` per line; `sync.Pool` discard `> 64 KiB`. |
| **Q4** | **OS & Teardown Reliability** | `0` leaked goroutines (`goleak.VerifyTestMain(m)`), `CancelIoEx` `5 s` ConPTY teardown, exact child exit-code propagation (including `259`). |
| **Q5** | **Security & Supply Chain** | `0` `net/http` imports, `0` Defender `Wacatac!ml` flags (no `-s -w`/UPX/garble on Windows), `OSC 52 ?` reads unconditionally dropped, `U+E0000–E007F` stripped. |

### 1.2 Stakeholders

- **End Users (RTL CLI & AI-TUI Developers):** Require readable Arabic/Persian/Urdu/Kurdish/Pashto/Sindhi/Uyghur/Jawi output without breaking code fences, Markdown tables, URLs, or CLI flags.
- **Accessibility Users (`--a11y`, Narrator/NVDA/Orca/Braille):** Require logical UTF-8 order with zero `U+FE70–FEFF` Presentation Forms so screen readers and `liblouis` speak/braille words in reading order.
- **Maintainers & CI:** Require deterministic `go generate`, zero-cycle package DAG enforcement, and differential `v1` vs `v2` parity.

---

## 2. Architecture Constraints

1. **Toolchain & Purity:** Pure Go `1.24`, `CGO_ENABLED=0`, zero external runtime dependencies in `go.mod`, zero `net/http` imports, zero `init()` side effects, zero `//go:linkname`, zero `fmt.Print*` in core packages, and `unsafe` strictly confined to `internal/conpty` and `internal/pty`.
2. **Locked Baseline Resolutions (4 Locks):**
   - `U+FDFD` (`﷽`): `BidiClass = AL` (`C02`), `DisplayWidth = 1`, `FlagWideAnomaly` set.
   - Zalgo Combining Cap: Configurable `4..16`, default `16` (`C09`).
   - Pinned Unicode Version: `const UnicodeVersion = "18.0.0"` via `cmd/gen-ucd` static `.rodata` tables (never Go stdlib `15.0.0`).
   - Windows Build Flags: **BAN** `-ldflags="-s -w"`, UPX, and garble on Windows `.exe` (`C30`); embed `go-winres` `.syso` metadata + Authenticode signing.
3. **Option E Split-Guarantee Scope (Explicit Non-Goals):**
   - Bayan v2 MUST NOT hijack native mouse-drag selection, `PSReadLine` internal cursor math, or render Nastaliq calligraphy.
   - Bayan v2 MUST NOT buffer `DCS`/`APC`/`OSC 1337` payloads in RAM (stream verbatim `<= 2 MiB`, abort on `CAN`/`SUB`).
   - Bayan v2 MUST NOT run `NFKC`/`NFKD` on terminal output, `internal/shaper`, or pre-reversal clipboard text.

---

## 3. System Scope and Context

Bayan v2 operates as a local OS process wrapping a child CLI over a kernel pseudo-terminal (`ConPTY` on Windows `>= 10.0.17763`, `/dev/ptmx` on Linux/macOS/BSD). When `!isatty(stdout)`, `TERM=dumb`, `BAYAN_ACTIVE=1`, or `CI=true`, Bayan v2 MUST bypass wrapping via direct `exec` and propagate the exact child exit code.

*(See [01_SYSTEM_DESIGN.md](file:///C:/dev/bayan-v2/docs/architecture/01_SYSTEM_DESIGN.md) for C4 Level 1–3 diagrams.)*

---

## 4. Solution Strategy

1. **Static Codegen (`L0`):** `cmd/gen-ucd` compiles pinned UCD `18.0.0` files into deterministic, zero-`init()` `.rodata` tables (`internal/ucd`), packing 5-bit `BidiClass` + 3-bit `JoiningType` into `1 uint8` with an L1-hot `[256]uint8` fast table for `U+0600–06FF` and a deduplicated 2-stage page table for `0x0000–0x10FFFF`.
2. **Logical-First Shaping (`L1`):** `internal/shaper` performs conditional `NFC` + 8-script contextual joining + `Lam+[Mn*]+Alef` ligatures in logical order *before* `internal/bidi` (`UAX #9` `X1–I2` per paragraph, `L1–L4` per wrapped line) and *before* SGR run splitting.
3. **Table-Driven VT500 & Interned Grid (`L2`):** `internal/vt` decodes UTF-8 *before* C1 control dispatch (`0x9C` vs `U+061C`), drives a Paul Williams FSM into `internal/grid` (`Cell <= 24 B` with `unique.Handle[Style]` and `unique.Handle[Hyperlink]`), isolates structured tokens via `internal/isolate` (`LRI…PDI`), sanitizes threats via `internal/security`, and emits `60 Hz` dirty-row diffs via `internal/render`.
4. **Lock-Free 3-Goroutine Supervision (`L3–L4`):** `G1` (host stdin + hotkeys), `G2` (PTY read -> VT -> Grid -> Isolate/BiDi/Shape -> Atomic Host Write), and `G3` (resize debounce + signals + `Context` teardown) share zero mutexes on the hot path.

---

## 5. Building Block View

14 internal packages organized into a strict 5-layer Directed Acyclic Graph (`L0` → `L4`), enforced by `.go-arch-lint.yml`:
- **L0:** `cmd/gen-ucd`
- **L1:** `internal/ucd`, `internal/bidi`, `internal/shaper`, `internal/width`
- **L2:** `internal/grid`, `internal/security`, `internal/isolate`, `internal/vt`, `internal/render`
- **L3:** `internal/pty`, `internal/conpty`, `internal/a11y`
- **L4:** `internal/engine`, `internal/parity`, `cmd/bayan-v2`

*(See [02_PACKAGE_DAG_AND_CONTRACTS.md](file:///C:/dev/bayan-v2/docs/architecture/02_PACKAGE_DAG_AND_CONTRACTS.md) for all 14+ Component Design Cards.)*

---

## 6. Runtime View

- **Steady-State Output:** `G2` reads `32 KiB` into a scratch buffer (pipe hint `64 KiB`), feeds `vt.Parser` (UTF-8-first, 7-bit ESC only), mutates `grid.Screen`, schedules `8 ms` coalesce / `16 ms` frame tick (or `1 s` `DEC 2026` sync watchdog), runs `security.SanitizeLine` → `isolate.PreIsolate` → `shaper.ShapeLogical` → `bidi.ResolveParagraph` / `ReorderVisualLine`, and flushes dirty rows in a single `writeFull`.
- **Interactive Input:** `G1` reads host stdin (`ReadConsoleInputW` 128-record batch on Win32; raw `termios` on Unix) at `< 1 ms` latency, intercepts `Ctrl+Y` (logical clipboard) and `Ctrl+Alt+B/D/F/H`, and forwards all other bytes verbatim.
- **Teardown:** `G3` handles `SIGWINCH`/`WINDOW_BUFFER_SIZE_EVENT` (`20 ms` debounce), `CTRL_CLOSE_EVENT`/`SIGHUP`/`SIGTERM`, and ConPTY 4-step drain + `CancelIoEx` `5 s` watchdog.

*(See [03_CONCURRENCY_AND_LIFECYCLE.md](file:///C:/dev/bayan-v2/docs/architecture/03_CONCURRENCY_AND_LIFECYCLE.md).)*

---

## 7. Deployment and Packaging View

- **6 Cross-OS Targets (`CGO_ENABLED=0`):** `windows/amd64`, `windows/arm64`, `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, plus `GOOS=wasip1 GOARCH=wasm` verification for `L1–L2` pure packages.
- **Windows Safety:** No `-s -w`, UPX, or garble (`C30`); `go-winres` `.syso` manifest/icon; `cosign` + `Syft` SBOM; `Scoop` and `winget` manifests; `install.ps1` uses `[Environment]::SetEnvironmentVariable("Path", ..., "User")` (never `setx`).
- **Windows Terminal Fragment:** Emits `"Cascadia Mono, Courier New"` (`C12`).

---

## 8. Cross-Cutting Concepts

- **Error Handling & Teardown:** `errors.Join` for multi-handle cleanup; `debug.SetCrashOutput` to `0600` user crash log; terminal mode restoration guaranteed via `defer`, `SetConsoleCtrlHandler`, and `recover()`.
- **Accessibility (`--a11y`):** `SPI_GETSCREENREADER` (`0x0046`) + `Narrator.exe`/`nvda.exe` snapshot; `ModeLogical` (zero `U+FE70–FEFF`).
- **Security:** `CVE-2021-42574` EOL override closure, `CWE-150` control stripping, `CWE-427` `NewLazySystemDLL` + `LOAD_LIBRARY_SEARCH_SYSTEM32`, `OSC 52 ?` unconditional drop.

---

## 9. Architectural Decisions

Recorded in [docs/adr/ADR-001.md](file:///C:/dev/bayan-v2/docs/adr/ADR-001.md) through [ADR-006.md](file:///C:/dev/bayan-v2/docs/adr/ADR-006.md), each with a weighted Pugh Matrix (`-1`, `0`, `+1`).

---

## 10. Quality Requirements

All quality requirements are formalized as ATAM 6-Tuples in [01_SYSTEM_DESIGN.md](file:///C:/dev/bayan-v2/docs/architecture/01_SYSTEM_DESIGN.md) and compiled into executable CI gates in `.github/workflows/ci.yml`.

---

## 11. Risks and Technical Debt

| Risk | Mitigation |
|---|---|
| `ConPTY` pre-26100 `ClosePseudoConsole` hang | Concurrent `outRead` drain + `250 ms` grace + `CancelIoEx` `5 s` watchdog (`FMEA` in `03_CONCURRENCY_AND_LIFECYCLE.md`). |
| `Cascadia Mono` missing Forms-B (`FE70–FEFF`) | `"Cascadia Mono, Courier New"` WT Fragment fallback + `bayan doctor` separate base/Forms-A/Forms-B probe (`C12`). |
| `v1` vs `v2` behavioral drift | Strangler Fig `Engine` interface + Differential Parity Harness (`internal/parity`, `05_V1_TO_V2_MIGRATION_AND_PARITY.md`). |
| Defender `Wacatac!ml` false positive | Hard CI ban on `-s -w`, UPX, garble for Windows targets (`C30`, `.goreleaser.yaml`, `.golangci.yml`). |

---

## 12. Glossary

- **IRS:** Isolating Run Sequence (`UAX #9` `X10`).
- **SWAR:** SIMD Within A Register (8-byte `< 0x80` pure-ASCII scan without `unsafe`).
- **PDI/LRI/RLI/FSI:** Pop/Left/Right/First-Strong Directional Isolate (`U+2066–2069`).
- **DEC 2026:** Synchronized Output Mode (`CSI ? 2026 h/l`).
- **DECSLRM / DECSTBM:** Set Left/Right Margins (`CSI ? 69 h` + `CSI Pl ; Pr s`) / Set Top/Bottom Margins (`CSI Pt ; Pb r`).
