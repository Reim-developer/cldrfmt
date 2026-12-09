// Regression 006: localized GMT format used an ASCII
// hyphen for locales whose hour format specifies a
// typographic minus.
//
// Bug: the GMT offset sign was synthesized as "+" or
// "-", ignoring the sign literal in the CLDR hour
// format pattern. fr and sv specify U+2212 in the
// negative pattern ("+HH:mm;−HH:mm"), so fallbacks such
// as "UTC−8" came out as "UTC-8".
//
// Fix: formatter commit 70f0251 (sign taken from the
// hour format pattern prefix).
package regressions_test

import (
	"testing"
	"time"

	_ "time/tzdata"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression006LocalizedGmtMinusSign(t *testing.T) {
	la, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 1, 15, 12, 0, 0, 0, la)
	cases := []struct {
		tag, want string
	}{
		{"fr-FR", "UTC\u22128"},
		{"sv-SE", "GMT\u22128"},
	}
	for _, tc := range cases {
		f, err := datetime.Compile(locale.MustParse(tc.tag), "z")
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Format(at); got != tc.want {
			t.Errorf("%s z = %q, want %q", tc.tag, got, tc.want)
		}
	}
}
