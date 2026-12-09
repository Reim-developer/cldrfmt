// Regression 070: plain weekday names used format
// day names instead of stand-alone day names.
//
// Bug: FormatWeekday(Plain, Friday) for fi-FI
// returned "perjantaina" (the format-form essive
// name) where ICU returns "perjantai", and km-KH
// Monday returned the format-form name where ICU
// returns the stand-alone name. ICU plain weekday
// forms use stand-alone day names.
//
// Fix: weekdayName reads DaysStand at the style
// width.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/relativetime"
)

func TestRegression070PlainWeekdayStandalone(t *testing.T) {
	fi, err := relativetime.New(locale.MustParse("fi-FI"), relativetime.Long)
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := fi.FormatWeekday(relativetime.Plain, relativetime.Friday)
	if err != nil || !ok {
		t.Fatalf("FormatWeekday: ok=%v err=%v", ok, err)
	}
	if got != "perjantai" {
		t.Errorf("fi-FI plain Friday = %q, want %q", got, "perjantai")
	}
	km, err := relativetime.New(locale.MustParse("km-KH"), relativetime.Long)
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err = km.FormatWeekday(relativetime.Plain, relativetime.Monday)
	if err != nil || !ok {
		t.Fatalf("FormatWeekday: ok=%v err=%v", ok, err)
	}
	if got != "ចន្ទ" {
		t.Errorf("km-KH plain Monday = %q, want %q", got, "ចន្ទ")
	}
}
