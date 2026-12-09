// Regression 076: datetime parsing accepted an
// ASCII hyphen as the minus sign in every locale.
//
// Bug: parsing "-44" with pattern "y" under ar-EG
// succeeded with year -44. ICU accepts only the
// locale minus sign (U+2212 for ar-EG, with an
// optional bidi control prefix) and rejects the
// ASCII hyphen there.
//
// Fix: numeric parsing consumes the locale minus
// sign: the ASCII hyphen where the locale sign is
// the hyphen, otherwise U+2212 with an optional
// bidi control prefix.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression076LocaleMinusSign(t *testing.T) {
	ar, err := datetime.Compile(locale.MustParse("ar-EG"), "y")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ar.Parse("-44"); err == nil {
		t.Errorf("ar-EG Parse(-44) succeeded; want error")
	}
	got, err := ar.Parse("−44")
	if err != nil {
		t.Fatal(err)
	}
	// The proleptic Gregorian calendar resolves year
	// -44 to extended year -44 (45 BC), as ICU does
	// with a proleptic cutover.
	if got.Year() != -44 {
		t.Errorf("ar-EG Parse(U+2212 44) year = %d; want -44", got.Year())
	}
	en, err := datetime.Compile(locale.MustParse("en-US"), "y")
	if err != nil {
		t.Fatal(err)
	}
	got, err = en.Parse("-44")
	if err != nil {
		t.Fatal(err)
	}
	if got.Year() != -44 {
		t.Errorf("en-US Parse(-44) year = %d; want -44", got.Year())
	}
}
