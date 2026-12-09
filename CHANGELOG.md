# Changelog

All user-visible changes to cldrfmt are recorded here,
newest first.

## Unreleased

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
- Repository scaffold: module layout, package
  documentation, license, and API reference skeleton.
