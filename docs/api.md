# API reference

This document specifies the public API of cldrfmt. It is
the normative reference for the library's behavior;
[README.md](../README.md) is an overview only.

Data tables are generated from Unicode CLDR 49.0.0.
The supported locales are: am-ET, ar-EG, as-IN, az-AZ,
bg-BG, bn-BD, cs-CZ, da-DK, de-DE, el-GR, en-GB, en-US,
es-ES, et-EE, fa-IR, fi-FI, fr-FR, gu-IN, he-IL, hi-IN,
hr-HR, hu-HU, id-ID, it-IT, ja-JP, ka-GE, kk-KZ, km-KH,
kn-IN, ko-KR, lo-LA, lt-LT, lv-LV, ml-IN, mn-MN, mr-IN,
ms-MY, my-MM, nb-NO, ne-NP, nl-NL, or-IN, pa-IN, pl-PL,
pt-BR, ro-RO, ru-RU, si-LK, sk-SK, sl-SI, sr-RS, sv-SE,
sw-KE, ta-IN, te-IN, th-TH, tr-TR, uk-UA, ur-PK, uz-UZ,
vi-VN, zh-CN, zh-TW.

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

The Unicode calendar keyword (`-u-ca-<calendar>`)
selects the locale's calendar. `Locale.Calendar()`
returns the selected BCP 47 calendar name. Without the
keyword, the locale's CLDR default calendar applies:
Buddhist for th-TH, Persian for fa-IR, and Gregorian
for every other supported locale. A syntactically
valid but unsupported calendar value returns
`ErrUnsupportedCalendar`. The supported calendars are
specified under Date and time formatting.

## Date and time formatting

