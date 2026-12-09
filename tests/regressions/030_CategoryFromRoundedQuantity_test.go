// Regression 030: plural category was selected from
// the unrounded quantity.
//
// Bug: the first relativetime implementation selected
// the plural category from the raw float64 quantity (as
// plural.SelectFloat does). ICU
// RelativeDateTimeFormatter selects the category from
// the quantity after its number format rounds it to at
// most three fraction digits, so 0.9999 days formats as
// "in 1 day" (category one), not "in 1 days" (category
// other from the unrounded value), and 21.0004 in
// Russian takes the one pattern.
//
// Fix: the category is selected from the rounded
// quantity's DecimalQuantity operands (see
// relativetime/pluraldq.go). This test fails against
// unrounded selection and passes after the fix.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/relativetime"
)

func TestRegression030CategoryFromRoundedQuantity(t *testing.T) {
	en := locale.MustParse("en-US")
	cases := []struct {
		q    float64
		want string
	}{
		{0.9999, "in 1 day"},
		{1.0004, "in 1 day"},
		{1.001, "in 1.001 days"},
		{0.9995, "in 1 day"},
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
	ru := locale.MustParse("ru-RU")
	got, err := relativetime.FormatNumeric(ru, relativetime.Long, 21.0004, relativetime.Day)
	if err != nil {
		t.Fatalf("FormatNumeric(ru-RU, 21.0004): %v", err)
	}
	if got != "через 21 день" {
		t.Errorf("FormatNumeric(ru-RU, 21.0004) = %q, want %q", got, "через 21 день")
	}
}
