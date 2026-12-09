// Regression 031: the auto form substituted relative
// forms only for exact -1, 0, and 1 quantities.
//
// Bug: the first relativetime implementation tested the
// raw quantity against -1, 0, and 1 exactly. ICU
// RelativeDateTimeFormatter rounds the absolute
// quantity to two decimal places (Java Math.round
// semantics on quantity*100) before the test, so 0.995
// days formats as "tomorrow", 1.005 days as "tomorrow",
// and 0.005 days as "in 0.005 days" (the multiplication
// 0.005*100 lands on 0.5, which Math.round takes to 1,
// not to 0 as half-even rounding of the decimal digits
// would).
//
// Fix: absoluteKey rounds with math.Floor(|q|*100+0.5)
// and substitutes at magnitudes 0, 1, and 2. This test
// fails against the exact test and passes after the
// fix.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/relativetime"
)

func TestRegression031AbsoluteTwoDecimalRounding(t *testing.T) {
	en := locale.MustParse("en-US")
	cases := []struct {
		q    float64
		want string
	}{
		{0.995, "tomorrow"},
		{1.005, "tomorrow"},
		{0.005, "in 0.005 days"},
		{0.0049, "today"},
		{0.9949, "in 0.995 days"},
		{1.0051, "in 1.005 days"},
		{-0.995, "yesterday"},
		{0.001, "today"},
	}
	for _, c := range cases {
		got, err := relativetime.Format(en, relativetime.Long, c.q, relativetime.Day)
		if err != nil {
			t.Errorf("Format(en-US, %v): %v", c.q, err)
			continue
		}
		if got != c.want {
			t.Errorf("Format(en-US, %v) = %q, want %q", c.q, got, c.want)
		}
	}
}
