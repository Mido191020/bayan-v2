> **Precedence Rule:** When this document and existing repository code disagree, follow the conventions in the existing code and report each inconsistency in your final reply.

# Module Specification: `internal/ucd`, `internal/bidi`, `internal/shaper` & `internal/width` (Bayan v1.0)

> **Scope:** Pure-Go (`CGO_ENABLED=0`, `unsafe`-free, `GOOS=wasip1`-compatible), zero-external-runtime-dependency core text engine for `bayan` v1.0 (`Option E` Split-Guarantee Architecture), implementing Unicode 18.0.0 `UAX #9`, `ArabicShaping` / `DerivedJoiningType`, `UAX #29`, `UAX #11`, and `UAX #14`.

---

## 1. Architecture, Conflict Resolutions & Exact Go Data Structures

### 1.1 Canonical Conflict Resolutions (Resolving Contradictions Across Rounds)

| Topic | Conflicting Round Signals | Final Canonical Decision (`v1.0.0`) & Rationale |
| :--- | :--- | :--- |
| **Pinned Unicode Version** | Go 1.24 stdlib (`15.0.0`) vs `16.0.0` (`R1752`) vs `17.0.0` (`R1370`) vs `18.0.0` (`R66`, `R142`, `Gap 2`) | **Pin UCD `18.0.0`** (`const UnicodeVersion = "18.0.0"`). Superset of 16.0/17.0 (includes `U+061D`, Extended-B/C, `GB9c`/`InCB`, `# @missing: 0860..08FF -> AL`). Never use Go 1.24 `unicode` stdlib (`15.0.0`) for BiDi/joining/width. |
| **Joining Table Source** | `ArabicShaping.txt` (`R314`, `R531`) vs `DerivedJoiningType.txt` (UTC #188 `L2/26-151`, `R66`, `R175`) | **Parse `extracted/DerivedJoiningType.txt`** for `Joining_Type` (captures derived `T` on `Mn`/`Me`/`Cf` and all 7 `C` join-causers) + `UnicodeData.txt` decomposition tags (`<isolated>/<final>/<initial>/<medial>`) for Forms-A/B. |
| **Lookup Table Layout** | Flat `[65536]uint8` BMP + SMP binary search (`R762`, `R1372`) vs 2-stage page table (`Gap 2`, `R172`, `R1752`) | **Hybrid L1-hot `[256]uint8` (`U+0600–06FF`) + deduplicated 2-stage page table (`stage1[cp>>8]` → `stage2[idx][cp&0xFF]`)** packing 5-bit `BidiClass` + 3-bit `JoiningType` into `1 uint8`. Covers all 17 planes (`0x0000–0x10FFFF`) in `<120 KiB` `.rodata` with branchless `O(1)` lookup (`~1.5 ns`, zero SMP binary search). |
| **Grapheme/Width Engine** | `github.com/rivo/uniseg` (`R36`, `R54`) vs zero-dep UCD tables (`R288`, `R1370`, `R1756`) | **Zero-dependency pure-Go UCD 18.0.0 tables (`internal/ucd` + `internal/width`)**. Eliminates `rivo/uniseg#63` drift, keeps `pkg/` promotion zero-dep, and aligns width/BiDi/joining to one UCD version. (`rivo/uniseg` / `x/text` allowed only under `//go:build oracle` tests.) |
| **`U+FDFD` (`﷽`) Class & Width** | `ON` (`R108`) vs `AL` (`R1726`); width `1` vs `4–12` (`R60`, `R108`, `R1726`) | Follow UCD `DerivedBidiClass.txt`: **`U+FDFD` = `ON`** (non-mirrored, unbreakable), **`U+FDFC` (`﷼`) = `AL`**, **`U+FDF2` (`ﷲ`) = `AL`**, **`U+FDFA` (`ﷺ`) = `AL`**. `DisplayWidth = 1` (matches terminal `CUP` advance) + `FlagWideAnomaly` bit for diagnostics. |
| **`Lam-Alef` (`لا`) Cell Collapse** | 2 logical cells vs 1 visual `U+FEFB` cell (`R1`, `R36`, `R1443`, `R1840`) | `ShapeLogical` emits `U+FEF5–FEFC` (`CellWidth = 1`) and returns `CollapsedCells int`. Expose `LamAlefMode`: **`LamAlefPadTable`** (default: `+1` space pad inside `│`-delimited cells so table borders never shift left), `LamAlefCompact` (prose), `LamAlefLogical` (`--a11y` / `--no-shape`). |
| **`ZWNJ`/`ZWJ` Post-Shaping** | Preserve (`R14`) vs omit in visual grid (`R1254`, `R1835`) | Always keep verbatim in `Cell.Logical` (`Ctrl+Y`, `--a11y`). In `ModePresentationForms` visual output, **omit Arabic `U+200C`/`U+200D` after shaping** (prevents `□`/1-cell gaps on legacy terminals), while **retaining `U+200D` inside `Emoji_ZWJ_Sequence`**. |
| **`U+00AD` (Soft Hyphen) Width** | `0` (`R164`) vs `1` (`R1365`) | **Default `1`** (matches Windows Terminal & `glibc wcwidth` cursor advance), with `WidthOptions.SoftHyphenZero = true` opt-in for terminals hiding `SHY`. |
| **`U+0649` (`ى`) Joining Type** | Classical Arabic `R` vs UCD `D` (`R469`, `R1450`) | **Follow UCD strictly (`D`)**: Isolated/Final `U+FEEF`/`U+FEF0`, Initial/Medial Forms-A `U+FBE8`/`U+FBE9`. Preserves Uyghur/Kazakh while rendering Arabic word-final `على` identically. |
| **Default Base Direction** | `DirLTR` vs `DirAuto` (`R1342`, `R1770`) | **Default `DirAuto` (`P2`/`P3` first-strong skipping isolates)** + `--align=left` default (`R194`, `R1403`). Naturally keeps JSON/Go/SQL lines (`"key": "عربي"`) LTR while making pure Arabic lines RTL; overridable via `--dir=auto\|ltr\|rtl`. |

---

### 1.2 Package Topology & Zero-Dependency Build Guarantees
- `cmd/gen-ucd` (`//go:build ignore` or standalone generator): reads SHA-256-verified UCD 18.0.0 `.txt` files, emits deterministic `gofmt`-formatted `.go` `.rodata` arrays with `SPDX-License-Identifier: MIT`, zero timestamps, zero `init()` functions, and `--check` CI drift mode `[R282, R589, R1289, R1698, R1752, R1760]`.
- `internal/ucd`: static `.rodata` property tables (`BidiClass`, `JoiningType`, `Mirroring`, `Brackets`, `PresForms`, `WidthClass`, `GraphemeProp`, `LineBreakProp`) `[R1752, R1801]`.
- `internal/bidi`: full `UAX #9` Rev 52 paragraph & wrapped-line engine + `VisualToLogical` recovery `[R1511]`.
- `internal/shaper`: logical-order 8-script contextual shaper + `NFC` fast-path + `UnshapePresentationForms` + search normalizer `[R1512]`.
- `internal/width`: `UAX #29` Rev 47 grapheme clusters, `UAX #11` display width, `UAX #14` line-break pre-wrap, grapheme-safe truncation `[R1370]`.
- **Hard Invariants:** `CGO_ENABLED=0`, zero `unsafe`, zero `//go:linkname`, zero `fmt.Print*`, zero `init()` functions, compiles under `GOOS=wasip1 GOARCH=wasm` `[R589, R1104, R1477, R1753]`.

---

### 1.3 Exact Go Data Types, Bitmasks & Interfaces

#### A. `internal/ucd/types.go` (Packed 1-Byte Core Property Layout)
```go
package ucd

const UnicodeVersion = "18.0.0"

// BidiClass occupies bits 0..4 (5 bits, 23 values).
type BidiClass uint8

const (
	L   BidiClass = iota // Left_To_Right
	R                    // Right_To_Left
	AL                   // Arabic_Letter
	EN                   // European_Number
	ES                   // European_Separator
	ET                   // European_Terminator
	AN                   // Arabic_Number
	CS                   // Common_Separator
	NSM                  // Nonspacing_Mark
	BN                   // Boundary_Neutral
	B                    // Paragraph_Separator
	S                    // Segment_Separator
	WS                   // White_Space
	ON                   // Other_Neutral
	LRE                  // Left_To_Right_Embedding
	LRO                  // Left_To_Right_Override
	RLE                  // Right_To_Left_Embedding
	RLO                  // Right_To_Left_Override
	PDF                  // Pop_Directional_Format
	LRI                  // Left_To_Right_Isolate
	RLI                  // Right_To_Left_Isolate
	FSI                  // First_Strong_Isolate
	PDI                  // Pop_Directional_Isolate
)

// JoiningType occupies bits 5..7 (3 bits, 6 values).
type JoiningType uint8

const (
	JoinU JoiningType = iota // Non_Joining
	JoinR                    // Right_Joining
	JoinD                    // Dual_Joining
	JoinL                    // Left_Joining
	JoinC                    // Join_Causing (all 7 UCD codepoints incl. U+0640, U+200D)
	JoinT                    // Transparent (Mn, Me, Cf)
)

const (
	bidiMask  uint8 = 0x1F // bits 0..4
	joinShift uint8 = 5    // bits 5..7
)

type BracketType uint8

const (
	BracketNone  BracketType = iota
	BracketOpen              // BidiBrackets.txt 'o'
	BracketClose             // BidiBrackets.txt 'c'
)

type BracketInfo struct {
	Pair rune
	Type BracketType
}

// PresForm holds [Isolated, Final, Initial, Medial] runes (0 if unmapped).
type PresForm [4]rune

// Leaf lookups MUST stay < 80 compiler AST nodes to inline (-gcflags="-m=2") [R1585].
func LookupPacked(r rune) uint8 {
	if uint32(r) <= 0x06FF && r >= 0x0600 {
		return arabicBlockFast[r-0x0600] // L1-hot [256]uint8 [R1752]
	}
	if uint32(r) > 0x10FFFF {
		return uint8(L)
	}
	return bidiJoinStage2[bidiJoinStage1[uint32(r)>>8]][uint8(r)]
}

func ClassOf(r rune) BidiClass       { return BidiClass(LookupPacked(r) & bidiMask) }
func JoiningOf(r rune) JoiningType   { return JoiningType(LookupPacked(r) >> joinShift) }
func MirrorOf(r rune) (rune, bool)   // BidiMirroring.txt (only Bidi_Mirrored=Yes)
func BracketOf(r rune) BracketInfo   // BidiBrackets.txt (canonical equivalents included)
func PresFormOf(r rune) (PresForm, bool)
```

#### B. `internal/bidi/bidi.go` (Zero-Alloc Paragraph & Wrapped-Line Engine)
```go
package bidi

import "github.com/Mido191020/bayan/internal/ucd"

const (
	MaxDepth    = 125 // UAX #9 X1-X8 explicit embedding/isolate cap [R97, R552, R1341]
	MaxBrackets = 63  // UAX #9 BD16/N0 fixed paired-bracket stack cap [R236, R551, R1347]
	MaxScratch  = 4096 // Shrink pooled/reusable slices exceeding 4096 runes [R1376]
)

type Dir uint8

const (
	DirAuto Dir = iota // P2/P3 first-strong (skipping isolates), defaults to LTR [R567]
	DirLTR             // Force paragraph level 0
	DirRTL             // Force paragraph level 1
)

type Override uint8

const (
	OverrideNeutral Override = iota
	OverrideLTR
	OverrideRTL
)

type stackEntry struct {
	level    uint8
	override Override
	isolate  bool
}

type bracketEntry struct {
	openIdx   int
	closeRune rune
}

type bracketPair struct {
	openIdx  int
	closeIdx int
}

type Run struct {
	Start int
	End   int
	Level uint8
}

// Scratch is owned by a single goroutine (zero mutexes, zero pointers -> GC noscan) [R1376, R1851].
type Scratch struct {
	stack       [MaxDepth + 2]stackEntry // 127 slots on struct/stack [R1341]
	brackets    [MaxBrackets]bracketEntry
	pairs       [MaxBrackets]bracketPair
	runBuf      [16]Run // Covers 99% of lines with 0 heap allocs [R1583]
	origTypes   []ucd.BidiClass
	workTypes   []ucd.BidiClass
	levels      []uint8
	isoSeqIdx   []int
	visualOrder []int // visual pos -> logical index (-1 for X9 removed) [R564]
	mirrorRunes []rune
}

type ParagraphResult struct {
	BaseLevel uint8
	Levels    []uint8         // len == len(runes), slice backed by Scratch
	OrigTypes []ucd.BidiClass // Needed for per-wrapped-line L1 reset
	WorkTypes []ucd.BidiClass
	AllLTR    bool            // True iff fast-path or all levels == 0
}

type LineResult struct {
	Order     []int  // Visual -> logical index (-1 omitted from output)
	Mirrored  []rune // L4-mirrored visual runes (or logical index lookup)
	MaxLevel  uint8
	MinOdd    uint8
}

// IsPureASCII uses safe 8-byte SWAR (no unsafe); ONLY valid BiDi bypass [Gap 2, R64, R1371].
func IsPureASCII(b []byte) bool

// ResolveParagraph executes UAX #9 P2-P3, X1-X10, W1-W7, N0-N2, I1-I2 once per paragraph [R1493, R1511].
func ResolveParagraph(runes []rune, base Dir, s *Scratch) ParagraphResult

// ReorderVisualLine executes UAX #9 L1, L2 (grapheme-atomic), and L4 on slice [start:end] of a paragraph [R1348, R1493].
// clusterStarts[i] == true marks a UAX #29 grapheme cluster boundary within line.
func ReorderVisualLine(
	paraRunes []rune,
	para ParagraphResult,
	lineStart, lineEnd int,
	clusterStarts []bool,
	s *Scratch,
) LineResult

// VisualToLogical reverses visual->logical FIRST, then unfolds Presentation Forms SECOND [R28, R81].
func VisualToLogical(visual string) string
```

#### C. `internal/shaper/shaper.go` (Logical-Order Contextual Shaper)
```go
package shaper

type Mode uint8

const (
	ModePresentationForms Mode = iota // Compatibility Renderer (WT/conhost/Alacritty/VS Code) [Gap 3]
	ModeLogical                       // Pass-through for --a11y (UIA/liblouis) & --no-shape (HarfBuzz) [R214, R1263]
)

type LamAlefPolicy uint8

const (
	LamAlefPadTable LamAlefPolicy = iota // Default: report CollapsedCells so │-tables pad +1 space [R1840]
	LamAlefCompact                       // Emit U+FEF5..FEFC without padding
	LamAlefKeepSplit                     // Code-line caret alignment mode: skip Lam-Alef collapse [R1398]
)

type Options struct {
	Mode             Mode
	LamAlef          LamAlefPolicy
	NormalizeKashida bool // Default false; opt-in strips U+0640 for search only [R1002]
	StripLeadingBOM  bool // Default true: strip U+FEFF only at index 0 of line/stream [R358]
}

type ShapedGlyph struct {
	Rune      rune
	LogIndex  int   // Maps back to original logical rune (Lam-Alef maps to Lam's index) [DESIGN]
	CellWidth uint8 // 0=combining, 1=normal, 2=wide
	Flags     uint8 // FlagWideAnomaly (U+FDFD), FlagCollapsedLamAlef, FlagPreShaped
}

const (
	FlagWideAnomaly      uint8 = 1 << 0 // U+FDFD Basmala [R108, R1726]
	FlagCollapsedLamAlef uint8 = 1 << 1 // 2 logical runes -> 1 visual cell [R1840]
	FlagPreShaped        uint8 = 1 << 2 // Already positional Forms-A/B [R319]
)

type ShapeResult struct {
	Glyphs         []ShapedGlyph
	CollapsedCells int // Number of Lam-Alef -1 width collapses in this run [R1840]
}

// ShapeLogical runs conditional NFC + contextual joining on logical runes BEFORE BiDi L2 & SGR split [R209, R540, R1512].
func ShapeLogical(in []rune, opts Options, out []ShapedGlyph) ShapeResult

// UnshapePresentationForms maps U+FE70-FEFC & positional Forms-A back to logical U+0621-064A
// (expanding U+FEF5-FEFC to 2 runes) for --unshape-a11y / clipboard recovery [R1038, R1530].
func UnshapePresentationForms(in []rune, out []rune) []rune

// NormalizeForSearch strips Mn tashkeel, normalizes Alef variants (أ/إ/آ/ٱ->ا),
// and optionally folds ى->ي / ة->ه for Ctrl+F scrollback search [R1553, R1729].
func NormalizeForSearch(in string, foldYehTeh bool) string
```

#### D. `internal/width/width.go` (`UAX #29` Clusters, `UAX #11` Width & `UAX #14` Line Break)
```go
package width

import "iter"

type Options struct {
	Mode2027       bool // CSI ? 2027 $ p confirmed: VS16/Keycap/ZWJ clusters = width 2 [R1262, R1834]
	AmbiguousWide  bool // Default false (box-drawing & Western/Arabic A = 1); true for CJK locales [R262, R1361]
	SoftHyphenZero bool // Default false (U+00AD = 1 matching WT/glibc); true for invisible-SHY hosts [R1365]
}

type Cluster struct {
	Start int   // Rune index start in input
	End   int   // Rune index end (exclusive)
	Width uint8 // Always in {0, 1, 2} [R1865]
	Flags uint8 // ClusterEmojiZWJ, ClusterRegionalIndicator, ClusterWideAnomaly
}

// Clusters yields UAX #29 Rev 47 grapheme clusters (0 allocs via Go 1.23+ iter.Seq) [R1041, R1253].
func Clusters(runes []rune, opts Options) iter.Seq[Cluster]

// RuneWidth returns terminal cell width of a single rune under opts.
func RuneWidth(r rune, opts Options) uint8

// StringWidth sums cluster display widths (never per-rune len/wcwidth summation) [R36, R1840].
func StringWidth(s string, opts Options) int

// WrapLogical wraps logical runes to <= maxCols using UAX #14 non-break rules
// (U+0600-0605, U+06DD, ZWNJ, WJ) BEFORE per-line UAX #9 L1-L4 [R48, R54, R1784].
func WrapLogical(runes []rune, maxCols int, opts Options, breaksOut []int) []int

// Truncate slices strictly on UAX #29 cluster boundaries to <= maxCols, appending ellipsis if cut [R1005, R1368].
func Truncate(runes []rune, maxCols int, ellipsis rune, opts Options) []rune
```

---

## 2. Exact Algorithm & Edge-Case Rules

### 2.1 `internal/ucd` Table Generation & `@missing` Semantics
1. **Complete UCD File Set:** `cmd/gen-ucd` pins and SHA-256-verifies Unicode 18.0.0: `extracted/DerivedBidiClass.txt`, `extracted/DerivedJoiningType.txt`, `BidiBrackets.txt`, `BidiMirroring.txt`, `UnicodeData.txt`, `EastAsianWidth.txt`, `auxiliary/GraphemeBreakProperty.txt`, `emoji/emoji-data.txt`, `LineBreak.txt` `[Gap 2, R66, R1253, R1370, R1698]`.
2. **`# @missing:` Unassigned Defaults:** Parse `# @missing:` headers directly from `DerivedBidiClass.txt` (`0590..05FF -> R`, `0600..07BF -> AL`, `0860..08FF -> AL`, `FB50..FDFF -> AL`, `FE70..FEFF -> AL`, `1EE00..1EEFF -> AL`, `10EC0..10EFF -> AL`, default `0000..10FFFF -> L`). Fixes the old `golang.org/x/text` bug that misclassified Arabic Extended-B `0870..089F` as `R` `[Gap 2, R175, R461]`.
3. **All 7 `Joining_Type=C` Codepoints:** `DerivedJoiningType.txt` yields all 7 `JoinC` codepoints (`U+0640`, `U+07FA`, `U+0883..0885`, `U+180A`, `U+200D`) plus derived `JoinT` (`Mn`, `Me`, `Cf`) `[Gap 2, R66, R531]`.
4. **Forms-A/B Positional Sub-Ranges:** Extract `[Iso, Fin, Ini, Med]` strictly from `UnicodeData.txt` `<isolated>`, `<final>`, `<initial>`, `<medial>` compatibility tags (mapping `U+FB50–FBB1`, `U+FBE8–FBE9`, `U+FBFC–FBFF`, `U+FE70–FEFC`). Explicitly tag `U+FD3E/F` (`﴾ ﴿`) and honorifics (`U+FDF2`, `U+FDFA`, `U+FDFB`) as **non-positional** so pre-shaped detectors never hit the `35.6%` Forms-A false-positive bug `[R42, R1528]`.

### 2.2 `internal/bidi` (`UAX #9` Rev 52 Exact Pass Order)
1. **Valid Fast-Path Only:** Check `IsPureASCII(bytes)` via safe 8-byte SWAR `(binary.LittleEndian.Uint64(b) & 0x8080808080808080) == 0`. Only when `base == DirAuto || base == DirLTR` AND every byte `< 0x80` may UAX #9 be skipped (`AllLTR = true`, `0 allocs/op`, `<0.5 µs/row`) `[Gap 2, R64, R1371]`.
2. **Paragraph Boundaries (`P1`):** Split on `B` (`\n`, `\r\n`, `U+0085`, `U+2029`) and optionally `U+2028` (`Line Separator`, treated as paragraph reset in log/JSON streams) `[R360, R565, R570, R1366]`.
3. **Paragraph Base Level (`P2`/`P3`):** If `DirAuto`, scan forward skipping isolate spans (`LRI`/`RLI`/`FSI` to matching `PDI`) for the first `L`, `R`, or `AL`; if `R`/`AL` → level `1`, else `0` (so pure-digit lines like `2026-12-15` stay LTR) `[R567, R1342]`.
4. **Explicit Levels & Isolates (`X1–X8`):**
   - Stack `s.stack[0..126]` (`MaxDepth = 125`), tracking `overflowIsolateCount`, `overflowEmbeddingCount`, and `validIsolateCount` independently `[R97, R552, R1341]`.
   - `FSI` (`U+2068`) runs `P2`/`P3` lookahead to its matching `PDI` (or paragraph end) to resolve dynamically to `LRI` or `RLI` (`X5c`) `[R553, R1619]`.
   - Enforce exact UTC #189 `C1` (`PDI` properly closing/joining isolating run sequences after `LRO`/`RLO` overrides — `BD9`/`BD13`/`X10`) and `C2` (overflow isolate not splitting a level run — `BD7`/`BD13`/`X5b`/`X10`) `[Gap 2]`.
5. **`X9` & `X10` (Isolating Run Sequences):**
   - `X9`: mark `LRE`, `RLE`, `LRO`, `RLO`, `PDF`, `BN` as removed (`Order` omits them / logical-to-visual = `-1`), keeping `LRI`, `RLI`, `FSI`, `PDI` alive to delimit Isolating Run Sequences in `X10` `[R564, R1343]`.
   - Compute `sos` and `eos` from the higher of the sequence's level and adjacent sequence/paragraph boundary levels.
6. **Weak Types (`W1 → W2 → W3 → W4 → W5 → W6 → W7` — Strict Order):**
   - **`W1`:** Each `NSM` adopts the preceding character's type in the IRS (or `sos` if first) — **EXCEPT** if preceded by `LRI`, `RLI`, `FSI`, or `PDI`, in which case `NSM` becomes **`ON`** `[R556, R1344]`.
   - **`W2`:** Search backward in IRS for first strong type (`L`, `R`, `AL`); if **`AL`** (including `ALM U+061C`), convert `EN` → **`AN`**. (`RLM U+200F` is `R` and does **not** convert `EN` → `AN`!) `[R109, R557, R1258, R1345]`.
   - **`W3`:** All `AL` → `R` `[R557]`.
   - **`W4`:** Single `ES` (`+`/`-`) between `EN` and `EN` → `EN` (**never** between `AN` and `AN`!). Single `CS` (`.`, `,`, `:`, `/`, `، U+060C`, `NBSP U+00A0`, `NNBSP U+202F`) between `EN`–`EN` → `EN` and between `AN`–`AN` → `AN`. Double separators (`12//2026`) break the rule `[R39, R558, R1346, R1613, R1620]`.
   - **`W5`:** Contiguous `ET` (`$`, `%`, `#`, `٪ U+066A`, `؉ U+0609`, `؊ U+060A`) adjacent to **`EN`** (including Persian `U+06F0–06F9`!) → `EN`. Does **NOT** apply to `AN` (`U+0660–0669`) or `AL` (`U+FDFC ﷼`) `[R39, R105, R412, R413, R559, R1346, R1612, R1726, R1848, R1850]`.
   - **`W6`:** Remaining `ET`, `ES`, `CS` → `ON` `[R39, R560, R1346]`.
   - **`W7`:** Search backward for strong type (`L`, `R`, or `sos`); if `L`, convert `EN` → `L` `[R560]`.
7. **Neutral & Isolate Types (`N0 → N1 → N2`):**
   - **`N0` (`BD16`):** Scan `BidiBrackets.txt` pairs (honoring canonical equivalents like `U+3008`/`U+2329`) with fixed `[63]bracketEntry` stack; **if stack reaches 63 entries, stop bracket resolution for this IRS per UAX #9** `[R236, R551, R555, R1347]`. Insertion-sort found pairs by `openIdx` `[R1049]`. Resolve pair direction against strong types (`L`, `R`; `AN`/`EN` count as `R`) inside and preceding the bracket pair.
   - **`N1`/`N2`:** Neutrals (`ON`, `WS`, `FSI`, `LRI`, `RLI`, `PDI`, `S`) between matching strong types (`AN`/`EN` treated as `R`) adopt that strong type (`N1`); otherwise adopt embedding direction `e` (`N2`). `BN` is transparent `[R561, R568]`.
8. **Implicit Levels (`I1`/`I2`):** Even level: `R` `+1`, `AN`/`EN` `+2`. Odd level: `L`/`EN`/`AN` `+1`.
9. **Per-Wrapped-Line Reordering (`L1 → L2 → L4` — UAX #9 §3.4):**
   - Run **separately on each wrapped visual line `[lineStart:lineEnd]`** after `WrapLogical` `[R1348, R1493]`.
   - **`L1`:** Reset levels of `S` (`\t`), `B`, and any sequence of `WS`/`FSI`/`LRI`/`RLI`/`PDI` immediately preceding `S`, `B`, or `lineEnd` back to `para.BaseLevel` `[R268, R554, R566, R1348, R1393]`.
   - **`L2`:** For `lvl := maxLevel; lvl >= minOdd; lvl--`, reverse contiguous runs with `level >= lvl` using `slices.Reverse` on **atomic `UAX #29` grapheme cluster indices** (and atomic `WIDE_CHAR` + `Spacer` pairs), keeping trailing `Mn` marks *after* their base rune `[R32, R478, R562, R1015, R1349]`.
   - **`L4`:** For every rune at an **odd** resolved level (`level % 2 == 1`), replace with `ucd.MirrorOf(r)` if `Bidi_Mirrored == Yes` (`()[]{}<>«»‹›≤≥∑∫`). Never mirror `U+FD3E/F` (`Bidi_Mirrored = No`), box-drawing (`U+250C`/`2510`), or even-level `LRI`-isolated code `[R269, R563, R1266, R1269, R1349, R1727]`.
   - Strip `LRI`/`RLI`/`FSI`/`PDI` at final visual cell emission `[R1343]`.
10. **Visual-to-Logical Clipboard Recovery (`VisualToLogical`):** Mirroring ICU `UBIDI_REORDER_INVERSE_LIKE_DIRECT`, ALWAYS **(1) reorder visual→logical FIRST**, and **(2) unfold Presentation Forms (`UnshapePresentationForms`) SECOND** — preventing `ولا` (`ﻻو`) from silently corrupting into `وال` `[R28, R81, R1038]`.

### 2.3 `internal/shaper` (Logical-Order 8-Script Contextual Shaping)
1. **Mode Bypass:** If `opts.Mode == ModeLogical` (`--a11y` or `--no-shape`), skip all Presentation Forms mapping and emit logical runes verbatim (`LogIndex = i`), honoring only `StripLeadingBOM` `[Gap 3, R214, R1263]`.
2. **Leading BOM Strip:** If `opts.StripLeadingBOM` and `len(in) > 0 && in[0] == 0xFEFF`, drop `in[0]` (only at index `0`; preserve mid-stream `U+FEFF`) `[R358, R1423]`.
3. **Conditional `NFC` Pre-Pass:** Scan `in` for any combining mark `r >= 0x064B`; only if present, fold canonical Arabic NFD pairs (`U+0627+0654 → U+0623`, `U+0627+0655 → U+0625`, `U+0627+0653 → U+0622`, `U+0648+0654 → U+0624`, `U+064A+0654 → U+0626`) so macOS APFS NFD filenames join and form `Lam-Alef` ligatures cleanly `[R98, R351, R1035]`. Never run `NFKC` `[R1031]`.
4. **Pre-Shaped Idempotency:** If a rune is already a positional glyph in `U+FE80–FEFC` or a positional Forms-A slot (excluding `U+FD3E/F`, `U+FDF2`, `U+FDFA`, `U+FDFB`), emit unchanged with `FlagPreShaped` `[R42, R319, R1528]`.
5. **`T`-Skipping Neighbor Resolution:** For each rune at logical index `i` with `jt := ucd.JoiningOf(r)`:
   - Scan left (`prev`) skipping all `JoinT` marks (`U+064B–065F`, `U+0670`, `U+06D6–06DC`, `U+06DF–06E4`, `U+06E7–06ED`, `U+08D3–08FF`). `joinRight = prevExists && (prevJT == JoinD || prevJT == JoinL || prevJT == JoinC)` `[R465, R466, R1036, R1527, R1723, R1724]`.
   - Scan right (`next`) skipping all `JoinT` marks. `joinLeft = nextExists && (nextJT == JoinD || nextJT == JoinR || nextJT == JoinC)` `[R1527]`.
   - Select form index (`0=Iso, 1=Fin, 2=Ini, 3=Med`):
     - `JoinR` (`ا/أ/إ/آ/ٱ/و/ؤ/د/ذ/ر/ز/ة/ژ/ے/ە/ۆ/ۇ/ۈ/ۋ/ۍ/ۏ`): `joinRight ? Fin(1) : Iso(0)` (never joins left!) `[R315, R462, R468, R1449, R1522, R1842–1847]`.
     - `JoinD` (standard Arabic + Persian `ک U+06A9`/`ی U+06CC`/`پ`/`چ`/`گ`, Urdu `ہ U+06C1`/`ھ U+06BE`/`ں U+06BA`, Uyghur `ئ U+0626`, Kurdish `ێ`/`ڵ`/`ڿ U+06FF`, Pashto/Sindhi/Jawi): `(!joinRight && !joinLeft)→0`, `(joinRight && !joinLeft)→1`, `(!joinRight && joinLeft)→2`, `(joinRight && joinLeft)→3` `[R463, R464, R1255–1257, R1450, R1523–1526, R1725, R1841–1847]`.
     - `JoinC` (`U+0640` Tatweel/Kashida & `U+200D` ZWJ): participate in neighbor joining; emit `U+0640` as-is (`width=1`, unless `NormalizeKashida`); omit Arabic-contextual `U+200D` and `U+200C` (`ZWNJ`) from visual `ModePresentationForms` output after breaking/forcing joins `[R107, R1002, R1252, R1254, R1835]`.
     - `JoinU` (`U+0621 ء`, `U+0674 ٴ`, `U+06E5/06E6`, `U+06FD/06FE`, digits `U+0660–0669`/`U+06F0–06F9`, `U+FDF2`/`U+FDFA`/`U+FDFB`/`U+FDFC`/`U+FDFD`): never join; emit verbatim `[R315, R1034, R1257, R1528, R1529, R1725, R1726]`.
6. **`Lam + [T*] + Alef` Mandatory Ligature Lookahead:**
   - When `r == 0x0644` (`ل`) and `opts.LamAlef != LamAlefKeepSplit`: look ahead skipping zero or more `JoinT` marks. If the next non-`T` rune is `0x0622` (`آ`), `0x0623` (`أ`), `0x0625` (`إ`), or `0x0627` (`ا`):
     - Emit single ligated Presentation Form (`U+FEF5`/`FEF6` for `آ`, `U+FEF7`/`FEF8` for `أ`, `U+FEF9`/`FEFA` for `إ`, `U+FEFB`/`FEFC` for `ا` — Isolated if `!joinRight`, Final if `joinRight`) with `LogIndex = lamIdx`, `CellWidth = 1`, `Flags |= FlagCollapsedLamAlef`, increment `CollapsedCells++`.
     - Emit all collected intervening `JoinT` marks immediately after the ligature (preserving `LogIndex`, `CellWidth = 0`) `[R1521, R1840]`.
   - If the Alef is `U+0671` (Alef Wasla `ٱ`), do **not** drop Wasla — shape `ل` as Initial/Medial and emit `U+0671` cleanly `[R1730]`.
7. **Unmapped Extended Fallback:** If `PresForm[formIdx] == 0` (e.g., `U+0750–077F`, `U+0870–08FF`, `U+10EC0–10EFF`, `U+1EE00–1EEFF`, Kurdish `U+06CE`/`U+06B5`, Jawi `U+06AC`/`U+06BD`), emit the original base rune `r` verbatim — **guaranteed never to emit `0x0000` (`NUL`) or `?`** `[Gap 3, R102, R461, R534, R535, R1033, R1869]`.
8. **Cross-SGR Shaping Contract:** Callers (`internal/pipeline`/`internal/render`) extract raw logical runes from `[]StyledRune`, run `ShapeLogical`, and re-attach `StyleID`/`LinkID` via `ShapedGlyph.LogIndex` *before* BiDi `L2` reordering `[R209, R540]`.

### 2.4 `internal/width` (`UAX #29`, `UAX #11`, `UAX #14`)
1. **`UAX #29` Rev 47 Grapheme Segmentation (`Clusters`):**
   - Implement `GB3` (`CR × LF`), `GB4/5` (controls), `GB9` (`× Extend | ZWJ`), `GB9a` (`× SpacingMark`), `GB9b` (`Prepend ×`), `GB9c` (`InCB=Linker`), `GB11` (`ExtPict Extend* ZWJ × ExtPict`), `GB12/13` (paired `Regional_Indicator` `🇪🇬`).
   - **Arabic `ZWJ` vs Emoji `ZWJ` Distinction:** `GB9` keeps `ZWJ` attached to a preceding Arabic base, while **breaking** before the next Arabic base (`!ExtPict`) so `U+0628 + ZWJ + U+062A` stays two separate clusters (not merged into one cell!), whereas `U+1F469 + ZWJ + U+1F4BB` (`👩‍💻`) merges into **1 cluster of width 2** `[R1835]`.
   - Preserve stacked Arabic marks (`Shadda + Fatha` in either `ccc=30/33` order), Quranic marks (`U+06D6–06DC`, `U+06DF–06E4`, `U+06E7–06ED`), Fitzpatrick skin tones (`U+1F3FB–1F3FF`), `VS15`/`VS16`, and Keycaps (`1 + U+FE0F + U+20E3`) inside one indivisible cluster `[R359, R1253, R1363, R1364, R1724, R1729]`.
2. **Exact Display Width Matrix (`RuneWidth` / `Cluster.Width`):**
   - **Width `0`:** `Mn`/`Me` combining marks (`U+064B–065F`, `U+0670`, `U+06D6–06DC`, `U+06DF–06E4`, `U+06E7–06ED`, `U+08D3–08FF`), invisible `Cf` format controls (`U+061C`, `U+200B–200F`, `U+202A–202E`, `U+2060`, `U+2066–2069`, `U+FE0E–FE0F`, `U+FEFF`).
   - **Width `1`:** Standard Arabic/Latin/digits (`U+0660–0669`, `U+06F0–06F9`), visible Arabic format signs (`U+0600–0605`, `U+06DD`!), `U+0606–0608`, `U+0609–060B`, `U+061D`, `U+0640`, `U+066A–066D`, `U+06E5–06E6` (`Lm`!), `U+06E9` (`So`), `U+06FD–06FE`, `U+FDF2`/`U+FDFC`/`U+FDFD` (`FlagWideAnomaly`), box-drawing (`U+2500–257F`, forced `1` regardless of `EastAsianWidth`!), block elements (`U+2580–259F`), Braille (`U+2800–28FF`), Nerd Fonts v3 PUA (`U+E000–F8FF`, `U+F0001–F1AF0`), Arabic Math (`U+1EE00–1EEFF`), `U+00A0`/`U+202F`, `U+00AD` (`0` if `SoftHyphenZero`), `U+FFFD`, Ambiguous `A` when `!AmbiguousWide`, unpaired `RI`.
   - **Width `2`:** East Asian `W`/`F`, `Extended_Pictographic` emojis, paired `RI` (`🇪🇬`), Fitzpatrick (`👋🏽`), `Emoji_ZWJ` (`👩‍💻`), and `VS16` (`⚠️`/`❤️`) / Keycap (`1️⃣`) upgrades when `opts.Mode2027 == true` `[R262, R352, R821, R1034, R1067, R1361–1370, R1721–1728, R1833–1835]`.
3. **Logical Pre-Wrap (`WrapLogical`) & Truncation (`Truncate`):**
   - `WrapLogical` breaks at `<= maxCols` using `UAX #14` Rev 57 rules: **never break after `U+0600–0605` or `U+06DD`**, never break across `WJ` (`U+2060`), `ZWNJ` (`U+200C`), `NBSP` (`U+00A0`), `NNBSP` (`U+202F`), or before Arabic punctuation (`،`, `؛`, `؟`) `[R48, R54, R357, R1002, R1784]`.
   - `Truncate` slices strictly at `Cluster.End` boundaries (`sum(Width) + width(ellipsis) <= maxCols`), never orphaning `Mn` marks or skin-tone modifiers `[R1005, R1368]`.

---

## 3. Explicit Bans & Failure Modes (Module-Specific)

1. **Ban: `ContainsArabic` BiDi Fast-Path** — Skipping UAX #9 when no `R`/`AL` exists fails on `bc=AN` (`١-٢` → `٢-١`) and directional controls (`UTC #189 L2/26-235`). Only pure `< 0x80` SWAR is legal `[Gap 2, R64, R1371]`.
2. **Ban: Raw `ArabicShaping.txt` / Go 1.24 `unicode` Stdlib** — Omits derived `Joining_Type=T` marks, drops `0860..08FF -> AL` `@missing` defaults, and lags UCD 18.0.0 by 3 versions `[Gap 2, R66, R531]`.
3. **Ban: `NFKC` Normalization on Output or Pre-Reversal** — Destroys Presentation Forms, inserts spaces before diacritics, expands `U+FDFA` (`ﷺ`) into 18 chars, and turns `ولا` into `وال` if run before visual→logical reversal `[R28, R1031, R1528]`.
4. **Ban: Codepoint-Level Reversal (`[]rune`) or SGR-Split Shaping** — Detaches `Mn` marks (`القِطّ` CER 0.939→0.471), flips `🇪🇬` → `🇬🇪`, splits `WIDE_CHAR`+`Spacer`, and severs `fzf`/`rg` cursive joins `[R32, R80, R209, R540, R1015, R1362]`.
5. **Ban: Blanket Forms-A Flagging or Mirroring `U+FD3E/F`** — `U+FD3E/F` (`﴾ ﴿`) and honorifics live inside `U+FB50–FDFF` (`35.6%` false positive); both have `Bidi_Mirrored = No` `[R42, R1727]`.
6. **Ban: Hardcoded Perso-Arabic BiDi/Joining Guesses** — Confusing `U+06F0–06F9` (`EN`) with `U+0660–0669` (`AN`), `U+060C` (`CS`) with `U+061B`/`061F` (`AL`), `U+06CC` with `U+064A`, `U+06E5/06E6` (`Lm`, width 1) with `Mn` (width 0), or `U+06D5`/`U+06D2` (`R`) with `D` breaks Persian, Urdu, Kurdish, and Quranic output `[R105, R462, R1034, R1450, R1613, R1848]`.
7. **Ban: Paragraph-Scope `L1` or Unbounded Stacks** — Running `L1` once per paragraph jumps trailing spaces into the middle of wrapped lines; unbounded `X1–X8` or `N0` stacks allow DoS (`MaxDepth=125`, `MaxBrackets=63`) `[R97, R236, R551, R1348]`.
8. **Ban: `EastAsianWidth=true` on Box-Drawing or Ignored `Lam-Alef` Collapse** — Turns `│`/`─` into width 2 under CJK locales (`go-runewidth#14/#64`), and uncompensated `U+FEFB` shifts table borders left by 1 cell per `لا` `[R262, R1840]`.
9. **Ban: `unsafe`, `map[rune]`, `init()`, or `fmt.Print*`** — Breaks `wasip1/wasm`, adds 10× lookup penalty, violates `<10 ms` cold start, or corrupts child stdout `[R172, R382, R589, R1477]`.

---

## 4. Exhaustive Unit, Property, Fuzz & Benchmark Test Matrix

### 4.1 Targeted Unit & Conformance Matrix

| ID | Package | Input / Hex Sequence | Expected Behavior / Output | Round |
| :--- | :--- | :--- | :--- | :--- |
| **U01** | `ucd` | `U+061D`, `U+0875`, `U+0600–0605`, `U+06DD`, `U+FDFC`, `U+FDFD`, `U+060C`, `U+061B`, `U+061F` | Exact UCD 18.0 classes: `AL`, `AL` (`@missing`), `AN`, `AN`, `AL`, `ON`, `CS`, `AL`, `AL`; `JoiningType` of `U+0640`/`U+0883..0885`/`U+200D` = `JoinC` | `[Gap 2, R1611–1616, R1722, R1726]` |
| **U02** | `bidi` | `U+0661 U+002D U+0662` (`١-٢`, `DirLTR`) | Visual `٢-١`, levels `[2, 1, 2]` (proves UTC #189 `AN ON AN` fast-path trap) | `[Gap 2, R39]` |
| **U03** | `bidi` | `$۱۲۳` (`U+0024 U+06F1..06F3`) vs `$١٢٣` (`U+0024 U+0661..0663`, `DirLTR`) | `W5` turns `$` → `EN` before Persian `۱۲۳`, does NOT turn `$` → `EN` before Arabic `١٢٣` | `[R105, R1848]` |
| **U04** | `bidi` | `U+061C "2026-12-15"` vs `U+200F "2026-12-15"` (`DirRTL`) | `ALM` (`AL`) converts `EN→AN` (`W2`), breaking `-` (`ES`→`ON`); `RLM` (`R`) keeps `EN` (`2026-12-15`) | `[R109, R1258, R1617]` |
| **U05** | `bidi` | `U+FD3F U+0661 U+FD3E` (`﴾١﴿`, `DirRTL`) | Visual `U+FD3E U+0661 U+FD3F` (`L4` does **NOT** mirror `Bidi_Mirrored=No`) | `[R42, R1727]` |
| **U06** | `bidi` | `U+0661 U+060C U+0662` vs `U+0661 U+061B U+0662` | `،` (`CS`) stays inside `AN` (`١،٢`); `؛` (`AL`) splits runs | `[R1613]` |
| **U07** | `bidi` | `U+0661 U+00A0 U+0662` (`NBSP`) & `U+0661 U+066C U+0662 U+066B U+0663` | Single contiguous `AN` run (`١٬٢٫٣`) | `[R411, R1260, R1620]` |
| **U08** | `bidi` | Wrapped RTL line ending with `"abc   "` at `cols=10` | Per-line `L1` resets trailing spaces to level `1` (visual outer edge) | `[R1348, R1493]` |
| **U09** | `bidi` | `126× U+2067` (`RLI`), `64× (`, UTC #189 `C1–C3` / `J1–J2` vectors | Bounded stacks, zero panic, 100% match to UCD `BidiTest.txt` (770,241) + `BidiCharacterTest.txt` (91,707) | `[Gap 2, R97, R551, R1868]` |
| **U10** | `bidi` | `VisualToLogical("\uFEFB\uFEED")` (`ﻻو`) | Returns `"ولا"` (NEVER `"وال"`) | `[R28, R1031]` |
| **U11** | `shaper` | `القِطّ` (`U+0627 U+0644 U+0642 U+0650 U+0637 U+0651`) | Visual `\uFEC2\u0651\uFED8\u0650\uFEDF\uFE8D` (`Mn` glued after shaped base, `width=4`) | `[R32, R97]` |
| **U12** | `shaper` | `لَأَنَّ` (`U+0644 U+064E U+0623 U+0646 U+0651`) & `لٱ` (`U+0644 U+0671`) | `لَأَنَّ` → ligated `U+FEF7 U+064E` (`CollapsedCells=1`); `لٱ` preserves Wasla `U+0671` | `[R1521, R1730, R1840]` |
| **U13** | `shaper` | `می‌خواهم` (`U+0645 U+06CC U+200C U+062E ...`) | `U+06CC` → `U+FBFD` (Final dotless, never `U+FBFF`/`U+FEF4`); `ZWNJ` omitted visually (`width=7`) | `[R14, R1254, R1450, R1841]` |
| **U14** | `shaper` | 8-Script Corpus: `هەولێر` (`ckb`), `کے بھارت` (`ur`), `پښتو ژبه` (`ps`), `سنڌي ٻولي` (`sd`), `جاوي ڬڽ` (`ms-Arab`), `ئۇيغۇر` (`ug`) | `U+06D5`/`U+06D2`/`U+06CD` join `R` only; `U+06C1`→`FBA6–FBA9`, `U+06BE`→`FBAA–FBAD`, `U+0626` `D`; unmapped `U+06CE`/`U+06AC` pass verbatim (zero `0x0000`/`?`) | `[R462–464, R1842–1847, R1869]` |
| **U15** | `shaper` | macOS NFD `U+0627 U+0654`, `هٰذَا` (`U+0670`), `بـيـت` (`U+0640`), `ب‍` (`U+0628 U+200D`), `ب`+`U+0658`+`ا` | NFD folds to `أ`; `U+0670`/`U+0658` (`T`) preserve cursive join; `U+0640` (`C`, `width=1`) & `ZWJ` (`C`) force joins | `[R98, R107, R351, R1259, R1723, R1835]` |
| **U16** | `width` | `U+06E5`/`U+06E6` (`Lm`) vs `U+06E7`/`U+06E8` (`Mn`), `U+0600–0605`, `U+06DD`, `U+2502`, `U+F0001`, `🇪🇬`, `👋🏽`, `1️⃣`, `⚠️`, `👩‍💻` | Widths: `1`, `0`, `1`, `1`, `1`, `1`, `2`, `2`, `2` (Mode2027), `2` (Mode2027), `2`; `🇪🇬` never reverses to `🇬🇪` | `[R262, R352, R821, R1034, R1362–1364, R1724, R1834]` |
| **U17** | `width` | `WrapLogical("... ١ ... می‌خواهم ...", maxCols=12)` & `Truncate("القِطّ", 3, '…')` | Never breaks after `U+06DD` or across `ZWNJ`; truncation never splits `قِ` or `طّ` | `[R54, R1368, R1784]` |
| **U18** | `shaper` | `NormalizeForSearch("مُحَمَّد إِسلام", true)` vs `"محمد اسلام"` | Matches identically regardless of `Shadda`/`Fatha` (`ccc=33/30`) byte order | `[R1553, R1729]` |

### 4.2 Property-Based Invariants (Run in Standard `go test`)
1. **Cluster Conservation:** For any valid UTF-8 string `s`, concatenating `Clusters(s)` equals `s` 100%, every `Cluster.Width ∈ {0, 1, 2}` `[R1865]`.
2. **BiDi Rune Conservation:** Every non-`X9`/non-isolate input rune appears **exactly once** in `ReorderVisualLine`, and every `Mn` mark stays immediately after its base rune `[R235, R1661]`.
3. **Zero `NUL` / Non-Corrupt Shaping:** `ShapeLogical` never emits `0x0000` for any `U+0001–U+10FFFF` input; `ModeLogical` (`--a11y`) emits **zero** runes in `U+FE70–U+FEFF` `[R220, R1869]`.
4. **Differential Oracle (`//go:build oracle`):** Compare `internal/bidi` against `golang.org/x/text/unicode/bidi` / `SheenBidi` / `FriBidi` on 50,000+ randomized strings (documenting intentional UCD 18.0 deltas like `U+061D`) `[R234, R1293, R1861]`.

### 4.3 Go Fuzz Targets & Seeds (`testdata/fuzz/`)
- **`FuzzBidi`:** Seeded with `130× RLI + 70× ( + "مرحبا" + 70× ) + 130× PDI`, UTC #189 `C1`/`C2`, `١-٢`, `$۱۲۳`, `﴾١﴿`, `U+061C` dates. Asserts: zero panics, bijection on visible runes, bounded `len(out)` `[R96, R233, R1227]`.
- **`FuzzShaper`:** Seeded with `U+0644 + 500× U+064E + U+0627 + U+FDFD` (Zalgo `Lam-Alef`), NFD + all 8 scripts + `U+FE80–FEFC` pre-shaped inputs. Asserts: zero panics, `O(n)` runtime, zero `0x0000` emission `[R166, R1869]`.
- **`FuzzWidthWrap`:** Seeded with stacked `Shadda+Fatha`, `Emoji_ZWJ`, odd `RI` sequences (`🇪🇬🇪`), `U+06DD`, `U+00AD`, `U+FFFD` at `maxCols ∈ [1..120]`. Asserts: `Cluster` round-trip equality and `StringWidth(Truncate(..., k)) <= k` `[R1362, R1368, R1865]`.

### 4.4 Hard Performance & CI Gates
```bash
# 1. Official UCD 18.0.0 Conformance (861,948+ vectors + UTC #189 C1-C3/J1-J2) — MUST be 100%
go test -run 'TestUCD|TestUTC189|TestGeneratedTablesSanity' -count=1 ./internal/ucd ./internal/bidi

# 2. Hard Zero-Allocation Assertions (fails go test immediately if allocs > 0) [R1662]
go test -run 'TestASCIIFastPathZeroAllocs|TestBiDiScratchZeroAllocs|TestShaperZeroAllocs' -count=1 ./internal/bidi ./internal/shaper

# 3. Race, Shuffle, Vet, Coverage (>=80%), WASM & Table Drift [R1104, R1668, R1755]
go test -race -shuffle=on -vet=all -coverprofile=cov.out ./internal/ucd ./internal/bidi ./internal/shaper ./internal/width
CGO_ENABLED=0 GOOS=wasip1 GOARCH=wasm go build ./internal/ucd ./internal/bidi ./internal/shaper ./internal/width
go generate ./internal/ucd && git diff --exit-code

# 4. Benchmarks (Go 1.24 b.Loop() + benchstat -count=10):
#    Target: BenchmarkASCIIFastPath == 0 allocs/op, < 500 ns/row
#    Target: BenchmarkBidiShapeLine80 < 50,000 ns/op (50 us; steady-state 1-3 us)
go test -bench='BenchmarkASCIIFastPath|BenchmarkBidiShapeLine80' -benchmem -count=10 ./internal/bidi ./internal/shaper ./internal/width
```

---

## 5. Traceability Checklist

> **Source Audit Note:** `READING_NOTES_MASTER.md` was not separately uploaded in this session; all atoms were cross-audited directly against the full attached 1,910-round research archive (`bayan_rtl_theory_history_deep_research.md`, `BAYAN_FULL_CHAT_COMPLETE_ARCHIVE.md`, `v2.md`, `v3 (1).md`) and distilled indices (`01_IMPL_TOC.md`, `02_TRAPS_AND_BANS.md`, `03_TEST_AND_FUZZ.md`).

- [x] **UCD Generation & Tables:** `Gap 2` (`L2/26-151`, `L2/26-235`, `SE-0559` 1-byte packing, `# @missing: 0860..08FF -> AL`, 7 `JoinC` codepoints), `R66`, `R75`, `R172`, `R175`, `R282`, `R531`, `R589`, `R762`, `R1253`, `R1289`, `R1370`, `R1372`, `R1585`, `R1670`, `R1698`, `R1752`, `R1760`, `R1801`.
- [x] **UAX #9 BiDi Core & Corner Cases:** `Gap 2` (UTC #189 fast-path & `C1–C3`/`J1–J2`), `R13`, `R28`, `R39`, `R42`, `R64`, `R81`, `R82`, `R97`, `R104`, `R105`, `R108`, `R109`, `R194`, `R235`, `R236`, `R268`, `R269`, `R360`, `R411–420`, `R478`, `R532`, `R533`, `R551–580`, `R1049`, `R1258`, `R1260`, `R1266`, `R1269`, `R1341–1350`, `R1366`, `R1371`, `R1393`, `R1402`, `R1403`, `R1493`, `R1511`, `R1583`, `R1611–1620`, `R1721–1728`, `R1770`, `R1848–1850`, `R1868`.
- [x] **8-Script Shaping, Ligatures & Normalization:** `Gap 3`, `R14`, `R28`, `R32`, `R42`, `R98`, `R101–103`, `R107`, `R110`, `R209`, `R314–319`, `R351`, `R354–355`, `R358`, `R461–470`, `R534–540`, `R1002`, `R1031–1039`, `R1252`, `R1254–1259`, `R1401`, `R1443–1450`, `R1512`, `R1521–1530`, `R1553`, `R1723–1730`, `R1835`, `R1840–1847`, `R1869`.
- [x] **UAX #29 Clusters, UAX #11 Width & UAX #14 Wrap:** `R36`, `R48`, `R54`, `R80`, `R108`, `R164`, `R262`, `R263`, `R270`, `R313`, `R352`, `R357`, `R359`, `R821`, `R1005`, `R1015`, `R1034`, `R1040`, `R1041`, `R1067`, `R1251`, `R1253`, `R1262`, `R1265`, `R1361–1370`, `R1724`, `R1726`, `R1784`, `R1833–1835`, `R1840`, `R1865`.
- [x] **Testing, Fuzzing, Zero-Alloc & Hygiene:** `R96`, `R166`, `R220`, `R233–235`, `R382`, `R478`, `R1104`, `R1224`, `R1227`, `R1293`, `R1376`, `R1477`, `R1583`, `R1585`, `R1661–1670`, `R1753`, `R1755`, `R1851`, `R1855`, `R1861`, `R1865`, `R1868–1870`.
