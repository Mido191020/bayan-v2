package vt

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Mido191020/bayan-v2/internal/grid"
	"github.com/Mido191020/bayan-v2/internal/security"
	"github.com/Mido191020/bayan-v2/internal/width"
	"unique"
)

const (
	MaxCSIParam    = 65535
	MaxCSIParams   = 16
	MaxStringBytes = 2 * 1024 * 1024 // 2 MiB DCS/APC/OSC cap
	stateGround    = 0
	stateEscape    = 1
	stateCSIEntry  = 2
	stateCSIParam  = 3
	stateOSCString = 4
	stateDCSString = 5
	stateCharsetG0 = 6
	stateAPCString = 7
	stateDCSEscape = 8
	stateOSCEscape = 9
	stateAPCEscape = 10
	statePMString  = 11
	statePMEscape  = 12
	stateSOSString = 13
	stateSOSEscape = 14
)

// Parser is a chunk-invariant Paul Williams VT500 state machine.
// UTF-8 is decoded BEFORE C1 dispatch so 0xD8 0x9C (U+061C) never triggers ST.
type Parser struct {
	Grid         *grid.Grid
	beforeAlt    func([]byte)
	curStyle     unique.Handle[grid.Style]
	curLink      unique.Handle[grid.Hyperlink]
	SCPDir       string // ECMA-48 SCP (CSI 0/1/2 SP k): "", "auto", "ltr", "rtl"
	entry        []byte
	oscBuf       []byte
	params       [MaxCSIParams]int
	linkSerial   uint64
	paramCount   int
	curParam     int
	ScrollTop    int
	ScrollBottom int
	MarginLeft   int
	MarginRight  int
	lastRune     rune
	subMask      uint16 // Bit i set when params[i] was introduced by ':' sub-param separator.
	state        uint8
	utf8Buf      [4]byte
	utf8Len      uint8
	utf8Need     uint8
	hasParam     bool
	privateMode  bool
	interm       byte
	oscUTF8Need  uint8
	declrmm      bool
	SyncMode     bool // DEC 2026 synchronized output
	ExplicitBidi bool // ECMA-48 SM/RM 8: true = CSI 8 l (Explicit Mode), false = CSI 8 h (Implicit Mode)
	G0Box             bool // G0 DEC Special Graphics
	CursorHidden      bool // DECTCEM (?25l/?25h): true when child hid cursor
	savedCursorHidden bool // Primary-screen CursorHidden saved while AltActive
	IRM               bool // ECMA-48 IRM (CSI 4 h insert / CSI 4 l replace)
}

// NewParser creates a Parser attached to g.
func NewParser(g *grid.Grid) *Parser {
	return &Parser{
		Grid:     g,
		curStyle: unique.Make(grid.Style{}),
		curLink:  unique.Make(grid.Hyperlink{}),
	}
}

// Feed processes a byte slice of any chunk size (1, 7, 64, 4096...).
func (p *Parser) Feed(data []byte) {
	for _, b := range data {
		p.feedByte(b)
	}
}

// FeedScreen consumes through the first screen change. Before swapping the
// primary grid it reports the original DECSET, including any previous prefix.
// Callers must consume the borrowed bytes synchronously.
func (p *Parser) FeedScreen(data []byte, beforeAlt func([]byte)) int {
	p.beforeAlt = beforeAlt
	defer func() { p.beforeAlt = nil }()
	alt := p.Grid.AltActive
	for i, b := range data {
		if !alt {
			switch p.state {
			case stateGround:
				if b == 0x1b {
					p.entry = append(p.entry[:0], b)
				}
			case stateEscape, stateCSIEntry, stateCSIParam:
				// Bound retained bytes even for an unterminated stream of digits.
				if len(p.entry) > 0 && len(p.entry) < 256 {
					p.entry = append(p.entry, b)
				} else {
					p.entry = p.entry[:0]
				}
			}
		}
		p.feedByte(b)
		if alt != p.Grid.AltActive {
			return i + 1
		}
	}
	return len(data)
}

