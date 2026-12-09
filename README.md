# cldrfmt

`cldrfmt` is a Go library for locale-aware formatting
according to the Unicode Common Locale Data Repository
(CLDR): dates and times, numbers, currencies, relative
time spans, units, lists, and durations. Formatting
follows the LDML pattern language (UTS #35) and CLDR
data for the requested locale.

## Status

Version 0.3.0. Implemented for 64 locales (see
[docs/api.md](docs/api.md)):

- date and time formatting and parsing from LDML
  patterns and the four CLDR standard styles, with
  skeleton matching (`BestPattern`);
- number formatting and parsing: decimal, percent,
  currency, accounting, scientific, and compact forms
  from CLDR patterns or compiled LDML patterns;
- relative time formatting in long, short, and narrow
  styles, including weekday forms;
- unit formatting for the CLDR unit catalog (234
  units) at long, short, and narrow widths, including
  compound units and measure sequences;
- list formatting for the standard, or, and units
  list types at wide, short, and narrow widths;
- duration formatting, unit-based and digital
  (h:mm:ss);
- plural rule evaluation for cardinal and ordinal
  rules.

Formatting and parsing output is verified against ICU
reference behavior. Performance measurements are in
[performance.md](performance.md). The API is unstable
until version 1.0.0; breaking changes may occur in any
0.x release.

## Installation

```
go get github.com/Reim-developer/cldrfmt
```

Requires Go 1.24 or later. The library has no
dependencies outside the standard library.

## Documentation

- [docs/api.md](docs/api.md) — API reference: locale
  model, date and time formatting, number formatting,
  relative time, unit formatting, list formatting,
  duration formatting, plural rules, errors, and
  conformance.
- [CHANGELOG.md](CHANGELOG.md) — user-visible changes per
  release.

## License

Apache-2.0. See [LICENSE](LICENSE). Attribution
requirements are in [NOTICE](NOTICE): recipients must
reproduce the attribution notices there as required by
Section 4(d) of the Apache License.
