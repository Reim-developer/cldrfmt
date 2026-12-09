// Regression 095: Hebrew numerals used final letter
// forms in single-letter numerals.
//
// Bug: the hebr numbering rendered 20 as ך׳ (final kaf)
// where ICU renders כ׳; final (sofit) forms apply only
// when the numeral has at least two letters, as in the
// year 5780, תש״ף.
//
// Fix: use final forms only in multi-letter numerals.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression095HebrewNumeralFinalForms(t *testing.T) {
	got, err := datetime.FormatDate(
		locale.MustParse("he-IL-u-ca-hebrew"),
		datetime.Full,
		time.Date(2019, 10, 19, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if want := "יום שבת, כ׳ בתשרי תש״ף"; got != want {
		t.Errorf("FormatDate = %q; want %q", got, want)
	}
}
