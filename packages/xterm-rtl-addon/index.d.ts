export declare const EXPECTED_ABI_VERSION: 2;

export declare const BayanFlags: Readonly<{
  DIR_AUTO: 0;
  DIR_LTR: 1;
  DIR_RTL: 2;
  A11Y: 4;
  SANITIZE: 8;
  PASSTHROUGH: 16;
  BARRIERS: 32;
  PRESERVE_ANSI: 64;
}>;

export declare const DEFAULT_SAFE_FLAGS: number;

export interface RenderOptions {
  cols?: number;
  flags?: number;
}

export interface BayanWasmEngine {
  readonly version: number;
  readonly maxInputBytes: number;
  readonly maxOutputBytes: number;
  renderLine(line: string, opts?: RenderOptions): string;
}

export interface XtermLikeTerminal {
  cols?: number;
  onResize?(listener: (size: { cols: number; rows: number }) => void): { dispose(): void } | void;
}

export declare function createBayanWasmEngine(
  wasmBytes: BufferSource,
): Promise<BayanWasmEngine>;

export declare class BayanXtermRtlAddon {
  constructor(engine: BayanWasmEngine, opts?: RenderOptions);
  activate(terminal: XtermLikeTerminal): void;
  dispose(): void;
  renderLine(line: string, opts?: RenderOptions): string;
  transformChunk(chunk: string): string;
  flush(): string;
}

export declare function shapeDocumentLine(
  engine: BayanWasmEngine,
  line: string,
  opts?: RenderOptions,
): string;

export declare function wrapAndShapeDocument(
  engine: BayanWasmEngine,
  text: string,
  maxCols: number,
  opts?: RenderOptions,
): string[];
