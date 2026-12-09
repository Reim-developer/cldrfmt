// Regression 022: zero-digit currencies rendered a
// trailing decimal separator.
//
// Bug: the decimal separator was shown when the
// effective maximum fraction digits were zero and the
// pattern contained a decimal point (the "#." rule).
// Currency override sets the effective maximum to the
// currency's fraction digits, so JPY (0 digits) with
// pattern "¤#,##0.00" rendered "¥1,234." instead of
// "¥1,234".
//
// Fix: the separator rule inspects the pattern's own
// maximum fraction digits, not the currency-overridden
// value. This test fails against the effective-value
// rule and passes after the fix.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

func TestRegression022CurrencySeparatorZeroDigits(t *testing.T) {
	en := locale.MustParse("en-US")
	jpy, err := number.NewCurrency(en, "JPY")
	if err != nil {
		t.Fatal(err)
	}
	if got := jpy.Format(1234.5); got != "¥1,234" {
		t.Errorf("JPY 1234.5 = %q, want ¥1,234", got)
	}
	dot, err := number.Compile(en, "#.")
	if err != nil {
		t.Fatal(err)
	}
	if got := dot.Format(5); got != "5." {
		t.Errorf("pattern #. Format(5) = %q, want 5.", got)
	}
}
