> **Precedence Rule:** When this specification and existing repository code disagree, follow the conventions in the existing repository code and report each inconsistency.

# 02 — Canonical Test, Fuzz & CI Gates (Unified, UCD `18.0.0`)

Merged from `03_TEST_AND_FUZZ.md`, `03_TEST_AND_FUZZ_fixed.md`, `03_TEST_AND_FUZZ_v2.md`, and `docs_bayan/03_TEST_AND_FUZZ.md`, with `C01–C32` and the 4 locked resolutions applied (`U+FDFD`=`AL`, Zalgo cap=`16`, UCD=`18.0.0`, ASCII `< 500 ns/row` & `0 allocs/op`).

## 1. Top 30 Lethal Edge Cases (by Package)

### `internal/bidi` (6)
- **B1** `dir=rtl`, `\u0661\u002D\u0662` (`١-٢`, zero `R`/`AL`) → visual `\u0662\u002D\u0661`. `ES` does not bind `AN` (`W4`), falls to `ON` (`W6`); proves `ContainsArabic` fast-path is illegal (`UTC #189 L2/26-235`). `[Enforce: T]`
- **B2** `dir=rtl`, `$۱۲۳` (`\u0024\u06F1\u06F2\u06F3`) → `$۱۲۳` (`EN` triggers `W5`); `$١٢٣` (`\u0024\u0661\u0662\u0663`) → `١٢٣$` (`AN` does not). `[Enforce: T]`
- **B3** `dir=rtl`, `\u061C2026-12-15` → `15-12-2026` (`ALM` `AL` → `W2` `EN→AN`); `\u200F2026-12-15` → `2026-12-15` (`RLM` `R`). Both stay `2026-12-15` under `LRI…PDI`. `[Enforce: T]`
- **B4** `126×\u2067 + 126×\u2069` and `130×\u202B + \u2069` → no panic, stack `[127]`, separate `overflow_isolate_count`/`overflow_embedding_count`. `[Enforce: T,F]`
- **B5** `64×\uFD3F + مرحبا + 64×\uFD3E` → `N0` stack caps at `63`, pairs `(FD3F, FD3E)`, **no L4 mirroring** (`Bidi_Mirrored=No`). `[Enforce: T,F]`
- **B6** Arabic paragraph, `cols=40`, English word + trailing spaces straddling wrap → `X1–I2` per paragraph, `L1–L4` per visual row. `[Enforce: T (golden)]`

### `internal/shaper` (6)
- **S1** `\u0644\u064E\u0623` (`لَأ`) → `\uFEF7\u064E` (`1` cell, mark `0`), logical `3` runes; `LamAlefPadTable` pads `+1` space in `│`-tables. `[Enforce: T (golden)]`
- **S2** `VisualToLogical("\u0648\uFEFB")` → `\u0648\u0644\u0627` (`ولا`), never `\u0648\u0627\u0644` (`وال`); `U+FDFD`/`U+FDFA` never decomposed. `[Enforce: T]`
- **S3** `\u0628\u06CC` → `\uFE91\uFBFD` (`U+06CC` uses `FBFC–FBFF`, never `FEEF`/`FEF2`). `[Enforce: T]`
- **S4** `\u0645\u06CC\u200C\u062E` (`ZWNJ`=`U`, `0` width); `\u0628\u200D` (`ZWJ`=`C`); `\u0628\u0640\u064A` (`U+0640`=`C`, width `1`). `[Enforce: T]`
- **S5** `U+06E5`/`06E6`=`Lm` width `1`; `U+06E7`/`06E8`=`Mn` width `0`; `U+06DD`/`U+0600–0605`=`AN` width `1`; `U+FDFD`=`AL` width `1` (`FlagWideAnomaly`); `U+FDFC`/`060B`=`AL`. `[Enforce: T]`
- **S6** `U+06CE`, `06B5`, `06AC`, `06BD`, `08A0`, `10EC0`, `1EE00` → byte-identical passthrough (zero `?`, `U+FFFD`, `0x0000`). `[Enforce: T,F]`

