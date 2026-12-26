// @bayan/xterm-rtl-addon — zero-dependency browser & Node.js adapter for
// Bayan v2's frozen wasip1/wasm ABI (cmd/bayan-wasm).

export const EXPECTED_ABI_VERSION = 2;

export const BayanFlags = Object.freeze({
  DIR_AUTO: 0,
  DIR_LTR: 1,
  DIR_RTL: 2,
  A11Y: 1 << 2,
  SANITIZE: 1 << 3,
  PASSTHROUGH: 1 << 4,
  BARRIERS: 1 << 5,
  PRESERVE_ANSI: 1 << 6,
});

export const DEFAULT_SAFE_FLAGS =
  BayanFlags.SANITIZE | BayanFlags.BARRIERS | BayanFlags.PRESERVE_ANSI;

// Minimal browser-compatible wasi_snapshot_preview1 stub (Go wasip1 reactor
// only needs fd_write/proc_exit/clock_time_get/random_get/environ/args stubs).
function createBrowserWasiImports(getMemory) {
  const noop = () => 0;
  return {
    wasi_snapshot_preview1: {
      args_get: noop,
      args_sizes_get: (argcPtr, argvBufSizePtr) => {
        const dv = new DataView(getMemory().buffer);
        dv.setUint32(argcPtr, 0, true);
        dv.setUint32(argvBufSizePtr, 0, true);
        return 0;
      },
      environ_get: noop,
      environ_sizes_get: (countPtr, bufSizePtr) => {
        const dv = new DataView(getMemory().buffer);
        dv.setUint32(countPtr, 0, true);
        dv.setUint32(bufSizePtr, 0, true);
        return 0;
      },
      clock_time_get: (_id, _precision, timePtr) => {
        const dv = new DataView(getMemory().buffer);
        dv.setBigUint64(timePtr, BigInt(Date.now()) * 1000000n, true);
        return 0;
      },
      fd_close: noop,
      fd_fdstat_get: noop,
      fd_prestat_get: () => 8, // EBADF
      fd_prestat_dir_name: () => 8,
      fd_read: () => 8,
      fd_seek: () => 8,
      fd_write: (_fd, iovsPtr, iovsLen, nwrittenPtr) => {
        const dv = new DataView(getMemory().buffer);
        let written = 0;
        for (let i = 0; i < iovsLen; i++) {
          written += dv.getUint32(iovsPtr + i * 8 + 4, true);
        }
        dv.setUint32(nwrittenPtr, written, true);
        return 0;
      },
      poll_oneoff: noop,
      proc_exit: (code) => {
        throw new Error(`bayan-wasm proc_exit(${code})`);
      },
      random_get: (bufPtr, bufLen) => {
        const out = new Uint8Array(getMemory().buffer, bufPtr, bufLen);
        if (globalThis.crypto?.getRandomValues) {
          globalThis.crypto.getRandomValues(out);
        } else {
          out.fill(0);
        }
        return 0;
      },
      sched_yield: noop,
    },
  };
}

/**
 * Instantiate the frozen Bayan v2 WASM reactor from raw bytes (ArrayBuffer or Uint8Array).
 * Works in both browsers (zero Node imports) and Node.js.
 */