func (p *Parser) feedByte(b byte) {
	// Decode UTF-8 before C1 dispatch.
	if p.decodeUTF8(b) {
		return
	}
	// CAN (0x18) / SUB (0x1A) abort any sequence
	if b == 0x18 || b == 0x1A {
		p.state = stateGround
		p.oscBuf = p.oscBuf[:0]
		p.oscUTF8Need = 0
		return
	}

	switch p.state {
	case stateGround:
		p.feedGround(b)

	case stateEscape:
		p.feedEscape(b)

	case stateCSIEntry, stateCSIParam:
		p.feedCSI(b)

	case stateCharsetG0:
		if b == 0x1B {
			p.state = stateEscape
			return
		}
		switch b {
		case '0':
			p.G0Box = true
		case 'B':
			p.G0Box = false
		}
		p.state = stateGround

	case stateOSCString, stateDCSString, stateAPCString, statePMString, stateSOSString:
		p.feedString(b)

	case stateOSCEscape:
		p.finishString(b, stateOSCString)
	case stateDCSEscape:
		p.finishString(b, stateDCSString)
	case stateAPCEscape:
		p.finishString(b, stateAPCString)
	case statePMEscape:
		p.finishString(b, statePMString)
	case stateSOSEscape:
		p.finishString(b, stateSOSString)
	}
}

func advanceUTF8(need *uint8, b byte) bool {
	if *need > 0 {
		if b >= 0x80 && b <= 0xBF {
			*need--
			return true
		}
		*need = 0
	}
	switch {
	case b >= 0xC2 && b <= 0xDF:
		*need = 1
	case b >= 0xE0 && b <= 0xEF:
		*need = 2
	case b >= 0xF0 && b <= 0xF4:
		*need = 3
	}
	return false
}

func (p *Parser) finishString(b byte, resume uint8) {
	switch b {
	case '\\':
		if resume == stateOSCString {
			p.dispatchOSC()
		}
		p.state = stateGround
		p.oscBuf = p.oscBuf[:0]
		p.oscUTF8Need = 0
	case 0x1B:
		p.oscUTF8Need = 0
		return
	default:
		p.oscBuf = p.oscBuf[:0]
		p.oscUTF8Need = 0
		p.feedEscape(b)
	}
}

func (p *Parser) decodeUTF8(b byte) bool {
	// 1. Decode multi-byte UTF-8 BEFORE C1 dispatch (V1 / 0006-vt-utf8-before-c1)
	if p.utf8Need > 0 {
		if b >= 0x80 && b <= 0xBF {
			p.utf8Buf[p.utf8Len] = b
			p.utf8Len++
			if p.utf8Len == p.utf8Need {
				r, _ := utf8.DecodeRune(p.utf8Buf[:p.utf8Len])
				p.utf8Need = 0
				p.utf8Len = 0
				p.handleRune(r)
			}
			return true
		}
		// Invalid continuation: reset and process b normally
		p.utf8Need = 0
		p.utf8Len = 0
	}
	if b >= 0xC2 && b <= 0xF4 && p.state == stateGround {
		p.utf8Buf[0] = b
		p.utf8Len = 1
		switch {
		case b < 0xE0:
			p.utf8Need = 2
		case b < 0xF0:
			p.utf8Need = 3
		default:
			p.utf8Need = 4
		}
		return true
	}

	return false
}

func (p *Parser) feedGround(b byte) {
	switch {
	case b == 0x1B: // ESC
		p.state = stateEscape
	case b == '\n':
		p.Grid.NewLine()
	case b == '\r':
		p.Grid.CarriageReturn()
	case b == '\b':
		if p.Grid.CursorX > 0 {
			p.Grid.CursorX--
			p.Grid.PendingWrap = false
		}
	case b == '\t':
		next := (p.Grid.CursorX + 8) &^ 7
		if next >= p.Grid.Cols {
			next = p.Grid.Cols - 1
		}
		p.Grid.CursorX = next
	case b == 0x05: // ENQ: drop
		return
	case b >= 0x20 && b < 0x7F:
		r := rune(b)
		if p.G0Box && r >= 0x60 && r <= 0x7E {
			r = decBoxRune(r)
		}
		p.handleRune(r)
	}
}

