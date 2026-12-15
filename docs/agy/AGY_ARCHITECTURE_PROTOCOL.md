# Bayan v2 — System Design, Architecture & Infrastructure Protocol for AGY

This document is both the **drop-in kickoff prompt** and the **binding engineering standard** for AGY / `bayan-builder` during **Phase 1 (System Design, Requirements, Software Architecture & Infrastructure Only)**. It pairs directly with `AGY_REQUIREMENTS_AND_INFRA_SPEC.md` and eliminates vague prose by locking every decision to formal standards, byte-exact memory math, failure-mode tables, external test oracles, and executable CI fitness functions.

## 1. Drop-In Kickoff Prompt for AGY

Paste the block below directly into AGY / `bayan-builder` to launch Phase 1:

```text
You are acting as a Principal Systems Architect executing **Phase 1 ONLY (Requirements, System Design, Software Architecture & Engineering Infrastructure)** for **Bayan v2** in a brand-new, completely isolated repository.

### Hard Isolation & Code Freeze Rules
1. Do **NOT** clone, fork, open, or modify `Mido191020/bayan`.
2. Create a brand-new folder and fresh git repository at `C:\dev\bayan-v2` (`git init -b main`).
3. Make ONE initial bootstrap commit on `main` (`README.md`, MIT `LICENSE`, `.gitignore`), then immediately run `git checkout -b feat/m0-architecture-and-infra`. **NEVER** commit, merge, or push directly on `main`.
4. **HARD CODE FREEZE:** Do **NOT** write any production Go engine implementation (`internal/bidi`, `internal/shaper`, `internal/vt`, `internal/grid`, `internal/render`, `internal/conpty`, `internal/pty`, or `cmd/bayan-v2`). Produce ONLY requirements, architecture documents, ADRs, formal contracts, runnable CI/lint/release infrastructure, and test oracle fixtures, then STOP for human review.

### Step 0 — Extract ONLY the 6 Canonical Spec Files
Copy ONLY these 6 files from `C:\dev\handlingByan` into `C:\dev\bayan-v2\specs\`:
1. `C:\dev\handlingByan\docs_bayan\BAYAN_CONFLICT_LEDGER.md`
2. `C:\dev\handlingByan\milestones\01_TRAPS_AND_BANS_CANONICAL.md`
3. `C:\dev\handlingByan\milestones\02_TEST_AND_FUZZ_CANONICAL.md`
4. `C:\dev\handlingByan\04_SPEC_BIDI_SHAPER_WIDTH.md`
5. `C:\dev\handlingByan\05_SPEC_VT_GRID_RENDER_ISOLATE.md`
6. `C:\dev\handlingByan\06_SPEC_CONPTY_PTY_A11Y.md`

STRICTLY DO NOT READ `v3 (1).md`, `extracted\knowledge\`, `extracted\_chunks\`, `DEEP_DIG_v2_v3_ADDITIONS.md`, `bayan_specs_v1.zip`, `specs_ps\`, or any `*.ps1` script.

### Execution Protocol
Follow `AGY_ARCHITECTURE_PROTOCOL.md` AND `AGY_REQUIREMENTS_AND_INFRA_SPEC.md` strictly. Apply the 4 locked resolutions (`U+FDFD=AL`, `maxCombining=16`, `UCD=18.0.0`, ban `-s -w` / UPX on Windows) over any older spec wording. Run the Section 7 Self-Audit Rejection Rubric on every file you write, commit cleanly on `feat/m0-architecture-and-infra`, generate `docs/architecture/REVIEW_CHECKLIST.md`, and **STOP** for human sign-off.
```

## 2. How You Must Think (8-Step Principal Architect Reasoning Loop)

Before writing any document or diagram, execute this reasoning sequence internally for every subsystem:

