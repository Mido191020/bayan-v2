# Bayan v2 — Phase 1 Architecture & Infrastructure Review Checklist

> **Branch:** `feat/m0-architecture-and-infra`
> **Phase:** Phase 1 ONLY (System Design, Architecture & Infrastructure — Hard Code Freeze)
> **Human Gate:** Review and approve this checklist before starting Milestone M1 (`fix/v1-hardening-delta`) or M2 (`feat/m2-ucd-codegen`).

---

## 1. Executive Summary of Architectural Decisions

1. **Repository & Parity Isolation (`ADR-001`):** Clean-room `bayan-v2` repo with protected `main` (1 bootstrap commit only), feature branches per milestone, `patches/v1/` for the 7 v1 hardening items, and `internal/parity` differential harness.
2. **Locked UCD `18.0.0` & Conflict Ledger (`ADR-002`):** `cmd/gen-ucd` compiles UCD `18.0.0` into static `.rodata` tables (`[256]uint8` Arabic fast table + 2-stage page table) with `U+FDFD=AL`, `maxCombining=16`, and `C01–C32` locked.
3. **Option E Split-Guarantee (`ADR-003`):** Transparent PTY/ConPTY proxy with `Cell <= 24 B` pointer-first layout (`ptrdata = 16 B`, `0 B` padding) and `Ctrl+Y` logical clipboard recovery (`VisualToLogical`).
4. **3-Tier Alt-Screen (`ADR-004`):** Main screen active; `1049 h` editors/pagers (`vim`, `htop`, `less`) raw bypass; allowlisted AI-TUIs (`claude`, `codex`, `gemini`) active with per-barrier cell-local shaping.
5. **Lock-Free 3-Goroutine Supervision & VT500 FSM (`ADR-005`):** `G1` (`atomic.Pointer[RuntimeConfig]`), `G2` (zero-mutex VT→Grid→Render), `G3` (resize/signals/teardown), UTF-8-first decoding before C1 (`0x9C` vs `U+061C`), `1 s` `DEC 2026` watchdog, `CancelIoEx` `5 s` ConPTY teardown.
6. **Defender-Safe Windows Supply Chain (`ADR-006`):** Ban `-s -w`, UPX, and garble on Windows `.exe` (`C30`); embed `go-winres` `.syso`, `cosign`, `Syft` SBOM; no `setx` in `install.ps1`; `NewLazySystemDLL` + `LOAD_LIBRARY_SEARCH_SYSTEM32`.

---

## 2. Open Trade-Offs for Human Sign-Off

- **Zalgo Cap Default (`16`, configurable `4..16`):** Locked at `16` per `C09` / `AGY_PLAN.md` (superseding `05_SPEC` `8`). Confirm if any CLI flag should expose `--max-combining`.
- **v1 Reference Binary in `internal/parity`:** Confirm whether `v1` parity tests in M7 will resolve `bayan` from `$PATH` / `BAYAN_V1_BIN` env var.

---

## 3. Section 7 Self-Audit Rejection Rubric

