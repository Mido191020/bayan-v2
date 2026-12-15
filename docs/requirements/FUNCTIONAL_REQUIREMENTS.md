# Functional Requirements Specification (EARS + INCOSE RTM)

> **Normative Language:** `SHALL`, `MUST`, `MUST NOT` per RFC 2119.
> **Syntax Rule:** Every functional requirement uses one of the five **EARS** patterns (Ubiquitous, Event-driven, State-driven `WHILE`, Optional `WHERE`, Unwanted `IF…THEN`) with **strictly one `SHALL` per ID** (zero compound clauses mixing behavior, latency, or implementation). Every `WHILE` and `WHERE` requirement specifies **dual test conditions** (active + inactive).

---

## 1. Unicode, BiDi & Shaping Requirements (`FR-01`..`FR-08`)

- **FR-01 [Ubiquitous]:** The `internal/ucd` code generator SHALL emit deterministic Unicode `18.0.0` lookup tables for `Bidi_Class`, `Bidi_Paired_Bracket`, `Bidi_Mirroring_Glyph`, `ArabicShaping`, `DerivedJoiningType`, `East_Asian_Width`, and `Grapheme_Cluster_Break`.
- **FR-02 [Event-driven]:** WHEN logical text enters the BiDi pipeline, the `internal/bidi` engine SHALL normalize input with `NFC` before computing paragraph embedding levels and visual runs under UAX #9 (`UTC #189`).
- **FR-03 [State-driven]:** WHILE `bayan` is processing a line whose UTF-8 bytes are all `< 0x80` without explicit BiDi controls, the `internal/bidi` engine SHALL bypass UAX #9 reordering and emit the line unchanged.
  - **Dual Test (Active):** Pure-ASCII line (`< 0x80`) takes the SWAR fast-path with `0` UAX #9 allocations.
  - **Dual Test (Inactive):** Line containing Arabic-Indic digits (`U+0661-U+0662`) or any byte `>= 0x80` enters full UAX #9 resolution (`UTC #189`).
- **FR-04 [Event-driven]:** WHEN a BiDi run contains Arabic letters, the `internal/shaper` engine SHALL map each letter to its positional Presentation Form-B glyph (`U+FE70-U+FEFF`) using `DerivedJoiningType` (`C03`, `C04`, `C07`, `C10`) and collapse `Lam-Alef` pairs (`U+0644` + `U+0622`/`U+0623`/`U+0625`/`U+0627`).
- **FR-05 [Unwanted Behavior]:** IF an Arabic-script letter lacks a Presentation Form-B codepoint (including `0750-077F`, Ext-A/B/C, Kurdish `U+06CE`/`U+06B5`, Jawi `U+06AC`/`U+06BD`, or SMP `U+1EE00`), THEN the `internal/shaper` engine SHALL pass the base codepoint through verbatim without emitting `?`, `U+FFFD`, or `0x0000`.
- **FR-06 [Unwanted Behavior]:** IF a base character is followed by more than `maxCombining` combining marks (default `16`, `C09`), THEN the `internal/shaper` engine SHALL drop excess combining marks above the cap.
- **FR-07 [Event-driven]:** WHEN reversing a visual run, the `internal/bidi` engine SHALL reverse by `UAX #29` grapheme clusters rather than individual `rune` values.
- **FR-08 [Event-driven]:** WHEN computing terminal cell widths, the `internal/width` module SHALL classify `U+06E5`/`U+06E6` (`Lm`) and `U+06DD`/`U+0600-U+0605` (`AN`) and BMP/Plane-15 PUA (`C13`) as width `1`, and classify `Mn`, `ZWNJ` (`U+200C`), `ZWJ` (`U+200D`), and `U+0000` as width `0`.

---

## 2. VT500, Grid, Isolation & Rendering Requirements (`FR-09`..`FR-16`)

