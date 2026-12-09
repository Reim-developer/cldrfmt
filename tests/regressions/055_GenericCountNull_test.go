// Regression 055: v field counts other than 1 and 4
// rendered generic names.
//
// Bug: vv and vvv rendered the short generic name and
// vvvvv rendered the long generic name. The v field
// defines count 1 (short generic) and count 4 (long
// generic) only; ICU renders other counts as the
// string "null".
//
// Fix: handleZoneGeneric in datetime/format.go
// dispatches on count 1 and 4 and renders "null"
// otherwise.
package regressions_test

import (
	"testing"
	"time"

	_ "time/tzdata"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression055GenericCountNull(t *testing.T) {
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC).In(loc)
	for _, pattern := range []string{"vv", "vvv", "vvvvv"} {
		f, err := datetime.Compile(locale.MustParse("en-US"), pattern)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.Format(at); got != "null" {
			t.Errorf("%s = %q, want %q", pattern, got, "null")
		}
	}
}
