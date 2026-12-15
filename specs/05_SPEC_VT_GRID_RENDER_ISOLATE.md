> **Precedence Rule:** When this document and existing repository code disagree, follow the conventions in the existing code and report each inconsistency in your final reply.

# Module Specification: `internal/vt`, `internal/grid`, `internal/render`, `internal/isolate` & `internal/security` (Bayan v1.0)

> **Scope:** Pure-Go (`CGO_ENABLED=0`, `unsafe`-free), zero-allocation hot-path VT500/ECMA-48 state machine, 2D cell grid & `10,000`-line scrollback ring, linear-time `HL4`/`UTS #55` structural isolator, terminal security sanitizer, and `60 Hz` differential frame emitter.

---

## 1. Architecture, Conflict Resolutions & Exact Go Data Structures

### 1.1 Canonical Conflict Resolutions

| Topic | Conflicting Round Signals | Final Canonical Decision (`v1.0.0`) & Rationale |
| :--- | :--- | :--- |
| **`CSI ? 1049 h` Alt-Screen Policy** | Blanket alt-screen bypass (`R201`, `R206`, `R1204`) vs Claude Code `v2.1.89+` using `1049 h` (`R49`) | **3-Tier Mode:** (1) Main screen = always active; (2) Alt-screen default = raw pass-through for true 2D editors/monitors (`vim`/`nvim`/`hx`/`emacs`/`htop`/`btop`/`lazygit`/`less`/`mc`/`harlequin`/`k9s`); (3) Allowlisted AI-TUI alt-screen (`claude`/`codex`/`gemini` or `--alt-screen=shape`) = active using **per-barrier cell-local shaping** so 2D pane borders never shift `[R49, R1761, R1762]`. |
| **`DEC 2026` Sync Timeout** | `100 ms` (`R1235`) vs `1,000 ms` (`R40`, `R222`, `R472`) | **`1,000 ms` (`time.Second`)** matching `tmux 3.7` & `vtdn.dev` spec (heavy `Ink`/`Ratatui` frames exceed 100 ms under CPU load), **plus immediate flush/reset on terminal resize**. Verified deterministically via `testing/synctest` `[R40, R222, R472]`. |
| **Frame Coalesce vs Immediate Flush** | `4–8 ms` (`R69`, `R734`) vs `16 ms` (`R1334`, `R1491`) vs `33 ms` RDP (`R1577`) vs `<2 ms` echo (`R1250`) | **Adaptive 2-Threshold Single-Timer Pacer:** Immediate (`0 ms`) on `DEC 2026 l`, `OSC 11 ; ?`/`CSI 6 n`/`DA1`/`DA2`/`XTGETTCAP`, standalone `BEL`, `OSC 133;B`, or tiny idle echo (`<=8 B` post-stdin); **`8 ms` default burst coalesce** (configurable `4..33 ms` via `--fps`, hard `16 ms` 60 FPS ceiling) draining up to `64 KiB` per frame `[R69, R508, R734, R1003, R1491, R1564, R1577]`. |
| **Zalgo Combining-Mark Cap** | `4` (`DESIGN`) vs `8` (`R1724`) vs `16` (`R166`) | **Inline `[4]rune` + arena overflow capped at `maxCombining = 8` default** (configurable `4..16`). Never clips heavy Quranic 4-mark clusters (`Shadda+Fatha+SuperAlef+Pause`) while defeating 10,000-mark Zalgo DoS `[R166, R1724]`. |
| **`OSC 52` Payload Caps** | `100 KiB` (`R402`) vs `1–2 MiB` streaming (`R1547`, `R1822`) | **Child `OSC 52` writes:** zero-RAM streaming pass-through capped at `2 MiB` (blockable via `--block-osc52`); **ALWAYS drop `OSC 52 ; ... ; ?` reads**. **`bayan Ctrl+Y` emitted `OSC 52`:** capped at `100 KiB` decoded (Win32 `OpenClipboard` local fallback above `100 KiB`) `[R161, R402, R1155, R1382, R1822]`. |
| **`ESC ( 0` DEC Special Graphics** | Track G0 passthrough (`R160`) vs map to Unicode box-drawing (`R1128`) | **Track `G0–G3` charsets** (saved by `DECSC`); map single-byte `0x60..0x7E` under `DEC_SPECIAL` directly to Unicode `U+2500–257F` in `Grid` (never touching multi-byte UTF-8 Arabic!) so legacy `ncurses` boxes become native Reorder Barriers `[R160, R1128, R1536]`. |
| **`OSC 133` `ZonePrompt` Policy** | Conservative raw prompt (`R223`, `R363`) vs shaped `PSReadLine` Arabic (`R1422`) | **`133;A..B` (Prompt chrome):** barrier-isolated only (preserves Oh My Posh/Starship); **`133;B..C` (Live input):** cell-local Arabic shaping while preserving dimmed (`SGR 2`/`90`) `PSReadLine`/`zsh` ghost predictions ahead of cursor; **`133;C..D` (`ZoneOutput`):** full BiDi + logical ring indexing `[R223, R363, R1422, R1452]`. |

---

### 1.2 Exact Go Data Structures & Memory Layout

