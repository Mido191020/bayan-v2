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
	return RunChunkedWithDirAndSize(input, chunkSize, a11y, dir, 80, 24)
}

// RunChunkedWithDirAndSize feeds input in chunks of chunkSize with explicit direction and grid dimensions.
func RunChunkedWithDirAndSize(input []byte, chunkSize int, a11y bool, dir string, cols, rows int) []byte {
	if chunkSize <= 0 {
		chunkSize = 1
	}
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	input = bytes.ReplaceAll(bytes.ReplaceAll(input, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
	g := grid.New(cols, rows)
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