The `datetime` package formats `time.Time` values with
LDML date field patterns (UTS #35, Part 4) in the
locale's selected calendar. Calendar fields are
computed from the instant in the `time.Time` value's
location; the zone offset is taken from the value as
given. The package does not import `time/tzdata`;
location data is the caller's responsibility.

### Calendars

The supported calendars, by BCP 47 name, are:

| Calendar | Reckoning |
| --- | --- |
| `gregory` | Proleptic Gregorian |
| `buddhist` | Gregorian fields; year offset +543, Buddhist era |
| `japanese` | Gregorian fields; Japanese imperial eras |
| `roc` | Gregorian fields; Republic of China year (Gregorian year − 1911) |
| `iso8601` | Gregorian fields; ISO 8601 week parameters (Monday first day, minimal days 4) |
| `persian` | Persian (Solar Hijri) arithmetic calendar |
| `islamic` | Islamic calendar (civil arithmetic) |
| `islamic-civil` | Islamic civil (tabular) calendar |
| `islamic-tbla` | Islamic tabular calendar with astronomical epoch |
| `islamic-rgsa` | Islamic calendar with Saudi Arabia epoch |
| `islamic-umalqura` | Islamic Umalqura calendar (table) |
| `hebrew` | Hebrew arithmetic calendar, with leap months |
| `chinese` | Chinese lunisolar calendar (table), with leap months |
| `coptic` | Coptic arithmetic calendar |
| `ethiopic` | Ethiopic arithmetic calendar |
| `indian` | Indian national (Saka) arithmetic calendar |

The Gregorian-derived calendars (`gregory`, `buddhist`,
`japanese`, `roc`, `iso8601`) use proleptic Gregorian
reckoning for every date, matching `time.Time`
semantics; ICU's default hybrid Julian/Gregorian
cutover before 1582-10-15 is not reproduced. Japanese
era boundaries are exact, including the Reiwa era
beginning 2019-05-01. The cyclic year name field (`U`)
renders the sexagenary cycle name for the Japanese
and Chinese calendars.

The table calendars carry finite year tables: Chinese
years −10000 to 20000, Islamic table years −10000 to
20000, and Umalqura years 1300 to 1600 AH. Parsing a
date that resolves outside its calendar's table range
returns an error. Formatting is infallible: outside
the table range, Chinese years extrapolate by whole
365-day years from the nearest table edge, and the
Islamic table calendars fall back to civil tabular
arithmetic; formatted output outside the table range
is therefore approximate.

Standard styles use the algorithmic numbering systems
ICU applies per calendar and locale: `hanidec` for
the Chinese calendar in Japanese and Chinese locales
(including the Chinese day styles), and `hebr` for
the Hebrew calendar in Hebrew locales. Compiled
patterns use the locale numbering system.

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
single field whose count selects the width. The
supported field symbols are `G y Y M L d D E e c a h H
K k m s S z Z X x B Q q w W F A O v V b u r g U`; any
other unquoted ASCII letter is an error. Compilation
failures return a `*PatternError`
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
| `Q` | Quarter (format) | 1-2 numeric, 3 abbreviated, 4 wide, 5 narrow |
| `q` | Quarter (stand-alone) | as `Q` |
| `w` | Week of year | zero-padded to count |
| `W` | Week of month | zero-padded to count |
| `F` | Day of week in month | zero-padded to count |
| `A` | Milliseconds in day | zero-padded to count |
| `b` | AM/PM and noon/midnight marker | 1-3 abbreviated, 4 wide, 5 narrow |
| `O` | Localized GMT offset | 1 short, 4 long |
| `v` | Generic non-location zone name | 1 short, 4 long; other counts render `null` |
| `V` | Zone identifier | 1 short ID, 2 zone ID, 3 exemplar city, 4 location name; 5+ renders `null` |
| `u` | Extended year | zero-padded to count; negative years carry the locale minus sign |
| `r` | Related Gregorian year | as `u` |
| `g` | Julian day number | zero-padded to count |
| `U` | Cyclic year name | sexagenary cycle name for the Japanese and Chinese calendars; as `y` otherwise |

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

### Date and time parsing

`Formatter.Parse(value string) (time.Time, error)`
parses text against the compiled pattern, mirroring
ICU `SimpleDateFormat` parse semantics.
`Formatter.ParseIn(value, loc)` interprets local fields
without an explicit zone in `loc`; `Parse` uses UTC.
`Formatter.ParsePrefix(value, loc)` additionally returns
the number of input bytes consumed. Parsing is a prefix
parse: trailing text after the matched prefix is
ignored. `datetime.ParseDate`, `datetime.ParseTime`,
and `datetime.ParseDateTime` parse with the standard
styles. Failures return a `*ParseError` carrying the
byte offset of the failure and a reason; it matches
`ErrParse` with `errors.Is`.

Parsing semantics follow ICU:

- Field resolution is lenient: out-of-range field
  values carry into adjacent fields (2026-02-30 parses
  as 2026-03-02; hour 24 carries to the next day).
  Unset fields default to 1970-01-01 00:00:00.
- Two-digit years (`y` or `Y` with count 2 and exactly
  two digits parsed) pivot in an 80/20 window: the
  year is the most recent year with those digits that
  is not more than 80 years in the past.
- Adjacent numeric fields divide a digit run by their
  counts, with retry at reduced counts, as ICU does.
- Text fields match the longest case-insensitive name;
  month and weekday names are matched in format or
  stand-alone form according to the field. Stand-alone
  month fields (`L`) accept a leading number before
  name matching.
- Numeric fields accept decimal digits in any script
  and the locale minus sign. Fractional seconds (`S`)
  scale by the number of digits parsed.
- Zone fields parse specific and generic zone names,
  exemplar cities, location names, zone IDs, localized
  GMT offsets, and ISO 8601 offsets. A specific zone
  name resolves to its named offset (standard or
  daylight as named); a generic name resolves to the
  metazone reference zone for the locale region. Zone
  conversions across daylight-saving transitions use
  the standard-time occurrence in overlaps and the
  pre-transition offset in gaps.
- Week fields (`Y`, `w`, `W`, `F`) resolve with the
  locale first day of week and minimal days in the
  first week. A week with no year field resolves
  against week year 0.
- Flexible day periods (`B`, `b`) resolve against the
  period midpoint, as ICU does.

Fields that cannot round-trip: narrow names are not
matched (ICU does not match them either), and a
specific zone name (`z`) loses the zone identity,
resolving to a named offset. Field resolution uses
the locale's selected calendar: era, month, and leap
month fields resolve in that calendar, and a resolved
date outside a table calendar's supported range (see
Calendars) is an error.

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

