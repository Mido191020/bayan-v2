# Changelog

## [0.1.1](https://github.com/Mido191020/bayan-v2/compare/v0.1.0...v0.1.1) (2026-12-16)


### Bug Fixes

* combining mark cluster order in bidi and torture_100 UAX [#9](https://github.com/Mido191020/bayan-v2/issues/9) expectations ([733f3b3](https://github.com/Mido191020/bayan-v2/commit/733f3b357fcbbe4a8bed1c45ba4c74698fe1df7b))
* **engine:** optimize PassthroughSanitizer fieldalignment for govet ([311554c](https://github.com/Mido191020/bayan-v2/commit/311554c9d9b339b35bf69b2a4782d038a3114327))
* full audit remediation pass (FIX-01 through FIX-17) ([9228dac](https://github.com/Mido191020/bayan-v2/commit/9228daca9cb7378ae9f7a2cca56389106cf8ef2e))
* **phase1:** wire CLI stdio/raw mode, fix ConPTY drain & exit 259, VT/Grid/RenderANSI, Engine stdin & Go 1.24 ([fb50cb9](https://github.com/Mido191020/bayan-v2/commit/fb50cb90c164156f71703769a889357d2b6cc5e2))
* **phase2:** real gen-ucd tables, full UAX [#9](https://github.com/Mido191020/bayan-v2/issues/9) BiDi + conformance tests, 8-script shaper, UAX [#29](https://github.com/Mido191020/bayan-v2/issues/29) width ([959f3f8](https://github.com/Mido191020/bayan-v2/commit/959f3f8a860923c8b542851ee463150a42600bbd))
* **phase3:** wasm linear memory export, real 100MB flood test, unix PTY Pdeathsig/TCSETSW, parity & fuzz/a11y tests ([7f7b677](https://github.com/Mido191020/bayan-v2/commit/7f7b677d21187b90a7fad2d3b39654a64535b216))
* **pr4:** unix exit 259-&gt;3, render 24-bit BG & per-cell SGR/OSC8 & fence isolator, alt-screen transition, VT CSI L/M & ESC c margins, parity bare LF ([40d2d1b](https://github.com/Mido191020/bayan-v2/commit/40d2d1b37db5053a9dbffcff3a76fec3f62506dd))
* **pr4:** wire main.go CLI/TTY, fix render fence+SGR/OSC8, engine coalescing+drain, VT CSI L/M margins, parity cols/rows, remove ci continue-on-error ([c9490a3](https://github.com/Mido191020/bayan-v2/commit/c9490a3ddccbb13734846d8e47b9d0e9b632e164))
* sanitize alt-screen passthrough, chain control runes, wire --dir, pin go-winres, add bidi interop ([ecb04c9](https://github.com/Mido191020/bayan-v2/commit/ecb04c98c8841ebb4632d2578ed212456a03f05b))
