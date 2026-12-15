package shaper

import (
	"github.com/Mido191020/bayan-v2/internal/ucd"
)

// Form represents the contextual Arabic shaping form.
type Form uint8

const (
	FormIsolated Form = iota
	FormInitial
	FormMedial
	FormFinal
)

// ShapedGlyph is 16 bytes (fieldalignment-clean).
type ShapedGlyph struct {
	Rune      rune
	SourceIdx uint32
	Form      Form
	Collapsed bool
	_         [6]byte
}

// Scratch holds reusable buffers for zero-alloc shaping.
type Scratch struct {
	Glyphs         []ShapedGlyph
	CollapsedCells int
}

type presForms [4]rune // Isolated, Initial, Medial, Final

var arabicForms = map[rune]presForms{
	0x0621: {0xFE80, 0xFE80, 0xFE80, 0xFE80}, // Hamza
	0x0622: {0xFE81, 0xFE81, 0xFE82, 0xFE82}, // Alef Madda
	0x0623: {0xFE83, 0xFE83, 0xFE84, 0xFE84}, // Alef Hamza Above
	0x0624: {0xFE85, 0xFE85, 0xFE86, 0xFE86}, // Waw Hamza
	0x0625: {0xFE87, 0xFE87, 0xFE88, 0xFE88}, // Alef Hamza Below
	0x0626: {0xFE89, 0xFE8B, 0xFE8C, 0xFE8A}, // Yeh Hamza
	0x0627: {0xFE8D, 0xFE8D, 0xFE8E, 0xFE8E}, // Alef
	0x0628: {0xFE8F, 0xFE91, 0xFE92, 0xFE90}, // Beh
	0x0629: {0xFE93, 0xFE93, 0xFE94, 0xFE94}, // Teh Marbuta
	0x062A: {0xFE95, 0xFE97, 0xFE98, 0xFE96}, // Teh
	0x062B: {0xFE99, 0xFE9B, 0xFE9C, 0xFE9A}, // Theh
	0x062C: {0xFE9D, 0xFE9F, 0xFEA0, 0xFE9E}, // Jeem
	0x062D: {0xFEA1, 0xFEA3, 0xFEA4, 0xFEA2}, // Hah
	0x062E: {0xFEA5, 0xFEA7, 0xFEA8, 0xFEA6}, // Khah
	0x062F: {0xFEA9, 0xFEA9, 0xFEAA, 0xFEAA}, // Dal
	0x0630: {0xFEAB, 0xFEAB, 0xFEAC, 0xFEAC}, // Thal
	0x0631: {0xFEAD, 0xFEAD, 0xFEAE, 0xFEAE}, // Reh
	0x0632: {0xFEAF, 0xFEAF, 0xFEB0, 0xFEB0}, // Zain
	0x0633: {0xFEB1, 0xFEB3, 0xFEB4, 0xFEB2}, // Seen
	0x0634: {0xFEB5, 0xFEB7, 0xFEB8, 0xFEB6}, // Sheen
	0x0635: {0xFEB9, 0xFEBB, 0xFEBC, 0xFEBA}, // Sad
	0x0636: {0xFEBD, 0xFEBF, 0xFEC0, 0xFEBE}, // Dad
	0x0637: {0xFEC1, 0xFEC3, 0xFEC4, 0xFEC2}, // Tah
	0x0638: {0xFEC5, 0xFEC7, 0xFEC8, 0xFEC6}, // Zah
	0x0639: {0xFEC9, 0xFECB, 0xFECC, 0xFECA}, // Ain
	0x063A: {0xFECD, 0xFECF, 0xFED0, 0xFECE}, // Ghain
	0x0641: {0xFED1, 0xFED3, 0xFED4, 0xFED2}, // Feh
	0x0642: {0xFED5, 0xFED7, 0xFED8, 0xFED6}, // Qaf
	0x0643: {0xFED9, 0xFEDB, 0xFEDC, 0xFEDA}, // Kaf
	0x0644: {0xFEDD, 0xFEDF, 0xFEE0, 0xFEDE}, // Lam
	0x0645: {0xFEE1, 0xFEE3, 0xFEE4, 0xFEE2}, // Meem
	0x0646: {0xFEE5, 0xFEE7, 0xFEE8, 0xFEE6}, // Noon
	0x0647: {0xFEE9, 0xFEEB, 0xFEEC, 0xFEEA}, // Heh
	0x0648: {0xFEED, 0xFEED, 0xFEEE, 0xFEEE}, // Waw
	0x0649: {0xFEEF, 0xFEEF, 0xFEF0, 0xFEF0}, // Alef Maksura
	0x064A: {0xFEF1, 0xFEF3, 0xFEF4, 0xFEF2}, // Yeh
	// Perso-Arabic Forms-A
	0x0679: {0xFB66, 0xFB68, 0xFB69, 0xFB67}, // Tteh
	0x067E: {0xFB56, 0xFB58, 0xFB59, 0xFB57}, // Peh
	0x0686: {0xFB7A, 0xFB7C, 0xFB7D, 0xFB7B}, // Tcheh
	0x0688: {0xFB88, 0xFB88, 0xFB89, 0xFB89}, // Ddal
	0x0691: {0xFB8C, 0xFB8C, 0xFB8D, 0xFB8D}, // Rreh
	0x0698: {0xFB8A, 0xFB8A, 0xFB8B, 0xFB8B}, // Jeh
	0x06A9: {0xFB8E, 0xFB90, 0xFB91, 0xFB8F}, // Keheh
	0x06AF: {0xFB92, 0xFB94, 0xFB95, 0xFB93}, // Gaf
	0x06BA: {0xFB9E, 0xFB9E, 0xFB9F, 0xFB9F}, // Noon Ghunna
	0x06BE: {0xFBAA, 0xFBAC, 0xFBAD, 0xFBAB}, // Heh Doachashmee
	0x06C0: {0xFBA4, 0xFBA4, 0xFBA5, 0xFBA5}, // Heh With Yeh Above
	0x06C1: {0xFBA6, 0xFBA8, 0xFBA9, 0xFBA7}, // Heh Goal
	0x06CC: {0xFBFC, 0xFBFE, 0xFBFF, 0xFBFD}, // Farsi Yeh
	0x06D2: {0xFBAE, 0xFBAE, 0xFBAF, 0xFBAF}, // Yeh Barree
}

