// Regression 053: GMT metazone specific names were
// excluded from specific name lookup.
//
// Bug: the specific name lookup rejected any metazone
// specific name equal to the GMT metazone's name,
// including the GMT metazone's own names, so
// Africa/Abidjan rendered "GMT+0" (z) and "GMT+00:00"
// (zzzz) instead of "GMT" and "Greenwich Mean Time".
// The exclusion applies only to long names of other
// metazones (the Irish and British metazones' long
// standard names); short names such as the British
// metazone's en-GB short standard name "GMT" are
// stored specific names.
//
// Fix: metazoneSpecificName in datetime/format.go
// exempts the GMT metazone and short forms.
package regressions_test

import (
	"testing"
	"time"

	_ "time/tzdata"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression053GMTMetazoneSpecificName(t *testing.T) {
	at := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		loc, zone, pattern, want string
	}{
		{"en-US", "Africa/Abidjan", "z", "GMT"},
		{"en-US", "Africa/Abidjan", "zzzz", "Greenwich Mean Time"},
		{"en-GB", "Europe/London", "z", "GMT"},
		{"en-US", "Europe/London", "z", "GMT+0"},
	}
	// The London cases use a winter instant.
	winter := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	for _, tc := range cases {
		loc, err := time.LoadLocation(tc.zone)
		if err != nil {
			t.Fatal(err)
		}
		f, err := datetime.Compile(locale.MustParse(tc.loc), tc.pattern)
		if err != nil {
			t.Fatal(err)
		}
		when := at
		if tc.zone == "Europe/London" {
			when = winter
		}
		if got := f.Format(when.In(loc)); got != tc.want {
			t.Errorf("%s %s %s = %q, want %q", tc.loc, tc.zone, tc.pattern, got, tc.want)
		}
	}
}
