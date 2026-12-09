// Regression 058: localized GMT offsets dropped the
// hour-format literal suffix.
//
// Bug: gmtOffset rendered the sign, hour, and minutes
// of the CLDR hour format but dropped literal text
// after the minute field. The he hour format carries
// a left-to-right mark (U+200E) after the minute
// field of its negative form, so he-IL negative GMT
// offsets rendered one U+200E (from the GMT format)
// where ICU renders two.
//
// Fix: gmtOffset in datetime/format.go appends the
// hour-format suffix after the offset digits.
package regressions_test

import (
	"testing"
	"time"

	_ "time/tzdata"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression058GMTOffsetSuffix(t *testing.T) {
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 9, 15, 4, 5, 0, time.UTC).In(loc)
	cases := []struct {
		pattern, want string
	}{
		{"ZZZZ", "GMT-08:00\u200e\u200e"},
		{"z", "GMT-8\u200e"},
	}
	for _, tc := range cases {
		f, err := datetime.Compile(locale.MustParse("he-IL"), tc.pattern)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Format(at); got != tc.want {
			t.Errorf("he-IL %s = %q, want %q", tc.pattern, got, tc.want)
		}
	}
}
