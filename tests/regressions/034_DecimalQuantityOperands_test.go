// Regression 034: plural operands for huge quantities
// came from the exact decimal value.
//
// Bug: relativetime selected the plural category with
// exact decimal operands (plural.Select on the rounded
// quantity). ICU RelativeDateTimeFormatter selects
// from the DecimalQuantity behind its formatted number,
// whose i operand is the integer part modulo 10^18
// converted to float64 and whose n operand is the
// quantity as float64. Exact operands select "other"
// for Portuguese 10^21 (i = 10^21), where ICU selects
// "one" (i operand 0, matching "i = 0..1"), and "many"
// for Russian 999999999999999872 (exact i%10 = 0),
// where ICU selects "few" (the i operand is the
// float64 value 999999999999999872, whose last digit
// is 2).
//
// Fix: operandsFor derives DecimalQuantity operands
// (n as float64, i modulo 10^18 as float64, v/w/f/t
// from the displayed fraction digits) and the category
// is evaluated from them. This test fails against exact
// operands and passes after the fix.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/relativetime"
)

func TestRegression034DecimalQuantityOperands(t *testing.T) {
	pt := locale.MustParse("pt-BR")
	got, err := relativetime.FormatNumeric(pt, relativetime.Long, 1e21, relativetime.Day)
	if err != nil {
		t.Fatalf("FormatNumeric(pt-BR, 1e21): %v", err)
	}
	if got != "em 1.000.000.000.000.000.000.000 dia" {
		t.Errorf("FormatNumeric(pt-BR, 1e21) = %q, want %q",
			got, "em 1.000.000.000.000.000.000.000 dia")
	}
	ru := locale.MustParse("ru-RU")
	got, err = relativetime.FormatNumeric(ru, relativetime.Long, 999999999999999872.0, relativetime.Day)
	if err != nil {
		t.Fatalf("FormatNumeric(ru-RU, 999999999999999872): %v", err)
	}
	if got != "через 999\u00a0999\u00a0999\u00a0999\u00a0999\u00a0900 дня" {
		t.Errorf("FormatNumeric(ru-RU, 999999999999999872) = %q, want few pattern", got)
	}
	ar := locale.MustParse("ar-EG")
	got, err = relativetime.FormatNumeric(ar, relativetime.Long, 1e18, relativetime.Day)
	if err != nil {
		t.Fatalf("FormatNumeric(ar-EG, 1e18): %v", err)
	}
	if got != "خلال ١٬٠٠٠٬٠٠٠٬٠٠٠٬٠٠٠٬٠٠٠٬٠٠٠ يوم" {
		t.Errorf("FormatNumeric(ar-EG, 1e18) = %q, want other pattern", got)
	}
}
