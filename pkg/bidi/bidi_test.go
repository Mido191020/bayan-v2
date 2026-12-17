package bidi

import (
	"bytes"
	"io"
	"testing"
)

func TestControlStringBound(t *testing.T) {
	var out bytes.Buffer
	w := NewFilterWriter(&out)
	input := append([]byte("\x1b]0;"), bytes.Repeat([]byte("فارسی"), 10000)...)
	if _, err := w.Write(input); err != nil {
		t.Fatal(err)
	}
	if len(w.buf) >= controlChunk || w.state != controlString {
		t.Fatalf("buffered %d bytes, state %d", len(w.buf), w.state)
	}
	if err := w.Flush(); err != nil || !bytes.Equal(input, out.Bytes()) {
		t.Fatalf("unterminated OSC changed, err=%v", err)
	}
}

func FuzzInterruptedCSI(f *testing.F) {
	f.Add(uint16(0), uint16(5))
	f.Add(uint16(controlChunk-9), uint16(controlChunk))
	f.Fuzz(func(t *testing.T, size, split uint16) {
		input := []byte("\x1b[31\x1b]0;" + string(bytes.Repeat([]byte{'x'}, int(size))) + "שלום\x1b\\")
		var out bytes.Buffer
		w := NewFilterWriter(&out)
		i := int(split) % len(input)
		for _, p := range [][]byte{input[:i], input[i:]} {
			if _, err := w.Write(p); err != nil {
				t.Fatal(err)
			}
		}
		if !bytes.Equal(input, out.Bytes()) {
			t.Fatal("interrupted CSI exposed OSC payload to reordering")
		}
	})
}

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
