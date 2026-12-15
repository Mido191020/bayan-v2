package parity

import (
	"github.com/Mido191020/bayan-v2/internal/grid"
	"github.com/Mido191020/bayan-v2/internal/render"
	"github.com/Mido191020/bayan-v2/internal/vt"
)

// RunChunked feeds input in chunks of chunkSize into VT+Grid+Renderer.
func RunChunked(input []byte, chunkSize int, a11y bool) []byte {
	g := grid.New(80, 24)
	p := vt.NewParser(g)
	for i := 0; i < len(input); i += chunkSize {
		end := i + chunkSize
		if end > len(input) {
			end = len(input)
		}
		p.Feed(input[i:end])
	}
	rnd := &render.Renderer{A11yMode: a11y}
	return rnd.RenderGrid(g, nil)
}
