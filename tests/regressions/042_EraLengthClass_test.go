// Regression 042: era length adjustment always took
// the skeleton length.
//
// Bug: adjusting an era field to the skeleton length
// turned fr-FR GyMd into "dd/MM/y G", but ICU keeps
// the pattern era length when the skeleton era class
// is shorter than the pattern era class: the fr GyMd
// pattern carries GGGGG and the result keeps it.
//
// Fix: era adjustment compares era length classes
// (abbreviated, wide, narrow) and keeps the pattern
// length when the skeleton class is smaller. This
// test fails against unconditional skeleton lengths.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression042EraLengthClass(t *testing.T) {
	got, err := datetime.BestPattern(locale.MustParse("fr-FR"), "GyMd")
	if err != nil {
		t.Fatal(err)
	}
	if want := "dd/MM/y GGGGG"; got != want {
		t.Errorf("BestPattern(fr-FR, GyMd) = %q, want %q", got, want)
	}
}
