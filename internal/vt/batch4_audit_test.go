package vt

import (
	"testing"

	"github.com/Mido191020/bayan-v2/internal/grid"
)

func TestAuditBatch4_VTParser(t *testing.T) {
	// E-1: 8-bit C1 ST (0x9C) terminates OSC cleanly
	g := grid.New(80, 24)
	p := NewParser(g)
	p.Feed([]byte("\x1b]0;title\x9cHELLO"))
	if got := string(g.RowRunes(0, nil)); got != "HELLO" {
		t.Fatalf("E-1 OSC 0x9C ST: got %q, want %q (state=%d)", got, "HELLO", p.state)
	}

	// E-2: ESC [ inside unterminated OSC aborts OSC cleanly
	g2 := grid.New(80, 24)
	p2 := NewParser(g2)
	p2.Feed([]byte("\x1b]0;title\x1b[?1049hALT"))
	if !g2.AltActive {
		t.Fatalf("E-2 OSC aborted by CSI: AltActive=false (state=%d)", p2.state)
	}

	// E-3: double-ESC + \ terminates OSC
	g3 := grid.New(80, 24)
	p3 := NewParser(g3)
	p3.Feed([]byte("\x1b]0;title\x1b\x1b\\AFTER"))
	if got := string(g3.RowRunes(0, nil)); got != "AFTER" {
		t.Fatalf("E-3 OSC ESC ESC \\: got %q, want %q (state=%d)", got, "AFTER", p3.state)
	}

	// E-4: ESC inside CSI aborts CSI cleanly (VT500 Anywhere rule)
	g4 := grid.New(80, 24)
	p4 := NewParser(g4)
	p4.Feed([]byte("\x1b[123\x1b[?1049h"))
	if !g4.AltActive {
		t.Fatalf("E-4 CSI aborted by ESC: AltActive=false (params=%v)", p4.params[:p4.paramCount])
	}
}

func TestReviewRound2_VTParser(t *testing.T) {
	// Complete Arabic UTF-8 before 8-bit C1 ST (0x9C) must terminate OSC cleanly
	g := grid.New(80, 24)
	p := NewParser(g)
	p.Feed([]byte("\x1b]0;مرحبا\x9cAFTER"))
	if got := string(g.RowRunes(0, nil)); got != "AFTER" {
		t.Fatalf("UTF-8 OSC 0x9C ST: got %q, want %q (state=%d)", got, "AFTER", p.state)
	}
	// ESC ESC [ enters CSI cleanly
	g2 := grid.New(80, 24)
	p2 := NewParser(g2)
	p2.Feed([]byte("\x1b\x1b[?1049h"))
	if !g2.AltActive {
		t.Fatalf("ESC ESC [?1049h: AltActive=false")
	}
	// ESC inside stateCharsetG0 enters ESC cleanly
	g3 := grid.New(80, 24)
	p3 := NewParser(g3)
	p3.Feed([]byte("\x1b(\x1b[31mHI"))
	if got := string(g3.RowRunes(0, nil)); got != "HI" {
		t.Fatalf("ESC ( ESC [31m: got %q, want %q", got, "HI")
	}
	// ESC ] ... ESC ESC c resets cleanly and renders AFTER
	g4 := grid.New(80, 24)
	p4 := NewParser(g4)
	p4.Feed([]byte("\x1b]0;title\x1b\x1bcAFTER"))
	if got := string(g4.RowRunes(0, nil)); got != "AFTER" {
		t.Fatalf("OSC ESC ESC c: got %q, want %q (state=%d)", got, "AFTER", p4.state)
	}
}
