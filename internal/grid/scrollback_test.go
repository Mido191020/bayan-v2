package grid

import (
	"testing"
	"unique"
)

func TestScrollbackEviction(t *testing.T) {
	g := New(2, 2)
	g.MaxScroll = 3
	for _, r := range "abcdefghi" {
		g.PutRune(r, 1, unique.Make(Style{}), unique.Make(Hyperlink{}))
		g.CarriageReturn()
		g.ScrollUp(1)
	}
	var got []rune
	for _, row := range g.Scrollback {
		got = append(got, row[0].Rune)
	}
	if string(got) != "ghi" || g.ScrollbackBytes != 3*2*24 {
		t.Fatalf("history %q, bytes %d", string(got), g.ScrollbackBytes)
	}
}
