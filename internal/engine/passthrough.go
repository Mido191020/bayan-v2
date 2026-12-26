package engine

import (
	"bytes"
	"unicode/utf8"
)

const (
	ptGround = iota
	ptEsc
	ptCSI
	ptCSIDiscard
	ptOSC
	ptOSCEsc
	ptOSCDiscard
	ptOSCDiscardEsc
	ptStr
	ptStrEsc
	ptStrDiscard
	ptStrDiscardEsc
	ptAfterNestedQuery
)

const (
	maxCSIBuf = 256
	maxOSCBuf = 4096
	maxStrBuf = 65536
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
	pending         [utf8.UTFMax]byte
	used            byte
	oscUTF8Need     uint8
	discardUTF8Need uint8
	nestedCSI       bool
}

// Reset clears any buffered partial escape sequence.
func (s *PassthroughSanitizer) Reset() {
	s.state = ptGround
	s.nestedCSI = false
	s.buf = s.buf[:0]
	s.used = 0
	s.oscUTF8Need = 0
	s.discardUTF8Need = 0
}

// advanceUTF8 tracks remaining UTF-8 continuation bytes and reports whether
// b was consumed as a continuation byte (0x80..0xBF).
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
	case ptAfterNestedQuery:
		// Consume only the aborted OSC's immediate BEL, never the next text byte.
		s.Reset()
		if b != 7 {
			s.feedGround(b)
		}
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
	case ptStr:
		s.feedStr(b)
	case ptStrEsc:
		s.feedStrEsc(b)
	case ptStrDiscard:
		s.feedStrDiscard(b)
	case ptStrDiscardEsc:
		s.feedStrDiscardEsc(b)
	}
}

