// Regression 073: number parsing flipped the sign
// of positive accounting amounts.
//
// Bug: parsing "1,00 €" with the bg-BG accounting
// formatter returned -1 instead of 1. The negative
// suffix series (currency, ignorables, ")") was
// treated as matched when the input ended after the
// currency symbol: the series flexibility test
// reported every symbol matcher as flexible, so the
// trailing ")" token was skipped at end of input
// instead of restoring the series.
//
// Fix: the flexibility test calls the matcher's
// flexible method instead of only checking that the
// method exists.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

func TestRegression073ParseAccountingSuffixSeries(t *testing.T) {
	f, err := number.NewAccounting(locale.MustParse("bg-BG"), "")
	if err != nil {
		t.Fatal(err)
	}
	v, err := f.Parse("1,00 €")
	if err != nil || v != 1 {
		t.Errorf("Parse(1,00 €) = %v, %v; want 1", v, err)
	}
	v, err = f.Parse("(1,00 €)")
	if err != nil || v != -1 {
		t.Errorf("Parse((1,00 €)) = %v, %v; want -1", v, err)
	}
	en, err := number.NewAccounting(locale.MustParse("en-US"), "USD")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := en.Parse("("); err == nil {
		t.Error("Parse((): want error")
	} else if pe, ok := err.(*number.ParseError); !ok || pe.Pos != 0 {
		t.Errorf("Parse(() error = %v; want ParseError at 0", err)
	}
}
