// Regression 041: fractional seconds used a fixed
// "." separator.
//
// Bug: fractional-second insertion after the seconds
// field always emitted ".", but ICU uses the locale
// decimal separator: de-DE HmsSSS is "HH:mm:ss,SSS".
//
// Fix: the skeleton engine carries the locale decimal
// separator from the generated number data and uses it
// when inserting fractional seconds. This test fails
// against the fixed "." separator.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression041FractionalSeparatorLocaleDecimal(t *testing.T) {
	cases := []struct{ loc, want string }{
		{"de-DE", "HH:mm:ss,SSS"},
		{"en-US", "HH:mm:ss.SSS"},
	}
	for _, c := range cases {
		got, err := datetime.BestPattern(locale.MustParse(c.loc), "HmsSSS")
		if err != nil {
			t.Errorf("BestPattern(%s, HmsSSS): %v", c.loc, err)
			continue
		}
		if got != c.want {
			t.Errorf("BestPattern(%s, HmsSSS) = %q, want %q", c.loc, got, c.want)
		}
	}
}
