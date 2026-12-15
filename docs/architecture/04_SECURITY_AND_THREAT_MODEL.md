# 04 — Security & Threat Model (STRIDE + CWE, Bayan v2)

> **Normative Language:** `MUST`, `MUST NOT`, `SHALL`, `SHOULD`, `MAY` per RFC 2119.

---

## 1. STRIDE + CWE Threat Matrix

Every terminal, Unicode, and OS supply-chain threat MUST map to a concrete `testdata/torture_100.json` fixture ID (`T001`–`T015`), a `testdata/fuzz/` seed, a `02_TEST_AND_FUZZ` vector ID (`V1`/`V2`/`V3`/`V6`), and/or an automated `.golangci.yml` / CI fitness rule.

| STRIDE | Threat & Mechanism | CWE / CVE | Mitigation in Bayan v2 | Oracle (`torture_100` / `V*` / `fuzz`) | Static / CI Rule |
|---|---|---|---|---|---|
| **Spoofing** | **Trojan Source BiDi Override:** Unbalanced `RLO`/`LRO`/`RLE`/`LRE` visually reorders code/paths | `CVE-2021-42574` | `security.SanitizeLine` closes all unbalanced overrides/isolates (`PDF`/`PDI`) at EOL; optional `--warn-bidi-spoof` | `T004` | `TestSecurityTrojanSource` |
| **Tampering** | **Invisible LLM Tag Smuggling:** `U+E0000–E007F` hidden prompt-injection tags in child output | `CWE-116` | `security.SanitizeLine` strips all `U+E0000–E007F` runes unconditionally | `T003` | `TestSecurityStripTags` |
| **Tampering** | **OSC Title / Notification Injection:** `OSC 0/2/9/99/777` containing C0/C1/ESC control bytes | `CWE-150` | `security.SanitizeControlRunes` strips `< 0x20`, `0x7F`, `0x80–0x9F`; keeps titles logical UTF-8 | `T002` | `TestSecurityOSCControlStrip` |
| **Tampering** | **8-Bit C1 Collision on `U+061C`:** `0xD8 0x9C` (`ALM`) prematurely terminates `OSC 8` hyperlink (`0x9C = ST`) | `CWE-150` | UTF-8-first decoding before control dispatch; 7-bit `ESC \`/`BEL` `ST` only | `V1` (`02_TEST_AND_FUZZ`) + `testdata/fuzz/FuzzVTParser/c1_alm` | `FuzzVTParser/c1_alm` |
| **Info Disclosure** | **Clipboard Exfiltration (`OSC 52 ?`):** Untrusted child output queries host clipboard | `CWE-200` | Unconditionally drop `OSC 52 ; ... ; ?` reads (`C15`) | `T001` | `TestSecurityDropOSC52Read` |
| **Info Disclosure** | **Title / Answerback Readback:** `CSI 21 t` window title read or `ENQ` (`0x05`) terminal answerback | `CWE-200` | Drop `ENQ` and `CSI 21 t` unconditionally | `T001` | `TestVTBlockReadbacks` |
| **Info Disclosure** | **Secret Leakage in `doctor --json`:** Dumping `os.Environ()` exposes API keys/tokens | `CWE-200` | Strict environment allowlist in `bayan doctor --json` (see §2) | — | `TestDoctorEnvAllowlist` |
| **Denial of Service** | **Zalgo Combining-Mark Bomb:** `10,000` `Mn` marks on one base rune stalls rendering | `CWE-400` | `maxCombining = 16` default (configurable `4..16`, `C09`) | `T003` | `FuzzShaper/lam_marks_alef` |
| **Denial of Service** | **CSI `REP` / Integer Overflow Bomb:** `CSI 999999999 b` or `CSI 2147483648 H` OOMs/wraps | `CWE-190`, `CWE-400` | Saturate CSI params at `65535`, `<= 16` params (`32` SGR), `REP` clamped to viewport | `V2`, `V3` (`02_TEST_AND_FUZZ`) + `testdata/fuzz/FuzzVTParser/` | `FuzzVTParser/csi_overflow`, `rep_bomb` |
| **Denial of Service** | **OSC / APC / Line Memory Bomb:** Unterminated `OSC`/`APC` or `100 MB` line without `\n` | `CWE-400` | `OSC` cap `128 KiB` buffered / `2 MiB` stream; `MaxLineBytes = 1 MiB`; `ScrollbackRing <= 64 MiB` | `V6` (`02_TEST_AND_FUZZ`) + `testdata/fuzz/FuzzVTParser/` | `FuzzVTParser/apc_unterminated` |
| **Elevation / Supply Chain** | **CWD DLL Hijacking:** `syscall.NewLazyDLL` / `windows.NewLazyDLL` loads `kernel32.dll` from CWD | `CWE-427` | `windows.NewLazySystemDLL` + `SetDefaultDllDirectories(LOAD_LIBRARY_SEARCH_SYSTEM32)` | — | `.golangci.yml` `depguard` / `forbidigo` |
| **Supply Chain / AV** | **Defender `Wacatac!ml` & Unsymbolized Crashes:** Stripping Windows `.exe` with `-s -w`/UPX/garble | `C30` | Ban `-s -w`, UPX, garble on Windows; embed `go-winres` `.syso` + `cosign` + `Syft` SBOM | — | `.goreleaser.yaml` + CI build-flag check |
| **Supply Chain** | **Hidden Network Egress:** Core packages importing `net/http` | — | Zero `net/http` imports across entire module | — | `.go-arch-lint.yml` + `go list -deps ./...` |

---

## 2. `bayan doctor --json` Strict Environment Allowlist

`bayan doctor --json` MUST NEVER iterate `os.Environ()` or log raw `OSC 52` payloads. It MAY inspect and emit **only** these non-secret environment keys:

- `WT_SESSION`, `WT_PROFILE_ID`
- `TERM`, `TERM_PROGRAM`, `TERM_PROGRAM_VERSION`, `COLORTERM`
- `LANG`, `LC_ALL`, `LC_CTYPE`
- `NO_COLOR`, `CLICOLOR_FORCE`
- `BAYAN_ACTIVE`, `BAYAN_DEPTH`, `BAYAN_A11Y`
- `WSL_DISTRO_NAME`, `WSLENV`, `MSYSTEM`, `CI`

All other environment variables (e.g., `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `GITHUB_TOKEN`, `AWS_*`) are strictly invisible to `bayan doctor`.