### `internal/vt` (6)
- **V1** `\x1b]8;;u\x07\xd8\x9c\xd9\x9c\xda\x9c\xdb\x9c\x1b]8;;\x07` → link stays open (`0x9C` is UTF-8 continuation, not 8-bit `C1` `ST`). `[Enforce: T,F]`
- **V2** `\x1b[2147483648;99999999H` + 17-param CSI → saturate `65535`, `<=16` params (`32` SGR), `<=2` intermediates; colon SGR `38:2::255:85:85m`, `4:3m` intact. `[Enforce: T,F]`
- **V3** `\u0628\x1b[999999999b` (`REP`) → clamp to viewport, re-shape connected `ببب…`. `[Enforce: T,F]`
- **V4** `\x1b[?69h\x1b[5;20s` = `DECSLRM`; `\x1b[5;20r` = `DECSTBM` + cursor home. `[Enforce: T (vttest)]`
- **V5** 80 printables in 80-col grid → `pendingWrap=true`, no phantom blank line; `BCE` on `EL`/`ED`/`ECH`; half-wide overwrite clears orphan. `[Enforce: T (invariant)]`
- **V6** `\x1b[?2026h` + exit → `1 s` watchdog flush (`synctest`); `\x1b[!p` (`DECSTR`) vs `\x1bc` (`RIS`). `[Enforce: T (synctest)]`

### `internal/conpty` (7)
- **C1** Child exit + stopped reader → `ClosePseudoConsole` + concurrent drain + `CancelIoEx` (`5 s` watchdog, `995`/`109` clean). `[Enforce: T (windows CI)]`
- **C2** `dwFlags=0` → no `CSI 6n` startup hang. `[Enforce: T]`
- **C3** `cmd /c exit 259` → returns `259` (`WaitForSingleObject` before `GetExitCodeProcess`, drain to EOF). `[Enforce: T]`
- **C4** `120×30` → `COORD` `uintptr(rows<<16|cols)`, `0×0` clamped. `[Enforce: T]`
- **C5** Grandchild spawn → `CREATE_SUSPENDED` → `AssignProcessToJobObject(KILL_ON_JOB_CLOSE)` → `ResumeThread`. `[Enforce: T]`
- **C6** `bInheritHandle=FALSE` on parent pipe ends + close child ends post-spawn. `[Enforce: T]`
- **C7** `claude.cmd` with `&`, quotes, trailing `\` → `SysProcAttr.CmdLine` `2N`-backslash quoting. `[Enforce: T]`

### `internal/pty` (5)
- **P1** Linux `EIO` (`errno 5`) → `io.EOF`; `n>0` before `err`; parent slave FD closed post-`Start()`; `<100 ms` exit. `[Enforce: T]`
- **P2** `IXON` cleared; `IUTF8` on slave; `TCSADRAIN`; macOS/BSD `VDSUSP` (`Ctrl+Y`) cleared. `[Enforce: T]`
- **P3** `TIOCGWINSZ` `0×0`→`80×24`; `Xpixel`/`Ypixel` forwarded; `EINTR` retried. `[Enforce: T]`
- **P4** `Pdeathsig: SIGTERM`; `SIGTSTP`/`SIGCONT` termios restore; `SIGHUP`→`129`. `[Enforce: T]`
- **P5** `O_NONBLOCK` before `os.NewFile` → `SetReadDeadline` honored, `0` goroutine leaks. `[Enforce: T (goleak)]`

## 2. `testdata/torture_100.json` Schema + 15 Seed Fixtures (`T001–T015`)
- **Schema:** `id`, `pkg` (`bidi|shaper|vt|conpty|pty|e2e`), `rounds` (int array), `in` (**Go/JSON-escaped `\uXXXX` only**, never raw RTL), `chunk` (default `[1,7,64,4096]`), `cols`/`rows` (default `80×24`, also `45` & `120`), `mode` (`visual|logical|a11y|raw`), `want_logical`, `want_visual`, `assert`.
- **15 Seed Fixtures (`T001–T015`):** `T001` (`OSC 52 ?` drop), `T002` (`OSC 0/2` `CWE-150` strip), `T003` (`U+E0000–E007F` strip), `T004` (`RLO` `CVE-2021-42574` EOL close), `T005` (`DCS tmux;` doubled `ESC`), `T006` (multi-line ```` ```go ```` fence at 1-byte chunks), `T007` (`│` table border alignment at 45 cols), `T008` (`<<<<<<<` conflict markers), `T009` (`api-1 | مرحبا`), `T010` (cross-SGR Arabic shaping), `T011` (`🇪🇬`, `👩‍💻`, `👋🏽` atomic width 2), `T012` (`NBSP`/`NNBSP` `CS` width 1), `T013` (`U+1EE00` `AL` SMP), `T014` (URL + Windows path + `--flag` + ISO date `LRI..PDI`), `T015` (`ESC ( 0 lqqqk` G0 box-drawing).

