package ucd

import "unicode/utf8"

// LookupBidi returns the UAX #9 Bidirectional_Class for r.
// Returns BidiL for invalid runes (< 0 or > utf8.MaxRune).
func LookupBidi(r rune) BidiClass {
	if r < 0 || r > utf8.MaxRune {
		return BidiL
	}
	if r >= 0x0600 && r <= 0x06FF {
		return BidiClass(arabicFastTable[r-0x0600] & 0x1F)
	}
	// ASCII fast path
	if r < 0x80 {
		return asciiBidi(r)
	}
	return nonASCIIBidi(r)
}

func asciiBidi(r rune) BidiClass {
	switch {
	case r == '\n' || r == '\r' || r == 0x1C || r == 0x1D || r == 0x1E:
		return BidiB
	case r == '\t' || r == 0x0B || r == 0x1F:
		return BidiS
	case r == ' ' || r == 0x0C:
		return BidiWS
	case r >= '0' && r <= '9':
		return BidiEN
	case r == '+' || r == '-':
		return BidiES
	case r == '#' || r == '$' || r == '%':
		return BidiET
	case r == ',' || r == '.' || r == '/' || r == ':':
		return BidiCS
	case (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z'):
		return BidiL
	case r < 0x20 || r == 0x7F:
		return BidiBN
	default:
		return BidiON
	}
}

func nonASCIIBidi(r rune) BidiClass {
	switch {
	// Locked Resolution: U+FDFD = AL
	case r == 0xFDFD:
		return BidiAL
	// U+2028 Line Separator = WS (C05)
	case r == 0x2028:
		return BidiWS
	case r == 0x2029:
		return BidiB
	case r == 0x0085:
		return BidiB
	case r == 0x00A0 || r == 0x202F:
		return BidiCS
	// Explicit directional formatting characters
	case r == 0x202A:
		return BidiLRE
	case r == 0x202B:
		return BidiRLE
	case r == 0x202C:
		return BidiPDF
	case r == 0x202D:
		return BidiLRO
	case r == 0x202E:
		return BidiRLO
	case r == 0x2066:
		return BidiLRI
	case r == 0x2067:
		return BidiRLI
	case r == 0x2068:
		return BidiFSI
	case r == 0x2069:
		return BidiPDI
	case r == 0x200E:
		return BidiL
	case r == 0x200F:
		return BidiR
	// Hebrew
	case r >= 0x0590 && r <= 0x05FF:
		if r >= 0x0591 && r <= 0x05C7 && r != 0x05BE && r != 0x05C0 && r != 0x05C3 && r != 0x05C6 {
			return BidiNSM
		}
		return BidiR
	// Syriac, Thaana, NKo, Samaritan, Mandaic
	case (r >= 0x0700 && r <= 0x074F) || (r >= 0x0750 && r <= 0x077F) ||
		(r >= 0x08A0 && r <= 0x08FF) || (r >= 0xFB50 && r <= 0xFDFF) ||
		(r >= 0xFE70 && r <= 0xFEFF) || (r >= 0x1EE00 && r <= 0x1EEFF):
		if r == 0xFD3E || r == 0xFD3F {
			return BidiON
		}
		return BidiAL
	case (r >= 0x0780 && r <= 0x07BF) || (r >= 0x07C0 && r <= 0x07FF) ||
		(r >= 0x0800 && r <= 0x085F) || (r >= 0xFB1D && r <= 0xFB4F):
		return BidiR
	// Emojis & Regional Indicators = ON
	case (r >= 0x1F1E6 && r <= 0x1FAFF) || (r >= 0x2600 && r <= 0x27BF):
		return BidiON
	// Combining Diacritical Marks & Tag characters
	case (r >= 0x0300 && r <= 0x036F) || (r >= 0xFE00 && r <= 0xFE0F) ||
		(r >= 0x200B && r <= 0x200D) || r == 0xFEFF || (r >= 0xE0000 && r <= 0xE007F):
		if r >= 0x0300 && r <= 0x036F {
			return BidiNSM
		}
		return BidiBN
	// General punctuation / box drawing / symbols
	case (r >= 0x2000 && r <= 0x206F) || (r >= 0x2500 && r <= 0x257F):
		if r >= 0x2000 && r <= 0x200A {
			return BidiWS
		}
		return BidiON
	default:
		return BidiL
	}
}

// LookupJoin returns the ArabicShaping Joining_Type for r.
func LookupJoin(r rune) JoinType {
	if r < 0 || r > utf8.MaxRune {
		return JoinU
	}
	if r >= 0x0600 && r <= 0x06FF {
		return JoinType((arabicFastTable[r-0x0600] >> 5) & 0x07)
	}
	// Arabic Supplement (0750..077F)
	if r >= 0x0750 && r <= 0x077F {
		switch r {
		case 0x0759, 0x075A, 0x075B, 0x076B, 0x076C, 0x0771, 0x0773, 0x0774, 0x0778, 0x0779:
			return JoinR
		default:
			return JoinD
		}
	}
	// Arabic Extended-B (0870..089F) & Arabic Extended-A (08A0..08FF)
	if r >= 0x0870 && r <= 0x08FF {
		switch {
		case (r >= 0x08D3 && r <= 0x08E1) || (r >= 0x08E3 && r <= 0x08FF) || (r >= 0x0898 && r <= 0x089F):
			return JoinT
		case r == 0x08AA || r == 0x08AB || r == 0x08AC || r == 0x08AE || r == 0x08B1 || r == 0x08B2 ||
			r == 0x08B9 || r == 0x088E:
			return JoinR
		case (r >= 0x08A0 && r <= 0x08C8) || (r >= 0x0889 && r <= 0x088D):
			return JoinD
		default:
			return JoinU
		}
	}
	// Combining marks are Transparent
	if (r >= 0x0300 && r <= 0x036F) || (r >= 0xFE00 && r <= 0xFE0F) || r == 0x200D {
		if r == 0x200D {
			return JoinC // ZWJ is Join_Causing
		}
		return JoinT
	}
	return JoinU
}

// LookupWidth returns the terminal display width (0, 1, or 2) for r.
func LookupWidth(r rune) int {
	if r < 0 || r > utf8.MaxRune {
		return 0
	}
	if r < 0x20 || (r >= 0x7F && r < 0xA0) {
		return 0
	}
	// Box Drawing U+2500..U+257F is always width 1 (C13)
	if r >= 0x2500 && r <= 0x257F {
		return 1
	}
	// U+FDFD (Bismillah) is width 1 in terminal cells
	if r == 0xFDFD {
		return 1
	}
	// U+06E5, U+06E6 (Arabic Small Waw/Yeh, Lm) = width 1
	if r == 0x06E5 || r == 0x06E6 {
		return 1
	}
	if LookupBidi(r) == BidiNSM || LookupBidi(r) == BidiBN {
		return 0
	}
	// Wide East Asian ranges
	if (r >= 0x1100 && r <= 0x115F) ||
		(r >= 0x2E80 && r <= 0xA4CF && r != 0x303F) ||
		(r >= 0xAC00 && r <= 0xD7A3) ||
		(r >= 0xF900 && r <= 0xFAFF) ||
		(r >= 0xFE10 && r <= 0xFE19) ||
		(r >= 0xFE30 && r <= 0xFE6F) ||
		(r >= 0xFF00 && r <= 0xFF60) ||
		(r >= 0xFFE0 && r <= 0xFFE6) ||
		(r >= 0x1F300 && r <= 0x1FAFF) ||
		(r >= 0x20000 && r <= 0x3FFFF) {
		return 2
	}
	return 1
}

// LookupMirror returns the Bidi_Mirrored glyph for r, if any.
func LookupMirror(r rune) (rune, bool) {
	switch r {
	case '(':
		return ')', true
	case ')':
		return '(', true
	case '[':
		return ']', true
	case ']':
		return '[', true
	case '{':
		return '}', true
	case '}':
		return '{', true
	case '<':
		return '>', true
	case '>':
		return '<', true
	case 0x00AB: // «
		return 0x00BB, true
	case 0x00BB: // »
		return 0x00AB, true
	case 0x2039: // ‹
		return 0x203A, true
	case 0x203A: // ›
		return 0x2039, true
	default:
		return 0, false
	}
}

// LookupBracket returns the Bidi_Paired_Bracket_Type and canonical paired bracket.
// Note: U+FD3E / U+FD3F are explicitly non-mirrored / BracketNone (B5).
func LookupBracket(r rune) (BracketType, rune) {
	switch r {
	case '(':
		return BracketOpen, ')'
	case ')':
		return BracketClose, '('
	case '[':
		return BracketOpen, ']'
	case ']':
		return BracketClose, '['
	case '{':
		return BracketOpen, '}'
	case '}':
		return BracketClose, '{'
	default:
		return BracketNone, 0
	}
}
