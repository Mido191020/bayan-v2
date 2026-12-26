package shaper

import (
	"testing"
	"unsafe"
)

func TestShapedGlyphSize(t *testing.T) {
	if sz := unsafe.Sizeof(ShapedGlyph{}); sz != 16 {
		t.Fatalf("expected ShapedGlyph size 16, got %d", sz)
	}
}

func TestShaperLamAlefAndExtendedPassthrough(t *testing.T) {
	var s Scratch
	// Lam + Alef -> 0xFEFB, CollapsedCells == 1
	glyphs := Shape([]rune{0x0644, 0x0627}, &s)
	if len(glyphs) != 1 || glyphs[0].Rune != 0xFEFB || s.CollapsedCells != 1 {
		t.Fatalf("unexpected Lam-Alef result: %+v, collapsed=%d", glyphs, s.CollapsedCells)
	}

	// Extended Arabic passthrough: 0750, 06CE, 06B5, 06AC, 1EE00
	ext := []rune{0x0750, 0x06CE, 0x06B5, 0x06AC, 0x1EE00}
	out := Shape(ext, &s)
	if len(out) != len(ext) {
		t.Fatalf("expected %d glyphs, got %d", len(ext), len(out))
	}
	for i, g := range out {
		if g.Rune != ext[i] {
			t.Errorf("extended rune[%d] = %U, want %U", i, g.Rune, ext[i])
		}
	}
}

func FuzzShaper(f *testing.F) {
	f.Add("\u0633\u0644\u0627\u0645")
	f.Add("\u0644\u0627")
	f.Add("\u0644\u064e\u0627")
	var s Scratch
	var unshaped []rune
	f.Fuzz(func(t *testing.T, str string) {
		in := []rune(str)
		glyphs := Shape(in, &s)
		if len(glyphs) > len(in) {
			t.Fatalf("Shape grew rune count: %d > %d", len(glyphs), len(in))
		}
		if len(glyphs)+s.CollapsedCells != len(in) {
			t.Fatalf("glyphs(%d) + collapsed(%d) != len(in)(%d)", len(glyphs), s.CollapsedCells, len(in))
		}
		unshaped = UnshapeGlyphs(glyphs, unshaped)
		if len(unshaped) != len(in) {
			t.Fatalf("UnshapeGlyphs len=%d want %d", len(unshaped), len(in))
		}
	})
}

func TestLamAlefWithDiacritics(t *testing.T) {
	var s Scratch
	// Lam + Fatha + Alef -> Lam-Alef ligature + Fatha
	in := []rune{0x0644, 0x064E, 0x0627}
	glyphs := Shape(in, &s)
	if len(glyphs) != 2 || glyphs[0].Rune != 0xFEFB || glyphs[1].Rune != 0x064E {
		t.Fatalf("Lam+Fatha+Alef = %+v, want [U+FEFB, U+064E]", glyphs)
	}
}

func TestUnshapePresentationForms(t *testing.T) {
	var s Scratch
	orig := []rune{0x0633, 0x0644, 0x0627, 0x0645}
	glyphs := Shape(orig, &s)
	shaped := make([]rune, len(glyphs))
	for i, g := range glyphs {
		shaped[i] = g.Rune
	}
	unshaped := UnshapePresentationForms(shaped, nil)
	if string(unshaped) != string(orig) {
		t.Fatalf("UnshapePresentationForms = %U, want %U", unshaped, orig)
	}
}

func TestLamAlefMarkPositions(t *testing.T) {
	var s Scratch
	for _, logical := range []string{"لَا", "لاَ", "بلَأُ", "ل\u064e\u0651آِلاَ", "سلام"} {
		glyphs := Shape([]rune(logical), &s)
		if got := string(UnshapeGlyphs(glyphs, nil)); got != logical {
			t.Errorf("got %U, want %U", []rune(got), []rune(logical))
		}
	}
	if got := string(UnshapePresentationForms([]rune("\ufefb\u064e"), nil)); got != "لَا" {
		t.Errorf("fallback %U", []rune(got))
	}
}
