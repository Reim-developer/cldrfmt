// Regression 057: plain weekday names at the Short
// style used the abbreviated day width.
//
// Bug: WeekdayDisplayName and FormatWeekday with Plain
// at the Short style returned the CLDR abbreviated day
// name ("Sun", "lun."). ICU plain weekday forms at the
// short style use the CLDR short day width ("Su",
// "lu").
//
// Fix: weekdayName in relativetime/relativetime.go
// selects the short day width for the Short style.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/relativetime"
)

func TestRegression057WeekdayShortWidth(t *testing.T) {
	cases := []struct {
		loc  string
		wd   relativetime.Weekday
		want string
	}{
		{"en-US", relativetime.Sunday, "Su"},
		{"en-US", relativetime.Wednesday, "We"},
		{"fr-FR", relativetime.Monday, "lu"},
		{"pl-PL", relativetime.Friday, "pią"},
		{"vi-VN", relativetime.Monday, "T2"},
	}
	for _, tc := range cases {
		f, err := relativetime.New(locale.MustParse(tc.loc), relativetime.Short)
		if err != nil {
			t.Fatal(err)
		}
		got, err := f.WeekdayDisplayName(tc.wd)
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Errorf("%s WeekdayDisplayName(%d) = %q, want %q", tc.loc, int(tc.wd), got, tc.want)
		}
	}
}