Significant-digit patterns (`@`) follow UTS #35: the
`@` run gives the minimum significant digits and the
following `#` run the additional significant digits.
Currency placeholder counts above five render U+FFFD,
as ICU does. Cash rounding increments are applied
when CLDR data carries them; CLDR 49.0.0 defines none
for the supported locales.

### Number parsing

`Formatter.Parse(s string) (float64, error)` parses a
number from the start of s with ICU
`DecimalFormat.parse` semantics. `ParsePrefix`
additionally returns the bytes consumed; `ParseExact`
returns the exact decimal value in plain notation when
the adjusted exponent is in [-6, 21) and scientific
notation otherwise (`"NaN"`, `"Infinity"`,
`"-Infinity"`, and `"-0"` for negative zero). Failures
return a `*ParseError` carrying the byte offset at
which parsing stopped; it matches `ErrParse` with
`errors.Is`.

Parsing is lenient, as ICU's default parse is:

- Leading ignorables (Unicode space separators, tab,
  bidi controls) are skipped; trailing text after the
  number is ignored.
- Grouping placement is lenient: a grouping separator
  is accepted between digit groups except before a
  one-digit middle group, and separators from the ICU
  separator equivalence classes are recognized (for
  example a comma groups in en-US and is the decimal
  separator in de-DE).
- Digits in any script are accepted. Signs, pattern
  affixes, percent and per-mille symbols, currency
  symbols, ISO codes, and currency names are consumed
  as the formatter's pattern requires; an exponent is
  accepted even in non-scientific patterns.
- Compact formatters parse compact suffixes (for
  example `1.2M`); compact currency formatters parse
  the compact currency forms they produce.

## Relative time

Package `relativetime` formats relative time spans
according to UTS #35, Part 4, Section 7.

### Types

| Type | Values |
|---|---|
| `Style` | `Long`, `Short`, `Narrow` |
| `Unit` | `Year`, `Quarter`, `Month`, `Week`, `Day`, `Hour`, `Minute`, `Second` |
| `Weekday` | `Sunday` through `Saturday` |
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

