[English](../../README.md) | [العربية](./README.ar.md) | [فارسی](./README.fa.md) | [اردو](./README.ur.md) | [کوردی](./README.ckb.md) | **پښتو**

<div dir="rtl">

# Bayan v2 (`bayan-v2`)

د خالص **Go (`CGO_ENABLED=0`)** **Unicode 18.0.0 UAX #9** دوه‌اړخیز او د **8 عربي/فارسي لیکدود** ژبو لپاره ټرمینل پراکسي، Go SDK، او WebAssembly انجن — پرته له WSL2 او پرته له بهرني C کتابتونونو.

## ملاتړ شوې ژبې (8 لیکدودونه)

| ژبه | اصلي نوم | کوډ | تایید شوي ځانګړي توري |
| --- | --- | --- | --- |
| پښتو | پښتو | `ps` | `ې` |
| عربي | العربية | `ar` | `ا–ي`، لام الف (`لا لأ لإ لآ`)، حرکات (`JoinT`) |
| فارسي | فارسی | `fa` | `پ چ ژ گ ک ی` |
| اردو | اردو | `ur` | `ٹ ڈ ڑ ں ھ ہ ے ۓ` |
| کردي (سوراني) | کوردی | `ckb` | `پ چ ژ گ ۆ ێ` |
| سندهي | سنڌي | `sd` | `ٺ ٻ ٿ ڀ ڃ ڄ ڇ ڌ ڍ ڊ ڦ ڱ ڳ ڻ` |
| ایغور | ئۇيغۇرچە | `ug` | `ڭ ۆ ۇ ۈ ۋ ې` |
| جاوي | جاوي | `ms-Arab` | `ڤ` |

## چټک پیل

</div>

```bash
# نصبول (Go 1.26+)
go install github.com/Mido191020/bayan-v2/cmd/bayan-v2@latest

# په ټرمینل کې چلول
bayan-v2 pwsh
bayan-v2 bash
bayan-v2 doctor
```

```go
logical := "پښتو او Bayan v2!"
visual := bidi.Reorder(shaper.Shape(logical), bidi.DirAuto)
```

<div dir="rtl">

## مهمې ځانګړتیاوې

- یوازینی فایل (`CGO_ENABLED=0`) د Windows (ConPTY)، Linux، macOS، او براوزر (`wasip1/wasm`) لپاره.
- د ANSI رنګونو، `OSC 8` لینکونو، او ټرمینل جدولونو (`│`) بشپړ ساتنه.
- د بشپړو معلوماتو لپاره [انګلیسي README](../../README.md) وګورئ.

</div>