1. **Invert From Production Failure Modes First:** Start from what kills a terminal proxy in the wild (ConPTY `ClosePseudoConsole` deadlocks, `ConDrv.sys` IOCTL redraw storms, `0x9C` vs `U+061C` byte collisions, `100 MB/s` flood OOM, `Wacatac!ml` Defender false positives, `p99` input stalls, Ghostty `GHSA-w9q4-5jvv-mcv4` evicted-cursor corruption, screen-reader backwards Arabic).
2. **Enforce Explicit Precedence:** Resolve any disagreement strictly in this order:
   `Locked Baseline Resolutions (4 locks) > BAYAN_CONFLICT_LEDGER.md (C01–C32) > 01_TRAPS_AND_BANS_CANONICAL.md > 04–06_SPEC > Generic Best Practice`.
3. **Separate Requirements From Design (`EARS` + `ISO/IEC 25010:2023`):** Never pack functional behavior, performance thresholds, and implementation choices into one sentence. Write atomic EARS FRs (`1 SHALL per ID`) and ISO/IEC 25010:2023 NFRs (all 9 characteristics including **Safety**), mapped to INCOSE verification methods (`Test`, `Demonstration`, `Inspection`, `Analysis`).
4. **Define Boundaries & Non-Goals Before Internals:** Every component MUST declare what it refuses to own (e.g., Layer A non-goals under Option E: native mouse-drag logical selection, `PSReadLine` in-place cursor math, Nastaliq).
5. **Prove Mechanical Sympathy With Byte Math:** Calculate exact Go `struct` field sizes, alignment padding, and **pointer-first ordering** (Go's GC stops scanning a struct after its last pointer field, cutting GC scan cost by 20–30%). Use `unique.Handle[T]` (`8 B` pointer, `~0.45 ns` equality via runtime weak pointers), pool `*[]byte` (never `[]byte` values) in `sync.Pool` to avoid 24-byte slice-header boxing, and ban `interface{}` boxing on hot paths.
6. **Design State Machines & Deterministic Time Properly:** Encode Paul Williams' VT500 FSM as a dense lookup table (`table[state<<8 | byte] = (action<<4) | nextState`) decoded **after** UTF-8, stream `DCS`/`APC`/`OSC 1337` in bulk chunks pinned to per-byte differential tests (Rio/Ghostty discipline), and inject in-memory `net.Pipe`/channel-backed `Session` ports into `vt`/`render`/`engine` because real PTY/file I/O is **not** durably blocking inside Go `testing/synctest` bubbles (and always follow `time.Sleep` with `synctest.Wait()`).
7. **Eliminate AI Tautology Oracles:** Never treat AI-authored example unit tests as ground truth. Anchor every subsystem to external oracles: official UCD `18.0.0` (`861,948` vectors), Differential Testing (`v1` binary vs `v2` engine), and Metamorphic Invariants (chunk-size invariance `[1, 7, 64, 4096]`, visual→logical round-trip).
8. **Compile Every Invariant Into a CI Fitness Function:** If an architectural rule cannot be verified automatically by `go-arch-lint`, `golangci-lint`, `go test`, `testing/synctest`, `goleak`, `testing.AllocsPerRun`, or `benchstat`, rewrite the rule until it is mechanically checkable.

## 3. Formal Standards & Semantic Anchors

Every deliverable MUST adhere to these industry standards (using **RFC 2119** keywords: `MUST`, `MUST NOT`, `SHALL`, `SHOULD`):

| Standard | Where Applied | Exact Requirement |
|---|---|---|
| **EARS + INCOSE RTM** | `docs/requirements/FUNCTIONAL_REQUIREMENTS.md` | All FRs written in the 5 EARS patterns (`1 SHALL per ID`, zero compound rules); dual tests mandatory for `WHILE`/`WHERE`; traced in an INCOSE RTM. |
| **ISO/IEC 25010:2023 (9-Char)** | `docs/requirements/NON_FUNCTIONAL_REQUIREMENTS.md` | Cover all 9 characteristics (Functional Suitability, Performance Efficiency, Compatibility, **Interaction Capability**, Reliability, Security, Maintainability, **Flexibility**, and **Safety**). |
| **Arc42** | `docs/architecture/00_ARC42_OVERVIEW.md` | Cover all 12 Arc42 sections grounded in the 6 canonical specs. |
| **C4 Model (Mermaid)** | `docs/architecture/01_SYSTEM_DESIGN.md` | Level 1 (System Context), Level 2 (Processes/Containers), Level 3 (Component DAG). |
| **SEI ATAM 6-Tuple** | `docs/architecture/01_SYSTEM_DESIGN.md` | Every quality goal formatted as `(Source, Stimulus, Artifact, Environment, Response, Response Measure)` with concrete `p50`/`p99`, ns/row, allocs, and MiB thresholds. |
| **MADR / Nygard ADR + Pugh Matrix** | `docs/adr/ADR-001..006.md` | Evaluate `>= 2` alternatives per ADR using a **Pugh Matrix (`-1`, `0`, `+1`)** aligned to ATAM quality goals. |
| **FMEA** | `docs/architecture/03_CONCURRENCY_AND_LIFECYCLE.md` | 6-column Failure Mode & Effects Analysis table for every OS boundary (`ConPTY`, `Unix PTY`, `Clipboard`, `Screen Reader`, `Installer`). |
| **STRIDE + CWE** | `docs/architecture/04_SECURITY_AND_THREAT_MODEL.md` | Map every terminal/OS threat (`CVE-2021-42574`, `CWE-150`, `CWE-427`, `OSC 52 ?`, `U+E0000–E007F`) to a `torture_100.json` fixture ID and static lint rule. |
| **Evolutionary Fitness Functions** | `.go-arch-lint.yml`, `.golangci.yml`, `ci.yml`, `release.yml` | Enforce DAG boundaries, banned imports, zero-alloc gates, PGO (`default.pgo`), and SLSA L3 supply chain in CI. |

## 4. Mandatory Component Design Card Schema (Zero Prose Theater)

In `docs/architecture/02_PACKAGE_DAG_AND_CONTRACTS.md`, complete one **Component Design Card** for **every package** in the DAG (`ucd`, `bidi`, `shaper`, `width`, `vt`, `grid`, `isolate`, `security`, `render`, `conpty`, `pty`, `a11y`, `engine`, `parity`). Any vague or blank field fails the audit.

```markdown
### Component: `internal/<name>`

1. **Single Responsibility & Explicit Non-Goals**
   - Responsibility: [1 crisp RFC 2119 sentence]
   - Non-Goals: [Bullet list of what this package MUST NOT do]
2. **Public Contracts & Invariants**
   - Go Signatures: [Exact Go `type` / `interface` / `func` signatures]
   - Pre-Conditions / Post-Conditions: [Exact input and output guarantees]
3. **Memory Layout & Allocation Budget**
   - Struct Layout Table: `Offset | Field | Type | Bytes | Alignment | GC Scanned?` (pointers grouped first)
   - Hot-Path Budget: [Exact `allocs/op`, `ns/op`, max buffer cap, `*[]byte` `sync.Pool` discard rule]
4. **Dependency DAG Rules (`.go-arch-lint.yml`)**
   - Allowed Imports: [Exact stdlib + internal packages]
   - Forbidden Imports: [e.g., `net/http`, `fmt`, `unsafe`, higher-layer packages]
5. **State Machine / Data Flow**
   - [Dense transition table `(State x Event -> Action + NextState)` or Mermaid sequence/flow]
6. **Failure Mode & Effects Analysis (FMEA)**
   - Table: `Failure Mode | Root Cause | Blast Radius | Detection | Recovery | Deterministic Test`
7. **ATAM Quality Scenario & External Oracle**
   - ATAM 6-Tuple: `(Source, Stimulus, Artifact, Environment, Response, Measure)`
   - Ground-Truth Oracle: [UCD `18.0.0` / Differential `v1` vs `v2` / Metamorphic property]
8. **Executable CI Fitness Function**
   - Command(s): [Exact copy-paste shell command returning exit code `0` on PASS]
```

## 5. Mandatory Architecture & Infrastructure Deliverable Tree

Create these exact files inside `C:\dev\bayan-v2` on branch `feat/m0-architecture-and-infra`:

| Path | Exact Required Contents |
|---|---|
| `docs/requirements/FUNCTIONAL_REQUIREMENTS.md` | Complete EARS FR baseline (`FR-01`..`FR-20+`) + INCOSE Requirements Traceability Matrix (`RTM`) as specified in `AGY_REQUIREMENTS_AND_INFRA_SPEC.md`. |
| `docs/requirements/NON_FUNCTIONAL_REQUIREMENTS.md` | Complete **ISO/IEC 25010:2023** 9-characteristic NFR baseline (including **Safety**, **Interaction Capability**, and **Flexibility**) + INCOSE verification methods. |
| `docs/architecture/00_ARC42_OVERVIEW.md` | Complete Arc42 12-section system architecture overview grounded in the 6 canonical specs. |
| `docs/architecture/01_SYSTEM_DESIGN.md` | C4 Level 1–3 Mermaid diagrams, `ConHost/ConDrv.sys` IOCTL rationale, end-to-end byte pipeline, and ATAM 6-Tuple quality scenario table (`<500 ns/row`, `<2 ms/frame`, `<10 ms` cold start, `<20 MiB` RSS, `p99 < 16 ms`). |
| `docs/architecture/02_PACKAGE_DAG_AND_CONTRACTS.md` | Strict zero-cycle DAG + complete 8-field **Component Design Cards** for all 14 packages, including exact 24-byte `Cell` pointer-first layout (`unique.Handle` at offsets `0..15`), Ghostty `GHSA-w9q4-5jvv-mcv4` cursor-state isolation, and unified `v1`/`v2` `Engine` interface. |
| `docs/architecture/03_CONCURRENCY_AND_LIFECYCLE.md` | 3-goroutine lock-free topology (`G1 stdin`, `G2 PTY/VT/Render`, `G3 Resize/Signals`), bounded ring-buffer backpressure, `testing/synctest` `net.Pipe`/channel-backed `Session` testability contract (`synctest.Test` + `synctest.Wait()`), `DEC 2026` 1 s watchdog, ConPTY `CancelIoEx` 5 s teardown, `CREATE_SUSPENDED` Job Object, Unix `EIO`/`VDSUSP`, and OS-boundary FMEA tables. |
| `docs/architecture/04_SECURITY_AND_THREAT_MODEL.md` | STRIDE + CWE matrix mapping every attack vector to `torture_100.json` fixtures (`T001–T004`) and `golangci-lint` bans, plus `bayan doctor --json` env allowlist schema. |
| `docs/architecture/05_V1_TO_V2_MIGRATION_AND_PARITY.md` | Strangler Fig `v1`/`v2` cutover plan, Differential Parity Harness architecture, and exact `v1` hardening delta spec (`C30`, no `setx`, `"Cascadia Mono, Courier New"`, macOS `VDSUSP`, `Narrator.exe`, `0x9C`/`U+061C`). |
| `docs/adr/ADR-001..006.md` | 6 Nygard/MADR ADRs each containing a **Pugh Matrix (`-1`, `0`, `+1`)**: (1) Isolated v2 Repo & Parity, (2) Locked UCD 18.0.0 & Conflict Ledger `C01–C32`, (3) Option E Split-Guarantee, (4) 3-Tier Alt-Screen for Claude/Codex/Gemini, (5) 3-Goroutine Lock-Free Supervision & Table-Driven VT500, (6) Defender-Safe Windows Packaging & SLSA L3 Supply Chain. |
| `.go-arch-lint.yml` | Executable package-layer DAG rules matching `AGY_REQUIREMENTS_AND_INFRA_SPEC.md`. |
| `.golangci.yml` | `forbidigo` + `depguard` + `govet` (`fieldalignment`) enforcing all bans in `AGY_INSTRUCTIONS.md`. |
| `.github/workflows/ci.yml` & `release.yml` | 40-char SHA-pinned 3-OS CI matrix (`go-arch-lint`, `golangci-lint`, `govulncheck`, `-race -shuffle=on -vet=all`, `synctest`, `AllocsPerRun`, `go generate && git diff --exit-code`, `OpenSSF Scorecard`) + supply-chain release (`GoReleaser v2`, `Syft`, `cosign`, `SLSA L3`, `release-please`). |
| `.goreleaser.yaml` | GoReleaser v2 config for 6 targets (`CGO_ENABLED=0`, `-pgo=auto` with `default.pgo`), explicitly **banning** `-s -w`/UPX on Windows, adding `winres` `.syso`, `cosign`, `Syft` SBOM, `Scoop`, and `winget`. |
| `Makefile` & `go.mod` | `module github.com/Mido191020/bayan-v2` (Go `1.24`, zero deps) + `Makefile` targets (`verify`, `arch-lint`, `lint`, `bench`, `pgo-profile`, `fuzz`, `codegen`, `build-matrix`). |
| `testdata/torture_100.json` & `testdata/fuzz/` | All 15 literal-escaped `\uXXXX` seed fixtures (`T001–T015`, zero raw RTL) + 10 Go fuzz seed corpora. |
| `docs/architecture/REVIEW_CHECKLIST.md` | Final executive review gate summarizing decisions, open trade-offs, and rubric pass/fail status for human sign-off. |

## 6. Hard Anti-Patterns (Instant Rejection During Design Phase)

- **Prose Theater:** Writing vague adjectives ("fast", "clean", "scalable", "robust", "modular") without an ATAM 6-Tuple, numeric budget, or CI command.
- **Compound Requirements:** Combining functional behavior, performance targets, and design constraints in a single EARS sentence.
- **Unverified Struct Sizes:** Claiming `Cell <= 24 B` without listing every field, byte offset, alignment padding, and pointer grouping.
- **Broken `synctest` Design:** Assuming `testing/synctest` can drive real OS PTY/file handles directly, or omitting `synctest.Wait()` after `time.Sleep`.
- **AI Tautology Testing:** Proposing only hand-written example unit tests without external UCD vectors, Differential `v1`/`v2` parity, or Metamorphic chunk-invariance properties.
- **Premature Code Implementation:** Writing any `.go` engine implementation file during Phase 1.
- **Contradiction Leakage:** Carrying over superseded archive values (`U+FDFD=ON`, `maxCombining=4` or `8`, `UCD=16.0/17.0`, Windows `-s -w`, `100 ms` sync watchdog, or `ContainsArabic` fast-path).

## 7. Self-Audit Rejection Rubric (Run Before Stopping)

Before committing and stopping, verify every single item is `PASS`:

1. `git branch --show-current` is `feat/m0-architecture-and-infra` (NOT `main`) and `Mido191020/bayan` was never touched.
2. Zero production engine `.go` files exist anywhere in `internal/` or `cmd/`.
3. `docs/requirements/FUNCTIONAL_REQUIREMENTS.md` uses strict EARS syntax (`1 SHALL per ID`, dual tests for `WHILE`/`WHERE`) and includes an INCOSE RTM.
4. `docs/requirements/NON_FUNCTIONAL_REQUIREMENTS.md` covers all 9 **ISO/IEC 25010:2023** characteristics (including **Safety**) with numeric pass/fail thresholds.
5. Every single one of the 14 packages has a complete 8-field **Component Design Card** with byte-offset struct tables and explicit non-goals.
6. Every ADR (`ADR-001` through `ADR-006`) includes a numeric **Pugh Matrix (`-1`, `0`, `+1`)**.
7. Every quality claim in `01_SYSTEM_DESIGN.md` is formatted as an **ATAM 6-Tuple** with numeric `p99`/latency/memory/alloc targets.
8. Every OS boundary (`ConPTY`, `Unix PTY`, `Clipboard`, `Screen Reader`, `Installer`) has a complete 6-column **FMEA** row, and `03_CONCURRENCY_AND_LIFECYCLE.md` explicitly specifies the `net.Pipe`/channel-backed `Session` contract for `testing/synctest`.
9. Every security threat in `04_SECURITY_AND_THREAT_MODEL.md` maps directly to a `testdata/torture_100.json` ID and a `.golangci.yml` rule.
10. `.go-arch-lint.yml`, `.golangci.yml`, `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `.goreleaser.yaml`, and `testdata/torture_100.json` all pass strict YAML/JSON syntax validation with zero raw RTL characters.
11. `docs/architecture/REVIEW_CHECKLIST.md` is written and `git status` is clean. **STOP HERE** and wait for human sign-off.