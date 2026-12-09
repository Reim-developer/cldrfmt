# API reference

This document specifies the public API of cldrfmt. It is
the normative reference for the library's behavior;
[README.md](../README.md) is an overview only.

Data tables are generated from Unicode CLDR 49.0.0.
The supported locales are: en-US, en-GB, vi-VN, de-DE,
fr-FR, es-ES, it-IT, pt-BR, ru-RU, uk-UA, pl-PL, nl-NL,
sv-SE, ja-JP, ko-KR, zh-CN, zh-TW, ar-EG, hi-IN, th-TH.

## Locale model

A locale is identified by a BCP 47 language tag
(RFC 5646). The `locale` package parses tags and resolves
them to supported locales using CLDR inheritance and
likely-subtag rules (UTS #35, Part 1, Section 4).
Underscores are accepted as subtag separators.

- `locale.Parse(tag string) (Locale, error)` parses and
  resolves a tag. It returns `ErrInvalidTag` for
  malformed tags and `ErrUnsupportedLocale` for
  well-formed tags outside the supported set.
- `locale.MustParse(tag string) Locale` is Parse for
  static tags; it panics on error.
- `locale.Supported() []string` returns the supported
  BCP 47 tags.
- `Locale.Tag()` returns the resolved tag;
  `Locale.Valid()` reports whether the value came from
  a successful Parse.

Resolution maximizes the tag with CLDR likely subtags,
then applies CLDR locale inheritance (parentLocales
overrides, then script and region truncation) to select
a supported locale.

## Date and time formatting

The `datetime` package formats `time.Time` values with
LDML date field patterns (UTS #35, Part 4). The
calendar is the proleptic Gregorian calendar; calendar
fields and the zone offset are taken from the
`time.Time` value as given, including its location.
The package does not import `time/tzdata`; location
data is the caller's responsibility.

### Pattern compilation

`datetime.Compile(loc locale.Locale, pattern string)
(*Formatter, error)` compiles a pattern. A compiled
`Formatter` is safe for concurrent use.

- `Formatter.Format(t time.Time) string` formats t.
- `Formatter.AppendFormat(dst []byte, t time.Time)
  []byte` appends the formatted time to dst.
- `Formatter.Pattern()` and `Formatter.Locale()` return
  the compilation inputs.

Text between single quotes is literal; two adjacent
quotes (`''`) produce one literal quote. An unterminated
quoted literal is an error. Unquoted ASCII letters must
be supported field symbols; a run of one letter forms a
single field whose count selects the width. Unsupported
field symbols (for example `Q`, `w`, `v`, `V`) are an
error. Compilation failures return a `*PatternError`
carrying the pattern, the byte offset of the failure,
and a message; it matches `ErrInvalidPattern` with
`errors.Is`.

### Field symbols

| Symbol | Meaning | Count semantics |
| --- | --- | --- |
| `G` | Era | 1-3 abbreviated, 4 wide, 5 narrow |
| `y` | Year of era | 2 = two-digit year; otherwise zero-padded to count |
| `Y` | Week year (extended year) | as `y`; year 0 renders as 0 |
| `M` | Month (format) | 1-2 numeric, 3 abbreviated, 4 wide, 5 narrow |
| `L` | Month (stand-alone) | as `M` |
| `d` | Day of month | zero-padded to count |
| `D` | Day of year | zero-padded to count |
| `E` | Weekday (format) | 1-3 abbreviated, 4 wide, 5 narrow, 6 short |
| `e` | Local weekday | 1-2 numeric (1 = first day of week), 3-6 as `E` |
| `c` | Stand-alone weekday | 1-2 numeric (not zero-padded), 3-6 as `E` stand-alone |
| `a` | am/pm marker | 1-3 abbreviated, 4 wide, 5 narrow |
| `B` | Flexible day period | 1-3 abbreviated, 4 wide, 5 narrow |
| `h` | Hour 1-12 | zero-padded to count |
| `H` | Hour 0-23 | zero-padded to count |
| `K` | Hour 0-11 | zero-padded to count |
| `k` | Hour 1-24 | zero-padded to count |
| `m` | Minute | zero-padded to count |
| `s` | Second | zero-padded to count |
| `S` | Fractional second | count digits, truncated |
| `z` | Specific non-location zone name | 1-3 short, 4 long |
| `Z` | ISO 8601 zone offset / localized GMT | 1-3 basic, 4 localized GMT long, 5 extended |
| `X` | ISO 8601 zone offset | 1-5 by precision; zero renders as `Z` |
| `x` | ISO 8601 zone offset | as `X`; zero renders as a numeric offset |

Numeric fields use the locale's numbering system
digits. ISO 8601 offsets (`Z` counts 1-3 and 5, `X`,
`x`) always use ASCII digits. The week year `Y` is an
extended year: week year 0 renders as 0 and negative
week years carry the locale number minus sign.

Zone names (`z`) use CLDR zone and metazone specific
names for the time's location. When no specific name
applies, the CLDR localized GMT format is used, with
the sign and separator taken from the locale hour
format. Metazone specific names apply for dates from
the Unix epoch through 9999-12-31T23:59:00Z; outside
that range the localized GMT format applies.
Zone-specific names are not subject to that limit.

### Standard styles

`datetime.FormatDate`, `datetime.FormatTime`, and
`datetime.FormatDateTime` format with the locale's CLDR
standard patterns. The style is one of `Full`, `Long`,
`Medium`, or `Short`. `FormatDateTime` combines the
date and time with the locale's atTime combining
pattern for the date style. An invalid locale or style
returns an error.

## Number formatting

The `number` package is not yet implemented; it
currently carries package documentation only.

## Relative time

The `relativetime` package is not yet implemented; it
currently carries package documentation only.

## Plural rules

The `plural` package evaluates CLDR plural rules
(UTS #35, Part 3, Section 5) for a locale and a numeric
operand. Categories are `Zero`, `One`, `Two`, `Few`,
`Many`, and `Other`; `Category.String()` returns the
CLDR name. The rule type is `Cardinal` or `Ordinal`.

- `plural.Select(loc, typ, decimal string)
  (Category, error)` selects the category of a decimal
  value given in string form. The string form preserves
  visible fraction digits: `1.50` has $v=2$ while `1.5`
  has $v=1$, which changes the category in locales whose
  rules inspect $v$.
- `plural.SelectFloat(loc, typ, f float64)
  (Category, error)` selects the category of a float64
  value, replicating ICU `PluralRules.select(double)`
  operand derivation exactly, including its 32-bit
  truncation of the $i$ operand at large magnitudes.
  NaN selects `Other`.

Operands follow UTS #35: $n$ is the absolute value,
$i$ the integer digits, $v$ and $w$ the visible
fraction digit counts with and without trailing zeros,
$f$ and $t$ those digits as integers, and $e$ the
compact decimal exponent. Rules are evaluated in the
order zero, one, two, few, many; `Other` is the
fallback.

Accepted decimal forms are plain decimals (`123`,
`1.50`, `-0.25`), scientific notation (`1.5e3`), and
compact notation (`1.5c6`). Compact operands are
computed after shifting the decimal point by the
exponent: `1.2005c3` has the operands of 1200.5
($i=1200$, $f=5$) with $e=3$. Malformed input returns
a `*plural.Error` carrying the input and the reason.

## Errors

All fallible operations return errors as values. The
library does not panic on user input, including
malformed patterns and invalid locale tags.

## Conformance

Date and time formatting output is verified against ICU
reference behavior for the supported locales and the
field subset specified above. The Gregorian calendar is
used for every locale, including locales whose CLDR
default calendar differs (for example th-TH).
