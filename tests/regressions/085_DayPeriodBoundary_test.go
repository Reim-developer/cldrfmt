// Regression 085: the flexible day-period AM/PM
// boundary excluded the exact midpoint offset.
//
// Bug: parsing "12:00 in the morning" with pattern
// "h:mm B" produced 12:00. ICU produces 00:00: at
// exactly six hours before the morning midpoint
// the period still resolves as AM. The AM test is
// -6 <= diff < 6, not -6 < diff < 6.
//
// Fix: the AM boundary comparison is inclusive at
// -6.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression085DayPeriodBoundary(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("en-US"), "h:mm B")
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.Parse("12:00 in the morning")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Parse = %v; want %v", got, want)
	}
}
