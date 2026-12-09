// Package duration formats durations according to CLDR:
// unit-based durations ("2 hours, 30 minutes") composed
// from the duration unit patterns, and digital
// durations ("2:30:15") from the CLDR durationUnit
// patterns.
//
// Unit-based formatting decomposes the duration into
// day, hour, minute, and second measures (sub-second
// durations use milliseconds, microseconds, or
// nanoseconds) and joins them with the locale's unit
// list pattern, matching ICU MeasureFormat's
// formatMeasures over duration units. Digital
// formatting renders total hours with the CLDR "hms"
// duration pattern, or total minutes with the "ms"
// pattern below one hour, with fractional seconds
// appended when present.
package duration
