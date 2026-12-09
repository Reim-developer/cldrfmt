# API reference

This document specifies the public API of cldrfmt. It is
the normative reference for the library's behavior;
[README.md](../README.md) is an overview only.

## Locale model

A locale is identified by a BCP 47 language tag
(RFC 5646). The `locale` package parses tags and resolves
them to supported locales using CLDR inheritance and
likely-subtag rules (UTS #35, Part 1, Section 4).

## Date and time formatting

The `datetime` package formats `time.Time` values with
LDML date field patterns (UTS #35, Part 4). Pattern
compilation validates field symbols and quoting; invalid
patterns produce errors as values.

## Number formatting

The `number` package formats decimal, currency, and
percent values with LDML number patterns (UTS #35,
Part 3), including locale grouping, digit shaping, and
currency placement.

## Relative time

The `relativetime` package formats relative spans with
CLDR unit data and plural-category agreement
(UTS #35, Part 4, Section 7).

## Plural rules

The `plural` package evaluates CLDR cardinal and ordinal
plural rules (UTS #35, Part 3, Section 5).

## Errors

All fallible operations return errors as values. The
library does not panic on user input, including malformed
patterns and invalid locale tags.

## Conformance

Formatting output is verified against ICU reference
behavior for the supported locales and pattern subset.
The supported subset and any intentional deviations are
specified in this document as the API stabilizes.
