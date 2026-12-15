# 05 — v1-to-v2 Migration, Parity Harness & v1 Hardening Delta (Bayan v2)

> **Normative Language:** `MUST`, `MUST NOT`, `SHALL`, `SHOULD`, `MAY` per RFC 2119.
> **Isolation Rule:** `Mido191020/bayan` (`v1`) `main` MUST NEVER be modified directly. All v1 hardening items are delivered as an isolated patch series in `patches/v1/` (Milestone M1).

---

## 1. Strangler Fig Cutover Strategy (`Engine` Contract)

Bayan v2 decouples CLI/supervision from the text engine via `internal/engine.Engine`:

```go
type Engine interface {
    Run(ctx context.Context, cfg RunConfig) (exitCode int, err error)
}
```

1. **Phase A (M1 — Isolated v1 Hardening Delta):** Export the 7 verified v1 safety patches into `patches/v1/0001..0007-*.patch` so `bayan v0.4.x` stays shippable without touching `bayan` `main`.
2. **Phase B (M2–M6 — Clean-Room v2 Engine):** Build `ucd`, `bidi`, `shaper`, `width`, `grid`, `security`, `isolate`, `vt`, `render`, `pty`, `conpty`, `a11y`, and `engine` sequentially behind CI gates.
3. **Phase C (M7 — Differential Parity & Cutover):** Run `internal/parity` comparing `v1` baseline output against `v2` across `testdata/torture_100.json` (`T001–T015+`), `hyperfine` cold-start (`< 10 ms`), and `100 MB` flood RSS (`< 20 MiB`). Cutover occurs only when `v2` matches or beats `v1` on every fixture with `0` regressions.

---

## 2. Differential Parity Harness (`internal/parity`)

- **Inputs:** `testdata/torture_100.json` replayed at chunk sizes `[1, 7, 64, 4096]` bytes.
- **Oracles:**
  1. **Chunk-Size Invariance:** `v2` final grid and visual output MUST be byte-identical across all 4 chunk sizes.
  2. **Logical Round-Trip (`C11`):** `VisualToLogical` (reverse visual→logical FIRST, unshape Presentation Forms SECOND, then `NFKC` inside the test oracle only) MUST match `want_logical` accounting for `Lam-Alef` `2→1` collapse.
  3. **A11y Purity:** Under `--a11y`, `0` runes in `U+FE70–FEFF` MAY appear in output.
  4. **v1 Parity Diff:** Reports per-fixture visual diff and latency delta (`v1` vs `v2`).

---

## 3. Milestone M1 — Exact v1 Hardening Delta (`patches/v1/`)

| Patch | Target | Gap Closed | Verification |
|---|---|---|---|
| `0001-defender-safe-win-build.patch` | Build / GoReleaser | Remove `-s -w`, UPX, garble on Windows (`C30`); add `go-winres` `.syso` | Build-flag lint check |
| `0002-install-ps1-no-setx.patch` | `install.ps1` | Replace `setx` (`1,024`-char `PATH` truncation) with `[Environment]::SetEnvironmentVariable("Path", ..., "User")` | PowerShell script lint |
| `0003-wt-fragment-cascadia-fallback.patch` | WT Fragment & `doctor` | Emit `"Cascadia Mono, Courier New"` (`C12`); separate base `0600–06FF` vs Forms-B `FE70–FEFF` check | `TestDoctorCascadia` |
| `0004-unix-termios-vdsusp.patch` | Unix raw `termios` | Clear `VDSUSP` (`0x19` / `031`) on macOS/BSD so `Ctrl+Y` does not suspend `bayan` | `TestUnixVDSUSP` |
| `0005-win-narrator-snapshot.patch` | Windows a11y detect | Pair `SPI_GETSCREENREADER` (`0x0046`) with `CreateToolhelp32Snapshot` for `Narrator.exe` & `nvda.exe` | `TestMSYSPipeAndA11yNarrator` |
| `0006-vt-utf8-before-c1.patch` | VT parser | Decode UTF-8 before C1 dispatch so `0xD8 0x9C` (`U+061C`) never terminates `OSC 8` | `TestVTC1ALM` (`V1`) |
| `0007-torture-100-and-fuzz-seeds.patch` | `testdata/` | Commit `T001–T015` + 10 fuzz seeds as permanent CI regression guard | `go test ./testdata/...` |
