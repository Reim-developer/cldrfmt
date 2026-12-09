// Regression 081: metazone specific names were
// rejected by z parsing.
//
// Bug: parsing the am-ET zzzz text for
// America/New_York (the America_Eastern metazone
// long standard name) failed with "unknown time
// zone". The specific-name index carried only
// per-zone names, not metazone specific names.
//
// Fix: metazone long/short standard and daylight
// names resolve through the metazone reference
// zone for the locale region.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression081MetazoneSpecificName(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("am-ET"), "yyyy-MM-dd HH:mm zzzz")
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.Parse("2026-12-09 08:30 ምስራቃዊ መደበኛ ሰዓት አቆጣጠር")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 9, 13, 30, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Parse = %v; want %v", got, want)
	}
}
