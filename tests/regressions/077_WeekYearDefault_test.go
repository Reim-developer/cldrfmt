// Regression 077: week-only dates resolved against
// year 1970 instead of week year 0.
//
// Bug: parsing "1" with pattern "w" produced a date
// in 1970. ICU resolves a week-of-year with no year
// field against week year 0.
//
// Fix: the week resolution path uses week year 0
// when no year field is set.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression077WeekYearDefault(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("en-US"), "w")
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.Parse("1")
	if err != nil {
		t.Fatal(err)
	}
	// ICU: week 1 of week year 0 (en-US week rules)
	// starts on the Sunday before 0000-01-01.
	if got.UnixMilli() != -62167737600000 {
		t.Errorf("Parse(1) = %v (%d ms); want -62167737600000 ms", got, got.UnixMilli())
	}
}