#### A. `internal/grid/cell.go` (Cache-Friendly `<= 24 B` Cell & `unique.Handle` Interning)
```go
package grid

import "unique"

type ColorKind uint8

const (
	ColorDefault ColorKind = iota
	ColorIndexed16          // SGR 30-37 (0..7), 90-97 (8..15) [R1718]
	ColorIndexed256         // SGR 38;5;N / 38:5:N
	ColorRGB24              // SGR 38;2;R;G;B / 38:2::R:G:B [R1351]
)

type Color struct {
	Kind    ColorKind
	R, G, B uint8 // For Indexed16/256, index stored in R
}

type ULStyle uint8

const (
	ULNone ULStyle = iota // SGR 4:0 / 24
	ULSingle              // SGR 4 / 4:1
	ULDouble              // SGR 4:2
	ULCurly               // SGR 4:3 (Neovim/Helix LSP squiggles) [R1353, R1720]
	ULDotted              // SGR 4:4
	ULDashed              // SGR 4:5
)

const (
	AttrBold      uint16 = 1 << 0 // SGR 1  (cleared by SGR 22 & 0) [R1355]
	AttrDim       uint16 = 1 << 1 // SGR 2  (cleared by SGR 22 & 0) [R1355]
	AttrItalic    uint16 = 1 << 2 // SGR 3  / 23
	AttrBlink     uint16 = 1 << 3 // SGR 5  / 25
	AttrReverse   uint16 = 1 << 4 // SGR 7  / 27 [R1354]
	AttrConceal   uint16 = 1 << 5 // SGR 8  / 28 (redacted in --trace) [R1354]
	AttrStrike    uint16 = 1 << 6 // SGR 9  / 29 [R1714]
	AttrOverline  uint16 = 1 << 7 // SGR 53 / 55 [R1714]
)

// Style is interned via unique.Make[Style] -> 8-byte pointer-equality handle [R471, R1373].
type Style struct {
	FG, BG, UL Color
	Attrs      uint16
	ULStyle    ULStyle
}

// Hyperlink is interned via unique.Make[Hyperlink] using strings.Clone [R1016, R1830, R1854].
type Hyperlink struct {
	ID  string // Explicit or auto-generated "b<N>" for split RTL link grouping [R224, R1270]
	URI string // Validated scheme (http/https/file/mailto), <= 2048 B [R1385]
}

const (
	CellWideLead   uint8 = 1 << 0 // First cell of width-2 cluster [R1015]
	CellWideSpacer uint8 = 1 << 1 // Trailing placeholder of width-2 cluster [R1015]
	CellProtected  uint8 = 1 << 2 // DECSCA CSI Ps " q protected from DECSED/DECSEL [R1717]
	CellOSC66Block uint8 = 1 << 3 // Kitty OSC 66 atomic scaled block [R1261]
	CellHasMarks   uint8 = 1 << 4 // Combining marks attached in row mark arena
)

type Cell struct {
	Logical rune                     // Immutable logical codepoint (source of truth for Ctrl+Y & --a11y) [R1201]
	Width   uint8                    // 0, 1, or 2
	Flags   uint8                    // CellWideLead | CellWideSpacer | CellProtected | ...
	MarkIdx uint16                   // Index into per-row combining-mark arena (0 if !CellHasMarks)
	Style   unique.Handle[Style]     // 8 B pointer-equality handle [R1373]
	Link    unique.Handle[Hyperlink] // 8 B (zero value = no hyperlink) [R1830]
}
```

#### B. `internal/grid/screen.go` (Contiguous Grid, Dirty Bitset & `10,000`-Line Ring)
```go
package grid

import "unique"

type Charset uint8

const (
	CharsetASCII      Charset = iota // ESC ( B
	CharsetDECSpecial                // ESC ( 0 -> maps 0x60..0x7E to U+2500-257F [R1128, R1536]
)

type SavedCursor struct {
	Row, Col    int
	Style       unique.Handle[Style]
	Link        unique.Handle[Hyperlink]
	DECOM       bool
	DECAWM      bool
	PendingWrap bool
	Charsets    [4]Charset // G0..G3 [R1534]
	ActiveGL    uint8
}

type RowMeta struct {
	SoftWrapped bool  // True ONLY on pendingWrap overflow (not \n/\r) [R1156]
	LineScale   uint8 // 0=DECSWL, 1=DECDWL, 2=DECDHL-top, 3=DECDHL-bot [R1268]
	Zone        uint8 // OSC 133 Zone snapshot
	MarkArena   [][8]rune // Combining marks for cells with CellHasMarks (capped at maxCombining) [R1724]
}

type Screen struct {
	Rows, Cols  int
	Cells       []Cell    // Flat contiguous rows*cols backing array [R1374]
	Meta        []RowMeta // len == Rows
	RingHead    int       // O(1) full-screen vertical scroll rotation [R1374]
	DirtyRows   []uint64  // Bitset iterated via bits.TrailingZeros64 [R1375, R1476]
	TabStops    []uint64  // Dynamic tab-stop bitset (default every 8 cols) [R1531]

	CurRow, CurCol int
	PendingWrap    bool // xenl Last Column Flag [R1537]
	LastGraphic    rune // For REP (CSI Ps b) [R1711]

	ScrollTop, ScrollBot int // DECSTBM [0..Rows-1] [R1533]
	MarginL, MarginR     int // DECSLRM [0..Cols-1] when DECLRMM active [R1532]

	CurStyle    unique.Handle[Style]
	CurLink     unique.Handle[Hyperlink]
	Protected   bool // DECSCA [R1717]
	DECOM       bool // CSI ? 6 h/l [R1533]
	DECAWM      bool // CSI ? 7 h/l [R1537]
	DECLRMM     bool // CSI ? 69 h/l [R1532]
	IRM         bool // CSI 4 h/l Insert Mode [R1535]
	DECCKM      bool // CSI ? 1 h/l [R1624]
	DECKPAM     bool // ESC = / ESC > [R1625]
	CursorVis   bool // DECTCEM CSI ? 25 h/l [R1659]
	CursorShape uint8 // DECSCUSR 0..6 [R1659]
	Charsets    [4]Charset
	ActiveGL    uint8
	Saved       SavedCursor

	// Per-screen input/protocol flags restored on Main<->Alt switch & crash teardown [R1218, R1460]
	MouseModes    uint16 // 1000/1002/1003/1006/1007 bits
	FocusReport   bool   // CSI ? 1004 h/l
	BracketPaste  bool   // CSI ? 2004 h/l
	Win32Input    bool   // CSI ? 9001 h/l
	KittyKbdDepth uint8  // Unmatched CSI > flags u pushes [R1622]
	ModifyOther   uint8  // CSI > 4 ; n m [R1621]
}

// ScrollbackLine stores right-trimmed logical cells for Ctrl+Y, Ctrl+Alt+F & resize reflow [R1151, R1853].
type ScrollbackLine struct {
	Cells       []Cell // Right-trimmed of default blank spaces; capped at 16,384 cells [R1159, R1853]
	Marks       [][8]rune
	SoftWrapped bool
	CmdID       uint32 // Incremented on OSC 133;C (command stdout start) [R1560]
	CmdZone     uint8  // 133;A/B/C/D marker
}

type ScrollbackRing struct {
	Lines      []ScrollbackLine // Fixed cap = 10,000 default (0 = disabled) [R1551]
	Head       int
	Count      int
	ByteBudget int // Hard 64 MiB memory ceiling [R1159]
	CurBytes   int
}
```

