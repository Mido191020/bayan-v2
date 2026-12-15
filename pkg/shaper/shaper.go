package shaper

import (
	ishaper "github.com/Mido191020/bayan-v2/internal/shaper"
)

// Shape applies Arabic contextual shaping to logical-order UTF-8 text.
func Shape(text string) string {
	var scratch ishaper.Scratch
	glyphs := ishaper.Shape([]rune(text), &scratch)
	out := make([]rune, len(glyphs))
	for i, g := range glyphs {
		out[i] = g.Rune
	}
	return string(out)
}
