// Regression 060: compact pattern zero counting
// included the negative subpattern.
//
// Bug: compact patterns with a negative subpattern
// (sw-KE long "elfu 0;elfu -0") counted zeros across
// both subpatterns, halving the divisor exponent:
// 1000 rendered "elfu 10" instead of "elfu 1", and
// negatives rendered "-elfu 1.2" instead of the
// pattern's "elfu -1.2".
//
// Fix: the divisor counts zeros in the positive
// subpattern only, and a negative subpattern carries
// the sign at its '-' position.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

func TestRegression060CompactNegativeSubpattern(t *testing.T) {
	f, err := number.NewCompact(locale.MustParse("sw-KE"), number.CompactLong)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		v    float64
		want string
	}{
		{1000, "elfu 1"},
		{1234, "elfu 1.2"},
		{-1234, "elfu -1.2"},
		{2100, "elfu 2.1"},
	}
	for _, tc := range cases {
		if got := f.Format(tc.v); got != tc.want {
			t.Errorf("Format(%v) = %q, want %q", tc.v, got, tc.want)
		}
	}
}
