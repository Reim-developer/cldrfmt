// Regression 062: SelectFloat diverged from ICU for
// large integer doubles and infinities.
//
// Bug: lv-LV SelectFloat(1e19) returned zero (n % 10
// = 0 on the exact value) where ICU returns other:
// ICU RangeConstraint checks integer range relations
// with value - (long)value == 0 in double arithmetic,
// and the (long) conversion saturates above 2^63, so
// 1e19 fails the check. fil-PH SelectFloat(+Inf)
// returned one where ICU returns other for
// infinities.
//
// Fix: floatOperands records the (long) round-trip
// failure and integer range relations on n fail as in
// ICU; SelectFloat returns Other for infinities.
package regressions_test

import (
	"math"
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/plural"
)

func TestRegression062SelectFloatLargeIntegers(t *testing.T) {
	lv := locale.MustParse("lv-LV")
	fil := locale.MustParse("fil-PH")
	cases := []struct {
		loc  locale.Locale
		v    float64
		want plural.Category
	}{
		{lv, 1e18, plural.Zero},
		{lv, 1e19, plural.Other},
		{lv, 1e21, plural.Other},
		{fil, math.Inf(1), plural.Other},
		{fil, math.Inf(-1), plural.Other},
		{fil, 1e19, plural.One},
	}
	for _, tc := range cases {
		got, err := plural.SelectFloat(tc.loc, plural.Cardinal, tc.v)
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Errorf("SelectFloat(%s, %v) = %v, want %v", tc.loc.Tag(), tc.v, got, tc.want)
		}
	}
}
