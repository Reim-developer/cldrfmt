// Regression 005: week year rendered as year of era.
//
// Bug: the Y field converted week years <= 0 to year-of-
// era form (0 -> 1), and negative week years used the
// hour-format minus sign. ICU renders the week year as
// an extended year (0 -> "0", -43 -> "-43") with the
// locale number minus sign (ASCII hyphen in fr, U+061C
// for Arabic-Indic digits in ar-EG).
//
// Fix: formatter commit 70f0251 and generator commit
// f606095 (number minus sign in the locale tables).
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression005WeekYearExtended(t *testing.T) {
	yearZero := time.UnixMilli(-62160782400000).UTC()
	negative := time.UnixMilli(-63517780800000).UTC()
	cases := []struct {
		tag, pattern string
		at           time.Time
		want         string
	}{
		{"en-US", "Y", yearZero, "0"},
		{"en-US", "YYYY", yearZero, "0000"},
		{"fr-FR", "Y", negative, "-43"},
		{"ar-EG", "Y", negative, "\u061c٤٣"},
	}
	for _, tc := range cases {
		f, err := datetime.Compile(locale.MustParse(tc.tag), tc.pattern)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Format(tc.at); got != tc.want {
			t.Errorf("%s %q = %q, want %q", tc.tag, tc.pattern, got, tc.want)
		}
	}
}
