package grid

import (
	"fmt"
	"strings"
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

func TestScrollbackHyperlinkBudget(t *testing.T) {
	g := New(80, 2)
	st := unique.Make(Style{})
	pad := strings.Repeat("a", 1900)
	// Fill 40 rows with distinct long OSC 8 links (each row exceeds MaxScrollbackLineBytes if uncapped).
	for r := range 40 {
		for c := range 80 {
			lk := unique.Make(Hyperlink{
				URI: fmt.Sprintf("https://e.co/%d/%d/%s", r, c, pad),
				ID:  fmt.Sprintf("id-%d-%d", r, c),
			})
			g.PutRune('X', 1, st, lk)
		}
		g.CarriageReturn()
		g.ScrollUp(1)
	}

	if g.ScrollbackBytes > MaxScrollbackBytes {
		t.Fatalf("ScrollbackBytes=%d exceeds MaxScrollbackBytes=%d", g.ScrollbackBytes, MaxScrollbackBytes)
	}
	distinct := map[unique.Handle[Hyperlink]]Hyperlink{}
	for _, row := range g.Scrollback {
		for _, cell := range row {
			lk := cell.Link.Value() // must never panic on cleared links
			if lk.URI != "" || lk.ID != "" {
				distinct[cell.Link] = lk
			}
		}
	}
	retainedBytes := 0
	for _, lk := range distinct {
		retainedBytes += len(lk.URI) + len(lk.ID)
	}
	if retainedBytes > g.ScrollbackBytes {
		t.Fatalf("retained link bytes %d exceed accounted ScrollbackBytes %d", retainedBytes, g.ScrollbackBytes)
	}
	if len(g.Scrollback) > 0 && g.ScrollbackBytes/len(g.Scrollback) > MaxScrollbackLineBytes {
		t.Fatalf("average row bytes %d exceed MaxScrollbackLineBytes %d", g.ScrollbackBytes/len(g.Scrollback), MaxScrollbackLineBytes)
	}
	g.EraseInDisplay(3)
	if g.ScrollbackBytes != 0 || len(g.scrollLinkBytes) != 0 {
		t.Fatalf("EraseInDisplay(3) left ScrollbackBytes=%d len(scrollLinkBytes)=%d", g.ScrollbackBytes, len(g.scrollLinkBytes))
	}
}

func TestScrollbackMaxScrollZero(t *testing.T) {
	g := New(10, 4)
	g.MaxScroll = 0
	g.ScrollUp(1)
	g.ScrollUp(1)
	if len(g.Scrollback) != 0 || g.ScrollbackBytes != 0 {
		t.Fatalf("MaxScroll=0 retained %d row(s), ScrollbackBytes=%d", len(g.Scrollback), g.ScrollbackBytes)
	}
}

func TestScrollbackClearZeroesBackingArray(t *testing.T) {
	g := New(10, 4)
	g.ScrollUp(1)
	g.ScrollUp(1)
	g.EraseInDisplay(3)
	for i, row := range g.Scrollback[:cap(g.Scrollback)] {
		if row != nil {
			t.Fatalf("EraseInDisplay(3) left non-nil Scrollback[%d] backing reference", i)
		}
	}
	g.ScrollUp(1)
	g.Reset()
	for i, row := range g.Scrollback[:cap(g.Scrollback)] {
		if row != nil {
			t.Fatalf("Reset() left non-nil Scrollback[%d] backing reference", i)
		}
	}
}
