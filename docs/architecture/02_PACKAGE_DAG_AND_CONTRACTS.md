# 02 — Package DAG, Memory Math & Component Design Cards (Bayan v2)

> **Normative Language:** `MUST`, `MUST NOT`, `SHALL`, `SHOULD`, `MAY` per RFC 2119.
> **Hard Purity Rules:** `CGO_ENABLED=0`, zero `net/http`, zero `init()`, zero `//go:linkname`, zero `fmt.Print*` in `internal/*`, `os.Exit` only in `cmd/*`, `unsafe` strictly confined to `internal/conpty` and `internal/pty`.

---

## 1. Strict 5-Layer Package DAG

| Layer | Packages | Allowed Internal Dependencies |
|---|---|---|
| **L0: Codegen** | `cmd/gen-ucd` | None (offline build-time generator emitting `internal/ucd`) |
| **L1: Unicode & Text Core** | `internal/ucd` | None |
| **L1: BiDi, Shaper, Width** | `internal/bidi`, `internal/shaper`, `internal/width` | `internal/ucd` only (`bidi` MAY NOT import `shaper` or `width`) |
| **L2: Grid, Security, Isolate, VT, Render** | `internal/grid`, `internal/security`, `internal/isolate`, `internal/vt`, `internal/render` | `L1` + lower `L2` (`grid`->`width`; `isolate`->`width`; `vt`->`grid`,`security`; `render`->`L1`+`L2`). MUST NOT import `conpty`, `pty`, `a11y`. |
| **L3: OS PTY & A11y** | `internal/pty`, `internal/conpty`, `internal/a11y` | `conpty`->`pty`; `pty`/`a11y` have zero `L1`/`L2` deps |
| **L4: Engine, Parity & CLI** | `internal/engine`, `internal/parity`, `cmd/bayan-v2` | `engine`->`L1..L3`; `parity`->`engine`,`L1..L2`; `cmd/bayan-v2`->`L4` |

---

## 2. `Cell <= 24 B` Pointer-First Byte-Offset Proof (`amd64` / `arm64`)

Pointer-first ordering places all GC-traced fields at the lowest offsets so Go's GC bitmap (`ptrdata = 16`) stops scanning after byte 15, eliminating 33% of struct GC scan work. `unique.Handle[T]` occupies `8 B` (a runtime weak-pointer handle) and yields `~0.45 ns` style/hyperlink equality comparisons:

| Offset | Field | Type | Bytes | Alignment | Padding | GC Pointer? |
|---|---|---|---|---|---|---|
| `0..7` | `Style` | `unique.Handle[Style]` | `8` | `8` | `0` | **Yes** (`*Style` handle) |
| `8..15` | `Link` | `unique.Handle[Hyperlink]` | `8` | `8` | `0` | **Yes** (`*Hyperlink` handle) |
| `16..19` | `Logical` | `rune` (`int32`) | `4` | `4` | `0` | No (tail after `ptrdata`) |
| `20..21` | `MarkIdx` | `uint16` | `2` | `2` | `0` | No |
| `22` | `Width` | `uint8` | `1` | `1` | `0` | No |
| `23` | `Flags` | `uint8` | `1` | `1` | `0` | No |
| **Total** | **`Cell`** | `struct` | **`24 B`** | `8` | **`0 B`** | `ptrdata = 16 B` |

---

## 3. Component Design Cards (All 14 Packages)

### Component: `internal/ucd`

1. **Single Responsibility & Explicit Non-Goals**
   - Responsibility: `internal/ucd` SHALL provide branchless `O(1)` `.rodata` lookups for pinned Unicode `18.0.0` `BidiClass`, `JoiningType`, `BidiMirroring`, `BidiBrackets`, `PresForms`, `EastAsianWidth`, `GraphemeBreakProperty`, and `LineBreak`.
   - Non-Goals: MUST NOT parse UCD `.txt` files at runtime, call Go stdlib `unicode` (`15.0.0`) for BiDi/joining/width, or contain `init()` functions.
2. **Public Contracts & Invariants**
   - Go Signatures:
     ```go
     const UnicodeVersion = "18.0.0"
     func LookupPacked(r rune) uint8
     func ClassOf(r rune) BidiClass
     func JoiningOf(r rune) JoiningType
     func MirrorOf(r rune) (rune, bool)
     func BracketOf(r rune) BracketInfo
     func PresFormOf(r rune) (PresForm, bool)
     ```
   - Pre-Conditions / Post-Conditions: Any `rune` (including invalid `> 0x10FFFF` or negative) returns a valid `BidiClass`/`JoiningType` without panic. `U+FDFD` MUST return `AL`.
3. **Memory Layout & Allocation Budget**
   - Struct Layout: `arabicBlockFast [256]uint8` (256 B, 0 ptrs) + `bidiJoinStage1 [4352]uint16` + `bidiJoinStage2 [][256]uint8` (`< 120 KiB` total `.rodata`, zero GC pointers).
   - Hot-Path Budget: `0 allocs/op`, `~1.5 ns/lookup`, `< 80` AST nodes in `LookupPacked` for compiler inlining.
4. **Dependency DAG Rules (`.go-arch-lint.yml`)**
   - Allowed Imports: None (or `ucd` self-contained).
   - Forbidden Imports: All `internal/*`, `net/http`, `fmt`, `unsafe`, `os`.
5. **State Machine / Data Flow**
   - `r in [0x0600, 0x06FF]` → `arabicBlockFast[r-0x0600]` → else `uint32(r) > 0x10FFFF` → `L` → else `bidiJoinStage2[bidiJoinStage1[r>>8]][uint8(r)]`.
