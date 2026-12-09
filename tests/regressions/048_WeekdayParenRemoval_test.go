// Regression 048: weekday parentheses survived e
// and c textual weekday requests.
//
// Bug: ja-JP yMdeee produced "y/M/d(EEE)", keeping
// the parentheses of the weekday append format, but
// ICU drops them when the skeleton weekday is an e
// or c field of textual length: "y/M/dEEE". An E
// request keeps the parentheses.
//
// Fix: adjustment strips parentheses directly
// surrounding the weekday field for textual e and c
// skeleton weekdays. This test fails when the
// parentheses are kept unconditionally.
package regressions_test

import (
	"testing"

	"github.com/Reim-developer/cldrfmt/datetime"
	"github.com/Reim-developer/cldrfmt/locale"
)

func TestRegression048WeekdayParenRemoval(t *testing.T) {
	cases := []struct{ skel, want string }{
		{"yMdeee", "y/M/dEEE"},
		{"yMdccc", "y/M/dEEE"},
		{"yMdE", "y/M/d(EEE)"},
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
