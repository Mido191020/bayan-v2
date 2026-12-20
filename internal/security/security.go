package security

import (
	"slices"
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
	// Store closing controls in opening order, bounded by UAX #9 max_depth.
	stack := make([]rune, 0, 125)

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
		case 0x202A, 0x202B, 0x202D, 0x202E, 0x2066, 0x2067, 0x2068:
			if len(stack) == cap(stack) {
				continue
			}
			closer := rune(0x202C)
			if r >= 0x2066 {
				closer = 0x2069
			}
			stack = append(stack, closer)
		case 0x202C:
			if !slices.Contains(stack, r) {
				continue
			}
			// An isolate prevents PDF from closing an outer embedding.
			if stack[len(stack)-1] == r {
				stack = stack[:len(stack)-1]
			}
		case 0x2069:
			// X6a closes embeddings inside the matching isolate only.
			i := len(stack) - 1
			for i >= 0 && stack[i] != r {
				i--
			}
			if i < 0 {
				continue
			}
			stack = stack[:i]
		}
		out = append(out, r)
	}
	for i := len(stack) - 1; i >= 0; i-- {
		out = append(out, stack[i])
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
		if uri[i] <= 0x20 || uri[i] == '\\' || uri[i] > 0x7E {
			return false
		}
	}
	scheme, rest, ok := strings.Cut(uri, ":")
	if !ok {
		return false
	}
	switch strings.ToLower(scheme) {
	case "https", "http":
		return len(rest) > 2 && strings.HasPrefix(rest, "//")
	case "mailto":
		return rest != ""
	case "file":
		authority, path, found := strings.Cut(strings.TrimPrefix(rest, "//"), "/")
		return strings.HasPrefix(rest, "//") && found && (authority == "" || strings.EqualFold(authority, "localhost")) && !strings.HasPrefix(path, "/")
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
