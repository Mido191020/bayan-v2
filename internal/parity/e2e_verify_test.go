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
	ID string `json:"id"`
	In string `json:"in"`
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
			var baseline []byte
			for idx, c := range chunks {
				got := RunChunked([]byte(fx.In), c, false)
				if idx == 0 {
					baseline = got
				} else if !bytes.Equal(got, baseline) {
					t.Fatalf("chunk %d mismatch for %s", c, fx.ID)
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
