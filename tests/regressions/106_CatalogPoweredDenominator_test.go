// Regression 106: a powered denominator part naming
// a catalog unit composed through the generic per
// pattern instead of the catalog per-unit pattern.
//
// Bug: Format(am-ET, Long, 1,
// KilogramPerSquareMeter) returned a per-pattern
// composition, but ICU returns "1 ኪሎግራም/ሜ²": the
// square-meter per-unit pattern carries the
// composition.
//
// Fix: a single denominator part naming a catalog
// unit with a per-unit pattern composes through
// that pattern, at any power or prefix.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/unit"
)

func TestRegression106CatalogPoweredDenominator(t *testing.T) {
	f, err := unit.New(locale.MustParse("am-ET"), unit.Long)
	if err != nil {
		t.Fatal(err)
	}
	u, err := unit.ParseUnit("kilogram-per-square-meter")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(1, u), "1 ኪሎግራም/ሜ²"; got != want {
		t.Errorf("Format(am-ET, Long, 1, kg/m²) = %q, want %q", got, want)
	}
}