## 3. 10 Fuzz Seeds (`testdata/fuzz/<Target>/<name>`, `go test fuzz v1`)
1. `FuzzVTParser/c1_alm` (`\x1b]8;;u\x07\xd8\x9c\xd9\x9c\xda\x9c\xdb\x9c\x1b]8;;\x07`)
2. `FuzzVTParser/csi_overflow` (`\x1b[2147483648;99999999;...;17H`)
3. `FuzzVTParser/colon_sgr` (`\x1b[38:2::255:85:85m\x1b[4:3m\x1b[58;2;1;2;3m\u0645\x1b[m\x1b[;31m`)
4. `FuzzVTParser/rep_bomb` (`\u0628\x1b[999999999b`)
5. `FuzzVTParser/apc_unterminated` (`\x1b_Gf=100,a=T;` + 1 MiB + `\x18`)
6. `FuzzBidi/isolate_overflow` (`\u2067\u202b\u2068\u2069\u202c\u2069`)
7. `FuzzBidi/bracket_cap` (`\uFD3F\uFD3F(\u0645)\uFD3E\uFD3E`)
8. `FuzzShaper/lam_marks_alef` (`\u0644\u0651\u064e\u0650\u0623` + Zalgo cap+1)
9. `FuzzShaper/join_and_cluster` (`\u0645\u06cc\u200c\u0628\u200d\u0640\ud83d\udc69\u200d\ud83d\udcbb\u26a0\ufe0f\ud83c\uddea\ud83c\uddec`)
10. `FuzzPipeline/utf8_split` (`\ud83d\udc69\u200d\ud83d\udcbb\u0645` 1-byte chunks + `\xd8\xff`)

## 4. Exact CI Verification Gates (UCD `18.0.0`)
1. **UCD Conformance:** `go test -run 'TestUCD|TestUTC189|TestGeneratedTablesSanity' ./internal/ucd ./internal/bidi` — **100%** on `BidiTest.txt` (770,241) + `BidiCharacterTest.txt` (91,707) = **861,948 vectors** + `UTC #189 C1–C3/J1–J2`.
2. **Race, Shuffle, Vet, Coverage & Leaks:** `go test -race -shuffle=on -vet=all -coverprofile=cov.out ./...` (`>=80%` repo-wide, `>=90%` branch on `bidi`/`shaper`) + `goleak.VerifyTestMain(m)`.
3. **Deterministic Timers & Chaos:** `GOEXPERIMENT=synctest go test -tags goexperiment.synctest ./internal/vt ./internal/render` (`1 s` watchdog, `16 ms` coalescer, `5 s` teardown); `TestChunkInvariance` (`1/7/64/4096 B`); `TestA11yZeroPresentationForms` (`0` `U+FE70–FEFF`).
4. **Zero-Alloc & Latency Budgets:** `testing.AllocsPerRun(100, ...) == 0` (ASCII fast-path & `<=16`-run BiDi); ASCII `< 500 ns/row`; `80×24` mixed Arabic frame `< 2 ms`; cold start `< 10 ms` (`hyperfine`); `100 MB` flood RSS `< 30 MiB`; `benchstat -count=10` (`p < 0.05`).
5. **Fuzz & Table Drift:** `go test -fuzz=... -fuzztime=30s` on `FuzzVTParser`, `FuzzBidi`, `FuzzShaper`, `FuzzPreIsolate`; `go generate ./... && git diff --exit-code`.
6. **Lint, Security & Cross-OS:** `govulncheck ./...`, `golangci-lint` (`forbidigo`/`depguard`), `go mod tidy -diff`, `CGO_ENABLED=0` 6-target + `wasip1/wasm` build, `windows-latest` ConPTY E2E.
