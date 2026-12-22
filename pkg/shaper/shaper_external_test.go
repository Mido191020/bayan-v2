package shaper_test

import (
	"bytes"
	"math/rand/v2"
	"testing"

	"github.com/Mido191020/bayan-v2/pkg/bidi"
	"github.com/Mido191020/bayan-v2/pkg/shaper"
)

func TestShapeBlackBoxArabicAndDiacritics(t *testing.T) {
	// Verify shaping is NOT a no-op and produces exact contextual Presentation Forms.
	got := shaper.Shape("سلام")
	// Seen(Initial 0xFEB3) + Lam-Alef(Final 0xFEFC) + Meem(Isolated 0xFEE1)
	want := string([]rune{0xFEB3, 0xFEFC, 0xFEE1})
	if got != want {
		t.Fatalf("Shape(سلام) = %U, want %U", []rune(got), []rune(want))
	}

	// Verify chunked streaming of shaped Arabic + harakat through FilterWriter.
	input := shaper.Shape("رَحْمٰن") + "\u2028" + shaper.Shape("بِسْمِ اللهِ")
	wantVisual := bidi.Reorder(input, bidi.DirAuto)
	raw := []byte(input)
	rng := rand.New(rand.NewPCG(7, 13))
	for trial := range 8 {
		var out bytes.Buffer
		fw := bidi.NewFilterWriter(&out)
		for pos := 0; pos < len(raw); {
			step := 1
			if trial > 0 {
				step = 1 + rng.IntN(5)
			}
			end := min(pos+step, len(raw))
			if _, err := fw.Write(raw[pos:end]); err != nil {
				t.Fatalf("trial %d write: %v", trial, err)
			}
			pos = end
		}
		if err := fw.Flush(); err != nil {
			t.Fatalf("trial %d flush: %v", trial, err)
		}
		if out.String() != wantVisual {
			t.Fatalf("trial %d mismatch: got %U, want %U", trial, []rune(out.String()), []rune(wantVisual))
		}
	}
}