func (s *PassthroughSanitizer) feedGround(b byte) {
	if s.continuation(b) {
		s.out = append(s.out, b)
		return
	}
	switch b {
	case 0x05: // ENQ: strip
		return
	case 0x1B: // ESC
		s.used = 0
		s.buf = append(s.buf[:0], b)
		s.state = ptEsc
	case 0x9B: // 8-bit C1 CSI (only outside an active UTF-8 sequence)
		s.buf = append(s.buf[:0], b)
		s.state = ptCSI
	case 0x9D: // 8-bit C1 OSC (only outside an active UTF-8 sequence)
		s.buf = append(s.buf[:0], b)
		s.oscUTF8Need = 0
		s.state = ptOSC
	case 0x90, 0x98, 0x9E, 0x9F: // 8-bit C1 DCS / SOS / PM / APC (outside UTF-8)
		s.buf = append(s.buf[:0], b)
		s.oscUTF8Need = 0
		s.state = ptStr
	default:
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
		s.oscUTF8Need = 0
		s.state = ptOSC
	case b == 'P' || b == '_' || b == '^' || b == 'X': // DCS / APC / PM / SOS
		s.buf = append(s.buf, b)
		s.oscUTF8Need = 0
		s.state = ptStr
	case b == 0x1B:
		// Discard previous dangling ESC and restart ESC parsing.
		s.buf = append(s.buf[:0], b)
	case b == '\\':
		// Drop dangling ST (e.g. after aborted OSC).
		s.Reset()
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
		} else if s.nestedCSI {
			s.Reset()
			s.state = ptAfterNestedQuery
			return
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

func (s *PassthroughSanitizer) enterOSCDiscard(utf8Need uint8) {
	s.buf = s.buf[:0]
	s.oscUTF8Need = 0
	s.discardUTF8Need = utf8Need
	s.state = ptOSCDiscard
}

func (s *PassthroughSanitizer) feedOSC(b byte) {
	if advanceUTF8(&s.oscUTF8Need, b) {
		if len(s.buf) >= maxOSCBuf {
			s.enterOSCDiscard(s.oscUTF8Need)
			return
		}
		s.buf = append(s.buf, b)
		return
	}
	switch {
	case b == 0x07: // BEL
		s.finishOSC(b)
	case b == 0x9C: // 8-bit C1 ST (outside active UTF-8 sequence)
		s.finishOSC(b)
	case b == 0x1B:
		s.oscUTF8Need = 0
		s.state = ptOSCEsc
	case b == 0x18 || b == 0x1A: // CAN / SUB: abort
		s.Reset()
	case b < 0x20 || b == 0x7F:
		// Fail closed on embedded C0/DEL (ENQ, etc.) inside OSC: discard until terminator.
		s.enterOSCDiscard(0)
	default:
		if len(s.buf) >= maxOSCBuf {
			s.enterOSCDiscard(s.oscUTF8Need)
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
		s.nestedCSI = true
		s.buf = append(s.buf[:0], 0x1B, '[')
		s.state = ptCSI
	case b == ']':
		s.buf = append(s.buf[:0], 0x1B, ']')
		s.oscUTF8Need = 0
		s.state = ptOSC
	case b == 0x1B:
		// Abort previous OSC and restart ESC parsing cleanly.
		s.buf = append(s.buf[:0], b)
		s.oscUTF8Need = 0
		s.state = ptEsc
	case b == 0x18 || b == 0x1A: // CAN / SUB: abort
		s.Reset()
	case b < 0x20 || b == 0x7F:
		s.enterOSCDiscard(0)
	default:
		if len(s.buf)+2 > maxOSCBuf {
			s.enterOSCDiscard(0)
			return
		}
		s.buf = append(s.buf, 0x1B, b)
		s.state = ptOSC
	}
}

func (s *PassthroughSanitizer) feedOSCDiscard(b byte) {
	if advanceUTF8(&s.discardUTF8Need, b) {
		return
	}
	switch b {
	case 0x07, 0x18, 0x1A, 0x9C:
		s.Reset()
	case 0x1B:
		s.discardUTF8Need = 0
		s.state = ptOSCDiscardEsc
	}
}

func (s *PassthroughSanitizer) feedOSCDiscardEsc(b byte) {
	switch b {
	case '\\', 0x18, 0x1A:
		s.Reset()
	case '[':
		s.buf = append(s.buf[:0], 0x1B, '[')
		s.discardUTF8Need = 0
		s.state = ptCSI
	case ']':
		s.buf = append(s.buf[:0], 0x1B, ']')
		s.discardUTF8Need = 0
		s.oscUTF8Need = 0
		s.state = ptOSC
	case 0x1B:
		// Stay in discard-ESC state.
		s.discardUTF8Need = 0
	default:
		s.discardUTF8Need = 0
		advanceUTF8(&s.discardUTF8Need, b)
		s.state = ptOSCDiscard
	}
}

func (s *PassthroughSanitizer) enterStrDiscard(utf8Need uint8) {
	s.buf = s.buf[:0]
	s.oscUTF8Need = 0
	s.discardUTF8Need = utf8Need
	s.state = ptStrDiscard
}

func (s *PassthroughSanitizer) feedStr(b byte) {
	if advanceUTF8(&s.oscUTF8Need, b) {
		if len(s.buf) >= maxStrBuf {
			s.enterStrDiscard(s.oscUTF8Need)
			return
		}
		s.buf = append(s.buf, b)
		return
	}
	switch b {
	case 0x9C: // 8-bit C1 ST (outside active UTF-8 sequence)
		if len(s.buf)+1 > maxStrBuf {
			s.Reset()
			return
		}
		s.buf = append(s.buf, b)
		s.emitStr()
		s.Reset()
	case 0x1B:
		s.oscUTF8Need = 0
		s.state = ptStrEsc
	case 0x18, 0x1A: // CAN / SUB: abort
		s.Reset()
	default:
		// Per ECMA-48, BEL (0x07) does NOT terminate DCS/APC/PM/SOS.
		if len(s.buf) >= maxStrBuf {
			s.enterStrDiscard(s.oscUTF8Need)
			return
		}
		s.buf = append(s.buf, b)
	}
}

func (s *PassthroughSanitizer) feedStrEsc(b byte) {
	switch b {
	case '\\': // 7-bit ST
		if len(s.buf)+2 > maxStrBuf {
			s.Reset()
			return
		}
		s.buf = append(s.buf, 0x1B, '\\')
		s.emitStr()
		s.Reset()
	case 0x1B:
		// DCS tmux; escapes inner ESC bytes by doubling them (\x1b\x1b).
		if isTmuxDCS(s.buf) {
			if len(s.buf)+2 > maxStrBuf {
				s.enterStrDiscard(0)
				return
			}
			s.buf = append(s.buf, 0x1B, 0x1B)
			s.state = ptStr
			return
		}
		s.buf = append(s.buf[:0], b)
		s.oscUTF8Need = 0
		s.state = ptEsc
	case '[':
		// Abort incomplete string cleanly so alt-screen exit CSI is never swallowed.
		s.buf = append(s.buf[:0], 0x1B, '[')
		s.oscUTF8Need = 0
		s.state = ptCSI
	case ']':
		s.buf = append(s.buf[:0], 0x1B, ']')
		s.oscUTF8Need = 0
		s.state = ptOSC
	case 0x18, 0x1A: // CAN / SUB: abort
		s.Reset()
	default:
		if len(s.buf)+2 > maxStrBuf {
			s.enterStrDiscard(0)
			return
		}
		s.buf = append(s.buf, 0x1B, b)
		s.oscUTF8Need = 0
		advanceUTF8(&s.oscUTF8Need, b)
		s.state = ptStr
	}
}

func (s *PassthroughSanitizer) feedStrDiscard(b byte) {
	if advanceUTF8(&s.discardUTF8Need, b) {
		return
	}
	switch b {
	case 0x18, 0x1A, 0x9C:
		s.Reset()
	case 0x1B:
		s.discardUTF8Need = 0
		s.state = ptStrDiscardEsc
	}
}

func (s *PassthroughSanitizer) feedStrDiscardEsc(b byte) {
	switch b {
	case '\\', 0x18, 0x1A:
		s.Reset()
	case '[':
		s.buf = append(s.buf[:0], 0x1B, '[')
		s.discardUTF8Need = 0
		s.state = ptCSI
	case ']':
		s.buf = append(s.buf[:0], 0x1B, ']')
		s.discardUTF8Need = 0
		s.oscUTF8Need = 0
		s.state = ptOSC
	case 0x1B:
		s.discardUTF8Need = 0
	default:
		s.discardUTF8Need = 0
		advanceUTF8(&s.discardUTF8Need, b)
		s.state = ptStrDiscard
	}
}

func (s *PassthroughSanitizer) emitStr() {
	if isSafeStr(s.buf) {
		s.out = append(s.out, s.buf...)
	}
}

func isTmuxDCS(seq []byte) bool {
	return bytes.HasPrefix(seq, []byte("\x1bPtmux;")) || bytes.HasPrefix(seq, []byte("\x90tmux;"))
}

// isSafeStr validates DCS/APC/PM/SOS payloads before forwarding. For DCS tmux;
// and GNU screen (\x1bP\x1b) passthrough wrappers, it unwraps and rejects any
// payload that would smuggle OSC 52 queries, CSI 21 t, ENQ, or nested passthrough.
func isSafeStr(seq []byte) bool {
	if bytes.HasPrefix(seq, []byte("\x1bP\x1b")) {
		return false
	}
	if !isTmuxDCS(seq) {
		return true
	}
	prefixLen := 7 // "\x1bPtmux;"
	if seq[0] == 0x90 {
		prefixLen = 6 // "\x90tmux;"
	}
	body := seq[prefixLen:]
	switch {
	case len(body) >= 2 && body[len(body)-2] == 0x1B && body[len(body)-1] == '\\':
		body = body[:len(body)-2]
	case len(body) >= 1 && body[len(body)-1] == 0x9C:
		body = body[:len(body)-1]
	default:
		return false
	}
	unwrapped := make([]byte, 0, len(body))
	for i := 0; i < len(body); i++ {
		if body[i] == 0x1B && i+1 < len(body) && body[i+1] == 0x1B {
			unwrapped = append(unwrapped, 0x1B)
			i++
			continue
		}
		unwrapped = append(unwrapped, body[i])
	}
	if isTmuxDCS(unwrapped) {
		return false
	}
	var inner PassthroughSanitizer
	return bytes.Equal(inner.Sanitize(unwrapped), unwrapped)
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
	data = bytes.Trim(data, " \t\u061c")
	return bytes.Equal(data, []byte("?"))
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
