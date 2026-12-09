// Regression 075: two-digit years inside adjacent
// numeric runs did not pivot.
//
// Bug: parsing "261209" with pattern "yyMMdd"
// produced year 26 instead of 2026. The obey-count
// numeric parse reported the whole digit run length
// (6) as the digit count, so the two-digit-year
// pivot check (exactly two digits) never fired.
//
// Fix: the obey-count parse reports the truncated
// count as the digit count, matching ICU.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression075NumericRunYearPivot(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("en-US"), "yyMMdd")
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.Parse("261209")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Parse(261209) = %v; want %v", got, want)
	}
}