func (p *Parser) feedEscape(b byte) {
	switch b {
	case 0x1B:
		// Stay in escape state so ESC ESC [ enters CSI cleanly.
		return
	case '[':
		p.state = stateCSIEntry
		p.paramCount = 0
		p.curParam = 0
		p.subMask = 0
		p.hasParam = false
		p.privateMode = false
		p.interm = 0
	case ']':
		p.state = stateOSCString
		p.oscBuf = p.oscBuf[:0]
		p.oscUTF8Need = 0
	case 'P':
		p.state = stateDCSString
		p.oscBuf = p.oscBuf[:0]
		p.oscUTF8Need = 0
	case '(':
		p.state = stateCharsetG0
	case '_':
		p.state = stateAPCString
		p.oscBuf = p.oscBuf[:0]
		p.oscUTF8Need = 0
	case '^':
		p.state = statePMString
		p.oscBuf = p.oscBuf[:0]
		p.oscUTF8Need = 0
	case 'X':
		p.state = stateSOSString
		p.oscBuf = p.oscBuf[:0]
		p.oscUTF8Need = 0
	case '7':
		p.Grid.SavedX = p.Grid.CursorX
		p.Grid.SavedY = p.Grid.CursorY
		p.state = stateGround
	case '8':
		p.Grid.CursorX = p.Grid.SavedX
		p.Grid.CursorY = p.Grid.SavedY
		p.Grid.PendingWrap = false
		p.state = stateGround
	case 'c':
		p.Grid.Reset()
		p.curStyle = unique.Make(grid.Style{})
		p.curLink = unique.Make(grid.Hyperlink{})
		p.oscBuf = p.oscBuf[:0]
		p.oscUTF8Need = 0
		p.utf8Need = 0
		p.utf8Len = 0
		p.lastRune = 0
		p.G0Box = false
		p.SyncMode = false
		p.ExplicitBidi = false
		p.CursorHidden = false
		p.IRM = false
		p.SCPDir = ""
		p.declrmm = false
		p.ScrollTop = 0
		p.ScrollBottom = p.Grid.Rows - 1
		p.MarginLeft = 0
		p.MarginRight = p.Grid.Cols - 1
		p.state = stateGround
	default:
		p.state = stateGround
	}
}

func (p *Parser) feedCSI(b byte) {
	switch {
	case b == 0x1B:
		p.state = stateEscape
	case b >= '0' && b <= '9':
		p.state = stateCSIParam
		p.hasParam = true
		p.curParam = p.curParam*10 + int(b-'0')
		if p.curParam > MaxCSIParam {
			p.curParam = MaxCSIParam
		}
	case b == ';':
		p.state = stateCSIParam
		if p.paramCount < MaxCSIParams {
			p.params[p.paramCount] = p.curParam
			p.paramCount++
		}
		p.curParam = 0
		p.hasParam = false
	case b == ':':
		p.state = stateCSIParam
		if p.paramCount < MaxCSIParams {
			p.params[p.paramCount] = p.curParam
			p.paramCount++
		}
		if p.paramCount < MaxCSIParams {
			p.subMask |= 1 << uint(p.paramCount)
		}
		p.curParam = 0
		p.hasParam = false
	case b == '?':
		p.state = stateCSIParam
		p.privateMode = true
	case b >= 0x20 && b <= 0x2F:
		p.interm = b
		p.state = stateCSIParam
	case b >= 0x40 && b <= 0x7E:
		if p.hasParam && p.paramCount < MaxCSIParams {
			p.params[p.paramCount] = p.curParam
			p.paramCount++
		}
		p.dispatchCSI(b)
		p.state = stateGround
	}
}

