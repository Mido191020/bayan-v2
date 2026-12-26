#!/usr/bin/env node
// S11 real-WASM latency benchmark & adversarial 1-char chunk-split verifier
// for @bayan/xterm-rtl-addon (asserts p95 < 1.0 ms/line over 1,000 mixed lines).
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { performance } from "node:perf_hooks";
import { fileURLToPath } from "node:url";

import {
  BayanFlags,
  BayanXtermRtlAddon,
  DEFAULT_SAFE_FLAGS,
  createBayanWasmEngine,
} from "../index.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "../../..");

function loadWasmBytes() {
  const cliPath = process.argv[2] || process.env.BAYAN_WASM_PATH;
  if (cliPath) {
    return readFileSync(cliPath);
  }
  const dir = mkdtempSync(path.join(tmpdir(), "bayan-wasm-bench-"));
  const wasmPath = path.join(dir, "bayan.wasm");
  try {
    execFileSync(
      "go",
      ["build", "-buildmode=c-shared", "-trimpath", "-o", wasmPath, "./cmd/bayan-wasm"],
      {
        cwd: repoRoot,
        env: { ...process.env, CGO_ENABLED: "0", GOOS: "wasip1", GOARCH: "wasm" },
        stdio: "pipe",
      }
    );
    return readFileSync(wasmPath);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

const wasmBytes = loadWasmBytes();
const engine = await createBayanWasmEngine(wasmBytes);
assert.equal(engine.version, 2, `unexpected ABI version ${engine.version}`);

const AR = "النتيجة النهائية: لا توجد أخطاء في التحليل";
const FA = "تحلیل متن فارسی با موفقیت انجام شد";
const UR = "اردو متن کا تجزیہ مکمل ہو گیا";
const ANSI = "\x1b[1;38;2;255;100;0m●\x1b[0m \x1b[38;2;0;200;100mOK\x1b[0m";
const OSC8 = "\x1b]8;;https://github.com/Mido191020/bayan-v2\x07bayan-v2\x1b]8;;\x07";
const ISO = "2026-12-27";
const HOSTILE = "\x1b]52;c;?\x07\x1bPqLEAK\x07DROP\x1b\\";

const N = 1000;
const lines = new Array(N);
for (let i = 0; i < N; i++) {
  switch (i % 5) {
    case 0:
      lines[i] = `[api-1] ${AR} ${ISO}`;
      break;
    case 1:
      lines[i] = `${ANSI} ${FA}`;
      break;
    case 2:
      lines[i] = `${UR} ${OSC8}`;
      break;
    case 3:
      lines[i] = `${HOSTILE}${AR}`;
      break;
    default:
      lines[i] = `${ANSI} ${ISO} ${AR} /etc/bayan.conf`;
      break;
  }
}

// Warm up V8 JIT + WASM tier-up before measuring.
for (let i = 0; i < 50; i++) {
  engine.renderLine(lines[i % lines.length], { cols: 120, flags: DEFAULT_SAFE_FLAGS });
}

const times = new Float64Array(N);
for (let i = 0; i < N; i++) {
  const t0 = performance.now();
  const rendered = engine.renderLine(lines[i], { cols: 120, flags: DEFAULT_SAFE_FLAGS });
  times[i] = performance.now() - t0;
  if (i % 5 === 3) {
    assert.ok(!rendered.includes("52;c;?"), "OSC 52 leaked during benchmark");
    assert.ok(!rendered.includes("LEAK") && !rendered.includes("DROP"), "DCS leaked during benchmark");
  }
}

const sorted = Float64Array.from(times).sort();
const p50 = sorted[Math.floor(N * 0.5)];
const p95 = sorted[Math.floor(N * 0.95)];
const p99 = sorted[Math.floor(N * 0.99)];
console.log(
  `bayan-wasm bench: lines=${N} p50=${p50.toFixed(3)}ms p95=${p95.toFixed(3)}ms p99=${p99.toFixed(3)}ms`
);
assert.ok(p95 < 1.0, `p95 latency ${p95.toFixed(3)}ms exceeded 1.0ms/line budget`);

// Adversarial 1-char streaming crawl equivalence (normal + alt-screen + hostile OSC 52).
const stream =
  lines.slice(0, 25).join("\r\n") +
  "\r\n\x1b[?1049h\x1b]52;c;?\x07ALT-SCREEN-OK\x1b[?1049l" +
  lines.slice(25, 50).join("\n") +
  "\n";

const wholeAddon = new BayanXtermRtlAddon(engine, { cols: 120, flags: DEFAULT_SAFE_FLAGS });
const wholeOut = wholeAddon.transformChunk(stream) + wholeAddon.flush();

const splitAddon = new BayanXtermRtlAddon(engine, { cols: 120, flags: DEFAULT_SAFE_FLAGS });
let splitOut = "";
for (const ch of stream) {
  splitOut += splitAddon.transformChunk(ch);
}
splitOut += splitAddon.flush();

assert.equal(splitOut, wholeOut, "1-char chunk-split output diverged from whole-chunk output");
assert.ok(splitOut.includes("\x1b[?1049hALT-SCREEN-OK\x1b[?1049l"), "alt-screen payload corrupted");
assert.ok(!splitOut.includes("52;c;?"), "OSC 52 leaked across alt-screen 1-char split");
assert.ok(
  engine.renderLine("لا", { flags: BayanFlags.DIR_RTL }) === "\ufefb",
  "Lam-Alef shaping check failed"
);
console.log("PASS: @bayan/xterm-rtl-addon p95 < 1ms/line & 1-char streaming invariance verified");
