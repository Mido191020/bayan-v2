import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

import {
  BayanFlags,
  BayanXtermRtlAddon,
  DEFAULT_SAFE_FLAGS,
  createBayanWasmEngine,
  shapeDocumentLine,
  wrapAndShapeDocument,
} from "../index.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "../../..");

let wasmBytes;
let engine;

test.before(async () => {
  if (process.env.BAYAN_WASM_PATH) {
    wasmBytes = readFileSync(process.env.BAYAN_WASM_PATH);
  } else {
    const dir = mkdtempSync(path.join(tmpdir(), "bayan-wasm-addon-"));
    const wasmPath = path.join(dir, "bayan.wasm");
    try {
      execFileSync("go", ["build", "-buildmode=c-shared", "-trimpath", "-o", wasmPath, "./cmd/bayan-wasm"], {
        cwd: repoRoot,
        env: { ...process.env, CGO_ENABLED: "0", GOOS: "wasip1", GOARCH: "wasm" },
        stdio: "pipe",
      });
      wasmBytes = readFileSync(wasmPath);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  }
  engine = await createBayanWasmEngine(wasmBytes);
});

test("ABI version and core Arabic/Persian/Lam-Alef shaping", () => {
  assert.equal(engine.version, 2);
  assert.equal(engine.renderLine("لا"), "\ufefb");
  assert.equal(engine.renderLine("فارسی", { flags: BayanFlags.A11Y }), "فارسی");
  const mixed = engine.renderLine("\x1b[31mمرحبا Bayan\x1b[0m", { flags: DEFAULT_SAFE_FLAGS });
  assert.ok(mixed.includes("\x1b[31m") && mixed.includes("\x1b[0m"), `ANSI lost: ${JSON.stringify(mixed)}`);
  assert.ok(mixed.includes("Bayan"), `English reversed/lost: ${JSON.stringify(mixed)}`);
});

test("Security sanitization blocks OSC 52, CSI 21 t, DCS/APC+BEL, and Unicode Tags", () => {
  assert.equal(engine.renderLine("\x1b]52;c;?\x07OK"), "OK");
  assert.equal(engine.renderLine("\x1b[21tOK"), "OK");
  assert.equal(engine.renderLine("\x1b_Gfoo\x07LEAK\x1b\\OK"), "OK");
  assert.equal(engine.renderLine("\x1bPqdata\x07LEAK\x1b\\OK"), "OK");
  assert.equal(engine.renderLine("a\u{e0041}b"), "ab");
});

test("BayanXtermRtlAddon streaming chunk invariance & alt-screen passthrough", () => {
  const addon = new BayanXtermRtlAddon(engine, { cols: 80 });
  let resizeCb = null;
  addon.activate({
    cols: 100,
    onResize(cb) {
      resizeCb = cb;
      return { dispose() { resizeCb = null; } };
    },
  });
  resizeCb?.({ cols: 80, rows: 24 });

  const stream =
    "مرحبا\r\n" +
    "\x1b[?1049h\x1b]52;c;?\x07ALT\x1b[?1049l" +
    "لا توجد أخطاء\n";

  // 1-char streaming crawl
  let out = "";
  for (const ch of stream) {
    out += addon.transformChunk(ch);
  }
  out += addon.flush();

  assert.ok(out.includes("\r\n"), "CRLF lost");
  assert.ok(out.includes("\x1b[?1049hALT\x1b[?1049l"), `alt-screen mangled: ${JSON.stringify(out)}`);
  assert.ok(!out.includes("52;c;?"), `OSC 52 leaked in alt-screen: ${JSON.stringify(out)}`);
  assert.ok(out.includes("\ufefb"), `Lam-Alef not shaped: ${JSON.stringify(out)}`);
  addon.dispose();
  assert.equal(resizeCb, null);
});

test("Adversarial bounds: invalid flags and oversized inputs reject cleanly", () => {
  assert.throws(() => engine.renderLine("abc", { flags: 3 }), RangeError);
  assert.throws(() => engine.renderLine("a".repeat(engine.maxInputBytes + 1)), RangeError);
  assert.equal(engine.renderLine(""), "");
});

test("Zero-CDN browser demo security invariants (no external URLs, no innerHTML)", () => {
  const html = readFileSync(path.resolve(__dirname, "../demo/index.html"), "utf8");
  assert.ok(!/https?:\/\//i.test(html), "demo/index.html must not contain external http/https URLs");
  assert.ok(!/innerHTML/i.test(html), "demo/index.html must not use innerHTML");
  assert.ok(html.includes("createBayanWasmEngine"), "demo/index.html must load local index.mjs");
});

test("PDF/Invoice WASM helpers (pdf-lib#1450 & jsPDF#2747/#3388): ZATCA numbers, dates, Pashto, wrap-first, zero tofu", () => {
  const bidiCtrl = /[\u202A-\u202E\u2066-\u2069\u200E\u200F\u061C]/;
  const inv = shapeDocumentLine(engine, "الإجمالي (15%): SAR 1,250.50 — 2026-12-27 — لا — پښتو");
  assert.ok(!bidiCtrl.test(inv), `BiDi format control leaked into PDF line: ${JSON.stringify(inv)}`);
  assert.ok(inv.includes("1,250.50") && !inv.includes("05.052,1"), `amount reversed: ${JSON.stringify(inv)}`);
  assert.ok(inv.includes("2026-12-27") && !inv.includes("72-21-6202"), `date reversed: ${JSON.stringify(inv)}`);
  assert.ok(inv.includes("\ufefb"), `Lam-Alef not shaped: ${JSON.stringify(inv)}`);

  const spoofed = shapeDocumentLine(engine, "المجموع: \u202e1250.50\u202c SAR");
  assert.ok(!bidiCtrl.test(spoofed), `RLO leaked: ${JSON.stringify(spoofed)}`);
  assert.ok(spoofed.includes("1250.50") && !spoofed.includes("05.0521"), `RLO spoofed amount: ${JSON.stringify(spoofed)}`);

  const wrapped = wrapAndShapeDocument(engine, "فاتورة ضريبية مبسطة شركة بيان الرياض", 20, { flags: BayanFlags.DIR_RTL | BayanFlags.SANITIZE });
  assert.ok(wrapped.length >= 2, `expected wrapped lines, got ${JSON.stringify(wrapped)}`);
  const firstWord = shapeDocumentLine(engine, "فاتورة", { flags: BayanFlags.DIR_RTL });
  const lastWord = shapeDocumentLine(engine, "الرياض", { flags: BayanFlags.DIR_RTL });
  assert.ok(wrapped[0].includes(firstWord), `line 0 missing first logical word: ${JSON.stringify(wrapped)}`);
  assert.ok(wrapped[wrapped.length - 1].includes(lastWord), `last line missing final word: ${JSON.stringify(wrapped)}`);
});
