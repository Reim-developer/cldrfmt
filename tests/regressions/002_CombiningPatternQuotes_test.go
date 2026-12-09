// Regression 002: quoted literals in date-time combining
// patterns leaked into output.
//
// Bug: FormatDateTime substituted the formatted date and
// time into the CLDR atTime combining pattern verbatim,
// so LDML quote delimiters around literal text (for
// example 'at' in en, 'lúc' in vi) appeared in the
// output.
//
// Fix: formatter commit 70f0251 (unquoteCombining removes
// quote delimiters from the combining pattern before
// substitution).
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression002CombiningPatternQuotes(t *testing.T) {
	at := time.Date(2026, 12, 9, 15, 4, 5, 0, time.UTC)
	cases := []struct {
		tag  string
		want string
	}{
		{"en-US", "Wednesday, December 9, 2026 at 3:04:05\u202fPM Coordinated Universal Time"},
		{"vi-VN", "lúc 15:04:05 Giờ Phối hợp Quốc tế Thứ Tư, 9 tháng 12, 2026"},
	}
	for _, tc := range cases {
		loc := locale.MustParse(tc.tag)
		got, err := datetime.FormatDateTime(loc, datetime.Full, datetime.Full, at)
		if err != nil {
			t.Fatalf("FormatDateTime(%s): %v", tc.tag, err)
		}
		if got != tc.want {
			t.Errorf("FormatDateTime(%s) = %q, want %q", tc.tag, got, tc.want)
		}
	}
}