func (p *Parser) feedString(b byte) {
	if advanceUTF8(&p.oscUTF8Need, b) {
		if len(p.oscBuf) < MaxStringBytes {
			p.oscBuf = append(p.oscBuf, b)
		}
		return
	}
	if b == 0x9C || (b == 0x07 && p.state == stateOSCString) { // 8-bit C1 ST (all strings) or BEL (OSC only)
		if p.state == stateOSCString {
			p.dispatchOSC()
		}
		p.state = stateGround
		p.oscBuf = p.oscBuf[:0]
		p.oscUTF8Need = 0
		return
	}
	if b == 0x1B {
		p.oscUTF8Need = 0
		switch p.state {
		case stateOSCString:
			p.state = stateOSCEscape
		case stateDCSString:
			p.state = stateDCSEscape
		case stateAPCString:
			p.state = stateAPCEscape
		case statePMString:
			p.state = statePMEscape
		case stateSOSString:
			p.state = stateSOSEscape
		}
		return
	}
	if len(p.oscBuf) < MaxStringBytes {
		p.oscBuf = append(p.oscBuf, b)
	}
}

func (p *Parser) dispatchOSC() {
	if len(p.oscBuf) == 0 {
		return
	}
	s := string(p.oscBuf)
	if strings.HasPrefix(s, "8;") {
		// Invalid replacements must not leave the previous link active.
		p.curLink = unique.Make(grid.Hyperlink{})
		params, uri, ok := strings.Cut(s[2:], ";")
		if !ok || uri == "" || !security.ValidateOSC8URI(uri) {
			return
		}
		var id string
		for kv := range strings.SplitSeq(params, ":") {
			if v, found := strings.CutPrefix(kv, "id="); found {
				id = v
				break
			}
		}
		if !security.ValidateOSC8ID(id) {
			return
		}
		// Avoid retaining a large OSC parameter string through a short substring.
		link := grid.Hyperlink{URI: strings.Clone(uri), ID: strings.Clone(id)}
		if id == "" {
			p.linkSerial++
			link.Span = p.linkSerial
		}
		p.curLink = unique.Make(link)
		return
	}
	if strings.HasPrefix(s, "52;") {
		// Drop OSC 52 clipboard queries ("52;...;?")
		if strings.HasSuffix(s, ";?") {
			return
		}
	}
}

func (p *Parser) handleRune(r rune) {
	if p.state != stateGround {
		return
	}
	p.lastRune = r
	cells := width.RuneWidth(r)
	if cells < 0 || cells > 2 {
		return
	}
	w := uint8(cells)
	if p.IRM {
		p.Grid.InsertRune(r, w, p.curStyle, p.curLink)
		return
	}
	p.Grid.PutRune(r, w, p.curStyle, p.curLink)
}

func (p *Parser) positiveParam(index, fallback int) int {
	if index < p.paramCount && p.params[index] > 0 {
		return p.params[index]
	}
	return fallback
}

func (p *Parser) altSequence() []byte {
	if len(p.entry) >= 2 && p.entry[0] == 0x1b {
		return p.entry
	}
	// Rebuild overlong DECSET sequences from the bounded parameter list.
	seq := []byte("\x1b[?")
	for i, mode := range p.params[:p.paramCount] {
		if i > 0 {
			seq = append(seq, ';')
		}
		seq = strconv.AppendInt(seq, int64(mode), 10)
	}
	return append(seq, 'h')
}

func (p *Parser) setModes(enabled bool) {
	for _, mode := range p.params[:p.paramCount] {
		if !p.privateMode {
			if p.interm == 0 {
				switch mode {
				case 4:
					p.IRM = enabled
				case 8:
					p.ExplicitBidi = !enabled
				}
			}
			continue
		}
		switch mode {
		case 25:
			p.CursorHidden = !enabled
		case 47, 1047, 1049:
			if !enabled {
				if p.Grid.AltActive {
					p.Grid.ExitAltScreen()
					p.CursorHidden = p.savedCursorHidden
				}
				continue
			}
			if !p.Grid.AltActive {
				p.savedCursorHidden = p.CursorHidden
				if p.beforeAlt != nil {
					p.beforeAlt(p.altSequence())
				}
			}
			p.Grid.EnterAltScreen()
		case 2026:
			p.SyncMode = enabled
		case 69:
			p.declrmm = enabled
		}
	}
}

