// Regression 040: j, J, and C skeleton fields were
// not resolved against the locale hour cycle.
//
// Bug: the first skeleton parser treated j, J, and C
// as unknown fields, and after adding them as hour
// fields it missed the ICU transform: j expands to
// the locale preferred hour field with a day-period
// prefix for 12-hour cycles, J expands to a 24-hour
// field with the day period removed, and C uses the
// flexible day period in locales whose hour patterns
// use B. Skeletons such as jC must also conflict
// because both fields expand to a day period.
//
// Fix: parseSkeleton rewrites j, J, and C runs before
// field parsing (expandHourCycleFields), deleting the
// day period for J and for 24-hour results. This test
// fails against a parser without the transform.
package regressions_test

import (
	"errors"
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression040SkeletonHourCycleTransform(t *testing.T) {
	cases := []struct{ loc, skel, want string }{
		{"en-US", "jms", "h:mm:ss\u202fa"},
		{"en-US", "Jm", "hh:mm"},
		{"zh-TW", "Chm", "Bh:mm"},
		{"zh-TW", "hms", "ah:mm:ss"},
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
	if _, err := datetime.BestPattern(locale.MustParse("en-US"), "jC"); !errors.Is(err, datetime.ErrInvalidSkeleton) {
		t.Errorf("BestPattern(en-US, jC) error = %v, want ErrInvalidSkeleton", err)
	}
}
