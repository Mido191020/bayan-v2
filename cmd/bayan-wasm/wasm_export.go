//go:build wasip1 && wasm

package main

import (
	"unicode/utf8"
	"unsafe"

	"github.com/Mido191020/bayan-v2/internal/bidi"
	"github.com/Mido191020/bayan-v2/internal/shaper"
)

// One stable host-owned exchange area per reactor instance. Never turn a
// host-supplied integer into a Go pointer or retain a view after returning.
var exchange [4 << 20]byte

//go:wasmexport bayan_buffer
func bayanBuffer() uint32 { return uint32(uintptr(unsafe.Pointer(&exchange[0]))) }

//go:wasmexport bayan_buffer_size
func bayanBufferSize() uint32 { return uint32(len(exchange)) }

func hostSlice(ptr, n uint32) ([]byte, bool) {
	if n == 0 {
		return nil, true
	}
	off := ptr - bayanBuffer()
	if off >= bayanBufferSize() || n > bayanBufferSize()-off {
		return nil, false
	}
	return exchange[off : off+n], true
}

//go:wasmexport bayan_version
func bayanVersion() int32 { return 2 }

//go:wasmexport bayan_is_ascii
func bayanIsASCII(ptr, length uint32) int32 {
	if buf, ok := hostSlice(ptr, length); ok && bidi.IsASCIIBytes(buf) {
		return 1
	}
	return 0
}

//go:wasmexport bayan_shape_len
func bayanShapeLen(ptr, length uint32) int32 {
	buf, ok := hostSlice(ptr, length)
	if !ok {
		return 0
	}
	var scr shaper.Scratch
	return int32(len(shaper.Shape([]rune(string(buf)), &scr)))
}

//go:wasmexport bayan_render_line
func bayanRenderLine(inPtr, inLen, outPtr, outCap, cols, flags uint32) int32 {
	src, validIn := hostSlice(inPtr, inLen)
	dst, validOut := hostSlice(outPtr, outCap)
	if !validIn || !validOut || flags&3 == 3 || flags>>7 != 0 || !utf8.Valid(src) {
		return -1
	}
	out := renderLine(string(src), cols, flags)
	if len(out) > len(dst) {
		return -2
	}
	return int32(copy(dst, out))
}