func (p *Parser) moveCursor(final byte, n int) {
	g := p.Grid
	switch final {
	case 'A', 'F': // CUU, CPL
		g.CursorY = max(0, g.CursorY-n)
	case 'B', 'E': // CUD, CNL
		g.CursorY = min(g.Rows-1, g.CursorY+n)
	case 'C':
		g.CursorX = min(g.Cols-1, g.CursorX+n)
	case 'D':
		g.CursorX = max(0, g.CursorX-n)
	case 'G':
		g.CursorX = min(g.Cols, n) - 1
	case 'd':
		g.CursorY = min(g.Rows, n) - 1
	case 'H', 'f':
		g.CursorY = min(g.Rows, n) - 1
		g.CursorX = min(g.Cols, p.positiveParam(1, 1)) - 1
	}
	if final == 'E' || final == 'F' {
		g.CursorX = 0
	}
	g.PendingWrap = false
}

func (p *Parser) dispatchCSI(final byte) {
	p0 := p.positiveParam(0, 0)
	n := max(1, p0)
	switch final {
	case 'h', 'l':
		p.setModes(final == 'h')
	case 'k':
		if p.interm == ' ' {
			switch p0 {
			case 1:
				p.SCPDir = "ltr"
			case 2:
				p.SCPDir = "rtl"
			default:
				p.SCPDir = "auto"
			}
		}
	case 'A', 'B', 'C', 'D', 'E', 'F', 'G', 'd', 'H', 'f':
		p.moveCursor(final, n)
	case 'J': // ED
		p.Grid.EraseInDisplay(p0)
	case 'K': // EL
		p.Grid.EraseInLine(p0)
	case 'X': // ECH (Erase Characters)
		p.Grid.EraseChars(n)
	case 'L': // IL (Insert Lines)
		p.Grid.InsertLines(n)
	case 'M': // DL (Delete Lines)
		if p.Grid.CursorY < p.Grid.TopMargin || p.Grid.CursorY > p.Grid.BotMargin {
			return
		}
		oldTop := p.Grid.TopMargin
		p.Grid.TopMargin = p.Grid.CursorY
		p.Grid.ScrollUp(n)
		p.Grid.TopMargin = oldTop
	case 'S': // SU
		p.Grid.ScrollUp(n)
	case 't':
		// CSI 21 t (title query) dropped for security
		return
	case 'm':
		p.dispatchSGR()
	case 'b': // REP
		if p.lastRune != 0 {
			for range min(n, p.Grid.Cols*p.Grid.Rows) {
				p.handleRune(p.lastRune)
			}
		}
	case 'r', 's':
		p.setMargins(final, n)
	case 'u': // SCORC
		p.Grid.CursorX = p.Grid.SavedX
		p.Grid.CursorY = p.Grid.SavedY
		p.Grid.PendingWrap = false
	}
}

func (p *Parser) setMargins(final byte, n int) {
	switch final {
	case 'r': // DECSTBM
		bottom := p.positiveParam(1, p.Grid.Rows)
		if n < bottom && bottom <= p.Grid.Rows {
			p.ScrollTop, p.ScrollBottom = n-1, bottom-1
			p.Grid.TopMargin, p.Grid.BotMargin = p.ScrollTop, p.ScrollBottom
			p.Grid.CursorX, p.Grid.CursorY = 0, 0
			p.Grid.PendingWrap = false
		}
	case 's':
		if !p.declrmm { // SCOSC
			p.Grid.SavedX, p.Grid.SavedY = p.Grid.CursorX, p.Grid.CursorY
			return
		}
		// DECSLRM
		right := p.positiveParam(1, p.Grid.Cols)
		if n < right && right <= p.Grid.Cols {
			p.MarginLeft, p.MarginRight = n-1, right-1
			p.Grid.LeftMargin, p.Grid.RightMargin = p.MarginLeft, p.MarginRight
		}
	}
}

