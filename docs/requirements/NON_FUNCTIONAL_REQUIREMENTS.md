# Non-Functional Requirements Specification (ISO/IEC 25010:2023)

> **Normative Language:** `SHALL`, `MUST`, `MUST NOT` per RFC 2119.
> **Baseline:** Covers all **9 ISO/IEC 25010:2023** product quality characteristics with numeric pass/fail thresholds and INCOSE verification methods (`Test`, `Demonstration`, `Inspection`, `Analysis`).

---

## 1. Functional Suitability

| ID | Sub-Characteristic | Requirement | Pass/Fail Threshold | Verification Method |
|---|---|---|---|---|
| `NFR-FS-01` | Functional Completeness | `internal/bidi` SHALL pass official Unicode `18.0.0` `BidiTest.txt` and `BidiCharacterTest.txt` (`UTC #189`) without skips. | `100%` of `861,948` vectors pass; `0` skipped vectors | `Test` (`go test -run 'TestUCD|TestUTC189' -count=1 ./internal/bidi`) |
| `NFR-FS-02` | Functional Correctness | `internal/parity` SHALL verify `v2` matches or beats `v1` on every `testdata/torture_100.json` fixture (`T001–T015+`) with chunk-size invariance. | `100%` fixture pass; `0` byte diffs across chunks `[1, 7, 64, 4096]` | `Test` (`go test ./internal/parity`) |
| `NFR-FS-03` | Functional Appropriateness | `VisualToLogical` round-trip (`C11`) SHALL conserve logical characters accounting for `Lam-Alef` `2->1` collapse. | `0` unrecovered characters across `torture_100.json` | `Test` (Differential round-trip oracle) |

---

## 2. Performance Efficiency

| ID | Sub-Characteristic | Requirement | Pass/Fail Threshold | Verification Method |
|---|---|---|---|---|
| `NFR-PE-01` | Time Behavior (ASCII) | Pure-ASCII 80-column row processing in `internal/bidi` / `internal/vt` SHALL meet the hot-path latency and zero-allocation budget (`C26`). | `< 500 ns/row` AND `0 allocs/op` (`testing.AllocsPerRun(100, ...) == 0`) | `Test` & `Analysis` (`go test -bench=BenchmarkASCIIFastPath`) |
| `NFR-PE-02` | Time Behavior (Mixed Frame) | Full `80x24` mixed Arabic/English/SGR frame diff and render SHALL complete within budget. | `< 2.0 ms/frame` (`p99 < 16 ms` input-to-paint) | `Test` (`BenchmarkRender80x24`) |
| `NFR-PE-03` | Time Behavior (Cold Start) | Process cold start (`--version` / `--help` and normal proxy startup) SHALL meet startup latency targets (`C27`). | `< 3.0 ms` (`--version`/`--help`), `< 10.0 ms` cold start | `Demonstration` (`hyperfine --warmup 5`) |
| `NFR-PE-04` | Resource Utilization | `100 MB` streaming flood SHALL stay bounded by the `10,000`-row / `64 MiB` scrollback ring (`C29`) and `64 KiB` pool discard cap (`C25`). | Peak RSS `< 20 MiB` (`100 MB` flood); `0` pooled buffers `> 64 KiB` | `Test` & `Analysis` (`BenchmarkFlood100MB`) |

---

## 3. Compatibility

| ID | Sub-Characteristic | Requirement | Pass/Fail Threshold | Verification Method |
|---|---|---|---|---|
| `NFR-CO-01` | Co-existence | `bayan-v2` SHALL build with `CGO_ENABLED=0` across all 6 OS/arch targets (`windows`/`linux`/`darwin` x `amd64`/`arm64`) plus `wasip1/wasm` for core packages. | `0` build errors across `6` native targets + `1` wasm target | `Test` (`make build-matrix`) |
| `NFR-CO-02` | Interoperability | `internal/vt` SHALL preserve `OSC 8`, `OSC 133`, `DEC 2026`, `Kitty CSI u`, and `SGR` ITU-T T.416 colon subparameters (`38:2::R:G:B`, `4:3`). | `100%` pass on `T001–T015` and `FuzzVTParser` seeds | `Test` (`go test ./internal/vt`) |

---

## 4. Interaction Capability

| ID | Sub-Characteristic | Requirement | Pass/Fail Threshold | Verification Method |
|---|---|---|---|---|
| `NFR-IC-01` | Operability (A11y) | Screen-reader mode (`--a11y`, `BAYAN_A11Y=1`, `SPI_GETSCREENREADER`, `Narrator.exe`, `nvda.exe`) SHALL emit logical UTF-8 readable by assistive technology. | `0` runes in `U+FE70–U+FEFF` under a11y mode | `Test` (`T015`, `TestMSYSPipeAndA11yNarrator`) |
| `NFR-IC-02` | User Error Protection | `bayan doctor` SHALL distinguish base Arabic (`U+0600–U+06FF`) from Forms-B (`U+FE70–U+FEFF`) (`C12`) and recommend `"Cascadia Mono, Courier New"`. | `100%` detection of Forms-B gap on Cascadia Mono | `Test` (`TestDoctorCascadia`) |
| `NFR-IC-03` | Responsiveness | Interactive keystroke echo (`Ctrl+C`, `Ctrl+Y`, `\n`, `CSI 6n`) SHALL flush within the patient prompt coalescing window (`C19`). | `<= 10 ms` prompt flush; `0` `Ctrl+Y` suspends on macOS/BSD (`VDSUSP=0xff`) | `Test` (`synctest` + `TestUnixVDSUSP`) |

---

## 5. Reliability

