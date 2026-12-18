package engine

import (
	"bytes"
	"unicode/utf8"
)

const (
	ptGround = iota
	ptEsc
	ptCSI
	ptOSC
	ptDrainOSC
	ptDrainCSI
)

const (
	maxCSIBuf = 256
	maxOSCBuf = 4096
)

// PassthroughSanitizer is a stateful, chunk-boundary-safe filter for raw
// alt-screen passthrough bytes. It strips OSC 52 clipboard queries, CSI 21 t
// window-title queries, and ENQ (0x05), dropping oversized candidates through their terminator.
type PassthroughSanitizer struct {
	buf     []byte
	out     []byte
	state   int
	matched int
	pending [utf8.UTFMax]byte
	used    byte
	escaped bool
}

// Reset clears any buffered partial escape sequence.
func (s *PassthroughSanitizer) Reset() {
	s.used = 0
	s.matched = 0
	s.escaped = false
	s.state = ptGround
	s.buf = s.buf[:0]
}

// Sanitize filters chunk across arbitrary byte boundaries and returns a slice
// valid until the next call to Sanitize.
func (s *PassthroughSanitizer) Sanitize(chunk []byte) []byte {
	s.out = s.out[:0]
	for _, b := range chunk {
		s.feedByte(b)
	}
	return s.out
}

// C1 bytes can also occur inside UTF-8, including across chunk boundaries.
func (s *PassthroughSanitizer) continuation(b byte) bool {
	if utf8.RuneStart(b) {
		s.used = 0
	}
	if b < utf8.RuneSelf {
		return false
	}
	s.pending[s.used] = b
	s.used++
	prefix := s.pending[:s.used]
	if !utf8.FullRune(prefix) {
		return s.used > 1
	}
	s.used = 0
	_, size := utf8.DecodeRune(prefix)
	return size > 1
}

func (s *PassthroughSanitizer) feedByte(b byte) {
	cont := s.continuation(b)
	if b == 5 {
		return
	}
	switch s.state {
	case ptDrainCSI:
		if b >= 0x40 && b <= 0x7e {
			s.Reset()
		}
		return
	case ptOSC, ptDrainOSC:
		s.feedOSC(b, cont)
		return
	}
	switch {
	case b == 0x1b:
		s.buf = append(s.buf[:0], b)
		s.state = ptEsc
	case !cont && b == 0x9b:
		s.state = ptDrainCSI
	case !cont && b == 0x9d:
		s.state = ptDrainOSC
	case s.state == ptEsc:
		s.buf = append(s.buf, b)
		switch b {
		case '[':
			s.state = ptCSI
		case ']':
			s.matched = 0
			s.state = ptOSC
		default:
			s.forward()
		}
	case s.state == ptCSI:
		s.feedCSI(b)
	default:
		s.out = append(s.out, b)
	}
}

func (s *PassthroughSanitizer) forward() {
	s.out = append(s.out, s.buf...)
	s.buf = s.buf[:0]
	s.state = ptGround
}

func (s *PassthroughSanitizer) feedCSI(b byte) {
	if b >= 0x40 && b <= 0x7e {
		s.buf = append(s.buf, b)
		if isCSI21t(s.buf) {
			s.Reset()
		} else {
			s.forward()
		}
		return
	}
	if len(s.buf) >= maxCSIBuf || b < 0x20 || b > 0x3f {
		s.buf = s.buf[:0]
		s.state = ptDrainCSI
		return
	}
	s.buf = append(s.buf, b)
}

func (s *PassthroughSanitizer) feedOSC(b byte, cont bool) {
	end := b == 7 || (b == 0x9c && !cont) || (s.escaped && b == '\\')
	wasEsc := s.escaped
	s.escaped = b == 0x1b
	if s.state == ptDrainOSC {
		if end {
			s.Reset()
		}
		return
	}
	if !end && (wasEsc || (!cont && (b == 0x9b || b == 0x9d))) {
		s.buf = s.buf[:0]
		s.state = ptDrainOSC
		return
	}
	if end {
		s.finishOSC(b)
		s.Reset()
		return
	}
	if len(s.buf) >= maxOSCBuf {
		s.buf = s.buf[:0]
		s.state = ptDrainOSC
		return
	}
	s.buf = append(s.buf, b)
	s.matchOSC(b)
}

func (s *PassthroughSanitizer) finishOSC(b byte) {
	body := s.buf[2:]
	if b == '\\' {
		body = body[:len(body)-1]
	}
	if !bytes.HasSuffix(body, []byte(";?")) {
		s.buf = append(s.buf, b)
		s.forward()
	}
}

// Release unrelated OSCs without buffering their titles or links.
func (s *PassthroughSanitizer) matchOSC(b byte) {
	const command = "52;"
	if s.matched == len(command) || b == 0x1b || (s.matched == 0 && b == '0') {
		return
	}
	if b != command[s.matched] {
		s.forward()
		return
	}
	s.matched++
}

func isCSI21t(seq []byte) bool {
	if len(seq) < 4 || seq[len(seq)-1] != 't' {
		return false
	}
	params := seq[2 : len(seq)-1]
	if len(params) == 0 || params[0] < '0' || params[0] > '9' {
		return false
	}
	val := 0
	i := 0
	for i < len(params) && params[i] >= '0' && params[i] <= '9' {
		val = val*10 + int(params[i]-'0')
		if val > 21 {
			return false
		}
		i++
	}
	if i < len(params) && params[i] != ';' {
		return false
	}
	return val == 21
}
