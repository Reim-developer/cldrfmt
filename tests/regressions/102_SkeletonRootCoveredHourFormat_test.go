// Regression 102: a locale hour format covered by a
// root calendar format shadowed it.
//
// Bug: BestPattern(th-TH, "Hm") returned
// "HH:mm น.", but ICU returns "HH:mm": the root
// calendar hour format covers the locale's Hm
// format, so the root pattern wins.
//
// Fix: do not deliver a locale Gregorian format
// whose field signature a root calendar format
// covers.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression102SkeletonRootCoveredHourFormat(t *testing.T) {
	got, err := datetime.BestPattern(locale.MustParse("th-TH"), "Hm")
	if err != nil {
		t.Fatal(err)
	}
	if want := "HH:mm"; got != want {
		t.Errorf("BestPattern(th-TH, \"Hm\") = %q, want %q", got, want)
	}
}
