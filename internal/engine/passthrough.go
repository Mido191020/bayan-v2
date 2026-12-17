package engine

import "bytes"

const (
	ptGround = iota
	ptEsc
	ptCSI
	ptOSC
	ptOSCEsc
)

const (
	maxCSIBuf = 256
	maxOSCBuf = 4096
)

// PassthroughSanitizer is a stateful, chunk-boundary-safe filter for raw
// alt-screen passthrough bytes. It strips OSC 52 clipboard queries, CSI 21 t
// window-title queries, and ENQ (0x05), while forwarding all other bytes verbatim.
type PassthroughSanitizer struct {
	buf   []byte
	out   []byte
	state int
}

// Reset clears any buffered partial escape sequence.
func (s *PassthroughSanitizer) Reset() {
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

func (s *PassthroughSanitizer) feedByte(b byte) {
	switch s.state {
	case ptGround:
		switch b {
		case 0x05: // ENQ: strip
			return
		case 0x1B: // ESC
			s.buf = append(s.buf[:0], b)
			s.state = ptEsc
		default:
			s.out = append(s.out, b)
		}

	case ptEsc:
		switch b {
		case '[':
			s.buf = append(s.buf, b)
			s.state = ptCSI
		case ']':
			s.buf = append(s.buf, b)
			s.state = ptOSC
		case 0x1B:
			s.out = append(s.out, s.buf...)
			s.buf = append(s.buf[:0], b)
		case 0x05: // ENQ: flush ESC, drop ENQ
			s.out = append(s.out, s.buf...)
			s.buf = s.buf[:0]
			s.state = ptGround
		default:
			s.buf = append(s.buf, b)
			s.out = append(s.out, s.buf...)
			s.buf = s.buf[:0]
			s.state = ptGround
		}

	case ptCSI:
		s.feedCSI(b)
	case ptOSC:
		s.feedOSC(b)
	case ptOSCEsc:
		s.feedOSCEsc(b)
	}
}

func (s *PassthroughSanitizer) feedCSI(b byte) {
	switch {
	case b == 0x05:
		return
	case b == 0x1B:
		s.out = append(s.out, s.buf...)
		s.buf = append(s.buf[:0], b)
		s.state = ptEsc
	case b >= 0x20 && b <= 0x3F:
		if len(s.buf) >= maxCSIBuf {
			s.out = append(s.out, s.buf...)
			s.out = append(s.out, b)
			s.buf = s.buf[:0]
			s.state = ptGround
			return
		}
		s.buf = append(s.buf, b)
	case b >= 0x40 && b <= 0x7E:
		s.buf = append(s.buf, b)
		if !isCSI21t(s.buf) {
			s.out = append(s.out, s.buf...)
		}
		s.buf = s.buf[:0]
		s.state = ptGround
	default:
		s.out = append(s.out, s.buf...)
		s.out = append(s.out, b)
		s.buf = s.buf[:0]
		s.state = ptGround
	}
}

func (s *PassthroughSanitizer) feedOSC(b byte) {
	if len(s.buf) < 5 {
		expected := "52;"[len(s.buf)-2]
		switch b {
		case expected:
			s.buf = append(s.buf, b)
		case 0x1B:
			s.out = append(s.out, s.buf...)
			s.buf = append(s.buf[:0], b)
			s.state = ptEsc
		case 0x05:
			s.out = append(s.out, s.buf...)
			s.buf = s.buf[:0]
			s.state = ptGround
		default:
			s.out = append(s.out, s.buf...)
			s.out = append(s.out, b)
			s.buf = s.buf[:0]
			s.state = ptGround
		}
		return
	}
	switch b {
	case 0x07: // BEL
		s.buf = append(s.buf, b)
		if !isOSC52Query(s.buf) {
			s.out = append(s.out, s.buf...)
		}
		s.buf = s.buf[:0]
		s.state = ptGround
	case 0x1B:
		s.buf = append(s.buf, b)
		s.state = ptOSCEsc
	case 0x05:
		return
	default:
		if len(s.buf) >= maxOSCBuf {
			s.out = append(s.out, s.buf...)
			s.out = append(s.out, b)
			s.buf = s.buf[:0]
			s.state = ptGround
			return
		}
		s.buf = append(s.buf, b)
	}
}

func (s *PassthroughSanitizer) feedOSCEsc(b byte) {
	switch b {
	case '\\': // ST
		s.buf = append(s.buf, b)
		if !isOSC52Query(s.buf) {
			s.out = append(s.out, s.buf...)
		}
		s.buf = s.buf[:0]
		s.state = ptGround
	case 0x1B:
		if len(s.buf) >= maxOSCBuf {
			s.out = append(s.out, s.buf...)
			s.buf = append(s.buf[:0], b)
			s.state = ptEsc
			return
		}
		s.buf = append(s.buf, b)
	case 0x05:
		s.state = ptOSC
	default:
		if len(s.buf) >= maxOSCBuf {
			s.out = append(s.out, s.buf...)
			s.out = append(s.out, b)
			s.buf = s.buf[:0]
			s.state = ptGround
			return
		}
		s.buf = append(s.buf, b)
		s.state = ptOSC
	}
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

func isOSC52Query(seq []byte) bool {
	if len(seq) < 7 {
		return false
	}
	var body []byte
	if seq[len(seq)-1] == 0x07 {
		body = seq[5 : len(seq)-1]
	} else if seq[len(seq)-2] == 0x1B && seq[len(seq)-1] == '\\' {
		body = seq[5 : len(seq)-2]
	} else {
		return false
	}
	return bytes.HasSuffix(body, []byte(";?")) || bytes.Equal(body, []byte("?"))
}
