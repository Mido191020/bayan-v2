[English](../../README.md) | [العربية](./README.ar.md) | [فارسی](./README.fa.md) | **اردو** | [کوردی](./README.ckb.md) | [پښتو](./README.ps.md)

<div dir="rtl">

# Bayan v2 (`bayan-v2`)

خالص **Go (`CGO_ENABLED=0`)** **Unicode 18.0.0 UAX #9** بائی ڈائریکشنل اور **8 فارسی/عربی رسم الخط** کی زبانوں کے لیے ٹرمینل پراکسی، Go SDK اور WebAssembly انجن — WSL2 یا کسی C لائبریری کے بغیر۔

## معاون زبانیں (8 رسم الخط)

| زبان | اصل نام | کوڈ | تصدیق شدہ مخصوص حروف |
| --- | --- | --- | --- |
| اردو | اردو | `ur` | `ٹ ڈ ڑ ں ھ ہ ے ۓ` |
| فارسی | فارسی | `fa` | `پ چ ژ گ ک ی` |
| عربی | العربية | `ar` | `ا–ي`، ہمزہ اشکال، لام الف (`لا لأ لإ لآ`)، اعراب (`JoinT`) |
| کردش (سورانی) | کوردی | `ckb` | `پ چ ژ گ ۆ ێ` |
| پشتو | پښتو | `ps` | `ې` |
| سندھی | سنڌي | `sd` | `ٺ ٻ ٿ ڀ ڃ ڄ ڇ ڌ ڍ ڊ ڦ ڱ ڳ ڻ` |
| اویغور | ئۇيغۇرچە | `ug` | `ڭ ۆ ۇ ۈ ۋ ې` |
| جاوی | جاوي | `ms-Arab` | `ڤ` |

## فوری آغاز

</div>

```bash
# انسٹالیشن (Go 1.26+)
go install github.com/Mido191020/bayan-v2/cmd/bayan-v2@latest

# ٹرمینل میں چلائیں
bayan-v2 pwsh
bayan-v2 bash
bayan-v2 doctor
```

```go
logical := "پاکستان اور Bayan v2 — 2026"
visual := bidi.Reorder(shaper.Shape(logical), bidi.DirAuto)
```

<div dir="rtl">

## نمایاں خصوصیات

- سنگل اسٹ্যাটک بائنری (`CGO_ENABLED=0`) برائے Windows (ConPTY)، Linux، macOS اور براؤزر (`wasip1/wasm`)۔
- ANSI رنگ، `OSC 8` لنکس اور ٹرمینل ٹیبلز (`│`) مکمل طور پر محفوظ رہتے ہیں۔
- مکمل تفصیلات اور حدود کے لیے [مکمل انگریزی README](../../README.md) دیکھیں۔

</div>
