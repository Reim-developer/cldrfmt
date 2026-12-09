// Regression 054: POSIX and SystemV zones resolved
// CLDR metazone names through alias entries.
//
// Bug: the generator emitted metazone period entries
// for CLDR zone aliases including the POSIX zones
// (CST6CDT, EST5EDT, MST7MDT, PST8PDT) and SystemV
// zones, so CST6CDT rendered "Central Daylight Time"
// (zzzz) and "Central Time" (vvvv). ICU assigns these
// zones no canonical CLDR zone, so their specific and
// generic names fall back to the localized GMT format.
//
// Fix: the generator emits no metazone period entries
// for POSIX or SystemV alias names.
package regressions_test

import (
	"testing"
	"time"

	_ "time/tzdata"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression054POSIXZoneGMTFallback(t *testing.T) {
	at := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		zone, pattern, want string
	}{
		{"CST6CDT", "zzzz", "GMT-05:00"},
		{"CST6CDT", "vvvv", "GMT-05:00"},
		{"EST5EDT", "z", "GMT-4"},
		{"PST8PDT", "vvvv", "GMT-07:00"},
	}
	for _, tc := range cases {
		loc, err := time.LoadLocation(tc.zone)
		if err != nil {
			t.Fatal(err)
		}
		f, err := datetime.Compile(locale.MustParse("en-US"), tc.pattern)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Format(at.In(loc)); got != tc.want {
			t.Errorf("%s %s = %q, want %q", tc.zone, tc.pattern, got, tc.want)
		}
	}
}
