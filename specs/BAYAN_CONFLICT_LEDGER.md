> **Precedence Rule:** When this document and existing repository code disagree, follow the conventions in the existing code and report each inconsistency in your final reply.

# bayan — Canonical Conflict Ledger

Merged and deduplicated from Phase-1 ledger `F1–F20` and Phase-2/3 ledger `R1–R15`.
**These 32 decisions are authoritative.** Where the archive contradicts itself, implement the canonical column — never the superseded variant.
Legend: `T` test · `F` fuzz · `L` lint/CI · `I` invariant.

## A. Unicode, BiDi & Shaping

| # | Conflict | Canonical decision | Why | Enforce |
|---|---|---|---|---|
| C01 | R416/R470 class `U+060C`,`U+061B`,`U+061F` all **ON**; R1613 says `060C`=**CS**, `061B`/`061F`=**AL** | **R1613 wins** (matches UCD) | `060C` binds `١،٢` via W4; `؛`/`؟` are strong RTL. Blanket-ON breaks both | T (table self-check) |
| C02 | R108 says `U+FDFD` Bidi **ON** | **AL** (R1528/R1726 + UCD) | ON lets it drift neutrally instead of anchoring RTL | T |
| C03 | R107/R264/R537 say Tatweel `C`; R1252/R1445 prose says `D` | **`C` (Join_Causing)** | UCD lists `0640` in the 7-codepoint `C` set; `D` mislabels it as a letter | T |
| C04 | R1842 labels `U+06BA` **Dual_Joining** | **`R` (Right_Joining)** | Only 2 forms exist (`FB9E/FB9F`); its own text admits isolated/final only. `D` emits nonexistent initial/medial glyphs | T |
| C05 | R360/R1366 call `U+2028` Bidi **B**; R570 calls it **WS** | **`2028`=WS, `2029`=B, `0085`=B** | R570 matches UCD; treating 2028 as a paragraph break wrongly splits soft-wrapped paragraphs | T |
| C06 | R317 lumps `06DF–06E8` as `Mn` width 0 | **`06E5`/`06E6` = `Lm`, `U`, width 1**; `06E7`/`06E8` = `Mn`, width 0 | R1034/R1724 correct; the lump shifts Quranic columns | T |
| C07 | R314 wavers on `U+0649` ("non-joining or dual… actually R") | **`D` per UCD** (R469/R1450) | Classical word-final usage ≠ UCD property; `R` breaks Uyghur/Kazakh medial forms | T |
| C08 | R164 says `U+00AD` width **0**; R1365 says glibc/WT render **1** | **Host-calibrated**; default match Windows Terminal (1), expose override | Mismatch = 1-col cursor drift in TUIs | T (width differential) |
| C09 | R166 cap **16** vs 5×5 Kit default **4** | **Configurable, default 16**; tests assert overflow at cap/cap+1, not a magic constant | Rio precedent; 4 truncates legitimate stacked Quranic marks | T,F |
| C10 | R66/MD §3.1 (`DerivedJoiningType`) vs R314/R531 (`ArabicShaping` directly) | **DerivedJoiningType authoritative for `Joining_Type`**; ArabicShaping only for positional form offsets | UTC #188 deprecates the latter; raw file omits `T`/`U`/`@missing` | T |
| C11 | R235 conservation oracle uses **NFKC** vs R28 bans NFKC | NFKC allowed **only inside the test oracle**, applied **after** reverse-first; multiset comparison must account for Lam-Alef 2→1 | Otherwise the oracle itself encodes the `ولا→وال` bug | T |
| C12 | R11/R311 "Cascadia ships Arabic" vs R45/R1831 "Cascadia lacks Arabic" | **Both true at different ranges**: base `0600–06FF` covered; **Forms-B `FE70–FEFF` NOT** (`cascadia-code#717` open) | Doctor must assert base-block and Forms-A/B coverage separately | T (doctor) |
| C13 | R313 "PUA is `L` or `ON` depending on range" vs R1833 "PUA defaults to `L`" | **`L`**, width **1** for BMP `E000–F8FF` and Plane-15 `F0000–10FFFD` | Width 2 drifts Starship/Oh-My-Posh prompts by 1–4 cols | T |

## B. VT / Protocol

