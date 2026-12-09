// Regression 064: alphabetic compact currency
// detection accepted mixed symbols.
//
// Bug: zh-CN compact currency USD rendered
// "US$\u00a0100万": the alphaNextToNumber pattern
// variant was selected because "US$" contains
// letters. ICU selects the variant only when the
// currency symbol consists entirely of letters, so
// "US$" renders "US$100万" while "CHF" keeps the
// no-break space.
//
// Fix: currencyAlpha requires every symbol rune to be
// a letter.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

func TestRegression064CompactCurrencyAlphaSymbol(t *testing.T) {
	zh := locale.MustParse("zh-CN")
	usd, err := number.NewCompactCurrency(zh, number.CompactShort, "USD")
	if err != nil {
		t.Fatal(err)
	}
	if got := usd.Format(1000000); got != "US$100万" {
		t.Errorf("USD Format(1e6) = %q, want %q", got, "US$100万")
	}
	chf, err := number.NewCompactCurrency(zh, number.CompactShort, "CHF")
	if err != nil {
		t.Fatal(err)
	}
	if got := chf.Format(1000000); got != "CHF\u00a0100万" {
		t.Errorf("CHF Format(1e6) = %q, want %q", got, "CHF\u00a0100万")
	}
}
