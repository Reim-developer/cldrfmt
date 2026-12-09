# Changelog

All user-visible changes to cldrfmt are recorded here,
newest first.

## Unreleased

- Unit formatting (package `unit`): the CLDR unit
  catalog (234 units) at long, short, and narrow
  widths with plural-category agreement, compound
  units composed from parts (`ParseUnit` parses
  identifiers such as `kilogram-meter-per-second`),
  measure sequences (`FormatMeasures`), and unit
  display names. Quantities are formatted in the
  named unit; no conversion is performed.
- List formatting (package `list`): the standard, or,
  and units list types at wide, short, and narrow
  widths.
- Duration formatting (package `duration`):
  unit-based durations from `time.Duration` or
  explicit fields, and digital durations from the
  CLDR `durationUnit` patterns.

## 0.3.0 — 2026-12-09

- Non-Gregorian calendars: Buddhist, Japanese, ROC,
  Persian, Islamic (civil, tabular, Saudi Arabia
  epoch, and Umalqura), Hebrew, Chinese, Coptic,
  Ethiopic, Indian (Saka), and ISO 8601 week
  parameters, selected by the BCP 47 `-u-ca-` keyword
  (`Locale.Calendar()` reports the selection;
  unsupported calendar values return
  `ErrUnsupportedCalendar`). Date and time formatting,
  parsing, and skeleton matching operate in the
  selected calendar, including era and cyclic year
  names and leap months.
- Changed behavior: locales now format and parse in
  their CLDR default calendar. th-TH uses the Buddhist
  calendar and fa-IR the Persian calendar where
  earlier versions used the Gregorian calendar for
  every locale; select `-u-ca-gregory` for Gregorian
  fields in those locales.
- Table calendars (Chinese, Islamic table, Umalqura)
  reject parsed dates outside their table ranges;
  formatting outside the range extrapolates as
  specified in docs/api.md.

## 0.2.0 — 2026-12-09

- Locale coverage widened from 20 to 64 locales.
- Date and time parsing: `Formatter.Parse`, `ParseIn`,
  and `ParsePrefix`, plus `ParseDate`, `ParseTime`, and
  `ParseDateTime` for the standard styles, with ICU
  lenient field resolution, two-digit-year pivoting,
  and zone name and offset parsing.
- Number parsing: `Formatter.Parse`, `ParsePrefix`,
  and `ParseExact` for decimal, percent, currency,
  accounting, scientific, and compact formatters, with
  ICU lenient grouping semantics.
- Date and time formatting: quarter text names
  (`Q`/`q` at widths 3 and above), exemplar cities
  (`V` count 3), cyclic year names (`U`), and the
  remaining LDML field symbols (`w`, `W`, `F`, `A`,
  `b`, `O`, `v`, `V`, `u`, `r`, `g`).
- Number formatting: `@` significant-digit patterns
  and currency placeholder counts above five.
- Relative time: weekday forms (`FormatWeekday`,
  `WeekdayDisplayName`).
- Fixed the `g` field to render the Julian day number
  instead of the Modified Julian Day.
- Skeleton matching: candidate selection follows ICU
  distance and tie-breaking rules.

## 0.1.1 — 2026-12-09

- Fixed specific zone name selection for negative-DST
  zones (Europe/Dublin, Africa/Casablanca,
  Africa/El_Aaiun): the daylight period is now derived
  from the UTC offset, so names no longer invert under
  Go tzdata encodings that flag the winter period as
  DST.

## 0.1.0 — 2026-12-09

- Number formatting: decimal, percent, currency,
  accounting, scientific, and compact formats from CLDR
  patterns, plus LDML pattern compilation with grouping,
  rounding modes, currency placeholders, negative
  subpatterns, and padding. Inputs: `float64`, decimal
  strings, `int64`, and `*big.Float`.
- Relative time formatting: long, short, and narrow
  styles for year through second units, with auto
  ("yesterday"/"tomorrow") forms and directional forms.
- Plural rules: cardinal and ordinal category selection
  from decimal strings and `float64` values, with full
  UTS #35 operand semantics.
- Skeleton matching: `BestPattern` and
  `CompileSkeleton` in the `datetime` package.
- Locale resolution: BCP 47 parsing with CLDR
  likely-subtag maximization and inheritance for 20
  supported locales.
- Date and time formatting: LDML pattern compilation
  and formatting (field symbols G, y, Y, M, L, d, D, E,
  e, c, a, B, h, H, K, k, m, s, S, z, Z, X, x) and the
  four CLDR standard styles, from CLDR 49.0.0 data.