// extendedColor returns the color and the index of the last consumed parameter.
func (p *Parser) extendedColor(i int, current uint32) (uint32, int) {
	if i+2 < p.paramCount && p.params[i+1] == 5 {
		return 0x02000000 | uint32(p.params[i+2]&0xff), i + 2
	}
	if i+4 < p.paramCount && p.params[i+1] == 2 {
		r := uint32(p.params[i+2] & 0xff)
		g := uint32(p.params[i+3] & 0xff)
		b := uint32(p.params[i+4] & 0xff)
		return 0x03000000 | (r << 16) | (g << 8) | b, i + 4
	}
	return current, i
}

func (p *Parser) dispatchSGR() {
	st := p.curStyle.Value()
	if p.paramCount == 0 {
		p.curStyle = unique.Make(grid.Style{})
		p.Grid.SetEraseBG(0)
		return
	}
	for i := 0; i < p.paramCount; i++ {
		if end := p.subParamEnd(i); end > i {
			p.applyColonSGR(&st, i, end)
			i = end
			continue
		}
		i = p.applySingleSGR(&st, i)
	}
	p.curStyle = unique.Make(st)
	p.Grid.SetEraseBG(st.BG)
}

func (p *Parser) subParamEnd(i int) int {
	end := i
	for end+1 < p.paramCount && (p.subMask&(1<<uint(end+1))) != 0 {
		end++
	}
	return end
}

func (p *Parser) applyColonSGR(st *grid.Style, i, end int) {
	switch p.params[i] {
	case 4:
		if p.params[i+1] == 0 {
			st.Attrs &^= 1 << 3
		} else {
			st.Attrs |= 1 << 3
		}
	case 38:
		st.FG = p.colonExtendedColor(i, end, st.FG)
	case 48:
		st.BG = p.colonExtendedColor(i, end, st.BG)
	}
}

func (p *Parser) applySingleSGR(st *grid.Style, i int) int {
	code := p.params[i]
	switch {
	case code == 0:
		*st = grid.Style{}
	case code >= 1 && code <= 9:
		st.Attrs |= 1 << uint(code-1)
	case code == 22:
		st.Attrs &^= (1 << 0) | (1 << 1)
	case code >= 23 && code <= 29:
		st.Attrs &^= 1 << uint(code-21)
	case code >= 30 && code <= 37:
		st.FG = 0x01000000 | uint32((code-30)&0xff)
	case code == 38:
		st.FG, i = p.extendedColor(i, st.FG)
	case code == 39:
		st.FG = 0
	case code >= 40 && code <= 47:
		st.BG = 0x01000000 | uint32((code-40)&0xff)
	case code == 48:
		st.BG, i = p.extendedColor(i, st.BG)
	case code == 49:
		st.BG = 0
	case code >= 90 && code <= 97:
		st.FG = 0x01000000 | uint32((code-90+8)&0xff)
	case code >= 100 && code <= 107:
		st.BG = 0x01000000 | uint32((code-100+8)&0xff)
	}
	return i
}

func (p *Parser) colonExtendedColor(i, end int, current uint32) uint32 {
	if i+2 <= end && p.params[i+1] == 5 {
		return 0x02000000 | uint32(p.params[i+2]&0xff)
	}
	if p.params[i+1] == 2 {
		if i+5 <= end { // ITU T.416: 38:2:<colorspace>:r:g:b
			return rgbColor(p.params[i+3], p.params[i+4], p.params[i+5])
		}
		if i+4 <= end { // Legacy 4-part colon form: 38:2:r:g:b
			return rgbColor(p.params[i+2], p.params[i+3], p.params[i+4])
		}
	}
	return current
}

func rgbColor(r, g, b int) uint32 {
	return 0x03000000 | (uint32(r&0xff) << 16) | (uint32(g&0xff) << 8) | uint32(b&0xff)
}

func decBoxRune(r rune) rune {
	switch r {
	case 'q':
		return 0x2500 // ─
	case 'x':
		return 0x2502 // │
	case 'l':
		return 0x250C // ┌
	case 'k':
		return 0x2510 // ┐
	case 'm':
		return 0x2514 // └
	case 'j':
		return 0x2518 // ┘
	default:
		return r
	}
}
