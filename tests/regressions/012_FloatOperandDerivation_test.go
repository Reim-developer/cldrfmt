// Regression 012: float64 operands were derived from
// the shortest decimal representation.
//
// Bug: the first SelectFloat derived operands by
// formatting the float64 with strconv shortest form
// and parsing it as an exact decimal. ICU
// FixedDecimal(double) derives operands differently:
// v comes from FixedDecimal.decimals (a 6-digit
// truncation test below 10^9, a %1.15e derivation
// above), f from a rounded scaling, and the i operand
// is the 32-bit truncation of the integer value
// (capped at 10^18). The shortest-form derivation
// selected Many for Russian 1e15 (exact i%10=0) where
// ICU selects Other (truncated i=-1530494976), and
// Other for Russian 1e-7 (v=7) where ICU selects Many
// (decimals yields v=0, i=0).
//
// Fix: SelectFloat replicates the ICU derivation
// exactly (icuDecimals, icuFractionalDigits, Java
// Math.round semantics, 32-bit i truncation). This
// test fails against the shortest-form derivation and
// passes after the fix.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/plural"
)

func TestRegression012FloatOperandDerivation(t *testing.T) {
	ru := locale.MustParse("ru-RU")
	cases := []struct {
		f    float64
		want plural.Category
	}{
		{1e15, plural.Other},
		{1e21, plural.Other},
		{999999999999999.0, plural.Other},
		{1e-7, plural.Many},
		{1.005, plural.Other},
		{21, plural.One},
	}
	for _, c := range cases {
		got, err := plural.SelectFloat(ru, plural.Cardinal, c.f)
		if err != nil {
			t.Errorf("SelectFloat(ru-RU, %v): %v", c.f, err)
			continue
		}
		if got != c.want {
			t.Errorf("SelectFloat(ru-RU, %v) = %v, want %v", c.f, got, c.want)
		}
	}
}
