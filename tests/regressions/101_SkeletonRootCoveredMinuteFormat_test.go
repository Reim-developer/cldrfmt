// Regression 101: a locale minute format covered by
// a root calendar format shadowed it.
//
// Bug: BestPattern(fa-IR, "mmss") returned
// "mm:ss", but ICU returns "m:ss": the root
// calendar minute format covers the locale's mmss
// format, so the locale's ms format wins and its
// one-digit minute applies.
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

func TestRegression101SkeletonRootCoveredMinuteFormat(t *testing.T) {
	got, err := datetime.BestPattern(locale.MustParse("fa-IR"), "mmss")
	if err != nil {
		t.Fatal(err)
	}
	if want := "m:ss"; got != want {
		t.Errorf("BestPattern(fa-IR, \"mmss\") = %q, want %q", got, want)
	}
}
