# 01 — System Design, C4 Diagrams & ATAM Quality Scenarios (Bayan v2)

> **Normative Language:** `MUST`, `MUST NOT`, `SHALL`, `SHOULD`, `MAY` per RFC 2119.
> **Locked Baselines:** `U+FDFD=AL` (`width=1`, `FlagWideAnomaly`), `maxCombining=16` (configurable `4..16`), `UnicodeVersion="18.0.0"`, Windows `-s -w`/UPX/garble **banned**, ASCII fast-path `< 500 ns/row` (`0 allocs/op`), `DEC 2026` watchdog `1 s`, Scrollback `10,000` rows.

---

## 1. C4 Model Architecture Diagrams

### 1.1 Level 1 — System Context

```mermaid
flowchart LR
    User["End User / Screen Reader\n(Narrator, NVDA, Orca, Braille)"]
    HostTTY["Host Terminal Emulator\n(Windows Terminal, conhost, Alacritty, Kitty, VS Code)"]
    Bayan["Bayan v2 Proxy\n(bayan-v2 CLI)"]
    ChildCLI["Child CLI / AI-TUI\n(claude, codex, gemini, psql, git, bash, pwsh)"]
    Clipboard["OS / Host Clipboard\n(OSC 52 / Win32 OpenClipboard)"]

    User <-->|"Keystrokes, Ctrl+Y, Spoken/Braille UTF-8"| HostTTY
    HostTTY <-->|"VT500 / SGR / Mouse / Resize"| Bayan
    Bayan <-->|"OS PTY / ConPTY Byte Stream"| ChildCLI
    Bayan -->|"Ctrl+Y Logical Copy (<=100 KiB OSC 52 / Win32)"| Clipboard
```

### 1.2 Level 2 — Container & Process Topology

```mermaid
flowchart TB
    subgraph HostProcess["Host Terminal Process"]
        HostIn["Host Stdin (Win32 Console / Unix TTY)"]
        HostOut["Host Stdout (VT / WriteConsoleW)"]
    end

    subgraph BayanProcess["Bayan v2 Process (CGO_ENABLED=0, 3-Goroutine Lock-Free)"]
        G1["G1: Stdin Pump & Hotkey Router\n(atomic.Pointer[RuntimeConfig])"]
        G2["G2: Output Pipeline\n(VT500 -> Grid -> Security -> Isolate -> Shaper -> BiDi -> Render)"]
        G3["G3: Resize, Signal & Teardown Coordinator\n(20 ms debounce, Context, 5 s ConPTY watchdog)"]
    end

    subgraph KernelPTY["OS Pseudo-Terminal Boundary"]
        PTY["Windows ConPTY (HPCON + Job Object)\nOR Unix /dev/ptmx (O_NONBLOCK + IUTF8)"]
    end

    subgraph ChildProcess["Child Process Tree"]
        Child["Child CLI + Grandchildren"]
    end

    HostIn -->|"ReadConsoleInputW / raw termios"| G1
    G1 -->|"Session.Write (verbatim stdin)"| PTY
    G1 -.->|"atomic.Pointer swap + redrawCh"| G2
    PTY -->|"Session.Read (32 KiB scratch)"| G2
    G2 -->|"Single writeFull (<=256 KiB)"| HostOut
    G3 -->|"Session.Resize / Wait / CancelIoEx"| PTY
```

### 1.3 Level 3 — Component DAG (5 Layers, Zero Cycles)

