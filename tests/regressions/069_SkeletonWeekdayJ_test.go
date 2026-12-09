// Regression 069: skeleton weekday and J hour
// adjustment diverged from ICU.
//
// Bug: BestPattern("en-US", "yMdEE") returned an
// "ee" weekday where ICU returns "EEE": the E-to-e
// conversion fired on the requested length instead
// of the adjusted length. BestPattern("en-US", "J")
// returned "h" where ICU returns "hh": the J hour
// was matched as the preferred hour char instead of
// H, so the h candidate won over the HH candidate.
//
// Fix: the E-to-e conversion applies only below the
// adjusted length 3, and J expands to H for matching
// with the preferred hour char substituted at
// adjustment.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression069SkeletonWeekdayJ(t *testing.T) {
	for _, tc := range []struct{ loc, skel, want string }{
		{"en-US", "yMdEE", "EEE, M/d/y"},
		{"en-US", "J", "hh"},
		{"am-ET", "J", "h"},
		{"am-ET", "Jm", "hh:mm"},
		{"en-US", "jj", "h\u202fa"},
	} {
		got, err := datetime.BestPattern(locale.MustParse(tc.loc), tc.skel)
		if err != nil {
			t.Fatalf("BestPattern(%s, %q): %v", tc.loc, tc.skel, err)
		}
		if got != tc.want {
			t.Errorf("BestPattern(%s, %q) = %q, want %q", tc.loc, tc.skel, got, tc.want)
		}
	}
}
