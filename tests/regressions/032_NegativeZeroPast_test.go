// Regression 032: negative zero formatted as future.
//
// Bug: the first relativetime implementation derived
// the direction from quantity < 0, so -0.0 formatted in
// the future ("in 0 days"). ICU treats negative zero
// as past in the numeric and auto forms ("0 days ago",
// "today" for the auto form of day) and renders it
// signed in the directional form ("in -0 days").
//
// Fix: isPast reports q < 0 or (q == 0 and the sign bit
// set), and the directional form formats the quantity
// with its sign bit. This test fails against the
// quantity < 0 test and passes after the fix.
package regressions_test

import (
	"math"
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/relativetime"
)

func TestRegression032NegativeZeroPast(t *testing.T) {
	en := locale.MustParse("en-US")
	negZero := math.Copysign(0, -1)
	got, err := relativetime.FormatNumeric(en, relativetime.Long, negZero, relativetime.Day)
	if err != nil {
		t.Fatalf("FormatNumeric(-0.0): %v", err)
	}
	if got != "0 days ago" {
		t.Errorf("FormatNumeric(-0.0) = %q, want %q", got, "0 days ago")
	}
	got, err = relativetime.FormatDirectional(en, relativetime.Long, negZero, relativetime.Next, relativetime.Day)
	if err != nil {
		t.Fatalf("FormatDirectional(-0.0, Next): %v", err)
	}
	if got != "in -0 days" {
		t.Errorf("FormatDirectional(-0.0, Next) = %q, want %q", got, "in -0 days")
	}
	got, err = relativetime.FormatNumeric(en, relativetime.Long, -0.0001, relativetime.Day)
	if err != nil {
		t.Fatalf("FormatNumeric(-0.0001): %v", err)
	}
	if got != "0 days ago" {
		t.Errorf("FormatNumeric(-0.0001) = %q, want %q", got, "0 days ago")
	}
}
