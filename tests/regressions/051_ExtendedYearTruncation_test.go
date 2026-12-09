// Regression 051: extended year uu truncated to two
// digits.
//
// Bug: the u and r fields rendered through the
// year-of-era number path, whose two-digit count
// truncates to the last two digits. Year 999 rendered
// "99" under uu; ICU renders "999" (the extended year
// count is a minimum width, never a truncation).
//
// Fix: handleExtendedYear renders with truncation
// disabled; the count pads but does not truncate.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression051ExtendedYearTruncation(t *testing.T) {
	loc := locale.MustParse("en-US")
	cases := []struct {
		pattern string
		year    int
		want    string
	}{
		{"uu", 999, "999"},
		{"uu", 45, "45"},
		{"uuuu", 45, "0045"},
		{"uu", -44, "-44"},
		{"uuuu", -44, "-0044"},
		{"rr", 999, "999"},
		{"rrrr", -44, "-0044"},
		// The year of era keeps its two-digit
		// truncation; only u and r changed.
		{"yy", 999, "99"},
		{"UU", 999, "99"},
	}
	for _, c := range cases {
		f, err := datetime.Compile(loc, c.pattern)
		if err != nil {
			t.Fatalf("Compile(%q): %v", c.pattern, err)
		}
		at := time.Date(c.year, 6, 15, 12, 0, 0, 0, time.UTC)
		if got := f.Format(at); got != c.want {
			t.Errorf("%s year %d: got %q, want %q", c.pattern, c.year, got, c.want)
		}
	}
}
