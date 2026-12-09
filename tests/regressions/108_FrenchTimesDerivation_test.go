// Regression 108: times-compound parts always used
// the "one" category for non-final parts.
//
// Bug: Format(fr-FR, Long, 5, GramMeter) returned
// "5 gramme-mètres", but ICU returns
// "5 grammes-mètres": the French derivation rules
// inflect both times components at the compound
// category.
//
// Fix: derive part categories from the CLDR
// grammatical derivation rules per language.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/unit"
)

func TestRegression108FrenchTimesDerivation(t *testing.T) {
	f, err := unit.New(locale.MustParse("fr-FR"), unit.Long)
	if err != nil {
		t.Fatal(err)
	}
	u, err := unit.ParseUnit("gram-meter")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(5, u), "5\u00a0grammes-mètres"; got != want {
		t.Errorf("Format(fr-FR, Long, 5, g·m) = %q, want %q", got, want)
	}
}
