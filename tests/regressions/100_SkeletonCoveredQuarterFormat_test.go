// Regression 100: a Gregorian quarter format covered
// by a calendar quarter format shadowed it.
//
// Bug: BestPattern(th-TH, "yQ") returned
// "QQQQ G y", but ICU returns "QQQ y": the Gregorian
// yQQQQ format is not delivered into the Buddhist
// pool because the Buddhist yyyyQQQ format covers
// its skeleton.
//
// Fix: do not deliver a locale Gregorian format
// whose skeleton a locale calendar format covers.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression100SkeletonCoveredQuarterFormat(t *testing.T) {
	got, err := datetime.BestPattern(locale.MustParse("th-TH"), "yQ")
	if err != nil {
		t.Fatal(err)
	}
	if want := "QQQ y"; got != want {
		t.Errorf("BestPattern(th-TH, \"yQ\") = %q, want %q", got, want)
	}
}
