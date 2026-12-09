// Regression 003: Asia/Kathmandu had no metazone name.
//
// Bug: CLDR metazone data keys Nepal's zone as
// Asia/Katmandu, while Go's time package names the
// location Asia/Kathmandu. The metazone lookup missed,
// so zzzz fell back to the localized GMT format instead
// of "Nepal Time".
//
// Fix: generator commit f606095 (zone alias entries in
// the generated metazone table).
package regressions_test

import (
	"testing"
	"time"

	_ "time/tzdata"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression003KathmanduMetazoneAlias(t *testing.T) {
	ktm, err := time.LoadLocation("Asia/Kathmandu")
	if err != nil {
		t.Fatal(err)
	}
	f, err := datetime.Compile(locale.MustParse("en-US"), "zzzz")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 1, 15, 12, 0, 0, 0, ktm)
	if got := f.Format(at); got != "Nepal Time" {
		t.Errorf("zzzz Asia/Kathmandu = %q, want %q", got, "Nepal Time")
	}
}
