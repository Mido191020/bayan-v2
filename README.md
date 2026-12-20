# Bayan v2 (`bayan-v2`)

**Pure-Go (`CGO_ENABLED=0`) Unicode 18.0.0 UAX #9 BiDi & 8-script Perso-Arabic terminal proxy, Go SDK, and WebAssembly engine.**

أداة سطر أوامر ومكتبة Go ومحرك WebAssembly لإصلاح عرض النصوص العربية والفارسية والأردية (و5 لغات أخرى) داخل الطرفيات بدون WSL2.

![Bayan before and after Arabic terminal rendering](./docs/assets/before-after.png)

Fixes reversed, disconnected, and garbled Arabic, Persian, Urdu, Kurdish, Pashto, Sindhi, Uyghur, and Jawi text in **Windows Terminal, PowerShell, VS Code, macOS Terminal, Linux shells, and streaming AI coding CLIs** — in a single static binary (`CGO_ENABLED=0`, zero external C/runtime dependencies; `golang.org/x/sys` only for OS syscalls), no WSL2, and no terminal patches.

---

## Which version should I use? (`v1` vs `v2`)

| Aspect | [`Mido191020/bayan`](https://github.com/Mido191020/bayan) (`v1` — `v0.4.2`) | [`Mido191020/bayan-v2`](https://github.com/Mido191020/bayan-v2) (`v2` — active) |
| --- | --- | --- |
| **Status** | Stable maintenance (Windows ConPTY CLI) | Active development (CLI, Go SDK, WASM engine) |
| **Platforms** | Windows (ConPTY) | Windows (ConPTY), Linux (PTY), macOS (PTY), Browser/WASM |
| **Scripts** | Arabic | 8 Perso-Arabic scripts (`ar`, `fa`, `ur`, `ckb`, `ps`, `sd`, `ms-Arab`, `ug`) |
| **BiDi & Shaping** | Practical Arabic shaper + BiDi proxy | Unicode 18.0.0 UAX #9 BiDi + contextual shaper + VT shadow grid |
| **Developer APIs** | CLI only | CLI (`cmd/bayan-v2`), Go SDK (`pkg/bidi`, `pkg/shaper`), WASM (`cmd/bayan-wasm`) |
| **Best for** | Ready-to-download Windows `.zip` / `install.ps1` Arabic CLI | Cross-platform shells, 8-script support, Go SDK embedding, or WASM integration |

---

## Quickstart

### Install

```bash
# Go (1.26+)
go install github.com/Mido191020/bayan-v2/cmd/bayan-v2@latest
```

`go install` is available now. Prebuilt static archives (Windows `.zip`, macOS/Linux `.tar.gz`) with SHA-256 checksums and Sigstore bundles are published on the [Releases](https://github.com/Mido191020/bayan-v2/releases) page starting with the next tagged release.

### Run

Wrap any streaming shell, CLI tool, or non-alt-screen AI CLI command:

```bash
# Shells & standard tools
bayan-v2 pwsh
bayan-v2 bash
bayan-v2 git log -n 10

# AI coding CLIs (use print/streaming mode; full-screen Alt-Screen TUIs pass through raw)
bayan-v2 claude -p "اشرح هذا الكود بالعربية مع أمثلة"

# Run environment & terminal diagnostics
bayan-v2 doctor
```

Common flags:

- `--dir auto|ltr|rtl` — set paragraph base direction (default: `auto` per UAX #9 `P2`/`P3`)
- `--a11y` — force logical-order passthrough for screen readers (auto-detected on Windows for `Narrator.exe` and `nvda.exe`)
- `--version` — print version and build metadata

### Windows Font Requirement

Stock **`Cascadia Mono`** omits Arabic Presentation Forms-B (`U+FE70–U+FEFF`), which causes shaped Arabic characters to render as missing-glyph boxes (`□`) unless an Arabic fallback font is configured. In Windows Terminal, pair your primary monospace font with an Arabic-capable fallback such as **`Courier New`** or **`Noto Sans Mono`** (for example, `"face": "Cascadia Mono, Courier New"` or `"face": "Noto Sans Mono"`).

---

## Go SDK (`pkg/bidi`, `pkg/shaper`)

Embed Bayan v2 directly in Go tools (`CGO_ENABLED=0`, zero external C/runtime dependencies):

```go
package main

import (
	"fmt"
	"log"
	"os"

	"github.com/Mido191020/bayan-v2/pkg/bidi"
	"github.com/Mido191020/bayan-v2/pkg/shaper"
)

func main() {
	logical := "مرحبا بك في Bayan v2!"
	visual := bidi.Reorder(shaper.Shape(logical), bidi.DirAuto)
	fmt.Println(visual)

	// Streaming writer for chunked UTF-8 / ANSI output:
	fw := bidi.NewFilterWriter(os.Stdout)
	if _, err := fw.Write([]byte(shaper.Shape(logical) + "\n")); err != nil {
		log.Fatal(err)
	}
	if err := fw.Flush(); err != nil {
		log.Fatal(err)
	}
}
```

`bidi.NewFilterWriter(w)` accepts UTF-8 split across writes, buffers each text run until a line ending or terminal control arrives, and requires `Flush()` after the final write when there is no trailing newline.

---

## Components

- **Bayan CLI (`cmd/bayan-v2`):** Cross-platform PTY/ConPTY proxy with Job Object cleanup on Windows, `DEC 2026` synchronized-output watchdog, and automatic screen-reader detection (`--a11y`).
- **Go SDK (`pkg/bidi`, `pkg/shaper`):** Pure-Go UAX #9 BiDi engine and 8-script Perso-Arabic contextual shaper.
- **WebAssembly Engine ([`cmd/bayan-wasm`](cmd/bayan-wasm)):** Frozen `wasip1/wasm` ABI for browser and `@bayan/xterm-rtl-addon` integration.
- **Security-First Sanitization (`internal/security`):** Strips `OSC 52 ; c ; ?` clipboard probes, `ENQ` (`0x05`), and `CSI 21 t` window-title queries across chunk boundaries (including alt-screen passthrough), and neutralizes Unicode tag smuggling (`U+E0000–U+E007F`) and unbalanced Trojan Source (`CVE-2021-42574`) overrides at EOL.

---

## Why Bayan v2?

| Tool | Native Windows (No WSL2) | Runtime & Dependencies | Scripts | ANSI / Table Safe | SDK / WASM Target |
| --- | --- | --- | --- | --- | --- |
| **Bayan v2** | **Yes (ConPTY)** + macOS/Linux | Single static Go binary (`CGO_ENABLED=0`, `golang.org/x/sys` only) | **8 Perso-Arabic scripts** | Yes (`OSC 8`, 24-bit SGR, `│` tables, `DEC 2026`) | `pkg/bidi`, `pkg/shaper`, `cmd/bayan-wasm` |
| **rtlwrap** | No (Unix PTY only) | Go binary | Arabic / Persian / Hebrew | Yes (Linux/macOS) | No |
| **Dosu** | No (Linux/macOS only) | Rust binary | Persian / Arabic / Hebrew | Unix terminals only | No |
| **Kivun Terminal** | WSL2 VM wrapper (~2 GB) | Ubuntu + Konsole | Hebrew / Arabic | Yes | No |
| **BiCon** | No (Linux only) | C + `libfribidi` | Arabic / Persian / Hebrew | Escape codes break paragraphs | No |
| **Windows Terminal** | Native | C++ / DirectWrite | Logical-order only (#538) | Broken RTL in streaming CLIs | N/A |

---

## Honest Limitations ("Not for you if...")

- **Full-screen Alt-Screen TUIs (`vim`, `nano`, `htop`, `less`, interactive Alt-Screen AI TUIs):** Automatically detected (`CSI ? 1049 h/l`) and passed through sanitized-raw by design so editor cursor math is never corrupted. Use streaming/print mode (e.g., `bayan-v2 claude -p "..."`) for shaped RTL output.
- **Monospace font glyph coverage:** Connecting Arabic letters cleanly across fixed monospace cells requires a font with Arabic Presentation Forms-B (`U+FE70–U+FEFF`). Stock `Cascadia Mono` omits that range and must be paired with an Arabic fallback such as `Courier New` or `Noto Sans Mono`.
- **Raw terminal copy-paste:** Because a PTY proxy emits visual-order Presentation Forms to non-BiDi terminals, selecting text directly with the mouse copies visual order (use `--a11y` for logical output).
- **Native-BiDi terminals:** On terminals that already implement Freedesktop Terminal-WG BiDi (`VTE`/`GNOME Terminal`, `Mintty`), Bayan negotiates explicit mode (`CSI 8 l`) to prevent double-reversal.

---

## Repository Layout

```text
cmd/bayan-v2/    CLI entrypoint (PTY/ConPTY proxy, flags, doctor)
cmd/bayan-wasm/  WebAssembly exports for browser / xterm.js integration
cmd/gen-ucd/     UCD 18.0.0 lookup-table generator
pkg/bidi/        Public pure-Go UAX #9 BiDi SDK
pkg/shaper/      Public pure-Go 8-script Perso-Arabic shaper SDK
internal/        VT parser, shadow grid, barrier isolator, security filter, PTY/ConPTY, a11y
```

---

## License

Bayan v2 is **100% MIT licensed** ([LICENSE](./LICENSE)). The MIT License covers the CLI, Go SDK, and WebAssembly engine. Commercial use is welcome.

---

## Related

- Stable Windows v1 CLI: [Mido191020/bayan](https://github.com/Mido191020/bayan) (`v0.4.2`)
- Security advisories & reporting: [SECURITY.md](./SECURITY.md)
- Contributing & Policies: [CONTRIBUTING.md](./CONTRIBUTING.md) · [CODE_OF_CONDUCT.md](./CODE_OF_CONDUCT.md) · [AI_POLICY.md](./AI_POLICY.md)
