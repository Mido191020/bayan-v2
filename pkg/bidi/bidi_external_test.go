package bidi_test

import (
	"bytes"
	"math/rand/v2"
	"testing"

	"github.com/Mido191020/bayan-v2/pkg/bidi"
	"github.com/Mido191020/bayan-v2/pkg/shaper"
)

func TestDiacriticAttachmentAcrossShapeAndReorder(t *testing.T) {
	// Every Arabic harakat (U+064B..U+065F) plus dagger alef (U+0670) must remain
	// transparent to cursive joining AND stay attached after its base in visual order.
	marks := make([]rune, 0, 22)
	for r := rune(0x064B); r <= 0x065F; r++ {
		marks = append(marks, r)
	}
	marks = append(marks, 0x0670)

	for _, mark := range marks {
		logical := string([]rune{0x0628, mark, 0x062A}) // ب + mark + ت
		shaped := shaper.Shape(logical)
		got := bidi.Reorder(shaped, bidi.DirAuto)
		// Logical: Beh(Initial 0xFE91), mark, Teh(Final 0xFE96)
		// Visual:  Teh(Final 0xFE96), Beh(Initial 0xFE91), mark
		want := string([]rune{0xFE96, 0xFE91, mark})
		if got != want {
			t.Fatalf("mark %U: Reorder(Shape(%U)) = %U, want %U", mark, []rune(logical), []rune(got), []rune(want))
		}
	}

	// Lam-Alef with preceding dual-joining letter and harakat: سَلا -> Seen(Initial 0xFEB3), Fatha, Lam-Alef(Final 0xFEFC)
	// Visual: Lam-Alef(Final 0xFEFC), Seen(Initial 0xFEB3), Fatha(0x064E)
	sela := string([]rune{0x0633, 0x064E, 0x0644, 0x0627})
	gotSela := bidi.Reorder(shaper.Shape(sela), bidi.DirAuto)
	wantSela := string([]rune{0xFEFC, 0xFEB3, 0x064E})
	if gotSela != wantSela {
		t.Fatalf("سَلا: got %U, want %U", []rune(gotSela), []rune(wantSela))
	}

	// Lam + Fatha + Alef: لَا -> Lam-Alef(Isolated 0xFEFB), Fatha(0x064E)
	laa := string([]rune{0x0644, 0x064E, 0x0627})
	gotLaa := bidi.Reorder(shaper.Shape(laa), bidi.DirAuto)
	wantLaa := string([]rune{0xFEFB, 0x064E})
	if gotLaa != wantLaa {
		t.Fatalf("لَا: got %U, want %U", []rune(gotLaa), []rune(wantLaa))
	}

	// Dagger alef inside a word: مٰن -> Meem(Initial 0xFEE3), U+0670, Noon(Final 0xFEE6)
	// Visual: Noon(Final 0xFEE6), Meem(Initial 0xFEE3), U+0670
	man := string([]rune{0x0645, 0x0670, 0x0646})
	gotMan := bidi.Reorder(shaper.Shape(man), bidi.DirAuto)
	wantMan := string([]rune{0xFEE6, 0xFEE3, 0x0670})
	if gotMan != wantMan {
		t.Fatalf("مٰن: got %U, want %U", []rune(gotMan), []rune(wantMan))
	}
}

func TestChunkedUTF8AndArabicStreaming(t *testing.T) {
	samples := []string{
		shaper.Shape("مرحبا بك في Bayan v2!") + "\n" + shaper.Shape("سَلامٌ عَلَيْكُمْ") + "\r\n",
		shaper.Shape("أول") + "\u0085" + shaper.Shape("ثاني") + "\u2028" + shaper.Shape("ثالث") + "\u2029" + shaper.Shape("رابع"),
		"\x1b[32m" + shaper.Shape("مٰن لَا") + "\x1b[0m\nEnglish " + shaper.Shape("عربي") + " 123",
	}

	rng := rand.New(rand.NewPCG(42, 99))
	for idx, input := range samples {
		want := bidi.Reorder(input, bidi.DirAuto)
		raw := []byte(input)

		// 1-byte chunked streaming
		var oneByte bytes.Buffer
		fw := bidi.NewFilterWriter(&oneByte)
		for i := range raw {
			n, err := fw.Write(raw[i : i+1])
			if err != nil || n != 1 {
				t.Fatalf("sample %d 1-byte write[%d]: n=%d err=%v", idx, i, n, err)
			}
		}
		if err := fw.Flush(); err != nil {
			t.Fatalf("sample %d 1-byte flush: %v", idx, err)
		}
		if oneByte.String() != want {
			t.Fatalf("sample %d 1-byte mismatch:\ngot:  %q\nwant: %q", idx, oneByte.String(), want)
		}

		// Random-boundary chunked streaming
		for trial := range 16 {
			var out bytes.Buffer
			rfw := bidi.NewFilterWriter(&out)
			for pos := 0; pos < len(raw); {
				step := 1 + rng.IntN(7)
				end := min(pos+step, len(raw))
				n, err := rfw.Write(raw[pos:end])
				if err != nil || n != end-pos {
					t.Fatalf("sample %d trial %d write[%d:%d]: n=%d err=%v", idx, trial, pos, end, n, err)
				}
				pos = end
			}
			if err := rfw.Flush(); err != nil {
				t.Fatalf("sample %d trial %d flush: %v", idx, trial, err)
			}
			if out.String() != want {
				t.Fatalf("sample %d trial %d mismatch:\ngot:  %q\nwant: %q", idx, trial, out.String(), want)
			}
		}
	}
}
