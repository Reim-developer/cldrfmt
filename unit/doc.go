// Package unit formats measured quantities with CLDR
// unit patterns (UTS #35, Part 3, Section 8): "1.5
// meters", "60 kilometers per hour", "21.5 degrees
// Celsius".
//
// The unit catalog is the CLDR 49 unit catalog (234
// units: length, mass, duration, temperature, volume,
// area, speed, digital, energy, power, pressure, and
// the remaining CLDR categories), including the
// compound units CLDR defines directly. Compound units
// beyond the catalog are composed with the CLDR
// compound patterns: per ("meters per second"), powers
// ("square meters", "meters per second squared" via
// the catalog), times ("meter-seconds"), SI and binary
// prefixes ("kiloseconds"), and constant denominators
// ("liters per 100 kilometers").
//
// Formatting matches ICU MeasureFormat: the quantity is
// rounded to at most three fraction digits (half-even,
// on the shortest decimal digits of the float64 value),
// grouped, and rendered with the locale's digits and
// symbols, and the plural category is selected from the
// rounded quantity. FormatMeasures truncates every
// measure except the last toward zero, as ICU does.
//
// Values are formatted in the unit given; the package
// performs no unit conversion. Currency units are
// outside the scope of the package; see package number.
package unit
