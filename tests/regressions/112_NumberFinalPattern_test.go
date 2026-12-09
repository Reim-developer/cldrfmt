// Regression 112: unit name extraction assumed the
// placeholder precedes the name.
//
// Bug: Format(si-LK, Long, 1, Kilosecond) returned
// "තත්පර 1කිලෝ", but ICU returns "කිලෝතත්පර 1":
// the Sinhala second pattern places the number last
// ("තත්පර {0}"), so the name precedes the
// placeholder.
//
// Fix: extract the core name and placeholder
// position from either side of the pattern and
// rejoin at that position.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/unit"
)

func TestRegression112NumberFinalPattern(t *testing.T) {
	f, err := unit.New(locale.MustParse("si-LK"), unit.Long)
	if err != nil {
		t.Fatal(err)
	}
	u, err := unit.ParseUnit("kilosecond")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := f.Format(1, u), "කිලෝතත්පර 1"; got != want {
		t.Errorf("Format(si-LK, Long, 1, ks) = %q, want %q", got, want)
	}
}
