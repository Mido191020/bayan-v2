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
| 3 | All 14 packages have complete 8-field Component Design Cards with byte-offset struct tables & non-goals | **PASS** | [02_PACKAGE_DAG_AND_CONTRACTS.md](file:///C:/dev/bayan-v2/docs/architecture/02_PACKAGE_DAG_AND_CONTRACTS.md) |
| 4 | Every ADR (`ADR-001`..`ADR-006`) includes a numeric Pugh Matrix (`-1`, `0`, `+1`) | **PASS** | `docs/adr/ADR-001.md` .. `ADR-006.md` |
| 5 | Every quality claim in `01_SYSTEM_DESIGN.md` is an ATAM 6-Tuple with numeric budgets | **PASS** | `ATAM-1` .. `ATAM-9` in [01_SYSTEM_DESIGN.md](file:///C:/dev/bayan-v2/docs/architecture/01_SYSTEM_DESIGN.md) |
| 6 | Every OS boundary (`ConPTY`, `Unix PTY`, `Clipboard`, `Screen Reader`, `Installer`) has a 6-column FMEA row | **PASS** | [03_CONCURRENCY_AND_LIFECYCLE.md](file:///C:/dev/bayan-v2/docs/architecture/03_CONCURRENCY_AND_LIFECYCLE.md) |
| 7 | Every security threat in `04_SECURITY_AND_THREAT_MODEL.md` maps to `torture_100.json` and `.golangci.yml` | **PASS** | [04_SECURITY_AND_THREAT_MODEL.md](file:///C:/dev/bayan-v2/docs/architecture/04_SECURITY_AND_THREAT_MODEL.md) |
| 8 | `.go-arch-lint.yml`, `.golangci.yml`, `.github/workflows/ci.yml`, `.goreleaser.yaml`, `testdata/torture_100.json` pass strict YAML/JSON validation | **PASS** | `yaml.safe_load` & `ConvertFrom-Json` exited `0` |
| 9 | Zero raw RTL characters appear in `testdata/torture_100.json` or any config/fuzz file (`\uXXXX` escapes only) | **PASS** | Byte scan `> 127` → `0` occurrences |
| 10 | `docs/architecture/REVIEW_CHECKLIST.md` is written and `git status` is clean | **PASS** | Committed on `feat/m0-architecture-and-infra` |
