package vt

import (
	"unicode/utf8"

	"github.com/Mido191020/bayan-v2/internal/grid"
	"github.com/Mido191020/bayan-v2/internal/width"
	"unique"
)

const (
	MaxCSIParam     = 65535
	MaxCSIParams    = 16
	MaxStringBytes  = 2 * 1024 * 1024 // 2 MiB DCS/APC/OSC cap
	stateGround     = 0
	stateEscape     = 1
	stateCSIEntry   = 2
	stateCSIParam   = 3
	stateOSCString  = 4
	stateDCSString  = 5
	stateCharsetG0  = 6
	stateAPCString  = 7
	stateDCSEscape  = 8
)

// Parser is a chunk-invariant Paul Williams VT500 state machine.
// UTF-8 is decoded BEFORE C1 dispatch so 0xD8 0x9C (U+061C) never triggers ST.
type Parser struct {
	Grid       *grid.Grid
	state      uint8
	utf8Buf    [4]byte
	utf8Len    uint8
	utf8Need   uint8
	params     [MaxCSIParams]int
	paramCount int
	curParam   int
	hasParam   bool
	oscBuf     []byte
	SyncMode   bool // DEC 2026 synchronized output
	G0Box      bool // G0 DEC Special Graphics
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
			p.Grid.CarriageReturn()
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

	case stateOSCString, stateDCSString, stateAPCString:
		if b == 0x07 { // BEL
			p.state = stateGround
			p.oscBuf = p.oscBuf[:0]
			return
		}
		if b == 0x1B {
			if p.state == stateDCSString {
				p.state = stateDCSEscape
			} else {
				p.state = stateEscape
			}
			p.oscBuf = p.oscBuf[:0]
			return
		}
		if len(p.oscBuf) < MaxStringBytes {
			p.oscBuf = append(p.oscBuf, b)
		}

	case stateDCSEscape:
		if b == '\\' {
			p.state = stateGround
		} else {
			p.state = stateDCSString
		}
	}
}

func (p *Parser) handleRune(r rune) {
	if p.state == stateOSCString || p.state == stateDCSString {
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
	switch final {
	case 'h':
		if p0 == 1049 {
			p.Grid.EnterAltScreen()
		} else if p0 == 2026 {
			p.SyncMode = true
		}
	case 'l':
		if p0 == 1049 {
			p.Grid.ExitAltScreen()
		} else if p0 == 2026 {
			p.SyncMode = false
		}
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
	case 't':
		// CSI 21 t (title query) dropped for security
		return
	case 'm':
		// SGR (Select Graphic Rendition)
		return
	case 'b':
		// REP (Repeat preceding graphic character)
		count := p0
		if count <= 0 {
			count = 1
		}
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
			p.Grid.CursorX = 0
			p.Grid.CursorY = 0
			p.Grid.PendingWrap = false
		}
	case 's':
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
		}
	}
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
