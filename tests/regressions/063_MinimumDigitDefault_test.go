// Regression 063: patterns with no required digits
// rendered without the ICU minimum digit.
//
// Bug: ".##" rendered 0 as "0" and 0.5 as "0.5". ICU
// requires at least one digit: a pattern whose
// integer part is empty gets one minimum fraction
// digit (".##" renders ".0" and ".5"), while a
// pattern with integer-part digits gets one minimum
// integer digit ("#.##" renders "0.5").
//
// Fix: the pattern parser applies the ICU minimum
// digit default when both minimum integer and minimum
// fraction digits are zero.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

func TestRegression063MinimumDigitDefault(t *testing.T) {
	en := locale.MustParse("en-US")
	cases := []struct {
		pattern string
		v       float64
		want    string
	}{
		{".##", 0, ".0"},
		{".##", 0.5, ".5"},
		{".##", 1, "1.0"},
		{"#.##", 0.5, "0.5"},
		{"#.##", 0, "0"},
	}
	for _, tc := range cases {
		f, err := number.Compile(en, tc.pattern)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Format(tc.v); got != tc.want {
			t.Errorf("Compile(%q).Format(%v) = %q, want %q", tc.pattern, tc.v, got, tc.want)
		}
	}
}