6. **Failure Mode & Effects Analysis (FMEA)**
   - `Table drift vs UCD 18.0.0 | Hand-edited table | Wrong BiDi/joining | go generate --check | Regenerate via cmd/gen-ucd | TestGeneratedTablesSanity`
7. **ATAM Quality Scenario & External Oracle**
   - ATAM: `(CI, Lookup U+FDFD / U+0870 / U+06E5, internal/ucd, UCD 18.0.0, returns exact class, 0 allocs & < 2 ns)`
   - Ground-Truth Oracle: UCD `18.0.0` `DerivedBidiClass.txt`, `DerivedJoiningType.txt`, `BidiBrackets.txt`, `BidiMirroring.txt`.
8. **Executable CI Fitness Function**
   - `go generate ./... && git diff --exit-code && go test -run TestGeneratedTablesSanity -count=1 ./internal/ucd`

---

### Component: `internal/bidi`

1. **Single Responsibility & Explicit Non-Goals**
   - Responsibility: `internal/bidi` SHALL execute UAX #9 Rev 52 (`P1–P3`, `X1–I2` per logical paragraph; `L1–L4` per wrapped visual line) and `VisualToLogical` clipboard recovery.
   - Non-Goals: MUST NOT perform contextual Arabic shaping, `NFKC`/`NFKD` normalization, or gate fast-path on `ContainsArabic`.
2. **Public Contracts & Invariants**
   - Go Signatures:
     ```go
     func IsPureASCII(b []byte) bool
     func ResolveParagraph(runes []rune, base Dir, s *Scratch) ParagraphResult
     func ReorderVisualLine(paraRunes []rune, para ParagraphResult, lineStart, lineEnd int, clusterStarts []bool, s *Scratch) LineResult
     func VisualToLogical(visual string) string
     ```
   - Pre/Post: `len(para.Levels) == len(runes)`; `L2` reversals preserve `clusterStarts` atomicity; `U+FD3E`/`U+FD3F` are NEVER L4-mirrored.
3. **Memory Layout & Allocation Budget**
   - `Scratch` struct: `stack [127]stackEntry` (381 B, 0 ptrs), `brackets [63]bracketEntry` (1008 B, 0 ptrs), `pairs [63]bracketPair` (1008 B, 0 ptrs), `runBuf [16]Run` (384 B, 0 ptrs), followed by reusable slices (`origTypes`, `workTypes`, `levels`, `isoSeqIdx`, `visualOrder`, `mirrorRunes`, shrunk if `cap > 4096`).
   - Hot-Path Budget: `0 allocs/op` on ASCII (`< 500 ns/row` via 8-byte SWAR) and `<= 16`-run BiDi.
4. **Dependency DAG Rules (`.go-arch-lint.yml`)**
   - Allowed Imports: `encoding/binary`, `slices`, `internal/ucd`.
   - Forbidden Imports: `internal/shaper`, `internal/width`, `internal/vt`, `net/http`, `fmt`, `unsafe`.
5. **State Machine / Data Flow**
   - `IsPureASCII` SWAR `<0x80` → fast `AllLTR` OR `P2/P3` → `X1–X8` (`MaxDepth=125`, `MaxBrackets=63`) → `X9–X10` IRS → `W1–W7` → `N0–N2` → `I1–I2` → per-row `L1–L4`.
6. **Failure Mode & Effects Analysis (FMEA)**
   - `Deep isolate/bracket bomb | >125 isolates or >63 brackets | Stack overflow / OOM | Cap checks | Increment overflow counts / stop N0 | TestUTC189 & FuzzBidi`
7. **ATAM Quality Scenario & External Oracle**
   - ATAM: `(PTY stdout, 80-col ASCII or <=16-run BiDi, internal/bidi, steady state, resolves levels, 0 allocs/op & <500 ns ASCII)`
   - Ground-Truth Oracle: UCD `18.0.0` `BidiTest.txt` (770,241) + `BidiCharacterTest.txt` (91,707) + `UTC #189 C1–C3/J1–J2`.
8. **Executable CI Fitness Function**
   - `go test -run 'TestUCD|TestUTC189' -count=1 ./internal/bidi`

---

### Component: `internal/shaper`

1. **Single Responsibility & Explicit Non-Goals**
   - Responsibility: `internal/shaper` SHALL perform conditional `NFC` folding, 8-script Perso-Arabic contextual joining (`U+FE70–FEFC` & Forms-A), `Lam+[Mn*]+Alef` ligatures, `UnshapePresentationForms`, and `NormalizeForSearch`.
   - Non-Goals: MUST NOT run `NFKC`/`NFKD` on terminal or clipboard output, MUST NOT emit `?`/`U+FFFD`/`0x0000` for unmapped Extended Arabic, and MUST NOT reorder visually.
2. **Public Contracts & Invariants**
   - Go Signatures:
     ```go
     func ShapeLogical(in []rune, opts Options, out []ShapedGlyph) ShapeResult
     func UnshapePresentationForms(in []rune, out []rune) []rune
     func NormalizeForSearch(in string, foldYehTeh bool) string
     ```
   - Pre/Post: Every `ShapedGlyph.LogIndex` maps to a valid index in `in`; `ModeLogical` emits zero `U+FE70–FEFF` forms.
3. **Memory Layout & Allocation Budget**
   - `ShapedGlyph`: `LogIndex` (8 B, off 0), `Rune` (4 B, off 8), `CellWidth` (1 B, off 12), `Flags` (1 B, off 13) — `16 B` total (`0` wasted mid-struct padding), **0 GC pointers**.
   - Hot-Path Budget: `0 allocs/op` when caller supplies reusable `out` slice.