| # | Conflict | Canonical decision | Why | Enforce |
|---|---|---|---|---|
| C14 | `REP`: pass untouched (R153/R460) vs clamp + re-shape (R1711) | **R1711** | Unbounded `CSI 999999999b` OOMs; repeated Arabic must re-join | T,F |
| C15 | OSC 52 **read**: block (R401/R1008/R1382/R1547) vs "pass if host allows" (R1822) | **BLOCK reads unconditionally** | Clipboard exfiltration from untrusted child output; host policy is not a substitute | T |
| C16 | OSC 52 **write**: user-initiated only (R167) vs transparent child passthrough (R1822) | **Child writes pass by default**; **bayan's own writes** user-initiated only; `--strict-security` blocks both | Two different actors, not two rules | T |
| C17 | OSC/DCS caps: 64 KiB (R675/R1084) / 1 MiB (R1547) / 2 MiB (R1822) / 4 KiB (R1656) | **DCS query accumulator 4 KiB; OSC accumulator 2 MiB hard ceiling then stream; host OSC 52 payload ≈100 KB → chunk/Win32 fallback** | Separates parser memory safety from host clipboard policy | T,F |
| C18 | Sync watchdog 1 s (R40/R222/R472) vs 100 ms (R1235) | **1 s** | Matches spec + tmux 3.7; 100 ms is multiplexer-local | T (synctest) |
| C19 | Frame timing 4–10 ms (R69) / 4–8 ms (R734/R1019/R1192) / 16 ms (R1334/R1491/R1515) | **16 ms frame tick + 4–8 ms token coalescing inside it + 4–10 ms patient prompt flush**; immediate flush on `\n`, `OSC 133;B`, `CSI 6n`, `2026l`, tiny echo | Three different timers, not three values | T (synctest) |
| C20 | Resize debounce 16 (R1169) / 16–20 (R1314) / 20 (R1245/R1434/R1554) / 16–30 ms (R1739) | **20 ms**, always apply latest `(cols,rows)` | Middle of observed range; storm-safe | T |
| C21 | G0 DEC graphics: pass unchanged (R160/R458) vs map `q→─` (R1128) | **Track G0 state and map to Unicode in the shadow grid** so barriers work; emit either form to host | Barriers need real box codepoints; legacy ACS fix requires mapping | T |
| C22 | HPA final byte written `CSI Ps \` (R1713) | **Backtick `0x60`** (`CSI Ps ` + backtick) | ECMA-48 HPA; `\` is not a CSI final byte — archive typo | T |
| C23 | CSI param cap 16 (R674) vs 32 for long SGR (R1719) | **16 default, 32 for SGR chains**; values saturate at **65535**; ≤2 intermediates; excess params discarded but bytes consumed to final | Prevents int32 wrap and parser desync | T,F |

## C. OS, Build & Test Budgets

| # | Conflict | Canonical decision | Why | Enforce |
|---|---|---|---|---|
| C24 | Read buffer 64 KiB (R145/R344) vs 32 KiB (R1379/R1858) | **Pipe size hint 64 KiB; read scratch 32 KiB** | Different objects | I |
| C25 | Pool discard cap 64 KiB (R503/R1379) vs 16 KiB (R1851) | **64 KiB** | Aligns with pipe hint; 16 KiB thrashes on burst | T (alloc/RSS) |
| C26 | ASCII budget <0.5 µs/row (R763/R1101/R1208) vs <50 ns/80 chars (R1855) | **Gate: <0.5 µs/row, 0 allocs/op**; 50 ns is the SWAR scan alone, not the row pipeline | Two scopes | T |
| C27 | Startup <10 ms (R290/R1009) vs <8 ms (R1738/R1903) vs `--version` <2 ms (R488) | **<10 ms cold start, <3 ms `--version`/`--help`** | Tiered | T (hyperfine) |
| C28 | Coverage ≥90% branch (R1096) vs ≥80% statement (R1480/R1668) | **≥80% statement repo-wide, ≥90% branch on bidi/shaper** | Both apply, different metrics | L |
| C29 | Scrollback 2,000 (R283) vs 10,000 (R1151/R1551); per-line 16,384 cells (R1159) vs 64 KiB (R1557) | **10,000 rows / 64 MiB total / 64 KiB per line** | Later ring design supersedes | T,I |
| C30 | R175/R385/R1757 recommend `-s -w`; R581/R1281/R1572 ban it | **No `-s -w`, no UPX/garble on Windows**; keep `-trimpath`; strip OK on Linux/macOS | Defender `Wacatac!ml` + broken crash symbolization | L (build-flag check) |
| C31 | R49 "stay active in `1049h` for AI CLIs" vs R95/R1204/R201/R205/R206 "bypass on `1049h`" | **`1049h` alone is not the discriminator**: default bypass; stay active only for explicit AI-TUI allowlist (`claude`,`codex`,`gemini`) or `--tui` | Process/profile identity + `2026` framing decides | T |
| C32 | R91 mandates `BREAKAWAY_OK`; R1085/R1309/R1732 require deliberate choice | **`BREAKAWAY_OK` for interactive shells** (protect detached dev servers); **strict containment for CI/timed runs**; handle nested-job `ERROR_ACCESS_DENIED` | opencode#64457 killed users' detached servers | T |

## D. Clarifications (not conflicts — do not "resolve" these)
- Go 1.24 **stdlib** `unicode.Version = 15.0.0` while **`x/text`** ships `tables17.0.0.go`. Different modules. The trap is *mixing* them; pin one UCD for generated tables. [MD §3.1 vs R31] [L]
- `U+200C` ZWNJ is `Joining_Type=U`; `U+200D` ZWJ is `Joining_Type=C`. Both `BN`, width 0. The dual role of ZWJ (Arabic join-causing vs emoji glue) is real, not a contradiction. [R1254, R1835] [T]
- `OSC 9` carries three distinct payloads: `9;<msg>` (iTerm notification), `9;4;state;pct` (WT progress), `9;9;<cwd>` (WT CWD). Disambiguate on the second parameter. [R88, R226, R514, R1824] [T]
