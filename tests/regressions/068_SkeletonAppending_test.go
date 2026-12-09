// Regression 068: skeleton appending preserves ICU
// base-pattern selection and append order.
//
// Bug: the skeleton matcher was restructured onto the
// ICU distance and candidate order (regression 066).
// Append cases whose outputs the previous tuned
// matcher produced by accident of its distance tables
// (quarter/day base selection, fractional-second
// appends) had to keep their ICU outputs under the
// new matcher: canonical single-field candidates
// compete, and missing fields are matched as a
// sub-skeleton and appended with the append format
// of the highest covered field, as in ICU
// getBestAppending.
//
// Fix: canonical candidates and sub-skeleton
// appending reproduce the ICU outputs below.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression068SkeletonAppending(t *testing.T) {
	for _, tc := range []struct{ loc, skel, want string }{
		{"en-US", "Qd", "Q ('day': d)"},
		{"en-US", "AS", "S ('second': A)"},
		{"en-US", "Ew", "ccc, w"},
		{"en-US", "sS", "s.S"},
		{"en-US", "HmS", "HH:mm:ss.S"},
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
