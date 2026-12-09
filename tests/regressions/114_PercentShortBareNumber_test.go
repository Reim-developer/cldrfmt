// Regression 114: percent and permille rendered
// their short and narrow patterns.
//
// Bug: Format(fr-FR, Short, 50, Percent) returned
// "50 %", but ICU MeasureFormat returns the bare
// number "50" at Short and Narrow widths. The Long
// width renders the pattern ("50 pour cent").
//
// Fix: render percent and permille as the bare
// number below Long width.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/unit"
)

func TestRegression114PercentShortBareNumber(t *testing.T) {
	f, err := unit.New(locale.MustParse("fr-FR"), unit.Short)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(50, unit.Percent), "50"; got != want {
		t.Errorf("Format(fr-FR, Short, 50, Percent) = %q, want %q", got, want)
	}
	f, err = unit.New(locale.MustParse("fr-FR"), unit.Long)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(50, unit.Percent), "50 pour cent"; got != want {
		t.Errorf("Format(fr-FR, Long, 50, Percent) = %q, want %q", got, want)
	}
}
