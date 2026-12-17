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
	switch r {
	// Locked Resolution: U+FDFD = AL
	case 0xFDFD:
		return BidiAL
	// U+2028 Line Separator = WS (C05)
	case 0x2028:
		return BidiWS
	case 0x2029:
		return BidiB
	case 0x0085:
		return BidiB
	case 0x00A0, 0x202F:
		return BidiCS
	// Explicit directional formatting characters
	case 0x202A:
		return BidiLRE
	case 0x202B:
		return BidiRLE
	case 0x202C:
		return BidiPDF
	case 0x202D:
		return BidiLRO
	case 0x202E:
		return BidiRLO
	case 0x2066:
		return BidiLRI
	case 0x2067:
		return BidiRLI
	case 0x2068:
		return BidiFSI
	case 0x2069:
		return BidiPDI
	case 0x200E:
		return BidiL
	case 0x200F:
		return BidiR
	default:
		if r < 0 || r > 0x10FFFF {
			return BidiL
		}
		u := uint32(r)
		lo, hi := 0, len(bidiRanges)
		for lo < hi {
			mid := int(uint(lo+hi) >> 1)
			if bidiRanges[mid].end < u {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		if lo < len(bidiRanges) && u >= bidiRanges[lo].start && u <= bidiRanges[lo].end {
			return bidiRanges[lo].class
		}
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
		return extendedArabicJoin(r)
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

func extendedArabicJoin(r rune) JoinType {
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
	if bc := LookupBidi(r); bc == BidiNSM || bc == BidiBN || isZeroWidth(r) {
		return 0
	}
	if isWide(r) {
		return 2
	}
	return 1
}

// Wide East Asian and emoji ranges.
func isWide(r rune) bool {
	switch {
	case r >= 0x1100 && r <= 0x115F,
		r >= 0x2E80 && r <= 0xA4CF && r != 0x303F,
		r >= 0xAC00 && r <= 0xD7A3,
		r >= 0xF900 && r <= 0xFAFF,
		r >= 0xFE10 && r <= 0xFE19,
		r >= 0xFE30 && r <= 0xFE6F,
		r >= 0xFF00 && r <= 0xFF60,
		r >= 0xFFE0 && r <= 0xFFE6,
		r >= 0x1F300 && r <= 0x1FAFF,
		r >= 0x20000 && r <= 0x3FFFF:
		return true
	}
	return false
}

// LookupMirror returns the Bidi_Mirrored glyph for r, if any.
func LookupMirror(r rune) (rune, bool) {
	if r < 0 || r > 0x10FFFF {
		return 0, false
	}
	u := uint32(r)
	lo, hi := 0, len(mirrorTable)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if mirrorTable[mid].r < u {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(mirrorTable) && mirrorTable[lo].r == u {
		if m := mirrorTable[lo].m; m <= 0x10ffff {
			return rune(m), true
		}
	}
	return 0, false
}

// LookupBracket returns the Bidi_Paired_Bracket_Type and canonical paired bracket.
// Note: U+FD3E / U+FD3F are explicitly non-mirrored / BracketNone (B5).
func LookupBracket(r rune) (BracketType, rune) {
	if r < 0 || r > 0x10FFFF {
		return BracketNone, 0
	}
	u := uint32(r)
	lo, hi := 0, len(bracketTable)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if bracketTable[mid].r < u {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(bracketTable) && bracketTable[lo].r == u {
		if paired := bracketTable[lo].paired; paired <= 0x10ffff {
			return bracketTable[lo].btype, rune(paired)
		}
	}
	return BracketNone, 0
}

func isZeroWidth(r rune) bool {
	if r < 0 || r > 0x10FFFF {
		return false
	}
	u := uint32(r)
	lo, hi := 0, len(zeroWidthRanges)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if zeroWidthRanges[mid].end < u {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo < len(zeroWidthRanges) && u >= zeroWidthRanges[lo].start && u <= zeroWidthRanges[lo].end
}
