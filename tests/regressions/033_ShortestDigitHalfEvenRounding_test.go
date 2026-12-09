// Regression 033: quantities were rounded on their
// exact binary value.
//
// Bug: the first relativetime quantity formatter
// rounded the float64 quantity to three fraction digits
// on its exact binary value (as strconv.FormatFloat
// with 'f' does). ICU DecimalFormat rounds the
// shortest decimal digits of the value, half-even, so
// 0.0025 formats as "0.002" (the shortest digits tie
// and round to even) where exact-binary rounding gives
// "0.003" (the binary value of 0.0025 lies above the
// tie), and 1234567890123456789 formats with the
// shortest digits 1234567890123456800, not the exact
// binary integer 1234567890123456768.
//
// Fix: round() takes the shortest digits from
// strconv.FormatFloat with 'e' and rounds them
// half-even as decimal digits. This test fails against
// exact-binary rounding and passes after the fix.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/relativetime"
)

func TestRegression033ShortestDigitHalfEvenRounding(t *testing.T) {
	en := locale.MustParse("en-US")
	cases := []struct {
		q    float64
		want string
	}{
		{0.0025, "in 0.002 days"},
		{0.0015, "in 0.002 days"},
		{1.2355, "in 1.236 days"},
		{1.2345, "in 1.234 days"},
		{1234567890123456789.0, "in 1,234,567,890,123,456,800 days"},
	}
	for _, c := range cases {
		got, err := relativetime.FormatNumeric(en, relativetime.Long, c.q, relativetime.Day)
		if err != nil {
			t.Errorf("FormatNumeric(en-US, %v): %v", c.q, err)
			continue
		}
		if got != c.want {
			t.Errorf("FormatNumeric(en-US, %v) = %q, want %q", c.q, got, c.want)
		}
	}
}