- **FR-09 [Event-driven]:** WHEN a multi-byte UTF-8 sequence arrives at the VT stream boundary, the `internal/vt` parser SHALL complete UTF-8 decoding before checking for control dispatch so `0xD8 0x9C` (`U+061C`) never triggers C1 `ST` (`0x9C`).
- **FR-10 [Unwanted Behavior]:** IF a `CSI` sequence exceeds `16` parameters (`32` for `SGR` chains, `C23`) or `2` intermediates or a parameter exceeds `65535`, THEN the `internal/vt` parser SHALL saturate parameter values at `65535` and discard excess parameters while consuming bytes until the final byte.
- **FR-11 [State-driven]:** WHILE `DEC 2026` synchronized output mode is active, the `internal/vt` and `internal/render` pipeline SHALL buffer frame updates until `CSI ? 2026 l`, a resize event, or the `1 s` watchdog deadline (`C18`) expires.
  - **Dual Test (Active):** Under `CSI ? 2026 h`, partial writes are held until `CSI ? 2026 l` or the `1 s` `synctest` watchdog fires.
  - **Dual Test (Inactive):** With `DEC 2026` inactive, writes flush on the normal `16 ms` frame tick / `4-10 ms` prompt flush (`C19`).
- **FR-12 [Event-driven]:** WHEN box-drawing barriers (`U+2500-U+257F`), `│`, `║`, or `TAB` (`0x09`) appear on a terminal row, the `internal/isolate` module SHALL partition the row into independent BiDi segments across those barriers (`C21`).
- **FR-13 [Event-driven]:** WHEN URLs, POSIX/Windows file paths, CLI flags (`--flag`), or inline code spans appear inside an RTL paragraph, the `internal/isolate` module SHALL wrap each token in `LRI`/`PDI` (`U+2066`/`U+2069`) isolates.
- **FR-14 [State-driven]:** WHILE the child process is in alternate screen mode (`CSI ? 1049 h`), the `internal/engine` router SHALL bypass BiDi/shaping by default unless the active child or profile matches the AI-TUI allowlist (`claude`, `codex`, `gemini`) or `--tui` (`C31`).
  - **Dual Test (Active):** In `1049h` for an unknown TUI (e.g., `vim`/`htop`), `engine` passes bytes through unshaped.
  - **Dual Test (Inactive):** In `1049h` with `--tui` or `claude`/`codex`/`gemini`, `engine` keeps BiDi/shaping active; upon `1049l`, normal primary-screen processing resumes.
- **FR-15 [Event-driven]:** WHEN `internal/grid` renders a dirty row, the `internal/render` diff engine SHALL emit minimal VT cursor-positioning and SGR delta sequences in a single `outBuf` write per frame.
- **FR-16 [Unwanted Behavior]:** IF a scrollback row is evicted from `internal/grid` while a saved cursor or wrap state references it (`GHSA-w9q4-5jvv-mcv4`), THEN `internal/grid` SHALL clamp/reset the affected cursor state without dereferencing stale row storage.

---

## 3. Security, OS Supervision, Accessibility & Parity Requirements (`FR-17`..`FR-24`)

- **FR-17 [Unwanted Behavior]:** IF child output contains `OSC 52 ; c ; ?` clipboard-read queries (`C15`) or `CSI 21 t` title-readback queries, THEN the `internal/security` filter SHALL drop the sequence unconditionally.
- **FR-18 [Unwanted Behavior]:** IF child output contains Unicode tag characters (`U+E0000-U+E007F`), `ENQ` (`0x05`), or unbalanced `RLO`/`LRO` (`U+202E`/`U+202D`) overrides before a newline, THEN the `internal/security` filter SHALL strip the tags/`ENQ` and append `PDF` (`U+202C`) at end-of-line.
- **FR-19 [Optional Feature]:** WHERE `--strict-security` is enabled, the `internal/security` filter SHALL block child-initiated `OSC 52` clipboard writes in addition to `OSC 52` reads (`C16`).
  - **Dual Test (Active):** With `--strict-security=true`, child `OSC 52 ; c ; <base64>` is dropped.
  - **Dual Test (Inactive):** With `--strict-security=false` (default), child `OSC 52` writes pass through while `OSC 52 ?` reads remain blocked.
- **FR-20 [State-driven]:** WHILE a screen reader is active (`--a11y`, `BAYAN_A11Y=1`, `SPI_GETSCREENREADER`, `Narrator.exe`, or `nvda.exe`), the `internal/a11y` and `internal/engine` pipeline SHALL pass logical UTF-8 through with zero `U+FE70-U+FEFF` Presentation Forms.
  - **Dual Test (Active):** With `--a11y` or `BAYAN_A11Y=1` or screen-reader detection active, output contains `0` runes in `U+FE70-U+FEFF` and matches logical UTF-8.
  - **Dual Test (Inactive):** With screen-reader detection inactive, normal visual shaping and BiDi reordering apply.
