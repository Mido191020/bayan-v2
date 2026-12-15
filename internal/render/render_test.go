package render

import (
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
		timer := time.AfterFunc(SyncWatchdog, func() {
			fired = true
		})
		defer timer.Stop()
		time.Sleep(SyncWatchdog + time.Millisecond)
		synctest.Wait()
		if !fired {
			t.Fatal("expected SyncWatchdog to fire")
		}
	})
}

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
