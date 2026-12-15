> **Precedence Rule:** When this specification and existing repository code disagree, follow the conventions in the existing repository code and report each inconsistency.

# 01 — Canonical Traps & Bans (Unified)

Merged from `02_TRAPS_AND_BANS.md`, `02_TRAPS_AND_BANS_v2.md`, and `docs_bayan/02_TRAPS_AND_BANS.md`, with `C01–C32` and the 4 locked resolutions applied.

## 1. Unicode, BiDi & Shaping Bans
- **Never run `NFKC`/`NFKD`** on terminal output, `pkg/shaper` output, or before visual→logical clipboard reversal: expands `U+FEFB`→`ل`+`ا`, flips `ولا`→`وال`, explodes `U+FDFA`. Use `NFC`-only on logical input pre-shaping (macOS APFS NFD). `[R28, R1031, R1528]` `[Enforce: T]`
- **Never gate BiDi fast-path on `ContainsArabic`/`R`/`AL` presence:** `bc=AN` (`AN ON AN`) and directional controls still require UAX #9 (`UTC #189 L2/26-235`); only pure-ASCII 8-byte SWAR (`<0x80`) is a safe skip. `[Gap 2, R64, R1371]` `[Enforce: T]`
- **Never hand-parse raw `ArabicShaping.txt` or use Go 1.24 `unicode` stdlib (`15.0.0`):** Pin UCD **`18.0.0`**; parse `DerivedJoiningType.txt` (captures derived `T` and all 7 `Joining_Type=C` codepoints: `U+0640, U+07FA, U+0883..0885, U+180A, U+200D`) + `DerivedBidiClass.txt` (`# @missing: 0860..08FF -> AL`). Zero `rivo/uniseg` in core. `[C10, R66, R531]` `[Enforce: T]`
- **Never conflate Perso-Arabic/Quranic classes:** `U+0660–0669`=`AN` vs `U+06F0–06F9`=`EN`; `U+061C` (`ALM`, `AL`) ≠ `U+200F` (`RLM`, `R`); `U+060C`=`CS` vs `U+061B`/`U+061F`=`AL`; `U+06E5`/`06E6`=`Lm` width `1` (not `Mn` `0`); `U+0649`=`D`; `U+06D5`/`U+06D2`=`R`; `U+06CC`→`FBFC–FBFF` (never `U+064A`); `U+06A9`≠`U+0643`; `U+FDFD`=`AL` width `1` (`FlagWideAnomaly`); `U+06DD`/`U+0600–0605`=`AN` width `1` (never stripped). `[C01–C07, R105, R532–533, R1034, R1611–1613, R1848]` `[Enforce: T]`
- **Never reverse by codepoint:** Reverse by `UAX #29` Rev 47 grapheme cluster (keeps `Mn` marks glued, preserves flag pairs `🇪🇬` and ZWJ/skin-tone/keycap emoji). `[R32–33, R80, R1362–1364]` `[Enforce: T]`
- **Never skip `T` marks in `Lam+Alef` lookahead or ignore `-1` collapse:** `ل+[Mn*]+ا`→`U+FEF5–FEFC` (`2→1` cells); compensate `+1` space in `│`-tables. `[R1443, R1521, R1840]` `[Enforce: T]`
- **Never blanket-flag `U+FB50–FDFF` as pre-shaped or L4-mirror `U+FD3E`/`U+FD3F`:** `35.6%` FP; `FD3E`/`FD3F` have `Bidi_Mirrored=No`. `[R42, R1727]` `[Enforce: T]`
- **Never emit `?`/`U+FFFD`/`0x0000` for unmapped Extended Arabic** (`0750–077F`, `0870–08FF`, `10EC0–10EFF`, Kurdish `U+06CE`/`06B5`, Jawi `U+06AC`/`06BD`): pass base codepoints verbatim. `[R534–535, R1843, R1869]` `[Enforce: T]`
- **Never use unbounded BiDi stacks, paragraph-scope `L1`, or plain UAX #9 over structured tokens:** Cap `MaxDepth=125`, `MaxBrackets=63` (separate `overflow_isolate_count`/`overflow_embedding_count`); run `X1–I2` per paragraph, `L1–L4` per wrapped visual line; isolate URLs/paths/flags/dates/`code` via linear `O(n)` `LRI..PDI`; force `width=1` on `U+2500–257F` box-drawing. `[R97, R236, R262, R551–552, R1348, R1493–1495]` `[Enforce: T,F]`

