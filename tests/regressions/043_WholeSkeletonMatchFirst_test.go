// Regression 043: date-time skeletons were always
// split before matching.
//
// Bug: matching always split a skeleton into date and
// time parts and combined the results, so en-US EHm
// produced a combined pattern with a standalone
// weekday ("ccc, HH:mm") instead of the
// whole-skeleton EHm available format "EEE HH:mm".
// ICU uses a candidate covering every skeleton field
// whole when one exists.
//
// Fix: BestPattern first scores the whole skeleton
// and uses the best candidate directly when it misses
// no skeleton field type; splitting is the fallback.
// This test fails against split-first matching.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression043WholeSkeletonMatchFirst(t *testing.T) {
	cases := []struct{ skel, want string }{
		{"EHm", "EEE HH:mm"},
		{"Ez", "ccc, z"},
	}
	en := locale.MustParse("en-US")
	for _, c := range cases {
		got, err := datetime.BestPattern(en, c.skel)
		if err != nil {
			t.Errorf("BestPattern(en-US, %q): %v", c.skel, err)
			continue
		}
		if got != c.want {
			t.Errorf("BestPattern(en-US, %q) = %q, want %q", c.skel, got, c.want)
		}
	}
}
