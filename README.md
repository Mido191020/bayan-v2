# Bayan CLI (`bayan-cli` / Bayan v2)

> Looking for the stable Windows ConPTY CLI proxy? Start at the canonical repository: [`Mido191020/bayan`](https://github.com/Mido191020/bayan).

**Pure-Go (`CGO_ENABLED=0`) Unicode UAX #9 BiDi & 8-script Perso-Arabic terminal proxy, Go SDK, and WebAssembly engine.**

Fixes reversed, disconnected, and garbled Arabic, Persian, Urdu, Kurdish, Pashto, Sindhi, Uyghur, and Jawi text in **Windows Terminal, PowerShell, VS Code, macOS Terminal, Linux shells, and AI coding CLIs** (`claude`, `codex`, `gemini`, `opencode`, `git`, `psql`) — in a single zero-dependency static binary with no WSL2, no C/CGO (`libfribidi`/`harfbuzz`), and no patches to your terminal.

---

## Components

- **Bayan CLI** (`cmd/bayan-v2`) wraps terminal sessions using PTY or ConPTY.
- **Go SDK** (`pkg/bidi` and `pkg/shaper`) provides bidirectional text processing and Arabic-script shaping.
- **WebAssembly engine** ([`cmd/bayan-wasm`](cmd/bayan-wasm)) provides the renderer for `@bayan/xterm-rtl-addon`.
- **Protocol safeguards** bound wrapped BiDi work, prevent double reversal, preserve terminal direction and split OSC 8 link state, and sanitize terminal escape probes.
- **WASM ABI** is frozen for the current `cmd/bayan-wasm` renderer and `@bayan/xterm-rtl-addon` integration.

---

## Quickstart

### Install

```bash
# Go (1.26+)
go install github.com/Mido191020/bayan-v2/cmd/bayan-v2@latest
```

Prebuilt static binaries (Windows, macOS, Linux) with SHA-256 checksums are available on the [Releases](https://github.com/Mido191020/bayan-v2/releases) page.

### Run

Wrap any shell or AI coding CLI directly:

```bash
# AI coding CLIs
bayan-v2 -- claude
bayan-v2 -- codex
bayan-v2 -- gemini

# Shells & standard tools
bayan-v2 -- pwsh
bayan-v2 -- bash
bayan-v2 -- git log -n 10

# Run environment & terminal diagnostics
bayan-v2 doctor
```

Common flags:

* `--dir auto|ltr|rtl` — set paragraph base direction (default: `auto` per UAX #9 `P2`/`P3`)
* `--a11y` — force logical-order passthrough for screen readers (auto-detected on Windows for `Narrator.exe` and `nvda.exe`)
* `--version` — print version and build metadata

---

## Why Bayan v2?

Windows Terminal's canonical RTL issue ([microsoft/terminal#538](https://github.com/microsoft/terminal/issues/538)) has been open since 2019 and was locked in 2026, while `xterm.js` ([xtermjs/xterm.js#701](https://github.com/xtermjs/xterm.js/issues/701)) and most modern GPU terminals still do not ship full BiDi layout. Existing workarounds either exclude native Windows or require heavy VM layers:

| Tool | Native Windows (No WSL2) | Runtime & Dependencies | Scripts | AI CLI & ANSI/Table Safe | SDK / WASM Target |
| --- | --- | --- | --- | --- | --- |
| **Bayan v2** | **Yes (ConPTY)** + macOS/Linux | Single Go binary (`CGO_ENABLED=0`, 0 deps) | **8 Perso-Arabic scripts** | Yes (`OSC 8`, 24-bit SGR, `│` tables, `DEC 2026`) | `pkg/bidi`, `pkg/shaper`, `bayan-wasm` |
| **rtlwrap** | No (Unix PTY only) | Go binary | Arabic / Persian / Hebrew | Yes (Linux/macOS) | No |
| **Dosu** | No (Linux/macOS only) | Rust binary | Persian / Arabic / Hebrew | Unix terminals only | No |
| **Kivun Terminal** | WSL2 VM wrapper (~2 GB) | Ubuntu + Konsole (~6s startup) | Hebrew / Arabic | Yes | No |
| **BiCon** | No (Linux only) | C + `libfribidi` | Arabic / Persian / Hebrew | Escape codes break paragraphs | No |
| **Windows Terminal** | Native | C++ / DirectWrite (AtlasEngine) | Logical-order only (#538) | Broken RTL in AI CLIs | N/A |

---

## What It Handles Under the Hood

* **Unicode 18.0.0 UAX #9 BiDi Engine (`internal/bidi`, `pkg/bidi`):** Full `P2–P3`, `X1–X10`, `W1–W7`, `N0` paired brackets, `N1–N2`, and `L1–L4` with cluster-atomic reversal, an 8-byte SWAR `< 0x80` pure-ASCII fast path, and verification against official `BidiTest.txt` and `BidiCharacterTest.txt`.
* **8-Script Perso-Arabic Contextual Shaping (`internal/shaper`, `pkg/shaper`):** Supports Arabic (`ar`), Persian (`fa`), Urdu (`ur`), Central/Sorani Kurdish (`ckb`), Pashto (`ps`), Sindhi (`sd`), Malay Jawi (`ms-Arab`), and Uyghur (`ug`) — preserving combining diacritics (*tashkeel*) on `Lam-Alef` ligatures and compensating `Lam-Alef` width collapse inside Markdown/box-drawing (`│`) tables.
* **Technical-Span & ANSI Preservation (`internal/vt`, `internal/isolate`, `internal/render`):** Keeps 24-bit RGB SGR colors, `OSC 8` hyperlinks, Markdown fences, file paths, URLs, and Arabic-Indic digits (`U+0660–U+0669`, `U+06F0–U+06F9`) intact without scrambling LTR islands.
* **Security-First Stream Sanitization (`internal/security`):** Strips `OSC 52 ; c ; ?` clipboard read probes, `ENQ` (`0x05`), `CSI 21 t` window-title queries, invisible `U+E0000–U+E007F` Unicode tag smuggling, and unbalanced Trojan Source (`CVE-2021-42574`) overrides at EOL — even across chunk boundaries and alt-screen passthrough.
* **Native ConPTY & POSIX PTY Supervision (`internal/conpty`, `internal/pty`, `internal/a11y`):** Win32 ConPTY with Job Object cleanup and concurrent pipe draining; Linux/macOS PTY with `Pdeathsig` and `DEC 2026` synchronized-output watchdog; automatic logical passthrough when screen readers are active.

---

## Honest Limitations ("Not for you if...")

* **Full-screen Alt-Screen TUIs (`vim`, `nano`, `htop`, `less`):** Automatically detected (`CSI ? 1049 h/l`) and passed through sanitized-raw by design so editor cursor math is never corrupted.
* **Monospace font glyph gaps:** Connecting Arabic letters cleanly across fixed monospace cells still depends on your terminal font's Arabic Presentation Forms coverage (e.g., Cascadia Mono / Noto Sans Mono).
* **Raw terminal copy-paste:** Because a PTY proxy emits visual-order Presentation Forms to non-BiDi terminals, selecting text directly with the mouse in a raw terminal copies visual order (use `--a11y` for logical output; logical clipboard & interactive Layer-A Arabic compose overlay are on the roadmap).
* **Native-BiDi terminals:** On terminals that already implement Freedesktop Terminal-WG BiDi (`VTE`/`GNOME Terminal`, `Mintty`), Bayan negotiates explicit mode (`CSI 8 l`) to prevent double-reversal.

---

## Repository Layout

```text
cmd/bayan-v2/    CLI entrypoint (PTY/ConPTY proxy, flags, doctor)
cmd/bayan-wasm/  WebAssembly exports for browser / xterm.js integration
cmd/gen-ucd/     UCD 18.0.0 lookup-table generator
pkg/bidi/        Public zero-dependency Go UAX #9 BiDi SDK
pkg/shaper/      Public zero-dependency Go 8-script Perso-Arabic shaper SDK
internal/        VT parser, shadow grid, barrier isolator, security filter, PTY/ConPTY, a11y
testdata/        100-fixture torture suite (torture_100.json) and Unicode conformance vectors
```

---

## Streaming text in Go

`bidi.NewFilterWriter(w)` accepts UTF-8 split across writes. It buffers each text run until a line ending or terminal control arrives. Call `Flush()` after the last write to deliver a final line without a newline. Check errors from both `Write` and `Flush`.

## Licensing

Bayan v2 is **100% MIT licensed**. The [MIT License](LICENSE) covers the CLI, Go SDK, WebAssembly engine and `@bayan/xterm-rtl-addon`. Commercial use is welcome.

---

## Related

* Previous generation (frozen): [Mido191020/bayan](https://github.com/Mido191020/bayan) (`v0.4.2`)
* Security advisories & reporting: [SECURITY.md](./SECURITY.md)
* Contributing & CLA: [CONTRIBUTING.md](./CONTRIBUTING.md) · [CLA.md](./CLA.md)

## Verification

The current hardening branch has been verified with the full Go test suite, race-enabled tests, `go vet`, architecture lint, Windows engine integration tests, and the WASI/Node smoke test. Hosted CI and manual interactive Windows console cancellation remain to be verified after review.
