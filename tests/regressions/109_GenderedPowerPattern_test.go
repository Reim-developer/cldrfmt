// Regression 109: power patterns ignored the base
// unit's grammatical gender.
//
// Bug: Format(fr-FR, Long, 5, GramPerSecondSquared)
// returned "5 grammes par seconde carré", but ICU
// returns "5 grammes par seconde carrée": seconde is
// feminine, and the power2 pattern has a feminine
// variant.
//
// Fix: capture unit gender and gender variants of
// the power patterns, and select by base-unit
// gender.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/unit"
)

func TestRegression109GenderedPowerPattern(t *testing.T) {
	f, err := unit.New(locale.MustParse("fr-FR"), unit.Long)
	if err != nil {
		t.Fatal(err)
	}
	u, err := unit.ParseUnit("gram-per-second-squared")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(5, u), "5\u00a0grammes par seconde carrée"; got != want {
		t.Errorf("Format(fr-FR, Long, 5, g/s²) = %q, want %q", got, want)
	}
	f, err = unit.New(locale.MustParse("ar-EG"), unit.Long)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(5, u), "٥ غرامات لكل ثانية مربّعة"; got != want {
		t.Errorf("Format(ar-EG, Long, 5, g/s²) = %q, want %q", got, want)
	}
}
