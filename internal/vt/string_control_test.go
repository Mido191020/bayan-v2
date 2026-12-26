package vt_test

import (
	"bytes"
	"testing"

	"github.com/Mido191020/bayan-v2/internal/grid"
	"github.com/Mido191020/bayan-v2/internal/vt"
)

// Regression for r1829 (ECMA-48 / VT500): BEL (0x07) terminates OSC only,
// never DCS (ESC P), APC (ESC _), PM (ESC ^), or SOS (ESC X).
func TestStringControlBELDoesNotLeakPayload(t *testing.T) {
	cases := []struct {
		name string
		seq  string
	}{
		{"DCS", "\x1bPqdata\x07LEAK\x1b\\OK"},
		{"APC", "\x1b_Gfoo\x07LEAK\x1b\\OK"},
		{"PM", "\x1b^data\x07LEAK\x1b\\OK"},
		{"SOS", "\x1bXdata\x07LEAK\x1b\\OK"},
		{"DCS-multi-BEL", "\x1bPfoo\x07\x07bar\x07LEAK\x1b\\OK"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Full chunk
			g := grid.New(24, 2)
			p := vt.NewParser(g)
			p.Feed([]byte(tc.seq))
			if got := string(g.RowRunes(0, nil)); got != "OK" {
				t.Errorf("full chunk: BEL inside %s leaked payload: got %q, want %q", tc.name, got, "OK")
			}

			// 1-byte chunk boundary invariance
			g1 := grid.New(24, 2)
			p1 := vt.NewParser(g1)
			for i := 0; i < len(tc.seq); i++ {
				p1.Feed([]byte{tc.seq[i]})
			}
			if got := string(g1.RowRunes(0, nil)); got != "OK" {
				t.Errorf("1-byte chunk: BEL inside %s leaked payload: got %q, want %q", tc.name, got, "OK")
			}
		})
	}
}

func TestStringControlTerminatorsAndUTF8Safety(t *testing.T) {
	t.Run("OSC-BEL-control", func(t *testing.T) {
		g := grid.New(24, 2)
		p := vt.NewParser(g)
		p.Feed([]byte("\x1b]0;title\x07OK"))
		if got := string(g.RowRunes(0, nil)); got != "OK" {
			t.Errorf("OSC BEL control failed: got %q, want %q", got, "OK")
		}
	})

	t.Run("OSC8-BEL-control", func(t *testing.T) {
		g := grid.New(24, 2)
		p := vt.NewParser(g)
		p.Feed([]byte("\x1b]8;;https://example.com\x07LINK\x1b]8;;\x07"))
		if got := string(g.RowRunes(0, nil)); got != "LINK" {
			t.Errorf("OSC 8 BEL control failed: got %q, want %q", got, "LINK")
		}
	})

	t.Run("DCS-UTF8-0x9C-continuation-does-not-terminate", func(t *testing.T) {
		// U+061C (ALM) is UTF-8 0xD8 0x9C; 0x9C is a continuation byte, NOT C1 ST.
		seq := "\x1bPprefix\xd8\x9cLEAK\x1b\\OK"
		g := grid.New(24, 2)
		p := vt.NewParser(g)
		p.Feed([]byte(seq))
		if got := string(g.RowRunes(0, nil)); got != "OK" {
			t.Errorf("UTF-8 0x9C continuation terminated DCS prematurely: got %q, want %q", got, "OK")
		}
	})

	t.Run("DCS-C1-ST-after-Arabic-terminates-cleanly", func(t *testing.T) {
		seq := "\x1bPمرحبا\x9cOK"
		g := grid.New(24, 2)
		p := vt.NewParser(g)
		p.Feed([]byte(seq))
		if got := string(g.RowRunes(0, nil)); got != "OK" {
			t.Errorf("C1 ST after Arabic failed to terminate DCS: got %q, want %q", got, "OK")
		}
	})

	t.Run("DCS-CAN-and-SUB-abort", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			seq  string
		}{
			{"CAN", "\x1bPfoo\x07bar\x18OK"},
			{"SUB", "\x1b_foo\x07bar\x1aOK"},
		} {
			g := grid.New(24, 2)
			p := vt.NewParser(g)
			p.Feed([]byte(tc.seq))
			if got := string(g.RowRunes(0, nil)); got != "OK" {
				t.Errorf("%s abort failed: got %q, want %q", tc.name, got, "OK")
			}
		}
	})

	t.Run("DCS-MaxStringBytes-bounded", func(t *testing.T) {
		g := grid.New(24, 2)
		p := vt.NewParser(g)
		var buf bytes.Buffer
		buf.WriteString("\x1bP")
		buf.Write(bytes.Repeat([]byte("A\x07"), 1024))
		buf.WriteString("\x1b\\OK")
		p.Feed(buf.Bytes())
		if got := string(g.RowRunes(0, nil)); got != "OK" {
			t.Errorf("large DCS with BELs leaked: got %q, want %q", got, "OK")
		}
	})
}