4. **Dependency DAG Rules (`.go-arch-lint.yml`)**
   - Allowed Imports: `internal/ucd`.
   - Forbidden Imports: `internal/bidi`, `internal/width`, `internal/vt`, `net/http`, `fmt`, `unsafe`.
5. **State Machine / Data Flow**
   - `ModeLogical` check → BOM index-0 strip → conditional `NFC` (`r >= 0x064B`) → `JoinT`-skipping neighbor scan → `Lam+[T*]+Alef` lookahead (`CollapsedCells++`) → base passthrough fallback.
6. **Failure Mode & Effects Analysis (FMEA)**
   - `Unmapped Extended Arabic | 0750–077F / 0870–08FF / 1EE00 | '?' or NUL corruption | PresForm[idx]==0 check | Pass base codepoint verbatim | TestShaperExtendedPassthrough`
7. **ATAM Quality Scenario & External Oracle**
   - ATAM: `(Render, Arabic logical run with Lam+Fatha+Alef, internal/shaper, steady state, emits U+FEF7+Fatha, CollapsedCells=1 & 0 allocs)`
   - Ground-Truth Oracle: `torture_100.json` (`S1–S6`), `DerivedJoiningType.txt`, Metamorphic `VisualToLogical` round-trip.
8. **Executable CI Fitness Function**
   - `go test -race -count=1 ./internal/shaper`

---

### Component: `internal/width`

1. **Single Responsibility & Explicit Non-Goals**
   - Responsibility: `internal/width` SHALL segment `UAX #29` Rev 47 grapheme clusters (`iter.Seq[Cluster]`), compute `UAX #11` cell widths (`{0, 1, 2}`), and perform `UAX #14` logical pre-wrap and cluster-safe truncation.
   - Non-Goals: MUST NOT import `rivo/uniseg` in production builds or split `Emoji_ZWJ` / `Regional_Indicator` / `Mn` marks across cells.
2. **Public Contracts & Invariants**
   - Go Signatures:
     ```go
     func Clusters(runes []rune, opts Options) iter.Seq[Cluster]
     func RuneWidth(r rune, opts Options) uint8
     func StringWidth(s string, opts Options) int
     func WrapLogical(runes []rune, maxCols int, opts Options, breaksOut []int) []int
     func Truncate(runes []rune, maxCols int, ellipsis rune, opts Options) []rune
     ```
   - Pre/Post: `Cluster.Width` is always in `{0, 1, 2}`; `U+2500–257F` is always width `1`; `U+06E5/06E6` and `U+06DD` and `U+FDFD` are width `1`.
3. **Memory Layout & Allocation Budget**
   - `Cluster`: `Start` (8 B), `End` (8 B), `Width` (1 B), `Flags` (1 B) — `24 B`, **0 GC pointers**.
   - Hot-Path Budget: `0 allocs/op` via `iter.Seq[Cluster]` and caller-owned `breaksOut`.
4. **Dependency DAG Rules (`.go-arch-lint.yml`)**
   - Allowed Imports: `iter`, `internal/ucd`.
   - Forbidden Imports: `github.com/rivo/uniseg`, `internal/bidi`, `internal/shaper`, `net/http`, `fmt`, `unsafe`.
5. **State Machine / Data Flow**
   - `UAX #29` state (`GB3..GB13`) distinguishes Arabic `ZWJ` (`!ExtPict` → break after `ZWJ`) from `Emoji_ZWJ` (`ExtPict` → join, width 2).
6. **Failure Mode & Effects Analysis (FMEA)**
   - `Box-drawing EAW=A drift | CJK AmbiguousWide=true | Misaligned │ borders | Force U+2500-257F=1 | Override EAW for box-drawing | TestBoxDrawingWidthAlwaysOne`
7. **ATAM Quality Scenario & External Oracle**
   - ATAM: `(Grid/Isolate, mixed Arabic+Emoji+ZWJ, internal/width, steady state, yields clusters, 0 allocs/op)`
   - Ground-Truth Oracle: UCD `18.0.0` `GraphemeBreakTest.txt` + `EastAsianWidth.txt`.
8. **Executable CI Fitness Function**
   - `go test -race -count=1 ./internal/width`

---

### Component: `internal/grid`

1. **Single Responsibility & Explicit Non-Goals**
   - Responsibility: `internal/grid` SHALL maintain the contiguous 2D `Screen` (`Cells`, `RowMeta`, `DirtyRows` bitset, `TabStops`, `DECSTBM`/`DECSLRM`, `pendingWrap`) and bounded `ScrollbackRing` (`10,000` rows / `64 MiB`).
   - Non-Goals: MUST NOT perform BiDi reordering, Arabic shaping, VT parsing, or emit host ANSI bytes.
2. **Public Contracts & Invariants**
   - Go Signatures:
     ```go
     func NewScreen(rows, cols int) *Screen
     func (s *Screen) PutCell(r rune, width uint8, style unique.Handle[Style], link unique.Handle[Hyperlink])
     func (s *Screen) Resize(rows, cols int)
     func (r *ScrollbackRing) Push(line ScrollbackLine)
     ```
   - Pre/Post: Overwriting half of a `CellWideLead`/`CellWideSpacer` pair clears the orphan; `ScrollbackRing.CurBytes <= 64 MiB`.
   - Evicted-Cursor-State Isolation (`GHSA-w9q4-5jvv-mcv4`): Saved/active cursor coordinates and wrap-pending flags MUST be clamped/reset whenever the referenced scrollback row is evicted from `ScrollbackRing`, preventing stale-row dereference or cross-screen cursor corruption.
