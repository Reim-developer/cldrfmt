// Package datetime formats dates and times according to
// Unicode LDML date field patterns (UTS #35, Part 4).
//
// Formatting is locale-aware: field symbols, field order,
// literal text, and calendar data come from CLDR data for
// the requested locale. Pattern compilation validates the
// pattern and reports errors as values.
package datetime
