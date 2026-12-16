# Bayan v2 Commercial & Split-Licensing Terms

**Repository:** `https://github.com/Mido191020/bayan-v2`  
**Effective Date:** December 2026

Bayan v2 uses a **Split Licensing Architecture** designed to keep the command-line tool free and frictionless for all developers while sustaining long-term maintenance through commercial SDK licensing.

---

## 1. Command-Line Proxy (`cmd/bayan`) — MIT / Apache-2.0
The `bayan` CLI binary and wrapper (`bayan claude`, `bayan pwsh`, `bayan gemini`, `bayan psql`, `bayan git`) are licensed under the **MIT License** (or **Apache-2.0**).
- Free for personal, academic, open-source, and commercial internal use.
- Zero copyleft obligations when invoked as a CLI tool.

## 2. Embeddable Libraries (`pkg/bidi`, `pkg/shaper`, `@bayan/xterm-rtl-addon`) — Dual License
The embeddable Go packages and `wasip1/wasm` browser-terminal modules are dual-licensed:
1. **Open Source License (AGPL-3.0):** Free to use in open-source projects distributed under AGPL-3.0-compatible terms. *(Note: Any core standards modules funded by NLnet Foundation grants are available under an OSI-approved license in accordance with NLnet grant terms.)*
2. **Commercial OEM License:** Required if you embed `pkg/bidi`, `pkg/shaper`, or `@bayan/xterm-rtl-addon` into a proprietary, closed-source, or commercial SaaS product (such as a web terminal, SSH client, IDE, or hosted AI-TUI) without releasing your source code under AGPL-3.0.

### Commercial OEM Tiers
- **Indie / Seed OEM (<10 developers):** $1,500 / year
- **Growth OEM (per product):** $6,000 / year
- **Enterprise OEM (unlimited seats + NBD SLA):** $18,000 / year

To purchase a Commercial OEM License or request a 30-day evaluation key, contact the maintainer via GitHub (`github.com/Mido191020/bayan-v2`) or checkout via our Merchant of Record (Paddle / Polar.sh).
