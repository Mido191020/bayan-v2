//go:build !race

package render

import (
	"testing"
	"time"
	"unique"

	"github.com/Mido191020/bayan-v2/internal/grid"
)

func TestAllocsAndLatencyRender(t *testing.T) {
	g := grid.New(80, 24)
	st := unique.Make(grid.Style{})
	lk := unique.Make(grid.Hyperlink{})
	for y := 0; y < 24; y++ {
		g.CursorY = y
		g.CursorX = 0
		for x := 0; x < 40; x++ {
			g.PutRune('A', 1, st, lk)
		}
	}
	rnd := &Renderer{}
	dst := make([]byte, 0, 8192)
	dst = rnd.RenderGrid(g, dst)

	allocs := testing.AllocsPerRun(50, func() {
		dst = rnd.RenderGrid(g, dst)
	})
	if allocs > 0 {
		t.Fatalf("expected 0 allocs/op, got %v", allocs)
	}

	start := time.Now()
	for i := 0; i < 100; i++ {
		dst = rnd.RenderGrid(g, dst)
	}
	perFrame := time.Since(start) / 100
	if perFrame > 2*time.Millisecond {
		t.Fatalf("80x24 render took %v > 2ms", perFrame)
	}
}

func TestAllocsAndLatencyRenderArabicBiDi(t *testing.T) {
	g := grid.New(80, 24)
	st := unique.Make(grid.Style{})
	lk := unique.Make(grid.Hyperlink{})
	mixed := []rune("Hello مرحبا 123 بالعالم")
	for y := 0; y < 24; y++ {
		g.CursorY = y
		g.CursorX = 0
		for _, r := range mixed {
			g.PutRune(r, 1, st, lk)
		}
	}
	rnd := &Renderer{}
	dst := make([]byte, 0, 8192)
	dst = rnd.RenderANSI(g, dst)

	allocs := testing.AllocsPerRun(50, func() {
		g.MarkDirty(0)
		dst = rnd.RenderANSI(g, dst)
	})
	if allocs > 0 {
		t.Fatalf("expected 0 allocs/op on Arabic/BiDi RenderANSI, got %v", allocs)
	}
}
