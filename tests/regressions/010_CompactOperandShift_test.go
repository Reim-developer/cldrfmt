// Regression 010: compact plural operands were taken
// from the mantissa instead of the shifted value.
//
// Bug: the first plural implementation computed the
// operands of a compact value such as "1.5c3" from the
// mantissa (i=1, v=1, f=5), following ICU4J
// FixedDecimal. UTS #35 requires the operands to be
// computed after shifting the decimal point by the
// exponent: "1.5c3" has the operands of 1500 (i=1500,
// v=0), and "1.2005c3" those of 1200.5 (i=1200, f=5).
// The mantissa semantics selected Other for Russian
// "1.5c3" (v=1 defeats every v=0 rule) where the
// shifted semantics select Many (i%10=0), and One for
// French "0.5c3" (mantissa i=0) where the shifted
// semantics select Other (i=500).
//
// Fix: plural operand extraction expands compact forms
// exactly like scientific notation and sets only the e
// operand from the exponent. This test fails against
// the mantissa semantics and passes after the fix.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/plural"
)

func TestRegression010CompactOperandShift(t *testing.T) {
	cases := []struct {
		tag, value string
		want       plural.Category
	}{
		{"ru-RU", "1.5c3", plural.Many},  // 1500: v=0, i%10=0
		{"ru-RU", "0.5c3", plural.Many},  // 500: v=0, i%10=0
		{"fr-FR", "0.5c3", plural.Other}, // 500: i=500 defeats "i = 0..1"
		{"fr-FR", "1.2005c3", plural.Other},
		{"hi-IN", "0.5c3", plural.Other}, // 500: defeats "i = 0 or n = 1"
	}
	for _, c := range cases {
		got, err := plural.Select(locale.MustParse(c.tag), plural.Cardinal, c.value)
		if err != nil {
			t.Errorf("Select(%s, %q): %v", c.tag, c.value, err)
			continue
		}
		if got != c.want {
			t.Errorf("Select(%s, %q) = %v, want %v", c.tag, c.value, got, c.want)
		}
	}
}