3. **Memory Layout & Allocation Budget**
   - `Cell`: `24 B` pointer-first (`Style` 0..7, `Link` 8..15, `Logical` 16..19, `MarkIdx` 20..21, `Width` 22, `Flags` 23, `0 B` padding).
   - `ScrollbackRing`: `Lines` cap `10,000`, per-line cap `16,384` cells / `64 KiB`, total `<= 64 MiB`.
4. **Dependency DAG Rules (`.go-arch-lint.yml`)**
   - Allowed Imports: `math/bits`, `unique`, `internal/width`.
   - Forbidden Imports: `internal/vt`, `internal/render`, `internal/conpty`, `internal/pty`, `net/http`, `fmt`, `unsafe`.
5. **State Machine / Data Flow**
   - `PutCell` → check `PendingWrap` (`xenl`) → clear orphan wide cell if needed → write `Cell` → set `DirtyRows` bit → advance `CurCol` or set `PendingWrap`.
6. **Failure Mode & Effects Analysis (FMEA)**
   - `Scrollback OOM | 100 MB flood of long lines | >64 MiB RAM | ByteBudget check | Evict oldest ring lines | TestScrollbackByteBudget`
   - `Evicted cursor state (GHSA-w9q4-5jvv-mcv4) | Saved cursor references evicted scrollback row | Stale pointer / wrong cursor restore | Ring eviction hook | Clamp/reset saved cursor on eviction | TestGridEvictedCursorIsolation`
7. **ATAM Quality Scenario & External Oracle**
   - ATAM: `(VT, 100 MB flood, internal/grid, 10k-row ring, evicts oldest lines, ScrollbackRing <= 64 MiB)`
   - Ground-Truth Oracle: `V5` (`pendingWrap`, `BCE`, orphan wide clear) + `torture_100.json`.
8. **Executable CI Fitness Function**
   - `go test -race -count=1 ./internal/grid`

---

### Component: `internal/security`

1. **Single Responsibility & Explicit Non-Goals**
   - Responsibility: `internal/security` SHALL strip `U+E0000–E007F` smuggling tags, close unbalanced `RLO`/`LRO`/`RLE`/`LRE`/`RLI`/`LRI` at EOL (`CVE-2021-42574`), cap combining marks at `maxCombining` (default `16`, configurable `4..16`), sanitize `CWE-150` control runes in OSC strings, and validate `OSC 8` URIs.
   - Non-Goals: MUST NOT execute `OSC 52 ?` reads or alter valid Arabic/emoji clusters within the `maxCombining` cap.
2. **Public Contracts & Invariants**
   - Go Signatures:
     ```go
     func SanitizeLine(runes []rune, maxCombining int, warnSpoof bool, out []rune) SanitizeResult
     func SanitizeControlRunes(s string) string
     func ValidateOSC8URI(uri string) bool
     ```
   - Pre/Post: Output of `SanitizeLine` contains zero `U+E0000–E007F` and zero unbalanced directional overrides.
3. **Memory Layout & Allocation Budget**
   - `SanitizeResult`: `Runes` (24 B, ptr), `SpoofOffsets` (24 B, ptr), `StrippedTags` (8 B), `CappedMarks` (8 B), `ClosedOverride` (1 B) — pointers first.
   - Hot-Path Budget: `0 allocs/op` when `out` is reused and `warnSpoof == false`.
4. **Dependency DAG Rules (`.go-arch-lint.yml`)**
   - Allowed Imports: `strings`, `internal/ucd`.
   - Forbidden Imports: `internal/vt`, `internal/grid`, `net/http`, `fmt`, `unsafe`.
5. **State Machine / Data Flow**
   - Single-pass rune scan: track override/isolate depth → drop `E0000..E007F` → clamp consecutive `Mn` marks at `maxCombining` → append `PDF`/`PDI` at EOL.
6. **Failure Mode & Effects Analysis (FMEA)**
   - `Zalgo DoS | 10,000 Mn marks on 1 base | Render hang / OOM | maxCombining=16 counter | Drop excess marks & count | TestZalgoCap16`
7. **ATAM Quality Scenario & External Oracle**
   - ATAM: `(VT/Render, RLO spoof + E0000 tags, internal/security, line sanitize, strips tags & closes RLO, 0 leaked overrides)`
   - Ground-Truth Oracle: `T001–T004` in `internal/parity/testdata/torture_100.json`.
8. **Executable CI Fitness Function**
   - `go test -race -count=1 ./internal/security`

---

### Component: `internal/isolate`

