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
	out := string(rnd.RenderGrid(g, nil))
	if !strings.Contains(out, "\u0633\u0644\u0627\u0645") {
		t.Fatalf("A11yMode output missing logical Arabic text: %q", out)
	}
	for _, r := range out {
		if (r >= 0xFB50 && r <= 0xFDFF) || (r >= 0xFE70 && r <= 0xFEFF) {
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

	word1 := []rune{0x0645, 0x0631}         // مر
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
	openSeq := "\x1b]8;;https://example.com\x1b\\"
	closeSeq := "\x1b]8;;\x1b\\"
	openIdx := strings.Index(out, openSeq)
	if openIdx < 0 {
		t.Fatalf("expected mid-row OSC 8 hyperlink in output, got %q", out)
	}
	if !strings.Contains(out[openIdx+len(openSeq):], closeSeq) {
		t.Fatalf("expected OSC 8 closing sequence %q after opening link in output, got %q", closeSeq, out)
	}
}

func TestRenderANSIControlSanitization(t *testing.T) {
	g := grid.New(40, 2)
	st := unique.Make(grid.Style{})
	lk := unique.Make(grid.Hyperlink{})

	// Put raw C0/C1 controls and unbalanced RLO (U+202E) into the grid
	for _, r := range []rune{'A', 0x07, 0x1B, 0x9B, 0x202E, 'B', 'C'} {
		g.PutRune(r, 1, st, lk)
	}

	rnd := &Renderer{}
	out := string(rnd.RenderANSI(g, nil))
	// Strip the leading cursor-position prefix and SGR/OSC8 wrappers
	body := strings.TrimPrefix(out, "\x1b[1;1H\x1b[0K")
	if strings.ContainsRune(body, 0x07) || strings.ContainsRune(body, 0x9B) {
		t.Fatalf("raw C0/C1 control leaked in RenderANSI body: %q", body)
	}
	if strings.ContainsRune(body, 0x202E) {
		t.Fatalf("unbalanced RLO leaked in RenderANSI body: %q", body)
	}
	// Strip valid SGR/OSC8 framing and verify the raw 0x1B between A and B/C was stripped
	clean := strings.NewReplacer("\x1b[0m", "", "\x1b]8;;\x1b\\", "").Replace(body)
	if strings.ContainsRune(clean, 0x1B) {
		t.Fatalf("raw ESC leaked in RenderANSI content: %q", clean)
	}
	if clean != "ACB" {
		t.Fatalf("expected sanitized content %q, got %q", "ACB", clean)
	}
}

func TestRenderANSINoColor(t *testing.T) {
	g := grid.New(40, 2)
	st := unique.Make(grid.Style{FG: (1 << 24) | 1})
	lk := unique.Make(grid.Hyperlink{})
	for _, r := range "hello" {
		g.PutRune(r, 1, st, lk)
	}
	rnd := &Renderer{NoColor: true}
	out := string(rnd.RenderANSI(g, nil))
	if !strings.Contains(out, "hello") {
		t.Fatalf("expected text in output, got %q", out)
	}
	if strings.Contains(out, "\x1b[0;31m") || strings.Contains(out, "\x1b[0m") {
		t.Fatalf("NoColor=true emitted SGR sequences: %q", out)
	}
}

func BenchmarkRenderANSIWrappedLink(b *testing.B) {
	g := grid.New(80, 24)
	st := unique.Make(grid.Style{})
	lk := unique.Make(grid.Hyperlink{URI: "https://example.com/wrapped", Span: 1})
	for x := 0; x < 100; x++ {
		g.PutRune('a', 1, st, lk)
	}
	rnd := &Renderer{}
	dst := make([]byte, 0, 4096)
	rnd.RenderANSI(g, dst)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g.MarkDirty(0)
		dst = rnd.RenderANSI(g, dst)
	}
}
