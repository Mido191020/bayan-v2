package vt_test

import (
	"testing"

	"github.com/Mido191020/bayan-v2/internal/grid"
	"github.com/Mido191020/bayan-v2/internal/vt"
)

// Regression for Dog 15 Finding 3: entering and exiting the alternate screen
// must save and restore the primary screen's DECTCEM (?25l/?25h) cursor-hidden
// state, while keeping combined ?25;1049l teardown consistent.
func TestCursorHiddenSavedAcrossAltScreen(t *testing.T) {
	t.Run("primary-hidden-preserved-across-alt-screen", func(t *testing.T) {
		g := grid.New(40, 10)
		p := vt.NewParser(g)

		p.Feed([]byte("\x1b[?25l")) // hide cursor on primary screen
		if !p.CursorHidden {
			t.Fatal("expected CursorHidden=true after primary ?25l")
		}
		p.Feed([]byte("\x1b[?1049h")) // enter alt screen
		p.Feed([]byte("\x1b[?25h"))   // show cursor on alt screen
		if p.CursorHidden {
			t.Fatal("expected CursorHidden=false after alt ?25h")
		}
		p.Feed([]byte("\x1b[?1049l")) // exit alt screen -> restore primary state
		if !p.CursorHidden {
			t.Fatal("expected CursorHidden=true restored after exiting alt screen")
		}
	})

	t.Run("primary-visible-restored-after-alt-hides-cursor", func(t *testing.T) {
		g := grid.New(40, 10)
		p := vt.NewParser(g)

		p.Feed([]byte("\x1b[?1049h\x1b[?25l\x1b[?1049l"))
		if p.CursorHidden {
			t.Fatal("expected CursorHidden=false restored when primary cursor was visible")
		}
	})

	t.Run("combined-25-and-1049l-restores-primary-visible", func(t *testing.T) {
		g := grid.New(40, 10)
		p := vt.NewParser(g)

		p.Feed([]byte("\x1b[?1049h\x1b[?25;1049l"))
		if p.CursorHidden {
			t.Fatal("expected CursorHidden=false after combined ?25;1049l exiting alt screen")
		}
	})

	t.Run("nested-1049h-does-not-clobber-saved-primary-state", func(t *testing.T) {
		g := grid.New(40, 10)
		p := vt.NewParser(g)

		p.Feed([]byte("\x1b[?25l\x1b[?1049h\x1b[?25h\x1b[?1049h\x1b[?1049l"))
		if !p.CursorHidden {
			t.Fatal("expected CursorHidden=true preserved despite nested ?1049h")
		}
	})

	t.Run("spurious-1049l-on-primary-does-not-clobber-primary-state", func(t *testing.T) {
		g := grid.New(40, 10)
		p := vt.NewParser(g)

		p.Feed([]byte("\x1b[?25l\x1b[?1049l"))
		if !p.CursorHidden {
			t.Fatal("expected CursorHidden=true unaffected by spurious ?1049l on primary screen")
		}
	})
}
