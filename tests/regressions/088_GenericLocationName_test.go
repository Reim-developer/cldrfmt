// Regression 088: v parsing rejected generic
// location names.
//
// Bug: parsing the am-ET v text for Europe/Paris
// (the France location name) failed with "unknown
// time zone". Formatting renders the generic
// location name when no generic non-location name
// applies, and ICU generic parsing accepts it.
//
// Fix: v parsing accepts generic location names.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression088GenericLocationName(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("am-ET"), "yyyy-MM-dd HH:mm v")
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.Parse("2026-12-09 14:30 ፈረንሳይ ሰዓት")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 9, 13, 30, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Parse = %v; want %v", got, want)
	}
}