var reverseForms = func() map[rune]rune {
	m := make(map[rune]rune, len(arabicForms)*4)
	for base, forms := range arabicForms {
		for _, pf := range forms {
			if _, exists := m[pf]; !exists {
				m[pf] = base
			}
		}
	}
	return m
}()

// Shape performs contextual Arabic shaping and Lam-Alef ligature collapse.
// Unmapped Extended Arabic runes (e.g. 0750-077F, 06CE, 06B5, 06AC, 1EE00) pass through unchanged.
func Shape(logical []rune, s *Scratch) []ShapedGlyph {
	s.Glyphs = s.Glyphs[:0]
	s.CollapsedCells = 0
	n := len(logical)
	if n == 0 {
		return nil
	}

	for i := 0; i < n; i++ {
		r := logical[i]
		// Lam + [Mn*] + Alef ligature
		if r == 0x0644 && i+1 < n {
			j := i + 1
			for j < n && ucd.LookupJoin(logical[j]) == ucd.JoinT {
				j++
			}
			if j < n {
				if lig, ok := lamAlefLigature(logical[j], joinsPrev(logical, i)); ok {
					s.Glyphs = append(s.Glyphs, ShapedGlyph{
						Rune:      lig,
						SourceIdx: uint32(i),
						Form:      FormIsolated,
						Collapsed: true,
					})
					// Preserve all intervening [Mn*] marks (S1: zero data loss)
					for k := i + 1; k < j; k++ {
						s.Glyphs = append(s.Glyphs, ShapedGlyph{
							Rune:      logical[k],
							SourceIdx: uint32(k),
							Form:      FormIsolated,
						})
					}
					s.CollapsedCells++
					i = j
					continue
				}
			}
		}

		forms, ok := arabicForms[r]
		if !ok {
			s.Glyphs = append(s.Glyphs, ShapedGlyph{
				Rune:      r,
				SourceIdx: uint32(i),
				Form:      FormIsolated,
			})
			continue
		}

		prevJoins := joinsPrev(logical, i)
		nextJoins := joinsNext(logical, i)
		jt := ucd.LookupJoin(r)

		var f Form
		switch {
		case jt == ucd.JoinR:
			if prevJoins {
				f = FormFinal
			} else {
				f = FormIsolated
			}
		case jt == ucd.JoinD:
			switch {
			case prevJoins && nextJoins:
				f = FormMedial
			case prevJoins:
				f = FormFinal
			case nextJoins:
				f = FormInitial
			default:
				f = FormIsolated
			}
		default:
			f = FormIsolated
		}

		s.Glyphs = append(s.Glyphs, ShapedGlyph{
			Rune:      forms[f],
			SourceIdx: uint32(i),
			Form:      f,
		})
	}
	return s.Glyphs
}

