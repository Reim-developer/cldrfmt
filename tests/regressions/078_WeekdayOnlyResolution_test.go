// Regression 078: a weekday alone resolved with
// week-of-month semantics instead of first-weekday
// semantics.
//
// Bug: parsing "Wed" with pattern "EEE" produced
// 1969-12-31. ICU produces the first Wednesday of
// January 1970, 1970-01-07: a weekday with neither
// a day-of-week-in-month nor a week-of-month field
// resolves as the first such weekday of the month.
//
// Fix: the month-week resolution uses first-weekday
// semantics when no week field is set.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression078WeekdayOnlyResolution(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("en-US"), "EEE")
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.Parse("Wed")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(1970, 1, 7, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Parse(Wed) = %v; want %v", got, want)
	}
}
