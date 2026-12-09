// Regression 098: week skeletons for non-Gregorian
// calendars matched Gregorian plural-count formats.
//
// Bug: BestPattern(fa-IR, "yw") returned a
// plural-count skeleton error, but ICU returns the
// appended pattern "y ('هفته': w)": ICU's Gregorian
// fallback does not deliver Gregorian plural-count
// formats into a non-Gregorian calendar's pattern
// pool, so no count-variant candidate exists there.
//
// Fix: exclude plural-count variants from the
// Gregorian formats merged into non-Gregorian
// calendars.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression098SkeletonGregorianCountVariants(t *testing.T) {
	got, err := datetime.BestPattern(locale.MustParse("fa-IR"), "yw")
	if err != nil {
		t.Fatal(err)
	}
	if want := "y ('هفته': w)"; got != want {
		t.Errorf("BestPattern(fa-IR, \"yw\") = %q, want %q", got, want)
	}
}
