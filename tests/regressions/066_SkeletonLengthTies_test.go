// Regression 066: skeleton numeric-length ties chose
// the wrong candidate pattern.
//
// Bug: BestPattern("es-ES", "MMd") returned "d/MM"
// where ICU returns "d/M", and BestPattern("en-GB",
// "Ld") returned "dd/MM" where ICU returns "d/M". The
// tuned distance tables manufactured ties between
// numeric-length variants and broke them by short-key
// order, the opposite of ICU candidate order.
//
// Fix: skeleton matching uses the ICU distance
// (SkeletonFields type values, 4096 per missing field,
// 65536 per extra field), ICU TreeMap candidate order,
// the year-length gate, and the missing-field-mask
// tie-break.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression066SkeletonLengthTies(t *testing.T) {
	for _, tc := range []struct{ loc, skel, want string }{
		{"es-ES", "MMd", "d/M"},
		{"en-GB", "Ld", "d/M"},
		{"fr-FR", "yMMd", "d/MM/y"},
		{"de-DE", "Ld", "dd.M."},
	} {
		got, err := datetime.BestPattern(locale.MustParse(tc.loc), tc.skel)
		if err != nil {
			t.Fatalf("BestPattern(%s, %q): %v", tc.loc, tc.skel, err)
		}
		if got != tc.want {
			t.Errorf("BestPattern(%s, %q) = %q, want %q", tc.loc, tc.skel, got, tc.want)
		}
	}
}
