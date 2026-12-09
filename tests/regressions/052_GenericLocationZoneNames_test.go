// Regression 052: generic and location zone names
// used the metazone generic name or the localized GMT
// format where ICU applies its generic name algorithm.
//
// Bug: the v field returned the metazone generic name
// directly (or the GMT format when no generic name
// existed), and V count 4 returned the generic name.
// ICU instead: a zone with no daylight saving in
// effect or in prospect uses its standard specific
// name (Asia/Tokyo vvvv is "Japan Standard Time", not
// "Japan Time"); a metazone generic name whose
// reference zone offsets differ from the zone is
// disambiguated with the location (America/Punta_Arenas
// is "Chile Time (Punta Arenas)"); where no generic
// name applies, the location name applies
// (Asia/Kathmandu is "Nepal Time"); and V count 4 is
// the location name (America/Los_Angeles is
// "Los Angeles Time", not "Pacific Time").
//
// Fix: genericNonLocationName, partialLocationName,
// and locationName in datetime/format.go, with
// metazone period offsets, zone countries, primary
// zones, and reference zones generated into cldrdata.
package regressions_test

import (
	"testing"
	"time"

	_ "time/tzdata"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression052GenericLocationZoneNames(t *testing.T) {
	cases := []struct {
		zone, pattern, want string
	}{
		{"Asia/Tokyo", "vvvv", "Japan Standard Time"},
		{"Asia/Tokyo", "v", "Japan Time"},
		{"America/Punta_Arenas", "vvvv", "Chile Time (Punta Arenas)"},
		{"Asia/Kathmandu", "vvvv", "Nepal Time"},
		{"America/Los_Angeles", "VVVV", "Los Angeles Time"},
		{"Europe/Dublin", "VVVV", "Ireland Time"},
		{"America/Mexico_City", "vvvv", "Central Standard Time"},
	}
	at := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	for _, tc := range cases {
		loc, err := time.LoadLocation(tc.zone)
		if err != nil {
			t.Fatal(err)
		}
		f, err := datetime.Compile(locale.MustParse("en-US"), tc.pattern)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Format(at.In(loc)); got != tc.want {
			t.Errorf("%s %s = %q, want %q", tc.zone, tc.pattern, got, tc.want)
		}
	}
}
