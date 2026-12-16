# Bayan CLI (`bayan-cli` / Bayan v2)

> **Zero-dependency Go (`CGO_ENABLED=0`) UAX #9 BiDi & 8-Script Perso-Arabic Terminal Proxy, Go SDK, and WebAssembly Engine.**

Bayan CLI (`bayan-cli`) fixes reversed, disconnected, and scrambled Arabic, Persian, Urdu, Kurdish, Pashto, Sindhi, Uyghur, and Jawi text inside terminals (`Windows Terminal`, `conhost`, `VS Code`, `Ghostty`, `Alacritty`, `Kitty`, `iTerm2`) and AI coding CLIs (`claude`, `codex`, `gemini`, `pwsh`, `git`, `psql`).

---

## Product Suite (Canonical Names)

| Product | Purpose | License |
|---|---|---|
| **`Bayan CLI` (`bayan-cli`)** | Cross-platform PTY/ConPTY terminal proxy (`cmd/bayan-v2`) | **MIT / Apache-2.0** |
| **`pkg/bidi` & `pkg/shaper`** | Embeddable zero-dependency Go UCD `18.0.0` BiDi & 8-script shaping SDK | **AGPL-3.0** or **Commercial OEM** *(NLnet OSI carve-out)* |
| **`@bayan/xterm-rtl-addon`** | `wasip1/wasm` browser-terminal RTL addon (`cmd/bayan-wasm`) | **AGPL-3.0** or **Commercial OEM** |
| **`bayan-guard`** | Unicode & terminal escape security firewall (Trojan Source `CVE-2021-42574`, `U+E0000–E007F` smuggling) | Coming in `v0.2.0` |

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

## Licensing

See [COMMERCIAL_LICENSE.md](COMMERCIAL_LICENSE.md) and [LICENSE](LICENSE) for the full Split-Licensing Policy.
