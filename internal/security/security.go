package security

import (
	"strings"

	"github.com/Mido191020/bayan-v2/internal/ucd"
)

// MaxCombining is the locked cap on consecutive combining marks per base character.
const MaxCombining = 16

// SanitizeRunes strips Unicode Tag characters (U+E0000..E007F),
// caps combining marks at MaxCombining (16), and closes unbalanced
// BiDi overrides/isolates at EOL (CVE-2021-42574).
func SanitizeRunes(in []rune, out []rune) []rune {
	out = out[:0]
	combCount := 0
	openOverrides := 0
	openIsolates := 0

	for _, r := range in {
		if r >= 0xE0000 && r <= 0xE007F {
			continue
		}
		if ucd.LookupBidi(r) == ucd.BidiNSM {
			combCount++
			if combCount > MaxCombining {
				continue
			}
		} else {
			combCount = 0
		}

		switch r {
		case 0x202A, 0x202B, 0x202D, 0x202E:
			openOverrides++
		case 0x202C:
			if openOverrides == 0 {
				continue
			}
			openOverrides--
		case 0x2066, 0x2067, 0x2068:
			openIsolates++
		case 0x2069:
			if openIsolates == 0 {
				continue
			}
			openIsolates--
		}
		out = append(out, r)
	}

	for openOverrides > 0 {
		out = append(out, 0x202C) // PDF
		openOverrides--
	}
	for openIsolates > 0 {
		out = append(out, 0x2069) // PDI
		openIsolates--
	}
	return out
}

// SanitizeControlRunes strips C0/C1 control runes (except \t, \n, \r).
func SanitizeControlRunes(in []rune, out []rune) []rune {
	out = out[:0]
	for _, r := range in {
		if (r < 0x20 && r != '\t' && r != '\n' && r != '\r') || (r >= 0x7F && r <= 0x9F) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// ValidateOSC8URI validates an OSC 8 hyperlink URI.
func ValidateOSC8URI(uri string) bool {
	if uri == "" {
		return true // empty URI closes hyperlink
	}
	if len(uri) > 2083 {
		return false
	}
	for i := 0; i < len(uri); i++ {
		if uri[i] <= 0x20 || uri[i] > 0x7E {
			return false
		}
	}
	for _, prefix := range []string{"https://", "http://", "file://", "mailto:"} {
		if after, ok := strings.CutPrefix(uri, prefix); ok {
			return after != ""
		}
	}
	return false
}

// ValidateOSC8ID rejects bytes that could delimit parameters or inject controls.
func ValidateOSC8ID(id string) bool {
	if len(id) >= 250 {
		return false
	}
	for i := range len(id) {
		if id[i] < 0x20 || id[i] > 0x7e || id[i] == ';' || id[i] == ':' {
			return false
		}
	}
	return true
}
