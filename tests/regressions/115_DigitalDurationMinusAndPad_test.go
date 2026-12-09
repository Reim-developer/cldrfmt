// Regression 115: digital durations dropped the
// bidi marks of the minus sign and the zero-padded
// hour field width.
//
// Bug: FormatDigital(ar-EG, -90m) rendered a plain
// "-" prefix, but the CLDR minusSign symbol carries
// an arabic letter mark ("\u061c-١:٣٠:٠٠"); and
// FormatDigital(lt-LT, 90m) rendered "1:30:00"
// where the CLDR hms pattern "hh:mm:ss" pads the
// hour to "01:30:00".
//
// Fix: prefix the locale minusSign symbol verbatim
// and honor the pattern's hour field width.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/duration"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression115DigitalDurationMinusAndPad(t *testing.T) {
	d, err := duration.New(locale.MustParse("lt-LT"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := d.FormatDigital(90*time.Minute), "01:30:00"; got != want {
		t.Errorf("FormatDigital(lt-LT, 90m) = %q, want %q", got, want)
	}
	d, err = duration.New(locale.MustParse("ar-EG"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := d.FormatDigital(-90*time.Minute), "\u061c-١:٣٠:٠٠"; got != want {
		t.Errorf("FormatDigital(ar-EG, -90m) = %q, want %q", got, want)
	}
	d, err = duration.New(locale.MustParse("fa-IR"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := d.FormatDigital(-90*time.Minute), "\u200e−۱:۳۰:۰۰"; got != want {
		t.Errorf("FormatDigital(fa-IR, -90m) = %q, want %q", got, want)
	}
}
