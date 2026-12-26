package vt_test

import (
	"testing"
	"unique"

	"github.com/Mido191020/bayan-v2/internal/grid"
	"github.com/Mido191020/bayan-v2/internal/vt"
)

func styleAt(g *grid.Grid, idx int) grid.Style {
	var zero unique.Handle[grid.Style]
	if g.Cells[idx].Style == zero {
		return grid.Style{}
	}
	return g.Cells[idx].Style.Value()
}

// Regression for r1351: ECMA-48 / ITU T.416 ':' sub-parameters in CSI SGR
// must not concatenate digits or bleed sub-parameters into unrelated SGR codes.
func TestColonSGRSubparameters(t *testing.T) {
	feed := func(seq string) grid.Style {
		g := grid.New(8, 2)
		vt.NewParser(g).Feed([]byte(seq + "X"))
		return styleAt(g, 0)
	}

	if st := feed("\x1b[38:2::255:0:0m"); st.FG != 0x03FF0000 {
		t.Errorf("SGR 38:2::255:0:0 => FG=%#08x, want %#08x", st.FG, uint32(0x03FF0000))
	}
	if st := feed("\x1b[38:2:255:0:0m"); st.FG != 0x03FF0000 {
		t.Errorf("SGR 38:2:255:0:0 => FG=%#08x, want %#08x", st.FG, uint32(0x03FF0000))
	}
	if st := feed("\x1b[38:5:196m"); st.FG != 0x02000000|196 {
		t.Errorf("SGR 38:5:196 => FG=%#08x, want %#08x", st.FG, uint32(0x02000000|196))
	}
	if st := feed("\x1b[48:2::10:20:30m"); st.BG != 0x030A141E {
		t.Errorf("SGR 48:2::10:20:30 => BG=%#08x, want %#08x", st.BG, uint32(0x030A141E))
	}

	// 4:3 = curly underline: must set underline bit, NOT italic (3) or yellow BG (43).
	st := feed("\x1b[4:3m")
	if st.BG != 0 {
		t.Errorf("SGR 4:3 mutated BG=%#08x, want 0", st.BG)
	}
	if st.Attrs&(1<<2) != 0 {
		t.Errorf("SGR 4:3 leaked italic attr: attrs=%#x", st.Attrs)
	}
	if st.Attrs&(1<<3) == 0 {
		t.Errorf("SGR 4:3 did not set underline attr: attrs=%#x", st.Attrs)
	}

	// 4:0 = underline off: must NOT reset FG (as SGR 0 would) or set black BG (40).
	st = feed("\x1b[31;4:3;4:0m")
	if st.FG != 0x01000001 {
		t.Errorf("SGR 4:0 clobbered FG=%#08x, want %#08x", st.FG, uint32(0x01000001))
	}
	if st.BG != 0 {
		t.Errorf("SGR 4:0 mutated BG=%#08x, want 0", st.BG)
	}
	if st.Attrs&(1<<3) != 0 {
		t.Errorf("SGR 4:0 failed to clear underline attr: attrs=%#x", st.Attrs)
	}

	// Controls: standard semicolon forms must remain unchanged.
	if st := feed("\x1b[38;2;255;0;0m"); st.FG != 0x03FF0000 {
		t.Errorf("control SGR 38;2;255;0;0 => FG=%#08x, want %#08x", st.FG, uint32(0x03FF0000))
	}
	if st := feed("\x1b[43m"); st.BG != 0x01000003 {
		t.Errorf("control SGR 43 => BG=%#08x, want %#08x", st.BG, uint32(0x01000003))
	}

	// Adversarial bounded overflow: huge sub-params must not panic.
	_ = feed("\x1b[4:3:999999999:1:2:3:4:5:6:7:8:9:10:11:12:13:14:15:16:17m")
}

