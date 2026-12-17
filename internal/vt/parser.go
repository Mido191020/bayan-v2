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
	entry        []byte
	beforeAlt    func([]byte)
	state        uint8
	utf8Buf      [4]byte
	utf8Len      uint8
	utf8Need     uint8
	params       [MaxCSIParams]int
	paramCount   int
	curParam     int
	hasParam     bool
	privateMode  bool
	interm       byte
	declrmm      bool
	oscBuf       []byte
	SyncMode     bool   // DEC 2026 synchronized output
	ExplicitBidi bool   // ECMA-48 SM/RM 8: true = CSI 8 l (Explicit Mode), false = CSI 8 h (Implicit Mode)
	SCPDir       string // ECMA-48 SCP (CSI 0/1/2 SP k): "", "auto", "ltr", "rtl"
	G0Box        bool   // G0 DEC Special Graphics
	curStyle     unique.Handle[grid.Style]
	curLink      unique.Handle[grid.Hyperlink]
	lastRune     rune
	ScrollTop    int
	ScrollBottom int
	MarginLeft   int
	MarginRight  int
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
			return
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
		return
	}

	// CAN (0x18) / SUB (0x1A) abort any sequence
	if b == 0x18 || b == 0x1A {
		p.state = stateGround
		p.oscBuf = p.oscBuf[:0]
		return
	}

	switch p.state {
	case stateGround:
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

	case stateEscape:
		switch b {
		case '[':
			p.state = stateCSIEntry
			p.paramCount = 0
			p.curParam = 0
			p.hasParam = false
			p.privateMode = false
			p.interm = 0
		case ']':
			p.state = stateOSCString
			p.oscBuf = p.oscBuf[:0]
		case 'P':
			p.state = stateDCSString
			p.oscBuf = p.oscBuf[:0]
		case '(':
			p.state = stateCharsetG0
		case '_':
			p.state = stateAPCString
			p.oscBuf = p.oscBuf[:0]
		case '^':
			p.state = statePMString
			p.oscBuf = p.oscBuf[:0]
		case 'X':
			p.state = stateSOSString
			p.oscBuf = p.oscBuf[:0]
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
			p.G0Box = false
			p.SyncMode = false
			p.ExplicitBidi = false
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

	case stateCSIEntry, stateCSIParam:
		switch {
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

	case stateCharsetG0:
		if b == '0' {
			p.G0Box = true
		} else if b == 'B' {
			p.G0Box = false
		}
		p.state = stateGround

	case stateOSCString, stateDCSString, stateAPCString, statePMString, stateSOSString:
		if b == 0x07 { // BEL
			if p.state == stateOSCString {
				p.dispatchOSC()
			}
			p.state = stateGround
			p.oscBuf = p.oscBuf[:0]
			return
		}
		if b == 0x1B {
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

	case stateOSCEscape:
		if b == '\\' {
			p.dispatchOSC()
			p.state = stateGround
			p.oscBuf = p.oscBuf[:0]
		} else {
			p.state = stateOSCString
		}

	case stateDCSEscape:
		if b == '\\' {
			p.state = stateGround
			p.oscBuf = p.oscBuf[:0]
		} else {
			p.state = stateDCSString
		}

	case stateAPCEscape:
		if b == '\\' {
			p.state = stateGround
			p.oscBuf = p.oscBuf[:0]
		} else {
			p.state = stateAPCString
		}

	case statePMEscape:
		if b == '\\' {
			p.state = stateGround
			p.oscBuf = p.oscBuf[:0]
		} else {
			p.state = statePMString
		}

	case stateSOSEscape:
		if b == '\\' {
			p.state = stateGround
			p.oscBuf = p.oscBuf[:0]
		} else {
			p.state = stateSOSString
		}
	}
}

func (p *Parser) dispatchOSC() {
	if len(p.oscBuf) == 0 {
		return
	}
	s := string(p.oscBuf)
	if strings.HasPrefix(s, "8;") {
		rest := s[2:]
		sep := strings.IndexByte(rest, ';')
		if sep < 0 {
			return
		}
		params := rest[:sep]
		uri := rest[sep+1:]
		if uri == "" {
			p.curLink = unique.Make(grid.Hyperlink{})
			return
		}
		if !security.ValidateOSC8URI(uri) {
			return
		}
		var id string
		for _, kv := range strings.Split(params, ":") {
			if strings.HasPrefix(kv, "id=") {
				id = kv[3:]
				break
			}
		}
		p.curLink = unique.Make(grid.Hyperlink{URI: uri, ID: id})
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
	w := uint8(width.RuneWidth(r))
	p.Grid.PutRune(r, w, p.curStyle, p.curLink)
}

func (p *Parser) dispatchCSI(final byte) {
	p0 := 0
	if p.paramCount > 0 {
		p0 = p.params[0]
	}
	n := p0
	if n <= 0 {
		n = 1
	}
	switch final {
	case 'h':
		if p.privateMode {
			for i := 0; i < p.paramCount; i++ {
				switch p.params[i] {
				case 47, 1047, 1049:
					if !p.Grid.AltActive && p.beforeAlt != nil {
						seq := p.entry
						if len(seq) < 2 || seq[0] != 0x1b {
							// An overlong CSI cannot be retained verbatim. Rebuild
							// only the bounded parameter list accepted by this parser.
							seq = []byte("\x1b[?")
							for j, mode := range p.params[:p.paramCount] {
								if j > 0 {
									seq = append(seq, ';')
								}
								seq = strconv.AppendInt(seq, int64(mode), 10)
							}
							seq = append(seq, 'h')
						}
						p.beforeAlt(seq)
					}
					p.Grid.EnterAltScreen()
				case 2026:
					p.SyncMode = true
				case 69:
					p.declrmm = true
				}
			}
		} else if p.interm == 0 {
			for i := 0; i < p.paramCount; i++ {
				if p.params[i] == 8 {
					p.ExplicitBidi = false
				}
			}
		}
	case 'l':
		if p.privateMode {
			for i := 0; i < p.paramCount; i++ {
				switch p.params[i] {
				case 47, 1047, 1049:
					p.Grid.ExitAltScreen()
				case 2026:
					p.SyncMode = false
				case 69:
					p.declrmm = false
				}
			}
		} else if p.interm == 0 {
			for i := 0; i < p.paramCount; i++ {
				if p.params[i] == 8 {
					p.ExplicitBidi = true
				}
			}
		}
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
	case 'A': // CUU
		p.Grid.CursorY -= n
		if p.Grid.CursorY < 0 {
			p.Grid.CursorY = 0
		}
		p.Grid.PendingWrap = false
	case 'B': // CUD
		p.Grid.CursorY += n
		if p.Grid.CursorY >= p.Grid.Rows {
			p.Grid.CursorY = p.Grid.Rows - 1
		}
		p.Grid.PendingWrap = false
	case 'C': // CUF
		p.Grid.CursorX += n
		if p.Grid.CursorX >= p.Grid.Cols {
			p.Grid.CursorX = p.Grid.Cols - 1
		}
		p.Grid.PendingWrap = false
	case 'D': // CUB
		p.Grid.CursorX -= n
		if p.Grid.CursorX < 0 {
			p.Grid.CursorX = 0
		}
		p.Grid.PendingWrap = false
	case 'E': // CNL
		p.Grid.CursorY += n
		if p.Grid.CursorY >= p.Grid.Rows {
			p.Grid.CursorY = p.Grid.Rows - 1
		}
		p.Grid.CursorX = 0
		p.Grid.PendingWrap = false
	case 'F': // CPL
		p.Grid.CursorY -= n
		if p.Grid.CursorY < 0 {
			p.Grid.CursorY = 0
		}
		p.Grid.CursorX = 0
		p.Grid.PendingWrap = false
	case 'G': // CHA
		col := n - 1
		if col >= p.Grid.Cols {
			col = p.Grid.Cols - 1
		}
		p.Grid.CursorX = col
		p.Grid.PendingWrap = false
	case 'd': // VPA
		row := n - 1
		if row >= p.Grid.Rows {
			row = p.Grid.Rows - 1
		}
		p.Grid.CursorY = row
		p.Grid.PendingWrap = false
	case 'H', 'f':
		row, col := 1, 1
		if p.paramCount >= 1 && p.params[0] > 0 {
			row = p.params[0]
		}
		if p.paramCount >= 2 && p.params[1] > 0 {
			col = p.params[1]
		}
		if row > p.Grid.Rows {
			row = p.Grid.Rows
		}
		if col > p.Grid.Cols {
			col = p.Grid.Cols
		}
		p.Grid.CursorY = row - 1
		p.Grid.CursorX = col - 1
		p.Grid.PendingWrap = false
	case 'J': // ED
		p.Grid.EraseInDisplay(p0)
	case 'K': // EL
		p.Grid.EraseInLine(p0)
	case 'L': // IL (Insert Lines)
		if p.Grid.CursorY < p.Grid.TopMargin || p.Grid.CursorY > p.Grid.BotMargin {
			return
		}
		oldTop := p.Grid.TopMargin
		p.Grid.TopMargin = p.Grid.CursorY
		// Shift lines down within [CursorY, BotMargin]
		bot := p.Grid.BotMargin
		if bot >= p.Grid.Rows {
			bot = p.Grid.Rows - 1
		}
		for k := 0; k < n; k++ {
			for r := bot; r > p.Grid.CursorY; r-- {
				copy(p.Grid.Cells[r*p.Grid.Cols:(r+1)*p.Grid.Cols], p.Grid.Cells[(r-1)*p.Grid.Cols:r*p.Grid.Cols])
				p.Grid.MarkDirty(r)
			}
			row := p.Grid.Cells[p.Grid.CursorY*p.Grid.Cols : (p.Grid.CursorY+1)*p.Grid.Cols]
			for i := range row {
				row[i] = grid.Cell{}
			}
			p.Grid.MarkDirty(p.Grid.CursorY)
		}
		p.Grid.TopMargin = oldTop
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
	case 'b':
		// REP (Repeat preceding graphic character)
		count := n
		maxRep := p.Grid.Cols * p.Grid.Rows
		if count > maxRep {
			count = maxRep
		}
		if p.lastRune != 0 {
			for i := 0; i < count; i++ {
				p.handleRune(p.lastRune)
			}
		}
	case 'r':
		// DECSTBM (Set Top and Bottom Margins)
		top, bottom := 1, p.Grid.Rows
		if p.paramCount >= 1 && p.params[0] > 0 {
			top = p.params[0]
		}
		if p.paramCount >= 2 && p.params[1] > 0 {
			bottom = p.params[1]
		}
		if top < bottom && bottom <= p.Grid.Rows {
			p.ScrollTop = top - 1
			p.ScrollBottom = bottom - 1
			p.Grid.TopMargin = p.ScrollTop
			p.Grid.BotMargin = p.ScrollBottom
			p.Grid.CursorX = 0
			p.Grid.CursorY = 0
			p.Grid.PendingWrap = false
		}
	case 's':
		if p.declrmm {
			// DECSLRM (Set Left and Right Margins)
			left, right := 1, p.Grid.Cols
			if p.paramCount >= 1 && p.params[0] > 0 {
				left = p.params[0]
			}
			if p.paramCount >= 2 && p.params[1] > 0 {
				right = p.params[1]
			}
			if left < right && right <= p.Grid.Cols {
				p.MarginLeft = left - 1
				p.MarginRight = right - 1
				p.Grid.LeftMargin = p.MarginLeft
				p.Grid.RightMargin = p.MarginRight
			}
		} else {
			// SCOSC
			p.Grid.SavedX = p.Grid.CursorX
			p.Grid.SavedY = p.Grid.CursorY
		}
	case 'u': // SCORC
		p.Grid.CursorX = p.Grid.SavedX
		p.Grid.CursorY = p.Grid.SavedY
		p.Grid.PendingWrap = false
	}
}

func (p *Parser) dispatchSGR() {
	st := p.curStyle.Value()
	if p.paramCount == 0 {
		p.curStyle = unique.Make(grid.Style{})
		return
	}
	for i := 0; i < p.paramCount; i++ {
		code := p.params[i]
		switch {
		case code == 0:
			st = grid.Style{}
		case code >= 1 && code <= 9:
			st.Attrs |= 1 << uint(code-1)
		case code == 22:
			st.Attrs &^= (1 << 0) | (1 << 1)
		case code >= 23 && code <= 29:
			st.Attrs &^= 1 << uint(code-21)
		case code >= 30 && code <= 37:
			st.FG = uint32(0x01000000 | (code - 30))
		case code == 38:
			if i+2 < p.paramCount && p.params[i+1] == 5 {
				st.FG = uint32(0x02000000 | (p.params[i+2] & 0xFF))
				i += 2
			} else if i+4 < p.paramCount && p.params[i+1] == 2 {
				r := uint32(p.params[i+2] & 0xFF)
				g := uint32(p.params[i+3] & 0xFF)
				b := uint32(p.params[i+4] & 0xFF)
				st.FG = 0x03000000 | (r << 16) | (g << 8) | b
				i += 4
			}
		case code == 39:
			st.FG = 0
		case code >= 40 && code <= 47:
			st.BG = uint32(0x01000000 | (code - 40))
		case code == 48:
			if i+2 < p.paramCount && p.params[i+1] == 5 {
				st.BG = uint32(0x02000000 | (p.params[i+2] & 0xFF))
				i += 2
			} else if i+4 < p.paramCount && p.params[i+1] == 2 {
				r := uint32(p.params[i+2] & 0xFF)
				g := uint32(p.params[i+3] & 0xFF)
				b := uint32(p.params[i+4] & 0xFF)
				st.BG = 0x03000000 | (r << 16) | (g << 8) | b
				i += 4
			}
		case code == 49:
			st.BG = 0
		case code >= 90 && code <= 97:
			st.FG = uint32(0x01000000 | (code - 90 + 8))
		case code >= 100 && code <= 107:
			st.BG = uint32(0x01000000 | (code - 100 + 8))
		}
	}
	p.curStyle = unique.Make(st)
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
