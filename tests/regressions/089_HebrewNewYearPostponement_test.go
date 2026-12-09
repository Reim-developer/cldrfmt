// Regression 089: Hebrew new year postponement used a
// wrong molad constant.
//
// Bug: the molad zaken postponement threshold used 12084
// parts instead of 5604, shifting Rosh Hashanah by a day
// in years whose molad falls in the affected window.
//
// Fix: apply the four postponement rules (molad zaken,
// GaTRaD, BeTuTaKPaT, Lo ADU) with the correct constants.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression089HebrewNewYearPostponement(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("en-US-u-ca-hebrew"), "y-M-d")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		t    time.Time
		want string
	}{
		{time.Date(2013, 9, 5, 12, 0, 0, 0, time.UTC), "5774-1-1"},
		{time.Date(2018, 9, 10, 12, 0, 0, 0, time.UTC), "5779-1-1"},
		{time.Date(2024, 10, 3, 12, 0, 0, 0, time.UTC), "5785-1-1"},
		{time.Date(2025, 9, 23, 12, 0, 0, 0, time.UTC), "5786-1-1"},
		{time.Date(2027, 10, 2, 12, 0, 0, 0, time.UTC), "5788-1-1"},
		{time.Date(2029, 9, 10, 12, 0, 0, 0, time.UTC), "5790-1-1"},
	}
	for _, c := range cases {
		if got := f.Format(c.t); got != c.want {
			t.Errorf("Format(%v) = %q; want %q", c.t, got, c.want)
		}
	}
}
