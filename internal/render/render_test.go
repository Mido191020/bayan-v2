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
