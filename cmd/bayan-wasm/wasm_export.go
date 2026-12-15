//go:build wasip1 && wasm

package main

import (
	"github.com/Mido191020/bayan-v2/internal/bidi"
	"github.com/Mido191020/bayan-v2/internal/shaper"
)

//go:wasmexport bayan_version
func bayanVersion() int32 {
	return 2
}

//go:wasmexport bayan_is_ascii
func bayanIsASCII(ptr, length uint32) int32 {
	_ = bidi.DirAuto
	_ = shaper.Scratch{}
	if length == 0 {
		return 1
	}
	return 0
}