export async function createBayanWasmEngine(wasmBytes) {
  let memory = null;
  const imports = createBrowserWasiImports(() => memory);
  const { instance } = await WebAssembly.instantiate(wasmBytes, imports);
  const api = instance.exports;
  memory = api.memory;
  if (typeof api._initialize === "function") {
    api._initialize();
  }
  const version = api.bayan_version();
  if (version !== EXPECTED_ABI_VERSION) {
    throw new Error(`bayan-wasm ABI mismatch: got v${version}, expected v${EXPECTED_ABI_VERSION}`);
  }

  const basePtr = api.bayan_buffer();
  const totalBytes = api.bayan_buffer_size();
  const half = Math.floor(totalBytes / 2);
  const srcPtr = basePtr;
  const dstPtr = basePtr + half;
  const maxSrc = half;
  const maxDst = totalBytes - half;

  const encoder = new TextEncoder();
  const decoder = new TextDecoder("utf-8", { fatal: true });

  return {
    version,
    maxInputBytes: maxSrc,
    maxOutputBytes: maxDst,

    renderLine(line, opts = {}) {
      if (typeof line !== "string") {
        throw new TypeError("line must be a string");
      }
      if (line.length === 0) {
        return "";
      }
      const cols = opts.cols ?? 80;
      const flags = opts.flags ?? DEFAULT_SAFE_FLAGS;
      if ((flags & 3) === 3) {
        throw new RangeError("invalid flags: DIR_LTR and DIR_RTL are mutually exclusive");
      }

      const encoded = encoder.encode(line);
      if (encoded.length > maxSrc) {
        throw new RangeError(`input ${encoded.length} bytes exceeds WASM buffer limit ${maxSrc}`);
      }

      const mem = new Uint8Array(api.memory.buffer);
      mem.set(encoded, srcPtr);
      const written = api.bayan_render_line(srcPtr, encoded.length, dstPtr, maxDst, cols, flags);
      if (written === -1) {
        throw new Error("bayan_render_line rejected invalid input, pointer, or flags");
      }
      if (written === -2) {
        throw new RangeError(`rendered output exceeded WASM output capacity (${maxDst} bytes)`);
      }
      return decoder.decode(new Uint8Array(api.memory.buffer, dstPtr, written));
    },
  };
}

/**
 * xterm.js ITerminalAddon adapter for Bayan v2 WASM.
 * Transforms line-buffered streaming output while passing alt-screen (?1049h..?1049l)
 * through with SANITIZE | PASSTHROUGH so full-screen TUIs never corrupt.
 */
export class BayanXtermRtlAddon {
  constructor(engine, opts = {}) {
    if (!engine || typeof engine.renderLine !== "function") {
      throw new TypeError("engine with renderLine() is required");
    }
    this._engine = engine;
    this._cols = opts.cols ?? 80;
    this._flags = opts.flags ?? DEFAULT_SAFE_FLAGS;
    this._pending = "";
    this._inAltScreen = false;
    this._terminal = null;
    this._disposables = [];
  }

  activate(terminal) {
    this._terminal = terminal;
    if (typeof terminal?.cols === "number" && terminal.cols > 0) {
      this._cols = terminal.cols;
    }
    if (typeof terminal?.onResize === "function") {
      const d = terminal.onResize(({ cols }) => {
        if (cols > 0) this._cols = cols;
      });
      if (d) this._disposables.push(d);
    }
  }

  dispose() {
    for (const d of this._disposables) {
      if (typeof d?.dispose === "function") d.dispose();
    }
    this._disposables = [];
    this._pending = "";
    this._terminal = null;
  }

  renderLine(line, opts = {}) {
    return this._engine.renderLine(line, {
      cols: opts.cols ?? this._cols,
      flags: opts.flags ?? this._flags,
    });
  }

  /**
   * Transform a streaming chunk (preserving line endings and buffering partial
   * lines and split escape sequences across arbitrary chunk boundaries).
   * Call flush() at stream EOF.
   */
  transformChunk(chunk) {
    if (!chunk) return "";
    let data = this._pending + chunk;
    this._pending = "";
    let out = "";

    while (data.length > 0) {
      if (this._inAltScreen) {
        const { ready, rest, exited } = splitAltChunk(data);
        if (ready.length > 0) {
          out += this._engine.renderLine(ready, {
            cols: 0,
            flags: BayanFlags.PASSTHROUGH | BayanFlags.SANITIZE,
          });
        }
        if (exited) {
          this._inAltScreen = false;
          data = rest;
          continue;
        }
        this._pending = rest;
        return out;
      }

      const enterIdx = data.indexOf("\x1b[?1049h");
      const nlIdx = data.indexOf("\n");

      if (enterIdx >= 0 && (nlIdx < 0 || enterIdx < nlIdx)) {
        const before = data.slice(0, enterIdx);
        if (before) {
          out += this.renderLine(before);
        }
        this._inAltScreen = true;
        out += "\x1b[?1049h";
        data = data.slice(enterIdx + 8);
        continue;
      }

      if (nlIdx < 0) {
        this._pending = data;
        break;
      }

      const hasCR = nlIdx > 0 && data[nlIdx - 1] === "\r";
      const line = data.slice(0, hasCR ? nlIdx - 1 : nlIdx);
      out += (line.length > 0 ? this.renderLine(line) : "") + (hasCR ? "\r\n" : "\n");
      data = data.slice(nlIdx + 1);
    }
    return out;
  }

