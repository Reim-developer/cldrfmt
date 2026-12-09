// Regression 093: atTime combining patterns resolved
// in the wrong fallback order.
//
// Bug: generated calendar data preferred a calendar's
// standard combining pattern over the locale's Gregorian
// combining patterns, so vi-VN Chinese short datetimes
// combined date and time in the wrong order against ICU.
//
// Fix: resolve combining patterns in ICU's order —
// locale calendar atTime, locale Gregorian atTime, locale
// Gregorian dateTime, locale calendar dateTime, then
// root.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression093AtTimeCombiningOrder(t *testing.T) {
	got, err := datetime.FormatDateTime(
		locale.MustParse("vi-VN-u-ca-chinese"),
		datetime.Short, datetime.Short,
		time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if want := "12:00 01/05/43"; got != want {
		t.Errorf("FormatDateTime = %q; want %q", got, want)
	}
}