- **FR-21 [Event-driven]:** WHEN spawning a child process on Windows via `internal/conpty`, `bayan` SHALL create the child `CREATE_SUSPENDED`, assign it to a `KILL_ON_JOB_CLOSE` Job Object (`C32`), and call `ResumeThread`.
- **FR-22 [Event-driven]:** WHEN tearing down a Windows ConPTY session, `internal/conpty` SHALL drain `outRead` concurrently to EOF, issue `CancelIoEx` with a `5 s` watchdog, and then call `ClosePseudoConsole`.
- **FR-23 [Event-driven]:** WHEN configuring a Unix PTY on macOS or BSD, `internal/pty` SHALL apply `termios` changes with `TCSADRAIN`, set `IUTF8` and `O_NONBLOCK`, and clear `VDSUSP` (`0x19`) so `Ctrl+Y` does not suspend `bayan`.
- **FR-24 [Event-driven]:** WHEN `bayan doctor` inspects the host terminal font, it SHALL report base Arabic (`U+0600-U+06FF`) coverage separately from Presentation Forms-B (`U+FE70-U+FEFF`) coverage (`C12`).

---

## 4. INCOSE Requirements Traceability Matrix (`RTM`)

| FR-ID | Component | ADR | Verification Method | Oracle / Test ID |
|---|---|---|---|---|
| `FR-01` | `internal/ucd` | `ADR-002` | Inspection & Test | `go generate ./... && git diff --exit-code` |
| `FR-02` | `internal/bidi` | `ADR-002` | Test | `TestUCD`, `TestUTC189` (`861,948` vectors) |
| `FR-03` | `internal/bidi` | `ADR-002` | Test & Analysis | `BenchmarkASCIIFastPath`, `TestUTC189` |
| `FR-04` | `internal/shaper` | `ADR-002` | Test | `T010`, `TestShaperFormsB`, `FuzzShaper` |
| `FR-05` | `internal/shaper` | `ADR-002` | Test | `T014` (`pass_through_unshaped_ext_smp`) |
| `FR-06` | `internal/shaper` | `ADR-002` | Test | `T003` (`strip_tags_e0000_cap_combining_16`) |
| `FR-07` | `internal/bidi` | `ADR-002` | Test | `T007` (`grapheme_reverse_preserve_flag_and_marks`) |
| `FR-08` | `internal/width` | `ADR-002` | Test | `T008`, `TestWidthUCD18` |
| `FR-09` | `internal/vt` | `ADR-005` | Test | `T011` (`vt_utf8_before_c1_alm`), `FuzzVTParser/c1_alm` |
| `FR-10` | `internal/vt` | `ADR-005` | Test | `FuzzVTParser/csi_overflow`, `TestVTCSIClamp` |
| `FR-11` | `internal/vt`, `internal/render` | `ADR-005` | Test (`synctest`) | `T012`, `TestSyncWatchdog1s` |
| `FR-12` | `internal/isolate` | `ADR-003` | Test | `T009`, `TestBarrierPartition` |
| `FR-13` | `internal/isolate` | `ADR-003` | Test | `T006`, `TestIsolateURLPathFlag` |
| `FR-14` | `internal/engine` | `ADR-004` | Test | `TestAltScreen3TierRouting` |
| `FR-15` | `internal/render` | `ADR-005` | Test & Analysis | `TestRenderSingleOutBuf`, `BenchmarkRender80x24` |
| `FR-16` | `internal/grid` | `ADR-005` | Test | `TestGridEvictedCursorIsolation` |
| `FR-17` | `internal/security` | `ADR-005` | Test | `T001` (`drop_osc52_read_enq_csi21t`) |
| `FR-18` | `internal/security` | `ADR-005` | Test | `T003`, `T004` (`close_unbalanced_rlo_at_eol`) |
| `FR-19` | `internal/security` | `ADR-005` | Test | `TestOSC52StrictSecurityDual` |
| `FR-20` | `internal/a11y`, `internal/engine` | `ADR-003` | Test & Demonstration | `T015` (`a11y_zero_presentation_forms`) |
| `FR-21` | `internal/conpty` | `ADR-006` | Test | `TestConPTYSuspendedJobObject` |
| `FR-22` | `internal/conpty` | `ADR-005` | Test | `TestConPTYDrainCancelIoExTeardown` |
| `FR-23` | `internal/pty` | `ADR-005` | Test | `TestUnixVDSUSP` |
| `FR-24` | `cmd/bayan-v2` (`doctor`) | `ADR-006` | Test & Demonstration | `TestDoctorCascadia` |