| ID | Sub-Characteristic | Requirement | Pass/Fail Threshold | Verification Method |
|---|---|---|---|---|
| `NFR-RE-01` | Availability & Fault Tolerance | `internal/vt`, `internal/bidi`, and `internal/shaper` SHALL NOT panic, hang, or OOM on arbitrary malformed byte streams. | `0` panics/crashes across `4` fuzz targets (`30 s` each = `120 s` total) | `Test` (`go test -fuzz=... -fuzztime=30s`) |
| `NFR-RE-02` | Recoverability | `DEC 2026` sync mode SHALL recover automatically via the `1 s` watchdog (`C18`) or resize reset; ConPTY teardown SHALL recover via `CancelIoEx` + `5 s` watchdog. | `100%` recovery within `1.0 s` (`DEC 2026`) and `5.0 s` (`ConPTY`) | `Test` (`GOEXPERIMENT=synctest`, `goleak`) |
| `NFR-RE-03` | Concurrency Determinism | All packages SHALL pass race, test-order shuffle, and goroutine-leak checks. | `0` data races, `0` order-dependent failures, `0` leaked goroutines | `Test` (`go test -race -shuffle=on -vet=all -count=1 ./...`) |

---

## 6. Security

| ID | Sub-Characteristic | Requirement | Pass/Fail Threshold | Verification Method |
|---|---|---|---|---|
| `NFR-SE-01` | Confidentiality | `internal/security` SHALL unconditionally block `OSC 52 ; c ; ?` and `CSI 21 t` readbacks (`C15`), and `bayan doctor --json` SHALL never dump `os.Environ()`. | `0` leaked readback payloads; `0` secret env keys in `doctor --json` | `Test` (`T001`, `TestDoctorEnvAllowlist`) |
| `NFR-SE-02` | Integrity | `internal/security` SHALL neutralize Trojan Source (`CVE-2021-42574`) unbalanced `RLO`/`LRO` at EOL and strip `U+E0000–U+E007F` tag smuggling. | `0` unbalanced `RLO`/`LRO` across newlines; `0` `U+E0000–U+E007F` output runes | `Test` (`T003`, `T004`) |
| `NFR-SE-03` | Supply Chain & Dependency Hygiene | Core packages SHALL have `0` third-party dependencies, `0` `net/http` imports, and `0` known vulnerabilities. | `0` external deps in `go.mod`; `0` `govulncheck` findings; SLSA L3 + `cosign` | `Inspection` & `Test` (`govulncheck ./...`, `go list -deps ./...`) |

---

## 7. Maintainability

| ID | Sub-Characteristic | Requirement | Pass/Fail Threshold | Verification Method |
|---|---|---|---|---|
| `NFR-MA-01` | Modularity | Package imports SHALL strictly obey the acyclic DAG enforced by `.go-arch-lint.yml`. | `0` DAG cycle or layer violations | `Inspection` (`go-arch-lint check`) |
| `NFR-MA-02` | Testability | `internal/bidi` and `internal/shaper` SHALL achieve `>= 90%` branch coverage, and the repository overall SHALL achieve `>= 80%` statement coverage (`C28`). | `>= 90%` branch (`bidi`/`shaper`); `>= 80%` statement (repo-wide) | `Analysis` (`go test -coverprofile`) |
| `NFR-MA-03` | Analyzability | All code SHALL pass `golangci-lint` (`forbidigo`, `depguard`, `govet`/`fieldalignment`) and `go generate ./... && git diff --exit-code`. | `0` lint warnings; `0` dirty codegen diffs | `Inspection` (`golangci-lint run`, `make codegen`) |

---

## 8. Flexibility

| ID | Sub-Characteristic | Requirement | Pass/Fail Threshold | Verification Method |
|---|---|---|---|---|
| `NFR-FL-01` | Adaptability | `internal/engine.Engine` SHALL allow swapping `v1` and `v2` backends behind a single interface (`Run(ctx, cfg)`), and `internal/conpty`/`internal/pty` SHALL share a `Session` port. | `100%` of `internal/vt`/`render`/`engine` tests runnable over `net.Pipe`/channel `Session` | `Inspection` & `Test` |
| `NFR-FL-02` | Scalability / Configurability | `maxCombining` (`C09`, default `16`) and `U+00AD` width (`C08`, default `1`) SHALL be configurable without recompiling UCD tables. | `100%` pass at `cap` and `cap+1` boundary tests | `Test` (`TestCombiningCapConfig`, `TestSoftHyphenOverride`) |

---

## 9. Safety

| ID | Sub-Characteristic | Requirement | Pass/Fail Threshold | Verification Method |
|---|---|---|---|---|
| `NFR-SA-01` | Operational Safety (Process Containment) | Windows child processes SHALL be contained via `CREATE_SUSPENDED` + `KILL_ON_JOB_CLOSE` (`C32`) while interactive shells use `BREAKAWAY_OK` so detached dev servers are never killed. | `0` orphaned CI child processes; `0` killed detached dev servers | `Test` (`TestConPTYSuspendedJobObject`, `TestBreakawayInteractiveShell`) |
| `NFR-SA-02` | Operational Safety (Binary Reputation) | Windows release binaries SHALL NOT use `-s -w`, UPX, or garble (`C30`) and SHALL embed `go-winres` `.syso` metadata + `cosign` + SLSA L3 provenance. | `0` banned Windows build flags in `.goreleaser.yaml` | `Inspection` (C30 YAML CI gate) |
| `NFR-SA-03` | Operational Safety (Installer Integrity) | `install.ps1` SHALL verify SHA256 against `checksums.txt` before extraction and SHALL NOT use `setx` (`1,024`-char `PATH` truncation hazard). | `0` `setx` occurrences; `100%` SHA256 verification before copy | `Inspection` & `Test` |
