// Regression 097: the C skeleton metacharacter used
// the plain day period in locales whose allowed hour
// formats lead with the flexible day period.
//
// Bug: BestPattern(hi-IN, "C") returned "h\u202fa",
// but ICU returns "B h": ICU's allowed hour formats
// for Hindi lead with "hB", expanding the plain
// 12-hour cycle into the flexible day-period form
// because the locale carries localized flexible
// day-period names.
//
// Fix: expand the plain 12-hour allowed format into
// the flexible form ahead of it when the locale
// defines its own morning name and a flexible
// day-period hour format.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression097SkeletonFlexibleDayPeriod(t *testing.T) {
	cases := []struct{ loc, skel, want string }{
		{"hi-IN", "C", "B h"},
		{"gu-IN", "Ch", "h B"},
	}
	for _, c := range cases {
		got, err := datetime.BestPattern(locale.MustParse(c.loc), c.skel)
		if err != nil {
			t.Errorf("BestPattern(%s, %q): %v", c.loc, c.skel, err)
			continue
		}
		if got != c.want {
			t.Errorf("BestPattern(%s, %q) = %q, want %q", c.loc, c.skel, got, c.want)
		}
	}
}
