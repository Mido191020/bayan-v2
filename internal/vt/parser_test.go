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
		got0 := string(g.RowRunes(0, nil))
		got1 := string(g.RowRunes(1, nil))
		if got0 != "Hello \u0633\u0644\u0627\u0645" {
			t.Fatalf("chunk %d row 0 = %q, want %q", c, got0, "Hello \u0633\u0644\u0627\u0645")
		}
		if got1 != "Line2" {
			t.Fatalf("chunk %d row 1 = %q, want %q", c, got1, "Line2")
		}
		if idx == 0 {
			baseline = []rune(got0)
		} else if got0 != string(baseline) {
			t.Fatalf("chunk %d mismatch: %q != %q", c, got0, string(baseline))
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

func TestParserTerminalWGBidiInterop(t *testing.T) {
	g := grid.New(80, 24)
	p := NewParser(g)

	// CSI 8 l -> ExplicitBidi = true (split 1-byte chunks)
	for _, b := range []byte("\x1b[8l") {
		p.Feed([]byte{b})
	}
	if !p.ExplicitBidi {
		t.Fatal("expected ExplicitBidi=true after CSI 8 l")
	}

	// CSI 8 h -> ExplicitBidi = false
	p.Feed([]byte("\x1b[8h"))
	if p.ExplicitBidi {
		t.Fatal("expected ExplicitBidi=false after CSI 8 h")
	}

	// CSI 1 SP k -> SCPDir = "ltr", CSI 2 SP k -> "rtl", CSI 0 SP k -> "auto"
	p.Feed([]byte("\x1b[1 k"))
	if p.SCPDir != "ltr" {
		t.Fatalf("expected SCPDir=ltr, got %q", p.SCPDir)
	}
	p.Feed([]byte("\x1b[2 k"))
	if p.SCPDir != "rtl" {
		t.Fatalf("expected SCPDir=rtl, got %q", p.SCPDir)
	}
	p.Feed([]byte("\x1b[0 k"))
	if p.SCPDir != "auto" {
		t.Fatalf("expected SCPDir=auto, got %q", p.SCPDir)
	}
}

func FuzzVTParser(f *testing.F) {
	f.Add([]byte("A\tB"))
	f.Add([]byte("A\x1b[10Gسلام"))
	f.Add([]byte("A\x1b[3X\tB"))
	f.Add([]byte("A\x1b[2K\tB"))
	f.Add([]byte("\x1b[1;1H\xd8\xb3\xd9\x84\xd8\xa7\xd9\x85"))
	f.Add([]byte("\x1b]8;;https://example.com\x07link\x1b]8;;\x07"))
	f.Fuzz(func(t *testing.T, data []byte) {
		g := grid.New(80, 24)
		p := NewParser(g)
		p.Feed(bytes.Clone(data))
		if g.CursorX < 0 || g.CursorX >= g.Cols || g.CursorY < 0 || g.CursorY >= g.Rows {
			t.Fatalf("cursor out of bounds: (%d,%d) in %dx%d", g.CursorX, g.CursorY, g.Cols, g.Rows)
		}
		for y := 0; y < g.Rows; y++ {
			_ = g.RowRunes(y, nil)
		}
	})
}
