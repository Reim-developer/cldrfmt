// Regression 020: Schubfach digit stripping stopped
// one digit too early, producing 17-digit mantissas.
//
// Bug: the strip loop required the stripped candidate
// to lie strictly between the interval bounds rounded
// toward the candidate (ceil of the lower bound, floor
// of the upper). For 9.999 the lower bound rounds up
// to exactly the candidate, so stripping stopped and
// the final choice picked the 16-digit candidate
// 9999000000000001 instead of 9999. ICU formats 9.999
// with "#E0" as "9.999E0"; the buggy code produced
// "9.999000000000001E0". 1e23 likewise produced
// "9.999999999999999E22" instead of "1E23".
//
// Fix: strip while both coarser candidates (vr and
// vr+1) stay inside the exact interval, matching the
// Schubfach strip condition. This test fails against
// the strict-bounds condition and passes after the fix.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

func TestRegression020SchubfachStripCondition(t *testing.T) {
	f, err := number.Compile(locale.MustParse("en-US"), "#E0")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		v    float64
		want string
	}{
		{9.999, "9.999E0"},
		{1e23, "1E23"},
		{2.675, "2.675E0"},
		{0.1, "1E-1"},
	}
	for _, c := range cases {
		if got := f.Format(c.v); got != c.want {
			t.Errorf("Format(%v) = %q, want %q", c.v, got, c.want)
		}
	}
}
