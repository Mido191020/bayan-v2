# Bayan v2 (`bayan-v2`)

**Pure-Go (`CGO_ENABLED=0`) Unicode 18.0.0 UAX #9 BiDi & 8-script Perso-Arabic terminal proxy, Go SDK, and WebAssembly engine.**

أداة سطر أوامر ومكتبة Go ومحرك WebAssembly لإصلاح عرض النصوص العربية والفارسية والأردية (و5 لغات أخرى) داخل الطرفيات بدون WSL2.

![Bayan v2 WASM output before and after Arabic shaping and reordering](./docs/assets/before-after.svg)

### Live Demo Video

[![Watch Bayan in Action on YouTube](https://img.youtube.com/vi/YzhYHqYjnKw/maxresdefault.jpg)](https://www.youtube.com/watch?v=YzhYHqYjnKw)

*(Click thumbnail to watch Bayan live on YouTube)*

Fixes reversed, disconnected, and garbled Arabic, Persian, Urdu, Kurdish, Pashto, Sindhi, Uyghur, and Jawi text in **Windows Terminal, PowerShell, VS Code, macOS Terminal, Linux shells, and streaming AI coding CLIs** — in a single static binary (`CGO_ENABLED=0`, zero external C/runtime dependencies; `golang.org/x/sys` only for OS syscalls), no WSL2, and no terminal patches.

---

## Which version should I use? (`v1` vs `v2`)

| Aspect | [`Mido191020/bayan`](https://github.com/Mido191020/bayan) (`v1` — `v0.4.2`) | [`Mido191020/bayan-v2`](https://github.com/Mido191020/bayan-v2) (`v2` — active) |
| --- | --- | --- |
| **Status** | Stable maintenance (Windows ConPTY CLI) | Active development (CLI, Go SDK, WASM engine) |
| **Platforms** | Windows (ConPTY) | Windows (ConPTY), Linux (PTY), macOS (PTY), Browser/WASM |
| **Scripts** | Arabic | 8 Perso-Arabic scripts (`ar`, `fa`, `ur`, `ckb`, `ps`, `sd`, `ms-Arab`, `ug`) |
| **BiDi & Shaping** | Practical Arabic shaper + BiDi proxy | Unicode 18.0.0 UAX #9 BiDi + contextual shaper + VT shadow grid |
| **Developer APIs** | CLI and importable Go packages (`pkg/bidi`, `pkg/shaper`, `pkg/vt`) | CLI (`cmd/bayan-v2`), Go SDK (`pkg/bidi`, `pkg/shaper`, `pkg/docbidi`), WASM (`cmd/bayan-wasm`, `@bayan/xterm-rtl-addon`) |
| **Best for** | Ready-to-download Windows `.zip` / `install.ps1` Arabic CLI | Cross-platform shells, 8-script support, Go PDF/invoice/receipt SDK, or zero-CDN browser/WASM integration |

---

## Quickstart

### Install

```bash
# Go (1.26+)
go install github.com/Mido191020/bayan-v2/cmd/bayan-v2@latest
```

`go install` is available now. The [v0.2.0 release](https://github.com/Mido191020/bayan-v2/releases/tag/v0.2.0) has no prebuilt binaries. For later [releases](https://github.com/Mido191020/bayan-v2/releases), look for the archive for your platform, `checksums.txt` and its signature bundle, `checksums.txt.sigstore.json`.

### Run

Wrap any streaming shell, CLI tool, or non-alt-screen AI CLI command:

```bash
# Shells and commands without an interactive pager
bayan-v2 pwsh
bayan-v2 bash
bayan-v2 git --no-pager log -n 10

# AI coding CLIs (use print/streaming mode; alternate-screen apps skip shaping)
bayan-v2 claude -p "اشرح هذا الكود بالعربية مع أمثلة"

# Run environment & terminal diagnostics
bayan-v2 doctor
```

Common flags:

- `--dir auto|ltr|rtl` — set paragraph base direction (default: `auto` per UAX #9 `P2`/`P3`)
- `--a11y` — force logical-order passthrough for screen readers (auto-detected on Windows for `Narrator.exe` and `nvda.exe`)
- `--version` — print version and build metadata

### BiDi & Display Override Contract

| Control | Precedence / Scope | Behavior |
| --- | --- | --- |
| `BAYAN_ACTIVE=1`, `TERM=dumb` | Process-level bypass | Bypasses PTY wrapping via direct `exec` passthrough (prevents double-shaping in nested shells or dumb terminals). |
| `--dir auto\|ltr\|rtl` > `BAYAN_DIR` | Paragraph direction | CLI `--dir` overrides `BAYAN_DIR`; defaults to `auto` (UAX #9 `P2`/`P3`). |
| `--a11y`, `BAYAN_A11Y=1`, OS screen reader | Accessibility mode | Emits logical UTF-8 order with zero Arabic Presentation Forms (`U+FB50–U+FDFF`, `U+FE70–U+FEFF`). |
| VT `CSI 8 l` / `CSI 8 h` | Explicit BiDi mode | Terminal-negotiated explicit BiDi bypass (no `BAYAN_EXPLICIT_BIDI` env var); skips shaping/reordering while active. |
| `NO_COLOR`, `CLICOLOR_FORCE` | Color policy | Detected by `internal/a11y` and propagated to child environments; `NO_COLOR` suppresses SGR color emission when set. |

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

### PDF, Invoice & Thermal Receipt SDK (`pkg/docbidi`)

Prepare logical Arabic, Persian, Urdu, and Pashto text for fixed-glyph PDF engines (`fpdf`, `maroto`, `gopdf`, `pdfcpu`) and thermal receipt printers — wrapping logical lines **first**, preserving VAT numbers, SAR/USD amounts, ISO dates, and IBANs, and stripping invisible BiDi controls so fonts never print tofu boxes (`□`):

```go
package main

import (
	"fmt"

	"github.com/Mido191020/bayan-v2/pkg/bidi"
	"github.com/Mido191020/bayan-v2/pkg/docbidi"
)

func main() {
	line := docbidi.ShapeLine("الإجمالي شامل الضريبة (15%): SAR 1,250.50 — 2026-12-27", bidi.DirAuto)
	wrapped := docbidi.WrapAndShape("فاتورة ضريبية مبسطة شركة بيان الرياض", 24, bidi.DirRTL)
	row := docbidi.FormatReceiptRow("قهوة عربية", "SAR 18.50", 32)
	fmt.Println(line, wrapped, row)
}
```

---

## WebAssembly & Browser Addon (`packages/xterm-rtl-addon`)

Zero-dependency browser & Node ESM + TypeScript adapter on the frozen `wasip1/wasm` ABI (`bayan_version() === 2`, **`p95 < 1 ms/line`** verified on 3-OS CI, zero CDN):

```js
import {
  createBayanWasmEngine,
  BayanXtermRtlAddon,
  shapeDocumentLine,
  wrapAndShapeDocument,
} from "./packages/xterm-rtl-addon/index.mjs";

const engine = await createBayanWasmEngine(wasmBytes);
const addon = new BayanXtermRtlAddon(engine, { cols: 80 });
addon.activate(terminal); // xterm.js streaming + alt-screen OSC 52 sanitization

// Also ready for browser/Node PDF generators (pdf-lib, jsPDF):
const pdfLine = shapeDocumentLine(engine, "الإجمالي (15%): SAR 1,250.50 — 2026-12-27");
const pdfLines = wrapAndShapeDocument(engine, "فاتورة ضريبية مبسطة شركة بيان الرياض", 24);
```

Open [`packages/xterm-rtl-addon/demo/index.html`](packages/xterm-rtl-addon/demo/index.html) with a local `bayan.wasm` build for a zero-CDN interactive browser demo.

---

## Components

- **Bayan CLI (`cmd/bayan-v2`):** Cross-platform PTY/ConPTY proxy with Job Object cleanup on Windows, `DEC 2026` synchronized-output watchdog, ITU T.416 colon SGR/BCE/IRM, `DECTCEM` cursor restore, bounded shutdown drain, and automatic screen-reader detection (`--a11y`).
- **Go SDK (`pkg/bidi`, `pkg/shaper`, `pkg/docbidi`):** Pure-Go Unicode 18.0.0 UAX #9 BiDi engine (**861,948** official vectors passing on 3-OS CI), 8-script Perso-Arabic contextual shaper, and document/PDF/receipt formatter.
- **WebAssembly Engine & Browser Addon ([`cmd/bayan-wasm`](cmd/bayan-wasm), [`packages/xterm-rtl-addon`](packages/xterm-rtl-addon)):** Frozen `wasip1/wasm` ABI (`v2`), xterm.js streaming addon, zero-CDN browser demo, and JS PDF/invoice helpers (`shapeDocumentLine`, `wrapAndShapeDocument`).
- **Security-First Sanitization (`internal/security`):** Strips `OSC 52 ; c ; ?` clipboard probes, `ENQ` (`0x05`), and `CSI 21 t` window-title queries across chunk boundaries (including alt-screen passthrough), and filters Unicode tags (`U+E0000–U+E007F`) and unbalanced directional overrides at end of line on the normal render path. Alternate-screen output uses only the terminal query filter.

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

Bayan v2’s CLI, Go SDK and WebAssembly engine are [MIT licensed](./LICENSE). Commercial use is welcome. The [Unicode data files](./cmd/gen-ucd/data/) retain their own copyright and [terms of use](https://www.unicode.org/terms_of_use.html).

---

## Related

- Stable Windows v1 CLI: [Mido191020/bayan](https://github.com/Mido191020/bayan) (`v0.4.2`)
- Security advisories & reporting: [SECURITY.md](./SECURITY.md)
- Contributing & Policies: [CONTRIBUTING.md](./CONTRIBUTING.md) · [CODE_OF_CONDUCT.md](./CODE_OF_CONDUCT.md) · [AI_POLICY.md](./AI_POLICY.md)
