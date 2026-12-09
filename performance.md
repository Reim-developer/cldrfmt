# Performance

This document substantiates the performance claims of
cldrfmt with measured numbers. Benchmarks use the Go
standard `testing.B` harness. Numbers are medians of
three runs at 200,000 iterations on a 4-vCPU Linux VM
(Go 1.27.5). Reproduce with:

```
go test -run XXX -bench . -benchtime 200000x -count 3 ./...
```

## Claims

1. Locale date formatting is within 2× of the standard
   library's English-only `time.Format` on comparable
   output.
2. Locale number formatting is faster than
   `golang.org/x/text/message` formatted output for the
   same value.
3. Formatters are immutable and allocation-light on
   the append paths; no goroutines or locks are taken
   during formatting.

## Date and time

Full-date formatting, en-US. `time.Format` formats
English month and weekday names only; cldrfmt and
golocales format full CLDR locale data.

| Implementation | ns/op |
|---|---|
| `time.Format` (English layout) | 443 |
| cldrfmt `FormatDate` (Full) | 781 |
| golocales `FormatDateFull` | 751 |

cldrfmt package benchmarks:

| Benchmark | ns/op |
|---|---|
| `FormatDate` (Full, en-US) | 827 |
| `AppendFormat` (compiled pattern) | 632 |
| `Format` (compiled pattern) | 1,357 |
| `BestPattern` (cached) | 1,367 |
| `Parse` (named fields) | 2,839 |
| `Parse` (numeric fields) | 648 |
| `Parse` (zone name) | 8,582 |

A first `BestPattern` lookup for a locale and skeleton
costs approximately 0.45 ms; results are cached, and
repeat lookups take the cached path above.

## Numbers

Decimal formatting of a grouped value, en-US:

| Implementation | ns/op |
|---|---|
| cldrfmt `Format` (decimal) | 1,627 |
| `x/text/message` `%f` | 2,092 |

cldrfmt package benchmarks:

| Benchmark | ns/op |
|---|---|
| `DecimalFormat` | 1,320 |
| `DecimalAppendFormat` | 1,435 |
| `CurrencyFormat` | 2,203 |
| `CompactFormat` | 2,989 |
| `DecimalParse` | 724 |
| `CurrencyParse` | 986 |
| `PercentParse` | 974 |
| `ScientificParse` | 1,475 |
| `CompactParse` | 2,185 |
| `DecimalParseExact` | 761 |

## Plural rules and relative time

| Benchmark | ns/op |
|---|---|
| plural `Select` (string) | 1,044 |
| plural `SelectFloat` | 2,049 |
| relativetime `Format` | 663 |
| relativetime `FormatNumeric` | 2,788 |
| relativetime `FormatDirectional` | 1,466 |

## Method

Cross-library numbers were measured in a separate
module importing cldrfmt, `golang.org/x/text` v0.44.0,
and `github.com/bep/golocales` v0.4.0, with identical
inputs per benchmark. Package benchmarks ship in the
repository and run with the command above.
