//go:build wasip1 && wasm

package main

import (
	"unsafe"

	"github.com/Mido191020/bayan-v2/internal/bidi"
	"github.com/Mido191020/bayan-v2/internal/shaper"
)

//go:wasmexport bayan_version
func bayanVersion() int32 {
	return 2
}

//go:wasmexport bayan_is_ascii
func bayanIsASCII(ptr, length uint32) int32 {
	if length == 0 {
		return 1
	}
	if ptr == 0 {
		return 0
	}
	buf := unsafe.Slice((*byte)(unsafe.Pointer(uintptr(ptr))), length)
	if bidi.IsASCIIBytes(buf) {
		return 1
	}
	return 0
}

//go:wasmexport bayan_shape_len
func bayanShapeLen(ptr, length uint32) int32 {
	if length == 0 || ptr == 0 {
		return 0
	}
	buf := unsafe.Slice((*byte)(unsafe.Pointer(uintptr(ptr))), length)
	runes := []rune(string(buf))
	var scr shaper.Scratch
	glyphs := shaper.Shape(runes, &scr)
	return int32(len(glyphs))
}