// Regression for r1007: Background Color Erase (BCE) on EL/ED and CSI n X (ECH).
func TestBackgroundColorEraseAndECH(t *testing.T) {
	t.Run("BCE-EL", func(t *testing.T) {
		g := grid.New(8, 3)
		vt.NewParser(g).Feed([]byte("\x1b[32;41m\x1b[2K"))
		st := styleAt(g, 6)
		if st.BG != 0x01000001 {
			t.Errorf("BCE EL: cell(6,0) BG=%#08x, want %#08x", st.BG, uint32(0x01000001))
		}
		if st.FG != 0 {
			t.Errorf("BCE EL leaked FG=%#08x onto blank cell, want 0", st.FG)
		}
	})

	t.Run("BCE-ED", func(t *testing.T) {
		g := grid.New(8, 3)
		vt.NewParser(g).Feed([]byte("\x1b[44m\x1b[2J"))
		st := styleAt(g, 8+5)
		if st.BG != 0x01000004 {
			t.Errorf("BCE ED: cell(5,1) BG=%#08x, want %#08x", st.BG, uint32(0x01000004))
		}
	})

	t.Run("ECH-erases-in-place-with-BCE", func(t *testing.T) {
		g := grid.New(10, 2)
		vt.NewParser(g).Feed([]byte("ABCDE\x1b[1G\x1b[42m\x1b[2X"))
		if g.CursorX != 0 {
			t.Errorf("ECH moved cursor: CursorX=%d, want 0", g.CursorX)
		}
		var row string
		for x := 0; x < 5; x++ {
			if g.Cells[x].Rune == 0 {
				row += " "
			} else {
				row += string(g.Cells[x].Rune)
			}
		}
		if row != "  CDE" {
			t.Errorf("ECH CSI 2X: row=%q, want %q", row, "  CDE")
		}
		if gotBG := styleAt(g, 1).BG; gotBG != 0x01000002 {
			t.Errorf("ECH BCE cell(1,0) BG=%#08x, want %#08x", gotBG, uint32(0x01000002))
		}
	})

	t.Run("ECH-huge-count-clamped", func(t *testing.T) {
		g := grid.New(8, 2)
		vt.NewParser(g).Feed([]byte("ABCDEFGH\x1b[3G\x1b[999999X"))
		if got := string(g.RowRunes(0, nil)); got != "AB" {
			t.Errorf("ECH huge count: row=%q, want %q", got, "AB")
		}
	})
}

// Regression for r1535: IRM (CSI 4 h insert mode / CSI 4 l replace mode).
func TestInsertReplaceMode(t *testing.T) {
	t.Run("IRM-col1-shifts-right", func(t *testing.T) {
		g := grid.New(10, 2)
		vt.NewParser(g).Feed([]byte("ABCD\x1b[1G\x1b[4hX"))
		if got := string(g.RowRunes(0, nil)); got != "XABCD" {
			t.Errorf("IRM col 1: row=%q, want %q", got, "XABCD")
		}
	})

	t.Run("IRM-col2-shifts-right", func(t *testing.T) {
		g := grid.New(10, 2)
		vt.NewParser(g).Feed([]byte("ABCD\x1b[2G\x1b[4hX"))
		if got := string(g.RowRunes(0, nil)); got != "AXBCD" {
			t.Errorf("IRM col 2: row=%q, want %q", got, "AXBCD")
		}
	})

	t.Run("IRM-overflow-drops-at-right-edge", func(t *testing.T) {
		g := grid.New(5, 2)
		vt.NewParser(g).Feed([]byte("ABCDE\x1b[2G\x1b[4hX"))
		if got := string(g.RowRunes(0, nil)); got != "AXBCD" {
			t.Errorf("IRM overflow: row=%q, want %q", got, "AXBCD")
		}
	})

	t.Run("IRM-reset-CSI-4l-restores-replace", func(t *testing.T) {
		g := grid.New(10, 2)
		vt.NewParser(g).Feed([]byte("ABCD\x1b[2G\x1b[4hX\x1b[4lY"))
		if got := string(g.RowRunes(0, nil)); got != "AXYC" && got != "AXYCD" {
			t.Errorf("IRM reset replace: row=%q, want %q", got, "AXYCD")
		}
		if got := string(g.RowRunes(0, nil)); got != "AXYCD" {
			t.Errorf("IRM reset replace: row=%q, want %q", got, "AXYCD")
		}
	})

	t.Run("IRM-wide-char-shift-no-orphan", func(t *testing.T) {
		g := grid.New(6, 2)
		vt.NewParser(g).Feed([]byte("ABCD\x1b[2G\x1b[4h中"))
		if got := string(g.RowRunes(0, nil)); got != "A中BCD" {
			t.Errorf("IRM wide insert: row=%q, want %q", got, "A中BCD")
		}
	})
}
