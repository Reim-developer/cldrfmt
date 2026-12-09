// Package plural evaluates CLDR plural rules (UTS #35,
// Part 3, Section 5) for a locale and a numeric operand.
//
// Plural categories (zero, one, two, few, many, other) are
// defined per locale by CLDR; this package maps a number to
// its category for cardinal and ordinal rules.
package plural
