# Changelog

## [0.3.0](https://github.com/Mido191020/bayan-v2/compare/v0.2.0...v0.3.0) (2027-01-01)


### Features

* **core,docbidi:** string-control hardening, VT500 SGR/BCE/IRM, BOM/gutter/date isolation, drain/cursor resilience & pkg/docbidi ([#42](https://github.com/Mido191020/bayan-v2/issues/42)) ([a4b32af](https://github.com/Mido191020/bayan-v2/commit/a4b32afb446ae77bb6f029abab2b4b2f48b1e257))
* **wasm:** add @bayan/xterm-rtl-addon, zero-CDN browser demo, PDF helpers & 3-OS WASM CI (Closes [#28](https://github.com/Mido191020/bayan-v2/issues/28)) ([#43](https://github.com/Mido191020/bayan-v2/issues/43)) ([290bcc4](https://github.com/Mido191020/bayan-v2/commit/290bcc46c5f2cb3b44d56910b909c830af84855f))


### Bug Fixes

* **ci,test,pgo:** Batch C — Phase 4B fail-closed C30/lint, test oracles & Windows gen_pgo.ps1 ([#41](https://github.com/Mido191020/bayan-v2/issues/41)) ([5a027e0](https://github.com/Mido191020/bayan-v2/commit/5a027e0410db5cb1a3d1637d7e964e8c8b8451ea))
* **ci:** pin release provenance SHA and Go 1.27.5 (M-5, L-2) ([#34](https://github.com/Mido191020/bayan-v2/issues/34)) ([67ef749](https://github.com/Mido191020/bayan-v2/commit/67ef7493aff899056aa99319437bf76ebfb4b8a5))
* **ci:** pin release SHA and Go 1.27.5 for GO-2026-7038 ([#31](https://github.com/Mido191020/bayan-v2/issues/31)) ([f400158](https://github.com/Mido191020/bayan-v2/commit/f400158fe56244556b8d5455dcd0b66dac86054e))
* **core:** Phase 4A — UCD -out/joinExtra, skin-tone width, grid wide-char orphans, 0-alloc frameLinks, VisualToLogical & NO_COLOR ([#40](https://github.com/Mido191020/bayan-v2/issues/40)) ([ef3986b](https://github.com/Mido191020/bayan-v2/commit/ef3986bb44ab9d9617b2b325bcf1ebc8484f9584))
* **core:** VT500 transitions, idempotent fence state, isolate/security/CLI/width (E-1..E-7, F-1..F-3) ([#35](https://github.com/Mido191020/bayan-v2/issues/35)) ([36ddbc0](https://github.com/Mido191020/bayan-v2/commit/36ddbc0eced7b498ddaf58fcb205db489b9ddc2f))
* harden renderer fence/sync state and WASM sanitizer (Phase 3) ([#18](https://github.com/Mido191020/bayan-v2/issues/18)) ([adc1b71](https://github.com/Mido191020/bayan-v2/commit/adc1b71432d008a66a06e225c27be03757d716f7))
* harden terminal query filtering and PTY startup and resize (Phase 2) ([#17](https://github.com/Mido191020/bayan-v2/issues/17)) ([eeb4dff](https://github.com/Mido191020/bayan-v2/commit/eeb4dff2f17a34b6dd17f3b0be1e6d27fcbd90af))
* **sdk,shaper:** Batch A — FilterWriter bounds/aliasing, diacritic attachment, black-box *_test ([#39](https://github.com/Mido191020/bayan-v2/issues/39)) ([2be2eb0](https://github.com/Mido191020/bayan-v2/commit/2be2eb0c62c577a8f7a9ab65a1f6a6ee0028c716))
* **security:** ConPTY LookPath, O(N) NSM/SGR & OSC 8 scrollback budget (H-2, M-2, M-3, M-4) ([#33](https://github.com/Mido191020/bayan-v2/issues/33)) ([71dfb81](https://github.com/Mido191020/bayan-v2/commit/71dfb819fce0c641ad42de72d76111558f8c657b))
* **security:** fail-closed PassthroughSanitizer, WASM sanitize|preserve & OSC abort recovery (H-1, M-1, L-1) ([#32](https://github.com/Mido191020/bayan-v2/issues/32)) ([eeb94b2](https://github.com/Mido191020/bayan-v2/commit/eeb94b216c4b381ec1ba6bad0ecb9dbbe93cf450))
* trigger release artifacts after release-please ([0b021c9](https://github.com/Mido191020/bayan-v2/commit/0b021c9175c38684639018a07163005ce7ad17da))

## [0.2.0](https://github.com/Mido191020/bayan-v2/compare/v0.1.1...v0.2.0) (2026-12-18)


### Features

* bound wrapped BiDi work and preserve terminal direction and OSC 8 state ([#13](https://github.com/Mido191020/bayan-v2/issues/13)) ([051ff70](https://github.com/Mido191020/bayan-v2/commit/051ff70293779fdf1cd8344df1b794b44a87421e))


### Bug Fixes

* **core:** prevent tab nil-handle panic (C1), restore terminal on exit (H1), enforce UAX [#9](https://github.com/Mido191020/bayan-v2/issues/9) conformance (H3, D2) ([672c3c1](https://github.com/Mido191020/bayan-v2/commit/672c3c1d63864523366d67208a607c8793ad8b1d))
* **engine:** split alt-screen transitions (H4), flush sync mode on EOF (H5), surface write errors (H6), unify ConPTY drain & stdin cancel (H7, M3) ([9282388](https://github.com/Mido191020/bayan-v2/commit/928238826fc208c9f52cf880c95bac6c782eac0c))
* **text:** attach zero-width marks (H9), preserve wide-char links (M1), buffer split UTF-8 (H8), linearize W5 (M9), preserve lam-alef marks (M10) ([01bdd02](https://github.com/Mido191020/bayan-v2/commit/01bdd02493ba037e5c89fbe76f70dac4a59ead15))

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
