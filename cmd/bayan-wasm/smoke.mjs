import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { WASI } from "node:wasi";

const wasi = new WASI({ version: "preview1" });
const { instance } = await WebAssembly.instantiate(
  await readFile(process.argv[2]), wasi.getImportObject(),
);
wasi.initialize(instance);
const api = instance.exports;
assert.equal(api.bayan_version(), 2);
assert.equal(api.bayan_render_line.length, 6);
const src = api.bayan_buffer();
const dst = src + 4096;
const view = () => new Uint8Array(api.memory.buffer);
const decode = new TextDecoder("utf-8", { fatal: true });
const encode = new TextEncoder();
function render(input, flags = 0, cols = 80) {
  const bytes = encode.encode(input);
  view().set(bytes, src);
  const n = api.bayan_render_line(src, bytes.length, dst, 4096, cols, flags);
  assert.ok(n >= 0, String(n));
  assert.deepEqual(view().slice(src, src + bytes.length), bytes);
  return decode.decode(view().subarray(dst, dst + n));
}

assert.equal(render("abc"), "abc");
for (let i = 0; i < 10; ++i) {
  assert.equal(render("אב"), "בא");
  assert.equal(render("גד"), "דג");
  assert.equal(render("لا"), "\ufefb");
  assert.equal(render("ب"), "\ufe8f");
}
assert.equal(render("فارسی", 4), "فارسی");
assert.equal(render("a\u{e0041}b", 8), "ab");
assert.equal(render("אב", 16, 1), "אב");
assert.equal(render("אב|גד", 32), "בא|דג");
const styled = "\x1b]8;;https://example.org\x1b\\\x1b[31mאב\x1b[0m\x1b]8;;\x07";
assert.equal(render(styled, 64), styled.replace("אב", "בא"));
assert.equal(render(styled), "בא");
assert.equal(render("a界", 0, 2), "a");
assert.equal(render("hello"), "hello");
assert.equal(api.bayan_render_line(src, 5, dst, 4, 80, 0), -2);
assert.equal(decode.decode(view().subarray(dst, dst + 5)), "hello");
assert.equal(api.bayan_render_line(-1, 5, dst, 4, 80, 0), -1);
assert.equal(api.bayan_render_line(src, 5, src + api.bayan_buffer_size(), 4, 80, 0), -1);
assert.equal(api.bayan_render_line(src, 5, src, 5, 80, 0), 5);
assert.equal(api.bayan_render_line(0, 0, 0, 0, 80, 0), 0);
assert.equal(render("אב A", 1), "בא A");
assert.equal(render("אב A", 2), "A בא");
// Explicitly seed a truncated 1-byte UTF-8 sequence (decoupled from previous render state).
view()[src] = 0xd7;
assert.equal(api.bayan_render_line(src, 1, dst, 16, 80, 0), -1);
assert.equal(api.bayan_render_line(src, 0, dst, 16, 80, 3), -1);
console.log("Bayan WASI rendering and buffer checks passed");
