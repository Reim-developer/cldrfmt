// Regression 086: VV parsing matched "Etc/GMT"
// inside "Etc/GMT+7".
//
// Bug: parsing "Etc/GMT+7" with pattern VV
// resolved to Etc/GMT (offset zero). The zone-ID
// index had no Etc/GMT±N entries, so the shorter
// Etc/GMT ID matched first.
//
// Fix: the zone-ID index includes the Etc/GMT±N
// fixed-offset IDs.
package regressions_test

import (
	"testing"
	"time"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression086EtcGMTSignedID(t *testing.T) {
	f, err := datetime.Compile(locale.MustParse("en-US"), "yyyy-MM-dd HH:mm VV")
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.Parse("2026-12-09 13:30 Etc/GMT+7")
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 12, 9, 20, 30, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("Parse = %v; want %v", got, want)
	}
}
