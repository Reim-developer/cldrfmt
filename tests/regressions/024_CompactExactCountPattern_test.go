// Regression 024: the French exact-count compact
// pattern was never selected.
//
// Bug: CLDR carries an exact count-1 compact pattern
// for French long thousands ("1000-count-1": "mille").
// The generator dropped count-1 entries from
// CompactPatterns, so compact formatting of 1000 in
// fr-FR rendered "1 millier" where ICU renders
// "mille". Five differential-gate cases diverged.
//
// Fix: the generator emits the "1" key, and compact
// pattern selection prefers it when the rounded scaled
// value is exactly 1. This test fails against the
// pre-fix data and selection and passes after the fix.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/locale"
	"github.com/Reim-developer/cldrfmt/number"
)

func TestRegression024CompactExactCountPattern(t *testing.T) {
	f, err := number.NewCompact(locale.MustParse("fr-FR"), number.CompactLong)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[float64]string{
		1000:    "mille",
		1000.4:  "mille",
		999.9:   "mille",
		2000:    "2 mille",
		1000000: "1 million",
	}
	for v, want := range cases {
		if got := f.Format(v); got != want {
			t.Errorf("Format(%v) = %q, want %q", v, got, want)
		}
	}
}
