// Regression 004: metazone specific names applied
// outside their valid date range.
//
// Bug: metazone specific names (for example "Central
// European Standard Time") were used for dates before
// the Unix epoch and in year 9999, where ICU reference
// behavior falls back to the localized GMT format.
// Metazone mappings are valid from the epoch through
// 9999-12-31T23:59:00Z.
//
// Fix: formatter commit 70f0251 (date bounds on
// metazone specific name lookup).
package regressions_test

import (
	"testing"
	"time"

	_ "time/tzdata"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression004MetazoneDateBounds(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	f, err := datetime.Compile(locale.MustParse("en-US"), "zzzz")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		at   time.Time
		want string
	}{
		{time.Date(1950, 6, 15, 12, 0, 0, 0, berlin), "GMT+01:00"},
		{time.Date(2026, 1, 15, 12, 0, 0, 0, berlin), "Central European Standard Time"},
		{time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC).In(berlin), "GMT+01:00"},
	}
	for _, tc := range cases {
		if got := f.Format(tc.at); got != tc.want {
			t.Errorf("zzzz Berlin %v = %q, want %q", tc.at, got, tc.want)
		}
	}
}
