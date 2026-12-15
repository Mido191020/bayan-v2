package conpty

import "testing"

func TestQuoteCmdArg(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"", `""`},
		{"simple", "simple"},
		{"hello world", `"hello world"`},
		{`a"b`, `"a\"b"`},
		{`C:\path\`, `C:\path\`},
		{`C:\my path\`, `"C:\my path\\"`},
	}
	for _, tc := range cases {
		if got := QuoteCmdArg(tc.in); got != tc.want {
			t.Errorf("QuoteCmdArg(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
