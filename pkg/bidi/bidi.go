package bidi

import (
	"io"

	ibidi "github.com/Mido191020/bayan-v2/internal/bidi"
)

// ParagraphDir controls base paragraph direction.
type ParagraphDir = ibidi.ParagraphDir

const (
	DirAuto = ibidi.DirAuto
	DirLTR  = ibidi.DirLTR
	DirRTL  = ibidi.DirRTL
)

// Reorder converts logical-order UTF-8 text into visual-order UTF-8 text.
func Reorder(text string, dir ParagraphDir) string {
	var scratch ibidi.Scratch
	vis, _ := ibidi.ReorderLogicalToVisual([]rune(text), dir, &scratch)
	return string(vis)
}

type filterWriter struct {
	w       io.Writer
	scratch ibidi.Scratch
}

// NewFilterWriter wraps w to reorder UTF-8 text written to it (useful for bubbletea/lipgloss).
func NewFilterWriter(w io.Writer) io.Writer {
	return &filterWriter{w: w}
}

func (f *filterWriter) Write(p []byte) (int, error) {
	if ibidi.IsASCIIBytes(p) {
		return f.w.Write(p)
	}
	vis, _ := ibidi.ReorderLogicalToVisual([]rune(string(p)), DirAuto, &f.scratch)
	_, err := f.w.Write([]byte(string(vis)))
	if err != nil {
		return 0, err
	}
	return len(p), nil
}