#### C. `internal/vt/parser.go` (Zero-Alloc Paul Williams VT500 FSM)
```go
package vt

import "time"

type State uint8

const (
	StateGround State = iota
	StateEscape
	StateEscapeIntermediate
	StateCSIEntry
	StateCSIParam
	StateCSIIntermediate
	StateCSIIgnore
	StateOSCString
	StateDCSStart
	StateDCSParam
	StateDCSIntermediate
	StateDCSPassthrough // Zero-copy Sixel / DCS tmux; streaming [R50, R481]
	StateDCSIgnore
	StateSOSPMAPC       // ESC ^ / ESC X / ESC _ (Kitty APC _G streaming) [R1829]
)

const (
	MaxCSIParams     = 32    // Supports long ITU T.416 SGR chains; excess safely discarded [R1719]
	MaxCSISubParams  = 6     // 38:2::R:G:B (6 colon slots) [R1351]
	MaxCSIParamVal   = 65535 // Saturating uint16 clamp prevents int32 wraparound [R674, R1719]
	MaxIntermediates = 2
	MaxOSCBytes      = 128 * 1024      // Buffered OSC cap (OSC 52/1337 stream up to 2 MiB) [R675, R1822]
	MaxStreamBytes   = 2 * 1024 * 1024 // Streaming OSC 52 / APC / DCS safety cap [R1822]
	MaxLineBytes     = 1024 * 1024     // 1 MiB unfinished-line OOM ceiling [R180]
)

type Param struct {
	Val    uint16
	Sub    [MaxCSISubParams]uint16
	SubLen uint8
	HasVal bool
}

type Zone uint8

const (
	ZoneUnknown Zone = iota
	ZonePrompt       // OSC 133;A -> 133;B
	ZoneInput        // OSC 133;B -> 133;C
	ZoneOutput       // OSC 133;C -> 133;D
)

// Parser dispatches directly to concrete *Machine methods (0 interface/closure allocs) [R1513, R1584].
type Parser struct {
	state      State
	params     [MaxCSIParams]Param
	paramLen   uint8
	subActive  bool
	inter      [MaxIntermediates]byte
	interLen   uint8
	privatePfx byte // '?', '>', '<', '='

	utf8Buf [4]byte // Persistent 3-byte carryover across Read() boundaries [R178, R1242]
	utf8Len uint8
	utf8Exp uint8

	oscBuf       []byte // Reusable up to MaxOSCBytes
	oscStreaming bool   // True for OSC 52 write / OSC 1337 File= streaming [R1822, R1825]
	streamBytes  int
	escPending   bool // Tracks 0x1B inside OSC/DCS/APC for 7-bit ST (0x1B 0x5C)

	// Protocol & Mode Tracking
	AltScreen    bool
	AltTier      uint8 // 0=Main, 1=BypassEditor, 2=AITUIAllowlisted [R49]
	SyncActive   bool  // CSI ? 2026 h/l [R40, R221]
	SyncDeadline time.Time
	Zone         Zone
	ProgressOn   bool // Active OSC 9;4 state (emit 9;4;0 on crash teardown) [R1338]
	TitlePushed  bool // CSI 22;0 t issued [R1657]
	Mode2027     bool // Probed via DECRQM 2027 $ p [R1262]
	Mode2026Host bool // Probed via DECRQM 2026 $ p [R40]
}
```

#### D. `internal/isolate/isolate.go` & `internal/security/guard.go`
```go
package isolate

import "iter"

type Profile uint8

const (
	ProfileDefault Profile = iota
	ProfileClaude          // Code fences, Markdown tables, Ink redraws, flags [R1487]
	ProfileCodex           // Ratatui cell-diff, fences [R1487]
	ProfilePSQL            // Strict | / │ SQL table column segmentation [R1487]
	ProfileGit             // git log --graph, delta +/- gutters, conflict markers [R1487]
	ProfileRaw             // Pass-through [R1487]
)

type Span struct {
	Start, End int
	IsBarrier  bool // Box-drawing U+2500-257F, |, \t, 2+ spaces, CHA jump [R4.2, R516]
	ForceLTR   bool // Inside InCodeFence or structural prefix [R335, R1331]
}

type Isolator struct {
	InCodeFence bool // Multi-line ``` / ~~~ fence state (reset on AltScreen/RIS) [R335, R1331]
	FenceChar   rune // '`' or '~'
	FenceLen    int  // >= 3
	Profile     Profile
}

// SplitBarriers yields hard Reorder Barrier segments in O(n) with 0 allocs [R4.2, R1516].
func SplitBarriers(runes []rune, chaCols []int, prof Profile) iter.Seq[Span]

// PreIsolate wraps structured tokens (URLs, paths, ISO dates, --flags, `code`, JSON keys,
// diff/graph prefixes) in balanced LRI (U+2066)..PDI (U+2069) in single-pass O(n) (zero regex) [R1494, R1516].
func PreIsolate(runes []rune, iso *Isolator, out []rune) []rune
```

```go
package security

type SanitizeResult struct {
	Runes          []rune
	StrippedTags   int   // U+E0000-U+E007F invisible LLM smuggling tags removed [R162]
	ClosedOverride bool  // Unbalanced RLO/LRO/RLE/LRE/RLI/LRI terminated at EOL [R38, R165]
	CappedMarks    int   // Excess Mn marks dropped beyond maxCombining (Zalgo DoS) [R166]
	SpoofOffsets   []int // Populated when --warn-bidi-spoof is enabled [R1383]
}

func SanitizeLine(runes []rune, maxCombining int, warnSpoof bool, out []rune) SanitizeResult
func SanitizeControlRunes(s string) string // Strips C0/C1 (<0x20, 0x7F, 0x80-0x9F) for CWE-150 [R1081, R1381]
func ValidateOSC8URI(uri string) bool      // Allowlist http/https/file/mailto, <=2048 B, no C0/DEL [R1385]
```

#### E. `internal/render/emitter.go` (Zero-Alloc `60 Hz` Dirty-Row Diff Emitter)
```go
package render

import (
	"sync/atomic"
	"time"
	"unique"
	"github.com/Mido191020/bayan/internal/bidi"
	"github.com/Mido191020/bayan/internal/grid"
	"github.com/Mido191020/bayan/internal/isolate"
	"github.com/Mido191020/bayan/internal/shaper"
)

type AlignMode uint8

const (
	AlignLeft  AlignMode = iota // Default ergonomic CLI alignment [R194, R1403]
	AlignRight                  // Pure Arabic prose reading [R1403]
	AlignAuto                   // Right-align only when paragraph BaseLevel == 1
)

type RuntimeConfig struct {
	Dir            bidi.Dir
	Align          AlignMode
	A11yLogical    bool // Auto-enabled on SPI_GETSCREENREADER / Narrator.exe / Ctrl+Alt+B [R213]
	ShapeMode      shaper.Mode
	LamAlefPolicy  shaper.LamAlefPolicy
	WarnBidiSpoof  bool
	BlockOSC52     bool
	MaxCombining   int           // Default 8 [R1724]
	CoalesceWindow time.Duration // Default 8 ms (4..33 ms via --fps) [R734, R1577]
}

type StyledRune struct {
	Rune     rune
	Style    unique.Handle[grid.Style]
	Link     unique.Handle[grid.Hyperlink]
	Width    uint8
	Flags    uint8
	LogIndex int
}

