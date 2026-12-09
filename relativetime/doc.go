// Package relativetime formats relative time spans (for
// example, "3 hours ago" or "in 2 days") according to CLDR
// relative time data (UTS #35, Part 4, Section 7).
//
// Formatting matches ICU RelativeDateTimeFormatter with
// its default number format: the quantity is rounded to
// at most three fraction digits (half-even, on the
// shortest decimal digits of the float64 value), grouped
// and rendered with the locale's digits and symbols, and
// the plural category is selected from the rounded
// quantity. The auto form (Format) substitutes the CLDR
// relative forms ("yesterday", "today", "tomorrow", and
// the day forms for -2 and 2 where CLDR carries them)
// when the quantity rounds to -2, -1, 0, 1, or 2 at two
// decimal places, exactly as ICU does; FormatNumeric always uses
// a numeric pattern, and FormatDirectional mirrors ICU's
// directional form with an explicit direction and a
// signed quantity.
//
// Weekday units (Sunday through Saturday) and
// capitalization contexts are outside the scope of this
// package; quantities are formatted with the locale's
// standard decimal format only.
package relativetime
