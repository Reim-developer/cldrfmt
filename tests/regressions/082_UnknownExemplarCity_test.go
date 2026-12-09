// Regression 082: the unknown-city exemplar name
// was rejected by VVV parsing.
//
// Bug: parsing the am-ET VVV text for UTC (the
// locale unknown-city name) failed. The exemplar
// index carried only per-zone exemplar cities, not
// the unknown-city name that formatting renders
// for zones without an exemplar city.
//
// Fix: the locale unknown-city name resolves to
// the Etc/Unknown zone, which converts at offset
// zero.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression082UnknownExemplarCity(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("am-ET"), "yyyy-MM-dd HH:mm VVV")
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.Parse("2026-12-09 13:30 ያልታወቀ ከተማ")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 9, 13, 30, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Parse = %v; want %v", got, want)
	}
}
