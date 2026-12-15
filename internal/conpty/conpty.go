package conpty

import "strings"

// QuoteCmdArg quotes a Windows command-line argument using 2N-backslash escaping.
func QuoteCmdArg(arg string) string {
	if arg == "" {
		return `""`
	}
	if !strings.ContainsAny(arg, " \t\n\v\"") {
		return arg
	}
	var b strings.Builder
	b.WriteByte('"')
	bs := 0
	for i := 0; i < len(arg); i++ {
		c := arg[i]
		if c == '\\' {
			bs++
			continue
		}
		if c == '"' {
			for j := 0; j < bs*2+1; j++ {
				b.WriteByte('\\')
			}
			b.WriteByte('"')
			bs = 0
			continue
		}
		for j := 0; j < bs; j++ {
			b.WriteByte('\\')
		}
		bs = 0
		b.WriteByte(c)
	}
	for j := 0; j < bs*2; j++ {
		b.WriteByte('\\')
	}
	b.WriteByte('"')
	return b.String()
}