1. **Single Responsibility & Explicit Non-Goals**
   - Responsibility: `internal/isolate` SHALL split lines on hard Reorder Barriers (`U+2500–257F`, `|`, `\t`, `2+` spaces, CHA jumps), track multi-line ```` ``` ```` / `~~~` code-fence state across chunks, and wrap structured tokens (URLs, paths, flags, ISO dates, `` `code` ``, JSON keys) in balanced `LRI…PDI` (`O(n)`, zero regex).
   - Non-Goals: MUST NOT use `regexp`, MUST NOT cross `AltScreen` boundaries with stale fence state, and MUST NOT modify logical rune contents beyond `LRI`/`PDI` insertion.
2. **Public Contracts & Invariants**
   - Go Signatures:
     ```go
     func SplitBarriers(runes []rune, chaCols []int, prof Profile) iter.Seq[Span]
     func PreIsolate(runes []rune, iso *Isolator, out []rune) []rune
     ```
   - Pre/Post: Every `LRI` (`U+2066`) emitted by `PreIsolate` is balanced by a `PDI` (`U+2069`) on the same line.
3. **Memory Layout & Allocation Budget**
   - `Isolator`: `FenceLen` (8 B, off 0), `FenceChar` (4 B, off 8), `InCodeFence` (1 B, off 12), `Profile` (1 B, off 13) — `16 B` total, **0 GC pointers**.
   - Hot-Path Budget: `0 allocs/op` with caller-owned `out`.
4. **Dependency DAG Rules (`.go-arch-lint.yml`)**
   - Allowed Imports: `iter`, `internal/width`.
   - Forbidden Imports: `regexp`, `internal/vt`, `internal/bidi`, `net/http`, `fmt`, `unsafe`.
5. **State Machine / Data Flow**
   - `InCodeFence=false` + line starts with ```` ``` ````/`~~~` → `InCodeFence=true, ForceLTR=true` → matching fence → `InCodeFence=false`.