  flush() {
    if (!this._pending) return "";
    const rest = this._pending;
    this._pending = "";
    if (this._inAltScreen) {
      return this._engine.renderLine(rest, {
        cols: 0,
        flags: BayanFlags.PASSTHROUGH | BayanFlags.SANITIZE,
      });
    }
    return this.renderLine(rest);
  }
}

// Hold incomplete trailing ESC sequences in alt-screen so 1-byte chunk splits
// never tear apart OSC 52, CSI 21 t, or alt-screen exit (\x1b[?1049l).
function splitAltChunk(data) {
  const exitIdx = data.indexOf("\x1b[?1049l");
  if (exitIdx >= 0) {
    return { ready: data.slice(0, exitIdx + 8), rest: data.slice(exitIdx + 8), exited: true };
  }
  const escIdx = data.lastIndexOf("\x1b");
  if (escIdx < 0) {
    return { ready: data, rest: "", exited: false };
  }
  const tail = data.slice(escIdx);
  if (isCompleteEsc(tail)) {
    return { ready: data, rest: "", exited: false };
  }
  return { ready: data.slice(0, escIdx), rest: tail, exited: false };
}

function isCompleteEsc(seq) {
  if (seq.length < 2) return false;
  const ch = seq[1];
  if (ch === "[") {
    for (let i = 2; i < seq.length; i++) {
      const c = seq.charCodeAt(i);
      if (c >= 0x40 && c <= 0x7e) return true;
    }
    return false;
  }
  if (ch === "]") {
    return seq.includes("\x07", 2) || seq.includes("\x1b\\", 2);
  }
  if (ch === "P" || ch === "_" || ch === "^" || ch === "X") {
    return seq.includes("\x1b\\", 2);
  }
  return true;
}

const BIDI_OVERRIDE_RE = /[\u202A-\u202E]/g;
const BIDI_FORMAT_RE = /[\u202A-\u202E\u2066-\u2069\u200E\u200F\u061C]/g;

/**
 * Prepare a single logical UTF-8 Arabic/Persian/Urdu/Pashto line for fixed-glyph
 * JS PDF generators (pdf-lib, jsPDF, pdfmake) using the frozen Bayan v2 WASM ABI.
 * Strips hostile RLO overrides before shaping and removes invisible BiDi format
 * controls from visual output so PDF fonts never render tofu boxes.
 */
export function shapeDocumentLine(engine, line, opts = {}) {
  if (!engine || typeof engine.renderLine !== "function") {
    throw new TypeError("engine with renderLine() is required");
  }
  if (!line) return "";
  const clean = String(line).replace(BIDI_OVERRIDE_RE, "");
  if (!clean) return "";
  const flags = opts.flags ?? (BayanFlags.SANITIZE | BayanFlags.BARRIERS);
  const rendered = engine.renderLine(clean, { cols: opts.cols ?? 0, flags });
  return rendered.replace(BIDI_FORMAT_RE, "");
}

/**
 * Wrap logical text to maxCols FIRST (preventing vertical line inversion), then
 * shape and reorder each wrapped line for PDF/invoice rendering.
 */
export function wrapAndShapeDocument(engine, text, maxCols, opts = {}) {
  if (!text) return [];
  const rawLines = String(text).replace(/\r\n/g, "\n").split("\n");
  const out = [];
  for (const raw of rawLines) {
    if (!maxCols || maxCols <= 0) {
      out.push(shapeDocumentLine(engine, raw, opts));
      continue;
    }
    const words = raw.trim().split(/\s+/).filter(Boolean);
    if (words.length === 0) {
      out.push("");
      continue;
    }
    let cur = "";
    for (const word of words) {
      if (!cur) {
        cur = word;
      } else if (cur.length + 1 + word.length <= maxCols) {
        cur += " " + word;
      } else {
        out.push(shapeDocumentLine(engine, cur, opts));
        cur = word;
      }
    }
    if (cur) out.push(shapeDocumentLine(engine, cur, opts));
  }
  return out;
}
