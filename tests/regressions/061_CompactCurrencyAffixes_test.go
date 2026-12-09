// Regression 061: compact currency affixes came from
// the standard currency pattern.
//
// Bug: compact currency formatting applied the
// standard currency pattern's affixes around the
// compact number, so ta-IN rendered "€\u00a01.2K"
// (the standard pattern's no-break space) where ICU
// renders "€1.2K" from the compact pattern "¤0K". The
// generated CurrencyCompact table was also empty: the
// generator read a nonexistent JSON key.
//
// Fix: compact currency renders the CLDR currency
// compact patterns, including alphaNextToNumber
// variants for alphabetic symbols, and the generator
// reads the currency compact table from the JSON
// "standard" key.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

func TestRegression061CompactCurrencyAffixes(t *testing.T) {
	ta := locale.MustParse("ta-IN")
	eur, err := number.NewCompactCurrency(ta, number.CompactShort, "EUR")
	if err != nil {
		t.Fatal(err)
	}
	if got := eur.Format(1234); got != "€1.2K" {
		t.Errorf("EUR Format(1234) = %q, want %q", got, "€1.2K")
	}
	chf, err := number.NewCompactCurrency(ta, number.CompactShort, "CHF")
	if err != nil {
		t.Fatal(err)
	}
	if got := chf.Format(1234); got != "CHF\u00a01.2K" {
		t.Errorf("CHF Format(1234) = %q, want %q", got, "CHF\u00a01.2K")
	}
}
