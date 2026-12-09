// Regression 056: empty territory elements blocked
// territory name inheritance.
//
// Bug: CLDR locale files mark inherited territory
// names with empty elements (en_GB.xml carries
// <territory type="GB"/>). The generator recorded the
// empty string as the resolved name, so location
// names rendered the country code instead of the
// inherited name: Europe/Berlin in de-DE rendered
// "DE (Ortszeit)" instead of "Deutschland (Ortszeit)",
// and Europe/London in en-GB rendered "GB Time"
// instead of "United Kingdom Time".
//
// Fix: the generator records only non-empty territory
// names, so inheritance continues to the parent
// locale.
package regressions_test

import (
	"testing"
	"time"

	_ "time/tzdata"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression056TerritoryNameInheritance(t *testing.T) {
	at := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		loc, zone, want string
	}{
		{"de-DE", "Europe/Berlin", "Deutschland (Ortszeit)"},
		{"en-GB", "Europe/London", "United Kingdom Time"},
		{"fr-FR", "Europe/Dublin", "heure : Irlande"},
	}
	for _, tc := range cases {
		loc, err := time.LoadLocation(tc.zone)
		if err != nil {
			t.Fatal(err)
		}
		f, err := datetime.Compile(locale.MustParse(tc.loc), "VVVV")
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Format(at.In(loc)); got != tc.want {
			t.Errorf("%s %s VVVV = %q, want %q", tc.loc, tc.zone, got, tc.want)
		}
	}
}
