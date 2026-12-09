// Regression 044: textual month requests forced the
// skeleton month length onto numeric month patterns.
//
// Bug: ja-JP MMMd produced "MMM d" style output with
// a three-letter month field, but the ja MMMd pattern
// is "M\u6708d\u65e5": a numeric month pattern keeps its
// length against a textual request.
//
// Fix: month adjustment keeps the pattern length when
// the pattern month is numeric (M with length below
// 3) against a textual skeleton length. This test
// fails against unconditional skeleton lengths.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression044MonthTextualPatternLength(t *testing.T) {
	cases := []struct{ skel, want string }{
		{"yMMMd", "y\u5e74M\u6708d\u65e5"},
		{"MMMd", "M\u6708d\u65e5"},
	}
	ja := locale.MustParse("ja-JP")
	for _, c := range cases {
		got, err := datetime.BestPattern(ja, c.skel)
		if err != nil {
			t.Errorf("BestPattern(ja-JP, %q): %v", c.skel, err)
			continue
		}
		if got != c.want {
			t.Errorf("BestPattern(ja-JP, %q) = %q, want %q", c.skel, got, c.want)
		}
	}
}
