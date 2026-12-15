package vt

import (
	"bytes"
	"testing"

	"github.com/Mido191020/bayan-v2/internal/grid"
)

func TestChunkInvariance(t *testing.T) {
	payload := []byte("\x1b[1;1HHello \xd8\xb3\xd9\x84\xd8\xa7\xd9\x85\r\nLine2")
	chunks := []int{1, 7, 64, 4096}
	var baseline []rune
	for idx, c := range chunks {
		g := grid.New(80, 24)
		p := NewParser(g)
		for i := 0; i < len(payload); i += c {
			end := i + c
			if end > len(payload) {
				end = len(payload)
			}
			p.Feed(payload[i:end])
		}
		got := g.RowRunes(0, nil)
		if idx == 0 {
			baseline = got
		} else if string(got) != string(baseline) {
			t.Fatalf("chunk %d mismatch: %q != %q", c, string(got), string(baseline))
		}
	}
}

func TestVTC1ALM(t *testing.T) {
	// 0xD8 0x9C is UTF-8 for U+061C (ALM); must NOT trigger C1 ST (0x9C)
	g := grid.New(80, 24)
	p := NewParser(g)
	p.Feed([]byte("A\xd8\x9cB"))
	got := g.RowRunes(0, nil)
	if len(got) != 3 || got[1] != 0x061C {
		t.Fatalf("expected U+061C at index 1, got %+v", got)
	}
}

func FuzzVTParser(f *testing.F) {
	f.Add([]byte("\x1b[1;1H\xd8\xb3\xd9\x84\xd8\xa7\xd9\x85"))
	f.Add([]byte("\x1b]8;;https://example.com\x07link\x1b]8;;\x07"))
	f.Fuzz(func(t *testing.T, data []byte) {
		g := grid.New(80, 24)
		p := NewParser(g)
		p.Feed(bytes.Clone(data))
	})
}
