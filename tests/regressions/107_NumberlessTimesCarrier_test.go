// Regression 107: a times compound whose carrier
// pattern is placeholder-less rendered the number.
//
// Bug: Format(ar-EG, Long, 5, MeterSecond) returned
// "٥ متر⋅ثوان", but ICU returns "متر⋅ثوان": the
// carrier is the first part's pattern at its derived
// category (meter at "one" is the placeholder-less
// "متر"), so the compound carries no number.
//
// Fix: derive the compound placeholder position
// from the parts' patterns; a placeholder-less
// carrier renders the name alone.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/unit"
)

func TestRegression107NumberlessTimesCarrier(t *testing.T) {
	f, err := unit.New(locale.MustParse("ar-EG"), unit.Long)
	if err != nil {
		t.Fatal(err)
	}
	u, err := unit.ParseUnit("meter-second")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(5, u), "متر⋅ثوان"; got != want {
		t.Errorf("Format(ar-EG, Long, 5, m·s) = %q, want %q", got, want)
	}
	u, err = unit.ParseUnit("kilogram-meter-per-second")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(5, u), "كيلوغرام⋅أمتار في الثانية"; got != want {
		t.Errorf("Format(ar-EG, Long, 5, kg·m/s) = %q, want %q", got, want)
	}
}
