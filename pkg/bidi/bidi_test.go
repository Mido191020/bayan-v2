package bidi

import (
	"bytes"
	"io"
	"testing"
	"unsafe"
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

type aliasingCheckWriter struct {
	dst   *bytes.Buffer
	check func([]byte)
}

func (w *aliasingCheckWriter) Write(p []byte) (int, error) {
	w.check(p)
	return w.dst.Write(p)
}

type failNthWriter struct {
	failOn int
	calls  int
	err    error
	buf    bytes.Buffer
}

func (w *failNthWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.calls == w.failOn {
		return 0, w.err
	}
	return w.buf.Write(p)
}

func TestFilterSeparatorAliasingAndDeliveryError(t *testing.T) {
	seps := []struct {
		name string
		sep  string
	}{
		{"NEL", "\u0085"},
		{"LS", "\u2028"},
		{"PS", "\u2029"},
	}
	for _, tc := range seps {
		t.Run(tc.name+"/normal", func(t *testing.T) {
			in := "אב" + tc.sep + "גד" + tc.sep + "הו"
			want := "בא" + tc.sep + "דג" + tc.sep + "וה"
			var out bytes.Buffer
			var f *FilterWriter
			checkW := &aliasingCheckWriter{
				dst: &out,
				check: func(p []byte) {
					if len(p) == 0 || cap(f.buf) == 0 {
						return
					}
					if string(p) != tc.sep {
						return
					}
					full := f.buf[:cap(f.buf)]
					lo := uintptr(unsafe.Pointer(&full[0]))
					hi := lo + uintptr(len(full))
					ptr := uintptr(unsafe.Pointer(&p[0]))
					if ptr >= lo && ptr < hi {
						t.Fatalf("separator %s slice aliases FilterWriter.buf", tc.name)
					}
				},
			}
			f = NewFilterWriter(checkW)
			for i := 0; i < len(in); i++ {
				if _, err := f.Write([]byte{in[i]}); err != nil {
					t.Fatalf("write[%d]: %v", i, err)
				}
			}
			if err := f.Flush(); err != nil {
				t.Fatalf("flush: %v", err)
			}
			if out.String() != want {
				t.Fatalf("got %q, want %q", out.String(), want)
			}
		})
		for _, failOn := range []int{1, 2} {
			t.Run(tc.name+"/fail", func(t *testing.T) {
				w := &failNthWriter{failOn: failOn, err: io.ErrClosedPipe}
				f := NewFilterWriter(w)
				in := []byte("אב" + tc.sep + "גד")
				n, err := f.Write(in)
				if err != io.ErrClosedPipe {
					t.Fatalf("failOn=%d: expected ErrClosedPipe, got n=%d err=%v", failOn, n, err)
				}
				if f.Flush() != io.ErrClosedPipe {
					t.Fatalf("failOn=%d: lost sticky error", failOn)
				}
			})
		}
	}
}

func TestFilterTextRunBound(t *testing.T) {
	var out bytes.Buffer
	f := NewFilterWriter(&out)
	// Write > 1 MiB of multi-byte Arabic without any newline or control byte.
	chunk := bytes.Repeat([]byte("سلام"), 512) // 4096 bytes
	for range 300 {                           // ~1.2 MiB
		if _, err := f.Write(chunk); err != nil {
			t.Fatalf("Write failed: %v", err)
		}
		if len(f.buf) > 1<<20+4 {
			t.Fatalf("unbounded textRun buffer grew to %d bytes", len(f.buf))
		}
	}
	if err := f.Flush(); err != nil {
		t.Fatalf("Flush failed: %v", err)
	}
	if bytes.Contains(out.Bytes(), []byte("\ufffd")) {
		t.Fatal("textRun cap split a valid UTF-8 sequence into U+FFFD")
	}
}
