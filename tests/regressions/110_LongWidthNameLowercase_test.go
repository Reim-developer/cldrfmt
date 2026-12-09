// Regression 110: composed unit names lowercased
// the base name's first letter at every width.
//
// Bug: Format(de-DE, Short, 1, Kilosecond) returned
// "1 ksek.", but ICU returns "1 kSek.": the
// lowercasing of composed names applies at Long
// width only, where it lowercases the whole name
// ("1 Kilosekunde").
//
// Fix: lowercase the composed name before prefix
// and power substitution at Long width only.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/unit"
)

func TestRegression110LongWidthNameLowercase(t *testing.T) {
	u, err := unit.ParseUnit("kilosecond")
	if err != nil {
		t.Fatal(err)
	}
	f, err := unit.New(locale.MustParse("de-DE"), unit.Long)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(1, u), "1 Kilosekunde"; got != want {
		t.Errorf("Format(de-DE, Long, 1, ks) = %q, want %q", got, want)
	}
	f, err = unit.New(locale.MustParse("de-DE"), unit.Short)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(1, u), "1 kSek."; got != want {
		t.Errorf("Format(de-DE, Short, 1, ks) = %q, want %q", got, want)
	}
}