`FormatWeekday(dir, wd)` returns the CLDR absolute
weekday form for a direction ("last Sunday", "this
Sunday", "next Sunday"); `Plain` returns the weekday
name at the formatter's style, and `Last2`/`Next2`
report no form. `WeekdayDisplayName(wd)` returns the
weekday name at the formatter's style.

`Append*` variants append to a byte slice. Quantities
are rounded to at most three fraction digits (half-even,
on the shortest decimal digits of the `float64` value),
grouped, and rendered with the locale's digits and
symbols; the plural category is selected from the
rounded quantity. Capitalization contexts are outside
the scope of the package. Invalid
style, unit, or direction values return sentinel
errors (`ErrInvalidStyle`, `ErrInvalidUnit`,
`ErrInvalidDirection`).

## Unit formatting

Package `unit` formats measured quantities according
to UTS #35, Part 4, Section 6. The catalog is the CLDR
unit catalog for the supported locales: 234 units
across the length, mass, duration, temperature,
volume, area, speed, digital, energy, power, pressure,
and remaining CLDR categories, each exposed as a
package-level `Unit` value (`Meter`, `Kilogram`,
`Celsius`, `Gigabyte`, and so on). Currency amounts
are formatted by the `number` package, not by this
package.

| Type | Values |
|---|---|
| `Width` | `Long`, `Short`, `Narrow` |
| `Measure` | `Value float64`, `Unit Unit` |

`New(loc, width)` returns an immutable `Formatter`.
`Format(value, u)` formats a quantity given in the
named unit; the package performs no unit conversion.
The quantity is rounded to at most three fraction
digits (half-even, on the shortest decimal digits of
the `float64` value), grouped, and rendered with the
locale's digits and symbols; the plural category is
selected from the rounded quantity. NaN and
infinities render with the locale NaN and infinity
symbols at the `other` category. Percent and permille
render as the bare number at `Short` and `Narrow`
widths. `AppendFormat` appends to a byte slice. An
invalid (zero) `Unit` renders the bare number.

`FormatMeasures(measures...)` formats a sequence of
measures as a unit list: every measure except the
last is truncated toward zero to an integer, and the
measures are joined with the locale unit list pattern
at the formatter's width. The measures are rendered
in the order given, without carrying or
normalization. No measures format as the empty
string. `AppendFormatMeasures` appends to a byte
slice.

`DisplayName(u)` returns the unit display name at the
formatter's width. Compound display names are
composed from the parts. An invalid `Unit` returns
the empty string.

### Unit identifiers

`ParseUnit(identifier)` parses a unit identifier: a
catalog identifier in CLDR form (`length-meter`) or
ICU subtype form (`meter`), or a compound of simple
units joined by `-` (times) and `-per-` (per), with
`square-`/`cubic-` prefixes, `-squared`/`-cubed`
suffixes, attached prefix names (`kilosecond`,
`gibibyte`), and constant denominators
(`liter-per-100-kilometer`). Matching is
case-insensitive. A compound naming a catalog unit
resolves to that unit. `Unit.Identifier()` returns
the canonical identifier; `Unit.Valid()` reports
whether the unit is usable. Malformed identifiers
return a `*UnitError` matching `ErrInvalidUnit`.

Compound formatting composes the parts with the CLDR
compound patterns (times, per, power, and prefix
patterns). Each part is inflected at the plural
category derived for it by the CLDR grammatical
derivation rules, and power patterns agree with the
base unit's grammatical gender where CLDR defines
gender variants. A denominator part naming a catalog
unit with a per-unit pattern composes through that
pattern. Where the pattern carrying the compound has
no number placeholder, the compound renders without
the number, as in ICU.

## List formatting

Package `list` formats lists of strings according to
UTS #35, Part 4, Section 5.

| Type | Values |
|---|---|
| `Type` | `And`, `Or`, `Units` |
| `Width` | `Wide`, `Short`, `Narrow` |

`New(loc, typ, width)` returns an immutable
`Formatter`. `Format(items)` joins the items with the
locale list patterns (start, middle, end, and two):
zero items format as the empty string, one item as
itself, two items with the two pattern, and three or
more with the start, middle, and end patterns.
`AppendFormat` appends to a byte slice. The package
also provides a package-level `Format` using cached
formatters. Invalid type or width values return
`ErrInvalidType` or `ErrInvalidWidth`.

## Duration formatting

Package `duration` formats durations in two forms:
unit-based durations ("2 hours, 30 minutes") and
digital durations ("2:30:00"). `New(loc)` returns an
immutable `Formatter`; package-level `Format`,
`FormatFields`, and `FormatDigital` use cached
formatters.

| Type | Values |
|---|---|
| `Style` | `Long`, `Short`, `Narrow` |
| `Fields` | `Years`, `Months`, `Weeks`, `Days`, `Hours`, `Minutes int64`; `Seconds float64` |

| Method | Semantics |
|---|---|
| `Format(d, style)` | unit-based: decomposes `d` into days, hours, minutes, and seconds (with fractional seconds); a sub-second duration uses the exact millisecond, microsecond, or nanosecond unit; zero formats as 0 seconds |
| `FormatFields(fields, style)` | unit-based: the nonzero fields in order, without normalization; fractional seconds as given |
| `FormatDigital(d)` | digital: the CLDR `durationUnit` pattern `hms` when the duration reaches one hour, otherwise `ms`; hours are total hours and may exceed 24 |
| `FormatDigitalFields(fields)` | digital over explicit fields; days fold into hours |

Unit-based durations join their measures with the
locale unit list pattern at the style's width; a
negative duration negates the first measure. Fields
must share one sign: mixed signs, non-finite seconds,
and year, month, or week fields in digital formatting
return `ErrInvalidFields`. An invalid style returns
`ErrInvalidStyle`.

Digital durations zero-pad the minute and second
fields to the pattern width and pad the hour field
where the pattern requires it. Fractional seconds are
appended after the seconds field with the locale
decimal separator, trailing zeros trimmed, to at most
nine digits. A negative duration is prefixed with the
locale minus sign.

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

Formatting and parsing output is verified against ICU
reference behavior for the supported locales and the
subsets specified above: date and time formatting and
parsing in each supported calendar, plural category
selection, number formatting and parsing, relative
time formatting, unit formatting, list formatting,
duration formatting, and skeleton matching per
selected calendar.
