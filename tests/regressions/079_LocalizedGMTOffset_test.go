// Regression 079: localized GMT offsets with
// locale digits were parsed as offset zero.
//
// Bug: parsing the ar-EG ZZZZ text for Europe/Paris
// (the locale GMT prefix followed by "+01:00" in
// Arabic-Indic digits) produced offset 0 instead of
// +01:00. The GMT parser matched only the ASCII
// GMT/UTC prefixes, and the offset digit reader
// compared a byte count against a digit count, so
// two multi-byte digits never satisfied a
// two-digit minute field.
//
// Fix: the GMT parser matches the locale GMT format
// and GMT-zero string, and offset digits are read
// as decimal digits in any script with digit counts
// tracked separately from byte counts.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression079LocalizedGMTOffset(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("ar-EG"), "yyyy-MM-dd HH:mm ZZZZ")
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.Parse("٢٠٢٦-١٢-٠٩ ١٤:٣٠ غرينتش+٠١:٠٠")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 9, 13, 30, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Parse = %v; want %v", got, want)
	}
	am, err := datetime.Compile(locale.MustParse("am-ET"), "yyyy-MM-dd HH:mm ZZZZ")
	if err != nil {
		t.Fatal(err)
	}
	got, err = am.Parse("2026-12-09 13:30 ጂ ኤም ቲ+0")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 9, 13, 30, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("am Parse = %v; want %v", got, want)
	}
}
