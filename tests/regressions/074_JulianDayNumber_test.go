// Regression 074: the g field rendered the Modified
// Julian Day instead of the Julian day number.
//
// Bug: formatting 2026-12-09 with pattern "g"
// produced "61383" (the Modified Julian Day). ICU
// renders the Julian day number, "2461384".
//
// Fix: the g field renders the Julian day number.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression074JulianDayNumber(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("en-US"), "g")
	if err != nil {
		t.Fatal(err)
	}
	got := f.Format(time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC))
	if got != "2461384" {
		t.Errorf("Format(g) = %q; want 2461384", got)
	}
	parsed, err := f.Parse("2461384")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC); !parsed.Equal(want) {
		t.Errorf("Parse(2461384) = %v; want %v", parsed, want)
	}
}
