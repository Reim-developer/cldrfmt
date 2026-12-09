// Regression 050: zone name selection inverted for
// negative-DST zones under tzdb-faithful Go tzdata.
//
// Bug: specific zone name selection used
// time.Time.IsDST directly. Go tzdata encodings
// disagree on negative-DST zones: some flag the
// smaller-offset winter period of Europe/Dublin as
// DST (the tzdb model), others flag the summer period
// (the classic model ICU name selection follows).
// Under the tzdb-faithful encoding (CI runners),
// Dublin winter rendered "Irish Standard Time" and
// summer fell back to "GMT+01:00" — exactly inverted.
// Local test caches masked the failure until CI ran
// the suite uncached.
//
// Fix: daylightSaving derives the period from the UTC
// offset for negative-DST zones (Europe/Dublin,
// Africa/Casablanca, Africa/El_Aaiun), making name
// selection independent of the host tzdata encoding.
package regressions_test

import (
	"testing"
	"time"

	_ "time/tzdata"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression050NegativeDSTZoneNames(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("en-US"), "zzzz")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		zone string
		at   time.Time
		want string
	}{
		{"Europe/Dublin", time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC), "GMT+00:00"},
		{"Europe/Dublin", time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC), "Irish Standard Time"},
		{"Africa/Casablanca", time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC), "GMT+00:00"},
		{"Africa/Casablanca", time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC), "GMT+01:00"},
		{"Europe/London", time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC), "British Summer Time"},
	}
	for _, tc := range cases {
		loc, err := time.LoadLocation(tc.zone)
		if err != nil {
			t.Fatal(err)
		}
		at := tc.at.In(loc)
		if got := f.Format(at); got != tc.want {
			t.Errorf("zzzz %s %v = %q, want %q", tc.zone, at, got, tc.want)
		}
	}
}
