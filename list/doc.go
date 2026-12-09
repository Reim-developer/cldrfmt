// Package list formats lists of items according to CLDR
// list patterns (UTS #35, Part 3, Section 9): "a, b, and
// c", "a, b, or c", and unit lists such as "2 hours, 30
// minutes".
//
// Formatting matches ICU ListFormatter: a list of two
// items uses the pattern's two part; longer lists combine
// the end part (last two items), the middle part (inner
// items), and the start part (first item), in that order.
// An empty list formats as the empty string and a single
// item formats as itself.
package list
