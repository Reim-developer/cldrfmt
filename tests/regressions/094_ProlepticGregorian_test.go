// Regression 094: Gregorian-derived calendars used
// hybrid Julian/Gregorian reckoning before 1582-10-15.
//
// Bug: fields before the Gregorian cutover were computed
// with Julian rules and a ten-day cutover adjustment, so
// 1582-10-10 rendered as a Julian date and years before
// 1000 rendered with the wrong year number, against the
// proleptic Gregorian semantics of time.Time.
//
// Fix: Gregorian-derived calendars (gregory, buddhist,
// japanese, roc, iso8601) use proleptic Gregorian
// reckoning throughout; the hybrid conversion applies
// only to related-year computation.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression094ProlepticGregorian(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("en-US"), "yyyy-MM-dd")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(time.Date(1582, 10, 10, 12, 0, 0, 0, time.UTC)), "1582-10-10"; got != want {
		t.Errorf("Format = %q; want %q", got, want)
	}
	y, err := datetime.Compile(locale.MustParse("en-US"), "y")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := y.Format(time.Date(999, 1, 5, 12, 0, 0, 0, time.UTC)), "999"; got != want {
		t.Errorf("Format = %q; want %q", got, want)
	}
}
