// Regression 111: a kilogram part used the catalog
// kilogram name inside a times compound.
//
// Bug: Format(bn-BD, Short, 1,
// KilogramMeterPerSecond) returned "১ কেজি⋅মি
// প্রতি সেকেন্ড", but ICU returns "১কিগ্রাম⋅মি
// প্রতি সেকেন্ড": inside a times compound ICU
// composes the kilogram part as kilo plus gram. As
// a whole numerator the catalog name applies
// ("১ কেজি/m²").
//
// Fix: decompose a kilogram part into gram plus
// kilo when composing a times compound.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/unit"
)

func TestRegression111KilogramPartComposition(t *testing.T) {
	f, err := unit.New(locale.MustParse("bn-BD"), unit.Short)
	if err != nil {
		t.Fatal(err)
	}
	u, err := unit.ParseUnit("kilogram-meter-per-second")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(1, u), "১কিগ্রাম⋅মি প্রতি সেকেন্ড"; got != want {
		t.Errorf("Format(bn-BD, Short, 1, kg·m/s) = %q, want %q", got, want)
	}
	u, err = unit.ParseUnit("kilogram-per-square-meter")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(1, u), "১ কেজি/m²"; got != want {
		t.Errorf("Format(bn-BD, Short, 1, kg/m²) = %q, want %q", got, want)
	}
}
