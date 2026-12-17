> Looking for the stable Windows ConPTY CLI proxy? Start at the canonical repository: [`Mido191020/bayan`](https://github.com/Mido191020/bayan).

# Bayan CLI (`bayan-cli` / Bayan v2)

> **Zero-dependency Go (`CGO_ENABLED=0`) UAX #9 BiDi & 8-Script Perso-Arabic Terminal Proxy, Go SDK, and WebAssembly Engine.**

Bayan CLI (`bayan-cli`) fixes reversed, disconnected, and scrambled Arabic, Persian, Urdu, Kurdish, Pashto, Sindhi, Uyghur, and Jawi text inside terminals (`Windows Terminal`, `conhost`, `VS Code`, `Ghostty`, `Alacritty`, `Kitty`, `iTerm2`) and AI coding CLIs (`claude`, `codex`, `gemini`, `pwsh`, `git`, `psql`).

---

## Components

- **Bayan CLI** (`cmd/bayan-v2`) wraps terminal sessions using PTY or ConPTY.
- **Go SDK** (`pkg/bidi` and `pkg/shaper`) provides bidirectional text processing and Arabic-script shaping.
- **WebAssembly engine** ([`cmd/bayan-wasm`](cmd/bayan-wasm)) provides the renderer for `@bayan/xterm-rtl-addon`.
- **`bayan-guard`** is the planned Unicode and terminal escape security firewall for v0.2.0.

---

## Quickstart

```powershell
# Build from source (CGO_ENABLED=0)
go build -trimpath -o bayan-cli.exe ./cmd/bayan-v2

# Diagnostics
./bayan-cli.exe doctor

# Wrap any shell or AI CLI
./bayan-cli.exe pwsh
./bayan-cli.exe --dir=rtl cmd /c "echo مرحبا بالعالم"
```

---

## Streaming text in Go

`bidi.NewFilterWriter(w)` accepts UTF-8 split across writes. It buffers each text run until a line ending or terminal control arrives. Call `Flush()` after the last write to deliver a final line without a newline. Check errors from both `Write` and `Flush`.

## Licensing

Bayan v2 is **100% MIT licensed**. The [MIT License](LICENSE) covers the CLI, Go SDK, WebAssembly engine and `@bayan/xterm-rtl-addon`. Commercial use is welcome.

## Verification

The current hardening branch has been verified with the full Go test suite, race-enabled tests, `go vet`, architecture lint, Windows engine integration tests, and the WASI/Node smoke test. Hosted CI and manual interactive Windows console cancellation remain to be verified after review.
