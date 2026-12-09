// Regression 011: SelectFloat(NaN) selected a
// non-other category.
//
// Bug: the first float64 operand derivation treated
// NaN as i=0, v=0, f=0 with a non-matching n operand,
// so rules inspecting only i and v matched: Russian
// NaN selected Many ("v = 0 and i % 10 = 0") and
// French NaN selected One ("i = 0..1"). ICU
// PluralRules.select returns Other for NaN.
//
// Fix: SelectFloat returns Other for NaN before operand
// derivation. This test fails against the pre-fix
// derivation and passes after the fix.
package regressions_test

import (
	"math"
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/plural"
)

func TestRegression011NaNSelectsOther(t *testing.T) {
	for _, tag := range []string{"ru-RU", "fr-FR", "en-US", "ar-EG", "pl-PL"} {
		got, err := plural.SelectFloat(locale.MustParse(tag), plural.Cardinal, math.NaN())
		if err != nil {
			t.Errorf("SelectFloat(%s, NaN): %v", tag, err)
			continue
		}
		if got != plural.Other {
			t.Errorf("SelectFloat(%s, NaN) = %v, want other", tag, got)
		}
	}
}