func lamAlefLigature(alef rune, prevJoins bool) (rune, bool) {
	switch alef {
	case 0x0622:
		if prevJoins {
			return 0xFEF6, true
		}
		return 0xFEF5, true
	case 0x0623:
		if prevJoins {
			return 0xFEF8, true
		}
		return 0xFEF7, true
	case 0x0625:
		if prevJoins {
			return 0xFEFA, true
		}
		return 0xFEF9, true
	case 0x0627:
		if prevJoins {
			return 0xFEFC, true
		}
		return 0xFEFB, true
	default:
		return 0, false
	}
}

func joinsPrev(runes []rune, idx int) bool {
	for i := idx - 1; i >= 0; i-- {
		jt := ucd.LookupJoin(runes[i])
		if jt == ucd.JoinT {
			continue
		}
		return jt == ucd.JoinD || jt == ucd.JoinC || jt == ucd.JoinL
	}
	return false
}

func joinsNext(runes []rune, idx int) bool {
	for i := idx + 1; i < len(runes); i++ {
		jt := ucd.LookupJoin(runes[i])
		if jt == ucd.JoinT {
			continue
		}
		return jt == ucd.JoinD || jt == ucd.JoinC || jt == ucd.JoinR
	}
	return false
}

// UnshapePresentationForms maps Arabic Presentation Forms-B back to base codepoints.
func UnshapePresentationForms(in []rune, out []rune) []rune {
	out = out[:0]
	for _, r := range in {
		switch r {
		case 0xFEFB, 0xFEFC:
			out = append(out, 0x0644, 0x0627)
		case 0xFEF7, 0xFEF8:
			out = append(out, 0x0644, 0x0623)
		case 0xFEF9, 0xFEFA:
			out = append(out, 0x0644, 0x0625)
		case 0xFEF5, 0xFEF6:
			out = append(out, 0x0644, 0x0622)
		default:
			if base, ok := reverseForms[r]; ok {
				out = append(out, base)
			} else {
				out = append(out, r)
			}
		}
	}
	return out
}

// NormalizeForSearch strips diacritics and normalizes Alef/Teh Marbuta for search.
func NormalizeForSearch(in []rune, out []rune) []rune {
	out = out[:0]
	for _, r := range in {
		if ucd.LookupJoin(r) == ucd.JoinT {
			continue
		}
		switch r {
		case 0x0622, 0x0623, 0x0625:
			out = append(out, 0x0627)
		case 0x0629:
			out = append(out, 0x0647)
		case 0x0649:
			out = append(out, 0x064A)
		default:
			out = append(out, r)
		}
	}
	return out
}