| # | Rubric Check | Status | Verification |
|---|---|---|---|
| 1 | `git branch --show-current` is `feat/m0-architecture-and-infra` (NOT `main`); `Mido191020/bayan` untouched | **PASS** | `git branch --show-current` → `feat/m0-architecture-and-infra` |
| 2 | Zero production engine `.go` files exist anywhere in `internal/` or `cmd/` | **PASS** | `Get-ChildItem -Recurse -Filter *.go` → `0` files |
| 3 | `docs/requirements/FUNCTIONAL_REQUIREMENTS.md` uses strict EARS syntax (`1 SHALL per ID`, dual tests for `WHILE`/`WHERE`) and includes an INCOSE RTM | **PASS** | `FR-01`..`FR-24` + RTM in [FUNCTIONAL_REQUIREMENTS.md](file:///C:/dev/bayan-v2/docs/requirements/FUNCTIONAL_REQUIREMENTS.md) |
| 4 | `docs/requirements/NON_FUNCTIONAL_REQUIREMENTS.md` covers all 9 **ISO/IEC 25010:2023** characteristics (including **Safety**) with numeric pass/fail thresholds | **PASS** | All 9 characteristics in [NON_FUNCTIONAL_REQUIREMENTS.md](file:///C:/dev/bayan-v2/docs/requirements/NON_FUNCTIONAL_REQUIREMENTS.md) |
| 5 | All 14 packages have complete 8-field Component Design Cards with byte-offset struct tables, `GHSA-w9q4-5jvv-mcv4`, `*[]byte` pooling, dense VT500 table, and non-goals | **PASS** | [02_PACKAGE_DAG_AND_CONTRACTS.md](file:///C:/dev/bayan-v2/docs/architecture/02_PACKAGE_DAG_AND_CONTRACTS.md) |
| 6 | Every ADR (`ADR-001`..`ADR-006`) includes a numeric Pugh Matrix (`-1`, `0`, `+1`) | **PASS** | `docs/adr/ADR-001.md` .. `ADR-006.md` |
| 7 | Every quality claim in `01_SYSTEM_DESIGN.md` is an ATAM 6-Tuple with numeric budgets + `ConHost/ConDrv.sys` IOCTL rationale | **PASS** | `ATAM-1`..`ATAM-9` + §2.1 in [01_SYSTEM_DESIGN.md](file:///C:/dev/bayan-v2/docs/architecture/01_SYSTEM_DESIGN.md) |
| 8 | Every OS boundary has a 6-column FMEA row, and `03_CONCURRENCY_AND_LIFECYCLE.md` specifies the `net.Pipe`/channel-backed `Session` contract for `testing/synctest` | **PASS** | [03_CONCURRENCY_AND_LIFECYCLE.md](file:///C:/dev/bayan-v2/docs/architecture/03_CONCURRENCY_AND_LIFECYCLE.md) |
| 9 | Every security threat in `04_SECURITY_AND_THREAT_MODEL.md` maps to `torture_100.json` and `.golangci.yml` | **PASS** | [04_SECURITY_AND_THREAT_MODEL.md](file:///C:/dev/bayan-v2/docs/architecture/04_SECURITY_AND_THREAT_MODEL.md) |
| 10 | `.go-arch-lint.yml`, `.golangci.yml`, `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `.goreleaser.yaml`, and `testdata/torture_100.json` pass strict YAML/JSON syntax validation with `0` `@latest` and `0` raw RTL bytes | **PASS** | `yaml.safe_load`, C30 check, and byte scan `> 0x7F` exited `0` |
| 11 | `docs/architecture/REVIEW_CHECKLIST.md` is written and `git status` is clean | **PASS** | Committed on `feat/m0-architecture-and-infra` |

---

## Phase 1 Remediation Pass (12/12 Findings Resolved)

- **P0.1 (`CGO_ENABLED=1` for `-race`):** Removed job-level `CGO_ENABLED: "0"` in `.github/workflows/ci.yml` and `Makefile` `verify:`; set `CGO_ENABLED=1` on `-race` / `synctest` steps and `CGO_ENABLED=0` on build-matrix steps only.
- **P0.2 (`testdata/torture_100.json`):** Fixed double-escaping (`\uXXXX` single-escaped, `0` raw bytes `> 0x7F`) and corrected Arabic/BiDi ground truths (`T001`/`T002`/`T003`/`T006`/`T008`–`T012`/`T014`).
- **P0.3 (`testdata/fuzz/`):** Replaced UTF-16 surrogates with `\U000XXXXX` Go escapes in `utf8_split` and `join_and_cluster`; documented `<pkg>/testdata/fuzz/<FuzzName>/` sync in `02_PACKAGE_DAG_AND_CONTRACTS.md` and `Makefile`.
- **P0.4 (`.golangci.yml`):** Migrated `issues.exclude-rules` to v2 `linters.exclusions.rules` and narrowed `cmd/` `forbidigo` exemption to `(os\.Exit|fmt\.Print)`.
- **P0.5 (`.goreleaser.yaml`):** Added `before.hooks` (`go-winres`), `scoops[].repository`, `winget[].repository`, and `package_identifier`.
- **P0.6 (`.go-arch-lint.yml`):** Updated `vendors.x-sys.in` to `golang.org/x/sys/**` and removed `parity` from `cmd-bayan.mayDependOn`.
- **P1.7 (`govet fieldalignment`):** Reordered `ShapedGlyph` (`16 B`), `Isolator` (`16 B`), and `DiffReport` (`64 B`) in `02_PACKAGE_DAG_AND_CONTRACTS.md`.
- **P1.8 / P1.9 (C4 Level 3 DAG):** Synced `01_SYSTEM_DESIGN.md` with `.go-arch-lint.yml` (removed `REN --> VT`, added `VT --> WID`, `SEC --> UCD`, `ENG --> {VT, GRD, BID, SHP}`, `PAR --> {VT, GRD, REN}`).
- **P1.10 / P2.11 (CI Pinning & Real Gates):** Pinned `go-arch-lint` and `govulncheck` in the [CI workflow](../../.github/workflows/ci.yml), annotated upstream action tags, added C30 + `setx` CI check, and aligned `04_SECURITY_AND_THREAT_MODEL.md` oracle references.
- **P2.12 (Pugh Matrices):** Normalized Baseline (datum) columns to `0` in `ADR-003`..`ADR-006`.
