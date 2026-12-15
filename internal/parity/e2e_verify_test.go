package parity

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

type tortureFile struct {
	Fixtures []tortureFixture `json:"fixtures"`
}

type tortureFixture struct {
	ID          string `json:"id"`
	In          string `json:"in"`
	WantLogical string `json:"want_logical"`
	WantVisual  string `json:"want_visual"`
	Dir         string `json:"dir"`
	Cols        int    `json:"cols"`
	Rows        int    `json:"rows"`
}

func TestParityTorture100(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/torture_100.json")
	if err != nil {
		t.Fatalf("read torture_100.json: %v", err)
	}
	var tf tortureFile
	if err := json.Unmarshal(raw, &tf); err != nil {
		t.Fatalf("unmarshal torture_100.json: %v", err)
	}
	if len(tf.Fixtures) == 0 {
		t.Fatal("expected non-empty torture_100.json")
	}

	chunks := []int{1, 7, 64, 4096}
	for _, fx := range tf.Fixtures {
		t.Run(fx.ID, func(t *testing.T) {
			for _, c := range chunks {
				gotVis := string(bytes.TrimRight(RunChunkedWithDirAndSize([]byte(fx.In), c, false, fx.Dir, fx.Cols, fx.Rows), "\n\x00 "))
				wantVis := string(bytes.TrimRight([]byte(fx.WantVisual), "\n\x00 "))
				if fx.WantVisual != "" && gotVis != wantVis {
					t.Fatalf("chunk %d visual mismatch for %s:\ngot:  %q\nwant: %q", c, fx.ID, gotVis, wantVis)
				}
				gotLog := string(bytes.TrimRight(RunChunked([]byte(fx.In), c, true), "\n\x00 "))
				wantLog := string(bytes.TrimRight([]byte(fx.WantLogical), "\n\x00 "))
				if fx.WantLogical != "" && gotLog != wantLog {
					t.Fatalf("chunk %d logical mismatch for %s:\ngot:  %q\nwant: %q", c, fx.ID, gotLog, wantLog)
				}
			}
			// A11y purity: zero U+FE70..FEFF
			a11yOut := RunChunked([]byte(fx.In), 64, true)
			for _, r := range string(a11yOut) {
				if r >= 0xFE70 && r <= 0xFEFF {
					t.Fatalf("A11yMode emitted %U in %s", r, fx.ID)
				}
			}
		})
	}
}
