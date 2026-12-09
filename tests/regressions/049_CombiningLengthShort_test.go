// Regression 049: numeric quarter and fractional
// seconds promoted date-time combining to medium.
//
// Bug: fr-FR yQMdHm combined with the medium
// date-time pattern (comma), but ICU keeps the short
// combining style for a numeric quarter: the comma
// in pt-BR output comes from the pt short combining
// pattern itself, not from a length promotion.
//
// Fix: combining length depends on the date month
// and weekday lengths only. This test fails against
// quarter and fractional promotion rules.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression049CombiningLengthShort(t *testing.T) {
	got, err := datetime.BestPattern(locale.MustParse("fr-FR"), "yQMdHm")
	if err != nil {
		t.Fatal(err)
	}
	if want := "dd/MM/y ('trimestre': Q) HH:mm"; got != want {
		t.Errorf("BestPattern(fr-FR, yQMdHm) = %q, want %q", got, want)
	}
}
