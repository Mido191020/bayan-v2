[English](../../README.md) | [العربية](./README.ar.md) | [فارسی](./README.fa.md) | [اردو](./README.ur.md) | **کوردی** | [پښتو](./README.ps.md)

<div dir="rtl">

# Bayan v2 (`bayan-v2`)

بزوێنەری خاوێنی **Go (`CGO_ENABLED=0`)** بۆ ئەلگۆریتمی دووئاراستەی **Unicode 18.0.0 UAX #9** و شێوەکردنی پیتەکان بۆ **٨ زمانی ڕێنووسی عەرەبی/فارسی** — وەک CLI، کتێبخانەی Go SDK و WebAssembly بەبێ WSL2.

## زمانە پشتگیریکراوەکان (٨ ڕێنووس)

| زمان | ناوی ڕەسەن | کۆد | پیتە تایبەتە پشتڕاستکراوەکان |
| --- | --- | --- | --- |
| کوردی (سۆرانی) | کوردی | `ckb` | `پ چ ژ گ ۆ ێ` |
| عەرەبی | العربية | `ar` | `ا–ي`، لام ئەلف (`لا لأ لإ لآ`)، حەرەکات (`JoinT`) |
| فارسی | فارسی | `fa` | `پ چ ژ گ ک ی` |
| ئوردوو | اردو | `ur` | `ٹ ڈ ڑ ں ھ ہ ے ۓ` |
| پەشتۆ | پښتو | `ps` | `ې` |
| سندی | سنڌي | `sd` | `ٺ ٻ ٿ ڀ ڃ ڄ ڇ ڌ ڍ ڊ ڦ ڱ ڳ ڻ` |
| ئویغوور | ئۇيغۇرچە | `ug` | `ڭ ۆ ۇ ۈ ۋ ې` |
| جاوی | جاوي | `ms-Arab` | `ڤ` |

## دەستپێکی خێرا

</div>

```bash
# دامەزراندن (Go 1.26+)
go install github.com/Mido191020/bayan-v2/cmd/bayan-v2@latest

# بەکارهێنان لە تێرمیناڵدا
bayan-v2 pwsh
bayan-v2 bash
bayan-v2 doctor
```

```go
logical := "سڵاو لە Bayan v2!"
visual := bidi.Reorder(shaper.Shape(logical), bidi.DirAuto)
```

<div dir="rtl">

## تایبەتمەندییەکان

- فایلی تاک (`CGO_ENABLED=0`) بۆ Windows (ConPTY)، Linux، macOS و وێبگەڕ (`wasip1/wasm`).
- پاراستنی کۆدەکانی ANSI، ڕەنگەکان و خشتەی تێرمیناڵ (`│`).
- بۆ زانیاری زیاتر سەردانی [README ـی ئینگلیزی تەواو](../../README.md) بکە.

</div>
