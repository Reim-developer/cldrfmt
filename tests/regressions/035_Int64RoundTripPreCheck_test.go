// Regression 035: "=" relations accepted n operands
// above the int64 range.
//
// Bug: the first DecimalQuantity operand evaluation
// tested "=" relations by float64 remainder alone, so
// Arabic 1.2345678901234568e29 satisfied "n % 100 =
// 11..99" (the float64 remainder is 56) and selected
// "many". ICU RangeConstraint first requires the
// operand to round-trip through int64
// (value - float64(int64(value)) == 0 with Java's
// saturating conversion); above the int64 range the
// round trip changes the value, so no "=" relation on
// n holds and the category is "other".
//
// Fix: dqRelation.eval applies the int64 round-trip
// pre-check for "=" and "!=" relations before the
// remainder. This test fails without the pre-check and
// passes after the fix.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/relativetime"
)

func TestRegression035Int64RoundTripPreCheck(t *testing.T) {
	ar := locale.MustParse("ar-EG")
	got, err := relativetime.FormatNumeric(ar, relativetime.Long, 1.2345678901234568e29, relativetime.Day)
	if err != nil {
		t.Fatalf("FormatNumeric(ar-EG, 1.2345678901234568e29): %v", err)
	}
	if got != "خلال ١٢٣٬٤٥٦٬٧٨٩٬٠١٢٬٣٤٥٬٦٨٠٬٠٠٠٬٠٠٠٬٠٠٠٬٠٠٠ يوم" {
		t.Errorf("FormatNumeric(ar-EG, 1.2345678901234568e29) = %q, want other pattern", got)
	}
	// Below the int64 range the remainder still applies:
	// 1.2345678901234568e18 has n%100 = 68, many.
	got, err = relativetime.FormatNumeric(ar, relativetime.Long, 1.2345678901234568e18, relativetime.Day)
	if err != nil {
		t.Fatalf("FormatNumeric(ar-EG, 1.2345678901234568e18): %v", err)
	}
	if got != "خلال ١٬٢٣٤٬٥٦٧٬٨٩٠٬١٢٣٬٤٥٦٬٨٠٠ يومًا" {
		t.Errorf("FormatNumeric(ar-EG, 1.2345678901234568e18) = %q, want many pattern", got)
	}
}
