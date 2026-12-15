package parity

import (
	"bytes"

	"github.com/Mido191020/bayan-v2/internal/grid"
	"github.com/Mido191020/bayan-v2/internal/render"
	"github.com/Mido191020/bayan-v2/internal/vt"
)

// RunChunked feeds input in chunks of chunkSize into VT+Grid+Renderer.
func RunChunked(input []byte, chunkSize int, a11y bool) []byte {
	return RunChunkedWithDir(input, chunkSize, a11y, "auto")
}

// RunChunkedWithDir feeds input in chunks of chunkSize with an explicit paragraph direction.
func RunChunkedWithDir(input []byte, chunkSize int, a11y bool, dir string) []byte {
	input = bytes.ReplaceAll(bytes.ReplaceAll(input, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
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
	rnd.SetDir(dir)
	return rnd.RenderGrid(g, nil)
}
