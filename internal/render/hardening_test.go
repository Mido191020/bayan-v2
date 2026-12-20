package render

import (
	"bytes"
	"slices"
	"testing"
	"time"
	"unique"

	"github.com/Mido191020/bayan-v2/internal/grid"
)

func TestLamAlefMarkStyle(t *testing.T) {
	row := []grid.Cell{{Style: unique.Make(grid.Style{Attrs: 1})}, {Style: unique.Make(grid.Style{Attrs: 4})}}
	r := Renderer{sanBuf: []rune{0xfefb, 0x64e}, columns: []int{0, 1}}
	out := r.appendVisualRow(nil, row, &ansiState{}, r.Dir)
	if !slices.Equal(r.columns, []int{0, 1, 0}) || !bytes.Contains(out, []byte("\x1b[0;3m\u064e")) {
		t.Fatalf("columns %v output %q", r.columns, out)
	}
}

func TestExpiredWatchdogDuringRenewal(t *testing.T) {
	ended := make(chan struct{}, 1)
	r := Renderer{OnSyncEnd: func() { ended <- struct{}{} }}
	r.BeginSyncUpdate()
	defer r.EndSyncUpdate()
	// Hold an expired callback until the next window is active.
	r.syncMu.Lock()
	gen := r.syncGen
	r.syncTimer.Stop()
	r.syncMu.Unlock()
	fired, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	time.AfterFunc(0, func() {
		close(fired)
		<-release
		r.expireSync(gen)
		close(done)
	})
	<-fired
	r.BeginSyncUpdate()
	close(release)
	<-done
	select {
	case <-ended:
		t.Fatal("old watchdog notified during renewed window")
	default:
	}
	if !r.IsSyncActive() {
		t.Fatal("renewed window canceled")
	}
}
