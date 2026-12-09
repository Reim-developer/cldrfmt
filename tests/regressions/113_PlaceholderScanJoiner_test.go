// Regression 113: the compound joiner always came
// from the first part's pattern.
//
// Bug: Format(de-DE, Narrow, 1, WattHourPerMeter)
// returned "1 W⋅h/m", but ICU returns "1W⋅h/m": the
// watt patterns carry no narrow forms, so the
// placeholder position and joiner derive from the
// hour part. At value 2 the Hebrew hour pattern is
// placeholder-less, and the compound renders
// numberless ("W⋅שעתיים/מ׳").
//
// Fix: scan parts and categories in ICU's order;
// the first part carrying a pattern for a category
// fixes its placeholder position, and the last
// fixed joiner applies.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/unit"
)

func TestRegression113PlaceholderScanJoiner(t *testing.T) {
	f, err := unit.New(locale.MustParse("de-DE"), unit.Narrow)
	if err != nil {
		t.Fatal(err)
	}
	u, err := unit.ParseUnit("watt-hour-per-meter")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(1, u), "1W⋅h/m"; got != want {
		t.Errorf("Format(de-DE, Narrow, 1, W·h/m) = %q, want %q", got, want)
	}
	f, err = unit.New(locale.MustParse("he-IL"), unit.Short)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(2, u), "W⋅שעתיים/מ׳"; got != want {
		t.Errorf("Format(he-IL, Short, 2, W·h/m) = %q, want %q", got, want)
	}
}
