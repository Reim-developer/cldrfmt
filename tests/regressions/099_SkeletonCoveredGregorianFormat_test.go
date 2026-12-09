// Regression 099: a Gregorian format covered by a
// calendar format shadowed the calendar's standard
// pattern for textual day requests.
//
// Bug: BestPattern(fa-IR, "yMddd") returned
// "y/M/d", but ICU returns "y/M/ddd": the Gregorian
// yMd format is not delivered into the Persian
// pool because the Persian yyyyMd format covers its
// skeleton, so the standard date pattern wins and
// the textual day length applies.
//
// Fix: do not deliver a locale Gregorian format
// whose skeleton a locale calendar format covers.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression099SkeletonCoveredGregorianFormat(t *testing.T) {
	got, err := datetime.BestPattern(locale.MustParse("fa-IR"), "yMddd")
	if err != nil {
		t.Fatal(err)
	}
	if want := "y/M/ddd"; got != want {
		t.Errorf("BestPattern(fa-IR, \"yMddd\") = %q, want %q", got, want)
	}
}
