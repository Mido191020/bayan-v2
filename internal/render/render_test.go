package render

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unique"

	"github.com/Mido191020/bayan-v2/internal/grid"
)

func TestA11yZeroPresentationForms(t *testing.T) {
	g := grid.New(80, 24)
	st := unique.Make(grid.Style{})
	lk := unique.Make(grid.Hyperlink{})
	for _, r := range []rune{0x0633, 0x0644, 0x0627, 0x0645} {
		g.PutRune(r, 1, st, lk)
	}
	rnd := &Renderer{A11yMode: true}
	out := rnd.RenderGrid(g, nil)
	for _, r := range string(out) {
		if r >= 0xFE70 && r <= 0xFEFF {
			t.Fatalf("A11yMode emitted presentation form %U", r)
		}
	}
}

func TestSyncWatchdog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fired := false
		rnd := &Renderer{
			OnSyncEnd: func() { fired = true },
		}
		rnd.BeginSyncUpdate()
		if !rnd.IsSyncActive() {
			t.Fatal("expected syncActive to be true")
		}
		time.Sleep(SyncWatchdog + time.Millisecond)
		synctest.Wait()
		if !fired || rnd.IsSyncActive() {
			t.Fatal("expected Renderer.SyncWatchdog to fire and clear syncActive")
		}
	})
}

func TestRenderANSIFenceIsolatesArabic(t *testing.T) {
	g := grid.New(40, 4)
	st := unique.Make(grid.Style{})
	lk := unique.Make(grid.Hyperlink{})

	putLine := func(y int, s string) {
		g.CursorX = 0
		g.CursorY = y
		for _, r := range s {
			g.PutRune(r, 1, st, lk)
		}
	}
	putLine(0, "```go")
	putLine(1, "\u0645\u0631\u062d\u0628\u0627")
	putLine(2, "```")

	rnd := &Renderer{}
	out := string(rnd.RenderANSI(g, nil))
	if !strings.Contains(out, "\u0645\u0631\u062d\u0628\u0627") {
		t.Fatalf("expected unshaped LTR Arabic inside fence, got %q", out)
	}
}

func TestRenderANSIMidRowSGRAndOSC8Arabic(t *testing.T) {
	g := grid.New(40, 2)
	st1 := unique.Make(grid.Style{FG: (1 << 24) | 1})
	st2 := unique.Make(grid.Style{FG: (1 << 24) | 2})
	lk1 := unique.Make(grid.Hyperlink{})
	lk2 := unique.Make(grid.Hyperlink{URI: "https://example.com"})

	word1 := []rune{0x0645, 0x0631} // مر
	word2 := []rune{0x062d, 0x0628, 0x0627} // حبا
	for _, r := range word1 {
		g.PutRune(r, 1, st1, lk1)
	}
	for _, r := range word2 {
		g.PutRune(r, 1, st2, lk2)
	}

	rnd := &Renderer{}
	out := string(rnd.RenderANSI(g, nil))
	if !strings.Contains(out, "\x1b[0;31m") {
		t.Fatalf("expected first SGR 31 in output, got %q", out)
	}
	if !strings.Contains(out, "\x1b[0;32m") {
		t.Fatalf("expected mid-row SGR 32 in output, got %q", out)
	}
	if !strings.Contains(out, "\x1b]8;;https://example.com\x1b\\") {
		t.Fatalf("expected mid-row OSC 8 hyperlink in output, got %q", out)
	}
}
