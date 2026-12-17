# Bayan WASI reactor

Build from the repository root using Go 1.26 and run the host check with Node.js 22 or newer.

```sh
GOOS=wasip1 GOARCH=wasm go build -buildmode=c-shared -trimpath -o bayan.wasm ./cmd/bayan-wasm
node cmd/bayan-wasm/smoke.mjs bayan.wasm
```

Initialize the WASI Preview 1 reactor once per instance. Check that `bayan_version()` returns 2.
Use the byte range starting at `bayan_buffer()` with length `bayan_buffer_size()` (4 MiB)
for both input and output. This memory belongs to the instance until teardown.
The host chooses offsets within that range and can reuse them without a free call.
Serialize calls per instance. Refresh JavaScript views of `memory.buffer` after calls
because WebAssembly memory can grow.

```go
bayan_render_line(inPtr, inLen, outPtr, outCap, cols, flags uint32) int32
```

Pass one UTF-8 line without its newline. Pointers are absolute byte offsets in
linear memory. Input and output can overlap. The result is a UTF-8 byte count
without a NUL terminator. A return of -1 indicates invalid bounds, flags or UTF-8.
A return of -2 means the output does not fit. Both errors leave output unchanged.
Zero-length buffers permit null pointers. A zero column limit disables clipping.

| Bits | Behavior |
| --- | --- |
| 0–1 | 0 auto, 1 left-to-right, 2 right-to-left, 3 invalid |
| 2 | Emit logical text with presentation forms expanded for accessibility |
| 3 | Apply Bayan control filtering and Unicode spoofing guards to text |
| 4 | Return the original line unchanged, overriding all processing and clipping |
| 5 | Reorder segments independently across table and spacing barriers |
| 6 | Retain CSI and OSC sequences verbatim, including style resets after clipping |

Higher bits are reserved. CSI and OSC delimit independent text runs even when
stripped. Only use passthrough and escape preservation with trusted control
sequences. This reactor renders individual lines and maintains no terminal state.
