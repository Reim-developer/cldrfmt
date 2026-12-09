// Regression 096: skeleton year patterns for
// default-calendar locales lost the era field.
//
// Bug: BestPattern(th-TH, "y") returned "y", but ICU
// returns "G y": the root Gregorian year format
// overrode the root Buddhist year format synthesized
// with its era, because the generator merged the
// merged Gregorian formats (root included) above the
// synthesized root calendar formats.
//
// Fix: merge the root Gregorian formats below the
// synthesized root calendar formats, with the
// locale's Gregorian formats between them.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression096SkeletonRootCalendarEra(t *testing.T) {
	cases := []struct{ loc, skel, want string }{
		{"th-TH", "y", "G y"},
		{"am-ET", "y", "y"},
		{"am-ET", "Gy", "y G"},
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
