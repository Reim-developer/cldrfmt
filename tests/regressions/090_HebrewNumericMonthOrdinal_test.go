// Regression 090: Hebrew numeric months ignored the
// absent Adar I slot in non-leap years.
//
// Bug: numeric month rendering and parsing used the
// ordinal position directly, so Adar in a non-leap year
// rendered as month 6 in the wrong slot and numeric
// months after Adar were off by one against ICU.
//
// Fix: convert between the ICU month slot (Adar I = 5,
// Adar II = 6) and the numeric ordinal, skipping the
// Adar I slot in non-leap years.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression090HebrewNumericMonthOrdinal(t *testing.T) {
	loc := locale.MustParse("en-US-u-ca-hebrew")
	f, err := datetime.Compile(loc, "M MMM")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		t    time.Time
		want string
	}{
		{time.Date(2025, 3, 15, 12, 0, 0, 0, time.UTC), "6 Adar"},
		{time.Date(2024, 3, 10, 12, 0, 0, 0, time.UTC), "6 Adar I"},
		{time.Date(2024, 4, 8, 12, 0, 0, 0, time.UTC), "7 Adar II"},
	}
	for _, c := range cases {
		if got := f.Format(c.t); got != c.want {
			t.Errorf("Format(%v) = %q; want %q", c.t, got, c.want)
		}
	}
	p, err := datetime.Compile(loc, "y-M-d")
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.Parse("5785-6-15")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2025, 3, 15, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Parse(5785-6-15) = %v; want %v", got, want)
	}
}
