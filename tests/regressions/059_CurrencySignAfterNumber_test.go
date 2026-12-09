// Regression 059: a currency sign directly after the
// numeric part was rejected.
//
// Bug: patterns such as "#,##0.00¤" (the km-KH and
// bn-BD currency patterns) failed with "currency sign
// inside numeric part". ICU ends the numeric part at
// the currency sign and treats it as the suffix.
//
// Fix: the pattern parser transitions to the suffix
// state at a currency sign in the numeric part.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

func TestRegression059CurrencySignAfterNumber(t *testing.T) {
	f, err := number.Compile(locale.MustParse("en-US"), "#,##0.00¤", number.WithCurrency("USD"))
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Format(1234.56); got != "1,234.56$" {
		t.Errorf("Format(1234.56) = %q, want %q", got, "1,234.56$")
	}
}
