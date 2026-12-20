package engine

import "bytes"

const (
	ptGround = iota
	ptEsc
	ptCSI
	ptCSIDiscard
	ptOSC
	ptOSCEsc
	ptOSCDiscard
	ptOSCDiscardEsc
)

const (
	maxCSIBuf = 256
	maxOSCBuf = 4096
)

// PassthroughSanitizer is a stateful, chunk-boundary-safe filter for raw
// alt-screen passthrough bytes. It strips OSC 52 clipboard queries, CSI 21 t
// window-title queries, and ENQ (0x05), while forwarding all other bytes verbatim.
// Overlong or malformed control sequences fail closed and are discarded until
// their terminator; aborted OSC sequences recover cleanly on ESC [, CAN, or SUB.
type PassthroughSanitizer struct {
	buf             []byte
	out             []byte
	state           int
	discardPrevByte byte
	groundPrevByte  byte
}

// Reset clears any buffered partial escape sequence.
func (s *PassthroughSanitizer) Reset() {
	s.state = ptGround
	s.buf = s.buf[:0]
	s.discardPrevByte = 0
	s.groundPrevByte = 0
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

func (s *PassthroughSanitizer) feedByte(b byte) {
	switch s.state {
	case ptGround:
		s.feedGround(b)
	case ptEsc:
		s.feedEsc(b)
	case ptCSI:
		s.feedCSI(b)
	case ptCSIDiscard:
		s.feedCSIDiscard(b)
	case ptOSC:
		s.feedOSC(b)
	case ptOSCEsc:
		s.feedOSCEsc(b)
	case ptOSCDiscard:
		s.feedOSCDiscard(b)
	case ptOSCDiscardEsc:
		s.feedOSCDiscardEsc(b)
	}
}

func (s *PassthroughSanitizer) feedGround(b byte) {
	switch b {
	case 0x05: // ENQ: strip
		s.groundPrevByte = b
		return
	case 0x1B: // ESC
		s.groundPrevByte = 0
		s.buf = append(s.buf[:0], b)
		s.state = ptEsc
	case 0x9B: // 8-bit C1 CSI (only when not a UTF-8 continuation byte)
		if s.groundPrevByte < 0x80 {
			s.groundPrevByte = 0
			s.buf = append(s.buf[:0], b)
			s.state = ptCSI
			return
		}
		s.groundPrevByte = b
		s.out = append(s.out, b)
	case 0x9D: // 8-bit C1 OSC (only when not a UTF-8 continuation byte)
		if s.groundPrevByte < 0x80 {
			s.groundPrevByte = 0
			s.buf = append(s.buf[:0], b)
			s.state = ptOSC
			return
		}
		s.groundPrevByte = b
		s.out = append(s.out, b)
	default:
		s.groundPrevByte = b
		s.out = append(s.out, b)
	}
}

func (s *PassthroughSanitizer) feedEsc(b byte) {
	switch {
	case b == '[':
		s.buf = append(s.buf, b)
		s.state = ptCSI
	case b == ']':
		s.buf = append(s.buf, b)
		s.state = ptOSC
	case b == 0x1B:
		// Discard previous dangling ESC and restart ESC parsing.
		s.buf = append(s.buf[:0], b)
	case b == 0x18 || b == 0x1A: // CAN / SUB: abort
		s.Reset()
	case b < 0x20:
		// Fail closed on C0 (including ENQ) after ESC: do not splice.
		s.Reset()
	default:
		s.buf = append(s.buf, b)
		s.out = append(s.out, s.buf...)
		s.Reset()
	}
}

func (s *PassthroughSanitizer) feedCSI(b byte) {
	switch {
	case b == 0x18 || b == 0x1A: // CAN / SUB: abort
		s.Reset()
	case b == 0x1B:
		// Abort incomplete CSI fail-closed and start a fresh ESC sequence.
		s.buf = append(s.buf[:0], b)
		s.state = ptEsc
	case b < 0x20:
		// Fail closed on embedded C0 (ENQ, LF, BEL, NUL, ...): discard until CSI final byte.
		s.buf = s.buf[:0]
		s.state = ptCSIDiscard
	case b >= 0x20 && b <= 0x3F:
		if len(s.buf) >= maxCSIBuf {
			s.buf = s.buf[:0]
			s.state = ptCSIDiscard
			return
		}
		s.buf = append(s.buf, b)
	case b >= 0x40 && b <= 0x7E:
		s.buf = append(s.buf, b)
		if !isCSI21t(s.buf) {
			s.out = append(s.out, s.buf...)
		}
		s.Reset()
	default:
		s.buf = s.buf[:0]
		s.state = ptCSIDiscard
	}
}

func (s *PassthroughSanitizer) feedCSIDiscard(b byte) {
	switch {
	case b == 0x1B:
		s.buf = append(s.buf[:0], b)
		s.state = ptEsc
	case b == 0x18 || b == 0x1A: // CAN / SUB
		s.Reset()
	case b >= 0x40 && b <= 0x7E:
		s.Reset()
	}
}

func (s *PassthroughSanitizer) enterOSCDiscard(prev byte) {
	s.buf = s.buf[:0]
	s.discardPrevByte = prev
	s.state = ptOSCDiscard
}

func (s *PassthroughSanitizer) feedOSC(b byte) {
	switch {
	case b == 0x07: // BEL
		s.finishOSC(b)
	case b == 0x9C && len(s.buf) > 0 && s.buf[len(s.buf)-1] < 0x80: // 8-bit C1 ST (not UTF-8 continuation)
		s.finishOSC(b)
	case b == 0x1B:
		s.state = ptOSCEsc
	case b == 0x18 || b == 0x1A: // CAN / SUB: abort
		s.Reset()
	case b < 0x20 || b == 0x7F:
		// Fail closed on embedded C0/DEL (ENQ, etc.) inside OSC: discard until terminator.
		s.enterOSCDiscard(b)
	default:
		if len(s.buf) >= maxOSCBuf {
			s.enterOSCDiscard(b)
			return
		}
		s.buf = append(s.buf, b)
	}
}

func (s *PassthroughSanitizer) finishOSC(term byte) {
	s.buf = append(s.buf, term)
	if !isOSC52Query(s.buf) {
		s.out = append(s.out, s.buf...)
	}
	s.Reset()
}

func (s *PassthroughSanitizer) feedOSCEsc(b byte) {
	switch {
	case b == '\\': // 7-bit ST
		if len(s.buf)+2 > maxOSCBuf {
			s.Reset()
			return
		}
		s.buf = append(s.buf, 0x1B, '\\')
		if !isOSC52Query(s.buf) {
			s.out = append(s.out, s.buf...)
		}
		s.Reset()
	case b == '[':
		// Abort in-progress OSC cleanly so CSI (e.g. alt-screen exit) is never swallowed.
		s.buf = append(s.buf[:0], 0x1B, '[')
		s.state = ptCSI
	case b == ']':
		s.buf = append(s.buf[:0], 0x1B, ']')
		s.state = ptOSC
	case b == 0x1B:
		// Abort previous OSC and wait for next byte after ESC.
		s.buf = s.buf[:0]
	case b == 0x18 || b == 0x1A: // CAN / SUB: abort
		s.Reset()
	case b < 0x20 || b == 0x7F:
		s.enterOSCDiscard(b)
	default:
		if len(s.buf)+2 > maxOSCBuf {
			s.enterOSCDiscard(b)
			return
		}
		s.buf = append(s.buf, 0x1B, b)
		s.state = ptOSC
	}
}

func (s *PassthroughSanitizer) feedOSCDiscard(b byte) {
	switch b {
	case 0x07, 0x18, 0x1A:
		s.Reset()
	case 0x9C:
		if s.discardPrevByte < 0x80 {
			s.Reset()
			return
		}
		s.discardPrevByte = b
	case 0x1B:
		s.discardPrevByte = b
		s.state = ptOSCDiscardEsc
	default:
		s.discardPrevByte = b
	}
}

func (s *PassthroughSanitizer) feedOSCDiscardEsc(b byte) {
	switch b {
	case '\\', 0x18, 0x1A:
		s.Reset()
	case '[':
		s.buf = append(s.buf[:0], 0x1B, '[')
		s.state = ptCSI
	case ']':
		s.buf = append(s.buf[:0], 0x1B, ']')
		s.state = ptOSC
	case 0x1B:
		// Stay in discard-ESC state.
		s.discardPrevByte = b
	default:
		s.discardPrevByte = b
		s.state = ptOSCDiscard
	}
}

func isCSI21t(seq []byte) bool {
	var header int
	switch {
	case len(seq) >= 4 && seq[0] == 0x1B && seq[1] == '[':
		header = 2
	case len(seq) >= 3 && seq[0] == 0x9B:
		header = 1
	default:
		return false
	}
	if seq[len(seq)-1] != 't' {
		return false
	}
	params := seq[header : len(seq)-1]
	if len(params) == 0 || params[0] < '0' || params[0] > '9' {
		return false
	}
	val := 0
	for i := 0; i < len(params) && params[i] >= '0' && params[i] <= '9'; i++ {
		val = val*10 + int(params[i]-'0')
		if val > 21 {
			return false
		}
	}
	return val == 21
}

func isOSC52Query(seq []byte) bool {
	var header int
	switch {
	case len(seq) >= 6 && seq[0] == 0x1B && seq[1] == ']':
		header = 2
	case len(seq) >= 5 && seq[0] == 0x9D:
		header = 1
	default:
		return false
	}
	body := seq[header:]
	switch {
	case len(body) >= 1 && (body[len(body)-1] == 0x07 || body[len(body)-1] == 0x9C):
		body = body[:len(body)-1]
	case len(body) >= 2 && body[len(body)-2] == 0x1B && body[len(body)-1] == '\\':
		body = body[:len(body)-2]
	default:
		return false
	}
	semi := bytes.IndexByte(body, ';')
	if semi < 0 {
		return false
	}
	cmd := bytes.TrimLeft(body[:semi], "0")
	if !bytes.Equal(cmd, []byte("52")) {
		return false
	}
	data := body[semi+1:]
	if lastSemi := bytes.LastIndexByte(data, ';'); lastSemi >= 0 {
		data = data[lastSemi+1:]
	}
	data = bytes.Trim(data, " \t")
	return bytes.Equal(data, []byte("?"))
}