6. **Failure Mode & Effects Analysis (FMEA)**
   - `Fence split across 1-byte reads | ```go split at chunk boundary | Arabic inside code fence corrupted | Isolator persisted per Screen | Evaluates complete line in G2 | TestChunkInvariance (T006)`
7. **ATAM Quality Scenario & External Oracle**
   - ATAM: `(Render, URL + Arabic + ``` fence, internal/isolate, 1-byte chunks, balances LRI..PDI, byte-identical across [1,7,64,4096])`
   - Ground-Truth Oracle: `T006–T009`, `T014` in `internal/parity/testdata/torture_100.json`.
8. **Executable CI Fitness Function**
   - `go test -race -count=1 ./internal/isolate`

---

### Component: `internal/vt`

1. **Single Responsibility & Explicit Non-Goals**
   - Responsibility: `internal/vt` SHALL implement a zero-alloc Paul Williams VT500/ECMA-48 FSM that decodes UTF-8 before C1 dispatch (7-bit `ESC` only), clamps CSI parameters (`65535`, `<=16`/`32` SGR, `<=2` intermediates), streams `DCS`/`APC`/`OSC 52`/`OSC 1337` (`<= 2 MiB`), drops `OSC 52 ?` / `ENQ` / `CSI 21 t`, and updates `grid.Screen`.
   - Non-Goals: MUST NOT use `regexp`, `bufio.Scanner`, or dispatch raw 8-bit `0x80–0x9F` bytes before UTF-8 decoding.
2. **Public Contracts & Invariants**
   - Go Signatures:
     ```go
     func NewParser(s *grid.Screen, out io.Writer) *Parser
     func (p *Parser) Feed(b []byte)
     func (p *Parser) SetSyncWatchdog(deadline time.Time)
     ```
   - Pre/Post: `U+061C` (`0xD8 0x9C`) never terminates `OSC 8`; `CAN`/`SUB` aborts active sequences; `MaxLineBytes = 1 MiB`.
3. **Memory Layout & Allocation Budget**
   - `Parser`: `oscBuf []byte` (24 B, ptr) first, followed by fixed `[32]Param`, `[MaxIntermediates]byte`, `[4]byte` UTF-8 carryover, and protocol flags.
   - Hot-Path Budget: `0 allocs/op` for ASCII, UTF-8, and standard CSI/SGR sequences.
4. **Dependency DAG Rules (`.go-arch-lint.yml`)**
   - Allowed Imports: `time`, `unicode/utf8`, `unique`, `internal/grid`, `internal/security`, `internal/width`.
   - Forbidden Imports: `regexp`, `bufio`, `internal/conpty`, `internal/pty`, `net/http`, `fmt`, `unsafe`.
5. **State Machine / Data Flow**
   - Dense VT500 transition table (`table[state<<8 | byte] = (action<<4) | nextState`) across 14 states (`StateGround` .. `StateSOSPMAPC`); `b < 0x80` direct ASCII/C0/ESC; `b >= 0x80` 4-byte `utf8Buf` carryover decoded **before** control dispatch; `CAN`/`SUB` → `StateGround`.
   - Bulk-chunk `DCS`/`APC`/`OSC 1337` streaming (Rio/Ghostty discipline) scans contiguous non-`ESC`/non-`CAN`/non-`SUB` spans in bulk and is pinned to per-byte differential tests (`TestVTBulkVsPerByteParity`).
6. **Failure Mode & Effects Analysis (FMEA)**
   - `Unterminated DEC 2026 | Child hangs/exits inside 2026h | Frozen screen | 1 s syncTmr + resize reset | Force SyncActive=false & flush | TestSyncWatchdog (synctest)`
7. **ATAM Quality Scenario & External Oracle**
   - ATAM: `(PTY stdout, 0xD8 0x9C inside OSC 8, internal/vt, 1-byte chunks, keeps link open, V1..V6 pass + 0 allocs)`
   - Ground-Truth Oracle: `V1–V6`, `FuzzVTParser`, `TestChunkInvariance`.
8. **Executable CI Fitness Function**
   - `GOEXPERIMENT=synctest go test -race -tags goexperiment.synctest ./internal/vt`

---

### Component: `internal/render`

1. **Single Responsibility & Explicit Non-Goals**
   - Responsibility: `internal/render` SHALL diff `Screen.DirtyRows` under `8 ms` coalesce / `16 ms` (`60 Hz`) frame pacing and `1 s` `DEC 2026` sync watchdog, orchestrating `security` → `isolate` → `shaper` → `bidi` and writing a single atomic frame to host stdout.
   - Non-Goals: MUST NOT block `G1` stdin, return buffers `> 64 KiB` to `sync.Pool`, or emit Presentation Forms when `A11yLogical == true`.
2. **Public Contracts & Invariants**
   - Go Signatures:
     ```go
     func NewEmitter(cfg *atomic.Pointer[RuntimeConfig], w io.Writer) *Emitter
     func (e *Emitter) FlushDirty(s *grid.Screen) error
     ```
   - Pre/Post: `outBuf` pre-allocated `64 KiB`, capped at `256 KiB`; `80×24` mixed frame `< 2 ms`.
3. **Memory Layout & Allocation Budget**
   - `Emitter`: owns `bidi.Scratch`, `isolate.Isolator`, `styledBuf`, `rawRunes`, `isoRunes`, `shapedBuf`, `clusterStart`, `outBuf` exclusively on `G2` (zero mutexes). Any pooled scratch buffer in `sync.Pool` MUST store `*[]byte` pointers (never `[]byte` values, which box a `24 B` slice header on every `Put`).
   - Hot-Path Budget: `0 allocs/op` steady state; `80×24` mixed frame `< 2 ms`.
4. **Dependency DAG Rules (`.go-arch-lint.yml`)**
   - Allowed Imports: `sync/atomic`, `time`, `unique`, `math/bits`, `internal/bidi`, `internal/grid`, `internal/isolate`, `internal/security`, `internal/shaper`, `internal/width`.
   - Forbidden Imports: `internal/conpty`, `internal/pty`, `net/http`, `fmt`, `unsafe`.
5. **State Machine / Data Flow**
   - `SyncActive` (`2026 h`) → wait for `2026 l` or `1 s` watchdog or resize → `DirtyRows` bitset (`TrailingZeros64`) → per-row pipeline → single `writeFull`.
6. **Failure Mode & Effects Analysis (FMEA)**
   - `100 MB/s flood | Continuous stdout burst | Host terminal lag / OOM | 8-16 ms coalescer + 64 KiB cap | Drain latest grid state per tick | TestFloodRSS`
7. **ATAM Quality Scenario & External Oracle**
   - ATAM: `(G2 tick, 80x24 dirty mixed Arabic/SGR, internal/render, steady state, diffs & emits frame, < 2 ms & 0 allocs)`
   - Ground-Truth Oracle: `TestA11yZeroPresentationForms`, `TestChunkInvariance`, `synctest` timer tests.
8. **Executable CI Fitness Function**
   - `GOEXPERIMENT=synctest go test -race -tags goexperiment.synctest ./internal/render`

---

### Component: `internal/pty`

1. **Single Responsibility & Explicit Non-Goals**
   - Responsibility: `internal/pty` SHALL define the platform-neutral `Session`, `Winsize`, `Config`, and `HostCap` contracts, and implement `//go:build unix` `/dev/ptmx` (`O_NONBLOCK`, `IUTF8`, `TCSADRAIN`, `VDSUSP=0`, `EIO=EOF`, `Pdeathsig`, `EINTR` retry) plus `pty_mock.go` for deterministic testing.
   - Non-Goals: MUST NOT import `internal/bidi`, `internal/shaper`, or `internal/vt`, and MUST NOT treat Linux `EIO` as an error.
2. **Public Contracts & Invariants**
   - Go Signatures:
     ```go
     type Session interface {
         io.ReadWriteCloser
         Resize(sz Winsize) error
         Wait(ctx context.Context) (exitCode int, err error)
     }
     func StartUnix(ctx context.Context, cfg Config) (Session, error)
     ```
   - Pre/Post: Clamps `0×0` `Winsize` to `80×24`; forwards `Xpixel`/`Ypixel`; closes parent slave FD immediately after `Start()`.
3. **Memory Layout & Allocation Budget**
   - `UnixPTY`: `master *os.File` (8 B, ptr), `cmd *exec.Cmd` (8 B, ptr), `closed atomic.Bool` (1 B) — `24 B`, pointers first.
   - Hot-Path Budget: `O_NONBLOCK` netpoller I/O with `0` per-read heap allocations.
4. **Dependency DAG Rules (`.go-arch-lint.yml`)**
   - Allowed Imports: `context`, `errors`, `io`, `os`, `os/exec`, `sync/atomic`, `golang.org/x/sys/unix` (unix).
   - Forbidden Imports: `internal/conpty`, `internal/vt`, `internal/bidi`, `net/http`, `fmt`.
5. **State Machine / Data Flow**
   - Open `/dev/ptmx` (`O_NONBLOCK`) → unlock/grant slave → `TIOCSWINSZ` + `IUTF8` → `cmd.Start()` (`Setsid/Setctty/Pdeathsig`) → close slave FD → `Read` (`n>0` before `err`; `EIO`→`io.EOF`).
6. **Failure Mode & Effects Analysis (FMEA)**
   - `macOS Ctrl+Y suspend | VDSUSP active in raw termios | Process suspends on copy | Clear c_cc[VDSUSP]=0xFF | Set in cfmakeraw + TCSADRAIN | TestUnixPTYEIOAndFastExit`
7. **ATAM Quality Scenario & External Oracle**
   - ATAM: `(Child exit, sh -c "echo ...", internal/pty, Linux/macOS, maps EIO->EOF & exits, < 100 ms & 0 goroutine leaks)`
   - Ground-Truth Oracle: `P1–P5`, `goleak.VerifyTestMain(m)`.
8. **Executable CI Fitness Function**
   - `go test -race -shuffle=on -vet=all -count=1 ./internal/pty`

---

### Component: `internal/conpty`

1. **Single Responsibility & Explicit Non-Goals**
   - Responsibility: `internal/conpty` SHALL implement `pty.Session` on Windows `>= 10.0.17763` using `windows.NewLazySystemDLL`, `dwFlags=0`, `CREATE_SUSPENDED` + Job Object (`KILL_ON_JOB_CLOSE`), 4-step `CancelIoEx` `5 s` teardown, batched `ReadConsoleInputW`, `.cmd` `2N`-backslash quoting, and MSYS pipe detection.
   - Non-Goals: MUST NOT use `syscall.NewLazyDLL`, `PSEUDOCONSOLE_INHERIT_CURSOR=1`, `GetExitCodeProcess` before `WaitForSingleObject`, or `SetConsoleOutputCP` without `SetConsoleCP`.
2. **Public Contracts & Invariants**
   - Go Signatures:
     ```go
     func Start(ctx context.Context, cfg pty.Config) (pty.Session, error)
     func DetectTTYKind(h windows.Handle) pty.TTYKind
     func QuoteCmdShim(cmd string, args []string) string
     ```
   - Pre/Post: `packCOORD(cols, rows)` packs `uintptr(uint32(rows)<<16 | uint32(cols))`; `bInheritHandle=FALSE` on parent pipes; `runtime.AddCleanup` on raw handles.
3. **Memory Layout & Allocation Budget**
   - `ConPTY`: `drainDone chan struct{}` (8 B, ptr) first, followed by `hPC`, `inWrite`, `outRead`, `hProcess`, `hJob` (`uintptr` handles, non-ptr), `closed atomic.Bool` — `56 B`.
   - Hot-Path Budget: `128`-record `INPUT_RECORD` stack array per `ReadConsoleInputW` call (`0 allocs/op`).
4. **Dependency DAG Rules (`.go-arch-lint.yml`)**
   - Allowed Imports: `context`, `errors`, `runtime`, `sync/atomic`, `unsafe`, `golang.org/x/sys/windows`, `internal/pty`.
   - Forbidden Imports: `syscall.NewLazyDLL`, `internal/vt`, `internal/bidi`, `net/http`, `fmt`.
5. **State Machine / Data Flow**
   - `CreatePipe` (`bInherit=FALSE`) → `CreatePseudoConsole(dwFlags=0)` → `CreateProcessW(CREATE_SUSPENDED)` → `AssignProcessToJobObject` → `ResumeThread` → teardown: `WaitForSingleObject` → `GetExitCodeProcess` → concurrent drain + `ClosePseudoConsole` → `5 s` `CancelIoEx`.
6. **Failure Mode & Effects Analysis (FMEA)**
   - `Orphan grandchild holds outRead | ClosePseudoConsole blocks | Hang forever | 5 s teardown watchdog | CancelIoEx(outRead, nil) + CloseHandle | TestConPTYCloseDrainDeadlock`
7. **ATAM Quality Scenario & External Oracle**
   - ATAM: `(Child exit, cmd /c exit 259 + grandchild, internal/conpty, windows-latest, drains & CancelIoEx, exits 259 in <=5.2 s & 0 leaks)`
   - Ground-Truth Oracle: `C1–C7`, `P01–P04` on `windows-latest` CI.
8. **Executable CI Fitness Function**
   - `go test -shuffle=on -vet=all -count=1 ./internal/conpty`

---

### Component: `internal/a11y`

1. **Single Responsibility & Explicit Non-Goals**
   - Responsibility: `internal/a11y` SHALL lazily detect screen readers (`SPI_GETSCREENREADER=0x0046` AND `Narrator.exe`/`nvda.exe` via `CreateToolhelp32Snapshot`), high contrast (`0x0042`), `NO_COLOR`, and `CLICOLOR_FORCE` via `sync.OnceValue`.
   - Non-Goals: MUST NOT run in `init()`, trust `SPI_GETSCREENREADER` alone on Windows, or import `internal/vt` / `internal/bidi`.
2. **Public Contracts & Invariants**
   - Go Signatures:
     ```go
     func Detect(flagA11y bool, envLookup func(string) (string, bool)) Status
     ```
   - Pre/Post: Zero startup cost when `--a11y` is not yet queried; `Narrator.exe` running forces `ScreenReaderActive=true`.
3. **Memory Layout & Allocation Budget**
   - `Status`: `Source string` (16 B, ptr) first, `ScreenReaderActive`, `HighContrast`, `NoColor`, `ColorForce` (4×1 B) — `24 B`.
   - Hot-Path Budget: Cached via `sync.OnceValue`; `0` allocations after first probe.
4. **Dependency DAG Rules (`.go-arch-lint.yml`)**
   - Allowed Imports: `sync`, `golang.org/x/sys/windows` (windows).
   - Forbidden Imports: `internal/vt`, `internal/bidi`, `net/http`, `fmt`.
5. **State Machine / Data Flow**
   - Check `flagA11y` → `BAYAN_A11Y=1` → `SPI_GETSCREENREADER` → `CreateToolhelp32Snapshot` (`Narrator.exe`/`nvda.exe`).
6. **Failure Mode & Effects Analysis (FMEA)**
   - `Windows Narrator active | Narrator does not set SPI 0x0046 | Spoken Arabic reversed | Snapshot process check | Force A11yLogical=true | TestMSYSPipeAndA11yNarrator`
7. **ATAM Quality Scenario & External Oracle**
   - ATAM: `(Startup, Narrator.exe active, internal/a11y, Windows 11, detects Narrator, 0 U+FE70-FEFF emitted)`
   - Ground-Truth Oracle: `P04` (`TestMSYSPipeAndA11yNarrator`) + `TestA11yZeroPresentationForms`.
8. **Executable CI Fitness Function**
   - `go test -race -count=1 ./internal/a11y`

---

### Component: `internal/engine`

1. **Single Responsibility & Explicit Non-Goals**
   - Responsibility: `internal/engine` SHALL provide the unified `Engine` contract (`v1` adapter / `v2` native) and orchestrate the 3-goroutine lock-free supervision loop (`G1`, `G2`, `G3`), `BAYAN_ACTIVE=1` bypass, host `DECRQM` negotiation, and `debug.SetCrashOutput`.
   - Non-Goals: MUST NOT contain `os.Exit` or `unsafe` pointer arithmetic, and MUST NOT share mutexes between `G1` and `G2`.
2. **Public Contracts & Invariants**
   - Go Signatures:
     ```go
     type Engine interface {
         Run(ctx context.Context, cfg RunConfig) (exitCode int, err error)
     }
     ```
   - Pre/Post: Restores host console/termios on every exit path (normal, signal, panic, `CTRL_CLOSE_EVENT`).
3. **Memory Layout & Allocation Budget**
   - `RunConfig`: `Command`, `Args`, `Env`, `Dir` (pointers first), followed by `Winsize`, `Profile`, `A11y`, `StrictJob`.
   - Hot-Path Budget: `G1` → `Session.Write` `p99 < 16 ms`; `G2` `32 KiB` read scratch, `<= 64 KiB` pool discard.
4. **Dependency DAG Rules (`.go-arch-lint.yml`)**
   - Allowed Imports: `context`, `errors`, `io`, `os`, `runtime/debug`, `sync/atomic`, `internal/a11y`, `internal/conpty`, `internal/pty`, `internal/render`, `internal/vt`, `internal/grid`, `internal/bidi`, `internal/shaper`.
   - Forbidden Imports: `net/http`, `unsafe`, `os.Exit`.
5. **State Machine / Data Flow**
   - Bypass check (`BAYAN_ACTIVE=1`, `!isatty`, `TERM=dumb`) → `a11y.Detect` → `DECRQM` (`<= 50 ms`) → spawn `G1/G2/G3` with `context.WithCancelCause` + `AfterFunc` → restore TTY → return exit code.
6. **Failure Mode & Effects Analysis (FMEA)**
   - `Nested bayan invocation | Child spawns bayan | Double-reversed Arabic | BAYAN_ACTIVE=1 check | Direct exec passthrough | TestBypassGuardsAndExitCodes`
7. **ATAM Quality Scenario & External Oracle**
   - ATAM: `(User, Ctrl+C during 100 MB/s flood, internal/engine, 3-goroutine topology, G1 forwards 0x03, p99 < 16 ms)`
   - Ground-Truth Oracle: `P07`, `P08`, `TestBypassGuardsAndExitCodes`.
8. **Executable CI Fitness Function**
   - `go test -race -shuffle=on -count=1 ./internal/engine`

---

### Component: `internal/parity`

1. **Single Responsibility & Explicit Non-Goals**
   - Responsibility: `internal/parity` SHALL execute differential `v1` vs `v2` comparisons and chunk-invariance (`[1, 7, 64, 4096]`) replays against `internal/parity/testdata/torture_100.json`.
   - Non-Goals: MUST NOT be compiled into the production `bayan-v2` release binary or import `net/http`.
2. **Public Contracts & Invariants**
   - Go Signatures:
     ```go
     type DiffReport struct {
         FixtureID   string
         V1Visual    string
         V2Visual    string
         LatencyDiff time.Duration
         Passed      bool
     }
     func CompareFixture(fx Fixture, v1Bin string, v2Eng engine.Engine) DiffReport
     ```
   - Pre/Post: Zero raw RTL in `torture_100.json`; all chunk sizes `[1, 7, 64, 4096]` produce byte-identical final grids. Store seeds in `<pkg>/testdata/fuzz/<FuzzName>/` where `go test -fuzz` auto-discovers them.
3. **Memory Layout & Allocation Budget**
   - `DiffReport`: `FixtureID`, `V1Visual`, `V2Visual` (48 B, ptrs) first, `LatencyDiff` (8 B), `Passed` (1 B) — test-only package.
4. **Dependency DAG Rules (`.go-arch-lint.yml`)**
   - Allowed Imports: `encoding/json`, `os/exec`, `time`, `internal/engine`, `internal/vt`, `internal/grid`, `internal/render`.
   - Forbidden Imports: `net/http`, `unsafe`.
5. **State Machine / Data Flow**
   - Load `torture_100.json` → replay through `v2` at chunk `[1, 7, 64, 4096]` → assert grid invariance → compare against `v1` baseline.
6. **Failure Mode & Effects Analysis (FMEA)**
   - `Regression in v2 vs v1 | BiDi/shaping drift | Silent visual corruption | Differential harness | Fail CI with exact diff | TestParityTorture100`
7. **ATAM Quality Scenario & External Oracle**
   - ATAM: `(CI, torture_100.json T001-T015, internal/parity, [1,7,64,4096] chunks, asserts grid equality, 100% invariant)`
   - Ground-Truth Oracle: `internal/parity/testdata/torture_100.json` + `v1` reference binary.
8. **Executable CI Fitness Function**
   - `go test -race -count=1 ./internal/parity`