```mermaid
flowchart TD
    CMD["cmd/bayan-v2"] --> ENG["internal/engine"]
    PAR["internal/parity"] --> ENG
    PAR --> VT["internal/vt"]
    PAR --> GRD["internal/grid"]
    PAR --> REN["internal/render"]
    ENG --> CON["internal/conpty"]
    ENG --> PTY["internal/pty"]
    ENG --> A11Y["internal/a11y"]
    ENG --> REN
    ENG --> VT
    ENG --> GRD
    ENG --> BID["internal/bidi"]
    ENG --> SHP["internal/shaper"]
    CON --> PTY
    REN --> GRD
    REN --> ISO["internal/isolate"]
    REN --> SEC["internal/security"]
    REN --> SHP["internal/shaper"]
    REN --> BID["internal/bidi"]
    REN --> WID["internal/width"]
    VT --> GRD
    VT --> SEC
    VT --> WID
    SEC --> UCD["internal/ucd"]
    GRD --> WID
    ISO --> WID
    SHP --> UCD["internal/ucd"]
    BID --> UCD
    WID --> UCD
    GEN["cmd/gen-ucd (L0 Offline)"] -.->|"go generate"| UCD
```

---

## 2. End-to-End Byte Pipeline (Data Flow)

```mermaid
flowchart LR
    R["1. PTY Read\n(32 KiB scratch)"] --> U["2. UTF-8 First\n(3-byte carryover,\nno raw 8-bit C1)"]
    U --> VT["3. VT500 FSM\n(CSI/OSC/DCS/APC;\nstream >128 KiB)"]
    VT --> G["4. Grid Screen\n(Cell<=24B, Ring,\nDirtyRows bitset)"]
    G --> SEC["5. Security\n(strip E0000-E007F,\nclose RLO, cap 16 Mn)"]
    SEC --> ISO["6. Isolate\n(barriers, ``` fence,\nLRI..PDI tokens)"]
    ISO --> SHP["7. Shaper\n(NFC, 8-script join,\nLam+Mn*+Alef)"]
    SHP --> BIDI["8. BiDi UAX #9\n(SWAR <0x80 skip;\nX1-I2 para, L1-L4 row)"]
    BIDI --> OUT["9. Diff Render\n(8 ms coalesce / 16 ms tick\n/ 1 s DEC 2026)"]
