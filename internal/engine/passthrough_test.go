package engine

import (
	"strings"
	"testing"
)

func TestQueryBoundaries(t *testing.T) {
	for name, q := range map[string]string{
		"osc":         "\x1b]052;c;?\a",
		"csi":         "\x1b[0021t",
		"longOSC":     "\x1b]52;" + strings.Repeat("c", 5000) + ";?\a",
		"longST":      "\x1b]52;" + strings.Repeat("c", 5000) + ";?\x1b\\",
		"longCSI":     "\x1b[" + strings.Repeat("0", 300) + "21t",
		"invalidUTF8": "\xf4\x9d52;c;?\x9c",
		"embedded":    "\x1b]52;c;\x1b[21t\a",
		"rawOSC":      "\x9d52;c;?\x9c",
		"rawCSI":      "\x9b21t",
	} {
		input := []byte("ЛНМ" + q + "ok")
		for _, step := range []int{1, len(input)} {
			var s PassthroughSanitizer
			var out []byte
			for i := 0; i < len(input); i += step {
				out = append(out, s.Sanitize(input[i:i+step])...)
			}
			want := "ЛНМok"
			if name == "invalidUTF8" {
				want = "ЛНМ\xf4ok"
			}
			if string(out) != want {
				t.Errorf("%s step %d leaked or lost bytes: %.25q", name, step, out)
			}
		}
	}
}

func FuzzPassthroughChunks(f *testing.F) {
	f.Add("ЛНМ\x1b]052;c;?\a")
	f.Add("\x1b]52;c;SGVsbG8=\x1b\\")
	f.Fuzz(func(t *testing.T, input string) {
		var whole, split PassthroughSanitizer
		data := []byte(input)
		want := whole.Sanitize(data)
		var got []byte
		for i := range data {
			got = append(got, split.Sanitize(data[i:i+1])...)
		}
		if string(got) != string(want) {
			t.Fatal("chunk-dependent output")
		}
	})
}
