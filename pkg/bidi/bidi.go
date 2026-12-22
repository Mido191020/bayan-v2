package bidi

import (
	"io"
	"strings"
	"unicode/utf8"

	ibidi "github.com/Mido191020/bayan-v2/internal/bidi"
)

// ParagraphDir controls base paragraph direction.
type ParagraphDir = ibidi.ParagraphDir

const (
	DirAuto = ibidi.DirAuto
	DirLTR  = ibidi.DirLTR
	DirRTL  = ibidi.DirRTL
)

// Reorder converts logical UTF-8 text into visual order. Each line ending
// and VT control delimits a text run and passes through unchanged.
func Reorder(text string, dir ParagraphDir) string {
	var out strings.Builder
	f := NewFilterWriter(&out)
	f.dir = dir
	_, _ = f.Write([]byte(text))
	_ = f.Flush()
	return out.String()
}

type tokenState uint8

const (
	controlChunk = 4096
	maxTextRun   = 1 << 20
)

const (
	textRun tokenState = iota
	escape
	intermediate
	csi
	controlString
	stringEscape
)

// FilterWriter buffers logical text until a control or Flush. It is not
// safe for concurrent use. A downstream error is sticky because partial
// visual output cannot be mapped back to a logical input prefix.
type FilterWriter struct {
	w       io.Writer
	err     error
	buf     []byte
	scratch ibidi.Scratch
	dir     ParagraphDir
	state   tokenState
	osc     bool
}

// NewFilterWriter wraps w. Call Flush after the last write, including when
// the final line lacks a newline. Flush does not close or flush w itself.
func NewFilterWriter(w io.Writer) *FilterWriter {
	return &FilterWriter{w: w, dir: DirAuto}
}

// Write reports logical bytes accepted, including the run that failed delivery.
func (f *FilterWriter) Write(p []byte) (int, error) {
	if f.err != nil {
		return 0, f.err
	}
	for i, b := range p {
		if f.state == textRun && (b < 0x20 || b == 0x7f) {
			if err := f.Flush(); err != nil {
				return i, err
			}
		} else if f.state == textRun && ((len(f.buf) >= maxTextRun && utf8.RuneStart(b)) || len(f.buf) >= maxTextRun+utf8.UTFMax) {
			if err := f.Flush(); err != nil {
				return i, err
			}
		}
		f.buf = append(f.buf, b)
		switch f.state {
		case textRun:
			f.consumeText(b)
		case escape:
			f.consumeEscape(b)
		case intermediate, csi:
			f.consumeCSI(b)
		case controlString, stringEscape:
			f.consumeString(b)
		}
		// Stream long controls verbatim, retaining parser state across chunks.
		if f.state != textRun && len(f.buf) >= controlChunk {
			state := f.state
			f.emit(f.buf)
			f.state = state
		}
		if f.err != nil {
			return i + 1, f.err
		}
	}
	return len(p), nil
}

func (f *FilterWriter) consumeText(b byte) {
	switch {
	case b == 0x1b:
		f.state = escape
	case b < 0x20 || b == 0x7f:
		f.emit(f.buf)
	case b == 0x85 || b == 0xa8 || b == 0xa9:
		r, n := utf8.DecodeLastRune(f.buf)
		if r == '\u0085' || r == '\u2028' || r == '\u2029' {
			var sep [utf8.UTFMax]byte
			copy(sep[:n], f.buf[len(f.buf)-n:])
			f.buf = f.buf[:len(f.buf)-n]
			if err := f.Flush(); err != nil {
				return
			}
			f.emit(sep[:n])
		}
	}
}

func (f *FilterWriter) consumeEscape(b byte) {
	switch b {
	case '[':
		f.state = csi
	case ']', 'P', 'X', '^', '_':
		f.osc = b == ']'
		f.state = controlString
	default:
		if b >= 0x20 && b <= 0x2f {
			f.state = intermediate
		} else {
			f.emit(f.buf)
		}
	}
}

func (f *FilterWriter) consumeCSI(b byte) {
	if b == 0x1b {
		f.state = escape
	} else if b == 0x18 || b == 0x1a || (b >= 0x40 && b <= 0x7e) || (f.state == intermediate && b >= 0x30) {
		f.emit(f.buf)
	}
}

func (f *FilterWriter) consumeString(b byte) {
	switch {
	case (f.state == stringEscape && b == '\\') || (f.osc && b == 7) || b == 0x18 || b == 0x1a:
		f.emit(f.buf)
	case b == 0x1b:
		f.state = stringEscape
	default:
		f.state = controlString
	}
}

// Flush ends the current run. Incomplete VT sequences pass through verbatim.
// Invalid UTF-8 in text becomes U+FFFD, as in a Go string-to-rune conversion.
func (f *FilterWriter) Flush() error {
	if len(f.buf) == 0 {
		f.state = textRun
		return f.err
	}
	if f.err != nil {
		return f.err
	}
	if f.state != textRun || (f.dir != DirRTL && ibidi.IsASCIIBytes(f.buf)) {
		f.emit(f.buf)
	} else {
		vis, _ := ibidi.ReorderLogicalToVisual([]rune(string(f.buf)), f.dir, &f.scratch)
		f.emit([]byte(string(vis)))
	}
	return f.err
}

func (f *FilterWriter) emit(p []byte) {
	n, err := f.w.Write(p)
	if n != len(p) && err == nil {
		err = io.ErrShortWrite
	}
	f.err = err
	f.buf = f.buf[:0]
	f.state = textRun
}
