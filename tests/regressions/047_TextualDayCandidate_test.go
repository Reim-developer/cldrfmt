// Regression 047: textual day requests matched
// numeric day patterns.
//
// Bug: en-US yMddd matched the yMd pattern and kept
// a one-digit day ("M/d/y"), but ICU selects the
// textual-day candidate: "MMM ddd, y". The day
// length distance treated ddd as a small numeric
// length difference, so the numeric candidate won.
//
// Fix: day length distance crosses between numeric
// lengths (1-2) and textual lengths (3+) at the
// cross distance, and day adjustment keeps a
// two-digit pattern day against textual requests
// (de-DE yMMddd stays "dd.MM.y"). This test fails
// against numeric day length distances.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression047TextualDayCandidate(t *testing.T) {
	cases := []struct{ loc, skel, want string }{
		{"en-US", "yMddd", "MMM ddd, y"},
		{"de-DE", "yMddd", "d.M.y"},
		{"de-DE", "yMMddd", "dd.MM.y"},
	}
	for _, c := range cases {
		got, err := datetime.BestPattern(locale.MustParse(c.loc), c.skel)
		if err != nil {
			t.Errorf("BestPattern(%s, %q): %v", c.loc, c.skel, err)
			continue
		}
		if got != c.want {
			t.Errorf("BestPattern(%s, %q) = %q, want %q", c.loc, c.skel, got, c.want)
		}
	}
}
