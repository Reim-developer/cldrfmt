// Regression 091: the Islamic related year was derived
// from the Gregorian year of the year start.
//
// Bug: the r field rendered the Gregorian year in which
// the Islamic year begins (or its middle), which
// disagrees with ICU for years beginning late in
// December: ICU computes the related year by an
// arithmetic approximation on the Islamic year number
// alone (67 Islamic years span 65 Gregorian years).
//
// Fix: replicate ICU's approximation for formatting and
// its inverse for parsing.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression091IslamicRelatedYear(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("en-US-u-ca-islamic"), "r")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		t    time.Time
		want string
	}{
		// AH -685 begins 19 Dec -44 (proleptic); ICU
		// relates it to -43.
		{time.UnixMilli(-63517780800000).UTC(), "-43"},
		// AH 1430 begins 28 Dec 2008; ICU relates it
		// to 2008.
		{time.Date(2008, 12, 28, 12, 0, 0, 0, time.UTC), "2008"},
		// AH 1027 begins 28 Dec 1617; ICU relates it
		// to 1618.
		{time.Date(1617, 12, 28, 12, 0, 0, 0, time.UTC), "1618"},
	}
	for _, c := range cases {
		if got := f.Format(c.t); got != c.want {
			t.Errorf("Format(%v) = %q; want %q", c.t, got, c.want)
		}
	}
}