```

1. **VT500 Ingest:** Bytes `< 0x80` bypass `utf8.DecodeRune`. Bytes `>= 0x80` MUST complete UTF-8 decoding before control dispatch so `0xD8 0x9C` (`U+061C`) never triggers `ST` (`0x9C`).
2. **Grid Mutation:** `Screen` stores logical runes in `Cell.Logical` (`<= 24 B`), keeping `Ctrl+Y` and `--a11y` lossless.
3. **Render Pass (Dirty Rows Only):**
   - If `AltTier == 1` (editors/pagers), bypass shaping/BiDi completely.
   - If `A11yLogical == true`, emit `Cell.Logical` verbatim (`0` Presentation Forms).
   - Otherwise: `SanitizeLine` → `SplitBarriers` / `PreIsolate` → `ShapeLogical` (before BiDi & SGR split) → `WrapLogical` → `ResolveParagraph` (`X1–I2`) → `ReorderVisualLine` (`L1–L4`) → SGR/OSC-8 diff emit.

### 2.1 Windows `ConHost` / `ConDrv.sys` IOCTL Redraw-Storm Rationale

On Windows, every `WriteFile` / `WriteConsoleW` call to a ConPTY/console handle crosses the user-kernel boundary via `ConDrv.sys` IOCTL packets into `conhost.exe` (and subsequently DirectWrite/AtlasEngine in Windows Terminal). Emitting unbuffered per-glyph or per-row writes during streaming AI CLI output (`100+` tokens/s) or `DEC 2026` frames triggers a `ConDrv.sys` IOCTL redraw storm:
- Kernel-user context-switch overhead dominates CPU time and saturates `conhost.exe`'s message queue.
- Partial mid-word or mid-line updates cause visible RTL flicker and cursor-position tearing.
- Therefore, `G2` MUST coalesce dirty rows over an `8–16 ms` window (`4–10 ms` patient prompt flush, `C19`) and flush the entire frame diff in **one** contiguous `outBuf` `writeFull` call (`<= 256 KiB`), cutting `ConDrv.sys` IOCTLs by `10x–100x` while preserving `p99 < 16 ms` responsiveness.

---

## 3. SEI ATAM 6-Tuple Quality Scenarios

Every quality requirement in Bayan v2 MUST be expressed as an ATAM 6-Tuple and backed by an automated test or benchmark.

| ID | Attribute | Source | Stimulus | Artifact | Environment | Response | Response Measure |
|---|---|---|---|---|---|---|---|
| **ATAM-1** | **ASCII Fast-Path Latency** | Child PTY stdout | `80`-column pure-ASCII row (`< 0x80`) | `internal/bidi` + `internal/render` | `go test -bench` (no `-race`), steady state | 8-byte SWAR scan skips UAX #9 and shaping | `< 500 ns/row` AND `0 allocs/op` (`testing.AllocsPerRun == 0`) |
| **ATAM-2** | **BiDi Steady-State Alloc** | Child PTY stdout | Mixed Arabic/English line with `<= 16` BiDi runs | `internal/bidi.ResolveParagraph` + `ReorderVisualLine` | Steady-state `Scratch` reuse (no `-race`) | Uses inline `[127]` stack, `[63]` bracket stack, `[16]Run` | `0 allocs/op` (`testing.AllocsPerRun == 0`) |
| **ATAM-3** | **Mixed Frame Render Budget** | `G2` render tick | `80×24` dirty screen with mixed Arabic, emoji, SGR, and `│` tables | `internal/render.Emitter` | `16 ms` (`60 Hz`) frame budget | Diffs dirty rows and emits single `outBuf` write | `< 2 ms` per `80×24` frame |
| **ATAM-4** | **Cold Start Latency** | Interactive user | Launches `bayan-v2 --version` or `bayan-v2 <cmd>` | `cmd/bayan-v2` + `internal/a11y` | Cold OS process, `zero init()` | Lazy `sync.OnceValue` detection, static `.rodata` UCD | `< 10 ms` cold wrap start; `< 3 ms` `--version`/`--help` (`hyperfine`) |
| **ATAM-5** | **Flood Memory & RSS Cap** | Rogue child (`yes` / `100 MB` flood) | `100 MB/s` mixed UTF-8 + CSI flood for `5 s` | `G2` + `internal/grid.ScrollbackRing` | `10,000`-row ring, `64 KiB` pool cap | Discards buffers `> 64 KiB`, coalesces `8–16 ms`, evicts ring | RSS `< 20 MiB` (hard gate `< 30 MiB`); `ScrollbackRing <= 64 MiB` |
| **ATAM-6** | **Input Priority Responsiveness** | Interactive user | Presses `Ctrl+C` or types during `100 MB/s` stdout flood | `G1` Stdin Pump | Dual-goroutine lock-free topology | `G1` writes to `Session` without waiting on `G2` | `p99 < 16 ms` (`< 1 ms` typical) host-to-PTY delivery |
| **ATAM-7** | **UCD 18.0.0 Conformance** | CI Oracle | `BidiTest.txt` (`770,241`) + `BidiCharacterTest.txt` (`91,707`) + `UTC #189` | `internal/ucd` + `internal/bidi` | Offline UCD `18.0.0` test suite | Evaluates all `861,948` vectors | `100.00%` pass (`0` failures, `0` skips) |
| **ATAM-8** | **ConPTY Teardown Determinism** | Child exit + orphan grandchild | Grandchild holds stdout pipe handle open after child exits | `internal/conpty` | `windows-latest` CI | Concurrent drain + `250 ms` grace + `5 s` `CancelIoEx` watchdog | Unblocks and cleans up within `5.2 s`, `0` goroutine leaks |
| **ATAM-9** | **Chunk-Size Invariance** | Adversarial PTY fragmentation | Replays `internal/parity/testdata/torture_100.json` at `[1, 7, 64, 4096]`-byte chunks | `internal/vt` + `internal/grid` + `internal/render` | `TestChunkInvariance` | Carryover buffers preserve UTF-8, CSI, OSC, and fences | Byte-identical final grid & visual output across all 4 chunk sizes |