// Emitter is owned exclusively by G2 (render goroutine): zero mutexes, 0 allocs steady state [R1376, R1472].
type Emitter struct {
	cfg          *atomic.Pointer[RuntimeConfig]
	bidiScratch  bidi.Scratch
	iso          isolate.Isolator
	styledBuf    []StyledRune
	rawRunes     []rune
	isoRunes     []rune
	shapedBuf    []shaper.ShapedGlyph
	clusterStart []bool
	outBuf       []byte // Pre-allocated 64 KiB, capped at 256 KiB, written in 1 syscall [R1377]
	coalesceTmr  *time.Timer
	syncTmr      *time.Timer
	nextLinkID   uint64
}
```

---

## 2. Exact Algorithm & Edge-Case Rules

### 2.1 `internal/vt` Byte-Level Parsing & Protocol Dispatch
1. **UTF-8-First Decoding (8-Bit C1 Disabled):**
   - Never check `0x80–0x9F` as C1 controls! `U+061C` (`ALM`) encodes as `0xD8 0x9C`, `U+065C` as `0xD9 0x9C`, `U+069C` as `0xDA 0x9C`, `U+06DC` as `0xDB 0x9C` `[R671, R1828]`.
   - Fast path: `if b < 0x80` dispatch C0/ESC/ASCII directly without calling `utf8.DecodeRune` `[R1378]`.
   - When `b >= 0x80`: accumulate into `utf8Buf[0..3]` across `Read()` calls (`0xC2..DF` = 2 B, `0xE0..EF` = 3 B, `0xF0..F4` = 4 B). Invalid continuation or overlong sequence (`0xC0 0xAF`, `0xFF`) emits `U+FFFD` (`ON`, `width=1`) and re-processes the offending byte `[R178, R1242, R1369]`.
   - Decoded `U+0080–009F` (except `U+0085` `NEL`) are neutralized so untrusted text cannot smuggle `CSI`/`ST`/`OSC` `[R1367]`.
2. **Paul Williams Anywhere Transitions:**
   - `CAN` (`0x18`) & `SUB` (`0x1A`) immediately abort any active `CSI`/`OSC`/`DCS`/`APC`/`PM`/`SOS` back to `StateGround` `[R672, R1297]`.
   - `C0` controls (`\b 0x08`, `\t 0x09`, `\n 0x0A`, `\v 0x0B`, `\f 0x0C`, `\r 0x0D`, `\a 0x07`) received inside `CSI` execute immediately **without** resetting `CSI` parameter accumulation `[R673]`.
   - `DEL` (`0x7F`) on PTY stdout is ignored in VT100+ output mode `[R1813]`.
   - `ENQ` (`0x05`) is **dropped** (blocks untrusted terminal answerback injection) `[R1008, R1382]`.
3. **Saturating `CSI` & ITU-T T.416 Colon Sub-Parameters:**
   - Accumulate `;`-separated primary params (up to `32`) and `:`-separated sub-params (up to `6`), saturating digits at `65535` (zero `int32` overflow). Excess params/intermediates are drained cleanly until final byte `0x40–0x7E` `[R674, R1719]`.
   - `CSI m` (0 params) == `CSI 0 m`; empty param `;` defaults to `0` (`ESC[;31m`) `[R1360]`.
   - Support BOTH semicolon (`38;2;R;G;B`, `48;2;R;G;B`, `58;2;R;G;B`, `38;5;N`) AND colon (`38:2::R:G:B` skipping optional colorspace slot, `4:0..5`, `58:2::R:G:B`, `59` UL reset) `[R62, R1351–1353, R1720]`.
   - `SGR 22` clears **both** `AttrBold` and `AttrDim` (`SGR 1` & `2` stored separately); `SGR 39` never clears `UL` color `[R1352, R1355]`.
   - `SGR 90–97` / `100–107` stored as `ColorIndexed16 (8..15)` distinct from `AttrBold` `[R1718]`.
4. **Complete Cursor, Margin, Scroll & Erase Semantics:**
   - **`DECSTBM` (`CSI t;b r`):** Default `t=1, b=Rows`; handles empty trailing param `ESC[;r` (`wezterm#8353`); if `t < b`, updates `[ScrollTop, ScrollBot]` and **unconditionally homes cursor** (`(0,0)` if `!DECOM`, `(ScrollTop, MarginL)` if `DECOM`) + clears `PendingWrap` `[R72, R1533]`.
   - **`DECLRMM` (`CSI ? 69 h/l`) & `DECSLRM` (`CSI l;r s`):** When `DECLRMM` is on, `CSI l;r s` sets `[MarginL, MarginR]` and homes cursor; when `DECLRMM` is off and `0` params, `CSI s`/`u` execute `SCOSC`/`SCORC` `[R1532, R1534]`.
   - **`DECOM` (`CSI ? 6 h/l`):** Clamps `CUP`/`HVP`/`VPA` relative to `(ScrollTop, MarginL)` and homes cursor `[R1533]`.
   - **`CNL`/`CPL` (`E`/`F`), `HPA`/`CHA` (`\``/`G`), `VPA` (`d`), `HPR`/`VPR` (`a`/`e`):** All clear `PendingWrap` and clamp to active margins; `CNL`/`CPL` reset column to `MarginL` `[R1712, R1713]`.
   - **`PendingWrap` (`xenl` / `DECAWM` `?7h`):** Writing at `Cols - 1` sets `PendingWrap = true` without wrapping; ONLY the next printable glyph wraps (`SoftWrapped = true`, `Col = MarginL`, `Row++`); `\r`, `\n`, `CUP`, `CUB`, `EL`, `ICH`, `DCH`, `ECH` clear `PendingWrap` `[R1007, R1537]`.
   - **`REP` (`CSI Ps b`):** Repeats `LastGraphic` `min(Ps, 65535)` times; reset `LastGraphic` on `RIS`/`DECSTR`/`ED`; repeated Arabic letters shape together as one connected run `[R153, R1711]`.
   - **`SU` (`S`) & `SD` (`T` 1-param only; ignore 5-param `XTHIMOUSE`), `IL`/`DL` (`L`/`M`), `IND`/`RI`/`NEL` (`ESC D/M/E`):** Scroll strictly within `[ScrollTop..ScrollBot]` & `[MarginL..MarginR]`; full-screen Main `SU`/`LF` pushes evicted rows into `ScrollbackRing`; partial-region scroll discards evicted rows `[R1535, R1538, R1715]`.
   - **`ED` (`J`), `EL` (`K`), `ECH` (`X`), `DECSED`/`DECSEL` (`? J`/`? K`), `DECERA`/`DECFRA` (`$ z`/`$ x`), `DECSCA` (`" q`):** Fill erased cells with `' '` + current `BG`-only `Style` (`BCE`!). `ED 2` pushes non-empty main rows to scrollback; `ED 3` wipes `ScrollbackRing` & zeroes handles for GC. `DECSED`/`DECSEL` skip `CellProtected`. `DECFRA`/`EL`/overwrites touching half of a `WIDE_CHAR`+`Spacer` pair clear the orphaned half to `' '` `[R90, R1007, R1015, R1358–1359, R1539, R1558, R1716–1717]`.
   - **`Tab Stops` (`HT`, `HTS ESC H`, `TBC 0/3`, `CHT I`, `CBT Z`) & `DECSWL`/`DECDWL`/`DECDHL` (`ESC # 3/4/5/6`):** Dynamic `TabStops` bitset (default every 8 cols); `DECDWL`/`DECDHL` halves effective wrap width to `Cols / 2` `[R1268, R1531]`.
   - **2-Byte `ESC` & Resets:** Handle `ESC =`/`>` (`DECKPAM`/`DECKPNM`), `ESC 7`/`8` (`DECSC`/`DECRC` saving full `SavedCursor`), `ESC ( 0`/`B` (`G0` charset), `ESC c` (`RIS` full reset + `InCodeFence = false`), `CSI ! p` (`DECSTR` soft reset without clearing screen) `[R403, R404, R1534, R1540, R1812]`.
5. **`OSC`, `DCS` & `APC` Routing Matrix:**
   - **Immediate Relay (`0 ms`, bypass coalesce):** `OSC 4/10/11/12 ; ?`, `CSI 6 n` (`DSR`), `DA1` (`CSI c`), `DA2` (`CSI > c`), `XTVERSION` (`CSI > 0 q`), `DECRQM` (`CSI ? Pm $ p`), `DCS + q` (`XTGETTCAP`), `CSI 14/16/18 t`, standalone `BEL` (`0x07`) `[R79, R154, R451–454, R1279, R1564, R1654–1655, R1821, R1826]`.
   - **Blocked Queries:** Drop `OSC 52 ; ... ; ?` (clipboard read) and `CSI 21 t` (window title exfiltration) `[R1008, R1083, R1382]`.
   - **Logical-UTF-8 Native-OS Pass-Through (NEVER shape/reorder!):** `OSC 0`/`2` (titles, strip `C0`/`C1`, `<=256` runes), `OSC 7` / `OSC 9;9` (CWD, `<=4096 B`), `OSC 9;<msg>`/`99`/`777` (desktop toasts), `OSC 51` (Emacs), `OSC 133` (FinalTerm `A/B/C/D`), `OSC 633` (VS Code) `[R93, R226, R455, R1543–1544, R1824, R1881, R1885]`.
   - **Tracked `OSC`:** `OSC 9;4;<state>;<pct>` (distinct from `OSC 9;<msg>` via `4;` prefix; cleared on crash with `9;4;0`), `OSC 8 ; params ; uri` (scheme allowlist `http/https/file/mailto`, `<=2048 B`, `unique.Make[Hyperlink]` via `strings.Clone`, auto `id=b<N>` if omitted; independent of `SGR 0`), `OSC 22` (pointer shape), `OSC 66` (atomic scaled cells — never BiDi-split inside `OSC 66`) `[R224, R1261, R1338, R1385, R1546, R1823–1824, R1830]`.
   - **Zero-Copy Streaming Pass-Through:** `DCS q` (`Sixel`), `DCS tmux;` (doubled-`ESC` preserved), `APC _G` (Kitty Graphics), `OSC 52` write (`<=2 MiB`), `OSC 1337 File=` (`<=2 MiB`) — never buffered into `Grid` `[R50, R228, R481, R1264, R1267, R1822, R1825]`.
   - **Locally Answered `DECRQSS` (`DCS $ q Pt ST`):** Answer `m` (`SGR`) and `r` (`DECSTBM`) directly from active `Screen`; return `DCS 0 $ r ST` for unknown selectors `[R1656, R1827]`.
   - **Protocol Mode Relay:** Track & pass `Mode 2026` (1s watchdog), `Mode 2027`, `Mode 2031` (`CSI ? 996/997 n`), `Mode 2048` (`CSI 48;r;c;hp;wp t`), `BDSM` (`CSI 8 h/l`), `VTE` (`?2501`), `mintty` (`?77096`), `Kitty` keyboard stack (`kittyKbdDepth`), `modifyOtherKeys`, `1000..1007`, `2004`, `9001` `[R4.1, R119, R1621–1622, R1651–1652]`.

### 2.2 `internal/isolate` & `internal/security` Exact Pipeline Rules
1. **Security Pass (`SanitizeLine` — runs before Isolation & Shaping):**
   - Strip & count `U+E0000–U+E007F` invisible LLM Tag smuggling codepoints `[R162]`.
   - Track balance of `RLO`/`LRO`/`RLE`/`LRE`/`PDF` and `RLI`/`LRI`/`FSI`/`PDI`; auto-append closing `PDF`/`PDI` at EOL so Trojan Source overrides (`CVE-2021-42574`, e.g., `invoice_\u202efdp.exe`) can never bleed into the next shell prompt. When `warnSpoof == true`, record `SpoofOffsets` for `[RLO!]` badge rendering `[R38, R165, R1383]`.
   - Cap `Mn` combining marks per base rune at `maxCombining` (default `8`) `[R166, R1724]`.
   - Unfinished-line ceiling: if bytes without `\n`/`2026 l` exceed `MaxLineBytes` (`1 MiB`), flush raw immediately (zero OOM) `[R180]`.
2. **Hard Reorder Barriers (`SplitBarriers`):**
   - Segment every row into independent BiDi cells at:
     - Box-drawing (`U+2500–U+257F`, incl. `│┃║╭╮╰╯` and `ESC ( 0` mapped cells) `[R4.2, R203, R1051, R1762]`.
     - ASCII pipe `|` in SQL/Markdown tables, `docker compose` / `kubectl` prefixes, or `rustc`/`AI` diff gutters (`12 | +`) `[R74, R516, R1199, R1392]`.
     - Tab (`\t`, `Bidi: S`) `[R566, R1393]`.
     - Runs of `2+` consecutive ASCII spaces `0x20` (`alef-term`/`eza`/`eslint`/`Starship` columns — **never** breaking on `NBSP U+00A0` or `NNBSP U+202F`!) `[R4.2, R35, R1002, R1061, R1138]`.
     - Explicit `CHA` (`CSI n G`) right-prompt jump columns `[R334, R1426]`.
3. **Stateful Multi-Line Fence & Single-Pass `HL4`/`UTS #55` `LRI..PDI` Isolator (`PreIsolate`):**
   - **Code Fences:** Detect line-start ```` ``` ```` or `~~~` (`len >= 3`, ignoring indented inline triple-backticks); toggle `InCodeFence`. While `InCodeFence == true`, set `ForceLTR = true` (keeps code strictly LTR while Arabic comments inside code still shape cleanly). Reset on `AltScreen` toggle or `RIS` `[R335, R513, R1198, R1331]`.
   - **Regex-Free `O(n)` Token Scanner (wraps each token in `U+2066 LRI ... U+2069 PDI`, stripped post-BiDi):**
     1. Inline `` `...` `` backtick code spans (unclosed backtick closes at EOL without leaking) `[R512, R1333]`.
     2. URLs (`http://`, `https://`, `file://`, stripping trailing Arabic `،`/`؛`/`.`) & emails (`user@domain.tld`) `[R24, R1157, R1494]`.
     3. Windows (`C:\...`, `\\wsl.localhost\...`), Unix (`/usr/...`), and `file:line:col:` stack/grep prefixes `[R24, R1302, R1394]`.
     4. ISO dates/timestamps (`YYYY-MM-DD`, `YYYY-MM-DDTHH:MM:SSZ`), SemVer (`v2.14.0-rc.1`), IPv4/CIDR (`192.168.1.1/24`), and hex addresses (`0xc000...`) `[R39, R133, R1400, R1617]`.
     5. CLI flags (`--flag`, `-rf`, `"--flag"`, `'-x'`) preceded by whitespace `[R42, R1495]`.
     6. JSON/YAML `"key":` / `key:` structural pairs (`UTS #55`) `[R60, R1391]`.
     7. Structural line prefixes: `git log --graph` (`* | \ / <sha>`), diff headers/markers (`@@ ... @@`, `+ `, `- `, `~ `), `git` conflict headers (`^<<<<<<< |^=======$|^>>>>>>> `), container prefixes (`[pod-1] `), Markdown bullets/tasks (`- [x] `, `1. `), and progress bars (`[====> ] 50%`) `[R89, R126, R517, R520, R1197, R1396–1399, R1763]`.

### 2.3 `internal/render` Differential Flush & Crash Teardown
1. **Per-Row Render Pipeline (Zero Mutexes, Owned by G2):**
   - Iterate set bits in `Screen.DirtyRows` via `bits.TrailingZeros64` (`w &= w - 1`) `[R1375, R1476]`.
   - If `cfg.A11yLogical` OR row bytes are pure ASCII (`IsPureASCII`): emit logical runes + minimal `SGR` diffs directly (`0 allocs/op`) `[R213, R1371]`.
   - Else: extract logical cells → `SanitizeLine` → `SplitBarriers` → per-segment `PreIsolate` → `ShapeLogical` (preserving `Style`/`Link` handles via `LogIndex`; inside `│`-delimited cells pad `+CollapsedCells` spaces so `│` borders stay column-locked!) → `ResolveParagraph` + `ReorderVisualLine` (stripping `LRI`/`PDI`) → apply `AlignLeft`/`AlignRight`/`AlignAuto` → append `CUP` (`strconv.AppendInt`, zero `fmt.Sprintf`!) + minimal `SGR` deltas (pointer-equality on `unique.Handle[Style]`!) + `OSC 8` open/close with shared `id=` (always closed before `\n`) + trailing `EL` (`CSI K`) preserving `BCE` `[R90, R209, R224, R1373, R1403, R1478, R1840]`.
2. **Atomic Frame Flush & IME Cursor Anchor:**
   - Prepend `CSI ? 2026 h` (if `Mode2026Host`) + `CSI ? 25 l` (hide cursor during multi-row paint).
   - After appending all dirty rows, append `CUP` to the child's exact **visual** cursor `(CurRow, visualCol)` (keeping Windows TSF & Linux IBus IME popups anchored at the Arabic insertion point!) + `CSI ? 25 h` (if `CursorVis`) + `CSI ? 2026 l`.
   - Flush `outBuf` in **one** `writeFull(hostStdout, outBuf)` loop handling short writes `[R375, R1377, R1818]`.
3. **Scrollback Search, Copy & Reflow (`ScrollbackRing`):**
   - `Ctrl+Y` extracts logical UTF-8 for the last `OSC 133;C..D` command (joining `SoftWrapped` chains without spurious `\n`; falling back to last non-empty block if shell emits no `OSC 133`) `[R46, R1154, R1156, R1560]`.
   - `Ctrl+Alt+F` searches joined `SoftWrapped` logical rows via `shaper.NormalizeForSearch` (never `Ctrl+F`, avoiding bash/vim collision!) `[R1552, R1553, R1556]`.
   - On Main Screen `Resize()`, reflow `SoftWrapped` chains and re-anchor cursor to its logical rune; **never reflow `AltScreen`** `[R1554]`.
4. **Teardown / Crash Recovery Escape Burst:**
   - On exit/panic/child crash, emit defensive reset for any dirty mode: `CSI ? 2026 l` + `CSI ? 25 h` + `CSI 0 SP q` + `OSC 9;4;0 ST` (if `ProgressOn`) + `CSI ? 1000/1002/1003/1006/1004 l` + `CSI ? 2004 l` + `CSI ? 9001 l` + `CSI < <KittyKbdDepth> u` + `CSI > 4;0 m` + `ESC >` + `CSI ? 1 l` + `CSI 23;0 t` (if `TitlePushed`) + `SGR 0` `[R67, R733, R1338, R1417, R1621–1625, R1657, R1659, R1749]`.

---

## 3. Explicit Bans & Failure Modes (Module-Specific)

1. **Ban: 8-Bit C1 (`0x80–0x9F`) Dispatch Before UTF-8 Decoding** — UTF-8 `U+061C` (`ALM`) is `0xD8 0x9C`; raw `0x9C` triggers false `ST` and aborts `OSC 8` hyperlinks mid-Arabic `[R671, R1828]`.
2. **Ban: `bufio.Scanner`, Regex ANSI Stripping, or Backtracking Regexes in `PreIsolate`** — `bufio.Scanner` aborts at 64 KiB (`ErrTooLong`); ANSI regexes leak colon SGR (`:3m`); backtracking regexes invite `ReDoS` on hostile LLM streams `[R62, R501, R1494]`.
3. **Ban: Shaping `OSC 0/2/9/99/777` or Buffering `Sixel`/`APC`/`OSC 1337`** — OS titlebars/toasts render native DirectWrite/CoreText BiDi; buffering inline images OOMs `bayan` `[R93, R228, R1824]`.
4. **Ban: Forwarding `OSC 52 ; ... ; ?`, `ENQ` (`0x05`), or `CSI 21 t`** — Enables clipboard exfiltration, title leaks, and fake stdin keystroke injection `[R1008, R1083, R1382]`.
5. **Ban: `fmt.Sprintf`, Closures per `CSI`, `sync.Map`, or Unclipped `strings` Slices on Hot Path** — Causes heap allocations (`>0 allocs/op`) and pins `64 KiB` read buffers via `OSC 8` URI sub-slices (always `strings.Clone` + `strconv.AppendInt`) `[R1009, R1478, R1584, R1854]`.
6. **Ban: Forgetting `DECSTBM`/`DECSLRM` Cursor-Home, `SGR 22` Dual Reset, or `BCE`** — Breaks `less`, `htop`, `vim` status bars, `PSReadLine`/`chalk` dimmed text, and full-width colored banners `[R90, R1355, R1533]`.
7. **Ban: Unbounded `DEC 2026`, Unbounded `CSI` Params, Uncapped Zalgo, or `>64 KiB` `sync.Pool` Returns** — Freezes terminal on child crash, wraps `int32` to negative indices, or OOMs on `cat /dev/urandom` `[R180, R222, R503, R1719]`.
8. **Ban: Logging `SGR 8` Concealed Text or Mutating `Cell.Logical`** — Leaks passwords in `--trace` and destroys lossless `Ctrl+Y`/`--a11y` copy `[R1201, R1354]`.

---

## 4. Exhaustive Unit, Property, Fuzz & Benchmark Test Matrix

### 4.1 Targeted Unit & Protocol Matrix

| ID | Package | Raw Input / Scenario | Expected Result / Invariant | Round |
| :--- | :--- | :--- | :--- | :--- |
| **V01** | `vt` | `\x1b]8;;https://a.co\x07\xD8` \| `\x9Cمرحبا\x1b]8;;\x07` (split across 2 `Read`s) | `0x9C` does **NOT** trigger `ST`; `U+061C` reassembled intact with `0` `U+FFFD`; `OSC 8` link wraps `مرحبا` | `[R671, R1242, R1828]` |
| **V02** | `vt` | `\x1b[1;2;4:3;38:2::255:0:0;58:2::0:255:0mنص\x1b[22mب` | `نص` has `Bold\|Dim\|ULCurly` + FG/UL RGB; `ب` clears **both** `Bold` & `Dim` while preserving `ULCurly` & `UL` RGB | `[R62, R1351–1355, R1720]` |
| **V03** | `vt` | `\x1b[2;10r` then `CSI 69 h` + `CSI 5;20 s` then `ESC[;r` | Cursor homes on `DECSTBM`/`DECSLRM`; scrolling stays inside `[2..10]×[5..20]`; empty `ESC[;r` resets full screen | `[R72, R1532, R1533]` |
| **V04** | `vt` | Exact 80-col Arabic line in 80-col grid + `EL` (`CSI K`) + next char | Writing col `79` sets `PendingWrap=true` (no blank line); next printable char wraps (`SoftWrapped=true`) | `[R1007, R1537]` |
| **V05** | `vt` | `ب\x1b[4b` (`REP`) & `\x1b[999999999b` | `ب\x1b[4b` shapes connected `ببببب`; `999999999` saturates at `65535` / viewport clamp (no OOM) | `[R153, R1711, R1719]` |
| **V06** | `vt` | `\x1b[?2026hمرحبا` (no `2026 l`) under `testing/synctest` | Virtual clock advances `999 ms` → held; `+1 ms` (`1000 ms`) → auto-flushed & `SyncActive=false` in `<1 ms` wall time | `[R222, R472, R1859]` |
| **V07** | `vt` | `\x1b]52;c;?\x07`, `0x05` (`ENQ`), `\x1b[21t`, `\x1b]8;;javascript:alert(1)\x07x` | All 4 dropped/rejected; `OSC 11 ; ?` relays in `<5 ms`; `OSC 0 ; مرحبا\x1b[31m\x07` stays logical UTF-8 with `\x1b` stripped | `[R93, R1008, R1081–1083, R1382, R1385]` |
| **V08** | `vt` | `ESC ( 0 lqqqk ESC ( B`, `ESC =`/`>`, `DCS $ q m ST`, `DCS tmux;\x1b\x1b]8;;...\x1b\\` | `G0` maps `lqqqk` → `┌───┐` barriers; `ESC =`/`>` emits zero literals; `DECRQSS m` replies active SGR; `DCS tmux;` streams verbatim | `[R481, R1128, R1812, R1827]` |
| **V09** | `grid` | Overwrite col 1 (`Spacer`) of `🇪🇬` (`cols 0..1`) with `'ا'`; `ED 2` vs `ED 3` | Col `0` (`WideLead`) cleared to `' '`; `ED 2` archives main rows to ring; `ED 3` wipes ring & zeroes handles | `[R1007, R1015, R1358, R1558]` |
| **V10** | `grid` | `25,000` lines pushed into `10,000`-line ring + `Resize(80→45→120)` + `Ctrl+Alt+F` | Oldest=`15001`, newest=`25000`; `SoftWrapped` Arabic word matches across wrap; diacritic-insensitive search matches `مُحَمَّد` | `[R1551–1554, R1867]` |
| **V11** | `isolate` | ` ```go\n// تعليق\n```\nراجع https://ex.com C:\Users\أحمد\a.go --flag 2026-12-15` | Fence stays `DirLTR` (resets on `RIS`); URL, Windows path, `--flag`, ISO date isolated in balanced `LRI..PDI` (zero regexes) | `[R335, R1331, R1494–1495, R1617]` |
| **V12** | `isolate` | `│ لا إله │ 42 │`, `* \| a1b2c3d إصلاح`, `<<<<<<< فرع`, `{"msg":"مرحبا"}` | Each `│` cell shapes independently (+1 pad for `لا`); git graph, conflict header, and JSON key stay LTR-anchored | `[R60, R89, R1391–1396, R1840]` |
| **V13** | `security` | `invoice_\u202efdp.exe` + `U+E0001 U+E0061` + `ب` + `500× U+064E` + `\nnext` | 2 tags stripped; `RLO` closed at `\n` (`next` unaffected); marks capped at `8`; `[RLO!]` emitted if `--warn-bidi-spoof` | `[R38, R162, R166, R1383]` |
| **V14** | `render` | `\x1b[31mب\x1b[0mيا\x1b[31mن\x1b[0m` & split `OSC 8` `اضغط Go هنا` | SGR spans survive shaping+reordering (`بيان` fully joined); split `OSC 8` emits matching `id=b1` & closes before `\n` | `[R209, R224, R540, R1270]` |
| **V15** | `render` | `Alt-Screen` `vim` vs `claude` (`v2.1.89+`) & `--a11y` mode | `vim` raw pass-through; `claude` allowlisted per-barrier shaping; `--a11y` emits byte-exact logical UTF-8 (`0` `U+FE70–FEFF`) | `[R49, R201, R220]` |

### 4.2 Property, Chaos, `vttest` & Fuzz Verification
1. **`AssertGridInvariants(s *grid.Screen)`:** Asserts `len(Cells) == Rows*Cols`, `0 <= CurRow < Rows`, `0 <= CurCol < Cols`, zero orphaned `CellWideSpacer` without preceding `CellWideLead`, `0 <= ScrollTop < ScrollBot < Rows`, and `MarginL < MarginR` after every fuzzed op `[R1862]`.
2. **Chunk-Split Invariance (`TestChunkInvariance`):** Feeds golden `asciicast v3` streams (`claude_stream.cast`, `psql_table.cast`, `git_delta.cast`, `lazygit_split.cast`) as `1` full write AND as deterministic random `1–5` byte chunks (`rand.NewPCG(42, 0)`), asserting **byte-identical final 2D grids** across `45`, `80`, `120`, and `160` cols `[R1291, R1295, R1296, R1500, R1864]`.
3. **Concurrent Resize Stress (`TestResizeUnderLoad`):** Under `-race`, goroutine A floods `10,000` mixed RTL/ANSI lines while goroutine B resizes `(1×1 .. 240×80)` every `100 µs` → zero races, zero panics `[R1667, R1866]`.
4. **`vttest` Core Pass:** Headless grid oracle passes `vttest` cursor movement, `DECSTBM`/`DECSLRM`, `IRM`/`ICH`/`DCH`/`ECH`, `xenl`, `DECSC`/`DECRC`, `DECDWL`, and `ESC ( 0` `[R1294]`.
5. **Fuzz Targets (`testdata/fuzz/`):**
   - `FuzzVTParser`: seeded with `0xD8 0x9C` inside `OSC 8`, `CSI 2147483648;999999999H`, `CSI 999999999b`, unterminated `OSC`/`APC` + `CAN`/`SUB`, malformed colon SGR `::::`, invalid UTF-8 `0xF0 0x9F 0x87 0xEA 0xFF 0xC0 0xAF 0xD8` `[R1863]`.
   - `FuzzPreIsolate`: seeded with `200× backticks + https:// + 200× / + 100× │ + Arabic` asserting `O(n)` runtime & balanced `LRI`/`PDI` `[R1494, R1516]`.
   - `FuzzSanitizeLine`: seeded with `10,000` Zalgo marks, `U+E0000..E007F` tags, nested `RLO`/`LRO`/`RLI` `[R166, R1383]`.

### 4.3 Hard Performance & CI Gates
```bash
# 1. Deterministic watchdog & coalescing timers (fake clock, <1 ms wall time) [R472, R1859]
GOEXPERIMENT=synctest go test -race -tags=goexperiment.synctest ./internal/vt ./internal/render

# 2. Race, shuffle, vet, >=80% coverage, chunk invariance & resize stress [R1667, R1668, R1755]
go test -race -shuffle=on -vet=all -coverprofile=cov_vt.out ./internal/vt ./internal/grid ./internal/render ./internal/isolate ./internal/security

# 3. Hard 0-alloc assertions & Go 1.24 b.Loop() benchmarks [R1224, R1582, R1662]
#    Required: BenchmarkASCIIFastPath == 0 allocs/op (< 500 ns/row)
#    Required: BenchmarkVTColorFlood  == 0 allocs/op
#    Required: BenchmarkMixedArabic80x24 < 2,000,000 ns/op (2 ms/frame)
#    Required: 100 MB flood RSS < 30 MiB
go test -run 'TestASCIIFastPathZeroAllocs|TestVTZeroAllocs|TestFloodMemoryCeiling' ./internal/vt ./internal/render
go test -bench='BenchmarkASCIIFastPath|BenchmarkVTColorFlood|BenchmarkMixedArabic80x24' -benchmem -count=10 ./internal/vt ./internal/render

# 4. Fuzz smoke gate (30s per target) [R1863]
go test -fuzz=FuzzVTParser   -fuzztime=30s ./internal/vt
go test -fuzz=FuzzPreIsolate -fuzztime=30s ./internal/isolate
```

---

## 5. Traceability Checklist

- [x] **VT500 FSM, UTF-8 Carryover & C1 Collision:** `R50`, `R151–155`, `R160`, `R178`, `R403–404`, `R451–460`, `R501`, `R671–700`, `R1007`, `R1128`, `R1242`, `R1297`, `R1367`, `R1378`, `R1513`, `R1531–1540`, `R1584`, `R1711–1720`, `R1776`, `R1812–1813`, `R1828–1829`.
- [x] **SGR, Colon Sub-Params, Colors & `BCE`:** `R62`, `R90`, `R1161–1166`, `R1351–1360`, `R1714`, `R1718`, `R1720`.
- [x] **Modern `OSC`, `DCS`, `APC`, `DEC 2026` & Capability Modes:** `R4.1`, `R40`, `R46`, `R49`, `R79`, `R88`, `R93`, `R119`, `R154`, `R221–230`, `R401–410`, `R472`, `R481`, `R487`, `R514–515`, `R518`, `R1012–1016`, `R1231`, `R1234–1236`, `R1261–1270`, `R1338`, `R1541–1550`, `R1564`, `R1621–1625`, `R1651–1660`, `R1821–1830`, `R1881`, `R1885`.
- [x] **Grid Layout, `unique.Handle[Style]`, Dirty Bitset & `10,000`-Line Ring:** `R471`, `R1011`, `R1015`, `R1151–1160`, `R1167–1168`, `R1373–1377`, `R1476`, `R1478`, `R1514`, `R1551–1560`, `R1853–1854`, `R1862`, `R1867`.
- [x] **Reorder Barriers, `HL4`/`UTS #55` Isolation & AI CLI Fences:** `R4.2`, `R21`, `R24`, `R35`, `R42`, `R60`, `R74`, `R89`, `R126`, `R203`, `R209`, `R275–277`, `R334–336`, `R414`, `R512–513`, `R516–520`, `R540`, `R566`, `R1005`, `R1051`, `R1061–1069`, `R1131–1140`, `R1191–1200`, `R1232`, `R1301–1304`, `R1331–1339`, `R1391–1400`, `R1487`, `R1494–1498`, `R1516`, `R1761–1770`.
- [x] **Security Hardening (`CWE-150`, `CVE-2021-42574`, `U+E0000`, Zalgo):** `R38`, `R161–168`, `R180`, `R261`, `R1008`, `R1053`, `R1081–1084`, `R1381–1385`.
- [x] **60 Hz Emitter, IME Cursor Sync, Testing & Benchmarks:** `R69`, `R375`, `R733–734`, `R1003`, `R1224`, `R1291–1299`, `R1472`, `R1491`, `R1515`, `R1577`, `R1582–1590`, `R1662–1668`, `R1818`, `R1855–1860`, `R1863–1866`.
