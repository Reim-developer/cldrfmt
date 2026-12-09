// Regression 105: a unit alias resolved its target
// at the aliasing locale instead of restarting
// resolution along the chain.
//
// Bug: Format(ru-RU, Short, 5, FoodCalorie) returned
// "5 kcal", but ICU returns "5 ккал": the root alias
// foodcalorie -> kilocalorie restarts resolution for
// kilocalorie along the Russian chain.
//
// Fix: restart element resolution for the alias
// target from the head of the candidate chain.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/unit"
)

func TestRegression105UnitAliasRestart(t *testing.T) {
	f, err := unit.New(locale.MustParse("ru-RU"), unit.Short)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(5, unit.Foodcalorie), "5 ккал"; got != want {
		t.Errorf("Format(ru-RU, Short, 5, FoodCalorie) = %q, want %q", got, want)
	}
}
