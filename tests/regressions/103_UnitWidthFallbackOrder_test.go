// Regression 103: unit width fallback consulted the
// short width at the same locale before the parent
// locale's long width.
//
// Bug: Format(en-GB, Long, 2, Hour) returned
// "2 hrs", but ICU returns "2 hours": the parent
// locale's long pattern wins over the child locale's
// short pattern. The short width applies only after
// the whole locale chain at the requested width.
//
// Fix: resolve unit elements per candidate order
// (requested width along the chain excluding root,
// then short width along the full chain).
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/unit"
)

func TestRegression103UnitWidthFallbackOrder(t *testing.T) {
	f, err := unit.New(locale.MustParse("en-GB"), unit.Long)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(2, unit.Hour), "2 hours"; got != want {
		t.Errorf("Format(en-GB, Long, 2, Hour) = %q, want %q", got, want)
	}
	f, err = unit.New(locale.MustParse("az-AZ"), unit.Long)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(2, unit.Hour), "2 saat"; got != want {
		t.Errorf("Format(az-AZ, Long, 2, Hour) = %q, want %q", got, want)
	}
}
