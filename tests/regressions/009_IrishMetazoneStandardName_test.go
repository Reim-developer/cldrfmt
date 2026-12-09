// Regression 009: Irish metazone standard name was
// used as a specific name in winter.
//
// Bug: Europe/Dublin in winter rendered the Irish
// metazone's standard name "Greenwich Mean Time". ICU
// reference behavior falls back to the localized GMT
// format: a metazone specific name equal to the GMT
// metazone's name does not count as a specific name.
// Summer (Irish Standard Time) is unaffected.
//
// Fix: formatter commit 70f0251 (GMT metazone name
// comparison in specific name lookup).
package regressions_test

import (
	"testing"
	"time"

	_ "time/tzdata"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression009IrishMetazoneStandardName(t *testing.T) {
	dublin, err := time.LoadLocation("Europe/Dublin")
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
		{time.Date(2026, 1, 15, 12, 0, 0, 0, dublin), "GMT+00:00"},
		{time.Date(2026, 7, 15, 12, 0, 0, 0, dublin), "Irish Standard Time"},
	}
	for _, tc := range cases {
		if got := f.Format(tc.at); got != tc.want {
			t.Errorf("zzzz Dublin %v = %q, want %q", tc.at, got, tc.want)
		}
	}
}
