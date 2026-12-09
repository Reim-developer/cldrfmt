// Regression 084: standalone month text fields
// consumed a month-name suffix ICU leaves
// unconsumed.
//
// Bug: parsing "12月" with pattern "LLLL" under
// ja-JP consumed the whole input. ICU standalone
// month parsing accepts a leading number first
// (PARSE_ALLOW_NUMERIC for L), consuming only
// "12". The resulting instant agreed; the consumed
// length did not.
//
// Fix: L text fields try a numeric parse before
// name matching.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression084StandaloneMonthNumericFirst(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("ja-JP"), "LLLL")
	if err != nil {
		t.Fatal(err)
	}
	got, n, err := f.ParsePrefix("12月", nil)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("ParsePrefix(12月) consumed %d bytes; want 2", n)
	}
	if got.Month() != 12 {
		t.Errorf("ParsePrefix(12月) month = %v; want December", got.Month())
	}
	if _, err := f.Parse("12"); err != nil {
		t.Errorf("Parse(12) = %v; want success", err)
	}
}
