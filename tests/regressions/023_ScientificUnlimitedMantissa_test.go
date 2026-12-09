// Regression 023: the ".E0" scientific pattern rounded
// the mantissa to one significant digit.
//
// Bug: ".E0" (empty integer and fraction parts) was
// normalized to minInt=1, maxInt=1 so the mantissa
// keeps one integer digit, but the significant-digit
// limit was then computed from the normalized minInt
// as 1. ICU treats ".E0" like "#E0": unlimited
// significant digits, so 12345 formats as "1.2345E4".
// The buggy code produced "1E4".
//
// Fix: record the unlimited-significant-digits
// property from the original pattern (minInt, minFrac,
// and maxFrac all zero) before the ".E0" normalization.
// This test fails without the flag and passes with it.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

func TestRegression023ScientificUnlimitedMantissa(t *testing.T) {
	f, err := number.Compile(locale.MustParse("en-US"), ".E0")
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Format(12345); got != "1.2345E4" {
		t.Errorf("Format(12345) = %q, want 1.2345E4", got)
	}
	if got := f.Format(9999); got != "9.999E3" {
		t.Errorf("Format(9999) = %q, want 9.999E3", got)
	}
}