## 2. VT & Streaming Parser Bans
- **Never dispatch raw 8-bit `C1` (`0x80–0x9F`) before UTF-8 decode:** `0x9C` (`ST`) is byte 2 of `U+061C` (`0xD8 0x9C`), `U+065C`, `U+069C`, `U+06DC`; recognize only 7-bit `ESC \`/`ESC [` (+`BEL` for OSC) with a 3-byte UTF-8 carryover. `[R671, R1367, R1828]` `[Enforce: T,F]`
- **Never parse CSI params unbounded or use regexes for ANSI:** Clamp values to `65535`, `<=16` params (`32` for SGR, `<=6` colon subparams), `<=2` intermediates; support ITU T.416 colon SGR (`38:2::R:G:B`, `4:3`, `58:2`), `SGR 22` dual Bold+Dim reset, `BCE`. `[C23, R62, R674, R1351–1355, R1719]` `[Enforce: T,F]`
- **Never buffer `CSI ? 2026 h..l` without a `1 s` watchdog + resize reset.** `[C18, R222, R472]` `[Enforce: T (synctest)]`
- **Never UTF-8-decode/BiDi/buffer `DCS`(Sixel)/`APC`(Kitty)/`PM`/`SOS`/`OSC 1337`:** Stream verbatim (`<=2 MiB`), abort on `CAN 0x18`/`SUB 0x1A`; execute C0 mid-CSI without resetting params. `[C17, R228, R672–675, R1829]` `[Enforce: T,F]`
- **Never honor `OSC 52 ; c ; ?` reads, `ENQ` (`0x05`), or `CSI 21 t`:** Block reads unconditionally; child `OSC 52` writes stream `<=2 MiB`; `Ctrl+Y` writes `<=100 KiB` + Win32 fallback. `[C15–C16, R401–402, R1008, R1382, R1547]` `[Enforce: T]`
- **Never ignore `DECSTBM`/`DECSLRM` cursor-home, `pendingWrap` (`xenl`), bare `\r`, `REP` (`<=65535` + re-shape), `DECSTR`/`RIS`, or `WIDE_CHAR`+`Spacer` atomicity.** `[C14, R265, R273, R403–404, R1007, R1015, R1532–1540, R1711]` `[Enforce: T,F]`
- **Never shape/reorder `OSC 0/2` titles or `OSC 9/99/777` notifications** (keep logical UTF-8, strip C0/C1 per `CWE-150`); never rewrite `stdin` (`9001`, `1006`, Kitty `CSI u`, `200~/201~`); block `OSC 10/11/12 ?` / `DECRQM` `<=50 ms` async. `[R44, R154–155, R455, R1081, R1655, R1824]` `[Enforce: T]`
- **Never allow unbounded combining marks or unfinished lines:** Cap Zalgo marks at **`16`** default (configurable `4..16`), unfinished lines at `1 MiB`, close unbalanced `RLO`/`LRO` (`CVE-2021-42574`) at EOL. `[C09, R38, R166, R180]` `[Enforce: T,F]`

## 3. Windows ConPTY & Unix PTY Bans
- **Never call `ClosePseudoConsole` without concurrently draining output + `CancelIoEx` (`5 s` watchdog):** Deadlocks pre-build 26100; closing a handle does not wake sync `ReadFile`. `[R52, R321, R1023, R1185, R1311, R1315]` `[Enforce: T (windows CI)]`
- **Never default `PSEUDOCONSOLE_INHERIT_CURSOR` (`0x1`):** Use `dwFlags=0` (avoids `CSI 6 n` startup hang). `[R251, R1312, R1739]` `[Enforce: T]`
- **Never call `GetExitCodeProcess` before `WaitForSingleObject` (`STILL_ACTIVE=259` trap)** or exit before draining pipe to EOF. `[R328, R1022, R1316]` `[Enforce: T]`
- **Never mark parent pipe ends inheritable (`bInheritHandle=FALSE`)** or assign Job Object after child runs (`CREATE_SUSPENDED` → `AssignProcessToJobObject(KILL_ON_JOB_CLOSE | BREAKAWAY_OK)` → `ResumeThread`; `--strict-job` omits breakaway). `[C32, R91, R323, R1634, R1731–1732]` `[Enforce: T]`
- **Never omit `EXTENDED_STARTUPINFO_PRESENT | CREATE_UNICODE_ENVIRONMENT`**, never use `CREATE_NO_WINDOW`/`DETACHED_PROCESS`, never pack `COORD` backwards (`uintptr(rows<<16|cols)`, clamped `>=1×1`). `[R260, R325, R426, R1633, R1739]` `[Enforce: T]`
- **Never leave `ENABLE_PROCESSED_INPUT` set**, never clear `ENABLE_QUICK_EDIT_MODE` without `ENABLE_EXTENDED_FLAGS` (`0x0080`), never rely on `defer` alone (use `SetConsoleCtrlHandler` + `recover()` + `--reset-tty`), never set only `SetConsoleOutputCP(65001)` without `SetConsoleCP(65001)`. `[R67, R252–257, R611–612, R1319, R1749]` `[Enforce: T]`
- **Never route `.cmd`/`.bat` shims through `cmd /c` string concat** (use `SysProcAttr.CmdLine` `2N`-backslash quoting); never trust `GetConsoleMode` alone for `isatty` (check `\msys-*-pty` + `RtlGetVersion >= 17763`). `[R381, R1421, R1571, R1632, R1636, R1735]` `[Enforce: T]`
- **Unix PTY:** Never treat Linux `EIO` (`errno 5`) as fatal; process `n>0` before `err`; close parent slave FD post-`Start()`; use `O_NONBLOCK` + `IUTF8` + `Setsid`+`Setctty`+`Pdeathsig`; use `TCSADRAIN` (never `TCSAFLUSH`); clear `IXON`/`IEXTEN`/`ISIG`/`VDSUSP`; retry `EINTR`; forward `Xpixel`/`Ypixel` (`0×0`→`80×24`). `[R371–373, R1321–1327, R1642, R1743–1750]` `[Enforce: T]`

## 4. Build, Packaging & Agent Scope Bans
- **Never strip Windows `.exe` with `-s -w`, UPX, garble, or `-H=windowsgui`:** Triggers Defender `Wacatac!ml` & breaks crash symbolization; embed `go-winres` `.syso`. `[C30, R581–582, R1572]` `[Enforce: L]`
- **Never use `setx` in `install.ps1`** (1024-char truncation): use `[Environment]::SetEnvironmentVariable(...,"User")`. `[R1171]` `[Enforce: L]`
- **Never use `bufio.Scanner`** (`64 KiB` `ErrTooLong`), `syscall.NewLazyDLL`/`windows.NewLazyDLL` (`CWE-427` — use `windows.NewLazySystemDLL`), `GOMEMLIMIT` hardcoding, `>64 KiB` `sync.Pool` returns, `init()`, `//go:linkname`, `net/http`, `fmt.Print*` in core, `os.Exit` outside `main`, or `unsafe` outside `internal/pty`/`internal/conpty`. `[C25, R382, R421, R501–503, R1384, R1477, R1697]` `[Enforce: L]`
- **Never double-wrap or corrupt pipes:** Export `BAYAN_ACTIVE=1` (`WSLENV=BAYAN_ACTIVE/u`); bypass on `BAYAN_ACTIVE=1`, `!isatty`, `TERM=dumb`, `CI=true`; propagate exact child exit code (`126`/`127` spawn-only). `[R247, R331, R387, R1305, R1470]` `[Enforce: T]`
- **Never trust `SPI_GETSCREENREADER` alone:** Also detect `Narrator.exe`/`nvda.exe`; never fight Layer A (`PSReadLine` internal buffer, native mouse-drag selection, Nastaliq). `[R19, R213, R792, R1507]` `[Enforce: T]`
