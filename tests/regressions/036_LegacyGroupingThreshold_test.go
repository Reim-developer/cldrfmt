// Regression 036: grouping honored CLDR
// minimumGroupingDigits.
//
// Bug: the first relativetime quantity formatter
// applied the CLDR minimumGroupingDigits value (2 for
// Spanish, Italian, and Polish), leaving 1000
// ungrouped. The ICU DecimalFormat behind
// RelativeDateTimeFormatter is the legacy formatter,
// whose minimum grouping digits is 1: it groups 1000
// as "1.000" in Spanish. CLDR minimumGroupingDigits
// takes effect in ICU's newer number formatting, not
// in the legacy DecimalFormat this package mirrors.
//
// Fix: grouping applies whenever the integer part is
// longer than the primary grouping size. This test
// fails when minimumGroupingDigits is honored and
// passes after the fix.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/relativetime"
)

func TestRegression036LegacyGroupingThreshold(t *testing.T) {
	cases := []struct {
		tag  string
		want string
	}{
		{"es-ES", "dentro de 1.000 días"},
		{"it-IT", "tra 1.000 giorni"},
		{"pl-PL", "za 1\u00a0000 dni"},
	}
	for _, c := range cases {
		got, err := relativetime.FormatNumeric(locale.MustParse(c.tag), relativetime.Long, 1000, relativetime.Day)
		if err != nil {
			t.Errorf("FormatNumeric(%s, 1000): %v", c.tag, err)
			continue
		}
		if got != c.want {
			t.Errorf("FormatNumeric(%s, 1000) = %q, want %q", c.tag, got, c.want)
		}
	}
}
