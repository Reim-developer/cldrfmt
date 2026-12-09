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

Package `number` formats numbers according to UTS #35,
Part 3: LDML number patterns and the standard CLDR
number formats.

### Construction

| Constructor | Format |
|---|---|
| `NewDecimal(loc, opts...)` | locale decimal pattern |
| `NewPercent(loc, opts...)` | locale percent pattern |
| `NewCurrency(loc, code, opts...)` | currency pattern for an ISO 4217 code |
| `NewAccounting(loc, code, opts...)` | accounting pattern (CLDR standard accounting where defined, else the currency pattern) |
| `NewScientific(loc, opts...)` | locale scientific pattern |
| `NewCompact(loc, style, opts...)` | compact decimal, `CompactShort` or `CompactLong` |
| `NewCompactCurrency(loc, style, code, opts...)` | compact currency |
| `Compile(loc, pattern, opts...)` | an LDML number pattern |

Options: `WithCurrency(code)` selects the currency for
patterns containing the currency placeholder;
`WithRoundingMode(mode)` selects the rounding mode
(`HalfEven`, `HalfUp`, `HalfDown`, `Up`, `Down`,
`Ceiling`, `Floor`, `Unnecessary`).

Pattern semantics follow UTS #35 Part 3: integer and
fraction digit bounds (`0`, `#`, and the rounding
digits `1`–`9`), grouping separators with primary and
secondary group sizes (including Indian 3-2 grouping)
and the locale minimum grouping digits, exponent
notation (`E`), percent (`%`) and per-mille (`‰`)
scaling, the currency placeholder (`¤` through
`¤¤¤¤¤`: symbol, ISO code, display name, narrow symbol,
plural name), negative subpatterns separated by `;`,
padding (`*`), and quoted literals. Currency fraction
digits come from CLDR currency data when the pattern
contains a currency placeholder. Construction validates
the pattern and options and returns typed errors
(`PatternError`, `CurrencyError`); formatting is then
infallible for `float64` input.

### Input forms and precision

| Method | Input | Semantics |
|---|---|---|
| `Format(v float64)` | `float64` | digits from the shortest decimal representation of the exact binary value (Java `Double.toString` semantics), then pattern rounding |
| `FormatDecimal(s string)` | decimal string | exact decimal digits; visible fraction digits preserved for rounding |
| `FormatInt(v int64)` | `int64` | exact |
| `FormatBig(x *big.Float)` | `*big.Float` | exact rational value of the binary float |

`AppendFormat` and `AppendFormatDecimal` append to a
byte slice. `float64` NaN and infinities format with
the locale NaN and infinity symbols.

Compact formatting selects the magnitude pattern for
the rounded value, applies the pattern's precision
rules, and re-selects the magnitude when rounding
carries into the next magnitude. When the rounded
scaled value is exactly 1 and CLDR defines an
exact-count pattern for that magnitude, the exact-count
pattern is used.

Not supported: `@` significant-digit patterns and
currency placeholder counts above five return
`PatternError`. Cash rounding increments are applied
when CLDR data carries them; CLDR 49.0.0 defines none
for the supported locales.

## Relative time

Package `relativetime` formats relative time spans
according to UTS #35, Part 4, Section 7.

### Types

| Type | Values |
|---|---|
| `Style` | `Long`, `Short`, `Narrow` |
| `Unit` | `Year`, `Quarter`, `Month`, `Week`, `Day`, `Hour`, `Minute`, `Second` |
| `Direction` | `Last2`, `Last`, `This`, `Next`, `Next2`, `Plain` |

### Formatting

`New(loc, style)` returns an immutable `Formatter`.
Package-level `Format`, `FormatNumeric`, and
`FormatDirectional` use cached formatters.

| Method | Semantics |
|---|---|
| `Format(quantity, unit)` | auto form: CLDR relative forms ("yesterday", "today", "tomorrow", and the -2/2 day forms where defined) when the quantity rounds to -2, -1, 0, 1, or 2 at two decimal places; otherwise the numeric pattern |
| `FormatNumeric(quantity, unit)` | always the numeric pattern; the sign selects past or future |
| `FormatDirectional(quantity, dir, unit)` | explicit direction with a signed quantity; `Plain` selects the directionless pattern |
| `FormatAbsolute(dir, unit)` | the relative form for a direction, with a found indicator |
| `UnitDisplayName(unit)` | the unit display name for the style |

`Append*` variants append to a byte slice. Quantities
are rounded to at most three fraction digits (half-even,
on the shortest decimal digits of the `float64` value),
grouped, and rendered with the locale's digits and
symbols; the plural category is selected from the
rounded quantity. Weekday units and capitalization
contexts are outside the scope of the package. Invalid
style, unit, or direction values return sentinel
errors (`ErrInvalidStyle`, `ErrInvalidUnit`,
`ErrInvalidDirection`).

## Skeleton matching

`datetime.BestPattern(loc, skeleton)` returns the best
LDML pattern for a skeleton following the UTS #35
Part 4 skeleton matching algorithm: the skeleton is
matched against the locale available formats by field
distance, missing fields are appended with the locale
append items, and date and time patterns are combined
with the locale date-time combining pattern. The
symbols `j`, `J`, and `C` resolve against the locale
hour-cycle preference. `datetime.CompileSkeleton`
compiles the best pattern directly. Invalid or
conflicting skeletons return a `*SkeletonError`.
Results are cached per locale and skeleton.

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

Formatting output is verified against ICU reference
behavior for the supported locales and the subsets
specified above: date and time formatting, plural
category selection, number formatting, relative time
formatting, and skeleton matching. The Gregorian
calendar is used for every locale, including locales
whose CLDR default calendar differs (for example
th-TH); skeleton matching therefore returns Gregorian
patterns for th-TH where ICU's default generator
returns Buddhist-calendar patterns.
