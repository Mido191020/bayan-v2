package bidi

import (
	"bytes"
	"io"
	"testing"
)

func TestReorderAndFilterWriter(t *testing.T) {
	if got := Reorder("hello", DirAuto); got != "hello" {
		t.Fatalf("expected hello, got %q", got)
	}
	var buf bytes.Buffer
	w := NewFilterWriter(&buf)
	if _, err := w.Write([]byte("hello")); err != nil {
		t.Fatalf("Write error: %v", err)
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if buf.String() != "hello" {
		t.Fatalf("expected hello, got %q", buf.String())
	}
}

func TestSplitLinesAndVT(t *testing.T) {
	input := "אב\nا\r\n\x1b[31mאב\x1b[0m\x1b]8;;https://مثال\x1b\\אב\x1b]8;;\a\u2029فارسی"
	want := "בא\n\u0627\r\n\x1b[31mבא\x1b[0m\x1b]8;;https://مثال\x1b\\בא\x1b]8;;\a\u2029یسراف"
	if got := Reorder(input, DirAuto); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	for size := 1; size <= len(input); size++ {
		var buf bytes.Buffer
		f := NewFilterWriter(&buf)
		for i := 0; i < len(input); i += size {
			p := []byte(input[i:min(i+size, len(input))])
			if n, err := f.Write(p); n != len(p) || err != nil {
				t.Fatalf("write %d, %v", n, err)
			}
		}
		if err := f.Flush(); err != nil || buf.String() != want {
			t.Fatalf("size %d got %q, %v", size, buf.String(), err)
		}
	}
}

type partialWriter struct{ err error }

func (w partialWriter) Write(p []byte) (int, error) { return 1, w.err }

func TestFilterDeliveryError(t *testing.T) {
	for _, err := range []error{nil, io.ErrClosedPipe} {
		f := NewFilterWriter(partialWriter{err})
		want := err
		if want == nil {
			want = io.ErrShortWrite
		}
		if n, e := f.Write([]byte("אב\nnext")); n != len("אב") || e != want {
			t.Fatalf("got %d %v", n, e)
		}
		if n, e := f.Write([]byte("retry")); n != 0 || e != want {
			t.Fatalf("retry %d %v", n, e)
		}
		if f.Flush() != want {
			t.Fatal("lost sticky error")
		}
	}
}
